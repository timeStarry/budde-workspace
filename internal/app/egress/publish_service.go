package egress

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	de "github.com/timeStarry/budde-workspace/internal/domain/egress"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// PublishService manages PublishTarget webhooks, publication triggers, delivery logs,
// and short-lived signed internal assets.
type PublishService struct {
	txr               *postgres.TxRunner
	blobs             *blobstore.LocalStore
	keys              *security.KeyRing
	events            workspace.EventPublisher
	metrics           MetricsRecorder
	profile           config.Profile
	sharePublicOrigin string
	allowedCIDRs      []netip.Prefix
	kickCh            chan struct{}
}

// NewPublishService constructs a PublishService.
func NewPublishService(
	txr *postgres.TxRunner,
	blobs *blobstore.LocalStore,
	keys *security.KeyRing,
	events workspace.EventPublisher,
	metrics MetricsRecorder,
	profile config.Profile,
	sharePublicOrigin string,
	allowedCIDRStrings []string,
) (*PublishService, error) {
	cidrs, err := security.ParseCIDRList(allowedCIDRStrings)
	if err != nil {
		return nil, fmt.Errorf("invalid BUDDE_PUBLISH_ALLOWED_CIDRS: %w", err)
	}
	return &PublishService{
		txr:               txr,
		blobs:             blobs,
		keys:              keys,
		events:            events,
		metrics:           metrics,
		profile:           profile,
		sharePublicOrigin: strings.TrimRight(strings.TrimSpace(sharePublicOrigin), "/"),
		allowedCIDRs:      cidrs,
		kickCh:            make(chan struct{}, 1),
	}, nil
}

func (s *PublishService) kickWorker() {
	select {
	case s.kickCh <- struct{}{}:
	default:
	}
}

