package secret

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// OutboxEmitter emits incremental sync outbox events inside a transaction.
type OutboxEmitter func(ctx context.Context, tx pgx.Tx, spaceID, entityType, entityID, eventType string) error

// SecretSummary is the safe representation returned by List/Create/Update APIs (never includes plaintext).
type SecretSummary struct {
	ID          string           `json:"id"`
	SpaceID     string           `json:"space_id"`
	NodeID      *string          `json:"node_id,omitempty"`
	Slug        string           `json:"slug"`
	Label       string           `json:"label"`
	SecretKind  string           `json:"secret_kind"`
	KeyVersion  int              `json:"key_version"`
	AgentPolicy dsec.AgentPolicy `json:"agent_policy"`
	HasValue    bool             `json:"has_value"`
	Handle      string           `json:"handle"`
	LastUsedAt  *time.Time       `json:"last_used_at,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

// CreateSecretRequest registers a new encrypted secret inside a Space.
type CreateSecretRequest struct {
	NodeID      *string          `json:"node_id,omitempty"`
	Slug        string           `json:"slug"`
	Label       string           `json:"label"`
	SecretKind  string           `json:"secret_kind"`
	Value       string           `json:"value"`
	AgentPolicy dsec.AgentPolicy `json:"agent_policy"`
}

// UpdateSecretRequest updates secret metadata, policy, or rotates its encrypted value.
type UpdateSecretRequest struct {
	Label       *string           `json:"label,omitempty"`
	SecretKind  *string           `json:"secret_kind,omitempty"`
	Value       *string           `json:"value,omitempty"`
	NodeID      *string           `json:"node_id,omitempty"`
	NodeIDSet   bool              `json:"-"`
	AgentPolicy *dsec.AgentPolicy `json:"agent_policy,omitempty"`
}

// RevealSecretResponse is returned only by the audited owner-only reveal endpoint.
type RevealSecretResponse struct {
	ID         string    `json:"id"`
	SpaceID    string    `json:"space_id"`
	Slug       string    `json:"slug"`
	Label      string    `json:"label"`
	Value      string    `json:"value"`
	RevealedAt time.Time `json:"revealed_at"`
}

// AgentSecretMetadata is the safe metadata exposed to MCP Agents via list_secrets.
type AgentSecretMetadata struct {
	Slug            string     `json:"slug"`
	Label           string     `json:"label"`
	SecretKind      string     `json:"secret_kind"`
	Handle          string     `json:"handle"`
	AllowAgentUse   bool       `json:"allow_agent_use"`
	AllowedHosts    []string   `json:"allowed_hosts"`
	AllowedSlots    []string   `json:"allowed_slots"`
	RequireApproval bool       `json:"require_approval"`
	LastUsedAt      *time.Time `json:"last_used_at,omitempty"`
}

// ProxyHTTPRequest is the payload accepted by invoke_http_with_secrets.
type ProxyHTTPRequest struct {
	SpaceID   string            `json:"space_id"`
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	Body      string            `json:"body,omitempty"`
	TimeoutMS int               `json:"timeout_ms,omitempty"`
}

// ProxyHTTPResponse is the output-redacted response returned to the calling Agent.
type ProxyHTTPResponse struct {
	StatusCode    int               `json:"status_code"`
	Headers       map[string]string `json:"headers"`
	Body          string            `json:"body"`
	RedactedCount int               `json:"redacted_count"`
	UsedSecrets   []string          `json:"used_secrets"`
	LatencyMS     int               `json:"latency_ms"`
}

type loadedSecret struct {
	ID          string
	SpaceID     string
	Slug        string
	ValuePlain  string
	AgentPolicy dsec.AgentPolicy
}

type secretResolver interface {
	LoadForProxy(ctx context.Context, spaceID string, slugs []string) (map[string]loadedSecret, error)
	MarkUsedAndAudit(ctx context.Context, spaceID, actorID string, secretIDs, secretSlugs []string, method, targetHost string, statusCode, redactedCount, latencyMS int, outcome string)
}

// Service manages structured Space Secrets and the Zero-Exposure Agent HTTP Proxy.
type Service struct {
	txr            *postgres.TxRunner
	keys           *security.KeyRing
	allowedCIDRs   []netip.Prefix
	emitOutbox     OutboxEmitter
	allowPlainHTTP bool
	clientFactory  func(timeout time.Duration) *http.Client
}

// NewService constructs a Secret Vault service.
func NewService(txr *postgres.TxRunner, keys *security.KeyRing, allowedCIDRStrings []string) (*Service, error) {
	cidrs, err := security.ParseCIDRList(allowedCIDRStrings)
	if err != nil {
		return nil, fmt.Errorf("invalid allowed CIDRs for secret proxy: %w", err)
	}
	s := &Service{
		txr:          txr,
		keys:         keys,
		allowedCIDRs: cidrs,
	}
	s.clientFactory = s.defaultHTTPClient
	return s, nil
}

// SetOutboxHook attaches the incremental sync outbox emitter.
func (s *Service) SetOutboxHook(fn OutboxEmitter) {
	s.emitOutbox = fn
}

func (s *Service) defaultHTTPClient(timeout time.Duration) *http.Client {
	return security.NewSSRFSafeClient(security.SSRFTransportConfig{
		AllowedCIDRs: s.allowedCIDRs,
		BlockedErr:   errs.New(errs.ErrSSRFBlocked, "target address is blocked by SSRF policy"),
	}, timeout)
}

// ListSecrets returns safe metadata for all secrets in spaceID (never plaintext values).
func (s *Service) ListSecrets(ctx context.Context, spaceID string) ([]SecretSummary, error) {
	if strings.TrimSpace(spaceID) == "" {
		return nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, node_id, slug, label, secret_kind, key_version,
		       agent_policy_json, last_used_at, created_at, updated_at
		FROM workspace_secrets
		WHERE space_id = $1
		ORDER BY slug ASC
	`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SecretSummary, 0)
	for rows.Next() {
		item, err := scanSecretSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListAgentSecretMetadata returns safe handle & policy metadata for MCP list_secrets.
func (s *Service) ListAgentSecretMetadata(ctx context.Context, spaceID string) ([]AgentSecretMetadata, error) {
	items, err := s.ListSecrets(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	out := make([]AgentSecretMetadata, 0, len(items))
	for _, it := range items {
		out = append(out, AgentSecretMetadata{
			Slug:            it.Slug,
			Label:           it.Label,
			SecretKind:      it.SecretKind,
			Handle:          it.Handle,
			AllowAgentUse:   it.AgentPolicy.AllowAgentUse,
			AllowedHosts:    it.AgentPolicy.AllowedHosts,
			AllowedSlots:    it.AgentPolicy.AllowedSlots,
			RequireApproval: it.AgentPolicy.RequireApproval,
			LastUsedAt:      it.LastUsedAt,
		})
	}
	return out, nil
}

// CreateSecret encrypts and stores a new secret in spaceID.
func (s *Service) CreateSecret(ctx context.Context, spaceID string, req CreateSecretRequest, actor workspace.Actor) (SecretSummary, error) {
	slug, err := dsec.NormalizeSlug(req.Slug)
	if err != nil {
		return SecretSummary{}, err
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = slug
	}
	if len([]rune(label)) > 120 {
		return SecretSummary{}, errs.New(errs.ErrValidationFailed, "label must be <= 120 characters")
	}
	kind, err := dsec.ValidateKind(req.SecretKind)
	if err != nil {
		return SecretSummary{}, err
	}
	if req.Value == "" {
		return SecretSummary{}, errs.New(errs.ErrValidationFailed, "secret value is required")
	}
	if len(req.Value) > dsec.MaxSecretValueBytes {
		return SecretSummary{}, errs.New(errs.ErrPayloadTooLarge, "secret value exceeds 64 KiB limit")
	}
	pol, err := dsec.NormalizeAndValidatePolicy(req.AgentPolicy)
	if err != nil {
		return SecretSummary{}, err
	}
	polJSON, _ := json.Marshal(pol)

	secretID := id.NewULID()
	encVal, err := s.keys.EncryptEnvelope("workspace_secrets", secretID, "value_encrypted", []byte(req.Value))
	if err != nil {
		return SecretSummary{}, err
	}

	var out SecretSummary
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spStatus space.Status
		if err := tx.QueryRow(ctx, `SELECT status FROM spaces WHERE id = $1`, spaceID).Scan(&spStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "space not found")
			}
			return err
		}
		if spStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		var nodeID *string
		if req.NodeID != nil && strings.TrimSpace(*req.NodeID) != "" {
			nid := strings.TrimSpace(*req.NodeID)
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL)`, nid, spaceID).Scan(&ok); err != nil || !ok {
				return errs.New(errs.ErrValidationFailed, "node_id does not belong to this space")
			}
			nodeID = &nid
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO workspace_secrets (
				id, space_id, node_id, slug, label, secret_kind, value_encrypted, key_version, agent_policy_json
			) VALUES ($1,$2,$3,$4,$5,$6,$7,1,$8)
			RETURNING id, space_id, node_id, slug, label, secret_kind, key_version,
			          agent_policy_json, last_used_at, created_at, updated_at
		`, secretID, spaceID, nodeID, slug, label, kind, encVal, polJSON)
		var scanErr error
		out, scanErr = scanSecretSummary(row)
		if scanErr != nil {
			if strings.Contains(scanErr.Error(), "unique") || strings.Contains(scanErr.Error(), "duplicate") {
				return errs.New(errs.ErrSecretAlreadyExists, "a secret with this slug already exists in this space")
			}
			return scanErr
		}
		auditDetails, _ := json.Marshal(map[string]any{"secret_id": secretID, "slug": slug, "allow_agent_use": pol.AllowAgentUse})
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'secret_created', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, auditDetails)
		if s.emitOutbox != nil {
			_ = s.emitOutbox(ctx, tx, spaceID, "secret", secretID, "upsert")
		}
		return nil
	})
	return out, err
}

