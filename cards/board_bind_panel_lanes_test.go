package cards

import (
	"testing"

	"example.com/garnish/app/models"
)

func TestBoardBindPanel_LaneRowsFollowTheDataset(t *testing.T) {
	p, dsp, got := boardPanel(t)
	ds := *dsp
	ds.BoardLanes = []models.BoardLane{
		{Key: "todo", Title: "To do", WipLimit: 3},
		{Key: "doing", Title: "Doing", WipLimit: 0},
		{Key: "done", Title: "Done", WipLimit: 0},
	}
	p.SetDataset(ds)

	rows := p.lanesTree.VisibleNodes()
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	labels := make([]string, len(rows))
	for i, n := range rows {
		labels[i] = n.Label
	}
	if labels[0] != "todo" || labels[1] != "doing" || labels[2] != "done" {
		t.Fatalf("labels = %v, want [todo doing done]", labels)
	}
	if p.lanesTree.CellRawValue(rows[0], 1) != "To do" {
		t.Fatalf("title raw = %v, want To do", p.lanesTree.CellRawValue(rows[0], 1))
	}
	if p.lanesTree.CellRawValue(rows[0], 2) != "3" {
		t.Fatalf("wip raw = %v, want 3", p.lanesTree.CellRawValue(rows[0], 2))
	}
	if !p.lanesTree.Deletable {
		t.Fatal("Deletable = false, want true")
	}

	ds.BoardLanes = []models.BoardLane{
		{Key: "todo", Title: "To do", WipLimit: 3},
		{Key: "doing", Title: "Doing", WipLimit: 0},
	}
	p.SetDataset(ds)
	rows = p.lanesTree.VisibleNodes()
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}

	beforeStructural := got.structural
	p.lanes.Remove("todo")
	if len(ds.BoardLanes) != 1 || ds.BoardLanes[0].Key != "doing" {
		t.Fatalf("BoardLanes = %+v, want [doing]", ds.BoardLanes)
	}
	if got.structural != beforeStructural+1 {
		t.Fatalf("structural = %d, want %d", got.structural, beforeStructural+1)
	}

	ds.BoardLanes = nil
	p.SetDataset(ds)
	if len(p.lanesTree.VisibleNodes()) != 0 {
		t.Fatalf("rows = %d, want 0", len(p.lanesTree.VisibleNodes()))
	}
}
