package workspace

import "context"

// NodeMovedEvent carries active subtree move context so M2-M4 modules
// (Lifecycle, MCP/Agent Inbox, Sharing, Publishing, Sync) can participate
// inside the move workflow without coupling M1 core to downstream tables.
type NodeMovedEvent struct {
	NodeIDs       []string
	SourceSpaceID string
	TargetSpaceID string
}

// NodePurgedEvent carries permanently purged node IDs for downstream cleanup hooks.
type NodePurgedEvent struct {
	NodeIDs []string
	SpaceID string
}

// NodeMutationHooks decouples M1 workspace core from M2-M4 bounded contexts.
type NodeMutationHooks interface {
	OnNodeMoved(ctx context.Context, evt NodeMovedEvent) error
	OnNodePurged(ctx context.Context, evt NodePurgedEvent) error
}

// NoopHooks is the default M1 implementation when M2-M4 modules are not yet wired.
type NoopHooks struct{}

func (NoopHooks) OnNodeMoved(context.Context, NodeMovedEvent) error   { return nil }
func (NoopHooks) OnNodePurged(context.Context, NodePurgedEvent) error { return nil }
