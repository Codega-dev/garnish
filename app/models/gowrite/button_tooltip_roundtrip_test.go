package gowrite_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
)

// An icon button's hover text is a declared Button field (glimmer's
// Button.Tooltip, a catalog string field beside Text / IconName), so a page
// can say what an icon-only button does and the designer can show it. A
// Build() that declares one must read into the document with the value on
// the Button and save back byte-identical.
func TestGowrite_ButtonTooltipRoundTrips(t *testing.T) {
	const src = `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Editor struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (editor *Editor) Build() {
	undo := inputs.NewButton("undo", "")
	catalog.ApplyVariant(undo, "Button", "Icon")
	undo.SetIconName("undo")
	undo.SetTooltip("Undo")
	editor.AddChild(undo)
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "editor.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	var props map[string]any
	for i := range doc.Root.Children {
		if doc.Root.Children[i].ID == "undo" {
			props = doc.Root.Children[i].Props
		}
	}
	if props == nil {
		t.Fatal("undo button missing from the parsed document")
	}
	if got, _ := props["Tooltip"].(string); got != "Undo" {
		t.Errorf("Props[Tooltip] = %q, want %q (props=%v)", got, "Undo", props)
	}

	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if string(out) != src {
		t.Errorf("a no-op save changed the page.\ngot:\n%s\nwant:\n%s", out, src)
	}
}
