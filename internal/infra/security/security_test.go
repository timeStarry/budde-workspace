package security

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func TestArgon2idPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("CorrectHorseBatteryStaple!")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	ok, err := VerifyPassword("CorrectHorseBatteryStaple!", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password match, ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("expected mismatch, ok=%v err=%v", ok, err)
	}
}

func TestCSRFLAndSandboxRenderTokens(t *testing.T) {
	kr := NewKeyRingFromBytes([]byte("01234567890123456789012345678901"))
	tok := kr.CSRFToken("sess-1")
	if !kr.VerifyCSRFToken("sess-1", tok) {
		t.Fatal("expected valid csrf token")
	}
	if kr.VerifyCSRFToken("sess-2", tok) {
		t.Fatal("csrf token must not verify for another session")
	}

	rt, err := kr.SignRenderToken(SandboxRenderClaims{
		Aud:          "workspace_preview",
		SessionID:    "sess-1",
		SpaceID:      "spc-1",
		NodeID:       "nid-1",
		BundleID:     "bid-1",
		Revision:     1,
		ExpectedHost: "127.0.0.1:8082",
		Exp:          time.Now().UTC().Add(5 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("sign render token: %v", err)
	}
	claims, err := kr.VerifyRenderToken(rt)
	if err != nil || claims.NodeID != "nid-1" {
		t.Fatalf("verify render token failed: %+v err=%v", claims, err)
	}

	now := time.Now().UTC()
	oidcTok, err := kr.SignOIDCState(OIDCStateClaims{
		State:    "state-abc",
		Nonce:    "nonce-xyz",
		Verifier: "verifier-1234567890",
		ReturnTo: "/oauth/authorize?client_id=c1",
		Exp:      now.Add(MaxOIDCStateTTL).Unix(),
	})
	if err != nil {
		t.Fatalf("sign oidc state: %v", err)
	}
	oidcClaims, err := kr.VerifyOIDCStateAt(oidcTok, now.Add(5*time.Minute))
	if err != nil || oidcClaims.State != "state-abc" || oidcClaims.ReturnTo != "/oauth/authorize?client_id=c1" {
		t.Fatalf("verify oidc state failed: %+v err=%v", oidcClaims, err)
	}
	if _, err := kr.VerifyOIDCStateAt(oidcTok, now.Add(11*time.Minute)); err == nil {
		t.Fatal("expected expired OIDC state token to fail verification")
	}
	if _, err := kr.VerifyOIDCStateAt(oidcTok+"tamper", now); err == nil {
		t.Fatal("expected tampered OIDC state token to fail verification")
	}
	otherKR := NewKeyRingFromBytes([]byte("different-key-012345678901234567"))
	if _, err := otherKR.VerifyOIDCStateAt(oidcTok, now); err == nil {
		t.Fatal("expected OIDC state token signed by different keyring to fail verification")
	}
}

func TestDetectAndValidateMedia_BlocksDisguisedHTML(t *testing.T) {
	if _, err := DetectAndValidateMedia("photo.png", []byte("<script>alert(1)</script>")); err == nil {
		t.Fatal("expected disguised HTML to be rejected")
	}
	if _, err := DetectAndValidateMedia("doc.html", []byte("<h1>hi</h1>")); err == nil {
		t.Fatal("expected .html upload to be rejected as ordinary media")
	}
	pngHeader := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	m, err := DetectAndValidateMedia("ok.png", pngHeader)
	if err != nil || m.MIME != "image/png" || m.Ext != "png" {
		t.Fatalf("expected image/png, got %+v err=%v", m, err)
	}
}

func TestStripJPEGEXIF(t *testing.T) {
	var buf bytes.Buffer
	buf.Write([]byte{0xff, 0xd8}) // SOI
	// APP1 EXIF segment
	exifPayload := []byte("Exif\x00\x00GPSDATA123")
	buf.Write([]byte{0xff, 0xe1})
	_ = binary.Write(&buf, binary.BigEndian, uint16(len(exifPayload)+2))
	buf.Write(exifPayload)
	// SOS + dummy scan data + EOI
	buf.Write([]byte{0xff, 0xda, 0x00, 0x08, 0x01, 0x02, 0x03, 0xff, 0xd9})

	cleaned := StripEXIF("image/jpeg", buf.Bytes())
	if bytes.Contains(cleaned, []byte("GPSDATA123")) {
		t.Fatal("expected EXIF payload to be stripped")
	}
	if len(cleaned) >= buf.Len() {
		t.Fatal("expected stripped JPEG to be smaller")
	}
}

func makeZip(t *testing.T, fn func(*zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fn(zw)
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestArtifactZip_SecurityGuardsAndEntryResolution(t *testing.T) {
	// 1. Zip Slip rejected
	zSlip := makeZip(t, func(zw *zip.Writer) {
		w, _ := zw.Create("../evil.js")
		_, _ = w.Write([]byte("alert(1)"))
	})
	if _, err := ValidateAndExtractArtifactZip(zSlip, ""); err == nil {
		t.Fatal("expected zip slip rejection")
	}

	// 2. Symlink rejected
	zSym := makeZip(t, func(zw *zip.Writer) {
		hdr := &zip.FileHeader{Name: "link.html"}
		hdr.SetMode(fs.ModeSymlink | 0o777)
		w, _ := zw.CreateHeader(hdr)
		_, _ = w.Write([]byte("/etc/hosts"))
	})
	if _, err := ValidateAndExtractArtifactZip(zSym, ""); err == nil {
		t.Fatal("expected symlink rejection")
	}

	// 3. Disallowed extension (.php) rejected with ERR_ARTIFACT_DISALLOWED_FILE_TYPE
	zPHP := makeZip(t, func(zw *zip.Writer) {
		w, _ := zw.Create("index.html")
		_, _ = w.Write([]byte("<h1>ok</h1>"))
		w2, _ := zw.Create("shell.php")
		_, _ = w2.Write([]byte("<?php echo 1; ?>"))
	})
	_, err := ValidateAndExtractArtifactZip(zPHP, "")
	if ae, ok := errs.AsAppError(err); !ok || ae.Code != errs.ErrArtifactDisallowedFileType {
		t.Fatalf("expected ERR_ARTIFACT_DISALLOWED_FILE_TYPE, got %v", err)
	}

	// 4. Zip Bomb (> 100:1 ratio and > 10 MiB uncompressed) rejected
	zBomb := makeZip(t, func(zw *zip.Writer) {
		w, _ := zw.Create("index.html")
		_, _ = w.Write([]byte("<h1>ok</h1>"))
		w2, _ := zw.Create("big.txt")
		chunk := bytes.Repeat([]byte("A"), 1024*1024)
		for range 12 {
			_, _ = w2.Write(chunk)
		}
	})
	if _, err := ValidateAndExtractArtifactZip(zBomb, ""); err == nil {
		t.Fatal("expected zip bomb rejection")
	}

	// 5. Ambiguous multiple root HTML returns candidates
	zAmb := makeZip(t, func(zw *zip.Writer) {
		w1, _ := zw.Create("dist/report.html")
		_, _ = w1.Write([]byte("<h1>report</h1>"))
		w2, _ := zw.Create("dist/slides.html")
		_, _ = w2.Write([]byte("<h1>slides</h1>"))
	})
	parsed, err := ValidateAndExtractArtifactZip(zAmb, "")
	if err != nil {
		t.Fatalf("unexpected error for ambiguous zip: %v", err)
	}
	if parsed.EntryPath != "" || len(parsed.CandidateEntries) != 2 {
		t.Fatalf("expected 2 candidates after stripping wrapper dir, got entry=%q cands=%v", parsed.EntryPath, parsed.CandidateEntries)
	}

	// 6. Explicit entry selection resolves cleanly
	parsed2, err := ValidateAndExtractArtifactZip(zAmb, "slides.html")
	if err != nil || parsed2.EntryPath != "slides.html" {
		t.Fatalf("expected resolved slides.html, got entry=%q err=%v", parsed2.EntryPath, err)
	}

	// 7. Single-wrapper auto strip + index.html
	zOk := makeZip(t, func(zw *zip.Writer) {
		w1, _ := zw.Create("app/index.html")
		_, _ = w1.Write([]byte("<h1>app</h1>"))
		w2, _ := zw.Create("app/js/main.js")
		_, _ = w2.Write([]byte("console.log(1)"))
		w3, _ := zw.Create("__MACOSX/._index.html")
		_, _ = w3.Write([]byte("junk"))
	})
	okParsed, err := ValidateAndExtractArtifactZip(zOk, "")
	if err != nil || okParsed.EntryPath != "index.html" || len(okParsed.Entries) != 2 {
		t.Fatalf("unexpected valid zip result: entry=%q len=%d err=%v", okParsed.EntryPath, len(okParsed.Entries), err)
	}

	// 8. ValidateCleanRelativePath blocks encoded traversal
	if _, err := ValidateCleanRelativePath("a/%2e%2e/b"); err == nil {
		t.Fatal("expected encoded traversal rejection")
	}
	if got, err := ValidateCleanRelativePath("assets/app.js"); err != nil || got != "assets/app.js" {
		t.Fatalf("expected clean path assets/app.js, got %q err=%v", got, err)
	}
	_ = strings.TrimSpace
}
