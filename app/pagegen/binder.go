package pagegen

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/omni/gen/parser"
)

// LiveSchema is the applied schema as the server describes it — the truth the
// binder checks the spec against. It is a plain value rather than a client so
// the binder runs the same way against a live omni and against a recorded
// fixture.
//
// The zero LiveSchema means "nothing to check against": the binder then trusts
// the mapping schemagen produced. That is the right behaviour before a schema
// has been applied, and the wrong thing to rely on afterwards, which is why
// binding against a live schema reports drift as gaps.
type LiveSchema struct {
	Tables []LiveTable
}

// LiveTable is one applied table.
type LiveTable struct {
	Name   string
	Fields []LiveField
}

// LiveField is one applied column, named as the DSL spells it (snake_case).
// The GraphQL surface camel-cases these; FieldGQLName does that conversion.
type LiveField struct {
	Name string
	Type string
	// Hidden columns are server-managed and absent from the public API, so a
	// page must never bind one.
	Hidden   bool
	Sortable bool
}

// LiveSchemaFromDSL derives a LiveSchema by parsing DSL text locally. The
// server's /schema/describe is itself a DSL parse with no DB access, so this is
// the same answer without the round trip — useful to bind against a schema that
// has been generated but not yet applied, and to run the whole pipeline
// offline.
func LiveSchemaFromDSL(name, dsl string) (LiveSchema, error) {
	schema, err := parser.Parse(name, []byte(dsl))
	if err != nil {
		return LiveSchema{}, fmt.Errorf("pagegen: describe %s: %w", name, err)
	}
	out := LiveSchema{}
	for _, tableName := range schema.TableNames() {
		t := schema.Tables[tableName]
		lt := LiveTable{Name: t.Name}
		for i := range t.Fields {
			f := t.Fields[i]
			lt.Fields = append(lt.Fields, LiveField{
				Name:     f.Name,
				Type:     f.Type.Base,
				Hidden:   f.Hidden,
				Sortable: f.Sortable,
			})
		}
		out.Tables = append(out.Tables, lt)
	}
	return out, nil
}

func (s LiveSchema) table(name string) (LiveTable, bool) {
	for _, t := range s.Tables {
		if strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return LiveTable{}, false
}

func (t LiveTable) field(dslName string) (LiveField, bool) {
	for _, f := range t.Fields {
		if strings.EqualFold(f.Name, dslName) {
			return f, true
		}
	}
	return LiveField{}, false
}

func (t LiveTable) fieldNames() []string {
	out := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		if f.Hidden {
			continue
		}
		out = append(out, f.Name)
	}
	sort.Strings(out)
	return out
}

// Binder attaches queries to the data blocks a resolved page left unbound.
//
// It needs both halves of layer 2's output: Schema carries the spec→DSL name
// mapping schemagen chose (a spec field "emailAddress" is the column
// "email_address" and the GraphQL field "emailAddress" again), and Live carries
// what the server actually applied. Binding from the mapping alone would
// silently produce queries for columns that do not exist; checking against Live
// turns that into a gap a model rung can answer.
//
// **invariant:** after BindPage returns, every Dataset it appended has a Target
// that names a node in the page's document, and a Columns list index-aligned
// with that node's Props["Columns"].
type Binder struct {
	Schema Schema
	Live   LiveSchema
}

// BindPage attaches a Dataset to every rows block and a RecordBinding to every
// record block it can reach, and reports the rest as gaps. The page's document
// is modified in place; blocks that cannot be bound keep rendering unbound.
func (b Binder) BindPage(page *Page) []Gap {
	if page == nil || page.Document == nil {
		return nil
	}
	var gaps []Gap
	for _, bind := range page.Bindables {
		if bind.Placeholder {
			// A template slot nobody bound. The widget is showing sample rows
			// on purpose, and there is no table to query — reporting every one
			// of its columns as unmatched would bury the one gap that matters,
			// which the expansion already raised.
			continue
		}
		switch bind.Scope {
		case BindRows:
			gaps = append(gaps, b.bindRows(page, bind)...)
		case BindRecord:
			gaps = append(gaps, b.bindRecord(page, bind)...)
		}
	}
	return gaps
}

// boundColumn is one spec field resolved all the way to its GraphQL name.
type boundColumn struct {
	spec     string
	gql      string
	// base is the DSL base type the column carries ("int", "decimal",
	// "text", …); the applied schema wins over the generated mapping when
	// both are present.
	base     string
	sortable bool
}

// numericBase reports whether a DSL base type carries numbers, so a bound
// column gets ValueKind "number" and the table right-aligns it by default.
// The spellings are the DSL's own: "int" and "decimal" (the same strings
// dslBaseToGoType and typeBadge switch on).
func numericBase(base string) bool {
	return base == "int" || base == "decimal"
}

