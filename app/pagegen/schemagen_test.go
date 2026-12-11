package pagegen

import (
	"strings"
	"testing"

	"example.com/omni/gen/ir"
	"example.com/omni/gen/parser"
)

// parseDSL is the gate every schemagen test runs through: the generated text
// has to satisfy omni's own parser, not merely look right. A failure prints the
// DSL so the parser's file:line message points at something readable.
func parseDSL(t *testing.T, s Schema) ir.Schema {
	t.Helper()
	schema, err := parser.Parse("pagegen.dsl", []byte(s.DSL))
	if err != nil {
		t.Fatalf("generated DSL does not parse: %v\n--- DSL ---\n%s", err, s.DSL)
	}
	return schema
}

func TestGenerateSchema_TableRoundTrips(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntityTable,
		Name: "customers",
		Doc:  "People who owe us money.",
		Fields: []FieldSpec{
			{Name: "name", SQLType: "varchar(255)", Doc: "Legal name"},
			{Name: "emailAddress", SQLType: "text", Unique: true},
			{Name: "balance", SQLType: "numeric(12,2)"},
			{Name: "active", SQLType: "boolean", Default: "true"},
			{Name: "signed up at", SQLType: "timestamp with time zone", Nullable: true},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	schema := parseDSL(t, got)

	tbl, ok := schema.Tables["Customers"]
	if !ok {
		t.Fatalf("table Customers missing; got %v", schema.TableNames())
	}
	// No pk was declared, so one must have been invented — the DSL requires
	// exactly one and a spec is not obliged to think about identity.
	pk := tbl.FieldsByName["id"]
	if pk == nil || !pk.PrimaryKey || pk.Type.Base != "uuid" {
		t.Errorf("id column = %+v, want an injected uuid pk", pk)
	}
	if f := tbl.FieldsByName["email_address"]; f == nil || !f.Unique {
		t.Errorf("emailAddress should normalise to a unique email_address column, got %+v", f)
	}
	for name, want := range map[string]string{
		"name":          "text",
		"email_address": "text",
		"balance":       "decimal",
		"active":        "bool",
		"signed_up_at":  "timestamptz",
	} {
		f := tbl.FieldsByName[name]
		if f == nil {
			t.Fatalf("column %q missing; got %v", name, columnNames(tbl))
		}
		if f.Type.Base != want {
			t.Errorf("column %q type = %q, want %q", name, f.Type.Base, want)
		}
	}
	if f := tbl.FieldsByName["signed_up_at"]; f != nil && !f.Nullable {
		t.Error("signed_up_at should be nullable")
	}
	if f := tbl.FieldsByName["name"]; f != nil && f.Description != "Legal name" {
		t.Errorf("name description = %q, want %q", f.Description, "Legal name")
	}
	if f := tbl.FieldsByName["active"]; f != nil && f.Default != "true" {
		t.Errorf("active default = %q, want an unquoted true", f.Default)
	}
	// @timestamps is emitted for plain tables, so the parser expands the audit
	// columns a generated list page will want to sort on.
	if tbl.FieldsByName["created_at"] == nil {
		t.Error("created_at missing — @timestamps was not emitted")
	}

	// The mapping is the binder's only route from a spec spelling to a column.
	tm, ok := got.Table("customers")
	if !ok {
		t.Fatal("Schema.Table(\"customers\") not found")
	}
	col, ok := tm.Column("emailAddress")
	if !ok || col.Name != "email_address" || col.Type != "text" {
		t.Errorf("mapping for emailAddress = %+v, %v", col, ok)
	}
	if _, ok := tm.Column("created_at"); !ok {
		t.Error("mapping should list the @timestamps-expanded columns")
	}
}

func TestGenerateSchema_QuotesTextDefaults(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntityTable,
		Name: "Notes",
		Fields: []FieldSpec{
			{Name: "status", SQLType: "enum(Draft, In Progress, done)", Default: "draft"},
			{Name: "body", SQLType: "text", Default: "''"},
			{Name: "created", SQLType: "timestamptz", Default: "now()"},
			{Name: "rank", SQLType: "int", Default: "0"},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	tbl := parseDSL(t, got).Tables["Notes"]

	status := tbl.FieldsByName["status"]
	if status == nil {
		t.Fatal("status column missing")
	}
	if got, want := strings.Join(status.Type.EnumValues, ","), "draft,in_progress,done"; got != want {
		t.Errorf("enum values = %q, want %q", got, want)
	}
	// A bare word default on a quoted type has to reach Postgres quoted.
	if status.Default != "'draft'" {
		t.Errorf("status default = %q, want 'draft'", status.Default)
	}
	if f := tbl.FieldsByName["created"]; f == nil || f.Default != "now()" {
		t.Errorf("a function default must stay unquoted, got %+v", f)
	}
	if f := tbl.FieldsByName["rank"]; f == nil || f.Default != "0" {
		t.Errorf("a numeric default must stay unquoted, got %+v", f)
	}
}

func TestGenerateSchema_ForeignKeysResolveAndCoerce(t *testing.T) {
	entities := []EntitySpec{
		{Kind: EntityTable, Name: "Customers", Fields: []FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "name", SQLType: "text"},
		}},
		{Kind: EntityTable, Name: "Invoices", Fields: []FieldSpec{
			// Spelt as a bare table name, and typed as text — both are
			// repairable without asking anyone.
			{Name: "customerId", SQLType: "text", Ref: "customers"},
			{Name: "total", SQLType: "money"},
		}},
	}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	schema := parseDSL(t, got)

	fk := schema.Tables["Invoices"].FieldsByName["customer_id"]
	if fk == nil || fk.References == nil {
		t.Fatalf("customer_id foreign key missing: %+v", fk)
	}
	if fk.References.Table != "Customers" || fk.References.Field != "id" {
		t.Errorf("reference = %+v, want Customers.id", fk.References)
	}
	if fk.Type.Base != "uuid" {
		t.Errorf("foreign key type = %q, want it coerced to uuid", fk.Type.Base)
	}
	if !hasGap(gaps, "Invoices.customer_id", GapDropped) {
		t.Errorf("coercing a foreign key's type should be reported; gaps = %v", gaps)
	}
}

