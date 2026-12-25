package security

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"unicode"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	MaxArtifactZipUploadBytes       int64 = 50 * 1024 * 1024
	MaxArtifactUncompressedBytes    int64 = 150 * 1024 * 1024
	MaxArtifactFileCount                  = 500
	MaxArtifactNestingDepth               = 16
	MaxArtifactPathBytes                  = 512
	MaxArtifactCompressionRatio           = 100
	MaxArtifactRatioCheckThreshold  int64 = 10 * 1024 * 1024
)

// ArtifactEntry represents a single validated static file inside an HTML artifact bundle.
type ArtifactEntry struct {
	RelativePath string
	MIMEType     string
	Data         []byte
}

// ParsedArtifactZip holds the validated file list and resolved or ambiguous entry paths.
type ParsedArtifactZip struct {
	Entries          []ArtifactEntry
	EntryPath        string   // non-empty if unambiguously resolved
	CandidateEntries []string // populated when multiple top-level .html files require selection
	TotalBytes       int64
}

var allowedArtifactExts = map[string]string{
	".html":  "text/html; charset=utf-8",
	".htm":   "text/html; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".js":    "application/javascript; charset=utf-8",
	".mjs":   "application/javascript; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".wasm":  "application/wasm",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".webp":  "image/webp",
	".gif":   "image/gif",
	".avif":  "image/avif",
	".ico":   "image/x-icon",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
	".woff":  "font/woff",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".mp4":   "video/mp4",
	".webm":  "video/webm",
	".mp3":   "audio/mpeg",
	".ogg":   "audio/ogg",
	".wav":   "audio/wav",
	".txt":   "text/plain; charset=utf-8",
	".csv":   "text/csv; charset=utf-8",
	".map":   "application/json; charset=utf-8",
}

