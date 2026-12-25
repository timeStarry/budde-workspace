-- +goose Up
ALTER TABLE mcp_tokens
    ADD COLUMN IF NOT EXISTS display_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS avatar_kind TEXT NOT NULL DEFAULT 'initials',
    ADD COLUMN IF NOT EXISTS avatar_emoji TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS avatar_color_token TEXT NOT NULL DEFAULT 'blue',
    ADD COLUMN IF NOT EXISTS avatar_blob_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS avatar_mime TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS profile_locked BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS profile_updated_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE mcp_tokens
    DROP COLUMN IF EXISTS profile_updated_at,
    DROP COLUMN IF EXISTS profile_locked,
    DROP COLUMN IF EXISTS avatar_mime,
    DROP COLUMN IF EXISTS avatar_blob_hash,
    DROP COLUMN IF EXISTS avatar_color_token,
    DROP COLUMN IF EXISTS avatar_emoji,
    DROP COLUMN IF EXISTS avatar_kind,
    DROP COLUMN IF EXISTS display_name;
