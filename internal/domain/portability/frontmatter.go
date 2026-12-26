package portability

import (
	"bytes"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DocumentFrontmatter is the portable YAML Frontmatter schema for exported/mirrored Markdown nodes.
type DocumentFrontmatter struct {
	BuddeID   string         `yaml:"budde_id"`
	SpaceSlug string         `yaml:"space_slug,omitempty"`
	DocType   string         `yaml:"doc_type,omitempty"`
	Title     string         `yaml:"title"`
	Slug      string         `yaml:"slug,omitempty"`
	Icon      any            `yaml:"icon,omitempty"`
	Cover     any            `yaml:"cover,omitempty"`
	Meta      map[string]any `yaml:"meta,omitempty"`
	ParentID  string         `yaml:"parent_id,omitempty"`
	SortOrder string         `yaml:"sort_order,omitempty"`
	Tags      []string       `yaml:"tags,omitempty"`
	Revision  int            `yaml:"revision,omitempty"`
	CreatedAt time.Time      `yaml:"created_at,omitempty"`
	UpdatedAt time.Time      `yaml:"updated_at,omitempty"`
}

// MarshalMarkdownWithFrontmatter prepends deterministic YAML frontmatter to body.
func MarshalMarkdownWithFrontmatter(fm DocumentFrontmatter, body string) ([]byte, error) {
	fmBytes, err := yaml.Marshal(fm)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(fmBytes)
	buf.WriteString("---\n\n")
	buf.WriteString(strings.TrimLeft(body, "\r\n"))
	if !strings.HasSuffix(body, "\n") {
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// ParseMarkdownFrontmatter splits optional leading YAML frontmatter from Markdown body.
func ParseMarkdownFrontmatter(raw []byte) (DocumentFrontmatter, string, bool) {
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return DocumentFrontmatter{}, s, false
	}
	rest := s[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - 4
		} else {
			return DocumentFrontmatter{}, s, false
		}
	}
	fmPart := rest[:end]
	bodyStart := end + 5
	if bodyStart > len(rest) {
		bodyStart = len(rest)
	}
	body := strings.TrimLeft(rest[bodyStart:], "\n")
	var fm DocumentFrontmatter
	if err := yaml.Unmarshal([]byte(fmPart), &fm); err != nil {
		return DocumentFrontmatter{}, s, false
	}
	return fm, body, true
}
