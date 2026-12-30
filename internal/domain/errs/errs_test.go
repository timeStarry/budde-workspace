package errs

import (
	"net/http"
	"testing"
)

func TestCanonicalHTTPStatusMapping(t *testing.T) {
	if got := ErrForbidden.HTTPStatus(); got != http.StatusForbidden {
		t.Fatalf("ERR_FORBIDDEN must map to 403 Forbidden, got %d", got)
	}
	if got := ErrNodeCycleDetected.HTTPStatus(); got != http.StatusConflict {
		t.Fatalf("ERR_NODE_CYCLE_DETECTED must map to 409 Conflict, got %d", got)
	}
	if got := ErrShareGone.HTTPStatus(); got != http.StatusGone {
		t.Fatalf("ERR_SHARE_GONE must map to 410 Gone, got %d", got)
	}
	if got := ErrPublishEndpointForbidden.HTTPStatus(); got != http.StatusForbidden {
		t.Fatalf("ERR_PUBLISH_ENDPOINT_FORBIDDEN must map to 403, got %d", got)
	}
	if got := ErrPublishTargetInUse.HTTPStatus(); got != http.StatusConflict {
		t.Fatalf("ERR_PUBLISH_TARGET_IN_USE must map to 409, got %d", got)
	}
	if got := ErrSharePasswordRequired.HTTPStatus(); got != http.StatusUnprocessableEntity {
		t.Fatalf("ERR_SHARE_PASSWORD_REQUIRED must map to 422, got %d", got)
	}
	if got := ErrShareTTLExceedsPolicy.HTTPStatus(); got != http.StatusUnprocessableEntity {
		t.Fatalf("ERR_SHARE_TTL_EXCEEDS_POLICY must map to 422, got %d", got)
	}
	if got := ErrShareSlugRetired.HTTPStatus(); got != http.StatusConflict {
		t.Fatalf("ERR_SHARE_SLUG_RETIRED must map to 409, got %d", got)
	}
	if got := ErrPublishAssetBaseURLUnconfig.HTTPStatus(); got != http.StatusUnprocessableEntity {
		t.Fatalf("ERR_PUBLISH_ASSET_BASE_URL_UNCONFIGURED must map to 422, got %d", got)
	}
	for code, status := range httpStatuses {
		if status < 400 || status >= 500 {
			t.Fatalf("unexpected non-4xx status %d for %s", status, code)
		}
	}
}
