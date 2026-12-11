package cards_test

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A registered staged node materializes as an empty host, fills from each
// pushed row, skips repeat rows, and clears with the scopes.
func TestStagedNode_StagesRowSkipsRepeatClears(t *testing.T) {
	calls := 0
	cards.RegisterStagedNode("TestEvidence", func(host *inputs.Container, id string, row map[string]any) {
		calls++
		host.AddChild(inputs.NewLabel(id+"-staged", "staged"))
	})

	v := cards.NewGlimmerView("view")
	v.SetViewDoc(&views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "scope", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
			{Type: "TestEvidence", ID: "ev"},
		}},
		Records: []views.DocRecord{{
			Target: "scope",
			Fields: []views.DocField{{Target: "t", Column: "title"}},
		}},
	}, testReg(), views.NewScope(nil, v))

	if core.FindByID(v, "ev") == nil {
		t.Fatal("staged node lost its host")
	}
	row := map[string]any{"id": "e-1", "title": "T"}
	v.SetRow(row)
	if core.FindByID(v, "e-1-staged") == nil {
		t.Fatal("pushed row staged nothing")
	}
	v.SetRow(row)
	if calls != 1 {
		t.Errorf("repeat row restaged %d times, want no rebuild", calls)
	}
	v.SetRow(map[string]any{"id": "e-2", "title": "T2"})
	if calls != 2 {
		t.Errorf("new row staged %d times, want a rebuild", calls-1)
	}
	v.SetRow(nil)
	if host, _ := core.FindByID(v, "ev").(*inputs.Container); host == nil || len(host.Children()) != 0 {
		t.Error("cleared row left staged content behind")
	}
}
