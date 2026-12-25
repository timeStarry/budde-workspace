import { apiFetch, setCsrfToken } from './client';
import type {
  ArtifactFileContentResponse,
  ArtifactFilesResponse,
  ArtifactSessionResponse,
  ArtifactUploadResponse,
  AuthStatusResponse,
  ChangeSource,
  CspProfile,
  MediaPreflightResponse,
  MediaUploadResponse,
  MoveNodePreflightResponse,
  MoveNodeRequest,
  MoveNodeResponse,
  NodeDetail,
  NodeLinksResponse,
  NodeRevisionDetail,
  NodeRevisionSummary,
  PolicyPreset,
  SearchResponse,
  SessionResponse,
  SpaceEgressPolicy,
  SpaceSummary,
  TrashItem,
  TreeNodeSummary,
  TreeResponse,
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
};

export const spacesApi = {
  list: (includeTrashed = false) =>
    apiFetch<{ items: SpaceSummary[] }>(`/api/v1/spaces${includeTrashed ? '?include_trashed=true' : ''}`),
  create: (payload: { name: string; slug: string; description?: string; policy_preset?: PolicyPreset }) =>
    apiFetch<SpaceSummary>('/api/v1/spaces', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  update: (spaceId: string, payload: Partial<Pick<SpaceSummary, 'name' | 'description' | 'sort_order' | 'enabled_modules'>>) =>
    apiFetch<SpaceSummary>(`/api/v1/spaces/${spaceId}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  updateEgressPolicy: (
    spaceId: string,
    payload: { expected_policy_version: number; egress_policy: SpaceEgressPolicy; cascade_action?: 'suspend' | 'revoke_all' }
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
  create: (spaceId: string, payload: { parent_id?: string | null; title: string; content_md?: string; tags?: string[] }) =>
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
    payload: { expected_revision: number; title?: string; slug?: string; tags?: string[] }
  ) =>
    apiFetch<TreeNodeSummary>(`/api/v1/nodes/${nodeId}/metadata`, {
      method: 'PATCH',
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
