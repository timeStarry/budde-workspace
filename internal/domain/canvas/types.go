package canvas

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	MaxNodes  = 120
	MaxEdges  = 240
	MaxGroups = 24
)

var (
	idRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$`)

	validShapes = map[string]bool{
		"rectangle": true,
		"diamond":   true,
		"ellipse":   true,
		"database":  true,
	}
	validTones = map[string]bool{
		"blue":   true,
		"teal":   true,
		"green":  true,
		"amber":  true,
		"orange": true,
		"rose":   true,
		"purple": true,
		"slate":  true,
	}
)

// SemanticDiagram is the high-level graph spec Agents emit so the layout engine handles coordinates & CJK sizing.
type SemanticDiagram struct {
	Title     string          `json:"title,omitempty"`
	Direction string          `json:"direction,omitempty"` // "LR" (default) | "TB"
	Style     string          `json:"style,omitempty"`     // "clean" (default roughness=0) | "sketch" (roughness=1)
	Groups    []SemanticGroup `json:"groups,omitempty"`
	Nodes     []SemanticNode  `json:"nodes"`
	Edges     []SemanticEdge  `json:"edges,omitempty"`
}

// SemanticGroup clusters related nodes inside a labeled container frame.
type SemanticGroup struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Tone    string   `json:"tone,omitempty"`
	NodeIDs []string `json:"node_ids"`
}

// SemanticNode represents one diagram box/decision/ellipse/database.
type SemanticNode struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Subtitle string `json:"subtitle,omitempty"`
	Shape    string `json:"shape,omitempty"` // rectangle | diamond | ellipse | database
	Tone     string `json:"tone,omitempty"`  // blue | teal | green | amber | orange | rose | purple | slate
}

// SemanticEdge connects two semantic nodes with an optional label.
type SemanticEdge struct {
	From          string `json:"from"`
	To            string `json:"to"`
	Label         string `json:"label,omitempty"`
	Dashed        bool   `json:"dashed,omitempty"`
	Bidirectional bool   `json:"bidirectional,omitempty"`
}

// Rect stores computed bounding coordinates in world pixels.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// ValidateDiagram normalizes defaults and checks limits/references.
func ValidateDiagram(in SemanticDiagram) (SemanticDiagram, error) {
	out := SemanticDiagram{
		Title:     strings.TrimSpace(in.Title),
		Direction: strings.ToUpper(strings.TrimSpace(in.Direction)),
		Style:     strings.ToLower(strings.TrimSpace(in.Style)),
		Groups:    make([]SemanticGroup, 0, len(in.Groups)),
		Nodes:     make([]SemanticNode, 0, len(in.Nodes)),
		Edges:     make([]SemanticEdge, 0, len(in.Edges)),
	}
	if out.Direction == "" {
		out.Direction = "LR"
	}
	if out.Direction != "LR" && out.Direction != "TB" {
		return out, errs.New(errs.ErrValidationFailed, "direction must be LR or TB")
	}
	if out.Style == "" {
		out.Style = "clean"
	}
	if out.Style != "clean" && out.Style != "sketch" {
		return out, errs.New(errs.ErrValidationFailed, "style must be clean or sketch")
	}
	if len(in.Nodes) == 0 {
		return out, errs.New(errs.ErrValidationFailed, "diagram must contain at least 1 node")
	}
	if len(in.Nodes) > MaxNodes {
		return out, errs.New(errs.ErrValidationFailed, "diagram cannot exceed 120 nodes")
	}
	if len(in.Edges) > MaxEdges {
		return out, errs.New(errs.ErrValidationFailed, "diagram cannot exceed 240 edges")
	}
	if len(in.Groups) > MaxGroups {
		return out, errs.New(errs.ErrValidationFailed, "diagram cannot exceed 24 groups")
	}

	nodeIDs := make(map[string]bool, len(in.Nodes))
	for _, n := range in.Nodes {
		id := strings.TrimSpace(n.ID)
		if !idRE.MatchString(id) {
			return out, errs.New(errs.ErrValidationFailed, "invalid node id: "+id)
		}
		if nodeIDs[id] {
			return out, errs.New(errs.ErrValidationFailed, "duplicate node id: "+id)
		}
		nodeIDs[id] = true
		label := strings.TrimSpace(n.Label)
		if label == "" || utf8.RuneCountInString(label) > 80 {
			return out, errs.New(errs.ErrValidationFailed, "node label must be 1..80 characters: "+id)
		}
		sub := strings.TrimSpace(n.Subtitle)
		if utf8.RuneCountInString(sub) > 120 {
			return out, errs.New(errs.ErrValidationFailed, "node subtitle cannot exceed 120 characters: "+id)
		}
		shape := strings.ToLower(strings.TrimSpace(n.Shape))
		if shape == "" {
			shape = "rectangle"
		}
		if !validShapes[shape] {
			return out, errs.New(errs.ErrValidationFailed, "invalid node shape: "+shape)
		}
		tone := strings.ToLower(strings.TrimSpace(n.Tone))
		if tone == "" {
			tone = "blue"
		}
		if !validTones[tone] {
			return out, errs.New(errs.ErrValidationFailed, "invalid node tone: "+tone)
		}
		out.Nodes = append(out.Nodes, SemanticNode{
			ID:       id,
			Label:    label,
			Subtitle: sub,
			Shape:    shape,
			Tone:     tone,
		})
	}

	groupIDs := make(map[string]bool, len(in.Groups))
	for _, g := range in.Groups {
		gid := strings.TrimSpace(g.ID)
		if !idRE.MatchString(gid) {
			return out, errs.New(errs.ErrValidationFailed, "invalid group id: "+gid)
		}
		if groupIDs[gid] {
			return out, errs.New(errs.ErrValidationFailed, "duplicate group id: "+gid)
		}
		groupIDs[gid] = true
		label := strings.TrimSpace(g.Label)
		if label == "" || utf8.RuneCountInString(label) > 64 {
			return out, errs.New(errs.ErrValidationFailed, "group label must be 1..64 characters: "+gid)
		}
		tone := strings.ToLower(strings.TrimSpace(g.Tone))
		if tone == "" {
			tone = "slate"
		}
		if !validTones[tone] {
			return out, errs.New(errs.ErrValidationFailed, "invalid group tone: "+tone)
		}
		members := make([]string, 0, len(g.NodeIDs))
		seenM := make(map[string]bool, len(g.NodeIDs))
		for _, mid := range g.NodeIDs {
			m := strings.TrimSpace(mid)
			if !nodeIDs[m] {
				return out, errs.New(errs.ErrValidationFailed, "group references unknown node: "+m)
			}
			if !seenM[m] {
				seenM[m] = true
				members = append(members, m)
			}
		}
		out.Groups = append(out.Groups, SemanticGroup{
			ID:      gid,
			Label:   label,
			Tone:    tone,
			NodeIDs: members,
		})
	}

	for _, e := range in.Edges {
		from := strings.TrimSpace(e.From)
		to := strings.TrimSpace(e.To)
		if !nodeIDs[from] {
			return out, errs.New(errs.ErrValidationFailed, "edge references unknown source node: "+from)
		}
		if !nodeIDs[to] {
			return out, errs.New(errs.ErrValidationFailed, "edge references unknown target node: "+to)
		}
		label := strings.TrimSpace(e.Label)
		if utf8.RuneCountInString(label) > 48 {
			return out, errs.New(errs.ErrValidationFailed, "edge label cannot exceed 48 characters")
		}
		out.Edges = append(out.Edges, SemanticEdge{
			From:          from,
			To:            to,
			Label:         label,
			Dashed:        e.Dashed,
			Bidirectional: e.Bidirectional,
		})
	}

	return out, nil
}
