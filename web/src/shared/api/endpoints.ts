import { apiFetch, setCsrfToken } from './client';
import type {
  ActivityHeatmapResponse,
  AgentInboxResponse,
  AgentProposalDTO,
  ProposalMergeStrategy,
  ProposalPreviewDTO,
  ArtifactFileContentResponse,
  ArtifactFilesResponse,
  ArtifactSessionResponse,
  ArtifactUploadResponse,
  AuthStatusResponse,
  CanvasDetail,
  ChangeSource,
  CreatedMCPTokenResponse,
  CspProfile,
  CustomFieldDef,
  DocType,
  DocumentCover,
  SemanticCanvasResult,
  SemanticDiagram,
  EntryPresentation,
  InlineCommentDTO,
  ItemTypeDTO,
  LifecycleConfigResponse,
  LifecycleEventDTO,
  LifecycleListResponse,
  LifecycleStatus,
  MCPAuditLogItem,
  MCPTokenSummary,
  PendingApprovalDTO,
  PingTargetResponse,
  PublicationDTO,
  PublishDeliveryLogDTO,
  PublishTargetDTO,
  ShareDTO,
  ConnectionDiagnostic,
  ExportJobDTO,
  ImportBatchDTO,
  ImportDryRunReport,
  RollbackPreflightReport,
  StorageEndpointDTO,
  SyncErrorLogDTO,
  SyncHealthSummary,
  SyncRunDTO,
  SyncSchedulePreset,
  SyncTargetDTO,
  MediaPreflightResponse,
  MediaUploadResponse,
  MoveNodePreflightResponse,
  MoveNodeRequest,
  MoveNodeResponse,
  NodeDetail,
  NodeLifecycleDTO,
  NodeLinksResponse,
  NodeRevisionDetail,
  NodeRevisionSummary,
  PolicyPreset,
  RateLimitTier,
  RevealSecretResponse,
  ReviewMode,
  SealedPayload,
  SearchResponse,
  SecretAgentPolicy,
  SecretKind,
  SecretSummaryDTO,
  SessionResponse,
  SpaceEgressPolicy,
  SpaceIcon,
  SpaceScopeGrant,
  SpaceSummary,
  StageDTO,
  StageUsageResponse,
  TrashItem,
  TreeNodeSummary,
  TreeResponse,
  TypeUsageResponse,
} from './types';

