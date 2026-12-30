package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
)

const (
	tokenAlphabet   = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	tokenKeyPrefix  = "bdw_mcp_"
	tokenCacheTTL   = 60 * time.Second
	defaultReadRPM  = 120
	defaultWriteRPM = 30
	defaultIPRPM    = 300
)

func generateBearerToken() (plaintext, prefix, hash string, err error) {
	var b strings.Builder
	b.WriteString(tokenKeyPrefix)
	max := big.NewInt(int64(len(tokenAlphabet)))
	for i := 0; i < 40; i++ {
		n, e := rand.Int(rand.Reader, max)
		if e != nil {
			return "", "", "", e
		}
		b.WriteByte(tokenAlphabet[n.Int64()])
	}
	plaintext = b.String()
	prefix = plaintext[:12]
	sum := sha256.Sum256([]byte(plaintext))
	hash = hex.EncodeToString(sum[:])
	return plaintext, prefix, hash, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func validateScopeGrants(grants []SpaceScopeGrant) ([]SpaceScopeGrant, error) {
	allowed := map[string]bool{"read": true, "write": true, "lifecycle": true, "share": true, "publish": true, "space_admin": true, "secret_use": true}
	out := make([]SpaceScopeGrant, 0, len(grants))
	seenSpace := map[string]bool{}
	for _, g := range grants {
		sid := strings.TrimSpace(g.SpaceID)
		if sid == "" || seenSpace[sid] {
			continue
		}
		seenSpace[sid] = true
		capSet := map[string]bool{}
		caps := make([]string, 0, len(g.Capabilities))
		for _, c := range g.Capabilities {
			lc := strings.ToLower(strings.TrimSpace(c))
			if !allowed[lc] {
				return nil, errs.New(errs.ErrValidationFailed, "unknown capability: "+c)
			}
			if !capSet[lc] {
				capSet[lc] = true
				caps = append(caps, lc)
			}
		}
		if len(caps) > 0 {
			out = append(out, SpaceScopeGrant{SpaceID: sid, Capabilities: caps})
		}
	}
	return out, nil
}

func validateGlobalCapabilities(raw []string) ([]string, error) {
	allowed := map[string]bool{"space_admin": true}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, c := range raw {
		lc := strings.ToLower(strings.TrimSpace(c))
		if lc == "" {
			continue
		}
		if !allowed[lc] {
			return nil, errs.New(errs.ErrValidationFailed, "unknown global capability: "+c)
		}
		if !seen[lc] {
			seen[lc] = true
			out = append(out, lc)
		}
	}
	return out, nil
}

func buildGlobalCapMap(caps []string) map[string]bool {
	m := make(map[string]bool, len(caps))
	for _, c := range caps {
		m[c] = true
	}
	return m
}

func (s *Service) evictTokenCacheByID(tokenID string) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	for h, ct := range s.tokenCache {
		if ct.principal.ID == tokenID {
			delete(s.tokenCache, h)
		}
	}
}

func buildScopeMap(grants []SpaceScopeGrant) map[string]map[string]bool {
	m := make(map[string]map[string]bool, len(grants))
	for _, g := range grants {
		caps := make(map[string]bool, len(g.Capabilities))
		for _, c := range g.Capabilities {
			caps[c] = true
		}
		m[g.SpaceID] = caps
	}
	return m
}

