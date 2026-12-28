package workspace

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
)

// EventPublisher decouples workspace use cases from the concrete SSE broker implementation.
type EventPublisher interface {
	PublishTx(ctx context.Context, tx pgx.Tx, eventType string, spaceID *string, originClientID, actorType string, payload any) (int64, error)
}

// BlobCopier copies content-addressed blobs across space keys during MoveNode.
type BlobCopier interface {
	Copy(ctx context.Context, srcKey, dstKey string) error
}

// Actor identifies the caller performing a workspace mutation.
type Actor struct {
	Type           string // "owner", "agent", "system"
	ID             string
	OriginClientID string
}

// DocumentCover describes an optional visual header banner on a document.
type DocumentCover struct {
	Type      string `json:"type"`                 // "gradient" | "asset"
	Preset    string `json:"preset,omitempty"`     // gradient preset id
	AssetRef  string `json:"asset_ref,omitempty"`  // assets/<p2>/<sha256>.<ext>
	PositionY int    `json:"position_y,omitempty"` // 0..100 focal point (default 50)
}

// LastEditorInfo describes the authoritative actor who created the latest revision.
type LastEditorInfo struct {
	AuthorType       string `json:"author_type"` // owner | agent | system
	AuthorID         string `json:"author_id,omitempty"`
	DisplayName      string `json:"display_name"`
	TokenPrefix      string `json:"token_prefix,omitempty"`
	AvatarKind       string `json:"avatar_kind,omitempty"`
	AvatarEmoji      string `json:"avatar_emoji,omitempty"`
	AvatarColorToken string `json:"avatar_color_token,omitempty"`
	AvatarURL        string `json:"avatar_url,omitempty"`
}

// TreeNodeSummary is the lightweight tree item matching api/openapi.yaml.
type TreeNodeSummary struct {
	ID                     string      `json:"id"`
	SpaceID                string      `json:"space_id"`
	ParentID               *string     `json:"parent_id"`
	NodeKind               string      `json:"node_kind"`
	DocType                string      `json:"doc_type"`
	ItemTypeID             *string     `json:"item_type_id,omitempty"`
	Title                  string      `json:"title"`
	Slug                   string      `json:"slug"`
	Icon                   *space.Icon `json:"icon"`
	SortOrder              string      `json:"sort_order"`
	CurrentRevision        int         `json:"current_revision"`
	EncryptionMode         string      `json:"encryption_mode"`
	HasChildren            bool        `json:"has_children"`
	LifecycleBadge         any         `json:"lifecycle_badge"`
	HasUnreadAgentActivity bool        `json:"has_unread_agent_activity"`
	UpdatedAt              time.Time   `json:"updated_at"`
}

// TreeResponse wraps the tree summary items for a single space.
type TreeResponse struct {
	SpaceID          string            `json:"space_id"`
	TotalActiveCount int               `json:"total_active_count"`
	Items            []TreeNodeSummary `json:"items"`
}

// AncestorRef identifies one ancestor along the root->parent path of a node.
type AncestorRef struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	NodeKind string `json:"node_kind"`
}

// NodeDetail is the full node payload matching api/openapi.yaml.
type NodeDetail struct {
	TreeNodeSummary
	ContentMD              *string             `json:"content_md"`
	EncryptedPayload       *dsec.SealedPayload `json:"encrypted_payload,omitempty"`
	ContentHash            string              `json:"content_hash"`
	ActiveArtifactBundleID *string         `json:"active_artifact_bundle_id"`
	Cover                  *DocumentCover  `json:"cover"`
	Meta                   map[string]any  `json:"meta"`
	Tags                   []string        `json:"tags"`
	WordCount              int             `json:"word_count"`
	Ancestors              []AncestorRef   `json:"ancestors"`
	Lifecycle              any             `json:"lifecycle"`
	LastEditedBy           *LastEditorInfo `json:"last_edited_by,omitempty"`
	CreatedAt              time.Time       `json:"created_at"`
	DeletedAt              *time.Time      `json:"deleted_at,omitempty"`
}

