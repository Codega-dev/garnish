package pagecheck

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/uml"
)

func TestCardsOpaqueChildrenBuildInThePageCheck(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient("../../cards/domain_nodes_field_row.glimmer.go", reg)
	if err != nil {
		t.Fatalf("ParseLenient: %v", err)
	}
	root := cards.Materialize(reg, doc)
	if root == nil {
		t.Fatal("Materialize returned nil")
	}
	var found bool
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if _, ok := w.(*uml.EditableLabel); ok {
			found = true
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
	if !found {
		t.Fatal("no *uml.EditableLabel found in materialized tree")
	}
}
