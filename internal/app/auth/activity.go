package auth

import (
	"context"
	"sort"
	"time"
)

// ActivityDay summarizes workspace writing activity for a single local calendar date.
type ActivityDay struct {
	Date         string `json:"date"`
	Count        int    `json:"count"`
	CreatedCount int    `json:"created_count"`
	EditCount    int    `json:"edit_count"`
	Level        int    `json:"level"`
}

// ActivityHeatmapSummary provides high-level personal workspace metrics for the heatmap window.
type ActivityHeatmapSummary struct {
	TotalDocs       int   `json:"total_docs"`
	TotalWords      int64 `json:"total_words"`
	TotalSpaces     int   `json:"total_spaces"`
	ActiveDays      int   `json:"active_days"`
	TotalActivities int   `json:"total_activities"`
	CurrentStreak   int   `json:"current_streak"`
	LongestStreak   int   `json:"longest_streak"`
	MaxDailyCount   int   `json:"max_daily_count"`
}

// ActivityHeatmapResponse returns daily contribution cells and aggregate workspace statistics.
type ActivityHeatmapResponse struct {
	StartDate       string                 `json:"start_date"`
	EndDate         string                 `json:"end_date"`
	Days            int                    `json:"days"`
	TZOffsetMinutes int                    `json:"tz_offset_minutes"`
	Summary         ActivityHeatmapSummary `json:"summary"`
	Daily           []ActivityDay          `json:"daily"`
}

