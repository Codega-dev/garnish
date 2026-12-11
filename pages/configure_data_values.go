package pages

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/inputs"
)

// valuesKind is where a column's value list comes from, picked by the field's
// kind in the schema. The field decides; the author is never offered a source
// that does nothing.
type valuesKind int

const (
	valuesNone     valuesKind = iota // numbers, dates, anything else: no value list
	valuesEnum                       // a schema enum: the schema's values, locked
	valuesBool                       // a yes/no field: true, false
	valuesText                       // a plain text column: a confirmed snapshot of the data
	valuesRelation                   // a foreign key or relation path: a later stage
)

// valuesCap is the most distinct values a text column's list may hold; the scan
// asks for one more so "more than the cap" is told from "exactly the cap".
const valuesCap = 50

// statusChipCellType is the CellType pick that draws each value as a status chip
// (TreeColumn.ValueStyle Chip). Like Icon it is a wizard choice, never stored.
const statusChipCellType = "Status chip"

// valueStyleChip is the authored ValueStyle word for chip columns.
const valueStyleChip = "Chip"

// valuesSource classifies column col's field: see valuesKind.
func (ct *ConfigureBinding) valuesSource(ds *models.Dataset, col int) valuesKind {
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return valuesNone
	}
	field := ds.Columns[col].Field
	if field == "" || ds.Columns[col].Func != nil || ds.Columns[col].Action != nil {
		return valuesNone
	}
	if _, _, ok := splitRelationPath(field, ct.tableColumns()); ok {
		return valuesRelation
	}
	sc, ok := ct.schemaColumnFor(field)
	if !ok {
		return valuesNone
	}
	switch {
	case sc.Base == "enum":
		return valuesEnum
	case sc.IsFK:
		return valuesRelation
	case sc.Base == "bool":
		return valuesBool
	case sc.Base == "text" && field != "id":
		if _, listed := ds.Op.(gql.ListQuery); listed {
			return valuesText
		}
	}
	return valuesNone
}

// valueLabelFor makes a raw value readable: underscores to spaces, first
// letter upper-case ("in_review" becomes "In review"); a bool reads Yes / No.
func valueLabelFor(v string) string {
	switch v {
	case "true":
		return "Yes"
	case "false":
		return "No"
	}
	v = strings.ReplaceAll(v, "_", " ")
	if v == "" {
		return v
	}
	return strings.ToUpper(v[:1]) + v[1:]
}

// distinctFetcher is the seam the Suggest / Re-scan reads go through: the
// context's own, else the live distinct query against the settings endpoint.
func (ct *ConfigureBinding) distinctFetcher() func(ctx context.Context, table, field string, limit int) ([]string, error) {
	if ct.cx.fetchDistinct != nil {
		return ct.cx.fetchDistinct
	}
	cfg := appsettings.Load()
	endpoint, apiKey := cfg.ServerURL, cfg.DataToken()
	return func(ctx context.Context, table, field string, limit int) ([]string, error) {
		return gqlsource.FetchDistinct(ctx, nil, endpoint, apiKey, table, field, limit)
	}
}

// valuesToday is the confirm date, YYYY-MM-DD, from the context's clock.
func (ct *ConfigureBinding) valuesToday() string {
	now := time.Now
	if ct.cx.now != nil {
		now = ct.cx.now
	}
	return now().Format("2006-01-02")
}

// valuesPanels holds the open popover's values state per wizard. The wizard's
// struct is outside this file's surface, so the state is kept here, and dropped
// when the popover dismisses.
var valuesPanels = map[*ConfigureBinding]*valuesPanel{}

// scanMode says why a distinct fetch runs.
type scanMode int

const (
	scanNone    scanMode = iota
	scanSuggest          // "Suggest from data": results become pending rows
	scanRescan           // "Re-scan": new values become Unmapped rows
	scanOpen             // the silent check when the popover opens
)

type scanResult struct {
	mode scanMode
	vals []string
	err  error
}

