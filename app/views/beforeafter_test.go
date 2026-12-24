package views

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
)

func beforeAfterTestDoc() *Doc {
	return &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
			{Type: "BeforeAfter", ID: "pair"},
			{Type: "Container", ID: "sub", Children: []models.NodeJSON{
				{Type: "Label", ID: "u"},
			}},
		}},
	}
}

// A fetching scope must carry the component column its pair resolves:
// without it the node cannot name the widget to stage with no error
// anywhere.
func TestBeforeAfterColumns_ScopeProjection(t *testing.T) {
	want := []string{"component", "data", "stateId", "state.name"}
	if got := BeforeAfterColumns(beforeAfterTestDoc(), "root"); !reflect.DeepEqual(got, want) {
		t.Errorf("root columns = %v, want %v", got, want)
	}
	if got := BeforeAfterColumns(beforeAfterTestDoc(), "sub"); len(got) != 0 {
		t.Errorf("sub columns = %v, want none (no BeforeAfter node inside)", got)
	}
	if got := BeforeAfterColumns(beforeAfterTestDoc(), "missing"); len(got) != 0 {
		t.Errorf("missing scope columns = %v, want none", got)
	}
	if got := BeforeAfterColumns(nil, "root"); len(got) != 0 {
		t.Errorf("nil doc columns = %v, want none", got)
	}
}
