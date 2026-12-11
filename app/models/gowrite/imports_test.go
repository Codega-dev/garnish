package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// A document emitted into a glimmer package writes its own package's
// constructors unqualified and never imports that package.
func TestEmitFile_NoSelfImport(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{"text": "Go"}})
	doc.AddChild("root", models.NodeJSON{Type: "Dialog", ID: "dlg"})
	src, err := EmitFile(catalog.New(), doc, "inputs", "GradientEditor")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if strings.Contains(got, `"github.com/ricochet2200/glimmer/inputs"`) {
		t.Errorf("file in package inputs imports package inputs:\n%s", got)
	}
	if !strings.Contains(got, "NewButton(") || strings.Contains(got, "inputs.NewButton") {
		t.Errorf("own-package constructor should be unqualified:\n%s", got)
	}
	if !strings.Contains(got, `"github.com/ricochet2200/glimmer/dialogs"`) {
		t.Errorf("other packages must still be imported:\n%s", got)
	}
}

// goread maps golang.NewGoEditor back to the GoEditor kind, and re-emitting
// that document is stable.
func TestGoEditor_ReadsBackFromGolangConstructor(t *testing.T) {
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/editors/golang"
)

func (rt *Rt) Build() {
	ge := golang.NewGoEditor("ge")
	rt.AddChild(ge)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 || doc.Root.Children[0].Type != "GoEditor" {
		t.Fatalf("want one GoEditor child, got %+v", doc.Root.Children)
	}
	out, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(out), `golang.NewGoEditor("ge")`) {
		t.Errorf("re-emit lost golang.NewGoEditor:\n%s", out)
	}
}
