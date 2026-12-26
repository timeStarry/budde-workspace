package lifecycle

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

const (
	MaxCustomFieldsPerType = 20
	MaxSelectOptions       = 24
)

var (
	customFieldKeyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	validFieldTypes  = map[string]bool{
		"text":     true,
		"select":   true,
		"date":     true,
		"url":      true,
		"checkbox": true,
	}
)

// CustomFieldDef defines one configurable metadata property attached to an ItemType / Document Type.
type CustomFieldDef struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text | select | date | url | checkbox
	Options     []string `json:"options,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
}

// ValidateCustomFields normalizes and strictly validates a slice of CustomFieldDef.
func ValidateCustomFields(fields []CustomFieldDef) ([]CustomFieldDef, error) {
	if len(fields) == 0 {
		return []CustomFieldDef{}, nil
	}
	if len(fields) > MaxCustomFieldsPerType {
		return nil, errs.New(errs.ErrValidationFailed, "custom_fields cannot exceed 20 items")
	}
	seenKeys := make(map[string]bool, len(fields))
	out := make([]CustomFieldDef, 0, len(fields))

	for _, f := range fields {
		key := strings.ToLower(strings.TrimSpace(f.Key))
		if !customFieldKeyRE.MatchString(key) {
			return nil, errs.New(errs.ErrValidationFailed, "custom field key must match ^[a-z][a-z0-9_]{0,31}$")
		}
		if seenKeys[key] {
			return nil, errs.New(errs.ErrValidationFailed, "duplicate custom field key: "+key)
		}
		seenKeys[key] = true

		label := strings.TrimSpace(f.Label)
		lc := utf8.RuneCountInString(label)
		if lc == 0 || lc > 32 {
			return nil, errs.New(errs.ErrValidationFailed, "custom field label must be 1..32 characters")
		}

		ftype := strings.ToLower(strings.TrimSpace(f.Type))
		if !validFieldTypes[ftype] {
			return nil, errs.New(errs.ErrValidationFailed, "custom field type must be text, select, date, url, or checkbox")
		}

		placeholder := strings.TrimSpace(f.Placeholder)
		if utf8.RuneCountInString(placeholder) > 80 {
			return nil, errs.New(errs.ErrValidationFailed, "custom field placeholder cannot exceed 80 characters")
		}

		var opts []string
		if ftype == "select" {
			seenOpt := make(map[string]bool, len(f.Options))
			opts = make([]string, 0, len(f.Options))
			for _, raw := range f.Options {
				o := strings.TrimSpace(raw)
				if o == "" {
					continue
				}
				if utf8.RuneCountInString(o) > 40 {
					return nil, errs.New(errs.ErrValidationFailed, "select option cannot exceed 40 characters")
				}
				if seenOpt[o] {
					continue
				}
				seenOpt[o] = true
				opts = append(opts, o)
			}
			if len(opts) == 0 || len(opts) > MaxSelectOptions {
				return nil, errs.New(errs.ErrValidationFailed, "select field must define 1..24 unique options")
			}
		}

		out = append(out, CustomFieldDef{
			Key:         key,
			Label:       label,
			Type:        ftype,
			Options:     opts,
			Placeholder: placeholder,
		})
	}
	return out, nil
}
