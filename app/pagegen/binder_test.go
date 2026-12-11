package pagegen

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// boundPage runs the data half and the layout half together, the way Generate
// does, and returns the page with its bindings attached.
func boundPage(t *testing.T, spec PageSpec, live LiveSchema) (*Page, Schema, []Gap) {
	t.Helper()
	schema, gaps := GenerateSchema(spec.Entities, SchemaOptions{})
	if err := schema.Validate(); err != nil {
		t.Fatalf("generated schema is invalid: %v\n%s", err, schema.DSL)
	}
	if len(live.Tables) == 0 {
		var err error
		if live, err = LiveSchemaFromDSL("pagegen.dsl", schema.DSL); err != nil {
			t.Fatalf("LiveSchemaFromDSL: %v", err)
		}
	}
	reg := catalog.New()
	page, pageGaps := NewResolver(reg, spec.Entities).ResolvePage(spec.Pages[0])
	gaps = append(gaps, pageGaps...)
	gaps = append(gaps, Binder{Schema: schema, Live: live}.BindPage(page)...)
	if _, _, err := EmitPage(reg, page, "pages"); err != nil {
		t.Fatalf("EmitPage after binding: %v", err)
	}
	return page, schema, gaps
}

func invoiceSpec() PageSpec {
	return PageSpec{
		Entities: []EntitySpec{{
			Kind: EntityTable, Name: "Invoices", Fields: []FieldSpec{
				{Name: "invoiceNumber", SQLType: "text"},
				{Name: "issuedOn", SQLType: "date"},
				{Name: "total", SQLType: "numeric(12,2)"},
			},
		}},
		Pages: []PageLayout{{
			Name: "Invoices",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Table", Entity: "Invoices"},
			}},
		}},
	}
}

