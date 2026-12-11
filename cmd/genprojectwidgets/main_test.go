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