// valuesPanel is the Values card's host side for one open popover: it computes
// the read-out and the rows, runs the scans, and writes the list.
//
// **invariant:** pending suggestions live only here; nothing reaches the
// document until Confirm, and opening the popover never writes it.
type valuesPanel struct {
	ct    *ConfigureBinding
	col   int
	form  *cards.ColumnDisplayForm
	kind  valuesKind
	table string // the dataset's query field
	field string // the column's field

	pending    []cards.ColumnValueIcon // suggestions awaiting Confirm
	hasPending bool
	scanRows   int  // how many distinct values the suggestion scan found
	overCap    bool // the scan found more than valuesCap
	scanning   scanMode
	scanErr    string
	checkErr   bool
	scanned    bool                // a scan since open answered
	inData     map[string]struct{} // the values the last scan found
	seen       []string            // scanned values the file lacks
	results    chan scanResult
}

// newValuesPanel builds the panel for column col and kicks the on-open check
// when a text column has a data note.
func (ct *ConfigureBinding) newValuesPanel(col int, form *cards.ColumnDisplayForm) *valuesPanel {
	ds := ct.dataset()
	p := &valuesPanel{ct: ct, col: col, form: form, kind: ct.valuesSource(ds, col)}
	if ds != nil && col >= 0 && col < len(ds.Columns) {
		p.field = ds.Columns[col].Field
		if lq, ok := ds.Op.(gql.ListQuery); ok {
			p.table = lq.QueryField()
		}
	}
	valuesPanels[ct] = p
	return p
}

// pollValues drains a finished scan on the UI thread; pumped by Poll.
func (ct *ConfigureBinding) pollValues() {
	if p := valuesPanels[ct]; p != nil {
		p.poll()
	}
}

// openScan runs the one check a data-noted text column does on open.
func (p *valuesPanel) openScan() {
	if p.kind == valuesText && p.note() != nil && p.note().Source == "data" {
		p.startScan(scanOpen)
	}
}

// note is the column's Values provenance note, or nil.
func (p *valuesPanel) note() *models.ColumnValues {
	if ds := p.ct.dataset(); ds != nil && p.col >= 0 && p.col < len(ds.Columns) {
		return ds.Columns[p.col].Values
	}
	return nil
}

// startScan fetches the column's distinct values in the background; the result
// is delivered through poll.
func (p *valuesPanel) startScan(mode scanMode) {
	fetch := p.ct.distinctFetcher()
	p.scanning = mode
	p.scanErr, p.checkErr = "", false
	ch := make(chan scanResult, 1)
	p.results = ch
	table, field := p.table, p.field
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		vals, err := fetch(ctx, table, field, valuesCap+1)
		ch <- scanResult{mode: mode, vals: vals, err: err}
	}()
	p.refresh()
}

// poll applies a finished scan, if there is one.
func (p *valuesPanel) poll() {
	if p.results == nil {
		return
	}
	select {
	case r := <-p.results:
		p.results = nil
		p.scanning = scanNone
		p.apply(r)
		p.refresh()
	default:
	}
}

// apply folds a scan's answer into the panel's state.
func (p *valuesPanel) apply(r scanResult) {
	if r.err != nil {
		log.Printf("garnish values: distinct %s.%s: %v", p.table, p.field, r.err)
		if r.mode == scanOpen {
			p.checkErr = true
		} else {
			p.scanErr = shortError(r.err)
		}
		return
	}
	var vals []string
	seen := map[string]struct{}{}
	for _, v := range r.vals {
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		vals = append(vals, v)
	}
	switch r.mode {
	case scanSuggest:
		if len(vals) > valuesCap {
			p.overCap, p.hasPending, p.pending = true, true, nil
			return
		}
		p.scanRows = len(vals)
		p.pending = p.suggestionRows(vals)
		p.hasPending = true
	case scanRescan, scanOpen:
		p.scanned, p.inData = true, seen
		p.seen = nil
		have := map[string]bool{}
		for _, e := range p.fileRows() {
			have[e.Value] = true
		}
		for _, v := range vals {
			if !have[v] {
				p.seen = append(p.seen, v)
			}
		}
	}
}

// shortError trims an error to one short line for the read-out.
func shortError(err error) string {
	s := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return s
}

// fileRows is the column's authored list as form entries, in file order.
func (p *valuesPanel) fileRows() []cards.ColumnValueIcon {
	node := p.ct.cx.doc().FindByID(p.ct.nodeID)
	if node == nil {
		return nil
	}
	return valueIconsForForm(colMaps(node), p.col)
}

// schemaValues are the values the schema fixes for an enum or bool column.
func (p *valuesPanel) schemaValues() []string {
	return p.ct.columnIconValues(p.ct.dataset(), p.col)
}

