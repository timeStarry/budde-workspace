package egress

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

var (
	customSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}[a-z0-9]$`)
	targetSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

	reservedSlugs = map[string]bool{
		"admin": true, "api": true, "auth": true, "assets": true, "healthz": true,
		"internal": true, "login": true, "logout": true, "mcp": true, "metrics": true,
		"raw": true, "readyz": true, "robots": true, "share": true, "static": true,
		"system": true, "www": true,
	}

	reservedHeaders = map[string]bool{
		"host":              true,
		"content-length":    true,
		"authorization":     true,
		"transfer-encoding": true,
		"connection":        true,
		"cookie":            true,
		"set-cookie":        true,
		"te":                true,
		"upgrade":           true,
		"keep-alive":        true,
	}

	validHeaderNameRE = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

// ValidateCustomSlug verifies public share custom slug rules (no '--', no reserved names).
func ValidateCustomSlug(slug string) error {
	s := strings.TrimSpace(slug)
	if s == "" {
		return nil
	}
	if !customSlugRE.MatchString(s) || strings.Contains(s, "--") {
		return errs.New(errs.ErrValidationFailed, "custom_slug must be 4-64 lowercase alphanumeric/hyphen chars without consecutive hyphens")
	}
	if reservedSlugs[s] {
		return errs.New(errs.ErrValidationFailed, "custom_slug is reserved")
	}
	return nil
}

// ValidateTargetSlug verifies a publish target slug.
func ValidateTargetSlug(slug string) error {
	s := strings.ToLower(strings.TrimSpace(slug))
	if !targetSlugRE.MatchString(s) || strings.Contains(s, "--") {
		return errs.New(errs.ErrValidationFailed, "publish target slug must be 3-64 lowercase alphanumeric/hyphen chars")
	}
	return nil
}

// ValidateCustomHeaders enforces the reserved header blocklist, CRLF protection, and size cap.
func ValidateCustomHeaders(headers map[string]string) error {
	if len(headers) > 10 {
		return errs.New(errs.ErrValidationFailed, "custom_headers cannot exceed 10 entries")
	}
	totalBytes := 0
	for k, v := range headers {
		name := strings.TrimSpace(k)
		if name == "" || !validHeaderNameRE.MatchString(name) {
			return errs.New(errs.ErrValidationFailed, fmt.Sprintf("invalid custom header name: %q", k))
		}
		lower := strings.ToLower(name)
		if reservedHeaders[lower] || strings.HasPrefix(lower, "proxy-") || strings.HasPrefix(lower, "x-budde-") {
			return errs.New(errs.ErrValidationFailed, fmt.Sprintf("custom header %q is reserved and forbidden", name))
		}
		if hasControlOrCRLF(k) || hasControlOrCRLF(v) {
			return errs.New(errs.ErrValidationFailed, "custom header contains forbidden control or CRLF characters")
		}
		totalBytes += len(name) + len(v)
		if totalBytes > 1024 {
			return errs.New(errs.ErrValidationFailed, "custom_headers total size cannot exceed 1024 bytes")
		}
	}
	return nil
}

// ValidatePublishEndpointURL validates outbound webhook endpoint URLs.
// Profile B/C enforce https:// strictly.
func ValidatePublishEndpointURL(profile, rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" {
		return errs.New(errs.ErrValidationFailed, "endpoint_url must be a valid HTTP/HTTPS URL")
	}
	if u.User != nil {
		return errs.New(errs.ErrValidationFailed, "endpoint_url must not contain embedded user credentials")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return errs.New(errs.ErrValidationFailed, "endpoint_url must use http or https scheme")
	}
	if (profile == "profile_b" || profile == "profile_c") && scheme != "https" {
		return errs.New(errs.ErrValidationFailed, "endpoint_url must use https:// in production profiles")
	}
	return nil
}

// ValidateExternalURL ensures webhook-returned external_url uses strictly http:// or https:// (anti-XSS).
func ValidateExternalURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" {
		return errs.New(errs.ErrValidationFailed, "invalid external_url")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return errs.New(errs.ErrValidationFailed, "external_url must use http or https scheme")
	}
	return nil
}

// MaskSecretFingerprint returns a non-reversible suffix mask like "whsec_****9f2a".
func MaskSecretFingerprint(prefix, secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return prefix + "****"
	}
	return prefix + "****" + s[len(s)-4:]
}

func hasControlOrCRLF(s string) bool {
	for _, r := range s {
		if r == '\r' || r == '\n' || unicode.IsControl(r) {
			return true
		}
	}
	return false
}
