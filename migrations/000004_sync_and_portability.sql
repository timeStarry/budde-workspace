-- +goose Up
-- Budde Workspace M4 Schema (PRD-06 Storage/Sync SPI, Readable Mirror, Encrypted Snapshots & Portable Bundle)
-- Forward-only migration managed by pressly/goose/v3.

CREATE TABLE sync_targets (
    id                      CHAR(26) PRIMARY KEY,
    name                    VARCHAR(80) NOT NULL,
    driver_type             VARCHAR(32) NOT NULL CHECK (driver_type IN ('s3_compatible', 'local_fs')),
    mode                    VARCHAR(24) NOT NULL CHECK (mode IN ('readable_mirror', 'full_snapshot')),
    direction               VARCHAR(24) NOT NULL DEFAULT 'one_way_export' CHECK (direction IN ('one_way_export')),
    scope_mode              VARCHAR(24) NOT NULL CHECK (scope_mode IN ('all_spaces', 'selected_spaces')),
    space_ids               CHAR(26)[]  NOT NULL DEFAULT '{}',
    on_space_trash          VARCHAR(24) NOT NULL DEFAULT 'delete_mirror'
        CHECK (on_space_trash IN ('delete_mirror', 'archive_mirror')),
    link_render_mode        VARCHAR(32) NOT NULL DEFAULT 'raw_wikilink'
        CHECK (link_render_mode IN ('raw_wikilink', 'relative_markdown_readonly')),
    enabled                 BOOLEAN     NOT NULL DEFAULT TRUE,
    status                  VARCHAR(24) NOT NULL DEFAULT 'idle'
        CHECK (status IN ('idle', 'running', 'degraded', 'auth_error', 'paused')),
    needs_full_reconcile    BOOLEAN     NOT NULL DEFAULT FALSE,
    last_outbox_id          BIGINT      NOT NULL DEFAULT 0,
    debounce_sec            INTEGER     NOT NULL DEFAULT 30 CHECK (debounce_sec BETWEEN 10 AND 300),
    reconcile_cron          VARCHAR(64) NOT NULL DEFAULT '0 3 * * *',
    retention_policy_json   JSONB       NOT NULL DEFAULT '{}'::jsonb,
    encryption_policy_json  JSONB       NOT NULL DEFAULT '{"mode":"none"}'::jsonb,
    driver_config_encrypted BYTEA       NOT NULL,
    last_run_at             TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_sync_snapshot_all_spaces CHECK (
        mode <> 'full_snapshot' OR (scope_mode = 'all_spaces' AND cardinality(space_ids) = 0)
    ),
    CONSTRAINT chk_sync_encryption_mode CHECK (
        (encryption_policy_json->>'mode') IN ('none', 'age')
    )
);

CREATE TABLE sync_leases (
    target_id        CHAR(26) PRIMARY KEY REFERENCES sync_targets(id) ON DELETE CASCADE,
    lease_owner      VARCHAR(64) NOT NULL,
    run_id           CHAR(26)    NOT NULL,
    lease_expires_at TIMESTAMPTZ NOT NULL,
    acquired_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sync_runs (
    id                CHAR(26) PRIMARY KEY,
    target_id         CHAR(26) NOT NULL REFERENCES sync_targets(id) ON DELETE CASCADE,
    trigger           VARCHAR(24) NOT NULL CHECK (trigger IN ('debounce_event', 'scheduled_reconcile', 'scheduled_snapshot', 'manual')),
    status            VARCHAR(20) NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'partial_failed', 'failed', 'cancelled')),
    started_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ,
    duration_ms       INTEGER,
    added_count       INTEGER     NOT NULL DEFAULT 0,
    updated_count     INTEGER     NOT NULL DEFAULT 0,
    deleted_count     INTEGER     NOT NULL DEFAULT 0,
    skipped_count     INTEGER     NOT NULL DEFAULT 0,
    error_count       INTEGER     NOT NULL DEFAULT 0,
    bytes_transferred BIGINT      NOT NULL DEFAULT 0,
    gc_lock_active    BOOLEAN     NOT NULL DEFAULT FALSE,
    error_summary     VARCHAR(512) NOT NULL DEFAULT ''
);
CREATE INDEX idx_sync_runs_target_time ON sync_runs(target_id, started_at DESC);

CREATE TABLE sync_remote_states (
    target_id         CHAR(26)      NOT NULL REFERENCES sync_targets(id) ON DELETE CASCADE,
    entity_type       VARCHAR(24)   NOT NULL CHECK (entity_type IN ('node', 'asset', 'space_meta', 'snapshot_manifest')),
    entity_id         CHAR(26)      NOT NULL,
    space_id          CHAR(26),
    remote_key        VARCHAR(1024) NOT NULL,
    content_sha256    CHAR(64)      NOT NULL,
    remote_etag       VARCHAR(128)  NOT NULL DEFAULT '',
    remote_version_id VARCHAR(128)  NOT NULL DEFAULT '',
    node_revision     INTEGER,
    synced_at         TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    PRIMARY KEY (target_id, entity_type, entity_id)
);
CREATE INDEX idx_sync_remote_key ON sync_remote_states(target_id, remote_key);

