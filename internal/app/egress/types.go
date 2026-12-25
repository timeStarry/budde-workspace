package egress

import (
	"context"
	"encoding/json"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	de "github.com/timeStarry/budde-workspace/internal/domain/egress"
)

// SandboxIssuer issues isolated cookie-less render sessions for public share HTML artifacts.
type SandboxIssuer interface {
	IssuePublicShareRenderSession(ctx context.Context, shareID string, passwordVersion int, spaceID, nodeID string) (entryURL, sandboxAttr string, err error)
}

// MetricsRecorder records low-cardinality M3 egress counters.
type MetricsRecorder interface {
	Inc(name string, labels ...string)
}

// ShareDTO represents a public share link record returned to the workspace owner.
type ShareDTO struct {
	ID                      string     `json:"id"`
	SpaceID                 string     `json:"space_id"`
	NodeID                  string     `json:"node_id"`
	NodeTitle               string     `json:"node_title,omitempty"`
	NodeKind                string     `json:"node_kind,omitempty"`
	SpaceSlug               string     `json:"space_slug,omitempty"`
	SpaceName               string     `json:"space_name,omitempty"`
	ShortCode               string     `json:"short_code"`
	CustomSlug              *string    `json:"custom_slug,omitempty"`
	ShareURL                string     `json:"share_url"`
	ScopeMode               string     `json:"scope_mode"`
	SnapshotMode            string     `json:"snapshot_mode"`
	IncludedEmbeddedNodeIDs []string   `json:"included_embedded_node_ids"`
	Status                  string     `json:"status"`
	HasPassword             bool       `json:"has_password"`
	PasswordVersion         int        `json:"password_version"`
	ExpiresAt               *time.Time `json:"expires_at,omitempty"`
	ShowTOC                 bool       `json:"show_toc"`
	AllowRawDownload        bool       `json:"allow_raw_download"`
	ViewCount               int64      `json:"view_count"`
	LastAccessedAt          *time.Time `json:"last_accessed_at,omitempty"`
	CreatedBy               string     `json:"created_by"`
	CreatedAt               time.Time  `json:"created_at"`
	RevokedAt               *time.Time `json:"revoked_at,omitempty"`
	RevokeReason            *string    `json:"revoke_reason,omitempty"`
}

// CreateShareRequest creates a single-node live public share link.
type CreateShareRequest struct {
	CustomSlug              *string  `json:"custom_slug"`
	Password                *string  `json:"password"`
	PreHashedPassword       *string  `json:"-"` // Used exclusively by approved MCP egress approvals
	TTLHours                *int     `json:"ttl_hours"`
	ShowTOC                 *bool    `json:"show_toc"`
	AllowRawDownload        *bool    `json:"allow_raw_download"`
	IncludedEmbeddedNodeIDs []string `json:"included_embedded_node_ids"`
}

// UpdateShareRequest mutates share settings (password rotation increments password_version).
type UpdateShareRequest struct {
	CustomSlug       *string `json:"custom_slug"`
	CustomSlugSet    bool    `json:"-"`
	Password         *string `json:"password"`
	ClearPassword    bool    `json:"clear_password"`
	TTLHours         *int    `json:"ttl_hours"`
	ClearExpiry      bool    `json:"clear_expiry"`
	ShowTOC          *bool   `json:"show_toc"`
	AllowRawDownload *bool   `json:"allow_raw_download"`
}

// PublicShareMeta is the minimal active share record resolved on the isolated share gateway.
type PublicShareMeta struct {
	ID                      string
	SpaceID                 string
	NodeID                  string
	NodeKind                string
	Title                   string
	ShortCode               string
	CustomSlug              *string
	ContentMD               string
	PasswordHash            *string
	PasswordVersion         int
	ShowTOC                 bool
	AllowRawDownload        bool
	IncludedEmbeddedNodeIDs []string
	UpdatedAt               time.Time
}

// PublicShareView is the fully sanitized SSR payload served by httpshare.
type PublicShareView struct {
	ShareKey          string
	Title             string
	NodeKind          string
	ShowTOC           bool
	AllowRawDownload  bool
	NeedsPassword     bool
	ShareID           string
	ShortCode         string
	HTMLBody          string
	TOC               []de.TOCEntry
	ArtifactURL       string
	ArtifactSandbox   string
	UpdatedAt         time.Time
}

// PublicShareAsset holds raw bytes for a verified node_asset_refs asset.
type PublicShareAsset struct {
	Data     []byte
	MIMEType string
	Filename string
}