// CreateTarget registers an outbound webhook PublishTarget with AAD-bound envelope encryption.
func (s *PublishService) CreateTarget(ctx context.Context, req CreatePublishTargetRequest, actor workspace.Actor) (PublishTargetDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "target name must be 1..80 characters")
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if err := de.ValidateTargetSlug(slug); err != nil {
		return PublishTargetDTO{}, err
	}
	if err := de.ValidatePublishEndpointURL(string(s.profile), req.EndpointURL); err != nil {
		return PublishTargetDTO{}, err
	}
	authType := strings.TrimSpace(req.AuthType)
	if authType == "" {
		authType = "hmac_sha256"
	}
	if authType != "hmac_sha256" && authType != "bearer" && authType != "hmac_and_bearer" {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "invalid auth_type")
	}
	if (authType == "hmac_sha256" || authType == "hmac_and_bearer") && strings.TrimSpace(req.SigningSecret) == "" {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "signing_secret is required for HMAC auth")
	}
	if (authType == "bearer" || authType == "hmac_and_bearer") && strings.TrimSpace(req.BearerToken) == "" {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "bearer_token is required for Bearer auth")
	}
	if err := de.ValidateCustomHeaders(req.CustomHeaders); err != nil {
		return PublishTargetDTO{}, err
	}
	actions := req.SupportedActions
	if len(actions) == 0 {
		actions = []string{"draft", "publish", "unpublish"}
	}
	for _, a := range actions {
		if a != "draft" && a != "publish" && a != "unpublish" {
			return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "supported_actions must be subset of draft, publish, unpublish")
		}
	}
	nodeTypes := req.SupportedNodeTypes
	if len(nodeTypes) == 0 {
		nodeTypes = []string{"markdown"}
	}
	timeoutMS := req.TimeoutMS
	if timeoutMS == 0 {
		timeoutMS = 10000
	}
	if timeoutMS < 1000 || timeoutMS > 30000 {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "timeout_ms must be 1000..30000")
	}
	maxRetries := req.MaxRetries
	if maxRetries == 0 {
		maxRetries = 3
	}
	if maxRetries < 0 || maxRetries > 5 {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "max_retries must be 0..5")
	}
	assetTTL := req.AssetURLTTLSec
	if assetTTL == 0 {
		assetTTL = 900
	}
	if assetTTL < 60 || assetTTL > 3600 {
		return PublishTargetDTO{}, errs.New(errs.ErrValidationFailed, "asset_url_ttl_sec must be 60..3600")
	}
	enabled := true
	if req.IsEnabled != nil {
		enabled = *req.IsEnabled
	}

	targetID := id.NewULID()
	var signEnc, bearerEnc []byte
	var fingerprint string
	var err error
	if strings.TrimSpace(req.SigningSecret) != "" {
		signEnc, err = s.keys.EncryptEnvelope("publish_targets", targetID, "signing_secret_enc", []byte(strings.TrimSpace(req.SigningSecret)))
		if err != nil {
			return PublishTargetDTO{}, err
		}
		fingerprint = de.MaskSecretFingerprint("whsec_", req.SigningSecret)
	}
	if strings.TrimSpace(req.BearerToken) != "" {
		bearerEnc, err = s.keys.EncryptEnvelope("publish_targets", targetID, "bearer_token_enc", []byte(strings.TrimSpace(req.BearerToken)))
		if err != nil {
			return PublishTargetDTO{}, err
		}
		if fingerprint == "" {
			fingerprint = de.MaskSecretFingerprint("tok_", req.BearerToken)
		}
	}
	headers := req.CustomHeaders
	if headers == nil {
		headers = map[string]string{}
	}
	headersJSON, _ := json.Marshal(headers)

	var out PublishTargetDTO
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			INSERT INTO publish_targets (
				id, name, slug, description, endpoint_url, auth_type,
				signing_secret_enc, bearer_token_enc, secret_fingerprint,
				supported_actions, supported_node_types, timeout_ms, max_retries,
				asset_url_ttl_sec, custom_headers, is_enabled
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
			RETURNING id, name, slug, description, endpoint_url, auth_type, secret_fingerprint,
			          supported_actions, supported_node_types, timeout_ms, max_retries,
			          asset_url_ttl_sec, custom_headers, is_enabled, created_at, updated_at
		`, targetID, name, slug, strings.TrimSpace(req.Description), strings.TrimSpace(req.EndpointURL), authType,
			signEnc, bearerEnc, fingerprint, actions, nodeTypes, timeoutMS, maxRetries, assetTTL, headersJSON, enabled)
		out, err = scanTargetDTO(row)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
				return errs.New(errs.ErrPolicyVersionConflict, "publish target slug already exists")
			}
			return err
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, outcome, details_json)
			VALUES ($1, 'publish_target_created', $2, $3, 'allowed', $4)
		`, id.NewULID(), actor.Type, actor.ID, fmt.Sprintf(`{"target_id":%q,"slug":%q}`, targetID, slug))
		return nil
	})
	return out, err
}

