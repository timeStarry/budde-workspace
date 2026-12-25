package space

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

// PolicyPreset defines built-in space egress policy presets.
type PolicyPreset string

const (
	PresetStrictPrivate PolicyPreset = "strict_private"
	PresetStandard      PolicyPreset = "standard"
	PresetPublishReady  PolicyPreset = "publish_ready"
	PresetCustom        PolicyPreset = "custom"
)

// Status defines the lifecycle state of a Space.
type Status string

const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
	StatusTrashed  Status = "trashed"
)

// Icon represents a validated Space or Node icon descriptor.
type Icon struct {
	Type       string `json:"type"`
	Value      string `json:"value"`
	ColorToken string `json:"color_token,omitempty"`
}

// EnabledModules toggles optional L1 modules for a Space.
type EnabledModules struct {
	Lifecycle bool `json:"lifecycle"`
}

// EgressPolicy holds the space-level outbound security policy.
type EgressPolicy struct {
	AllowPublicShare                 bool     `json:"allow_public_share"`
	AllowShareSubtree                bool     `json:"allow_share_subtree"`
	AllowedPublishTargets            []string `json:"allowed_publish_targets"`
	RequireSharePassword             bool     `json:"require_share_password"`
	DefaultShareTTLHours             *int     `json:"default_share_ttl_hours"`
	MaxShareTTLHours                 *int     `json:"max_share_ttl_hours"`
	AllowRawMarkdownDownload         bool     `json:"allow_raw_markdown_download"`
	AllowArtifactExternalMedia       bool     `json:"allow_artifact_external_media"`
	RequireHumanApprovalForMCPEgress bool     `json:"require_human_approval_for_mcp_egress"`
	MCPDraftRequiresApproval         bool     `json:"mcp_draft_requires_approval"`
	RequireApprovalForMCPWrites      bool     `json:"require_approval_for_mcp_writes"`
	DisableOfflineLocalDrafts        bool     `json:"disable_offline_local_drafts"`
}

// Space is the domain representation of a workspace trust domain.
type Space struct {
	ID                     string         `json:"id"`
	Slug                   string         `json:"slug"`
	Name                   string         `json:"name"`
	Description            string         `json:"description"`
	Icon                   Icon           `json:"icon"`
	SortOrder              string         `json:"sort_order"`
	PolicyPreset           PolicyPreset   `json:"policy_preset"`
	EgressPolicy           EgressPolicy   `json:"egress_policy"`
	PolicyVersion          int64          `json:"policy_version"`
	EnabledModules         EnabledModules `json:"enabled_modules"`
	LifecycleConfigVersion int            `json:"lifecycle_config_version"`
	Status                 Status         `json:"status"`
	ArchivedAt             *time.Time     `json:"archived_at,omitempty"`
	DeletedAt              *time.Time     `json:"deleted_at,omitempty"`
	PurgeAfterAt           *time.Time     `json:"purge_after_at,omitempty"`
	CreatedAt              time.Time      `json:"created_at"`
	UpdatedAt              time.Time      `json:"updated_at"`
}

// WeakenedConstraint describes a single egress security relaxation between source and destination spaces.
type WeakenedConstraint struct {
	Field string   `json:"field"`
	From  any      `json:"from,omitempty"`
	To    any      `json:"to,omitempty"`
	Added []string `json:"added,omitempty"`
}

var (
	spaceSlugRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)
	lucideNameRE = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	validColors  = map[string]string{
		"blue":          "blue",
		"accent-blue":   "blue",
		"teal":          "teal",
		"accent-teal":   "teal",
		"green":         "green",
		"accent-green":  "green",
		"amber":         "amber",
		"accent-amber":  "amber",
		"orange":        "orange",
		"accent-orange": "orange",
		"rose":          "rose",
		"accent-rose":   "rose",
		"purple":        "purple",
		"accent-purple": "purple",
		"slate":         "slate",
		"accent-slate":  "slate",
	}
)

// DefaultPolicy returns the canonical baseline EgressPolicy for a preset.
func DefaultPolicy(preset PolicyPreset) EgressPolicy {
	switch preset {
	case PresetStandard:
		return EgressPolicy{
			AllowPublicShare:                 true,
			AllowShareSubtree:                false,
			AllowedPublishTargets:            []string{},
			RequireSharePassword:             true,
			DefaultShareTTLHours:             nil,
			MaxShareTTLHours:                 nil,
			AllowRawMarkdownDownload:         false,
			AllowArtifactExternalMedia:       false,
			RequireHumanApprovalForMCPEgress: true,
			MCPDraftRequiresApproval:         false,
			RequireApprovalForMCPWrites:      false,
			DisableOfflineLocalDrafts:        false,
		}
	case PresetPublishReady:
		return EgressPolicy{
			AllowPublicShare:                 true,
			AllowShareSubtree:                false,
			AllowedPublishTargets:            []string{},
			RequireSharePassword:             false,
			DefaultShareTTLHours:             nil,
			MaxShareTTLHours:                 nil,
			AllowRawMarkdownDownload:         true,
			AllowArtifactExternalMedia:       false,
			RequireHumanApprovalForMCPEgress: true,
			MCPDraftRequiresApproval:         false,
			RequireApprovalForMCPWrites:      false,
			DisableOfflineLocalDrafts:        false,
		}
	default:
		// strict_private: fail-closed baseline matching UI L4 policy tier.
		return EgressPolicy{
			AllowPublicShare:                 false,
			AllowShareSubtree:                false,
			AllowedPublishTargets:            []string{},
			RequireSharePassword:             true,
			DefaultShareTTLHours:             nil,
			MaxShareTTLHours:                 nil,
			AllowRawMarkdownDownload:         false,
			AllowArtifactExternalMedia:       false,
			RequireHumanApprovalForMCPEgress: true,
			MCPDraftRequiresApproval:         true,
			RequireApprovalForMCPWrites:      true,
			DisableOfflineLocalDrafts:        false,
		}
	}
}

