-- +goose Up
-- Budde Workspace M3 Schema (PRD-05 Controlled Egress, Isolated Share Gateway & PublishTarget SPI)
-- Forward-only migration managed by pressly/goose/v3.
-- Note: pending_egress_approvals was already created in 000002_lifecycle_and_collab.sql.

CREATE TABLE public_shares (
    id                         CHAR(26) PRIMARY KEY,
    space_id                   CHAR(26) NOT NULL,
    node_id                    CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    short_code                 VARCHAR(16) NOT NULL UNIQUE,
    token_hash                 CHAR(64)    NOT NULL UNIQUE,
    custom_slug                VARCHAR(64) UNIQUE
        CHECK (custom_slug IS NULL OR (custom_slug ~ '^[a-z0-9][a-z0-9-]{2,62}[a-z0-9]$' AND position('--' in custom_slug) = 0)),
    scope_mode                 VARCHAR(16) NOT NULL DEFAULT 'single_node'
        CHECK (scope_mode IN ('single_node', 'subtree')),
    snapshot_mode              VARCHAR(20) NOT NULL DEFAULT 'live'
        CHECK (snapshot_mode IN ('live', 'pinned_revision')),
    pinned_revision            INTEGER     CHECK (pinned_revision IS NULL OR pinned_revision >= 1),
    included_embedded_node_ids CHAR(26)[]  NOT NULL DEFAULT '{}',
    status                     VARCHAR(24) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended_by_policy', 'expired', 'revoked')),
    password_hash              TEXT,
    password_version           INTEGER     NOT NULL DEFAULT 1 CHECK (password_version >= 1),
    expires_at                 TIMESTAMPTZ,
    show_toc                   BOOLEAN     NOT NULL DEFAULT TRUE,
    allow_raw_download         BOOLEAN     NOT NULL DEFAULT FALSE,
    view_count                 BIGINT      NOT NULL DEFAULT 0,
    last_accessed_at           TIMESTAMPTZ,
    created_by                 VARCHAR(64) NOT NULL,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at                 TIMESTAMPTZ,
    revoke_reason              VARCHAR(24) CHECK (revoke_reason IS NULL OR revoke_reason IN (
        'manual', 'policy_cascade', 'node_deleted', 'node_moved_space',
        'space_deleted', 'space_archived', 'expired_gc'
    )),
    CONSTRAINT chk_share_snapshot CHECK (
        (snapshot_mode = 'live' AND pinned_revision IS NULL) OR
        (snapshot_mode = 'pinned_revision' AND scope_mode = 'single_node' AND pinned_revision IS NOT NULL)
    )
);
CREATE UNIQUE INDEX uq_public_shares_one_active_per_node
    ON public_shares(node_id) WHERE status = 'active';
CREATE INDEX idx_public_shares_space_status
    ON public_shares(space_id, status);

CREATE TABLE retired_share_slugs (
    slug        VARCHAR(64) PRIMARY KEY,
    node_id     CHAR(26)    NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    retired_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '90 days')
);
CREATE INDEX idx_retired_slugs_expires ON retired_share_slugs(expires_at);

CREATE TABLE publish_targets (
    id                   CHAR(26) PRIMARY KEY,
    name                 VARCHAR(80)  NOT NULL,
    slug                 VARCHAR(64)  NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$'),
    description          VARCHAR(240) NOT NULL DEFAULT '',
    endpoint_url         TEXT         NOT NULL,
    auth_type            VARCHAR(24)  NOT NULL DEFAULT 'hmac_sha256'
        CHECK (auth_type IN ('hmac_sha256', 'bearer', 'hmac_and_bearer')),
    signing_secret_enc   BYTEA,
    bearer_token_enc     BYTEA,
    secret_fingerprint   VARCHAR(32)  NOT NULL DEFAULT '',
    supported_actions    TEXT[]       NOT NULL CHECK (cardinality(supported_actions) >= 1),
    supported_node_types TEXT[]       NOT NULL DEFAULT ARRAY['markdown'],
    timeout_ms           INTEGER      NOT NULL DEFAULT 10000 CHECK (timeout_ms BETWEEN 1000 AND 30000),
    max_retries          INTEGER      NOT NULL DEFAULT 3 CHECK (max_retries BETWEEN 0 AND 5),
    asset_url_ttl_sec    INTEGER      NOT NULL DEFAULT 900 CHECK (asset_url_ttl_sec BETWEEN 60 AND 3600),
    custom_headers       JSONB        NOT NULL DEFAULT '{}'::jsonb,
    is_enabled           BOOLEAN      NOT NULL DEFAULT TRUE,
    deleted_at           TIMESTAMPTZ,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_publish_targets_slug_live
    ON publish_targets(slug) WHERE deleted_at IS NULL;

CREATE TABLE external_publications (
    id                       CHAR(26) PRIMARY KEY,
    space_id                 CHAR(26) NOT NULL,
    node_id                  CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_id                CHAR(26) NOT NULL REFERENCES publish_targets(id) ON DELETE RESTRICT,
    remote_state             VARCHAR(16) NOT NULL DEFAULT 'none'
        CHECK (remote_state IN ('none', 'draft', 'published', 'unpublished')),
    delivery_state           VARCHAR(16) NOT NULL DEFAULT 'idle'
        CHECK (delivery_state IN ('idle', 'pending', 'failed')),
    last_action              VARCHAR(16) CHECK (last_action IS NULL OR last_action IN ('draft', 'publish', 'unpublish')),
    last_idempotency_key     VARCHAR(128),
    pending_snapshot_rev     INTEGER,
    published_revision       INTEGER,
    external_id              VARCHAR(256),
    external_url             TEXT CHECK (external_url IS NULL OR external_url ~* '^https?://'),
    ext_meta                 JSONB       NOT NULL DEFAULT '{}'::jsonb,
    policy_detached          BOOLEAN     NOT NULL DEFAULT FALSE,
    allow_one_time_unpublish BOOLEAN     NOT NULL DEFAULT FALSE,
    lease_owner              VARCHAR(64),
    lease_expires_at         TIMESTAMPTZ,
    last_error_code          VARCHAR(64),
    last_error_message       VARCHAR(512),
    attempt_count            INTEGER     NOT NULL DEFAULT 0,
    next_retry_at            TIMESTAMPTZ,
    last_synced_at           TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (node_id, target_id)
);
CREATE INDEX idx_ext_pub_pending_due
    ON external_publications(next_retry_at ASC, lease_expires_at ASC)
    WHERE delivery_state = 'pending';
CREATE INDEX idx_ext_pub_space_target
    ON external_publications(space_id, target_id);

CREATE TABLE publish_delivery_logs (
    delivery_id       CHAR(26) PRIMARY KEY,
    publication_id    CHAR(26) NOT NULL REFERENCES external_publications(id) ON DELETE CASCADE,
    node_id           CHAR(26) NOT NULL,
    action            VARCHAR(16) NOT NULL,
    idempotency_key   VARCHAR(128) NOT NULL,
    snapshot_revision INTEGER  NOT NULL,
    attempt_no        INTEGER  NOT NULL DEFAULT 1,
    http_status       INTEGER,
    latency_ms        INTEGER,
    error_code        VARCHAR(64),
    response_excerpt  VARCHAR(2048) NOT NULL DEFAULT '',
    is_aborted        BOOLEAN  NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_pub_logs_pub_time
    ON publish_delivery_logs(publication_id, created_at DESC);

-- +goose Down
SELECT 'forward-only migration';
