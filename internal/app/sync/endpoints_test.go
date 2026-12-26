package syncsvc

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/timeStarry/budde-workspace/internal/infra/storage"
)

type memDriver struct {
	objects map[string][]byte
}

func (m *memDriver) Put(_ context.Context, key string, data []byte, _, _ string) (string, error) {
	m.objects[key] = append([]byte(nil), data...)
	return "etag", nil
}
func (m *memDriver) Get(_ context.Context, key string) ([]byte, error) {
	b, ok := m.objects[key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return b, nil
}
func (m *memDriver) Head(_ context.Context, key string) (storage.ObjectMeta, error) {
	b, ok := m.objects[key]
	if !ok {
		return storage.ObjectMeta{}, storage.ErrObjectNotFound
	}
	return storage.ObjectMeta{Key: key, Size: int64(len(b))}, nil
}
func (m *memDriver) List(_ context.Context, prefix string) ([]storage.ObjectMeta, error) {
	var out []storage.ObjectMeta
	for k, v := range m.objects {
		if strings.HasPrefix(k, prefix) {
			out = append(out, storage.ObjectMeta{Key: k, Size: int64(len(v))})
		}
	}
	return out, nil
}
func (m *memDriver) Delete(_ context.Context, key string) error {
	delete(m.objects, key)
	return nil
}
func (m *memDriver) TestConnection(context.Context) storage.ConnectionDiagnostic {
	return storage.ConnectionDiagnostic{OK: true}
}
func (m *memDriver) Close() error { return nil }

func TestCleanSubPath(t *testing.T) {
	valid := []struct{ in, want string }{
		{"", ""},
		{"   ", ""},
		{"/mirror/", "mirror"},
		{"mirror\\tech-docs", "mirror/tech-docs"},
		{"snapshots/full", "snapshots/full"},
	}
	for _, tc := range valid {
		got, err := CleanSubPath(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("CleanSubPath(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	invalid := []string{"../escape", "a/../b", "a/./b", "a//b", "c:/win", "bad\x00path", strings.Repeat("a", 201)}
	for _, in := range invalid {
		if got, err := CleanSubPath(in); err == nil {
			t.Fatalf("CleanSubPath(%q) expected error, got %q", in, got)
		}
	}
}

func TestComposeDriverConfig(t *testing.T) {
	loc := ComposeDriverConfig("local_fs", storage.DriverConfig{RootPath: "/data/archive"}, "mirror/tech")
	wantLoc := filepath.Join("/data/archive", filepath.FromSlash("mirror/tech"))
	if loc.RootPath != wantLoc {
		t.Fatalf("local_fs compose = %q, want %q", loc.RootPath, wantLoc)
	}
	s3 := ComposeDriverConfig("s3_compatible", storage.DriverConfig{Bucket: "b", Prefix: "/base/"}, "snapshots/full")
	if s3.Prefix != "base/snapshots/full" {
		t.Fatalf("s3 compose prefix = %q, want base/snapshots/full", s3.Prefix)
	}
	s3Empty := ComposeDriverConfig("s3_compatible", storage.DriverConfig{Bucket: "b"}, "mirror")
	if s3Empty.Prefix != "mirror" {
		t.Fatalf("s3 empty base compose = %q, want mirror", s3Empty.Prefix)
	}
}

func TestValidatePolicySchedule(t *testing.T) {
	if got, err := validatePolicySchedule("readable_mirror", ""); err != nil || got != "manual" {
		t.Fatalf("expected manual default, got %q %v", got, err)
	}
	for _, mode := range []string{"readable_mirror", "full_snapshot"} {
		for _, p := range []string{"manual", "on_change", "cron", "every_6h", "daily_03", "weekly_sun_03"} {
			if _, err := validatePolicySchedule(mode, p); err != nil {
				t.Fatalf("%s should allow %q: %v", mode, p, err)
			}
		}
		if _, err := validatePolicySchedule(mode, "invalid_preset"); err == nil {
			t.Fatalf("%s should reject invalid_preset", mode)
		}
	}
}

func TestParseCronAndBoundaries(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)

	// Every 6 hours on the hour: 0 */6 * * *
	cs, err := ParseCron("0 */6 * * *")
	if err != nil {
		t.Fatalf("ParseCron every 6h: %v", err)
	}
	now := time.Date(2026, 12, 27, 14, 25, 0, 0, loc)
	prev, ok := cs.MostRecentAtOrBefore(now)
	if !ok || !prev.Equal(time.Date(2026, 12, 27, 12, 0, 0, 0, loc)) {
		t.Fatalf("expected 12:00, got %v (ok=%v)", prev, ok)
	}
	next := cs.NextAfter(now, 3)
	if len(next) != 3 || !next[0].Equal(time.Date(2026, 12, 27, 18, 0, 0, 0, loc)) || !next[1].Equal(time.Date(2026, 12, 28, 0, 0, 0, 0, loc)) {
		t.Fatalf("unexpected NextAfter: %+v", next)
	}

	// Sunday 03:30 using 7 as Sunday
	csSun, err := ParseCron("30 3 * * 7")
	if err != nil {
		t.Fatalf("ParseCron sun: %v", err)
	}
	wed := time.Date(2026, 12, 23, 10, 0, 0, 0, loc)
	prevSun, ok := csSun.MostRecentAtOrBefore(wed)
	if !ok || !prevSun.Equal(time.Date(2026, 12, 20, 3, 30, 0, 0, loc)) {
		t.Fatalf("expected 2026-12-20 03:30, got %v (ok=%v)", prevSun, ok)
	}

	// Invalid expressions must fail cleanly
	for _, bad := range []string{"", "* * *", "60 * * * *", "* 24 * * *", "*/0 * * * *", "5-2 * * * *"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("expected ParseCron(%q) to fail", bad)
		}
	}
}

func TestScheduleBoundaries(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	// Wednesday 2026-12-23 02:30 -> daily_03 is 2026-12-22 03:00; weekly_sun_03 is 2026-12-20 03:00
	t1 := time.Date(2026, 12, 23, 2, 30, 0, 0, loc)
	if got := mostRecentDaily03(t1); !got.Equal(time.Date(2026, 12, 22, 3, 0, 0, 0, loc)) {
		t.Fatalf("daily03 before 03:00 = %v", got)
	}
	if got := mostRecentWeeklySun03(t1); !got.Equal(time.Date(2026, 12, 20, 3, 0, 0, 0, loc)) {
		t.Fatalf("weeklySun03 wed = %v", got)
	}
	// Sunday 2026-12-27 02:00 -> previous Sunday 2026-12-20 03:00
	t2 := time.Date(2026, 12, 27, 2, 0, 0, 0, loc)
	if got := mostRecentWeeklySun03(t2); !got.Equal(time.Date(2026, 12, 20, 3, 0, 0, 0, loc)) {
		t.Fatalf("weeklySun03 sun before 03:00 = %v", got)
	}
	// Sunday 2026-12-27 04:00 -> same day 03:00
	t3 := time.Date(2026, 12, 27, 4, 0, 0, 0, loc)
	if got := mostRecentWeeklySun03(t3); !got.Equal(time.Date(2026, 12, 27, 3, 0, 0, 0, loc)) {
		t.Fatalf("weeklySun03 sun after 03:00 = %v", got)
	}
}

func TestPruneOldSnapshotsPreservesLatestAndCAS(t *testing.T) {
	drv := &memDriver{objects: map[string][]byte{
		"snapshots/latest.json":                                  []byte(`{}`),
		"snapshots/assets_cas/plain/ab/abcdef.bin":               []byte(`blob`),
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA1/manifest.json": []byte(`1`),
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA1/db.zst":        []byte(`1`),
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA2/manifest.json": []byte(`2`),
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA3/manifest.json": []byte(`3`),
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA4/manifest.json": []byte(`4`),
	}}
	s := &Service{}
	s.pruneOldSnapshots(context.Background(), drv, "01ARZ3NDEKTSV4RRFFQ69G5FA4", 2)

	if _, ok := drv.objects["snapshots/latest.json"]; !ok {
		t.Fatal("latest.json must never be deleted")
	}
	if _, ok := drv.objects["snapshots/assets_cas/plain/ab/abcdef.bin"]; !ok {
		t.Fatal("assets_cas must never be deleted")
	}
	var remaining []string
	for k := range drv.objects {
		if strings.HasPrefix(k, "snapshots/runs/") {
			remaining = append(remaining, k)
		}
	}
	sort.Strings(remaining)
	want := []string{
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA3/manifest.json",
		"snapshots/runs/01ARZ3NDEKTSV4RRFFQ69G5FA4/manifest.json",
	}
	if len(remaining) != len(want) || remaining[0] != want[0] || remaining[1] != want[1] {
		t.Fatalf("remaining runs = %v, want %v", remaining, want)
	}
}