// TrashItem represents a trashed batch root entry.
type TrashItem struct {
	ID               string     `json:"id"`
	SpaceID          string     `json:"space_id"`
	NodeKind         string     `json:"node_kind"`
	Title            string     `json:"title"`
	OriginalParentID *string    `json:"original_parent_id"`
	DeletedAt        time.Time  `json:"deleted_at"`
	DescendantCount  int        `json:"descendant_count"`
}

// CreateNodeRequest creates a document node inside a space.
type CreateNodeRequest struct {
	ParentID   *string        `json:"parent_id"`
	DocType    string         `json:"doc_type"`
	ItemTypeID *string        `json:"item_type_id"`
	Title      string         `json:"title"`
	Slug      string         `json:"slug"`
	Icon      *space.Icon    `json:"icon"`
	Cover     *DocumentCover `json:"cover"`
	Meta      map[string]any `json:"meta"`
	ContentMD string         `json:"content_md"`
	Tags      []string       `json:"tags"`
}

// UpdateNodeRequest saves markdown content with OCC expected_revision.
type UpdateNodeRequest struct {
	ExpectedRevision int    `json:"expected_revision"`
	Title            string `json:"title"`
	ContentMD        string `json:"content_md"`
	ChangeSource     string `json:"change_source"`
	IsCheckpoint     *bool  `json:"is_checkpoint"`
	Summary          string `json:"summary"`
}

// SealNodeRequest converts an unencrypted markdown node into a client-side E2EE sealed note.
type SealNodeRequest struct {
	ExpectedRevision int                `json:"expected_revision"`
	Title            string             `json:"title,omitempty"`
	Payload          dsec.SealedPayload `json:"encrypted_payload"`
}

// UpdateSealedNodeRequest updates a sealed node's ciphertext payload under OCC.
type UpdateSealedNodeRequest struct {
	ExpectedRevision int                `json:"expected_revision"`
	Title            string             `json:"title,omitempty"`
	Payload          dsec.SealedPayload `json:"encrypted_payload"`
	Summary          string             `json:"summary,omitempty"`
}

// UnsealNodeRequest converts a sealed note back into a standard plaintext markdown node.
type UnsealNodeRequest struct {
	ExpectedRevision int    `json:"expected_revision"`
	Title            string `json:"title,omitempty"`
	ContentMD        string `json:"content_md"`
}

// UpdateNodeMetadataRequest edits metadata with OCC expected_revision.
type UpdateNodeMetadataRequest struct {
	ExpectedRevision int            `json:"expected_revision"`
	DocType          *string        `json:"doc_type"`
	ItemTypeID       *string        `json:"item_type_id"`
	ItemTypeIDSet    bool           `json:"-"`
	Title            *string        `json:"title"`
	Slug             *string        `json:"slug"`
	Icon             *space.Icon    `json:"icon"`
	IconSet          bool           `json:"-"`
	Cover            *DocumentCover `json:"cover"`
	CoverSet         bool           `json:"-"`
	Meta             map[string]any `json:"meta"`
	MetaSet          bool           `json:"-"`
	Tags             []string       `json:"tags"`
	TagsSet          bool           `json:"-"`
}

// MoveNodePreflightRequest describes a read-only move simulation.
type MoveNodePreflightRequest struct {
	TargetSpaceID  string  `json:"target_space_id"`
	TargetParentID *string `json:"target_parent_id"`
}

// MoveNodePreflightResponse reports active subtree impact and egress downgrades.
type MoveNodePreflightResponse struct {
	ActiveNodeCount             int      `json:"active_node_count"`
	EgressDowngradeFields       []string `json:"egress_downgrade_fields"`
	ActiveShareCount            int      `json:"active_share_count"`
	LifecycleNodeCount          int      `json:"lifecycle_node_count"`
	MediaBlobCount              int      `json:"media_blob_count"`
	ArtifactBundleCount         int      `json:"artifact_bundle_count"`
	BrokenEmbeddedArtifactCount int      `json:"broken_embedded_artifact_count"`
}

// MoveNodeRequest moves a node/subtree within or across spaces.
type MoveNodeRequest struct {
	TargetSpaceID             string                  `json:"target_space_id"`
	TargetParentID            *string                 `json:"target_parent_id"`
	Position                  string                  `json:"position"` // before | inside | after
	AnchorNodeID              *string                 `json:"anchor_node_id"`
	ConfirmEgressDowngrade    bool                    `json:"confirm_egress_downgrade"`
	ConfirmRevokeActiveShares bool                    `json:"confirm_revoke_active_shares"`
	LifecycleMigration        *LifecycleMigrationPlan `json:"lifecycle_migration,omitempty"`
}

