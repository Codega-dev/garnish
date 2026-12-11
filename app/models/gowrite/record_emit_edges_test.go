package gowrite

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A designer saves mid-edit, so the emitter meets documents that are not
// finished: a scope pointing at a widget that has been retyped, a field dragged
// out of the form it was bound in, a binding duplicated by a paste. None of
// those may produce a file that fails to compile — the error would surface in
// generated code the author never opened, at a moment they were doing something
// else entirely.

// mustParse fails unless the saved file is syntactically valid Go, which is the
// floor every one of these cases has to clear.
func mustParse(t *testing.T, src string) *token.FileSet {
	t.Helper()
	fset := token.NewFileSet()
	if _, err := parser.ParseFile(fset, "saved.go", src, parser.AllErrors); err != nil {
		t.Fatalf("saved file is not valid Go: %v\n%s", err, src)
	}
	return fset
}

// saveDoc writes doc into a page file that has no data section yet (the splice
// path) and returns the result.
func saveDoc(t *testing.T, doc *models.Document) string {
	t.Helper()
	reg := catalog.New()
	reg.RegisterRootType("Detail", "", "")
	path := existingPageFile(t, t.TempDir(), "")
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return readFile(t, path)
}

// When the binding body can't be emitted, the body is replaced by an
// explanatory comment — but the SETTER methods still are, and they call
// databinding.SetRecordID. The import scan anchored on databinding.Bind, which
// that path never writes, so the degraded save produced a file referencing a
// package it had not imported.
//
// The degraded path is the one that matters most here: it is reached exactly
// when the document is in a state the author is still fixing, which is the worst
// possible moment to hand them a file that will not build.
func TestSave_SkippedRecordBindingStillImportsWhatTheSettersUse(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	// A field bound to a widget that can't display a value — the author swapped
	// the control, or bound it before deciding. EmitBindRecords has no setter to
	// call, so the whole body is replaced by a comment.
	doc.AddChild("detail", models.NodeJSON{Type: "Container", ID: "not-a-field"})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail",
		Op:     ops.TableQuery{Field: "tickets"},
		Fields: []models.RecordFieldBinding{{Target: "not-a-field", Column: "title"}},
	}}

	got := saveDoc(t, doc)
	mustParse(t, got)

	if !strings.Contains(got, "record binding skipped") {
		t.Fatalf("precondition: the binding was not skipped:\n%s", got)
	}
	if strings.Contains(got, "databinding.") && !strings.Contains(got, `"example.com/garnish/app/databinding"`) {
		t.Errorf("the saved page calls databinding but never imports it:\n%s", got)
	}
}

// Two bindings on one scope is what a paste, a merge, or a hand-edited file
// produces. Emitting both declares the same source variable twice and the same
// setter method twice — two compile errors in generated code, from a document
// the designer will happily go on editing.
func TestSave_DuplicateScopeBindingsEmitOnce(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Label", ID: "title-label"})
	rb := models.RecordBinding{
		Target: "detail",
		Op:     ops.TableQuery{Field: "tickets"},
		Fields: []models.RecordFieldBinding{{Target: "title-label", Column: "title", Field: "Text"}},
	}
	doc.RecordBindings = []models.RecordBinding{rb, rb}

	got := saveDoc(t, doc)
	mustParse(t, got)

	if n := strings.Count(got, "func (detail *Detail) SetRecordID(id string)"); n != 1 {
		t.Errorf("SetRecordID declared %d times, want 1:\n%s", n, got)
	}
	if n := strings.Count(got, "detailRec := gqlsource.NewRecord("); n != 1 {
		t.Errorf("the source variable is declared %d times, want 1", n)
	}
	if n := strings.Count(got, "var DetailRecord = models.RecordBinding{"); n != 1 {
		t.Errorf("the record var is declared %d times, want 1", n)
	}
}

