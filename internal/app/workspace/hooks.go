package workspace

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// LifecycleMigrationPlan specifies how active subtree NodeLifecycle records are
// transitioned during a cross-space MoveNode operation (PRD-03 §4.3).
type LifecycleMigrationPlan struct {
	Strategy         string            `json:"strategy"` // "map_to_target" | "demote_to_pool" | "detach_lifecycle"
	TargetItemTypeID string            `json:"target_item_type_id,omitempty"`
	TargetStageID    string            `json:"target_stage_id,omitempty"`
	StageMapping     map[string]string `json:"stage_mapping,omitempty"`
}

// NodeMovedEvent carries active subtree move context so M2-M4 modules
// (Lifecycle, MCP/Agent Inbox, Sharing, Publishing, Sync) can participate
// atomically inside the MoveNode transaction.
type NodeMovedEvent struct {
	NodeIDs            []string
	SourceSpaceID      string
	TargetSpaceID      string
	LifecycleMigration *LifecycleMigrationPlan
	Actor              Actor
}

// NodePurgedEvent carries permanently purged node IDs for downstream cleanup hooks.
type NodePurgedEvent struct {
	NodeIDs []string
	SpaceID string
}

// MoveSubtreeLifecycleInfo summarizes lifecycle records inside an active move subtree.
type MoveSubtreeLifecycleInfo struct {
	Count         int            `json:"count"`
	StatusCounts  map[string]int `json:"status_counts,omitempty"`
	SourceTypeIDs []string       `json:"source_type_ids,omitempty"`
}

// NodeMutationHooks decouples M1 workspace core from M2-M4 bounded contexts.
type NodeMutationHooks interface {
	OnSpaceLifecycleEnabledTx(ctx context.Context, tx pgx.Tx, spaceID string) error
	OnSpaceTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string) error
	OnNodeCreatedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, parentID *string, actor Actor) error
	OnNodeContentSavedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, contentHashChanged bool) error
	PreflightMoveSubtree(ctx context.Context, srcSpaceID, dstSpaceID string, nodeIDs []string) (MoveSubtreeLifecycleInfo, error)
	OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt NodeMovedEvent) error
	OnNodePurgedTx(ctx context.Context, tx pgx.Tx, evt NodePurgedEvent) error
	EnrichTreeNodes(ctx context.Context, spaceID string, lifecycleEnabled bool, items []TreeNodeSummary) error
	EnrichNodeDetail(ctx context.Context, detail *NodeDetail) error
}

// NoopHooks is the default M1 implementation when M2-M4 modules are not wired.
type NoopHooks struct{}

func (NoopHooks) OnSpaceLifecycleEnabledTx(context.Context, pgx.Tx, string) error { return nil }
func (NoopHooks) OnSpaceTrashedTx(context.Context, pgx.Tx, string) error          { return nil }
func (NoopHooks) OnNodeCreatedTx(context.Context, pgx.Tx, string, string, *string, Actor) error {
	return nil
}
func (NoopHooks) OnNodeContentSavedTx(context.Context, pgx.Tx, string, string, bool) error {
	return nil
}
func (NoopHooks) PreflightMoveSubtree(context.Context, string, string, []string) (MoveSubtreeLifecycleInfo, error) {
	return MoveSubtreeLifecycleInfo{}, nil
}
func (NoopHooks) OnNodeMovedTx(context.Context, pgx.Tx, NodeMovedEvent) error   { return nil }
func (NoopHooks) OnNodePurgedTx(context.Context, pgx.Tx, NodePurgedEvent) error { return nil }
func (NoopHooks) EnrichTreeNodes(context.Context, string, bool, []TreeNodeSummary) error {
	return nil
}
func (NoopHooks) EnrichNodeDetail(context.Context, *NodeDetail) error { return nil }
