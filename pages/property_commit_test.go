package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// The Fields tree's free-solo cells commit through commitPropertyValue:
// columns bind, literals set the static prop, "" unbinds. These pin the
// routing — the cells themselves only forward the committed text.

func commitTestDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Label", ID: "title"})
	setRecordSource(doc, "card", "tickets")
	return doc
}

func commitTestCols() []schemaColumn {
	return []schemaColumn{
		{Name: "title", Base: "text"},
		{Name: "count", Base: "int"},
	}
}

func commitScope(t *testing.T, doc *models.Document) *models.RecordBinding {
	t.Helper()
	if !propBindable("Label", "Text") {
		t.Fatal("Label.Text is not bindable — the commit tests bind it")
	}
	scope := enclosingRecordScope(doc, "title")
	if scope == nil {
		t.Fatal("no record scope enclosing title")
	}
	return scope
}

func boundColumn(t *testing.T, scope *models.RecordBinding) (string, bool) {
	t.Helper()
	col, fn, ok := fieldBindingFor(scope, "title", "Text", primaryProperty("Label"))
	if fn != nil {
		t.Fatalf("unexpected function binding %+v", fn)
	}
	return col, ok
}

// Picking an offered column authors a column binding.
func TestCommitPropertyValue_BindsOfferedColumn(t *testing.T) {
	doc := commitTestDoc()
	scope := commitScope(t, doc)
	if !commitPropertyValue(doc, scope, "title", "Text", "title", commitTestCols(), nil) {
		t.Fatal("committing a column should change the document")
	}
	if col, ok := boundColumn(t, scope); !ok || col != "title" {
		t.Errorf("bound = %q, %v; want title, true", col, ok)
	}
}

// Typing a literal sets the static prop and binds nothing.
func TestCommitPropertyValue_LiteralSetsStatic(t *testing.T) {
	doc := commitTestDoc()
	scope := commitScope(t, doc)
	if !commitPropertyValue(doc, scope, "title", "Text", "Hello", commitTestCols(), nil) {
		t.Fatal("committing a literal should change the document")
	}
	if _, ok := boundColumn(t, scope); ok {
		t.Error("a literal must not author a binding")
	}
	if got := doc.FindByID("title").Props["Text"]; got != "Hello" {
		t.Errorf("static Text = %v, want Hello", got)
	}
}

// Clearing a bound property unbinds but keeps the static value underneath —
// the next rebuild shows the static editor content, not a blank.
func TestCommitPropertyValue_ClearUnbindsKeepsStatic(t *testing.T) {
	doc := commitTestDoc()
	scope := commitScope(t, doc)
	cols := commitTestCols()
	commitPropertyValue(doc, scope, "title", "Text", "title", cols, nil)
	doc.FindByID("title").Props = map[string]interface{}{"Text": "Hi"}
	if !commitPropertyValue(doc, scope, "title", "Text", "", cols, nil) {
		t.Fatal("clearing a binding should change the document")
	}
	if _, ok := boundColumn(t, scope); ok {
		t.Error("clear must unbind")
	}
	if got := doc.FindByID("title").Props["Text"]; got != "Hi" {
		t.Errorf("static Text = %v, want the preserved Hi", got)
	}
}

// Committing the currently-held column re-binds it even when the schema no
// longer offers it — the stale binding rides, exactly as the tree cell
// displays it, instead of flipping to a literal.
func TestCommitPropertyValue_StaleBindingRides(t *testing.T) {
	doc := commitTestDoc()
	scope := commitScope(t, doc)
	setFieldBindingFor(doc, "card", "title", "Text", "renamed")
	// Re-committing is a no-op when nothing changed — but it must keep the
	// binding, never flip the held value into a static literal.
	commitPropertyValue(doc, scope, "title", "Text", "renamed", commitTestCols(), nil)
	if col, ok := boundColumn(t, scope); !ok || col != "renamed" {
		t.Errorf("bound = %q, %v; want renamed, true", col, ok)
	}
	if _, hasStatic := doc.FindByID("title").Props["Text"]; hasStatic {
		t.Error("re-committing a held column must not write a static prop")
	}
}

