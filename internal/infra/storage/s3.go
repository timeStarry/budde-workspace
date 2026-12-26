package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// S3Driver is a pure-Go AWS SigV4 S3-compatible driver routed through the dial-time SSRF transport.
type S3Driver struct {
	cfg      DriverConfig
	baseURL  *url.URL
	prefix   string
	region   string
	pathStyl bool
	client   *http.Client
}

// ResolvePathStyle determines whether S3 requests use Path-Style addressing.
// Explicit user configuration always wins. When unset, raw IP literals and localhost
// default to Path-Style (they cannot carry bucket DNS subdomains), while domain names
// default to standard S3 Virtual-hosted-style.
func ResolvePathStyle(endpoint string, explicit *bool) bool {
	if explicit != nil {
		return *explicit
	}
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return true
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || host == "localhost" {
		return true
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	return false
}

const maxS3GetBytes = 512 * 1024 * 1024 // 512 MiB cap against unbounded memory allocation

func isValidBucketName(raw string) bool {
	b := strings.TrimSpace(raw)
	if len(b) < 1 || len(b) > 128 || strings.Contains(b, "..") {
		return false
	}
	if b[0] == '-' || b[0] == '.' || b[len(b)-1] == '-' || b[len(b)-1] == '.' {
		return false
	}
	for _, r := range b {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		if !isLower && !isDigit && r != '-' && r != '.' && r != '_' {
			return false
		}
	}
	return true
}

// NewS3Driver builds an SSRF-hardened S3-compatible driver.
func NewS3Driver(cfg DriverConfig, allowedCIDRs []netip.Prefix) (*S3Driver, error) {
	ep := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	u, err := url.Parse(ep)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errs.New(errs.ErrValidationFailed, "invalid S3 endpoint URL")
	}
	if !isValidBucketName(cfg.Bucket) {
		return nil, errs.New(errs.ErrValidationFailed, "invalid S3 bucket name")
	}
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	if cfg.TimeoutSeconds < 0 || cfg.TimeoutSeconds > 300 {
		return nil, errs.New(errs.ErrValidationFailed, "timeout_seconds must be between 0 and 300")
	}
	timeoutSec := cfg.TimeoutSeconds
	if timeoutSec == 0 {
		timeoutSec = 30
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	pathStyle := ResolvePathStyle(ep, cfg.UsePathStyle)
	var tlsCfg *tls.Config
	if strings.TrimSpace(cfg.CustomCAPEM) != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(cfg.CustomCAPEM)) {
			return nil, errs.New(errs.ErrValidationFailed, "invalid custom_ca_pem certificate")
		}
		tlsCfg = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	if cfg.InsecureSkipVerify {
		if tlsCfg == nil {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		tlsCfg.InsecureSkipVerify = true
	}
	client := security.NewSSRFSafeClient(security.SSRFTransportConfig{
		AllowedCIDRs: allowedCIDRs,
		TLSConfig:    tlsCfg,
		BlockedErr:   errs.New(errs.ErrSyncEndpointForbidden, "S3 endpoint resolves to a forbidden network address"),
	}, time.Duration(timeoutSec)*time.Second)

	return &S3Driver{
		cfg:      cfg,
		baseURL:  u,
		prefix:   strings.Trim(strings.TrimSpace(cfg.Prefix), "/"),
		region:   region,
		pathStyl: pathStyle,
		client:   client,
	}, nil
}

func (d *S3Driver) fullKey(key string) string {
	k := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(key), "\\", "/"), "/")
	if d.prefix == "" {
		return k
	}
	if k == "" {
		return d.prefix
	}
	return d.prefix + "/" + k
}

func (d *S3Driver) virtualHost() string {
	host := d.baseURL.Host
	hostname := strings.ToLower(d.baseURL.Hostname())
	if strings.HasPrefix(hostname, strings.ToLower(d.cfg.Bucket)+".") {
		return host
	}
	return d.cfg.Bucket + "." + host
}

