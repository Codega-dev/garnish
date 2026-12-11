package gowrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// TestRoundTrip_RecordBinding emits a document carrying a record-scope binding
// (a container bound to one row, keyed by a master Tree's selection, with a
// field label bound to a column), then re-reads it: the record var must survive
// as a package-level declaration, the bindRecords method + call must be
// emitted, and the binding must parse back identically.
func TestRoundTrip_RecordBinding(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets-table"})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefWidget("tickets-table", "selectedRow"),
		Fields: []models.RecordFieldBinding{
			{Target: "title-label", Column: "title", Field: "Text"},
		},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var DetailCardRecord = models.RecordBinding{",
		"func (board *Board) bindRecords() {",
		"board.bindRecords()",
		"gqlsource.NewRecord(gqlsource.RecordConfig{",
		"databinding.BindRecord(databinding.RecordConfig{",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.RecordBindings) != 1 {
		t.Fatalf("expected 1 record binding, got %d", len(parsed.RecordBindings))
	}
	rb := parsed.RecordBindings[0]
	if rb.Target != "detail-card" {
		t.Errorf("Target = %q, want detail-card", rb.Target)
	}
	if rb.QueryField() != "tickets" {
		t.Errorf("QueryField = %q, want tickets", rb.QueryField())
	}
	if rb.Key.Kind != models.RefKindWidget || rb.Key.Source != "tickets-table" || rb.Key.Field != "selectedRow" {
		t.Errorf("Key = %+v, want widget/tickets-table/selectedRow", rb.Key)
	}
	if len(rb.Fields) != 1 || rb.Fields[0].Target != "title-label" || rb.Fields[0].Column != "title" {
		t.Errorf("Fields = %+v, want [{title-label title}]", rb.Fields)
	}
}

// existingPageFile writes a hand-written page file with no data section, the
// state every file is in before it gains its first binding. Saving into it
// exercises the SPLICE path (an existing import block to extend), which is a
// different code path from writing a fresh file — and the one that was missing
// the runtime imports.
func existingPageFile(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "detail.glimmer.go")
	src := `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Detail is the receiver type for this layout.
type Detail struct{ *core.BaseWidget }

func (detail *Detail) Build() {
` + body + `}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A file's FIRST record binding has to bring its own imports. The generated body
// calls appsettings.Load, gqlsource.NewRecord, databinding.BindRecord and
// core.FindByID; a page that had never carried a binding imported none of them,
// so the save produced a file that would not compile — with the error surfacing
// in generated code the user never opened.
func TestSave_FirstRecordBindingAddsTheRuntimeImports(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("t-1"),
		Fields: []models.RecordFieldBinding{{Target: "title-label", Column: "title", Field: "Text"}},
	}}

	reg := catalog.New()
	reg.RegisterRootType("Detail", "", "")
	path := existingPageFile(t, t.TempDir(), "")
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := readFile(t, path)
	for _, want := range []string{
		`"example.com/garnish/app/appsettings"`,
		`"example.com/garnish/app/databinding"`,
		`"example.com/garnish/app/server/gqlsource"`,
		`"github.com/ricochet2200/glimmer/core"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("saved page is missing import %s:\n%s", want, got)
		}
	}
}

// The import scan must not be fooled by a widget id that collides with a
// package name. A field widget called "data" emits `data.SetSource(…)`, where
// `data` is the local variable — adding glimmer's data package on the strength
// of that text breaks the build the other way, with "imported and not used".
func TestSave_WidgetNamedLikeAPackageDoesNotDragInThatImport(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Label", ID: "data"})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("t-1"),
		Fields: []models.RecordFieldBinding{{Target: "data", Column: "data", Field: "Text"}},
	}}

	reg := catalog.New()
	reg.RegisterRootType("Detail", "", "")
	path := existingPageFile(t, t.TempDir(), "")
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := readFile(t, path)
	if strings.Contains(got, `"github.com/ricochet2200/glimmer/data"`) {
		t.Errorf("imported glimmer/data because a widget is named \"data\":\n%s", got)
	}
	if !strings.Contains(got, `databinding.SetWidgetField(data, "Label", "Text", databinding.AsString(gqlsource.RecordValue(row, "data")))`) {
		t.Errorf("expected the field setter on the local variable:\n%s", got)
	}
}

