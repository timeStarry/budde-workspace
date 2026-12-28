package mcp

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	secretapp "github.com/timeStarry/budde-workspace/internal/app/secret"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/collab"
	"github.com/timeStarry/budde-workspace/internal/domain/revision"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

// SpaceScopeGrant declares granted capabilities for a single Space.
type SpaceScopeGrant struct {
	SpaceID      string   `json:"space_id"`
	Capabilities []string `json:"capabilities"` // read | write | lifecycle | share | publish | space_admin
}

// AgentProfile stores token-bound display identity for distinguishing multiple MCP Agents.
type AgentProfile struct {
	DisplayName   string     `json:"display_name"`
	AvatarKind    string     `json:"avatar_kind"` // initials | emoji | image
	AvatarEmoji   string     `json:"avatar_emoji,omitempty"`
	ColorToken    string     `json:"avatar_color_token"`
	AvatarURL     string     `json:"avatar_url,omitempty"`
	ProfileLocked bool       `json:"profile_locked"`
	UpdatedAt     *time.Time `json:"profile_updated_at,omitempty"`
}

// UpdateAgentProfileRequest updates an MCP token's AgentProfile (self-service or Owner control plane).
type UpdateAgentProfileRequest struct {
	DisplayName   *string `json:"display_name"`
	AvatarKind    *string `json:"avatar_kind"`
	AvatarEmoji   *string `json:"avatar_emoji"`
	ColorToken    *string `json:"avatar_color_token"`
	AvatarBase64  *string `json:"avatar_base64"`
	ClearAvatar   bool    `json:"clear_avatar"`
	ProfileLocked *bool   `json:"profile_locked"` // Owner control-plane only; ignored by MCP self-service
}

// AvatarFile holds an opened raster avatar blob ready for streaming.
type AvatarFile struct {
	File     *os.File
	Info     os.FileInfo
	MIMEType string
	Hash     string
}

// TokenPrincipal identifies an authenticated MCP bearer token.
type TokenPrincipal struct {
	ID            string
	Name          string
	DisplayName   string
	ProfileLocked bool
	Prefix        string
	RateLimitTier string
	Scopes        map[string]map[string]bool // space_id -> capability -> true
	GlobalCaps    map[string]bool            // workspace-level capabilities (e.g. space_admin)
	ExpiresAt     *time.Time
}

// HasRead returns true if the token holds read capability on spaceID.
func (p TokenPrincipal) HasRead(spaceID string) bool {
	if caps, ok := p.Scopes[spaceID]; ok {
		return caps["read"]
	}
	return false
}

// HasCap returns true if the token holds the given capability on spaceID.
func (p TokenPrincipal) HasCap(spaceID, cap string) bool {
	if caps, ok := p.Scopes[spaceID]; ok {
		return caps[cap]
	}
	return false
}

// HasGlobalCap returns true if the token holds the given workspace-level capability.
func (p TokenPrincipal) HasGlobalCap(cap string) bool {
	return p.GlobalCaps != nil && p.GlobalCaps[cap]
}

// TokenSummary is the safe token representation (never exposes plaintext secret or hash).
type TokenSummary struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	TokenPrefix        string            `json:"token_prefix"`
	SpaceScopes        []SpaceScopeGrant `json:"space_scopes"`
	GlobalCapabilities []string          `json:"global_capabilities"`
	RateLimitTier      string            `json:"rate_limit_tier"`
	AuthSource         string            `json:"auth_source"` // manual | oauth
	RotatedFromTokenID *string           `json:"rotated_from_token_id,omitempty"`
	ExpiresAt          *time.Time        `json:"expires_at,omitempty"`
	LastUsedAt         *time.Time        `json:"last_used_at,omitempty"`
	RevokedAt          *time.Time        `json:"revoked_at,omitempty"`
	CreatedAt          time.Time         `json:"created_at"`
	AgentProfile       AgentProfile      `json:"agent_profile"`
}

// CreatedTokenResponse returns the one-time plaintext token upon create or rotate.
type CreatedTokenResponse struct {
	Token       TokenSummary `json:"token"`
	Plaintext   string       `json:"plaintext_token"`
}

