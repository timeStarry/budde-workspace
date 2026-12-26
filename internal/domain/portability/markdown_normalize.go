package portability

import (
	"path"
	"regexp"
	"strings"
)

var (
	wikiTitleRE       = regexp.MustCompile(`\[\[([^\]|#]+)(#[^\]|]*)?(?:\|([^\]]*))?\]\]`)
	ulidLikeRE        = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)
	relImgRE          = regexp.MustCompile(`!\[[^\]]*\]\(([^)]+)\)`)
	relCanonAssetPath = regexp.MustCompile(`(?:\.\./)+assets/([0-9a-fA-F]{2}/[0-9a-fA-F]{64}\.[a-zA-Z0-9]{1,16})`)
)

// NormalizeWikiLinks rewrites [[Title]] or [[source_id#anchor|alias]] links to canonical [[ULID#anchor|alias]] when resolvable.
func NormalizeWikiLinks(md string, resolver map[string]string) (normalized string, broken []string) {
	normalized = wikiTitleRE.ReplaceAllStringFunc(md, func(match string) string {
		sub := wikiTitleRE.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		target := strings.TrimSpace(sub[1])
		anchor := ""
		if len(sub) >= 3 {
			anchor = sub[2]
		}
		alias := ""
		if len(sub) >= 4 {
			alias = strings.TrimSpace(sub[3])
		}
		if ulid, ok := resolver[target]; ok {
			return formatWikiLink(ulid, anchor, alias)
		}
		if ulid, ok := resolver[strings.ToLower(target)]; ok {
			return formatWikiLink(ulid, anchor, alias)
		}
		if ulidLikeRE.MatchString(target) {
			return match
		}
		broken = append(broken, target)
		return match
	})
	return normalized, broken
}

func formatWikiLink(ulid, anchor, alias string) string {
	if alias != "" {
		return "[[" + ulid + anchor + "|" + alias + "]]"
	}
	return "[[" + ulid + anchor + "]]"
}

// NormalizeRelativeAssetPaths strips leading ../ prefixes from canonical Budde asset paths
// (e.g. ../../assets/ab/<sha256>.png -> assets/ab/<sha256>.png) per PRD-06 §3.2.3.
func NormalizeRelativeAssetPaths(md string) string {
	return relCanonAssetPath.ReplaceAllString(md, "assets/$1")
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
