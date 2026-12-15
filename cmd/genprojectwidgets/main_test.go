package main

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFindDialogRootedTypes proves the generator flags a page whose struct
// embeds *dialogs.Dialog (a dialog-authoring page), and only such pages — a
// BaseWidget-rooted page that merely holds a Dialog child must not be flagged,
// since it has no promoted OpenIn to call.
func TestFindDialogRootedTypes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ticket_detail.go", "package pages\nimport \"github.com/ricochet2200/glimmer/dialogs\"\ntype TicketDetail struct{ *dialogs.Dialog }\n")
	write("bugs.go", "package pages\nimport \"github.com/ricochet2200/glimmer/core\"\ntype Bugs struct{ *core.BaseWidget }\n")
	// Root is BaseWidget with a Dialog *child* — not dialog-rooted.
	write("create_ticket.go", "package pages\nimport \"github.com/ricochet2200/glimmer/core\"\ntype CreateTicket struct{ *core.BaseWidget }\n")

	got, err := findDialogRootedTypes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got["TicketDetail"] {
		t.Errorf("TicketDetail (embeds *dialogs.Dialog) should be detected as dialog-rooted")
	}
	if got["Bugs"] || got["CreateTicket"] {
		t.Errorf("non-dialog-rooted pages must not be flagged: %v", got)
	}
}

func TestFindTablesAndEmitWidgets(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"inputs", "a/b", "testdata/x"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p, tableFile), []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := findTables([]tableRoot{{dir, "m.test/g"}, {filepath.Join(dir, "gone"), "m.test/none"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"m.test/g/a/b", "m.test/g/inputs"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("findTables = %v, want %v", got, want)
	}
	src := string(emitWidgets(nil, append(got, pagesImport)))
	for _, s := range []string{
		`sourcetrip.RegisterGlimmerFileBuilders("m.test/g/a/b", glb0.GlimmerFileBuilders)`,
		`sourcetrip.RegisterGlimmerFileBuilders("m.test/g/inputs", glb1.GlimmerFileBuilders)`,
	} {
		if !strings.Contains(src, s) {
			t.Errorf("emitted source lacks %s", s)
		}
	}
	if strings.Contains(src, `sourcetrip.RegisterGlimmerFileBuilders("example.com/garnish/pages"`) {
		t.Errorf("widgets output must not register the pages table")
	}
	if _, err := format.Source([]byte(src)); err != nil {
		t.Errorf("emitted source does not parse: %v", err)
	}
}

func TestFindTablesAndEmitPages(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"inputs", "a/b", "testdata/x"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p, tableFile), []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := findTables([]tableRoot{{dir, "m.test/g"}, {filepath.Join(dir, "gone"), "m.test/none"}})
	if err != nil {
		t.Fatal(err)
	}
	src := string(emitPages(nil, append(got, pagesImport)))
	if !strings.Contains(src, `sourcetrip.RegisterGlimmerFileBuilders("example.com/garnish/pages", GlimmerFileBuilders)`) {
		t.Errorf("emitted source lacks pages table registration")
	}
	if strings.Contains(src, `sourcetrip.RegisterGlimmerFileBuilders("m.test/g/a/b"`) {
		t.Errorf("pages output must not register non-pages tables")
	}
	if _, err := format.Source([]byte(src)); err != nil {
		t.Errorf("emitted source does not parse: %v", err)
	}
}

// TestScanDirVariantConstructors proves scanDir registers a no-argument
// variant constructor `func New<X>() *<Y>` (X != Y, Y has a Build()
// receiver in a .glimmer.go of the same directory) as an entry keyed X,
// carrying Y's package, Y's .glimmer.go source path and Y's dialog flag —
// while the plain `func New<Y>() *<Y>` behaviour is kept and a variant
// whose target has no Build receiver is not registered.
func TestScanDirVariantConstructors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The variant case: NewEmptyOptionsForm builds OptionsForm, whose Build
	// lives in options_form.glimmer.go.
	write("options_form.go", "package forms\n\ntype OptionsForm struct{}\n\nfunc NewEmptyOptionsForm() *OptionsForm { return &OptionsForm{} }\n")
	write("options_form.glimmer.go", "package forms\n\nfunc (o *OptionsForm) Build() {}\n")
	// The plain case keeps working.
	write("widget.go", "package forms\n\ntype Widget struct{}\n\nfunc NewWidget() *Widget { return &Widget{} }\n")
	write("widget.glimmer.go", "package forms\n\nfunc (w *Widget) Build() {}\n")
	// A variant whose target type has no Build receiver: no entry.
	write("orphan.go", "package forms\n\ntype NoBuild struct{}\n\nfunc NewOrphan() *NoBuild { return &NoBuild{} }\n")
	// A dialog-rooted target propagates its dialog flag to the variant.
	write("panel.go", "package forms\n\nimport \"github.com/ricochet2200/glimmer/dialogs\"\n\ntype Panel struct{ *dialogs.Dialog }\n\nfunc NewPanelCompact() *Panel { return &Panel{} }\n")
	write("panel.glimmer.go", "package forms\n\nfunc (p *Panel) Build() {}\n")

	entries, err := scanDir(dir, "m.test/g", "g", false)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]builderEntry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	v, ok := byName["EmptyOptionsForm"]
	if !ok {
		t.Fatalf("variant entry EmptyOptionsForm missing; got %v", entries)
	}
	if v.PkgName != "forms" || v.ImportPath != "m.test/g" || v.SourcePath != "g/options_form.glimmer.go" {
		t.Errorf("variant entry = %+v, want pkg forms, import m.test/g, source g/options_form.glimmer.go", v)
	}
	if _, ok := byName["Widget"]; !ok {
		t.Errorf("plain New<Y>() *<Y> entry Widget missing; got %v", entries)
	}
	if _, ok := byName["Orphan"]; ok {
		t.Errorf("variant whose target has no Build receiver must not be registered")
	}
	pv, ok := byName["PanelCompact"]
	if !ok {
		t.Fatalf("variant entry PanelCompact missing; got %v", entries)
	}
	if !pv.Dialog {
		t.Errorf("variant of a dialog-rooted target must carry the dialog flag: %+v", pv)
	}
	if pv.SourcePath != "g/panel.glimmer.go" {
		t.Errorf("variant source path = %s, want g/panel.glimmer.go", pv.SourcePath)
	}
	if len(entries) != 3 {
		t.Errorf("entries = %v, want 3 (EmptyOptionsForm, Widget, PanelCompact)", entries)
	}
}
