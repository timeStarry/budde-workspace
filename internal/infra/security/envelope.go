package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

const (
	envelopeVersion  byte = 0x01
	envelopeNonceLen      = 12
	envelopeDEKLen        = 32
	envelopeTagLen        = 16
	wrappedDEKLen         = envelopeDEKLen + envelopeTagLen // 48B
)

var ErrInvalidEnvelope = errors.New("invalid or corrupted encrypted envelope")

// EnvelopeAAD constructs the mandatory AAD binding table, entity ID, and column name.
func EnvelopeAAD(tableName, entityID, columnName string) []byte {
	return []byte(fmt.Sprintf("budde:v1:%s:%s:%s", tableName, entityID, columnName))
}

// EncryptEnvelope seals plaintext using AAD-bound AES-256-GCM envelope encryption.
// Format: [1B version=0x01][1B kek_id_len][NB kek_id][12B wrap_nonce][48B wrapped_dek+tag][12B data_nonce][MB ciphertext+tag]
func (k *KeyRing) EncryptEnvelope(tableName, entityID, columnName string, plaintext []byte) ([]byte, error) {
	kekID := k.activeKEKID
	kek, ok := k.keks[kekID]
	if !ok || len(kek) != 32 {
		return nil, errors.New("active KEK unavailable")
	}
	if len(kekID) == 0 || len(kekID) > 255 {
		return nil, errors.New("invalid kek_id length")
	}
	aad := EnvelopeAAD(tableName, entityID, columnName)

	dek := make([]byte, envelopeDEKLen)
	if _, err := rand.Read(dek); err != nil {
		return nil, err
	}
	wrapNonce := make([]byte, envelopeNonceLen)
	if _, err := rand.Read(wrapNonce); err != nil {
		return nil, err
	}
	dataNonce := make([]byte, envelopeNonceLen)
	if _, err := rand.Read(dataNonce); err != nil {
		return nil, err
	}

	kekBlock, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	kekGCM, err := cipher.NewGCM(kekBlock)
	if err != nil {
		return nil, err
	}
	wrappedDEK := kekGCM.Seal(nil, wrapNonce, dek, aad)

	dekBlock, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	dekGCM, err := cipher.NewGCM(dekBlock)
	if err != nil {
		return nil, err
	}
	ciphertext := dekGCM.Seal(nil, dataNonce, plaintext, aad)

	out := make([]byte, 0, 2+len(kekID)+envelopeNonceLen+len(wrappedDEK)+envelopeNonceLen+len(ciphertext))
	out = append(out, envelopeVersion, byte(len(kekID)))
	out = append(out, []byte(kekID)...)
	out = append(out, wrapNonce...)
	out = append(out, wrappedDEK...)
	out = append(out, dataNonce...)
	out = append(out, ciphertext...)
	return out, nil
}

// DecryptEnvelope verifies AAD and decrypts an envelope produced by EncryptEnvelope.
func (k *KeyRing) DecryptEnvelope(tableName, entityID, columnName string, blob []byte) ([]byte, error) {
	kekID, wrapNonce, wrappedDEK, dataNonce, ciphertext, err := parseEnvelope(blob)
	if err != nil {
		return nil, err
	}
	kek, ok := k.keks[kekID]
	if !ok || len(kek) != 32 {
		return nil, fmt.Errorf("%w: unknown kek_id %q", ErrInvalidEnvelope, kekID)
	}
	aad := EnvelopeAAD(tableName, entityID, columnName)

	kekBlock, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	kekGCM, err := cipher.NewGCM(kekBlock)
	if err != nil {
		return nil, err
	}
	dek, err := kekGCM.Open(nil, wrapNonce, wrappedDEK, aad)
	if err != nil {
		return nil, fmt.Errorf("%w: unwrap failed", ErrInvalidEnvelope)
	}

	dekBlock, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	dekGCM, err := cipher.NewGCM(dekBlock)
	if err != nil {
		return nil, err
	}
	plaintext, err := dekGCM.Open(nil, dataNonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("%w: payload decryption failed", ErrInvalidEnvelope)
	}
	return plaintext, nil
}

