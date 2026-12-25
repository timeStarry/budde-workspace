package security

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

// DefaultMaxResponseBodyBytes enforces the 256 KiB outbound webhook response cap.
const DefaultMaxResponseBodyBytes = 256 * 1024

var blockedPrefixes = mustParsePrefixes([]string{
	// IPv4 reserved / private / loopback / link-local / CGNAT / multicast / broadcast
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"255.255.255.255/32",
	// IPv6 unspecified / loopback / NAT64 / discard / doc / 6to4 / ULA / link-local / site-local / multicast
	"::/128",
	"::1/128",
	"64:ff9b::/96",
	"64:ff9b:1::/48",
	"100::/64",
	"2001:db8::/32",
	"2002::/16",
	"fc00::/7",
	"fe80::/10",
	"fec0::/10",
	"ff00::/8",
})

func mustParsePrefixes(raw []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(raw))
	for _, s := range raw {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// ParseCIDRList parses a slice of CIDR strings, returning an error if any entry is invalid.
func ParseCIDRList(raw []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(raw))
	for _, s := range raw {
		if s == "" {
			continue
		}
		pfx, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, err
		}
		out = append(out, pfx)
	}
	return out, nil
}

// SSRFTransportConfig configures the dial-time atomic SSRF-hardened http.Transport.
type SSRFTransportConfig struct {
	AllowedCIDRs          []netip.Prefix
	TLSConfig             *tls.Config
	DialTimeout           time.Duration
	TLSHandshakeTimeout   time.Duration
	ResponseHeaderTimeout time.Duration
	BlockedErr            error
}

// IsBlockedIP checks whether ip belongs to any reserved/private range unless explicitly allowed.
func IsBlockedIP(ip netip.Addr, allowed []netip.Prefix) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return true
	}
	unmapped := ip.Unmap()
	for _, pfx := range allowed {
		if pfx.Contains(unmapped) || pfx.Contains(ip) {
			return false
		}
	}
	for _, pfx := range blockedPrefixes {
		if pfx.Contains(unmapped) {
			return true
		}
	}
	return false
}

// NewSSRFSafeTransport constructs a transport immune to DNS rebinding, proxy hijacking,
// Slowloris headers, and IPv4-mapped / NAT64 / Zone-ID SSRF bypasses.
func NewSSRFSafeTransport(cfg SSRFTransportConfig) *http.Transport {
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 5 * time.Second
	}
	if cfg.TLSHandshakeTimeout <= 0 {
		cfg.TLSHandshakeTimeout = 5 * time.Second
	}
	if cfg.ResponseHeaderTimeout <= 0 {
		cfg.ResponseHeaderTimeout = 10 * time.Second
	}
	blockedErr := cfg.BlockedErr
	if blockedErr == nil {
		blockedErr = errs.New(errs.ErrSSRFBlocked, "outbound endpoint resolves to a forbidden network address")
	}

	resolver := &net.Resolver{}
	baseDialer := &net.Dialer{Timeout: cfg.DialTimeout, KeepAlive: 30 * time.Second}

	return &http.Transport{
		Proxy:                 nil, // Explicitly ignore HTTP_PROXY / HTTPS_PROXY env vars
		TLSClientConfig:       cfg.TLSConfig,
		TLSHandshakeTimeout:   cfg.TLSHandshakeTimeout,
		ResponseHeaderTimeout: cfg.ResponseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   8,
		MaxConnsPerHost:       16,
		ForceAttemptHTTP2:     true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, blockedErr
			}

			var candidates []netip.Addr
			if literalIP, parseErr := netip.ParseAddr(host); parseErr == nil {
				if literalIP.Zone() != "" {
					return nil, blockedErr
				}
				candidates = []netip.Addr{literalIP}
			} else {
				ips, lookupErr := resolver.LookupNetIP(ctx, "ip", host)
				if lookupErr != nil || len(ips) == 0 {
					return nil, blockedErr
				}
				candidates = ips
			}

			validated := make([]netip.Addr, 0, len(candidates))
			for _, rawIP := range candidates {
				if rawIP.Zone() != "" {
					return nil, blockedErr
				}
				ip := rawIP.Unmap()
				if IsBlockedIP(ip, cfg.AllowedCIDRs) {
					return nil, blockedErr
				}
				validated = append(validated, ip)
			}

			var lastErr error
			for _, ip := range validated {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				target := net.JoinHostPort(ip.String(), port)
				conn, dialErr := baseDialer.DialContext(ctx, network, target)
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
}

// NewSSRFSafeClient builds an http.Client with zero redirects (max_redirects=0) and SSRF transport.
func NewSSRFSafeClient(cfg SSRFTransportConfig, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if cfg.ResponseHeaderTimeout <= 0 || cfg.ResponseHeaderTimeout > timeout {
		cfg.ResponseHeaderTimeout = timeout
	}
	return &http.Client{
		Transport: NewSSRFSafeTransport(cfg),
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ReadLimitedBody reads up to maxBytes and returns an error if the stream exceeds the cap.
func ReadLimitedBody(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxResponseBodyBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("response body exceeds maximum allowed size")
	}
	return data, nil
}
