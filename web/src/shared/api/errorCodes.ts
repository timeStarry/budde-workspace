export type CanonicalErrorCode =
  | 'ERR_UNAUTHORIZED'
  | 'ERR_FORBIDDEN'
  | 'ERR_TOKEN_REVOKED'
  | 'ERR_TOKEN_SCOPE_DENIED'
  | 'ERR_SPACE_EGRESS_FORBIDDEN'
  | 'ERR_PUBLISH_TARGET_NOT_ALLOWED'
  | 'ERR_SPACE_MODULE_DISABLED'
  | 'ERR_SPACE_ARCHIVED_READONLY'
  | 'ERR_SYNC_ENDPOINT_FORBIDDEN'
  | 'ERR_NOT_FOUND'
  | 'ERR_TARGET_NOT_FOUND'
  | 'ERR_REVISION_CONFLICT'
  | 'ERR_LIFECYCLE_VERSION_CONFLICT'
  | 'ERR_POLICY_VERSION_CONFLICT'
  | 'ERR_NODE_CYCLE_DETECTED'
  | 'ERR_CROSS_SPACE_EGRESS_DOWNGRADE'
  | 'ERR_ACTIVE_SHARES_EXIST'
  | 'ERR_ACTIVE_PUBLICATIONS_EXIST'
  | 'ERR_MIGRATION_REQUIRED'
  | 'ERR_LIFECYCLE_MIGRATION_REQUIRED'
  | 'ERR_NODE_TRASHED'
  | 'ERR_ROLLBACK_CONFLICT'
  | 'ERR_PUBLISH_IN_PROGRESS'
  | 'ERR_SHARE_GONE'
  | 'ERR_BATCH_UNDO_EXPIRED'
  | 'ERR_PAYLOAD_TOO_LARGE'
  | 'ERR_CROSS_SPACE_PARENT_FORBIDDEN'
  | 'ERR_NODE_MAX_DEPTH_EXCEEDED'
  | 'ERR_INVALID_LIFECYCLE_TRANSITION'
  | 'ERR_LAST_STAGE_CANNOT_DELETE'
  | 'ERR_AMBIGUOUS_TARGET'
  | 'ERR_ARTIFACT_AMBIGUOUS_ENTRY'
  | 'ERR_ARTIFACT_DISALLOWED_FILE_TYPE'
  | 'ERR_IMPORT_DRY_RUN_REQUIRED'
  | 'ERR_VALIDATION_FAILED'
  | 'ERR_RATE_LIMITED'
  | 'ERR_EXPORT_CONCURRENCY_LIMIT'
  | 'ERR_PUBLISH_ENDPOINT_FORBIDDEN'
  | 'ERR_PUBLISH_TARGET_IN_USE'
  | 'ERR_PUBLISH_ASSET_BASE_URL_UNCONFIGURED'
  | 'ERR_SHARE_PASSWORD_REQUIRED'
  | 'ERR_SHARE_TTL_EXCEEDS_POLICY'
  | 'ERR_SHARE_SLUG_RETIRED'
  | 'ERR_SSRF_BLOCKED'
  | 'ERR_UNKNOWN';

export interface ApiErrorEnvelope<TDetails = Record<string, unknown>> {
  status: number;
  code: CanonicalErrorCode;
  message: string;
  details: TDetails;
  request_id?: string;
}

const LEGACY_ALIASES: Record<string, CanonicalErrorCode> = {
  TREE_CYCLE_DETECTED: 'ERR_NODE_CYCLE_DETECTED',
  ACTIVE_SHARES_EXIST: 'ERR_ACTIVE_SHARES_EXIST',
  ACTIVE_PUBLICATIONS_EXIST: 'ERR_ACTIVE_PUBLICATIONS_EXIST',
  SPACE_EGRESS_FORBIDDEN: 'ERR_SPACE_EGRESS_FORBIDDEN',
  REVISION_CONFLICT: 'ERR_REVISION_CONFLICT',
  LIFECYCLE_DISABLED_IN_SPACE: 'ERR_SPACE_MODULE_DISABLED',
  LIFECYCLE_MIGRATION_REQUIRED: 'ERR_LIFECYCLE_MIGRATION_REQUIRED',
  CROSS_SPACE_EGRESS_DOWNGRADE: 'ERR_CROSS_SPACE_EGRESS_DOWNGRADE',
};

export function normalizeErrorCode(raw?: string): CanonicalErrorCode {
  if (!raw) return 'ERR_UNKNOWN';
  return LEGACY_ALIASES[raw] ?? (raw as CanonicalErrorCode);
}

export async function parseApiError<TDetails = Record<string, unknown>>(
  res: Response
): Promise<ApiErrorEnvelope<TDetails>> {
  let body: { error?: { code?: string; message?: string; details?: TDetails }; request_id?: string } = {};
  try {
    body = (await res.json()) as typeof body;
  } catch {
    // Non-JSON proxy error falls back to status text.
  }
  const reqId = body.request_id ?? res.headers.get('X-Request-Id');
  return {
    status: res.status,
    code: normalizeErrorCode(body.error?.code),
    message: body.error?.message ?? res.statusText,
    details: (body.error?.details ?? {}) as TDetails,
    ...(reqId ? { request_id: reqId } : {}),
  };
}
