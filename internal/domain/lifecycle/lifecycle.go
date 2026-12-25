package lifecycle

import (
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

// Status defines the five orthogonal lifecycle statuses (PRD-03 §2.2).
type Status string

const (
	StatusPool     Status = "pool"
	StatusActive   Status = "active"
	StatusPaused   Status = "paused"
	StatusDone     Status = "done"
	StatusArchived Status = "archived"
)

// EntryPresentation controls L1 lightweight capture card vs expanded doc presentation.
type EntryPresentation string

const (
	PresentationCard     EntryPresentation = "card"
	PresentationExpanded EntryPresentation = "expanded"
)

// ReviewMode configures per-node review cadence inheritance.
type ReviewMode string

const (
	ReviewInherit  ReviewMode = "inherit"
	ReviewCustom   ReviewMode = "custom"
	ReviewDisabled ReviewMode = "disabled"
)

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

var validColorTokens = map[string]bool{
	"accent-blue":   true,
	"accent-teal":   true,
	"accent-green":  true,
	"accent-amber":  true,
	"accent-orange": true,
	"accent-rose":   true,
	"accent-purple": true,
	"accent-slate":  true,
}

var validIcons = map[string]bool{
	"book-open":     true,
	"layers":        true,
	"check-circle-2": true,
	"compass":       true,
	"sparkles":      true,
	"flask-conical": true,
	"target":        true,
	"lightbulb":     true,
	"file-text":     true,
	"rocket":        true,
	"wrench":        true,
	"bookmark":      true,
}

// ValidateStatus checks that s is a canonical lifecycle status.
func ValidateStatus(s Status) error {
	switch s {
	case StatusPool, StatusActive, StatusPaused, StatusDone, StatusArchived:
		return nil
	default:
		return errs.New(errs.ErrValidationFailed, "invalid lifecycle status")
	}
}

// ValidatePresentation checks entry_presentation.
func ValidatePresentation(p EntryPresentation) error {
	switch p {
	case PresentationCard, PresentationExpanded:
		return nil
	default:
		return errs.New(errs.ErrValidationFailed, "invalid entry_presentation")
	}
}

// ValidateReviewMode checks review_mode and override consistency (INV-LC-04).
func ValidateReviewMode(mode ReviewMode, overrideDays *int) error {
	switch mode {
	case ReviewInherit, ReviewDisabled:
		if overrideDays != nil {
			return errs.New(errs.ErrValidationFailed, "review_days_override must be null unless review_mode is custom")
		}
		return nil
	case ReviewCustom:
		if overrideDays == nil || *overrideDays < 1 || *overrideDays > 365 {
			return errs.New(errs.ErrValidationFailed, "review_days_override must be between 1 and 365 when review_mode is custom")
		}
		return nil
	default:
		return errs.New(errs.ErrValidationFailed, "invalid review_mode")
	}
}

// ValidateSlug checks item_type / lifecycle_stage slug syntax.
func ValidateSlug(slug string) error {
	if !slugRE.MatchString(strings.TrimSpace(slug)) {
		return errs.New(errs.ErrValidationFailed, "slug must match ^[a-z0-9][a-z0-9-]{0,39}$")
	}
	return nil
}

// ValidateColorToken validates a DESIGN.md controlled semantic accent token.
func ValidateColorToken(tok string) error {
	if !validColorTokens[strings.TrimSpace(tok)] {
		return errs.New(errs.ErrValidationFailed, "invalid lifecycle color_token")
	}
	return nil
}

// ValidateIcon validates an item type icon against the curated allowlist.
func ValidateIcon(icon string) error {
	if !validIcons[strings.TrimSpace(icon)] {
		return errs.New(errs.ErrValidationFailed, "invalid lifecycle icon")
	}
	return nil
}

// ValidateDefaultReviewDays checks optional ItemType.default_review_days bounds.
func ValidateDefaultReviewDays(days *int) error {
	if days != nil && (*days < 1 || *days > 365) {
		return errs.New(errs.ErrValidationFailed, "default_review_days must be between 1 and 365")
	}
	return nil
}

// ValidateTransition enforces the PRD-03 §3.2 state machine matrix.
// Forbidden direct jumps: pool->done, pool->paused, done->paused, done->pool, archived->archived.
func ValidateTransition(from, to Status) error {
	if err := ValidateStatus(from); err != nil {
		return err
	}
	if err := ValidateStatus(to); err != nil {
		return err
	}
	if from == to {
		if from == StatusArchived {
			return errs.New(errs.ErrInvalidLifecycleTransition, "node is already archived")
		}
		return nil
	}
	switch from {
	case StatusPool:
		if to == StatusActive || to == StatusArchived {
			return nil
		}
	case StatusActive:
		if to == StatusPaused || to == StatusDone || to == StatusPool || to == StatusArchived {
			return nil
		}
	case StatusPaused:
		if to == StatusActive || to == StatusDone || to == StatusPool || to == StatusArchived {
			return nil
		}
	case StatusDone:
		if to == StatusActive || to == StatusArchived {
			return nil
		}
	case StatusArchived:
		if to == StatusPool || to == StatusActive || to == StatusPaused || to == StatusDone {
			return nil
		}
	}
	return errs.New(errs.ErrInvalidLifecycleTransition, "invalid lifecycle transition from "+string(from)+" to "+string(to))
}

// ComputeReviewSchedule returns (effective_review_days, next_review_due_at) satisfying INV-LC-04.
func ComputeReviewSchedule(
	status Status,
	mode ReviewMode,
	overrideDays *int,
	defaultTypeDays *int,
	lastReviewedAt time.Time,
) (*int, *time.Time) {
	if status != StatusActive || mode == ReviewDisabled {
		return nil, nil
	}
	var eff *int
	switch mode {
	case ReviewCustom:
		if overrideDays != nil && *overrideDays >= 1 && *overrideDays <= 365 {
			v := *overrideDays
			eff = &v
		}
	case ReviewInherit:
		if defaultTypeDays != nil && *defaultTypeDays >= 1 && *defaultTypeDays <= 365 {
			v := *defaultTypeDays
			eff = &v
		}
	}
	if eff == nil {
		return nil, nil
	}
	due := lastReviewedAt.UTC().Add(time.Duration(*eff) * 24 * time.Hour)
	return eff, &due
}

// ComputeNeedsReview returns (needs_review, overdue_days) strictly honoring PRD-03 §3.4.
func ComputeNeedsReview(
	spaceActive bool,
	deleted bool,
	status Status,
	nextDue *time.Time,
	now time.Time,
) (bool, int) {
	if !spaceActive || deleted || status != StatusActive || nextDue == nil {
		return false, 0
	}
	nowUTC := now.UTC()
	dueUTC := nextDue.UTC()
	if nowUTC.Before(dueUTC) {
		return false, 0
	}
	overdue := int(math.Floor(nowUTC.Sub(dueUTC).Seconds() / 86400.0))
	if overdue < 0 {
		overdue = 0
	}
	return true, overdue
}

// StageTemplate defines a seed LifecycleStage.
type StageTemplate struct {
	Slug       string
	Name       string
	ColorToken string
	SortOrder  int
	IsInitial  bool
}

// TypeTemplate defines a seed ItemType with its ordered stages.
type TypeTemplate struct {
	Slug              string
	Name              string
	ColorToken        string
	Icon              string
	DefaultReviewDays int
	SortOrder         int
	IsDefault         bool
	Stages            []StageTemplate
}

// DefaultTemplates returns the 3 domain-neutral templates seeded when a space enables lifecycle.
func DefaultTemplates() []TypeTemplate {
	return []TypeTemplate{
		{
			Slug:              "research-writing",
			Name:              "研究与写作",
			ColorToken:        "accent-blue",
			Icon:              "book-open",
			DefaultReviewDays: 7,
			SortOrder:         10,
			IsDefault:         true,
			Stages: []StageTemplate{
				{Slug: "topic", Name: "选题", ColorToken: "accent-blue", SortOrder: 10, IsInitial: true},
				{Slug: "research", Name: "调研", ColorToken: "accent-blue", SortOrder: 20},
				{Slug: "drafting", Name: "起草", ColorToken: "accent-blue", SortOrder: 30},
				{Slug: "review", Name: "审校", ColorToken: "accent-blue", SortOrder: 40},
			},
		},
		{
			Slug:              "project-build",
			Name:              "项目与构建",
			ColorToken:        "accent-teal",
			Icon:              "layers",
			DefaultReviewDays: 5,
			SortOrder:         20,
			IsDefault:         false,
			Stages: []StageTemplate{
				{Slug: "ideation", Name: "构思", ColorToken: "accent-teal", SortOrder: 10, IsInitial: true},
				{Slug: "design", Name: "设计", ColorToken: "accent-teal", SortOrder: 20},
				{Slug: "build", Name: "实施", ColorToken: "accent-teal", SortOrder: 30},
				{Slug: "verify", Name: "验证", ColorToken: "accent-teal", SortOrder: 40},
			},
		},
		{
			Slug:              "task-followup",
			Name:              "事务与跟进",
			ColorToken:        "accent-amber",
			Icon:              "check-circle-2",
			DefaultReviewDays: 3,
			SortOrder:         30,
			IsDefault:         false,
			Stages: []StageTemplate{
				{Slug: "todo", Name: "待处理", ColorToken: "accent-amber", SortOrder: 10, IsInitial: true},
				{Slug: "doing", Name: "推进中", ColorToken: "accent-amber", SortOrder: 20},
				{Slug: "waiting", Name: "等待反馈", ColorToken: "accent-amber", SortOrder: 30},
			},
		},
	}
}
