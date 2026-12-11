//go:build shots

package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
)

// InspectorConditionsShot is the inspector over a Button whose Enabled field
// takes two conditions (expanded: each condition's reading beside the value it
// chooses, then otherwise) and whose Visible field takes one (collapsed, with
// its count) — the artboard's conditional rows, through the real condition
// host path the designer wires.
func InspectorConditionsShot() core.Widget {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "saveBtn", Props: map[string]interface{}{"Text": "Save"}})
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "statusPick"})
	when := func(ref, val string) string {
		return predicate.Node{Op: predicate.OpEq, Ref: ref, Val: val}.Canonical()
	}
	doc.SetConditions("saveBtn", "Enabled", []catalog.Conditional{
		{When: when("statusPick.value", "locked"), Value: "false"},
		{When: when("record.status", "closed"), Value: "false"},
	})
	doc.SetConditions("saveBtn", "Visible", []catalog.Conditional{
		{When: when("record.archived", "true"), Value: "false"},
	})
	schema := predicate.SliceSchema{
		{Ref: "statusPick.value", Label: "statusPick value", Kind: predicate.KindText},
		{Ref: "record.status", Label: "record status", Kind: predicate.KindChoice},
		{Ref: "record.archived", Label: "record archived", Kind: predicate.KindFlag},
	}
	in := NewInspector()
	in.SetConditionHost(doc.ConditionsFor, doc.SetConditions,
		func(string, string, bool) predicate.Schema { return schema })
	in.SetSelection(doc.FindByID("saveBtn"))
	in.Layout(render.Rect{W: 360, H: 900})
	in.expandRow("fe:Enabled")
	return in
}
