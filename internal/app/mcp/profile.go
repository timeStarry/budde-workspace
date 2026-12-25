package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	MaxAgentAvatarBytes     = 256 * 1024
	MaxAgentAvatarBase64Len = 360 * 1024
	MaxAgentDisplayNameRune = 32
	MaxAgentEmojiRune       = 8
)

var allowedAgentColorTokens = map[string]bool{
	"blue":   true,
	"teal":   true,
	"green":  true,
	"amber":  true,
	"orange": true,
	"rose":   true,
	"purple": true,
	"slate":  true,
}

var reservedAgentDisplayNames = map[string]bool{
	"owner":         true,
	"admin":         true,
	"administrator": true,
	"system":        true,
	"budde":         true,
	"所有者":           true,
	"管理员":           true,
	"系统":            true,
}

func agentAvatarBlobKey(sha256Hex, ext string) string {
	return fmt.Sprintf("avatars/mcp/%s.%s", sha256Hex, ext)
}

func buildAgentProfile(tokenID, displayName, kind, emoji, color, blobHash string, locked bool, updatedAt *time.Time) AgentProfile {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k != "emoji" && k != "image" {
		k = "initials"
	}
	c := strings.ToLower(strings.TrimSpace(color))
	if !allowedAgentColorTokens[c] {
		c = "blue"
	}
	p := AgentProfile{
		DisplayName:   strings.TrimSpace(displayName),
		AvatarKind:    k,
		AvatarEmoji:   strings.TrimSpace(emoji),
		ColorToken:    c,
		ProfileLocked: locked,
		UpdatedAt:     updatedAt,
	}
	if k == "image" && blobHash != "" && tokenID != "" {
		ver := blobHash
		if len(ver) > 12 {
			ver = ver[:12]
		}
		p.AvatarURL = fmt.Sprintf("/api/v1/mcp/tokens/%s/avatar?v=%s", tokenID, ver)
	}
	if k != "emoji" {
		p.AvatarEmoji = ""
	}
	return p
}

func validateDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", nil
	}
	if utf8.RuneCountInString(name) > MaxAgentDisplayNameRune {
		return "", errs.New(errs.ErrValidationFailed, "display_name must be at most 32 characters")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", errs.New(errs.ErrValidationFailed, "display_name contains disallowed control characters")
		}
	}
	if reservedAgentDisplayNames[strings.ToLower(name)] {
		return "", errs.New(errs.ErrValidationFailed, "display_name is reserved and cannot impersonate system or owner roles")
	}
	return name, nil
}

func validateAvatarEmoji(raw string) (string, error) {
	emoji := strings.TrimSpace(raw)
	if emoji == "" {
		return "", nil
	}
	if utf8.RuneCountInString(emoji) > MaxAgentEmojiRune {
		return "", errs.New(errs.ErrValidationFailed, "avatar_emoji must be 1..8 characters")
	}
	for _, r := range emoji {
		if r < 0x20 || r == 0x7f || r == '<' || r == '>' || r == '"' || r == '\'' {
			return "", errs.New(errs.ErrValidationFailed, "avatar_emoji contains disallowed characters")
		}
	}
	return emoji, nil
}

func validateAgentColorToken(raw string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(raw))
	if !allowedAgentColorTokens[c] {
		return "", errs.New(errs.ErrValidationFailed, "avatar_color_token must be one of blue, teal, green, amber, orange, rose, purple, slate")
	}
	return c, nil
}

func mimeToAvatarExt(mimeType string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png":
		return "png", true
	case "image/jpeg":
		return "jpg", true
	case "image/webp":
		return "webp", true
	default:
		return "", false
	}
}

func validateAndDetectRasterAvatar(data []byte) (mimeType, ext, sha256Hex string, err error) {
	if len(data) == 0 || len(data) > MaxAgentAvatarBytes {
		return "", "", "", errs.New(errs.ErrValidationFailed, "avatar must be a valid PNG, JPEG, or WebP image (max 256 KiB; SVG is not allowed)")
	}
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		mimeType, ext = "image/png", "png"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		mimeType, ext = "image/jpeg", "jpg"
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		mimeType, ext = "image/webp", "webp"
	default:
		return "", "", "", errs.New(errs.ErrValidationFailed, "avatar must be a valid PNG, JPEG, or WebP image (max 256 KiB; SVG is not allowed)")
	}
	sum := sha256.Sum256(data)
	return mimeType, ext, hex.EncodeToString(sum[:]), nil
}

