package models

import (
	"testing"
)

// TestValidatePageRow pins the per-entry rule: a bad row reports
// reasons (and drops) while good rows are untouched by validation.
func TestValidatePageRow(t *testing.T) {
	good := PageRow{ID: "plugin:mci/bugs", Title: "Bugs", Icon: "bug_report", View: "bugs", Plugin: "mci", Roles: []string{"dev", "admin"}}
	if reasons := ValidatePageRow(good); len(reasons) != 0 {
		t.Fatalf("good row rejected: %v", reasons)
	}
	// Minimal rows are valid: title falls back to ID, view to a
	// placeholder, roles to all.
	minimal := PageRow{ID: "home"}
	if reasons := ValidatePageRow(minimal); len(reasons) != 0 {
		t.Fatalf("minimal row rejected: %v", reasons)
	}
	if reasons := ValidatePageRow(PageRow{}); len(reasons) == 0 {
		t.Error("blank id should report a reason")
	}
	if reasons := ValidatePageRow(PageRow{ID: "has space"}); len(reasons) == 0 {
		t.Error("id with whitespace should report a reason")
	}
	if reasons := ValidatePageRow(PageRow{ID: "x", Roles: []string{"dev", ""}}); len(reasons) == 0 {
		t.Error("blank role entry should report a reason")
	}
}
