package node

import (
	"regexp"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	MaxMarkdownBytes = 2 * 1024 * 1024
	MaxTreeDepth     = 32
)

var (
	nodeSlugRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,126}[a-z0-9])?$`)

	reservedSlugs = map[string]struct{}{
		"assets":    {},
		"_space":    {},
		"_bundle":   {},
		"_artifact": {},
		"index":     {},
		"con":       {},
		"prn":       {},
		"aux":       {},
		"nul":       {},
		"com1":      {}, "com2": {}, "com3": {}, "com4": {}, "com5": {},
		"com6": {}, "com7": {}, "com8": {}, "com9": {},
		"lpt1": {}, "lpt2": {}, "lpt3": {}, "lpt4": {}, "lpt5": {},
		"lpt6": {}, "lpt7": {}, "lpt8": {}, "lpt9": {},
	}
)

// ValidateSlug verifies Node.slug against the PRD-01 §3.1.1 allowlist.
func ValidateSlug(slug string) error {
	if !nodeSlugRE.MatchString(slug) || strings.Contains(slug, "--") {
		return errs.New(errs.ErrValidationFailed, "invalid node slug format")
	}
	if _, reserved := reservedSlugs[slug]; reserved {
		return errs.New(errs.ErrValidationFailed, "node slug is reserved")
	}
	return nil
}

// Slugify derives a safe slug from a title, falling back to doc-<last8lower(ulid)>.
func Slugify(title, ulid string) string {
	lower := strings.ToLower(strings.TrimSpace(title))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ' || r == '/' || r == '.':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 120 {
		slug = strings.TrimRight(slug[:120], "-")
	}
	if slug == "" {
		return fallbackSlug(ulid)
	}
	if err := ValidateSlug(slug); err != nil {
		return fallbackSlug(ulid)
	}
	return slug
}

// DedupeSlug appends -2, -3, ... while staying within the 128-character limit.
func DedupeSlug(base string, exists func(candidate string) bool) string {
	if !exists(base) {
		return base
	}
	for n := 2; n < 10000; n++ {
		suffix := "-" + itoa(n)
		head := base
		if len(head)+len(suffix) > 128 {
			head = strings.TrimRight(head[:128-len(suffix)], "-")
		}
		candidate := head + suffix
		if !exists(candidate) {
			return candidate
		}
	}
	return base + "-x"
}

func fallbackSlug(ulid string) string {
	tail := strings.ToLower(ulid)
	if len(tail) > 8 {
		tail = tail[len(tail)-8:]
	}
	if tail == "" {
		tail = "untitled"
	}
	return "doc-" + tail
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