func decodeAvatarBase64(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errs.New(errs.ErrValidationFailed, "avatar_base64 is empty")
	}
	if strings.HasPrefix(strings.ToLower(s), "data:") {
		idx := strings.IndexByte(s, ',')
		if idx < 0 {
			return nil, errs.New(errs.ErrValidationFailed, "invalid avatar data URL")
		}
		meta := strings.ToLower(s[:idx])
		if strings.Contains(meta, "svg") {
			return nil, errs.New(errs.ErrValidationFailed, "avatar must be a valid PNG, JPEG, or WebP image (max 256 KiB; SVG is not allowed)")
		}
		s = strings.TrimSpace(s[idx+1:])
	}
	if len(s) > MaxAgentAvatarBase64Len {
		return nil, errs.New(errs.ErrValidationFailed, "avatar exceeds 256 KiB limit")
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(s)
	}
	if err != nil {
		return nil, errs.New(errs.ErrValidationFailed, "avatar_base64 is not valid base64")
	}
	return data, nil
}

// GetTokenSummary loads a single MCP token summary without secrets or hashes.
func (s *Service) GetTokenSummary(ctx context.Context, tokenID string) (TokenSummary, error) {
	var t TokenSummary
	var scopesRaw, globalRaw []byte
	var dispName, avKind, avEmoji, avColor, avHash string
	var locked bool
	var profUpdated *time.Time
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, name, token_prefix, space_scopes, global_capabilities, rate_limit_tier, rotated_from_token_id,
		       expires_at, last_used_at, revoked_at, created_at,
		       display_name, avatar_kind, avatar_emoji, avatar_color_token, avatar_blob_hash, profile_locked, profile_updated_at
		FROM mcp_tokens WHERE id = $1
	`, tokenID).Scan(
		&t.ID, &t.Name, &t.TokenPrefix, &scopesRaw, &globalRaw, &t.RateLimitTier, &t.RotatedFromTokenID,
		&t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.CreatedAt,
		&dispName, &avKind, &avEmoji, &avColor, &avHash, &locked, &profUpdated,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, errs.New(errs.ErrNotFound, "token not found")
	}
	if err != nil {
		return t, err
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
	return t, nil
}

// UpdateTokenProfile updates a token's AgentProfile via Owner control plane (byOwner=true)
// or MCP self-service (byOwner=false, enforcing profile_locked).
func (s *Service) UpdateTokenProfile(ctx context.Context, tokenID string, req UpdateAgentProfileRequest, byOwner bool) (TokenSummary, error) {
	var dispName, avKind, avEmoji, avColor, avHash, avMime string
	var locked bool
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT display_name, avatar_kind, avatar_emoji, avatar_color_token, avatar_blob_hash, avatar_mime, profile_locked
		FROM mcp_tokens WHERE id = $1
	`, tokenID).Scan(&dispName, &avKind, &avEmoji, &avColor, &avHash, &avMime, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenSummary{}, errs.New(errs.ErrNotFound, "token not found")
	}
	if err != nil {
		return TokenSummary{}, err
	}
	if !byOwner && locked {
		return TokenSummary{}, errs.New(errs.ErrTokenScopeDenied, "agent profile is locked by workspace owner")
	}

	if req.DisplayName != nil {
		v, vErr := validateDisplayName(*req.DisplayName)
		if vErr != nil {
			return TokenSummary{}, vErr
		}
		dispName = v
	}
	if req.ColorToken != nil {
		c, cErr := validateAgentColorToken(*req.ColorToken)
		if cErr != nil {
			return TokenSummary{}, cErr
		}
		avColor = c
	}

	if req.ClearAvatar {
		avKind = "initials"
		avEmoji = ""
		avHash = ""
		avMime = ""
	}

	if req.AvatarBase64 != nil && strings.TrimSpace(*req.AvatarBase64) != "" {
		if s.blobs == nil {
			return TokenSummary{}, errors.New("avatar blob store is not configured")
		}
		rawBytes, dErr := decodeAvatarBase64(*req.AvatarBase64)
		if dErr != nil {
			return TokenSummary{}, dErr
		}
		mimeType, ext, hash, vErr := validateAndDetectRasterAvatar(rawBytes)
		if vErr != nil {
			return TokenSummary{}, vErr
		}
		if err := s.blobs.Put(ctx, agentAvatarBlobKey(hash, ext), rawBytes); err != nil {
			return TokenSummary{}, err
		}
		avKind = "image"
		avHash = hash
		avMime = mimeType
		avEmoji = ""
	} else if req.AvatarEmoji != nil {
		em, eErr := validateAvatarEmoji(*req.AvatarEmoji)
		if eErr != nil {
			return TokenSummary{}, eErr
		}
		avEmoji = em
		if em != "" && req.AvatarKind == nil {
			avKind = "emoji"
		}
	}

	if req.AvatarKind != nil {
		k := strings.ToLower(strings.TrimSpace(*req.AvatarKind))
		if k != "initials" && k != "emoji" && k != "image" {
			return TokenSummary{}, errs.New(errs.ErrValidationFailed, "avatar_kind must be initials, emoji, or image")
		}
		if k == "image" && avHash == "" {
			return TokenSummary{}, errs.New(errs.ErrValidationFailed, "avatar_kind=image requires an uploaded avatar image")
		}
		if k == "emoji" && avEmoji == "" {
			return TokenSummary{}, errs.New(errs.ErrValidationFailed, "avatar_kind=emoji requires a non-empty avatar_emoji")
		}
		avKind = k
		if k != "emoji" {
			avEmoji = ""
		}
	}

	if byOwner && req.ProfileLocked != nil {
		locked = *req.ProfileLocked
	}

	if _, err := s.txr.Pool().Exec(ctx, `
		UPDATE mcp_tokens
		SET display_name = $2,
		    avatar_kind = $3,
		    avatar_emoji = $4,
		    avatar_color_token = $5,
		    avatar_blob_hash = $6,
		    avatar_mime = $7,
		    profile_locked = $8,
		    profile_updated_at = NOW()
		WHERE id = $1
	`, tokenID, dispName, avKind, avEmoji, avColor, avHash, avMime, locked); err != nil {
		return TokenSummary{}, err
	}
	s.evictTokenCacheByID(tokenID)
	return s.GetTokenSummary(ctx, tokenID)
}

