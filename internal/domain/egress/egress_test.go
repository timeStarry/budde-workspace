package egress

import (
	"strings"
	"testing"
)

func TestSanitizePublicMarkdown(t *testing.T) {
	raw := "---\ntitle: Secret\ntags: [internal]\n---\n\n# Public Heading\n\nSee [[01JFQ8X2K9M4N5P6Q7R8S9T0TV|Private Doc]], [[01JFQ8X2K9M4N5P6Q7R8S9T0TW]], [[01JFQ8X2K9M4N5P6Q7R8S9T0TX#secret-section]], and [[01JFQ8X2K9M4N5P6Q7R8S9T0TY#sec|Private Alias]].\n\n![img](assets/ab/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.png)\n\n![[01JART00000000000000000001|display=card,height=520]]\n![[01JART00000000000000000002#hidden-anchor|display=card]]\n\n<script>alert('xss')</script>\n\n```md\n~~~\n[[01JFQ8X2K9M4N5P6Q7R8S9T0TV]]\n```\n"
	allowed := map[string]bool{"01JART00000000000000000001": true}
	sanitized, embeds := SanitizePublicMarkdown(raw, "AbCd1234EfGh", allowed)

	if strings.Contains(sanitized, "title: Secret") {
		t.Fatal("frontmatter should be stripped")
	}
	for _, leak := range []string{"Private Doc", "01JFQ8X2K9M4N5P6Q7R8S9T0TW", "01JFQ8X2K9M4N5P6Q7R8S9T0TX", "secret-section", "Private Alias", "hidden-anchor"} {
		if strings.Contains(sanitized, leak) {
			t.Fatalf("internal WikiLink metadata leaked: %q", leak)
		}
	}
	if !strings.Contains(sanitized, "[关联文档]") {
		t.Fatal("expected deterministic [关联文档] replacement")
	}
	if !strings.Contains(sanitized, "/s/AbCd1234EfGh/assets/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.png") {
		t.Fatal("expected rewritten share asset URL")
	}
	if len(embeds) != 1 || embeds[0].NodeID != "01JART00000000000000000001" || embeds[0].Height != 520 {
		t.Fatalf("unexpected embeds: %+v", embeds)
	}
	if strings.Contains(sanitized, "01JART00000000000000000002") {
		t.Fatal("unallowed embedded artifact must be stripped")
	}
	if !strings.Contains(sanitized, "```md\n~~~\n[[01JFQ8X2K9M4N5P6Q7R8S9T0TV]]") {
		t.Fatal("fenced code blocks must be preserved intact")
	}

	rendered, toc, err := RenderPublicHTML(sanitized)
	if err != nil {
		t.Fatalf("RenderPublicHTML failed: %v", err)
	}
	if strings.Contains(rendered, "<script>") {
		t.Fatal("raw HTML <script> must not render unescaped")
	}
	if len(toc) != 1 || toc[0].Text != "Public Heading" {
		t.Fatalf("unexpected TOC: %+v", toc)
	}
}

func TestValidateCustomHeadersAndSlug(t *testing.T) {
	if err := ValidateCustomSlug("my-public-doc"); err != nil {
		t.Fatalf("valid slug failed: %v", err)
	}
	for _, bad := range []string{"ab", "bad--slug", "admin", "api", "UPPER"} {
		if err := ValidateCustomSlug(bad); err == nil {
			t.Errorf("expected slug %q to fail", bad)
		}
	}
	if err := ValidateCustomHeaders(map[string]string{"X-Custom": "ok"}); err != nil {
		t.Fatalf("valid header failed: %v", err)
	}
	for _, bad := range []map[string]string{
		{"Host": "evil.com"},
		{"Authorization": "Bearer x"},
		{"X-Budde-Signature-256": "fake"},
		{"Proxy-Authorization": "x"},
		{"X-Inject": "a\r\nX-Evil: 1"},
	} {
		if err := ValidateCustomHeaders(bad); err == nil {
			t.Errorf("expected header %v to be rejected", bad)
		}
	}
}