func TestGenerateSchema_UnresolvableReferenceIsDroppedNotFatal(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntityTable, Name: "Invoices", Fields: []FieldSpec{
			{Name: "vendor_id", SQLType: "uuid", Ref: "Vendors.id"},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	// The whole point of the ladder: a dangling relation must not cost us the
	// schema, and must be reported precisely enough for a model to fix.
	schema := parseDSL(t, got)
	if f := schema.Tables["Invoices"].FieldsByName["vendor_id"]; f == nil || f.References != nil {
		t.Errorf("vendor_id = %+v, want the column kept and the reference dropped", f)
	}
	if !hasGap(gaps, "Invoices.vendor_id", GapUnresolvedRef) {
		t.Fatalf("want an unresolved-ref gap, got %v", gaps)
	}
}

func TestGenerateSchema_SeriesPinsTimeAnchor(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntitySeries, Name: "Readings", Fields: []FieldSpec{
			{Name: "sensor", SQLType: "text"},
			{Name: "recordedAt", SQLType: "timestamp"},
			{Name: "value", SQLType: "double precision"},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{SeriesRetain: "30d"})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	tbl := parseDSL(t, got).Tables["Readings"]

	if tbl.Series == nil {
		t.Fatal("Readings.Series is nil — the block was not emitted as a series")
	}
	if tbl.Series.TimeAnchor != "recorded_at" {
		t.Errorf("TimeAnchor = %q, want recorded_at", tbl.Series.TimeAnchor)
	}
	// A hypertable's pk must be its time column; nothing else may claim it.
	anchor := tbl.FieldsByName["recorded_at"]
	if anchor == nil || !anchor.PrimaryKey || !anchor.IsTimeAnchor {
		t.Errorf("anchor column = %+v, want pk + time", anchor)
	}
	if tbl.Series.Retain.Shorthand != "30d" {
		t.Errorf("Retain = %+v, want 30d", tbl.Series.Retain)
	}
}

func TestGenerateSchema_SeriesWithoutTimestampGetsAnchor(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntitySeries, Name: "Pings", Fields: []FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "value", SQLType: "decimal"},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	tbl := parseDSL(t, got).Tables["Pings"]

	if tbl.Series == nil || tbl.Series.TimeAnchor != "recorded_at" {
		t.Fatalf("want a synthesized recorded_at anchor, got %+v", tbl.Series)
	}
	if f := tbl.FieldsByName["id"]; f == nil || f.PrimaryKey {
		t.Errorf("id = %+v, want it kept but demoted from pk", f)
	}
	if !hasGap(gaps, "Pings", GapSynthesized) {
		t.Errorf("inventing a time axis must be reported; gaps = %v", gaps)
	}
}

