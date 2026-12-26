package canvas

import (
	"math"
	"sort"
	"strings"
)

// ComputedLayout stores exact world coordinates for all nodes and group frames.
type ComputedLayout struct {
	Nodes  map[string]Rect
	Groups map[string]Rect
	Bounds Rect
}

// measureVisualWidth estimates rendered text width (CJK glyphs ~1.85x ASCII).
func measureVisualWidth(s string) float64 {
	var units float64
	for _, r := range s {
		if r > 255 {
			units += 1.85
		} else {
			units += 0.96
		}
	}
	return units
}

func wrapTextLines(s string, maxUnits float64) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		cur := ""
		curW := 0.0
		for _, r := range para {
			rw := 0.96
			if r > 255 {
				rw = 1.85
			}
			if curW+rw > maxUnits && cur != "" {
				lines = append(lines, strings.TrimSpace(cur))
				cur = string(r)
				curW = rw
			} else {
				cur += string(r)
				curW += rw
			}
		}
		if cur != "" {
			lines = append(lines, strings.TrimSpace(cur))
		}
	}
	return lines
}

func measureNodeBox(n SemanticNode) (w, h float64, labelText string) {
	const maxUnits = 24.0
	titleLines := wrapTextLines(n.Label, maxUnits)
	subLines := wrapTextLines(n.Subtitle, maxUnits+4)

	maxW := 0.0
	for _, l := range titleLines {
		if mw := measureVisualWidth(l) * 8.6; mw > maxW {
			maxW = mw
		}
	}
	for _, l := range subLines {
		if mw := measureVisualWidth(l) * 7.4; mw > maxW {
			maxW = mw
		}
	}

	w = math.Max(156, math.Min(280, math.Ceil(maxW+42)))
	h = float64(len(titleLines))*21 + float64(len(subLines))*17 + 28
	if h < 58 {
		h = 58
	}
	if n.Shape == "diamond" {
		w = math.Max(w*1.12, 168)
		h = math.Max(h*1.32, 86)
	}
	if n.Shape == "ellipse" {
		w = math.Max(w, 152)
		h = math.Max(h, 64)
	}

	labelText = strings.Join(titleLines, "\n")
	if len(subLines) > 0 {
		labelText += "\n" + strings.Join(subLines, "\n")
	}
	return w, h, labelText
}

