package lifecycle

import (
	"testing"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func TestValidateTransitionMatrix(t *testing.T) {
	allowed := [][2]Status{
		{StatusPool, StatusActive},
		{StatusPool, StatusArchived},
		{StatusActive, StatusActive},
		{StatusActive, StatusPaused},
		{StatusActive, StatusDone},
		{StatusActive, StatusPool},
		{StatusActive, StatusArchived},
		{StatusPaused, StatusActive},
		{StatusPaused, StatusDone},
		{StatusPaused, StatusPool},
		{StatusPaused, StatusArchived},
		{StatusDone, StatusActive},
		{StatusDone, StatusArchived},
		{StatusArchived, StatusPool},
		{StatusArchived, StatusActive},
		{StatusArchived, StatusPaused},
		{StatusArchived, StatusDone},
	}
	for _, pair := range allowed {
		if err := ValidateTransition(pair[0], pair[1]); err != nil {
			t.Errorf("expected %s -> %s to be allowed, got %v", pair[0], pair[1], err)
		}
	}

	forbidden := [][2]Status{
		{StatusPool, StatusDone},
		{StatusPool, StatusPaused},
		{StatusDone, StatusPaused},
		{StatusDone, StatusPool},
		{StatusArchived, StatusArchived},
	}
	for _, pair := range forbidden {
		err := ValidateTransition(pair[0], pair[1])
		ae, ok := errs.AsAppError(err)
		if !ok || ae.Code != errs.ErrInvalidLifecycleTransition {
			t.Errorf("expected ERR_INVALID_LIFECYCLE_TRANSITION for %s -> %s, got %v", pair[0], pair[1], err)
		}
	}
}

func TestComputeReviewScheduleAndNeedsReview(t *testing.T) {
	base := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	d7 := 7
	d3 := 3

	eff, due := ComputeReviewSchedule(StatusActive, ReviewInherit, nil, &d7, base)
	if eff == nil || *eff != 7 || due == nil || !due.Equal(base.Add(7*24*time.Hour)) {
		t.Fatalf("unexpected inherit schedule: eff=%v due=%v", eff, due)
	}

	needs, overdue := ComputeNeedsReview(true, false, StatusActive, due, base.Add(9*24*time.Hour))
	if !needs || overdue != 2 {
		t.Fatalf("expected needs_review=true overdue=2, got %v %d", needs, overdue)
	}

	// Non-active space or deleted node always suppresses needs_review.
	if n, _ := ComputeNeedsReview(false, false, StatusActive, due, base.Add(9*24*time.Hour)); n {
		t.Fatal("archived space must not report needs_review")
	}
	if n, _ := ComputeNeedsReview(true, true, StatusActive, due, base.Add(9*24*time.Hour)); n {
		t.Fatal("trashed node must not report needs_review")
	}

	// Non-active statuses yield nil due date.
	for _, st := range []Status{StatusPool, StatusPaused, StatusDone, StatusArchived} {
		if e, d := ComputeReviewSchedule(st, ReviewCustom, &d3, &d7, base); e != nil || d != nil {
			t.Fatalf("status %s must have nil review schedule, got %v %v", st, e, d)
		}
	}

	if err := ValidateReviewMode(ReviewCustom, nil); err == nil {
		t.Fatal("custom without override must fail")
	}
	if err := ValidateReviewMode(ReviewInherit, &d3); err == nil {
		t.Fatal("inherit with override must fail")
	}
}

func TestDefaultTemplatesValid(t *testing.T) {
	tpls := DefaultTemplates()
	if len(tpls) != 3 {
		t.Fatalf("expected 3 templates, got %d", len(tpls))
	}
	defaults := 0
	for _, tp := range tpls {
		if err := ValidateSlug(tp.Slug); err != nil {
			t.Fatalf("template slug %q: %v", tp.Slug, err)
		}
		if err := ValidateColorToken(tp.ColorToken); err != nil {
			t.Fatalf("template color %q: %v", tp.ColorToken, err)
		}
		if err := ValidateIcon(tp.Icon); err != nil {
			t.Fatalf("template icon %q: %v", tp.Icon, err)
		}
		if tp.IsDefault {
			defaults++
		}
		initials := 0
		for _, st := range tp.Stages {
			if err := ValidateSlug(st.Slug); err != nil {
				t.Fatalf("stage slug %q: %v", st.Slug, err)
			}
			if st.IsInitial {
				initials++
			}
		}
		if initials != 1 {
			t.Fatalf("template %q expected 1 initial stage, got %d", tp.Slug, initials)
		}
	}
	if defaults != 1 {
		t.Fatalf("expected 1 default template, got %d", defaults)
	}
}
