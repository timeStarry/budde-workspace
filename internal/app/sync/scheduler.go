package syncsvc

import (
	"context"
	"time"
)

// RunScheduler polls active sync/backup policies every 15 seconds until ctx is cancelled.
func (s *Service) RunScheduler(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.RunSchedulerTick(ctx, now)
		}
	}
}

type schedTargetRow struct {
	id             string
	mode           string
	scopeMode      string
	spaceIDs       []string
	schedulePreset string
	debounceSec    int
	lastOutboxID   int64
	lastRunAt      *time.Time
	createdAt      time.Time
}

// RunSchedulerTick evaluates all active policies against now and triggers due runs.
func (s *Service) RunSchedulerTick(ctx context.Context, now time.Time) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, mode, scope_mode, space_ids, schedule_preset, debounce_sec, last_outbox_id, last_run_at, created_at
		FROM sync_targets
		WHERE enabled = TRUE
		  AND status NOT IN ('running', 'paused', 'auth_error')
		  AND schedule_preset <> 'manual'
		ORDER BY created_at ASC
	`)
	if err != nil {
		return
	}
	var targets []schedTargetRow
	for rows.Next() {
		var r schedTargetRow
		if err := rows.Scan(&r.id, &r.mode, &r.scopeMode, &r.spaceIDs, &r.schedulePreset, &r.debounceSec, &r.lastOutboxID, &r.lastRunAt, &r.createdAt); err == nil {
			targets = append(targets, r)
		}
	}
	rows.Close()

	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		trigger := s.evaluateSchedule(ctx, t, now)
		if trigger == "" {
			continue
		}
		_, _ = s.TriggerRun(ctx, t.id, trigger)
	}
}

func (s *Service) evaluateSchedule(ctx context.Context, t schedTargetRow, now time.Time) string {
	switch t.schedulePreset {
	case "on_change":
		if t.mode != "readable_mirror" {
			return ""
		}
		var minOcc, maxOcc *time.Time
		var maxID int64
		err := s.txr.Pool().QueryRow(ctx, `
			SELECT MIN(occurred_at), MAX(occurred_at), COALESCE(MAX(id), 0)
			FROM sync_outbox_events
			WHERE id > $1
			  AND ($2 = 'all_spaces' OR space_id = ANY($3) OR source_space_id = ANY($3))
		`, t.lastOutboxID, t.scopeMode, t.spaceIDs).Scan(&minOcc, &maxOcc, &maxID)
		if err == nil && maxID > 0 && minOcc != nil && maxOcc != nil {
			deb := time.Duration(t.debounceSec) * time.Second
			if deb <= 0 {
				deb = 30 * time.Second
			}
			if now.Sub(*maxOcc) >= deb || now.Sub(*minOcc) >= 2*deb {
				return "debounce_event"
			}
		}
		boundary := mostRecentDaily03(now)
		if boundary.After(t.createdAt) && (t.lastRunAt == nil || t.lastRunAt.Before(boundary)) {
			return "scheduled_reconcile"
		}
		return ""

	case "every_6h":
		if t.lastRunAt == nil {
			if now.Sub(t.createdAt) >= 6*time.Hour {
				return "scheduled_reconcile"
			}
			return ""
		}
		if now.Sub(*t.lastRunAt) >= 6*time.Hour {
			return "scheduled_reconcile"
		}
		return ""

	case "daily_03":
		boundary := mostRecentDaily03(now)
		if boundary.After(t.createdAt) && (t.lastRunAt == nil || t.lastRunAt.Before(boundary)) {
			if t.mode == "full_snapshot" {
				return "scheduled_snapshot"
			}
			return "scheduled_reconcile"
		}
		return ""

	case "weekly_sun_03":
		boundary := mostRecentWeeklySun03(now)
		if boundary.After(t.createdAt) && (t.lastRunAt == nil || t.lastRunAt.Before(boundary)) {
			return "scheduled_snapshot"
		}
		return ""

	default:
		return ""
	}
}

func mostRecentDaily03(now time.Time) time.Time {
	loc := now.Location()
	b := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, loc)
	if now.Before(b) {
		b = b.AddDate(0, 0, -1)
	}
	return b
}

func mostRecentWeeklySun03(now time.Time) time.Time {
	loc := now.Location()
	daysSinceSun := int(now.Weekday()) // Sunday == 0
	b := time.Date(now.Year(), now.Month(), now.Day()-daysSinceSun, 3, 0, 0, 0, loc)
	if now.Before(b) {
		b = b.AddDate(0, 0, -7)
	}
	return b
}
