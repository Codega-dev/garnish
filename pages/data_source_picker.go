package pages

import (
	"example.com/garnish/app/models"
	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// DataSourceKind selects which origin feeds a dataset — the picker's radio
// order in data_source_picker.glimmer.go. The numeric values match the old
// srcKindTable/srcKindStandalone/srcKindFunction constants the configure-data
// wizard switched on, so hosts can compare without translating. Ticket
// workflow is appended, never inserted, so those three never shift.
type DataSourceKind int

const (
	// DataSourceTable binds a server-table query (a DSL table picker).
	DataSourceTable DataSourceKind = iota
	// DataSourceStandalone binds nothing — manual authored rows, no dataset.
	DataSourceStandalone
	// DataSourceFunction binds a func() data.PagedSource[data.Row].
	DataSourceFunction
	// DataSourceWorkflow syncs a stepper's steps to a ticket type's workflow
	// states; the stepper scope itself binds the ticket record. The option is
	// declared in Build like the stock three; hosts that do not offer it
	// remove it with RemoveKind(DataSourceWorkflow), and steppers seed the
	// card through AddWorkflowOption.
	DataSourceWorkflow
)

// DataSourceChoice is one source pick the picker emits. Kind selects the
// origin; Table carries the table combo's committed value (may be "" when
// nothing is picked); Func carries the picked function (nil when the combo
// has no valid pick); Workflow carries the ticket table for a workflow sync
// (may be "" when nothing is picked). The host maps the choice onto its
// dataset — or, for the workflow kind, onto its record scope plus steps.
type DataSourceChoice struct {
	Kind     DataSourceKind
	Table    string
	Func     *models.FuncSource
	Workflow string
}

// DataSourcePicker is the shared "where should the data come from?" step,
// extracted from the configure-data wizard so the container wizard opens on
// the same question. Its layout lives in the hand-editable glimmer file
// data_source_picker.glimmer.go; this sibling resolves the controls by their
// authored IDs and turns each edit into a DataSourceChoice the host applies.
// It knows nothing about datasets — the host owns persistence — so both
// wizards stay in sync by construction.
//
// **invariant:** every published DataSourceChoice reflects the picker's visible
// controls at publish time (a combo pick flips the kind radio to its card
// first), so the host never applies a table pick to a Standalone kind.
// **invariant:** the seed setters (SetTables/SetFuncSources/SetKind/SetHint)
// never publish — the loading guard suppresses the controls' change events —
// so configuring the picker can't be mistaken for a user edit.
type DataSourcePicker struct {
	*core.BaseWidget

	kind  *inputs.RadioButton
	table *inputs.ComboBox
	fn    *inputs.ComboBox
	hint  *inputs.Label

	// workflow is the Ticket-workflow card's table combo, declared in Build
	// like the stock three cards; hosts that do not offer the kind remove the
	// card with RemoveKind(DataSourceWorkflow).
	workflow *inputs.ComboBox

	// standaloneHost is the Standalone card's content container (Container3 in
	// data_source_picker.glimmer.go); standaloneForm is the manual-options
	// editor declared there too (options-form) and rebound per collection by
	// SetStandaloneCollection. An unbound form shows no rows — rows targets
	// keep the card, since Standalone for them is just "unbind".
	standaloneHost  *inputs.Container
	standaloneForm  *garnishcards.OptionsForm
	standaloneBound bool // standaloneForm currently hosts a collection

	// tableOpts, fnOpts and wfOpts own the table, function and ticket-table
	// combos' option lists as data sources, bound in wire so the live pages
	// sweep sees each combo bound from construction; the setters replace the
	// lists, the combos follow.
	tableOpts *data.Strings
	fnOpts    *data.Strings
	wfOpts    *data.Strings

	// tables is the table combo's current option list; funcs is the Function
	// Call combo's, so a kind switch resolves the same pick the combos show.
	tables []string
	funcs  []models.FuncSource
	// wftables is the Ticket-workflow card's table list (AddWorkflowOption).
	wftables []string
	// onWorkflowPick reports the ticket-table combo's picks; seeded by
	// AddWorkflowOption, nil while no host has asked for them.
	onWorkflowPick func(string)

	// kinds maps the kind radio's option index to its DataSourceKind. It
	// starts as the four options declared in Build, in that order, and
	// shrinks only through RemoveKind — never by raw slice assignment — so
	// the radio and the mapping can't drift apart the way the old
	// index-cast coupling did.
	kinds []DataSourceKind

	loading bool
	changed core.Publisher[DataSourceChoice]
}

// newEmptyOptionsForm is the same-package, nullary preview builder for the
// Standalone card's options form: a bare call in Build() is collected by
// genglimmerbuilders into the pages GlimmerFileBuilders table, whereas a
// package-qualified cards.NewEmptyOptionsForm() call is not (and its
// project-widget entry is gone). It returns the real form, bound to no
// collection — a placeholder would hide the form from the designer preview.
func newEmptyOptionsForm() *garnishcards.OptionsForm {
	return garnishcards.NewEmptyOptionsForm()
}

// NewDataSourcePicker builds the picker and resolves its controls. Nullary
// so the project-widget builder can preview it and .glimmer.go files can
// embed it (picker := NewDataSourcePicker()); the host seeds it via the
// setters before it is shown.
func NewDataSourcePicker() *DataSourcePicker {
	p := &DataSourcePicker{BaseWidget: core.NewBaseWidget("data-source-picker")}
	p.kinds = []DataSourceKind{DataSourceTable, DataSourceStandalone, DataSourceFunction, DataSourceWorkflow}
	p.Build()
	p.wire()
	return p
}

// SubscribeChanged registers fn for every user pick; returns an unsubscribe.
func (p *DataSourcePicker) SubscribeChanged(fn func(DataSourceChoice)) func() {
	return p.changed.Subscribe(fn)
}

// emit publishes one choice unless the picker is being seeded.
func (p *DataSourcePicker) emit(ch DataSourceChoice) {
	if p.loading {
		return
	}
	p.changed.Publish(ch)
}

// wire resolves the widgets Build() created (by the IDs authored in
// data_source_picker.glimmer.go) and subscribes the controls. A combo pick
// implies its card's kind — the combos stay live inside their cards either
// way — so a pick flips the radio before emitting.
func (p *DataSourcePicker) wire() {
	p.kind, _ = core.FindByID(p, "SourceKind").(*inputs.RadioButton)
	p.table, _ = core.FindByID(p, "SourceTable").(*inputs.ComboBox)
	p.fn, _ = core.FindByID(p, "FunctionCallDropdown").(*inputs.ComboBox)
	p.tableOpts = data.NewStrings()
	p.fnOpts = data.NewStrings()
	p.wfOpts = data.NewStrings()
	if p.table != nil {
		p.table.SetSource(p.tableOpts)
	}
	if p.fn != nil {
		p.fn.SetSource(p.fnOpts)
	}
	p.hint, _ = core.FindByID(p, "SourceHint").(*inputs.Label)
	p.standaloneHost, _ = core.FindByID(p, "Container3").(*inputs.Container)
	p.standaloneForm, _ = core.FindByID(p, "options-form").(*garnishcards.OptionsForm)
	p.workflow, _ = core.FindByID(p, "WorkflowTable").(*inputs.ComboBox)
	if p.workflow != nil {
		p.workflow.SetSource(p.wfOpts)
	}

	if p.table != nil {
		p.table.Trigger().SetSize(theme.TextInputSizeSmall)
		p.table.Trigger().SetLabel("Table")
		p.table.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			p.setKind(DataSourceTable)
			p.emit(DataSourceChoice{Kind: DataSourceTable, Table: ev.Value})
		})
	}
	if p.fn != nil {
		p.fn.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			p.setKind(DataSourceFunction)
			p.emit(DataSourceChoice{Kind: DataSourceFunction, Func: p.funcAt(ev.Index)})
		})
	}
	if p.workflow != nil {
		p.workflow.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			p.setKind(DataSourceWorkflow)
			if p.onWorkflowPick != nil {
				p.onWorkflowPick(ev.Value)
			}
		})
	}
	if p.kind != nil {
		p.kind.SubscribeChanged(func(ev inputs.RadioChangeEvent) {
			p.emit(p.choiceForKind(p.kindAt(ev.Index)))
		})
	}
}

