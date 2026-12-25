export type Ulid = string;
export type NodeKind = 'markdown' | 'html_artifact';
export type SpaceStatus = 'active' | 'archived' | 'trashed';
export type PolicyPreset = 'strict_private' | 'standard' | 'publish_ready' | 'custom';
export type CspProfile = 'strict_offline' | 'strict_offline_no_eval' | 'allow_https_static_media';
export type ArtifactIsolationTrack = 'ephemeral_subdomain' | 'opaque_null_origin';
export type AuthorType = 'owner' | 'agent' | 'system';
export type ChangeSource =
  | 'web_manual'
  | 'web_autosave'
  | 'mcp_patch'
  | 'mcp_append'
  | 'mcp_artifact'
  | 'conflict_resolution'
  | 'metadata_title'
  | 'rollback'
  | 'import_batch'
  | 'system_migration';

export interface AuthStatusResponse {
  initialized: boolean;
}

export interface UserSummary {
  id: Ulid;
  email: string;
  display_name: string;
}

export interface SessionResponse {
  mfa_required: boolean;
  challenge_token?: string;
  expires_at?: string;
  csrf_token?: string;
  user?: UserSummary;
}

export interface SpaceIcon {
  type: 'lucide' | 'emoji';
  value: string;
  color_token: string;
}

export interface SpaceEgressPolicy {
  allow_public_share: boolean;
  allow_share_subtree: boolean;
  allowed_publish_targets: Ulid[];
  require_share_password: boolean;
  default_share_ttl_hours: number | null;
  max_share_ttl_hours: number | null;
  allow_raw_markdown_download: boolean;
  allow_artifact_external_media: boolean;
  require_human_approval_for_mcp_egress: boolean;
  mcp_draft_requires_approval: boolean;
  require_approval_for_mcp_writes: boolean;
  disable_offline_local_drafts: boolean;
}

export interface SpaceSummary {
  id: Ulid;
  slug: string;
  name: string;
  description: string;
  icon: SpaceIcon;
  sort_order: string;
  policy_preset: PolicyPreset;
  egress_policy: SpaceEgressPolicy;
  policy_version: number;
  enabled_modules: { lifecycle: boolean };
  lifecycle_config_version: number;
  status: SpaceStatus;
  archived_at?: string | null;
  deleted_at?: string | null;
  updated_at: string;
}

export interface TreeNodeSummary {
  id: Ulid;
  space_id: Ulid;
  parent_id: Ulid | null;
  node_kind: NodeKind;
  title: string;
  slug: string;
  icon: SpaceIcon | null;
  sort_order: string;
  current_revision: number;
  has_children: boolean;
  lifecycle_badge: LifecycleTreeBadge | null;
  has_unread_agent_activity: boolean;
  updated_at: string;
}

export interface TreeResponse {
  space_id: Ulid;
  total_active_count: number;
  items: TreeNodeSummary[];
}

export interface AncestorRef {
  id: Ulid;
  title: string;
  node_kind: NodeKind;
}

export interface NodeDetail extends TreeNodeSummary {
  content_md: string | null;
  content_hash: string;
  active_artifact_bundle_id: Ulid | null;
  tags: string[];
  word_count: number;
  ancestors: AncestorRef[];
  lifecycle: NodeLifecycleDTO | null;
  deleted_at?: string | null;
}

export interface TrashItem {
  id: Ulid;
  space_id: Ulid;
  node_kind: NodeKind;
  title: string;
  original_parent_id: Ulid | null;
  deleted_at: string;
  descendant_count: number;
}

export interface MoveNodePreflightResponse {
  active_node_count: number;
  egress_downgrade_fields: string[];
  active_share_count: number;
  lifecycle_node_count: number;
  media_blob_count: number;
  artifact_bundle_count: number;
}

export interface MoveNodeRequest {
  target_space_id: Ulid;
  target_parent_id?: Ulid | null;
  position: 'before' | 'inside' | 'after';
  anchor_node_id?: Ulid | null;
  confirm_egress_downgrade?: boolean;
  lifecycle_migration?: LifecycleMigrationPlan;
}

export interface MoveNodeResponse {
  node_id: Ulid;
  space_id: Ulid;
  parent_id: Ulid | null;
  sort_order: string;
  revoked_share_count: number;
}

export interface NodeRevisionSummary {
  id: Ulid;
  node_id: Ulid;
  revision_number: number;
  previous_revision: number | null;
  is_checkpoint: boolean;
  change_source: ChangeSource;
  author_type: AuthorType;
  author_id: string;
  summary: string;
  created_at: string;
}