// A scope whose target IS the document root refers to the receiver. Looking it
// up inside itself declared a variable shadowing the receiver, typed against the
// page's own struct — which is what a reusable detail widget (its whole file is
// one record scope) emits every time.
func TestSave_RootScopedBindingUsesTheReceiver(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail",
		Op:     ops.TableQuery{Field: "tickets"},
		Fields: []models.RecordFieldBinding{{Target: "title-label", Column: "title", Field: "Text"}},
	}}

	reg := catalog.New()
	reg.RegisterRootType("Detail", "", "")
	path := existingPageFile(t, t.TempDir(), "")
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := readFile(t, path)
	if strings.Contains(got, `core.FindByID(detail, "detail")`) {
		t.Errorf("root scope looked itself up instead of using the receiver:\n%s", got)
	}
	if !strings.Contains(got, "detail.OnUpdate = detailRec.Poll") {
		t.Errorf("root scope should pump off the receiver:\n%s", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	return string(b)
}

// Saving twice must produce the same file. The generated data section is
// stripped and re-appended on every save, and the strip finds bindData /
// bindRecords by name — but a record-scope setter is named after the scope it
// drives, so it slipped through and a second copy was appended. The file then
// failed to compile with "method already declared", one save after the edit
// that caused it.
func TestSave_RecordSectionIsIdempotentAcrossSaves(t *testing.T) {
	doc := models.New()
	doc.Root.ID = "detail"
	doc.AddChild("detail", models.NodeJSON{Type: "Label", ID: "title-label"})
	doc.AddChild("detail", models.NodeJSON{Type: "Container", ID: "side-card"})
	doc.RecordBindings = []models.RecordBinding{
		{
			Target: "detail",
			Op:     ops.TableQuery{Field: "tickets"},
			Fields: []models.RecordFieldBinding{{Target: "title-label", Column: "title", Field: "Text"}},
		},
		{Target: "side-card", Op: ops.TableQuery{Field: "users"}},
	}

	reg := catalog.New()
	reg.RegisterRootType("Detail", "", "")
	path := existingPageFile(t, t.TempDir(), "")
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	first := readFile(t, path)
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	second := readFile(t, path)

	if first != second {
		t.Errorf("a second save changed the file:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
	for _, method := range []string{
		"func (detail *Detail) SetRecordID(id string) {",
		"func (detail *Detail) SetSideCardRecordID(id string) {",
	} {
		if n := strings.Count(second, method); n != 1 {
			t.Errorf("%s appears %d times, want exactly 1", method, n)
		}
	}
}

// TestBuild_BindsRecordsBeforeData pins the call order in Build's tail. A
// dataset may filter on the row an enclosing record scope is showing
// (models.RefKindRecord), and that operand subscribes through the binding
// AttachRecord installs — so the scope has to exist first. Bound the other way
// round the subscribe finds nothing, takes a no-op handle without complaining,
// and the dependent query silently never reloads when the scope moves.
func TestBuild_BindsRecordsBeforeData(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail", Children: []models.NodeJSON{
		{Type: "Label", ID: "title-field"},
		{Type: "Container", ID: "comments", Children: []models.NodeJSON{
			{Type: "Container", ID: "card", Children: []models.NodeJSON{
				{Type: "Label", ID: "body-label"},
			}},
		}},
	}})
	doc.RecordBindings = []models.RecordBinding{{
		Target: "detail",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{{Target: "title-field", Column: "title", Field: "Text"}},
	}}
	doc.Datasets = []models.Dataset{{
		Name:   "comments",
		Target: "comments",
		Op:     ops.TableQuery{Field: "ticketComments"},
		Filter: map[string]models.Ref{"ticketId": models.RefRecord("detail")},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "body-label", Column: "body", Field: "Text"},
		},
	}}

	raw, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	src := string(raw)
	rec, data := strings.Index(src, "bindRecords()"), strings.Index(src, "bindData()")
	if rec < 0 || data < 0 {
		t.Fatalf("expected both calls in Build:\n%s", src)
	}
	if rec > data {
		t.Errorf("bindData() is called before bindRecords(); a record-scope filter operand would subscribe to a scope that is not attached yet:\n%s", src)
	}
}
