-- +goose Up
-- Budde Workspace M1 Core Schema (PRD-01 + PRD-02)
-- Forward-only migration managed by pressly/goose/v3.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ----------------------------------------------------------------------------
-- 1. Single-Owner Identity & Security Audit
-- ----------------------------------------------------------------------------
CREATE TABLE users (
    id            CHAR(26) PRIMARY KEY,
    email         VARCHAR(255) NOT NULL UNIQUE,
    display_name  VARCHAR(80)  NOT NULL,
    password_hash TEXT         NOT NULL,
    role          VARCHAR(16)  NOT NULL DEFAULT 'owner' CHECK (role IN ('owner')),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE owner_sessions (
    id           CHAR(26) PRIMARY KEY,
    user_id      CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   CHAR(64) NOT NULL UNIQUE,
    mfa_verified BOOLEAN  NOT NULL DEFAULT FALSE,
    user_agent   VARCHAR(255) NOT NULL DEFAULT '',
    client_ip    INET,
    expires_at   TIMESTAMPTZ  NOT NULL,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_owner_sessions_user_active
    ON owner_sessions(user_id, expires_at) WHERE revoked_at IS NULL;

CREATE TABLE security_audit_logs (
    id               CHAR(26) PRIMARY KEY,
    occurred_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    event_type       VARCHAR(48) NOT NULL,
    actor_type       VARCHAR(16) NOT NULL CHECK (actor_type IN ('owner', 'agent', 'guest', 'system')),
    actor_id         VARCHAR(64) NOT NULL DEFAULT '',
    client_ip        INET,
    user_agent       VARCHAR(255) NOT NULL DEFAULT '',
    target_space_id  CHAR(26),
    target_entity_id CHAR(26),
    outcome          VARCHAR(24) NOT NULL CHECK (outcome IN ('allowed', 'denied', 'failed', 'alert')),
    details_json     JSONB       NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX idx_security_audit_time ON security_audit_logs(occurred_at DESC);
CREATE INDEX idx_security_audit_event_time ON security_audit_logs(event_type, occurred_at DESC);

-- ----------------------------------------------------------------------------
-- 2. Spaces & Egress Policy Trust Boundaries
-- ----------------------------------------------------------------------------
CREATE TABLE spaces (
    id                       CHAR(26) PRIMARY KEY,
    slug                     VARCHAR(64)  NOT NULL
        CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$'),
    name                     VARCHAR(80)  NOT NULL CHECK (btrim(name) <> ''),
    description              VARCHAR(500) NOT NULL DEFAULT '',
    icon                     JSONB        NOT NULL DEFAULT '{"type":"lucide","value":"book-open","color_token":"blue"}'::jsonb,
    sort_order               VARCHAR(64)  NOT NULL,
    policy_preset            VARCHAR(24)  NOT NULL DEFAULT 'strict_private'
        CHECK (policy_preset IN ('strict_private', 'standard', 'publish_ready', 'custom')),
    egress_policy            JSONB        NOT NULL DEFAULT '{
        "allow_public_share": false,
        "allow_share_subtree": false,
        "allowed_publish_targets": [],
        "require_share_password": false,
        "default_share_ttl_hours": null,
        "max_share_ttl_hours": null,
        "allow_raw_markdown_download": true,
        "allow_artifact_external_media": false,
        "require_human_approval_for_mcp_egress": true,
        "mcp_draft_requires_approval": false,
        "require_approval_for_mcp_writes": false,
        "disable_offline_local_drafts": false
    }'::jsonb,
    policy_version           BIGINT       NOT NULL DEFAULT 1 CHECK (policy_version >= 1),
    enabled_modules          JSONB        NOT NULL DEFAULT '{"lifecycle": false}'::jsonb,
    lifecycle_config_version INTEGER      NOT NULL DEFAULT 0 CHECK (lifecycle_config_version >= 0),
    status                   VARCHAR(16)  NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived', 'trashed')),
    archived_at              TIMESTAMPTZ,
    deleted_at               TIMESTAMPTZ,
    purge_after_at           TIMESTAMPTZ,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_spaces_status_timestamps CHECK (
        (status = 'active'   AND archived_at IS NULL AND deleted_at IS NULL AND purge_after_at IS NULL) OR
        (status = 'archived' AND archived_at IS NOT NULL AND deleted_at IS NULL) OR
        (status = 'trashed'  AND deleted_at IS NOT NULL AND purge_after_at IS NOT NULL)
    )
);
CREATE UNIQUE INDEX uq_spaces_slug_live ON spaces(slug) WHERE status <> 'trashed';
CREATE INDEX idx_spaces_sort ON spaces(sort_order ASC, id ASC) WHERE status <> 'trashed';

-- ----------------------------------------------------------------------------
-- 3. Space-Isolated CAS Media Blobs
-- ----------------------------------------------------------------------------
CREATE TABLE media_blobs (
    id                 CHAR(26) PRIMARY KEY,
    space_id           CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    sha256             CHAR(64) NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    byte_size          BIGINT   NOT NULL CHECK (byte_size >= 0),
    mime_type          VARCHAR(128) NOT NULL,
    detected_ext       VARCHAR(24)  NOT NULL DEFAULT '',
    original_filename  VARCHAR(255) NOT NULL DEFAULT '',
    storage_key        VARCHAR(512) NOT NULL UNIQUE,
    gc_state           VARCHAR(16)  NOT NULL DEFAULT 'active'
        CHECK (gc_state IN ('active', 'unreferenced', 'deleting')),
    grace_until        TIMESTAMPTZ  NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    unreferenced_since TIMESTAMPTZ,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id)
);
CREATE UNIQUE INDEX uq_media_blobs_space_sha256_live
    ON media_blobs(space_id, sha256) WHERE gc_state <> 'deleting';
CREATE INDEX idx_media_blobs_gc_sweep
    ON media_blobs(gc_state, unreferenced_since) WHERE gc_state IN ('unreferenced', 'deleting');

CREATE TABLE pending_blob_deletions (
    id          CHAR(26) PRIMARY KEY,
    storage_key VARCHAR(512) NOT NULL UNIQUE,
    space_id    CHAR(26),
    enqueued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    attempts    INTEGER     NOT NULL DEFAULT 0,
    last_error  VARCHAR(512) NOT NULL DEFAULT ''
);
CREATE INDEX idx_pending_blob_del_enqueued ON pending_blob_deletions(enqueued_at ASC);

-- ----------------------------------------------------------------------------
-- 4. Recursive Document-First Nodes & Search Index
-- ----------------------------------------------------------------------------
CREATE TABLE nodes (
    id                        CHAR(26) PRIMARY KEY,
    space_id                  CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    parent_id                 CHAR(26),
    node_kind                 VARCHAR(24)  NOT NULL
        CHECK (node_kind IN ('markdown', 'html_artifact')),
    title                     VARCHAR(255) NOT NULL DEFAULT 'Untitled',
    slug                      VARCHAR(128) NOT NULL
        CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,126}[a-z0-9])?$' AND position('--' in slug) = 0),
    icon                      JSONB,
    content_md                TEXT,
    frontmatter_json          JSONB        NOT NULL DEFAULT '{}'::jsonb,
    active_artifact_bundle_id CHAR(26),
    content_hash              CHAR(64)     NOT NULL CHECK (content_hash ~ '^[0-9a-f]{64}$'),
    sort_order                VARCHAR(64)  NOT NULL,
    current_revision          INTEGER      NOT NULL DEFAULT 1 CHECK (current_revision >= 1),
    tags                      TEXT[]       NOT NULL DEFAULT '{}',
    word_count                INTEGER      NOT NULL DEFAULT 0 CHECK (word_count >= 0),
    has_children              BOOLEAN      NOT NULL DEFAULT FALSE,
    deleted_at                TIMESTAMPTZ,
    deleted_root_id           CHAR(26),
    original_parent_id        CHAR(26),
    created_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id),
    CONSTRAINT fk_nodes_same_space_parent
        FOREIGN KEY (space_id, parent_id) REFERENCES nodes(space_id, id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT chk_nodes_no_self_parent CHECK (parent_id IS NULL OR parent_id <> id),
    CONSTRAINT chk_nodes_kind_payload CHECK (
        (node_kind = 'markdown' AND content_md IS NOT NULL AND active_artifact_bundle_id IS NULL) OR
        (node_kind = 'html_artifact' AND content_md IS NULL)
    ),
    CONSTRAINT chk_nodes_trash_consistency CHECK (
        (deleted_at IS NULL AND deleted_root_id IS NULL) OR
        (deleted_at IS NOT NULL AND deleted_root_id IS NOT NULL)
    )
);
CREATE INDEX idx_nodes_tree_children
    ON nodes(space_id, parent_id, sort_order ASC, id ASC) WHERE deleted_at IS NULL;