// CreateToken generates a new named scoped MCP token (owner-only control plane).
func (s *Service) CreateToken(ctx context.Context, req CreateTokenRequest) (CreatedTokenResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 64 {
		return CreatedTokenResponse{}, errs.New(errs.ErrValidationFailed, "token name must be 1..64 characters")
	}
	tier := strings.TrimSpace(req.RateLimitTier)
	if tier == "" {
		tier = "standard"
	}
	if tier != "restricted" && tier != "standard" && tier != "elevated" {
		return CreatedTokenResponse{}, errs.New(errs.ErrValidationFailed, "invalid rate_limit_tier")
	}
	grants, err := validateScopeGrants(req.SpaceScopes)
	if err != nil {
		return CreatedTokenResponse{}, err
	}
	globalCaps, err := validateGlobalCapabilities(req.GlobalCapabilities)
	if err != nil {
		return CreatedTokenResponse{}, err
	}
	if len(grants) == 0 && len(globalCaps) == 0 {
		return CreatedTokenResponse{}, errs.New(errs.ErrValidationFailed, "at least one space scope or global capability is required")
	}
	plaintext, prefix, hash, err := generateBearerToken()
	if err != nil {
		return CreatedTokenResponse{}, err
	}
	tokenID := id.NewULID()
	var expiresAt *time.Time
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		exp := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &exp
	}
	scopesJSON, _ := json.Marshal(grants)
	globalJSON, _ := json.Marshal(globalCaps)
	var createdAt time.Time
	if err := s.txr.Pool().QueryRow(ctx, `
		INSERT INTO mcp_tokens (id, name, token_prefix, token_hash, space_scopes, global_capabilities, rate_limit_tier, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING created_at
	`, tokenID, name, prefix, hash, scopesJSON, globalJSON, tier, expiresAt).Scan(&createdAt); err != nil {
		return CreatedTokenResponse{}, err
	}
	return CreatedTokenResponse{
		Token: TokenSummary{
			ID:                 tokenID,
			Name:               name,
			TokenPrefix:        prefix,
			SpaceScopes:        grants,
			GlobalCapabilities: globalCaps,
			RateLimitTier:      tier,
			AuthSource:         "manual",
			ExpiresAt:          expiresAt,
			CreatedAt:          createdAt,
			AgentProfile:       buildAgentProfile(tokenID, "", "initials", "", "blue", "", false, nil),
		},
		Plaintext: plaintext,
	}, nil
}

// ListTokens lists all MCP tokens without exposing secrets or hashes.
func (s *Service) ListTokens(ctx context.Context) ([]TokenSummary, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, name, token_prefix, space_scopes, global_capabilities, rate_limit_tier, auth_source, rotated_from_token_id,
		       expires_at, last_used_at, revoked_at, created_at,
		       display_name, avatar_kind, avatar_emoji, avatar_color_token, avatar_blob_hash, profile_locked, profile_updated_at
		FROM mcp_tokens ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TokenSummary, 0)
	for rows.Next() {
		var t TokenSummary
		var scopesRaw, globalRaw []byte
		var dispName, avKind, avEmoji, avColor, avHash string
		var locked bool
		var profUpdated *time.Time
		if err := rows.Scan(&t.ID, &t.Name, &t.TokenPrefix, &scopesRaw, &globalRaw, &t.RateLimitTier, &t.AuthSource, &t.RotatedFromTokenID,
			&t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.CreatedAt,
			&dispName, &avKind, &avEmoji, &avColor, &avHash, &locked, &profUpdated); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(scopesRaw, &t.SpaceScopes)
		if t.SpaceScopes == nil {
			t.SpaceScopes = []SpaceScopeGrant{}
		}
		_ = json.Unmarshal(globalRaw, &t.GlobalCapabilities)
		if t.GlobalCapabilities == nil {
			t.GlobalCapabilities = []string{}
		}
		t.AgentProfile = buildAgentProfile(t.ID, dispName, avKind, avEmoji, avColor, avHash, locked, profUpdated)
		out = append(out, t)
	}
	return out, rows.Err()
}

