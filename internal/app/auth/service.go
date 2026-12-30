package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

const (
	SessionTTL         = 7 * 24 * time.Hour
	MaxLoginFailures   = 10
	LoginFailureWindow = 15 * time.Minute
	maxLimiterEntries  = 2048
)

// dummyPasswordHash matches security.HashPassword parameters (m=64MiB,t=2,p=1)
// so unknown-email login attempts consume equivalent Argon2id CPU time (anti-enumeration).
const dummyPasswordHash = "$argon2id$v=19$m=65536,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// UserSummary identifies the authenticated owner.
type UserSummary struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

// SessionInfo represents an active authenticated owner session.
type SessionInfo struct {
	SessionID   string      `json:"-"`
	RawToken    string      `json:"-"`
	MFARequired bool        `json:"mfa_required"`
	ExpiresAt   time.Time   `json:"expires_at"`
	CSRFToken   string      `json:"csrf_token"`
	User        UserSummary `json:"user"`
}

// SetupRequest creates the initial owner account and default Personal space.
type SetupRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

// LoginRequest authenticates the owner.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginBucket struct {
	failures []time.Time
}

// Service manages single-owner identity, sessions, stateless CSRF tokens, and login rate limiting.
type Service struct {
	txr     *postgres.TxRunner
	keys    *security.KeyRing
	mu      sync.Mutex
	limiter map[string]*loginBucket
}

// NewService constructs the auth application service.
func NewService(txr *postgres.TxRunner, keys *security.KeyRing) *Service {
	return &Service{
		txr:     txr,
		keys:    keys,
		limiter: make(map[string]*loginBucket),
	}
}

// KeyRing returns the underlying security KeyRing used for stateless HMAC tokens.
func (s *Service) KeyRing() *security.KeyRing {
	return s.keys
}

// Status reports whether the initial owner account has been created.
func (s *Service) Status(ctx context.Context) (bool, error) {
	var exists bool
	err := s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users)`).Scan(&exists)
	return exists, err
}

// Setup performs atomic first-run owner creation and initializes the default Personal space.
func (s *Service) Setup(ctx context.Context, req SetupRequest, userAgent, clientIP string) (SessionInfo, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	displayName := strings.TrimSpace(req.DisplayName)
	if !strings.Contains(email, "@") || len(email) > 255 {
		return SessionInfo{}, errs.New(errs.ErrValidationFailed, "valid email is required")
	}
	if displayName == "" || len([]rune(displayName)) > 80 {
		return SessionInfo{}, errs.New(errs.ErrValidationFailed, "display_name must be 1..80 characters")
	}
	if len(req.Password) < 8 || len(req.Password) > 128 {
		return SessionInfo{}, errs.New(errs.ErrValidationFailed, "password must be 8..128 characters")
	}

	pwHash, err := security.HashPassword(req.Password)
	if err != nil {
		return SessionInfo{}, err
	}
	rawToken, err := security.NewOpaqueToken()
	if err != nil {
		return SessionInfo{}, err
	}
	tokenHash := security.SHA256Hex(rawToken)
	userID := id.NewULID()
	sessionID := id.NewULID()
	spaceID := id.NewULID()
	expiresAt := time.Now().UTC().Add(SessionTTL)
	ipPtr := parseClientIP(clientIP)

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireAuthSetupLock(ctx, tx); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return errs.New(errs.ErrPolicyVersionConflict, "owner account is already initialized")
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, display_name, password_hash, role)
			VALUES ($1, $2, $3, $4, 'owner')
		`, userID, email, displayName, pwHash); err != nil {
			return err
		}

		// Initialize default Personal space under strict_private policy (explicit JSON aligned with DefaultPolicy).
		defaultPolJSON, _ := json.Marshal(space.DefaultPolicy(space.PresetStrictPrivate))
		if _, err := tx.Exec(ctx, `
			INSERT INTO spaces (id, slug, name, description, sort_order, policy_preset, egress_policy, enabled_modules)
			VALUES ($1, 'personal', 'Personal', 'Default private workspace', 'a0', $2, $3, '{"lifecycle": false}'::jsonb)
		`, spaceID, string(space.PresetStrictPrivate), defaultPolJSON); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO owner_sessions (id, user_id, token_hash, mfa_verified, user_agent, client_ip, expires_at)
			VALUES ($1, $2, $3, TRUE, $4, $5, $6)
		`, sessionID, userID, tokenHash, truncate(userAgent, 255), ipPtr, expiresAt); err != nil {
			return err
		}

		return writeAudit(ctx, tx, "setup_completed", "owner", userID, ipPtr, userAgent, &spaceID, &userID, "allowed")
	})
	if err != nil {
		return SessionInfo{}, err
	}

	return SessionInfo{
		SessionID:   sessionID,
		RawToken:    rawToken,
		MFARequired: false,
		ExpiresAt:   expiresAt,
		CSRFToken:   s.keys.CSRFToken(sessionID),
		User: UserSummary{
			ID:          userID,
			Email:       email,
			DisplayName: displayName,
		},
	}, nil
}

// Login verifies owner credentials with per-IP sliding-window rate limiting.
func (s *Service) Login(ctx context.Context, req LoginRequest, userAgent, clientIP string) (SessionInfo, error) {
	ipKey := strings.TrimSpace(clientIP)
	if ipKey == "" {
		ipKey = "unknown"
	}
	if s.isRateLimited(ipKey) {
		return SessionInfo{}, errs.New(errs.ErrRateLimited, "too many failed login attempts; retry later")
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	ipPtr := parseClientIP(clientIP)

	var user UserSummary
	var pwHash string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, email, display_name, password_hash FROM users WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &user.DisplayName, &pwHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_, _ = security.VerifyPassword(req.Password, dummyPasswordHash)
			s.recordFailure(ipKey)
			_ = s.auditOutsideTx(ctx, "login_failed", "owner", email, ipPtr, userAgent, nil, "failed")
			return SessionInfo{}, errs.New(errs.ErrUnauthorized, "invalid email or password")
		}
		return SessionInfo{}, err
	}

	ok, verErr := security.VerifyPassword(req.Password, pwHash)
	if verErr != nil || !ok {
		s.recordFailure(ipKey)
		_ = s.auditOutsideTx(ctx, "login_failed", "owner", user.ID, ipPtr, userAgent, &user.ID, "failed")
		return SessionInfo{}, errs.New(errs.ErrUnauthorized, "invalid email or password")
	}

	s.clearFailures(ipKey)
	rawToken, err := security.NewOpaqueToken()
	if err != nil {
		return SessionInfo{}, err
	}
	sessionID := id.NewULID()
	expiresAt := time.Now().UTC().Add(SessionTTL)

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO owner_sessions (id, user_id, token_hash, mfa_verified, user_agent, client_ip, expires_at)
			VALUES ($1, $2, $3, TRUE, $4, $5, $6)
		`, sessionID, user.ID, security.SHA256Hex(rawToken), truncate(userAgent, 255), ipPtr, expiresAt); err != nil {
			return err
		}
		return writeAudit(ctx, tx, "login_success", "owner", user.ID, ipPtr, userAgent, nil, &sessionID, "allowed")
	})
	if err != nil {
		return SessionInfo{}, err
	}

	return SessionInfo{
		SessionID:   sessionID,
		RawToken:    rawToken,
		MFARequired: false,
		ExpiresAt:   expiresAt,
		CSRFToken:   s.keys.CSRFToken(sessionID),
		User:        user,
	}, nil
}

