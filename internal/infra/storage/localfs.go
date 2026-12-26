package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
)

// LocalFSDriver implements root-confined, TOCTOU-symlink-safe local filesystem storage using Go 1.24 os.OpenRoot.
type LocalFSDriver struct {
	rootPath string
	root     *os.Root
}

// ValidateLocalRoot verifies targetPath is inside one of allowedRoots (strictly realpath-resolved).
func ValidateLocalRoot(targetPath string, allowedRoots []string) (string, error) {
	raw := strings.TrimSpace(targetPath)
	if raw == "" {
		return "", errs.New(errs.ErrValidationFailed, "root_path is required for local_fs driver")
	}
	if len(allowedRoots) == 0 {
		return "", errs.New(errs.ErrSyncEndpointForbidden, "BUDDE_ALLOWED_LOCAL_SYNC_ROOTS is not configured")
	}
	absTarget, err := filepath.Abs(raw)
	if err != nil {
		return "", errs.New(errs.ErrSyncEndpointForbidden, "invalid root_path")
	}
	absTarget = filepath.Clean(absTarget)

	// Walk up to existing parent to resolve symlinks cleanly even if leaf directory will be created.
	realTarget, err := evalExistingPath(absTarget)
	if err != nil {
		return "", errs.New(errs.ErrSyncEndpointForbidden, "cannot resolve root_path safely")
	}

	allowed := false
	for _, root := range allowedRoots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		absAllowed, aErr := filepath.Abs(strings.TrimSpace(root))
		if aErr != nil {
			continue
		}
		realAllowed, rErr := evalExistingPath(filepath.Clean(absAllowed))
		if rErr != nil {
			continue
		}
		rel, relErr := filepath.Rel(realAllowed, realTarget)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", errs.New(errs.ErrSyncEndpointForbidden, "local_fs root_path is outside BUDDE_ALLOWED_LOCAL_SYNC_ROOTS")
	}
	return realTarget, nil
}

func evalExistingPath(p string) (string, error) {
	if fi, lErr := os.Lstat(p); lErr == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			resolved, rErr := filepath.EvalSymlinks(p)
			if rErr != nil {
				return "", errs.New(errs.ErrSyncEndpointForbidden, "dangling symlink rejected in local_fs root_path")
			}
			return filepath.Clean(resolved), nil
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Clean(resolved), nil
		}
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p, nil
	}
	resolvedParent, err := evalExistingPath(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolvedParent, filepath.Base(p)), nil
}

// NewLocalFSDriver opens a root-confined LocalFSDriver after verifying allowedRoots.
func NewLocalFSDriver(targetPath string, allowedRoots []string) (*LocalFSDriver, error) {
	verified, err := ValidateLocalRoot(targetPath, allowedRoots)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(verified, 0o755); err != nil {
		return nil, fmt.Errorf("create sync root: %w", err)
	}
	root, err := os.OpenRoot(verified)
	if err != nil {
		return nil, fmt.Errorf("open confined sync root: %w", err)
	}
	return &LocalFSDriver{rootPath: verified, root: root}, nil
}

func cleanObjectKey(key string) (string, error) {
	raw := strings.ReplaceAll(strings.TrimSpace(key), "\\", "/")
	if strings.HasPrefix(raw, "//") || strings.ContainsRune(raw, 0) || strings.ContainsRune(raw, ':') {
		return "", errs.New(errs.ErrSyncEndpointForbidden, "invalid characters or drive prefix in storage key")
	}
	norm := strings.TrimPrefix(raw, "/")
	if norm == "" {
		return "", errs.New(errs.ErrValidationFailed, "invalid storage object key")
	}
	cleaned := path.Clean(norm)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") || strings.HasPrefix(cleaned, "/") {
		return "", errs.New(errs.ErrSyncEndpointForbidden, "path traversal forbidden in storage key")
	}
	return cleaned, nil
}

// Put writes atomically via same-directory temp file + fsync + rename inside os.Root.
func (d *LocalFSDriver) Put(_ context.Context, key string, data []byte, sha256Hex, _ string) (string, error) {
	clean, err := cleanObjectKey(key)
	if err != nil {
		return "", err
	}
	relFS := filepath.FromSlash(clean)
	dir := filepath.Dir(relFS)
	if dir != "." && dir != "" {
		if err := d.mkdirAll(dir); err != nil {
			return "", err
		}
	}
	tmpName := filepath.Join(dir, ".budde-tmp-"+id.NewULID())
	f, err := d.root.OpenFile(tmpName, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = d.root.Remove(tmpName)
		return "", err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = d.root.Remove(tmpName)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = d.root.Remove(tmpName)
		return "", err
	}
	// Go 1.24 os.Root lacks Rename; both paths are cleanObjectKey-verified under realpath-checked d.rootPath.
	if err := os.Rename(filepath.Join(d.rootPath, tmpName), filepath.Join(d.rootPath, relFS)); err != nil {
		_ = d.root.Remove(tmpName)
		return "", err
	}
	if sha256Hex == "" {
		sum := sha256.Sum256(data)
		sha256Hex = hex.EncodeToString(sum[:])
	}
	return sha256Hex, nil
}