func (d *S3Driver) bucketURL(query url.Values) string {
	var host, p string
	if d.pathStyl {
		host = d.baseURL.Host
		p = "/" + url.PathEscape(d.cfg.Bucket)
	} else {
		host = d.virtualHost()
		p = "/"
	}
	u := &url.URL{Scheme: d.baseURL.Scheme, Host: host, RawPath: p, Path: unescapePath(p)}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return u.String()
}

func (d *S3Driver) objectURL(key string, query url.Values) string {
	var host, p string
	fk := d.fullKey(key)
	encKey := encodeS3Path(fk)
	if d.pathStyl {
		host = d.baseURL.Host
		if encKey == "" {
			p = "/" + url.PathEscape(d.cfg.Bucket)
		} else {
			p = "/" + url.PathEscape(d.cfg.Bucket) + "/" + encKey
		}
	} else {
		host = d.virtualHost()
		p = "/" + encKey
	}
	u := &url.URL{Scheme: d.baseURL.Scheme, Host: host, RawPath: p, Path: unescapePath(p)}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return u.String()
}

func (d *S3Driver) signAndDo(ctx context.Context, method, key string, query url.Values, body []byte, extraHeaders map[string]string) (*http.Response, error) {
	return d.signAndDoRaw(ctx, method, d.objectURL(key, query), body, extraHeaders)
}

func (d *S3Driver) signAndDoRaw(ctx context.Context, method, uStr string, body []byte, extraHeaders map[string]string) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, uStr, bodyReader)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(sum[:])

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.ContentLength = int64(len(body))
	}

	// Sign AWS SigV4 if credentials supplied.
	if d.cfg.AccessKeyID != "" && d.cfg.SecretAccessKey != "" {
		signedHeaders, canonicalHeaders := buildCanonicalHeaders(req)
		canonicalURI := req.URL.EscapedPath()
		if canonicalURI == "" {
			canonicalURI = "/"
		}
		canonicalQuery := buildCanonicalQuery(req.URL.Query())
		canonicalReq := strings.Join([]string{
			method, canonicalURI, canonicalQuery, canonicalHeaders, signedHeaders, payloadHash,
		}, "\n")
		crHash := sha256.Sum256([]byte(canonicalReq))
		scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, d.region)
		stringToSign := strings.Join([]string{
			"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(crHash[:]),
		}, "\n")
		sigKey := deriveSigV4Key(d.cfg.SecretAccessKey, dateStamp, d.region, "s3")
		sig := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))
		auth := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
			d.cfg.AccessKeyID, scope, signedHeaders, sig)
		req.Header.Set("Authorization", auth)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		code, msg := parseS3XMLError(rawBody)
		detail := formatS3AuthDetail(resp.StatusCode, code, msg)
		return nil, fmt.Errorf("%w: %s", ErrAuthFailed, detail)
	}
	return resp, nil
}

type s3XMLError struct {
	Code    string `xml:"Code"`
	Message string `xml:"Message"`
}

func parseS3XMLError(body []byte) (code, message string) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return "", ""
	}
	var parsed s3XMLError
	if err := xml.Unmarshal(trimmed, &parsed); err != nil {
		return "", ""
	}
	return strings.TrimSpace(parsed.Code), strings.TrimSpace(parsed.Message)
}

func formatS3AuthDetail(status int, code, msg string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "HTTP %d", status)
	if code != "" || msg != "" {
		b.WriteString(" (")
		if code != "" && msg != "" {
			b.WriteString(code)
			b.WriteString(": ")
			b.WriteString(msg)
		} else if code != "" {
			b.WriteString(code)
		} else {
			b.WriteString(msg)
		}
		b.WriteString(")")
	}
	lowerMsg := strings.ToLower(msg)
	if code == "InvalidPathAccess" || code == "SecondLevelDomainForbidden" {
		b.WriteString("；该服务端要求 Virtual-hosted-style，请在存储目标设置中将寻址风格（Addressing）改为 Virtual-hosted-style")
	} else if strings.Contains(lowerMsg, "region") || strings.Contains(lowerMsg, "expecting") {
		b.WriteString("；请核对 Region 是否与桶所在地域一致")
	}
	return b.String()
}