// ListTargets lists all non-deleted PublishTargets.
func (s *PublishService) ListTargets(ctx context.Context) ([]PublishTargetDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, name, slug, description, endpoint_url, auth_type, secret_fingerprint,
		       supported_actions, supported_node_types, timeout_ms, max_retries,
		       asset_url_ttl_sec, custom_headers, is_enabled, created_at, updated_at
		FROM publish_targets
		WHERE deleted_at IS NULL
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PublishTargetDTO, 0)
	for rows.Next() {
		dto, err := scanTargetDTO(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, rows.Err()
}

// UpdateTarget updates a PublishTarget (preserving secrets unless explicitly supplied).
func (s *PublishService) UpdateTarget(ctx context.Context, targetID string, req UpdatePublishTargetRequest) (PublishTargetDTO, error) {
	var out PublishTargetDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var name, desc, endpointURL, authType, fingerprint string
		var signEnc, bearerEnc []byte
		var actions, nodeTypes []string
		var timeoutMS, maxRetries, assetTTL int
		var headersRaw []byte
		var isEnabled bool
		err := tx.QueryRow(ctx, `
			SELECT name, description, endpoint_url, auth_type, signing_secret_enc, bearer_token_enc,
			       secret_fingerprint, supported_actions, supported_node_types, timeout_ms, max_retries,
			       asset_url_ttl_sec, custom_headers, is_enabled
			FROM publish_targets WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
		`, targetID).Scan(&name, &desc, &endpointURL, &authType, &signEnc, &bearerEnc,
			&fingerprint, &actions, &nodeTypes, &timeoutMS, &maxRetries, &assetTTL, &headersRaw, &isEnabled)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "publish target not found")
		}
		if err != nil {
			return err
		}
		if req.Name != nil {
			n := strings.TrimSpace(*req.Name)
			if n == "" || len([]rune(n)) > 80 {
				return errs.New(errs.ErrValidationFailed, "target name must be 1..80 characters")
			}
			name = n
		}
		if req.Description != nil {
			desc = strings.TrimSpace(*req.Description)
		}
		if req.EndpointURL != nil {
			if err := de.ValidatePublishEndpointURL(string(s.profile), *req.EndpointURL); err != nil {
				return err
			}
			endpointURL = strings.TrimSpace(*req.EndpointURL)
		}
		if req.AuthType != nil {
			authType = *req.AuthType
		}
		if req.SigningSecret != nil && strings.TrimSpace(*req.SigningSecret) != "" {
			signEnc, err = s.keys.EncryptEnvelope("publish_targets", targetID, "signing_secret_enc", []byte(strings.TrimSpace(*req.SigningSecret)))
			if err != nil {
				return err
			}
			fingerprint = de.MaskSecretFingerprint("whsec_", *req.SigningSecret)
		}
		if req.BearerToken != nil && strings.TrimSpace(*req.BearerToken) != "" {
			bearerEnc, err = s.keys.EncryptEnvelope("publish_targets", targetID, "bearer_token_enc", []byte(strings.TrimSpace(*req.BearerToken)))
			if err != nil {
				return err
			}
			if fingerprint == "" {
				fingerprint = de.MaskSecretFingerprint("tok_", *req.BearerToken)
			}
		}
		if len(req.SupportedActions) > 0 {
			actions = req.SupportedActions
		}
		if len(req.SupportedNodeTypes) > 0 {
			nodeTypes = req.SupportedNodeTypes
		}
		if req.TimeoutMS != nil {
			timeoutMS = *req.TimeoutMS
		}
		if req.MaxRetries != nil {
			maxRetries = *req.MaxRetries
		}
		if req.AssetURLTTLSec != nil {
			assetTTL = *req.AssetURLTTLSec
		}
		if req.CustomHeaders != nil {
			if err := de.ValidateCustomHeaders(req.CustomHeaders); err != nil {
				return err
			}
			headersRaw, _ = json.Marshal(req.CustomHeaders)
		}
		if req.IsEnabled != nil {
			isEnabled = *req.IsEnabled
		}
		row := tx.QueryRow(ctx, `
			UPDATE publish_targets
			SET name=$2, description=$3, endpoint_url=$4, auth_type=$5, signing_secret_enc=$6,
			    bearer_token_enc=$7, secret_fingerprint=$8, supported_actions=$9, supported_node_types=$10,
			    timeout_ms=$11, max_retries=$12, asset_url_ttl_sec=$13, custom_headers=$14, is_enabled=$15, updated_at=NOW()
			WHERE id = $1
			RETURNING id, name, slug, description, endpoint_url, auth_type, secret_fingerprint,
			          supported_actions, supported_node_types, timeout_ms, max_retries,
			          asset_url_ttl_sec, custom_headers, is_enabled, created_at, updated_at
		`, targetID, name, desc, endpointURL, authType, signEnc, bearerEnc, fingerprint,
			actions, nodeTypes, timeoutMS, maxRetries, assetTTL, headersRaw, isEnabled)
		out, err = scanTargetDTO(row)
		return err
	})
	return out, err
}

