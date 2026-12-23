package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
)

// TestTreeColumnSpaceWidthsHaveNoDrops pins the TreeColumn Space-width fix at
// the goread level — the path the designer and cmd/glimmer-roundtrip use. A
// whole Build() holding the exact SetColumns statement from
// cards/chart_bind_panel.glimmer.go (Space-valued MinWidth and Width) must
// parse with zero drops and keep all three columns, and their Space widths,
// in the node's props.
func TestTreeColumnSpaceWidthsHaveNoDrops(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	ChartChannels := inputs.NewTree("ChartChannels")
	ChartChannels.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Column", MinWidth: theme.Active().Tokens.Space(28)}, inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnFixed, Width: theme.Active().Tokens.Space(20)}, inputs.TreeColumn{Title: "Role", MinWidth: theme.Active().Tokens.Space(32)}})
	p.AddChild(ChartChannels)
}
`)
	doc, drops, err := ParseSourceWithDrops("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if doc == nil || len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %+v", doc)
	}
	cols, ok := doc.Root.Children[0].Props["Columns"].([]interface{})
	if !ok || len(cols) != 3 {
		t.Fatalf("Props[\"Columns\"] = %#v, want a 3-element []interface{}", doc.Root.Children[0].Props["Columns"])
	}
	c0, ok := cols[0].(map[string]interface{})
	if !ok || c0["MinWidth"] != "space:28" {
		t.Errorf("column 0 = %#v, want map with MinWidth \"space:28\"", cols[0])
	}
	c1, ok := cols[1].(map[string]interface{})
	if !ok || c1["Width"] != "space:20" || c1["Sizing"] != "Fixed" {
		t.Errorf("column 1 = %#v, want map with Width \"space:20\" and Sizing \"Fixed\"", cols[1])
	}
	c2, ok := cols[2].(map[string]interface{})
	if !ok || c2["MinWidth"] != "space:32" {
		t.Errorf("column 2 = %#v, want map with MinWidth \"space:32\"", cols[2])
	}
}
