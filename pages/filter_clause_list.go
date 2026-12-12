package pages

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// filter_clause_list is the shared Filter-step controller: every binding
// wizard that filters an omni query (rows today, containers next, boards and
// graphs through constant-only variants) syncs the same clause rows over the
// same dataset Filter. The row editor itself (filterClauseRow — field,
// comparison, value source) is the reused filter code; this file owns the
// list around it: syncing rows from ds.Filter, collecting edits back,
// appending the next clause, and warming Constant-operand value pickers.
//
// Hosts differ only in where the rows live and what happens after an edit:
// ConfigureData persists data-only (no rebuild, so keystrokes keep focus)
// plus a live match count; the container wizard persists through its own
// commit. Uneditable entries (derived, record-scope) pass
// through untouched in both.

// filterFieldMeta classifies a filter field and resolves its Constant value
// set — the pair a clause editor needs to offer the same operators and the
// same values a bound table's own column funnel offers over that column.
type filterFieldMeta func(field string) (inputs.FilterKind, []inputs.ComboOption)

// syncFilterClauseRows rebuilds the editable clause rows from ds.Filter's
// editable entries, stashing the rest into pass for the caller to merge back
// on persist. Row edits call onChange (persist data-only); the row's remove
// affordance calls onRemove. Rows are prefixed for stable test IDs. A
// trailing kinds argument restricts the offered value sources (nil = all).
func syncFilterClauseRows(ds *models.Dataset, fields []string, refable []refableWidget, meta filterFieldMeta, onChange func(), onRemove func(*filterClauseRow), prefix string, kinds ...models.RefKind) (rows []*filterClauseRow, pass map[string]models.Ref) {
	refable = append([]refableWidget(nil), refable...)
	var filter map[string]models.Ref
	if ds != nil {
		filter = ds.Filter
	}
	for i, key := range sortedFilterKeys(filter) {
		ref := filter[key]
		if !isEditableFilterRef(ref) || !kindOffered(ref.Kind, kinds) {
			// Uneditable here means authored elsewhere (derived,
			// record-scope) — or naming a value source this host doesn't
			// offer (a dynamic clause on a constants-only step). Either way
			// it passes through untouched, never re-rendered, never dropped.
			if pass == nil {
				pass = map[string]models.Ref{}
			}
			pass[key] = ref
			continue
		}
		rows = append(rows, newFilterClauseRow(fmt.Sprintf("%s-c%d", prefix, i), key, ref, fields, refable, meta, onChange, onRemove, kinds...))
	}
	return rows, pass
}

// kindOffered reports whether kind is among the offered value sources (empty
// = all offered).
func kindOffered(kind models.RefKind, kinds []models.RefKind) bool {
	if len(kinds) == 0 {
		return true
	}
	for _, k := range kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// collectFilterClauses merges live rows with pass-through entries into the
// filter map to store — nil when nothing is authored, so an emptied step
// clears ds.Filter instead of leaving an empty map behind.
func collectFilterClauses(rows []*filterClauseRow, pass map[string]models.Ref) map[string]models.Ref {
	filter := map[string]models.Ref{}
	for k, r := range pass {
		filter[k] = r
	}
	for _, c := range rows {
		if key, ref, ok := c.toRef(); ok {
			filter[key] = ref
		}
	}
	if len(filter) == 0 {
		return nil
	}
	return filter
}

// classifyFilterField decides a field's clause kind and Constant value set:
// a field with a known value set (schema enum, foreign-key relation) is
// Enum; a numeric DSL base is Number (typed operand); everything else is
// Text. opts carries the cached value set (nil = free text); the caller
// warms the cache through filterValueCache.
func classifyFilterField(col schemaColumn, related []schemaColumn, opts []inputs.ComboOption, ok bool) (inputs.FilterKind, []inputs.ComboOption) {
	if columnFilterSource(col, related) != nil {
		if ok {
			return inputs.FilterKindEnum, opts
		}
		return inputs.FilterKindEnum, nil
	}
	if dslBaseIsNumeric(col.Base) {
		return inputs.FilterKindNumber, nil
	}
	if ok {
		return inputs.FilterKindText, opts
	}
	return inputs.FilterKindText, nil
}

// filterValueCache warms Constant-operand value pickers: a schema enum's
// values resolve synchronously; a foreign-key relation's rows fetch once in
// the background (nil until they land, then the host rebuilds the affected
// pickers through drain). One cache per Filter step, reset on table switch
// so a shared field name can't reuse the wrong table's values.
type filterValueCache struct {
	opts    map[string][]inputs.ComboOption
	warming map[string]bool
	table   string
	ready   chan valueOptResult
}

// reset drops the cache when the bound table changes.
func (c *filterValueCache) reset(table string) {
	if table == c.table {
		return
	}
	c.table = table
	c.opts = map[string][]inputs.ComboOption{}
	c.warming = map[string]bool{}
}

// lookup returns the cached value set for a valued field (schema enum or
// foreign-key relation), warming it on first miss: enums synchronously,
// relations in the background (nil until drain delivers). valued reports
// whether the field has a known value set at all — free-text and
// schema-unknown fields return (nil, false). Nil opts with valued=true means
// "still warming".
func (c *filterValueCache) lookup(field string, col schemaColumn, colOK bool, related []schemaColumn) (opts []inputs.ComboOption, valued bool) {
	if field == "" || !colOK {
		return nil, false
	}
	if columnFilterSource(col, related) == nil {
		return nil, false
	}
	if c.opts == nil {
		c.opts = map[string][]inputs.ComboOption{}
	}
	if c.warming == nil {
		c.warming = map[string]bool{}
	}
	if opts, ok := c.opts[field]; ok {
		return opts, true
	}
	fs := columnFilterSource(col, related)
	switch fs.Kind {
	case "enum":
		opts := comboOptionsFromValues(fs.EnumValues)
		c.opts[field] = opts
		return opts, true
	case "relation":
		if !c.warming[field] {
			c.warming[field] = true
			c.warmRelation(field, fs)
		}
		return nil, true // delivered via drain
	}
	c.opts[field] = nil
	return nil, true
}

// warmRelation fetches a foreign-key relation's rows (value = id, label =
// the related row's display field) in the background, capped, posting to
// ready for the host's Poll. An error posts failed=true (retryable); an
// overflow posts empty opts (free text).
func (c *filterValueCache) warmRelation(field string, fs *models.ColumnFilterSource) {
	if c.ready == nil {
		c.ready = make(chan valueOptResult, 8)
	}
	cfg := appsettings.Load()
	endpoint, apiKey := cfg.ServerURL, cfg.DataToken()
	const cap = 200
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		vals, err := gqlsource.FetchValues(ctx, nil, endpoint, apiKey, gqlsource.ValueQuery{
			Table:       fs.Table,
			LabelField:  fs.LabelField,
			Fallback:    fs.LabelFallback,
			FilterField: fs.OptionFilterField,
			FilterValue: fs.OptionFilterValue,
			Limit:       cap + 1,
		})
		if err != nil {
			// Surfaced so a blank value picker is diagnosable — the fetch is
			// the step that fails silently (a @scoped target, a missing label field).
			log.Printf("garnish filter clauses: relation values for filter field %q (%s.%s): %v",
				field, fs.Table, fs.LabelField, err)
			c.ready <- valueOptResult{field: field, failed: true}
			return
		}
		var opts []inputs.ComboOption
		if len(vals) <= cap {
			opts = comboOptionsFromOptions(vals)
		}
		c.ready <- valueOptResult{field: field, opts: opts}
	}()
}

