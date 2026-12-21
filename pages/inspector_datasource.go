package pages

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// dataReadyNodeType reports whether a node type binds to a rows query — the
// Tree-family widgets whose inspector shows the Data source picker. Scalar
// value sinks (Label/Badge aggregates) are authored in the Configure-data
// wizard (right-click → "Configure data…").
func dataReadyNodeType(t string) bool {
	switch t {
	case "Tree", "Table", "List":
		return true
	}
	return false
}

// datasetForTarget returns a pointer to the doc's dataset whose Target is id,
// or nil. The pointer is into doc.Datasets so the caller mutates it in place.
func datasetForTarget(doc *models.Document, id string) *models.Dataset {
	if doc == nil {
		return nil
	}
	for i := range doc.Datasets {
		if doc.Datasets[i].Target == id {
			return &doc.Datasets[i]
		}
	}
	return nil
}

// dataSourceField returns the query field (DSL table) bound to node id, or ""
// when the node has no dataset / no Op.
func dataSourceField(doc *models.Document, id string) string {
	ds := datasetForTarget(doc, id)
	if ds == nil || ds.Op == nil {
		return ""
	}
	if lq, ok := ds.Op.(interface{ QueryField() string }); ok {
		return lq.QueryField()
	}
	return ""
}

// setDataSource binds node id to the DSL query table, creating the dataset
// (keyed by Target) when none exists and preserving any existing Columns /
// Filter. An empty table removes the dataset — a dataset with no query can't
// bind. Returns true when something changed.
func setDataSource(doc *models.Document, id, table string) bool {
	if doc == nil {
		return false
	}
	if table == "" {
		for i := range doc.Datasets {
			if doc.Datasets[i].Target == id {
				doc.Datasets = append(doc.Datasets[:i], doc.Datasets[i+1:]...)
				return true
			}
		}
		return false
	}
	if ds := datasetForTarget(doc, id); ds != nil {
		if ds.SourceFunc == nil && dataSourceField(doc, id) == table {
			return false
		}
		ds.Op = ops.TableQuery{Field: table}
		ds.SourceFunc = nil // switching to a query clears any function source
		return true
	}
	doc.Datasets = append(doc.Datasets, models.Dataset{
		Name:   datasetName(id),
		Target: id,
		Op:     ops.TableQuery{Field: table},
	})
	return true
}

// setDataSourceFunc binds node id to a function-backed source (a Go function
// returning data.PagedSource[data.Row]), creating the dataset when none exists
// and clearing any query Op/Columns. A nil/empty fs removes the dataset — a
// function source with no function can't bind. Returns true when something
// changed.
func setDataSourceFunc(doc *models.Document, id string, fs *models.FuncSource) bool {
	if doc == nil {
		return false
	}
	if fs == nil || fs.Name == "" {
		for i := range doc.Datasets {
			if doc.Datasets[i].Target == id {
				doc.Datasets = append(doc.Datasets[:i], doc.Datasets[i+1:]...)
				return true
			}
		}
		return false
	}
	if ds := datasetForTarget(doc, id); ds != nil {
		if ds.SourceFunc != nil && *ds.SourceFunc == *fs {
			return false
		}
		ds.SourceFunc = fs
		ds.Op = nil
		ds.Columns = nil
		return true
	}
	doc.Datasets = append(doc.Datasets, models.Dataset{
		Name:       datasetName(id),
		Target:     id,
		SourceFunc: fs,
	})
	return true
}

// buildDataSourceSection renders the inspector's "Data" section for a data-ready
// widget: a combo binding the widget to one DSL query table. tables is the
// project's queryable table names; it may be empty (schema unavailable), in
// which case only the current binding + "(none)" are offered. The current
// binding is always present in the options even when absent from tables, so a
// stale/unreachable schema never silently drops it. Returns nil for a
// non-data-ready widget.
func buildDataSourceSection(doc *models.Document, node *models.NodeJSON, tables []string, onChange func()) core.Widget {
	if node == nil || !dataReadyNodeType(node.Type) {
		return nil
	}
	current := dataSourceField(doc, node.ID)
	options := append([]string{noneOption}, tables...)
	if current != "" && indexOfString(options, current) < 0 {
		options = append(options, current)
	}

	// "Data" rides in the combo's own border as a floating label — no separate
	// off-theme Primary-tone section header above it.
	cmb := labelledComboBox("ed_dataSource", options, "Data")
	selectOption(cmb, options, current)
	cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		table := ev.Value
		if table == noneOption {
			table = ""
		}
		if setDataSource(doc, node.ID, table) && onChange != nil {
			onChange()
		}
	})
	return cmb
}

