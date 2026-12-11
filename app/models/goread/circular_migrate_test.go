package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_CircularProgressMigratesToProgressBar is the regression for
// the CircularProgress→ProgressBar merge: documents saved before the merge
// call the retired inputs.NewCircularProgress constructor. goread must load
// them as a ProgressBar in circular Shape, preserving the other props, so an
// older saved page keeps rendering its spinner.
func TestParseSource_CircularProgressMigratesToProgressBar(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
)

func (spinPage *SpinPage) Build() {
	spinPage.SetLayout(layout.NewVerticalLayout(0))
	spin := inputs.NewCircularProgress("spin")
	spin.Indeterminate = true
	spin.Size = 48
	spinPage.AddChild(spin)
}
`)
	doc, err := ParseSource("spin_page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	node := doc.Root.Children[0]
	if node.Type != "ProgressBar" {
		t.Errorf("type: got %q want ProgressBar (CircularProgress should fold in)", node.Type)
	}
	if node.ID != "spin" {
		t.Errorf("id: got %q want spin", node.ID)
	}
	if node.Props["Form"] != "ProgressCircular" {
		t.Errorf("Form: got %v want ProgressCircular — migrated node must render as a ring", node.Props["Form"])
	}
	if node.Props["Indeterminate"] != true {
		t.Errorf("Indeterminate: got %v want true (props must survive migration)", node.Props["Indeterminate"])
	}
	if node.Props["Size"] != 48 {
		t.Errorf("Size: got %v want 48 (props must survive migration)", node.Props["Size"])
	}
}