// UploadTokenAvatarBytes stores a validated PNG/JPEG/WebP avatar via the Owner control plane.
func (s *Service) UploadTokenAvatarBytes(ctx context.Context, tokenID string, data []byte) (TokenSummary, error) {
	if s.blobs == nil {
		return TokenSummary{}, errors.New("avatar blob store is not configured")
	}
	var exists bool
	if err := s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mcp_tokens WHERE id = $1)`, tokenID).Scan(&exists); err != nil {
		return TokenSummary{}, err
	}
	if !exists {
		return TokenSummary{}, errs.New(errs.ErrNotFound, "token not found")
	}
	mimeType, ext, hash, err := validateAndDetectRasterAvatar(data)
	if err != nil {
		return TokenSummary{}, err
	}
	if err := s.blobs.Put(ctx, agentAvatarBlobKey(hash, ext), data); err != nil {
		return TokenSummary{}, err
	}
	if _, err := s.txr.Pool().Exec(ctx, `
		UPDATE mcp_tokens
		SET avatar_kind = 'image',
		    avatar_blob_hash = $2,
		    avatar_mime = $3,
		    avatar_emoji = '',
		    profile_updated_at = NOW()
		WHERE id = $1
	`, tokenID, hash, mimeType); err != nil {
		return TokenSummary{}, err
	}
	s.evictTokenCacheByID(tokenID)
	return s.GetTokenSummary(ctx, tokenID)
}

// ClearTokenAvatar removes a token's custom image/emoji avatar and reverts to initials.
func (s *Service) ClearTokenAvatar(ctx context.Context, tokenID string) (TokenSummary, error) {
	tag, err := s.txr.Pool().Exec(ctx, `
		UPDATE mcp_tokens
		SET avatar_kind = 'initials',
		    avatar_blob_hash = '',
		    avatar_mime = '',
		    avatar_emoji = '',
		    profile_updated_at = NOW()
		WHERE id = $1
	`, tokenID)
	if err != nil {
		return TokenSummary{}, err
	}
	if tag.RowsAffected() == 0 {
		return TokenSummary{}, errs.New(errs.ErrNotFound, "token not found")
	}
	s.evictTokenCacheByID(tokenID)
	return s.GetTokenSummary(ctx, tokenID)
}

// OpenTokenAvatar opens the stored raster avatar blob for authenticated serving.
func (s *Service) OpenTokenAvatar(ctx context.Context, tokenID string) (*AvatarFile, error) {
	if s.blobs == nil {
		return nil, errs.New(errs.ErrNotFound, "avatar store unavailable")
	}
	var avKind, avHash, avMime string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT avatar_kind, avatar_blob_hash, avatar_mime FROM mcp_tokens WHERE id = $1
	`, tokenID).Scan(&avKind, &avHash, &avMime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.New(errs.ErrNotFound, "avatar not found")
	}
	if err != nil {
		return nil, err
	}
	if avKind != "image" || avHash == "" {
		return nil, errs.New(errs.ErrNotFound, "avatar not found")
	}
	ext, ok := mimeToAvatarExt(avMime)
	if !ok {
		return nil, errs.New(errs.ErrNotFound, "avatar not found")
	}
	f, info, err := s.blobs.Open(ctx, agentAvatarBlobKey(avHash, ext))
	if err != nil {
		return nil, errs.New(errs.ErrNotFound, "avatar not found")
	}
	return &AvatarFile{File: f, Info: info, MIMEType: avMime, Hash: avHash}, nil
}