// DeleteTarget soft-deletes a target if no active/pending publications reference it.
func (s *PublishService) DeleteTarget(ctx context.Context, targetID string) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var inUse bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM external_publications
				WHERE target_id = $1 AND (delivery_state = 'pending' OR (policy_detached = FALSE AND remote_state IN ('draft', 'published')))
			)
		`, targetID).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return errs.New(errs.ErrPublishTargetInUse, "publish target has active or pending publications")
		}
		tag, err := tx.Exec(ctx, `UPDATE publish_targets SET deleted_at = NOW(), is_enabled = FALSE, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, targetID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errs.New(errs.ErrNotFound, "publish target not found")
		}
		return nil
	})
}

type targetSecrets struct {
	ID            string
	Slug          string
	EndpointURL   string
	AuthType      string
	SigningSecret string
	BearerToken   string
	TimeoutMS     int
	MaxRetries    int
	AssetURLTTL   int
	CustomHeaders map[string]string
	Actions       []string
	IsEnabled     bool
}

func (s *PublishService) loadTargetSecrets(ctx context.Context, targetID string) (targetSecrets, error) {
	var ts targetSecrets
	var signEnc, bearerEnc []byte
	var headersRaw []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, slug, endpoint_url, auth_type, signing_secret_enc, bearer_token_enc,
		       timeout_ms, max_retries, asset_url_ttl_sec, custom_headers, supported_actions, is_enabled
		FROM publish_targets WHERE id = $1 AND deleted_at IS NULL
	`, targetID).Scan(&ts.ID, &ts.Slug, &ts.EndpointURL, &ts.AuthType, &signEnc, &bearerEnc,
		&ts.TimeoutMS, &ts.MaxRetries, &ts.AssetURLTTL, &headersRaw, &ts.Actions, &ts.IsEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return ts, errs.New(errs.ErrNotFound, "publish target not found")
	}
	if err != nil {
		return ts, err
	}
	if len(signEnc) > 0 {
		plain, err := s.keys.DecryptEnvelope("publish_targets", ts.ID, "signing_secret_enc", signEnc)
		if err != nil {
			return ts, err
		}
		ts.SigningSecret = string(plain)
	}
	if len(bearerEnc) > 0 {
		plain, err := s.keys.DecryptEnvelope("publish_targets", ts.ID, "bearer_token_enc", bearerEnc)
		if err != nil {
			return ts, err
		}
		ts.BearerToken = string(plain)
	}
	_ = json.Unmarshal(headersRaw, &ts.CustomHeaders)
	return ts, nil
}

// PingTarget sends a signed publication.ping probe using the dial-time SSRF-hardened client.
func (s *PublishService) PingTarget(ctx context.Context, targetID string) (PingTargetResponse, error) {
	ts, err := s.loadTargetSecrets(ctx, targetID)
	if err != nil {
		return PingTargetResponse{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"event":     "publication.ping",
		"target_id": ts.ID,
		"slug":      ts.Slug,
		"sent_at":   time.Now().UTC().Format(time.RFC3339),
	})
	start := time.Now()
	status, rawResp, err := s.sendSignedWebhook(ctx, ts, payload, id.NewULID(), "ping-"+id.NewULID(), 1)
	latency := int(time.Since(start).Milliseconds())
	excerpt := truncate(string(rawResp), 2000)
	if err != nil {
		ec := "ERR_DELIVERY_FAILED"
		if ae, ok := errs.AsAppError(err); ok {
			ec = string(ae.Code)
		}
		return PingTargetResponse{
			OK:              false,
			HTTPStatus:      status,
			LatencyMS:       latency,
			ErrorCode:       ec,
			ErrorMessage:    err.Error(),
			ResponseExcerpt: excerpt,
		}, nil
	}
	ok := status >= 200 && status < 300
	return PingTargetResponse{
		OK:              ok,
		HTTPStatus:      status,
		LatencyMS:       latency,
		ResponseExcerpt: excerpt,
	}, nil
}

func (s *PublishService) sendSignedWebhook(ctx context.Context, ts targetSecrets, rawBody []byte, deliveryID, idemKey string, attemptNo int) (int, []byte, error) {
	client := security.NewSSRFSafeClient(security.SSRFTransportConfig{
		AllowedCIDRs: s.allowedCIDRs,
		BlockedErr:   errs.New(errs.ErrPublishEndpointForbidden, "publish target endpoint is blocked by SSRF policy"),
	}, time.Duration(ts.TimeoutMS)*time.Millisecond)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.EndpointURL, bytes.NewReader(rawBody))
	if err != nil {
		return 0, nil, err
	}
	timestamp := time.Now().UTC().Unix()
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-Budde-Timestamp", fmt.Sprintf("%d", timestamp))
	req.Header.Set("X-Budde-Delivery-Id", deliveryID)
	req.Header.Set("X-Budde-Idempotency-Key", idemKey)
	req.Header.Set("X-Budde-Attempt", fmt.Sprintf("%d", attemptNo))

	for k, v := range ts.CustomHeaders {
		req.Header.Set(k, v)
	}
	if ts.AuthType == "hmac_sha256" || ts.AuthType == "hmac_and_bearer" {
		sig := computeWebhookSignature(ts.SigningSecret, timestamp, rawBody)
		req.Header.Set("X-Budde-Signature-256", "sha256="+sig)
	}
	if ts.AuthType == "bearer" || ts.AuthType == "hmac_and_bearer" {
		req.Header.Set("Authorization", "Bearer "+ts.BearerToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, readErr := security.ReadLimitedBody(resp.Body, security.DefaultMaxResponseBodyBytes)
	if readErr != nil {
		return resp.StatusCode, nil, errs.New(errs.ErrValidationFailed, "webhook response exceeded 256 KiB cap")
	}
	return resp.StatusCode, body, nil
}

func computeWebhookSignature(secret string, ts int64, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", ts)
	_, _ = mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

// TriggerPublish enqueues an async publish/draft/unpublish job while keeping existing remote_state intact.
func (s *PublishService) TriggerPublish(ctx context.Context, nodeID, targetID, action, idempotencyKey string, actor workspace.Actor) (PublicationDTO, error) {
	if action != "draft" && action != "publish" && action != "unpublish" {
		return PublicationDTO{}, errs.New(errs.ErrValidationFailed, "action must be draft, publish, or unpublish")
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		idempotencyKey = id.NewULID()
	}
	var out PublicationDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode string
		var curRev int
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT space_id, node_kind, encryption_mode, current_revision, deleted_at FROM nodes WHERE id = $1`, nodeID).Scan(&spaceID, &nodeKind, &encMode, &curRev, &deletedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "node not found")
			}
			return err
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be published")
		}
		if encMode != "none" && encMode != "" {
			s.metrics.Inc("budde_egress_policy_denials_total", "channel", "publish", "reason", "node_sealed")
			return errs.New(errs.ErrNodeSealed, "end-to-end encrypted sealed notes cannot be published externally")
		}
		var spStatus string
		var polRaw []byte
		if err := tx.QueryRow(ctx, `SELECT status, egress_policy FROM spaces WHERE id = $1 FOR UPDATE`, spaceID).Scan(&spStatus, &polRaw); err != nil {
			return err
		}
		if spStatus != string(space.StatusActive) {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
		}
		var pol space.EgressPolicy
		_ = json.Unmarshal(polRaw, &pol)

		var targetEnabled bool
		var supportedActions, supportedTypes []string
		if err := tx.QueryRow(ctx, `
			SELECT is_enabled, supported_actions, supported_node_types
			FROM publish_targets WHERE id = $1 AND deleted_at IS NULL
		`, targetID).Scan(&targetEnabled, &supportedActions, &supportedTypes); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "publish target not found")
			}
			return err
		}
		if !targetEnabled {
			return errs.New(errs.ErrPublishTargetNotAllowed, "publish target is disabled")
		}
		if !containsStr(supportedActions, action) {
			return errs.New(errs.ErrValidationFailed, fmt.Sprintf("target does not support action %q", action))
		}
		if !containsStr(supportedTypes, nodeKind) {
			return errs.New(errs.ErrValidationFailed, fmt.Sprintf("target does not support node kind %q", nodeKind))
		}

		// Check policy allowlist OR one-time unpublish override.
		allowedBySpace := containsStr(pol.AllowedPublishTargets, targetID)
		var existingID, existingDelivery string
		var policyDetached, oneTimeUnpub bool
		err := tx.QueryRow(ctx, `
			SELECT id, delivery_state, policy_detached, allow_one_time_unpublish
			FROM external_publications WHERE node_id = $1 AND target_id = $2 FOR UPDATE
		`, nodeID, targetID).Scan(&existingID, &existingDelivery, &policyDetached, &oneTimeUnpub)
		hasExisting := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if !allowedBySpace {
			if !(hasExisting && policyDetached && oneTimeUnpub && action == "unpublish") {
				s.metrics.Inc("budde_egress_policy_denials_total", "channel", "publish", "reason", "target_not_allowed")
				return errs.New(errs.ErrPublishTargetNotAllowed, "publish target is not allowed by space egress policy")
			}
		}
		if hasExisting && existingDelivery == "pending" {
			return errs.New(errs.ErrPublishInProgress, "a publish delivery is already pending for this target")
		}

		// Check asset base URL when publishing assets.
		if action != "unpublish" && s.sharePublicOrigin == "" {
			var hasAssets bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_asset_refs WHERE node_id = $1 AND revision_number IS NULL)`, nodeID).Scan(&hasAssets)
			if hasAssets {
				return errs.New(errs.ErrPublishAssetBaseURLUnconfig, "BUDDE_SHARE_PUBLIC_ORIGIN must be configured to publish nodes with media assets")
			}
		}

		if !hasExisting {
			pubID := id.NewULID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO external_publications (
					id, space_id, node_id, target_id, remote_state, delivery_state,
					last_action, last_idempotency_key, pending_snapshot_rev, attempt_count, next_retry_at
				) VALUES ($1,$2,$3,$4,'none','pending',$5,$6,$7,0,NOW())
			`, pubID, spaceID, nodeID, targetID, action, idempotencyKey, curRev); err != nil {
				return err
			}
			existingID = pubID
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE external_publications
				SET space_id = $2, delivery_state = 'pending', last_action = $3,
				    last_idempotency_key = $4, pending_snapshot_rev = $5,
				    policy_detached = CASE WHEN $6 THEN FALSE ELSE policy_detached END,
				    attempt_count = 0, last_error_code = NULL, last_error_message = NULL,
				    next_retry_at = NOW(), lease_owner = NULL, lease_expires_at = NULL, updated_at = NOW()
				WHERE id = $1
			`, existingID, spaceID, action, idempotencyKey, curRev, allowedBySpace); err != nil {
				return err
			}
		}
		out, err = s.getPublicationTx(ctx, tx, existingID, curRev)
		return err
	})
	if err == nil {
		s.kickWorker()
	}
	return out, err
}

// CancelPendingPublish aborts a pending publication and invalidates any signed asset URLs.
func (s *PublishService) CancelPendingPublish(ctx context.Context, pubID string) (PublicationDTO, error) {
	var out PublicationDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var nodeID string
		if err := tx.QueryRow(ctx, `
			UPDATE external_publications
			SET delivery_state = 'idle', lease_owner = NULL, lease_expires_at = NULL,
			    last_error_code = 'CANCELLED', last_error_message = 'Cancelled by owner', updated_at = NOW()
			WHERE id = $1 AND delivery_state = 'pending'
			RETURNING node_id
		`, pubID).Scan(&nodeID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "pending publication not found")
			}
			return err
		}
		_, _ = tx.Exec(ctx, `UPDATE publish_delivery_logs SET is_aborted = TRUE WHERE publication_id = $1`, pubID)
		var curRev int
		_ = tx.QueryRow(ctx, `SELECT current_revision FROM nodes WHERE id = $1`, nodeID).Scan(&curRev)
		var gErr error
		out, gErr = s.getPublicationTx(ctx, tx, pubID, curRev)
		return gErr
	})
	return out, err
}

// ListNodePublications returns all publication records for a node with computed is_stale.
func (s *PublishService) ListNodePublications(ctx context.Context, nodeID string) ([]PublicationDTO, error) {
	var curRev int
	if err := s.txr.Pool().QueryRow(ctx, `SELECT current_revision FROM nodes WHERE id = $1`, nodeID).Scan(&curRev); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.New(errs.ErrNotFound, "node not found")
		}
		return nil, err
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT ep.id, ep.space_id, ep.node_id, ep.target_id, pt.name, pt.slug, pt.supported_actions,
		       ep.remote_state, ep.delivery_state, ep.last_action, ep.pending_snapshot_rev, ep.published_revision,
		       ep.external_id, ep.external_url, ep.ext_meta, ep.policy_detached, ep.allow_one_time_unpublish,
		       ep.last_error_code, ep.last_error_message, ep.attempt_count, ep.last_synced_at, ep.updated_at
		FROM external_publications ep
		JOIN publish_targets pt ON pt.id = ep.target_id
		WHERE ep.node_id = $1
		ORDER BY ep.updated_at DESC
	`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PublicationDTO, 0)
	for rows.Next() {
		var dto PublicationDTO
		if err := rows.Scan(&dto.ID, &dto.SpaceID, &dto.NodeID, &dto.TargetID, &dto.TargetName, &dto.TargetSlug,
			&dto.SupportedActions, &dto.RemoteState, &dto.DeliveryState, &dto.LastAction, &dto.PendingSnapshotRev,
			&dto.PublishedRevision, &dto.ExternalID, &dto.ExternalURL, &dto.ExtMeta, &dto.PolicyDetached,
			&dto.AllowOneTimeUnpublish, &dto.LastErrorCode, &dto.LastErrorMessage, &dto.AttemptCount,
			&dto.LastSyncedAt, &dto.UpdatedAt); err != nil {
			return nil, err
		}
		dto.IsStale = dto.RemoteState == "published" && dto.PublishedRevision != nil && *dto.PublishedRevision < curRev
		out = append(out, dto)
	}
	return out, rows.Err()
}

