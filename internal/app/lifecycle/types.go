package lifecycle

import (
	"time"

	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
)

// StageDTO represents a LifecycleStage in API responses.
type StageDTO struct {
	ID         string `json:"id"`
	SpaceID    string `json:"space_id"`
	ItemTypeID string `json:"item_type_id"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	ColorToken string `json:"color_token"`
	SortOrder  int    `json:"sort_order"`
	IsInitial  bool   `json:"is_initial"`
}

// ItemTypeDTO represents an ItemType / Document Type with its ordered stages and custom fields.
type ItemTypeDTO struct {
	ID                string              `json:"id"`
	SpaceID           string              `json:"space_id"`
	Slug              string              `json:"slug"`
	Name              string              `json:"name"`
	ColorToken        string              `json:"color_token"`
	Icon              string              `json:"icon"`
	DefaultReviewDays *int                `json:"default_review_days"`
	SortOrder         int                 `json:"sort_order"`
	IsDefault         bool                `json:"is_default"`
	WorkflowEnabled   bool                `json:"workflow_enabled"`
	CustomFields      []dl.CustomFieldDef `json:"custom_fields"`
	Stages            []StageDTO          `json:"stages"`
}

// ConfigResponse returns the space lifecycle module config and ordered ItemTypes/Stages.
type ConfigResponse struct {
	SpaceID          string        `json:"space_id"`
	LifecycleEnabled bool          `json:"lifecycle_enabled"`
	ConfigVersion    int           `json:"config_version"`
	ItemTypes        []ItemTypeDTO `json:"item_types"`
}

// RefSummary is a lightweight type or stage projection embedded in NodeLifecycleDTO.
type RefSummary struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	ColorToken string `json:"color_token"`
	Icon       string `json:"icon,omitempty"`
	SortOrder  int    `json:"sort_order,omitempty"`
}

// NodeLifecycleDTO is the canonical PRD-03 lifecycle projection.
type NodeLifecycleDTO struct {
	NodeID              string               `json:"node_id"`
	SpaceID             string               `json:"space_id"`
	Kind                string               `json:"kind,omitempty"`
	Title               string               `json:"title,omitempty"`
	ParentID            *string              `json:"parent_id,omitempty"`
	ChildCount          int                  `json:"child_count"`
	Status              dl.Status            `json:"status"`
	EntryPresentation   dl.EntryPresentation `json:"entry_presentation"`
	ItemType            *RefSummary          `json:"item_type"`
	Stage               *RefSummary          `json:"stage"`
	PreviousStatus      *dl.Status           `json:"previous_status,omitempty"`
	PreviousStageID     *string              `json:"previous_stage_id,omitempty"`
	IsPinned            bool                 `json:"is_pinned"`
	PinnedAt            *time.Time           `json:"pinned_at"`
	ReviewMode          dl.ReviewMode        `json:"review_mode"`
	ReviewDaysOverride  *int                 `json:"review_days_override"`
	EffectiveReviewDays *int                 `json:"effective_review_days"`
	LastReviewedAt      time.Time            `json:"last_reviewed_at"`
	NextReviewDueAt     *time.Time           `json:"next_review_due_at"`
	NeedsReview         bool                 `json:"needs_review"`
	OverdueDays         int                  `json:"overdue_days"`
	EnteredStageAt      *time.Time           `json:"entered_stage_at"`
	CompletedAt         *time.Time           `json:"completed_at"`
	ArchivedAt          *time.Time           `json:"archived_at"`
	LifecycleVersion    int                  `json:"lifecycle_version"`
	EnrolledAt          time.Time            `json:"enrolled_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
}

// TreeBadge is the minimal badge attached to tree nodes that have a NodeLifecycle.
type TreeBadge struct {
	Status            dl.Status            `json:"status"`
	EntryPresentation dl.EntryPresentation `json:"entry_presentation"`
	TypeName          string               `json:"type_name,omitempty"`
	StageName         string               `json:"stage_name,omitempty"`
	ColorToken        string               `json:"color_token"`
	NeedsReview       bool                 `json:"needs_review"`
}

