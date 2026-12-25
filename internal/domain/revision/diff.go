package revision

import (
	"fmt"
	"strings"
)

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
}

// UnifiedDiff produces a pure-Go line-based unified diff between oldText and newText.
func UnifiedDiff(oldText, newText string) string {
	if oldText == newText {
		return ""
	}
	a := splitLines(oldText)
	b := splitLines(newText)
	ops := diffLines(a, b)

	const context = 3
	var out strings.Builder
	out.WriteString("--- a\n+++ b\n")

	n := len(ops)
	i := 0
	for i < n {
		if ops[i].kind == ' ' {
			i++
			continue
		}
		hunkStart := max(0, i-context)
		j := i
		lastChange := i
		for j < n {
			if ops[j].kind != ' ' {
				lastChange = j
				j++
				continue
			}
			if j-lastChange > context*2 {
				break
			}
			j++
		}
		hunkEnd := min(n, lastChange+context+1)

		oldStart, newStart := 1, 1
		for k := range hunkStart {
			if ops[k].kind != '+' {
				oldStart++
			}
			if ops[k].kind != '-' {
				newStart++
			}
		}
		oldLen, newLen := 0, 0
		for k := hunkStart; k < hunkEnd; k++ {
			if ops[k].kind != '+' {
				oldLen++
			}
			if ops[k].kind != '-' {
				newLen++
			}
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldLen, newStart, newLen)
		for k := hunkStart; k < hunkEnd; k++ {
			out.WriteByte(ops[k].kind)
			out.WriteString(ops[k].text)
			out.WriteByte('\n')
		}
		i = hunkEnd
	}
	return out.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

// diffLines computes an LCS-based diff with common prefix/suffix trimming.
func diffLines(a, b []string) []diffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix &&
		a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	var ops []diffOp
	for i := range prefix {
		ops = append(ops, diffOp{kind: ' ', text: a[i]})
	}

	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]

	// Guard against huge quadratic DP tables on giant documents.
	if len(midA)*len(midB) > 2_000_000 {
		for _, line := range midA {
			ops = append(ops, diffOp{kind: '-', text: line})
		}
		for _, line := range midB {
			ops = append(ops, diffOp{kind: '+', text: line})
		}
	} else {
		ops = append(ops, lcsOps(midA, midB)...)
	}

	for i := len(a) - suffix; i < len(a); i++ {
		ops = append(ops, diffOp{kind: ' ', text: a[i]})
	}
	return ops
}

func lcsOps(a, b []string) []diffOp {
	m, n := len(a), len(b)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < m && j < n {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{kind: ' ', text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, diffOp{kind: '-', text: a[i]})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', text: b[j]})
			j++
		}
	}
	for ; i < m; i++ {
		ops = append(ops, diffOp{kind: '-', text: a[i]})
	}
	for ; j < n; j++ {
		ops = append(ops, diffOp{kind: '+', text: b[j]})
	}
	return ops
}