// suggestionRows are the scan's values as pending rows, keeping the style of a
// value the file already lists, then any file entry the scan did not find (a
// list is never shortened by a scan).
func (p *valuesPanel) suggestionRows(vals []string) []cards.ColumnValueIcon {
	file := map[string]cards.ColumnValueIcon{}
	for _, e := range p.fileRows() {
		if _, ok := file[e.Value]; !ok {
			file[e.Value] = e
		}
	}
	var out []cards.ColumnValueIcon
	found := map[string]bool{}
	for _, v := range vals {
		found[v] = true
		if e, ok := file[v]; ok {
			e.From = "suggested"
			out = append(out, e)
			continue
		}
		out = append(out, cards.ColumnValueIcon{Value: v, Label: valueLabelFor(v), From: "suggested"})
	}
	for _, e := range p.fileRows() {
		if !found[e.Value] {
			e.From = "not in data"
			out = append(out, e)
		}
	}
	return out
}

// rows is what the form lists: pending suggestions while there are some,
// else the file's entries marked by where they stand against the source, plus
// the Unmapped rows for values the source has and the file lacks.
func (p *valuesPanel) rows() []cards.ColumnValueIcon {
	if p.hasPending {
		return append([]cards.ColumnValueIcon(nil), p.pending...)
	}
	file := p.fileRows()
	var out []cards.ColumnValueIcon
	switch p.kind {
	case valuesEnum:
		schema := p.schemaValues()
		in := map[string]bool{}
		for _, v := range schema {
			in[v] = true
		}
		have := map[string]bool{}
		for _, e := range file {
			have[e.Value] = true
			if in[e.Value] {
				e.From = "schema"
			} else {
				e.From = "not in schema"
			}
			out = append(out, e)
		}
		for _, v := range schema {
			if !have[v] {
				out = append(out, cards.ColumnValueIcon{Value: v, Unmapped: true, From: "schema, new"})
			}
		}
	case valuesBool:
		for _, e := range file {
			e.From = "schema"
			out = append(out, e)
		}
	case valuesText:
		from := ""
		if n := p.note(); n != nil && n.Source == "data" {
			from = "data"
		}
		for _, e := range file {
			e.From = from
			if p.scanned {
				if _, ok := p.inData[e.Value]; !ok {
					e.From = "not in data"
				}
			}
			out = append(out, e)
		}
		for _, v := range p.seen {
			out = append(out, cards.ColumnValueIcon{Value: v, Unmapped: true, From: "seen in data"})
		}
	default:
		out = file
	}
	return out
}

// known is the list of values the source fixes, in order (enum / bool).
func (p *valuesPanel) known() []string {
	if p.kind == valuesEnum || p.kind == valuesBool {
		return p.schemaValues()
	}
	return nil
}

// relatedTable names a relation column's related table for the read-out.
func (p *valuesPanel) relatedTable() string {
	if fs := p.ct.filterSourceFor(p.field); fs != nil && fs.Table != "" {
		return fs.Table
	}
	if fk, _, ok := splitRelationPath(p.field, p.ct.tableColumns()); ok {
		return fk.FKTable
	}
	if sc, ok := p.ct.schemaColumnFor(p.field); ok {
		return sc.FKTable
	}
	return ""
}

// readout is the "Values from" read-out for the panel's current state.
func (p *valuesPanel) readout() cards.ColumnValuesReadout {
	tf := p.table + "." + p.field
	r := cards.ColumnValuesReadout{Visible: p.kind != valuesNone}
	switch p.kind {
	case valuesEnum:
		r.Line = fmt.Sprintf("Schema enum · %s.%s · %d values · list follows the schema", p.ct.currentTable(), p.field, len(p.schemaValues()))
	case valuesBool:
		r.Line = "Yes / no field · true, false"
	case valuesRelation:
		r.ReadoutOnly = true
		r.Line = fmt.Sprintf("Related table · %s · styling values from the related table is a later stage", p.relatedTable())
	case valuesText:
		p.textReadout(&r, tf)
	}
	if p.checkErr {
		r.Notice = "Couldn't check the data for new values"
	}
	return r
}