// schemaDir is the key the table and field caches are held under: the active
// canvas's directory, or "." with no saved canvas.
func (d *Designer) schemaDir() string {
	if d.canvas != nil && d.canvas.Path != "" {
		return filepath.Dir(d.canvas.Path)
	}
	return "."
}

// queryTableNames returns the project's queryable DSL table names for the Data
// source picker, lazily loading them via /schema/describe and caching per
// project directory; a directory change (a canvas in another project) reloads.
// Best-effort — an unreachable schema yields an empty list. Called only for
// data-ready selections so non-data widgets never trigger the round-trip.
func (d *Designer) queryTableNames() []string {
	startDir := d.schemaDir()
	if d.schemaTablesDone && d.schemaTablesDir == startDir {
		return d.schemaTablesCache
	}
	fields := projectSchemaColumns(startDir)
	names := make([]string, 0, len(fields))
	for t := range fields {
		names = append(names, t)
	}
	sort.Strings(names)
	d.schemaTablesCache = names
	d.schemaTablesDir = startDir
	d.schemaTablesDone = true
	return names
}

// InvalidateSchemaCache drops the cached /schema/describe results so the next
// picker build refetches. Called when the server schema changed under us — a
// UML Apply — since the caches key on the project directory, which doesn't move.
func (d *Designer) InvalidateSchemaCache() {
	d.schemaTablesCache, d.schemaTablesDir, d.schemaTablesDone = nil, "", false
	d.schemaFieldsCache, d.schemaFieldsDir, d.schemaFieldsDone = nil, "", false
}

// schemaColumnsFor returns the bindable columns of one DSL table (name + base
// type) for the record field-bind picker. Lazily loads and caches the full
// per-table field map per project directory, like queryTableNames. Nil when the
// schema is unavailable or the table has no columns.
func (d *Designer) schemaColumnsFor(table string) []schemaColumn {
	if table == "" {
		return nil
	}
	startDir := d.schemaDir()
	if !d.schemaFieldsDone || d.schemaFieldsDir != startDir {
		d.schemaFieldsCache = projectSchemaFields(startDir)
		d.schemaFieldsDir = startDir
		d.schemaFieldsDone = true
	}
	return d.schemaFieldsCache[table]
}

// designerQuery builds the workflow fetch used by the stepper seeding
// providers: the app-settings client with one retry. The dev server drops
// connections on restart and answers cold starts slower than any single
// timeout survives — without the retry, a restart mid-session silently hides
// the stepper warning rows until the next inspector rebuild that happens to
// land on a warm server. Each attempt gets its own budget, but a cancelled
// caller still aborts the whole thing.
func designerQuery(ctx context.Context) workflowgraph.QueryFunc {
	client := gql.ClientFromAppSettings()
	return func(qctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return queryWithRetry(qctx, func(attemptCtx context.Context) (json.RawMessage, error) {
			return client.Execute(attemptCtx, doc, vars)
		})
	}
}

// queryWithRetry runs do up to twice: the first failure (refused connection,
// cold timeout) retries once on a fresh budget. ctx cancellation aborts
// between attempts — a closed designer never waits out a dead server twice.
func queryWithRetry(ctx context.Context, do func(context.Context) (json.RawMessage, error)) (json.RawMessage, error) {
	var out json.RawMessage
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		attemptCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		out, err = do(attemptCtx)
		cancel()
		if err == nil {
			return out, nil
		}
	}
	return out, err
}

