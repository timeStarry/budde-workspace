-- +goose Up
-- Budde Workspace M4+ Schema (2-Layer Storage Endpoints & Sync/Backup Policies)
-- Forward-only migration managed by pressly/goose/v3.

CREATE TABLE storage_endpoints (
    id                      CHAR(26) PRIMARY KEY,
    name                    VARCHAR(80) NOT NULL,
    driver_type             VARCHAR(32) NOT NULL CHECK (driver_type IN ('s3_compatible', 'local_fs')),
    driver_config_encrypted BYTEA       NOT NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE sync_targets
    ADD COLUMN endpoint_id CHAR(26) REFERENCES storage_endpoints(id) ON DELETE RESTRICT,
    ADD COLUMN sub_path VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN schedule_preset VARCHAR(32) NOT NULL DEFAULT 'manual'
        CHECK (schedule_preset IN ('manual', 'on_change', 'every_6h', 'daily_03', 'weekly_sun_03')),
    ADD COLUMN retention_keep_last INTEGER NOT NULL DEFAULT 0
        CHECK (retention_keep_last >= 0 AND retention_keep_last <= 365);

ALTER TABLE sync_targets
    ALTER COLUMN driver_config_encrypted SET DEFAULT '\x'::bytea;

CREATE INDEX idx_sync_targets_endpoint ON sync_targets(endpoint_id);

-- +goose Down
SELECT 'forward-only migration';