// drain applies completed relation-value fetches: it caches the options and
// rebuilds the value picker of every Constant clause bound to that field, so
// a foreign-key field swaps its blank text box for the related-rows dropdown
// once the rows arrive. Pumped by the host's Poll.
func (c *filterValueCache) drain(rows []*filterClauseRow) {
	if c.ready == nil {
		return
	}
	for {
		select {
		case res := <-c.ready:
			if res.failed {
				// A failed fetch must not pin the field to free text forever:
				// forget it so a later rebuild retries rather than caching nil.
				delete(c.opts, res.field)
				c.warming[res.field] = false
				continue
			}
			if c.opts == nil {
				c.opts = map[string][]inputs.ComboOption{}
			}
			c.opts[res.field] = res.opts // empty (overflow / no rows) caches as free text
			for _, r := range rows {
				if r.fieldName == res.field && r.isConstantKind() {
					r.rebuildOperand(r.constRef())
				}
			}
		default:
			return
		}
	}
}

// rebuildFilterClauseHost refreshes the step chrome around synced rows: the
// host's children stamp through one SetSource over the built widgets in
// order — the clause rows, then the editable Derived-category rows, then the
// read-only labels (derived, record-scope entries). A caption declared
// beside the host stands in when there is nothing to filter: the source's
// noneCap, or the emptyCap of a source with no filterable fields. The Add
// button toggles with the same rule, and the match count refreshes.
func rebuildFilterClauseHost(host *inputs.Container, caption *inputs.Label, addBtn *inputs.Button, rows []*filterClauseRow, derived []core.Widget, dsNil, noFields bool, setCount func(int), noneCap, emptyCap string, trailing ...*inputs.Label) {
	if host == nil {
		return
	}
	if addBtn != nil {
		addBtn.SetVisible(!dsNil && !noFields)
	}
	if caption != nil {
		switch {
		case dsNil:
			caption.SetText(noneCap)
			caption.SetVisible(true)
		case noFields:
			caption.SetText(emptyCap)
			caption.SetVisible(true)
		default:
			caption.SetVisible(false)
		}
	}
	if dsNil {
		setCount(-1)
		host.SetSource(nil, nil)
		return
	}
	if noFields {
		setCount(-1)
	}
	widgets := make([]core.Widget, 0, len(rows)+len(derived)+len(trailing))
	if !noFields {
		for _, row := range rows {
			widgets = append(widgets, row)
		}
	}
	widgets = append(widgets, derived...)
	for _, l := range trailing {
		widgets = append(widgets, l)
	}
	keys := make([]string, 0, len(widgets))
	for i := range widgets {
		keys = append(keys, strconv.Itoa(i))
	}
	idx := 0
	host.SetSource(data.NewStringsRows(data.NewStrings(keys...)), func() (core.Widget, func(data.Row)) {
		if idx >= len(widgets) {
			return nil, nil
		}
		w := widgets[idx]
		idx++
		return w, nil
	})
}