// GetActivityHeatmap aggregates daily document creation and edit activity over the requested window.
// tzOffsetMinutes is minutes east of UTC (e.g. +480 for UTC+8, -300 for UTC-5).
func (s *Service) GetActivityHeatmap(ctx context.Context, days int, tzOffsetMinutes int) (ActivityHeatmapResponse, error) {
	if days < 30 {
		days = 365
	}
	if days > 366 {
		days = 366
	}
	if tzOffsetMinutes < -720 || tzOffsetMinutes > 840 {
		tzOffsetMinutes = 0
	}

	loc := time.FixedZone("client", tzOffsetMinutes*60)
	nowLocal := time.Now().In(loc)
	endDay := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	startDay := endDay.AddDate(0, 0, -(days - 1))
	startUTC := startDay.UTC()
	endExclusiveUTC := endDay.AddDate(0, 0, 1).UTC()

	var summary ActivityHeatmapSummary
	if err := s.txr.Pool().QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM nodes n JOIN spaces s ON s.id = n.space_id WHERE n.deleted_at IS NULL AND s.status <> 'trashed'),
			(SELECT COALESCE(SUM(n.word_count), 0) FROM nodes n JOIN spaces s ON s.id = n.space_id WHERE n.deleted_at IS NULL AND s.status <> 'trashed'),
			(SELECT COUNT(*) FROM spaces WHERE status <> 'trashed')
	`).Scan(&summary.TotalDocs, &summary.TotalWords, &summary.TotalSpaces); err != nil {
		return ActivityHeatmapResponse{}, err
	}

	type dayBucket struct {
		created int
		edits   int
	}
	buckets := make(map[string]*dayBucket, days)
	ensure := func(key string) *dayBucket {
		b, ok := buckets[key]
		if !ok {
			b = &dayBucket{}
			buckets[key] = b
		}
		return b
	}

	// 1. Count document creations and authentic historical updates from active nodes.
	// Using nodes.created_at / nodes.updated_at preserves authentic historical timelines even after batch imports.
	nodeRows, err := s.txr.Pool().Query(ctx, `
		SELECT n.id, n.created_at, n.updated_at
		FROM nodes n
		JOIN spaces s ON s.id = n.space_id
		WHERE n.deleted_at IS NULL
		  AND s.status <> 'trashed'
		  AND (
		      (n.created_at >= $1 AND n.created_at < $2)
		      OR (n.updated_at >= $1 AND n.updated_at < $2)
		  )
	`, startUTC, endExclusiveUTC)
	if err != nil {
		return ActivityHeatmapResponse{}, err
	}
	defer nodeRows.Close()

	historicalEditNodes := make(map[string]map[string]struct{})
	for nodeRows.Next() {
		var nodeID string
		var createdAt, updatedAt time.Time
		if err := nodeRows.Scan(&nodeID, &createdAt, &updatedAt); err != nil {
			return ActivityHeatmapResponse{}, err
		}
		cLocal := createdAt.In(loc)
		cKey := cLocal.Format("2006-01-02")
		if !createdAt.Before(startUTC) && createdAt.Before(endExclusiveUTC) {
			ensure(cKey).created++
		}
		uLocal := updatedAt.In(loc)
		uKey := uLocal.Format("2006-01-02")
		if !updatedAt.Before(startUTC) && updatedAt.Before(endExclusiveUTC) && uKey != cKey {
			m, ok := historicalEditNodes[uKey]
			if !ok {
				m = make(map[string]struct{})
				historicalEditNodes[uKey] = m
			}
			m[nodeID] = struct{}{}
		}
	}
	if err := nodeRows.Err(); err != nil {
		return ActivityHeatmapResponse{}, err
	}

	// 2. Count genuine post-creation revisions (excluding import/migration synthetic revisions).
	revRows, err := s.txr.Pool().Query(ctx, `
		SELECT nr.node_id, nr.created_at
		FROM node_revisions nr
		JOIN nodes n ON n.id = nr.node_id
		JOIN spaces s ON s.id = n.space_id
		WHERE n.deleted_at IS NULL
		  AND s.status <> 'trashed'
		  AND nr.revision_number > 1
		  AND nr.change_source NOT IN ('import_batch', 'system_migration')
		  AND nr.created_at >= $1 AND nr.created_at < $2
	`, startUTC, endExclusiveUTC)
	if err != nil {
		return ActivityHeatmapResponse{}, err
	}
	defer revRows.Close()

	revSeen := make(map[string]map[string]struct{})
	for revRows.Next() {
		var nodeID string
		var revAt time.Time
		if err := revRows.Scan(&nodeID, &revAt); err != nil {
			return ActivityHeatmapResponse{}, err
		}
		dKey := revAt.In(loc).Format("2006-01-02")
		ensure(dKey).edits++
		m, ok := revSeen[dKey]
		if !ok {
			m = make(map[string]struct{})
			revSeen[dKey] = m
		}
		m[nodeID] = struct{}{}
	}
	if err := revRows.Err(); err != nil {
		return ActivityHeatmapResponse{}, err
	}

	// Merge historical updated_at edits for nodes that don't already have a real revision on that date.
	for dKey, nodeSet := range historicalEditNodes {
		seen := revSeen[dKey]
		for nid := range nodeSet {
			if seen != nil {
				if _, ok := seen[nid]; ok {
					continue
				}
			}
			ensure(dKey).edits++
		}
	}

	// 3. Build contiguous day array and compute summary + streaks + intensity levels.
	daily := make([]ActivityDay, 0, days)
	positiveCounts := make([]int, 0, days)
	runStreak := 0
	for i := 0; i < days; i++ {
		d := startDay.AddDate(0, 0, i)
		key := d.Format("2006-01-02")
		b := buckets[key]
		created, edits := 0, 0
		if b != nil {
			created = b.created
			edits = b.edits
		}
		total := created + edits
		if total > 0 {
			summary.ActiveDays++
			summary.TotalActivities += total
			if total > summary.MaxDailyCount {
				summary.MaxDailyCount = total
			}
			positiveCounts = append(positiveCounts, total)
			runStreak++
			if runStreak > summary.LongestStreak {
				summary.LongestStreak = runStreak
			}
		} else {
			runStreak = 0
		}
		daily = append(daily, ActivityDay{
			Date:         key,
			Count:        total,
			CreatedCount: created,
			EditCount:    edits,
		})
	}

	// Current streak: count backwards from today, allowing today to be 0 if yesterday was active.
	idx := len(daily) - 1
	if idx >= 0 && daily[idx].Count == 0 {
		idx--
	}
	for idx >= 0 && daily[idx].Count > 0 {
		summary.CurrentStreak++
		idx--
	}

	// Assign 0..4 heatmap intensity levels using robust quantiles so outlier days don't wash out normal days.
	t1, t2, t3 := computeHeatmapThresholds(positiveCounts)
	for i := range daily {
		daily[i].Level = heatmapLevel(daily[i].Count, t1, t2, t3)
	}

	return ActivityHeatmapResponse{
		StartDate:       startDay.Format("2006-01-02"),
		EndDate:         endDay.Format("2006-01-02"),
		Days:            days,
		TZOffsetMinutes: tzOffsetMinutes,
		Summary:         summary,
		Daily:           daily,
	}, nil
}

func computeHeatmapThresholds(positive []int) (int, int, int) {
	if len(positive) == 0 {
		return 1, 2, 4
	}
	sorted := make([]int, len(positive))
	copy(sorted, positive)
	sort.Ints(sorted)
	q := func(p float64) int {
		pos := int(float64(len(sorted)-1) * p)
		if pos < 0 {
			pos = 0
		}
		if pos >= len(sorted) {
			pos = len(sorted) - 1
		}
		return sorted[pos]
	}
	t1 := q(0.30)
	t2 := q(0.65)
	t3 := q(0.88)
	if t1 < 1 {
		t1 = 1
	}
	if t2 <= t1 {
		t2 = t1 + 1
	}
	if t3 <= t2 {
		t3 = t2 + 1
	}
	return t1, t2, t3
}

func heatmapLevel(count, t1, t2, t3 int) int {
	if count <= 0 {
		return 0
	}
	if count <= t1 {
		return 1
	}
	if count <= t2 {
		return 2
	}
	if count <= t3 {
		return 3
	}
	return 4
}
