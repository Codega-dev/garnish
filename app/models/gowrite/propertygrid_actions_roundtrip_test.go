package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
)

// propertyGridActionsGo declares a PropertyGrid whose actions are an
// inline []inputs.PropertyAction literal: goread keeps the literal as an
// opaque call so the writer re-emits it verbatim on the grid.
const propertyGridActionsGo = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	RulesGrid := inputs.NewPropertyGrid("RulesGrid")
	RulesGrid.SetToggleTitle("Show")
	RulesGrid.SetActions([]inputs.PropertyAction{{Name: "up", Icon: "arrow-up", Tooltip: "Move up"}, {Name: "del", Icon: "delete", Tooltip: "Delete rule"}})
	rt.AddChild(RulesGrid)
}
`

const propertyGridActionsCall = `RulesGrid.SetActions([]inputs.PropertyAction{{Name: "up", Icon: "arrow-up", Tooltip: "Move up"}, {Name: "del", Icon: "delete", Tooltip: "Delete rule"}})`

// TestPropertyGridActionsRoundTrip: a PropertyGrid's SetActions literal and
// its SetToggleTitle survive read → write → read unchanged.
func TestPropertyGridActionsRoundTrip(t *testing.T) {
	reg := catalog.New()
	doc, err := goread.ParseSource("rt.glimmer.go", []byte(propertyGridActionsGo), reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	out1, err := EmitFile(reg, doc, "pages", "Rt")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	s1 := string(out1)
	for _, want := range []string{propertyGridActionsCall, `RulesGrid.SetToggleTitle("Show")`} {
		if strings.Count(s1, want) != 1 {
			t.Errorf("emitted source carries %q %d times, want once\n--- emitted ---\n%s", want, strings.Count(s1, want), s1)
		}
	}
	doc2, err := goread.ParseSource("rt.glimmer.go", out1, reg)
	if err != nil {
		t.Fatalf("re-ParseSource: %v\n--- emitted ---\n%s", err, s1)
	}
	out2, err := EmitFile(reg, doc2, "pages", "Rt")
	if err != nil {
		t.Fatalf("re-EmitFile: %v", err)
	}
	if string(out2) != s1 {
		t.Errorf("second save differs from the first\n--- first ---\n%s\n--- second ---\n%s", s1, out2)
	}
	if len(doc2.Root.Children) != 1 || doc2.Root.Children[0].ID != "RulesGrid" || len(doc2.Root.Children[0].Children) != 0 {
		t.Errorf("re-parse: want one childless RulesGrid, got %+v", doc2.Root.Children)
	}
}
