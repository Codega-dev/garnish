package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/render"
)

// detailFormDoc is the shape the record UX exists for: a master Table beside a
// container of fields whose ids match the table's columns.
func detailFormDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets-table"})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "TextInput", ID: "title"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "TextInput", ID: "owner-input"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "ButtonGroup", ID: "archived"})
	return doc
}

var ticketColumns = []schemaColumn{
	{Name: "title", Base: "string"},
	{Name: "owner", Base: "string"},
	{Name: "archived", Base: "bool"},
	{Name: "created", Base: "timestamp"},
}

// --- happy path -------------------------------------------------------------

// The whole point of the feature, start to finish: bind a container to a table
// and its fields wire themselves up by name. Pins the seeding convention (exact
// id, the "-input" suffix, and the type gate) as one behaviour rather than three
// separate unit assertions, because it is one promise to the user.
func TestRecordFlow_BindingATableSeedsFieldsByName(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()

	if !setRecordSource(doc, "detail-card", "tickets") {
		t.Fatal("setRecordSource returned false for a container")
	}
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	rb := enclosingRecordScope(doc, "title")
	if rb == nil {
		t.Fatal("a field inside the bound container sees no scope")
	}
	want := map[string]string{
		"title":       "title",    // exact id match
		"owner-input": "owner",    // the "-input" suffix is stripped
		"archived":    "archived", // bool column → bool sink
	}
	got := map[string]string{}
	for _, f := range rb.Fields {
		got[f.Target] = f.Column
	}
	for target, column := range want {
		if got[target] != column {
			t.Errorf("field %q bound to %q, want %q (all: %+v)", target, got[target], column, rb.Fields)
		}
	}
	if len(rb.Fields) != len(want) {
		t.Errorf("seeded %d bindings, want %d: %+v", len(rb.Fields), len(want), rb.Fields)
	}
	if _, bound := got["created"]; bound {
		t.Error("a column with no matching widget must not invent a binding")
	}
}

// The name match is not enough on its own — the widget has to be able to show
// the value. A Switch named after a text column would otherwise seed itself to
// a string and render every row as "off".
func TestRecordFlow_SeedingRefusesATypeMismatch(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	doc.AddChild("detail-card", models.NodeJSON{Type: "ButtonGroup", ID: "email"})
	setRecordSource(doc, "detail-card", "tickets")

	seedRecordFields(doc, reg, "detail-card", []schemaColumn{
		{Name: "email", Base: "string"},
		{Name: "archived", Base: "bool"},
	})

	rb := recordForTarget(doc, "detail-card")
	if got := seededColumn(rb, "email", "Checked"); got != "" {
		t.Errorf("a switch group was seeded to the string column %q", got)
	}
	if got := seededColumn(rb, "archived", "Checked"); got != "archived" {
		t.Errorf("the bool column should still seed its switch group: archived → %q", got)
	}
}

// Seeding is a convenience, not an authority: a binding the user already made
// stays as they made it, and re-running the seed is a no-op rather than a
// second copy of every field.
func TestRecordFlow_SeedingIsIdempotentAndNeverOverwrites(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "title", "owner") // deliberately "wrong"

	seedRecordFields(doc, reg, "detail-card", ticketColumns)
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	rb := recordForTarget(doc, "detail-card")
	if rb == nil {
		t.Fatal("scope disappeared")
	}
	seen := map[string]int{}
	for _, f := range rb.Fields {
		seen[f.Target]++
	}
	for target, n := range seen {
		if n != 1 {
			t.Errorf("field %q has %d bindings after two seeds, want 1", target, n)
		}
	}
	if col := seededColumn(rb, "title", "Text"); col != "owner" {
		t.Errorf("seeding overwrote the user's binding: title → %q, want %q", col, "owner")
	}
}

