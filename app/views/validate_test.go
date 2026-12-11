package views

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

func validTestDoc() *Doc {
	return &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
			{Type: "Button", ID: "go"},
		}},
		Records: []DocRecord{{
			Target: "root",
			Fields: []DocField{{Target: "t", Column: "title"}},
		}},
		Wires: []DocWire{
			{SenderID: "go", Signal: "Clicked", Command: "refresh"},
		},
	}
}

func TestValidateDoc_AcceptsGoodDoc(t *testing.T) {
	if reasons := ValidateDoc(validTestDoc()); len(reasons) != 0 {
		t.Fatalf("good doc rejected: %s", DocIssue(reasons))
	}
	if reasons := ValidateDoc(nil); len(reasons) == 0 {
		t.Fatal("nil doc should be rejected")
	}
}

func TestValidateDoc_RejectsWithReasons(t *testing.T) {
	doc := &Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Container", ID: "scope", Children: []models.NodeJSON{
				{Type: "Label", ID: "t"},
				{Type: "Label", ID: "t"},
				{Type: "Label", ID: ""},
			}},
			{Type: "Label", ID: "outside"},
		}},
		Datasets: []DocDataset{
			{Name: "d1", Target: "ghost", Table: "tickets", Columns: []string{"title"}},
			{Name: "d2", Target: "root"},
		},
		Records: []DocRecord{{
			Target: "scope",
			Fields: []DocField{
				{Target: "outside", Column: "title"},
				{Target: "ghost", Column: "title"},
				{Target: "t", Column: ""},
			},
		}},
		Wires: []DocWire{
			{SenderID: "go", Signal: "Clicked", Command: "x"},
			{SenderID: "t", Signal: "Hovered", Command: "x"},
			{SenderID: "t", Signal: "Clicked", Command: ""},
		},
	}
	joined := DocIssue(ValidateDoc(doc))
	for _, want := range []string{
		"duplicate widget id", "has no id",
		"targets unknown widget", "names no table", "selects no columns",
		"not inside scope", "binds unknown widget", "no target or column",
		"sender", "not installed by the renderer", "no sender or command",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("reasons %q lack %q", joined, want)
		}
	}
}

func TestValidateSpec_CatchesViewScopeMismatch(t *testing.T) {
	pushOnly := validTestDoc() // no fetching scopes
	if reasons := ValidateSpec("k", "kinds", pushOnly); len(reasons) == 0 {
		t.Error("view set with push-only scopes should warn")
	} else if !strings.Contains(DocIssue(reasons), "push the anchor only") {
		t.Errorf("reasons = %q, want the anchor-only note", DocIssue(reasons))
	}
	fetching := validTestDoc()
	fetching.Records[0].Table = "kinds"
	if reasons := ValidateSpec("k", "", fetching); len(reasons) == 0 {
		t.Error("fetching scopes with no view should warn")
	}
	fetchingOK := validTestDoc()
	fetchingOK.Records[0].Table = "kinds"
	if reasons := ValidateSpec("kinds", "kinds", fetchingOK); len(reasons) != 0 {
		t.Errorf("matching view+fetching rejected: %s", DocIssue(reasons))
	}
}