// ListDeliveryLogs returns webhook delivery history for a publication.
func (s *PublishService) ListDeliveryLogs(ctx context.Context, pubID string) ([]PublishDeliveryLogDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT delivery_id, publication_id, node_id, action, idempotency_key, snapshot_revision,
		       attempt_no, http_status, latency_ms, error_code, response_excerpt, is_aborted, created_at
		FROM publish_delivery_logs
		WHERE publication_id = $1
		ORDER BY created_at DESC
		LIMIT 50
	`, pubID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PublishDeliveryLogDTO, 0)
	for rows.Next() {
		var l PublishDeliveryLogDTO
		if err := rows.Scan(&l.DeliveryID, &l.PublicationID, &l.NodeID, &l.Action, &l.IdempotencyKey,
			&l.SnapshotRevision, &l.AttemptNo, &l.HTTPStatus, &l.LatencyMS, &l.ErrorCode,
			&l.ResponseExcerpt, &l.IsAborted, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// VerifyAndReadSignedAsset serves short-lived signed internal asset URLs with live abort/policy revocation.
func (s *PublishService) VerifyAndReadSignedAsset(ctx context.Context, blobID, deliveryID string, exp int64, sig string) (PublicShareAsset, error) {
	if !s.keys.VerifyDeliveryAsset(blobID, deliveryID, exp, sig) {
		return PublicShareAsset{}, errs.New(errs.ErrShareGone, "signed asset URL expired or invalid")
	}
	var storageKey, mimeType, origName string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT mb.storage_key, mb.mime_type, mb.original_filename
		FROM publish_delivery_logs dl
		JOIN external_publications ep ON ep.id = dl.publication_id
		JOIN nodes n ON n.id = ep.node_id
		JOIN spaces sp ON sp.id = ep.space_id
		JOIN node_asset_refs nar ON nar.node_id = ep.node_id AND nar.blob_id = $2 AND nar.revision_number IS NULL
		JOIN media_blobs mb ON mb.id = nar.blob_id
		WHERE dl.delivery_id = $1
		  AND dl.is_aborted = FALSE
		  AND ep.policy_detached = FALSE
		  AND n.deleted_at IS NULL
		  AND sp.status = 'active'
		  AND mb.gc_state <> 'deleting'
		LIMIT 1
	`, deliveryID, blobID).Scan(&storageKey, &mimeType, &origName)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicShareAsset{}, errs.New(errs.ErrShareGone, "signed asset revoked")
	}
	if err != nil {
		return PublicShareAsset{}, err
	}
	data, err := s.blobs.ReadAll(ctx, storageKey)
	if err != nil {
		return PublicShareAsset{}, errs.New(errs.ErrNotFound, "asset blob missing")
	}
	return PublicShareAsset{Data: data, MIMEType: mimeType, Filename: origName}, nil
}