// PublishTargetDTO is the safe external representation (never exposes encrypted secrets).
type PublishTargetDTO struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Slug               string            `json:"slug"`
	Description        string            `json:"description"`
	EndpointURL        string            `json:"endpoint_url"`
	AuthType           string            `json:"auth_type"`
	SecretFingerprint  string            `json:"secret_fingerprint"`
	SupportedActions   []string          `json:"supported_actions"`
	SupportedNodeTypes []string          `json:"supported_node_types"`
	TimeoutMS          int               `json:"timeout_ms"`
	MaxRetries         int               `json:"max_retries"`
	AssetURLTTLSec     int               `json:"asset_url_ttl_sec"`
	CustomHeaders      map[string]string `json:"custom_headers"`
	IsEnabled          bool              `json:"is_enabled"`
	CreatedAt          time.Time         `json:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

// CreatePublishTargetRequest creates a webhook PublishTarget.
type CreatePublishTargetRequest struct {
	Name               string            `json:"name"`
	Slug               string            `json:"slug"`
	Description        string            `json:"description"`
	EndpointURL        string            `json:"endpoint_url"`
	AuthType           string            `json:"auth_type"` // hmac_sha256 | bearer | hmac_and_bearer
	SigningSecret      string            `json:"signing_secret"`
	BearerToken        string            `json:"bearer_token"`
	SupportedActions   []string          `json:"supported_actions"`
	SupportedNodeTypes []string          `json:"supported_node_types"`
	TimeoutMS          int               `json:"timeout_ms"`
	MaxRetries         int               `json:"max_retries"`
	AssetURLTTLSec     int               `json:"asset_url_ttl_sec"`
	CustomHeaders      map[string]string `json:"custom_headers"`
	IsEnabled          *bool             `json:"is_enabled"`
}

// UpdatePublishTargetRequest updates an existing PublishTarget.
type UpdatePublishTargetRequest struct {
	Name               *string           `json:"name"`
	Description        *string           `json:"description"`
	EndpointURL        *string           `json:"endpoint_url"`
	AuthType           *string           `json:"auth_type"`
	SigningSecret      *string           `json:"signing_secret"`
	BearerToken        *string           `json:"bearer_token"`
	SupportedActions   []string          `json:"supported_actions"`
	SupportedNodeTypes []string          `json:"supported_node_types"`
	TimeoutMS          *int              `json:"timeout_ms"`
	MaxRetries         *int              `json:"max_retries"`
	AssetURLTTLSec     *int              `json:"asset_url_ttl_sec"`
	CustomHeaders      map[string]string `json:"custom_headers"`
	IsEnabled          *bool             `json:"is_enabled"`
}

// PingTargetResponse reports results of a signed publication.ping probe.
type PingTargetResponse struct {
	OK              bool   `json:"ok"`
	HTTPStatus      int    `json:"http_status"`
	LatencyMS       int    `json:"latency_ms"`
	ErrorCode       string `json:"error_code,omitempty"`
	ErrorMessage    string `json:"error_message,omitempty"`
	ResponseExcerpt string `json:"response_excerpt,omitempty"`
}

// PublicationDTO describes orthogonal remote_state x delivery_state for a node-target pair.
type PublicationDTO struct {
	ID                    string          `json:"id"`
	SpaceID               string          `json:"space_id"`
	NodeID                string          `json:"node_id"`
	TargetID              string          `json:"target_id"`
	TargetName            string          `json:"target_name,omitempty"`
	TargetSlug            string          `json:"target_slug,omitempty"`
	SupportedActions      []string        `json:"supported_actions,omitempty"`
	RemoteState           string          `json:"remote_state"`   // none | draft | published | unpublished
	DeliveryState         string          `json:"delivery_state"` // idle | pending | failed
	IsStale               bool            `json:"is_stale"`
	LastAction            *string         `json:"last_action,omitempty"`
	PendingSnapshotRev    *int            `json:"pending_snapshot_rev,omitempty"`
	PublishedRevision     *int            `json:"published_revision,omitempty"`
	ExternalID            *string         `json:"external_id,omitempty"`
	ExternalURL           *string         `json:"external_url,omitempty"`
	ExtMeta               json.RawMessage `json:"ext_meta"`
	PolicyDetached        bool            `json:"policy_detached"`
	AllowOneTimeUnpublish bool            `json:"allow_one_time_unpublish"`
	LastErrorCode         *string         `json:"last_error_code,omitempty"`
	LastErrorMessage      *string         `json:"last_error_message,omitempty"`
	AttemptCount          int             `json:"attempt_count"`
	LastSyncedAt          *time.Time      `json:"last_synced_at,omitempty"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

// PublishDeliveryLogDTO records a single outbound webhook attempt.
type PublishDeliveryLogDTO struct {
	DeliveryID       string    `json:"delivery_id"`
	PublicationID    string    `json:"publication_id"`
	NodeID           string    `json:"node_id"`
	Action           string    `json:"action"`
	IdempotencyKey   string    `json:"idempotency_key"`
	SnapshotRevision int       `json:"snapshot_revision"`
	AttemptNo        int       `json:"attempt_no"`
	HTTPStatus       *int      `json:"http_status,omitempty"`
	LatencyMS        *int      `json:"latency_ms,omitempty"`
	ErrorCode        *string   `json:"error_code,omitempty"`
	ResponseExcerpt  string    `json:"response_excerpt"`
	IsAborted        bool      `json:"is_aborted"`
	CreatedAt        time.Time `json:"created_at"`
}

// Ensure unused import guard.
var _ = workspace.Actor{}