export interface NodeRevisionDetail extends NodeRevisionSummary {
  title_snapshot: string;
  content_md_snapshot: string | null;
  frontmatter_snapshot?: Record<string, unknown>;
  artifact_bundle_id: Ulid | null;
}

export interface NodeLinksResponse {
  outbound: Array<{
    target_node_id: Ulid;
    target_state: 'active' | 'trashed' | 'purged';
    display_alias: string | null;
    heading_anchor: string | null;
  }>;
  inbound: Array<{
    source_node_id: Ulid;
    title: string;
    context_snippet: string;
  }>;
}

export interface SearchHit {
  node_id: Ulid;
  space_id: Ulid;
  node_kind: NodeKind;
  title: string;
  snippet: string;
  score: number;
}

export interface SearchResponse {
  total: number;
  items: SearchHit[];
}

export interface MediaPreflightResponse {
  exists: boolean;
  blob_id?: Ulid;
  sha256?: string;
  mime_type?: string;
  asset_ref?: string;
}

export interface MediaUploadResponse {
  blob_id: Ulid;
  sha256: string;
  mime_type: string;
  byte_size: number;
  asset_ref: string;
  deduplicated: boolean;
}

export interface ArtifactBundleInfo {
  id: Ulid;
  bundle_kind: 'single_file' | 'multi_file';
  entry_path: string;
  file_count: number;
  total_bytes: number;
  csp_profile: CspProfile;
}

export interface ArtifactUploadResponse {
  node_id: Ulid;
  space_id: Ulid;
  parent_id: Ulid | null;
  node_kind: 'html_artifact';
  title: string;
  current_revision: number;
  bundle: ArtifactBundleInfo;
}

export interface ArtifactSessionResponse {
  node_id: Ulid;
  revision_number: number;
  bundle_kind: 'single_file' | 'multi_file';
  isolation_track: ArtifactIsolationTrack;
  sandbox_origin: string;
  entry_url: string;
  sandbox_attr: string;
  csp_profile: CspProfile;
  degraded_reason: string | null;
  expires_at: string;
}

export interface ArtifactFileItem {
  relative_path: string;
  mime_type: string;
  byte_size: number;
}

export interface ArtifactFilesResponse {
  bundle_id: Ulid;
  entry_path: string;
  files: ArtifactFileItem[];
}

export interface ArtifactFileContentResponse {
  relative_path: string;
  mime_type: string;
  byte_size: number;
  truncated: boolean;
  content: string;
}

export interface WorkspaceRealtimeEvent {
  event_seq: number;
  event_id: Ulid;
  event_type: string;
  space_id: Ulid | null;
  origin_client_id: string;
  payload: Record<string, unknown>;
}

// ── M2: Orthogonal Lifecycle (PRD-03) ──

export type LifecycleStatus = 'pool' | 'active' | 'paused' | 'done' | 'archived';
export type EntryPresentation = 'card' | 'expanded';
export type ReviewMode = 'inherit' | 'custom' | 'disabled';

export interface LifecycleMigrationPlan {
  strategy: 'map_to_target' | 'demote_to_pool' | 'detach_lifecycle';
  target_item_type_id?: Ulid;
  target_stage_id?: Ulid;
  stage_mapping?: Record<string, string>;
}

export interface StageDTO {
  id: Ulid;
  space_id: Ulid;
  item_type_id: Ulid;
  slug: string;
  name: string;
  color_token: string;
  sort_order: number;
  is_initial: boolean;
}

export interface ItemTypeDTO {
  id: Ulid;
  space_id: Ulid;
  slug: string;
  name: string;
  color_token: string;
  icon: string;
  default_review_days: number | null;
  sort_order: number;
  is_default: boolean;
  stages: StageDTO[];
}

export interface LifecycleConfigResponse {
  space_id: Ulid;
  lifecycle_enabled: boolean;
  config_version: number;
  item_types: ItemTypeDTO[];
}

export interface RefSummary {
  id: Ulid;
  slug: string;
  name: string;
  color_token: string;
  icon?: string;
  sort_order?: number;
}

export interface NodeLifecycleDTO {
  node_id: Ulid;
  space_id: Ulid;
  kind?: string;
  title?: string;
  parent_id?: Ulid | null;
  child_count: number;
  status: LifecycleStatus;
  entry_presentation: EntryPresentation;
  item_type: RefSummary | null;
  stage: RefSummary | null;
  previous_status?: LifecycleStatus | null;
  previous_stage_id?: Ulid | null;
  is_pinned: boolean;
  pinned_at: string | null;
  review_mode: ReviewMode;
  review_days_override: number | null;
  effective_review_days: number | null;
  last_reviewed_at: string;
  next_review_due_at: string | null;
  needs_review: boolean;
  overdue_days: number;
  entered_stage_at: string | null;
  completed_at: string | null;
  archived_at: string | null;
  lifecycle_version: number;
  enrolled_at: string;
  updated_at: string;
}

