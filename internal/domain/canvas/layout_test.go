package canvas

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSemanticCanvasLayoutAndPreservation(t *testing.T) {
	raw := SemanticDiagram{
		Title:     "Budde 架构",
		Direction: "LR",
		Groups: []SemanticGroup{
			{ID: "edge", Label: "边缘网关", Tone: "blue", NodeIDs: []string{"gw"}},
			{ID: "core", Label: "核心服务", Tone: "teal", NodeIDs: []string{"api", "mcp"}},
		},
		Nodes: []SemanticNode{
			{ID: "gw", Label: "Nginx 网关", Subtitle: "TLS 终止", Shape: "rectangle", Tone: "blue"},
			{ID: "api", Label: "Workspace API", Shape: "rectangle", Tone: "teal"},
			{ID: "mcp", Label: "MCP 服务", Shape: "diamond", Tone: "purple"},
		},
		Edges: []SemanticEdge{
			{From: "gw", To: "api", Label: "HTTPS"},
			{From: "gw", To: "mcp", Label: "JSON-RPC", Dashed: true},
		},
	}

	d, err := ValidateDiagram(raw)
	if err != nil {
		t.Fatalf("ValidateDiagram: %v", err)
	}

	layout := ComputeLayout(d, nil)
	if layout.Nodes["api"].X <= layout.Nodes["gw"].X {
		t.Fatalf("expected api to be placed right of gw in LR layout: gw=%+v api=%+v", layout.Nodes["gw"], layout.Nodes["api"])
	}
	if layout.Groups["core"].W <= layout.Nodes["api"].W {
		t.Fatalf("expected group box to enclose member nodes: %+v", layout.Groups["core"])
	}

	sceneRaw, count, err := BuildExcalidrawScene(d, layout, nil, true)
	if err != nil {
		t.Fatalf("BuildExcalidrawScene: %v", err)
	}
	if count < 10 {
		t.Fatalf("expected >= 10 elements, got %d", count)
	}

	// Simulate human drag on "api" node + adding a manual freehand element.
	var scene map[string]any
	if err := json.Unmarshal(sceneRaw, &scene); err != nil {
		t.Fatalf("unmarshal scene: %v", err)
	}
	els := scene["elements"].([]any)
	for _, item := range els {
		el := item.(map[string]any)
		if cd, ok := el["customData"].(map[string]any); ok && cd["semanticId"] == "node:api" {
			el["x"] = 999.0
			el["y"] = 444.0
		}
	}
	els = append(els, map[string]any{"id": "human-note-1", "type": "rectangle", "x": 10, "y": 10, "width": 80, "height": 40})
	scene["elements"] = els
	mutated, _ := json.Marshal(scene)

	preserved := ExtractPreservedNodeRects(mutated)
	if preserved["api"].X != 999.0 || preserved["api"].Y != 444.0 {
		t.Fatalf("expected preserved coords (999,444), got %+v", preserved["api"])
	}

	layout2 := ComputeLayout(d, preserved)
	sceneRaw2, _, err := BuildExcalidrawScene(d, layout2, mutated, false)
	if err != nil {
		t.Fatalf("BuildExcalidrawScene preserve: %v", err)
	}
	if !strings.Contains(string(sceneRaw2), "human-note-1") {
		t.Fatal("expected human-drawn element to survive replaceAll=false")
	}

	svg := RenderPreviewSVG(d, layout2)
	if !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, "Nginx 网关") || !strings.Contains(svg, "HTTPS") {
		t.Fatalf("unexpected svg output: %.200s", svg)
	}

	md := RenderMarkdownSummary("Budde 架构", d)
	if !strings.Contains(md, "# Budde 架构") || !strings.Contains(md, "Nginx 网关") {
		t.Fatalf("unexpected markdown summary: %s", md)
	}
}