// UpdateSecret modifies metadata/policy and optionally rotates the encrypted value.
func (s *Service) UpdateSecret(ctx context.Context, secretID string, req UpdateSecretRequest, actor workspace.Actor) (SecretSummary, error) {
	var out SecretSummary
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, slug, label, kind string
		var nodeID *string
		var keyVer int
		var valEnc, polRaw []byte
		if err := tx.QueryRow(ctx, `
			SELECT space_id, node_id, slug, label, secret_kind, value_encrypted, key_version, agent_policy_json
			FROM workspace_secrets WHERE id = $1 FOR UPDATE
		`, secretID).Scan(&spaceID, &nodeID, &slug, &label, &kind, &valEnc, &keyVer, &polRaw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "secret not found")
			}
			return err
		}
		var spStatus space.Status
		if err := tx.QueryRow(ctx, `SELECT status FROM spaces WHERE id = $1`, spaceID).Scan(&spStatus); err != nil {
			return err
		}
		if spStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}

		if req.Label != nil {
			l := strings.TrimSpace(*req.Label)
			if l == "" || len([]rune(l)) > 120 {
				return errs.New(errs.ErrValidationFailed, "label must be 1..120 characters")
			}
			label = l
		}
		if req.SecretKind != nil {
			k, err := dsec.ValidateKind(*req.SecretKind)
			if err != nil {
				return err
			}
			kind = k
		}
		if req.NodeIDSet {
			if req.NodeID == nil || strings.TrimSpace(*req.NodeID) == "" {
				nodeID = nil
			} else {
				nid := strings.TrimSpace(*req.NodeID)
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL)`, nid, spaceID).Scan(&ok); err != nil || !ok {
					return errs.New(errs.ErrValidationFailed, "node_id does not belong to this space")
				}
				nodeID = &nid
			}
		}
		rotatedValue := false
		if req.Value != nil && *req.Value != "" {
			if len(*req.Value) > dsec.MaxSecretValueBytes {
				return errs.New(errs.ErrPayloadTooLarge, "secret value exceeds 64 KiB limit")
			}
			enc, err := s.keys.EncryptEnvelope("workspace_secrets", secretID, "value_encrypted", []byte(*req.Value))
			if err != nil {
				return err
			}
			valEnc = enc
			keyVer++
			rotatedValue = true
		}
		if req.AgentPolicy != nil {
			pol, err := dsec.NormalizeAndValidatePolicy(*req.AgentPolicy)
			if err != nil {
				return err
			}
			polRaw, _ = json.Marshal(pol)
		}

		row := tx.QueryRow(ctx, `
			UPDATE workspace_secrets
			SET node_id = $2, label = $3, secret_kind = $4, value_encrypted = $5,
			    key_version = $6, agent_policy_json = $7, updated_at = NOW()
			WHERE id = $1
			RETURNING id, space_id, node_id, slug, label, secret_kind, key_version,
			          agent_policy_json, last_used_at, created_at, updated_at
		`, secretID, nodeID, label, kind, valEnc, keyVer, polRaw)
		var scanErr error
		out, scanErr = scanSecretSummary(row)
		if scanErr != nil {
			return scanErr
		}
		auditDetails, _ := json.Marshal(map[string]any{"secret_id": secretID, "slug": slug, "rotated_value": rotatedValue})
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'secret_updated', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, auditDetails)
		if s.emitOutbox != nil {
			_ = s.emitOutbox(ctx, tx, spaceID, "secret", secretID, "upsert")
		}
		return nil
	})
	return out, err
}

// DeleteSecret removes a secret permanently and records an audit trail entry.
func (s *Service) DeleteSecret(ctx context.Context, secretID string, actor workspace.Actor) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, slug string
		if err := tx.QueryRow(ctx, `
			DELETE FROM workspace_secrets WHERE id = $1 RETURNING space_id, slug
		`, secretID).Scan(&spaceID, &slug); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "secret not found")
			}
			return err
		}
		auditDetails, _ := json.Marshal(map[string]any{"secret_id": secretID, "slug": slug})
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'secret_deleted', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, auditDetails)
		if s.emitOutbox != nil {
			_ = s.emitOutbox(ctx, tx, spaceID, "secret", secretID, "delete")
		}
		return nil
	})
}

// RevealSecret decrypts a secret for the authenticated Owner ONLY and writes an immutable audit log.
func (s *Service) RevealSecret(ctx context.Context, secretID string, actor workspace.Actor) (RevealSecretResponse, error) {
	var spaceID, slug, label string
	var valEnc []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT space_id, slug, label, value_encrypted FROM workspace_secrets WHERE id = $1
	`, secretID).Scan(&spaceID, &slug, &label, &valEnc)
	if errors.Is(err, pgx.ErrNoRows) {
		return RevealSecretResponse{}, errs.New(errs.ErrNotFound, "secret not found")
	}
	if err != nil {
		return RevealSecretResponse{}, err
	}
	plain, err := s.keys.DecryptEnvelope("workspace_secrets", secretID, "value_encrypted", valEnc)
	if err != nil {
		return RevealSecretResponse{}, fmt.Errorf("decrypt workspace secret: %w", err)
	}
	now := time.Now().UTC()
	auditDetails, _ := json.Marshal(map[string]any{"secret_id": secretID, "slug": slug})
	_, _ = s.txr.Pool().Exec(ctx, `
		INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
		VALUES ($1, 'secret_revealed', $2, $3, $4, 'allowed', $5)
	`, id.NewULID(), actor.Type, actor.ID, spaceID, auditDetails)
	return RevealSecretResponse{
		ID:         secretID,
		SpaceID:    spaceID,
		Slug:       slug,
		Label:      label,
		Value:      string(plain),
		RevealedAt: now,
	}, nil
}