// Clearing an unbound property clears the static value — the same as
// clearing the old static TextInput.
func TestCommitPropertyValue_ClearUnboundClearsStatic(t *testing.T) {
	doc := commitTestDoc()
	scope := commitScope(t, doc)
	doc.FindByID("title").Props = map[string]interface{}{"Text": "Hi"}
	if !commitPropertyValue(doc, scope, "title", "Text", "", commitTestCols(), nil) {
		t.Fatal("clearing static text should change the document")
	}
	if got := doc.FindByID("title").Props["Text"]; got != "" {
		t.Errorf("static Text = %v, want cleared", got)
	}
}

// A Checkbox's Checked bool is a bindable property — it binds in its
// Fields row, so the top-level "Bind field" combo is gone for it — while
// its Options list stays unbindable.
func TestBindableProps_IncludesCheckedBool(t *testing.T) {
	if !propBindable("Checkbox", "Checked") {
		t.Error("Checkbox.Checked must be bindable — its Fields row owns the bind")
	}
	if propBindable("Checkbox", "Options") {
		t.Error("Checkbox.Options is a list, not a scalar a column can feed")
	}
}

func boolCommitTestDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card"})
	doc.AddChild("card", models.NodeJSON{Type: "Checkbox", ID: "cb1"})
	setRecordSource(doc, "card", "tickets")
	return doc
}

func boolCommitTestCols() []schemaColumn {
	return []schemaColumn{
		{Name: "enabled", Base: "bool"},
		{Name: "title", Base: "text"},
	}
}

func boolCommitScope(t *testing.T, doc *models.Document) *models.RecordBinding {
	t.Helper()
	if !propBindable("Checkbox", "Checked") {
		t.Fatal("Checkbox.Checked is not bindable — the bool commit tests bind it")
	}
	scope := enclosingRecordScope(doc, "cb1")
	if scope == nil {
		t.Fatal("no record scope enclosing cb1")
	}
	return scope
}

func boolBoundColumn(t *testing.T, scope *models.RecordBinding) (string, bool) {
	t.Helper()
	col, fn, ok := fieldBindingFor(scope, "cb1", "Checked", primaryProperty("Checkbox"))
	if fn != nil {
		t.Fatalf("unexpected function binding %+v", fn)
	}
	return col, ok
}

// Picking an offered bool column authors a column binding without touching
// the static checkbox value.
func TestCommitPropertyValue_BoolBindsOfferedColumn(t *testing.T) {
	doc := boolCommitTestDoc()
	scope := boolCommitScope(t, doc)
	doc.FindByID("cb1").Props = map[string]interface{}{"Checked": true}
	if !commitPropertyValue(doc, scope, "cb1", "Checked", "enabled", boolCommitTestCols(), nil) {
		t.Fatal("committing a bool column should change the document")
	}
	if col, ok := boolBoundColumn(t, scope); !ok || col != "enabled" {
		t.Errorf("bound = %q, %v; want enabled, true", col, ok)
	}
	if got := doc.FindByID("cb1").Props["Checked"]; got != true {
		t.Errorf("static Checked = %v, want the preserved true", got)
	}
}

// A non-column string commits nothing for a bool prop — the static value
// is the row's checkbox, never typed text.
func TestCommitPropertyValue_BoolIgnoresLiteral(t *testing.T) {
	doc := boolCommitTestDoc()
	scope := boolCommitScope(t, doc)
	if commitPropertyValue(doc, scope, "cb1", "Checked", "Hello", boolCommitTestCols(), nil) {
		t.Error("a string literal must not write into a bool prop")
	}
	if _, ok := boolBoundColumn(t, scope); ok {
		t.Error("a literal must not author a binding")
	}
	if _, hasStatic := doc.FindByID("cb1").Props["Checked"]; hasStatic {
		t.Error("a literal must not write a static bool prop")
	}
}

// Clearing a bound bool unbinds but keeps the static checkbox value.
func TestCommitPropertyValue_BoolClearUnbindsKeepsStatic(t *testing.T) {
	doc := boolCommitTestDoc()
	scope := boolCommitScope(t, doc)
	cols := boolCommitTestCols()
	commitPropertyValue(doc, scope, "cb1", "Checked", "enabled", cols, nil)
	doc.FindByID("cb1").Props = map[string]interface{}{"Checked": true}
	if !commitPropertyValue(doc, scope, "cb1", "Checked", "", cols, nil) {
		t.Fatal("clearing a bool binding should change the document")
	}
	if _, ok := boolBoundColumn(t, scope); ok {
		t.Error("clear must unbind")
	}
	if got := doc.FindByID("cb1").Props["Checked"]; got != true {
		t.Errorf("static Checked = %v, want the preserved true", got)
	}
}