// StageUsageResponse reports mutually exclusive reference buckets for a stage.
type StageUsageResponse struct {
	ConfigVersion int `json:"config_version"`
	Usage         struct {
		Active           int `json:"active"`
		Paused           int `json:"paused"`
		Done             int `json:"done"`
		ArchivedPrevious int `json:"archived_previous"`
		Trashed          int `json:"trashed"`
		Total            int `json:"total"`
	} `json:"usage"`
}

// TypeUsageResponse reports mutually exclusive reference buckets for an item type.
type TypeUsageResponse struct {
	ConfigVersion int `json:"config_version"`
	Usage         struct {
		Pool             int `json:"pool"`
		Active           int `json:"active"`
		Paused           int `json:"paused"`
		Done             int `json:"done"`
		ArchivedPrevious int `json:"archived_previous"`
		ArchivedPool     int `json:"archived_pool"`
		Trashed          int `json:"trashed"`
		Total            int `json:"total"`
	} `json:"usage"`
}

// CreateTypeRequest creates a new ItemType / Document Type with optional custom fields and stages.
type CreateTypeRequest struct {
	Name              string               `json:"name"`
	Slug              string               `json:"slug"`
	ColorToken        string               `json:"color_token"`
	Icon              string               `json:"icon"`
	DefaultReviewDays *int                 `json:"default_review_days"`
	IsDefault         bool                 `json:"is_default"`
	WorkflowEnabled   *bool                `json:"workflow_enabled"`
	CustomFields      []dl.CustomFieldDef  `json:"custom_fields"`
	Stages            []CreateStageRequest `json:"stages"`
}

// UpdateTypeRequest updates an existing ItemType / Document Type.
type UpdateTypeRequest struct {
	ExpectedConfigVersion int                 `json:"expected_config_version"`
	Name                  *string             `json:"name"`
	ColorToken            *string             `json:"color_token"`
	Icon                  *string             `json:"icon"`
	DefaultReviewDays     *int                `json:"default_review_days"`
	ClearReviewDays       bool                `json:"clear_review_days"`
	SortOrder             *int                `json:"sort_order"`
	IsDefault             *bool               `json:"is_default"`
	WorkflowEnabled       *bool               `json:"workflow_enabled"`
	CustomFields          []dl.CustomFieldDef `json:"custom_fields"`
	CustomFieldsSet       bool                `json:"-"`
}

