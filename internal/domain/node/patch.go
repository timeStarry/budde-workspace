package node

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

// OutlineHeading describes one AST heading and its section range (1-based closed line numbers).
type OutlineHeading struct {
	Level       int      `json:"level"`
	Text        string   `json:"text"`
	HeadingPath []string `json:"heading_path"`
	Slug        string   `json:"slug"`
	Occurrence  int      `json:"occurrence"`
	StartLine   int      `json:"start_line"`
	EndLine     int      `json:"end_line"`
	PreviewLine string   `json:"preview_line,omitempty"`
}

// PatchTarget specifies either a heading target or an explicit 1-based line interval.
type PatchTarget struct {
	Mode                  string   `json:"mode"` // "heading" | "lines"
	HeadingPath           []string `json:"heading_path,omitempty"`
	HeadingAnchor         string   `json:"heading_anchor,omitempty"`
	Occurrence            int      `json:"occurrence,omitempty"`
	StartLine             int      `json:"start_line,omitempty"`
	EndLine               int      `json:"end_line,omitempty"`
	ExpectedSnippetSHA256 string   `json:"expected_snippet_sha256,omitempty"`
}

// PatchOperation describes one semantic edit operation inside patch_node.
type PatchOperation struct {
	Op             string      `json:"op"`
	Target         PatchTarget `json:"target"`
	Content        string      `json:"content,omitempty"`
	IncludeHeading bool        `json:"include_heading,omitempty"`
}

// ChangedHeading identifies a heading affected by a patch operation.
type ChangedHeading struct {
	HeadingPath []string `json:"heading_path"`
	Slug        string   `json:"slug"`
}

// PatchResult reports the atomically patched markdown and diff statistics.
type PatchResult struct {
	UpdatedMD       string           `json:"updated_md"`
	ChangedHeadings []ChangedHeading `json:"changed_headings"`
	LinesAdded      int              `json:"lines_added"`
	LinesRemoved    int              `json:"lines_removed"`
}

// HeadingSlug converts heading text to a deterministic lowercase slug preserving CJK, ASCII letters, and digits.
func HeadingSlug(raw string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if r == '-' || r == '_' || unicode.IsSpace(r) {
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "section"
	}
	return out
}

func splitLinesNormalized(md string) []string {
	norm := NormalizeLF(md)
	if norm == "" {
		return []string{}
	}
	return strings.Split(norm, "\n")
}

func frontmatterLineOffset(lines []string) int {
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "---" || t == "..." {
			return i + 1
		}
	}
	return 0
}

func buildLineStarts(src []byte) []int {
	starts := []int{0}
	for i, b := range src {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func offsetToLine(lineStarts []int, off int) int {
	idx := sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > off })
	if idx < 1 {
		return 1
	}
	return idx
}

func extractNodePlainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := cur.(*ast.Text); ok {
			b.Write(t.Segment.Value(src))
		} else if c, ok := cur.(*ast.CodeSpan); ok {
			b.Write(c.Text(src))
			return ast.WalkSkipChildren, nil
		} else if cur.Kind() == ast.KindString {
			s := cur.(*ast.String)
			b.Write(s.Value)
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

// ExtractOutline parses headings via Goldmark AST while skipping fenced/indented code blocks
// and optional YAML frontmatter. Line numbers are 1-based closed intervals.
func ExtractOutline(md string) []OutlineHeading {
	lines := splitLinesNormalized(md)
	if len(lines) == 0 {
		return []OutlineHeading{}
	}
	fmOffset := frontmatterLineOffset(lines)
	bodyLines := lines[fmOffset:]
	bodySrc := []byte(strings.Join(bodyLines, "\n"))
	lineStarts := buildLineStarts(bodySrc)

	doc := mdParser.Parser().Parse(text.NewReader(bodySrc))
	raw := make([]OutlineHeading, 0)
	var stack []struct {
		level int
		text  string
	}
	slugCounts := map[string]int{}
	occCounts := map[string]int{}

	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		h, ok := child.(*ast.Heading)
		if !ok {
			continue
		}
		startByte := -1
		if h.Lines().Len() > 0 {
			startByte = h.Lines().At(0).Start
		}
		var lineNo int
		if startByte >= 0 {
			lineNo = offsetToLine(lineStarts, startByte) + fmOffset
		} else {
			lineNo = fmOffset + 1
		}
		// ComputeATX heading text safely
		hText := extractNodePlainText(h, bodySrc)
		if hText == "" {
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= h.Level {
			stack = stack[:len(stack)-1]
		}
		stack = append(stack, struct {
			level int
			text  string
		}{level: h.Level, text: hText})

		pathCopy := make([]string, len(stack))
		for i, s := range stack {
			pathCopy[i] = s.text
		}
		baseSlug := HeadingSlug(hText)
		slugCounts[baseSlug]++
		slug := baseSlug
		if slugCounts[baseSlug] > 1 {
			slug = fmt.Sprintf("%s-%d", baseSlug, slugCounts[baseSlug])
		}
		occCounts[strings.ToLower(hText)]++

		preview := ""
		for p := lineNo; p < len(lines); p++ {
			t := strings.TrimSpace(lines[p])
			if t != "" {
				r := []rune(t)
				if len(r) > 80 {
					t = string(r[:80])
				}
				preview = t
				break
			}
		}

		raw = append(raw, OutlineHeading{
			Level:       h.Level,
			Text:        hText,
			HeadingPath: pathCopy,
			Slug:        slug,
			Occurrence:  occCounts[strings.ToLower(hText)],
			StartLine:   lineNo,
			EndLine:     len(lines),
			PreviewLine: preview,
		})
	}

	// Compute section EndLine up to next heading with level <= current.
	for i := range raw {
		for j := i + 1; j < len(raw); j++ {
			if raw[j].Level <= raw[i].Level {
				raw[i].EndLine = raw[j].StartLine - 1
				break
			}
		}
		if raw[i].EndLine < raw[i].StartLine {
			raw[i].EndLine = raw[i].StartLine
		}
	}
	return raw
}

type resolvedEdit struct {
	startLine    int // 1-based inclusive
	endLine      int // 1-based inclusive (if delete/replace) or insertion anchor
	insertOnly   bool
	replacement  []string
	changedHdr   *ChangedHeading
	opIndex      int
	origLineSpan int
}

// ApplyPatchOperations validates all operations against the original snapshot coordinates,
// rejects overlapping edits and ambiguous headings, and applies edits bottom-up.
func ApplyPatchOperations(md string, ops []PatchOperation) (PatchResult, error) {
	if len(ops) == 0 || len(ops) > 20 {
		return PatchResult{}, errs.New(errs.ErrValidationFailed, "operations must contain 1..20 entries")
	}
	norm := NormalizeLF(md)
	hadTrailingNL := strings.HasSuffix(norm, "\n")
	lines := splitLinesNormalized(norm)
	if hadTrailingNL && len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	outline := ExtractOutline(strings.Join(lines, "\n"))

	edits := make([]resolvedEdit, 0, len(ops))
	changed := make([]ChangedHeading, 0, len(ops))

	for i, op := range ops {
		contentLines := []string{}
		if op.Content != "" {
			cn := NormalizeLF(op.Content)
			cn = strings.TrimSuffix(cn, "\n")
			contentLines = strings.Split(cn, "\n")
		}
		switch op.Target.Mode {
		case "heading":
			h, err := resolveHeadingTarget(outline, op.Target)
			if err != nil {
				return PatchResult{}, err
			}
			ch := &ChangedHeading{HeadingPath: h.HeadingPath, Slug: h.Slug}
			changed = append(changed, *ch)
			switch op.Op {
			case "replace_section":
				start := h.StartLine
				if !op.IncludeHeading {
					start = h.StartLine + 1
				}
				if start > h.EndLine {
					edits = append(edits, resolvedEdit{
						startLine:   h.StartLine + 1,
						endLine:     h.StartLine,
						insertOnly:  true,
						replacement: contentLines,
						changedHdr:  ch,
						opIndex:     i,
					})
				} else {
					edits = append(edits, resolvedEdit{
						startLine:    start,
						endLine:      h.EndLine,
						replacement:  contentLines,
						changedHdr:   ch,
						opIndex:      i,
						origLineSpan: h.EndLine - start + 1,
					})
				}
			case "append_to_section":
				edits = append(edits, resolvedEdit{
					startLine:   h.EndLine + 1,
					endLine:     h.EndLine,
					insertOnly:  true,
					replacement: contentLines,
					changedHdr:  ch,
					opIndex:     i,
				})
			case "prepend_to_section", "insert_after_heading":
				edits = append(edits, resolvedEdit{
					startLine:   h.StartLine + 1,
					endLine:     h.StartLine,
					insertOnly:  true,
					replacement: contentLines,
					changedHdr:  ch,
					opIndex:     i,
				})
			case "delete_section":
				edits = append(edits, resolvedEdit{
					startLine:    h.StartLine,
					endLine:      h.EndLine,
					replacement:  []string{},
					changedHdr:   ch,
					opIndex:      i,
					origLineSpan: h.EndLine - h.StartLine + 1,
				})
			default:
				return PatchResult{}, errs.New(errs.ErrValidationFailed, "unsupported heading patch op: "+op.Op+" (allowed for mode=heading: replace_section, append_to_section, prepend_to_section, insert_after_heading, delete_section)")
			}

		case "lines":
			if op.Target.StartLine < 1 || op.Target.EndLine < op.Target.StartLine || op.Target.EndLine > maxInt(1, len(lines)) {
				return PatchResult{}, errs.New(errs.ErrTargetNotFound, "line range out of bounds")
			}
			if len(lines) == 0 && op.Target.StartLine > 1 {
				return PatchResult{}, errs.New(errs.ErrTargetNotFound, "document is empty")
			}
			if op.Target.ExpectedSnippetSHA256 != "" && len(lines) > 0 {
				snippet := strings.Join(lines[op.Target.StartLine-1:op.Target.EndLine], "\n")
				sum := sha256.Sum256([]byte(snippet))
				if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(op.Target.ExpectedSnippetSHA256)) {
					return PatchResult{}, errs.New(errs.ErrRevisionConflict, "expected_snippet_sha256 mismatch")
				}
			}
			switch op.Op {
			case "replace_lines":
				edits = append(edits, resolvedEdit{
					startLine:    op.Target.StartLine,
					endLine:      op.Target.EndLine,
					replacement:  contentLines,
					opIndex:      i,
					origLineSpan: op.Target.EndLine - op.Target.StartLine + 1,
				})
			case "delete_lines":
				edits = append(edits, resolvedEdit{
					startLine:    op.Target.StartLine,
					endLine:      op.Target.EndLine,
					replacement:  []string{},
					opIndex:      i,
					origLineSpan: op.Target.EndLine - op.Target.StartLine + 1,
				})
			case "insert_lines_before":
				edits = append(edits, resolvedEdit{
					startLine:   op.Target.StartLine,
					endLine:     op.Target.StartLine - 1,
					insertOnly:  true,
					replacement: contentLines,
					opIndex:     i,
				})
			case "insert_lines_after":
				edits = append(edits, resolvedEdit{
					startLine:   op.Target.EndLine + 1,
					endLine:     op.Target.EndLine,
					insertOnly:  true,
					replacement: contentLines,
					opIndex:     i,
				})
			default:
				return PatchResult{}, errs.New(errs.ErrValidationFailed, "unsupported lines patch op: "+op.Op+" (allowed for mode=lines: replace_lines, delete_lines, insert_lines_before, insert_lines_after)")
			}
		default:
			return PatchResult{}, errs.New(errs.ErrValidationFailed, "target.mode must be heading or lines")
		}
	}

	// Sort ascending for overlap detection, then apply descending (bottom-up).
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].startLine != edits[j].startLine {
			return edits[i].startLine < edits[j].startLine
		}
		return edits[i].endLine < edits[j].endLine
	})
	for i := 1; i < len(edits); i++ {
		prev := edits[i-1]
		cur := edits[i]
		if prev.insertOnly && cur.insertOnly && prev.startLine == cur.startLine {
			return PatchResult{}, errs.WithDetails(errs.ErrValidationFailed, "overlapping insert operations", map[string]any{
				"conflicting_ops": []int{prev.opIndex, cur.opIndex},
			})
		}
		if !prev.insertOnly && cur.startLine <= prev.endLine {
			return PatchResult{}, errs.WithDetails(errs.ErrValidationFailed, "overlapping patch line ranges", map[string]any{
				"conflicting_ops": []int{prev.opIndex, cur.opIndex},
			})
		}
	}

	linesAdded := 0
	linesRemoved := 0
	work := append([]string{}, lines...)
	for i := len(edits) - 1; i >= 0; i-- {
		ed := edits[i]
		linesAdded += len(ed.replacement)
		if ed.insertOnly {
			pos := ed.startLine - 1
			if pos < 0 {
				pos = 0
			}
			if pos > len(work) {
				pos = len(work)
			}
			next := make([]string, 0, len(work)+len(ed.replacement))
			next = append(next, work[:pos]...)
			next = append(next, ed.replacement...)
			next = append(next, work[pos:]...)
			work = next
		} else {
			startIdx := ed.startLine - 1
			endIdx := ed.endLine // exclusive after slice
			if startIdx < 0 {
				startIdx = 0
			}
			if endIdx > len(work) {
				endIdx = len(work)
			}
			linesRemoved += endIdx - startIdx
			next := make([]string, 0, len(work)-(endIdx-startIdx)+len(ed.replacement))
			next = append(next, work[:startIdx]...)
			next = append(next, ed.replacement...)
			next = append(next, work[endIdx:]...)
			work = next
		}
	}

	out := strings.Join(work, "\n")
	if hadTrailingNL && out != "" {
		out += "\n"
	}
	return PatchResult{
		UpdatedMD:       out,
		ChangedHeadings: changed,
		LinesAdded:      linesAdded,
		LinesRemoved:    linesRemoved,
	}, nil
}