export interface LifecycleTreeBadge {
  status: LifecycleStatus;
  entry_presentation: EntryPresentation;
  type_name?: string;
  stage_name?: string;
  color_token: string;
  needs_review: boolean;
}

export interface LifecycleListResponse {
  items: NodeLifecycleDTO[];
  total: number;
  counts: {
    pool: number;
    active: number;
    needs_review: number;
    paused: number;
    done: number;
    archived: number;
  };
}

export interface StageUsageResponse {
  config_version: number;
  usage: {
    active: number;
    paused: number;
    done: number;
    archived_previous: number;
    trashed: number;
    total: number;
  };
}

export interface TypeUsageResponse {
  config_version: number;
  usage: {
    pool: number;
    active: number;
    paused: number;
    done: number;
    archived_previous: number;
    archived_pool: number;
    trashed: number;
    total: number;
  };
}

export interface LifecycleEventDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid | null;
  batch_id: Ulid | null;
  event_type: string;
  actor_type: AuthorType;
  actor_id: string;
  reason: string;
  created_at: string;
}

// ── M2: MCP Tokens, Audit, Agent Inbox & Inline Comments (PRD-04) ──

export type McpCapability = 'read' | 'write' | 'lifecycle' | 'share' | 'publish';
export type RateLimitTier = 'restricted' | 'standard' | 'elevated';

export interface SpaceScopeGrant {
  space_id: Ulid;
  capabilities: McpCapability[];
}

export interface MCPTokenSummary {
  id: Ulid;
  name: string;
  token_prefix: string;
  space_scopes: SpaceScopeGrant[];
  rate_limit_tier: RateLimitTier;
  rotated_from_token_id?: Ulid | null;
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
}

export interface CreatedMCPTokenResponse {
  token: MCPTokenSummary;
  plaintext_token: string;
}

export interface MCPAuditLogItem {
  id: Ulid;
  occurred_at: string;
  token_id: Ulid | null;
  token_prefix: string | null;
  token_name: string | null;
  session_id: string | null;
  tool_name: string;
  target_space_id: Ulid | null;
  target_node_id: Ulid | null;
  idempotency_key: string | null;
  args_redacted_summary: Record<string, unknown>;
  outcome: string;
  error_code: string | null;
  revision_before: number | null;
  revision_after: number | null;
  latency_ms: number;
}

export interface AgentProposalDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  node_title?: string;
  token_id: Ulid;
  token_name?: string;
  tool_name: string;
  base_revision: number;
  proposed_operations: Record<string, unknown>[];
  proposed_content_snapshot?: string | null;
  proposed_bundle_id?: Ulid | null;
  summary: string;
  status: 'pending' | 'approved' | 'rejected' | 'superseded' | 'expired' | 'invalidated';
  expires_at: string;
  created_at: string;
  decided_at?: string | null;
}

export interface AgentActivityItem {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  token_id: Ulid | null;
  token_name_snapshot: string;
  token_prefix_snapshot: string;
  tool_name: string;
  action_type: string;
  proposal_id?: Ulid | null;
  approval_id?: Ulid | null;
  revision_before: number | null;
  revision_after: number | null;
  summary: string;
  changed_anchors: unknown[];
  diff_stats: Record<string, unknown>;
  review_status: string;
  created_at: string;
  reviewed_at?: string | null;
}

export interface AgentInboxGroup {
  group_key: string;
  node_id: Ulid;
  space_id: Ulid;
  token_id: Ulid | null;
  token_name: string;
  token_prefix: string;
  is_folded: boolean;
  revision_from: number | null;
  revision_to: number | null;
  lines_added: number;
  lines_removed: number;
  unread_count: number;
  items: AgentActivityItem[];
  latest_at: string;
}

export interface AgentInboxResponse {
  unread_count: number;
  pending_count: number;
  pending_proposals: AgentProposalDTO[];
  pending_approvals: Record<string, unknown>[];
  groups: AgentInboxGroup[];
}

export interface InlineCommentDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  thread_root_id: Ulid;
  linked_activity_id?: Ulid | null;
  anchor_revision: number;
  anchor_type: 'heading_section' | 'artifact_file';
  anchor_payload: Record<string, unknown>;
  author_type: AuthorType;
  author_label: string;
  body_markdown: string;
  status: 'open' | 'resolved';
  created_at: string;
  resolved_at?: string | null;
}
