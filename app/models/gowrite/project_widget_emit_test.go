package gowrite_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
)

// A page that uses a project widget must save to source that COMPILES. Two ways
// it stopped doing so, both silent until someone opened the written file:
//
//   - a widget that registered its own richer catalog entry (FontCard) was
//     skipped by projectwidgets.RegisterAll's collision guard, so sourcetrip
//     never learned it, and the emitter fell through to the generic path and
//     wrote `cards.NewFontCard("fontCard")` — an argument the constructor
//     doesn't take;
//   - the catalog entry claimed no package, so nothing recorded that the file
//     now referenced `widgets.`, and the import was never added.
//
// Driven off the generated Builders map, so a project widget added later is
// covered without anybody remembering to extend a list.
func TestGowrite_ProjectWidgetEmitsCallableConstructor(t *testing.T) {
	if len(projectwidgets.Builders) == 0 {
		t.Skip("no project widgets in Builders")
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	for name := range projectwidgets.Builders {
		t.Run(name, func(t *testing.T) {
			entry := reg.Get(name)
			if entry == nil {
				t.Fatalf("%s is not in the catalog", name)
			}
			qualifier := entry.Qualifier
			if qualifier == "" {
				t.Fatalf("%s has no package qualifier; the writer can't know what to import", name)
			}

			doc := models.New()
			doc.AddChild(doc.Root.ID, models.NodeJSON{Type: name, ID: "w1"})

			dir := t.TempDir()
			path := filepath.Join(dir, "host.glimmer.go")
			if err := os.WriteFile(path, []byte("package pages\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := gowrite.Build(path, doc, reg, "pages")
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			src := string(out)

			// The constructor takes no arguments (New<Name>()); the generic
			// widget path would have passed the node id.
			want := qualifier + ".New" + name + "()"
			if !strings.Contains(src, want) {
				t.Errorf("emitted call is not %q:\n%s", want, src)
			}

			// ...and the package it lives in is imported.
			f, err := parser.ParseFile(token.NewFileSet(), path, out, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("emitted source does not parse: %v\n%s", err, src)
			}
			wantImport := `"example.com/garnish/` + qualifier + `"`
			found := false
			for _, imp := range f.Imports {
				if imp.Path.Value == wantImport {
					found = true
				}
			}
			if !found {
				t.Errorf("emitted source references %s. but never imports %s:\n%s", qualifier, wantImport, src)
			}
		})
	}
}

// The same widget written into its OWN package drops the qualifier — Go forbids
// a self-import — and must not pull the import in either.
func TestGowrite_ProjectWidgetInOwnPackageIsUnqualified(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	const name = "FontCard"
	if _, ok := projectwidgets.Builders[name]; !ok {
		t.Skipf("%s is no longer a project widget", name)
	}
	doc := models.New()
	doc.AddChild(doc.Root.ID, models.NodeJSON{Type: name, ID: "w1"})

	dir := t.TempDir()
	path := filepath.Join(dir, "host.glimmer.go")
	if err := os.WriteFile(path, []byte("package cards\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := gowrite.Build(path, doc, reg, "cards")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, "New"+name+"()") {
		t.Errorf("expected a bare New%s() call:\n%s", name, src)
	}
	if strings.Contains(src, "cards.New"+name) {
		t.Errorf("a widget written into its own package must not qualify the call:\n%s", src)
	}
	if strings.Contains(src, `"example.com/garnish/cards"`) {
		t.Errorf("self-import emitted:\n%s", src)
	}
}