// ComputeLayout executes a deterministic layered DAG layout with barycenter crossing reduction.
// When preserved contains a node ID, its human-adjusted bounding box is kept verbatim.
func ComputeLayout(d SemanticDiagram, preserved map[string]Rect) ComputedLayout {
	nodeByID := make(map[string]SemanticNode, len(d.Nodes))
	orderIdx := make(map[string]int, len(d.Nodes))
	sizes := make(map[string][2]float64, len(d.Nodes))
	adj := make(map[string][]string, len(d.Nodes))
	rev := make(map[string][]string, len(d.Nodes))
	indeg := make(map[string]int, len(d.Nodes))

	for i, n := range d.Nodes {
		nodeByID[n.ID] = n
		orderIdx[n.ID] = i
		w, h, _ := measureNodeBox(n)
		sizes[n.ID] = [2]float64{w, h}
		indeg[n.ID] = 0
	}
	for _, e := range d.Edges {
		if e.From == e.To {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		rev[e.To] = append(rev[e.To], e.From)
		indeg[e.To]++
	}

	// Longest-path rank assignment via Kahn's algorithm (breaks cycles gracefully).
	rank := make(map[string]int, len(d.Nodes))
	queue := make([]string, 0)
	for _, n := range d.Nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	visited := make(map[string]bool, len(d.Nodes))
	for len(visited) < len(d.Nodes) {
		if len(queue) == 0 {
			// Cycle breaker: pick first unvisited node in input order.
			for _, n := range d.Nodes {
				if !visited[n.ID] {
					queue = append(queue, n.ID)
					break
				}
			}
		}
		u := queue[0]
		queue = queue[1:]
		if visited[u] {
			continue
		}
		visited[u] = true
		for _, v := range adj[u] {
			if visited[v] {
				continue
			}
			if rank[v] < rank[u]+1 {
				rank[v] = rank[u] + 1
			}
			indeg[v]--
			if indeg[v] <= 0 {
				queue = append(queue, v)
			}
		}
	}

	maxRank := 0
	layers := make(map[int][]string)
	for _, n := range d.Nodes {
		r := rank[n.ID]
		if r > maxRank {
			maxRank = r
		}
		layers[r] = append(layers[r], n.ID)
	}

	// Barycenter crossing reduction (2 forward passes).
	for r := 1; r <= maxRank; r++ {
		prevPos := make(map[string]float64, len(layers[r-1]))
		for idx, id := range layers[r-1] {
			prevPos[id] = float64(idx)
		}
		sort.SliceStable(layers[r], func(i, j int) bool {
			ai := avgParentPos(layers[r][i], rev, prevPos, orderIdx)
			aj := avgParentPos(layers[r][j], rev, prevPos, orderIdx)
			if ai != aj {
				return ai < aj
			}
			return orderIdx[layers[r][i]] < orderIdx[layers[r][j]]
		})
	}

	const (
		rankGapLR = 104.0
		rankGapTB = 88.0
		itemGapLR = 48.0
		itemGapTB = 56.0
		originX   = 80.0
		originY   = 80.0
	)

	nodeRects := make(map[string]Rect, len(d.Nodes))
	if d.Direction == "TB" {
		// Top-to-bottom layout: ranks advance along Y, siblings centered along X.
		maxLayerW := 0.0
		layerWidths := make([]float64, maxRank+1)
		layerHeights := make([]float64, maxRank+1)
		for r := 0; r <= maxRank; r++ {
			var tw, mh float64
			for idx, id := range layers[r] {
				if idx > 0 {
					tw += itemGapTB
				}
				tw += sizes[id][0]
				if sizes[id][1] > mh {
					mh = sizes[id][1]
				}
			}
			layerWidths[r] = tw
			layerHeights[r] = mh
			if tw > maxLayerW {
				maxLayerW = tw
			}
		}
		cursorY := originY
		for r := 0; r <= maxRank; r++ {
			cursorX := originX + (maxLayerW-layerWidths[r])/2
			for _, id := range layers[r] {
				sz := sizes[id]
				if pr, ok := preserved[id]; ok {
					nodeRects[id] = pr
				} else {
					nodeRects[id] = Rect{
						X: math.Round(cursorX),
						Y: math.Round(cursorY + (layerHeights[r]-sz[1])/2),
						W: sz[0],
						H: sz[1],
					}
				}
				cursorX += sz[0] + itemGapTB
			}
			cursorY += layerHeights[r] + rankGapTB
		}
	} else {
		// Left-to-right layout: ranks advance along X, siblings centered along Y.
		maxLayerH := 0.0
		layerWidths := make([]float64, maxRank+1)
		layerHeights := make([]float64, maxRank+1)
		for r := 0; r <= maxRank; r++ {
			var th, mw float64
			for idx, id := range layers[r] {
				if idx > 0 {
					th += itemGapLR
				}
				th += sizes[id][1]
				if sizes[id][0] > mw {
					mw = sizes[id][0]
				}
			}
			layerWidths[r] = mw
			layerHeights[r] = th
			if th > maxLayerH {
				maxLayerH = th
			}
		}
		cursorX := originX
		for r := 0; r <= maxRank; r++ {
			cursorY := originY + (maxLayerH-layerHeights[r])/2
			for _, id := range layers[r] {
				sz := sizes[id]
				if pr, ok := preserved[id]; ok {
					nodeRects[id] = pr
				} else {
					nodeRects[id] = Rect{
						X: math.Round(cursorX + (layerWidths[r]-sz[0])/2),
						Y: math.Round(cursorY),
						W: sz[0],
						H: sz[1],
					}
				}
				cursorY += sz[1] + itemGapLR
			}
			cursorX += layerWidths[r] + rankGapLR
		}
	}

	// Compute group bounding boxes around member nodes with top header strip.
	const (
		grpPadX   = 26.0
		grpPadTop = 42.0
		grpPadBot = 24.0
	)
	groupRects := make(map[string]Rect, len(d.Groups))
	for _, g := range d.Groups {
		if len(g.NodeIDs) == 0 {
			continue
		}
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, mid := range g.NodeIDs {
			r, ok := nodeRects[mid]
			if !ok {
				continue
			}
			minX = math.Min(minX, r.X)
			minY = math.Min(minY, r.Y)
			maxX = math.Max(maxX, r.X+r.W)
			maxY = math.Max(maxY, r.Y+r.H)
		}
		if math.IsInf(minX, 1) {
			continue
		}
		groupRects[g.ID] = Rect{
			X: math.Round(minX - grpPadX),
			Y: math.Round(minY - grpPadTop),
			W: math.Round(maxX - minX + grpPadX*2),
			H: math.Round(maxY - minY + grpPadTop + grpPadBot),
		}
	}

	// Overall diagram bounds.
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	expand := func(r Rect) {
		minX = math.Min(minX, r.X)
		minY = math.Min(minY, r.Y)
		maxX = math.Max(maxX, r.X+r.W)
		maxY = math.Max(maxY, r.Y+r.H)
	}
	for _, r := range nodeRects {
		expand(r)
	}
	for _, r := range groupRects {
		expand(r)
	}
	if math.IsInf(minX, 1) {
		return ComputedLayout{Nodes: nodeRects, Groups: groupRects, Bounds: Rect{0, 0, 400, 200}}
	}
	return ComputedLayout{
		Nodes:  nodeRects,
		Groups: groupRects,
		Bounds: Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY},
	}
}

func avgParentPos(id string, rev map[string][]string, prevPos map[string]float64, orderIdx map[string]int) float64 {
	parents := rev[id]
	var sum float64
	var cnt int
	for _, p := range parents {
		if pos, ok := prevPos[p]; ok {
			sum += pos
			cnt++
		}
	}
	if cnt == 0 {
		return float64(orderIdx[id])
	}
	return sum / float64(cnt)
}