// kindAt maps a kind-radio option index to its DataSourceKind through the
// kinds list (not a bare int cast), so hosts that add or remove options
// can't shift the stock three out from under the mapping.
func (p *DataSourcePicker) kindAt(idx int) DataSourceKind {
	if idx >= 0 && idx < len(p.kinds) {
		return p.kinds[idx]
	}
	return DataSourceKind(idx)
}

// kindIndex is the inverse: the radio option carrying kind, or -1.
func (p *DataSourcePicker) kindIndex(kind DataSourceKind) int {
	for i, k := range p.kinds {
		if k == kind {
			return i
		}
	}
	return -1
}

// setKind moves the kind radio without emitting — the caller emits the choice
// the move implies.
func (p *DataSourcePicker) setKind(kind DataSourceKind) {
	if p.kind != nil {
		if idx := p.kindIndex(kind); idx >= 0 {
			// The radio draws from its Selected set as well as SelectedIndex;
			// moving only the index left a stale entry (after RemoveKind
			// remapped the set) and painted two kinds as chosen.
			p.kind.SelectedIndex = idx
			p.kind.Selected = map[int]bool{idx: true}
			p.kind.Repaint()
		}
	}
}

// funcAt resolves the func combo's pick to a FuncSource, or nil when nothing
// valid is picked.
func (p *DataSourcePicker) funcAt(idx int) *models.FuncSource {
	if idx >= 0 && idx < len(p.funcs) {
		f := p.funcs[idx]
		return &f
	}
	return nil
}