// A bound page must still be a page: save it and read it back, bindings intact.
// The designer's own round-trip is where a binding silently evaporates — the
// user sees it in the inspector, saves, reopens, and it is gone.
func TestRecordFlow_BindingsSurviveSaveAndReload(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	setRecordKey(doc, "detail-card", "tickets-table", recordKeyOnSelect)
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	path := filepath.Join(t.TempDir(), "board.glimmer.go")
	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded, err := goread.Parse(path, reg)
	if err != nil {
		src, _ := os.ReadFile(path)
		t.Fatalf("Parse: %v\n--- saved ---\n%s", err, src)
	}

	rb := recordForTarget(reloaded, "detail-card")
	if rb == nil {
		t.Fatalf("record binding did not survive the round-trip; bindings = %+v", reloaded.RecordBindings)
	}
	if rb.QueryField() != "tickets" {
		t.Errorf("table = %q, want tickets", rb.QueryField())
	}
	if rb.Key.Source != "tickets-table" {
		t.Errorf("key master = %q, want tickets-table", rb.Key.Source)
	}
	if got := seededColumn(rb, "owner-input", "Text"); got != "owner" {
		t.Errorf("field binding lost in the round-trip: owner-input → %q, want owner", got)
	}
}

// The designer's actual loop on the shape a reusable detail widget has: a
// KEYLESS scope on the document ROOT, whose id arrives from its host. Edit,
// save, reload, save again — and the second file has to equal the first.
//
// Both halves of that shape were emitter bugs in their own right (a keyless
// scope used to emit nothing at all; a root scope used to look itself up), so
// the combination is worth driving through the real save/parse rather than
// asserting on emitted text. A drift here means every session the user opens
// this file rewrites it, and the diff noise buries whatever they actually
// changed.
func TestRecordFlow_KeylessRootScopeSurvivesTheEditSaveReloadLoop(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc := models.New()
	doc.Root.ID = "bug"
	doc.AddChild("bug", models.NodeJSON{Type: "TextInput", ID: "title"})
	doc.AddChild("bug", models.NodeJSON{Type: "TextInput", ID: "owner-name"})
	setRecordSource(doc, "bug", "bugs")
	setFieldBinding(doc, "bug", "title", "title")
	setFieldBinding(doc, "bug", "owner-name", "owner.name") // across a join

	dir := t.TempDir()
	path := filepath.Join(dir, "bug.glimmer.go")
	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v\n--- saved ---\n%s", err, first)
	}
	rb := recordForTarget(reloaded, "bug")
	if rb == nil {
		t.Fatalf("the root scope did not survive reload; bindings = %+v", reloaded.RecordBindings)
	}
	if !rb.Key.IsZero() {
		t.Errorf("a key appeared out of nowhere: %+v", rb.Key)
	}
	if got := fieldColumn(rb, "owner-name"); got != "owner.name" {
		t.Errorf("the joined binding reloaded as %q, want owner.name", got)
	}

	if err := gowrite.Save(path, reloaded, reg); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("saving what was just loaded rewrote the file:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
	// The host-facing seam has to be there, exactly once.
	if n := strings.Count(string(second), "func (bug *Bug) SetRecordID(id string) {"); n != 1 {
		t.Errorf("SetRecordID appears %d times, want 1:\n%s", n, second)
	}
}

// Re-pointing a scope at a different table must not leave the old table's
// columns bound underneath. The field bindings are column NAMES: carried over
// verbatim they name columns the new table doesn't have, so the generated
// single-row query asks for fields that don't exist and the form fails at
// runtime — long after the two clicks that caused it.
func TestRecordFlow_ChangingTheTableDropsColumnsTheNewTableLacks(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	seedRecordFields(doc, reg, "detail-card", ticketColumns)
	if seededColumn(recordForTarget(doc, "detail-card"), "owner-input", "Text") != "owner" {
		t.Fatal("precondition: the tickets binding was not seeded")
	}

	// "users" shares "title" with tickets but has no "owner" or "archived".
	userColumns := []schemaColumn{
		{Name: "title", Base: "string"},
		{Name: "email", Base: "string"},
	}
	columnsFor := func(table string) []schemaColumn {
		if table == "users" {
			return userColumns
		}
		return ticketColumns
	}
	if !applyRecordTable(doc, reg, "detail-card", "users", columnsFor) {
		t.Fatal("re-pointing the scope at another table reported no change")
	}

	rb := recordForTarget(doc, "detail-card")
	if rb == nil {
		t.Fatal("scope disappeared on retarget")
	}
	if got := seededColumn(rb, "title", "Text"); got != "title" {
		t.Errorf("a column both tables share should survive: title → %q", got)
	}
	for _, dead := range []string{"owner-input", "archived"} {
		prop := "Text"
		if dead == "archived" {
			prop = "Checked"
		}
		if got := seededColumn(rb, dead, prop); got != "" {
			t.Errorf("%s still bound to %q, a column the new table does not have", dead, got)
		}
	}
	for _, col := range rb.Columns() {
		found := false
		for _, c := range userColumns {
			if c.Name == col {
				found = true
			}
		}
		if !found {
			t.Errorf("query would select %q, which is not a column of the new table", col)
		}
	}
}

