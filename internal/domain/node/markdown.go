package node

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// ExtractedLink represents a [[ULID]] / [[ULID|Alias]] / [[ULID#anchor|Alias]] reference (or ![[ULID|...]] embed).
type ExtractedLink struct {
	TargetNodeID    string
	DisplayAlias    *string
	HeadingAnchor   *string
	ContextSnippet  string
	OccurrenceIndex int
	IsEmbed         bool
}

// ExtractEmbeddedNodeIDs returns deduplicated ULIDs referenced via ![[ULID|...]] embeds outside code blocks.
func ExtractEmbeddedNodeIDs(raw string) []string {
	analysis := AnalyzeMarkdown(raw)
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, l := range analysis.Links {
		if !l.IsEmbed || seen[l.TargetNodeID] {
			continue
		}
		seen[l.TargetNodeID] = true
		out = append(out, l.TargetNodeID)
	}
	return out
}

// ExtractedAssetRef represents an assets/<p2>/<sha256>.<ext> reference in markdown or frontmatter.
type ExtractedAssetRef struct {
	RefSource   string // "markdown_body" or "frontmatter"
	LogicalPath string
	SHA256      string
}

// MarkdownAnalysis holds all pre-parsed metadata computed outside DB write transactions.
type MarkdownAnalysis struct {
	NormalizedMD    string
	ContentHash     string
	WordCount       int
	PlainText       string
	PlainExcerpt    string
	FrontmatterJSON json.RawMessage
	Links           []ExtractedLink
	AssetRefs       []ExtractedAssetRef
}

var (
	mdParser = goldmark.New(goldmark.WithExtensions(extension.GFM))

	wikiLinkRE = regexp.MustCompile(`\[\[([0-9A-HJKMNP-TV-Z]{26})(?:#([^|\]]{1,128}))?(?:\|([^\]]{1,255}))?\]\]`)
	assetRefRE = regexp.MustCompile(`assets/([0-9a-f]{2})/([0-9a-f]{64})\.[a-z0-9]{1,16}`)
)

// NormalizeLF converts CRLF and CR line endings to LF.
func NormalizeLF(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// ContentHash returns lowercase SHA-256 hex digest of content.
func ContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// CountWords counts CJK ideographs individually plus whitespace/punctuation separated Latin words.
func CountWords(content string) int {
	count := 0
	inWord := false
	for _, r := range content {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r):
			if inWord {
				count++
				inWord = false
			}
			count++
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			inWord = true
		default:
			if inWord {
				count++
				inWord = false
			}
		}
	}
	if inWord {
		count++
	}
	return count
}

// AnalyzeMarkdown parses normalized Markdown via goldmark AST outside DB locks.
// Code fences, indented code blocks, inline code spans, and backslash-escaped \[[
// are strictly skipped when extracting wikilinks and asset references.
func AnalyzeMarkdown(raw string) MarkdownAnalysis {
	norm := NormalizeLF(raw)
	fmRaw, body := splitFrontmatter(norm)
	fmJSON := parseSimpleFrontmatter(fmRaw)

	src := []byte(body)
	doc := mdParser.Parser().Parse(text.NewReader(src))

	var plainBuf strings.Builder
	var links []ExtractedLink
	targetCount := make(map[string]int)
	var assets []ExtractedAssetRef
	seenAsset := make(map[string]struct{})

	addAsset := func(source, logicalPath, hash string) {
		key := source + "\x00" + logicalPath
		if _, exists := seenAsset[key]; exists {
			return
		}
		seenAsset[key] = struct{}{}
		assets = append(assets, ExtractedAssetRef{
			RefSource:   source,
			LogicalPath: logicalPath,
			SHA256:      hash,
		})
	}

	// Scan frontmatter text for asset references.
	if fmRaw != "" {
		for _, m := range assetRefRE.FindAllStringSubmatch(fmRaw, -1) {
			if strings.HasPrefix(m[2], m[1]) {
				addAsset("frontmatter", m[0], m[2])
			}
		}
	}

	// Track whether we are inside a code node where wikilinks/assets must be ignored.
	skipDepth := 0
	var runBuf strings.Builder
	var runStart int
	hasRun := false
	flushRun := func() {
		if !hasRun || runBuf.Len() == 0 {
			runBuf.Reset()
			hasRun = false
			return
		}
		scanWikiLinks(runBuf.String(), src, runStart, targetCount, &links)
		for _, m := range assetRefRE.FindAllStringSubmatch(runBuf.String(), -1) {
			if strings.HasPrefix(m[2], m[1]) {
				addAsset("markdown_body", m[0], m[2])
			}
		}
		runBuf.Reset()
		hasRun = false
	}

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch node := n.(type) {
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if entering {
				flushRun()
				skipDepth++
				if plainBuf.Len() > 0 {
					plainBuf.WriteByte(' ')
				}
				lines := node.Lines()
				for i := range lines.Len() {
					seg := lines.At(i)
					plainBuf.Write(seg.Value(src))
				}
			} else {
				skipDepth--
			}
			return ast.WalkContinue, nil
		case *ast.CodeSpan:
			if entering {
				flushRun()
				skipDepth++
			} else {
				skipDepth--
			}
			return ast.WalkContinue, nil
		case *ast.Image:
			if entering && skipDepth == 0 {
				flushRun()
				extractAssetFromDest(string(node.Destination), addAsset)
			}
		case *ast.Link:
			if entering && skipDepth == 0 {
				flushRun()
				extractAssetFromDest(string(node.Destination), addAsset)
			}
		case *ast.Text:
			if entering {
				val := node.Segment.Value(src)
				if plainBuf.Len() > 0 {
					plainBuf.WriteByte(' ')
				}
				plainBuf.Write(val)

				if skipDepth == 0 {
					if !hasRun {
						runStart = node.Segment.Start
						hasRun = true
					}
					// If goldmark stripped a backslash before this segment (e.g. \[[...),
					// include the literal backslash so scanWikiLinks skips escaped brackets.
					if node.Segment.Start > 0 && src[node.Segment.Start-1] == '\\' && len(val) > 0 && (val[0] == '[' || val[0] == ']') {
						if runBuf.Len() == 0 {
							runBuf.WriteByte('\\')
						} else if !strings.HasSuffix(runBuf.String(), "\\") {
							runBuf.WriteByte('\\')
						}
					}
					runBuf.Write(val)
					if node.SoftLineBreak() || node.HardLineBreak() {
						flushRun()
					}
				}
			}
		case *ast.Paragraph, *ast.Heading, *ast.ListItem, *ast.Blockquote:
			if !entering {
				flushRun()
				plainBuf.WriteByte('\n')
			}
		}
		return ast.WalkContinue, nil
	})
	flushRun()

	plain := strings.TrimSpace(collapseWhitespace(plainBuf.String()))
	excerpt := truncateRunes(plain, 280)

	return MarkdownAnalysis{
		NormalizedMD:    norm,
		ContentHash:     ContentHash(norm),
		WordCount:       CountWords(body),
		PlainText:       plain,
		PlainExcerpt:    excerpt,
		FrontmatterJSON: fmJSON,
		Links:           links,
		AssetRefs:       assets,
	}
}