// resolveColumns walks a bindable's fields to GraphQL names, dropping the ones
// the applied schema does not have.
func (b Binder) resolveColumns(bind Bindable, where string) (TableMapping, []boundColumn, []Gap) {
	var gaps []Gap
	tm, ok := b.Schema.Table(bind.Entity)
	if !ok {
		return TableMapping{}, nil, append(gaps, Gap{
			Where: where, Kind: GapUnboundField,
			Context:    fmt.Sprintf("entity %q has no generated table; the widget was left unbound", bind.Entity),
			Candidates: b.tableNames(),
		})
	}
	live, hasLive := b.Live.table(tm.Name)
	if len(b.Live.Tables) > 0 && !hasLive {
		return tm, nil, append(gaps, Gap{
			Where: where, Kind: GapUnboundField,
			Context:    fmt.Sprintf("table %q is not in the applied schema; the widget was left unbound", tm.Name),
			Candidates: b.liveTableNames(),
		})
	}

	var cols []boundColumn
	for _, specField := range bind.Fields {
		cm, ok := tm.Column(specField)
		if !ok {
			gaps = append(gaps, Gap{
				Where: where + "." + specField, Kind: GapUnboundField,
				Context: fmt.Sprintf("%s has no column for spec field %q; the column was dropped", tm.Name, specField),
			})
			continue
		}
		col := boundColumn{spec: specField, gql: FieldGQLName(cm.Name), base: cm.Type}
		if hasLive {
			lf, ok := live.field(cm.Name)
			if !ok {
				gaps = append(gaps, Gap{
					Where: where + "." + specField, Kind: GapUnboundField,
					Context:    fmt.Sprintf("the applied %s has no column %q; the column was dropped", tm.Name, cm.Name),
					Candidates: live.fieldNames(),
				})
				continue
			}
			if lf.Hidden {
				gaps = append(gaps, Gap{
					Where: where + "." + specField, Kind: GapDropped,
					Context: fmt.Sprintf("%s.%s is server-managed and absent from the API; the column was dropped", tm.Name, cm.Name),
				})
				continue
			}
			col.sortable = lf.Sortable
			col.base = lf.Type
		}
		cols = append(cols, col)
	}
	return tm, cols, gaps
}

func (b Binder) bindRows(page *Page, bind Bindable) []Gap {
	where := page.Name + " / " + bind.NodeID
	node := page.Document.FindByID(bind.NodeID)
	if node == nil {
		return []Gap{{Where: where, Kind: GapUnboundField,
			Context: "the bindable's node is no longer in the document"}}
	}
	if bind.Item {
		return b.bindItemRows(page, bind, node)
	}

	tm, cols, gaps := b.resolveColumns(bind, where)
	if len(cols) == 0 {
		// Leave the widget's authored columns alone: an unbound table that
		// still shows its headings reads as "not wired yet" rather than broken.
		return gaps
	}

	// The widget's columns and the dataset's columns are index-aligned by
	// contract, so they are rebuilt together from the columns that survived.
	widgetCols := make([]any, 0, len(cols))
	dsCols := make([]models.ColumnBinding, 0, len(cols))
	for _, c := range cols {
		col := map[string]any{
			"Title":     humanize(c.spec),
			"Resizable": true,
			"Sortable":  true,
		}
		if numericBase(c.base) {
			col["ValueKind"] = "number"
		}
		widgetCols = append(widgetCols, col)
		dsCols = append(dsCols, models.ColumnBinding{Field: c.gql})
	}
	node.Props["Columns"] = widgetCols

	page.Document.Datasets = append(page.Document.Datasets, models.Dataset{
		Name:    datasetName(bind.NodeID),
		Target:  bind.NodeID,
		Op:      ops.TableQuery{Field: QueryFieldName(tm.Name)},
		Columns: dsCols,
	})
	return gaps
}

