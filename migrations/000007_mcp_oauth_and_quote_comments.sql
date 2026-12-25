-- +goose Up
ALTER TABLE mcp_tokens
    ADD COLUMN IF NOT EXISTS auth_source VARCHAR(16) NOT NULL DEFAULT 'manual'
        CHECK (auth_source IN ('manual', 'oauth')),
    ADD COLUMN IF NOT EXISTS oauth_client_id VARCHAR(64);

CREATE TABLE IF NOT EXISTS mcp_oauth_clients (
    client_id                  VARCHAR(64) PRIMARY KEY,
    client_name                VARCHAR(120) NOT NULL,
    redirect_uris              JSONB        NOT NULL DEFAULT '[]'::jsonb,
    grant_types                JSONB        NOT NULL DEFAULT '["authorization_code","refresh_token"]'::jsonb,
    token_endpoint_auth_method VARCHAR(32)  NOT NULL DEFAULT 'none',
    created_at                 TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS mcp_oauth_auth_codes (
    code_hash             CHAR(64)     PRIMARY KEY,
    client_id             VARCHAR(64)  NOT NULL REFERENCES mcp_oauth_clients(client_id) ON DELETE CASCADE,
    redirect_uri          TEXT         NOT NULL,
    code_challenge        VARCHAR(128) NOT NULL,
    code_challenge_method VARCHAR(16)  NOT NULL CHECK (code_challenge_method = 'S256'),
    resource              TEXT         NOT NULL DEFAULT '',
    scope                 TEXT         NOT NULL DEFAULT '',
    token_name            VARCHAR(64)  NOT NULL,
    space_scopes          JSONB        NOT NULL DEFAULT '[]'::jsonb,
    global_capabilities   JSONB        NOT NULL DEFAULT '[]'::jsonb,
    rate_limit_tier       VARCHAR(16)  NOT NULL DEFAULT 'standard',
    expires_at            TIMESTAMPTZ  NOT NULL,
    consumed_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS mcp_oauth_refresh_tokens (
    id           CHAR(26)    PRIMARY KEY,
    token_id     CHAR(26)    NOT NULL REFERENCES mcp_tokens(id) ON DELETE CASCADE,
    client_id    VARCHAR(64) NOT NULL REFERENCES mcp_oauth_clients(client_id) ON DELETE CASCADE,
    refresh_hash CHAR(64)    NOT NULL UNIQUE,
    expires_at   TIMESTAMPTZ NOT NULL,
    rotated_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_refresh_token_id
    ON mcp_oauth_refresh_tokens(token_id);

ALTER TABLE inline_comments
    DROP CONSTRAINT IF EXISTS inline_comments_anchor_type_check;
ALTER TABLE inline_comments
    ADD CONSTRAINT inline_comments_anchor_type_check
    CHECK (anchor_type IN ('heading_section', 'artifact_file', 'text_quote'));

-- +goose Down
ALTER TABLE inline_comments
    DROP CONSTRAINT IF EXISTS inline_comments_anchor_type_check;
ALTER TABLE inline_comments
    ADD CONSTRAINT inline_comments_anchor_type_check
    CHECK (anchor_type IN ('heading_section', 'artifact_file'));

DROP TABLE IF EXISTS mcp_oauth_refresh_tokens;
DROP TABLE IF EXISTS mcp_oauth_auth_codes;
DROP TABLE IF EXISTS mcp_oauth_clients;

ALTER TABLE mcp_tokens
    DROP COLUMN IF EXISTS oauth_client_id,
    DROP COLUMN IF EXISTS auth_source;
