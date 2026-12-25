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
	Profile              Profile
	DatabaseURL          string
	MasterKey            string
	AppListen            string
	SandboxListen        string
	AppPublicOrigin      string
	SharePublicOrigin    string
	SandboxPublicOrigin  string
	TrustedProxyCIDRs    []string
	BlobRoot             string
	StagingRoot          string
}

// CookieSecurityConfig derives safe cookie attributes for the configured origin scheme.
// Plain-HTTP Profile A drops both the __Host-/__Secure- prefix and the Secure attribute
// to avoid browser rejection loops on localhost/LAN HTTP deployments.
type CookieSecurityConfig struct {
	SessionCookieName string
	ShareCookiePrefix string
	Secure            bool
}

// LoadFromEnv reads configuration from environment variables with safe M1 defaults.
func LoadFromEnv() (Config, error) {
	cfg := Config{
		Profile:             Profile(envOr("BUDDE_PROFILE", string(ProfileA))),
		DatabaseURL:         os.Getenv("BUDDE_DATABASE_URL"),
		MasterKey:           os.Getenv("BUDDE_MASTER_KEY"),
		AppListen:           envOr("BUDDE_APP_LISTEN", ":8080"),
		SandboxListen:       envOr("BUDDE_SANDBOX_LISTEN", ":8082"),
		AppPublicOrigin:     envOr("BUDDE_APP_PUBLIC_ORIGIN", "http://127.0.0.1:8080"),
		SharePublicOrigin:   envOr("BUDDE_SHARE_PUBLIC_ORIGIN", ""),
		SandboxPublicOrigin: envOr("BUDDE_SANDBOX_PUBLIC_ORIGIN", "http://127.0.0.1:8082"),
		BlobRoot:            envOr("BUDDE_BLOB_ROOT", "./data/blobs"),
		StagingRoot:         envOr("BUDDE_STAGING_ROOT", "./data/staging"),
	}
	if raw := strings.TrimSpace(os.Getenv("BUDDE_TRUSTED_PROXY_CIDRS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				cfg.TrustedProxyCIDRs = append(cfg.TrustedProxyCIDRs, p)
			}
		}
	}
	switch cfg.Profile {
	case ProfileA, ProfileB, ProfileC:
	default:
		return Config{}, fmt.Errorf("invalid BUDDE_PROFILE: %q", cfg.Profile)
	}
	if err := ValidateOriginIsolation(cfg.Profile, cfg.AppPublicOrigin, cfg.SharePublicOrigin, cfg.SandboxPublicOrigin); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
