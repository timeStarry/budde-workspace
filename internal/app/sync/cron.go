package syncsvc

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronSchedule represents a parsed standard 5-field POSIX cron expression:
// minute (0-59) hour (0-23) day-of-month (1-31) month (1-12) day-of-week (0-6, 0=Sunday, 7=Sunday).
type CronSchedule struct {
	expr       string
	minute     [60]bool
	hour       [24]bool
	dom        [32]bool
	month      [13]bool
	dow        [7]bool
	domWild    bool
	dowWild    bool
}

// ParseCron validates and compiles a 5-field cron expression.
func ParseCron(raw string) (*CronSchedule, error) {
	expr := strings.TrimSpace(raw)
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have exactly 5 fields (minute hour dom month dow)")
	}
	cs := &CronSchedule{
		expr:    strings.Join(fields, " "),
		domWild: fields[2] == "*",
		dowWild: fields[4] == "*",
	}
	if err := parseCronField(fields[0], 0, 59, false, cs.minute[:]); err != nil {
		return nil, fmt.Errorf("minute field: %w", err)
	}
	if err := parseCronField(fields[1], 0, 23, false, cs.hour[:]); err != nil {
		return nil, fmt.Errorf("hour field: %w", err)
	}
	if err := parseCronField(fields[2], 1, 31, false, cs.dom[:]); err != nil {
		return nil, fmt.Errorf("day-of-month field: %w", err)
	}
	if err := parseCronField(fields[3], 1, 12, false, cs.month[:]); err != nil {
		return nil, fmt.Errorf("month field: %w", err)
	}
	if err := parseCronField(fields[4], 0, 7, true, cs.dow[:]); err != nil {
		return nil, fmt.Errorf("day-of-week field: %w", err)
	}
	return cs, nil
}

func parseCronField(field string, minVal, maxVal int, wrapSevenToZero bool, dst []bool) error {
	if field == "" {
		return fmt.Errorf("empty field")
	}
	matchedAny := false
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("empty list element")
		}
		step := 1
		rangePart := part
		if base, stepStr, hasStep := strings.Cut(part, "/"); hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return fmt.Errorf("invalid step %q", stepStr)
			}
			step = n
			rangePart = base
		}

		var start, end int
		if rangePart == "*" {
			start = minVal
			end = maxVal
			if wrapSevenToZero {
				end = 6
			}
		} else if aStr, bStr, hasDash := strings.Cut(rangePart, "-"); hasDash {
			a, err1 := strconv.Atoi(aStr)
			b, err2 := strconv.Atoi(bStr)
			if err1 != nil || err2 != nil || a < minVal || b > maxVal || a > b {
				return fmt.Errorf("invalid range %q", rangePart)
			}
			start, end = a, b
		} else {
			v, err := strconv.Atoi(rangePart)
			if err != nil || v < minVal || v > maxVal {
				return fmt.Errorf("value %q out of bounds [%d..%d]", rangePart, minVal, maxVal)
			}
			start = v
			if strings.Contains(part, "/") {
				end = maxVal
				if wrapSevenToZero {
					end = 6
				}
			} else {
				end = v
			}
		}

		for v := start; v <= end; v += step {
			idx := v
			if wrapSevenToZero && idx == 7 {
				idx = 0
			}
			if idx >= 0 && idx < len(dst) {
				dst[idx] = true
				matchedAny = true
			}
		}
	}
	if !matchedAny {
		return fmt.Errorf("no valid values selected")
	}
	return nil
}

// Matches reports whether t (truncated to minute) satisfies the cron schedule.
func (c *CronSchedule) Matches(t time.Time) bool {
	if !c.minute[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}
	domMatch := c.dom[t.Day()]
	dowMatch := c.dow[int(t.Weekday())]
	switch {
	case c.domWild && c.dowWild:
		return true
	case c.domWild:
		return dowMatch
	case c.dowWild:
		return domMatch
	default:
		// Standard Vixie cron OR semantics when both DOM and DOW are explicitly specified.
		return domMatch || dowMatch
	}
}

// MostRecentAtOrBefore returns the latest scheduled minute <= now (searching up to 366 days back).
func (c *CronSchedule) MostRecentAtOrBefore(now time.Time) (time.Time, bool) {
	cur := now.Truncate(time.Minute)
	limit := cur.Add(-366 * 24 * time.Hour)
	for !cur.Before(limit) {
		if !c.month[int(cur.Month())] {
			// Jump to the last minute of the previous month.
			firstOfMonth := time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, cur.Location())
			cur = firstOfMonth.Add(-time.Minute)
			continue
		}
		if !c.dayMatches(cur) {
			startOfDay := time.Date(cur.Year(), cur.Month(), cur.Day(), 0, 0, 0, 0, cur.Location())
			cur = startOfDay.Add(-time.Minute)
			continue
		}
		if !c.hour[cur.Hour()] {
			startOfHour := time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), 0, 0, 0, cur.Location())
			cur = startOfHour.Add(-time.Minute)
			continue
		}
		if c.minute[cur.Minute()] {
			return cur, true
		}
		cur = cur.Add(-time.Minute)
	}
	return time.Time{}, false
}

// NextAfter returns up to count upcoming scheduled times strictly after ref (searching up to 366 days ahead).
func (c *CronSchedule) NextAfter(ref time.Time, count int) []time.Time {
	if count <= 0 {
		return nil
	}
	out := make([]time.Time, 0, count)
	cur := ref.Truncate(time.Minute).Add(time.Minute)
	limit := cur.Add(366 * 24 * time.Hour)
	for len(out) < count && !cur.After(limit) {
		if !c.month[int(cur.Month())] {
			cur = time.Date(cur.Year(), cur.Month()+1, 1, 0, 0, 0, 0, cur.Location())
			continue
		}
		if !c.dayMatches(cur) {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day()+1, 0, 0, 0, 0, cur.Location())
			continue
		}
		if !c.hour[cur.Hour()] {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour()+1, 0, 0, 0, cur.Location())
			continue
		}
		if c.minute[cur.Minute()] {
			out = append(out, cur)
		}
		cur = cur.Add(time.Minute)
	}
	return out
}

func (c *CronSchedule) dayMatches(t time.Time) bool {
	switch {
	case c.domWild && c.dowWild:
		return true
	case c.domWild:
		return c.dow[int(t.Weekday())]
	case c.dowWild:
		return c.dom[t.Day()]
	default:
		return c.dom[t.Day()] || c.dow[int(t.Weekday())]
	}
}