// tableAt resolves the table combo's pick to its table name, or "" when
// nothing valid is picked.
func (p *DataSourcePicker) tableAt() string {
	if p.table != nil {
		if i := p.table.Selected; i >= 0 && i < len(p.tables) {
			return p.tables[i]
		}
	}
	return ""
}

// workflowAt resolves the Ticket-workflow card's pick to its ticket table, or
// "" when nothing valid is picked (or the card was never added).
func (p *DataSourcePicker) workflowAt() string {
	if p.workflow != nil {
		if i := p.workflow.Selected; i >= 0 && i < len(p.wftables) {
			return p.wftables[i]
		}
	}
	return ""
}

// choiceForKind builds the choice a kind switch implies from the combos'
// current picks. An out-of-range pick yields the zero value for that origin
// ("" / nil) and the host decides what that means.
func (p *DataSourcePicker) choiceForKind(kind DataSourceKind) DataSourceChoice {
	switch kind {
	case DataSourceFunction:
		idx := -1
		if p.fn != nil {
			idx = p.fn.Selected
		}
		return DataSourceChoice{Kind: DataSourceFunction, Func: p.funcAt(idx)}
	case DataSourceTable:
		return DataSourceChoice{Kind: DataSourceTable, Table: p.tableAt()}
	case DataSourceWorkflow:
		return DataSourceChoice{Kind: DataSourceWorkflow, Workflow: p.workflowAt()}
	}
	return DataSourceChoice{Kind: DataSourceStandalone}
}

// RemoveKind drops a kind's radio option (label, description, and card move
// as one unit through RemoveOption's lockstep), so a host never offers an
// origin it can't apply. No-op for kinds the picker doesn't carry.
func (p *DataSourcePicker) RemoveKind(kind DataSourceKind) {
	idx := p.kindIndex(kind)
	if idx < 0 || p.kind == nil {
		return
	}
	p.kind.RemoveOption(idx)
	p.kinds = append(p.kinds[:idx], p.kinds[idx+1:]...)
}