func extractAssetFromDest(dest string, add func(source, logicalPath, hash string)) {
	m := assetRefRE.FindStringSubmatch(dest)
	if len(m) == 3 && strings.HasPrefix(m[2], m[1]) {
		add("markdown_body", m[0], m[2])
	}
}

func scanWikiLinks(seg string, fullSrc []byte, segStart int, targetCount map[string]int, links *[]ExtractedLink) {
	matches := wikiLinkRE.FindAllStringSubmatchIndex(seg, -1)
	if len(matches) == 0 {
		return
	}
	// Check raw source window when text spans inline formatting or escapes.
	for _, idx := range matches {
		if idx[0] > 0 && seg[idx[0]-1] == '\\' {
			continue
		}
		matchStart := segStart + idx[0]
		if matchStart > 0 && fullSrc[matchStart-1] == '\\' {
			continue
		}
		target := seg[idx[2]:idx[3]]
		var anchor *string
		if idx[4] >= 0 && idx[5] >= 0 {
			a := strings.TrimSpace(seg[idx[4]:idx[5]])
			if a != "" {
				anchor = &a
			}
		}
		var alias *string
		if idx[6] >= 0 && idx[7] >= 0 {
			al := strings.TrimSpace(seg[idx[6]:idx[7]])
			if al != "" {
				alias = &al
			}
		}
		snippetStart := max(0, matchStart-60)
		snippetEnd := min(len(fullSrc), segStart+idx[1]+60)
		snippet := truncateRunes(collapseWhitespace(string(fullSrc[snippetStart:snippetEnd])), 280)

		isEmbed := (idx[0] > 0 && seg[idx[0]-1] == '!') || (matchStart > 0 && fullSrc[matchStart-1] == '!')
		occ := targetCount[target]
		targetCount[target] = occ + 1
		*links = append(*links, ExtractedLink{
			TargetNodeID:    target,
			DisplayAlias:    alias,
			HeadingAnchor:   anchor,
			ContextSnippet:  snippet,
			OccurrenceIndex: occ,
			IsEmbed:         isEmbed,
		})
	}
}

func splitFrontmatter(md string) (string, string) {
	if !strings.HasPrefix(md, "---\n") {
		return "", md
	}
	rest := md[4:]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx >= 0 {
		return rest[:endIdx], rest[endIdx+5:]
	}
	if strings.HasSuffix(rest, "\n---") {
		return rest[:len(rest)-4], ""
	}
	// Unclosed frontmatter: leave raw text untouched.
	return "", md
}

func parseSimpleFrontmatter(fm string) json.RawMessage {
	if strings.TrimSpace(fm) == "" {
		return json.RawMessage(`{}`)
	}
	out := make(map[string]any)
	for _, line := range strings.Split(fm, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key != "" && val != "" {
			out[key] = strings.Trim(val, `"'`)
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func collapseWhitespace(s string) string {
	var b bytes.Buffer
	lastSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
