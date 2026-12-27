package config

import (
	"fmt"
	"os"
	"strings"
)

// Profile defines the deployment topology profile.
type Profile string

const (
	ProfileA Profile = "profile_a"
	ProfileB Profile = "profile_b"
	ProfileC Profile = "profile_c"
)

// Config holds validated runtime configuration loaded from environment variables.
type Config struct {
	Profile                 Profile
	DatabaseURL             string
	MasterKey               string
	AppListen               string
	ShareListen             string
	SandboxListen           string
	OpsListen               string
	AppPublicOrigin          string
	SharePublicOrigin        string
	SandboxPublicOrigin      string
	ShareSandboxPublicOrigin string
	TrustedProxyCIDRs        []string
	PublishAllowedCIDRs     []string
	SyncAllowedCIDRs        []string
	AllowedLocalSyncRoots   []string
	AllowedLocalImportRoots []string
	BlobRoot                string
	StagingRoot             string
}

// CookieSecurityConfig derives safe cookie attributes for the configured origin scheme.
// Plain-HTTP Profile A drops both the __Host-/__Secure- prefix and the Secure attribute
// to avoid browser rejection loops on localhost/LAN HTTP deployments.
type CookieSecurityConfig struct {
	SessionCookieName string
	ShareCookiePrefix string
	Secure            bool
}

// LoadFromEnv reads configuration from environment variables with safe defaults.
func LoadFromEnv() (Config, error) {
	profile := Profile(envOr("BUDDE_PROFILE", string(ProfileA)))
	shareDefault := ""
	if profile == ProfileA {
		shareDefault = "http://127.0.0.1:8081"
	}
	cfg := Config{
		Profile:                 profile,
		DatabaseURL:             os.Getenv("BUDDE_DATABASE_URL"),
		MasterKey:               os.Getenv("BUDDE_MASTER_KEY"),
		AppListen:               envOr("BUDDE_APP_LISTEN", ":8080"),
		ShareListen:             envOr("BUDDE_SHARE_LISTEN", ":8081"),
		SandboxListen:           envOr("BUDDE_SANDBOX_LISTEN", ":8082"),
		OpsListen:               envOr("BUDDE_OPS_LISTEN", "127.0.0.1:9090"),
		AppPublicOrigin:          envOr("BUDDE_APP_PUBLIC_ORIGIN", "http://127.0.0.1:8080"),
		SharePublicOrigin:        envOr("BUDDE_SHARE_PUBLIC_ORIGIN", shareDefault),
		SandboxPublicOrigin:      envOr("BUDDE_SANDBOX_PUBLIC_ORIGIN", "http://127.0.0.1:8082"),
		ShareSandboxPublicOrigin: strings.TrimSpace(os.Getenv("BUDDE_SHARE_SANDBOX_PUBLIC_ORIGIN")),
		TrustedProxyCIDRs:        splitCSV(os.Getenv("BUDDE_TRUSTED_PROXY_CIDRS")),
		PublishAllowedCIDRs:     splitCSV(os.Getenv("BUDDE_PUBLISH_ALLOWED_CIDRS")),
		SyncAllowedCIDRs:        splitCSV(os.Getenv("BUDDE_SYNC_ALLOWED_CIDRS")),
		AllowedLocalSyncRoots:   splitRoots(os.Getenv("BUDDE_ALLOWED_LOCAL_SYNC_ROOTS")),
		AllowedLocalImportRoots: splitRoots(os.Getenv("BUDDE_ALLOWED_LOCAL_IMPORT_ROOTS")),
		BlobRoot:                envOr("BUDDE_BLOB_ROOT", "./data/blobs"),
		StagingRoot:             envOr("BUDDE_STAGING_ROOT", "./data/staging"),
	}
	switch cfg.Profile {
	case ProfileA, ProfileB, ProfileC:
	default:
		return Config{}, fmt.Errorf("invalid BUDDE_PROFILE: %q", cfg.Profile)
	}
	if err := ValidateOriginIsolationWithShareSandbox(cfg.Profile, cfg.AppPublicOrigin, cfg.SharePublicOrigin, cfg.SandboxPublicOrigin, cfg.ShareSandboxPublicOrigin); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// EffectiveShareSandboxOrigin returns BUDDE_SHARE_SANDBOX_PUBLIC_ORIGIN when set,
// otherwise falling back to BUDDE_SANDBOX_PUBLIC_ORIGIN.
func (c Config) EffectiveShareSandboxOrigin() string {
	if v := strings.TrimSpace(c.ShareSandboxPublicOrigin); v != "" {
		return v
	}
	return strings.TrimSpace(c.SandboxPublicOrigin)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(strings.TrimSpace(raw), ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitRoots(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var parts []string
	if strings.Contains(trimmed, ",") {
		parts = strings.Split(trimmed, ",")
	} else {
		parts = strings.Split(trimmed, string(os.PathListSeparator))
	}
	var out []string
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}