// textReadout fills the text column's read-out: its line and its buttons.
func (p *valuesPanel) textReadout(r *cards.ColumnValuesReadout, tf string) {
	switch {
	case p.scanning == scanSuggest || p.scanning == scanRescan:
		r.Line = "Data · Scanning…"
		r.Suggest, r.SuggestDisabled = p.scanning == scanSuggest, true
	case p.hasPending && p.overCap:
		r.Line = fmt.Sprintf("Data · more than %d distinct values: a value list does not suit this column", valuesCap)
		r.Discard = true
	case p.hasPending:
		r.Line = fmt.Sprintf("Data · %d distinct values in %s (up to %d) · nothing is saved until you confirm", p.scanRows, tf, valuesCap)
		r.Confirm, r.ConfirmLabel, r.Discard = true, fmt.Sprintf("Confirm %d values", len(p.pending)), true
	case p.note() != nil && p.note().Source == "data":
		n := p.note()
		r.Line = fmt.Sprintf("Data · confirmed on %s (%d values found)", n.At, n.Rows)
		r.Rescan, r.Removable = true, true
		if p.scanErr != "" {
			r.Notice = "Couldn't read the data: " + p.scanErr
		}
	default:
		r.Line = "Data · not scanned yet"
		r.Suggest = true
		if p.scanErr != "" {
			r.Line = "Couldn't read the data: " + p.scanErr
		}
		r.Removable = len(p.fileRows()) > 0
	}
}

// refresh re-seeds the form's read-out and rows from the panel's state.
func (p *valuesPanel) refresh() {
	if p.form == nil {
		return
	}
	p.form.SetValuesReadout(p.readout()) // first: the rows read it as they stamp
	p.form.SetValueRows(p.known(), p.rows())
	p.form.SetEditor(widgets.ColumnEditorFromProps(mapEntry(colMapsOf(p.ct), p.col)), len(p.fileRows()) > 0)
}

// pickCellType applies the popover's CellType pick and re-seeds the Values
// card and the Editing card from what it wrote.
func (p *valuesPanel) pickCellType(val any) {
	p.ct.setColumnCellType(p.col, val)
	p.refresh()
}

// onChange handles the form's value events; reports whether it consumed one.
func (p *valuesPanel) onChange(ch cards.ColumnDisplayChange) bool {
	switch ch.Field {
	case "ValueIcons":
		list, _ := ch.Value.([]cards.ColumnValueIcon)
		if p.hasPending {
			p.pending = nil
			for _, e := range list {
				if !e.Unmapped {
					p.pending = append(p.pending, e)
				}
			}
			return true
		}
		p.ct.writeValueList(p.col, list, nil, false)
	case "ValuesSuggest":
		p.overCap, p.hasPending, p.pending = false, false, nil
		p.startScan(scanSuggest)
	case "ValuesRescan":
		p.startScan(scanRescan)
	case "ValuesDiscard":
		p.overCap, p.hasPending, p.pending, p.scanErr = false, false, nil, ""
		p.refresh()
	case "ValuesConfirm":
		note := &models.ColumnValues{Source: "data", At: p.ct.valuesToday(), Rows: p.scanRows}
		list := p.pending
		p.hasPending, p.pending, p.overCap = false, nil, false
		p.seen, p.scanned = nil, false
		p.ct.writeValueList(p.col, list, note, true)
		p.refresh()
	case "ValueMap", "ValueAdd":
		v, _ := ch.Value.(string)
		list := p.fileRows()
		list = append(list, cards.ColumnValueIcon{Value: v, Label: valueLabelFor(v)})
		p.seen = removeString(p.seen, v)
		p.ct.writeValueList(p.col, list, nil, false)
		p.refresh()
	case "ValueRemove":
		v, _ := ch.Value.(string)
		var list []cards.ColumnValueIcon
		for _, e := range p.fileRows() {
			if e.Value != v {
				list = append(list, e)
			}
		}
		p.ct.writeValueList(p.col, list, nil, false)
		p.refresh()
	default:
		return false
	}
	return true
}

func removeString(ss []string, v string) []string {
	var out []string
	for _, s := range ss {
		if s != v {
			out = append(out, s)
		}
	}
	return out
}

// writeValueList writes column col's value list onto its authored map — the
// entries, and when setNote the Values provenance note — and, when the column
// has a Choice editor, makes its Options the list's values in order. It is one
// commit, so the whole change is one undo step.
func (ct *ConfigureBinding) writeValueList(col int, list []cards.ColumnValueIcon, note *models.ColumnValues, setNote bool) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	m := mapEntry(maps, col)
	if m == nil {
		return
	}
	entries := valueIconsToMaps(list)
	if len(entries) > 0 {
		m["ValueIcons"] = entries
	} else {
		delete(m, "ValueIcons")
	}
	if setNote {
		if ds := ct.dataset(); ds != nil && col < len(ds.Columns) {
			ds.Columns[col].Values = note
		}
	}
	syncChoiceOptions(m, list)
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	ct.commitDataOnly()
}

