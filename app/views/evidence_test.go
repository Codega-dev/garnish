package views

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
)

func evidenceTestDoc() *Doc {
	return &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
			{Type: "Evidence", ID: "evidence"},
			{Type: "Container", ID: "sub", Children: []models.NodeJSON{
				{Type: "Label", ID: "u"},
			}},
		}},
	}
}

// A fetching scope must carry every column the evidence merge reads:
// without the data side-channel and the typed columns in the projection
// the node stages an empty finding with no error anywhere.
func TestEvidenceColumns_ScopeProjection(t *testing.T) {
	want := []string{"data", "component", "repo", "filePath"}
	if got := EvidenceColumns(evidenceTestDoc(), "root"); !reflect.DeepEqual(got, want) {
		t.Errorf("root columns = %v, want %v", got, want)
	}
	if got := EvidenceColumns(evidenceTestDoc(), "sub"); len(got) != 0 {
		t.Errorf("sub columns = %v, want none (no Evidence node inside)", got)
	}
	if got := EvidenceColumns(evidenceTestDoc(), "missing"); len(got) != 0 {
		t.Errorf("missing scope columns = %v, want none", got)
	}
	if got := EvidenceColumns(nil, "root"); len(got) != 0 {
		t.Errorf("nil doc columns = %v, want none", got)
	}
}