// RotateToken creates a replacement token with optional 0..24h grace period on the old token.
func (s *Service) RotateToken(ctx context.Context, oldTokenID string, req RotateTokenRequest) (CreatedTokenResponse, error) {
	graceHours := req.GracePeriodHours
	if graceHours < 0 {
		graceHours = 0
	}
	if graceHours > 24 {
		graceHours = 24
	}
	var oldName, oldTier, oldHash string
	var dispName, avKind, avEmoji, avColor, avHash, avMime string
	var profLocked bool
	var profUpdated *time.Time
	var scopesRaw, globalRaw []byte
	var oldExp, oldRev *time.Time
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT name, rate_limit_tier, token_hash, space_scopes, global_capabilities, expires_at, revoked_at,
		       display_name, avatar_kind, avatar_emoji, avatar_color_token, avatar_blob_hash, avatar_mime, profile_locked, profile_updated_at
		FROM mcp_tokens WHERE id = $1
	`, oldTokenID).Scan(&oldName, &oldTier, &oldHash, &scopesRaw, &globalRaw, &oldExp, &oldRev,
		&dispName, &avKind, &avEmoji, &avColor, &avHash, &avMime, &profLocked, &profUpdated)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreatedTokenResponse{}, errs.New(errs.ErrNotFound, "token not found")
	}
	if err != nil {
		return CreatedTokenResponse{}, err
	}
	if oldRev != nil {
		return CreatedTokenResponse{}, errs.New(errs.ErrTokenRevoked, "cannot rotate an already revoked token")
	}
	var grants []SpaceScopeGrant
	_ = json.Unmarshal(scopesRaw, &grants)
	if grants == nil {
		grants = []SpaceScopeGrant{}
	}
	var globalCaps []string
	_ = json.Unmarshal(globalRaw, &globalCaps)
	if globalCaps == nil {
		globalCaps = []string{}
	}
	if len(globalRaw) == 0 {
		globalRaw = []byte("[]")
	}

	plaintext, prefix, newHash, err := generateBearerToken()
	if err != nil {
		return CreatedTokenResponse{}, err
	}
	newID := id.NewULID()
	var createdAt time.Time
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO mcp_tokens (
				id, name, token_prefix, token_hash, space_scopes, global_capabilities, rate_limit_tier, rotated_from_token_id, expires_at,
				display_name, avatar_kind, avatar_emoji, avatar_color_token, avatar_blob_hash, avatar_mime, profile_locked, profile_updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
			RETURNING created_at
		`, newID, oldName, prefix, newHash, scopesRaw, globalRaw, oldTier, oldTokenID, oldExp,
			dispName, avKind, avEmoji, avColor, avHash, avMime, profLocked, profUpdated).Scan(&createdAt); err != nil {
			return err
		}
		if graceHours == 0 {
			if _, err := tx.Exec(ctx, `UPDATE mcp_tokens SET revoked_at = NOW() WHERE id = $1`, oldTokenID); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `DELETE FROM mcp_sessions WHERE token_id = $1`, oldTokenID)
		} else {
			graceExp := time.Now().UTC().Add(time.Duration(graceHours) * time.Hour)
			_, err := tx.Exec(ctx, `
				UPDATE mcp_tokens SET expires_at = LEAST(COALESCE(expires_at, $2), $2) WHERE id = $1
			`, oldTokenID, graceExp)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return CreatedTokenResponse{}, err
	}
	s.cacheMu.Lock()
	delete(s.tokenCache, oldHash)
	s.cacheMu.Unlock()
	if graceHours == 0 {
		s.notifyRevoked(oldTokenID)
	}
	return CreatedTokenResponse{
		Token: TokenSummary{
			ID:                 newID,
			Name:               oldName,
			TokenPrefix:        prefix,
			SpaceScopes:        grants,
			GlobalCapabilities: globalCaps,
			RateLimitTier:      oldTier,
			RotatedFromTokenID: &oldTokenID,
			ExpiresAt:          oldExp,
			CreatedAt:          createdAt,
			AgentProfile:       buildAgentProfile(newID, dispName, avKind, avEmoji, avColor, avHash, profLocked, profUpdated),
		},
		Plaintext: plaintext,
	}, nil
}

