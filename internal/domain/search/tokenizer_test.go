package search

import (
	"slices"
	"strings"
	"testing"
)

func TestTokenizeMixedCJKAndCamelCase(t *testing.T) {
	got := strings.Fields(Tokenize("跨空间移动 CrossSpaceMove HTTP410"))
	wantContains := []string{"跨", "跨空", "空", "空间", "间", "间移", "移", "移动", "动", "crossspacemove", "cross", "space", "move", "http410", "http", "410"}
	for _, w := range wantContains {
		if !slices.Contains(got, w) {
			t.Fatalf("expected token %q in %v", w, got)
		}
	}
}

func TestTokenizeQuery(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"锁", "锁"},
		{"乐观锁", "乐观 观锁"},
		{"CrossSpaceMove", "cross space move"},
		{"SampleToken42", "sample token 42"},
	}
	for _, tc := range cases {
		if got := TokenizeQuery(tc.in); got != tc.want {
			t.Errorf("TokenizeQuery(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
