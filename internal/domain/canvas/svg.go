package canvas

import (
	"fmt"
	"html"
	"math"
	"strings"
)

// RenderPreviewSVG generates a self-contained, XML-escaped static SVG preview for inline embeds & exports.
func RenderPreviewSVG(d SemanticDiagram, layout ComputedLayout) string {
	const pad = 36.0
	w := math.Max(320, math.Ceil(layout.Bounds.W+pad*2))
	h := math.Max(180, math.Ceil(layout.Bounds.H+pad*2))
	ox := -layout.Bounds.X + pad
	oy := -layout.Bounds.Y + pad

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f">`, w, h, w, h)
	b.WriteString(`<defs><marker id="budde-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 1 L 10 5 L 0 9 z" fill="#475569"/></marker></defs>`)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%.0f" height="%.0f" rx="8" fill="#ffffff"/>`, w, h)

	// Groups
	for _, g := range d.Groups {
		r, ok := layout.Groups[g.ID]
		if !ok {
			continue
		}
		p := paletteFor(g.Tone)
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="10" fill="%s" stroke="%s" stroke-width="1.5" stroke-dasharray="6 4"/>`,
			r.X+ox, r.Y+oy, r.W, r.H, p.GroupFill, p.GroupLine)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s" font-family="system-ui,-apple-system,sans-serif" font-size="12.5" font-weight="600">%s</text>`,
			r.X+ox+14, r.Y+oy+22, p.Text, html.EscapeString(g.Label))
	}

	// Edges
	for _, e := range d.Edges {
		fromR := layout.Nodes[e.From]
		toR := layout.Nodes[e.To]
		sx, sy, tx, ty := anchorPoints(fromR, toR, d.Direction)
		sx += ox
		sy += oy
		tx += ox
		ty += oy
		dash := ""
		if e.Dashed {
			dash = ` stroke-dasharray="5 4"`
		}
		markerStart := ""
		if e.Bidirectional {
			markerStart = ` marker-start="url(#budde-arrow)"`
		}
		var pathD string
		if d.Direction == "TB" {
			my := (sy + ty) / 2
			pathD = fmt.Sprintf("M %.1f %.1f C %.1f %.1f, %.1f %.1f, %.1f %.1f", sx, sy, sx, my, tx, my, tx, ty)
		} else {
			mx := (sx + tx) / 2
			pathD = fmt.Sprintf("M %.1f %.1f C %.1f %.1f, %.1f %.1f, %.1f %.1f", sx, sy, mx, sy, mx, ty, tx, ty)
		}
		fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#475569" stroke-width="1.75"%s%s marker-end="url(#budde-arrow)"/>`, pathD, dash, markerStart)
		if e.Label != "" {
			mx := (sx + tx) / 2
			my := (sy + ty) / 2
			lw := math.Max(32, measureVisualWidth(e.Label)*7.2+12)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="18" rx="4" fill="#ffffff" stroke="#e2e8f0" stroke-width="1"/>`, mx-lw/2, my-9, lw)
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="#334155" font-family="system-ui,-apple-system,sans-serif" font-size="11">%s</text>`, mx, my+4, html.EscapeString(e.Label))
		}
	}

	// Nodes
	for _, n := range d.Nodes {
		r := layout.Nodes[n.ID]
		x, y := r.X+ox, r.Y+oy
		p := paletteFor(n.Tone)
		switch n.Shape {
		case "diamond":
			cx, cy := x+r.W/2, y+r.H/2
			fmt.Fprintf(&b, `<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="%s" stroke="%s" stroke-width="2"/>`,
				cx, y, x+r.W, cy, cx, y+r.H, x, cy, p.Fill, p.Stroke)
		case "ellipse":
			fmt.Fprintf(&b, `<ellipse cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f" fill="%s" stroke="%s" stroke-width="2"/>`,
				x+r.W/2, y+r.H/2, r.W/2, r.H/2, p.Fill, p.Stroke)
		default:
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="8" fill="%s" stroke="%s" stroke-width="2"/>`,
				x, y, r.W, r.H, p.Fill, p.Stroke)
		}
		_, _, labelText := measureNodeBox(n)
		lines := strings.Split(labelText, "\n")
		startY := y + r.H/2 - float64(len(lines)-1)*8.5 + 4.5
		for i, line := range lines {
			fw := "600"
			fs := "13"
			if i > 0 && n.Subtitle != "" && strings.Contains(n.Subtitle, line) {
				fw = "400"
				fs = "11.5"
			}
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="%s" font-family="system-ui,-apple-system,sans-serif" font-size="%s" font-weight="%s">%s</text>`,
				x+r.W/2, startY+float64(i)*17, p.Text, fs, fw, html.EscapeString(line))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// RenderMarkdownSummary produces clean readable Markdown stored in nodes.content_md for FTS & clean export.
func RenderMarkdownSummary(title string, d SemanticDiagram) string {
	var b strings.Builder
	heading := strings.TrimSpace(title)
	if heading == "" {
		heading = strings.TrimSpace(d.Title)
	}
	if heading == "" {
		heading = "画板架构图"
	}
	fmt.Fprintf(&b, "# %s\n\n", heading)
	if len(d.Groups) > 0 {
		b.WriteString("## 分组\n\n")
		for _, g := range d.Groups {
			fmt.Fprintf(&b, "- **%s** (%s)\n", g.Label, strings.Join(g.NodeIDs, ", "))
		}
		b.WriteString("\n")
	}
	b.WriteString("## 节点\n\n")
	for _, n := range d.Nodes {
		if n.Subtitle != "" {
			fmt.Fprintf(&b, "- **%s** — %s\n", n.Label, n.Subtitle)
		} else {
			fmt.Fprintf(&b, "- **%s**\n", n.Label)
		}
	}
	if len(d.Edges) > 0 {
		b.WriteString("\n## 连接关系\n\n")
		for _, e := range d.Edges {
			arrow := "→"
			if e.Bidirectional {
				arrow = "↔"
			}
			if e.Label != "" {
				fmt.Fprintf(&b, "- %s %s %s（%s）\n", e.From, arrow, e.To, e.Label)
			} else {
				fmt.Fprintf(&b, "- %s %s %s\n", e.From, arrow, e.To)
			}
		}
	}
	return b.String()
}
