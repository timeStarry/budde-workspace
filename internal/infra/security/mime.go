package security

import (
	"bytes"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	MaxImageBytes      int64 = 50 * 1024 * 1024
	MaxSVGBytes        int64 = 10 * 1024 * 1024
	MaxAttachmentBytes int64 = 500 * 1024 * 1024
)

// DetectedMedia describes the validated MIME type, extension, and response policy for a media upload.
type DetectedMedia struct {
	MIME       string
	Ext        string
	MaxBytes   int64
	Attachment bool // force Content-Disposition: attachment
	IsSVG      bool
	IsImage    bool
}

// DetectAndValidateMedia inspects magic bytes and filename extension to block disguised
// HTML/JS/executable uploads per PRD-02 §5.3.
func DetectAndValidateMedia(filename string, data []byte) (DetectedMedia, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	sniffLen := min(len(data), 512)
	sniffed := http.DetectContentType(data[:sniffLen])
	// Strip charset parameter.
	if base, _, ok := strings.Cut(sniffed, ";"); ok {
		sniffed = strings.TrimSpace(base)
	}
	sniffed = strings.ToLower(sniffed)

	// Explicitly disallow HTML/JS/XHTML/SWF disguised as ordinary media.
	if isDisallowedMediaExt(ext) || sniffed == "text/html" || sniffed == "application/xhtml+xml" {
		return DetectedMedia{}, errs.New(errs.ErrValidationFailed, "HTML/JS files cannot be uploaded as ordinary media; create an html_artifact node instead")
	}

	// Check explicit bitmap / vector / archive / media magic bytes first.
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return DetectedMedia{MIME: "image/png", Ext: "png", MaxBytes: MaxImageBytes, IsImage: true}, nil
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return DetectedMedia{MIME: "image/jpeg", Ext: "jpg", MaxBytes: MaxImageBytes, IsImage: true}, nil
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return DetectedMedia{MIME: "image/webp", Ext: "webp", MaxBytes: MaxImageBytes, IsImage: true}, nil
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return DetectedMedia{MIME: "image/gif", Ext: "gif", MaxBytes: MaxImageBytes, IsImage: true}, nil
	case len(data) >= 12 && string(data[4:8]) == "ftyp" && (string(data[8:12]) == "avif" || string(data[8:12]) == "avis"):
		return DetectedMedia{MIME: "image/avif", Ext: "avif", MaxBytes: MaxImageBytes, IsImage: true}, nil
	case ext == ".svg" && looksLikeSVG(data[:sniffLen]):
		return DetectedMedia{MIME: "image/svg+xml", Ext: "svg", MaxBytes: MaxSVGBytes, IsSVG: true, IsImage: true}, nil
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return DetectedMedia{MIME: "application/pdf", Ext: "pdf", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		switch ext {
		case ".docx":
			return DetectedMedia{MIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Ext: "docx", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		case ".xlsx":
			return DetectedMedia{MIME: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Ext: "xlsx", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		case ".pptx":
			return DetectedMedia{MIME: "application/vnd.openxmlformats-officedocument.presentationml.presentation", Ext: "pptx", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		default:
			return DetectedMedia{MIME: "application/zip", Ext: "zip", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		}
	case bytes.HasPrefix(data, []byte("ID3")) || (len(data) >= 2 && data[0] == 0xff && (data[1]&0xe0) == 0xe0):
		return DetectedMedia{MIME: "audio/mpeg", Ext: "mp3", MaxBytes: MaxAttachmentBytes}, nil
	case bytes.HasPrefix(data, []byte("OggS")):
		return DetectedMedia{MIME: "audio/ogg", Ext: "ogg", MaxBytes: MaxAttachmentBytes}, nil
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		return DetectedMedia{MIME: "audio/wav", Ext: "wav", MaxBytes: MaxAttachmentBytes}, nil
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		return DetectedMedia{MIME: "video/mp4", Ext: "mp4", MaxBytes: MaxAttachmentBytes}, nil
	case bytes.HasPrefix(data, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return DetectedMedia{MIME: "video/webm", Ext: "webm", MaxBytes: MaxAttachmentBytes}, nil
	}

	// Reject binary payloads claiming to be images.
	if isImageExt(ext) {
		return DetectedMedia{}, errs.New(errs.ErrValidationFailed, "uploaded file content does not match image magic bytes")
	}

	// Plain structured text formats.
	if sniffed == "text/plain" {
		switch ext {
		case ".txt":
			return DetectedMedia{MIME: "text/plain", Ext: "txt", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		case ".csv":
			return DetectedMedia{MIME: "text/csv", Ext: "csv", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		case ".json":
			return DetectedMedia{MIME: "application/json", Ext: "json", MaxBytes: MaxAttachmentBytes, Attachment: true}, nil
		}
	}

	return DetectedMedia{}, errs.New(errs.ErrValidationFailed, "unsupported or disallowed media file type")
}

func isDisallowedMediaExt(ext string) bool {
	switch ext {
	case ".html", ".htm", ".xhtml", ".js", ".mjs", ".cjs", ".swf", ".exe", ".dll", ".bat", ".sh", ".php", ".jsp":
		return true
	}
	return false
}

func isImageExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif", ".svg":
		return true
	}
	return false
}

func looksLikeSVG(head []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(head)))
	if strings.Contains(s, "<html") || strings.Contains(s, "<!doctype html") {
		return false
	}
	return strings.Contains(s, "<svg")
}
