package secret

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	EncryptionModeNone           = "none"
	EncryptionModeE2EEPassphrase = "e2ee_passphrase"

	MaxSecretValueBytes     = 64 * 1024
	MaxSealedCiphertextSize = 4 * 1024 * 1024
	MinPBKDF2Iterations     = 600000
	MaxPBKDF2Iterations     = 5000000
)

var (
	slugRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,94}[a-z0-9]$`)
	handleRe = regexp.MustCompile(`\{\{secret:([a-z0-9][a-z0-9._-]{0,95})\}\}`)
)

var allowedKinds = map[string]bool{
	"api_key":      true,
	"bearer_token": true,
	"password":     true,
	"ssh_key":      true,
	"env_pair":     true,
	"custom":       true,
}

var allowedSlots = map[string]bool{
	"header":    true,
	"body_json": true,
}

// AgentPolicy controls zero-exposure Agent proxy permissions for a workspace secret.
type AgentPolicy struct {
	AllowAgentUse   bool     `json:"allow_agent_use"`
	AllowedHosts    []string `json:"allowed_hosts"`
	AllowedSlots    []string `json:"allowed_slots"`
	RequireApproval bool     `json:"require_approval"`
}

// SealedPayload holds the client-side WebCrypto AES-256-GCM envelope for an E2EE sealed note.
// The server stores this verbatim and never sees the passphrase or plaintext.
type SealedPayload struct {
	Version       int    `json:"v"`
	Alg           string `json:"alg"`
	KDF           string `json:"kdf"`
	Iterations    int    `json:"iterations"`
	SealedRev     int    `json:"sealed_rev,omitempty"`
	SaltB64       string `json:"salt_b64"`
	NonceB64      string `json:"nonce_b64"`
	CiphertextB64 string `json:"ciphertext_b64"`
	Hint          string `json:"hint,omitempty"`
}

// NormalizeSlug trims and lowercases a secret slug and validates its canonical format.
func NormalizeSlug(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !slugRe.MatchString(s) {
		return "", errs.New(errs.ErrValidationFailed, "secret slug must be 2..96 lowercase letters, digits, '.', '_' or '-' starting/ending with alphanumeric")
	}
	return s, nil
}

// ValidateKind checks whether kind is a supported secret_kind.
func ValidateKind(kind string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		return "api_key", nil
	}
	if !allowedKinds[k] {
		return "", errs.New(errs.ErrValidationFailed, "unsupported secret_kind: "+kind)
	}
	return k, nil
}

// NormalizeAndValidatePolicy validates and normalizes an AgentPolicy.
func NormalizeAndValidatePolicy(in AgentPolicy) (AgentPolicy, error) {
	out := AgentPolicy{
		AllowAgentUse:   in.AllowAgentUse,
		AllowedHosts:    make([]string, 0, len(in.AllowedHosts)),
		AllowedSlots:    make([]string, 0, len(in.AllowedSlots)),
		RequireApproval: in.RequireApproval,
	}

	seenHost := make(map[string]bool, len(in.AllowedHosts))
	for _, rawHost := range in.AllowedHosts {
		h := strings.ToLower(strings.TrimSpace(rawHost))
		if h == "" {
			continue
		}
		if err := validateHostPattern(h); err != nil {
			return AgentPolicy{}, err
		}
		if !seenHost[h] {
			seenHost[h] = true
			out.AllowedHosts = append(out.AllowedHosts, h)
		}
	}
	if len(out.AllowedHosts) > 64 {
		return AgentPolicy{}, errs.New(errs.ErrValidationFailed, "allowed_hosts cannot exceed 64 entries")
	}

	seenSlot := make(map[string]bool, len(in.AllowedSlots))
	for _, rawSlot := range in.AllowedSlots {
		sl := strings.ToLower(strings.TrimSpace(rawSlot))
		if sl == "" {
			continue
		}
		if !allowedSlots[sl] {
			return AgentPolicy{}, errs.New(errs.ErrValidationFailed, "unsupported allowed_slot (must be header or body_json): "+rawSlot)
		}
		if !seenSlot[sl] {
			seenSlot[sl] = true
			out.AllowedSlots = append(out.AllowedSlots, sl)
		}
	}
	if len(out.AllowedSlots) == 0 {
		out.AllowedSlots = []string{"header"}
	}
	if out.AllowAgentUse && len(out.AllowedHosts) == 0 {
		return AgentPolicy{}, errs.New(errs.ErrValidationFailed, "allowed_hosts must contain at least one explicit hostname when allow_agent_use is enabled")
	}
	return out, nil
}

func validateHostPattern(h string) error {
	if h == "*" || h == "*.*" || strings.ContainsAny(h, " \t\r\n/:?#@\\") {
		return errs.New(errs.ErrValidationFailed, "invalid allowed_hosts pattern: "+h)
	}
	if strings.HasPrefix(h, "*.") {
		rest := h[2:]
		if rest == "" || strings.Contains(rest, "*") || !strings.Contains(rest, ".") {
			return errs.New(errs.ErrValidationFailed, "wildcard allowed_hosts pattern must be *.domain.tld: "+h)
		}
		if strings.HasPrefix(rest, ".") || strings.HasSuffix(rest, ".") || strings.Contains(rest, "..") {
			return errs.New(errs.ErrValidationFailed, "invalid wildcard allowed_hosts pattern: "+h)
		}
		return nil
	}
	if strings.Contains(h, "*") {
		return errs.New(errs.ErrValidationFailed, "wildcards are only permitted as a leading '*.': "+h)
	}
	if strings.HasPrefix(h, ".") || strings.HasSuffix(h, ".") || strings.Contains(h, "..") {
		return errs.New(errs.ErrValidationFailed, "invalid allowed_hosts hostname: "+h)
	}
	if ip := net.ParseIP(h); ip != nil {
		return nil
	}
	return nil
}

// HostMatchesAllowlist checks if targetHost matches at least one explicit entry in allowed.
func HostMatchesAllowlist(targetHost string, allowed []string) bool {
	host := strings.ToLower(strings.TrimSpace(targetHost))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false
	}
	for _, pat := range allowed {
		p := strings.ToLower(strings.TrimSpace(pat))
		p = strings.TrimSuffix(p, ".")
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "*.") {
			suffix := p[1:] // ".example.com"
			if len(host) > len(suffix) && strings.HasSuffix(host, suffix) {
				return true
			}
			continue
		}
		if host == p {
			return true
		}
	}
	return false
}

// AllowsSlot returns true if slot ("header" or "body_json") is permitted by p.
func (p AgentPolicy) AllowsSlot(slot string) bool {
	for _, s := range p.AllowedSlots {
		if s == slot {
			return true
		}
	}
	return false
}

// ExtractHandles extracts deduplicated secret slugs referenced via {{secret:<slug>}}.
func ExtractHandles(text string) []string {
	matches := handleRe.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		slug := m[1]
		if !seen[slug] {
			seen[slug] = true
			out = append(out, slug)
		}
	}
	return out
}

// MaskHandles replaces all {{secret:<slug>}} handles with safe redacted markers for egress channels.
func MaskHandles(text string) string {
	return handleRe.ReplaceAllString(text, "[REDACTED:secret:$1]")
}

// ReplaceHandles substitutes all {{secret:<slug>}} occurrences in text using resolved values.
// Returns an error if any referenced slug is missing from values.
func ReplaceHandles(text string, values map[string]string) (string, error) {
	var missing string
	replaced := handleRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := handleRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		v, ok := values[sub[1]]
		if !ok {
			if missing == "" {
				missing = sub[1]
			}
			return match
		}
		return v
	})
	if missing != "" {
		return "", errs.New(errs.ErrNotFound, "referenced secret not found: "+missing)
	}
	return replaced, nil
}

type redactTarget struct {
	needle []byte
	marker []byte
}

// RedactSecrets scrubs raw, URL-encoded, Base64, and JSON-escaped representations of all injected
// secret values from outbound proxy responses so an echo endpoint cannot exfiltrate credentials.
func RedactSecrets(input []byte, secretsBySlug map[string]string) ([]byte, int) {
	if len(input) == 0 || len(secretsBySlug) == 0 {
		return input, 0
	}
	seenNeedle := make(map[string]bool)
	targets := make([]redactTarget, 0, len(secretsBySlug)*6)

	addVariant := func(variant string, marker []byte) {
		if len(variant) < 4 || seenNeedle[variant] {
			return
		}
		seenNeedle[variant] = true
		targets = append(targets, redactTarget{needle: []byte(variant), marker: marker})
	}

	// Process slugs in deterministic order.
	slugs := make([]string, 0, len(secretsBySlug))
	for slug := range secretsBySlug {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)

	for _, slug := range slugs {
		val := secretsBySlug[slug]
		if len(val) < 4 {
			continue
		}
		marker := []byte(fmt.Sprintf("[REDACTED:secret:%s]", slug))
		rawBytes := []byte(val)
		addVariant(val, marker)
		addVariant(url.QueryEscape(val), marker)
		addVariant(url.PathEscape(val), marker)
		addVariant(base64.StdEncoding.EncodeToString(rawBytes), marker)
		addVariant(base64.RawStdEncoding.EncodeToString(rawBytes), marker)
		addVariant(base64.URLEncoding.EncodeToString(rawBytes), marker)
		addVariant(base64.RawURLEncoding.EncodeToString(rawBytes), marker)
		if jsonEncoded, err := json.Marshal(val); err == nil && len(jsonEncoded) >= 2 {
			inner := string(jsonEncoded[1 : len(jsonEncoded)-1])
			addVariant(inner, marker)
		}
	}

	// Longest needle first so overlapping variants redact cleanly without leaving fragments.
	sort.Slice(targets, func(i, j int) bool {
		if len(targets[i].needle) != len(targets[j].needle) {
			return len(targets[i].needle) > len(targets[j].needle)
		}
		return bytes.Compare(targets[i].needle, targets[j].needle) < 0
	})

	out := input
	total := 0
	for _, t := range targets {
		c := bytes.Count(out, t.needle)
		if c > 0 {
			out = bytes.ReplaceAll(out, t.needle, t.marker)
			total += c
		}
	}
	return out, total
}

// ValidateSealedPayload verifies the structure and cryptographic parameters of a client-encrypted note envelope.
func ValidateSealedPayload(p SealedPayload) error {
	if p.Version != 1 {
		return errs.New(errs.ErrValidationFailed, "sealed payload version must be 1")
	}
	if p.Alg != "AES-256-GCM" {
		return errs.New(errs.ErrValidationFailed, "sealed payload alg must be AES-256-GCM")
	}
	if p.KDF != "PBKDF2-SHA256" {
		return errs.New(errs.ErrValidationFailed, "sealed payload kdf must be PBKDF2-SHA256")
	}
	if p.Iterations < MinPBKDF2Iterations || p.Iterations > MaxPBKDF2Iterations {
		return errs.New(errs.ErrValidationFailed, fmt.Sprintf("sealed payload iterations must be %d..%d", MinPBKDF2Iterations, MaxPBKDF2Iterations))
	}
	if p.SealedRev < 0 {
		return errs.New(errs.ErrValidationFailed, "sealed payload sealed_rev must be >= 0")
	}
	salt, err := base64.StdEncoding.DecodeString(strings.TrimSpace(p.SaltB64))
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return errs.New(errs.ErrValidationFailed, "sealed payload salt_b64 must decode to 16..64 bytes")
	}
	nonce, err := base64.StdEncoding.DecodeString(strings.TrimSpace(p.NonceB64))
	if err != nil || len(nonce) != 12 {
		return errs.New(errs.ErrValidationFailed, "sealed payload nonce_b64 must decode to 12 bytes")
	}
	ct, err := base64.StdEncoding.DecodeString(strings.TrimSpace(p.CiphertextB64))
	if err != nil || len(ct) < 16 || len(ct) > MaxSealedCiphertextSize {
		return errs.New(errs.ErrValidationFailed, "sealed payload ciphertext_b64 is invalid or exceeds 4 MiB")
	}
	if len([]rune(strings.TrimSpace(p.Hint))) > 120 {
		return errs.New(errs.ErrValidationFailed, "sealed payload hint must be <= 120 characters")
	}
	return nil
}
