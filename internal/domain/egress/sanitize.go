package egress

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
)

// TOCEntry describes a single heading item rendered on the public share page.
type TOCEntry struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	ID    string `json:"id"`
}

// EmbeddedArtifactRef tracks an allowed embedded HTML artifact placeholder emitted during sanitization.
type EmbeddedArtifactRef struct {
	NodeID string
	Height int
	Marker string
}

var (
	frontmatterRE = regexp.MustCompile(`(?s)^---\r?\n.*?\r?\n---\r?\n?`)
	embedLinkRE   = regexp.MustCompile(`!\[\[([0-9A-HJKMNP-TV-Z]{26})(?:#[^|\]]{1,128})?(?:\|([^\]]*))?\]\]`)
	wikiLinkRE    = regexp.MustCompile(`\[\[([0-9A-HJKMNP-TV-Z]{26})(?:#[^|\]]{1,128})?(?:\|([^\]]*))?\]\]`)
	assetPathRE   = regexp.MustCompile(`(?i)assets/[0-9a-f]{2}/([0-9a-f]{64}\.[a-z0-9]+)`)
	heightParamRE = regexp.MustCompile(`height=(\d+)`)
	fenceLineRE   = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
)

// SanitizePublicMarkdown removes frontmatter, deterministically sanitizes internal WikiLinks
// to "[关联文档]" (never leaking ULIDs or private node titles), gates embedded artifacts against
// allowedEmbeddedIDs, and rewrites internal asset references to the isolated share gateway path.
func SanitizePublicMarkdown(md, shareKey string, allowedEmbeddedIDs map[string]bool) (string, []EmbeddedArtifactRef) {
	cleaned := dsec.MaskHandles(frontmatterRE.ReplaceAllString(md, ""))
	var embeds []EmbeddedArtifactRef

	lines := strings.Split(cleaned, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for i, line := range lines {
		if m := fenceLineRE.FindStringSubmatch(line); len(m) == 2 {
			marker := m[1]
			if !inFence {
				inFence = true
				fenceChar = marker[0]
				fenceLen = len(marker)
			} else if marker[0] == fenceChar && len(marker) >= fenceLen && strings.TrimSpace(line[strings.Index(line, marker)+len(marker):]) == "" {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		if inFence {
			continue
		}
		// 1. Handle embeds ![[ULID|...]] first before general WikiLinks.
		line = embedLinkRE.ReplaceAllStringFunc(line, func(match string) string {
			sub := embedLinkRE.FindStringSubmatch(match)
			if len(sub) < 2 {
				return "[关联文档]"
			}
			ulid := sub[1]
			opts := ""
			if len(sub) >= 3 {
				opts = sub[2]
			}
			if allowedEmbeddedIDs != nil && allowedEmbeddedIDs[ulid] {
				h := 420
				if hm := heightParamRE.FindStringSubmatch(opts); len(hm) == 2 {
					var parsed int
					if _, err := fmt.Sscanf(hm[1], "%d", &parsed); err == nil && parsed >= 180 && parsed <= 1600 {
						h = parsed
					}
				}
				marker := fmt.Sprintf("BUDDEEMBEDPLACEHOLDER%sEND", ulid)
				embeds = append(embeds, EmbeddedArtifactRef{NodeID: ulid, Height: h, Marker: marker})
				return "\n" + marker + "\n"
			}
			return "[关联文档]"
		})
		// 2. Replace all remaining [[ULID]] / [[ULID|alias]] deterministically with [关联文档].
		line = wikiLinkRE.ReplaceAllString(line, "[关联文档]")
		// 3. Rewrite internal asset paths assets/<p2>/<sha256>.<ext> -> /s/<shareKey>/assets/<sha256>.<ext>.
		if shareKey != "" {
			escapedKey := url.PathEscape(shareKey)
			line = assetPathRE.ReplaceAllStringFunc(line, func(m string) string {
				sub := assetPathRE.FindStringSubmatch(m)
				if len(sub) < 2 {
					return m
				}
				return fmt.Sprintf("/s/%s/assets/%s", escapedKey, strings.ToLower(sub[1]))
			})
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n"), embeds
}

// RenderPublicHTML renders sanitized Markdown to XSS-safe HTML (raw HTML escaped by goldmark default)
// and extracts a clean table of contents with deterministic heading IDs.
func RenderPublicHTML(sanitizedMD string) (string, []TOCEntry, error) {
	src := []byte(sanitizedMD)
	mdParser := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
	)
	doc := mdParser.Parser().Parse(text.NewReader(src))

	var toc []TOCEntry
	seen := make(map[string]int)
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		var labelBuf bytes.Buffer
		_ = ast.Walk(h, func(child ast.Node, e bool) (ast.WalkStatus, error) {
			if e {
				if t, ok := child.(*ast.Text); ok {
					labelBuf.Write(t.Segment.Value(src))
				}
			}
			return ast.WalkContinue, nil
		})
		label := strings.TrimSpace(labelBuf.String())
		if label == "" {
			return ast.WalkContinue, nil
		}
		baseID := slugifyHeading(label, len(toc)+1)
		seen[baseID]++
		finalID := baseID
		if seen[baseID] > 1 {
			finalID = fmt.Sprintf("%s-%d", baseID, seen[baseID])
		}
		h.SetAttributeString("id", []byte(finalID))
		if h.Level <= 3 {
			toc = append(toc, TOCEntry{
				Level: h.Level,
				Text:  label,
				ID:    finalID,
			})
		}
		return ast.WalkContinue, nil
	})

	var buf bytes.Buffer
	if err := mdParser.Renderer().Render(&buf, src, doc); err != nil {
		return "", nil, err
	}
	return buf.String(), toc, nil
}

// InjectEmbeddedIframes replaces placeholder markers emitted by SanitizePublicMarkdown
// with isolated sandbox iframe tags.
func InjectEmbeddedIframes(htmlBody string, embeds []EmbeddedArtifactRef, urlByNodeID map[string]struct{ URL, SandboxAttr, Title string }) string {
	out := htmlBody
	for _, ref := range embeds {
		target, ok := urlByNodeID[ref.NodeID]
		var replacement string
		if !ok || target.URL == "" {
			replacement = `<div class="bd-embed-unavailable">关联交互产物当前不可用</div>`
		} else {
			replacement = fmt.Sprintf(
				`<div class="bd-embed-card"><iframe src="%s" sandbox="%s" referrerPolicy="no-referrer" title="%s" loading="lazy" style="width:100%%;height:%dpx;border:0;"></iframe></div>`,
				html.EscapeString(target.URL),
				html.EscapeString(target.SandboxAttr),
				html.EscapeString(target.Title),
				ref.Height,
			)
		}
		out = strings.ReplaceAll(out, "<p>"+ref.Marker+"</p>", replacement)
		out = strings.ReplaceAll(out, ref.Marker, replacement)
	}
	return out
}

func slugifyHeading(s string, fallback int) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if r == ' ' || r == '-' || r == '_' {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return fmt.Sprintf("section-%d", fallback)
	}
	return res
}
