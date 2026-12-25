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
  lifecycle_badge: Record<string, unknown> | null;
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
  lifecycle: Record<string, unknown> | null;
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