// RevokeToken synchronously commits revocation, invalidates cache, removes sessions,
// and triggers live SSE stream disconnects (<= 100ms).
func (s *Service) RevokeToken(ctx context.Context, tokenID string) error {
	var hash string
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			UPDATE mcp_tokens SET revoked_at = COALESCE(revoked_at, NOW())
			WHERE id = $1 RETURNING token_hash
		`, tokenID).Scan(&hash); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "token not found")
			}
			return err
		}
		_, _ = tx.Exec(ctx, `DELETE FROM mcp_sessions WHERE token_id = $1`, tokenID)
		_, _ = tx.Exec(ctx, `UPDATE mcp_oauth_refresh_tokens SET revoked_at = COALESCE(revoked_at, NOW()) WHERE token_id = $1`, tokenID)
		return nil
	})
	if err != nil {
		return err
	}
	s.cacheMu.Lock()
	s.tokenCache[hash] = cachedToken{revoked: true, cachedAt: time.Now()}
	s.cacheMu.Unlock()
	s.notifyRevoked(tokenID)
	return nil
}

// AuthenticateBearer validates a raw Bearer secret against cache/DB and enforces IP rate limits.
func (s *Service) AuthenticateBearer(ctx context.Context, rawBearer, clientIP string) (TokenPrincipal, error) {
	raw := strings.TrimSpace(rawBearer)
	if raw == "" {
		return TokenPrincipal{}, errs.New(errs.ErrUnauthorized, "missing bearer token")
	}
	if _, err := s.checkRateLimit("ip:"+clientIP, defaultIPRPM, time.Minute); err != nil {
		return TokenPrincipal{}, err
	}
	hash := hashToken(raw)

	s.cacheMu.RLock()
	if ct, ok := s.tokenCache[hash]; ok && time.Since(ct.cachedAt) < tokenCacheTTL {
		s.cacheMu.RUnlock()
		if ct.revoked {
			return TokenPrincipal{}, errs.New(errs.ErrTokenRevoked, "token has been revoked")
		}
		if ct.principal.ExpiresAt != nil && time.Now().UTC().After(*ct.principal.ExpiresAt) {
			return TokenPrincipal{}, errs.New(errs.ErrTokenRevoked, "token has expired")
		}
		return ct.principal, nil
	}
	s.cacheMu.RUnlock()

	var p TokenPrincipal
	var scopesRaw, globalRaw []byte
	var revAt *time.Time
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, name, display_name, profile_locked, token_prefix, rate_limit_tier, space_scopes, global_capabilities, expires_at, revoked_at
		FROM mcp_tokens WHERE token_hash = $1
	`, hash).Scan(&p.ID, &p.Name, &p.DisplayName, &p.ProfileLocked, &p.Prefix, &p.RateLimitTier, &scopesRaw, &globalRaw, &p.ExpiresAt, &revAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenPrincipal{}, errs.New(errs.ErrUnauthorized, "invalid bearer token")
	}
	if err != nil {
		return TokenPrincipal{}, err
	}
	if revAt != nil {
		s.cacheMu.Lock()
		s.tokenCache[hash] = cachedToken{revoked: true, cachedAt: time.Now()}
		s.cacheMu.Unlock()
		return TokenPrincipal{}, errs.New(errs.ErrTokenRevoked, "token has been revoked")
	}
	if p.ExpiresAt != nil && time.Now().UTC().After(*p.ExpiresAt) {
		return TokenPrincipal{}, errs.New(errs.ErrTokenRevoked, "token has expired")
	}
	var grants []SpaceScopeGrant
	_ = json.Unmarshal(scopesRaw, &grants)
	p.Scopes = buildScopeMap(grants)
	var globalCaps []string
	_ = json.Unmarshal(globalRaw, &globalCaps)
	p.GlobalCaps = buildGlobalCapMap(globalCaps)

	s.cacheMu.Lock()
	s.tokenCache[hash] = cachedToken{principal: p, cachedAt: time.Now()}
	s.cacheMu.Unlock()

	// Best-effort throttled last_used update
	go func(tokID, ip string) {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		var parsedIP *netip.Addr
		if a, parseErr := netip.ParseAddr(strings.TrimSpace(ip)); parseErr == nil {
			parsedIP = &a
		}
		_, _ = s.txr.Pool().Exec(bgCtx, `UPDATE mcp_tokens SET last_used_at = NOW(), last_used_ip = $2 WHERE id = $1`, tokID, parsedIP)
	}(p.ID, clientIP)

	return p, nil
}

