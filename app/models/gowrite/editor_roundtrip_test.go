package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/theme"
)

// TestRoundTrip_EditorFlavorVariantAndSource is the real designer
// open→save→open cycle for the read-only rich-text flow: drop an Editor,
// pick the Markdown Document variant, type content into the inspector
// Content field, flip the view-only toggle — then the variant (flavor +
// chrome), the source, and the Editable flag must all survive.
func TestRoundTrip_EditorFlavorVariantAndSource(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	doc := editors.NewEditor("doc", nil)
	catalog.ApplyVariant(doc, "Editor", "Markdown Document")
	doc.SetSource("# Title\n\nbody text")
	doc.SetEditable(false)
	rt.AddChild(doc)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	n := findChild(&doc.Root, "doc")
	if n == nil {
		t.Fatal("editor node missing after parse")
	}
	if got, _ := n.Props["VariantName"].(string); got != "Markdown Document" {
		t.Errorf("VariantName = %q after parse, want Markdown Document", got)
	}
	if got, _ := n.Props["Source"].(string); got != "# Title\n\nbody text" {
		t.Errorf("Source = %q after parse", got)
	}
	if got, _ := n.Props["Editable"].(bool); got != false {
		t.Errorf("Editable = %v after parse, want false", got)
	}

	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s := string(out)
	for _, want := range []string{
		`catalog.ApplyVariant(doc, "Editor", "Markdown Document")`,
		`doc.SetSource("# Title\n\nbody text")`,
		`doc.SetEditable(false)`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("emitted source dropped: %s\n--- emitted ---\n%s", want, s)
		}
	}

	doc2, err := goread.ParseSource("rt.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v\n--- emitted ---\n%s", err, s)
	}
	n2 := findChild(&doc2.Root, "doc")
	if n2 == nil {
		t.Fatal("editor node missing after round-trip")
	}

	// The canvas half: the re-parsed props must materialise as a
	// Markdown-flavored Page editor, view-only, carrying the text.
	w := sourcetrip.Construct("*editors.Editor", n2.ID, n2.Props)
	e, ok := w.(*editors.Editor)
	if !ok {
		t.Fatalf("Construct returned %T, want *editors.Editor", w)
	}
	defer e.Close()
	if e.FlavorKind() != editors.FlavorKindMarkdown {
		t.Errorf("FlavorKind = %d, want Markdown", int(e.FlavorKind()))
	}
	if e.Variant() != theme.EditorPage {
		t.Errorf("Variant = %v, want EditorPage", e.Variant())
	}
	if e.Editable() {
		t.Error("Editable = true, want false (view-only toggle dropped)")
	}
	if got := e.Source(); got != "# Title\n\nbody text" {
		t.Errorf("Source = %q, want document text", got)
	}
}
