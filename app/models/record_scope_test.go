package models

import (
	"testing"

	"example.com/garnish/app/ops"
)

// A record scope's Fields are a flat list of widget ids that nothing re-checks
// once written. Widgets move — into a nested scope, out of the form entirely —
// and the list does not follow them, so "which scope owns this widget" has to
// be answered from the TREE, not from the list. RecordScopeOwner is that
// answer, and it is the same rule the inspector resolves a field's "Bind field"
// combo against.

// scopedDoc: a bug form with a comment panel nested inside it, each a scope.
func scopedDoc() *Document {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Container", ID: "bug-card"})
	doc.AddChild("bug-card", NodeJSON{Type: "Label", ID: "title"})
	doc.AddChild("bug-card", NodeJSON{Type: "Container", ID: "comment-panel"})
	doc.AddChild("comment-panel", NodeJSON{Type: "Label", ID: "body"})
	doc.AddChild("root", NodeJSON{Type: "Label", ID: "loose"})
	doc.RecordBindings = []RecordBinding{
		{Target: "bug-card", Op: ops.TableQuery{Field: "bugs"}},
		{Target: "comment-panel", Op: ops.TableQuery{Field: "comments"}},
	}
	return doc
}

func TestRecordScopeOwner_NearestScopeWins(t *testing.T) {
	owner := scopedDoc().RecordScopeOwner()

	for id, want := range map[string]string{
		"bug-card":      "bug-card", // a scope owns itself
		"title":         "bug-card",
		"comment-panel": "comment-panel",
		"body":          "comment-panel", // NOT the outer scope it also sits in
	} {
		got := owner[id]
		if got == nil {
			t.Errorf("%s has no owning scope", id)
			continue
		}
		if got.Target != want {
			t.Errorf("%s is owned by %q, want %q", id, got.Target, want)
		}
	}
	if rb, ok := owner["loose"]; ok {
		t.Errorf("a widget outside every scope resolved to %q", rb.Target)
	}
	if rb, ok := owner["no-such-widget"]; ok {
		t.Errorf("an id not in the tree resolved to %q", rb.Target)
	}
}

// The result points INTO the document, so a caller can edit through it the way
// the inspector's helpers do.
func TestRecordScopeOwner_ReturnsLivePointers(t *testing.T) {
	doc := scopedDoc()
	owner := doc.RecordScopeOwner()
	owner["title"].Fields = append(owner["title"].Fields, RecordFieldBinding{Target: "title", Column: "title"})

	if n := len(doc.RecordBindings[0].Fields); n != 1 {
		t.Errorf("the document did not see the edit (%d fields) — the map holds copies", n)
	}
}

// A duplicated Target (a paste, a hand-merged file) resolves to the first, the
// same as every other lookup that scans in document order — so the emitters and
// the inspector agree about which of the two is real.
func TestRecordScopeOwner_DuplicateTargetsResolveToTheFirst(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", NodeJSON{Type: "Label", ID: "title"})
	doc.RecordBindings = []RecordBinding{
		{Target: "card", Op: ops.TableQuery{Field: "bugs"}},
		{Target: "card", Op: ops.TableQuery{Field: "tickets"}},
	}

	owner := doc.RecordScopeOwner()
	if got := owner["title"].QueryField(); got != "bugs" {
		t.Errorf("owner table = %q, want the first declaration (bugs)", got)
	}
}

// A document with no scopes, and a nil one, answer emptily rather than
// panicking — both are states the emitters call into on every save.
func TestRecordScopeOwner_EmptyAndNil(t *testing.T) {
	if owner := New().RecordScopeOwner(); len(owner) != 0 {
		t.Errorf("a document with no bindings returned %d owners", len(owner))
	}
	var nilDoc *Document
	if owner := nilDoc.RecordScopeOwner(); owner != nil {
		t.Errorf("a nil document returned %v", owner)
	}
}

