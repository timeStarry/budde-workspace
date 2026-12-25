package revision

import (
	"strings"
	"testing"
)

func TestUnifiedDiff(t *testing.T) {
	if got := UnifiedDiff("a\nb\n", "a\nb\n"); got != "" {
		t.Fatalf("expected empty diff, got %q", got)
	}
	diff := UnifiedDiff("line1\nline2\nline3\n", "line1\nline2-mod\nline3\nline4\n")
	for _, want := range []string{"@@ -", "-line2", "+line2-mod", "+line4", " line1"} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff missing %q:\n%s", want, diff)
		}
	}
}
