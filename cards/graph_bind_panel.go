package cards

import (
	"fmt"
	"sort"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TemplatePicker is the host's "which widget shows each row?" picker: the
// designer's compat-filtered row-widget combo, attached to a panel's authored
// combo and help line, which stamps the target's item template when picked.
// It lives with the designer (it reads the project's widget registry), so a
// panel embeds it rather than owning it.
//
// **invariant:** Rebuild only mirrors — a programmatic refill never reads as
// a person picking a widget.
type TemplatePicker interface {
	Rebuild(ds *models.Dataset)
}

// GraphBindPanel is a Graph's Bind step ("Nodes · Pins · Edges") in the
// binding dialog: which project widget stamps each node (the host's template
// picker), which omni columns node positions persist in, and which rows
// connect which nodes — the edges table, its from/to/label fields, and
// constant clauses scoping the edge rows. Carved out of the graph wizard's
// Bind step; the edge clauses, hand-built there, are designed here.
//
// **invariant:** the dataset always carries an edge struct once seeded
// (possibly empty, for nodes-only) — nil reads as unconfigured and is dropped
// by validity, so a Graph target can never fall through to the rows flow.
// **invariant:** the Pins section shows only for an omni-table origin;
// function and standalone sources have nothing to persist positions to, so
// it is absent rather than disabled.
type GraphBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	widgetCombo *inputs.ComboBox
	widgetOpts  *data.Strings
	widgetHelp  *inputs.Label
	template    TemplatePicker

	pinXSlot SlotPicker
	pinYSlot SlotPicker
	pinsNote *inputs.Label

	edgeTable   *inputs.ComboBox
	edgeTables  *data.Strings
	edgeFrom    SlotPicker
	edgeTo      SlotPicker
	edgeLabel   SlotPicker
	edgesHint   *inputs.Label
	clausesHost *inputs.Container

	// clauseSrc is the edge-clauses host's source: one row per authored
	// clause field, in sorted order. Every SetDataset reseeds it wholesale;
	// value edits write through without reseeding, so the editor keeps focus.
	clauseSrc *edgeClauseRows

	// seeding suppresses the edges-table combo's change events while
	// SetDataset mirrors the dataset onto it.
	seeding bool

	changed core.Publisher[BindChange]
}

// edgeClauseRow is one authored edge clause: the field it constrains, the
// value it pins and the fields the picker offers.
type edgeClauseRow struct {
	field, value string
	fields       []string
}

// edgeClauseRows is the synchronous in-memory source behind the stamped
// edge-clauses host. Rows are keyed by the clause field.
type edgeClauseRows struct {
	items   []edgeClauseRow
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *edgeClauseRows) Changes() *core.Publisher[data.Change[data.Row]] { return &s.changes }

// Page windows the clause list and calls done synchronously.
func (s *edgeClauseRows) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: data.Key(it.field), Label: it.field, Record: map[string]any{
			"field": it.field, "value": it.value, "fields": it.fields,
		}})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the clauses and publishes a Reload, so the host re-stamps.
func (s *edgeClauseRows) Reseed(items []edgeClauseRow) {
	s.items = append(s.items[:0], items...)
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// NewGraphBindPanel builds the panel over env. Not nullary: a panel needs the
// host's services, so it is mounted by the binding dialog rather than dropped
// from the palette.
func NewGraphBindPanel(env BindEnv) *GraphBindPanel {
	p := &GraphBindPanel{BaseWidget: core.NewBaseWidget("graph-bind-panel"), env: env}
	p.Build()
	p.widgetCombo, _ = core.FindByID(p, "GraphWidgetCombo").(*inputs.ComboBox)
	p.widgetOpts = data.NewStrings()
	if p.widgetCombo != nil {
		p.widgetCombo.SetSource(p.widgetOpts)
	}
	p.widgetHelp, _ = core.FindByID(p, "GraphWidgetHelp").(*inputs.Label)
	p.pinXSlot = env.slotFor(p, "PinX", "Pin X", false)
	p.pinYSlot = env.slotFor(p, "PinY", "Pin Y", false)
	p.pinsNote, _ = core.FindByID(p, "PinsNote").(*inputs.Label)
	p.edgeTable, _ = core.FindByID(p, "EdgesTable").(*inputs.ComboBox)
	p.edgeTables = data.NewStrings()
	if p.edgeTable != nil {
		p.edgeTable.SetSource(p.edgeTables)
	}
	p.edgeFrom = env.slotFor(p, "EdgeFrom", "From field", true)
	p.edgeTo = env.slotFor(p, "EdgeTo", "To field", true)
	p.edgeLabel = env.slotFor(p, "EdgeLabel", "Edge label", false)
	p.edgesHint, _ = core.FindByID(p, "EdgesHint").(*inputs.Label)
	p.clausesHost, _ = core.FindByID(p, "EdgeClausesHost").(*inputs.Container)

	onSlotPick(p.edgeFrom, func(v string) { p.applyEdgeField("from", v) })
	onSlotPick(p.edgeTo, func(v string) { p.applyEdgeField("to", v) })
	onSlotPick(p.edgeLabel, func(v string) { p.applyEdgeField("label", v) })
	onSlotPick(p.pinXSlot, func(v string) { p.applyPinField("x", v) })
	onSlotPick(p.pinYSlot, func(v string) { p.applyPinField("y", v) })
	if p.edgeTable != nil {
		p.edgeTable.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if !p.seeding {
				p.applyEdgeTable(ev.Index)
			}
		})
	}
	if clear, ok := core.FindByID(p, "PinsClear").(*inputs.Button); ok {
		clear.SubscribeClicked(p.clearLayout)
	}
	if add, ok := core.FindByID(p, "EdgeAddCond").(*inputs.Button); ok {
		add.SubscribeClicked(p.addEdgeClause)
	}
	p.rebuildEdgeClauses(nil)
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *GraphBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