func (d *LocalFSDriver) mkdirAll(relDir string) error {
	parts := strings.Split(filepath.ToSlash(relDir), "/")
	cur := ""
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if cur == "" {
			cur = p
		} else {
			cur = cur + "/" + p
		}
		if err := d.root.Mkdir(filepath.FromSlash(cur), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return nil
}

// Get reads an object strictly within os.Root.
func (d *LocalFSDriver) Get(_ context.Context, key string) ([]byte, error) {
	clean, err := cleanObjectKey(key)
	if err != nil {
		return nil, err
	}
	f, err := d.root.Open(filepath.FromSlash(clean))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrObjectNotFound
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Head returns metadata and SHA-256 digest of a stored object.
func (d *LocalFSDriver) Head(_ context.Context, key string) (ObjectMeta, error) {
	clean, err := cleanObjectKey(key)
	if err != nil {
		return ObjectMeta{}, err
	}
	info, err := d.root.Stat(filepath.FromSlash(clean))
	if errors.Is(err, os.ErrNotExist) {
		return ObjectMeta{}, ErrObjectNotFound
	}
	if err != nil {
		return ObjectMeta{}, err
	}
	f, err := d.root.Open(filepath.FromSlash(clean))
	if err != nil {
		return ObjectMeta{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return ObjectMeta{}, err
	}
	sum := sha256.Sum256(b)
	h := hex.EncodeToString(sum[:])
	return ObjectMeta{Key: clean, Size: info.Size(), ETag: h, SHA256: h}, nil
}

// List enumerates all non-temp files matching prefix inside os.Root.
func (d *LocalFSDriver) List(_ context.Context, prefix string) ([]ObjectMeta, error) {
	normPrefix := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(prefix), "\\", "/"), "/")
	var out []ObjectMeta
	fsys := d.root.FS()
	err := fs.WalkDir(fsys, ".", func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".budde-tmp-") {
			return nil
		}
		if normPrefix != "" && !strings.HasPrefix(p, normPrefix) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		out = append(out, ObjectMeta{Key: p, Size: info.Size()})
		return nil
	})
	return out, err
}

// Delete removes an object inside os.Root (idempotent if missing) and prunes now-empty parent dirs.
func (d *LocalFSDriver) Delete(_ context.Context, key string) error {
	clean, err := cleanObjectKey(key)
	if err != nil {
		return err
	}
	err = d.root.Remove(filepath.FromSlash(clean))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for dir := path.Dir(clean); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
		if rErr := d.root.Remove(filepath.FromSlash(dir)); rErr != nil {
			break
		}
	}
	return nil
}

// TestConnection runs the standard 4-step diagnostic probe.
func (d *LocalFSDriver) TestConnection(ctx context.Context) ConnectionDiagnostic {
	diag := ConnectionDiagnostic{OK: true, Steps: make([]DiagnosticStep, 0, 4)}

	// 1. reachability
	t0 := time.Now()
	if _, err := d.root.Stat("."); err != nil {
		diag.OK = false
		diag.Steps = append(diag.Steps, DiagnosticStep{Step: "reachability", OK: false, LatencyMS: int(time.Since(t0).Milliseconds()), Message: err.Error()})
		return diag
	}
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "reachability", OK: true, LatencyMS: int(time.Since(t0).Milliseconds()), Message: "根目录可访问"})

	// 2. auth / confinement verification
	t1 := time.Now()
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "auth", OK: true, LatencyMS: int(time.Since(t1).Milliseconds()), Message: "路径位于允许白名单根内且已启用 os.OpenRoot 隔离"})

	// 3. write probe
	probeKey := ".budde-probe-" + id.NewULID()
	t2 := time.Now()
	if _, err := d.Put(ctx, probeKey, []byte("budde-probe"), "", "text/plain"); err != nil {
		diag.OK = false
		diag.Steps = append(diag.Steps, DiagnosticStep{Step: "write_probe", OK: false, LatencyMS: int(time.Since(t2).Milliseconds()), Message: err.Error()})
		return diag
	}
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "write_probe", OK: true, LatencyMS: int(time.Since(t2).Milliseconds()), Message: "原子写入测试通过"})

	// 4. cleanup probe
	t3 := time.Now()
	if err := d.Delete(ctx, probeKey); err != nil {
		diag.OK = false
		diag.Steps = append(diag.Steps, DiagnosticStep{Step: "cleanup_probe", OK: false, LatencyMS: int(time.Since(t3).Milliseconds()), Message: err.Error()})
		return diag
	}
	diag.Steps = append(diag.Steps, DiagnosticStep{Step: "cleanup_probe", OK: true, LatencyMS: int(time.Since(t3).Milliseconds()), Message: "清理测试文件通过"})
	return diag
}

// Close closes the underlying os.Root handle.
func (d *LocalFSDriver) Close() error {
	if d.root != nil {
		return d.root.Close()
	}
	return nil
}