// LoginOwnerOIDC creates an authenticated owner session after successful OIDC 1.0 ID token verification.
// Fails cleanly if the single-owner workspace has not been initialized yet.
func (s *Service) LoginOwnerOIDC(ctx context.Context, sub, email, userAgent, clientIP string) (SessionInfo, error) {
	sub = strings.TrimSpace(sub)
	email = strings.ToLower(strings.TrimSpace(email))
	if sub == "" {
		return SessionInfo{}, errs.New(errs.ErrUnauthorized, "missing OIDC subject claim")
	}

	ipKey := strings.TrimSpace(clientIP)
	if ipKey == "" {
		ipKey = "unknown"
	}
	ipPtr := parseClientIP(clientIP)

	rawToken, err := security.NewOpaqueToken()
	if err != nil {
		return SessionInfo{}, err
	}
	sessionID := id.NewULID()
	expiresAt := time.Now().UTC().Add(SessionTTL)
	detailsBytes, _ := json.Marshal(map[string]string{
		"auth_method": "oidc",
		"oidc_sub":    truncate(sub, 128),
		"oidc_email":  truncate(email, 255),
	})

	var user UserSummary
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if qErr := tx.QueryRow(ctx, `
			SELECT id, email, display_name
			FROM users
			WHERE role = 'owner'
			ORDER BY CASE WHEN $1 <> '' AND LOWER(email) = LOWER($1) THEN 0 ELSE 1 END, created_at ASC
			LIMIT 1
		`, email).Scan(&user.ID, &user.Email, &user.DisplayName); qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return errs.New(errs.ErrForbidden, "owner account is not initialized")
			}
			return qErr
		}

		if _, execErr := tx.Exec(ctx, `
			INSERT INTO owner_sessions (id, user_id, token_hash, mfa_verified, user_agent, client_ip, expires_at)
			VALUES ($1, $2, $3, TRUE, $4, $5, $6)
		`, sessionID, user.ID, security.SHA256Hex(rawToken), truncate(userAgent, 255), ipPtr, expiresAt); execErr != nil {
			return execErr
		}
		return writeAuditDetails(ctx, tx, "login_success", "owner", user.ID, ipPtr, userAgent, nil, &sessionID, "allowed", detailsBytes)
	})
	if err != nil {
		return SessionInfo{}, err
	}

	s.clearFailures(ipKey)
	return SessionInfo{
		SessionID:   sessionID,
		RawToken:    rawToken,
		MFARequired: false,
		ExpiresAt:   expiresAt,
		CSRFToken:   s.keys.CSRFToken(sessionID),
		User:        user,
	}, nil
}