// RevealSecretBySlug decrypts a secret by (spaceID, slug) for inline handle quick-copy by the Owner ONLY.
func (s *Service) RevealSecretBySlug(ctx context.Context, spaceID, rawSlug string, actor workspace.Actor) (RevealSecretResponse, error) {
	slug, err := dsec.NormalizeSlug(rawSlug)
	if err != nil {
		return RevealSecretResponse{}, err
	}
	var secretID string
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT id FROM workspace_secrets WHERE space_id = $1 AND slug = $2
	`, spaceID, slug).Scan(&secretID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RevealSecretResponse{}, errs.New(errs.ErrNotFound, "secret not found")
	}
	if err != nil {
		return RevealSecretResponse{}, err
	}
	return s.RevealSecret(ctx, secretID, actor)
}

// InvokeHTTPWithSecrets executes an outbound HTTP request with {{secret:<slug>}} handles injected
// strictly in backend memory, enforcing host allowlists, slot rules, SSRF protection, zero redirects,
// and multi-encoding response redaction.
func (s *Service) InvokeHTTPWithSecrets(ctx context.Context, tokenID string, req ProxyHTTPRequest) (ProxyHTTPResponse, error) {
	return s.invokeWithResolver(ctx, s, tokenID, req)
}

func (s *Service) LoadForProxy(ctx context.Context, spaceID string, slugs []string) (map[string]loadedSecret, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, slug, value_encrypted, agent_policy_json
		FROM workspace_secrets
		WHERE space_id = $1 AND slug = ANY($2)
	`, spaceID, slugs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]loadedSecret, len(slugs))
	for rows.Next() {
		var ls loadedSecret
		var encVal, polRaw []byte
		if err := rows.Scan(&ls.ID, &ls.SpaceID, &ls.Slug, &encVal, &polRaw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(polRaw, &ls.AgentPolicy)
		if len(ls.AgentPolicy.AllowedSlots) == 0 {
			ls.AgentPolicy.AllowedSlots = []string{"header"}
		}
		plain, err := s.keys.DecryptEnvelope("workspace_secrets", ls.ID, "value_encrypted", encVal)
		if err != nil {
			return nil, fmt.Errorf("decrypt secret %s: %w", ls.Slug, err)
		}
		ls.ValuePlain = string(plain)
		out[ls.Slug] = ls
	}
	return out, rows.Err()
}

