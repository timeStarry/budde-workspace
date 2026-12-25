-- +goose Up
ALTER TABLE mcp_tokens
    ADD COLUMN IF NOT EXISTS global_capabilities JSONB NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE mcp_tokens
    DROP COLUMN IF EXISTS global_capabilities;