// WidgetCombo and WidgetHelp are the node-widget picker's authored controls,
// for the host's TemplatePicker to attach to.
func (p *GraphBindPanel) WidgetCombo() *inputs.ComboBox { return p.widgetCombo }

// WidgetOptions is the node-widget combo's option list; a host fills it,
// never the combo.
func (p *GraphBindPanel) WidgetOptions() *data.Strings { return p.widgetOpts }

// WidgetHelp is the caption under the node-widget picker.
func (p *GraphBindPanel) WidgetHelp() *inputs.Label { return p.widgetHelp }

// AttachTemplate embeds the host's template picker; SetDataset rebuilds it
// with the rest of the panel.
func (p *GraphBindPanel) AttachTemplate(t TemplatePicker) { p.template = t }

// EdgeClausesHost holds one row per authored edge clause.
func (p *GraphBindPanel) EdgeClausesHost() *inputs.Container { return p.clausesHost }

// EdgeClausesSource serves the edge-clauses host's rows. Build (and so
// bindData) runs before the rest of the constructor, so it creates the
// source on first use.
func (p *GraphBindPanel) EdgeClausesSource() data.PagedSource[data.Row] {
	if p.clauseSrc == nil {
		p.clauseSrc = &edgeClauseRows{}
	}
	return p.clauseSrc
}

func (p *GraphBindPanel) dataset() *models.Dataset { return p.env.dataset(p.ds) }

