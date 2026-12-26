//go:build integration

package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/canvas"
	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
	"github.com/timeStarry/budde-workspace/migrations"
)

func TestBatch2DocTypesCustomFieldsAndSemanticCanvasMCP(t *testing.T) {
	env := newTestEnv(t)
	env.setupOwner()
	ctx := env.ctx

	var version int64
	if err := env.pool.QueryRow(ctx, `SELECT version_id FROM goose_db_version WHERE is_applied = TRUE ORDER BY id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if version < migrations.LatestSchemaVersion {
		t.Fatalf("expected schema version >= %d, got %d", migrations.LatestSchemaVersion, version)
	}

	lcSvc := lifecycle.NewService(env.txr, env.nodeSvc, env.broker)
	canvasSvc := editor.NewCanvasService(env.txr, env.broker)
	mcpSvc := mcp.NewService(env.txr, env.spaceSvc, env.nodeSvc, env.artSvc, lcSvc, env.broker, env.appSrv.URL)
	mcpSvc.SetCanvasService(canvasSvc)

	// 1. Unified Doc Types work even when Kanban lifecycle module is OFF.
	wfOff := false
	createdType, err := lcSvc.CreateDocType(ctx, env.defSpace.ID, lifecycle.CreateTypeRequest{
		Name:            "技术方案",
		Slug:            "tech-spec",
		ColorToken:      "accent-blue",
		Icon:            "file-text",
		WorkflowEnabled: &wfOff,
		CustomFields: []dl.CustomFieldDef{
			{Key: "owner", Label: "负责人", Type: "text", Placeholder: "未指定"},
			{Key: "priority", Label: "优先级", Type: "select", Options: []string{"P0", "P1", "P2"}},
			{Key: "due_date", Label: "截止日期", Type: "date"},
		},
	})
	if err != nil {
		t.Fatalf("CreateDocType: %v", err)
	}
	if createdType.WorkflowEnabled {
		t.Fatal("expected workflow_enabled=false")
	}
	if len(createdType.CustomFields) != 3 {
		t.Fatalf("expected 3 custom fields, got %d", len(createdType.CustomFields))
	}

	cfg, err := lcSvc.ListDocTypes(ctx, env.defSpace.ID)
	if err != nil || len(cfg.ItemTypes) != 1 {
		t.Fatalf("ListDocTypes: err=%v len=%d", err, len(cfg.ItemTypes))
	}

	// Bind a document to the custom doc type and save meta values.
	node, err := env.nodeSvc.CreateNode(ctx, env.defSpace.ID, workspace.CreateNodeRequest{
		Title:      "统一文档类型测试",
		ItemTypeID: &createdType.ID,
		Meta:       map[string]any{"owner": "timeStarry", "priority": "P0"},
		ContentMD:  "# 方案正文\n",
	}, env.actor())
	if err != nil {
		t.Fatalf("CreateNode with item_type_id: %v", err)
	}
	if node.ItemTypeID == nil || *node.ItemTypeID != createdType.ID {
		t.Fatalf("expected item_type_id=%s, got %v", createdType.ID, node.ItemTypeID)
	}

	// 2. Semantic Canvas via MCP tool (create -> human drag + freehand -> update preserving positions).
	tok, err := mcpSvc.CreateToken(ctx, mcp.CreateTokenRequest{
		Name: "Canvas Agent",
		SpaceScopes: []mcp.SpaceScopeGrant{
			{SpaceID: env.defSpace.ID, Capabilities: []string{"read", "write"}},
		},
	})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	principal, err := mcpSvc.AuthenticateBearer(ctx, tok.Plaintext, "127.0.0.1")
	if err != nil {
		t.Fatalf("AuthenticateBearer: %v", err)
	}

	args1, _ := json.Marshal(map[string]any{
		"space_id":  env.defSpace.ID,
		"title":     "系统架构图",
		"direction": "LR",
		"groups": []canvas.SemanticGroup{
			{ID: "edge", Label: "接入层", Tone: "blue", NodeIDs: []string{"gw"}},
			{ID: "core", Label: "核心层", Tone: "teal", NodeIDs: []string{"api"}},
		},
		"nodes": []canvas.SemanticNode{
			{ID: "gw", Label: "网关", Subtitle: "TLS", Tone: "blue"},
			{ID: "api", Label: "后端 API", Tone: "teal"},
		},
		"edges": []canvas.SemanticEdge{
			{From: "gw", To: "api", Label: "HTTP"},
		},
	})
	rawRes, err := mcpSvc.CallTool(ctx, principal, "sess-1", "upsert_canvas_diagram", args1, "127.0.0.1")
	if err != nil {
		t.Fatalf("upsert_canvas_diagram: %v", err)
	}
	resMap := rawRes.(map[string]any)
	canvasID := resMap["node_id"].(string)
	rev1 := resMap["canvas_revision"].(int)

	// Simulate human dragging 'api' to (888, 333) + adding manual sticky note.
	detail, err := canvasSvc.GetCanvas(ctx, canvasID)
	if err != nil {
		t.Fatalf("GetCanvas: %v", err)
	}
	var scene map[string]any
	_ = json.Unmarshal(detail.SceneJSON, &scene)
	els := scene["elements"].([]any)
	for _, it := range els {
		el := it.(map[string]any)
		if cd, ok := el["customData"].(map[string]any); ok && cd["semanticId"] == "node:api" {
			el["x"] = 888.0
			el["y"] = 333.0
		}
	}
	els = append(els, map[string]any{"id": "manual-sketch-1", "type": "rectangle", "x": 12, "y": 14, "width": 50, "height": 30})
	scene["elements"] = els
	mutRaw, _ := json.Marshal(scene)
	saved, err := canvasSvc.SaveCanvasScene(ctx, canvasID, editor.SaveCanvasRequest{
		ExpectedRevision: rev1,
		SceneJSON:        mutRaw,
	}, env.actor())
	if err != nil {
		t.Fatalf("SaveCanvasScene: %v", err)
	}
	if saved.Revision != rev1+1 {
		t.Fatalf("expected revision %d, got %d", rev1+1, saved.Revision)
	}

	// Second MCP upsert should preserve dragged coords and manual element.
	args2, _ := json.Marshal(map[string]any{
		"node_id":   canvasID,
		"direction": "LR",
		"nodes": []canvas.SemanticNode{
			{ID: "gw", Label: "边缘网关", Subtitle: "TLS 1.3", Tone: "blue"},
			{ID: "api", Label: "后端 API v2", Tone: "teal"},
		},
		"edges": []canvas.SemanticEdge{
			{From: "gw", To: "api", Label: "HTTPS"},
		},
	})
	if _, err := mcpSvc.CallTool(ctx, principal, "sess-1", "upsert_canvas_diagram", args2, "127.0.0.1"); err != nil {
		t.Fatalf("second upsert_canvas_diagram: %v", err)
	}

	after, err := canvasSvc.GetCanvas(ctx, canvasID)
	if err != nil {
		t.Fatalf("GetCanvas after: %v", err)
	}
	if !strings.Contains(string(after.SceneJSON), "manual-sketch-1") {
		t.Fatal("expected manual-sketch-1 element to survive incremental upsert")
	}
	if got := canvas.ExtractPreservedNodeRects(after.SceneJSON)["api"]; got.X != 888.0 || got.Y != 333.0 {
		t.Fatalf("expected preserved api position (888,333), got %+v", got)
	}
	if !strings.Contains(after.PreviewSVG, "边缘网关") {
		t.Fatalf("expected updated label in preview SVG, got %.200s", after.PreviewSVG)
	}

	// Verify read tool works.
	readArgs, _ := json.Marshal(map[string]any{"node_id": canvasID})
	readRes, err := mcpSvc.CallTool(ctx, principal, "sess-1", "get_canvas_diagram", readArgs, "127.0.0.1")
	if err != nil {
		t.Fatalf("get_canvas_diagram: %v", err)
	}
	if readRes.(map[string]any)["node_id"].(string) != canvasID {
		t.Fatalf("unexpected get_canvas_diagram result: %+v", readRes)
	}
}
