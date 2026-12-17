package pagegen

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

// TestStatStripValueIsDisplay pins the stat strip's type roles: each figure is
// a Display label (the big-dashboard-number role) under an Overline caption,
// and both roles survive the emitter into the generated .glimmer.go.
func TestStatStripValueIsDisplay(t *testing.T) {
	block := Block{Primitive: "stat-strip", Props: map[string]any{
		"id": "index",
		"stats": []any{
			map[string]any{"value": "48,210", "caption": "DOCUMENTS"},
			map[string]any{"value": "126 MB", "caption": "INDEX ON DISK"},
		},
	}}
	pb, nodes := resolveBlockForTest(t, nil, block)
	if len(pb.gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", pb.gaps)
	}
	if len(nodes) != 1 {
		t.Fatalf("stat strip produced %d nodes, want one row", len(nodes))
	}
	cells := nodes[0].Children
	if len(cells) != 2 {
		t.Fatalf("stat strip has %d cells, want 2", len(cells))
	}
	for _, cell := range cells {
		caption, value := statCellLabels(t, cell)
		if got := caption.Props["Typography"]; got != "UITextStyleOverline" {
			t.Errorf("%s caption Typography = %v, want UITextStyleOverline", cell.ID, got)
		}
		if got := value.Props["Typography"]; got != "UITextStyleDisplaySmall" {
			t.Errorf("%s value Typography = %v, want UITextStyleDisplaySmall", cell.ID, got)
		}
	}

	_, gaps, src := resolveAndEmit(t, PageSpec{Pages: []PageLayout{{
		Name: "Stats",
		Root: Block{Primitive: "Page", Children: []Block{block}},
	}}})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps emitting the strip: %v", gaps)
	}
	for _, want := range []string{"theme.UITextStyleDisplaySmall", "theme.UITextStyleOverline"} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %s\n%s", want, src)
		}
	}
}

// statCellLabels returns a stat cell's caption and value labels, by the ids
// compositeStatstrip gives them.
func statCellLabels(t *testing.T, cell models.NodeJSON) (caption, value models.NodeJSON) {
	t.Helper()
	var gotCaption, gotValue bool
	for _, k := range cell.Children {
		switch {
		case k.Type == "Label" && k.ID == cell.ID+"-caption":
			caption, gotCaption = k, true
		case k.Type == "Label" && k.ID == cell.ID+"-value":
			value, gotValue = k, true
		}
	}
	if !gotCaption || !gotValue {
		t.Fatalf("stat cell %s: caption found %v, value found %v", cell.ID, gotCaption, gotValue)
	}
	return caption, value
}
