-- +goose Up
-- Budde Workspace M2 Schema (PRD-03 Orthogonal Lifecycle + PRD-04 AI-Native MCP & Agent Inbox)
-- Forward-only migration managed by pressly/goose/v3.

-- ----------------------------------------------------------------------------
-- 1. Orthogonal Optional Lifecycle (1:0..1 NodeLifecycle, zero L0 pollution)
-- ----------------------------------------------------------------------------
CREATE TABLE item_types (
    id                  CHAR(26) PRIMARY KEY,
    space_id            CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    slug                VARCHAR(40) NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    name                VARCHAR(32) NOT NULL CHECK (btrim(name) <> ''),
    color_token         VARCHAR(24) NOT NULL CHECK (color_token IN (
        'accent-blue', 'accent-teal', 'accent-green', 'accent-amber',
        'accent-orange', 'accent-rose', 'accent-purple', 'accent-slate'
    )),
    icon                VARCHAR(40) NOT NULL,
    default_review_days INTEGER     CHECK (default_review_days IS NULL OR default_review_days BETWEEN 1 AND 365),
    sort_order          INTEGER     NOT NULL DEFAULT 0,
    is_default          BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, id),
    UNIQUE (space_id, slug),
    UNIQUE (space_id, name)
);
CREATE UNIQUE INDEX uq_item_types_default_per_space
    ON item_types(space_id) WHERE is_default = TRUE;