func TestGenerateSchema_FileGetsPlumbingAndStorage(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntityFile, Name: "Attachments", Fields: []FieldSpec{
			{Name: "filename", SQLType: "text"},
			{Name: "mimeType", SQLType: "text"},
		},
	}}

	got, _ := GenerateSchema(entities, SchemaOptions{StorageAdapter: "backblaze"})
	tbl := parseDSL(t, got).Tables["Attachments"]

	if tbl.File == nil {
		t.Fatal("Attachments.File is nil — the block was not emitted as a file")
	}
	if len(tbl.File.Storages) != 1 || tbl.File.Storages[0].Adapter != "backblaze" {
		t.Errorf("storages = %+v, want one backblaze adapter", tbl.File.Storages)
	}
	// The engine addresses the stored object through these three columns by
	// name; the parser rejects a file block missing any of them.
	if f := tbl.FieldsByName["storage_key"]; f == nil || !f.Hidden || f.Type.Base != "text" {
		t.Errorf("storage_key = %+v, want text hidden", f)
	}
	if f := tbl.FieldsByName["confirmed_at"]; f == nil || !f.Nullable {
		t.Errorf("confirmed_at = %+v, want a nullable timestamptz", f)
	}
	if f := tbl.FieldsByName["size_bytes"]; f == nil || f.Type.Base != "int" {
		t.Errorf("size_bytes = %+v, want int", f)
	}
}

func TestGenerateSchema_FileRepairsMistypedPlumbing(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntityFile, Name: "Docs", Fields: []FieldSpec{
			// A spec that guesses at the plumbing gets corrected rather than
			// rejected: these spellings are load-bearing for the engine.
			{Name: "size_bytes", SQLType: "text"},
			{Name: "storage_key", SQLType: "text"},
			{Name: "confirmed_at", SQLType: "timestamptz"},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	tbl := parseDSL(t, got).Tables["Docs"]

	if f := tbl.FieldsByName["size_bytes"]; f == nil || f.Type.Base != "int" {
		t.Errorf("size_bytes = %+v, want it coerced to int", f)
	}
	if f := tbl.FieldsByName["storage_key"]; f == nil || !f.Hidden {
		t.Errorf("storage_key = %+v, want the hidden modifier added", f)
	}
	if f := tbl.FieldsByName["confirmed_at"]; f == nil || !f.Nullable {
		t.Errorf("confirmed_at = %+v, want it made nullable", f)
	}
	if !hasGap(gaps, "Docs.size_bytes", GapDropped) {
		t.Errorf("replacing a declared type must be reported; gaps = %v", gaps)
	}
}

func TestGenerateSchema_TicketSynthesizesAnchor(t *testing.T) {
	entities := []EntitySpec{{
		Kind: EntityTicket, Name: "Bugs", Fields: []FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "title", SQLType: "text"},
			{Name: "severity", SQLType: "enum(low,high)", Default: "low"},
		},
	}}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	schema := parseDSL(t, got)

	if _, ok := schema.Tables[ticketAnchor]; !ok {
		t.Fatalf("a ticket block needs a %s anchor in the same schema; tables = %v", ticketAnchor, schema.TableNames())
	}
	bugs := schema.Tables["Bugs"]
	if bugs.Ticket == nil {
		t.Fatal("Bugs.Ticket is nil — the block was not emitted as a ticket")
	}
	// id comes from the anchor and title already lives on it; a spec that
	// restates them must not produce a duplicate or a shadow.
	if bugs.FieldsByName["title"] != nil {
		t.Error("title shadows the anchor column and should have been dropped")
	}
	id := bugs.FieldsByName["id"]
	if id == nil || id.References == nil || id.References.Table != ticketAnchor {
		t.Errorf("id = %+v, want the parser-injected anchor reference", id)
	}
	if bugs.FieldsByName["severity"] == nil {
		t.Error("severity is a genuine extension column and should survive")
	}
	if !hasGap(gaps, "Bugs.title", GapDropped) || !hasGap(gaps, ticketAnchor, GapSynthesized) {
		t.Errorf("both the shadow drop and the synthesized anchor must be reported; gaps = %v", gaps)
	}

	// The binder addresses a ticket row by an id that never appears in the
	// block text, so the mapping has to carry it.
	tm, _ := got.Table("Bugs")
	if col, ok := tm.Column("id"); !ok || !col.PrimaryKey {
		t.Errorf("mapping for the injected ticket id = %+v, %v", col, ok)
	}
}