// CreateStageRequest creates a LifecycleStage inside an ItemType.
type CreateStageRequest struct {
	ItemTypeID string `json:"item_type_id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	ColorToken string `json:"color_token"`
	SortOrder  int    `json:"sort_order"`
	IsInitial  bool   `json:"is_initial"`
}

// UpdateStageRequest updates an existing LifecycleStage.
type UpdateStageRequest struct {
	ExpectedConfigVersion int     `json:"expected_config_version"`
	Name                  *string `json:"name"`
	ColorToken            *string `json:"color_token"`
	SortOrder             *int    `json:"sort_order"`
	IsInitial             *bool   `json:"is_initial"`
}

// DeleteStageRequest deletes a stage, migrating any references atomically.
type DeleteStageRequest struct {
	ExpectedConfigVersion int    `json:"expected_config_version"`
	TargetStageID         string `json:"target_stage_id"`
}

// DeleteTypeRequest deletes an item type using one of the 3 atomic strategies.
type DeleteTypeRequest struct {
	ExpectedConfigVersion int               `json:"expected_config_version"`
	Strategy              string            `json:"strategy"` // migrate_to_type | demote_to_pool | detach_lifecycle
	TargetItemTypeID      string            `json:"target_item_type_id"`
	FallbackStageID       string            `json:"fallback_stage_id"`
	StageMapping          map[string]string `json:"stage_mapping"`
}

// CaptureRequest creates an L0 markdown node and attaches NodeLifecycle (pool or active).
type CaptureRequest struct {
	Title             string               `json:"title"`
	Body              string               `json:"body"`
	Target            dl.Status            `json:"target"` // "pool" | "active"
	ItemTypeID        *string              `json:"item_type_id"`
	StageID           *string              `json:"stage_id"`
	ParentID          *string              `json:"parent_id"`
	EntryPresentation dl.EntryPresentation `json:"entry_presentation"`
	ReviewMode        dl.ReviewMode        `json:"review_mode"`
	ReviewDaysOverride *int                `json:"review_days_override"`
	IsPinned          bool                 `json:"is_pinned"`
}

// EnrollRequest attaches NodeLifecycle to an existing pure L0 node.
type EnrollRequest struct {
	Status             dl.Status     `json:"status"` // "pool" | "active"
	ItemTypeID         *string       `json:"item_type_id"`
	StageID            *string       `json:"stage_id"`
	ReviewMode         dl.ReviewMode `json:"review_mode"`
	ReviewDaysOverride *int          `json:"review_days_override"`
	IsPinned           bool          `json:"is_pinned"`
}

// UpdateLifecycleRequest updates an enrolled node's lifecycle under OCC.
type UpdateLifecycleRequest struct {
	ExpectedLifecycleVersion int                   `json:"expected_lifecycle_version"`
	Status                   *dl.Status            `json:"status"`
	ItemTypeID               *string               `json:"item_type_id"`
	ClearItemType            bool                  `json:"clear_item_type"`
	StageID                  *string               `json:"stage_id"`
	EntryPresentation        *dl.EntryPresentation `json:"entry_presentation"`
	IsPinned                 *bool                 `json:"is_pinned"`
	ReviewMode               *dl.ReviewMode        `json:"review_mode"`
	ReviewDaysOverride       *int                  `json:"review_days_override"`
	Reason                   string                `json:"reason"`
}

// RestoreArchiveRequest restores an archived lifecycle node.
type RestoreArchiveRequest struct {
	ExpectedLifecycleVersion int     `json:"expected_lifecycle_version"`
	Mode                     string  `json:"mode"` // "previous" | "reactivate"
	ItemTypeID               *string `json:"item_type_id"`
	StageID                  *string `json:"stage_id"`
}

// ListItemsQuery filters the 4 lifecycle views (pool | active | board | archive).
type ListItemsQuery struct {
	View          string // pool | active | board | archive
	SubFilter     string // active | needs_review | paused | done
	ItemTypeID    string
	StageID       string
	NeedsReview   *bool
	IsPinned      *bool
	Query         string
	Sort          string // urgency | updated | type_stage | enrolled | oldest
	IncludePaused bool
	Limit         int
	Offset        int
}

// ListItemsResponse wraps lifecycle view rows plus summary counts.
type ListItemsResponse struct {
	Items  []NodeLifecycleDTO `json:"items"`
	Total  int                `json:"total"`
	Counts struct {
		Pool        int `json:"pool"`
		Active      int `json:"active"`
		NeedsReview int `json:"needs_review"`
		Paused      int `json:"paused"`
		Done        int `json:"done"`
		Archived    int `json:"archived"`
	} `json:"counts"`
}

// BatchTriageRequest performs batch activate/archive/detach on <= 500 items.
type BatchTriageRequest struct {
	Action         string   `json:"action"` // activate | archive | detach
	NodeIDs        []string `json:"node_ids"`
	ItemTypeID     *string  `json:"item_type_id"`
	StageID        *string  `json:"stage_id"`
	IdempotencyKey string   `json:"idempotency_key"`
}

// BatchArchiveDoneRequest archives up to 500 done items with a 24h undo window.
type BatchArchiveDoneRequest struct {
	ItemTypeID     *string  `json:"item_type_id"`
	NodeIDs        []string `json:"node_ids"`
	IdempotencyKey string   `json:"idempotency_key"`
}

// SkippedItem reports a node skipped during batch triage or undo.
type SkippedItem struct {
	NodeID string `json:"node_id"`
	Reason string `json:"reason"`
}

// LifecycleEventDTO represents an audit event row.
type LifecycleEventDTO struct {
	ID        string    `json:"id"`
	SpaceID   string    `json:"space_id"`
	NodeID    *string   `json:"node_id"`
	BatchID   *string   `json:"batch_id"`
	EventType string    `json:"event_type"`
	ActorType string    `json:"actor_type"`
	ActorID   string    `json:"actor_id"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}
