package syncsvc

import (
	"encoding/json"
	"time"
)

// RetentionPolicy configures GFS snapshot retention.
type RetentionPolicy struct {
	KeepDaily   int `json:"keep_daily,omitempty"`
	KeepWeekly  int `json:"keep_weekly,omitempty"`
	KeepMonthly int `json:"keep_monthly,omitempty"`
}

// EncryptionPolicy configures snapshot encryption ("none" or "age").
type EncryptionPolicy struct {
	Mode       string   `json:"mode"`                 // "none" | "age"
	Recipients []string `json:"recipients,omitempty"` // age1... public keys ONLY (never private keys!)
}

// StorageEndpointConfigPreview exposes safe, non-secret connection fields for UI editing.
type StorageEndpointConfigPreview struct {
	RootPath       string `json:"root_path,omitempty"`
	Endpoint       string `json:"endpoint,omitempty"`
	Region         string `json:"region,omitempty"`
	Bucket         string `json:"bucket,omitempty"`
	Prefix         string `json:"prefix,omitempty"`
	UsePathStyle       *bool  `json:"use_path_style,omitempty"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"`
	TimeoutSeconds     int    `json:"timeout_seconds,omitempty"`
	HasCredentials     bool   `json:"has_credentials,omitempty"`
}

// StorageEndpointDTO represents a reusable Layer-1 storage destination (secrets stripped).
type StorageEndpointDTO struct {
	ID              string                       `json:"id"`
	Name            string                       `json:"name"`
	DriverType      string                       `json:"driver_type"` // local_fs | s3_compatible
	EndpointSummary string                       `json:"endpoint_summary"`
	PolicyCount     int                          `json:"policy_count"`
	ConfigPreview   StorageEndpointConfigPreview `json:"config_preview"`
	CreatedAt       time.Time                    `json:"created_at"`
	UpdatedAt       time.Time                    `json:"updated_at"`
}

// CreateStorageEndpointRequest creates a reusable storage endpoint.
type CreateStorageEndpointRequest struct {
	Name         string          `json:"name"`
	DriverType   string          `json:"driver_type"`
	DriverConfig json.RawMessage `json:"driver_config"`
}

// UpdateStorageEndpointRequest updates a storage endpoint (empty S3 secrets preserve existing values).
type UpdateStorageEndpointRequest struct {
	Name         string          `json:"name"`
	DriverConfig json.RawMessage `json:"driver_config"`
}