func TestGenerateSchema_TicketUsesDeclaredAnchor(t *testing.T) {
	entities := []EntitySpec{
		{Kind: EntityTable, Name: ticketAnchor, Fields: []FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "kind", SQLType: "text"},
			{Name: "title", SQLType: "text"},
		}},
		{Kind: EntityTicket, Name: "Tasks", Fields: []FieldSpec{
			{Name: "estimate", SQLType: "int"},
			// @timestamps on the anchor expands into created_at/updated_at
			// before the parser's shadow check, so this collides too.
			{Name: "created_at", SQLType: "timestamptz"},
		}},
	}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	schema := parseDSL(t, got)

	if hasGap(gaps, ticketAnchor, GapSynthesized) {
		t.Errorf("the spec declared its own anchor; none should have been synthesized: %v", gaps)
	}
	tasks := schema.Tables["Tasks"]
	if tasks.FieldsByName["estimate"] == nil {
		t.Error("estimate should survive")
	}
	if tasks.FieldsByName["created_at"] != nil {
		t.Error("created_at shadows the anchor's @timestamps column and should have been dropped")
	}
}

func TestGenerateSchema_CrossKindReferenceTargetsAnchorID(t *testing.T) {
	entities := []EntitySpec{
		{Kind: EntityTicket, Name: "Requirements", Fields: []FieldSpec{
			{Name: "component", SQLType: "text"},
		}},
		{Kind: EntityTicket, Name: "Bugs", Fields: []FieldSpec{
			// Pointing at a ticket kind's own column is rejected by omni;
			// only the shared anchor id is addressable.
			{Name: "requirement_id", SQLType: "uuid", Nullable: true, Ref: "Requirements.component"},
		}},
	}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	schema := parseDSL(t, got)

	fk := schema.Tables["Bugs"].FieldsByName["requirement_id"]
	if fk == nil || fk.References == nil {
		t.Fatalf("requirement_id = %+v, want a reference", fk)
	}
	if fk.References.Table != "Requirements" || fk.References.Field != "id" {
		t.Errorf("reference = %+v, want Requirements.id", fk.References)
	}
	if !hasGap(gaps, "Bugs.requirement_id", GapDropped) {
		t.Errorf("retargeting the reference must be reported; gaps = %v", gaps)
	}
}

