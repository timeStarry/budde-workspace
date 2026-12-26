-- +goose Up
-- Budde Workspace Batch 2: Unified Document Type Custom Fields & Semantic Canvas Scenes (Schema v10)
-- Forward-only migration managed by pressly/goose/v3.

ALTER TABLE item_types
    ADD COLUMN IF NOT EXISTS custom_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS workflow_enabled BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE nodes
    ADD COLUMN IF NOT EXISTS item_type_id CHAR(26) REFERENCES item_types(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_nodes_item_type
    ON nodes(space_id, item_type_id)
    WHERE item_type_id IS NOT NULL AND deleted_at IS NULL;

-- +goose StatementBegin
DO $$
DECLARE
    cname TEXT;
BEGIN
    SELECT c.conname INTO cname
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    WHERE t.relname = 'nodes'
      AND c.contype = 'c'
      AND pg_get_constraintdef(c.oid) ILIKE '%doc_type%'
    LIMIT 1;
    IF cname IS NOT NULL THEN
        EXECUTE format('ALTER TABLE nodes DROP CONSTRAINT %I', cname);
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE nodes
    ADD CONSTRAINT nodes_doc_type_check
    CHECK (doc_type IN ('document', 'note', 'spec', 'journal', 'artifact_page', 'canvas'));

CREATE TABLE IF NOT EXISTS canvas_scenes (
    node_id         CHAR(26) PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    space_id        CHAR(26) NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    schema_version  INTEGER      NOT NULL DEFAULT 1,
    scene_json      JSONB        NOT NULL DEFAULT '{"type":"excalidraw","version":2,"elements":[],"appState":{},"files":{}}'::jsonb,
    semantic_json   JSONB,
    preview_svg     TEXT         NOT NULL DEFAULT '',
    revision        INTEGER      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by_type VARCHAR(16)  NOT NULL DEFAULT 'owner',
    updated_by_id   VARCHAR(64)  NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_canvas_scenes_space ON canvas_scenes(space_id);

-- +goose Down
SELECT 'forward-only migration';
