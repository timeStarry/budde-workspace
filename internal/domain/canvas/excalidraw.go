package canvas

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

type tonePalette struct {
	Fill      string
	Stroke    string
	Text      string
	GroupFill string
	GroupLine string
}

var palettes = map[string]tonePalette{
	"blue":   {Fill: "#dbeafe", Stroke: "#2563eb", Text: "#1e3a8a", GroupFill: "#eff6ff", GroupLine: "#93c5fd"},
	"teal":   {Fill: "#ccfbf1", Stroke: "#0d9488", Text: "#115e59", GroupFill: "#f0fdfa", GroupLine: "#5eead4"},
	"green":  {Fill: "#dcfce7", Stroke: "#16a34a", Text: "#14532d", GroupFill: "#f0fdf4", GroupLine: "#86efac"},
	"amber":  {Fill: "#fef3c7", Stroke: "#d97706", Text: "#78350f", GroupFill: "#fffbeb", GroupLine: "#fcd34d"},
	"orange": {Fill: "#ffedd5", Stroke: "#ea580c", Text: "#7c2d12", GroupFill: "#fff7ed", GroupLine: "#fdba74"},
	"rose":   {Fill: "#ffe4e6", Stroke: "#e11d48", Text: "#881337", GroupFill: "#fff1f2", GroupLine: "#fda4af"},
	"purple": {Fill: "#f3e8ff", Stroke: "#7c3aed", Text: "#4c1d95", GroupFill: "#faf5ff", GroupLine: "#c4b5fd"},
	"slate":  {Fill: "#f1f5f9", Stroke: "#475569", Text: "#0f172a", GroupFill: "#f8fafc", GroupLine: "#cbd5e1"},
}

func paletteFor(tone string) tonePalette {
	if p, ok := palettes[tone]; ok {
		return p
	}
	return palettes["blue"]
}

func deterministicSeed(key string) int64 {
	sum := sha256.Sum256([]byte(key))
	return int64(binary.BigEndian.Uint32(sum[:4]) & 0x7fffffff)
}

func stableElementID(semanticID string) string {
	sum := sha256.Sum256([]byte("budde-canvas:" + semanticID))
	return fmt.Sprintf("b_%x", sum[:8])
}