// A scope on a widget that is not in the tree owns nothing — it cannot, since
// ownership is derived by walking. The binding is still in the document; it
// just has no descendants.
func TestRecordScopeOwner_ScopeOnAMissingWidgetOwnsNothing(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Label", ID: "title"})
	doc.RecordBindings = []RecordBinding{{Target: "ghost", Op: ops.TableQuery{Field: "bugs"}}}

	if owner := doc.RecordScopeOwner(); len(owner) != 0 {
		t.Errorf("a scope on a widget that does not exist owns %v", owner)
	}
}

// Deleting the container of a nested scope takes the scope with it, and the
// fields inside it go too — they are descendants, so they are in the same
// delete set. What must not survive is a binding naming either.
func TestPruneRefs_DeletingANestedScopeTakesItsBindingAndFields(t *testing.T) {
	doc := scopedDoc()
	doc.RecordBindings[1].Fields = []RecordFieldBinding{{Target: "body", Column: "body"}}
	doc.RecordBindings[0].Fields = []RecordFieldBinding{{Target: "title", Column: "title"}}

	doc.RemoveByID("comment-panel")
	doc.PruneRefs(map[string]bool{"comment-panel": true, "body": true})

	if len(doc.RecordBindings) != 1 {
		t.Fatalf("bindings = %+v, want only the surviving outer scope", doc.RecordBindings)
	}
	if doc.RecordBindings[0].Target != "bug-card" {
		t.Errorf("surviving scope = %q, want bug-card", doc.RecordBindings[0].Target)
	}
	if len(doc.RecordBindings[0].Fields) != 1 {
		t.Errorf("the outer scope's own field was disturbed: %+v", doc.RecordBindings[0].Fields)
	}
}

// Renaming a scope container moves the scope, its key, and its field targets
// together. Any one left behind names a widget that no longer exists, and the
// regenerated page stops compiling.
func TestRenameRefs_RenamingAScopeContainerCarriesEverything(t *testing.T) {
	doc := scopedDoc()
	doc.RecordBindings[0].Key = RefWidget("bug-list", "selectedRow")
	doc.RecordBindings[0].Fields = []RecordFieldBinding{{Target: "title", Column: "title"}}

	doc.RenameRefs("bug-card", "bug-form")
	if doc.RecordBindings[0].Target != "bug-form" {
		t.Errorf("scope target = %q, want bug-form", doc.RecordBindings[0].Target)
	}

	// Renaming the master moves the key without touching the field bindings.
	doc.RenameRefs("bug-list", "bugs-table")
	if doc.RecordBindings[0].Key.Source != "bugs-table" {
		t.Errorf("key source = %q, want bugs-table", doc.RecordBindings[0].Key.Source)
	}
	if doc.RecordBindings[0].Fields[0].Target != "title" {
		t.Errorf("a field binding moved with an unrelated rename: %+v", doc.RecordBindings[0].Fields)
	}

	// Renaming a field moves only that field.
	doc.RenameRefs("title", "headline")
	if doc.RecordBindings[0].Fields[0].Target != "headline" {
		t.Errorf("field target = %q, want headline", doc.RecordBindings[0].Fields[0].Target)
	}
	if doc.RecordBindings[0].Fields[0].Column != "title" {
		t.Errorf("the COLUMN moved with the widget rename: %q — a column name is not a widget id",
			doc.RecordBindings[0].Fields[0].Column)
	}
}

// A rename to a name nothing holds, or with an empty operand, must be a no-op
// rather than corrupting the refs it walks.
func TestRenameRefs_IgnoresDegenerateRenames(t *testing.T) {
	doc := scopedDoc()
	doc.RecordBindings[0].Fields = []RecordFieldBinding{{Target: "title", Column: "title"}}
	before := doc.RecordBindings[0]

	doc.RenameRefs("", "x")
	doc.RenameRefs("x", "")
	doc.RenameRefs("title", "title")
	doc.RenameRefs("nothing-named-this", "y")

	got := doc.RecordBindings[0]
	if got.Target != before.Target || got.Fields[0].Target != before.Fields[0].Target {
		t.Errorf("a degenerate rename changed the binding: %+v", got)
	}
}