func TestBindPage_RowsDatasetMatchesColumns(t *testing.T) {
	page, _, gaps := boundPage(t, invoiceSpec(), LiveSchema{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if len(page.Document.Datasets) != 1 {
		t.Fatalf("datasets = %d, want 1", len(page.Document.Datasets))
	}
	ds := page.Document.Datasets[0]

	// The query field is the table name with a lower-cased first letter, and
	// the columns are camelCase — both are omni's naming, not ours to choose.
	q, ok := ds.Op.(ops.TableQuery)
	if !ok || q.Field != "invoices" {
		t.Errorf("Op = %#v, want a TableQuery on invoices", ds.Op)
	}
	var fields []string
	for _, c := range ds.Columns {
		fields = append(fields, c.Field)
	}
	if got := strings.Join(fields, ","); got != "invoiceNumber,issuedOn,total" {
		t.Errorf("dataset columns = %q", got)
	}

	// Index alignment between the widget's columns and the dataset's is the
	// contract the whole binding runtime reads by position.
	node := page.Document.FindByID(ds.Target)
	if node == nil {
		t.Fatalf("dataset target %q is not in the document", ds.Target)
	}
	widgetCols, _ := node.Props["Columns"].([]any)
	if len(widgetCols) != len(ds.Columns) {
		t.Fatalf("widget has %d columns, dataset has %d", len(widgetCols), len(ds.Columns))
	}
	first, _ := widgetCols[0].(map[string]any)
	if first["Title"] != "Invoice number" {
		t.Errorf("first column title = %v, want a humanised field name", first["Title"])
	}
}

func TestBindPage_DropsColumnsTheAppliedSchemaLacks(t *testing.T) {
	// The applied schema is a table that never got the total column — exactly
	// the drift that makes binding from the spec alone unsafe.
	live := LiveSchema{Tables: []LiveTable{{
		Name: "Invoices",
		Fields: []LiveField{
			{Name: "id", Type: "uuid"},
			{Name: "invoice_number", Type: "text", Sortable: true},
			{Name: "issued_on", Type: "date", Sortable: true},
			{Name: "storage_key", Type: "text", Hidden: true},
		},
	}}}

	page, _, gaps := boundPage(t, invoiceSpec(), live)
	ds := page.Document.Datasets[0]
	var fields []string
	for _, c := range ds.Columns {
		fields = append(fields, c.Field)
	}
	if got := strings.Join(fields, ","); got != "invoiceNumber,issuedOn" {
		t.Errorf("dataset columns = %q, want the missing column dropped", got)
	}
	node := page.Document.FindByID(ds.Target)
	if cols, _ := node.Props["Columns"].([]any); len(cols) != len(ds.Columns) {
		t.Errorf("widget columns (%d) drifted from dataset columns (%d)", len(cols), len(ds.Columns))
	}
	if !hasGapWhere(gaps, "total", GapUnboundField) {
		t.Errorf("a column the server does not have must be reported; gaps = %v", gaps)
	}
}

func TestBindPage_MasterDetailRecordBinding(t *testing.T) {
	spec := invoiceSpec()
	spec.Pages[0].Root.Children = append(spec.Pages[0].Root.Children,
		Block{Primitive: "Detail", Entity: "Invoices"})

	page, _, gaps := boundPage(t, spec, LiveSchema{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if len(page.Document.RecordBindings) != 1 {
		t.Fatalf("record bindings = %d, want 1", len(page.Document.RecordBindings))
	}
	rb := page.Document.RecordBindings[0]
	// The detail view follows the table's selection — that is the only record
	// the page can unambiguously mean.
	if rb.Key.Kind != models.RefKindWidget || rb.Key.Field != "selectedRow" {
		t.Errorf("record key = %+v, want the table's selected row", rb.Key)
	}
	if page.Document.FindByID(rb.Key.Source) == nil {
		t.Errorf("record key names %q, which is not in the document", rb.Key.Source)
	}
	if len(rb.Fields) != 3 {
		t.Errorf("record fields = %+v, want one per column", rb.Fields)
	}
	for _, f := range rb.Fields {
		if page.Document.FindByID(f.Target) == nil {
			t.Errorf("record field targets %q, which is not in the document", f.Target)
		}
	}
}

func TestBindPage_RecordWithoutMasterIsReported(t *testing.T) {
	spec := invoiceSpec()
	// A detail view with no table to select from: the page cannot say which
	// record it means, so the block must be reported rather than bound to
	// whatever row happens to come back first.
	spec.Pages[0].Root.Children = []Block{{Primitive: "Detail", Entity: "Invoices"}}

	page, _, gaps := boundPage(t, spec, LiveSchema{})
	if len(page.Document.RecordBindings) != 0 {
		t.Errorf("record bindings = %+v, want none", page.Document.RecordBindings)
	}
	if !hasGapKind(gaps, GapUnboundField) {
		t.Errorf("an unscopable record block must be reported; gaps = %v", gaps)
	}
}

func TestBindPage_UnknownEntityLeavesWidgetIntact(t *testing.T) {
	spec := invoiceSpec()
	page, schema, _ := boundPage(t, spec, LiveSchema{Tables: []LiveTable{{Name: "Something", Fields: []LiveField{{Name: "id"}}}}})
	if len(page.Document.Datasets) != 0 {
		t.Errorf("datasets = %+v, want none against a schema without the table", page.Document.Datasets)
	}
	// The widget keeps the columns the resolver gave it, so the page still
	// reads as a table of invoices even though nothing is wired.
	node := page.Document.FindByID(page.Bindables[0].NodeID)
	if cols, _ := node.Props["Columns"].([]any); len(cols) != 3 {
		t.Errorf("widget columns = %v, want the authored three", node.Props["Columns"])
	}
	if _, ok := schema.Table("Invoices"); !ok {
		t.Error("the generated schema should still describe Invoices")
	}
}

func TestFieldGQLNameAndQueryFieldName(t *testing.T) {
	for in, want := range map[string]string{
		"first_name": "firstName",
		"id":         "id",
		"created_at": "createdAt",
		"a_b_c":      "aBC",
	} {
		if got := FieldGQLName(in); got != want {
			t.Errorf("FieldGQLName(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"Groups":       "groups",
		"InvoiceItems": "invoiceItems",
		"tickets":      "tickets",
	} {
		if got := QueryFieldName(in); got != want {
			t.Errorf("QueryFieldName(%q) = %q, want %q", in, got, want)
		}
	}
}

// A repeater with no authored template gets a default card of per-field
// labels and binds every displayable field with no gaps.
func TestBindPage_RepeaterDefaultTemplateBindsAllFields(t *testing.T) {
	spec := invoiceSpec()
	spec.Pages[0].Root.Children = []Block{{Primitive: "Repeater", Entity: "Invoices"}}

	page, _, gaps := boundPage(t, spec, LiveSchema{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if len(page.Document.Datasets) != 1 {
		t.Fatalf("datasets = %d, want 1", len(page.Document.Datasets))
	}
	ds := page.Document.Datasets[0]
	q, ok := ds.Op.(ops.TableQuery)
	if !ok || q.Field != "invoices" {
		t.Errorf("Op = %#v, want a TableQuery on invoices", ds.Op)
	}
	if len(ds.Columns) != 0 {
		t.Errorf("item dataset carries Columns = %v, want none (ItemBindings instead)", ds.Columns)
	}
	var fields []string
	for _, b := range ds.ItemBindings {
		fields = append(fields, b.Column)
	}
	if got := strings.Join(fields, ","); got != "invoiceNumber,issuedOn,total" {
		t.Errorf("item bindings = %q", got)
	}
	// Every binding target must be a widget the page actually contains.
	node := page.Document.FindByID(ds.Target)
	if node == nil || node.Type != "Container" {
		t.Fatalf("repeater target is not a container: %+v", node)
	}
	if len(node.Children) == 0 {
		t.Fatal("repeater has no item template child to stamp")
	}
	for _, b := range ds.ItemBindings {
		if page.Document.FindByID(b.Target) == nil {
			t.Errorf("item binding targets %q, which is not in the document", b.Target)
		}
	}
}

// An authored template binds by id: descendants whose ids name fields get
// them, and a field nothing names is reported rather than guessed.
func TestBindPage_RepeaterAuthoredTemplateMatchesByID(t *testing.T) {
	spec := invoiceSpec()
	spec.Pages[0].Root.Children = []Block{{
		Primitive: "Repeater", Entity: "Invoices",
		Fields: []string{"invoiceNumber", "total", "issuedOn"},
		Children: []Block{
			{Primitive: "Label", Props: map[string]any{"id": "invoice-number-value"}},
			{Primitive: "Label", Props: map[string]any{"id": "total-value"}},
		},
	}}

	page, _, gaps := boundPage(t, spec, LiveSchema{})
	ds := page.Document.Datasets[0]
	if len(ds.ItemBindings) != 2 {
		t.Fatalf("item bindings = %+v, want the two named fields", ds.ItemBindings)
	}
	for _, b := range ds.ItemBindings {
		if page.Document.FindByID(b.Target) == nil {
			t.Errorf("item binding targets %q, which is not in the document", b.Target)
		}
	}
	if !hasGapWhere(gaps, "issuedOn", GapUnboundField) {
		t.Errorf("the unnamed field must be reported; gaps = %v", gaps)
	}
}

// A title belongs beside the repeater, never inside the stamped template.
func TestBindPage_RepeaterTitleIsNotTheTemplate(t *testing.T) {
	spec := invoiceSpec()
	spec.Pages[0].Root.Children = []Block{{
		Primitive: "Repeater", Entity: "Invoices",
		Props: map[string]any{"title": "Invoices"},
	}}

	page, _, gaps := boundPage(t, spec, LiveSchema{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	ds := page.Document.Datasets[0]
	host := page.Document.FindByID(ds.Target)
	if host == nil {
		t.Fatal("repeater target missing")
	}
	for _, kid := range host.Children {
		if lbl, ok := kid.Props["Text"]; ok && lbl == "Invoices" {
			t.Errorf("heading %q sits inside the stamped template and would clone per row", kid.ID)
		}
	}
}

// A child-accepting widget over an entity stamps one per row, so a card-like
// widget over Objectives is one card per objective rather than one record.
// (Accordion stands in for Card here: "card" is a composite keyword, so it
// never reaches the widget rung.)
func TestBindPage_EntityBoundCardStampsRows(t *testing.T) {
	spec := invoiceSpec()
	spec.Pages[0].Root.Children = []Block{{
		Primitive: "Accordion", Entity: "Invoices",
		Fields: []string{"invoiceNumber", "total"},
		Children: []Block{
			{Primitive: "Label", Props: map[string]any{"id": "invoice-number-value"}},
			{Primitive: "Label", Props: map[string]any{"id": "total-value"}},
		},
	}}

	page, _, gaps := boundPage(t, spec, LiveSchema{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	var item *models.Dataset
	for i := range page.Document.Datasets {
		if len(page.Document.Datasets[i].ItemBindings) > 0 {
			item = &page.Document.Datasets[i]
		}
	}
	if item == nil {
		t.Fatal("no item-bindings dataset for the entity-bound card")
	}
	if len(item.ItemBindings) != 2 {
		t.Errorf("item bindings = %+v, want both named fields", item.ItemBindings)
	}
}