func (p *GraphBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// Seed authors the edge struct the graph flow requires (possibly empty, for
// nodes-only) over a bound source.
func (p *GraphBindPanel) Seed(ds *models.Dataset) {
	if ds != nil && ds.Edge == nil {
		ds.Edge = &models.EdgeSource{}
	}
}

// Snap records the pre-seed slot values so the slot rows can tell an authored
// pick from a fresh seed.
func (p *GraphBindPanel) Snap(ds *models.Dataset) {
	edge := graphEdge(ds)
	snapSlot(p.edgeFrom, edgeField(edge, "from"))
	snapSlot(p.edgeTo, edgeField(edge, "to"))
	snapSlot(p.edgeLabel, edgeField(edge, "label"))
	snapSlot(p.pinXSlot, pinField(graphPins(ds), "x"))
	snapSlot(p.pinYSlot, pinField(graphPins(ds), "y"))
}

// SetDataset rebuilds the template picker, the pins, the edges, and the edge
// clauses from ds.
func (p *GraphBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	if p.template != nil {
		p.template.Rebuild(ds)
	}
	p.rebuildEdges(ds)
	p.rebuildEdgeClauses(ds)
	p.rebuildPins(ds)
}

func graphEdge(ds *models.Dataset) *models.EdgeSource {
	if ds == nil {
		return nil
	}
	return ds.Edge
}

func graphPins(ds *models.Dataset) *models.GraphPinFields {
	if ds == nil {
		return nil
	}
	return ds.GraphPins
}

// pinField reads one pin field from the spec.
func pinField(pins *models.GraphPinFields, which string) string {
	if pins == nil {
		return ""
	}
	if which == "y" {
		return pins.YField
	}
	return pins.XField
}

// edgeField reads one edge field from the spec.
func edgeField(edge *models.EdgeSource, which string) string {
	if edge == nil {
		return ""
	}
	switch which {
	case "from":
		return edge.FromField
	case "to":
		return edge.ToField
	case "label":
		return edge.LabelField
	}
	return ""
}

// ---- Pins -------------------------------------------------------------------

// rebuildPins refills the Pins section from the node table's fields. Positions
// read from the rows on every refresh, winning over the designer-captured
// layout per node.
func (p *GraphBindPanel) rebuildPins(ds *models.Dataset) {
	table := ds != nil && ds.SourceFunc == nil
	for _, id := range []string{"PinsPrompt", "PinsNote", "PinsClear"} {
		if w, ok := core.FindByID(p, id).(interface{ SetVisible(bool) }); ok {
			w.SetVisible(table)
		}
	}
	showSlot(p.pinXSlot, table)
	showSlot(p.pinYSlot, table)
	if !table {
		return
	}
	name := p.env.table()
	fields := p.env.columns(name)
	chips := p.env.chips(name)
	rebuildSlot(p.pinXSlot, pinField(ds.GraphPins, "x"), fields, chips)
	rebuildSlot(p.pinYSlot, pinField(ds.GraphPins, "y"), fields, chips)
	x, y := pinField(ds.GraphPins, "x"), pinField(ds.GraphPins, "y")
	switch {
	case x != "" && y != "":
		setLabel(p.pinsNote, fmt.Sprintf("Positions persist in %s (%s, %s) and restore over every refresh.", name, x, y))
	case len(ds.GraphLayout) > 0:
		setLabel(p.pinsNote, fmt.Sprintf("Map Pin X and Pin Y to persist positions in %s; %d designer-captured positions apply meanwhile.", name, len(ds.GraphLayout)))
	default:
		setLabel(p.pinsNote, fmt.Sprintf("Map Pin X and Pin Y to persist positions in %s — every refresh arranges from scratch meanwhile.", name))
	}
}

// applyPinField stores a pin-column pick, creating the spec on first use and
// dropping it when both slots clear.
func (p *GraphBindPanel) applyPinField(which, field string) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.GraphPins == nil {
		ds.GraphPins = &models.GraphPinFields{}
	}
	if which == "y" {
		ds.GraphPins.YField = field
	} else {
		ds.GraphPins.XField = field
	}
	if ds.GraphPins.XField == "" && ds.GraphPins.YField == "" {
		ds.GraphPins = nil
	}
	p.structural()
}

// clearLayout drops the designer-captured positions — the next refresh
// arranges everything from scratch again (unless omni-mapped pins restore
// over it).
func (p *GraphBindPanel) clearLayout() {
	ds := p.dataset()
	if ds == nil || len(ds.GraphLayout) == 0 {
		return
	}
	ds.GraphLayout = nil
	p.structural()
}

// ---- Edges ------------------------------------------------------------------

// edgeTableName returns the edges table, or "" for self-edges off the node
// rows.
func (p *GraphBindPanel) edgeTableName() string {
	if edge := graphEdge(p.dataset()); edge != nil {
		return edge.Table
	}
	return ""
}

// edgeFields returns the fields the from/to/label pickers offer: the edges
// table's columns, or the node source's fields for self-edges.
func (p *GraphBindPanel) edgeFields() []string {
	if t := p.edgeTableName(); t != "" {
		return p.env.tableFields(t)
	}
	return p.env.sourceFields()
}

// rebuildEdges refills the Edges section: the edges-table combo (a leading
// "Same table" entry reads edges off the node rows) and the from/to/label
// pickers.
func (p *GraphBindPanel) rebuildEdges(ds *models.Dataset) {
	edge := graphEdge(ds)
	if p.edgeTable != nil {
		p.seeding = true
		// The current edges table stays selectable even when the schema scan
		// missed it — otherwise the combo sits unselected over a live binding.
		opts := append([]string{"Same table"}, inclusive(p.env.tables(), p.edgeTableName())...)
		sel := 0
		if edge != nil && edge.Table != "" {
			sel = indexOf(opts, edge.Table)
		}
		p.edgeTables.SetAll(opts)
		p.edgeTable.Selected = sel
		p.seeding = false
	}
	fields := p.edgeFields()
	chips := p.env.chips(p.env.table(), p.edgeTableName())
	rebuildSlot(p.edgeFrom, edgeField(edge, "from"), fields, chips)
	rebuildSlot(p.edgeTo, edgeField(edge, "to"), fields, chips)
	rebuildSlot(p.edgeLabel, edgeField(edge, "label"), fields, chips)
	switch {
	case ds == nil:
		setLabel(p.edgesHint, "Pick a data source first — edges connect its nodes.")
	case edge == nil:
		setLabel(p.edgesHint, "Edges connect the stamped nodes.")
	case edge.FromField == "" || edge.ToField == "":
		setLabel(p.edgesHint, "Name the fields carrying each edge's endpoints — or leave all three blank for nodes without edges.")
	case edge.Table == "":
		setLabel(p.edgesHint, "Edges read off the node rows: each row's from field names its parent.")
	default:
		setLabel(p.edgesHint, "Each edge row connects two stamped nodes; unknown endpoints are skipped.")
	}
}

