package config

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateOriginIsolation asserts that app, share, and sandbox origins satisfy
// anti-cookie-tossing isolation rules (no parent/child domain overlaps, HTTPS on B/C).
func ValidateOriginIsolation(profile Profile, appOrigin, shareOrigin, sandboxOrigin string) error {
	return ValidateOriginIsolationWithShareSandbox(profile, appOrigin, shareOrigin, sandboxOrigin, "")
}

// ValidateOriginIsolationWithShareSandbox additionally validates an optional dedicated
// public-share sandbox origin (BUDDE_SHARE_SANDBOX_PUBLIC_ORIGIN) against app and share origins.
func ValidateOriginIsolationWithShareSandbox(profile Profile, appOrigin, shareOrigin, sandboxOrigin, shareSandboxOrigin string) error {
	appURL, err := parseOrigin("BUDDE_APP_PUBLIC_ORIGIN", appOrigin)
	if err != nil {
		return err
	}
	if profile == ProfileB || profile == ProfileC {
		if appURL.Scheme != "https" {
			return fmt.Errorf("BUDDE_APP_PUBLIC_ORIGIN must use https:// in %s", profile)
		}
	}

	appHost := normalizeHost(appURL.Hostname())

	var shareURL *url.URL
	var shareHost string
	if strings.TrimSpace(shareOrigin) != "" {
		shareURL, err = parseOrigin("BUDDE_SHARE_PUBLIC_ORIGIN", shareOrigin)
		if err != nil {
			return err
		}
		if (profile == ProfileB || profile == ProfileC) && shareURL.Scheme != "https" {
			return fmt.Errorf("BUDDE_SHARE_PUBLIC_ORIGIN must use https:// in %s", profile)
		}
		shareHost = normalizeHost(shareURL.Hostname())
		if err := assertPairIsolated(profile, "app", appURL, appHost, "share", shareURL, shareHost); err != nil {
			return err
		}
	}

	if strings.TrimSpace(sandboxOrigin) != "" {
		sbxURL, err := parseOrigin("BUDDE_SANDBOX_PUBLIC_ORIGIN", sandboxOrigin)
		if err != nil {
			return err
		}
		if (profile == ProfileB || profile == ProfileC) && sbxURL.Scheme != "https" {
			return fmt.Errorf("BUDDE_SANDBOX_PUBLIC_ORIGIN must use https:// in %s", profile)
		}
		sbxBase := normalizeHost(sbxURL.Hostname())
		if err := assertPairIsolated(profile, "app", appURL, appHost, "sandbox", sbxURL, sbxBase); err != nil {
			return err
		}
		if shareURL != nil {
			if err := assertPairIsolated(profile, "share", shareURL, shareHost, "sandbox", sbxURL, sbxBase); err != nil {
				return err
			}
		}
	}

	if strings.TrimSpace(shareSandboxOrigin) != "" {
		shareSbxURL, err := parseOrigin("BUDDE_SHARE_SANDBOX_PUBLIC_ORIGIN", shareSandboxOrigin)
		if err != nil {
			return err
		}
		if (profile == ProfileB || profile == ProfileC) && shareSbxURL.Scheme != "https" {
			return fmt.Errorf("BUDDE_SHARE_SANDBOX_PUBLIC_ORIGIN must use https:// in %s", profile)
		}
		shareSbxBase := normalizeHost(shareSbxURL.Hostname())
		if err := assertPairIsolated(profile, "app", appURL, appHost, "share_sandbox", shareSbxURL, shareSbxBase); err != nil {
			return err
		}
		if shareURL != nil {
			if err := assertPairIsolated(profile, "share", shareURL, shareHost, "share_sandbox", shareSbxURL, shareSbxBase); err != nil {
				return err
			}
		}
	}
	return nil
}

func assertPairIsolated(profile Profile, nameA string, urlA *url.URL, hostA, nameB string, urlB *url.URL, hostB string) error {
	// Loopback Profile A allows distinct ports on localhost/127.0.0.1 (different browser origins)
	// or wildcard *.sandbox.localhost while rejecting same scheme+host+port.
	if profile == ProfileA && isLoopbackHost(hostA) && isLoopbackHost(hostB) {
		if urlA.Scheme == urlB.Scheme && urlA.Port() == urlB.Port() && hostA == hostB {
			return fmt.Errorf("%s origin must differ from %s origin (same host and port)", nameB, nameA)
		}
		return nil
	}
	if hostsOverlap(hostA, hostB) {
		return fmt.Errorf("%s host %q must not equal or be parent/child of %s host %q", nameB, hostB, nameA, hostA)
	}
	return nil
}

func isLoopbackHost(h string) bool {
	return h == "127.0.0.1" || h == "localhost" || strings.HasSuffix(h, ".localhost")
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
