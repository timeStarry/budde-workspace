package portability

import (
	"path"
	"regexp"
	"strings"
)

var (
	wikiTitleRE = regexp.MustCompile(`\[\[([^\]|#]+)(?:#[^\]|]*)?(?:\|([^\]]*))?\]\]`)
	relImgRE    = regexp.MustCompile(`!\[[^\]]*\]\(([^)]+)\)`)
)

// NormalizeWikiLinks rewrites [[Title]] or [[id]] links to canonical [[ULID]] when resolvable.
func NormalizeWikiLinks(md string, resolver map[string]string) (normalized string, broken []string) {
	normalized = wikiTitleRE.ReplaceAllStringFunc(md, func(match string) string {
		sub := wikiTitleRE.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		target := strings.TrimSpace(sub[1])
		alias := ""
		if len(sub) >= 3 {
			alias = strings.TrimSpace(sub[2])
		}
		if ulid, ok := resolver[strings.ToLower(target)]; ok {
			if alias != "" {
				return "[[" + ulid + "|" + alias + "]]"
			}
			return "[[" + ulid + "]]"
		}
		broken = append(broken, target)
		return match
	})
	return normalized, broken
}

// ExtractRelativeAssets returns local non-HTTP image paths referenced inside Markdown.
func ExtractRelativeAssets(md string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, m := range relImgRE.FindAllStringSubmatch(md, -1) {
		if len(m) < 2 {
			continue
		}
		raw := strings.TrimSpace(m[1])
		lower := strings.ToLower(raw)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") {
			continue
		}
		clean := path.Clean(strings.ReplaceAll(raw, "\\", "/"))
		if !seen[clean] {
			seen[clean] = true
			out = append(out, clean)
		}
	}
	return out
}
