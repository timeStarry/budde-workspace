package errs

import (
	"net/http"
	"testing"
)

func TestCanonicalHTTPStatusMapping(t *testing.T) {
	if got := ErrNodeCycleDetected.HTTPStatus(); got != http.StatusConflict {
		t.Fatalf("ERR_NODE_CYCLE_DETECTED must map to 409 Conflict, got %d", got)
	}
	if got := ErrShareGone.HTTPStatus(); got != http.StatusGone {
		t.Fatalf("ERR_SHARE_GONE must map to 410 Gone, got %d", got)
	}
	for code, status := range httpStatuses {
		if status < 400 || status >= 500 {
			t.Fatalf("unexpected non-4xx status %d for %s", status, code)
		}
	}
}