export const authApi = {
  status: () => apiFetch<AuthStatusResponse>('/api/v1/auth/status'),
  session: async () => {
    const s = await apiFetch<SessionResponse>('/api/v1/auth/session');
    if (s.csrf_token) setCsrfToken(s.csrf_token);
    return s;
  },
  setup: async (payload: { email: string; display_name: string; password: string }) => {
    const s = await apiFetch<SessionResponse>('/api/v1/auth/setup', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
    if (s.csrf_token) setCsrfToken(s.csrf_token);
    return s;
  },
  login: async (payload: { email: string; password: string }) => {
    const s = await apiFetch<SessionResponse>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
    if (s.csrf_token) setCsrfToken(s.csrf_token);
    return s;
  },
  logout: async () => {
    await apiFetch<void>('/api/v1/auth/logout', { method: 'POST' });
    setCsrfToken('');
  },
  activityHeatmap: (days = 365, tzOffsetMinutes = -new Date().getTimezoneOffset()) => {
    const q = new URLSearchParams({
      days: String(days),
      tz_offset: String(tzOffsetMinutes),
    });
    return apiFetch<ActivityHeatmapResponse>(`/api/v1/auth/activity-heatmap?${q.toString()}`);
  },
};

export const spacesApi = {
  list: (includeTrashed = false) =>
    apiFetch<{ items: SpaceSummary[] }>(`/api/v1/spaces${includeTrashed ? '?include_trashed=true' : ''}`),
  create: (payload: { name: string; slug: string; description?: string; policy_preset?: PolicyPreset; icon?: SpaceIcon }) =>
    apiFetch<SpaceSummary>('/api/v1/spaces', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  update: (spaceId: string, payload: Partial<Pick<SpaceSummary, 'name' | 'description' | 'sort_order' | 'enabled_modules' | 'icon'>>) =>
    apiFetch<SpaceSummary>(`/api/v1/spaces/${spaceId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  updateEgressPolicy: (
    spaceId: string,
    payload: {
      expected_policy_version: number;
      policy_preset?: PolicyPreset;
      egress_policy: SpaceEgressPolicy;
      cascade_action?: 'suspend' | 'revoke_all';
      confirm_detach_publications?: boolean;
      allow_one_time_unpublish?: boolean;
    }
  ) =>
    apiFetch<SpaceSummary>(`/api/v1/spaces/${spaceId}/egress-policy`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  archive: (spaceId: string) =>
    apiFetch<SpaceSummary>(`/api/v1/spaces/${spaceId}/archive`, { method: 'POST' }),
  unarchive: (spaceId: string) =>
    apiFetch<SpaceSummary>(`/api/v1/spaces/${spaceId}/unarchive`, { method: 'POST' }),
  deletePreflight: (spaceId: string) =>
    apiFetch<{ space_id: string; active_node_count: number; trashed_node_count: number; media_blob_count: number }>(
      `/api/v1/spaces/${spaceId}/delete-preflight`
    ),
  softDelete: (spaceId: string, confirmSpaceName: string) =>
    apiFetch<SpaceSummary>(`/api/v1/spaces/${spaceId}`, {
      method: 'DELETE',
      body: JSON.stringify({ confirm_space_name: confirmSpaceName }),
    }),
  restore: (spaceId: string) =>
    apiFetch<{ space: SpaceSummary; slug_renamed: boolean }>(`/api/v1/spaces/${spaceId}/restore`, {
      method: 'POST',
    }),
};

export const nodesApi = {
  tree: (spaceId: string, opts?: { parentId?: string; depth?: number }) => {
    const qs = new URLSearchParams();
    if (opts?.parentId) qs.set('parent_id', opts.parentId);
    if (opts?.depth) qs.set('depth', String(opts.depth));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiFetch<TreeResponse>(`/api/v1/spaces/${spaceId}/tree${suffix}`);
  },
  trash: (spaceId: string) =>
    apiFetch<{ items: TrashItem[] }>(`/api/v1/spaces/${spaceId}/trash`),
  get: (nodeId: string) => apiFetch<NodeDetail>(`/api/v1/nodes/${nodeId}`),
  create: (
    spaceId: string,
    payload: {
      parent_id?: string | null;
      doc_type?: DocType;
      title: string;
      icon?: { type: 'lucide' | 'emoji'; value: string; color_token?: string } | null;
      cover?: DocumentCover | null;
      meta?: Record<string, unknown>;
      content_md?: string;
      tags?: string[];
    }
  ) =>
    apiFetch<NodeDetail>(`/api/v1/spaces/${spaceId}/nodes`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateContent: (
    nodeId: string,
    payload: {
      expected_revision: number;
      title?: string;
      content_md: string;
      change_source: ChangeSource;
      is_checkpoint?: boolean;
      summary?: string;
    }
  ) =>
    apiFetch<NodeDetail>(`/api/v1/nodes/${nodeId}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  updateMetadata: (
    nodeId: string,
    payload: {
      expected_revision: number;
      doc_type?: DocType;
      item_type_id?: string | null;
      title?: string;
      slug?: string;
      icon?: { type: 'lucide' | 'emoji'; value: string; color_token?: string } | null;
      cover?: DocumentCover | null;
      meta?: Record<string, unknown>;
      tags?: string[];
    }
  ) =>
    apiFetch<TreeNodeSummary>(`/api/v1/nodes/${nodeId}/metadata`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  seal: (
    nodeId: string,
    payload: {
      expected_revision: number;
      title?: string;
      encrypted_payload: SealedPayload;
    }
  ) =>
    apiFetch<NodeDetail>(`/api/v1/nodes/${nodeId}/seal`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateSealed: (
    nodeId: string,
    payload: {
      expected_revision: number;
      title?: string;
      encrypted_payload: SealedPayload;
      summary?: string;
    }
  ) =>
    apiFetch<NodeDetail>(`/api/v1/nodes/${nodeId}/sealed-content`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  unseal: (
    nodeId: string,
    payload: {
      expected_revision: number;
      title?: string;
      content_md: string;
    }
  ) =>
    apiFetch<NodeDetail>(`/api/v1/nodes/${nodeId}/unseal`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  remove: (nodeId: string, mode: 'cascade_trash' | 'reparent_children' = 'cascade_trash') =>
    apiFetch<{ deleted_count: number }>(`/api/v1/nodes/${nodeId}?mode=${mode}`, {
      method: 'DELETE',
    }),
  restore: (nodeId: string) =>
    apiFetch<{ node: NodeDetail; fallback_to_root: boolean }>(`/api/v1/nodes/${nodeId}/restore`, {
      method: 'POST',
    }),
  purge: (nodeId: string) =>
    apiFetch<{ purged_count: number }>(`/api/v1/nodes/${nodeId}/purge`, { method: 'DELETE' }),
  movePreflight: (nodeId: string, targetSpaceId: string, targetParentId?: string | null) =>
    apiFetch<MoveNodePreflightResponse>(`/api/v1/nodes/${nodeId}/move/preflight`, {
      method: 'POST',
      body: JSON.stringify({ target_space_id: targetSpaceId, target_parent_id: targetParentId ?? null }),
    }),
  move: (nodeId: string, payload: MoveNodeRequest) =>
    apiFetch<MoveNodeResponse>(`/api/v1/nodes/${nodeId}/move`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  revisions: (nodeId: string) =>
    apiFetch<{ items: NodeRevisionSummary[] }>(`/api/v1/nodes/${nodeId}/revisions`),
  revisionDetail: (nodeId: string, rev: number) =>
    apiFetch<NodeRevisionDetail>(`/api/v1/nodes/${nodeId}/revisions/${rev}`),
  revisionDiff: (nodeId: string, from: number, to: number) =>
    apiFetch<{ from: number; to: number; diff: string }>(
      `/api/v1/nodes/${nodeId}/revisions/diff?from=${from}&to=${to}`
    ),
  revert: (nodeId: string, payload: { expected_revision: number; target_revision: number }) =>
    apiFetch<NodeDetail>(`/api/v1/nodes/${nodeId}/revert`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  links: (nodeId: string) => apiFetch<NodeLinksResponse>(`/api/v1/nodes/${nodeId}/links`),
  search: (q: string, opts?: { spaceId?: string; limit?: number; includeArchived?: boolean }) => {
    const qs = new URLSearchParams({ q });
    if (opts?.spaceId) qs.set('space_id', opts.spaceId);
    if (opts?.limit) qs.set('limit', String(opts.limit));
    if (opts?.includeArchived) qs.set('include_archived', 'true');
    return apiFetch<SearchResponse>(`/api/v1/search?${qs.toString()}`);
  },
};

export const mediaApi = {
  preflight: (spaceId: string, payload: { sha256: string; byte_size: number; filename: string }) =>
    apiFetch<MediaPreflightResponse>(`/api/v1/spaces/${spaceId}/media/preflight`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  upload: (spaceId: string, file: File, stripExif = false) => {
    const fd = new FormData();
    fd.append('file', file);
    if (stripExif) fd.append('strip_exif', 'true');
    return apiFetch<MediaUploadResponse>(`/api/v1/spaces/${spaceId}/media`, {
      method: 'POST',
      body: fd,
    });
  },
  hashUrl: (spaceId: string, sha256: string) => `/api/v1/spaces/${spaceId}/media/by-hash/${sha256}`,
};

export const artifactsApi = {
  upload: (
    spaceId: string,
    file: File,
    opts?: { parentId?: string | null; title?: string; entryPath?: string; cspProfile?: CspProfile }
  ) => {
    const fd = new FormData();
    fd.append('file', file);
    if (opts?.parentId) fd.append('parent_id', opts.parentId);
    if (opts?.title) fd.append('title', opts.title);
    if (opts?.entryPath) fd.append('entry_path', opts.entryPath);
    if (opts?.cspProfile) fd.append('csp_profile', opts.cspProfile);
    if (file.name.toLowerCase().endsWith('.zip')) {
      fd.append('bundle_kind', 'multi_file');
    } else {
      fd.append('bundle_kind', 'single_file');
    }
    return apiFetch<ArtifactUploadResponse>(`/api/v1/spaces/${spaceId}/artifacts`, {
      method: 'POST',
      body: fd,
    });
  },
  confirmStaged: (
    spaceId: string,
    payload: {
      staging_upload_id: string;
      entry_path: string;
      title?: string;
      parent_id?: string | null;
      csp_profile?: CspProfile;
    }
  ) =>
    apiFetch<ArtifactUploadResponse>(`/api/v1/spaces/${spaceId}/artifacts`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateSingle: (nodeId: string, payload: { expected_revision: number; content_html: string; summary?: string }) =>
    apiFetch<ArtifactUploadResponse>(`/api/v1/nodes/${nodeId}/artifact`, {
      method: 'PUT',
      body: JSON.stringify({ ...payload, change_source: 'web_manual' }),
    }),
  updateFile: (nodeId: string, expectedRevision: number, file: File, entryPath?: string) => {
    const fd = new FormData();
    fd.append('expected_revision', String(expectedRevision));
    fd.append('file', file);
    if (entryPath) fd.append('entry_path', entryPath);
    return apiFetch<ArtifactUploadResponse>(`/api/v1/nodes/${nodeId}/artifact`, {
      method: 'PUT',
      body: fd,
    });
  },
  session: (nodeId: string, revision?: number) =>
    apiFetch<ArtifactSessionResponse>(`/api/v1/nodes/${nodeId}/artifact-session`, {
      method: 'POST',
      body: JSON.stringify(revision ? { revision } : {}),
    }),
  files: (nodeId: string, revision?: number) =>
    apiFetch<ArtifactFilesResponse>(`/api/v1/nodes/${nodeId}/artifact/files${revision ? `?revision=${revision}` : ''}`),
  fileContent: (nodeId: string, relPath: string, revision?: number) => {
    const qs = new URLSearchParams({ path: relPath });
    if (revision) qs.set('revision', String(revision));
    return apiFetch<ArtifactFileContentResponse>(`/api/v1/nodes/${nodeId}/artifact/files/content?${qs.toString()}`);
  },
  downloadUrl: (nodeId: string, revision?: number) =>
    `/api/v1/nodes/${nodeId}/artifact/download${revision ? `?revision=${revision}` : ''}`,
  updateSecurity: (nodeId: string, cspProfile: CspProfile, confirmRisk: boolean) =>
    apiFetch<{ csp_profile: CspProfile }>(`/api/v1/nodes/${nodeId}/artifact/security`, {
      method: 'PATCH',
      body: JSON.stringify({ csp_profile: cspProfile, confirm_external_media_risk: confirmRisk }),
    }),
};

// ── M2: Orthogonal Lifecycle API (PRD-03) ──

export const lifecycleApi = {
  getConfig: (spaceId: string) =>
    apiFetch<LifecycleConfigResponse>(`/api/v1/spaces/${spaceId}/lifecycle/config`),
  createType: (
    spaceId: string,
    payload: {
      name: string;
      slug: string;
      color_token: string;
      icon: string;
      default_review_days?: number | null;
      is_default?: boolean;
      stages: Array<{ name: string; slug: string; color_token: string; sort_order?: number; is_initial?: boolean }>;
    }
  ) =>
    apiFetch<ItemTypeDTO>(`/api/v1/spaces/${spaceId}/lifecycle/types`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateType: (
    spaceId: string,
    typeId: string,
    payload: {
      expected_config_version: number;
      name?: string;
      color_token?: string;
      icon?: string;
      default_review_days?: number | null;
      clear_review_days?: boolean;
      is_default?: boolean;
    }
  ) =>
    apiFetch<ItemTypeDTO>(`/api/v1/spaces/${spaceId}/lifecycle/types/${typeId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  typeUsage: (spaceId: string, typeId: string) =>
    apiFetch<TypeUsageResponse>(`/api/v1/spaces/${spaceId}/lifecycle/types/${typeId}/usage`),
  deleteType: (
    spaceId: string,
    typeId: string,
    payload: {
      expected_config_version: number;
      strategy: 'migrate_to_type' | 'demote_to_pool' | 'detach_lifecycle';
      target_item_type_id?: string;
      fallback_stage_id?: string;
      stage_mapping?: Record<string, string>;
    }
  ) =>
    apiFetch<{ affected_count: number; config_version: number }>(
      `/api/v1/spaces/${spaceId}/lifecycle/types/${typeId}`,
      { method: 'DELETE', body: JSON.stringify(payload) }
    ),
  createStage: (
    spaceId: string,
    typeId: string,
    payload: { name: string; slug: string; color_token: string; sort_order?: number; is_initial?: boolean }
  ) =>
    apiFetch<StageDTO>(`/api/v1/spaces/${spaceId}/lifecycle/types/${typeId}/stages`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateStage: (
    spaceId: string,
    stageId: string,
    payload: { expected_config_version: number; name?: string; color_token?: string; sort_order?: number; is_initial?: boolean }
  ) =>
    apiFetch<StageDTO>(`/api/v1/spaces/${spaceId}/lifecycle/stages/${stageId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  stageUsage: (spaceId: string, stageId: string) =>
    apiFetch<StageUsageResponse>(`/api/v1/spaces/${spaceId}/lifecycle/stages/${stageId}/usage`),
  deleteStage: (spaceId: string, stageId: string, payload: { expected_config_version: number; target_stage_id: string }) =>
    apiFetch<{ affected_count: number; config_version: number }>(
      `/api/v1/spaces/${spaceId}/lifecycle/stages/${stageId}`,
      { method: 'DELETE', body: JSON.stringify(payload) }
    ),
  capture: (
    spaceId: string,
    payload: {
      title: string;
      body?: string;
      target: 'pool' | 'active';
      item_type_id?: string | null;
      stage_id?: string | null;
      parent_id?: string | null;
      entry_presentation?: EntryPresentation;
      review_mode?: ReviewMode;
      review_days_override?: number | null;
      is_pinned?: boolean;
    }
  ) =>
    apiFetch<{ node: NodeDetail; lifecycle: NodeLifecycleDTO }>(`/api/v1/spaces/${spaceId}/lifecycle/capture`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listItems: (
    spaceId: string,
    params: {
      view: 'pool' | 'active' | 'board' | 'archive';
      status?: string;
      item_type_id?: string;
      stage_id?: string;
      needs_review?: boolean;
      is_pinned?: boolean;
      q?: string;
      sort?: string;
      include_paused?: boolean;
      limit?: number;
      offset?: number;
    }
  ) => {
    const qs = new URLSearchParams({ view: params.view });
    if (params.status) qs.set('status', params.status);
    if (params.item_type_id) qs.set('item_type_id', params.item_type_id);
    if (params.stage_id) qs.set('stage_id', params.stage_id);
    if (params.needs_review !== undefined) qs.set('needs_review', String(params.needs_review));
    if (params.is_pinned !== undefined) qs.set('is_pinned', String(params.is_pinned));
    if (params.q) qs.set('q', params.q);
    if (params.sort) qs.set('sort', params.sort);
    if (params.include_paused) qs.set('include_paused', 'true');
    if (params.limit) qs.set('limit', String(params.limit));
    if (params.offset) qs.set('offset', String(params.offset));
    return apiFetch<LifecycleListResponse>(`/api/v1/spaces/${spaceId}/lifecycle/items?${qs.toString()}`);
  },
  batchArchiveDone: (spaceId: string, payload: { item_type_id?: string | null; node_ids?: string[] }) =>
    apiFetch<{ batch_id: string; affected_count: number; undo_until: string }>(
      `/api/v1/spaces/${spaceId}/lifecycle/batches/archive-done`,
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  undoBatch: (spaceId: string, batchId: string) =>
    apiFetch<{ restored_count: number; skipped: Array<{ node_id: string; reason: string }> }>(
      `/api/v1/spaces/${spaceId}/lifecycle/batches/${batchId}/undo`,
      { method: 'POST' }
    ),
  batchTriage: (
    spaceId: string,
    payload: {
      action: 'activate' | 'archive' | 'detach';
      node_ids: string[];
      item_type_id?: string | null;
      stage_id?: string | null;
    }
  ) =>
    apiFetch<{ affected_count: number; skipped: Array<{ node_id: string; reason: string }> }>(
      `/api/v1/spaces/${spaceId}/lifecycle/batches/triage`,
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  getNode: (nodeId: string) => apiFetch<NodeLifecycleDTO>(`/api/v1/nodes/${nodeId}/lifecycle`),
  enroll: (
    nodeId: string,
    payload: {
      status: 'pool' | 'active';
      item_type_id?: string | null;
      stage_id?: string | null;
      review_mode?: ReviewMode;
      review_days_override?: number | null;
      is_pinned?: boolean;
    }
  ) =>
    apiFetch<NodeLifecycleDTO>(`/api/v1/nodes/${nodeId}/lifecycle`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateNode: (
    nodeId: string,
    payload: {
      expected_lifecycle_version: number;
      status?: LifecycleStatus;
      item_type_id?: string | null;
      clear_item_type?: boolean;
      stage_id?: string | null;
      entry_presentation?: EntryPresentation;
      is_pinned?: boolean;
      review_mode?: ReviewMode;
      review_days_override?: number | null;
      reason?: string;
    }
  ) =>
    apiFetch<NodeLifecycleDTO>(`/api/v1/nodes/${nodeId}/lifecycle`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  detach: (nodeId: string, expectedLifecycleVersion: number) =>
    apiFetch<void>(`/api/v1/nodes/${nodeId}/lifecycle?expected_lifecycle_version=${expectedLifecycleVersion}`, {
      method: 'DELETE',
    }),
  reviewCheckin: (nodeId: string, expectedLifecycleVersion: number, note = '') =>
    apiFetch<NodeLifecycleDTO>(`/api/v1/nodes/${nodeId}/lifecycle/review-checkin`, {
      method: 'POST',
      body: JSON.stringify({ expected_lifecycle_version: expectedLifecycleVersion, note }),
    }),
  restore: (
    nodeId: string,
    payload: { expected_lifecycle_version: number; mode: 'previous' | 'reactivate'; item_type_id?: string | null; stage_id?: string | null }
  ) =>
    apiFetch<NodeLifecycleDTO>(`/api/v1/nodes/${nodeId}/lifecycle/restore`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  events: (nodeId: string) =>
    apiFetch<{ events: LifecycleEventDTO[] }>(`/api/v1/nodes/${nodeId}/lifecycle/events`),
};

// ── M2: MCP Tokens & Audit Control Plane (PRD-04) ──

export const mcpApi = {
  listTokens: () => apiFetch<{ tokens: MCPTokenSummary[] }>('/api/v1/mcp/tokens'),
  createToken: (payload: {
    name: string;
    space_scopes: SpaceScopeGrant[];
    global_capabilities?: string[];
    rate_limit_tier: RateLimitTier;
    expires_in_days?: number | null;
  }) =>
    apiFetch<CreatedMCPTokenResponse>('/api/v1/mcp/tokens', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  rotateToken: (tokenId: string, gracePeriodHours = 0) =>
    apiFetch<CreatedMCPTokenResponse>(`/api/v1/mcp/tokens/${tokenId}/rotate`, {
      method: 'POST',
      body: JSON.stringify({ grace_period_hours: gracePeriodHours }),
    }),
  revokeToken: (tokenId: string) =>
    apiFetch<void>(`/api/v1/mcp/tokens/${tokenId}/revoke`, { method: 'POST' }),
  updateTokenProfile: (
    tokenId: string,
    payload: {
      display_name?: string;
      avatar_kind?: 'initials' | 'emoji' | 'image';
      avatar_emoji?: string;
      avatar_color_token?: string;
      clear_avatar?: boolean;
      profile_locked?: boolean;
    }
  ) =>
    apiFetch<{ token: MCPTokenSummary }>(`/api/v1/mcp/tokens/${tokenId}/profile`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  uploadTokenAvatar: (tokenId: string, file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return apiFetch<{ token: MCPTokenSummary }>(`/api/v1/mcp/tokens/${tokenId}/avatar`, {
      method: 'POST',
      body: fd,
    });
  },
  deleteTokenAvatar: (tokenId: string) =>
    apiFetch<{ token: MCPTokenSummary }>(`/api/v1/mcp/tokens/${tokenId}/avatar`, {
      method: 'DELETE',
    }),
  auditLogs: (params?: { tokenId?: string; spaceId?: string; toolName?: string; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.tokenId) qs.set('token_id', params.tokenId);
    if (params?.spaceId) qs.set('space_id', params.spaceId);
    if (params?.toolName) qs.set('tool_name', params.toolName);
    if (params?.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiFetch<{ logs: MCPAuditLogItem[] }>(`/api/v1/mcp/audit-logs${suffix}`);
  },
};

// ── M2: Agent Inbox & Proposals API (PRD-04) ──

export const agentInboxApi = {
  list: (params?: { spaceId?: string; status?: string; tokenId?: string; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.spaceId) qs.set('space_id', params.spaceId);
    if (params?.status) qs.set('status', params.status);
    if (params?.tokenId) qs.set('token_id', params.tokenId);
    if (params?.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiFetch<AgentInboxResponse>(`/api/v1/agent-inbox${suffix}`);
  },
  markRead: (activityId: string) =>
    apiFetch<void>(`/api/v1/agent-inbox/activities/${activityId}/read`, { method: 'POST' }),
  markAllRead: (spaceId = '') =>
    apiFetch<{ updated_count: number }>('/api/v1/agent-inbox/read-all', {
      method: 'POST',
      body: JSON.stringify({ space_id: spaceId }),
    }),
  accept: (activityId: string) =>
    apiFetch<void>(`/api/v1/agent-inbox/activities/${activityId}/accept`, { method: 'POST' }),
  getProposal: (proposalId: string) =>
    apiFetch<AgentProposalDTO>(`/api/v1/agent-proposals/${proposalId}`),
  previewProposal: (proposalId: string) =>
    apiFetch<ProposalPreviewDTO>(`/api/v1/agent-proposals/${proposalId}/preview`),
  approveProposal: (
    proposalId: string,
    expectedRevision: number,
    mergeStrategy: ProposalMergeStrategy = 'strict'
  ) =>
    apiFetch<NodeDetail>(`/api/v1/agent-proposals/${proposalId}/approve`, {
      method: 'POST',
      body: JSON.stringify({ expected_revision: expectedRevision, merge_strategy: mergeStrategy }),
    }),
  rejectProposal: (proposalId: string) =>
    apiFetch<void>(`/api/v1/agent-proposals/${proposalId}/reject`, { method: 'POST' }),
};

// ── M2: Inline Comments API (PRD-04) ──

export const commentsApi = {
  list: (nodeId: string) =>
    apiFetch<{ comments: InlineCommentDTO[] }>(`/api/v1/nodes/${nodeId}/comments`),
  create: (
    nodeId: string,
    payload: {
      thread_root_id?: string | null;
      linked_activity_id?: string | null;
      anchor_revision: number;
      anchor_type: 'heading_section' | 'artifact_file' | 'text_quote';
      anchor_payload: Record<string, unknown>;
      body_markdown: string;
    }
  ) =>
    apiFetch<InlineCommentDTO>(`/api/v1/nodes/${nodeId}/comments`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  resolve: (commentId: string) =>
    apiFetch<void>(`/api/v1/comments/${commentId}/resolve`, { method: 'POST' }),
};

// ── M3: Controlled Egress, Shares, PublishTargets & Approvals API (PRD-05) ──

export const egressApi = {
  listShares: (params?: { spaceId?: string; nodeId?: string; status?: string }) => {
    const qs = new URLSearchParams();
    if (params?.spaceId) qs.set('space_id', params.spaceId);
    if (params?.nodeId) qs.set('node_id', params.nodeId);
    if (params?.status) qs.set('status', params.status);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiFetch<{ items: ShareDTO[] }>(`/api/v1/shares${suffix}`);
  },
  listNodeShares: (nodeId: string) =>
    apiFetch<{ items: ShareDTO[] }>(`/api/v1/nodes/${nodeId}/shares`),
  createShare: (
    nodeId: string,
    payload: {
      custom_slug?: string | null;
      password?: string | null;
      ttl_hours?: number | null;
      show_toc?: boolean;
      allow_raw_download?: boolean;
      included_embedded_node_ids?: string[];
    }
  ) =>
    apiFetch<ShareDTO>(`/api/v1/nodes/${nodeId}/shares`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateShare: (
    shareId: string,
    payload: {
      custom_slug?: string | null;
      password?: string | null;
      clear_password?: boolean;
      ttl_hours?: number | null;
      clear_expiry?: boolean;
      show_toc?: boolean;
      allow_raw_download?: boolean;
    }
  ) =>
    apiFetch<ShareDTO>(`/api/v1/shares/${shareId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  revokeShare: (shareId: string) =>
    apiFetch<ShareDTO>(`/api/v1/shares/${shareId}/revoke`, { method: 'POST' }),
  restoreShare: (shareId: string) =>
    apiFetch<ShareDTO>(`/api/v1/shares/${shareId}/restore`, { method: 'POST' }),

  listPublishTargets: () =>
    apiFetch<{ items: PublishTargetDTO[] }>('/api/v1/publish-targets'),
  createPublishTarget: (payload: {
    name: string;
    slug: string;
    description?: string;
    endpoint_url: string;
    auth_type: 'hmac_sha256' | 'bearer' | 'hmac_and_bearer';
    signing_secret?: string;
    bearer_token?: string;
    supported_actions?: Array<'draft' | 'publish' | 'unpublish'>;
    supported_node_types?: string[];
    timeout_ms?: number;
    max_retries?: number;
    asset_url_ttl_sec?: number;
    custom_headers?: Record<string, string>;
    is_enabled?: boolean;
  }) =>
    apiFetch<PublishTargetDTO>('/api/v1/publish-targets', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updatePublishTarget: (targetId: string, payload: Record<string, unknown>) =>
    apiFetch<PublishTargetDTO>(`/api/v1/publish-targets/${targetId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deletePublishTarget: (targetId: string) =>
    apiFetch<void>(`/api/v1/publish-targets/${targetId}`, { method: 'DELETE' }),
  pingPublishTarget: (targetId: string) =>
    apiFetch<PingTargetResponse>(`/api/v1/publish-targets/${targetId}/ping`, { method: 'POST' }),

  listNodePublications: (nodeId: string) =>
    apiFetch<{ items: PublicationDTO[] }>(`/api/v1/nodes/${nodeId}/publications`),
  triggerPublish: (
    nodeId: string,
    payload: { target_id: string; action: 'draft' | 'publish' | 'unpublish'; idempotency_key?: string }
  ) =>
    apiFetch<PublicationDTO>(`/api/v1/nodes/${nodeId}/publications`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  cancelPublication: (publicationId: string) =>
    apiFetch<PublicationDTO>(`/api/v1/publications/${publicationId}/cancel`, { method: 'POST' }),
  listPublicationLogs: (publicationId: string) =>
    apiFetch<{ items: PublishDeliveryLogDTO[] }>(`/api/v1/publications/${publicationId}/logs`),

  approveEgress: (approvalId: string) =>
    apiFetch<{ status: string; action_kind: string; share?: ShareDTO; publication?: PublicationDTO }>(
      `/api/v1/egress-approvals/${approvalId}/approve`,
      { method: 'POST' }
    ),
  rejectEgress: (approvalId: string) =>
    apiFetch<{ status: string }>(`/api/v1/egress-approvals/${approvalId}/reject`, { method: 'POST' }),
};

export type { PendingApprovalDTO };

// ── M4: Storage/Sync SPI & Portable Bundle v1.0 API (PRD-06) ──

export const syncApi = {
  health: () => apiFetch<SyncHealthSummary>('/api/v1/sync/health'),
  // Layer 1: Storage Endpoints
  listEndpoints: () => apiFetch<{ items: StorageEndpointDTO[] }>('/api/v1/sync/endpoints'),
  createEndpoint: (payload: {
    name: string;
    driver_type: 'local_fs' | 's3_compatible';
    driver_config: Record<string, unknown>;
  }) =>
    apiFetch<StorageEndpointDTO>('/api/v1/sync/endpoints', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateEndpoint: (
    endpointId: string,
    payload: {
      name?: string;
      driver_config?: Record<string, unknown>;
    }
  ) =>
    apiFetch<StorageEndpointDTO>(`/api/v1/sync/endpoints/${endpointId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteEndpoint: (endpointId: string) =>
    apiFetch<void>(`/api/v1/sync/endpoints/${endpointId}`, { method: 'DELETE' }),
  testEndpoint: (endpointId: string) =>
    apiFetch<ConnectionDiagnostic>(`/api/v1/sync/endpoints/${endpointId}/test`, { method: 'POST' }),

  // Layer 2: Sync & Backup Policies
  listTargets: () => apiFetch<{ items: SyncTargetDTO[] }>('/api/v1/sync/targets'),
  createTarget: (payload: {
    endpoint_id?: string;
    sub_path?: string;
    name: string;
    driver_type?: 'local_fs' | 's3_compatible';
    mode: 'readable_mirror' | 'full_snapshot';
    scope_mode?: 'all_spaces' | 'selected_spaces';
    space_ids?: string[];
    schedule_preset?: SyncSchedulePreset;
    debounce_sec?: number;
    reconcile_cron?: string;
    retention_keep_last?: number;
    on_space_trash?: 'delete_mirror' | 'archive_mirror';
    link_render_mode?: 'raw_wikilink' | 'relative_markdown_readonly';
    encryption_policy?: { mode: 'none' | 'age'; recipients?: string[] };
    driver_config?: Record<string, unknown>;
  }) =>
    apiFetch<SyncTargetDTO>('/api/v1/sync/targets', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateTarget: (
    targetId: string,
    payload: {
      endpoint_id?: string;
      sub_path?: string;
      name?: string;
      scope_mode?: 'all_spaces' | 'selected_spaces';
      space_ids?: string[];
      schedule_preset?: SyncSchedulePreset;
      debounce_sec?: number;
      reconcile_cron?: string;
      retention_keep_last?: number;
      on_space_trash?: 'delete_mirror' | 'archive_mirror';
      link_render_mode?: 'raw_wikilink' | 'relative_markdown_readonly';
      encryption_policy?: { mode: 'none' | 'age'; recipients?: string[] };
    }
  ) =>
    apiFetch<SyncTargetDTO>(`/api/v1/sync/targets/${targetId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteTarget: (targetId: string) =>
    apiFetch<void>(`/api/v1/sync/targets/${targetId}`, { method: 'DELETE' }),
  testTarget: (targetId: string) =>
    apiFetch<ConnectionDiagnostic>(`/api/v1/sync/targets/${targetId}/test`, { method: 'POST' }),
  runTarget: (targetId: string) =>
    apiFetch<SyncRunDTO>(`/api/v1/sync/targets/${targetId}/run`, { method: 'POST' }),
  pauseTarget: (targetId: string) =>
    apiFetch<SyncTargetDTO>(`/api/v1/sync/targets/${targetId}/pause`, { method: 'POST' }),
  resumeTarget: (targetId: string) =>
    apiFetch<SyncTargetDTO>(`/api/v1/sync/targets/${targetId}/resume`, { method: 'POST' }),
  listRuns: (targetId: string) =>
    apiFetch<{ items: SyncRunDTO[] }>(`/api/v1/sync/targets/${targetId}/runs`),
  listErrors: (targetId: string) =>
    apiFetch<{ items: SyncErrorLogDTO[] }>(`/api/v1/sync/targets/${targetId}/errors`),
};

export const portabilityApi = {
  listExports: () => apiFetch<{ items: ExportJobDTO[] }>('/api/v1/export/jobs'),
  createExport: (scopeMode: 'all_spaces' | 'single_space', spaceId?: string | null) =>
    apiFetch<ExportJobDTO>('/api/v1/export/jobs', {
      method: 'POST',
      body: JSON.stringify({ scope_mode: scopeMode, space_id: spaceId ?? null }),
    }),
  downloadUrl: (jobId: string) => `/api/v1/export/jobs/${jobId}/download`,

  dryRunZip: (file: File, importerType: 'portable_bundle' | 'markdown_folder', targetSpaceId?: string | null) => {
    const fd = new FormData();
    fd.append('file', file);
    fd.append('importer_type', importerType);
    if (targetSpaceId) fd.append('target_space_id', targetSpaceId);
    return apiFetch<ImportDryRunReport>('/api/v1/import/dry-run', {
      method: 'POST',
      body: fd,
    });
  },
  commitImport: (payload: {
    plan_id: string;
    idempotency_key?: string;
    target_space_id?: string | null;
    conflict_policy?: 'rename_suffix' | 'skip' | 'update_existing';
  }) =>
    apiFetch<ImportBatchDTO>('/api/v1/import/commit', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listBatches: () => apiFetch<{ items: ImportBatchDTO[] }>('/api/v1/import/batches'),
  rollbackPreflight: (batchId: string) =>
    apiFetch<RollbackPreflightReport>(`/api/v1/import/batches/${batchId}/rollback/preflight`, {
      method: 'POST',
    }),
  rollback: (batchId: string, mode: 'safe' | 'force_trash') =>
    apiFetch<ImportBatchDTO>(`/api/v1/import/batches/${batchId}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ mode }),
    }),
};

// ── MCP OAuth 2.1 Consent API ──

export interface OAuthConsentClient {
  client_id: string;
  client_name: string;
  redirect_uris: string[];
  grant_types: string[];
}

export const docTypesApi = {
  list: (spaceId: string) =>
    apiFetch<LifecycleConfigResponse>(`/api/v1/spaces/${spaceId}/doc-types`),
  create: (
    spaceId: string,
    payload: {
      name: string;
      slug: string;
      color_token?: string;
      icon?: string;
      default_review_days?: number | null;
      workflow_enabled?: boolean;
      custom_fields?: CustomFieldDef[];
    }
  ) =>
    apiFetch<ItemTypeDTO>(`/api/v1/spaces/${spaceId}/doc-types`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  update: (
    spaceId: string,
    typeId: string,
    payload: {
      name?: string;
      color_token?: string;
      icon?: string;
      default_review_days?: number | null;
      clear_review_days?: boolean;
      workflow_enabled?: boolean;
      custom_fields?: CustomFieldDef[];
    }
  ) =>
    apiFetch<ItemTypeDTO>(`/api/v1/spaces/${spaceId}/doc-types/${typeId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  remove: (spaceId: string, typeId: string) =>
    apiFetch<{ deleted: boolean }>(`/api/v1/spaces/${spaceId}/doc-types/${typeId}`, {
      method: 'DELETE',
    }),
};

export const canvasApi = {
  create: (spaceId: string, payload: { parent_id?: string | null; title?: string }) =>
    apiFetch<CanvasDetail>(`/api/v1/spaces/${spaceId}/canvases`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  get: (nodeId: string) => apiFetch<CanvasDetail>(`/api/v1/nodes/${nodeId}/canvas`),
  save: (
    nodeId: string,
    payload: { expected_revision: number; scene_json: Record<string, unknown>; preview_svg?: string }
  ) =>
    apiFetch<CanvasDetail>(`/api/v1/nodes/${nodeId}/canvas`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  applySemantic: (
    nodeId: string,
    payload: {
      title?: string;
      diagram: SemanticDiagram;
      preserve_positions?: boolean;
      replace_all?: boolean;
    }
  ) =>
    apiFetch<SemanticCanvasResult>(`/api/v1/nodes/${nodeId}/canvas/semantic`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
};

export const secretsApi = {
  list: (spaceId: string) =>
    apiFetch<{ items: SecretSummaryDTO[] }>(`/api/v1/spaces/${spaceId}/secrets`),
  create: (
    spaceId: string,
    payload: {
      node_id?: string | null;
      slug: string;
      label: string;
      secret_kind: SecretKind;
      value: string;
      agent_policy: SecretAgentPolicy;
    }
  ) =>
    apiFetch<SecretSummaryDTO>(`/api/v1/spaces/${spaceId}/secrets`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  update: (
    secretId: string,
    payload: {
      label?: string;
      secret_kind?: SecretKind;
      value?: string;
      node_id?: string | null;
      agent_policy?: SecretAgentPolicy;
    }
  ) =>
    apiFetch<SecretSummaryDTO>(`/api/v1/secrets/${secretId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  remove: (secretId: string) =>
    apiFetch<void>(`/api/v1/secrets/${secretId}`, { method: 'DELETE' }),
  reveal: (secretId: string) =>
    apiFetch<RevealSecretResponse>(`/api/v1/secrets/${secretId}/reveal`, { method: 'POST' }),
  revealBySlug: (spaceId: string, slug: string) =>
    apiFetch<RevealSecretResponse>(
      `/api/v1/spaces/${spaceId}/secrets/by-slug/${encodeURIComponent(slug)}/reveal`,
      { method: 'POST' }
    ),
};

export const oauthApi = {
  consentContext: (clientId: string, redirectUri: string) => {
    const qs = new URLSearchParams({ client_id: clientId, redirect_uri: redirectUri });
    return apiFetch<{ client: OAuthConsentClient }>(`/api/v1/oauth/consent-context?${qs.toString()}`);
  },
  decide: (payload: {
    approve: boolean;
    client_id: string;
    redirect_uri: string;
    state?: string;
    code_challenge?: string;
    code_challenge_method?: string;
    resource?: string;
    scope?: string;
    token_name?: string;
    space_scopes?: Array<{ space_id: string; capabilities: string[] }>;
    global_capabilities?: string[];
    rate_limit_tier?: 'restricted' | 'standard' | 'elevated';
  }) =>
    apiFetch<{ redirect_url: string }>('/api/v1/oauth/authorize/decision', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
};