// ValidateAndExtractArtifactZip enforces every PRD-02 §6.2 static bundle security guard:
// Zip Slip, symlink ban, case-insensitive uniqueness, strict extension allowlist,
// file count/depth/path/size/ratio (Zip Bomb) limits, wrapper-folder stripping,
// and entry_path resolution.
func ValidateAndExtractArtifactZip(zipBytes []byte, explicitEntryPath string) (ParsedArtifactZip, error) {
	if int64(len(zipBytes)) > MaxArtifactZipUploadBytes {
		return ParsedArtifactZip{}, errs.New(errs.ErrPayloadTooLarge, "artifact zip exceeds 50 MiB limit")
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return ParsedArtifactZip{}, errs.Wrap(errs.ErrValidationFailed, "invalid zip archive", err)
	}

	type rawItem struct {
		name string
		file *zip.File
	}
	var items []rawItem
	var rejected []string

	for _, f := range zr.File {
		// Reject symlinks/special files immediately.
		mode := f.Mode()
		if mode&fs.ModeSymlink != 0 {
			return ParsedArtifactZip{}, errs.WithDetails(errs.ErrValidationFailed, "symlinks are forbidden in artifact archives", map[string]any{
				"rejected_path": f.Name,
			})
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		normPath, skip, pathErr := validateArchivePath(f.Name)
		if skip {
			continue
		}
		if pathErr != nil {
			return ParsedArtifactZip{}, pathErr
		}
		ext := strings.ToLower(path.Ext(normPath))
		if _, ok := allowedArtifactExts[ext]; !ok {
			rejected = append(rejected, normPath)
			continue
		}
		items = append(items, rawItem{name: normPath, file: f})
	}

	if len(rejected) > 0 {
		return ParsedArtifactZip{}, errs.WithDetails(errs.ErrArtifactDisallowedFileType, "archive contains disallowed file types", map[string]any{
			"rejected_paths": rejected,
		})
	}
	if len(items) == 0 {
		return ParsedArtifactZip{}, errs.New(errs.ErrValidationFailed, "artifact archive contains no allowed static files")
	}
	if len(items) > MaxArtifactFileCount {
		return ParsedArtifactZip{}, errs.New(errs.ErrPayloadTooLarge, "artifact archive exceeds 500 file limit")
	}

	// Auto-strip single redundant outer wrapper directory (e.g., report-dist/index.html -> index.html).
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.name
	}
	stripPrefix := detectSingleWrapperDir(names)

	seenLower := make(map[string]string, len(items))
	entries := make([]ArtifactEntry, 0, len(items))
	var totalUncompressed int64

	for _, it := range items {
		rel := strings.TrimPrefix(it.name, stripPrefix)
		if rel == "" {
			continue
		}
		if len(rel) > MaxArtifactPathBytes {
			return ParsedArtifactZip{}, errs.New(errs.ErrValidationFailed, "artifact file path exceeds 512 bytes")
		}
		if strings.Count(rel, "/")+1 > MaxArtifactNestingDepth {
			return ParsedArtifactZip{}, errs.New(errs.ErrValidationFailed, "artifact directory nesting exceeds 16 levels")
		}
		lower := strings.ToLower(rel)
		if prev, dup := seenLower[lower]; dup {
			return ParsedArtifactZip{}, errs.WithDetails(errs.ErrValidationFailed, "case-insensitive duplicate path in artifact archive", map[string]any{
				"paths": []string{prev, rel},
			})
		}
		seenLower[lower] = rel

		remaining := MaxArtifactUncompressedBytes - totalUncompressed
		if remaining < 0 {
			return ParsedArtifactZip{}, errs.New(errs.ErrPayloadTooLarge, "artifact uncompressed size exceeds 150 MiB limit")
		}
		rc, openErr := it.file.Open()
		if openErr != nil {
			return ParsedArtifactZip{}, errs.Wrap(errs.ErrValidationFailed, "failed reading archive entry", openErr)
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, remaining+1))
		_ = rc.Close()
		if readErr != nil {
			return ParsedArtifactZip{}, errs.Wrap(errs.ErrValidationFailed, "failed decompressing archive entry", readErr)
		}
		if int64(len(data)) > remaining {
			return ParsedArtifactZip{}, errs.New(errs.ErrPayloadTooLarge, "artifact uncompressed size exceeds 150 MiB limit")
		}
		totalUncompressed += int64(len(data))

		// Zip Bomb compression ratio guard.
		compSize := max(int64(len(zipBytes)), 1)
		if totalUncompressed > MaxArtifactRatioCheckThreshold && totalUncompressed > compSize*MaxArtifactCompressionRatio {
			return ParsedArtifactZip{}, errs.New(errs.ErrPayloadTooLarge, "archive compression ratio exceeds 100:1 Zip Bomb limit")
		}

		ext := strings.ToLower(path.Ext(rel))
		mimeType := resolveArtifactMIME(ext, data)
		entries = append(entries, ArtifactEntry{
			RelativePath: rel,
			MIMEType:     mimeType,
			Data:         data,
		})
	}

	entryPath, candidates, err := ResolveArtifactEntry(entries, explicitEntryPath)
	if err != nil {
		return ParsedArtifactZip{}, err
	}
	return ParsedArtifactZip{
		Entries:          entries,
		EntryPath:        entryPath,
		CandidateEntries: candidates,
		TotalBytes:       totalUncompressed,
	}, nil
}

// ResolveArtifactEntry selects the artifact entry HTML path using PRD-02 §6.2 priority.
func ResolveArtifactEntry(entries []ArtifactEntry, explicit string) (string, []string, error) {
	fileSet := make(map[string]struct{}, len(entries))
	var rootHTML []string
	var allHTML []string

	for _, e := range entries {
		fileSet[e.RelativePath] = struct{}{}
		ext := strings.ToLower(path.Ext(e.RelativePath))
		if ext == ".html" || ext == ".htm" {
			allHTML = append(allHTML, e.RelativePath)
			if !strings.Contains(e.RelativePath, "/") {
				rootHTML = append(rootHTML, e.RelativePath)
			}
		}
	}

	if explicit = strings.TrimSpace(explicit); explicit != "" {
		clean := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(explicit, "\\", "/")), "/")
		if _, ok := fileSet[clean]; !ok {
			return "", nil, errs.New(errs.ErrValidationFailed, "specified entry_path not found in artifact archive")
		}
		ext := strings.ToLower(path.Ext(clean))
		if ext != ".html" && ext != ".htm" {
			return "", nil, errs.New(errs.ErrValidationFailed, "entry_path must be an .html or .htm file")
		}
		return clean, nil, nil
	}

	if _, ok := fileSet["index.html"]; ok {
		return "index.html", nil, nil
	}
	if len(rootHTML) == 1 {
		return rootHTML[0], nil, nil
	}
	if len(rootHTML) > 1 {
		return "", rootHTML, nil
	}
	if len(allHTML) == 1 {
		return allHTML[0], nil, nil
	}
	if len(allHTML) > 1 {
		return "", allHTML, nil
	}
	return "", nil, errs.New(errs.ErrValidationFailed, "artifact archive contains no .html entry file")
}

