package errs

import "net/http"

// Code is a canonical Budde Workspace error code matching api/openapi.yaml.
type Code string

const (
	ErrUnauthorized                Code = "ERR_UNAUTHORIZED"
	ErrForbidden                   Code = "ERR_FORBIDDEN"
	ErrTokenRevoked                Code = "ERR_TOKEN_REVOKED"
	ErrTokenScopeDenied            Code = "ERR_TOKEN_SCOPE_DENIED"
	ErrSpaceEgressForbidden        Code = "ERR_SPACE_EGRESS_FORBIDDEN"
	ErrPublishTargetNotAllowed     Code = "ERR_PUBLISH_TARGET_NOT_ALLOWED"
	ErrSpaceModuleDisabled         Code = "ERR_SPACE_MODULE_DISABLED"
	ErrSpaceArchivedReadOnly       Code = "ERR_SPACE_ARCHIVED_READONLY"
	ErrSyncEndpointForbidden       Code = "ERR_SYNC_ENDPOINT_FORBIDDEN"
	ErrNotFound                    Code = "ERR_NOT_FOUND"
	ErrTargetNotFound              Code = "ERR_TARGET_NOT_FOUND"
	ErrRevisionConflict            Code = "ERR_REVISION_CONFLICT"
	ErrLifecycleVersionConflict    Code = "ERR_LIFECYCLE_VERSION_CONFLICT"
	ErrPolicyVersionConflict       Code = "ERR_POLICY_VERSION_CONFLICT"
	ErrNodeCycleDetected           Code = "ERR_NODE_CYCLE_DETECTED"
	ErrCrossSpaceEgressDowngrade   Code = "ERR_CROSS_SPACE_EGRESS_DOWNGRADE"
	ErrActiveSharesExist           Code = "ERR_ACTIVE_SHARES_EXIST"
	ErrActivePublicationsExist     Code = "ERR_ACTIVE_PUBLICATIONS_EXIST"
	ErrMigrationRequired           Code = "ERR_MIGRATION_REQUIRED"
	ErrLifecycleMigrationRequired  Code = "ERR_LIFECYCLE_MIGRATION_REQUIRED"
	ErrNodeTrashed                 Code = "ERR_NODE_TRASHED"
	ErrRollbackConflict            Code = "ERR_ROLLBACK_CONFLICT"
	ErrPublishInProgress           Code = "ERR_PUBLISH_IN_PROGRESS"
	ErrShareGone                   Code = "ERR_SHARE_GONE"
	ErrBatchUndoExpired            Code = "ERR_BATCH_UNDO_EXPIRED"
	ErrPayloadTooLarge             Code = "ERR_PAYLOAD_TOO_LARGE"
	ErrCrossSpaceParentForbidden   Code = "ERR_CROSS_SPACE_PARENT_FORBIDDEN"
	ErrNodeMaxDepthExceeded        Code = "ERR_NODE_MAX_DEPTH_EXCEEDED"
	ErrInvalidLifecycleTransition  Code = "ERR_INVALID_LIFECYCLE_TRANSITION"
	ErrLastStageCannotDelete       Code = "ERR_LAST_STAGE_CANNOT_DELETE"
	ErrAmbiguousTarget             Code = "ERR_AMBIGUOUS_TARGET"
	ErrArtifactAmbiguousEntry      Code = "ERR_ARTIFACT_AMBIGUOUS_ENTRY"
	ErrArtifactDisallowedFileType  Code = "ERR_ARTIFACT_DISALLOWED_FILE_TYPE"
	ErrImportDryRunRequired        Code = "ERR_IMPORT_DRY_RUN_REQUIRED"
	ErrValidationFailed            Code = "ERR_VALIDATION_FAILED"
	ErrRateLimited                 Code = "ERR_RATE_LIMITED"
	ErrExportConcurrencyLimit      Code = "ERR_EXPORT_CONCURRENCY_LIMIT"
	ErrAlreadyEnrolled             Code = "ERR_ALREADY_ENROLLED"
	ErrNotEnrolled                 Code = "ERR_NOT_ENROLLED"
	ErrNoItemTypeConfigured        Code = "ERR_NO_ITEM_TYPE_CONFIGURED"
	ErrBatchLimitExceeded          Code = "ERR_BATCH_LIMIT_EXCEEDED"
	ErrIdempotencyMismatch         Code = "ERR_IDEMPOTENCY_MISMATCH"
	ErrIdempotencyInProgress       Code = "ERR_IDEMPOTENCY_IN_PROGRESS"
	ErrPublishEndpointForbidden    Code = "ERR_PUBLISH_ENDPOINT_FORBIDDEN"
	ErrPublishTargetInUse          Code = "ERR_PUBLISH_TARGET_IN_USE"
	ErrStorageEndpointInUse        Code = "ERR_STORAGE_ENDPOINT_IN_USE"
	ErrPublishAssetBaseURLUnconfig Code = "ERR_PUBLISH_ASSET_BASE_URL_UNCONFIGURED"
	ErrSharePasswordRequired       Code = "ERR_SHARE_PASSWORD_REQUIRED"
	ErrShareTTLExceedsPolicy       Code = "ERR_SHARE_TTL_EXCEEDS_POLICY"
	ErrShareSlugRetired            Code = "ERR_SHARE_SLUG_RETIRED"
	ErrSSRFBlocked                 Code = "ERR_SSRF_BLOCKED"
	ErrNodeSealed                  Code = "ERR_NODE_SEALED"
	ErrSecretEgressDenied          Code = "ERR_SECRET_EGRESS_DENIED"
	ErrSecretApprovalRequired      Code = "ERR_SECRET_APPROVAL_REQUIRED"
	ErrSecretAlreadyExists         Code = "ERR_SECRET_ALREADY_EXISTS"
)

