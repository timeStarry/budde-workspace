package portability

import (
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// TreeNodeInput carries metadata needed to map a workspace tree into deterministic paths.
type TreeNodeInput struct {
	ID          string
	ParentID    *string
	NodeKind    string // "markdown" | "html_artifact"
	BundleKind  string // "single_file" | "multi_file"
	Slug        string
	Title       string
	HasChildren bool
	CreatedAt   time.Time
}

// MappedNodePath holds the canonical relative key(s) produced for a node.
type MappedNodePath struct {
	NodeID       string
	MainKey      string // e.g. space/dir/doc.md or space/dir/index.md or space/app.html
	MetaKey      string // for html_artifact sidecar metadata
	BundlePrefix string // for multi_file html_artifact _bundle/
	FoldedDeep   bool
}

var (
	illegalSegCharsRE = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	multiDashRE       = regexp.MustCompile(`-{2,}`)
	reservedNames     = map[string]bool{
		"index": true, "assets": true, "_bundle": true, "_deep": true, "_space": true,
		"con": true, "prn": true, "aux": true, "nul": true,
		"com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true,
		"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
	}
)

// SanitizeSegment normalizes a filename segment (NFC, illegal chars, 48 runes / 120 UTF-8 bytes, reserved names).
func SanitizeSegment(raw, fallbackID string) string {
	s := norm.NFC.String(strings.TrimSpace(raw))
	s = illegalSegCharsRE.ReplaceAllString(s, "-")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || r == '/' || r == '\\' {
			b.WriteByte('-')
		} else {
			b.WriteRune(r)
		}
	}
	s = strings.TrimSpace(multiDashRE.ReplaceAllString(b.String(), "-"))
	s = strings.Trim(s, ". -")
	if s == "" {
		s = "doc-" + idLast6(fallbackID)
	}
	// Truncate to <= 48 runes and <= 120 UTF-8 bytes.
	s = truncateSegment(s, 48, 120)
	s = strings.Trim(s, ". -")
	if s == "" {
		s = "doc-" + idLast6(fallbackID)
	}
	if reservedNames[strings.ToLower(s)] {
		s = s + "--" + idLast6(fallbackID)
	}
	return s
}

func truncateSegment(s string, maxRunes, maxBytes int) string {
	var out strings.Builder
	runes := 0
	for _, r := range s {
		rl := utf8.RuneLen(r)
		if runes+1 > maxRunes || out.Len()+rl > maxBytes {
			break
		}
		out.WriteRune(r)
		runes++
	}
	return out.String()
}

func idLast6(ulid string) string {
	l := strings.ToLower(strings.TrimSpace(ulid))
	if len(l) >= 6 {
		return l[len(l)-6:]
	}
	return l
}

func idLast8(ulid string) string {
	l := strings.ToLower(strings.TrimSpace(ulid))
	if len(l) >= 8 {
		return l[len(l)-8:]
	}
	return l
}

// MapSpaceTree deterministically computes canonical_leaf_or_index paths with collision
// resolution and path budget folding (<space>/_deep/<id8>/<slug>[/index].md).
// maxPathChars is typically 200 (local_fs runes) or 900 (s3 UTF-8 bytes).
func MapSpaceTree(spaceSlug string, nodes []TreeNodeInput, maxPathChars int, measureUTF8Bytes bool) map[string]MappedNodePath {
	if maxPathChars <= 0 {
		maxPathChars = 200
	}
	byID := make(map[string]TreeNodeInput, len(nodes))
	children := make(map[string][]TreeNodeInput)
	for _, n := range nodes {
		byID[n.ID] = n
		pid := ""
		if n.ParentID != nil {
			pid = *n.ParentID
		}
		children[pid] = append(children[pid], n)
	}

	// Assign collision-free segment names per sibling group sorted by (CreatedAt ASC, ID ASC).
	segName := make(map[string]string, len(nodes))
	for _, list := range children {
		sort.Slice(list, func(i, j int) bool {
			if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
				return list[i].CreatedAt.Before(list[j].CreatedAt)
			}
			return list[i].ID < list[j].ID
		})
		used := make(map[string]bool, len(list))
		for _, n := range list {
			base := n.Slug
			if strings.TrimSpace(base) == "" {
				base = n.Title
			}
			cand := SanitizeSegment(base, n.ID)
			key := strings.ToLower(cand)
			if used[key] {
				cand = SanitizeSegment(truncateSegment(cand, 38, 96)+"--"+idLast6(n.ID), n.ID)
				key = strings.ToLower(cand)
			}
			used[key] = true
			segName[n.ID] = cand
		}
	}

	result := make(map[string]MappedNodePath, len(nodes))
	safeSpace := SanitizeSegment(spaceSlug, "space")

	var walk func(parentID, parentDir string)
	walk = func(parentID, parentDir string) {
		for _, n := range children[parentID] {
			seg := segName[n.ID]
			hasKids := n.HasChildren || len(children[n.ID]) > 0
			isBranch := hasKids || (n.NodeKind == "html_artifact" && n.BundleKind == "multi_file")

			var mp MappedNodePath
			mp.NodeID = n.ID

			dir := path.Join(parentDir, seg)
			if n.NodeKind == "html_artifact" {
				if isBranch {
					mp.MainKey = path.Join(dir, "index.html")
					mp.MetaKey = path.Join(dir, "_artifact.meta.yaml")
					if n.BundleKind == "multi_file" {
						mp.BundlePrefix = path.Join(dir, "_bundle")
					}
				} else {
					mp.MainKey = path.Join(parentDir, seg+".html")
					mp.MetaKey = path.Join(parentDir, seg+".meta.yaml")
				}
			} else {
				if isBranch {
					mp.MainKey = path.Join(dir, "index.md")
				} else {
					mp.MainKey = path.Join(parentDir, seg+".md")
				}
			}

			length := utf8.RuneCountInString(mp.MainKey)
			if measureUTF8Bytes {
				length = len(mp.MainKey)
			}
			if length > maxPathChars {
				mp.FoldedDeep = true
				deepBase := path.Join(safeSpace, "_deep", idLast8(n.ID))
				if n.NodeKind == "html_artifact" {
					if isBranch {
						mp.MainKey = path.Join(deepBase, seg, "index.html")
						mp.MetaKey = path.Join(deepBase, seg, "_artifact.meta.yaml")
						if n.BundleKind == "multi_file" {
							mp.BundlePrefix = path.Join(deepBase, seg, "_bundle")
						}
					} else {
						mp.MainKey = path.Join(deepBase, seg+".html")
						mp.MetaKey = path.Join(deepBase, seg+".meta.yaml")
					}
				} else {
					if isBranch {
						mp.MainKey = path.Join(deepBase, seg, "index.md")
					} else {
						mp.MainKey = path.Join(deepBase, seg+".md")
					}
				}
			}

			result[n.ID] = mp
			if len(children[n.ID]) > 0 {
				nextDir := dir
				if mp.FoldedDeep {
					nextDir = path.Join(safeSpace, "_deep", idLast8(n.ID), seg)
				}
				walk(n.ID, nextDir)
			}
		}
	}

	walk("", safeSpace)
	return result
}