// CreateTokenRequest creates a scoped MCP token.
type CreateTokenRequest struct {
	Name               string            `json:"name"`
	SpaceScopes        []SpaceScopeGrant `json:"space_scopes"`
	GlobalCapabilities []string          `json:"global_capabilities"`
	RateLimitTier      string            `json:"rate_limit_tier"` // restricted | standard | elevated
	ExpiresInDays      *int              `json:"expires_in_days"`
}

// RotateTokenRequest rotates a token immediately or with a 24h grace period.
type RotateTokenRequest struct {
	GracePeriodHours int `json:"grace_period_hours"` // 0 = immediate revoke old; >0 (max 24) = grace period
}

// AuditLogItem is a redacted mcp_audit_logs entry.
type AuditLogItem struct {
	ID            string          `json:"id"`
	OccurredAt    time.Time       `json:"occurred_at"`
	TokenID       *string         `json:"token_id"`
	TokenPrefix   *string         `json:"token_prefix"`
	TokenName     *string         `json:"token_name"`
	SessionID     *string         `json:"session_id"`
	ToolName      string          `json:"tool_name"`
	TargetSpaceID *string         `json:"target_space_id"`
	TargetNodeID  *string         `json:"target_node_id"`
	IdempotencyKey *string        `json:"idempotency_key"`
	ArgsSummary   json.RawMessage `json:"args_redacted_summary"`
	Outcome       string          `json:"outcome"`
	ErrorCode     *string         `json:"error_code"`
	RevisionBefore *int           `json:"revision_before"`
	RevisionAfter  *int           `json:"revision_after"`
	LatencyMS      int            `json:"latency_ms"`
	AgentProfile   *AgentProfile  `json:"agent_profile,omitempty"`
}

// ProposalDTO represents an AgentProposal awaiting owner review.
type ProposalDTO struct {
	ID                      string          `json:"id"`
	SpaceID                 string          `json:"space_id"`
	NodeID                  string          `json:"node_id"`
	NodeTitle               string          `json:"node_title,omitempty"`
	TokenID                 string          `json:"token_id"`
	TokenName               string          `json:"token_name,omitempty"`
	TokenPrefix             string          `json:"token_prefix,omitempty"`
	AgentProfile            *AgentProfile   `json:"agent_profile,omitempty"`
	ToolName                string          `json:"tool_name"`
	BaseRevision            int             `json:"base_revision"`
	CurrentRevision         int             `json:"current_revision"`
	MergeStatus             string          `json:"merge_status,omitempty"` // clean_ff | can_rebase | conflict
	MergeNote               string          `json:"merge_note,omitempty"`
	ProposedOperations      json.RawMessage `json:"proposed_operations"`
	ProposedContentSnapshot *string         `json:"proposed_content_snapshot,omitempty"`
	ProposedBundleID        *string         `json:"proposed_bundle_id,omitempty"`
	Summary                 string          `json:"summary"`
	Status                  string          `json:"status"`
	ExpiresAt               time.Time       `json:"expires_at"`
	CreatedAt               time.Time       `json:"created_at"`
	DecidedAt               *time.Time      `json:"decided_at,omitempty"`
}

// ProposalPreviewDTO describes how a pending proposal applies against the document's latest revision.
type ProposalPreviewDTO struct {
	ProposalID      string                   `json:"proposal_id"`
	NodeID          string                   `json:"node_id"`
	BaseRevision    int                      `json:"base_revision"`
	CurrentRevision int                      `json:"current_revision"`
	MergeStatus     string                   `json:"merge_status"`           // clean_ff | can_rebase | conflict
	MergeMethod     string                   `json:"merge_method,omitempty"` // fast_forward | three_way | semantic_replay | none
	ProposalDiff    string                   `json:"proposal_diff"`
	ApplyDiff       string                   `json:"apply_diff"`
	Conflicts       []revision.MergeConflict `json:"conflicts"`
}

// CommentDTO represents an InlineComment thread item.
type CommentDTO struct {
	ID               string          `json:"id"`
	SpaceID          string          `json:"space_id"`
	NodeID           string          `json:"node_id"`
	ThreadRootID     string          `json:"thread_root_id"`
	LinkedActivityID *string         `json:"linked_activity_id,omitempty"`
	AnchorRevision   int             `json:"anchor_revision"`
	AnchorType       string          `json:"anchor_type"`
	AnchorPayload    json.RawMessage `json:"anchor_payload"`
	AuthorType       string          `json:"author_type"`
	AuthorLabel      string          `json:"author_label"`
	BodyMarkdown     string          `json:"body_markdown"`
	Status           string          `json:"status"`
	CreatedAt        time.Time       `json:"created_at"`
	ResolvedAt       *time.Time      `json:"resolved_at,omitempty"`
}

