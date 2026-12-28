//go:build integration

package app_test

import (
	"strings"
	"testing"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/migrations"
)

func TestUnifiedDocumentV9MetadataCoverRefAndAuthoritativeEditor(t *testing.T) {
	env := newTestEnv(t)
	env.setupOwner()
	ctx := env.ctx

	var version int64
	if err := env.pool.QueryRow(ctx, `SELECT version_id FROM goose_db_version WHERE is_applied = TRUE ORDER BY id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("read goose schema version: %v", err)
	}
	if version < migrations.LatestSchemaVersion {
		t.Fatalf("expected schema version >= %d, got %d", migrations.LatestSchemaVersion, version)
	}

	// Seed a media blob in the default space to use as an asset cover.
	sha := strings.Repeat("a", 64)
	blobID := id.NewULID()
	assetRef := "assets/aa/" + sha + ".png"
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO media_blobs (
			id, space_id, sha256, byte_size, mime_type, detected_ext, original_filename,
			storage_key, gc_state, grace_until
		) VALUES ($1, $2, $3, 128, 'image/png', 'png', 'cover.png', $4, 'active', NOW() + INTERVAL '24 hours')
	`, blobID, env.defSpace.ID, sha, "spaces/"+env.defSpace.ID+"/blobs/aa/"+sha); err != nil {
		t.Fatalf("seed media_blobs: %v", err)
	}

	ownerActor := env.actor()
	specType := "spec"
	nodeTitle := "Unified Architecture Spec"

	created, err := env.nodeSvc.CreateNode(ctx, env.defSpace.ID, workspace.CreateNodeRequest{
		DocType: specType,
		Title:   nodeTitle,
		Icon:    &space.Icon{Type: "emoji", Value: "📐", ColorToken: "blue"},
		Cover:   &workspace.DocumentCover{Type: "asset", AssetRef: assetRef, PositionY: 35},
		Meta:    map[string]any{"status": "review", "owner": "architect"},
		ContentMD: "# Overview\n\nInitial unified body.",
		Tags:      []string{"architecture", "v9"},
	}, ownerActor)
	if err != nil {
		t.Fatalf("CreateNode: %v", err)
	}
	if created.DocType != specType {
		t.Fatalf("expected doc_type=%q, got %q", specType, created.DocType)
	}
	if created.Cover == nil || created.Cover.Type != "asset" || created.Cover.AssetRef != assetRef || created.Cover.PositionY != 35 {
		t.Fatalf("unexpected cover: %+v", created.Cover)
	}
	if created.Meta["status"] != "review" || created.Meta["owner"] != "architect" {
		t.Fatalf("unexpected meta: %+v", created.Meta)
	}
	if created.CreatedAt.IsZero() {
		t.Fatalf("expected authoritative created_at to be populated")
	}
	if created.LastEditedBy == nil || created.LastEditedBy.AuthorType != "owner" {
		t.Fatalf("expected last_edited_by author_type=owner, got %+v", created.LastEditedBy)
	}

	// Verify node_asset_refs contains the cover reference.
	var coverRefCount int
	if err := env.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM node_asset_refs
		WHERE node_id = $1 AND revision_number IS NULL AND ref_source = 'cover' AND logical_path = $2
	`, created.ID, assetRef).Scan(&coverRefCount); err != nil {
		t.Fatalf("count cover ref: %v", err)
	}
	if coverRefCount != 1 {
		t.Fatalf("expected 1 cover ref after create, got %d", coverRefCount)
	}

	// Save body content; the cover ref MUST survive body saves!
	updated, err := env.nodeSvc.UpdateNodeContent(ctx, created.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: created.CurrentRevision,
		Title:            nodeTitle,
		ContentMD:        "# Overview\n\nUpdated body with a <details>\n<summary>More</summary>\n\nHidden detail\n\n</details>\n",
		ChangeSource:     "web_manual",
		Summary:          "Body update preserves cover ref",
	}, ownerActor)
	if err != nil {
		t.Fatalf("UpdateNodeContent: %v", err)
	}

	if err := env.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM node_asset_refs
		WHERE node_id = $1 AND revision_number IS NULL AND ref_source = 'cover' AND logical_path = $2
	`, created.ID, assetRef).Scan(&coverRefCount); err != nil {
		t.Fatalf("recount cover ref: %v", err)
	}
	if coverRefCount != 1 {
		t.Fatalf("cover ref was wiped by UpdateNodeContent! got %d", coverRefCount)
	}

	// Re-fetch via GetNode and verify authoritative timestamps & editor persist.
	detail, err := env.nodeSvc.GetNode(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetNode: %v", err)
	}
	if detail.CreatedAt.IsZero() || !detail.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("created_at drifted: before=%v after=%v", created.CreatedAt, detail.CreatedAt)
	}
	if detail.LastEditedBy == nil || detail.LastEditedBy.AuthorType != "owner" {
		t.Fatalf("expected authoritative last_edited_by on GetNode, got %+v", detail.LastEditedBy)
	}
	if detail.CurrentRevision != updated.CurrentRevision {
		t.Fatalf("expected revision %d, got %d", updated.CurrentRevision, detail.CurrentRevision)
	}

	// Clearing cover via UpdateNodeMetadata removes the cover ref cleanly.
	metaUpdated, err := env.nodeSvc.UpdateNodeMetadata(ctx, created.ID, workspace.UpdateNodeMetadataRequest{
		ExpectedRevision: detail.CurrentRevision,
		Cover:            nil,
		CoverSet:         true,
		Meta:             map[string]any{"status": "approved"},
		MetaSet:          true,
	}, ownerActor)
	if err != nil {
		t.Fatalf("UpdateNodeMetadata clear cover: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM node_asset_refs
		WHERE node_id = $1 AND revision_number IS NULL AND ref_source = 'cover'
	`, created.ID).Scan(&coverRefCount); err != nil {
		t.Fatalf("count cover ref after clear: %v", err)
	}
	if coverRefCount != 0 {
		t.Fatalf("expected 0 cover refs after clearing cover, got %d", coverRefCount)
	}

	// Verify agent last_edited_by exposes full avatar profile fields (kind/color/url).
	tokID := id.NewULID()
	tokHash := strings.Repeat("b", 64)
	avHash := strings.Repeat("c", 64)
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO mcp_tokens (
			id, name, token_prefix, token_hash, display_name,
			avatar_kind, avatar_color_token, avatar_blob_hash, avatar_mime
		) VALUES ($1, 'Agent Runner', 'bdw_test0001', $2, 'agy-pc', 'image', 'teal', $3, 'image/png')
	`, tokID, tokHash, avHash); err != nil {
		t.Fatalf("seed mcp_tokens: %v", err)
	}

	agentUpdated, err := env.nodeSvc.UpdateNodeContent(ctx, created.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: metaUpdated.CurrentRevision,
		Title:            nodeTitle,
		ContentMD:        "# Overview\n\nAgent edited body.",
		ChangeSource:     "mcp_patch",
		Summary:          "Agent edit",
	}, workspace.Actor{Type: "agent", ID: tokID})
	if err != nil {
		t.Fatalf("agent UpdateNodeContent: %v", err)
	}

	afterAgent, err := env.nodeSvc.GetNode(ctx, agentUpdated.ID)
	if err != nil {
		t.Fatalf("GetNode after agent edit: %v", err)
	}
	le := afterAgent.LastEditedBy
	if le == nil || le.AuthorType != "agent" {
		t.Fatalf("expected agent last_edited_by, got %+v", le)
	}
	if le.AvatarKind != "image" || le.AvatarColorToken != "teal" {
		t.Fatalf("expected avatar_kind=image and avatar_color_token=teal, got %+v", le)
	}
	wantURLPrefix := "/api/v1/mcp/tokens/" + tokID + "/avatar?v="
	if !strings.Contains(le.AvatarURL, wantURLPrefix) {
		t.Fatalf("expected avatar_url containing %q, got %q", wantURLPrefix, le.AvatarURL)
	}
}