func (s *PublishService) getPublicationTx(ctx context.Context, tx pgx.Tx, pubID string, curRev int) (PublicationDTO, error) {
	var dto PublicationDTO
	err := tx.QueryRow(ctx, `
		SELECT ep.id, ep.space_id, ep.node_id, ep.target_id, pt.name, pt.slug, pt.supported_actions,
		       ep.remote_state, ep.delivery_state, ep.last_action, ep.pending_snapshot_rev, ep.published_revision,
		       ep.external_id, ep.external_url, ep.ext_meta, ep.policy_detached, ep.allow_one_time_unpublish,
		       ep.last_error_code, ep.last_error_message, ep.attempt_count, ep.last_synced_at, ep.updated_at
		FROM external_publications ep
		JOIN publish_targets pt ON pt.id = ep.target_id
		WHERE ep.id = $1
	`, pubID).Scan(&dto.ID, &dto.SpaceID, &dto.NodeID, &dto.TargetID, &dto.TargetName, &dto.TargetSlug,
		&dto.SupportedActions, &dto.RemoteState, &dto.DeliveryState, &dto.LastAction, &dto.PendingSnapshotRev,
		&dto.PublishedRevision, &dto.ExternalID, &dto.ExternalURL, &dto.ExtMeta, &dto.PolicyDetached,
		&dto.AllowOneTimeUnpublish, &dto.LastErrorCode, &dto.LastErrorMessage, &dto.AttemptCount,
		&dto.LastSyncedAt, &dto.UpdatedAt)
	if err == nil {
		dto.IsStale = dto.RemoteState == "published" && dto.PublishedRevision != nil && *dto.PublishedRevision < curRev
	}
	return dto, err
}

func scanTargetDTO(row interface{ Scan(...any) error }) (PublishTargetDTO, error) {
	var dto PublishTargetDTO
	var headersRaw []byte
	err := row.Scan(
		&dto.ID, &dto.Name, &dto.Slug, &dto.Description, &dto.EndpointURL, &dto.AuthType,
		&dto.SecretFingerprint, &dto.SupportedActions, &dto.SupportedNodeTypes, &dto.TimeoutMS,
		&dto.MaxRetries, &dto.AssetURLTTLSec, &headersRaw, &dto.IsEnabled, &dto.CreatedAt, &dto.UpdatedAt,
	)
	if err != nil {
		return dto, err
	}
	_ = json.Unmarshal(headersRaw, &dto.CustomHeaders)
	if dto.CustomHeaders == nil {
		dto.CustomHeaders = map[string]string{}
	}
	return dto, nil
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}
