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
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/config"
)

const MaxSandboxTokenTTL = 15 * time.Minute

var ErrInvalidRenderToken = errors.New("invalid or expired sandbox render token")

// KeyRing holds domain-separated HMAC subkeys derived from the deployment master key.
type KeyRing struct {
	csrfKey    []byte
	sandboxKey []byte
	Ephemeral  bool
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
	var master []byte
	ephemeral := false
	if raw == "" {
		if profile == config.ProfileB || profile == config.ProfileC {
			return nil, fmt.Errorf("BUDDE_MASTER_KEY or BUDDE_MASTER_KEY_FILE is required in %s", profile)
		}
		master = make([]byte, 32)
		if _, err := rand.Read(master); err != nil {
			return nil, err
		}
		ephemeral = true
	} else {
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err == nil && len(decoded) >= 32 {
			master = decoded
		} else if len(raw) >= 32 {
			master = []byte(raw)
		} else {
			sum := sha256.Sum256([]byte(raw))
			master = sum[:]
		}
	}
	return &KeyRing{
		csrfKey:    deriveSubkey(master, "budde:v1:csrf"),
		sandboxKey: deriveSubkey(master, "budde:v1:sandbox-render"),
		Ephemeral:  ephemeral,
	}, nil
}

// NewKeyRingFromBytes creates a KeyRing directly from raw key material (for tests).
func NewKeyRingFromBytes(master []byte) *KeyRing {
	return &KeyRing{
		csrfKey:    deriveSubkey(master, "budde:v1:csrf"),
		sandboxKey: deriveSubkey(master, "budde:v1:sandbox-render"),
	}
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

// SandboxRenderClaims carries signed claims for the isolated cookie-less sandbox listener.
type SandboxRenderClaims struct {
	Aud          string `json:"aud"` // "workspace_preview" or "public_share"
	SessionID    string `json:"sid"`
	SpaceID      string `json:"spc"`
	NodeID       string `json:"nid"`
	BundleID     string `json:"bid"`
	Revision     int    `json:"rev"`
	ExpectedHost string `json:"hst"`
	Exp          int64  `json:"exp"`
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
