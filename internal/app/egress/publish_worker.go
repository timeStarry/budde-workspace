package egress

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	de "github.com/timeStarry/budde-workspace/internal/domain/egress"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
)

type claimedDelivery struct {
	PubID           string
	SpaceID         string
	NodeID          string
	TargetID        string
	Action          string
	IdempotencyKey  string
	SnapshotRev     int
	AttemptCount    int
	PolicyDetached  bool
	AllowOneTimeUnp bool
	ExternalID      *string
	WorkerID        string
}

// Run starts the background async publish worker with lease recovery.
func (s *PublishService) Run(ctx context.Context) {
	workerID := "pub-" + id.NewShortCode(6)
	ticker := time.NewTicker(1 * time.Second)
	leaseTicker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	defer leaseTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kickCh:
			for s.ProcessOnce(ctx, workerID) {
			}
		case <-ticker.C:
			for s.ProcessOnce(ctx, workerID) {
			}
		case <-leaseTicker.C:
			s.recoverExpiredLeases(ctx)
		}
	}
}

func (s *PublishService) recoverExpiredLeases(ctx context.Context) {
	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE external_publications
		SET lease_owner = NULL, lease_expires_at = NULL, next_retry_at = NOW(), updated_at = NOW()
		WHERE delivery_state = 'pending' AND lease_expires_at IS NOT NULL AND lease_expires_at < NOW()
	`)
}

// ProcessOnce claims and delivers at most one due pending publication (exported for deterministic tests).
func (s *PublishService) ProcessOnce(ctx context.Context, workerID string) bool {
	if workerID == "" {
		workerID = "pub-once"
	}
	var c claimedDelivery
	claimed := false
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT id, space_id, node_id, target_id, COALESCE(last_action, 'publish'),
			       COALESCE(last_idempotency_key, ''), COALESCE(pending_snapshot_rev, 1),
			       attempt_count, policy_detached, allow_one_time_unpublish, external_id
			FROM external_publications
			WHERE delivery_state = 'pending'
			  AND (next_retry_at IS NULL OR next_retry_at <= NOW())
			  AND (lease_expires_at IS NULL OR lease_expires_at < NOW())
			ORDER BY next_retry_at ASC NULLS FIRST
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		`).Scan(&c.PubID, &c.SpaceID, &c.NodeID, &c.TargetID, &c.Action, &c.IdempotencyKey,
			&c.SnapshotRev, &c.AttemptCount, &c.PolicyDetached, &c.AllowOneTimeUnp, &c.ExternalID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE external_publications
			SET lease_owner = $2, lease_expires_at = NOW() + INTERVAL '60 seconds', attempt_count = attempt_count + 1
			WHERE id = $1
		`, c.PubID, workerID)
		if err != nil {
			return err
		}
		c.AttemptCount++
		c.WorkerID = workerID
		claimed = true
		return nil
	})
	if err != nil || !claimed {
		return false
	}

	s.deliverClaimed(ctx, c)
	return true
}

func (s *PublishService) deliverClaimed(ctx context.Context, c claimedDelivery) {
	// Re-verify live policy, space status, node active state, encryption mode, and target config before sending.
	var spStatus, nodeTitle, nodeSlug, nodeKind, encMode string
	var contentMD *string
	var deletedAt *time.Time
	var polRaw []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT sp.status, sp.egress_policy, n.title, n.slug, n.node_kind, n.encryption_mode, n.content_md, n.deleted_at
		FROM nodes n
		JOIN spaces sp ON sp.id = n.space_id
		WHERE n.id = $1 AND sp.id = $2
	`, c.NodeID, c.SpaceID).Scan(&spStatus, &polRaw, &nodeTitle, &nodeSlug, &nodeKind, &encMode, &contentMD, &deletedAt)
	if err != nil || spStatus != string(space.StatusActive) || deletedAt != nil {
		s.failTerminal(ctx, c, "ERR_NODE_UNAVAILABLE", "node or space is no longer active", 0, 0, "")
		return
	}
	if encMode != "none" && encMode != "" {
		s.failTerminal(ctx, c, string(errs.ErrNodeSealed), "sealed node cannot be delivered to external targets", 0, 0, "")
		return
	}
	var pol space.EgressPolicy
	_ = json.Unmarshal(polRaw, &pol)
	if !containsStr(pol.AllowedPublishTargets, c.TargetID) {
		if !(c.PolicyDetached && c.AllowOneTimeUnp && c.Action == "unpublish") {
			s.failTerminal(ctx, c, string(errs.ErrPublishTargetNotAllowed), "publish target detached by space policy", 0, 0, "")
			return
		}
	}

	ts, err := s.loadTargetSecrets(ctx, c.TargetID)
	if err != nil || !ts.IsEnabled {
		s.failTerminal(ctx, c, string(errs.ErrPublishTargetNotAllowed), "publish target disabled or removed", 0, 0, "")
		return
	}

	deliveryID := id.NewULID()

	// Collect node assets and mint short-lived signed internal URLs.
	type signedAsset struct {
		BlobID    string `json:"blob_id"`
		Filename  string `json:"filename"`
		MIMEType  string `json:"mime_type"`
		SignedURL string `json:"signed_url"`
	}
	assets := make([]signedAsset, 0)
	if c.Action != "unpublish" {
		rows, qErr := s.txr.Pool().Query(ctx, `
			SELECT DISTINCT mb.id, mb.original_filename, mb.mime_type
			FROM node_asset_refs nar
			JOIN media_blobs mb ON mb.id = nar.blob_id
			WHERE nar.node_id = $1 AND nar.revision_number IS NULL AND mb.gc_state <> 'deleting'
		`, c.NodeID)
		if qErr == nil {
			for rows.Next() {
				var a signedAsset
				if rows.Scan(&a.BlobID, &a.Filename, &a.MIMEType) == nil {
					if s.sharePublicOrigin == "" {
						rows.Close()
						s.failTerminal(ctx, c, string(errs.ErrPublishAssetBaseURLUnconfig), "BUDDE_SHARE_PUBLIC_ORIGIN not configured", 0, 0, "")
						return
					}
					exp := time.Now().UTC().Add(time.Duration(ts.AssetURLTTL) * time.Second).Unix()
					sig := s.keys.SignDeliveryAsset(a.BlobID, deliveryID, exp)
					a.SignedURL = fmt.Sprintf("%s/internal-signed-assets/%s?delivery=%s&exp=%d&sig=%s",
						s.sharePublicOrigin, url.PathEscape(a.BlobID), url.QueryEscape(deliveryID), exp, url.QueryEscape(sig))
					assets = append(assets, a)
				}
			}
			rows.Close()
		}
	}

	// Pre-insert delivery log row BEFORE outbound call so signed asset URLs resolve live during delivery!
	if _, lErr := s.txr.Pool().Exec(ctx, `
		INSERT INTO publish_delivery_logs (delivery_id, publication_id, node_id, action, idempotency_key, snapshot_revision, attempt_no, is_aborted)
		VALUES ($1,$2,$3,$4,$5,$6,$7,FALSE)
	`, deliveryID, c.PubID, c.NodeID, c.Action, c.IdempotencyKey, c.SnapshotRev, c.AttemptCount); lErr != nil {
		s.scheduleRetry(ctx, c, "ERR_DELIVERY_LOG_FAILED", lErr.Error())
		return
	}

	mdText := ""
	if contentMD != nil {
		mdText = dsec.MaskHandles(*contentMD)
	}
	payloadMap := map[string]any{
		"event":             "publication." + c.Action,
		"action":            c.Action,
		"delivery_id":       deliveryID,
		"idempotency_key":   c.IdempotencyKey,
		"node_id":           c.NodeID,
		"space_id":          c.SpaceID,
		"snapshot_revision": c.SnapshotRev,
		"node_kind":         nodeKind,
		"title":             nodeTitle,
		"slug":              nodeSlug,
		"content_md":        mdText,
		"external_id":       c.ExternalID,
		"assets":            assets,
		"sent_at":           time.Now().UTC().Format(time.RFC3339),
	}
	rawBody, _ := json.Marshal(payloadMap)

	start := time.Now()
	httpStatus, rawResp, sendErr := s.sendSignedWebhook(ctx, ts, rawBody, deliveryID, c.IdempotencyKey, c.AttemptCount)
	latency := int(time.Since(start).Milliseconds())
	excerpt := truncate(string(rawResp), 2000)

	if sendErr != nil {
		ec := "ERR_NETWORK"
		retryable := true
		if ae, ok := errs.AsAppError(sendErr); ok {
			ec = string(ae.Code)
			if ae.Code == errs.ErrPublishEndpointForbidden || ae.Code == errs.ErrValidationFailed {
				retryable = false
			}
		}
		s.recordDeliveryLogResult(ctx, deliveryID, httpStatus, latency, ec, excerpt)
		if retryable && c.AttemptCount < ts.MaxRetries+1 {
			s.scheduleRetry(ctx, c, ec, sendErr.Error())
		} else {
			s.failTerminal(ctx, c, ec, sendErr.Error(), httpStatus, latency, excerpt)
		}
		return
	}

	if httpStatus >= 200 && httpStatus < 300 {
		var respBody struct {
			ExternalID  string          `json:"external_id"`
			ExternalURL string          `json:"external_url"`
			ExtMeta     json.RawMessage `json:"ext_meta"`
		}
		_ = json.Unmarshal(rawResp, &respBody)
		if err := de.ValidateExternalURL(respBody.ExternalURL); err != nil {
			s.failTerminal(ctx, c, string(errs.ErrValidationFailed), "webhook returned disallowed external_url scheme", httpStatus, latency, excerpt)
			return
		}
		nextRemote := "published"
		switch c.Action {
		case "draft":
			nextRemote = "draft"
		case "unpublish":
			nextRemote = "unpublished"
		}
		var extIDPtr, extURLPtr *string
		if respBody.ExternalID != "" {
			v := respBody.ExternalID
			extIDPtr = &v
		} else if c.ExternalID != nil {
			extIDPtr = c.ExternalID
		}
		if respBody.ExternalURL != "" {
			v := respBody.ExternalURL
			extURLPtr = &v
		}
		metaJSON := respBody.ExtMeta
		if len(metaJSON) == 0 {
			metaJSON = json.RawMessage(`{}`)
		}
		s.recordDeliveryLogResult(ctx, deliveryID, httpStatus, latency, "", excerpt)
		tag, uErr := s.txr.Pool().Exec(ctx, `
			UPDATE external_publications
			SET remote_state = $2, delivery_state = 'idle', published_revision = $3,
			    external_id = $4, external_url = $5, ext_meta = $6,
			    allow_one_time_unpublish = CASE WHEN $7 = 'unpublish' THEN FALSE ELSE allow_one_time_unpublish END,
			    lease_owner = NULL, lease_expires_at = NULL, last_error_code = NULL, last_error_message = NULL,
			    last_synced_at = NOW(), updated_at = NOW()
			WHERE id = $1 AND delivery_state = 'pending' AND lease_owner = $8
		`, c.PubID, nextRemote, c.SnapshotRev, extIDPtr, extURLPtr, metaJSON, c.Action, c.WorkerID)
		if uErr == nil && tag.RowsAffected() == 1 {
			s.metrics.Inc("budde_publish_deliveries_total", "outcome", "success", "action", c.Action)
		}
		return
	}

	// Non-2xx status classification: 429 & 5xx are retryable; other 4xx fail immediately without touching remote_state.
	errCode := fmt.Sprintf("HTTP_%d", httpStatus)
	s.recordDeliveryLogResult(ctx, deliveryID, httpStatus, latency, errCode, excerpt)
	retryable := httpStatus == 429 || httpStatus >= 500
	if retryable && c.AttemptCount < ts.MaxRetries+1 {
		s.scheduleRetry(ctx, c, errCode, fmt.Sprintf("target returned HTTP %d", httpStatus))
		return
	}
	s.failTerminal(ctx, c, errCode, fmt.Sprintf("target returned HTTP %d", httpStatus), httpStatus, latency, excerpt)
}

