package revision

import (
	"slices"
	"strings"
)

// MergeConflict describes one overlapping edit region between ours and theirs relative to base.
// BaseStartLine and BaseEndLine are 1-based inclusive line numbers when BaseLines is non-empty.
// For pure insertions at the same boundary (BaseLines empty), BaseStartLine is the 1-based insertion anchor.
type MergeConflict struct {
	BaseStartLine int      `json:"base_start_line"`
	BaseEndLine   int      `json:"base_end_line"`
	BaseLines     []string `json:"base_lines"`
	OursLines     []string `json:"ours_lines"`
	TheirsLines   []string `json:"theirs_lines"`
}

// Merge3Result holds the output of a line-based three-way merge.
type Merge3Result struct {
	Merged      string          `json:"merged"`
	HasConflict bool            `json:"has_conflict"`
	Conflicts   []MergeConflict `json:"conflicts"`
}

type editSpan struct {
	start int // 0-based inclusive index in base
	end   int // 0-based exclusive index in base (start == end for pure insertion)
	repl  []string
}

// Merge3 performs a pure-Go line-based three-way merge of ours and theirs against base.
// Touching edits with zero unchanged base line between them are conservatively treated as conflicts.
func Merge3(base, ours, theirs string) Merge3Result {
	baseNorm := strings.ReplaceAll(base, "\r\n", "\n")
	oursNorm := strings.ReplaceAll(ours, "\r\n", "\n")
	theirsNorm := strings.ReplaceAll(theirs, "\r\n", "\n")

	if oursNorm == baseNorm {
		return Merge3Result{Merged: theirsNorm, Conflicts: []MergeConflict{}}
	}
	if theirsNorm == baseNorm || oursNorm == theirsNorm {
		return Merge3Result{Merged: oursNorm, Conflicts: []MergeConflict{}}
	}

	hadTrailingNL := strings.HasSuffix(oursNorm, "\n") || strings.HasSuffix(theirsNorm, "\n")

	baseLines := splitLines(baseNorm)
	oursLines := splitLines(oursNorm)
	theirsLines := splitLines(theirsNorm)

	oursSpans := extractEditSpans(diffLines(baseLines, oursLines))
	theirsSpans := extractEditSpans(diffLines(baseLines, theirsLines))

	out := make([]string, 0, max(len(oursLines), len(theirsLines)))
	conflicts := make([]MergeConflict, 0)

	pos := 0
	oi, ti := 0, 0

	emitBaseUpTo := func(target int) {
		if target > pos {
			out = append(out, baseLines[pos:target]...)
			pos = target
		}
	}

	for oi < len(oursSpans) || ti < len(theirsSpans) {
		if oi >= len(oursSpans) {
			t := theirsSpans[ti]
			emitBaseUpTo(t.start)
			out = append(out, t.repl...)
			pos = t.end
			ti++
			continue
		}
		if ti >= len(theirsSpans) {
			o := oursSpans[oi]
			emitBaseUpTo(o.start)
			out = append(out, o.repl...)
			pos = o.end
			oi++
			continue
		}

		o := oursSpans[oi]
		t := theirsSpans[ti]

		// Strictly disjoint (at least one unchanged base line separates the two spans).
		if o.end < t.start {
			emitBaseUpTo(o.start)
			out = append(out, o.repl...)
			pos = o.end
			oi++
			continue
		}
		if t.end < o.start {
			emitBaseUpTo(t.start)
			out = append(out, t.repl...)
			pos = t.end
			ti++
			continue
		}

		// Overlapping or adjacent: expand cluster transitively across both lists.
		cStart := min(o.start, t.start)
		cEnd := max(o.end, t.end)
		oStartIdx := oi
		tStartIdx := ti

		for {
			advanced := false
			for oi < len(oursSpans) && oursSpans[oi].start <= cEnd {
				if oursSpans[oi].end > cEnd {
					cEnd = oursSpans[oi].end
					advanced = true
				}
				oi++
			}
			for ti < len(theirsSpans) && theirsSpans[ti].start <= cEnd {
				if theirsSpans[ti].end > cEnd {
					cEnd = theirsSpans[ti].end
					advanced = true
				}
				ti++
			}
			if !advanced {
				break
			}
		}

		emitBaseUpTo(cStart)
		oursCluster := applySpansToSlice(baseLines, cStart, cEnd, oursSpans[oStartIdx:oi])
		theirsCluster := applySpansToSlice(baseLines, cStart, cEnd, theirsSpans[tStartIdx:ti])

		if slices.Equal(oursCluster, theirsCluster) {
			out = append(out, oursCluster...)
		} else {
			baseCluster := slices.Clone(baseLines[cStart:cEnd])
			baseEndLine := cEnd
			if len(baseCluster) == 0 {
				baseEndLine = cStart + 1
			}
			conflicts = append(conflicts, MergeConflict{
				BaseStartLine: cStart + 1,
				BaseEndLine:   baseEndLine,
				BaseLines:     nonNilSlice(baseCluster),
				OursLines:     nonNilSlice(oursCluster),
				TheirsLines:   nonNilSlice(theirsCluster),
			})
			// Preserve ours in Merged so callers never receive conflict marker garbage if inspected.
			out = append(out, oursCluster...)
		}
		pos = cEnd
	}

	if pos < len(baseLines) {
		out = append(out, baseLines[pos:]...)
	}

	merged := strings.Join(out, "\n")
	if len(out) > 0 && hadTrailingNL {
		merged += "\n"
	}

	return Merge3Result{
		Merged:      merged,
		HasConflict: len(conflicts) > 0,
		Conflicts:   conflicts,
	}
}

func extractEditSpans(ops []diffOp) []editSpan {
	var spans []editSpan
	basePos := 0
	for i := 0; i < len(ops); {
		if ops[i].kind == ' ' {
			basePos++
			i++
			continue
		}
		start := basePos
		var repl []string
		for i < len(ops) && ops[i].kind != ' ' {
			if ops[i].kind == '-' {
				basePos++
			} else if ops[i].kind == '+' {
				repl = append(repl, ops[i].text)
			}
			i++
		}
		spans = append(spans, editSpan{
			start: start,
			end:   basePos,
			repl:  repl,
		})
	}
	return spans
}

func applySpansToSlice(baseLines []string, cStart, cEnd int, spans []editSpan) []string {
	var out []string
	pos := cStart
	for _, sp := range spans {
		if sp.start > pos {
			out = append(out, baseLines[pos:sp.start]...)
		}
		out = append(out, sp.repl...)
		pos = sp.end
	}
	if pos < cEnd {
		out = append(out, baseLines[pos:cEnd]...)
	}
	return out
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