func formatS3StatusError(op string, status int, body []byte) error {
	code, msg := parseS3XMLError(body)
	if code != "" || msg != "" {
		return fmt.Errorf("S3 %s failed %s", op, formatS3AuthDetail(status, code, msg))
	}
	snippet := strings.TrimSpace(string(body))
	if snippet != "" {
		if len(snippet) > 256 {
			snippet = snippet[:256]
		}
		return fmt.Errorf("S3 %s failed HTTP %d: %s", op, status, snippet)
	}
	return fmt.Errorf("S3 %s failed HTTP %d", op, status)
}

// Put uploads an object with x-amz-meta-budde-sha256 metadata for exact multipart-safe dedup.
func (d *S3Driver) Put(ctx context.Context, key string, data []byte, sha256Hex, contentType string) (string, error) {
	if sha256Hex == "" {
		sum := sha256.Sum256(data)
		sha256Hex = hex.EncodeToString(sum[:])
	}
	hdrs := map[string]string{
		"x-amz-meta-budde-sha256": sha256Hex,
	}
	if contentType != "" {
		hdrs["Content-Type"] = contentType
	}
	resp, err := d.signAndDo(ctx, http.MethodPut, key, nil, data, hdrs)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", formatS3StatusError("Put", resp.StatusCode, msg)
	}
	return strings.Trim(resp.Header.Get("ETag"), `"`), nil
}

