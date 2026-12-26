package workspace

import (
	"strings"
	"testing"
)

func TestValidateDocType(t *testing.T) {
	if got, err := ValidateDocType(""); err != nil || got != "document" {
		t.Fatalf("empty doc_type = (%q, %v), want (document, nil)", got, err)
	}
	for _, dt := range []string{"document", "note", "spec", "journal", "artifact_page"} {
		if got, err := ValidateDocType(strings.ToUpper(dt)); err != nil || got != dt {
			t.Fatalf("ValidateDocType(%q) = (%q, %v)", dt, got, err)
		}
	}
	if _, err := ValidateDocType("kanban_board"); err == nil {
		t.Fatal("expected error for invalid doc_type")
	}
}

func TestValidateCover(t *testing.T) {
	cv, sha, err := ValidateCover(&DocumentCover{Type: "gradient", Preset: "ocean", PositionY: 120})
	if err != nil || cv == nil || cv.Preset != "ocean" || cv.PositionY != 100 || sha != "" {
		t.Fatalf("gradient cover failed: cv=%+v sha=%q err=%v", cv, sha, err)
	}
	validSHA := strings.Repeat("ab", 32)
	ref := "assets/ab/" + validSHA + ".png"
	cv2, sha2, err := ValidateCover(&DocumentCover{Type: "asset", AssetRef: ref})
	if err != nil || cv2 == nil || cv2.PositionY != 50 || sha2 != validSHA {
		t.Fatalf("asset cover failed: cv=%+v sha=%q err=%v", cv2, sha2, err)
	}
	if _, _, err := ValidateCover(&DocumentCover{Type: "gradient", Preset: "neon-rainbow"}); err == nil {
		t.Fatal("expected invalid gradient error")
	}
	if _, _, err := ValidateCover(&DocumentCover{Type: "asset", AssetRef: "https://evil.example/x.png"}); err == nil {
		t.Fatal("expected invalid asset_ref error")
	}
}

func TestValidateMeta(t *testing.T) {
	b, err := ValidateMeta(map[string]any{"status": "draft"})
	if err != nil || string(b) != `{"status":"draft"}` {
		t.Fatalf("ValidateMeta failed: %q %v", b, err)
	}
	big := map[string]any{"blob": strings.Repeat("x", MaxDocMetaBytes+1)}
	if _, err := ValidateMeta(big); err == nil {
		t.Fatal("expected 16 KiB limit error")
	}
}
