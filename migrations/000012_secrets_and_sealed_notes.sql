-- +goose Up
-- RFC-07A: Structured Space Secret Vault (envelope-encrypted at rest, zero-exposure Agent proxy)
-- RFC-07B: Whole-document End-to-End Encrypted Sealed Notes (client-side WebCrypto PBKDF2 + AES-256-GCM)

CREATE TABLE IF NOT EXISTS workspace_secrets (
    id                CHAR(26) PRIMARY KEY,
    space_id          CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    node_id           CHAR(26) REFERENCES nodes(id) ON DELETE SET NULL,
    slug              VARCHAR(96) NOT NULL,
    label             VARCHAR(120) NOT NULL,
    secret_kind       VARCHAR(32) NOT NULL DEFAULT 'api_key'
                      CHECK (secret_kind IN ('api_key', 'bearer_token', 'password', 'ssh_key', 'env_pair', 'custom')),
    value_encrypted   BYTEA NOT NULL,
    key_version       INTEGER NOT NULL DEFAULT 1,
    agent_policy_json JSONB NOT NULL DEFAULT '{"allow_agent_use":false,"allowed_hosts":[],"allowed_slots":["header"],"require_approval":false}'::jsonb,
    last_used_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (space_id, slug)
);

CREATE INDEX IF NOT EXISTS idx_workspace_secrets_space ON workspace_secrets (space_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_workspace_secrets_node ON workspace_secrets (node_id) WHERE node_id IS NOT NULL;

ALTER TABLE nodes
    ADD COLUMN IF NOT EXISTS encryption_mode VARCHAR(24) NOT NULL DEFAULT 'none'
        CHECK (encryption_mode IN ('none', 'e2ee_passphrase')),
    ADD COLUMN IF NOT EXISTS encrypted_payload_json JSONB;

ALTER TABLE node_revisions
    ADD COLUMN IF NOT EXISTS encrypted_payload_snapshot JSONB;

-- +goose Down
SELECT 'forward-only migration';