func resolveHeadingTarget(outline []OutlineHeading, target PatchTarget) (OutlineHeading, error) {
	matches := make([]OutlineHeading, 0)
	if len(target.HeadingPath) > 0 {
		for _, h := range outline {
			if matchPath(h.HeadingPath, target.HeadingPath) {
				matches = append(matches, h)
			}
		}
	} else if strings.TrimSpace(target.HeadingAnchor) != "" {
		want := strings.ToLower(strings.TrimSpace(target.HeadingAnchor))
		wantSlug := HeadingSlug(want)
		for _, h := range outline {
			if strings.ToLower(h.Text) == want || strings.ToLower(h.Slug) == want || h.Slug == wantSlug {
				matches = append(matches, h)
			}
		}
	} else {
		return OutlineHeading{}, errs.New(errs.ErrValidationFailed, "heading target requires heading_path or heading_anchor")
	}

	if len(matches) == 0 {
		return OutlineHeading{}, errs.New(errs.ErrTargetNotFound, "target heading not found")
	}
	if len(matches) == 1 {
		if target.Occurrence > 0 && target.Occurrence != 1 {
			return OutlineHeading{}, errs.New(errs.ErrTargetNotFound, "heading occurrence out of range")
		}
		return matches[0], nil
	}
	if target.Occurrence >= 1 {
		if target.Occurrence <= len(matches) {
			return matches[target.Occurrence-1], nil
		}
		return OutlineHeading{}, errs.New(errs.ErrTargetNotFound, "heading occurrence out of range")
	}

	candidates := make([]map[string]any, 0, len(matches))
	for i, m := range matches {
		candidates = append(candidates, map[string]any{
			"occurrence":   i + 1,
			"heading_path": m.HeadingPath,
			"slug":         m.Slug,
			"start_line":   m.StartLine,
			"end_line":     m.EndLine,
			"preview_line": m.PreviewLine,
		})
	}
	return OutlineHeading{}, errs.WithDetails(errs.ErrAmbiguousTarget, "target heading matched multiple sections; specify heading_path or occurrence", map[string]any{
		"candidates": candidates,
	})
}