// Two DIFFERENT scopes on one page are legitimate and must both be drivable, by
// distinctly named setters.
func TestSave_TwoScopesGetDistinctSetters(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Container", ID: "bug-card"})
	doc.AddChild("bug-card", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.AddChild("detail", models.NodeJSON{Type: "Container", ID: "comment-card"})
	doc.AddChild("comment-card", models.NodeJSON{Type: "Label", ID: "body-label"})
	doc.RecordBindings = []models.RecordBinding{
		{
			Target: "bug-card", Op: ops.TableQuery{Field: "bugs"},
			Fields: []models.RecordFieldBinding{{Target: "title-label", Column: "title", Field: "Text"}},
		},
		{
			Target: "comment-card", Op: ops.TableQuery{Field: "comments"},
			Fields: []models.RecordFieldBinding{{Target: "body-label", Column: "body", Field: "Text"}},
		},
	}

	got := saveDoc(t, doc)
	mustParse(t, got)

	for _, want := range []string{
		"func (detail *Detail) SetBugCardRecordID(id string)",
		"func (detail *Detail) SetCommentCardRecordID(id string)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing setter %q:\n%s", want, got)
		}
	}
}

// A field bound in one scope and then dragged into ANOTHER ends up listed by
// both: the inspector binds relative to the nearest enclosing scope and never
// revisits the old one. Emitting both makes two Apply closures write the same
// widget from two different rows, and which one the user sees depends on the
// order the fetches land.
//
// The generated code follows the same rule the inspector shows — nearest scope
// wins — rather than the raw list. The losing binding stays in the document, so
// dragging the widget back restores it; nothing is destroyed to make the
// generated code consistent.
func TestSave_AFieldIsDrivenOnlyByItsNearestScope(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Container", ID: "bug-card"})
	doc.AddChild("bug-card", models.NodeJSON{Type: "Container", ID: "comment-card"})
	doc.AddChild("comment-card", models.NodeJSON{Type: "Label", ID: "shared-label"})
	doc.RecordBindings = []models.RecordBinding{
		{
			Target: "bug-card", Op: ops.TableQuery{Field: "bugs"},
			Fields: []models.RecordFieldBinding{{Target: "shared-label", Column: "title", Field: "Text"}},
		},
		{
			Target: "comment-card", Op: ops.TableQuery{Field: "comments"},
			Fields: []models.RecordFieldBinding{{Target: "shared-label", Column: "body", Field: "Text"}},
		},
	}

	got := saveDoc(t, doc)
	mustParse(t, got)

	if !strings.Contains(got, `gqlsource.RecordValue(row, "body")`) {
		t.Errorf("the nearest scope does not drive the field:\n%s", got)
	}
	if strings.Contains(got, `gqlsource.RecordValue(row, "title")`) {
		t.Errorf("an outer scope also drives a field inside a nested one — the two Applies race:\n%s", got)
	}
	// Declined, not deleted: the record var still carries it, so dragging the
	// widget back out restores the binding rather than requiring it be redone.
	if !strings.Contains(got, `{Target: "shared-label", Column: "title", Field: "Text"}`) {
		t.Errorf("the declined binding was erased from the saved file:\n%s", got)
	}
	if n := len(doc.RecordBindings[0].Fields); n != 1 {
		t.Errorf("the outer binding lost its field from the document (%d left) — emitting must not mutate", n)
	}
}

// A scope with no fields yet is the state right after picking a table. It has to
// emit a working, if empty, binding: the setter is what the author reaches for
// next, and a scope that failed to emit has nothing to attach it to.
func TestSave_ScopeWithNoFieldsStillEmitsADrivableBinding(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail",
		Op:     ops.TableQuery{Field: "tickets"},
	}}

	got := saveDoc(t, doc)
	mustParse(t, got)

	for _, want := range []string{
		"detailRec := gqlsource.NewRecord(",
		"databinding.AttachRecord(detail, databinding.BindRecord(",
		"func (detail *Detail) SetRecordID(id string)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q — a table-only scope is not drivable:\n%s", want, got)
		}
	}
}

// A scope whose own container has been deleted or retyped is dropped whole. It
// cannot resolve a widget to attach to, and emitting it would name a variable
// the regenerated Build() no longer declares.
func TestSave_ScopeOnAnUnknownWidgetIsDroppedWithoutBreakingTheFile(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "ghost-card",
		Op:     ops.TableQuery{Field: "tickets"},
		Fields: []models.RecordFieldBinding{{Target: "title-label", Column: "title", Field: "Text"}},
	}}

	got := saveDoc(t, doc)
	mustParse(t, got)

	if strings.Contains(got, "ghost-card") {
		t.Errorf("the saved page still names a widget that does not exist:\n%s", got)
	}
	if strings.Contains(got, "func (detail *Detail) SetGhostCardRecordID") {
		t.Errorf("a setter was emitted for a scope with no widget:\n%s", got)
	}
}