// ExtractPreservedNodeRects pulls bounding boxes of previously generated node elements from an Excalidraw scene.
func ExtractPreservedNodeRects(sceneRaw []byte) map[string]Rect {
	out := make(map[string]Rect)
	if len(sceneRaw) == 0 {
		return out
	}
	var scene struct {
		Elements []struct {
			IsDeleted  bool    `json:"isDeleted"`
			X          float64 `json:"x"`
			Y          float64 `json:"y"`
			Width      float64 `json:"width"`
			Height     float64 `json:"height"`
			CustomData struct {
				SemanticID string `json:"semanticId"`
			} `json:"customData"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(sceneRaw, &scene); err != nil {
		return out
	}
	for _, el := range scene.Elements {
		if el.IsDeleted {
			continue
		}
		if strings.HasPrefix(el.CustomData.SemanticID, "node:") && el.Width > 20 && el.Height > 20 {
			nid := strings.TrimPrefix(el.CustomData.SemanticID, "node:")
			out[nid] = Rect{X: el.X, Y: el.Y, W: el.Width, H: el.Height}
		}
	}
	return out
}

// BuildExcalidrawScene builds a valid Excalidraw v2 JSON payload with bound text & arrows.
// When replaceAll is false, human-drawn elements lacking customData.semanticId are preserved intact.
func BuildExcalidrawScene(d SemanticDiagram, layout ComputedLayout, existingRaw []byte, replaceAll bool) ([]byte, int, error) {
	roughness := 0
	fontFamily := 2 // Helvetica / sans-serif clean default
	if d.Style == "sketch" {
		roughness = 1
		fontFamily = 1 // Virgil hand-drawn
	}

	elements := make([]map[string]any, 0, len(d.Groups)*2+len(d.Nodes)*2+len(d.Edges)*2)
	boundByNode := make(map[string][]map[string]any, len(d.Nodes))

	// Pre-register bound text & arrow IDs on each node.
	for _, n := range d.Nodes {
		boundByNode[n.ID] = append(boundByNode[n.ID], map[string]any{
			"id":   stableElementID("node-text:" + n.ID),
			"type": "text",
		})
	}
	for idx, e := range d.Edges {
		aid := stableElementID(fmt.Sprintf("edge:%d:%s->%s", idx, e.From, e.To))
		boundByNode[e.From] = append(boundByNode[e.From], map[string]any{"id": aid, "type": "arrow"})
		boundByNode[e.To] = append(boundByNode[e.To], map[string]any{"id": aid, "type": "arrow"})
	}

	// 1. Groups rendered behind nodes & edges.
	for _, g := range d.Groups {
		r, ok := layout.Groups[g.ID]
		if !ok {
			continue
		}
		p := paletteFor(g.Tone)
		gid := stableElementID("group:" + g.ID)
		elements = append(elements, map[string]any{
			"id":              gid,
			"type":            "rectangle",
			"x":               r.X,
			"y":               r.Y,
			"width":           r.W,
			"height":          r.H,
			"angle":           0,
			"strokeColor":     p.GroupLine,
			"backgroundColor": p.GroupFill,
			"fillStyle":       "solid",
			"strokeWidth":     1.5,
			"strokeStyle":     "dashed",
			"roughness":       roughness,
			"opacity":         92,
			"groupIds":        []string{},
			"frameId":         nil,
			"roundness":       map[string]any{"type": 3},
			"seed":            deterministicSeed(gid),
			"version":         1,
			"versionNonce":    deterministicSeed(gid + ":v"),
			"isDeleted":       false,
			"boundElements":   []any{},
			"updated":         1,
			"link":            nil,
			"locked":          false,
			"customData":      map[string]any{"semanticId": "group:" + g.ID},
		})
		tid := stableElementID("group-label:" + g.ID)
		elements = append(elements, map[string]any{
			"id":              tid,
			"type":            "text",
			"x":               r.X + 14,
			"y":               r.Y + 10,
			"width":           math.Max(60, measureVisualWidth(g.Label)*8.4),
			"height":          20,
			"angle":           0,
			"strokeColor":     p.Text,
			"backgroundColor": "transparent",
			"fillStyle":       "solid",
			"strokeWidth":     1,
			"strokeStyle":     "solid",
			"roughness":       0,
			"opacity":         100,
			"groupIds":        []string{},
			"frameId":         nil,
			"roundness":       nil,
			"seed":            deterministicSeed(tid),
			"version":         1,
			"versionNonce":    deterministicSeed(tid + ":v"),
			"isDeleted":       false,
			"boundElements":   nil,
			"updated":         1,
			"link":            nil,
			"locked":          false,
			"text":            g.Label,
			"originalText":    g.Label,
			"fontSize":        13,
			"fontFamily":      fontFamily,
			"textAlign":       "left",
			"verticalAlign":   "top",
			"containerId":     nil,
			"lineHeight":      1.25,
			"customData":      map[string]any{"semanticId": "group-label:" + g.ID},
		})
	}

	// 2. Semantic Nodes + centered bound text.
	for _, n := range d.Nodes {
		r := layout.Nodes[n.ID]
		_, _, labelText := measureNodeBox(n)
		p := paletteFor(n.Tone)
		elType := "rectangle"
		var roundness any = map[string]any{"type": 3}
		switch n.Shape {
		case "diamond":
			elType = "diamond"
			roundness = map[string]any{"type": 2}
		case "ellipse":
			elType = "ellipse"
			roundness = map[string]any{"type": 2}
		case "database":
			elType = "rectangle"
			roundness = map[string]any{"type": 3}
		}

		nid := stableElementID("node:" + n.ID)
		tid := stableElementID("node-text:" + n.ID)
		elements = append(elements, map[string]any{
			"id":              nid,
			"type":            elType,
			"x":               r.X,
			"y":               r.Y,
			"width":           r.W,
			"height":          r.H,
			"angle":           0,
			"strokeColor":     p.Stroke,
			"backgroundColor": p.Fill,
			"fillStyle":       "solid",
			"strokeWidth":     2,
			"strokeStyle":     "solid",
			"roughness":       roughness,
			"opacity":         100,
			"groupIds":        []string{},
			"frameId":         nil,
			"roundness":       roundness,
			"seed":            deterministicSeed(nid),
			"version":         1,
			"versionNonce":    deterministicSeed(nid + ":v"),
			"isDeleted":       false,
			"boundElements":   boundByNode[n.ID],
			"updated":         1,
			"link":            nil,
			"locked":          false,
			"customData":      map[string]any{"semanticId": "node:" + n.ID},
		})
		lineCount := strings.Count(labelText, "\n") + 1
		th := float64(lineCount) * 18.5
		elements = append(elements, map[string]any{
			"id":              tid,
			"type":            "text",
			"x":               r.X + 10,
			"y":               r.Y + (r.H-th)/2,
			"width":           math.Max(40, r.W-20),
			"height":          th,
			"angle":           0,
			"strokeColor":     p.Text,
			"backgroundColor": "transparent",
			"fillStyle":       "solid",
			"strokeWidth":     1,
			"strokeStyle":     "solid",
			"roughness":       0,
			"opacity":         100,
			"groupIds":        []string{},
			"frameId":         nil,
			"roundness":       nil,
			"seed":            deterministicSeed(tid),
			"version":         1,
			"versionNonce":    deterministicSeed(tid + ":v"),
			"isDeleted":       false,
			"boundElements":   nil,
			"updated":         1,
			"link":            nil,
			"locked":          false,
			"text":            labelText,
			"originalText":    labelText,
			"fontSize":        14,
			"fontFamily":      fontFamily,
			"textAlign":       "center",
			"verticalAlign":   "middle",
			"containerId":     nid,
			"lineHeight":      1.3,
			"customData":      map[string]any{"semanticId": "node-text:" + n.ID},
		})
	}

	// 3. Bound Arrows connecting source -> target centers with optional label.
	for idx, e := range d.Edges {
		fromR := layout.Nodes[e.From]
		toR := layout.Nodes[e.To]
		sx, sy, tx, ty := anchorPoints(fromR, toR, d.Direction)
		aid := stableElementID(fmt.Sprintf("edge:%d:%s->%s", idx, e.From, e.To))
		strokeStyle := "solid"
		if e.Dashed {
			strokeStyle = "dashed"
		}
		var startArrow any
		if e.Bidirectional {
			startArrow = "arrow"
		}
		var arrowBound []any
		labelID := stableElementID(fmt.Sprintf("edge-label:%d:%s->%s", idx, e.From, e.To))
		if e.Label != "" {
			arrowBound = []any{map[string]any{"id": labelID, "type": "text"}}
		}
		elements = append(elements, map[string]any{
			"id":                 aid,
			"type":               "arrow",
			"x":                  sx,
			"y":                  sy,
			"width":              math.Abs(tx - sx),
			"height":             math.Abs(ty - sy),
			"angle":              0,
			"strokeColor":        "#475569",
			"backgroundColor":    "transparent",
			"fillStyle":          "solid",
			"strokeWidth":        1.75,
			"strokeStyle":        strokeStyle,
			"roughness":          roughness,
			"opacity":            100,
			"groupIds":           []string{},
			"frameId":            nil,
			"roundness":          map[string]any{"type": 2},
			"seed":               deterministicSeed(aid),
			"version":            1,
			"versionNonce":       deterministicSeed(aid + ":v"),
			"isDeleted":          false,
			"boundElements":      arrowBound,
			"updated":            1,
			"link":               nil,
			"locked":             false,
			"points":             [][]float64{{0, 0}, {tx - sx, ty - sy}},
			"lastCommittedPoint": nil,
			"startBinding":       map[string]any{"elementId": stableElementID("node:" + e.From), "focus": 0, "gap": 4},
			"endBinding":         map[string]any{"elementId": stableElementID("node:" + e.To), "focus": 0, "gap": 4},
			"startArrowhead":     startArrow,
			"endArrowhead":       "arrow",
			"customData":         map[string]any{"semanticId": fmt.Sprintf("edge:%d", idx)},
		})
		if e.Label != "" {
			mx := (sx + tx) / 2
			my := (sy + ty) / 2
			lw := math.Max(32, measureVisualWidth(e.Label)*7.4+10)
			elements = append(elements, map[string]any{
				"id":              labelID,
				"type":            "text",
				"x":               mx - lw/2,
				"y":               my - 10,
				"width":           lw,
				"height":          18,
				"angle":           0,
				"strokeColor":     "#334155",
				"backgroundColor": "#ffffff",
				"fillStyle":       "solid",
				"strokeWidth":     1,
				"strokeStyle":     "solid",
				"roughness":       0,
				"opacity":         100,
				"groupIds":        []string{},
				"frameId":         nil,
				"roundness":       nil,
				"seed":            deterministicSeed(labelID),
				"version":         1,
				"versionNonce":    deterministicSeed(labelID + ":v"),
				"isDeleted":       false,
				"boundElements":   nil,
				"updated":         1,
				"link":            nil,
				"locked":          false,
				"text":            e.Label,
				"originalText":    e.Label,
				"fontSize":        12,
				"fontFamily":      fontFamily,
				"textAlign":       "center",
				"verticalAlign":   "middle",
				"containerId":     aid,
				"lineHeight":      1.25,
				"customData":      map[string]any{"semanticId": fmt.Sprintf("edge-label:%d", idx)},
			})
		}
	}

	// Preserve human-drawn freehand elements lacking customData.semanticId when replaceAll == false.
	if !replaceAll && len(existingRaw) > 0 {
		var prev struct {
			Elements []map[string]any `json:"elements"`
		}
		if err := json.Unmarshal(existingRaw, &prev); err == nil {
			for _, el := range prev.Elements {
				if del, _ := el["isDeleted"].(bool); del {
					continue
				}
				cd, _ := el["customData"].(map[string]any)
				semID, _ := cd["semanticId"].(string)
				if semID == "" {
					elements = append(elements, el)
				}
			}
		}
	}

	scene := map[string]any{
		"type":     "excalidraw",
		"version":  2,
		"source":   "budde-workspace",
		"elements": elements,
		"appState": map[string]any{
			"gridSize":            20,
			"viewBackgroundColor": "#ffffff",
		},
		"files": map[string]any{},
	}
	raw, err := json.Marshal(scene)
	return raw, len(elements), err
}

func anchorPoints(from, to Rect, direction string) (sx, sy, tx, ty float64) {
	fcx, fcy := from.X+from.W/2, from.Y+from.H/2
	tcx, tcy := to.X+to.W/2, to.Y+to.H/2
	if direction == "TB" {
		if tcy >= fcy {
			return fcx, from.Y + from.H, tcx, to.Y
		}
		return fcx, from.Y, tcx, to.Y + to.H
	}
	if tcx >= fcx {
		return from.X + from.W, fcy, to.X, tcy
	}
	return from.X, fcy, to.X + to.W, tcy
}
