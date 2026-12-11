package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_ButtonGroupToolbarMigratesToToolbar is the regression
// for the ButtonGroup Toolbar removal: a group saved under the retired
// variant renders only Button children, so a mixed bar must load as an
// inputs.Toolbar with the same children — never as a ButtonGroup that
// drops everything but buttons on the next save.
func TestParseSource_ButtonGroupToolbarMigratesToToolbar(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tb := inputs.NewButtonGroup("tb", theme.ButtonText)
	catalog.ApplyVariant(tb, "ButtonGroup", "Toolbar")
	undo := inputs.NewButton("undo", "Undo")
	tb.AddChild(undo)
	zoom := inputs.NewComboBox("zoom", []string{"50%", "100%"})
	tb.AddChild(zoom)
	rt.AddChild(tb)
}
`)
	doc, err := ParseSource("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	node := doc.Root.Children[0]
	if node.Type != "Toolbar" {
		t.Fatalf("type: got %q want Toolbar (the Toolbar variant must migrate off ButtonGroup)", node.Type)
	}
	if node.ID != "tb" {
		t.Errorf("id: got %q want tb (migration keeps the construction id)", node.ID)
	}
	if len(node.Children) != 2 {
		t.Fatalf("children: got %d want 2 (migration keeps the same children)", len(node.Children))
	}
	if node.Children[0].Type != "Button" || node.Children[0].ID != "undo" {
		t.Errorf("first child: got %s %q want Button undo", node.Children[0].Type, node.Children[0].ID)
	}
	if node.Children[1].Type != "ComboBox" || node.Children[1].ID != "zoom" {
		t.Errorf("second child: got %s %q want ComboBox zoom (non-button children must survive)", node.Children[1].Type, node.Children[1].ID)
	}
	if _, ok := node.Props["VariantName"]; ok {
		t.Errorf("VariantName: retired Toolbar name survived as %v (it would re-emit an unknown variant)", node.Props["VariantName"])
	}
	if _, ok := node.Props["Variant"]; ok {
		t.Errorf("Variant: ButtonGroup member enum survived as %v (meaningless on a Toolbar)", node.Props["Variant"])
	}

	// Opening and re-emitting through the tool migrates the file: the
	// bar constructs as inputs.Toolbar holding both children.
	got := string(writeViaCatalog(t, doc))
	for _, want := range []string{
		`inputs.NewToolbar("tb")`,
		`tb.AddChild(undo)`,
		`tb.AddChild(zoom)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("migrated emit missing %q\n--- emitted ---\n%s", want, got)
		}
	}
	if strings.Contains(got, `"ButtonGroup", "Toolbar"`) {
		t.Errorf("migrated emit still applies the retired variant:\n%s", got)
	}
}
