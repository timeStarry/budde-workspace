package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/config"
)

const (
	MaxSandboxTokenTTL = 15 * time.Minute
	MaxOIDCStateTTL    = 10 * time.Minute
)

var (
	ErrInvalidRenderToken = errors.New("invalid or expired sandbox render token")
	ErrInvalidOIDCState   = errors.New("invalid or expired OIDC state cookie")
)

// KeyRing holds domain-separated HMAC subkeys and a multi-KEK ring for envelope encryption.
type KeyRing struct {
	csrfKey        []byte
	sandboxKey     []byte
	shareCookieKey []byte
	signedAssetKey []byte
	oidcStateKey   []byte
	activeKEKID    string
	keks           map[string][]byte // kek_id -> 32-byte key
	Ephemeral      bool
}

// NewOpaqueToken generates a 256-bit CSPRNG URL-safe opaque token.
func NewOpaqueToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// SHA256Hex returns the lowercase SHA-256 hex digest of raw.
func SHA256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// LoadKeyRing loads BUDDE_MASTER_KEY / BUDDE_MASTER_KEY_FILE and derives domain-separated subkeys.
// Supports either a single key ("<base64>") or a versioned ring ("v1:<b64>,v2:<b64>").
// On Profile A dev deployments without a configured key, an ephemeral random key is generated.
// Profile B/C fail closed if no master key is supplied.
func LoadKeyRing(profile config.Profile, masterKeyEnv, masterKeyFile string) (*KeyRing, error) {
	raw := strings.TrimSpace(masterKeyEnv)
	if raw == "" && strings.TrimSpace(masterKeyFile) != "" {
		b, err := os.ReadFile(strings.TrimSpace(masterKeyFile))
		if err != nil {
			return nil, fmt.Errorf("read BUDDE_MASTER_KEY_FILE: %w", err)
		}
		raw = strings.TrimSpace(string(b))
	}
	if raw == "" {
		if profile == config.ProfileB || profile == config.ProfileC {
			return nil, fmt.Errorf("BUDDE_MASTER_KEY or BUDDE_MASTER_KEY_FILE is required in %s", profile)
		}
		master := make([]byte, 32)
		if _, err := rand.Read(master); err != nil {
			return nil, err
		}
		kr := NewKeyRingFromBytes(master)
		kr.Ephemeral = true
		return kr, nil
	}

	keks := make(map[string][]byte)
	var activeID string
	var primaryMaster []byte

	if strings.Contains(raw, ":") {
		for _, part := range strings.Split(raw, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			idPart, valPart, ok := strings.Cut(p, ":")
			idPart = strings.TrimSpace(idPart)
			valPart = strings.TrimSpace(valPart)
			if !ok || idPart == "" || valPart == "" {
				return nil, fmt.Errorf("invalid BUDDE_MASTER_KEY ring entry")
			}
			keyBytes := normalizeKey32(valPart)
			keks[idPart] = keyBytes
			if primaryMaster == nil {
				primaryMaster = keyBytes
			}
			activeID = idPart
		}
	} else {
		keyBytes := normalizeKey32(raw)
		keks["v1"] = keyBytes
		activeID = "v1"
		primaryMaster = keyBytes
	}

	if len(keks) == 0 || activeID == "" {
		return nil, errors.New("BUDDE_MASTER_KEY contains no usable keys")
	}

	return &KeyRing{
		csrfKey:        deriveSubkey(primaryMaster, "budde:v1:csrf"),
		sandboxKey:     deriveSubkey(primaryMaster, "budde:v1:sandbox-render"),
		shareCookieKey: deriveSubkey(primaryMaster, "budde:v1:share-cookie"),
		signedAssetKey: deriveSubkey(primaryMaster, "budde:v1:signed-asset"),
		oidcStateKey:   deriveSubkey(primaryMaster, "budde:v1:oidc-state"),
		activeKEKID:    activeID,
		keks:           keks,
	}, nil
}

