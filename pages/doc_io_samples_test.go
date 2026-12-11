package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// Old layouts carry captured sample snapshots; opening one drops every
// snapshot (read-size-discard) so it saves clean — never a refusal.
func TestDropSampleSnapshots_ClearsAllLevels(t *testing.T) {
	doc := &models.Document{Datasets: []models.Dataset{
		{
			Target:     "tree",
			SampleRows: []map[string]any{{"id": "a"}, {"id": "b"}},
			Edge:       &models.EdgeSource{SampleRows: []map[string]any{{"from": "a"}}},
			UMLEdges:   &models.UMLEdge{SampleRows: []map[string]any{{"from": "a"}, {"from": "b"}, {"from": "c"}}},
		},
		{Target: "clean"},
	}}
	if got := dropSampleSnapshots(doc); got != 6 {
		t.Fatalf("dropped = %d, want 6", got)
	}
	ds := doc.Datasets[0]
	if len(ds.SampleRows) != 0 || len(ds.Edge.SampleRows) != 0 || len(ds.UMLEdges.SampleRows) != 0 {
		t.Fatal("snapshots survive the migration guard")
	}
	if doc.Datasets[1].SampleRows != nil {
		t.Fatal("clean dataset touched")
	}
}

func TestDropSampleSnapshots_NilSafe(t *testing.T) {
	if got := dropSampleSnapshots(nil); got != 0 {
		t.Fatalf("dropped = %d, want 0", got)
	}
	if got := dropSampleSnapshots(&models.Document{}); got != 0 {
		t.Fatalf("dropped = %d, want 0", got)
	}
}