// ValidateCleanRelativePath validates a URL subpath or relative artifact path before lookup.
func ValidateCleanRelativePath(raw string) (string, error) {
	if raw == "" {
		return "", errs.New(errs.ErrValidationFailed, "empty relative path")
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "%00") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%2e%2e") {
		return "", errs.New(errs.ErrValidationFailed, "encoded path traversal rejected")
	}
	if strings.ContainsRune(raw, 0) || strings.ContainsRune(raw, '\\') {
		return "", errs.New(errs.ErrValidationFailed, "disallowed character in path")
	}
	for _, r := range raw {
		if unicode.IsControl(r) {
			return "", errs.New(errs.ErrValidationFailed, "control character in path")
		}
	}
	if strings.HasPrefix(raw, "/") || (len(raw) >= 2 && raw[1] == ':') {
		return "", errs.New(errs.ErrValidationFailed, "absolute path forbidden")
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return "", errs.New(errs.ErrValidationFailed, "invalid path segment")
		}
	}
	clean := path.Clean(raw)
	if clean == "." || strings.HasPrefix(clean, "..") || strings.HasPrefix(clean, "/") {
		return "", errs.New(errs.ErrValidationFailed, "path escapes bundle root")
	}
	if len(clean) > MaxArtifactPathBytes || strings.Count(clean, "/")+1 > MaxArtifactNestingDepth {
		return "", errs.New(errs.ErrValidationFailed, "path exceeds length or depth limit")
	}
	return clean, nil
}

func validateArchivePath(name string) (string, bool, error) {
	if strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') {
		return "", false, errs.New(errs.ErrValidationFailed, "disallowed path separator or NUL byte in zip entry")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", false, errs.New(errs.ErrValidationFailed, "control character in zip entry path")
		}
	}
	if strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
		return "", false, errs.New(errs.ErrValidationFailed, "absolute path forbidden in zip entry")
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return "", false, errs.New(errs.ErrValidationFailed, "path traversal segment '..' forbidden in zip entry")
		}
	}
	clean := path.Clean(name)
	if clean == "." || strings.HasPrefix(clean, "..") || strings.HasPrefix(clean, "/") {
		return "", false, errs.New(errs.ErrValidationFailed, "invalid zip entry path")
	}
	// Skip OS metadata junk files.
	base := path.Base(clean)
	if strings.HasPrefix(clean, "__MACOSX/") || clean == "__MACOSX" || base == ".DS_Store" || base == "Thumbs.db" {
		return "", true, nil
	}
	if len(clean) > MaxArtifactPathBytes {
		return "", false, errs.New(errs.ErrValidationFailed, "zip entry path exceeds 512 bytes")
	}
	if strings.Count(clean, "/")+1 > MaxArtifactNestingDepth {
		return "", false, errs.New(errs.ErrValidationFailed, "zip entry nesting exceeds 16 levels")
	}
	return clean, false, nil
}

func detectSingleWrapperDir(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	firstDir, _, hasSlash := strings.Cut(paths[0], "/")
	if !hasSlash || firstDir == "" {
		return ""
	}
	prefix := firstDir + "/"
	for _, p := range paths[1:] {
		if !strings.HasPrefix(p, prefix) {
			return ""
		}
	}
	return prefix
}

func resolveArtifactMIME(ext string, data []byte) string {
	if m, ok := allowedArtifactExts[ext]; ok {
		return m
	}
	if m := mime.TypeByExtension(ext); m != "" {
		return m
	}
	return http.DetectContentType(data[:min(len(data), 512)])
}

// ValidateArtifactFileMIME validates a single artifact bundle entry's extension against the
// strict allowlist and returns its normalized MIME type.
func ValidateArtifactFileMIME(relPath string, data []byte) (string, error) {
	ext := strings.ToLower(path.Ext(strings.TrimSpace(relPath)))
	if _, ok := allowedArtifactExts[ext]; !ok {
		return "", errs.WithDetails(errs.ErrArtifactDisallowedFileType, "disallowed artifact file type", map[string]any{
			"rejected_path": relPath,
		})
	}
	return resolveArtifactMIME(ext, data), nil
}