func normalizeKey32(raw string) []byte {
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err == nil && len(decoded) == 32 {
		return decoded
	}
	if err == nil && len(decoded) > 32 {
		sum := sha256.Sum256(decoded)
		return sum[:]
	}
	if len(raw) == 32 {
		return []byte(raw)
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// NewKeyRingFromBytes creates a KeyRing directly from raw key material (for tests).
func NewKeyRingFromBytes(master []byte) *KeyRing {
	k := make([]byte, 32)
	if len(master) == 32 {
		copy(k, master)
	} else {
		sum := sha256.Sum256(master)
		copy(k, sum[:])
	}
	return &KeyRing{
		csrfKey:        deriveSubkey(k, "budde:v1:csrf"),
		sandboxKey:     deriveSubkey(k, "budde:v1:sandbox-render"),
		shareCookieKey: deriveSubkey(k, "budde:v1:share-cookie"),
		signedAssetKey: deriveSubkey(k, "budde:v1:signed-asset"),
		oidcStateKey:   deriveSubkey(k, "budde:v1:oidc-state"),
		activeKEKID:    "v1",
		keks:           map[string][]byte{"v1": k},
	}
}

// AddKEK registers an additional KEK in the keyring (e.g. for online key rotation).
func (k *KeyRing) AddKEK(kekID string, raw []byte, setActive bool) error {
	if kekID == "" || len(kekID) > 64 {
		return errors.New("invalid kek_id length")
	}
	key := make([]byte, 32)
	if len(raw) == 32 {
		copy(key, raw)
	} else {
		sum := sha256.Sum256(raw)
		copy(key, sum[:])
	}
	if k.keks == nil {
		k.keks = make(map[string][]byte)
	}
	k.keks[kekID] = key
	if setActive {
		k.activeKEKID = kekID
	}
	return nil
}

// ActiveKEKID returns the current KEK identifier used for new envelope encryptions.
func (k *KeyRing) ActiveKEKID() string {
	return k.activeKEKID
}

func deriveSubkey(master []byte, purpose string) []byte {
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

// CSRFToken computes a stateless HMAC-SHA256 CSRF token bound to sessionID.
func (k *KeyRing) CSRFToken(sessionID string) string {
	mac := hmac.New(sha256.New, k.csrfKey)
	_, _ = mac.Write([]byte(sessionID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyCSRFToken verifies a supplied CSRF token against sessionID in constant time.
func (k *KeyRing) VerifyCSRFToken(sessionID, supplied string) bool {
	if sessionID == "" || supplied == "" {
		return false
	}
	expected := k.CSRFToken(sessionID)
	return hmac.Equal([]byte(expected), []byte(supplied))
}

// ShareAuthCSRF returns a short-lived stateless CSRF token bound to a share key.
func (k *KeyRing) ShareAuthCSRF(shareKey string, hourBucket int64) string {
	mac := hmac.New(sha256.New, k.shareCookieKey)
	_, _ = mac.Write([]byte(fmt.Sprintf("csrf:%s:%d", shareKey, hourBucket)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyShareAuthCSRF accepts the current or previous hour bucket.
func (k *KeyRing) VerifyShareAuthCSRF(shareKey, supplied string) bool {
	if shareKey == "" || supplied == "" {
		return false
	}
	nowBucket := time.Now().UTC().Unix() / 3600
	if hmac.Equal([]byte(k.ShareAuthCSRF(shareKey, nowBucket)), []byte(supplied)) {
		return true
	}
	return hmac.Equal([]byte(k.ShareAuthCSRF(shareKey, nowBucket-1)), []byte(supplied))
}

// SignShareCookie creates a Host-Only share access cookie value bound to passwordVersion and expiry.
func (k *KeyRing) SignShareCookie(shareID string, passwordVersion int, exp int64) string {
	payload := fmt.Sprintf("%s.%d.%d", shareID, passwordVersion, exp)
	mac := hmac.New(sha256.New, k.shareCookieKey)
	_, _ = mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyShareCookie validates signature, shareID, passwordVersion, and expiration in constant time.
func (k *KeyRing) VerifyShareCookie(shareID string, expectedPWVersion int, token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 4 {
		return false
	}
	tokShareID, pwStr, expStr, sig := parts[0], parts[1], parts[2], parts[3]
	if tokShareID != shareID {
		return false
	}
	pwv, err := strconv.Atoi(pwStr)
	if err != nil || pwv != expectedPWVersion {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().UTC().Unix() >= exp {
		return false
	}
	payload := fmt.Sprintf("%s.%d.%d", shareID, pwv, exp)
	mac := hmac.New(sha256.New, k.shareCookieKey)
	_, _ = mac.Write([]byte(payload))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expectedSig), []byte(sig))
}

// SignDeliveryAsset signs a short-lived internal asset download URL for PublishTarget delivery.
func (k *KeyRing) SignDeliveryAsset(blobID, deliveryID string, exp int64) string {
	payload := fmt.Sprintf("asset:%s:%s:%d", blobID, deliveryID, exp)
	mac := hmac.New(sha256.New, k.signedAssetKey)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifyDeliveryAsset validates signature and expiration for a signed delivery asset URL.
func (k *KeyRing) VerifyDeliveryAsset(blobID, deliveryID string, exp int64, sig string) bool {
	if blobID == "" || deliveryID == "" || sig == "" {
		return false
	}
	if time.Now().UTC().Unix() >= exp {
		return false
	}
	expected := k.SignDeliveryAsset(blobID, deliveryID, exp)
	return hmac.Equal([]byte(expected), []byte(sig))
}

// SandboxRenderClaims carries signed claims for the isolated cookie-less sandbox listener.
type SandboxRenderClaims struct {
	Aud             string `json:"aud"` // "workspace_preview" or "public_share"
	SessionID       string `json:"sid,omitempty"`
	ShareID         string `json:"shid,omitempty"`
	PasswordVersion int    `json:"pv,omitempty"`
	SpaceID         string `json:"spc"`
	NodeID          string `json:"nid"`
	BundleID        string `json:"bid"`
	Revision        int    `json:"rev"`
	ExpectedHost    string `json:"hst"`
	Exp             int64  `json:"exp"`
}

// SignRenderToken encodes and signs SandboxRenderClaims with HMAC-SHA256.
func (k *KeyRing) SignRenderToken(claims SandboxRenderClaims) (string, error) {
	if claims.Aud == "" || claims.SpaceID == "" || claims.NodeID == "" || claims.BundleID == "" {
		return "", errors.New("incomplete sandbox render claims")
	}
	maxExp := time.Now().UTC().Add(MaxSandboxTokenTTL).Unix()
	if claims.Exp == 0 || claims.Exp > maxExp {
		claims.Exp = maxExp
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payloadEnc := base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, k.sandboxKey)
	_, _ = mac.Write([]byte(payloadEnc))
	sigEnc := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payloadEnc + "." + sigEnc, nil
}

// VerifyRenderToken verifies signature and expiration of a sandbox render token.
func (k *KeyRing) VerifyRenderToken(token string) (SandboxRenderClaims, error) {
	payloadEnc, sigEnc, ok := strings.Cut(token, ".")
	if !ok || payloadEnc == "" || sigEnc == "" {
		return SandboxRenderClaims{}, ErrInvalidRenderToken
	}
	mac := hmac.New(sha256.New, k.sandboxKey)
	_, _ = mac.Write([]byte(payloadEnc))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expectedSig), []byte(sigEnc)) {
		return SandboxRenderClaims{}, ErrInvalidRenderToken
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadEnc)
	if err != nil {
		return SandboxRenderClaims{}, ErrInvalidRenderToken
	}
	var claims SandboxRenderClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return SandboxRenderClaims{}, ErrInvalidRenderToken
	}
	if time.Now().UTC().Unix() >= claims.Exp {
		return SandboxRenderClaims{}, ErrInvalidRenderToken
	}
	return claims, nil
}

// OIDCStateClaims stores transient OIDC authorization-code + PKCE state in an HMAC-signed cookie.
type OIDCStateClaims struct {
	State    string `json:"st"`
	Nonce    string `json:"nc"`
	Verifier string `json:"vf"`
	ReturnTo string `json:"rt,omitempty"`
	Exp      int64  `json:"exp"`
}

// SignOIDCState encodes and signs OIDCStateClaims using the domain-separated OIDC HMAC subkey.
func (k *KeyRing) SignOIDCState(claims OIDCStateClaims) (string, error) {
	if claims.State == "" || claims.Nonce == "" || claims.Verifier == "" || claims.Exp <= 0 {
		return "", errors.New("incomplete OIDC state claims")
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payloadEnc := base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, k.oidcStateKey)
	_, _ = mac.Write([]byte(payloadEnc))
	sigEnc := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payloadEnc + "." + sigEnc, nil
}

// VerifyOIDCState verifies the HMAC-SHA256 signature and expiration of an OIDC state cookie value.
func (k *KeyRing) VerifyOIDCState(token string) (OIDCStateClaims, error) {
	return k.VerifyOIDCStateAt(token, time.Now().UTC())
}

// VerifyOIDCStateAt verifies the HMAC-SHA256 signature and expiration against a supplied timestamp.
func (k *KeyRing) VerifyOIDCStateAt(token string, now time.Time) (OIDCStateClaims, error) {
	payloadEnc, sigEnc, ok := strings.Cut(token, ".")
	if !ok || payloadEnc == "" || sigEnc == "" {
		return OIDCStateClaims{}, ErrInvalidOIDCState
	}
	mac := hmac.New(sha256.New, k.oidcStateKey)
	_, _ = mac.Write([]byte(payloadEnc))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expectedSig), []byte(sigEnc)) {
		return OIDCStateClaims{}, ErrInvalidOIDCState
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadEnc)
	if err != nil {
		return OIDCStateClaims{}, ErrInvalidOIDCState
	}
	var claims OIDCStateClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return OIDCStateClaims{}, ErrInvalidOIDCState
	}
	if claims.State == "" || claims.Nonce == "" || claims.Verifier == "" || now.UTC().Unix() > claims.Exp {
		return OIDCStateClaims{}, ErrInvalidOIDCState
	}
	return claims, nil
}