// AddWorkflowOption seeds the "Ticket workflow" card — a ticket-table combo —
// declared in Build for hosts whose target syncs steps to a workflow
// (steppers). The kind is declared for every picker; hosts that do not offer
// it remove the card with RemoveKind(DataSourceWorkflow). A combo pick
// implies the kind (like the table combo) and reports through onPick; the
// host seeds tables (verbatim option list) and the current pick.
func (p *DataSourcePicker) AddWorkflowOption(tables []string, selected string, onPick func(table string)) *inputs.ComboBox {
	p.loading = true
	defer func() { p.loading = false }()
	p.wftables = tables
	p.onWorkflowPick = onPick
	if p.workflow == nil {
		return nil
	}
	p.wfOpts.SetAll(tables)
	p.workflow.SetValue(selected)
	return p.workflow
}

// SetTables replaces the table options (verbatim — the host passes the
// current binding inclusively, see inclusiveStrings) and selects selected.
// For the autocomplete combo the trigger text only follows the committed
// value, so this uses SetValue, not a bare Selected assignment.
func (p *DataSourcePicker) SetTables(tables []string, selected string) {
	p.loading = true
	defer func() { p.loading = false }()
	p.tables = tables
	if p.table == nil {
		return
	}
	p.tableOpts.SetAll(tables)
	p.table.SetValue(selected)
}

// SetWorkflowTables replaces the Ticket-workflow card's table options and
// selects selected. No-op when the card was never added (non-stepper hosts).
func (p *DataSourcePicker) SetWorkflowTables(tables []string, selected string) {
	p.loading = true
	defer func() { p.loading = false }()
	p.wftables = tables
	if p.workflow == nil {
		return
	}
	p.wfOpts.SetAll(tables)
	p.workflow.SetValue(selected)
}

// SetFuncSources replaces the function options and selects selected (-1 for
// none). Names shown are the short function names; the FuncSources behind
// them (receiver + name) resolve on emit.
func (p *DataSourcePicker) SetFuncSources(funcs []models.FuncSource, selected int) {
	p.loading = true
	defer func() { p.loading = false }()
	p.funcs = funcs
	if p.fn == nil {
		return
	}
	names := make([]string, len(funcs))
	for i, f := range funcs {
		names[i] = f.Name
	}
	p.fnOpts.SetAll(names)
	p.fn.Selected = selected
}

// SetKind moves the kind radio without emitting.
func (p *DataSourcePicker) SetKind(kind DataSourceKind) {
	p.loading = true
	defer func() { p.loading = false }()
	p.setKind(kind)
}

// SetHint sets the caption under the picker (per-target guidance from the host).
func (p *DataSourcePicker) SetHint(text string) {
	if p.hint != nil {
		p.hint.SetText(text)
	}
}

// setStandaloneOptionsMode swaps the Standalone card's caption between the rows
// wording (manual rows) and the option wording (manual options) so the card
// promises what its editor delivers.
func (p *DataSourcePicker) setStandaloneOptionsMode(options bool) {
	if p.kind == nil || len(p.kind.Descriptions) <= int(DataSourceStandalone) {
		return
	}
	if options {
		p.kind.Descriptions[int(DataSourceStandalone)] = "Manual options stored in the doc."
	} else {
		p.kind.Descriptions[int(DataSourceStandalone)] = "Manual rows stored in the doc."
	}
}

// SetStandaloneCollection hosts a manual-options editor (the same OptionsForm
// the inspector gear opens for tabs and the SelectableList family) inside the
// Standalone card. commit runs after each edit, reflow after a structural one
// (add/remove/reorder); either may be nil. A nil coll clears the card back to
// the legacy empty state — the rows-family default, where Standalone is just
// "unbind". The slot is collection-agnostic on purpose: a tabs-from-query flow
// would hand it its tab collection and get the same first step for free.
func (p *DataSourcePicker) SetStandaloneCollection(coll garnishcards.OptionCollection, commit, reflow func()) {
	p.loading = true
	defer func() { p.loading = false }()
	if p.standaloneHost == nil {
		return
	}
	p.standaloneHost.SetVisible(coll != nil)
	p.setStandaloneOptionsMode(coll != nil)
	p.standaloneBound = coll != nil
	if p.standaloneForm != nil {
		p.standaloneForm.SetCollection(coll, commit, reflow)
	}
}

