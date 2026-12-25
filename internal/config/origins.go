package config

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateOriginIsolation asserts that app, share, and sandbox origins satisfy
// anti-cookie-tossing isolation rules (no parent/child domain overlaps, HTTPS on B/C).
func ValidateOriginIsolation(profile Profile, appOrigin, shareOrigin, sandboxOrigin string) error {
	appURL, err := parseOrigin("BUDDE_APP_PUBLIC_ORIGIN", appOrigin)
	if err != nil {
		return err
	}
	if profile == ProfileB || profile == ProfileC {
		if appURL.Scheme != "https" {
			return fmt.Errorf("BUDDE_APP_PUBLIC_ORIGIN must use https:// in %s", profile)
		}
	}

	var shareHost string
	if strings.TrimSpace(shareOrigin) != "" {
		shareURL, err := parseOrigin("BUDDE_SHARE_PUBLIC_ORIGIN", shareOrigin)
		if err != nil {
			return err
		}
		if (profile == ProfileB || profile == ProfileC) && shareURL.Scheme != "https" {
			return fmt.Errorf("BUDDE_SHARE_PUBLIC_ORIGIN must use https:// in %s", profile)
		}
		shareHost = normalizeHost(shareURL.Hostname())
	}

	if strings.TrimSpace(sandboxOrigin) != "" {
		sbxURL, err := parseOrigin("BUDDE_SANDBOX_PUBLIC_ORIGIN", sandboxOrigin)
		if err != nil {
			return err
		}
		appHost := normalizeHost(appURL.Hostname())
		sbxBase := normalizeHost(sbxURL.Hostname())

		// Allow loopback dev with distinct ports (e.g. 127.0.0.1:8080 vs 127.0.0.1:8082)
		// or wildcard *.sandbox.localhost while rejecting parent/child overlaps on real domains.
		isLoopbackApp := appHost == "127.0.0.1" || appHost == "localhost"
		isLoopbackSbx := sbxBase == "127.0.0.1" || sbxBase == "localhost"
		if isLoopbackApp && isLoopbackSbx {
			if appURL.Port() == sbxURL.Port() && appURL.Scheme == sbxURL.Scheme {
				return fmt.Errorf("sandbox origin must differ from app origin (same host and port)")
			}
		} else {
			if hostsOverlap(appHost, sbxBase) {
				return fmt.Errorf("sandbox host %q must not equal or be parent/child of app host %q", sbxBase, appHost)
			}
		}
		if shareHost != "" && hostsOverlap(shareHost, sbxBase) {
			return fmt.Errorf("sandbox host %q must not equal or be parent/child of share host %q", sbxBase, shareHost)
		}
	}
	return nil
}

// ResolveCookieSecurity derives cookie prefixes and Secure flag from the public origin scheme.
func ResolveCookieSecurity(publicOrigin string) CookieSecurityConfig {
	u, err := url.Parse(strings.TrimSpace(publicOrigin))
	isHTTPS := err == nil && strings.EqualFold(u.Scheme, "https")
	if isHTTPS {
		return CookieSecurityConfig{
			SessionCookieName: "__Host-budde_session",
			ShareCookiePrefix: "__Secure-budde_share_",
			Secure:            true,
		}
	}
	return CookieSecurityConfig{
		SessionCookieName: "budde_session",
		ShareCookiePrefix: "budde_share_",
		Secure:            false,
	}
}

func parseOrigin(name, raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%s is required", name)
	}
	// Replace leading wildcard host token (*.) temporarily so net/url parses cleanly.
	normalized := strings.Replace(trimmed, "://*", "://wildcard", 1)
	u, err := url.Parse(normalized)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("invalid %s: %q", name, raw)
	}
	if strings.HasPrefix(u.Hostname(), "wildcard.") {
		u.Host = strings.TrimPrefix(u.Host, "wildcard.")
	}
	return u, nil
}

func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimPrefix(h, "*.")
	h = strings.TrimSuffix(h, ".")
	return h
}

func hostsOverlap(a, b string) bool {
	return a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a)
}