func TestGenerateSchema_RepairsHostileNames(t *testing.T) {
	entities := []EntitySpec{
		{Kind: EntityTable, Name: "Query", Fields: []FieldSpec{
			// `file` opens a block, so a column may not be called that.
			{Name: "file", SQLType: "text"},
			{Name: "2024 total", SQLType: "int"},
			{Name: "!!!", SQLType: "text"},
		}},
		{Kind: "spreadsheet", Name: "Sheets", Fields: []FieldSpec{
			{Name: "label", SQLType: "notatype"},
		}},
	}

	got, gaps := GenerateSchema(entities, SchemaOptions{})
	schema := parseDSL(t, got)

	if _, ok := schema.Tables["QueryTable"]; !ok {
		t.Errorf("a reserved table name must be renamed; tables = %v", schema.TableNames())
	}
	tbl := schema.Tables["QueryTable"]
	if tbl.FieldsByName["file_"] == nil {
		t.Errorf("a keyword column must be renamed; columns = %v", columnNames(tbl))
	}
	if tbl.FieldsByName["f_2024_total"] == nil {
		t.Errorf("a digit-leading column must be renamed; columns = %v", columnNames(tbl))
	}
	if len(tbl.Fields) != 4 { // id + file_ + f_2024_total + the timestamps pair is expanded separately
		t.Logf("columns = %v", columnNames(tbl))
	}
	if f := schema.Tables["Sheets"].FieldsByName["label"]; f == nil || f.Type.Base != "text" {
		t.Errorf("an unknown SQL type must fall back to text, got %+v", f)
	}
	if schema.Tables["Sheets"].Series != nil || schema.Tables["Sheets"].File != nil {
		t.Error("an unknown entity kind must fall back to a plain table")
	}
	for _, want := range []struct {
		where string
		kind  GapKind
	}{
		{"Query", GapDropped},           // reserved name
		{"QueryTable.file", GapDropped}, // keyword column
		{"QueryTable.!!!", GapDropped},  // unusable column name
		{"Sheets", GapUnknownKind},
		{"Sheets.label", GapUnknownType},
	} {
		if !hasGap(gaps, want.where, want.kind) {
			t.Errorf("missing gap %s/%s; gaps = %v", want.where, want.kind, gaps)
		}
	}
}

func TestGenerateSchema_IsDeterministic(t *testing.T) {
	entities := []EntitySpec{
		{Kind: EntityTable, Name: "Customers", Fields: []FieldSpec{{Name: "name", SQLType: "text"}}},
		{Kind: EntityTicket, Name: "Bugs", Fields: []FieldSpec{{Name: "severity", SQLType: "enum(low,high)"}}},
		{Kind: EntitySeries, Name: "Readings", Fields: []FieldSpec{{Name: "at", SQLType: "timestamptz"}, {Name: "v", SQLType: "decimal"}}},
		{Kind: EntityFile, Name: "Docs", Fields: []FieldSpec{{Name: "filename", SQLType: "text"}}},
	}
	first, firstGaps := GenerateSchema(entities, SchemaOptions{})
	for i := 0; i < 5; i++ {
		got, gaps := GenerateSchema(entities, SchemaOptions{})
		if got.DSL != first.DSL {
			t.Fatalf("run %d produced different DSL:\n--- first ---\n%s\n--- again ---\n%s", i, first.DSL, got.DSL)
		}
		if len(gaps) != len(firstGaps) {
			t.Fatalf("run %d produced %d gaps, first produced %d", i, len(gaps), len(firstGaps))
		}
	}
}

func TestGenerateSchema_EmptySpecParses(t *testing.T) {
	got, gaps := GenerateSchema(nil, SchemaOptions{})
	if len(gaps) != 0 {
		t.Errorf("unexpected gaps: %v", gaps)
	}
	if s := parseDSL(t, got); len(s.Tables) != 0 {
		t.Errorf("empty spec produced %d tables", len(s.Tables))
	}
}

// TestTicketAnchorMatchesIR pins pagegen's restated anchor-table name to
// omni's, so a rename over there fails here rather than at apply time.
func TestTicketAnchorMatchesIR(t *testing.T) {
	if ticketAnchor != ir.TicketAnchorTable {
		t.Fatalf("ticketAnchor = %q, but ir.TicketAnchorTable = %q", ticketAnchor, ir.TicketAnchorTable)
	}
}

func hasGap(gaps []Gap, where string, kind GapKind) bool {
	for _, g := range gaps {
		if g.Where == where && g.Kind == kind {
			return true
		}
	}
	return false
}

func columnNames(t ir.TableDef) []string {
	names := make([]string, 0, len(t.Fields))
	for i := range t.Fields {
		names = append(names, t.Fields[i].Name)
	}
	return names
}