// SyncTargetDTO is the safe external representation (never exposes driver credentials).
type SyncTargetDTO struct {
	ID                 string           `json:"id"`
	EndpointID         *string          `json:"endpoint_id,omitempty"`
	EndpointName       string           `json:"endpoint_name"`
	SubPath            string           `json:"sub_path"`
	Name               string           `json:"name"`
	DriverType         string           `json:"driver_type"` // local_fs | s3_compatible
	Mode               string           `json:"mode"`        // readable_mirror | full_snapshot
	Direction          string           `json:"direction"`
	ScopeMode          string           `json:"scope_mode"` // all_spaces | selected_spaces
	SpaceIDs           []string         `json:"space_ids"`
	OnSpaceTrash       string           `json:"on_space_trash"`
	LinkRenderMode     string           `json:"link_render_mode"`
	Enabled            bool             `json:"enabled"`
	Status             string           `json:"status"` // idle | running | degraded | auth_error | paused
	NeedsFullReconcile bool             `json:"needs_full_reconcile"`
	DebounceSec        int              `json:"debounce_sec"`
	ReconcileCron      string           `json:"reconcile_cron"`
	SchedulePreset     string           `json:"schedule_preset"`     // manual | on_change | every_6h | daily_03 | weekly_sun_03
	RetentionKeepLast  int              `json:"retention_keep_last"` // 0 = keep all
	RetentionPolicy    RetentionPolicy  `json:"retention_policy"`
	EncryptionPolicy   EncryptionPolicy `json:"encryption_policy"`
	EndpointSummary    string           `json:"endpoint_summary"`
	LastRunAt          *time.Time       `json:"last_run_at,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
}

// CreateSyncTargetRequest registers or updates a sync/backup policy.
type CreateSyncTargetRequest struct {
	EndpointID        string           `json:"endpoint_id"`
	SubPath           string           `json:"sub_path"`
	Name              string           `json:"name"`
	DriverType        string           `json:"driver_type"`
	Mode              string           `json:"mode"`
	ScopeMode         string           `json:"scope_mode"`
	SpaceIDs          []string         `json:"space_ids"`
	OnSpaceTrash      string           `json:"on_space_trash"`
	LinkRenderMode    string           `json:"link_render_mode"`
	DebounceSec       int              `json:"debounce_sec"`
	ReconcileCron     string           `json:"reconcile_cron"`
	SchedulePreset    string           `json:"schedule_preset"`
	RetentionKeepLast *int             `json:"retention_keep_last"`
	RetentionPolicy   RetentionPolicy  `json:"retention_policy"`
	EncryptionPolicy  EncryptionPolicy `json:"encryption_policy"`
	DriverConfig      json.RawMessage  `json:"driver_config"`
	Enabled           *bool            `json:"enabled"`
}

// SyncRunDTO summarizes one sync or snapshot execution.
type SyncRunDTO struct {
	ID               string     `json:"id"`
	TargetID         string     `json:"target_id"`
	Trigger          string     `json:"trigger"`
	Status           string     `json:"status"`
	StartedAt        time.Time  `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
	DurationMS       *int       `json:"duration_ms,omitempty"`
	AddedCount       int        `json:"added_count"`
	UpdatedCount     int        `json:"updated_count"`
	DeletedCount     int        `json:"deleted_count"`
	SkippedCount     int        `json:"skipped_count"`
	ErrorCount       int        `json:"error_count"`
	BytesTransferred int64      `json:"bytes_transferred"`
	GCLockActive     bool       `json:"gc_lock_active"`
	ErrorSummary     string     `json:"error_summary"`
}

// SyncErrorLogDTO records a sanitized sync error entry.
type SyncErrorLogDTO struct {
	ID               string    `json:"id"`
	RunID            string    `json:"run_id"`
	TargetID         string    `json:"target_id"`
	EntityType       string    `json:"entity_type"`
	EntityID         *string   `json:"entity_id,omitempty"`
	RemoteKey        string    `json:"remote_key"`
	ErrorCode        string    `json:"error_code"`
	HTTPStatus       *int      `json:"http_status,omitempty"`
	MessageSanitized string    `json:"message_sanitized"`
	RetryCount       int       `json:"retry_count"`
	CreatedAt        time.Time `json:"created_at"`
}

// HealthSummary powers the quiet 26px bottom status bar indicator.
type HealthSummary struct {
	OverallState string     `json:"overall_state"` // none | ok | running | degraded | auth_error | paused
	TargetCount  int        `json:"target_count"`
	EnabledCount int        `json:"enabled_count"`
	ErrorCount   int        `json:"error_count"`
	LastSyncAt   *time.Time `json:"last_sync_at,omitempty"`
}

// SnapshotManifest describes a full consistent snapshot stored under runs/<id>/snapshot.manifest.json.
type SnapshotManifest struct {
	FormatVersion          string            `json:"format_version"`
	SnapshotID             string            `json:"snapshot_id"`
	CreatedAt              time.Time         `json:"created_at"`
	SchemaMigrationVersion int64             `json:"schema_migration_version"`
	EncryptionMode         string            `json:"encryption_mode"` // none | age
	KeyFingerprint12       string            `json:"key_fingerprint_12,omitempty"`
	AssetCASPrefix         string            `json:"asset_cas_prefix"`
	DBDumpKey              string            `json:"db_dump_key"`
	DBDumpSHA256           string            `json:"db_dump_sha256"`
	DBDumpBytes            int64             `json:"db_dump_bytes"`
	Assets                 []SnapshotBlobRef `json:"assets"`
}

// SnapshotBlobRef links a logical media_blob to its CAS key in the snapshot target.
type SnapshotBlobRef struct {
	SHA256   string `json:"sha256"`
	Key      string `json:"key"`
	ByteSize int64  `json:"byte_size"`
}