// Get fetches object contents from S3.
func (d *S3Driver) Get(ctx context.Context, key string) ([]byte, error) {
	resp, err := d.signAndDo(ctx, http.MethodGet, key, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrObjectNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, formatS3StatusError("Get", resp.StatusCode, msg)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxS3GetBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxS3GetBytes {
		return nil, errs.New(errs.ErrPayloadTooLarge, "S3 object exceeds maximum readable size")
	}
	return data, nil
}

// Head retrieves object metadata including x-amz-meta-budde-sha256.
func (d *S3Driver) Head(ctx context.Context, key string) (ObjectMeta, error) {
	resp, err := d.signAndDo(ctx, http.MethodHead, key, nil, nil, nil)
	if err != nil {
		return ObjectMeta{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ObjectMeta{}, ErrObjectNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ObjectMeta{}, formatS3StatusError("Head", resp.StatusCode, msg)
	}
	return ObjectMeta{
		Key:    key,
		Size:   resp.ContentLength,
		ETag:   strings.Trim(resp.Header.Get("ETag"), `"`),
		SHA256: resp.Header.Get("x-amz-meta-budde-sha256"),
	}, nil
}

type listBucketResult struct {
	Contents []struct {
		Key  string `xml:"Key"`
		Size int64  `xml:"Size"`
		ETag string `xml:"ETag"`
	} `xml:"Contents"`
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
}

// List performs ListObjectsV2 under prefix.
func (d *S3Driver) List(ctx context.Context, prefix string) ([]ObjectMeta, error) {
	fullPrefix := d.fullKey(prefix)
	var out []ObjectMeta
	contToken := ""
	for {
		q := url.Values{"list-type": {"2"}}
		if fullPrefix != "" {
			q.Set("prefix", fullPrefix)
		}
		if contToken != "" {
			q.Set("continuation-token", contToken)
		}
		resp, err := d.signAndDoRaw(ctx, http.MethodGet, d.bucketURL(q), nil, nil)
		if err != nil {
			return nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, formatS3StatusError("List", resp.StatusCode, body)
		}
		var parsed listBucketResult
		if err := xml.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("decode S3 ListObjectsV2 XML: %w", err)
		}
		for _, item := range parsed.Contents {
			relKey := item.Key
			if d.prefix != "" {
				relKey = strings.TrimPrefix(relKey, d.prefix+"/")
			}
			out = append(out, ObjectMeta{
				Key:  relKey,
				Size: item.Size,
				ETag: strings.Trim(item.ETag, `"`),
			})
		}
		if !parsed.IsTruncated || parsed.NextContinuationToken == "" {
			break
		}
		contToken = parsed.NextContinuationToken
	}
	return out, nil
}

// Delete removes an object (idempotent on 204/404).
func (d *S3Driver) Delete(ctx context.Context, key string) error {
	resp, err := d.signAndDo(ctx, http.MethodDelete, key, nil, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return formatS3StatusError("Delete", resp.StatusCode, msg)
}

// TestConnection runs the 4-step diagnostic probe.
func (d *S3Driver) TestConnection(ctx context.Context) ConnectionDiagnostic {
	diag := ConnectionDiagnostic{OK: true, Steps: make([]DiagnosticStep, 0, 4)}

	// 1. reachability / auth via ListObjectsV2
	t0 := time.Now()
	_, err := d.List(ctx, "")
	lat := int(time.Since(t0).Milliseconds())
	if err != nil {
		diag.OK = false
		if errors.Is(err, ErrAuthFailed) {
			diag.Steps = append(diag.Steps, DiagnosticStep{Step: "reachability", OK: true, LatencyMS: lat, Message: "端点网络可达"})
			diag.Steps = append(diag.Steps, DiagnosticStep{Step: "auth", OK: false, LatencyMS: lat, Message: err.Error()})
			return diag
		}
		diag.Steps = append(diag.Steps, DiagnosticStep{Step: "reachability", OK: false, LatencyMS: lat, Message: err.Error()})
		return diag
	}
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "reachability", OK: true, LatencyMS: lat, Message: "端点网络可达"})
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "auth", OK: true, LatencyMS: lat, Message: "SigV4 鉴权与列表权限通过"})

	// 3. write probe
	probeKey := ".budde-probe-" + id.NewULID()
	t2 := time.Now()
	if _, err := d.Put(ctx, probeKey, []byte("budde-probe"), "", "text/plain"); err != nil {
		diag.OK = false
		diag.Steps = append(diag.Steps, DiagnosticStep{Step: "write_probe", OK: false, LatencyMS: int(time.Since(t2).Milliseconds()), Message: err.Error()})
		return diag
	}
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "write_probe", OK: true, LatencyMS: int(time.Since(t2).Milliseconds()), Message: "写入探针对象通过"})

	// 4. cleanup probe
	t3 := time.Now()
	if err := d.Delete(ctx, probeKey); err != nil {
		diag.OK = false
		diag.Steps = append(diag.Steps, DiagnosticStep{Step: "cleanup_probe", OK: false, LatencyMS: int(time.Since(t3).Milliseconds()), Message: err.Error()})
		return diag
	}
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "cleanup_probe", OK: true, LatencyMS: int(time.Since(t3).Milliseconds()), Message: "清理探针对象通过"})
	return diag
}

// Close releases idle connections.
func (d *S3Driver) Close() error {
	if tr, ok := d.client.Transport.(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
	return nil
}

func buildCanonicalHeaders(req *http.Request) (signedHeaders, canonicalHeaders string) {
	keys := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	m := map[string]string{
		"host":                  req.URL.Host,
		"x-amz-content-sha256":  req.Header.Get("x-amz-content-sha256"),
		"x-amz-date":            req.Header.Get("x-amz-date"),
	}
	for k, vals := range req.Header {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "x-amz-meta-") && len(vals) > 0 {
			keys = append(keys, lk)
			m[lk] = strings.TrimSpace(vals[0])
		}
	}
	sort.Strings(keys)
	var cb strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&cb, "%s:%s\n", k, m[k])
	}
	return strings.Join(keys, ";"), cb.String()
}

func buildCanonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vals := append([]string{}, q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, s3Escape(k)+"="+s3Escape(v))
		}
	}
	return strings.Join(parts, "&")
}

func encodeS3Path(p string) string {
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = s3Escape(seg)
	}
	return strings.Join(parts, "/")
}

func s3Escape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(s), "+", "%20"), "%7E", "~")
}

func unescapePath(p string) string {
	u, err := url.PathUnescape(p)
	if err != nil {
		return p
	}
	return u
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func deriveSigV4Key(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}