// An authored binding is an edit like any other: undo has to take it back, or
// the user's only way out of a mis-click is to re-open the combo and hunt for
// "(none)".
func TestRecordFlow_BindingIsUndoable(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	before := c.Doc().Clone() // what the inspector snapshots before an edit
	setRecordSource(c.Doc(), "detail-card", "tickets")
	seedRecordFields(c.Doc(), reg, "detail-card", ticketColumns)
	c.RecordSnapshot(before)

	if !c.Undo() {
		t.Fatal("Undo reported nothing to undo after a binding edit")
	}
	if rb := recordForTarget(c.Doc(), "detail-card"); rb != nil {
		t.Errorf("undo left the record binding in place: %+v", *rb)
	}
}

// --- reference integrity through the canvas ---------------------------------

// Renaming a bound field from the inspector must carry its binding. The rename
// runs through the canvas (which also re-points the live node), so this covers
// the path a user actually takes rather than the models helper alone.
func TestRecordFlow_RenamingABoundFieldCarriesItsBinding(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	setRecordSource(doc, "detail-card", "tickets")
	setRecordKey(doc, "detail-card", "tickets-table", recordKeyOnSelect)
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	if !c.RenameNode("owner-input", "assignee") {
		t.Fatal("RenameNode returned false")
	}
	rb := recordForTarget(c.Doc(), "detail-card")
	if rb == nil {
		t.Fatal("scope binding lost on rename")
	}
	if got := seededColumn(rb, "assignee", "Text"); got != "owner" {
		t.Errorf("renamed field lost its column: assignee → %q, want owner", got)
	}
	if fieldColumn(rb, "owner-input") != "" {
		t.Errorf("binding still names the old id: %+v", rb.Fields)
	}

	// The scope container and the master are references too.
	if !c.RenameNode("detail-card", "detail-panel") || !c.RenameNode("tickets-table", "ticket-list") {
		t.Fatal("RenameNode returned false for the scope / master")
	}
	moved := recordForTarget(c.Doc(), "detail-panel")
	if moved == nil {
		t.Fatalf("scope binding did not follow its container; bindings = %+v", c.Doc().RecordBindings)
	}
	if moved.Key.Source != "ticket-list" {
		t.Errorf("key master = %q, want ticket-list", moved.Key.Source)
	}
}

// Deleting a bound field takes its binding with it, so the regenerated page
// never calls a setter on a widget that is no longer declared.
func TestRecordFlow_DeletingABoundFieldDropsItsBinding(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	setRecordSource(doc, "detail-card", "tickets")
	seedRecordFields(doc, reg, "detail-card", ticketColumns)

	if !c.Delete("owner-input") {
		t.Fatal("Delete returned false")
	}
	rb := recordForTarget(c.Doc(), "detail-card")
	if rb == nil {
		t.Fatal("deleting one field must not drop the scope")
	}
	if fieldColumn(rb, "owner-input") != "" {
		t.Errorf("binding for the deleted widget survived: %+v", rb.Fields)
	}
	if seededColumn(rb, "title", "Text") != "title" {
		t.Errorf("sibling binding was disturbed: %+v", rb.Fields)
	}
}