CREATE TABLE sync_outbox_events (
    id              BIGSERIAL PRIMARY KEY,
    space_id        CHAR(26)    NOT NULL,
    source_space_id CHAR(26),
    entity_type     VARCHAR(16) NOT NULL CHECK (entity_type IN ('node', 'asset', 'space')),
    entity_id       CHAR(26)    NOT NULL,
    event_type      VARCHAR(32) NOT NULL CHECK (event_type IN ('upsert', 'delete', 'reparent', 'space_slug_changed', 'space_trashed')),
    payload_json    JSONB       NOT NULL DEFAULT '{}'::jsonb,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_sync_outbox_space_id ON sync_outbox_events(id ASC, space_id);

CREATE TABLE sync_error_logs (
    id                CHAR(26) PRIMARY KEY,
    run_id            CHAR(26) NOT NULL REFERENCES sync_runs(id) ON DELETE CASCADE,
    target_id         CHAR(26) NOT NULL REFERENCES sync_targets(id) ON DELETE CASCADE,
    entity_type       VARCHAR(24) NOT NULL,
    entity_id         CHAR(26),
    remote_key        VARCHAR(1024) NOT NULL DEFAULT '',
    error_code        VARCHAR(64) NOT NULL,
    http_status       INTEGER,
    message_sanitized VARCHAR(512) NOT NULL,
    retry_count       INTEGER NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_sync_errors_target_time ON sync_error_logs(target_id, created_at DESC);

CREATE TABLE import_plans (
    id                CHAR(26) PRIMARY KEY,
    importer_type     VARCHAR(24) NOT NULL CHECK (importer_type IN ('portable_bundle', 'markdown_folder')),
    source_ref_type   VARCHAR(16) NOT NULL CHECK (source_ref_type IN ('uploaded_zip', 'local_dir')),
    staging_path      VARCHAR(512) NOT NULL,
    bundle_sha256     CHAR(64)    NOT NULL,
    target_space_id   CHAR(26),
    report_json       JSONB       NOT NULL,
    normalized_graph  JSONB       NOT NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'plan_ready'
        CHECK (status IN ('dry_run_scanning', 'dry_run_failed', 'plan_ready', 'consumed', 'expired')),
    expires_at        TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE import_batches (
    id                 CHAR(26) PRIMARY KEY,
    plan_id            CHAR(26) NOT NULL REFERENCES import_plans(id) ON DELETE RESTRICT,
    idempotency_key    VARCHAR(128) NOT NULL UNIQUE,
    target_space_id    CHAR(26),
    conflict_policy    VARCHAR(24) NOT NULL CHECK (conflict_policy IN ('rename_suffix', 'skip', 'update_existing')),
    status             VARCHAR(24) NOT NULL CHECK (status IN (
        'committing', 'committed', 'commit_failed', 'rolling_back', 'rolled_back', 'rollback_failed'
    )),
    summary_json       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    error_message      VARCHAR(512) NOT NULL DEFAULT '',
    started_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at        TIMESTAMPTZ
);

CREATE TABLE import_batch_items (
    id                BIGSERIAL PRIMARY KEY,
    import_batch_id   CHAR(26)    NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
    seq_no            INTEGER     NOT NULL,
    entity_type       VARCHAR(24) NOT NULL CHECK (entity_type IN (
        'space', 'item_type', 'lifecycle_stage', 'node', 'lifecycle', 'asset_ref', 'source_mapping'
    )),
    entity_id         CHAR(26)    NOT NULL,
    action            VARCHAR(16) NOT NULL CHECK (action IN ('created', 'updated')),
    imported_revision INTEGER,
    previous_revision INTEGER,
    item_status       VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (item_status IN ('pending', 'applied', 'rolled_back')),
    UNIQUE (import_batch_id, seq_no)
);
CREATE INDEX idx_import_items_rollback
    ON import_batch_items(import_batch_id, seq_no DESC) WHERE item_status = 'applied';

CREATE TABLE import_source_mappings (
    space_id      CHAR(26)     NOT NULL,
    source_system VARCHAR(64)  NOT NULL,
    source_id     VARCHAR(255) NOT NULL,
    node_id       CHAR(26)     NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    last_batch_id CHAR(26)     REFERENCES import_batches(id) ON DELETE SET NULL,
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (space_id, source_system, source_id)
);

CREATE TABLE export_jobs (
    id                CHAR(26) PRIMARY KEY,
    requested_by      VARCHAR(64) NOT NULL,
    scope_mode        VARCHAR(20) NOT NULL CHECK (scope_mode IN ('single_space', 'all_spaces')),
    space_id          CHAR(26),
    status            VARCHAR(16) NOT NULL CHECK (status IN ('queued', 'running', 'ready', 'failed', 'expired')),
    artifact_path     VARCHAR(512),
    zip_sha256        CHAR(64),
    total_bytes       BIGINT      NOT NULL DEFAULT 0,
    gc_lock_active    BOOLEAN     NOT NULL DEFAULT FALSE,
    expires_at        TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '1 hour'),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ
);

-- +goose Down
SELECT 'forward-only migration';