// syncChoiceOptions makes a Choice editor's Options the list's values, in
// order; a column with another editor (or none) is left alone.
func syncChoiceOptions(m map[string]interface{}, list []cards.ColumnValueIcon) {
	ed := widgets.ColumnEditorFromProps(m)
	if ed.Kind != inputs.EditChoice {
		return
	}
	ed.Options = nil
	for _, e := range list {
		if !e.Unmapped {
			ed.Options = append(ed.Options, e.Value)
		}
	}
	m["Editor"] = widgets.ColumnEditorProp(ed)
}

// pickValueCellType applies the "Icon" and "Status chip" picks through one
// path: the column keeps the entries already chosen, gains one for every value
// its source fixes (an enum's values in schema order with readable Labels and
// a neutral Tone; yes / no for a bool), keeps a stale entry rather than
// dropping it, and loses CellType and Dropdown (the cells draw from the
// ValueIcons alone). Chip adds ValueStyle Chip; Icon removes it.
func (ct *ConfigureBinding) pickValueCellType(col int, chip bool) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	m := mapEntry(maps, col)
	if m == nil {
		return
	}
	ds := ct.dataset()
	kind := ct.valuesSource(ds, col)
	file := valueIconsForForm(maps, col)
	have := map[string]bool{}
	var list []cards.ColumnValueIcon
	for _, e := range file {
		if !have[e.Value] {
			have[e.Value] = true
			list = append(list, e)
		}
	}
	if kind == valuesEnum || kind == valuesBool {
		list = nil
		byValue := map[string]cards.ColumnValueIcon{}
		for _, e := range file {
			if _, ok := byValue[e.Value]; !ok {
				byValue[e.Value] = e
			}
		}
		known := ct.columnIconValues(ds, col)
		for _, v := range known {
			if e, ok := byValue[v]; ok {
				list = append(list, e)
			} else {
				list = append(list, cards.ColumnValueIcon{Value: v, Label: valueLabelFor(v)})
			}
		}
		for _, e := range file {
			if indexOfValue(known, e.Value) < 0 && !containsEntry(list, e.Value) {
				list = append(list, e)
			}
		}
	}
	if ds != nil && col < len(ds.Columns) {
		ds.Columns[col].Dropdown = ""
		if kind == valuesEnum && ds.Columns[col].Values == nil {
			ds.Columns[col].Values = &models.ColumnValues{Source: "schema"}
		}
	}
	delete(m, "CellType")
	if chip {
		m["ValueStyle"] = valueStyleChip
	} else {
		delete(m, "ValueStyle")
	}
	if entries := valueIconsToMaps(list); len(entries) > 0 {
		m["ValueIcons"] = entries
	} else {
		delete(m, "ValueIcons")
	}
	syncChoiceOptions(m, list)
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	ct.commitDataOnly()
}

func indexOfValue(ss []string, v string) int {
	for i, s := range ss {
		if s == v {
			return i
		}
	}
	return -1
}

func containsEntry(list []cards.ColumnValueIcon, v string) bool {
	for _, e := range list {
		if e.Value == v {
			return true
		}
	}
	return false
}

// clearValueStyle drops the value-list settings other cell types do not use:
// ValueStyle, and the Values provenance note.
func (ct *ConfigureBinding) clearValueStyle(col int) {
	if node := ct.cx.doc().FindByID(ct.nodeID); node != nil {
		if m := mapEntry(colMaps(node), col); m != nil {
			delete(m, "ValueStyle")
		}
	}
	if ds := ct.dataset(); ds != nil && col >= 0 && col < len(ds.Columns) {
		ds.Columns[col].Values = nil
	}
}

// valueStyleFromMap reads column i's authored ValueStyle word.
func valueStyleFromMap(maps []interface{}, i int) inputs.ValueStyle {
	if entryString(maps, i, "ValueStyle") == valueStyleChip {
		return inputs.ValueStyleChip
	}
	return inputs.ValueStyleIcon
}
