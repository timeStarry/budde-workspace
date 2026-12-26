package auth

import "testing"

func TestHeatmapThresholdsAndLevels(t *testing.T) {
	t1, t2, t3 := computeHeatmapThresholds(nil)
	if heatmapLevel(0, t1, t2, t3) != 0 {
		t.Fatalf("expected level 0 for count 0")
	}
	if heatmapLevel(1, t1, t2, t3) != 1 {
		t.Fatalf("expected level 1 for count 1")
	}

	// Skewed distribution with an outlier day (e.g. 50) should still separate normal active days.
	samples := []int{1, 1, 1, 2, 2, 3, 4, 5, 7, 50}
	t1, t2, t3 = computeHeatmapThresholds(samples)
	if !(t1 >= 1 && t2 > t1 && t3 > t2) {
		t.Fatalf("expected strictly increasing thresholds, got %d, %d, %d", t1, t2, t3)
	}
	if lvl := heatmapLevel(50, t1, t2, t3); lvl != 4 {
		t.Fatalf("expected outlier day to map to level 4, got %d", lvl)
	}
	if lvl := heatmapLevel(1, t1, t2, t3); lvl != 1 {
		t.Fatalf("expected minimum active day to map to level 1, got %d", lvl)
	}
}