// CreateSession creates a session strongly bound to tokenID.
func (s *Service) CreateSession(ctx context.Context, tokenID, protoVer string, clientInfo json.RawMessage) (string, error) {
	sid := "mcs_" + id.NewULID()
	if len(clientInfo) == 0 {
		clientInfo = json.RawMessage(`{}`)
	}
	if protoVer == "" {
		protoVer = "2025-03-26"
	}
	_, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO mcp_sessions (session_id, token_id, protocol_ver, client_info, expires_at)
		VALUES ($1, $2, $3, $4, NOW() + INTERVAL '24 hours')
	`, sid, tokenID, protoVer, clientInfo)
	return sid, err
}

// ValidateSession verifies session exists, is unexpired, and belongs strictly to tokenID.
// Missing or expired sessions return ErrNotFound (HTTP 404 per MCP Streamable HTTP 2025-03-26)
// so clients discard the stale Mcp-Session-Id and transparently re-initialize; cross-token
// reuse deletes the session and returns ErrUnauthorized (HTTP 401).
func (s *Service) ValidateSession(ctx context.Context, sessionID, tokenID string) error {
	var ownerTok string
	var expiresAt time.Time
	err := s.txr.Pool().QueryRow(ctx, `SELECT token_id, expires_at FROM mcp_sessions WHERE session_id = $1`, sessionID).Scan(&ownerTok, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.New(errs.ErrNotFound, "MCP session not found or expired")
	}
	if err != nil {
		return err
	}
	if ownerTok != tokenID {
		_, _ = s.txr.Pool().Exec(ctx, `DELETE FROM mcp_sessions WHERE session_id = $1`, sessionID)
		return errs.New(errs.ErrUnauthorized, "MCP session does not match token")
	}
	if time.Now().UTC().After(expiresAt) {
		_, _ = s.txr.Pool().Exec(ctx, `DELETE FROM mcp_sessions WHERE session_id = $1`, sessionID)
		return errs.New(errs.ErrNotFound, "MCP session expired")
	}
	_, _ = s.txr.Pool().Exec(ctx, `UPDATE mcp_sessions SET last_active_at = NOW(), expires_at = NOW() + INTERVAL '24 hours' WHERE session_id = $1`, sessionID)
	return nil
}

// DeleteSession removes an MCP session.
func (s *Service) DeleteSession(ctx context.Context, sessionID, tokenID string) {
	_, _ = s.txr.Pool().Exec(ctx, `DELETE FROM mcp_sessions WHERE session_id = $1 AND token_id = $2`, sessionID, tokenID)
}

// CheckOAuthRateLimit enforces per-IP rate limiting on unauthenticated OAuth endpoints (DCR / token).
func (s *Service) CheckOAuthRateLimit(bucket, clientIP string, limit int, window time.Duration) error {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		ip = "unknown"
	}
	_, err := s.checkRateLimit("oauth:"+bucket+":"+ip, limit, window)
	return err
}

func (s *Service) checkRateLimit(key string, limit int, window time.Duration) (int, error) {
	now := time.Now()
	cutoff := now.Add(-window)

	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	if len(s.rateBuckets) >= 4096 {
		staleCutoff := now.Add(-time.Hour)
		for k, times := range s.rateBuckets {
			if len(times) == 0 || !times[len(times)-1].After(staleCutoff) {
				delete(s.rateBuckets, k)
			}
		}
	}
	prev := s.rateBuckets[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= limit {
		retryMS := int(kept[0].Add(window).Sub(now).Milliseconds())
		if retryMS < 100 {
			retryMS = 100
		}
		s.rateBuckets[key] = kept
		return retryMS, errs.WithDetails(errs.ErrRateLimited, "rate limit exceeded", map[string]any{
			"retry_after_ms": retryMS,
		})
	}
	kept = append(kept, now)
	s.rateBuckets[key] = kept
	return 0, nil
}

func tierLimit(base int, tier string) int {
	switch tier {
	case "restricted":
		if base/2 < 1 {
			return 1
		}
		return base / 2
	case "elevated":
		return base * 2
	default:
		return base
	}
}

// OnSpaceTrashedTx strips the trashed space from all mcp_tokens.space_scopes and drops cached entries.
func (s *Service) OnSpaceTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	rows, err := tx.Query(ctx, `SELECT id, token_hash, space_scopes FROM mcp_tokens WHERE revoked_at IS NULL`)
	if err != nil {
		return err
	}
	type upd struct {
		id, hash string
		raw      []byte
	}
	updates := make([]upd, 0)
	for rows.Next() {
		var tid, hash string
		var scopesRaw []byte
		if err := rows.Scan(&tid, &hash, &scopesRaw); err != nil {
			rows.Close()
			return err
		}
		var grants []SpaceScopeGrant
		_ = json.Unmarshal(scopesRaw, &grants)
		filtered := make([]SpaceScopeGrant, 0, len(grants))
		changed := false
		for _, g := range grants {
			if g.SpaceID == spaceID {
				changed = true
				continue
			}
			filtered = append(filtered, g)
		}
		if changed {
			b, _ := json.Marshal(filtered)
			updates = append(updates, upd{id: tid, hash: hash, raw: b})
		}
	}
	rows.Close()
	for _, u := range updates {
		if _, err := tx.Exec(ctx, `UPDATE mcp_tokens SET space_scopes = $2 WHERE id = $1`, u.id, u.raw); err != nil {
			return err
		}
		s.cacheMu.Lock()
		delete(s.tokenCache, u.hash)
		s.cacheMu.Unlock()
	}
	return nil
}

// ListAuditLogs queries mcp_audit_logs with optional filters.
func (s *Service) ListAuditLogs(ctx context.Context, tokenID, spaceID, toolName string, limit int) ([]AuditLogItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT l.id, l.occurred_at, l.token_id, l.token_prefix, l.token_name, l.session_id, l.tool_name,
		       l.target_space_id, l.target_node_id, l.idempotency_key, l.args_redacted_summary,
		       l.outcome, l.error_code, l.revision_before, l.revision_after, l.latency_ms,
		       t.id, COALESCE(t.display_name, ''), COALESCE(t.avatar_kind, 'initials'), COALESCE(t.avatar_emoji, ''),
		       COALESCE(t.avatar_color_token, 'blue'), COALESCE(t.avatar_blob_hash, ''), COALESCE(t.profile_locked, FALSE), t.profile_updated_at
		FROM mcp_audit_logs l
		LEFT JOIN mcp_tokens t ON t.id = l.token_id
		WHERE ($1 = '' OR l.token_id = $1)
		  AND ($2 = '' OR l.target_space_id = $2)
		  AND ($3 = '' OR l.tool_name = $3)
		ORDER BY l.occurred_at DESC
		LIMIT $4
	`, tokenID, spaceID, toolName, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AuditLogItem, 0)
	for rows.Next() {
		var it AuditLogItem
		var joinedTokID *string
		var dispName, avKind, avEmoji, avColor, avHash string
		var locked bool
		var profUpdated *time.Time
		if err := rows.Scan(
			&it.ID, &it.OccurredAt, &it.TokenID, &it.TokenPrefix, &it.TokenName, &it.SessionID,
			&it.ToolName, &it.TargetSpaceID, &it.TargetNodeID, &it.IdempotencyKey, &it.ArgsSummary,
			&it.Outcome, &it.ErrorCode, &it.RevisionBefore, &it.RevisionAfter, &it.LatencyMS,
			&joinedTokID, &dispName, &avKind, &avEmoji, &avColor, &avHash, &locked, &profUpdated,
		); err != nil {
			return nil, err
		}
		if joinedTokID != nil && *joinedTokID != "" {
			prof := buildAgentProfile(*joinedTokID, dispName, avKind, avEmoji, avColor, avHash, locked, profUpdated)
			it.AgentProfile = &prof
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
