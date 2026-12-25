package search

import (
	"strings"
	"unicode"
)

// Tokenize converts mixed CJK + Latin/code text into space-delimited lowercase tokens
// suitable for PostgreSQL to_tsvector('simple', ...) / to_tsquery('simple', ...).
// Uses zero-dictionary CJK Unigram+Bigram plus CamelCase/snake_case splitting so
// CGO_ENABLED=0 binaries remain well within the <= 80 MiB idle RSS budget.
func Tokenize(input string) string {
	var tokens []string
	var latin []rune
	var cjk []rune

	flushLatin := func() {
		if len(latin) == 0 {
			return
		}
		raw := string(latin)
		lower := strings.ToLower(raw)
		tokens = append(tokens, lower)
		parts := splitCamelOrIdentifier(latin)
		if len(parts) > 1 {
			for _, p := range parts {
				if p != lower {
					tokens = append(tokens, p)
				}
			}
		}
		latin = latin[:0]
	}

	flushCJK := func() {
		if len(cjk) == 0 {
			return
		}
		for i := range cjk {
			tokens = append(tokens, string(cjk[i:i+1]))
			if i+1 < len(cjk) {
				tokens = append(tokens, string(cjk[i:i+2]))
			}
		}
		cjk = cjk[:0]
	}

	for _, r := range input {
		switch {
		case isCJKRune(r):
			flushLatin()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			latin = append(latin, r)
		default:
			flushCJK()
			flushLatin()
		}
	}
	flushCJK()
	flushLatin()
	return strings.Join(tokens, " ")
}

func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

func splitCamelOrIdentifier(runes []rune) []string {
	var parts []string
	start := 0
	for i := 1; i < len(runes); i++ {
		prev := runes[i-1]
		curr := runes[i]
		isBoundary := (unicode.IsLower(prev) && unicode.IsUpper(curr)) ||
			(unicode.IsLetter(prev) && unicode.IsDigit(curr)) ||
			(unicode.IsDigit(prev) && unicode.IsLetter(curr))
		if isBoundary {
			parts = append(parts, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	parts = append(parts, strings.ToLower(string(runes[start:])))
	return parts
}
