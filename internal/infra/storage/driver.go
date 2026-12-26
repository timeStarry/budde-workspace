package storage

import (
	"context"
	"errors"
)

// ErrAuthFailed signals an unrecoverable 401/403 credential error (triggers Fail-Fast auth_error).
var ErrAuthFailed = errors.New("storage target authentication failed")

// ErrObjectNotFound signals a missing remote object.
var ErrObjectNotFound = errors.New("remote object not found")

// ObjectMeta summarizes an object stored inside a SyncTargetDriver.
type ObjectMeta struct {
	Key    string
	Size   int64
	ETag   string
	SHA256 string
}

// DiagnosticStep represents one step of the 4-step TestConnection probe.
type DiagnosticStep struct {
	Step      string `json:"step"` // reachability | auth | write_probe | cleanup_probe
	OK        bool   `json:"ok"`
	LatencyMS int    `json:"latency_ms"`
	Message   string `json:"message"`
}

// ConnectionDiagnostic aggregates results of the 4-step connection test.
type ConnectionDiagnostic struct {
	OK    bool             `json:"ok"`
	Steps []DiagnosticStep `json:"steps"`
}

// DriverConfig describes deserialized target credentials for local_fs or s3_compatible.
type DriverConfig struct {
	// local_fs
	RootPath string `json:"root_path,omitempty"`
	// s3_compatible
	Endpoint           string `json:"endpoint,omitempty"`
	Region             string `json:"region,omitempty"`
	Bucket             string `json:"bucket,omitempty"`
	Prefix             string `json:"prefix,omitempty"`
	AccessKeyID        string `json:"access_key_id,omitempty"`
	SecretAccessKey    string `json:"secret_access_key,omitempty"`
	UsePathStyle       *bool  `json:"use_path_style,omitempty"`
	CustomCAPEM        string `json:"custom_ca_pem,omitempty"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"`
	TimeoutSeconds     int    `json:"timeout_seconds,omitempty"`
}

// SyncTargetDriver is the minimal SPI implemented by local_fs and s3_compatible drivers.
type SyncTargetDriver interface {
	Put(ctx context.Context, key string, data []byte, sha256Hex, contentType string) (etag string, err error)
	Get(ctx context.Context, key string) ([]byte, error)
	Head(ctx context.Context, key string) (ObjectMeta, error)
	List(ctx context.Context, prefix string) ([]ObjectMeta, error)
	Delete(ctx context.Context, key string) error
	TestConnection(ctx context.Context) ConnectionDiagnostic
	Close() error
}