// ValidatePreset checks whether preset is a supported PolicyPreset value.
func ValidatePreset(preset PolicyPreset) error {
	switch preset {
	case PresetStrictPrivate, PresetStandard, PresetPublishReady, PresetCustom:
		return nil
	default:
		return errs.New(errs.ErrValidationFailed, "invalid policy_preset")
	}
}

// ValidateSlug checks space slug syntax constraints.
func ValidateSlug(slug string) error {
	if !spaceSlugRE.MatchString(slug) {
		return errs.New(errs.ErrValidationFailed, "space slug must match ^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$")
	}
	return nil
}

// NormalizeColorToken validates and normalizes a semantic color token.
func NormalizeColorToken(token string) (string, bool) {
	norm, ok := validColors[strings.ToLower(strings.TrimSpace(token))]
	return norm, ok
}

// ValidateIcon validates and normalizes a Space or Node icon descriptor.
func ValidateIcon(icon *Icon, requireColor bool) (*Icon, error) {
	if icon == nil {
		return nil, nil
	}
	out := Icon{
		Type:  strings.TrimSpace(icon.Type),
		Value: strings.TrimSpace(icon.Value),
	}
	switch out.Type {
	case "lucide":
		if !lucideNameRE.MatchString(out.Value) {
			return nil, errs.New(errs.ErrValidationFailed, "invalid lucide icon name")
		}
	case "emoji":
		if out.Value == "" || len(out.Value) > 16 || !utf8.ValidString(out.Value) {
			return nil, errs.New(errs.ErrValidationFailed, "emoji icon must be valid UTF-8 up to 16 bytes")
		}
		for _, r := range out.Value {
			if unicode.IsControl(r) || r == '<' || r == '>' || r == '"' || r == '\'' || r == '&' {
				return nil, errs.New(errs.ErrValidationFailed, "emoji icon contains disallowed characters")
			}
		}
	default:
		return nil, errs.New(errs.ErrValidationFailed, "icon type must be lucide or emoji")
	}
	if strings.TrimSpace(icon.ColorToken) != "" {
		norm, ok := NormalizeColorToken(icon.ColorToken)
		if !ok {
			return nil, errs.New(errs.ErrValidationFailed, "invalid icon color_token")
		}
		out.ColorToken = norm
	} else if requireColor {
		return nil, errs.New(errs.ErrValidationFailed, "space icon color_token is required")
	}
	return &out, nil
}

// NormalizePolicy ensures nil slices are empty slices and v1 invariants hold.
func NormalizePolicy(p EgressPolicy) (EgressPolicy, error) {
	if p.AllowedPublishTargets == nil {
		p.AllowedPublishTargets = []string{}
	}
	if p.AllowShareSubtree {
		return p, errs.New(errs.ErrValidationFailed, "allow_share_subtree is disabled in v1")
	}
	if p.DefaultShareTTLHours != nil && *p.DefaultShareTTLHours <= 0 {
		return p, errs.New(errs.ErrValidationFailed, "default_share_ttl_hours must be positive")
	}
	if p.MaxShareTTLHours != nil && *p.MaxShareTTLHours <= 0 {
		return p, errs.New(errs.ErrValidationFailed, "max_share_ttl_hours must be positive")
	}
	if p.DefaultShareTTLHours != nil && p.MaxShareTTLHours != nil && *p.DefaultShareTTLHours > *p.MaxShareTTLHours {
		return p, errs.New(errs.ErrValidationFailed, "default_share_ttl_hours cannot exceed max_share_ttl_hours")
	}
	return p, nil
}

// DetectDowngrade compares all 6 egress security baseline fields and reports any
// relaxation incurred when moving content from src to dst.
func DetectDowngrade(src, dst EgressPolicy) []WeakenedConstraint {
	var diff []WeakenedConstraint
	if !src.AllowPublicShare && dst.AllowPublicShare {
		diff = append(diff, WeakenedConstraint{Field: "allow_public_share", From: false, To: true})
	}
	if added := setDiff(dst.AllowedPublishTargets, src.AllowedPublishTargets); len(added) > 0 {
		diff = append(diff, WeakenedConstraint{Field: "allowed_publish_targets", Added: added})
	}
	if src.RequireSharePassword && !dst.RequireSharePassword {
		diff = append(diff, WeakenedConstraint{Field: "require_share_password", From: true, To: false})
	}
	if src.MaxShareTTLHours != nil && (dst.MaxShareTTLHours == nil || *dst.MaxShareTTLHours > *src.MaxShareTTLHours) {
		var toVal any
		if dst.MaxShareTTLHours != nil {
			toVal = *dst.MaxShareTTLHours
		}
		diff = append(diff, WeakenedConstraint{Field: "max_share_ttl_hours", From: *src.MaxShareTTLHours, To: toVal})
	}
	if !src.AllowRawMarkdownDownload && dst.AllowRawMarkdownDownload {
		diff = append(diff, WeakenedConstraint{Field: "allow_raw_markdown_download", From: false, To: true})
	}
	if src.RequireHumanApprovalForMCPEgress && !dst.RequireHumanApprovalForMCPEgress {
		diff = append(diff, WeakenedConstraint{Field: "require_human_approval_for_mcp_egress", From: true, To: false})
	}
	return diff
}

func setDiff(a, b []string) []string {
	var out []string
	for _, item := range a {
		if !slices.Contains(b, item) && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}