// --- emit boundary ----------------------------------------------------------

// An orphaned field target — a binding naming a widget that is not in the tree
// — is skipped on its own, and the rest of the form still wires. (This is not
// hypothetical: renaming a bound field left exactly this state on disk before
// Document.RenameRefs carried the reference.)
//
// This test previously pinned the opposite blast radius: one stale target
// unwired the ENTIRE detail form, and the only evidence was a comment in
// generated code nobody reads. Its own note said to change that deliberately if
// a per-field skip ever arrived, and to keep the part that matters — which is
// the invariant below, not the blast radius.
//
// **The emitter must never emit wiring for a widget that isn't in the tree.**
// That would be a setter call on a variable the regenerated Build() never
// declares, i.e. a page that no longer compiles. Widening the skip is safe;
// narrowing it past this line is not.
func TestRecordEmit_OrphanedFieldIsSkippedWithoutUnwiringTheForm(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefWidget("tickets-table", "selectedRow"),
		Fields: []models.RecordFieldBinding{
			{Target: "title", Column: "title", Field: "Text"},
			{Target: "ghost-field", Column: "owner"}, // never in the tree
		},
	}}

	path := filepath.Join(t.TempDir(), "board.glimmer.go")
	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	src := string(raw)

	body := bindRecordsBody(t, src)
	// Naming the id in a comment would be fine. Resolving it is not: FindByID is
	// how the wiring reaches a widget, and the generated lookup would be followed
	// by a setter on a variable the regenerated Build() never declares.
	if strings.Contains(body, "ghost-field") {
		t.Errorf("bindRecords reaches for a widget that does not exist — the page will not compile:\n%s", body)
	}
	if strings.Contains(body, `"owner"`) {
		t.Errorf("the orphan's column is still projected, so the query selects a field nothing reads:\n%s", body)
	}
	// The healthy half of the form is untouched — that is the whole point of
	// skipping per field rather than per binding.
	if !strings.Contains(body, "databinding.BindRecord(") {
		t.Errorf("the binding was dropped wholesale over one stale field:\n%s", body)
	}
	if !strings.Contains(body, `databinding.SetWidgetField(title, "TextInput", "Text", databinding.AsString(gqlsource.RecordValue(row, "title")))`) {
		t.Errorf("the field that was fine did not wire:\n%s", body)
	}
}

// bindRecordsBody returns the text between the generated bindRecords signature
// and the end of the emitted file, so a test can assert on the wiring alone
// rather than on the authored var literal above it (which legitimately carries
// whatever the designer recorded).
func bindRecordsBody(t *testing.T, src string) string {
	t.Helper()
	const marker = ") bindRecords() {"
	i := strings.Index(src, marker)
	if i < 0 {
		t.Fatalf("no bindRecords method was emitted:\n%s", src)
	}
	return src[i+len(marker):]
}

// A relationship path is a column path like any other as far as storage goes,
// but it is the one shape a naive emitter or parser could mangle (the dot).
// Round-tripped through the real save/load so a dotted binding can't be quietly
// flattened, split, or dropped between sessions.
func TestRecordFlow_RelationPathSurvivesSaveAndReload(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc := detailFormDoc()
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBindingFor(doc, "detail-card", "title", "Text", "owner.name")

	path := filepath.Join(t.TempDir(), "board.glimmer.go")
	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded, err := goread.Parse(path, reg)
	if err != nil {
		src, _ := os.ReadFile(path)
		t.Fatalf("Parse: %v\n--- saved ---\n%s", err, src)
	}
	if got := seededColumn(recordForTarget(reloaded, "detail-card"), "title", "Text"); got != "owner.name" {
		t.Errorf("relation path after round-trip = %q, want %q", got, "owner.name")
	}

	src, _ := os.ReadFile(path)
	body := bindRecordsBody(t, string(src))
	if !strings.Contains(body, `gqlsource.RecordValue(row, "owner.name")`) {
		t.Errorf("saved page does not read the joined field through RecordValue:\n%s", body)
	}
}
