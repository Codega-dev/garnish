package gowrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

const authoredDoc = `// Build declares this widget's static child tree. It declares structure only —
// the live rows arrive in code, and the subscriptions live in wire().
//
// Ids are prefixed with the widget's own id so several coexist.
`

// TestSplice_KeepsAuthoredBuildDocComment: the kb says a designer rewrites
// Build() in place and preserves everything else, and a hand-written doc
// comment is authored text. The boilerplate belongs to a new file only.
func TestSplice_KeepsAuthoredBuildDocComment(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "thing.glimmer.go")
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/core"
)

type Thing struct{ *core.BaseWidget }

` + authoredDoc + `func (thing *Thing) Build() {
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	reg.RegisterRootType("Thing", "", "")
	doc := models.New()
	doc.Root.ID = "thing"
	doc.AddChild("thing", models.NodeJSON{Type: "Label", ID: "title"})

	out, err := Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if !strings.Contains(got, authoredDoc+"func (thing *Thing) Build() {") {
		t.Errorf("authored doc comment not kept verbatim:\n%s", got)
	}
	if strings.Contains(got, "Garnish reads and") {
		t.Errorf("boilerplate written over an authored doc comment:\n%s", got)
	}

	// A file that does not exist yet gets the boilerplate.
	fresh, err := Build(filepath.Join(dir, "other.glimmer.go"), doc, reg, "pages")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fresh), "Garnish reads and") {
		t.Errorf("a new file should carry the boilerplate doc comment:\n%s", fresh)
	}
}
