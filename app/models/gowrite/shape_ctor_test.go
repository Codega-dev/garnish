package gowrite

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
)

// TestEmit_ShapeConstructorSurvivesASave pins that a designer save writes a
// shape constructor back as the author spelled it. NewCircularProgress(id) is
// NewProgressBar(id) with Form = ProgressCircular and NewTable(id) is
// NewTree(id) with the TreeTable variant; goread reads each as the base type
// with that field set, so the designer edits a real widget, and the emitter
// must not turn the call into the base constructor plus a field line (which
// glimmer's chat_composer.glimmer.go busy spinner exposed as a lost Build
// statement). The save is a fixed point.
func TestEmit_ShapeConstructorSurvivesASave(t *testing.T) {
	const src = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (shapePage *ShapePage) Build() {
	spin := inputs.NewCircularProgress(shapePage.ID() + ".busy")
	spin.Indeterminate = true
	shapePage.AddChild(spin)
	tbl := inputs.NewTable("tbl")
	shapePage.AddChild(tbl)
}
`
	reg := catalog.New()
	doc, err := goread.ParseSource("shape_page.glimmer.go", []byte(src), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	spin := doc.FindByID(sourcetrip.IDPrefix + ".busy")
	if spin == nil || spin.Type != "ProgressBar" || spin.Props["Form"] != "ProgressCircular" {
		t.Fatalf("spinner must read as a circular ProgressBar, got %+v", spin)
	}
	out, err := Build("shape_page.glimmer.go", doc, reg, "pages")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{
		`inputs.NewCircularProgress(shapePage.ID() + ".busy")`,
		`.Indeterminate = true`,
		`inputs.NewTable("tbl")`,
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("emitted source lacks %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"NewProgressBar", "NewTree", "ProgressCircular", "TreeTable"} {
		if strings.Contains(string(out), unwanted) {
			t.Errorf("emitted source spells out the shape (%s) instead of keeping its constructor:\n%s", unwanted, out)
		}
	}
	doc2, err := goread.ParseSource("shape_page.glimmer.go", out, reg)
	if err != nil {
		t.Fatalf("re-read: %v\n%s", err, out)
	}
	a, _ := json.Marshal(doc)
	b, _ := json.Marshal(doc2)
	if !bytes.Equal(a, b) {
		t.Errorf("save is not a fixed point:\n%s\n%s", a, b)
	}

	// Edited away from its shape, the node no longer is what the constructor
	// builds: the base constructor is written with the field, and the re-read
	// no longer records the shape constructor.
	spin2 := doc2.FindByID(sourcetrip.IDPrefix + ".busy")
	spin2.Props["Form"] = "ProgressLinear"
	out2, err := Build("shape_page.glimmer.go", doc2, reg, "pages")
	if err != nil {
		t.Fatalf("Build after edit: %v", err)
	}
	if strings.Contains(string(out2), "NewCircularProgress") || !strings.Contains(string(out2), "inputs.NewProgressBar(") {
		t.Errorf("a linear bar must be written with NewProgressBar:\n%s", out2)
	}
	doc3, err := goread.ParseSource("shape_page.glimmer.go", out2, reg)
	if err != nil {
		t.Fatalf("re-read after edit: %v\n%s", err, out2)
	}
	spin3 := doc3.FindByID(sourcetrip.IDPrefix + ".busy")
	if spin3 == nil || spin3.Props[sourcetrip.ShapeCtorKey] != nil {
		t.Errorf("an edited-away shape must not be recorded again, got %+v", spin3)
	}
	if f, _ := spin3.Props["Form"].(string); f == "ProgressCircular" {
		t.Errorf("the edit to a linear bar was lost on save:\n%s", out2)
	}
}
