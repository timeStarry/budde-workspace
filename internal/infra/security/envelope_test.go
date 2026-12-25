package security

import (
	"bytes"
	"testing"
)

func TestEnvelopeEncryptDecryptAndAADBinding(t *testing.T) {
	kr := NewKeyRingFromBytes([]byte("test-master-key-material-32bytes"))
	secret := []byte("whsec_super_secret_signing_key")

	blob, err := kr.EncryptEnvelope("publish_targets", "01JTARGET00000000000000001", "signing_secret_enc", secret)
	if err != nil {
		t.Fatalf("EncryptEnvelope failed: %v", err)
	}
	got, err := kr.DecryptEnvelope("publish_targets", "01JTARGET00000000000000001", "signing_secret_enc", blob)
	if err != nil {
		t.Fatalf("DecryptEnvelope failed: %v", err)
	}
	if !bytes.Equal(got, secret) {
		t.Fatalf("decrypted mismatch: got %q", got)
	}

	// Cross-row or cross-column AAD swap must fail.
	if _, err := kr.DecryptEnvelope("publish_targets", "01JTARGET00000000000000002", "signing_secret_enc", blob); err == nil {
		t.Fatal("expected AAD mismatch failure on swapped entity_id")
	}
	if _, err := kr.DecryptEnvelope("publish_targets", "01JTARGET00000000000000001", "bearer_token_enc", blob); err == nil {
		t.Fatal("expected AAD mismatch failure on swapped column")
	}
	if _, err := kr.DecryptEnvelope("sync_targets", "01JTARGET00000000000000001", "signing_secret_enc", blob); err == nil {
		t.Fatal("expected AAD mismatch failure on swapped table")
	}
}

func TestEnvelopeRewrapKeyRotation(t *testing.T) {
	kr := NewKeyRingFromBytes([]byte("old-kek-material-000000000000001"))
	secret := []byte(`{"endpoint":"https://s3.example.com","access_key":"abc"}`)

	blob, err := kr.EncryptEnvelope("sync_targets", "01JSYNC0000000000000000001", "driver_config_encrypted", secret)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if err := kr.AddKEK("v2", []byte("new-kek-material-000000000000002"), true); err != nil {
		t.Fatalf("AddKEK: %v", err)
	}
	rewrapped, changed, err := kr.RewrapEnvelope("sync_targets", "01JSYNC0000000000000000001", "driver_config_encrypted", "v1", "v2", blob)
	if err != nil || !changed {
		t.Fatalf("rewrap failed: changed=%v err=%v", changed, err)
	}
	kid, _ := EnvelopeKEKID(rewrapped)
	if kid != "v2" {
		t.Fatalf("expected kek_id v2, got %q", kid)
	}
	got, err := kr.DecryptEnvelope("sync_targets", "01JSYNC0000000000000000001", "driver_config_encrypted", rewrapped)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("decrypt after rewrap failed: got=%q err=%v", got, err)
	}
}