// stepperWorkflowStates returns table's workflow states in stepper rail order
// for the Record section's step-seeding warning. Resolution runs kind first,
// then a unique template-name match (matchTemplateTable), so a template table
// like sftTrainings seeds from SFT Training with no picking. Uncached by
// design: binding a stepper is a rare inspector selection (not a
// per-keystroke path), workflows are edited in-session on the Workflow page,
// and a cache would seed steps for renamed or deleted states. A fetch failure
// yields nil — the warning hides, exactly like a table whose columns can't be
// read hides its seed row.
func (d *Designer) stepperWorkflowStates(table string) []WorkflowState {
	if table == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	query := designerQuery(ctx)
	g, err := workflowgraph.FetchGraph(ctx, query, table, "")
	if err != nil {
		log.Printf("garnish: stepper workflow lookup for table %q failed: %v", table, err)
		return nil
	}
	if len(g.States) > 0 {
		return orderedRailStates(g)
	}
	// No typed workflow: a template table names its template in table case
	// ("sftTrainings" seeds from "SFT Training"). Exactly one match wins —
	// anything else stays a manual pick.
	ids, err := workflowgraph.FetchWorkflows(ctx, query)
	if err != nil {
		return nil
	}
	var names map[string]string
	if len(ids) > 0 {
		names, _ = workflowgraph.FetchWorkflowNames(ctx, query)
	}
	if id, ok := matchTemplateTable(table, ids, names); ok {
		tg, err := workflowgraph.FetchGraph(ctx, query, id.Kind, id.TemplateID)
		if err != nil {
			log.Printf("garnish: stepper workflow lookup for table %q template %q failed: %v", table, id.DisplayName(names), err)
			return nil
		}
		return orderedRailStates(tg)
	}
	return nil
}

// matchTemplateTable maps a table with no typed workflow to the template
// whose name it carries: the table name is the template name in table case,
// modulo a plural ("sftTrainings" seeds from "SFT Training"). Comparison runs
// on bindNameKey folds with one trailing "s" stemmed. Exactly one match wins;
// zero or several fall through to the explicit picker. The seeding warning
// still names every state before anything is added, so a wrong guess meets
// human review instead of silently seeding.
func matchTemplateTable(table string, ids []workflowgraph.WorkflowID, names map[string]string) (workflowgraph.WorkflowID, bool) {
	want := stemTableName(table)
	if want == "" {
		return workflowgraph.WorkflowID{}, false
	}
	var hit workflowgraph.WorkflowID
	n := 0
	for _, id := range ids {
		if id.TemplateID == "" {
			continue
		}
		if bindNameKey(id.DisplayName(names)) == want {
			hit, n = id, n+1
		}
	}
	return hit, n == 1
}

// stemTableName folds a table name for template matching: the bindNameKey
// fold (case and separators) plus one trailing plural "s", so "sftTrainings"
// meets template name "SFT Training".
func stemTableName(table string) string {
	k := bindNameKey(table)
	return strings.TrimSuffix(k, "s")
}

// listStepperWorkflows lists every drawable workflow plus template display
// names for the stepper fallback picker. Best-effort: a fetch failure yields
// nothing and the picker hides (no dead control).
func listStepperWorkflows() ([]workflowgraph.WorkflowID, map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	query := designerQuery(ctx)
	ids, err := workflowgraph.FetchWorkflows(ctx, query)
	if err != nil {
		log.Printf("garnish: stepper workflow list failed to load: %v", err)
		return nil, nil
	}
	if len(ids) == 0 {
		return nil, nil
	}
	names, _ := workflowgraph.FetchWorkflowNames(ctx, query)
	return ids, names
}

// stepperWorkflowStatesForID lists one picked workflow's states in rail order.
// A fetch failure yields the error alongside no states — the section shows it
// with a retry instead of silently returning to the picker.
func stepperWorkflowStatesForID(id workflowgraph.WorkflowID) ([]WorkflowState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	g, err := workflowgraph.FetchGraph(ctx, designerQuery(ctx), id.Kind, id.TemplateID)
	if err != nil {
		return nil, err
	}
	if len(g.States) == 0 {
		return nil, nil
	}
	return orderedRailStates(g), nil
}