var httpStatuses = map[Code]int{
	ErrUnauthorized:               http.StatusUnauthorized,
	ErrForbidden:                  http.StatusForbidden,
	ErrTokenRevoked:               http.StatusUnauthorized,
	ErrTokenScopeDenied:           http.StatusForbidden,
	ErrSpaceEgressForbidden:       http.StatusForbidden,
	ErrPublishTargetNotAllowed:    http.StatusForbidden,
	ErrSpaceModuleDisabled:        http.StatusForbidden,
	ErrSpaceArchivedReadOnly:      http.StatusForbidden,
	ErrSyncEndpointForbidden:      http.StatusForbidden,
	ErrNotFound:                   http.StatusNotFound,
	ErrTargetNotFound:             http.StatusNotFound,
	ErrRevisionConflict:           http.StatusConflict,
	ErrLifecycleVersionConflict:   http.StatusConflict,
	ErrPolicyVersionConflict:      http.StatusConflict,
	ErrNodeCycleDetected:          http.StatusConflict,
	ErrCrossSpaceEgressDowngrade:  http.StatusConflict,
	ErrActiveSharesExist:          http.StatusConflict,
	ErrActivePublicationsExist:    http.StatusConflict,
	ErrMigrationRequired:          http.StatusConflict,
	ErrLifecycleMigrationRequired: http.StatusConflict,
	ErrNodeTrashed:                http.StatusConflict,
	ErrRollbackConflict:           http.StatusConflict,
	ErrPublishInProgress:          http.StatusConflict,
	ErrShareGone:                  http.StatusGone,
	ErrBatchUndoExpired:           http.StatusGone,
	ErrPayloadTooLarge:            http.StatusRequestEntityTooLarge,
	ErrCrossSpaceParentForbidden:  http.StatusUnprocessableEntity,
	ErrNodeMaxDepthExceeded:       http.StatusUnprocessableEntity,
	ErrInvalidLifecycleTransition: http.StatusUnprocessableEntity,
	ErrLastStageCannotDelete:      http.StatusUnprocessableEntity,
	ErrAmbiguousTarget:            http.StatusUnprocessableEntity,
	ErrArtifactAmbiguousEntry:     http.StatusUnprocessableEntity,
	ErrArtifactDisallowedFileType: http.StatusUnprocessableEntity,
	ErrImportDryRunRequired:       http.StatusUnprocessableEntity,
	ErrValidationFailed:           http.StatusUnprocessableEntity,
	ErrRateLimited:                http.StatusTooManyRequests,
	ErrExportConcurrencyLimit:     http.StatusTooManyRequests,
	ErrAlreadyEnrolled:            http.StatusConflict,
	ErrNotEnrolled:                http.StatusNotFound,
	ErrNoItemTypeConfigured:       http.StatusUnprocessableEntity,
	ErrBatchLimitExceeded:         http.StatusUnprocessableEntity,
	ErrIdempotencyMismatch:         http.StatusConflict,
	ErrIdempotencyInProgress:       http.StatusConflict,
	ErrPublishEndpointForbidden:    http.StatusForbidden,
	ErrPublishTargetInUse:          http.StatusConflict,
	ErrStorageEndpointInUse:        http.StatusConflict,
	ErrPublishAssetBaseURLUnconfig: http.StatusUnprocessableEntity,
	ErrSharePasswordRequired:       http.StatusUnprocessableEntity,
	ErrShareTTLExceedsPolicy:       http.StatusUnprocessableEntity,
	ErrShareSlugRetired:            http.StatusConflict,
	ErrSSRFBlocked:                 http.StatusForbidden,
	ErrNodeSealed:                  http.StatusLocked,
	ErrSecretEgressDenied:          http.StatusForbidden,
	ErrSecretApprovalRequired:      http.StatusForbidden,
	ErrSecretAlreadyExists:         http.StatusConflict,
}

// HTTPStatus returns the unique canonical HTTP status mapped to a Code.
func (c Code) HTTPStatus() int {
	if s, ok := httpStatuses[c]; ok {
		return s
	}
	return http.StatusInternalServerError
}