func (s *Service) loadTokenProfiles(ctx context.Context, tokenIDs []string) (map[string]AgentProfile, error) {
	out := make(map[string]AgentProfile)
	seen := map[string]bool{}
	unique := make([]string, 0, len(tokenIDs))
	for _, tid := range tokenIDs {
		t := strings.TrimSpace(tid)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		unique = append(unique, t)
	}
	if len(unique) == 0 {
		return out, nil
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, display_name, avatar_kind, avatar_emoji, avatar_color_token, avatar_blob_hash, profile_locked, profile_updated_at
		FROM mcp_tokens WHERE id = ANY($1)
	`, unique)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid, dispName, avKind, avEmoji, avColor, avHash string
		var locked bool
		var updated *time.Time
		if err := rows.Scan(&tid, &dispName, &avKind, &avEmoji, &avColor, &avHash, &locked, &updated); err != nil {
			return out, err
		}
		out[tid] = buildAgentProfile(tid, dispName, avKind, avEmoji, avColor, avHash, locked, updated)
	}
	return out, rows.Err()
}

func (s *Service) toolGetAgentProfile(ctx context.Context, p TokenPrincipal) (any, error) {
	tok, err := s.GetTokenSummary(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"token_id":      tok.ID,
		"token_name":    tok.Name,
		"token_prefix":  tok.TokenPrefix,
		"agent_profile": tok.AgentProfile,
	}, nil
}

func (s *Service) toolUpdateAgentProfile(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var req UpdateAgentProfileRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errs.New(errs.ErrValidationFailed, "invalid update_agent_profile arguments")
	}
	// Agents can never modify profile_locked.
	req.ProfileLocked = nil
	tok, err := s.UpdateTokenProfile(ctx, p.ID, req, false)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"token_id":      tok.ID,
		"token_name":    tok.Name,
		"token_prefix":  tok.TokenPrefix,
		"agent_profile": tok.AgentProfile,
	}, nil
}