func matchPath(full, want []string) bool {
	if len(full) != len(want) {
		return false
	}
	for i := range full {
		if !strings.EqualFold(strings.TrimSpace(full[i]), strings.TrimSpace(want[i])) {
			return false
		}
	}
	return true
}

// AppendToSection appends an entry under targetHeading (or EOF) without inserting any hidden HTML comments.
// entryHeading defaults to heading level 3 (###). Use AppendToSectionWithLevel to override the level (1..6).
func AppendToSection(md, targetHeading string, createHeadingIfMissing bool, entryHeading, entryMD string) (string, string, error) {
	return AppendToSectionWithLevel(md, targetHeading, createHeadingIfMissing, entryHeading, 3, entryMD)
}

// AppendToSectionWithLevel appends an entry under targetHeading (or EOF) without inserting any hidden HTML comments.
// When entryHeadingLevel is 0 it defaults to 3 (###); values outside 1..6 return ERR_VALIDATION_FAILED.
func AppendToSectionWithLevel(md, targetHeading string, createHeadingIfMissing bool, entryHeading string, entryHeadingLevel int, entryMD string) (string, string, error) {
	if entryHeadingLevel == 0 {
		entryHeadingLevel = 3
	}
	if entryHeadingLevel < 1 || entryHeadingLevel > 6 {
		return "", "", errs.New(errs.ErrValidationFailed, "heading_level must be between 1 and 6")
	}
	entryBody := strings.TrimSpace(NormalizeLF(entryMD))
	block := entryBody
	insertedSlug := ""
	if strings.TrimSpace(entryHeading) != "" {
		insertedSlug = HeadingSlug(entryHeading)
		prefix := strings.Repeat("#", entryHeadingLevel) + " "
		if entryBody != "" {
			block = prefix + strings.TrimSpace(entryHeading) + "\n\n" + entryBody
		} else {
			block = prefix + strings.TrimSpace(entryHeading)
		}
	}

	if strings.TrimSpace(targetHeading) == "" {
		base := strings.TrimRight(NormalizeLF(md), "\n")
		if base == "" {
			return block + "\n", insertedSlug, nil
		}
		return base + "\n\n" + block + "\n", insertedSlug, nil
	}

	outline := ExtractOutline(md)
	h, err := resolveHeadingTarget(outline, PatchTarget{Mode: "heading", HeadingAnchor: targetHeading})
	if err != nil {
		if ae, ok := errs.AsAppError(err); ok && ae.Code == errs.ErrTargetNotFound && createHeadingIfMissing {
			base := strings.TrimRight(NormalizeLF(md), "\n")
			sectionBlock := "## " + strings.TrimSpace(targetHeading) + "\n\n" + block
			if insertedSlug == "" {
				insertedSlug = HeadingSlug(targetHeading)
			}
			if base == "" {
				return sectionBlock + "\n", insertedSlug, nil
			}
			return base + "\n\n" + sectionBlock + "\n", insertedSlug, nil
		}
		return "", "", err
	}
	if insertedSlug == "" {
		insertedSlug = h.Slug
	}
	res, err := ApplyPatchOperations(md, []PatchOperation{
		{
			Op:      "append_to_section",
			Target:  PatchTarget{Mode: "heading", HeadingPath: h.HeadingPath},
			Content: "\n" + block,
		},
	})
	if err != nil {
		return "", "", err
	}
	if !strings.HasSuffix(res.UpdatedMD, "\n") {
		res.UpdatedMD += "\n"
	}
	return res.UpdatedMD, insertedSlug, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
