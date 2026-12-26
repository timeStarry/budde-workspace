package lifecycle

import "testing"

func TestValidateCustomFields(t *testing.T) {
	fields, err := ValidateCustomFields([]CustomFieldDef{
		{Key: "owner", Label: "负责人", Type: "text", Placeholder: "未指定"},
		{Key: "priority", Label: "优先级", Type: "select", Options: []string{"P0", "P1", "P1", "P2"}},
		{Key: "due_date", Label: "截止日期", Type: "date"},
		{Key: "repo_url", Label: "仓库链接", Type: "url"},
		{Key: "reviewed", Label: "已评审", Type: "checkbox"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 5 {
		t.Fatalf("expected 5 fields, got %d", len(fields))
	}
	if len(fields[1].Options) != 3 {
		t.Fatalf("expected deduped options [P0 P1 P2], got %v", fields[1].Options)
	}

	if _, err := ValidateCustomFields([]CustomFieldDef{
		{Key: "BadKey!", Label: "x", Type: "text"},
	}); err == nil {
		t.Fatal("expected error for invalid key")
	}
	if _, err := ValidateCustomFields([]CustomFieldDef{
		{Key: "dup", Label: "A", Type: "text"},
		{Key: "dup", Label: "B", Type: "text"},
	}); err == nil {
		t.Fatal("expected error for duplicate key")
	}
	if _, err := ValidateCustomFields([]CustomFieldDef{
		{Key: "sel", Label: "S", Type: "select"},
	}); err == nil {
		t.Fatal("expected error for empty select options")
	}
}