// AuthenticateSession verifies an opaque session token against active DB sessions.
func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (SessionInfo, error) {
	if strings.TrimSpace(rawToken) == "" {
		return SessionInfo{}, errs.New(errs.ErrUnauthorized, "authentication required")
	}
	hash := security.SHA256Hex(rawToken)
	var sess SessionInfo
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT s.id, s.expires_at, u.id, u.email, u.display_name
		FROM owner_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > NOW()
	`, hash).Scan(&sess.SessionID, &sess.ExpiresAt, &sess.User.ID, &sess.User.Email, &sess.User.DisplayName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SessionInfo{}, errs.New(errs.ErrUnauthorized, "invalid or expired session")
		}
		return SessionInfo{}, err
	}
	sess.RawToken = rawToken
	sess.CSRFToken = s.keys.CSRFToken(sess.SessionID)
	_, _ = s.txr.Pool().Exec(ctx, `UPDATE owner_sessions SET last_seen_at = NOW() WHERE id = $1`, sess.SessionID)
	return sess, nil
}

// VerifyCSRF checks a request's X-Budde-CSRF header against the session's stateless HMAC token.
func (s *Service) VerifyCSRF(sessionID, token string) bool {
	return s.keys.VerifyCSRFToken(sessionID, token)
}

// Logout revokes the active session.
func (s *Service) Logout(ctx context.Context, sessionID, userID, userAgent, clientIP string) error {
	ipPtr := parseClientIP(clientIP)
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE owner_sessions SET revoked_at = NOW() WHERE id = $1`, sessionID); err != nil {
			return err
		}
		return writeAudit(ctx, tx, "logout", "owner", userID, ipPtr, userAgent, nil, &sessionID, "allowed")
	})
}

// InitUser is invoked by CLI `budde user init` to create the initial owner account.
func (s *Service) InitUser(ctx context.Context, email, displayName, password string) (UserSummary, error) {
	sess, err := s.Setup(ctx, SetupRequest{
		Email:       email,
		DisplayName: displayName,
		Password:    password,
	}, "budde-cli", "127.0.0.1")
	if err != nil {
		return UserSummary{}, err
	}
	return sess.User, nil
}

// ResetPassword updates the owner password and revokes all active sessions.
func (s *Service) ResetPassword(ctx context.Context, email, newPassword string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(newPassword) < 8 || len(newPassword) > 128 {
		return errs.New(errs.ErrValidationFailed, "password must be 8..128 characters")
	}
	pwHash, err := security.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx, `
			UPDATE users SET password_hash = $2, updated_at = NOW()
			WHERE email = $1
			RETURNING id
		`, email, pwHash).Scan(&userID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "owner account not found")
			}
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE owner_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL
		`, userID); err != nil {
			return err
		}
		return writeAudit(ctx, tx, "password_reset_cli", "system", "cli", nil, "budde-cli", nil, &userID, "allowed")
	})
}

func (s *Service) isRateLimited(ipKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.limiter[ipKey]
	if !ok {
		return false
	}
	cutoff := time.Now().Add(-LoginFailureWindow)
	pruned := b.failures[:0]
	for _, ts := range b.failures {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	b.failures = pruned
	return len(b.failures) >= MaxLoginFailures
}

func (s *Service) recordFailure(ipKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.limiter) >= maxLimiterEntries {
		cutoff := now.Add(-LoginFailureWindow)
		for k, bucket := range s.limiter {
			kept := bucket.failures[:0]
			for _, ts := range bucket.failures {
				if ts.After(cutoff) {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(s.limiter, k)
			} else {
				bucket.failures = kept
			}
		}
	}
	b, ok := s.limiter[ipKey]
	if !ok {
		b = &loginBucket{}
		s.limiter[ipKey] = b
	}
	b.failures = append(b.failures, now)
}

func (s *Service) clearFailures(ipKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.limiter, ipKey)
}

func (s *Service) auditOutsideTx(ctx context.Context, eventType, actorType, actorID string, ip *netip.Addr, ua string, targetEntity *string, outcome string) error {
	_, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, client_ip, user_agent, target_entity_id, outcome)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, id.NewULID(), eventType, actorType, actorID, ip, truncate(ua, 255), targetEntity, outcome)
	return err
}

func writeAudit(ctx context.Context, tx pgx.Tx, eventType, actorType, actorID string, ip *netip.Addr, ua string, targetSpace, targetEntity *string, outcome string) error {
	return writeAuditDetails(ctx, tx, eventType, actorType, actorID, ip, ua, targetSpace, targetEntity, outcome, []byte("{}"))
}

func writeAuditDetails(ctx context.Context, tx pgx.Tx, eventType, actorType, actorID string, ip *netip.Addr, ua string, targetSpace, targetEntity *string, outcome string, detailsJSON []byte) error {
	if len(detailsJSON) == 0 {
		detailsJSON = []byte("{}")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, client_ip, user_agent, target_space_id, target_entity_id, outcome, details_json)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb)
	`, id.NewULID(), eventType, actorType, truncate(actorID, 64), ip, truncate(ua, 255), targetSpace, targetEntity, outcome, string(detailsJSON))
	return err
}

func parseClientIP(raw string) *netip.Addr {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	unmapped := addr.Unmap()
	return &unmapped
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