CREATE TABLE lifecycle_stages (
    id              CHAR(26) PRIMARY KEY,
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    item_type_id    CHAR(26) NOT NULL,
    slug            VARCHAR(40) NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    name            VARCHAR(24) NOT NULL CHECK (btrim(name) <> ''),
    color_token     VARCHAR(24) NOT NULL CHECK (color_token IN (
        'accent-blue', 'accent-teal', 'accent-green', 'accent-amber',
        'accent-orange', 'accent-rose', 'accent-purple', 'accent-slate'
    )),
    sort_order      INTEGER     NOT NULL DEFAULT 0,
    is_initial      BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, item_type_id, id),
    UNIQUE (item_type_id, slug),
    UNIQUE (item_type_id, name),
    CONSTRAINT fk_stages_same_space_type
        FOREIGN KEY (space_id, item_type_id) REFERENCES item_types(space_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uq_lifecycle_stages_initial_per_type
    ON lifecycle_stages(item_type_id) WHERE is_initial = TRUE;

CREATE TABLE node_lifecycles (
    node_id              CHAR(26) PRIMARY KEY,
    space_id             CHAR(26) NOT NULL,
    status               VARCHAR(16) NOT NULL DEFAULT 'pool'
        CHECK (status IN ('pool', 'active', 'paused', 'done', 'archived')),
    entry_presentation   VARCHAR(16) NOT NULL DEFAULT 'expanded'
        CHECK (entry_presentation IN ('card', 'expanded')),
    item_type_id         CHAR(26),
    stage_id             CHAR(26),
    previous_status      VARCHAR(16) CHECK (previous_status IS NULL OR previous_status IN ('pool', 'active', 'paused', 'done')),
    previous_stage_id    CHAR(26),
    is_pinned            BOOLEAN     NOT NULL DEFAULT FALSE,
    pinned_at            TIMESTAMPTZ,
    review_mode          VARCHAR(16) NOT NULL DEFAULT 'inherit'
        CHECK (review_mode IN ('inherit', 'custom', 'disabled')),
    review_days_override INTEGER     CHECK (review_days_override IS NULL OR review_days_override BETWEEN 1 AND 365),
    last_reviewed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_review_due_at   TIMESTAMPTZ,
    entered_stage_at     TIMESTAMPTZ,
    completed_at         TIMESTAMPTZ,
    archived_at          TIMESTAMPTZ,
    lifecycle_version    INTEGER     NOT NULL DEFAULT 1 CHECK (lifecycle_version >= 1),
    enrolled_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- INV-LC-01 & INV-LC-02: deferrable composite FKs enforce strict space & type ownership
    CONSTRAINT fk_lc_same_space_node
        FOREIGN KEY (space_id, node_id) REFERENCES nodes(space_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_lc_same_space_type
        FOREIGN KEY (space_id, item_type_id) REFERENCES item_types(space_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_lc_same_type_stage
        FOREIGN KEY (space_id, item_type_id, stage_id) REFERENCES lifecycle_stages(space_id, item_type_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT fk_lc_same_type_prev_stage
        FOREIGN KEY (space_id, item_type_id, previous_stage_id) REFERENCES lifecycle_stages(space_id, item_type_id, id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    -- INV-LC-03: strict per-status column closure
    CONSTRAINT chk_lc_state_closure CHECK (
        (status IN ('active', 'paused', 'done')
            AND item_type_id IS NOT NULL AND stage_id IS NOT NULL
            AND previous_status IS NULL AND previous_stage_id IS NULL AND archived_at IS NULL)
        OR
        (status = 'pool'
            AND stage_id IS NULL AND previous_status IS NULL AND previous_stage_id IS NULL AND archived_at IS NULL)
        OR
        (status = 'archived'
            AND stage_id IS NULL AND archived_at IS NOT NULL AND previous_status IS NOT NULL
            AND (
                (previous_status = 'pool' AND previous_stage_id IS NULL) OR
                (previous_status IN ('active', 'paused', 'done') AND item_type_id IS NOT NULL AND previous_stage_id IS NOT NULL)
            ))
    ),
    -- INV-LC-04: review mode & next_review_due_at consistency
    CONSTRAINT chk_lc_review_consistency CHECK (
        ((review_mode = 'custom' AND review_days_override IS NOT NULL) OR
         (review_mode <> 'custom' AND review_days_override IS NULL))
        AND
        (((status <> 'active' OR review_mode = 'disabled') AND next_review_due_at IS NULL) OR
         (status = 'active' AND review_mode <> 'disabled'))
    )
);
CREATE INDEX idx_lc_needs_review
    ON node_lifecycles(space_id, next_review_due_at ASC)
    WHERE status = 'active' AND next_review_due_at IS NOT NULL;
CREATE INDEX idx_lc_board_active
    ON node_lifecycles(space_id, status, item_type_id, stage_id);
CREATE INDEX idx_lc_archived_desc
    ON node_lifecycles(space_id, archived_at DESC)
    WHERE status = 'archived';

CREATE TABLE lifecycle_batches (
    id              CHAR(26) PRIMARY KEY,
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    batch_type      VARCHAR(32) NOT NULL CHECK (batch_type IN ('batch_archive_done', 'batch_triage')),
    actor_type      VARCHAR(16) NOT NULL CHECK (actor_type IN ('owner', 'system')),
    actor_id        VARCHAR(64) NOT NULL,
    idempotency_key VARCHAR(128),
    affected_count  INTEGER     NOT NULL CHECK (affected_count >= 0 AND affected_count <= 500),
    items_snapshot  JSONB       NOT NULL DEFAULT '[]'::jsonb,
    expires_at      TIMESTAMPTZ NOT NULL,
    undone_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_lc_batches_idempotency
    ON lifecycle_batches(space_id, batch_type, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE lifecycle_events (
    id              CHAR(26) PRIMARY KEY,
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    node_id         CHAR(26) REFERENCES nodes(id) ON DELETE SET NULL,
    batch_id        CHAR(26) REFERENCES lifecycle_batches(id) ON DELETE SET NULL,
    event_type      VARCHAR(32) NOT NULL CHECK (event_type IN (
        'enrolled', 'detached', 'status_changed', 'stage_changed', 'type_changed',
        'reviewed', 'expanded_presentation', 'batch_archived', 'batch_undone',
        'restored', 'config_migrated', 'cross_space_migrated'
    )),
    actor_type      VARCHAR(16) NOT NULL CHECK (actor_type IN ('owner', 'agent', 'system')),
    actor_id        VARCHAR(64) NOT NULL,
    from_state      JSONB,
    to_state        JSONB,
    reason          VARCHAR(240) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_lc_events_space_time ON lifecycle_events(space_id, created_at DESC);
CREATE INDEX idx_lc_events_node_time ON lifecycle_events(node_id, created_at DESC) WHERE node_id IS NOT NULL;

-- ----------------------------------------------------------------------------
-- 2. MCP Tokens, Sessions, Idempotency, Audit & Periodic Bindings
-- ----------------------------------------------------------------------------
CREATE TABLE mcp_tokens (
    id                    CHAR(26) PRIMARY KEY,
    name                  VARCHAR(64) NOT NULL,
    token_prefix          CHAR(12)    NOT NULL,
    token_hash            CHAR(64)    NOT NULL UNIQUE,
    space_scopes          JSONB       NOT NULL DEFAULT '[]'::jsonb,
    rate_limit_tier       VARCHAR(16) NOT NULL DEFAULT 'standard'
        CHECK (rate_limit_tier IN ('restricted', 'standard', 'elevated')),
    rotated_from_token_id CHAR(26)    REFERENCES mcp_tokens(id) ON DELETE SET NULL,
    expires_at            TIMESTAMPTZ,
    last_used_at          TIMESTAMPTZ,
    last_used_ip          INET,
    revoked_at            TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mcp_tokens_active ON mcp_tokens(token_hash) WHERE revoked_at IS NULL;

CREATE TABLE mcp_sessions (
    session_id      VARCHAR(64) PRIMARY KEY,
    token_id        CHAR(26)    NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
    protocol_ver    VARCHAR(32) NOT NULL,
    client_info     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_active_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_mcp_sessions_token ON mcp_sessions(token_id);

CREATE TABLE mcp_idempotency_keys (
    token_id          CHAR(26)     NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
    tool_name         VARCHAR(64)  NOT NULL,
    idempotency_key   VARCHAR(128) NOT NULL,
    request_hash      CHAR(64)     NOT NULL,
    status            VARCHAR(16)  NOT NULL CHECK (status IN ('in_progress', 'completed')),
    response_payload  JSONB,
    expires_at        TIMESTAMPTZ  NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (token_id, tool_name, idempotency_key)
);
CREATE INDEX idx_mcp_idem_expires ON mcp_idempotency_keys(expires_at);

CREATE TABLE mcp_audit_logs (
    id                    CHAR(26) PRIMARY KEY,
    occurred_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    token_id              CHAR(26),
    token_prefix          CHAR(12),
    token_name            VARCHAR(64),
    session_id            VARCHAR(64),
    tool_name             VARCHAR(64) NOT NULL,
    target_space_id       CHAR(26),
    target_node_id        CHAR(26),
    idempotency_key       VARCHAR(128),
    args_redacted_summary JSONB       NOT NULL DEFAULT '{}'::jsonb,
    outcome               VARCHAR(32) NOT NULL,
    error_code            VARCHAR(64),
    revision_before       INTEGER,
    revision_after        INTEGER,
    latency_ms            INTEGER     NOT NULL DEFAULT 0,
    client_ip             INET
);
CREATE INDEX idx_mcp_audit_time ON mcp_audit_logs(occurred_at DESC);
CREATE INDEX idx_mcp_audit_token_time ON mcp_audit_logs(token_id, occurred_at DESC) WHERE token_id IS NOT NULL;

CREATE TABLE node_period_bindings (
    id          CHAR(26) PRIMARY KEY,
    space_id    CHAR(26) NOT NULL,
    parent_id   CHAR(26),
    period_key  VARCHAR(64) NOT NULL,
    node_id     CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    deleted_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_node_period_bindings_live
    ON node_period_bindings(space_id, parent_id, period_key) NULLS NOT DISTINCT
    WHERE deleted_at IS NULL;

CREATE TABLE node_append_dedupe (
    node_id               CHAR(26)     NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    dedupe_key            VARCHAR(128) NOT NULL,
    revision_after        INTEGER      NOT NULL,
    inserted_heading_slug VARCHAR(128),
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (node_id, dedupe_key)
);

-- ----------------------------------------------------------------------------
-- 3. Proposals, Egress Approvals, Agent Inbox & Inline Comments
-- ----------------------------------------------------------------------------
CREATE TABLE agent_proposals (
    id                        CHAR(26) PRIMARY KEY,
    space_id                  CHAR(26) NOT NULL,
    node_id                   CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_id                  CHAR(26) NOT NULL REFERENCES mcp_tokens(id) ON DELETE RESTRICT,
    tool_name                 VARCHAR(64) NOT NULL,
    base_revision             INTEGER  NOT NULL,
    proposed_operations       JSONB    NOT NULL DEFAULT '[]'::jsonb,
    proposed_content_snapshot TEXT,
    proposed_bundle_id        CHAR(26) REFERENCES html_artifact_bundles(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    summary                   VARCHAR(240) NOT NULL,
    status                    VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'superseded', 'expired', 'invalidated')),
    expires_at                TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '7 days'),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at                TIMESTAMPTZ
);
CREATE INDEX idx_proposals_pending
    ON agent_proposals(space_id, node_id, created_at DESC) WHERE status = 'pending';

CREATE TABLE pending_egress_approvals (
    id                      CHAR(26) PRIMARY KEY,
    space_id                CHAR(26) NOT NULL,
    node_id                 CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_id                CHAR(26) NOT NULL REFERENCES mcp_tokens(id) ON DELETE RESTRICT,
    action_kind             VARCHAR(32) NOT NULL CHECK (action_kind IN ('create_share_link', 'trigger_publish_target')),
    snapshot_revision       INTEGER  NOT NULL,
    snapshot_content_sha256 CHAR(64) NOT NULL,
    sanitized_params        JSONB    NOT NULL DEFAULT '{}'::jsonb,
    share_password_hash     TEXT,
    status                  VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'expired', 'invalidated')),
    expires_at              TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at              TIMESTAMPTZ
);
CREATE INDEX idx_egress_approvals_pending
    ON pending_egress_approvals(space_id, created_at DESC) WHERE status = 'pending';

CREATE TABLE agent_activities (
    id                    CHAR(26) PRIMARY KEY,
    space_id              CHAR(26) NOT NULL,
    node_id               CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_id              CHAR(26) REFERENCES mcp_tokens(id) ON DELETE SET NULL,
    token_name_snapshot   VARCHAR(64)  NOT NULL DEFAULT '',
    token_prefix_snapshot CHAR(12)     NOT NULL DEFAULT '',
    tool_name             VARCHAR(64)  NOT NULL,
    action_type           VARCHAR(32)  NOT NULL CHECK (action_type IN (
        'created', 'patched', 'appended', 'artifact_published', 'proposal_submitted',
        'lifecycle_updated', 'egress_executed', 'egress_approval_required'
    )),
    proposal_id           CHAR(26) REFERENCES agent_proposals(id) ON DELETE SET NULL,
    approval_id           CHAR(26) REFERENCES pending_egress_approvals(id) ON DELETE SET NULL,
    revision_before       INTEGER,
    revision_after        INTEGER,
    summary               VARCHAR(240) NOT NULL DEFAULT '',
    changed_anchors       JSONB        NOT NULL DEFAULT '[]'::jsonb,
    diff_stats            JSONB        NOT NULL DEFAULT '{}'::jsonb,
    review_status         VARCHAR(16)  NOT NULL DEFAULT 'unread'
        CHECK (review_status IN ('unread', 'read', 'accepted', 'reverted', 'approved', 'rejected', 'expired')),
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    reviewed_at           TIMESTAMPTZ
);
CREATE INDEX idx_agent_activities_inbox ON agent_activities(review_status, created_at DESC);
CREATE INDEX idx_agent_activities_node ON agent_activities(node_id, created_at DESC);

CREATE TABLE inline_comments (
    id                 CHAR(26) PRIMARY KEY,
    space_id           CHAR(26) NOT NULL,
    node_id            CHAR(26) NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    thread_root_id     CHAR(26) NOT NULL,
    linked_activity_id CHAR(26) REFERENCES agent_activities(id) ON DELETE SET NULL,
    anchor_revision    INTEGER  NOT NULL,
    anchor_type        VARCHAR(24) NOT NULL CHECK (anchor_type IN ('heading_section', 'artifact_file')),
    anchor_payload     JSONB    NOT NULL,
    author_type        VARCHAR(16) NOT NULL CHECK (author_type IN ('owner', 'agent', 'system')),
    author_label       VARCHAR(80) NOT NULL,
    body_markdown      TEXT     NOT NULL,
    status             VARCHAR(16) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at        TIMESTAMPTZ
);
CREATE INDEX idx_inline_comments_node ON inline_comments(node_id, status, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS inline_comments;
DROP TABLE IF EXISTS agent_activities;
DROP TABLE IF EXISTS pending_egress_approvals;
DROP TABLE IF EXISTS agent_proposals;
DROP TABLE IF EXISTS node_append_dedupe;
DROP TABLE IF EXISTS node_period_bindings;
DROP TABLE IF EXISTS mcp_audit_logs;
DROP TABLE IF EXISTS mcp_idempotency_keys;
DROP TABLE IF EXISTS mcp_sessions;
DROP TABLE IF EXISTS mcp_tokens;
DROP TABLE IF EXISTS lifecycle_events;
DROP TABLE IF EXISTS lifecycle_batches;
DROP TABLE IF EXISTS node_lifecycles;
DROP TABLE IF EXISTS lifecycle_stages;
DROP TABLE IF EXISTS item_types;
