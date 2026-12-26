-- +goose Up
-- Budde Workspace Unified Document Metadata (Schema v9)
-- Forward-only migration managed by pressly/goose/v3.

ALTER TABLE nodes
    ADD COLUMN doc_type VARCHAR(32) NOT NULL DEFAULT 'document'
        CHECK (doc_type IN ('document', 'note', 'spec', 'journal', 'artifact_page')),
    ADD COLUMN cover_json JSONB,
    ADD COLUMN meta_json JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE nodes SET doc_type = 'artifact_page' WHERE node_kind = 'html_artifact';

-- +goose StatementBegin
DO $$
DECLARE
    cname TEXT;
BEGIN
    SELECT c.conname INTO cname
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    WHERE t.relname = 'node_asset_refs'
      AND c.contype = 'c'
      AND pg_get_constraintdef(c.oid) ILIKE '%ref_source%'
    LIMIT 1;
    IF cname IS NOT NULL THEN
        EXECUTE format('ALTER TABLE node_asset_refs DROP CONSTRAINT %I', cname);
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE node_asset_refs
    ADD CONSTRAINT node_asset_refs_ref_source_check
    CHECK (ref_source IN ('markdown_body', 'frontmatter', 'cover', 'meta'));

-- +goose Down
SELECT 'forward-only migration';