// applyEdgeTable stores the edges-table pick. Switching tables clears fields
// that named the old table's columns — they would resolve to nothing.
func (p *GraphBindPanel) applyEdgeTable(idx int) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.Edge == nil {
		ds.Edge = &models.EdgeSource{}
	}
	table := ""
	if idx > 0 && p.edgeTable != nil {
		if opts := p.edgeTable.Options(); idx < len(opts) {
			table = opts[idx]
		}
	}
	if table == "Same table" {
		table = ""
	}
	if table != ds.Edge.Table {
		ds.Edge.Table = table
		ds.Edge.FromField, ds.Edge.ToField, ds.Edge.LabelField = "", "", ""
	}
	p.structural()
}

// applyEdgeField stores one edge-field pick.
func (p *GraphBindPanel) applyEdgeField(which, field string) {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.Edge == nil {
		ds.Edge = &models.EdgeSource{}
	}
	switch which {
	case "from":
		ds.Edge.FromField = field
	case "to":
		ds.Edge.ToField = field
	case "label":
		ds.Edge.LabelField = field
	}
	p.structural()
}

// ---- Edge clauses -----------------------------------------------------------

// sortedClauseFields returns the authored edge-clause fields in order.
func sortedClauseFields(filter map[string]models.Ref) []string {
	out := make([]string, 0, len(filter))
	for k := range filter {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// rebuildEdgeClauses reseeds the edge-clauses host with one row per authored
// edge clause: the field it constrains, the value it pins, and a remove
// button. The host stamps the row template declared in Build, so this owns
// no composition.
func (p *GraphBindPanel) rebuildEdgeClauses(ds *models.Dataset) {
	if p.clausesHost == nil {
		return
	}
	p.EdgeClausesSource()
	var rows []edgeClauseRow
	if edge := graphEdge(ds); edge != nil {
		opts := p.edgeFields()
		for _, f := range sortedClauseFields(edge.Filter) {
			rows = append(rows, edgeClauseRow{field: f, value: edge.Filter[f].Source, fields: opts})
		}
	}
	p.clauseSrc.Reseed(rows)
}

// addEdgeClause seeds one constant clause on the first edge field. The value
// starts blank — a blank clause constrains nothing — so adding is always safe
// and typing fills it in.
func (p *GraphBindPanel) addEdgeClause() {
	ds := p.dataset()
	if ds == nil {
		return
	}
	if ds.Edge == nil {
		ds.Edge = &models.EdgeSource{}
	}
	if ds.Edge.Filter == nil {
		ds.Edge.Filter = map[string]models.Ref{}
	}
	field := ""
	if fields := p.edgeFields(); len(fields) > 0 {
		field = fields[0]
	}
	if _, exists := ds.Edge.Filter[field]; !exists {
		ds.Edge.Filter[field] = models.Ref{Kind: models.RefKindConstant}
	}
	p.structural()
}

// moveEdgeClause re-keys a clause onto a new field, keeping its value.
func (p *GraphBindPanel) moveEdgeClause(from, to string) {
	ds := p.dataset()
	if ds == nil || ds.Edge == nil || to == "" {
		return
	}
	ref, ok := ds.Edge.Filter[from]
	if !ok {
		return
	}
	delete(ds.Edge.Filter, from)
	ds.Edge.Filter[to] = ref
	p.structural()
}

// pickEdgeClauseField is the field picker's wire: it re-keys the clause
// the row stands for onto the picked field.
func (p *GraphBindPanel) pickEdgeClauseField(field string, ev inputs.ComboChangeEvent) {
	p.moveEdgeClause(field, ev.Value)
}

// setEdgeClauseValue writes a clause's pinned value through as a data-only
// change — a per-keystroke rebuild would steal focus after one character.
// A stamped row echoes its own value once when it is built; an unchanged
// value is not a change.
func (p *GraphBindPanel) setEdgeClauseValue(field, value string) {
	ds := p.dataset()
	if ds == nil || ds.Edge == nil {
		return
	}
	if ref, ok := ds.Edge.Filter[field]; ok {
		if ref.Source == value {
			return
		}
		ref.Source = value
		ds.Edge.Filter[field] = ref
		p.changed.Publish(BindChange{})
	}
}

// removeEdgeClause drops one clause by field.
func (p *GraphBindPanel) removeEdgeClause(field string) {
	ds := p.dataset()
	if ds == nil || ds.Edge == nil {
		return
	}
	delete(ds.Edge.Filter, field)
	p.structural()
}
