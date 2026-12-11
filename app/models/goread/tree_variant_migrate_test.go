package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_TableListMigrateToTreeVariant is the regression for the
// Tree-family consolidation: Table and List folded into Tree as Variants, so
// documents saved before the merge call the retired inputs.NewTable /
// inputs.NewList constructors. goread must load them as a Tree carrying the
// right Variant, preserving the other props, so an older saved page keeps its
// flat-table / single-column shape and still opens in the designer.
func TestParseSource_TableListMigrateToTreeVariant(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	tbl := inputs.NewTable("tbl")
	tbl.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name"}})
	p.AddChild(tbl)
	lst := inputs.NewList("lst")
	p.AddChild(lst)
}
`)
	doc, err := ParseSource("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(doc.Root.Children))
	}

	tbl := doc.Root.Children[0]
	if tbl.Type != "Tree" {
		t.Errorf("table type: got %q want Tree (NewTable should fold in)", tbl.Type)
	}
	if tbl.ID != "tbl" {
		t.Errorf("table id: got %q want tbl", tbl.ID)
	}
	if tbl.Props["Variant"] != "TreeTable" {
		t.Errorf("table Variant: got %v want TreeTable", tbl.Props["Variant"])
	}

	lst := doc.Root.Children[1]
	if lst.Type != "Tree" {
		t.Errorf("list type: got %q want Tree (NewList should fold in)", lst.Type)
	}
	if lst.Props["Variant"] != "TreeList" {
		t.Errorf("list Variant: got %v want TreeList", lst.Props["Variant"])
	}
}