func (s *PublishService) scheduleRetry(ctx context.Context, c claimedDelivery, errCode, msg string) {
	backoffSec := 1 << c.AttemptCount
	if backoffSec > 300 {
		backoffSec = 300
	}
	tag, uErr := s.txr.Pool().Exec(ctx, `
		UPDATE external_publications
		SET lease_owner = NULL, lease_expires_at = NULL, last_error_code = $2,
		    last_error_message = $3, next_retry_at = NOW() + make_interval(secs => $4), updated_at = NOW()
		WHERE id = $1 AND delivery_state = 'pending' AND lease_owner = $5
	`, c.PubID, errCode, truncate(msg, 500), backoffSec, c.WorkerID)
	if uErr == nil && tag.RowsAffected() == 1 {
		s.metrics.Inc("budde_publish_deliveries_total", "outcome", "retry", "action", c.Action)
	}
}

func (s *PublishService) failTerminal(ctx context.Context, c claimedDelivery, errCode, msg string, httpStatus, latency int, excerpt string) {
	_ = httpStatus
	_ = latency
	_ = excerpt
	// Preserve existing remote_state strictly untouched!
	tag, uErr := s.txr.Pool().Exec(ctx, `
		UPDATE external_publications
		SET delivery_state = 'failed', lease_owner = NULL, lease_expires_at = NULL,
		    last_error_code = $2, last_error_message = $3, updated_at = NOW()
		WHERE id = $1 AND delivery_state = 'pending' AND lease_owner = $4
	`, c.PubID, errCode, truncate(msg, 500), c.WorkerID)
	if uErr == nil && tag.RowsAffected() == 1 {
		s.metrics.Inc("budde_publish_deliveries_total", "outcome", "failed", "action", c.Action)
	}
}

func (s *PublishService) recordDeliveryLogResult(ctx context.Context, deliveryID string, httpStatus, latency int, errCode, excerpt string) {
	var stPtr, latPtr *int
	if httpStatus > 0 {
		stPtr = &httpStatus
	}
	if latency >= 0 {
		latPtr = &latency
	}
	var ecPtr *string
	if errCode != "" {
		ecPtr = &errCode
	}
	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE publish_delivery_logs
		SET http_status = $2, latency_ms = $3, error_code = $4, response_excerpt = $5
		WHERE delivery_id = $1
	`, deliveryID, stPtr, latPtr, ecPtr, truncate(excerpt, 2000))
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