// RefreshStandalone rebuilds the Standalone editor's rows from its collection
// — for a host Rebuild pass to pick up mutations made outside the editor. A
// no-op with no editor. Hosts must not call it on a per-keystroke commit path:
// rebuilding mid-rename steals focus, the same reason bindingContext splits
// commit from resize.
func (p *DataSourcePicker) RefreshStandalone() {
	if p.standaloneBound && p.standaloneForm != nil {
		p.standaloneForm.Rebuild()
	}
}

// HasStandaloneEditor reports whether the Standalone card currently hosts a
// manual-options editor — for hosts and tests that assert the picker's visible
// state.
func (p *DataSourcePicker) HasStandaloneEditor() bool {
	return p.standaloneBound
}

// KindIndex reports the kind radio's current index, for hosts and tests that
// assert the picker's visible state.
func (p *DataSourcePicker) KindIndex() int {
	if p.kind == nil {
		return -1
	}
	return p.kind.SelectedIndex
}

// TableValue reports the table combo's committed value.
func (p *DataSourcePicker) TableValue() string {
	if p.table == nil {
		return ""
	}
	return p.table.Value()
}

// WorkflowValue reports the Ticket-workflow card's committed ticket table
// ("" when the card was never added or nothing is picked).
func (p *DataSourcePicker) WorkflowValue() string {
	if p.workflow != nil {
		return p.workflow.Value()
	}
	return ""
}

// FuncSelected reports the function combo's selected index (-1 for none).
func (p *DataSourcePicker) FuncSelected() int {
	if p.fn == nil {
		return -1
	}
	return p.fn.Selected
}

// applyDataSourceChoice maps a picker choice onto the target's Dataset: Server
// table binds the picked table; Standalone removes the dataset entirely
// (manual authored rows — no query); Function Call binds the picked function.
// Ticket workflow is host-handled (record scope plus steps, not a dataset),
// so it reports no change here — dataset hosts never offer it, and the
// stepper wizard applies it through its own path. Both binding wizards share
// the rest so the source step behaves identically everywhere the picker
// appears. Returns true when something changed.
//
// A choice must never destroy an existing binding: re-affirming Function Call
// while the combo has no valid pick keeps the dataset's current SourceFunc —
// clearing it here once deleted a configured binding when the radio fired a
// spurious deselect.
func applyDataSourceChoice(doc *models.Document, target string, ch DataSourceChoice) bool {
	switch ch.Kind {
	case DataSourceFunction:
		if ch.Func == nil {
			if ds := datasetForTarget(doc, target); ds != nil && ds.SourceFunc != nil {
				return false
			}
		}
		return setDataSourceFunc(doc, target, ch.Func)
	case DataSourceTable:
		return setDataSource(doc, target, ch.Table)
	case DataSourceStandalone: // no dataset (manual authored rows)
		return setDataSource(doc, target, "")
	case DataSourceWorkflow: // record scope plus steps — the stepper wizard's path
		return false
	}
	return false
}

// sourceKindOf reads a dataset's origin: a function source, else a query
// table, else Standalone (no dataset — manual rows).
func sourceKindOf(ds *models.Dataset) DataSourceKind {
	if ds == nil {
		return DataSourceStandalone
	}
	if ds.SourceFunc != nil {
		return DataSourceFunction
	}
	return DataSourceTable
}

// inclusiveStrings returns opts with cur appended when cur is bound but absent
// (a stale/unreachable schema must never silently drop the live binding, and
// a kind re-application reads the pick back by index).
func inclusiveStrings(opts []string, cur string) []string {
	if cur != "" && indexOfString(opts, cur) < 0 {
		opts = append(append([]string{}, opts...), cur)
	}
	return opts
}

// inclusiveFuncSources returns list with cur appended when the bound function
// is missing from discovery — otherwise the combo sits unselected over a live
// binding, and a kind re-application reads "no pick".
func inclusiveFuncSources(list []models.FuncSource, cur *models.FuncSource) []models.FuncSource {
	if cur != nil && indexOfFuncSource(list, *cur) < 0 {
		list = append(append([]models.FuncSource{}, list...), *cur)
	}
	return list
}