// CreateCommentRequest creates a heading-, text-quote-, or artifact-file-anchored inline comment.
type CreateCommentRequest struct {
	ThreadRootID     *string         `json:"thread_root_id"`
	LinkedActivityID *string         `json:"linked_activity_id"`
	AnchorRevision   int             `json:"anchor_revision"`
	AnchorType       string          `json:"anchor_type"` // heading_section | artifact_file | text_quote
	AnchorPayload    json.RawMessage `json:"anchor_payload"`
	BodyMarkdown     string          `json:"body_markdown"`
}

// InboxResponse aggregates pinned proposals, approvals, and strictly folded activity groups.
type InboxResponse struct {
	UnreadCount      int                     `json:"unread_count"`
	PendingCount     int                     `json:"pending_count"`
	PendingProposals []ProposalDTO           `json:"pending_proposals"`
	PendingApprovals []PendingApprovalDTO    `json:"pending_approvals"`
	Groups           []collab.InboxGroup     `json:"groups"`
	AgentProfiles    map[string]AgentProfile `json:"agent_profiles"`
}

// Service implements PRD-04 MCP tokens, sessions, rate limits, MCP tools, Agent Inbox, proposals, and comments.
type Service struct {
	txr             *postgres.TxRunner
	blobs           *blobstore.LocalStore
	spaces          *workspace.SpaceService
	nodes           *workspace.NodeService
	artifacts       *editor.ArtifactService
	canvas          *editor.CanvasService
	lifecycle       *lifecycle.Service
	shares          *egress.ShareService
	publish         *egress.PublishService
	secrets         *secretapp.Service
	events          workspace.EventPublisher
	appPublicOrigin string

	cacheMu    sync.RWMutex
	tokenCache map[string]cachedToken

	revokeMu    sync.RWMutex
	onRevokeCBs []func(tokenID string)

	rateMu      sync.Mutex
	rateBuckets map[string][]time.Time
}

type cachedToken struct {
	principal TokenPrincipal
	revoked   bool
	cachedAt  time.Time
}

// NewService constructs the M2 MCP & Collaboration Service.
func NewService(
	txr *postgres.TxRunner,
	spaces *workspace.SpaceService,
	nodes *workspace.NodeService,
	artifacts *editor.ArtifactService,
	lc *lifecycle.Service,
	events workspace.EventPublisher,
	appPublicOrigin string,
) *Service {
	return &Service{
		txr:             txr,
		spaces:          spaces,
		nodes:           nodes,
		artifacts:       artifacts,
		lifecycle:       lc,
		events:          events,
		appPublicOrigin: appPublicOrigin,
		tokenCache:      make(map[string]cachedToken),
		rateBuckets:     make(map[string][]time.Time),
	}
}

// SetCanvasService wires the semantic canvas whiteboard service into MCP tools.
func (s *Service) SetCanvasService(c *editor.CanvasService) {
	s.canvas = c
}

// SetSecretService wires the Space Secret Vault & Zero-Exposure Proxy into MCP tools.
func (s *Service) SetSecretService(sec *secretapp.Service) {
	s.secrets = sec
}

// SetBlobStore configures the local content-addressed blob store used for Agent avatars.
func (s *Service) SetBlobStore(blobs *blobstore.LocalStore) {
	s.blobs = blobs
}

// RegisterRevokeCallback registers a listener (e.g. httpmcp SSE registry) called synchronously on token revocation.
func (s *Service) RegisterRevokeCallback(fn func(tokenID string)) {
	s.revokeMu.Lock()
	defer s.revokeMu.Unlock()
	s.onRevokeCBs = append(s.onRevokeCBs, fn)
}

func (s *Service) notifyRevoked(tokenID string) {
	s.revokeMu.RLock()
	cbs := append([]func(string){}, s.onRevokeCBs...)
	s.revokeMu.RUnlock()
	for _, fn := range cbs {
		fn(tokenID)
	}
}

// Ensure no unused import warning.
var _ = context.Background
