package gowrite_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/ops"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// conditionsDoc is a page that exercises every condition shape: a widget-level
// field reading another widget's value, a widget-level field reading the
// enclosing record, and a per-row table field.
func conditionsDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "statusPick"})
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "saveBtn", Props: map[string]interface{}{"Text": "Save"}})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "form"})
	doc.AddChild("form", models.NodeJSON{Type: "Label", ID: "titleLbl", Props: map[string]interface{}{"Text": "Title"}})
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets"})
	doc.RecordBindings = []models.RecordBinding{{
		Op: ops.TableQuery{Field: "tickets"}, Target: "form",
		Key: models.Ref{Kind: models.RefKindConstant, Source: "t1"},
	}}
	doc.Conditions = []models.FieldConditions{
		{Target: "saveBtn", Field: "Enabled", Rows: []glimcat.Conditional{
			{When: predicate.Node{Op: predicate.OpEq, Ref: "statusPick.value", Val: "locked"}.Canonical(), Value: "false"},
		}},
		{Target: "titleLbl", Field: "Visible", Rows: []glimcat.Conditional{
			{When: predicate.Node{Op: predicate.OpEq, Ref: "record.status", Val: "closed"}.Canonical(), Value: "false"},
		}},
		{Target: "tickets", Field: "RowFill", Rows: []glimcat.Conditional{
			{When: predicate.Node{Op: predicate.OpEq, Ref: "status", Val: "overdue"}.Canonical(), Value: theme.TokenColor(theme.ColorErrorContainer).String()},
		}},
	}
	return doc
}

// TestConditionsPage_SavesCompilesAndReloads: a page carrying every condition
// shape saves through the designer's path, compiles, and reloads with the same
// conditions — then re-saves byte-identically (a no-op save is stable).
func TestConditionsPage_SavesCompilesAndReloads(t *testing.T) {
	reg := catalog.New()
	doc := conditionsDoc()
	dir := filepath.Join(t.TempDir(), "condpage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "board.glimmer.go")
	save := func(d *models.Document) string {
		t.Helper()
		if err := gowrite.Save(path, d, reg); err != nil {
			t.Fatalf("gowrite.Save: %v", err)
		}
		if err := gowrite.CleanImports(path); err != nil {
			t.Fatalf("CleanImports: %v", err)
		}
		b, _ := os.ReadFile(path)
		return string(b)
	}
	src := save(doc)
	for _, want := range []string{
		"board.bindConditions()",
		"var BoardSaveBtnEnabledConditions = models.FieldConditions{",
		`wTickets.SetRowConditionals("RowFill", BoardTicketsRowFillConditions.Rows)`,
		`conditions.Bind(wSaveBtn, "Button", "Enabled", BoardSaveBtnEnabledConditions.Rows)`,
		`conditions.Bind(wTitleLbl, "Label", "Visible", BoardTitleLblVisibleConditions.Rows)`,
		`return wStatusPick.Value()`,
		`databinding.RecordValueFor(wForm, "status")`,
		`databinding.SubscribeRecordChanged(wForm, notify)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("saved page is missing %q", want)
		}
	}
	back, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reflect.DeepEqual(back.Conditions, doc.Conditions) {
		t.Errorf("conditions after reload =\n%#v\nwant\n%#v", back.Conditions, doc.Conditions)
	}
	if again := save(back); again != src {
		t.Errorf("a no-op re-save changed the file")
	}

	// Removing every condition returns the page to plain: no var, no method,
	// no call — the field's own value was never touched.
	back.Conditions = nil
	plain := save(back)
	for _, gone := range []string{"FieldConditions", "bindConditions", "conditions."} {
		if strings.Contains(plain, gone) {
			t.Errorf("a page with no conditions still carries %q", gone)
		}
	}

	if testing.Short() {
		t.Skip("building the saved page is full-tier only; under -short " +
			"TestEmitFile_ImportsCompileWithoutGoimports/saved_conditions_page compiles the same page")
	}
	// The conditioned page, not the plain one the steps above left on disk.
	save(doc)
	sources, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	cmd := exec.Command("go", append([]string{"build", "-o", os.DevNull}, sources...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("saved page does not compile:\n%s\n--- source ---\n%s", out, src)
	}
}

// TestConditionsRenameAndDelete: renaming a widget rewrites its condition
// targets and the refs that read it; deleting a target drops its conditions.
func TestConditionsRenameAndDelete(t *testing.T) {
	doc := conditionsDoc()
	doc.RenameRefs("statusPick", "statePick")
	rows := doc.ConditionsFor("saveBtn", "Enabled")
	n, err := predicate.Decode(rows[0].When)
	if err != nil || n.Ref != "statePick.value" {
		t.Errorf("renamed ref = %q (%v), want statePick.value", n.Ref, err)
	}
	doc.RenameRefs("saveBtn", "submitBtn")
	if len(doc.ConditionsFor("submitBtn", "Enabled")) != 1 {
		t.Error("renaming the target must carry its conditions")
	}
	doc.PruneRefs(map[string]bool{"submitBtn": true})
	if len(doc.ConditionsFor("submitBtn", "Enabled")) != 0 {
		t.Error("deleting the target must drop its conditions")
	}
	if len(doc.Conditions) != 2 {
		t.Errorf("other widgets' conditions must survive, have %d", len(doc.Conditions))
	}
}
