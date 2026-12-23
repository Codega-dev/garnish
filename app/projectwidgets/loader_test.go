package projectwidgets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// glimmerDocFor returns the smallest .glimmer.go file the goread parser
// accepts for a widget named typeName: a `func (recv *<typeName>) Build()`
// method that just sets a layout on the receiver. Used as the payload for
// the discovery tests so each fake project widget is actually parseable.
// (The receiver type isn't declared anywhere — the loader only parses the
// AST, it doesn't compile the file. goread derives the expected receiver
// type from the filename, so the file content must match it.)
func glimmerDocFor(typeName string) string {
	recv := strings.ToLower(typeName[:1]) + typeName[1:]
	return `package widgets

import "github.com/ricochet2200/glimmer/layout"

func (` + recv + ` *` + typeName + `) Build() {
	` + recv + `.SetLayout(layout.NewVerticalLayout(4))
}
`
}

// writeWidget writes a parseable .glimmer.go for the widget named after the
// file (sans .glimmer.go) into dir.
func writeWidget(t *testing.T, dir, filename string) {
	t.Helper()
	name := strings.TrimSuffix(filename, ".glimmer.go")
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(glimmerDocFor(name)), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestLoadProjectWidgets_NoWidgetsDir is the happy non-error case for
// projects that just don't have a widgets/ folder yet.
func TestLoadProjectWidgets_NoWidgetsDir(t *testing.T) {
	root := t.TempDir()
	secs, _, err := LoadProjectWidgets(root, catalog.New())
	if err != nil {
		t.Fatalf("expected no error for missing widgets/, got %v", err)
	}
	if secs != nil {
		t.Fatalf("expected nil sections for missing widgets/, got %d", len(secs))
	}
}

// TestLoadProjectWidgets_TopLevelFiles confirms files directly under
// widgets/ collect into the synthetic "Project widgets" section, with the
// file basename (sans .glimmer.go) as the entry name.
func TestLoadProjectWidgets_TopLevelFiles(t *testing.T) {
	root := t.TempDir()
	widgets := filepath.Join(root, WidgetsDirName)
	if err := os.Mkdir(widgets, 0755); err != nil {
		t.Fatal(err)
	}
	writeWidget(t, widgets, "Hello.glimmer.go")

	secs, _, err := LoadProjectWidgets(root, catalog.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(secs) != 1 {
		t.Fatalf("expected 1 section, got %d", len(secs))
	}
	sec := secs[0]
	if sec.Title != projectSectionTitle {
		t.Errorf("section title: got %q want %q", sec.Title, projectSectionTitle)
	}
	if len(sec.Widgets) != 1 || sec.Widgets[0].Name != "Hello" {
		t.Errorf("expected one widget named Hello, got %+v", sec.Widgets)
	}
}

// TestLoadProjectWidgets_Subfolders verifies that a top-level subfolder
// becomes its own ProjectSection (with the folder name as the title) and is
// reported as a sibling — not nested under "Project widgets".
func TestLoadProjectWidgets_Subfolders(t *testing.T) {
	root := t.TempDir()
	widgets := filepath.Join(root, WidgetsDirName)
	forms := filepath.Join(widgets, "forms")
	if err := os.MkdirAll(forms, 0755); err != nil {
		t.Fatal(err)
	}
	writeWidget(t, forms, "Contact.glimmer.go")
	writeWidget(t, widgets, "Toolbar.glimmer.go")

	secs, _, err := LoadProjectWidgets(root, catalog.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(secs) != 1 {
		t.Fatalf("expected 1 root section, got %d", len(secs))
	}
	root0 := secs[0]
	if root0.Title != projectSectionTitle {
		t.Errorf("root title: got %q", root0.Title)
	}
	if len(root0.Widgets) != 1 || root0.Widgets[0].Name != "Toolbar" {
		t.Errorf("expected Toolbar at root, got %+v", root0.Widgets)
	}
	if len(root0.Subsections) != 1 || root0.Subsections[0].Title != "forms" {
		t.Errorf("expected one 'forms' subsection, got %+v", root0.Subsections)
	}
	if got := root0.Subsections[0].Widgets; len(got) != 1 || got[0].Name != "Contact" {
		t.Errorf("expected Contact in forms, got %+v", got)
	}
}

// TestLoadProjectWidgets_IgnoresUnrelatedFiles ensures README.md, notes.txt,
// and other non-.glimmer.go files don't pollute the palette.
func TestLoadProjectWidgets_IgnoresUnrelatedFiles(t *testing.T) {
	root := t.TempDir()
	widgets := filepath.Join(root, WidgetsDirName)
	if err := os.Mkdir(widgets, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.md", "notes.txt", "scratch.go"} {
		if err := os.WriteFile(filepath.Join(widgets, name), []byte("# nope"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	secs, _, err := LoadProjectWidgets(root, catalog.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(secs) != 0 {
		t.Errorf("expected no sections (only non-glimmer files present), got %d", len(secs))
	}
}

// TestLoadProjectCards_TopLevelFiles confirms files directly under
// cards/ collect into the synthetic "Project cards" section, with the
// file basename (sans .glimmer.go) as the entry name. A missing cards/
// folder is not an error.
func TestLoadProjectCards_TopLevelFiles(t *testing.T) {
	root := t.TempDir()
	if secs, _, err := LoadProjectCards(root, catalog.New()); err != nil || secs != nil {
		t.Fatalf("missing cards/ = %v, %v, want nil, nil", secs, err)
	}
	cards := filepath.Join(root, CardsDirName)
	if err := os.Mkdir(cards, 0755); err != nil {
		t.Fatal(err)
	}
	writeWidget(t, cards, "Hello.glimmer.go")

	secs, _, err := LoadProjectCards(root, catalog.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(secs) != 1 {
		t.Fatalf("expected 1 section, got %d", len(secs))
	}
	sec := secs[0]
	if sec.Title != cardsSectionTitle {
		t.Errorf("section title: got %q want %q", sec.Title, cardsSectionTitle)
	}
	if len(sec.Widgets) != 1 || sec.Widgets[0].Name != "Hello" {
		t.Errorf("expected one card named Hello, got %+v", sec.Widgets)
	}
}

// TestLoaderReportsMalformedWidget confirms a malformed .glimmer.go file is
// skipped but reported with its path and a non-empty error, and that files
// in nested directories report with their full path.
func TestLoaderReportsMalformedWidget(t *testing.T) {
	root := t.TempDir()
	widgets := filepath.Join(root, WidgetsDirName)
	if err := os.Mkdir(widgets, 0755); err != nil {
		t.Fatal(err)
	}
	writeWidget(t, widgets, "Good.glimmer.go")
	badPath := filepath.Join(widgets, "Bad.glimmer.go")
	if err := os.WriteFile(badPath, []byte("this is not valid Go"), 0644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(widgets, "nested")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	deepBad := filepath.Join(nested, "DeepBad.glimmer.go")
	if err := os.WriteFile(deepBad, []byte("also bad"), 0644); err != nil {
		t.Fatal(err)
	}

	secs, skipped, err := LoadProjectWidgets(root, catalog.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(secs) != 1 || len(secs[0].Widgets) != 1 || secs[0].Widgets[0].Name != "Good" {
		t.Fatalf("expected only Good widget, got %+v", secs)
	}
	if len(skipped) != 2 {
		t.Fatalf("expected 2 skipped files, got %d: %+v", len(skipped), skipped)
	}
	paths := map[string]bool{}
	for _, s := range skipped {
		if s.Path == "" {
			t.Errorf("skipped entry has empty path: %+v", s)
		}
		if s.Err == nil || s.Err.Error() == "" {
			t.Errorf("skipped entry has empty error: %+v", s)
		}
		paths[s.Path] = true
	}
	if !paths[badPath] {
		t.Errorf("Bad.glimmer.go not reported: %v", paths)
	}
	if !paths[deepBad] {
		t.Errorf("nested DeepBad.glimmer.go not reported with full path: %v", paths)
	}
}

// TestLoadProjectWidgets_SkipsParseFailures confirms a malformed .glimmer.go
// file doesn't break the whole palette — it's silently dropped.
func TestLoadProjectWidgets_SkipsParseFailures(t *testing.T) {
	root := t.TempDir()
	widgets := filepath.Join(root, WidgetsDirName)
	if err := os.Mkdir(widgets, 0755); err != nil {
		t.Fatal(err)
	}
	writeWidget(t, widgets, "Good.glimmer.go")
	if err := os.WriteFile(filepath.Join(widgets, "Bad.glimmer.go"), []byte("this is not valid Go"), 0644); err != nil {
		t.Fatal(err)
	}
	secs, _, err := LoadProjectWidgets(root, catalog.New())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(secs) != 1 {
		t.Fatalf("expected 1 section, got %d", len(secs))
	}
	if len(secs[0].Widgets) != 1 || secs[0].Widgets[0].Name != "Good" {
		t.Errorf("expected only Good widget, got %+v", secs[0].Widgets)
	}
}