// MoveNodeResponse reports the committed move position.
type MoveNodeResponse struct {
	NodeID            string  `json:"node_id"`
	SpaceID           string  `json:"space_id"`
	ParentID          *string `json:"parent_id"`
	SortOrder         string  `json:"sort_order"`
	RevokedShareCount int     `json:"revoked_share_count"`
}

// RevisionAuthorProfile carries safe display identity for agent-authored revisions.
type RevisionAuthorProfile struct {
	DisplayName string `json:"display_name"`
	TokenName   string `json:"token_name,omitempty"`
	TokenPrefix string `json:"token_prefix,omitempty"`
	AvatarKind  string `json:"avatar_kind"`
	AvatarEmoji string `json:"avatar_emoji,omitempty"`
	ColorToken  string `json:"avatar_color_token"`
	AvatarURL   string `json:"avatar_url,omitempty"`
}

// NodeRevisionSummary represents an immutable revision list item.
type NodeRevisionSummary struct {
	ID               string                 `json:"id"`
	NodeID           string                 `json:"node_id"`
	RevisionNumber   int                    `json:"revision_number"`
	PreviousRevision *int                   `json:"previous_revision"`
	IsCheckpoint     bool                   `json:"is_checkpoint"`
	ChangeSource     string                 `json:"change_source"`
	AuthorType       string                 `json:"author_type"`
	AuthorID         string                 `json:"author_id"`
	AuthorProfile    *RevisionAuthorProfile `json:"author_profile,omitempty"`
	Summary          string                 `json:"summary"`
	CreatedAt        time.Time              `json:"created_at"`
}

// NodeRevisionDetail includes the immutable snapshot payload.
type NodeRevisionDetail struct {
	NodeRevisionSummary
	TitleSnapshot     string          `json:"title_snapshot"`
	ContentMDSnapshot *string         `json:"content_md_snapshot"`
	FrontmatterJSON   json.RawMessage `json:"frontmatter_snapshot"`
	ArtifactBundleID  *string         `json:"artifact_bundle_id"`
}

// RevertNodeRequest non-destructively rolls back a node to target_revision.
type RevertNodeRequest struct {
	ExpectedRevision      int  `json:"expected_revision"`
	TargetRevision        int  `json:"target_revision"`
	ConfirmOverwriteNewer bool `json:"confirm_overwrite_newer"`
}

// OutboundLink describes a [[ULID]] reference from a source node.
type OutboundLink struct {
	TargetNodeID  string  `json:"target_node_id"`
	TargetState   string  `json:"target_state"`
	DisplayAlias  *string `json:"display_alias"`
	HeadingAnchor *string `json:"heading_anchor"`
}

// InboundLink describes a backlink pointing at the target node.
type InboundLink struct {
	SourceNodeID   string `json:"source_node_id"`
	Title          string `json:"title"`
	ContextSnippet string `json:"context_snippet"`
}

// NodeLinksResponse aggregates outbound and inbound links.
type NodeLinksResponse struct {
	Outbound []OutboundLink `json:"outbound"`
	Inbound  []InboundLink  `json:"inbound"`
}

// SearchHit represents one ranked full-text search result.
type SearchHit struct {
	NodeID   string  `json:"node_id"`
	SpaceID  string  `json:"space_id"`
	NodeKind string  `json:"node_kind"`
	Title    string  `json:"title"`
	Snippet  string  `json:"snippet"`
	Score    float64 `json:"score"`
}

// SearchResponse returns ranked search hits.
type SearchResponse struct {
	Total int         `json:"total"`
	Items []SearchHit `json:"items"`
}

// SpaceDeletePreflight summarizes impact prior to soft/permanent space deletion.
type SpaceDeletePreflight struct {
	SpaceID          string `json:"space_id"`
	ActiveNodeCount  int    `json:"active_node_count"`
	TrashedNodeCount int    `json:"trashed_node_count"`
	MediaBlobCount   int    `json:"media_blob_count"`
	ActiveShareCount int    `json:"active_share_count"`
}