func (s *Service) MarkUsedAndAudit(ctx context.Context, spaceID, actorID string, secretIDs, secretSlugs []string, method, targetHost string, statusCode, redactedCount, latencyMS int, outcome string) {
	if s.txr == nil {
		return
	}
	if outcome == "allowed" && len(secretIDs) > 0 {
		_, _ = s.txr.Pool().Exec(ctx, `UPDATE workspace_secrets SET last_used_at = NOW() WHERE id = ANY($1)`, secretIDs)
	}
	details, _ := json.Marshal(map[string]any{
		"method":         method,
		"target_host":    targetHost,
		"secret_slugs":   secretSlugs,
		"status_code":    statusCode,
		"redacted_count": redactedCount,
		"latency_ms":     latencyMS,
	})
	_, _ = s.txr.Pool().Exec(ctx, `
		INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
		VALUES ($1, 'secret_agent_invoke', 'agent', $2, $3, $4, $5)
	`, id.NewULID(), actorID, spaceID, outcome, details)
}

func (s *Service) invokeWithResolver(ctx context.Context, resolver secretResolver, actorID string, req ProxyHTTPRequest) (ProxyHTTPResponse, error) {
	start := time.Now()
	if strings.TrimSpace(req.SpaceID) == "" {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead:
	default:
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "unsupported HTTP method: "+method)
	}

	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "url is required")
	}
	// Hard rule: NEVER allow secret handles inside URL path, query, userinfo, or fragment.
	if len(dsec.ExtractHandles(rawURL)) > 0 {
		return ProxyHTTPResponse{}, errs.New(errs.ErrSecretEgressDenied, "secret handles are forbidden in URL path or query parameters; use headers or body_json")
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Hostname() == "" {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "invalid target url")
	}
	if parsedURL.User != nil {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "URL userinfo is forbidden")
	}
	scheme := strings.ToLower(parsedURL.Scheme)
	if scheme != "https" {
		if !(scheme == "http" && (s.allowPlainHTTP || len(s.allowedCIDRs) > 0)) {
			return ProxyHTTPResponse{}, errs.New(errs.ErrSecretEgressDenied, "only https:// URLs are permitted for secret-bearing proxy requests")
		}
	}
	targetHost := strings.ToLower(parsedURL.Hostname())

	// Collect handles by injection slot.
	headerSlugs := make(map[string]bool)
	bodySlugs := make(map[string]bool)
	allSlugSet := make(map[string]bool)

	for k, v := range req.Headers {
		if strings.ContainsAny(k, "\r\n:") || strings.TrimSpace(k) == "" {
			return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "invalid header name")
		}
		if strings.ContainsAny(v, "\r\n") {
			return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "header value contains forbidden CRLF")
		}
		if len(dsec.ExtractHandles(k)) > 0 {
			return ProxyHTTPResponse{}, errs.New(errs.ErrSecretEgressDenied, "secret handles are forbidden in header names")
		}
		for _, sl := range dsec.ExtractHandles(v) {
			headerSlugs[sl] = true
			allSlugSet[sl] = true
		}
	}
	for _, sl := range dsec.ExtractHandles(req.Body) {
		bodySlugs[sl] = true
		allSlugSet[sl] = true
	}

	if len(allSlugSet) == 0 {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "invoke_http_with_secrets requires at least one {{secret:<slug>}} handle in headers or body")
	}
	if len(bodySlugs) > 0 && !json.Valid([]byte(req.Body)) {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "body containing secret handles must be valid JSON (body_json slot)")
	}

	allSlugs := make([]string, 0, len(allSlugSet))
	for sl := range allSlugSet {
		allSlugs = append(allSlugs, sl)
	}
	sort.Strings(allSlugs)

	loaded, err := resolver.LoadForProxy(ctx, req.SpaceID, allSlugs)
	if err != nil {
		return ProxyHTTPResponse{}, err
	}

	plainBySlug := make(map[string]string, len(allSlugs))
	secretIDs := make([]string, 0, len(allSlugs))
	for _, sl := range allSlugs {
		sec, ok := loaded[sl]
		if !ok {
			resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, nil, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "denied_not_found")
			return ProxyHTTPResponse{}, errs.New(errs.ErrNotFound, "secret not found in space: "+sl)
		}
		if !sec.AgentPolicy.AllowAgentUse {
			resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, nil, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "denied_policy")
			return ProxyHTTPResponse{}, errs.New(errs.ErrSecretEgressDenied, "secret is not enabled for Agent proxy use: "+sl)
		}
		if !dsec.HostMatchesAllowlist(targetHost, sec.AgentPolicy.AllowedHosts) {
			resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, nil, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "denied_host")
			return ProxyHTTPResponse{}, errs.WithDetails(errs.ErrSecretEgressDenied, "target host is not in secret allowed_hosts", map[string]any{
				"secret_slug": sl,
				"target_host": targetHost,
			})
		}
		if headerSlugs[sl] && !sec.AgentPolicy.AllowsSlot("header") {
			resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, nil, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "denied_slot")
			return ProxyHTTPResponse{}, errs.New(errs.ErrSecretEgressDenied, "secret does not allow header injection slot: "+sl)
		}
		if bodySlugs[sl] && !sec.AgentPolicy.AllowsSlot("body_json") {
			resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, nil, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "denied_slot")
			return ProxyHTTPResponse{}, errs.New(errs.ErrSecretEgressDenied, "secret does not allow body_json injection slot: "+sl)
		}
		if sec.AgentPolicy.RequireApproval {
			resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, nil, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "denied_approval_required")
			return ProxyHTTPResponse{}, errs.New(errs.ErrSecretApprovalRequired, "secret requires manual owner approval before Agent invocation: "+sl)
		}
		plainBySlug[sl] = sec.ValuePlain
		secretIDs = append(secretIDs, sec.ID)
	}

	// Substitute handles in headers and body strictly in memory.
	finalBody := req.Body
	if len(bodySlugs) > 0 {
		// Encode secret strings safely if injected into JSON string literals.
		jsonSafeVals := make(map[string]string, len(plainBySlug))
		for k, v := range plainBySlug {
			if encoded, mErr := json.Marshal(v); mErr == nil && len(encoded) >= 2 {
				jsonSafeVals[k] = string(encoded[1 : len(encoded)-1])
			} else {
				jsonSafeVals[k] = v
			}
		}
		finalBody, err = dsec.ReplaceHandles(req.Body, jsonSafeVals)
		if err != nil {
			return ProxyHTTPResponse{}, err
		}
	}

	var bodyReader *strings.Reader
	if finalBody != "" {
		bodyReader = strings.NewReader(finalBody)
	} else {
		bodyReader = strings.NewReader("")
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "failed to construct HTTP request")
	}
	httpReq.Header.Set("User-Agent", "budde-workspace-secret-proxy/1.0")
	for k, v := range req.Headers {
		substituted, rErr := dsec.ReplaceHandles(v, plainBySlug)
		if rErr != nil {
			return ProxyHTTPResponse{}, rErr
		}
		if strings.ContainsAny(substituted, "\r\n") {
			return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "resolved secret contains CRLF and cannot be placed in HTTP header")
		}
		httpReq.Header.Set(k, substituted)
	}

	timeoutMS := req.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	if timeoutMS > 30000 {
		timeoutMS = 30000
	}
	client := s.clientFactory(time.Duration(timeoutMS) * time.Millisecond)

	resp, err := client.Do(httpReq)
	if err != nil {
		resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, secretIDs, allSlugs, method, targetHost, 0, 0, int(time.Since(start).Milliseconds()), "network_error")
		if ae, ok := errs.AsAppError(err); ok {
			return ProxyHTTPResponse{}, ae
		}
		return ProxyHTTPResponse{}, errs.New(errs.ErrValidationFailed, "outbound proxy request failed: "+err.Error())
	}
	defer resp.Body.Close()

	rawRespBody, readErr := security.ReadLimitedBody(resp.Body, security.DefaultMaxResponseBodyBytes)
	if readErr != nil {
		resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, secretIDs, allSlugs, method, targetHost, resp.StatusCode, 0, int(time.Since(start).Milliseconds()), "response_too_large")
		return ProxyHTTPResponse{}, errs.New(errs.ErrPayloadTooLarge, "upstream response exceeded 256 KiB cap")
	}

	// Output Redactor: scrub plaintext, URL-encoded, Base64, and JSON-escaped secret variants
	// from BOTH response headers and response body!
	redactedBody, bodyRedactions := dsec.RedactSecrets(rawRespBody, plainBySlug)
	totalRedacted := bodyRedactions

	respHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		joined := strings.Join(vals, ", ")
		redactedH, hc := dsec.RedactSecrets([]byte(joined), plainBySlug)
		totalRedacted += hc
		respHeaders[k] = string(redactedH)
	}

	latency := int(time.Since(start).Milliseconds())
	resolver.MarkUsedAndAudit(ctx, req.SpaceID, actorID, secretIDs, allSlugs, method, targetHost, resp.StatusCode, totalRedacted, latency, "allowed")

	return ProxyHTTPResponse{
		StatusCode:    resp.StatusCode,
		Headers:       respHeaders,
		Body:          string(redactedBody),
		RedactedCount: totalRedacted,
		UsedSecrets:   allSlugs,
		LatencyMS:     latency,
	}, nil
}

func scanSecretSummary(row interface{ Scan(...any) error }) (SecretSummary, error) {
	var out SecretSummary
	var polRaw []byte
	if err := row.Scan(
		&out.ID, &out.SpaceID, &out.NodeID, &out.Slug, &out.Label, &out.SecretKind,
		&out.KeyVersion, &polRaw, &out.LastUsedAt, &out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return SecretSummary{}, err
	}
	_ = json.Unmarshal(polRaw, &out.AgentPolicy)
	if out.AgentPolicy.AllowedHosts == nil {
		out.AgentPolicy.AllowedHosts = []string{}
	}
	if len(out.AgentPolicy.AllowedSlots) == 0 {
		out.AgentPolicy.AllowedSlots = []string{"header"}
	}
	out.HasValue = true
	out.Handle = "{{secret:" + out.Slug + "}}"
	return out, nil
}