CREATE INDEX idx_nodes_root_children
    ON nodes(space_id, sort_order ASC, id ASC) WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX uq_nodes_sibling_slug_live
    ON nodes(space_id, parent_id, slug) NULLS NOT DISTINCT WHERE deleted_at IS NULL;
CREATE INDEX idx_nodes_trash_roots
    ON nodes(space_id, deleted_at DESC) WHERE deleted_at IS NOT NULL AND deleted_root_id = id;
CREATE INDEX idx_nodes_deleted_root_id
    ON nodes(space_id, deleted_root_id) WHERE deleted_root_id IS NOT NULL;
CREATE INDEX idx_nodes_tags_gin ON nodes USING GIN (tags) WHERE deleted_at IS NULL;

CREATE TABLE node_search_index (
    node_id       CHAR(26) PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    space_id      CHAR(26) NOT NULL,
    node_kind     VARCHAR(24) NOT NULL,
    title_trgm    TEXT        NOT NULL,
    plain_excerpt TEXT        NOT NULL DEFAULT '',
    tsv_document  TSVECTOR    NOT NULL,
    indexed_rev   INTEGER     NOT NULL,
    deleted_at    TIMESTAMPTZ,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_search_tsv_gin
    ON node_search_index USING GIN (tsv_document) WHERE deleted_at IS NULL;
CREATE INDEX idx_search_title_trgm_gin
    ON node_search_index USING GIN (title_trgm gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_search_space_kind
    ON node_search_index(space_id, node_kind) WHERE deleted_at IS NULL;

-- ----------------------------------------------------------------------------
-- 5. HTML Artifact Bundles, Entries & Staging Uploads
-- ----------------------------------------------------------------------------
CREATE TABLE html_artifact_bundles (
    id              CHAR(26) PRIMARY KEY,
    space_id        CHAR(26) NOT NULL,
    node_id         CHAR(26) NOT NULL,
    bundle_kind     VARCHAR(16) NOT NULL CHECK (bundle_kind IN ('single_file', 'multi_file')),
    entry_path      VARCHAR(512) NOT NULL,
    total_bytes     BIGINT       NOT NULL CHECK (total_bytes >= 0),
    file_count      INTEGER      NOT NULL CHECK (file_count >= 1 AND file_count <= 500),
    manifest_sha256 CHAR(64)     NOT NULL CHECK (manifest_sha256 ~ '^[0-9a-f]{64}$'),
    csp_profile     VARCHAR(32)  NOT NULL DEFAULT 'strict_offline'
        CHECK (csp_profile IN ('strict_offline', 'strict_offline_no_eval', 'allow_https_static_media')),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id),
    CONSTRAINT fk_bundle_same_space_node
        FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE nodes
    ADD CONSTRAINT fk_nodes_active_artifact_bundle
    FOREIGN KEY (space_id, active_artifact_bundle_id)
    REFERENCES html_artifact_bundles(space_id, id) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE artifact_file_entries (
    bundle_id     CHAR(26)     NOT NULL REFERENCES html_artifact_bundles(id) ON DELETE CASCADE,
    space_id      CHAR(26)     NOT NULL,
    relative_path VARCHAR(512) NOT NULL,
    blob_id       CHAR(26)     NOT NULL,
    mime_type     VARCHAR(128) NOT NULL,
    byte_size     BIGINT       NOT NULL CHECK (byte_size >= 0),
    PRIMARY KEY (bundle_id, relative_path),
    CONSTRAINT fk_artifact_entry_same_space_blob
        FOREIGN KEY (space_id, blob_id) REFERENCES media_blobs(space_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_artifact_entries_blob ON artifact_file_entries(blob_id);

CREATE TABLE artifact_staging_uploads (
    id                CHAR(26) PRIMARY KEY,
    space_id          CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    target_node_id    CHAR(26),
    staging_path      VARCHAR(512) NOT NULL,
    candidate_entries JSONB    NOT NULL DEFAULT '[]'::jsonb,
    total_bytes       BIGINT   NOT NULL CHECK (total_bytes >= 0),
    expires_at        TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '10 minutes'),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_artifact_staging_expires ON artifact_staging_uploads(expires_at);

-- ----------------------------------------------------------------------------
-- 6. Immutable Append-Only Revisions, Asset Refs & Backlinks
-- ----------------------------------------------------------------------------
CREATE TABLE node_revisions (
    id                   CHAR(26) PRIMARY KEY,
    node_id              CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    revision_number      INTEGER  NOT NULL CHECK (revision_number >= 1),
    previous_revision    INTEGER,
    title_snapshot       VARCHAR(255) NOT NULL,
    content_md_snapshot  TEXT,
    frontmatter_snapshot JSONB    NOT NULL DEFAULT '{}'::jsonb,
    artifact_bundle_id   CHAR(26) REFERENCES html_artifact_bundles(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    content_hash         CHAR(64) NOT NULL,
    is_checkpoint        BOOLEAN  NOT NULL DEFAULT TRUE,
    change_source        VARCHAR(32) NOT NULL CHECK (change_source IN (
        'web_manual', 'web_autosave', 'mcp_patch', 'mcp_append', 'mcp_artifact',
        'conflict_resolution', 'metadata_title', 'rollback', 'import_batch', 'system_migration'
    )),
    author_type          VARCHAR(16) NOT NULL CHECK (author_type IN ('owner', 'agent', 'system')),
    author_id            VARCHAR(64) NOT NULL,
    summary              VARCHAR(240) NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (node_id, revision_number),
    CONSTRAINT chk_rev_chain CHECK (
        (revision_number = 1 AND previous_revision IS NULL) OR
        (revision_number > 1 AND previous_revision = revision_number - 1)
    ),
    CONSTRAINT chk_rev_payload_mutex CHECK (
        (content_md_snapshot IS NOT NULL AND artifact_bundle_id IS NULL) OR
        (content_md_snapshot IS NULL AND artifact_bundle_id IS NOT NULL)
    )
);
CREATE INDEX idx_node_revisions_node_desc ON node_revisions(node_id, revision_number DESC);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fn_guard_node_revisions_immutable() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'node_revisions is append-only immutable';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_node_revisions_immutable
    BEFORE UPDATE ON node_revisions
    FOR EACH ROW EXECUTE FUNCTION fn_guard_node_revisions_immutable();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fn_guard_node_kind_immutable() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.node_kind <> OLD.node_kind THEN
        RAISE EXCEPTION 'nodes.node_kind is immutable after creation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_nodes_kind_immutable
    BEFORE UPDATE OF node_kind ON nodes
    FOR EACH ROW EXECUTE FUNCTION fn_guard_node_kind_immutable();

CREATE TABLE node_asset_refs (
    id              CHAR(26) PRIMARY KEY,
    space_id        CHAR(26) NOT NULL,
    node_id         CHAR(26) NOT NULL,
    revision_number INTEGER,
    blob_id         CHAR(26) NOT NULL,
    ref_source      VARCHAR(24) NOT NULL DEFAULT 'markdown_body'
        CHECK (ref_source IN ('markdown_body', 'frontmatter')),
    logical_path    VARCHAR(512) NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_asset_refs_same_space_node
        FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_asset_refs_same_space_blob
        FOREIGN KEY (space_id, blob_id) REFERENCES media_blobs(space_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX uq_node_asset_refs_dedup
    ON node_asset_refs(node_id, revision_number, blob_id, ref_source, logical_path) NULLS NOT DISTINCT;
CREATE INDEX idx_node_asset_refs_blob_id ON node_asset_refs(blob_id);
CREATE INDEX idx_node_asset_refs_node_live ON node_asset_refs(node_id, blob_id) WHERE revision_number IS NULL;

CREATE TABLE node_links (
    id               CHAR(26) PRIMARY KEY,
    source_space_id  CHAR(26) NOT NULL,
    source_node_id   CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_node_id   CHAR(26) NOT NULL,
    target_state     VARCHAR(16) NOT NULL DEFAULT 'active'
        CHECK (target_state IN ('active', 'trashed', 'purged')),
    display_alias    VARCHAR(255),
    heading_anchor   VARCHAR(128),
    context_snippet  VARCHAR(300) NOT NULL DEFAULT '',
    occurrence_index INTEGER      NOT NULL DEFAULT 0 CHECK (occurrence_index >= 0),
    UNIQUE (source_node_id, target_node_id, occurrence_index)
);
CREATE INDEX idx_node_links_source ON node_links(source_node_id);
CREATE INDEX idx_node_links_target ON node_links(target_node_id, source_node_id);

-- ----------------------------------------------------------------------------
-- 7. Realtime Events & Worker Checkpoints
-- ----------------------------------------------------------------------------
CREATE TABLE workspace_events (
    event_seq        BIGSERIAL PRIMARY KEY,
    event_id         CHAR(26)    NOT NULL UNIQUE,
    tx_xid           xid8        NOT NULL DEFAULT pg_current_xact_id(),
    event_type       VARCHAR(48) NOT NULL,
    space_id         CHAR(26),
    origin_client_id VARCHAR(64) NOT NULL DEFAULT '',
    actor_type       VARCHAR(16) NOT NULL,
    payload          JSONB       NOT NULL,
    occurred_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workspace_events_time ON workspace_events(occurred_at);
CREATE INDEX idx_workspace_events_tx_xid ON workspace_events(tx_xid);

CREATE TABLE worker_checkpoints (
    worker_name   VARCHAR(64) PRIMARY KEY,
    last_safe_seq BIGINT      NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS worker_checkpoints;
DROP TABLE IF EXISTS workspace_events;
DROP TABLE IF EXISTS node_links;
DROP TABLE IF EXISTS node_asset_refs;
DROP TRIGGER IF EXISTS trg_nodes_kind_immutable ON nodes;
DROP FUNCTION IF EXISTS fn_guard_node_kind_immutable();
DROP TRIGGER IF EXISTS trg_node_revisions_immutable ON node_revisions;
DROP FUNCTION IF EXISTS fn_guard_node_revisions_immutable();
DROP TABLE IF EXISTS node_revisions;
DROP TABLE IF EXISTS artifact_staging_uploads;
DROP TABLE IF EXISTS artifact_file_entries;
ALTER TABLE nodes DROP CONSTRAINT IF EXISTS fk_nodes_active_artifact_bundle;
DROP TABLE IF EXISTS html_artifact_bundles;
DROP TABLE IF EXISTS node_search_index;
DROP TABLE IF EXISTS nodes;
DROP TABLE IF EXISTS pending_blob_deletions;
DROP TABLE IF EXISTS media_blobs;
DROP TABLE IF EXISTS spaces;
DROP TABLE IF EXISTS security_audit_logs;
DROP TABLE IF EXISTS owner_sessions;
DROP TABLE IF EXISTS users;