// bindItemRows wires a container stamped once per row: the node's first
// authored child is the item template, and Fields/FieldTargets (aligned by
// the resolver) become ItemBindings instead of Columns. The widget keeps its
// authored children untouched — unlike a column widget, nothing is rebuilt.
func (b Binder) bindItemRows(page *Page, bind Bindable, node *models.NodeJSON) []Gap {
	where := page.Name + " / " + bind.NodeID
	if node.Type != "Container" {
		return []Gap{{Where: where, Kind: GapUnboundField,
			Context: "per-row stamping needs a container; bind a repeater or a child-accepting widget instead"}}
	}
	if len(node.Children) == 0 {
		return []Gap{{Where: where, Kind: GapUnboundField,
			Context: "the container has no item template child to stamp"}}
	}

	tm, cols, gaps := b.resolveColumns(bind, where)
	if len(cols) == 0 {
		return gaps
	}
	targetByField := map[string]string{}
	for i, f := range bind.Fields {
		if i < len(bind.FieldTargets) {
			targetByField[f] = bind.FieldTargets[i]
		}
	}
	var item []models.RecordFieldBinding
	for _, c := range cols {
		target := targetByField[c.spec]
		if target == "" {
			continue
		}
		item = append(item, models.RecordFieldBinding{Target: target, Column: c.gql})
	}
	if len(item) == 0 {
		return append(gaps, Gap{Where: where, Kind: GapUnboundField,
			Context: "no template widget names a field of " + tm.Name + "; the container was left unbound"})
	}
	page.Document.Datasets = append(page.Document.Datasets, models.Dataset{
		Name:         datasetName(bind.NodeID),
		Target:       bind.NodeID,
		Op:           ops.TableQuery{Field: QueryFieldName(tm.Name)},
		ItemBindings: item,
	})
	return gaps
}

// bindRecord wires a form or detail view as the detail half of a master-detail
// pair: its record is whichever row is selected in a rows widget on the same
// entity. A page with no such widget has no way to say which record it means,
// so the block is left unbound rather than bound to an arbitrary row.
func (b Binder) bindRecord(page *Page, bind Bindable) []Gap {
	where := page.Name + " / " + bind.NodeID
	master, ok := b.masterFor(page, bind)
	if !ok {
		return []Gap{{
			Where: where, Kind: GapUnboundField,
			Context: fmt.Sprintf("a record block needs a row to scope it, and the page has no %s table to select from; the inputs were left unbound", bind.Entity),
		}}
	}

	tm, cols, gaps := b.resolveColumns(bind, where)
	if len(cols) == 0 {
		return gaps
	}
	targetByField := map[string]string{}
	for i, f := range bind.Fields {
		if i < len(bind.FieldTargets) {
			targetByField[f] = bind.FieldTargets[i]
		}
	}

	var fields []models.RecordFieldBinding
	for _, c := range cols {
		target := targetByField[c.spec]
		if target == "" {
			continue
		}
		fields = append(fields, models.RecordFieldBinding{Target: target, Column: c.gql})
	}
	if len(fields) == 0 {
		return gaps
	}
	page.Document.RecordBindings = append(page.Document.RecordBindings, models.RecordBinding{
		Op:     ops.TableQuery{Field: QueryFieldName(tm.Name)},
		Key:    models.RefWidget(master, "selectedRow"),
		Target: bind.NodeID,
		Fields: fields,
	})
	return gaps
}

// masterFor finds the rows widget whose selection scopes a record block.
func (b Binder) masterFor(page *Page, bind Bindable) (string, bool) {
	for _, other := range page.Bindables {
		if other.Scope != BindRows || !strings.EqualFold(other.Entity, bind.Entity) {
			continue
		}
		if page.Document.FindByID(other.NodeID) == nil {
			continue
		}
		return other.NodeID, true
	}
	return "", false
}

func (b Binder) tableNames() []string {
	out := make([]string, 0, len(b.Schema.Tables))
	for _, t := range b.Schema.Tables {
		out = append(out, t.Name)
	}
	sort.Strings(out)
	return out
}

func (b Binder) liveTableNames() []string {
	out := make([]string, 0, len(b.Live.Tables))
	for _, t := range b.Live.Tables {
		out = append(out, t.Name)
	}
	sort.Strings(out)
	return out
}

// QueryFieldName is the root list-query field omni generates for a table: the
// table name with a lower-cased first letter ("Groups" → "groups").
func QueryFieldName(table string) string {
	if table == "" {
		return ""
	}
	if c := table[0]; c >= 'A' && c <= 'Z' {
		return string(c-'A'+'a') + table[1:]
	}
	return table
}

// FieldGQLName is the GraphQL field name omni generates for a DSL column:
// snake_case becomes camelCase ("first_name" → "firstName").
func FieldGQLName(column string) string {
	parts := strings.Split(column, "_")
	if len(parts) == 1 {
		return parts[0]
	}
	out := parts[0]
	for _, p := range parts[1:] {
		if p == "" {
			continue
		}
		out += strings.ToUpper(p[:1]) + p[1:]
	}
	return out
}

// datasetName turns a node id into the identifier gowrite builds the dataset
// variable from: "customers-table" becomes "customersTable", so the emitted var
// reads <Page>CustomersTableDataset.
func datasetName(nodeID string) string {
	words := splitWords(nodeID)
	if len(words) == 0 {
		return "data"
	}
	out := strings.ToLower(words[0])
	for _, w := range words[1:] {
		out += strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
	}
	return out
}
