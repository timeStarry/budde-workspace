package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/canvas"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func (s *Service) toolGetCanvasDiagram(ctx context.Context, p TokenPrincipal, rawArgs json.RawMessage) (any, error) {
	if s.canvas == nil {
		return nil, errs.New(errs.ErrNotFound, "canvas service not enabled")
	}
	var args struct {
		NodeID string `json:"node_id"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, errs.New(errs.ErrValidationFailed, "invalid arguments")
	}
	nodeID := strings.TrimSpace(args.NodeID)
	if nodeID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	detail, err := s.canvas.GetCanvas(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if !p.HasCap(detail.SpaceID, "read") {
		return nil, errs.New(errs.ErrTokenScopeDenied, "token lacks read capability for this space")
	}

	var sem any
	if len(detail.SemanticJSON) > 0 {
		_ = json.Unmarshal(detail.SemanticJSON, &sem)
	}
	var scene struct {
		Elements []struct {
			ID         string  `json:"id"`
			Type       string  `json:"type"`
			X          float64 `json:"x"`
			Y          float64 `json:"y"`
			Width      float64 `json:"width"`
			Height     float64 `json:"height"`
			IsDeleted  bool    `json:"isDeleted"`
			CustomData struct {
				SemanticID string `json:"semanticId"`
			} `json:"customData"`
		} `json:"elements"`
	}
	_ = json.Unmarshal(detail.SceneJSON, &scene)
	elemCount := 0
	positions := make(map[string]map[string]float64)
	for _, el := range scene.Elements {
		if el.IsDeleted {
			continue
		}
		elemCount++
		if strings.HasPrefix(el.CustomData.SemanticID, "node:") {
			nid := strings.TrimPrefix(el.CustomData.SemanticID, "node:")
			positions[nid] = map[string]float64{"x": el.X, "y": el.Y, "w": el.Width, "h": el.Height}
		}
	}

	return map[string]any{
		"node_id":         detail.NodeID,
		"space_id":        detail.SpaceID,
		"title":           detail.Title,
		"canvas_revision": detail.Revision,
		"element_count":   elemCount,
		"semantic":        sem,
		"node_positions":  positions,
		"embed_markdown":  "![[" + detail.NodeID + "|display=canvas,height=440]]",
	}, nil
}

func (s *Service) toolUpsertCanvasDiagram(ctx context.Context, p TokenPrincipal, rawArgs json.RawMessage) (any, *string, *string, *int, error) {
	if s.canvas == nil {
		return nil, nil, nil, nil, errs.New(errs.ErrNotFound, "canvas service not enabled")
	}
	var args struct {
		SpaceID           string                 `json:"space_id"`
		NodeID            string                 `json:"node_id"`
		ParentID          *string                `json:"parent_id"`
		Title             string                 `json:"title"`
		Direction         string                 `json:"direction"`
		Style             string                 `json:"style"`
		PreservePositions *bool                  `json:"preserve_positions"`
		ReplaceAll        bool                   `json:"replace_all"`
		Groups            []canvas.SemanticGroup `json:"groups"`
		Nodes             []canvas.SemanticNode  `json:"nodes"`
		Edges             []canvas.SemanticEdge  `json:"edges"`
		Summary           string                 `json:"summary"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, nil, nil, nil, errs.New(errs.ErrValidationFailed, "invalid arguments")
	}

	spaceID := strings.TrimSpace(args.SpaceID)
	nodeID := strings.TrimSpace(args.NodeID)
	if nodeID != "" && spaceID == "" {
		existing, err := s.canvas.GetCanvas(ctx, nodeID)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		spaceID = existing.SpaceID
	}
	if spaceID == "" {
		return nil, nil, nil, nil, errs.New(errs.ErrValidationFailed, "space_id is required when creating a new canvas")
	}
	if !p.HasCap(spaceID, "write") {
		return nil, nil, nil, nil, errs.New(errs.ErrTokenScopeDenied, "token lacks write capability for this space")
	}

	res, err := s.canvas.UpsertSemanticDiagram(ctx, spaceID, editor.UpsertSemanticDiagramRequest{
		NodeID:   nodeID,
		ParentID: args.ParentID,
		Title:    args.Title,
		Diagram: canvas.SemanticDiagram{
			Title:     args.Title,
			Direction: args.Direction,
			Style:     args.Style,
			Groups:    args.Groups,
			Nodes:     args.Nodes,
			Edges:     args.Edges,
		},
		PreservePositions: args.PreservePositions,
		ReplaceAll:        args.ReplaceAll,
	}, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, nil, nil, nil, err
	}

	rev := res.CanvasRevision
	outNodeID := res.NodeID
	outSpaceID := res.SpaceID

	sum := strings.TrimSpace(args.Summary)
	if sum == "" {
		sum = "Updated semantic canvas diagram: " + res.Title
	}
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		_, e := s.insertActivityTx(ctx, tx, p, outSpaceID, outNodeID, "upsert_canvas_diagram", "applied", nil, nil, nil, &rev, sum, []string{}, map[string]any{"elements": res.ElementCount})
		return e
	})

	return map[string]any{
		"node_id":         res.NodeID,
		"space_id":        res.SpaceID,
		"title":           res.Title,
		"canvas_revision": res.CanvasRevision,
		"element_count":   res.ElementCount,
		"embed_markdown":  res.EmbedMarkdown,
		"deep_link":       s.deepLink(res.SpaceSlug, res.NodeID, "", ""),
	}, &outSpaceID, &outNodeID, &rev, nil
}
