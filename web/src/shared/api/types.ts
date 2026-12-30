export type Ulid = string;
export type NodeKind = 'markdown' | 'html_artifact';
export type EncryptionMode = 'none' | 'e2ee_passphrase';
export type SpaceStatus = 'active' | 'archived' | 'trashed';

export interface SealedPayload {
  v: 1;
  alg: 'AES-256-GCM';
  kdf: 'PBKDF2-SHA256';
  iterations: number;
  sealed_rev?: number;
  salt_b64: string;
  nonce_b64: string;
  ciphertext_b64: string;
  hint?: string;
}

export type SecretKind = 'api_key' | 'bearer_token' | 'password' | 'ssh_key' | 'env_pair' | 'custom';
export type SecretSlot = 'header' | 'body_json';

export interface SecretAgentPolicy {
  allow_agent_use: boolean;
  allowed_hosts: string[];
  allowed_slots: SecretSlot[];
  require_approval: boolean;
}

export interface SecretSummaryDTO {
  id: Ulid;
  space_id: Ulid;
  node_id?: Ulid | null;
  slug: string;
  label: string;
  secret_kind: SecretKind;
  key_version: number;
  agent_policy: SecretAgentPolicy;
  has_value: boolean;
  handle: string;
  last_used_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface RevealSecretResponse {
  id: Ulid;
  space_id: Ulid;
  slug: string;
  label: string;
  value: string;
  revealed_at: string;
}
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
  authenticated?: boolean;
  oidc_enabled?: boolean;
  oidc_display_name?: string;
  password_login_enabled?: boolean;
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

export interface ActivityDayDTO {
  date: string;
  count: number;
  created_count: number;
  edit_count: number;
  level: 0 | 1 | 2 | 3 | 4;
}

export interface ActivityHeatmapSummaryDTO {
  total_docs: number;
  total_words: number;
  total_spaces: number;
  active_days: number;
  total_activities: number;
  current_streak: number;
  longest_streak: number;
  max_daily_count: number;
}

export interface ActivityHeatmapResponse {
  start_date: string;
  end_date: string;
  days: number;
  tz_offset_minutes: number;
  summary: ActivityHeatmapSummaryDTO;
  daily: ActivityDayDTO[];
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

export type DocType = 'document' | 'note' | 'spec' | 'journal' | 'artifact_page' | 'canvas';

export type CustomFieldType = 'text' | 'select' | 'date' | 'url' | 'checkbox';

export interface CustomFieldDef {
  key: string;
  label: string;
  type: CustomFieldType;
  options?: string[];
  placeholder?: string;
}

export interface CanvasDetail {
  node_id: Ulid;
  space_id: Ulid;
  title: string;
  schema_version: number;
  scene_json: Record<string, unknown>;
  semantic_json?: SemanticDiagram | null;
  preview_svg: string;
  revision: number;
  updated_by_type: string;
  updated_by_id: string;
  created_at: string;
  updated_at: string;
}

export interface SemanticNode {
  id: string;
  label: string;
  subtitle?: string;
  shape?: 'rectangle' | 'diamond' | 'ellipse' | 'database';
  tone?: 'blue' | 'teal' | 'green' | 'amber' | 'orange' | 'rose' | 'purple' | 'slate';
}

export interface SemanticGroup {
  id: string;
  label: string;
  tone?: string;
  node_ids: string[];
}

export interface SemanticEdge {
  from: string;
  to: string;
  label?: string;
  dashed?: boolean;
  bidirectional?: boolean;
}

export interface SemanticDiagram {
  title?: string;
  direction?: 'LR' | 'TB';
  style?: 'clean' | 'sketch';
  groups?: SemanticGroup[];
  nodes: SemanticNode[];
  edges?: SemanticEdge[];
}

export interface SemanticCanvasResult {
  node_id: Ulid;
  space_id: Ulid;
  space_slug: string;
  title: string;
  canvas_revision: number;
  element_count: number;
  embed_markdown: string;
  preview_svg: string;
}

export interface DocumentCover {
  type: 'gradient' | 'asset';
  preset?: string;
  asset_ref?: string;
  position_y?: number;
}

export interface LastEditorInfo {
  author_type: 'owner' | 'agent' | 'system';
  author_id?: string;
  display_name: string;
  token_prefix?: string;
  avatar_kind?: AgentAvatarKind;
  avatar_emoji?: string;
  avatar_color_token?: string;
  avatar_url?: string;
}

export interface TreeNodeSummary {
  id: Ulid;
  space_id: Ulid;
  parent_id: Ulid | null;
  node_kind: NodeKind;
  doc_type: DocType;
  item_type_id?: Ulid | null;
  title: string;
  slug: string;
  icon: SpaceIcon | null;
  sort_order: string;
  current_revision: number;
  encryption_mode?: EncryptionMode;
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
  encrypted_payload?: SealedPayload | null;
  content_hash: string;
  active_artifact_bundle_id: Ulid | null;
  cover: DocumentCover | null;
  meta: Record<string, unknown>;
  tags: string[];
  word_count: number;
  ancestors: AncestorRef[];
  lifecycle: NodeLifecycleDTO | null;
  last_edited_by?: LastEditorInfo | null;
  created_at: string;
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
  broken_embedded_artifact_count?: number;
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

export interface RevisionAuthorProfile {
  display_name: string;
  token_name?: string;
  token_prefix?: string;
  avatar_kind: AgentAvatarKind;
  avatar_emoji?: string;
  avatar_color_token: string;
  avatar_url?: string;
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
  author_profile?: RevisionAuthorProfile | null;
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
  workflow_enabled: boolean;
  custom_fields: CustomFieldDef[];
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

export type McpCapability = 'read' | 'write' | 'lifecycle' | 'share' | 'publish' | 'space_admin' | 'secret_use';
export type McpGlobalCapability = 'space_admin';
export type RateLimitTier = 'restricted' | 'standard' | 'elevated';
export type AgentAvatarKind = 'initials' | 'emoji' | 'image';

export interface AgentProfile {
  display_name: string;
  avatar_kind: AgentAvatarKind;
  avatar_emoji?: string;
  avatar_color_token: string;
  avatar_url?: string;
  profile_locked: boolean;
  profile_updated_at?: string | null;
}

export interface SpaceScopeGrant {
  space_id: Ulid;
  capabilities: McpCapability[];
}

export interface MCPTokenSummary {
  id: Ulid;
  name: string;
  token_prefix: string;
  space_scopes: SpaceScopeGrant[];
  global_capabilities: McpGlobalCapability[];
  rate_limit_tier: RateLimitTier;
  auth_source?: 'manual' | 'oauth';
  rotated_from_token_id?: Ulid | null;
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
  agent_profile?: AgentProfile;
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
  agent_profile?: AgentProfile;
}

export type ProposalMergeStatus = 'clean_ff' | 'can_rebase' | 'conflict';
export type ProposalMergeStrategy = 'strict' | 'rebase' | 'force_overwrite';

export interface ProposalMergeConflict {
  base_start_line: number;
  base_end_line: number;
  base_lines: string[];
  ours_lines: string[];
  theirs_lines: string[];
}

export interface ProposalPreviewDTO {
  proposal_id: Ulid;
  node_id: Ulid;
  base_revision: number;
  current_revision: number;
  merge_status: ProposalMergeStatus;
  merge_method?: 'fast_forward' | 'three_way' | 'semantic_replay' | 'none';
  proposal_diff: string;
  apply_diff: string;
  conflicts: ProposalMergeConflict[];
}

export interface AgentProposalDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  node_title?: string;
  token_id: Ulid;
  token_name?: string;
  token_prefix?: string;
  agent_profile?: AgentProfile;
  tool_name: string;
  base_revision: number;
  current_revision?: number;
  merge_status?: ProposalMergeStatus;
  merge_note?: string;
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

export interface PendingApprovalDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  node_title?: string;
  token_id: Ulid;
  token_name?: string;
  token_prefix?: string;
  agent_profile?: AgentProfile;
  action_kind: 'create_share_link' | 'trigger_publish_target';
  snapshot_revision: number;
  snapshot_content_sha256: string;
  sanitized_params: Record<string, unknown>;
  has_password: boolean;
  status: 'pending' | 'approved' | 'rejected' | 'expired' | 'invalidated';
  expires_at: string;
  created_at: string;
  decided_at?: string | null;
}

export interface AgentInboxResponse {
  unread_count: number;
  pending_count: number;
  pending_proposals: AgentProposalDTO[];
  pending_approvals: PendingApprovalDTO[];
  groups: AgentInboxGroup[];
  agent_profiles?: Record<string, AgentProfile>;
}

export interface PendingCommentQuote {
  quote: string;
  prefix: string;
  suffix: string;
}

export interface InlineCommentDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  thread_root_id: Ulid;
  linked_activity_id?: Ulid | null;
  anchor_revision: number;
  anchor_type: 'heading_section' | 'artifact_file' | 'text_quote';
  anchor_payload: Record<string, unknown>;
  author_type: AuthorType;
  author_label: string;
  body_markdown: string;
  status: 'open' | 'resolved';
  created_at: string;
  resolved_at?: string | null;
}

// ── M3: Controlled Egress, Shares & PublishTargets (PRD-05) ──

export interface ShareDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  node_title?: string;
  node_kind?: NodeKind;
  space_slug?: string;
  space_name?: string;
  short_code: string;
  custom_slug?: string | null;
  share_url: string;
  scope_mode: 'single_node' | 'subtree';
  snapshot_mode: 'live' | 'pinned_revision';
  included_embedded_node_ids: string[];
  status: 'active' | 'suspended_by_policy' | 'expired' | 'revoked';
  has_password: boolean;
  password_version: number;
  expires_at?: string | null;
  show_toc: boolean;
  allow_raw_download: boolean;
  view_count: number;
  last_accessed_at?: string | null;
  created_by: string;
  created_at: string;
  revoked_at?: string | null;
  revoke_reason?: string | null;
}

export interface PublishTargetDTO {
  id: Ulid;
  name: string;
  slug: string;
  description: string;
  endpoint_url: string;
  auth_type: 'hmac_sha256' | 'bearer' | 'hmac_and_bearer';
  secret_fingerprint: string;
  supported_actions: Array<'draft' | 'publish' | 'unpublish'>;
  supported_node_types: string[];
  timeout_ms: number;
  max_retries: number;
  asset_url_ttl_sec: number;
  custom_headers: Record<string, string>;
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface PingTargetResponse {
  ok: boolean;
  http_status: number;
  latency_ms: number;
  error_code?: string;
  error_message?: string;
  response_excerpt?: string;
}

export interface PublicationDTO {
  id: Ulid;
  space_id: Ulid;
  node_id: Ulid;
  target_id: Ulid;
  target_name?: string;
  target_slug?: string;
  supported_actions?: Array<'draft' | 'publish' | 'unpublish'>;
  remote_state: 'none' | 'draft' | 'published' | 'unpublished';
  delivery_state: 'idle' | 'pending' | 'failed';
  is_stale: boolean;
  last_action?: string | null;
  pending_snapshot_rev?: number | null;
  published_revision?: number | null;
  external_id?: string | null;
  external_url?: string | null;
  ext_meta: Record<string, unknown>;
  policy_detached: boolean;
  allow_one_time_unpublish: boolean;
  last_error_code?: string | null;
  last_error_message?: string | null;
  attempt_count: number;
  last_synced_at?: string | null;
  updated_at: string;
}

export interface PublishDeliveryLogDTO {
  delivery_id: Ulid;
  publication_id: Ulid;
  node_id: Ulid;
  action: string;
  idempotency_key: string;
  snapshot_revision: number;
  attempt_no: number;
  http_status?: number | null;
  latency_ms?: number | null;
  error_code?: string | null;
  response_excerpt: string;
  is_aborted: boolean;
  created_at: string;
}

// ── M4: Storage/Sync SPI, Snapshots & Portable Bundle v1.0 (PRD-06) ──

export interface SyncHealthSummary {
  overall_state: 'none' | 'ok' | 'running' | 'degraded' | 'auth_error' | 'paused';
  target_count: number;
  enabled_count: number;
  error_count: number;
  last_sync_at?: string | null;
}

export type SyncSchedulePreset = 'manual' | 'on_change' | 'cron' | 'every_6h' | 'daily_03' | 'weekly_sun_03';

export interface StorageEndpointConfigPreview {
  root_path?: string;
  endpoint?: string;
  region?: string;
  bucket?: string;
  prefix?: string;
  use_path_style?: boolean;
  insecure_skip_verify?: boolean;
  timeout_seconds?: number;
  has_credentials?: boolean;
}

export interface StorageEndpointDTO {
  id: Ulid;
  name: string;
  driver_type: 'local_fs' | 's3_compatible';
  endpoint_summary: string;
  policy_count: number;
  config_preview: StorageEndpointConfigPreview;
  created_at: string;
  updated_at: string;
}

export interface SyncTargetDTO {
  id: Ulid;
  endpoint_id?: Ulid | null;
  endpoint_name: string;
  sub_path: string;
  name: string;
  driver_type: 'local_fs' | 's3_compatible';
  mode: 'readable_mirror' | 'full_snapshot';
  direction: 'one_way_export';
  scope_mode: 'all_spaces' | 'selected_spaces';
  space_ids: string[];
  on_space_trash: string;
  link_render_mode: string;
  enabled: boolean;
  status: 'idle' | 'running' | 'degraded' | 'auth_error' | 'paused';
  needs_full_reconcile: boolean;
  debounce_sec: number;
  reconcile_cron: string;
  schedule_preset: SyncSchedulePreset;
  retention_keep_last: number;
  encryption_policy: { mode: 'none' | 'age'; recipients?: string[] };
  endpoint_summary: string;
  last_run_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface DiagnosticStep {
  step: string;
  ok: boolean;
  latency_ms: number;
  message: string;
}

export interface ConnectionDiagnostic {
  ok: boolean;
  steps: DiagnosticStep[];
}

export interface SyncRunDTO {
  id: Ulid;
  target_id: Ulid;
  trigger: string;
  status: string;
  started_at: string;
  finished_at?: string | null;
  duration_ms?: number | null;
  added_count: number;
  updated_count: number;
  deleted_count: number;
  skipped_count: number;
  error_count: number;
  bytes_transferred: number;
  error_summary: string;
}

export interface SyncErrorLogDTO {
  id: Ulid;
  run_id: Ulid;
  target_id: Ulid;
  entity_type: string;
  remote_key: string;
  error_code: string;
  http_status?: number | null;
  message_sanitized: string;
  created_at: string;
}

export interface ExportJobDTO {
  id: Ulid;
  requested_by: string;
  scope_mode: 'single_space' | 'all_spaces';
  space_id?: string | null;
  status: 'queued' | 'running' | 'ready' | 'failed' | 'expired';
  zip_sha256?: string | null;
  total_bytes: number;
  expires_at: string;
  created_at: string;
  finished_at?: string | null;
}

export interface ImportDryRunReport {
  plan_id: Ulid;
  importer_type: 'portable_bundle' | 'markdown_folder';
  bundle_sha256: string;
  space_count: number;
  node_count: number;
  asset_count: number;
  collisions: string[];
  broken_links: string[];
  warnings: string[];
  safe_policy_default: boolean;
  expires_at: string;
}

export interface ImportBatchDTO {
  id: Ulid;
  plan_id: Ulid;
  idempotency_key: string;
  target_space_id?: string | null;
  conflict_policy: string;
  status: string;
  summary_json: Record<string, number>;
  error_message: string;
  started_at: string;
  finished_at?: string | null;
}

export interface RollbackConflict {
  class: string;
  entity_type: string;
  entity_id: string;
  message: string;
}

export interface RollbackPreflightReport {
  batch_id: Ulid;
  safe_ok: boolean;
  conflicts: RollbackConflict[];
}
