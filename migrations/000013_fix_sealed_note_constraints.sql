-- +goose Up
-- Fix database constraints for end-to-end encrypted Sealed Notes (RFC-07B):
-- 1) Allow markdown nodes in e2ee_passphrase mode to store encrypted_payload_json with NULL content_md.
-- 2) Allow node_revisions to store encrypted_payload_snapshot with NULL content_md_snapshot and artifact_bundle_id.
-- 3) Allow 'node_sealed' as a public_shares revoke_reason when sealing revokes active shares.

ALTER TABLE nodes DROP CONSTRAINT IF EXISTS chk_nodes_kind_payload;
ALTER TABLE nodes ADD CONSTRAINT chk_nodes_kind_payload CHECK (
    (node_kind = 'markdown' AND encryption_mode = 'none' AND content_md IS NOT NULL AND active_artifact_bundle_id IS NULL AND encrypted_payload_json IS NULL) OR
    (node_kind = 'markdown' AND encryption_mode = 'e2ee_passphrase' AND content_md IS NULL AND active_artifact_bundle_id IS NULL AND encrypted_payload_json IS NOT NULL) OR
    (node_kind = 'html_artifact' AND content_md IS NULL AND encryption_mode = 'none' AND encrypted_payload_json IS NULL)
);

ALTER TABLE node_revisions DROP CONSTRAINT IF EXISTS chk_rev_payload_mutex;
ALTER TABLE node_revisions ADD CONSTRAINT chk_rev_payload_mutex CHECK (
    (content_md_snapshot IS NOT NULL AND artifact_bundle_id IS NULL AND encrypted_payload_snapshot IS NULL) OR
    (content_md_snapshot IS NULL AND artifact_bundle_id IS NOT NULL AND encrypted_payload_snapshot IS NULL) OR
    (content_md_snapshot IS NULL AND artifact_bundle_id IS NULL AND encrypted_payload_snapshot IS NOT NULL)
);

ALTER TABLE public_shares DROP CONSTRAINT IF EXISTS public_shares_revoke_reason_check;
ALTER TABLE public_shares ADD CONSTRAINT public_shares_revoke_reason_check CHECK (
    revoke_reason IS NULL OR revoke_reason IN (
        'manual', 'policy_cascade', 'node_deleted', 'node_moved_space',
        'space_deleted', 'space_archived', 'expired_gc', 'node_sealed'
    )
);

-- +goose Down
SELECT 'forward-only migration';