// EnvelopeKEKID extracts the KEK identifier stored in an envelope header.
func EnvelopeKEKID(blob []byte) (string, error) {
	kekID, _, _, _, _, err := parseEnvelope(blob)
	return kekID, err
}

// RewrapEnvelope re-wraps the DEK from fromKEK to toKEK without modifying data ciphertext or AAD.
func (k *KeyRing) RewrapEnvelope(tableName, entityID, columnName, fromKEK, toKEK string, blob []byte) ([]byte, bool, error) {
	kekID, wrapNonce, wrappedDEK, dataNonce, ciphertext, err := parseEnvelope(blob)
	if err != nil {
		return nil, false, err
	}
	if fromKEK != "" && kekID != fromKEK {
		return blob, false, nil
	}
	if kekID == toKEK {
		return blob, false, nil
	}
	oldKey, ok := k.keks[kekID]
	if !ok {
		return nil, false, fmt.Errorf("%w: source kek %q missing", ErrInvalidEnvelope, kekID)
	}
	newKey, ok := k.keks[toKEK]
	if !ok {
		return nil, false, fmt.Errorf("%w: target kek %q missing", ErrInvalidEnvelope, toKEK)
	}
	aad := EnvelopeAAD(tableName, entityID, columnName)

	oldBlock, err := aes.NewCipher(oldKey)
	if err != nil {
		return nil, false, err
	}
	oldGCM, err := cipher.NewGCM(oldBlock)
	if err != nil {
		return nil, false, err
	}
	dek, err := oldGCM.Open(nil, wrapNonce, wrappedDEK, aad)
	if err != nil {
		return nil, false, fmt.Errorf("%w: unwrap failed", ErrInvalidEnvelope)
	}

	newWrapNonce := make([]byte, envelopeNonceLen)
	if _, err := rand.Read(newWrapNonce); err != nil {
		return nil, false, err
	}
	newBlock, err := aes.NewCipher(newKey)
	if err != nil {
		return nil, false, err
	}
	newGCM, err := cipher.NewGCM(newBlock)
	if err != nil {
		return nil, false, err
	}
	newWrapped := newGCM.Seal(nil, newWrapNonce, dek, aad)

	out := make([]byte, 0, 2+len(toKEK)+envelopeNonceLen+len(newWrapped)+envelopeNonceLen+len(ciphertext))
	out = append(out, envelopeVersion, byte(len(toKEK)))
	out = append(out, []byte(toKEK)...)
	out = append(out, newWrapNonce...)
	out = append(out, newWrapped...)
	out = append(out, dataNonce...)
	out = append(out, ciphertext...)
	return out, true, nil
}

func parseEnvelope(blob []byte) (kekID string, wrapNonce, wrappedDEK, dataNonce, ciphertext []byte, err error) {
	if len(blob) < 2 || blob[0] != envelopeVersion {
		return "", nil, nil, nil, nil, ErrInvalidEnvelope
	}
	idLen := int(blob[1])
	minLen := 2 + idLen + envelopeNonceLen + wrappedDEKLen + envelopeNonceLen + envelopeTagLen
	if idLen == 0 || len(blob) < minLen {
		return "", nil, nil, nil, nil, ErrInvalidEnvelope
	}
	pos := 2
	kekID = string(blob[pos : pos+idLen])
	pos += idLen
	wrapNonce = blob[pos : pos+envelopeNonceLen]
	pos += envelopeNonceLen
	wrappedDEK = blob[pos : pos+wrappedDEKLen]
	pos += wrappedDEKLen
	dataNonce = blob[pos : pos+envelopeNonceLen]
	pos += envelopeNonceLen
	ciphertext = blob[pos:]
	return kekID, wrapNonce, wrappedDEK, dataNonce, ciphertext, nil
}
