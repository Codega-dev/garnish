package pages

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/projectmethods"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/workflowgraph"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// bindKind is the shape of binding the wizard authors for its target, derived
// from the widget type. It selects which steps apply and how the Columns step
// behaves, mirroring the emit paths in datasetio: rows→columns (Tree family),
// rows→stamped template (Container), rows→options (ComboBox), and a scalar
// aggregate→BindValue for any widget with a bindable Input (Label, Badge).
type bindKind int

const (
	bindRows    bindKind = iota // Tree/Table/List — pick columns
	bindItems                   // Container — pick fields, map each to a template widget
	bindOptions                 // ComboBox — pick the single option-label field
	bindValue                   // Label/Badge — one scalar aggregate (count/sum/avg)
)

// bindingContext gives a ConfigureBinding page everything it needs to edit one
// widget's binding: the live document, the project schema, the item-template
// widget list, and a commit hook the host runs after each edit (re-stamp the
// canvas preview + re-measure the dialog). All access is via closures so the
// wizard page carries no hard dependency on the Designer.
type bindingContext struct {
	doc        func() *models.Document
	tables     func() []string
	columnsFor func(table string) []string
	template   func() (ids, labels []string)
	// functionSources lists the in-scope `func() data.PagedSource[data.Row]`
	// functions offerable as a Function Call source for the target (the host
	// walks the widget's ancestor scope and scans the page's package). Each
	// carries its receiver so the emit can call recv.Name() or Name(). Nil when
	// the host supplies no function discovery.
	functionSources func() []models.FuncSource
	// columnsMeta is the typed schema for a table (field name + DSL base + FK
	// flag), used only to badge each Available field with its type. Nil (or a
	// missing field) just drops the badge; the field name still shows.
	columnsMeta func(table string) []schemaColumn
	// funcColumns returns the columns a Function Call source declares statically
	// — its `<Source>Columns` literal, read from source by the host. A function
	// source's real rows and columns exist only once the code runs, so this is
	// the sole design-time view of what it renders; the Columns step shows it
	// read-only (the code owns those columns — the wizard can't re-pick them).
	// Nil, or empty for a source that declares none.
	funcColumns func(recv, name string) []funcColumn
	// actionMethods lists the methods an action column's button can call, as
	// "Receiver.Method" (a bare "Method" is the page receiver). Nil when the
	// host supplies no handler discovery — the method is then typed in.
	actionMethods func() []string
	// rowBehavior builds a SignalConnector scoped to the target's row-level
	// signals — the Behaviour step, where a row click, double-click, or
	// action-button press is wired to a handler. The host provisions it
	// exactly as it provisions the Connect tab's connector (registry, page
	// handlers, dialog pages, undo/dirty hooks), so the two surfaces are one
	// mechanism over one store (doc.Wires). Nil drops the step — a test or
	// fence-block host has no page wires to author.
	rowBehavior func(targetID string) *cards.SignalConnector

	// previewRow, when set, returns the first row the Display step previews
	// (field → display string); nil = none, and the Rich text preview shows
	// field names instead.
	previewRow func() map[string]string
	// dialogPages lists the dialog-rooted project pages an action column can
	// open. Nil when the host supplies no page discovery.
	dialogPages func() []string
	// refable lists the other canvas widgets that declare a bindable Output —
	// the option set for a filter clause's "a control's value" operand. Nil
	// when the host supplies no widget discovery (clauses then offer only
	// constant / context operands with an empty widget list).
	refable func() []refableWidget
	// columnsForWidget lists the bound columns of one widget's dataset, so a
	// chart's slice can name one column of a driving widget's selected row
	// ("Tree1 selectedRow name"). Nil offers whole outputs only.
	columnsForWidget func(id string) []string
	kind             bindKind
	// fetchDistinct reads a table column's distinct values for the column
	// display popover's "Suggest from data" and Re-scan; limit is the cap+1.
	// Nil reads the live server through gqlsource.FetchDistinct. A test swaps
	// a fake.
	fetchDistinct func(ctx context.Context, table, field string, limit int) ([]string, error)
	// now is the clock the confirm date reads; nil is time.Now.
	now func() time.Time
	// targetType is the canvas node's widget type (e.g. "Tree") for the
	// Configure target. The Hierarchy step only applies to Trees, and the
	// wizard otherwise never needs the type — kind carries the bind shape.
	// Empty (tests, fence hosts) prunes the step.
	targetType string
	// fenceTable marks a wizard editing an omni-table fence block through a
	// synthetic document (see configure_data_fence.go) rather than a canvas
	// widget. The fence body has no per-column display config and no authored
	// node props, so the Display step is removed and the Preview step's
	// prop-writing knobs (grid/outline, column filters) hide — edits there
	// would be silently discarded on commit.
	fenceTable bool
	commit     func()
	// rowWidgets lists the project widgets offerable as a graph's node
	// template, in a stable order (the host builds it from its registry —
	// see containerRowChoices). Nil offers nothing, which the Bind step says.
	rowWidgets func() []rowWidgetChoice
	// toolbarBehavior builds a SignalConnector scoped to one toolbar
	// section — per-member Clicked plus the section widget's signals.
	// Provisioned exactly like the Connect tab's connector. Nil drops the
	// toolbar Actions connector to its empty prompt.
	toolbarBehavior func(sectionID string) *cards.SignalConnector
	// reg resolves record field inputs when a stepper binds record-only.
	// The host supplies its registry; nil refuses the table pick.
	reg *catalog.Registry
	// statesFor lists a ticket table's workflow states in rail order, or
	// nil when the table names no workflow. Nil hides states, never a dead
	// list.
	statesFor func(table string) []WorkflowState
	// statesForID lists one explicitly picked workflow's states. Nil hides
	// the override instead of offering a dead combo.
	statesForID func(id workflowgraph.WorkflowID) ([]WorkflowState, error)
	// workflows lists every drawable workflow plus template display names
	// for the override. Nil hides the override; the host supplies the live
	// fetch, tests a stub.
	workflows func() ([]workflowgraph.WorkflowID, map[string]string)
	// resize re-measures the host dialog after a structural rebuild (a step's
	// content grew or shrank). Kept apart from commit because the hosts
	// re-measure with a Hide/Show cycle, which drops keyboard focus — running
	// it on every per-keystroke commitDataOnly made a header or value input
	// lose focus after one character.
	resize func()
}

// funcColumn is one column a function source declares for the Columns step: the
// field/label it renders (Name), the data.Row.Record key a picked column binds
// to (Field), and the widget it renders the cell with (CellType, "" when the
// literal omits it).
type funcColumn struct {
	Name     string
	Field    string
	CellType string
	Kind     string // declared ValueKind — constrains the Cell Type options
}

// Step indices — the Stepper.AddStep order in configure_binding.glimmer.go:
// Source · Filter · Bind · Actions · Hierarchy (the unified dialog
// vocabulary; the Bind step owns the old Columns content, Actions the old
// Behaviour content, Hierarchy the chained-levels nesting — appended last
// so the earlier ordinals never shift).
// There is no Preview step: the canvas draws the widget's own Preview().
// Configure removes the steps a bind kind can't use, so these address the
// as-built stepper; use showStep to reach a step after that pruning.
const (
	stepSource = iota
	stepFilter
	stepBind
	stepActions
	// stepHierarchy doubles as the designer-step count: the .glimmer.go
	// Build authors the four steps above, and the Hierarchy page is
	// code-built and inserted later — so a fresh wizard counts exactly
	// stepHierarchy steps, which is what the prune guard below checks.
	stepHierarchy
	stepCount
)

// source-kind indices — the RadioCard option order in configure_binding.glimmer.go.
const (
	srcKindTable      = 0 // Server table — a DSL table picker
	srcKindStandalone = 1 // Standalone — no dataset; manual authored rows
	srcKindFunction   = 2 // Function Call — a func() data.PagedSource[data.Row]
)

// ConfigureBinding's struct definition, constructor, and target/rail code
// live in configure_binding.go; this file holds the large step bodies.

// wire resolves the widgets Build() created (by the IDs authored in
// configure_binding.glimmer.go) and subscribes the static controls. Dynamic
// content is filled by Configure / Rebuild once the host supplies context.
func (ct *ConfigureBinding) wire() {
	ct.stepper, _ = core.FindByID(ct, "Stepper").(*inputs.Stepper)
	ct.columnsStep, _ = core.FindByID(ct, "ColumnsStep").(*inputs.Container)
	ct.filterStep, _ = core.FindByID(ct, "FilterStep").(*inputs.Container)
	ct.behaviorStep, _ = core.FindByID(ct, "BehaviorStep").(*inputs.Container)
	ct.columnsBody, _ = core.FindByID(ct, "ColumnsBody").(*inputs.Container)
	ct.behaviorBody, _ = core.FindByID(ct, "BehaviorBody").(*inputs.Container)
	ct.behaviorEmpty, _ = core.FindByID(ct.behaviorBody, "RowBehaviorEmpty").(*inputs.EmptyState)
	ct.mounted = map[string]core.Widget{StepBind: ct.columnsBody, StepActions: ct.behaviorBody}
	ct.subtitles = map[string]string{}
	ct.mountSharedPanels()
	// Columns step: Tree8 is the single field list. rebuildColumns stamps its
	// rows; a double-click anywhere on a row toggles whether the field is used,
	// the same edit the row's tick makes. Subscribed once here (not per rebuild)
	// so the closures don't stack. The tick and header edits arrive here too,
	// once, through SubscribeDesignerCellEdited; gear clicks are NOT subscribed
	// here — they are the Tree's catalog RowAction signal, wired in Build().
	ct.colsTree, _ = core.FindByID(ct, "Tree8").(*inputs.Tree)
	if ct.colsTree != nil {
		// A rapid second click on a row's tick lands within the dispatcher's
		// double-click window at the same spot, so it reaches SubscribeActivated
		// as a row activation too — but the tick already toggled the field through
		// the cell edit, and activating again would undo that edit. These two
		// vars are captured by the closures below; wire runs once per page, so
		// they are per-instance state without a struct field. The activation
		// handler stands down for the field a tick last toggled inside the window,
		// so a genuine row double-click still toggles.
		const tickDoubleClickGuard = 400 * time.Millisecond
		var lastTickField string
		var lastTickAt time.Time
		ct.colsTree.SubscribeDesignerRowMoved(func(ev inputs.DesignerRowMovedEvent) { ct.onColumnRowMoved(ev.Node, ev.NewParent, ev.Index) })
		ct.colsTree.SubscribeActivated(func(ev inputs.RowActivated) {
			if f := ct.rowField(ev.Node, ev.Label); f != "" {
				if f == lastTickField && time.Since(lastTickAt) < tickDoubleClickGuard {
					return
				}
				ct.toggleField(f, !ct.fieldIncluded(f))
			}
		})
		ct.colsTree.SubscribeDesignerCellEdited(func(ev inputs.DesignerCellEditedEvent) {
			// Record the tick before the edit runs: onColumnCellEdited commits and
			// rebuilds the rows, so the node and its rowFieldByNode entry are only
			// guaranteed current until then.
			if cols := ct.colsTree.Columns(); ev.Col >= 0 && ev.Col < len(cols) && cols[ev.Col].Field == "used" {
				if f := ct.rowField(ev.Node, ev.Node.Label); f != "" {
					lastTickField = f
					lastTickAt = time.Now()
				}
			}
			ct.onColumnCellEdited(ev)
		})
	}
	ct.aggColumn = ct.sourcePanel.AggColumn()
	ct.clausesHost = ct.filterPanel.ClausesHost()
	ct.filterCount = ct.filterPanel.CountLabel()
	// The Hierarchy step page is code-built (no designer IDs to resolve):
	// construct once here so its subscriptions never stack, then insert or
	// prune per target in Configure.
	ct.buildHierarchyStep()
	// The rail steps are declared in Build and resolved by id
	// (buildExtraStepPages).
	ct.buildExtraStepPages()
	ct.sourceNext, _ = core.FindByID(ct, "SourceNext").(*inputs.Button)
	ct.filterNext, _ = core.FindByID(ct, "FilterNext").(*inputs.Button)
	ct.columnsNext, _ = core.FindByID(ct, "ColumnsNext").(*inputs.Button)
	ct.sourceDone, _ = core.FindByID(ct, "SourceDone").(*inputs.Button)
	ct.filterDone, _ = core.FindByID(ct, "FilterDone").(*inputs.Button)
	ct.columnsDone, _ = core.FindByID(ct, "ColumnsDone").(*inputs.Button)
	ct.behaviorDone, _ = core.FindByID(ct, "BehaviorDone").(*inputs.Button)

	if add, ok := core.FindByID(ct, "AddActionCol").(*inputs.Button); ok {
		ct.addActionCol = add
		add.SubscribeClicked(ct.addActionColumn)
	}
	ct.wireAddComputedColumn()
	// Continue / Back inside each step's content — the M3 vertical-stepper
	// navigation (the step headers are clickable too via NonLinear). Every
	// step also carries Done, which only closes: edits apply live, so Done
	// applies nothing. refreshNav hides the Continue on the last step.
	wireWizardNav(ct, map[string]func(){
		"SourceNext":   func() { ct.stepper.Next() },
		"SourceDone":   func() { ct.finished.Publish(struct{}{}) },
		"ColumnsBack":  func() { ct.stepper.Back() },
		"ColumnsNext":  func() { ct.stepper.Next() },
		"ColumnsDone":  func() { ct.finished.Publish(struct{}{}) },
		"BehaviorBack": func() { ct.stepper.Back() },
		"BehaviorDone": func() { ct.finished.Publish(struct{}{}) },
		"FilterBack":   func() { ct.stepper.Back() },
		"FilterNext":   func() { ct.stepper.Next() },
		"FilterDone":   func() { ct.finished.Publish(struct{}{}) },
	})
}

// mountSharedPanels builds the shared Source and Filter step bodies and mounts
// each ahead of its step's nav row, with the source picker in the source
// panel's slot. Built once per dialog (NewConfigureBinding), so the panels'
// subscriptions never stack; their env closures read the context Configure
// supplies later.
func (ct *ConfigureBinding) mountSharedPanels() {
	env := ct.panelEnv()
	ct.sourcePanel = cards.NewBindSourcePanel(env)
	ct.filterPanel = cards.NewBindFilterPanel(env)
	// The picker's choices apply straight onto the dataset; subscribed once
	// here (not per Configure) so the closures don't stack.
	ct.picker = NewDataSourcePicker()
	ct.picker.SubscribeChanged(ct.applyChoice)
	ct.sourcePanel.SetPicker(ct.picker)
	ct.sourcePanel.SubscribeChanged(ct.onPanelChanged)
	ct.filterPanel.SubscribeChanged(ct.onPanelChanged)
	ct.mountBody(StepSource, ct.sourcePanel)
	ct.mountBody(StepFilter, ct.filterPanel)
}

// panelEnv is the host services the binding panels read through: every
// closure resolves fresh against the context Configure supplied, and reads as
// "nothing to offer" before it has.
func (ct *ConfigureBinding) panelEnv() cards.BindEnv {
	return cards.BindEnv{
		Dataset: func() *models.Dataset {
			if ct.cx.doc == nil {
				return nil
			}
			return ct.dataset()
		},
		Table: func() string {
			if ct.cx.doc == nil {
				return ""
			}
			return ct.currentTable()
		},
		Columns: func(table string) []string {
			if ct.cx.columnsFor == nil {
				return nil
			}
			return ct.cx.columnsFor(table)
		},
		Tables: func() []string {
			if ct.cx.tables == nil {
				return nil
			}
			return ct.cx.tables()
		},
		Schema: func(table string) []cards.BindColumn {
			if ct.cx.columnsMeta == nil {
				return nil
			}
			return bindColumns(ct.cx.columnsMeta(table))
		},
		Typed:        func() bool { return ct.cx.columnsMeta != nil },
		SourceFields: ct.sourceFields,
		Methods: func() []string {
			if ct.cx.actionMethods == nil {
				return nil
			}
			return ct.cx.actionMethods()
		},
		Node: func() *models.NodeJSON {
			if ct.cx.doc == nil {
				return nil
			}
			if doc := ct.cx.doc(); doc != nil {
				return doc.FindByID(ct.nodeID)
			}
			return nil
		},
		Slot:         bindRowSlotFactory,
		FetchRelated: ct.fetchRelated,
		Slice: func() cards.SliceVocabulary {
			return cards.SliceVocabulary{
				Schema:   ct.seriesFilterSchema(),
				Distinct: ct.sliceDistinctColumns(),
				Values:   ct.sliceValueRefs(),
			}
		},
	}
}

// seriesTableColumns is the bound table's typed schema, for a chart's slice
// vocabulary.
func (ct *ConfigureBinding) seriesTableColumns() []schemaColumn {
	if ct.cx.columnsMeta == nil || ct.cx.doc == nil {
		return nil
	}
	return ct.cx.columnsMeta(ct.currentTable())
}

// seriesFilterSchema is the ref provider for a chart's slice editor: every
// non-temporal table column, typed like the condition field list. Time is
// the axis, never a slice. Plain text columns read as Choice: non-foreign-key
// ones get their value list queried (sliceDistinctColumns), so the picker
// closes over real values instead of free text — degrading to free text while
// the list is warming, offline, or overflowing. Foreign keys stay free text:
// their ids are opaque, and Choice with no options is free text with no
// error.
func (ct *ConfigureBinding) seriesFilterSchema() predicate.Schema {
	cols := ct.seriesTableColumns()
	if len(cols) == 0 {
		return nil
	}
	var fields []predicate.Field
	for _, c := range bindColumns(cols) {
		if models.ClassifyField(cards.SeriesTableField(c)) == models.RoleTemporal {
			continue
		}
		kind := conditionKindFor(schemaColumnOf(c))
		if kind == models.SchemaKindText {
			kind = models.SchemaKindChoice
		}
		pf := predicate.Field{
			Ref:   c.Name,
			Label: humanizeField(c.Name),
			Kind:  models.PredicateKind(kind),
			Group: "Columns",
		}
		for _, v := range c.EnumValues {
			pf.Options = append(pf.Options, predicate.Option{Value: v, Label: v})
		}
		fields = append(fields, pf)
	}
	return predicate.SliceSchema(fields)
}

// sliceDistinctColumns lists the slice's text columns whose value list is
// queried: the Choice-marked columns without static enum options, foreign
// keys excepted (a distinct scan would close the domain over opaque ids).
func (ct *ConfigureBinding) sliceDistinctColumns() []string {
	var out []string
	for _, c := range bindColumns(ct.seriesTableColumns()) {
		if c.IsFK || models.ClassifyField(cards.SeriesTableField(c)) == models.RoleTemporal {
			continue
		}
		if conditionKindFor(schemaColumnOf(c)) == models.SchemaKindText {
			out = append(out, c.Name)
		}
	}
	return out
}

// rowOutputFields are the bindable outputs that yield a table row rather
// than a scalar: all three read the row's key by default and one column of
// it with a column pinned. New row-shaped outputs belong here so the slice
// offers their columns too.
var rowOutputFields = map[string]bool{
	"selectedRow": true, "activatedRow": true, "actionRow": true,
}

// sliceValueRefs maps the host's refable widgets to the slice editor's value
// sources: string outputs only, labelled "id Accessor" — the reader method,
// so a key-yielding output reads as one ("Tree1 SelectedRowKey", never the
// row), matching the accessor the emitted binding calls. Row outputs expand
// into one entry per bound column ("Tree1 selectedRow name"); the column
// disambiguates, so those labels use the field form.
func (ct *ConfigureBinding) sliceValueRefs() []inputs.ValueSource {
	if ct.cx.refable == nil {
		return nil
	}
	var out []inputs.ValueSource
	for _, rw := range ct.cx.refable() {
		for i, f := range rw.Fields {
			typ := ""
			if i < len(rw.Types) {
				typ = rw.Types[i]
			}
			if typ != "string" {
				continue
			}
			label := f
			if i < len(rw.Accessors) && strings.TrimSpace(rw.Accessors[i]) != "" {
				label = rw.Accessors[i]
			}
			out = append(out, inputs.ValueSource{Widget: rw.ID, Field: f, Label: rw.ID + " " + label})
			if !rowOutputFields[f] || ct.cx.columnsForWidget == nil {
				continue
			}
			for _, col := range ct.cx.columnsForWidget(rw.ID) {
				if strings.TrimSpace(col) == "" {
					continue
				}
				out = append(out, inputs.ValueSource{Widget: rw.ID, Field: f, Column: col, Label: rw.ID + " " + f + " " + col})
			}
		}
	}
	return out
}

// sourceFields lists the fields the bound source offers a slot picker: a
// function source's declared fields (keyed, else by name), else the bound
// table's columns.
func (ct *ConfigureBinding) sourceFields() []string {
	if ct.cx.doc == nil {
		return nil
	}
	if ds := ct.dataset(); ds != nil && ds.SourceFunc != nil && ct.cx.funcColumns != nil {
		var out []string
		for _, c := range ct.cx.funcColumns(ds.SourceFunc.Recv, ds.SourceFunc.Name) {
			if c.Field != "" {
				out = append(out, c.Field)
			} else if c.Name != "" {
				out = append(out, c.Name)
			}
		}
		return out
	}
	if ct.cx.columnsFor == nil {
		return nil
	}
	return ct.cx.columnsFor(ct.currentTable())
}

// bindColumns converts the designer's typed schema view into the panels'.
func bindColumns(cols []schemaColumn) []cards.BindColumn {
	if cols == nil {
		return nil
	}
	out := make([]cards.BindColumn, len(cols))
	for i, c := range cols {
		out[i] = cards.BindColumn{
			Name: c.Name, Base: c.Base, IsFK: c.IsFK, FKTable: c.FKTable,
			Nullable: c.Nullable, EnumValues: c.EnumValues, Chip: typeBadge(c),
		}
	}
	return out
}

// schemaColumnOf converts a panel column back into the designer's view.
func schemaColumnOf(c cards.BindColumn) schemaColumn {
	return schemaColumn{Name: c.Name, Base: c.Base, IsFK: c.IsFK, FKTable: c.FKTable,
		Nullable: c.Nullable, EnumValues: c.EnumValues}
}

// fetchRelated fetches a foreign key's related rows in the background for a
// panel (a board deriving lanes): the related table's display column labels
// each stored value. Reports false when the field has no relation the
// filter-source classifier can query; overflow (more than 200 rows) and
// failures deliver ok=false.
func (ct *ConfigureBinding) fetchRelated(col cards.BindColumn, deliver func([]cards.BindValue, bool)) bool {
	var related []schemaColumn
	if ct.cx.columnsMeta != nil {
		related = ct.cx.columnsMeta(col.FKTable)
	}
	fs := columnFilterSource(schemaColumnOf(col), related)
	if fs == nil {
		return false
	}
	cfg := appsettings.Load()
	endpoint, apiKey := cfg.ServerURL, cfg.DataToken()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		vals, err := gqlsource.FetchValues(ctx, nil, endpoint, apiKey, gqlsource.ValueQuery{
			Table:       fs.Table,
			LabelField:  fs.LabelField,
			Fallback:    fs.LabelFallback,
			FilterField: fs.OptionFilterField,
			FilterValue: fs.OptionFilterValue,
			Limit:       201,
		})
		if err != nil {
			log.Printf("garnish binding dialog: related values for %q (%s.%s): %v",
				col.Name, fs.Table, fs.LabelField, err)
			deliver(nil, false)
			return
		}
		if len(vals) > 200 {
			deliver(nil, false)
			return
		}
		out := make([]cards.BindValue, len(vals))
		for i, v := range vals {
			out[i] = cards.BindValue{Value: v.Value, Label: v.Label}
		}
		deliver(out, true)
	}()
	return true
}

// bindRowSlot adapts the designer's slotBinder — a BindRow with a type chip
// and an honest provenance dot — to the panels' SlotPicker.
type bindRowSlot struct {
	b     *slotBinder
	chips map[string]string
}

// bindRowSlotFactory shows the BindRow a panel declares for a slot combo
// (<combo>Row, hidden in Build) and hides the combo. Nil when the combo or
// its declared row is absent.
func bindRowSlotFactory(host core.Widget, comboID, role string, required bool) cards.SlotPicker {
	b := newSlotBinder(host, comboID, role, required)
	if b == nil {
		return nil
	}
	s := &bindRowSlot{b: b}
	b.types = func() map[string]string { return s.chips }
	return s
}

func (s *bindRowSlot) Snap(value string) { s.b.Snap(value) }

func (s *bindRowSlot) Rebuild(cur string, fields []string, chips map[string]string) {
	s.chips = chips
	s.b.Rebuild(&models.Dataset{}, func(*models.Dataset) string { return cur }, fields)
}

func (s *bindRowSlot) SetVisible(visible bool) { setRowVisible(s.b, visible) }

func (s *bindRowSlot) OnPick(fn func(string)) { s.b.onPick = fn }

// onPanelChanged runs the shell's commit for a panel edit: a structural edit
// rebuilds the dialog and re-measures it, a keystroke-level one commits
// data-only so the field being typed in keeps focus.
func (ct *ConfigureBinding) onPanelChanged(ch cards.BindChange) {
	if ch.Structural {
		ct.commit()
		return
	}
	ct.commitDataOnly()
}

// Configure binds the wizard to target with the host's context and fills the
// initial state.
func (ct *ConfigureBinding) Configure(target string, cx bindingContext) {
	ct.nodeID = target
	// The target kind is the host's pick when it made one (SetTarget), else
	// the bind kind's own target; either way the kind the column logic reads
	// agrees with it.
	if ct.targetSet {
		cx.kind = kindForTarget(ct.bindTarget)
	} else {
		ct.bindTarget = targetForKind(cx.kind)
	}
	ct.cx = cx

	// Actions step: the embedded Connect-tab connector, scoped to the
	// target's row-level signals. Rows, stamping containers and button rails
	// all author row-level behaviour here — the button rail's signals differ
	// in names only (Clicked/Changed/ActionPressed vs row clicks), so the
	// same body serves with a parametrised filter. A host with no factory
	// drops the step.
	behavior := (ct.bindTarget == TargetRows || ct.bindTarget == TargetContainer || ct.bindTarget == TargetButtonGroup || ct.bindTarget == TargetNotifications) && cx.rowBehavior != nil
	// Resolved under the Actions body, not the dialog: a host that set the
	// target first may have pruned the (connector-less) Actions page already.
	if host, _ := core.FindByID(ct.behaviorBody, "RowBehaviorHost").(*inputs.Container); host != nil && behavior {
		if ct.rowBehavior == nil {
			ct.rowBehavior = cx.rowBehavior(target)
		}
		if ct.rowBehavior != nil {
			host.SetContent(ct.rowBehavior)
		}
	}

	// Steps a target can't use are absent, not disabled: the rail is the
	// target's row of the steps table, minus the steps this host cannot fill
	// (no connector, no row signals). Removing keeps Continue walking only
	// the steps that do something.
	ct.applyRail()

	// The toolbar binds no dataset: its rail is purely BindSteps, and the
	// dataset chrome stays empty. Selection starts nowhere (the Content
	// step prompts for it); the Sections panel drives it from here on.
	if ct.bindTarget == TargetToolbar {
		ct.toolbarSelected = ""
		if sp := ct.toolbarSectionsPanel(); sp != nil {
			sp.SetSelected("")
			sp.OnSelect(ct.onToolbarSelect)
		}
		if cp := ct.toolbarContentPanel(); cp != nil {
			cp.SetSection("")
		}
		ct.rescopeToolbarBehavior()
	}

	ct.bindTemplate()
	// The Source step offers each target its subset of origins
	// (SourceModesFor): a series or a field list needs an omni table, a
	// record scope adds the Ticket-workflow card. A stepper drives the
	// picker's workflow card itself (record scope, not a dataset), so it
	// seeds the picker directly instead of the dataset path below.
	ct.applySourceModes()
	if ct.bindTarget == TargetStepper {
		ct.seedStepperPicker()
	} else {
		ct.tableOptions, ct.funcSources = seedWizardPicker(ct.picker, ct.cx, target, ct.pickerHint())
	}
	if ct.bindTarget == TargetNotifications {
		// seedWizardPicker seeds from the schema; the feed locks to its one
		// table and defaults to a live refresh regardless of schema reach.
		ct.applySourceModes()
	}
	// Slots snapshot their authored picks before anything seeds, so a fresh
	// seed reads differently from what the author chose; then the target's
	// panels propose a starting mapping over a freshly bound source.
	ct.snapPanels()
	ct.seedPanels()
	if ct.bindTarget == TargetStepper {
		// A workflow pick syncs the rail to its states; a record-only pick
		// leaves hand-built steps alone.
		ct.seedStepperStepsFor(ct.stepperCurrentTable())
		if sp := ct.stepperStepsPanel(); sp != nil {
			sp.OnOverride(ct.applyStepperOverride)
		}
	}
	ct.setupStandaloneEditor()
	ct.refreshOptionSteps()
	ct.refreshHierarchyStep()

	// The Filter step authors the dataset's server-side Filter only — a
	// table's own column funnels filter the loaded rows in memory, as a
	// post-filter over it, and are neither seeded nor shown here.
	ct.Rebuild()
}

// applySourceModes narrows the shared source picker to the target's subset
// of origins (SourceModesFor). Clearing the table combo still unbinds where
// the table card is gone.
func (ct *ConfigureBinding) applySourceModes() {
	if ct.picker == nil {
		return
	}
	modes := SourceModesFor(ct.bindTarget)
	if !modes.Function {
		ct.picker.RemoveKind(DataSourceFunction)
	}
	if !modes.Standalone {
		ct.picker.RemoveKind(DataSourceStandalone)
	}
	if !modes.Table {
		ct.picker.RemoveKind(DataSourceTable)
	}
	if modes.Workflow {
		ct.picker.AddWorkflowOption(ct.stepperTables(), ct.stepperCurrentTable(), ct.applyStepperWorkflowTable)
	} else {
		ct.picker.RemoveKind(DataSourceWorkflow)
	}
	if ct.bindTarget == TargetNotifications {
		// A feed reads one known table: lock the picker to it (the card
		// above names it, greyed out, with the reason) and default the
		// dataset to a live refresh — a feed that only loads on mount
		// would miss notices arriving while it shows.
		cur := ct.currentTable()
		if cur == "" || cur == notificationsTable {
			ct.picker.SetTables([]string{notificationsTable}, cur)
		} else {
			ct.picker.SetTables([]string{notificationsTable, cur}, cur)
		}
		if ct.sourcePanel != nil {
			ct.sourcePanel.SetLockedTable(notificationsTable, "Notices are addressed by the server — one known table. Standalone unbinds.")
		}
		ct.defaultNotificationsRefresh()
	} else if ct.sourcePanel != nil {
		ct.sourcePanel.SetLockedTable("", "")
	}
	if ct.bindTarget == TargetCondition {
		// Standalone here is not manual rows: it unbinds, leaving the field
		// list to the page's code. Say so on the card.
		if i := ct.picker.kindIndex(DataSourceStandalone); i >= 0 && ct.picker.kind != nil && i < len(ct.picker.kind.Descriptions) {
			ct.picker.kind.Descriptions[i] = "No table — the page sets the fields in code."
		}
	}
}

// notificationsTable is the one table a notification feed reads: notices
// are addressed by the server into per-recipient copies, so there is no
// table picker — the Source step locks to it. Standalone unbinds.
const notificationsTable = "Notifications"

// notificationsRefreshEvent is the subscription event a feed reloads on by
// default, so the feed is live without a setting.
const notificationsRefreshEvent = "notificationsEvents"

// defaultNotificationsRefresh moves a Notifications dataset to a live refresh
// when it still carries the mount default: a feed that only loads on mount
// misses notices arriving while it shows. Idempotent — an authored policy
// (manual included) is left alone.
func (ct *ConfigureBinding) defaultNotificationsRefresh() {
	ds := ct.dataset()
	if ds == nil || ds.Op == nil {
		return
	}
	if ds.Refresh == models.RefreshOnMount {
		ds.Refresh = models.RefreshOnEvent(notificationsRefreshEvent)
	}
}

// toolbarSectionsPanel returns the mounted Sections panel, or nil.
func (ct *ConfigureBinding) toolbarSectionsPanel() *cards.ToolbarSectionsPanel {
	if p, ok := ct.panels[panelKey{StepSections, TargetToolbar}]; ok {
		if sp, ok := p.(*cards.ToolbarSectionsPanel); ok && ct.mounted[StepSections] == p {
			return sp
		}
	}
	return nil
}

// toolbarContentPanel returns the mounted Content panel, or nil.
func (ct *ConfigureBinding) toolbarContentPanel() *cards.ToolbarContentPanel {
	if p, ok := ct.panels[panelKey{StepContent, TargetToolbar}]; ok {
		if cp, ok := p.(*cards.ToolbarContentPanel); ok && ct.mounted[StepContent] == p {
			return cp
		}
	}
	return nil
}

// onToolbarSelect follows the Sections panel's selection: Content edits the
// section, Actions wires it. The panel's structural publish drives the
// commit; this only re-points the followers.
func (ct *ConfigureBinding) onToolbarSelect(id string) {
	ct.toolbarSelected = id
	if cp := ct.toolbarContentPanel(); cp != nil {
		cp.SetSection(id)
	}
	ct.rescopeToolbarBehavior()
}

// rescopeToolbarBehavior points the shared Actions body at the selected
// section: per-member Clicked plus the section widget's signals. The
// connector is the content of the declared RowBehaviorHost; the two
// captions are declared in Build, and shown here when no connector fits.
func (ct *ConfigureBinding) rescopeToolbarBehavior() {
	host, _ := core.FindByID(ct.behaviorBody, "RowBehaviorHost").(*inputs.Container)
	if host == nil {
		return
	}
	emptyCap, _ := core.FindByID(ct.behaviorBody, "tb-behavior-empty").(*inputs.Label)
	noneCap, _ := core.FindByID(ct.behaviorBody, "tb-behavior-none").(*inputs.Label)
	if emptyCap != nil {
		emptyCap.SetVisible(false)
	}
	if noneCap != nil {
		noneCap.SetVisible(false)
	}
	host.SetContent(ct.behaviorEmpty)
	ct.rowBehavior = nil
	if ct.bindTarget != TargetToolbar {
		return
	}
	if ct.toolbarSelected == "" {
		host.SetContent(nil)
		if emptyCap != nil {
			emptyCap.SetVisible(true)
		}
		return
	}
	if ct.cx.toolbarBehavior == nil {
		host.SetContent(nil)
		if noneCap != nil {
			noneCap.SetVisible(true)
		}
		return
	}
	sc := ct.cx.toolbarBehavior(ct.toolbarSelected)
	if sc == nil {
		return
	}
	var typ string
	if ct.cx.doc != nil {
		if n := ct.cx.doc().FindByID(ct.toolbarSelected); n != nil {
			typ = n.Type
		}
	}
	switch typ {
	case "ButtonGroup":
		sc.SetSignalFilter([]string{"Clicked", "Changed", "ActionPressed"})
	case "ComboBox":
		sc.SetSignalFilter([]string{"Changed"})
	default:
		sc.SetSignalFilter(nil)
	}
	sc.SetSource(ct.toolbarSelected, typ)
	ct.rowBehavior = sc
	host.SetContent(sc)
}

// ---- Stepper and Condition targets (Plan 9 step 3) -------------------------

// newStepperPanel builds the stepper's Steps panel, driven by the shell's
// resolved-states view.
func (ct *ConfigureBinding) newStepperPanel(env cards.BindEnv) cards.BindPanel {
	p := cards.NewStepperStepsPanel(env)
	p.OnOverride(ct.applyStepperOverride)
	return p
}

// stepperStepsPanel returns the mounted Steps panel, or nil.
func (ct *ConfigureBinding) stepperStepsPanel() *cards.StepperStepsPanel {
	if p, ok := ct.panels[panelKey{StepSteps, TargetStepper}]; ok {
		if sp, ok := p.(*cards.StepperStepsPanel); ok && ct.mounted[StepSteps] == p {
			return sp
		}
	}
	return nil
}

// stepperTables lists the ticket tables the workflow card offers, keeping
// the live record scope selectable even when the schema scan missed it.
func (ct *ConfigureBinding) stepperTables() []string {
	if ct.cx.tables == nil {
		return []string{ct.stepperCurrentTable()}
	}
	return inclusiveStrings(ct.cx.tables(), ct.stepperCurrentTable())
}

// stepperCurrentTable reads the ticket table behind the live record scope.
func (ct *ConfigureBinding) stepperCurrentTable() string {
	if ct.cx.doc == nil {
		return ""
	}
	return recordSourceField(ct.cx.doc(), ct.nodeID)
}

// stepperCurrentKind reads the picker's resting kind from the live record
// scope: a bound table reads Ticket workflow, unbound reads Standalone.
func (ct *ConfigureBinding) stepperCurrentKind() DataSourceKind {
	if ct.stepperCurrentTable() != "" {
		return DataSourceWorkflow
	}
	return DataSourceStandalone
}

// seedStepperPicker drives the shared picker for a record scope: the
// Ticket-workflow card over the ticket tables, record-only table binds, and
// Standalone to clear. Function feeds row lists, never one ticket.
func (ct *ConfigureBinding) seedStepperPicker() {
	if ct.picker == nil {
		return
	}
	tables := ct.stepperTables()
	cur := ct.stepperCurrentTable()
	ct.picker.SetTables(tables, cur)
	ct.picker.SetWorkflowTables(tables, cur)
	ct.picker.SetKind(ct.stepperCurrentKind())
	ct.picker.SetHint("Steps sync to the ticket's workflow; each step binds the ticket record.")
	ct.tableOptions = tables
}

// stepperResolveStates lists the record table's workflow states in rail
// order: the typed-kind workflow, then a unique template-name match, then
// the author's explicit override. Empty when nothing resolves.
func (ct *ConfigureBinding) stepperResolveStates(table string) []WorkflowState {
	if table == "" || ct.cx.statesFor == nil {
		return nil
	}
	if states := ct.cx.statesFor(table); len(states) > 0 {
		return states
	}
	if !ct.stepperHasExplicit || ct.cx.statesForID == nil {
		return nil
	}
	states, _ := ct.cx.statesForID(ct.stepperExplicit)
	return states
}

// stepperAutoStates resolves without the explicit override, so the Steps
// step can tell an auto-resolved workflow from a manually picked one.
func (ct *ConfigureBinding) stepperAutoStates(table string) []WorkflowState {
	if table == "" || ct.cx.statesFor == nil {
		return nil
	}
	return ct.cx.statesFor(table)
}

// stepperFallbackWorkflows lists every drawable workflow plus template
// display names for the override. Empty when the host supplies no fetch.
func (ct *ConfigureBinding) stepperFallbackWorkflows() ([]workflowgraph.WorkflowID, map[string]string) {
	if ct.cx.workflows == nil {
		return nil, nil
	}
	return ct.cx.workflows()
}

// seedStepperStepsFor syncs the rail to states: missing states append steps,
// drifted labels repair. Reports whether anything changed.
func (ct *ConfigureBinding) seedStepperStepsFor(table string) bool {
	states := ct.stepperResolveStates(table)
	if len(states) == 0 {
		return false
	}
	doc := ct.cx.doc()
	if doc == nil {
		return false
	}
	changed := false
	if n := seedStepperSteps(doc, ct.nodeID, states); n > 0 {
		changed = true
	}
	if n := fixStepperStepLabels(doc, ct.nodeID, states); n > 0 {
		changed = true
	}
	return changed
}

// applyStepperWorkflowTable points the stepper's record scope at table and
// syncs the rail to its workflow states. An empty table clears nothing —
// clearing is Standalone's job.
func (ct *ConfigureBinding) applyStepperWorkflowTable(table string) {
	if ct.cx.doc == nil || table == "" {
		return
	}
	doc := ct.cx.doc()
	changed := applyRecordTable(doc, ct.cx.reg, ct.nodeID, table, ct.cx.columnsMeta)
	if states := ct.stepperResolveStates(table); len(states) > 0 {
		if n := seedStepperSteps(doc, ct.nodeID, states); n > 0 {
			changed = true
		}
		if n := fixStepperStepLabels(doc, ct.nodeID, states); n > 0 {
			changed = true
		}
	}
	if changed {
		ct.commit()
	} else {
		ct.refreshStepper()
		ct.Rebuild()
	}
}

// applyStepperChoice maps a picker choice onto the stepper's record scope —
// shaped like the dataset applier, but a stepper owns a record scope plus
// steps, never a dataset.
func (ct *ConfigureBinding) applyStepperChoice(ch DataSourceChoice) {
	if ct.cx.doc == nil {
		return
	}
	switch ch.Kind {
	case DataSourceWorkflow:
		ct.applyStepperWorkflowTable(ch.Workflow)
	case DataSourceTable:
		// Record-only bind: the scope follows the table, steps stay exactly
		// as authored.
		if applyRecordTable(ct.cx.doc(), ct.cx.reg, ct.nodeID, ch.Table, ct.cx.columnsMeta) {
			ct.commit()
		} else {
			ct.refreshStepper()
			ct.Rebuild()
		}
	case DataSourceStandalone:
		// Clear the scope, keep hand-built steps.
		if setRecordSource(ct.cx.doc(), ct.nodeID, "") {
			ct.commit()
		} else {
			ct.refreshStepper()
			ct.Rebuild()
		}
	default:
		// Function feeds row lists; a stepper binds one ticket — ignored.
	}
}

// applyStepperOverride records the Steps step's explicit workflow pick and
// seeds from it without touching the record binding. Clearing the combo
// drops the override back to auto-resolution.
func (ct *ConfigureBinding) applyStepperOverride(display string) {
	ids, names := ct.stepperFallbackWorkflows()
	byDisplay := map[string]workflowgraph.WorkflowID{}
	for _, id := range ids {
		if d := id.DisplayName(names); d != "" {
			if _, taken := byDisplay[d]; !taken {
				byDisplay[d] = id
			}
		}
	}
	if id, _, ok := resolveStepperWorkflow(display, byDisplay); ok {
		ct.stepperExplicit, ct.stepperHasExplicit = id, true
	} else {
		ct.stepperExplicit, ct.stepperHasExplicit = workflowgraph.WorkflowID{}, false
	}
	if states := ct.stepperResolveStates(ct.stepperCurrentTable()); len(states) > 0 {
		changed := false
		if n := seedStepperSteps(ct.cx.doc(), ct.nodeID, states); n > 0 {
			changed = true
		}
		if n := fixStepperStepLabels(ct.cx.doc(), ct.nodeID, states); n > 0 {
			changed = true
		}
		if changed {
			ct.commit()
			return
		}
	}
	ct.refreshStepper()
	ct.Rebuild()
}

// refreshStepper reseeds the picker's workflow card and the Steps view from
// the live record scope, without publishing.
func (ct *ConfigureBinding) refreshStepper() {
	if ct.bindTarget != TargetStepper {
		return
	}
	ct.seedStepperPicker()
	table := ct.stepperCurrentTable()
	if sp := ct.stepperStepsPanel(); sp != nil {
		sp.SetView(ct.stepperStepsView(table))
	}
}

// stepperStepsView builds the Steps panel's view: the resolved-states
// preview, the explicit-workflow override (only while a table is bound,
// nothing auto-resolves, and workflows exist), and the note.
func (ct *ConfigureBinding) stepperStepsView(table string) cards.StepperStepsView {
	states := ct.stepperResolveStates(table)
	v := cards.StepperStepsView{
		Preview: stepsPreviewText(table, states, ct.cx.doc(), ct.nodeID),
		Note:    stepperStepsNote(table, states),
	}
	ids, names := ct.stepperFallbackWorkflows()
	if table == "" || len(ct.stepperAutoStates(table)) > 0 || len(ids) == 0 {
		return v
	}
	v.OverrideVisible = true
	seen := map[string]bool{}
	for _, id := range ids {
		if d := id.DisplayName(names); d != "" && !seen[d] {
			seen[d] = true
			v.OverrideOptions = append(v.OverrideOptions, d)
		}
	}
	if ct.stepperHasExplicit {
		v.OverrideSelected = ct.stepperExplicit.DisplayName(names)
	}
	return v
}

// stepperStepsNote captions the Steps preview: what the workflow is (or
// isn't) and what Done leaves behind.
func stepperStepsNote(table string, states []WorkflowState) string {
	if table == "" {
		return "Pick a ticket table on the Source step — its workflow states become this stepper's steps."
	}
	if len(states) == 0 {
		return "No workflow resolves for this table — pick one explicitly above, or bind it record-only from the Source step."
	}
	return "Done keeps the binding and the steps; field bindings inside each step follow the ticket's columns."
}

// stepsPreviewText renders the resolved states as "N states: A, B, …" plus
// the add/keep counts against the live rail.
func stepsPreviewText(table string, states []WorkflowState, doc *models.Document, target string) string {
	if table == "" {
		return "No ticket table bound."
	}
	if len(states) == 0 {
		return "No workflow states resolve for " + table + "."
	}
	names := make([]string, 0, len(states))
	for _, st := range states {
		name := st.Name
		if name == "" {
			name = st.ID
		}
		names = append(names, titleCaseStepLabel(name))
	}
	missing := 0
	kept := 0
	if doc != nil {
		missing = len(missingStepperStates(doc, target, states))
		if node := doc.FindByID(target); node != nil {
			kept = len(node.Children) - missing
			if kept < 0 {
				kept = 0
			}
		}
	}
	return fmt.Sprintf("%s: %s. Would add %s, keep %s.",
		plural(len(states), "state"), strings.Join(names, ", "),
		plural(missing, "step"), plural(kept, "existing step"))
}

// resolveStepperWorkflow maps a picker's committed label back to its
// workflow. Matching stays tolerant in a fixed order — exact,
// case-insensitive, unique prefix, unique substring (all folded). Anything
// ambiguous or unmatched misses rather than guesses.
func resolveStepperWorkflow(display string, byDisplay map[string]workflowgraph.WorkflowID) (workflowgraph.WorkflowID, string, bool) {
	if id, ok := byDisplay[display]; ok {
		return id, "exact", true
	}
	fold := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	want := fold(display)
	if want == "" {
		return workflowgraph.WorkflowID{}, "", false
	}
	var ci, prefix, sub workflowgraph.WorkflowID
	var nCI, nPrefix, nSub int
	for label, id := range byDisplay {
		l := fold(label)
		switch {
		case l == want:
			ci, nCI = id, nCI+1
		case strings.HasPrefix(l, want):
			prefix, nPrefix = id, nPrefix+1
		case strings.Contains(l, want):
			sub, nSub = id, nSub+1
		}
	}
	switch {
	case nCI == 1:
		return ci, "case-insensitive", true
	case nCI > 1:
		return workflowgraph.WorkflowID{}, "", false
	case nPrefix == 1:
		return prefix, "prefix", true
	case nPrefix > 1:
		return workflowgraph.WorkflowID{}, "", false
	case nSub == 1:
		return sub, "substring", true
	default:
		return workflowgraph.WorkflowID{}, "", false
	}
}

// conditionKindFor maps a column's DSL base type to the kind a condition
// compares it as — the same classification the column badges and the filter
// clause operators use, with an enum as a choice.
func conditionKindFor(c schemaColumn) string {
	if c.Base == "enum" || len(c.EnumValues) > 0 {
		return models.SchemaKindChoice
	}
	switch dslBaseToGoType(c.Base) {
	case "int", "float64":
		return models.SchemaKindNumber
	case "bool":
		return models.SchemaKindFlag
	case "time.Time":
		return models.SchemaKindDate
	}
	return models.SchemaKindText
}

// showStep activates the step labelled label. Configure prunes the steps a
// bind kind can't use, so the surviving indices shift — a caller that wants a
// named step (a shot, a test) asks for it by label rather than by ordinal.
func (ct *ConfigureBinding) showStep(label string) {
	activateWizardStep(ct.stepper, label)
}

func (ct *ConfigureBinding) currentTable() string {
	return dataSourceField(ct.cx.doc(), ct.nodeID)
}

func (ct *ConfigureBinding) dataset() *models.Dataset {
	return datasetForTarget(ct.cx.doc(), ct.nodeID)
}

// commit refreshes the wizard's own dynamic content, then runs the host
// hooks: commit (persist + re-stamp the canvas preview) and resize (the
// dialog re-measure — structural rebuilds only; see bindingContext.resize).
func (ct *ConfigureBinding) commit() {
	ct.Rebuild()
	if ct.cx.commit != nil {
		ct.cx.commit()
	}
	if ct.cx.resize != nil {
		ct.cx.resize()
	}
}

// Rebuild refills every dynamic section from the current Dataset.
func (ct *ConfigureBinding) Rebuild() {
	ds := ct.dataset()
	ct.rebuildAggregate(ds)
	if ct.columnsBound() { // the field list is the rows family's Bind body
		ct.rebuildColumns(ds)
	}
	ct.rebuildFilter(ds)
	ct.rebuildHierarchy(ds)
	for _, p := range ct.targetPanels() {
		p.SetDataset(ds)
	}
	if ct.bindTarget == TargetStepper {
		ct.refreshStepper()
	}
	ct.refreshNav()
	if ct.picker != nil {
		ct.picker.RefreshStandalone()
	}
}

// panelKey names one (step, target) pair of the panel registry.
type panelKey struct {
	step   string
	target BindTarget
}

// targetPanels lists the per-target panels the current rail mounts (the
// shared Source and Filter panels and the rows bodies are rebuilt by their
// own paths).
func (ct *ConfigureBinding) targetPanels() []cards.BindPanel {
	var out []cards.BindPanel
	for _, s := range BindSteps(ct.bindTarget) {
		if p, ok := ct.panels[panelKey{s.Name, ct.bindTarget}]; ok && ct.mounted[s.Name] == p {
			out = append(out, p)
		}
	}
	return out
}

// snapPanels lets every mounted panel with provenance record its pre-seed
// picks.
func (ct *ConfigureBinding) snapPanels() {
	ds := ct.dataset()
	for _, p := range ct.targetPanels() {
		if s, ok := p.(cards.BindSnapper); ok {
			s.Snap(ds)
		}
	}
}

// seedPanels lets every mounted panel propose a starting mapping over the
// current source.
func (ct *ConfigureBinding) seedPanels() {
	ds := ct.dataset()
	for _, p := range ct.targetPanels() {
		if s, ok := p.(cards.BindSeeder); ok {
			s.Seed(ds)
		}
	}
}

// targetPanel returns the cached panel for (step, target), building it with
// mk on first use and wiring its Changed to the shell's commit path.
func (ct *ConfigureBinding) targetPanel(step string, target BindTarget, mk func(cards.BindEnv) cards.BindPanel) cards.BindPanel {
	key := panelKey{step, target}
	if p, ok := ct.panels[key]; ok {
		return p
	}
	if ct.panels == nil {
		ct.panels = map[panelKey]cards.BindPanel{}
	}
	p := mk(ct.panelEnv())
	p.SubscribeChanged(ct.onPanelChanged)
	ct.panels[key] = p
	return p
}

// pickerHint is the per-target guidance under the source picker.
func (ct *ConfigureBinding) pickerHint() string {
	switch ct.bindTarget {
	case TargetContainer:
		return "The container's first child is the item template, stamped once per row."
	case TargetOptions:
		return "Each row becomes one option; the first field you pick is the option label."
	case TargetValue:
		return "This widget shows one number computed from the table — pick the table, then the calculation above appears."
	case TargetBoard:
		return "One row becomes one card — pick where the cards come from, then which fields fill them."
	case TargetGraph:
		return "One row stamps one node — pick where the nodes come from, then which widget shows them."
	case TargetDiagram:
		return "One row becomes one class — pick where the classes come from, then which fields fill them."
	case TargetChart:
		return "Pick a table with a time column. Its columns map to axes automatically — a timestamp becomes the position axis, numbers become values, and a bounded category splits the data into one series each."
	case TargetButtonGroup:
		return "Each row becomes one button; the first field you pick labels it."
	case TargetStepper:
		return "Steps sync to the ticket's workflow; each step binds the ticket record."
	case TargetCondition:
		return "Pick the table whose columns the condition compares. Standalone leaves the field list to code (SetSchema)."
	case TargetNotifications:
		return "Notices are addressed by the server — pick the Notifications table, then which fields fill each notice."
	}
	return ""
}

// filterPrompt words the Filter step's question for the target.
func (ct *ConfigureBinding) filterPrompt() string {
	switch ct.bindTarget {
	case TargetBoard:
		return "Which cards show?"
	case TargetGraph:
		return "Which nodes show?"
	case TargetDiagram:
		return "Which classes show?"
	case TargetChart:
		return "Which slice of the series?"
	case TargetButtonGroup:
		return "Which buttons show?"
	case TargetNotifications:
		return "Who are the notices for?"
	}
	return "Which rows show"
}

// filterRefables is the widget-operand set the Filter step offers: other
// canvas widgets' outputs for the rows family, none for a target whose
// snapshot refresh or emit has no channel for them.
func (ct *ConfigureBinding) filterRefables() []refableWidget {
	switch ct.bindTarget {
	case TargetRows, TargetOptions, TargetValue, TargetContainer, TargetButtonGroup:
		return ct.refableWidgets()
	}
	return nil
}

// filterKinds narrows the operand kinds the Filter step's clauses offer; nil
// offers every editable kind.
//
// A graph or a diagram refreshes from a snapshot with no channel for dynamic
// operands (and its emit refuses them), so it offers constants only; dynamic
// entries pass through untouched instead of rendering.
func (ct *ConfigureBinding) filterKinds() []models.RefKind {
	switch ct.bindTarget {
	case TargetGraph, TargetDiagram:
		return []models.RefKind{models.RefKindConstant}
	}
	return nil
}

// dialogTitle is the binding dialog's title for the target.
func dialogTitle(target BindTarget, nodeID string) string {
	switch target {
	case TargetBoard:
		return "Configure board — " + nodeID
	case TargetGraph:
		return "Configure graph — " + nodeID
	case TargetDiagram:
		return "Configure diagram — " + nodeID
	case TargetChart:
		return "Configure chart — " + nodeID
	case TargetContainer:
		return "Configure container — " + nodeID
	case TargetButtonGroup:
		return "Configure buttons — " + nodeID
	case TargetToolbar:
		return "Configure toolbar — " + nodeID
	case TargetStepper:
		return "Configure stepper — " + nodeID
	case TargetCondition:
		return "Configure fields — " + nodeID
	case TargetNotifications:
		return "Configure notifications — " + nodeID
	}
	return "Configure data — " + nodeID
}

// refreshNav hides the Continue on whichever step is currently last —
// steps prune per target, so the terminal step moves — and makes the Done
// solid only there. Every earlier step keeps a solid Continue with a Text
// Done; the last step has no Continue and a solid Done. A Continue that
// walked off the end would read as broken.
func (ct *ConfigureBinding) refreshNav() {
	if ct.stepper == nil {
		return
	}
	last := ct.stepper.Count() - 1
	setLast := func(idx int, btn *inputs.Button) {
		if btn == nil {
			return
		}
		btn.SetVisible(idx >= 0 && idx < last)
	}
	setDone := func(idx int, btn *inputs.Button) {
		if btn == nil || idx < 0 {
			return
		}
		if idx == last {
			_ = catalog.ApplyVariant(btn, "Button", "Filled")
		} else {
			_ = catalog.ApplyVariant(btn, "Button", "Text")
		}
	}
	stepIndex := func(label string) int {
		for i := 0; i < ct.stepper.Count(); i++ {
			if ct.stepper.StepLabel(i) == label {
				return i
			}
		}
		return -1
	}
	setLast(stepIndex("Source"), ct.sourceNext)
	setLast(stepIndex("Filter"), ct.filterNext)
	setLast(stepIndex("Bind"), ct.columnsNext)
	setDone(stepIndex("Source"), ct.sourceDone)
	setDone(stepIndex("Filter"), ct.filterDone)
	setDone(stepIndex("Bind"), ct.columnsDone)
	setDone(stepIndex("Actions"), ct.behaviorDone)
	setDone(stepIndex("Hierarchy"), ct.hierarchyDone)
	// Declared steps join the same last-step rule through their own nav.
	for _, name := range []string{StepSections, StepContent, StepSteps, StepFields, StepPages} {
		if ep, ok := ct.extraPages[name]; ok && ep != nil {
			setLast(stepIndex(name), ep.next)
			setDone(stepIndex(name), ep.done)
			if ep.back != nil {
				ep.back.SetVisible(stepIndex(name) > 0)
			}
		}
	}
	// A feed needs its line before Done: the panel owns the reason, the
	// shell owns the buttons.
	ct.refreshFeedDone()
}

// refreshFeedDone disables every Done while a feed's Bind panel reports its
// required mapping missing — a notification feed without a title, an event
// feed without a line — so Done can't close over a feed with no headline.
// Every other target leaves Done enabled.
func (ct *ConfigureBinding) refreshFeedDone() {
	enabled := true
	switch ct.bindTarget {
	case TargetNotifications:
		if p, ok := ct.panels[panelKey{StepBind, TargetNotifications}].(*cards.NotificationsBindPanel); ok && p != nil {
			enabled = p.DoneReason() == ""
		}
	case TargetTimeline:
		if p, ok := ct.panels[panelKey{StepBind, TargetTimeline}].(*cards.TimelineBindPanel); ok && p != nil {
			enabled = p.DoneReason() == ""
		}
	}
	for _, btn := range []*inputs.Button{ct.sourceDone, ct.filterDone, ct.columnsDone, ct.behaviorDone, ct.hierarchyDone} {
		if btn != nil {
			btn.SetEnabled(enabled)
		}
	}
}

// staticDatasetForTarget returns the shared static-list dataset feeding target
// (one whose Targets contains it), or nil — the wizard mirror of
// Canvas.staticDatasetForNode, which the wizard can't reach through its
// document-only bindingContext.
func staticDatasetForTarget(doc *models.Document, target string) *models.Dataset {
	if doc == nil {
		return nil
	}
	for i := range doc.Datasets {
		ds := &doc.Datasets[i]
		if !ds.IsStatic() {
			continue
		}
		for _, t := range ds.Targets {
			if t == target {
				return ds
			}
		}
	}
	return nil
}

// standaloneCollection resolves the manual-options collection the Standalone
// card edits for an option target: the shared static list when the target
// belongs to one — so every subscriber follows — else the node's own literal
// Options. Nil when neither exists (no node, other bind kinds).
func (ct *ConfigureBinding) standaloneCollection() cards.OptionCollection {
	if ct.cx.kind != bindOptions {
		return nil
	}
	doc := ct.cx.doc()
	if ds := staticDatasetForTarget(doc, ct.nodeID); ds != nil {
		return cards.SharedListOptions(ds)
	}
	if node := doc.FindByID(ct.nodeID); node != nil {
		return cards.LiteralOptions(node)
	}
	return nil
}

// setupStandaloneEditor hosts the Standalone card's manual-options editor for
// option targets (ComboBox and friends). Other bind kinds keep the legacy
// empty card, where Standalone is just "unbind". Edits persist data-only and
// re-lay-out the wizard content so the cell fits (see commitStandaloneEdit);
// structural edits additionally re-measure the dialog.
func (ct *ConfigureBinding) setupStandaloneEditor() {
	if ct.picker == nil {
		return
	}
	if coll := ct.standaloneCollection(); coll != nil {
		ct.picker.SetStandaloneCollection(coll, ct.commitStandaloneEdit, func() {
			if ct.cx.resize != nil {
				ct.cx.resize()
			}
		})
		return
	}
	ct.picker.SetStandaloneCollection(nil, nil, nil)
}

// standaloneOptions reports whether the wizard is an option target with no
// query dataset — Standalone manual options (literal or shared static list),
// where the Columns label pick has no fields and the Filter has no query.
func (ct *ConfigureBinding) standaloneOptions() bool {
	return ct.cx.kind == bindOptions && ct.dataset() == nil
}

// stepPresent reports whether the stepper currently shows the step labelled
// label. The rail prunes per target and per source, so callers address steps
// by label.
// Rail primitives (stepPresent, removeStepByLabel, stepInsertIndex,
// restoreStep) live in configure_binding.go.

// Target, SetTarget, targetForKind, kindForTarget live in
// configure_binding.go.

// The panel registry (bindPanelFor, shellServes, actionSignalsFor) and the
// template-panel builders live in configure_binding.go.

// newContainerPanel, newGraphPanel, bindTemplate, graphSourceColumns and
// graphWidgetHelpText live in configure_binding.go.

// stepPage, buildExtraStepPages, newExtraStepPage, mountBody, stepLive,
// applyRail, refreshSubtitles and stepSubtitle live in configure_binding.go.

// refreshOptionSteps lives in configure_binding.go.

// commitStandaloneEdit persists a Standalone manual-options edit and re-runs
// the wizard's layout at its current bounds so the renamed cell grows to fit.
// Option cells lay out at their natural width (see Tree.Layout), and a rename
// commits data-only by design (no wizard rebuild, no dialog re-measure), so
// without this the cell keeps its pre-rename width and a longer label clips
// past ~7 chars with nothing to repair it. Pure re-layout: the Tree reuses
// its cached cells, so widget identities — and focus — survive, unlike
// resize's Hide/Show cycle. Safe on the rename-commit path, including a
// blur-commit into the next row (single-line rows don't move vertically).
func (ct *ConfigureBinding) commitStandaloneEdit() {
	ct.commitDataOnly()
	if b := ct.Bounds(); b.W > 0 && b.H > 0 {
		ct.Layout(b)
	}
}

// applyAggFunc maps an aggregate-function pick (Count / Sum / Average) onto
// the dataset through the source panel, which owns the aggregate section.
func (ct *ConfigureBinding) applyAggFunc(idx int) {
	if ct.sourcePanel != nil {
		ct.sourcePanel.ApplyAggFunc(idx)
	}
}

// applyAggColumn stores the sum/avg reduce column through the source panel.
func (ct *ConfigureBinding) applyAggColumn(column string) {
	if ct.sourcePanel != nil {
		ct.sourcePanel.ApplyAggColumn(column)
	}
}

// rebuildAggregate refreshes the source panel: the aggregate section is a
// value sink's alone.
func (ct *ConfigureBinding) rebuildAggregate(ds *models.Dataset) {
	if ct.sourcePanel == nil {
		return
	}
	ct.sourcePanel.SetAggregate(ct.cx.kind == bindValue)
	ct.sourcePanel.SetDataset(ds)
}

// applyChoice maps a picker choice onto the widget's Dataset (shared with the
// container wizard — see applyDataSourceChoice), then commits.
func (ct *ConfigureBinding) applyChoice(ch DataSourceChoice) {
	// A stepper owns a record scope plus steps, never a dataset.
	if ct.bindTarget == TargetStepper {
		ct.applyStepperChoice(ch)
		return
	}
	existed := ct.dataset() != nil
	if applyDataSourceChoice(ct.cx.doc(), ct.nodeID, ch) {
		if ct.bindTarget == TargetCondition {
			// A new table resets the field list, so the Fields step opens
			// populated; the panel's Seed proposes every offered column.
			if ds := ct.dataset(); ds != nil {
				ds.Schema = nil
			}
		}
		if ct.bindTarget == TargetNotifications {
			// A fresh feed binding is live without a setting and opens
			// hiding dismissed rows; the locked card follows the new
			// source. Re-picks never re-seed an authored feed.
			ct.defaultNotificationsRefresh()
			if !existed {
				ct.seedNotificationsAudience()
			}
			ct.applySourceModes()
		}
		// A fresh source gets the target's proposed mapping (idempotent —
		// an authored one stays).
		ct.seedPanels()
		// A kind switch can reslice doc.Datasets (removing the query
		// dataset), invalidating the Standalone editor's dataset pointer —
		// re-resolve it before the commit rebuilds the editor's rows. It can
		// also strand or starve the Columns/Filter steps, so those follow.
		ct.setupStandaloneEditor()
		ct.refreshOptionSteps()
		ct.refreshHierarchyStep()
		ct.commit()
	}
}

// applySourceKind maps a legacy source-kind index onto the dataset. It exists
// for tests that drive the kind switch directly; production goes through
// applyChoice (the picker resolves the combos before emitting).
func (ct *ConfigureBinding) applySourceKind(kind int) {
	switch kind {
	case srcKindTable, srcKindStandalone, srcKindFunction:
		ct.applyChoice(ct.pickerChoiceForKind(kind))
	}
	// Any other index — including -1, "nothing selected" — changes nothing.
}

// pickerChoiceForKind rebuilds the choice a kind index implies from the
// picker's current combos — the seam applySourceKind tests exercise.
func (ct *ConfigureBinding) pickerChoiceForKind(kind int) DataSourceChoice {
	if ct.picker != nil {
		return ct.picker.choiceForKind(DataSourceKind(kind))
	}
	switch DataSourceKind(kind) {
	case DataSourceFunction:
		return DataSourceChoice{Kind: DataSourceFunction}
	case DataSourceTable:
		return DataSourceChoice{Kind: DataSourceTable}
	case DataSourceWorkflow:
		return DataSourceChoice{Kind: DataSourceWorkflow}
	}
	return DataSourceChoice{Kind: DataSourceStandalone}
}

// indexOfFuncSource returns the index of fs (by receiver + name) in list, or -1.
func indexOfFuncSource(list []models.FuncSource, fs models.FuncSource) int {
	for i, f := range list {
		if f == fs {
			return i
		}
	}
	return -1
}

// ---- Columns step -------------------------------------------------------

// pickedFields returns the fields currently bound, in authored order: the
// Columns list for a table target, the ItemBindings columns for a container.
func (ct *ConfigureBinding) pickedFields(ds *models.Dataset) []string {
	if ds == nil {
		return nil
	}
	if ct.cx.kind == bindItems {
		return ds.ItemFields()
	}
	return ds.Fields()
}

// rebuildColumns refills the Columns step: ONE list holding every field the
// current source offers. Included fields come first, in column order, each with
// its editable header and (where the target can persist them) a styling gear;
// the rest follow, tickable to include.
func (ct *ConfigureBinding) rebuildColumns(ds *models.Dataset) {
	if ct.colsTree == nil {
		return
	}
	ct.populateColumns(ds)
	ct.refreshAddComputedColumn()
	if ct.rowBehavior != nil {
		// Wizard edits change what the connector shows from outside it — an
		// added action column brings a new fanned heading and its seed wire.
		ct.rowBehavior.Refresh()
	}
}

// rowField resolves the field a Columns row carries: the rowFieldByNode entry
// when present, else the row's display label. "" when neither yields one.
func (ct *ConfigureBinding) rowField(node *inputs.TreeNode, label string) string {
	if node != nil && ct.rowFieldByNode != nil {
		if f, ok := ct.rowFieldByNode[node]; ok {
			return f
		}
	}
	return label
}

// fieldIncluded reports whether field is currently one of the target's columns
// — the state a row's tick shows, and what a double-click on the row inverts.
func (ct *ConfigureBinding) fieldIncluded(field string) bool {
	for _, r := range ct.columnRows(ct.dataset()) {
		if r.Field == field {
			return r.ColIdx >= 0
		}
	}
	return false
}

// Columns-step chrome text. The labels authored in configure_binding.glimmer.go
// (ColumnsPrompt / ColsHint / ColumnsHelp) read as the rows defaults; the
// wizard owns their live text, swapping in an option-target variant (a
// ComboBox picks one label field, not columns), a function-source variant
// (whose cell widgets are code-owned) and an empty-source variant that points
// back at the Source step.
const (
	columnsTitleDefault = "Bind fields · shape the columns"
	colsHintDefault     = "tick a field to use it · drag to reorder"
	columnsHelpDefault  = "Each column reads its cell from a field. The cell renders itself from the value's type — a bool is a checkbox, everything else a label. Row content lives here; the Tree's own look stays in the inspector."

	columnsTitleOptions = "Pick the option label"
	colsHintOptions     = "tick the field each option shows"
	columnsHelpOptions  = "Each row becomes one option showing this field. Pick one — picking another replaces it."
)

// columnRow is one row of the Columns list: the field the source offers, the
// label to show for it, and its position among the target's columns — or -1
// when the field isn't currently used.
type columnRow struct {
	Field  string
	Label  string
	ColIdx int
	// Action marks a column that renders a per-row Button instead of a field's
	// value. It has no Field and no schema type; its tick removes it, since a
	// field list has nothing to re-add it from.
	Action bool
	// Computed marks a column that renders a registry function's value
	// instead of a field's. Like Action it has no Field; unticking removes
	// it, since a field list has nothing to re-add it from.
	Computed bool
	// Badge is the short type chip the row shows (int / bool / enum / rel / …),
	// resolved here rather than in the view because a relation path's type lives
	// on the far side of the join, not in the bound table's schema.
	Badge string
	// Rel marks a relation group: the disclosure row for one foreign key,
	// carrying the joined table's fields as Children. It binds nothing itself —
	// it has no Field and no tick — so its own row is a caret and a label.
	Rel bool
	// Children are the joined fields offered under a relation group, each a
	// normal tickable row bound to a dotted path (assignee.name).
	Children []columnRow
}

// columnRows orders the Columns list: the target's columns first, in column
// order, then every remaining field the source offers. Both source kinds fold
// into the same shape — a function source's columns live on the target's
// authored Columns prop (the function owns the rows), a table source's on the
// dataset's field bindings.
//
// A foreign key contributes a relation group instead of a row of its own: the
// id it holds is not something a column should show, so what the list offers is
// the fields on the far side of the join (see relation_fields.go).
func (ct *ConfigureBinding) columnRows(ds *models.Dataset) []columnRow {
	if ds == nil {
		return nil
	}
	var rows []columnRow
	seen := map[string]bool{}
	add := func(field, label string, idx int) {
		if field == "" || seen[field] {
			return
		}
		seen[field] = true
		if label == "" {
			label = field
		}
		badge := ct.badgeFor(field)
		if idx >= 0 {
			// A used column the live schema no longer carries reads
			// "missing" — the load-time check (see columnBadge), so the
			// row offers its drop beside the kebab's re-point.
			badge = ct.columnBadge(field)
		}
		rows = append(rows, columnRow{Field: field, Label: label, ColIdx: idx, Badge: badge})
	}
	if ds.SourceFunc != nil {
		schema := ct.funcFieldSchema(ds)
		labels := map[string]string{}
		for _, c := range schema {
			labels[funcFieldKey(c)] = c.Name
		}
		maps := colMaps(ct.cx.doc().FindByID(ct.nodeID))
		for i := range maps {
			k := authoredColKey(maps, i)
			add(k, labels[k], i)
		}
		for _, c := range schema {
			k := funcFieldKey(c)
			add(k, labels[k], -1)
		}
		return rows
	}
	if ct.cx.kind == bindRows {
		// Walk the columns rather than the field names: an action column has no
		// field, so a field-keyed walk would drop it off the list entirely.
		node := ct.cx.doc().FindByID(ct.nodeID)
		maps := colMaps(node)
		for i, c := range ds.Columns {
			if c.Action != nil {
				rows = append(rows, columnRow{
					Label:  actionRowLabel(maps, i, c.Action),
					ColIdx: i,
					Action: true,
					Badge:  "action",
				})
				continue
			}
			if c.Func != nil {
				rows = append(rows, columnRow{
					Label:    funcCallLabel(*c.Func),
					ColIdx:   i,
					Computed: true,
					Badge:    "func",
				})
				continue
			}
			add(c.Field, c.Field, i)
		}
	} else {
		for i, f := range ct.pickedFields(ds) {
			add(f, f, i)
		}
	}
	return append(rows, ct.availableRows(seen, add)...)
}

// availableRows are the not-yet-used fields the current table offers, in schema
// order: its plain columns as rows, and each foreign key as a relation group
// holding the joined table's fields. Without the typed schema (offline, or a
// host that wires no columnsMeta) it degrades to the flat name list, which is
// all that is knowable then.
func (ct *ConfigureBinding) availableRows(seen map[string]bool, add func(field, label string, idx int)) []columnRow {
	cols := ct.tableColumns()
	if len(cols) == 0 {
		for _, f := range ct.cx.columnsFor(ct.currentTable()) {
			add(f, f, -1)
		}
		return nil
	}
	var groups []columnRow
	for _, sc := range cols {
		if sc.IsFK && sc.FKTable != "" {
			if g, ok := ct.relationGroup(sc, seen); ok {
				groups = append(groups, g)
			}
			continue
		}
		add(sc.Name, sc.Name, -1)
	}
	// Groups sort below the plain fields: they are a second click to open, and a
	// list is easier to scan when the one-click choices are contiguous.
	return groups
}

// relationGroup builds one foreign key's disclosure row — the joined fields not
// already used, each bound to its dotted path. A relation whose fields are all
// used (or that offers none) reports false: an empty group is a caret that
// opens onto nothing.
func (ct *ConfigureBinding) relationGroup(fk schemaColumn, seen map[string]bool) (columnRow, bool) {
	if ct.cx.columnsMeta == nil {
		return columnRow{}, false
	}
	g := columnRow{Label: relationshipName(fk.Name), ColIdx: -1, Rel: true, Badge: "rel"}
	for _, rc := range relationPathFields(ct.cx.columnsMeta(fk.FKTable)) {
		path := relationPath(fk.Name, rc.Name)
		if seen[path] {
			continue
		}
		seen[path] = true
		g.Children = append(g.Children, columnRow{
			Field:  path,
			Label:  rc.Name,
			ColIdx: -1,
			Badge:  typeBadge(rc),
		})
	}
	return g, len(g.Children) > 0
}

// tableColumns is the current table's typed schema, or nil when the host wires
// no columnsMeta (a function source, a test harness, an offline designer).
func (ct *ConfigureBinding) tableColumns() []schemaColumn {
	if ct.cx.columnsMeta == nil {
		return nil
	}
	return ct.cx.columnsMeta(ct.currentTable())
}

// badgeFor is the type chip a field's row shows. A relation path's type lives on
// the far side of the join, so it resolves through the foreign key its head
// names rather than through the bound table's own columns.
func (ct *ConfigureBinding) badgeFor(field string) string {
	cols := ct.tableColumns()
	if fk, tail, ok := splitRelationPath(field, cols); ok {
		for _, rc := range ct.cx.columnsMeta(fk.FKTable) {
			if rc.Name == tail {
				return typeBadge(rc)
			}
		}
		return ""
	}
	for _, c := range cols {
		if c.Name == field {
			return typeBadge(c)
		}
	}
	return ""
}

// actionRowLabel names an action column's row: its button label, else the
// authored column heading, else a generic stand-in so the row is never blank.
func actionRowLabel(maps []interface{}, i int, a *models.ColumnAction) string {
	if a != nil && a.Label != "" {
		return a.Label
	}
	if t := entryString(maps, i, "Title"); t != "" {
		return t
	}
	return "Action"
}

// setColumnsChrome sets the Columns pane's title, hint (above the grid) and
// help (below it). All three are authored labels the wizard rewrites per
// target kind — an option target picks one label field, not columns.
func (ct *ConfigureBinding) setColumnsChrome(hint, help string) {
	if ct.cx.kind == bindOptions {
		if lbl, ok := core.FindByID(ct, "ColumnsPrompt").(*inputs.Label); ok {
			lbl.SetText(columnsTitleOptions)
		}
	} else if lbl, ok := core.FindByID(ct, "ColumnsPrompt").(*inputs.Label); ok {
		lbl.SetText(columnsTitleDefault)
	}
	if lbl, ok := core.FindByID(ct, "ColsHint").(*inputs.Label); ok {
		lbl.SetText(hint)
	}
	if lbl, ok := core.FindByID(ct, "ColumnsHelp").(*inputs.Label); ok {
		lbl.SetText(help)
	}
}

// funcFieldSchema returns the function source's declared field menu (its
// <Source>Columns literal), or nil when the host wires no discovery / the source
// declares none.
func (ct *ConfigureBinding) funcFieldSchema(ds *models.Dataset) []funcColumn {
	if ct.cx.funcColumns == nil || ds.SourceFunc == nil {
		return nil
	}
	return ct.cx.funcColumns(ds.SourceFunc.Recv, ds.SourceFunc.Name)
}

// funcFieldKey is a schema entry's wizard identity: its Field when the
// source is field-keyed, else its display Name. Positional sources (columns
// declared with Titles only — the pre-Record FieldsSource shape) still get
// draggable, orderable columns this way; a keyless entry must never produce
// an empty drag payload (that reads as "drag silently does nothing").
func funcFieldKey(c funcColumn) string {
	if c.Field != "" {
		return c.Field
	}
	return c.Name
}

// authoredColKey is an authored column map's wizard identity — its Field
// when bound field-keyed, else its Title (the shape addFuncColumnAt writes
// for a keyless schema entry).
func authoredColKey(maps []interface{}, i int) string {
	if f := entryString(maps, i, "Field"); f != "" {
		return f
	}
	return entryString(maps, i, "Title")
}

// funcColumnFor returns the function source's declared schema entry whose
// wizard identity (Field-else-Name) matches key.
func (ct *ConfigureBinding) funcColumnFor(ds *models.Dataset, key string) (funcColumn, bool) {
	for _, c := range ct.funcFieldSchema(ds) {
		if funcFieldKey(c) == key {
			return c, true
		}
	}
	return funcColumn{}, false
}

// addFuncColumnAt inserts the column identified by key into the function-
// source target's Columns prop at idx, seeding the header from the declared
// schema. Field is stored only when the schema declares one — a keyless
// (positional) entry authors a Title-only column so the target keeps rendering
// that column positionally. The cell widget is derived from the value's type at
// render time, so no cell type is stored. A no-op when already a column.
func (ct *ConfigureBinding) addFuncColumnAt(key string, idx int) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	for i := range maps {
		if authoredColKey(maps, i) == key {
			return // already a column
		}
	}
	col := map[string]interface{}{"Title": humanizeField(key)}
	if c, ok := ct.funcColumnFor(ct.dataset(), key); ok {
		if c.Field != "" {
			col["Field"] = c.Field
		}
		if c.Name != "" {
			col["Title"] = c.Name
		}
	} else {
		col["Field"] = key
	}
	if idx < 0 || idx > len(maps) {
		idx = len(maps)
	}
	maps = append(maps, nil)
	copy(maps[idx+1:], maps[idx:])
	maps[idx] = col
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	ct.commit()
}

// removeFuncColumn drops the column identified by key from the function-
// source target's Columns prop.
func (ct *ConfigureBinding) removeFuncColumn(key string) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	for i := range maps {
		if authoredColKey(maps, i) == key {
			node.Props["Columns"] = append(maps[:i], maps[i+1:]...)
			ct.commit()
			return
		}
	}
}

// reorderFuncColumns permutes the function-source target's Columns prop. The
// function owns the rows, so (unlike reorderColumns) there is no dataset binding
// to permute alongside.
func (ct *ConfigureBinding) reorderFuncColumns(from, to int) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	if from < 0 || from >= len(maps) || to < 0 || to >= len(maps) || from == to {
		return
	}
	m := maps[from]
	maps = append(maps[:from], maps[from+1:]...)
	node.Props["Columns"] = append(maps[:to], append([]interface{}{m}, maps[to:]...)...)
	ct.commit()
}

// addActionColumn appends an unbound action column — a per-row Button. It
// starts as a row-delete, the one kind that needs no further wiring to be
// valid, so the column works the moment it is added and the gear only has to
// refine it.
func (ct *ConfigureBinding) addActionColumn() {
	ds := ct.dataset()
	node := ct.cx.doc().FindByID(ct.nodeID)
	if ds == nil || node == nil {
		return
	}
	ds.Columns = append(ds.Columns, models.ColumnBinding{
		Action: &models.ColumnAction{Label: "Delete", Icon: theme.IconDelete},
	})
	maps := colMaps(node)
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = append(maps, map[string]interface{}{"Title": "Delete"})
	// The column renders the button; what a click DOES is a cased RowAction
	// wire like every other handler on the page. Delete-the-row is the seed
	// behaviour, retargetable from the Behaviour step / Connect tab.
	doc := ct.cx.doc()
	doc.Wires = append(doc.Wires, models.Wire{
		SenderID: ct.nodeID, SenderType: node.Type,
		SignalName: "RowAction", SignalParamType: "RowActionEvent",
		ReceiverID: ct.nodeID, ReceiverType: node.Type,
		Method: "DeleteRow",
		Args:   []models.Arg{{Type: "RowActivated", FromSignal: true}},
		Case:   strconv.Itoa(len(ds.Columns) - 1),
	})
	ct.commit()
}

// remapActionWireCases renumbers the cased RowAction wires bound to the
// wizard's target after a column mutation changes column indexes. remap maps
// an old column index to its new one; keep=false drops the wire (its column
// was removed — the behaviour dies with the button that fired it). Wires on
// other senders, other signals, or with a non-numeric Case pass through
// untouched. Without this, moving a column silently re-points its button's
// behaviour at whichever column inherited the index.
func (ct *ConfigureBinding) remapActionWireCases(remap func(int) (int, bool)) {
	doc := ct.cx.doc()
	kept := doc.Wires[:0]
	for _, w := range doc.Wires {
		if w.SenderID != ct.nodeID || w.SignalName != "RowAction" || w.Case == "" {
			kept = append(kept, w)
			continue
		}
		old, err := strconv.Atoi(w.Case)
		if err != nil {
			kept = append(kept, w)
			continue
		}
		idx, keep := remap(old)
		if !keep {
			continue
		}
		w.Case = strconv.Itoa(idx)
		kept = append(kept, w)
	}
	doc.Wires = kept
}

// remapAfterColumnRemoval is the remap for dropping the column at idx: its
// own wires die, higher columns shift down one.
func remapAfterColumnRemoval(idx int) func(int) (int, bool) {
	return func(o int) (int, bool) {
		switch {
		case o == idx:
			return 0, false
		case o > idx:
			return o - 1, true
		}
		return o, true
	}
}

// removeColumnAt drops the column at idx from both the dataset and the
// index-aligned authored Columns prop — the unpick path for an action column,
// which has no field to toggle off.
func (ct *ConfigureBinding) removeColumnAt(idx int) {
	ds := ct.dataset()
	if ds == nil || idx < 0 || idx >= len(ds.Columns) {
		return
	}
	ds.Columns = append(ds.Columns[:idx], ds.Columns[idx+1:]...)
	if node := ct.cx.doc().FindByID(ct.nodeID); node != nil {
		if maps := colMaps(node); idx < len(maps) {
			node.Props["Columns"] = append(maps[:idx], maps[idx+1:]...)
		}
	}
	ct.remapActionWireCases(remapAfterColumnRemoval(idx))
	ct.commit()
}

// openColumnAction opens the popover that configures an action column's
// button — its label and icon, the presentation half. What the click DOES is a
// cased RowAction wire, authored on the Behaviour step alongside the
// row click/double-click handlers, so the popover carries no behaviour
// controls. Both inputs write straight through to the column's
// models.ColumnAction; dismissing rebuilds so the row's label catches up with
// the button's.
func (ct *ConfigureBinding) openColumnAction(col int, anchor core.Widget) {
	if ct.displayPopover != nil {
		ct.displayPopover.Dismiss()
		ct.displayPopover = nil
	}
	ds := ct.dataset()
	if ds == nil || col < 0 || col >= len(ds.Columns) || ds.Columns[col].Action == nil {
		return
	}
	act := ds.Columns[col].Action
	tk := theme.Active().Tokens

	form := NewColumnActionForm()

	label := core.FindByID(form, "colaction-label").(*inputs.TextInput)
	label.SetLabel("Button label")
	label.SetText(act.Label)
	label.SubscribeChanged(func(s string) { act.Label = s; ct.commitDataOnly() })

	icon := core.FindByID(form, "colaction-icon").(*inputs.TextInput)
	icon.SetLabel("Icon")
	icon.SetText(act.Icon)
	icon.SubscribeChanged(func(s string) { act.Icon = s; ct.commitDataOnly() })

	pop := inputs.NewPopover("colaction-pop", anchor, form)
	pop.Fixed = true
	pop.MinWidth = tk.Space(65)

	pop.SetOnDismiss(func() {
		ct.displayPopover = nil
		ct.commit() // the row's label mirrors the button's — refresh it
	})
	ct.displayPopover = pop
	pop.Show()
	pop.Layout(render.Rect{})
}

// openColumnFunc opens the popover that configures a computed column —
// which registry function fills its cells and which columns feed each
// arg. Writes straight through to the column's models.FuncCall, the same
// immediacy as the action popover's label/icon writes; dismissing rebuilds
// so the row's label catches up with the function.
func (ct *ConfigureBinding) openColumnFunc(col int, anchor core.Widget) {
	if ct.displayPopover != nil {
		ct.displayPopover.Dismiss()
		ct.displayPopover = nil
	}
	ds := ct.dataset()
	if ds == nil || col < 0 || col >= len(ds.Columns) || ds.Columns[col].Func == nil {
		return
	}
	tk := theme.Active().Tokens

	form := NewColumnFuncForm()

	defs := datasetio.MatchingFuncs("string")
	labels := make([]string, len(defs))
	selected := -1
	for i, def := range defs {
		labels[i] = def.Name
		if def.Name == ds.Columns[col].Func.Func {
			selected = i
		}
	}
	// A stored call nothing offers (withdrawn function) stays selectable so
	// it is never silently dropped — picking anything else replaces it.
	if selected < 0 && ds.Columns[col].Func.Func != "" {
		labels = append(labels, ds.Columns[col].Func.Func)
		selected = len(labels) - 1
	}
	fnCombo := core.FindByID(form, "colfunc-fn").(*inputs.ComboBox)
	fnCombo.SetOptions(labels)
	fnCombo.Selected = selected

	argsBox := core.FindByID(form, "colfunc-args").(*inputs.Container)

	note := core.FindByID(form, "colfunc-note").(*inputs.Label)

	rebuildArgs := func() {
		argsBox.SetSource(nil, nil)
		name := ""
		if fnCombo.Selected >= 0 && fnCombo.Selected < len(defs) {
			name = defs[fnCombo.Selected].Name
		} else if fnCombo.Selected == len(defs) {
			note.SetText("Stored function — pick an offered one to rebind its args.")
			return
		}
		var def *datasetio.FuncDef
		for i := range defs {
			if defs[i].Name == name {
				def = &defs[i]
				break
			}
		}
		if def == nil {
			return
		}
		call := ct.columnFuncCall(ds, col)
		tableCols := ct.tableColumns()
		args := data.NewStrings(def.Args...)
		next := 0
		argsBox.SetSource(data.NewStringsRows(args), func() (core.Widget, func(data.Row)) {
			i := next
			next++
			if i >= len(def.Args) {
				return nil, nil
			}
			at := def.Args[i]
			row := NewColumnFuncArgRow(fmt.Sprintf("colfunc-argrow%d", i))
			row.Name().SetText(at)
			opts := []string{}
			for _, sc := range tableCols {
				if sc.Name != "" && columnMatchesInput(sc.Base, at) {
					opts = append(opts, sc.Name)
				}
			}
			row.Pick().SetOptions(opts)
			current := ""
			if call != nil && i < len(call.Args) {
				current = call.Args[i]
			}
			for j, o := range opts {
				if o == current {
					row.Pick().Selected = j
					break
				}
			}
			ai := i
			row.Pick().SubscribeChanged(func(ev inputs.ComboChangeEvent) {
				ct.setColumnFuncArg(col, ai, ev.Value)
			})
			return row, func(data.Row) {}
		})
		note.SetText("")
	}
	fnCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if ev.Index < 0 || ev.Index >= len(defs) {
			return
		}
		ct.setColumnFunc(col, defs[ev.Index].Name)
		rebuildArgs()
	})
	rebuildArgs()

	pop := inputs.NewPopover("colfunc-pop", anchor, form)
	pop.Fixed = true
	pop.MinWidth = tk.Space(65)

	pop.SetOnDismiss(func() {
		ct.displayPopover = nil
		ct.commit() // the row's label mirrors the function — refresh it
	})
	ct.displayPopover = pop
	pop.Show()
	pop.Layout(render.Rect{})
}

// columnFuncCall returns a copy of the column's stored call, or nil.
func (ct *ConfigureBinding) columnFuncCall(ds *models.Dataset, col int) *models.FuncCall {
	if ds == nil || col < 0 || col >= len(ds.Columns) || ds.Columns[col].Func == nil {
		return nil
	}
	call := *ds.Columns[col].Func
	call.Args = append([]string(nil), call.Args...)
	return &call
}

// setColumnFunc rebinds a computed column to a registry function, seeding
// args from the first type-matching table columns. Refuses (and reports)
// when the source cannot feed an arg — no half calls.
func (ct *ConfigureBinding) setColumnFunc(col int, name string) {
	ds := ct.dataset()
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return
	}
	var def *datasetio.FuncDef
	for _, d := range datasetio.MatchingFuncs("string") {
		if d.Name == name {
			d := d
			def = &d
			break
		}
	}
	if def == nil {
		return
	}
	tableCols := ct.tableColumns()
	args := make([]string, 0, len(def.Args))
	for _, at := range def.Args {
		found := false
		for _, sc := range tableCols {
			if sc.Name == "" || indexOfString(args, sc.Name) >= 0 {
				continue
			}
			if columnMatchesInput(sc.Base, at) {
				args = append(args, sc.Name)
				found = true
				break
			}
		}
		if !found {
			return
		}
	}
	ds.Columns[col].Func = &models.FuncCall{Func: name, Args: args}
	ct.commitDataOnly()
}

// setColumnFuncArg re-points one arg of a computed column's call at a
// table column of a matching type. Unknown columns and type mismatches
// refuse — the call the emitter validates is the call the popover wrote.
func (ct *ConfigureBinding) setColumnFuncArg(col, argIdx int, column string) {
	ds := ct.dataset()
	if ds == nil || col < 0 || col >= len(ds.Columns) || ds.Columns[col].Func == nil {
		return
	}
	call := ds.Columns[col].Func
	if argIdx < 0 || argIdx >= len(call.Args) {
		return
	}
	var def *datasetio.FuncDef
	for _, d := range datasetio.MatchingFuncs("string") {
		if d.Name == call.Func {
			d := d
			def = &d
			break
		}
	}
	if def == nil || argIdx >= len(def.Args) {
		return
	}
	match := false
	for _, sc := range ct.tableColumns() {
		if sc.Name == column && columnMatchesInput(sc.Base, def.Args[argIdx]) {
			match = true
			break
		}
	}
	if !match {
		return
	}
	call.Args[argIdx] = column
	ct.commitDataOnly()
}

// addComputedColumn appends a computed column seeded with the first
// registry string function the source can feed — the addActionColumn
// convention (seed what works immediately, refine through the gear).
// Functions reading columns are preferred over nullary ones: a computed
// column that reads nothing is a constant wearing a function's clothes.
// No seedable function means no column; the Add button hides itself in
// that case (see wireAddComputedColumn), so there is no dead control to
// explain.
func (ct *ConfigureBinding) addComputedColumn() {
	ds := ct.dataset()
	node := ct.cx.doc().FindByID(ct.nodeID)
	if ds == nil || node == nil {
		return
	}
	if call := ct.seedComputedCall(true); call != nil {
		ct.appendComputedColumn(ds, node, call)
		return
	}
	if call := ct.seedComputedCall(false); call != nil {
		ct.appendComputedColumn(ds, node, call)
	}
}

// seedComputedCall resolves the first seedable registry string function:
// with needArgs, only functions reading at least one column; otherwise
// any seedable function including nullary ones. Nil when nothing seeds.
func (ct *ConfigureBinding) seedComputedCall(needArgs bool) *models.FuncCall {
	tableCols := ct.tableColumns()
	for _, def := range datasetio.MatchingFuncs("string") {
		if needArgs && len(def.Args) == 0 {
			continue
		}
		args := make([]string, 0, len(def.Args))
		ok := true
		for _, at := range def.Args {
			found := false
			for _, sc := range tableCols {
				if sc.Name == "" || indexOfString(args, sc.Name) >= 0 {
					continue
				}
				if columnMatchesInput(sc.Base, at) {
					args = append(args, sc.Name)
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		return &models.FuncCall{Func: def.Name, Args: args}
	}
	return nil
}

// appendComputedColumn stores the seeded call with its header entry and
// commits — the shared tail of every successful seeding.
func (ct *ConfigureBinding) appendComputedColumn(ds *models.Dataset, node *models.NodeJSON, call *models.FuncCall) {
	ds.Columns = append(ds.Columns, models.ColumnBinding{Func: call})
	maps := colMaps(node)
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = append(maps, map[string]interface{}{"Title": funcCallLabel(*ds.Columns[len(ds.Columns)-1].Func)})
	ct.commit()
}

// wireAddComputedColumn places the "Add computed column" button beside the
// action-column one and keeps it honest: visible only while a seedable
// string function exists. Called from wire(); refreshed on every rebuild.
// The button joins the Columns step container right after AddActionCol —
// resolved by id, not by parent walk: container children parent to the
// inner BaseWidget, so Parent() never yields the *inputs.Container.
func (ct *ConfigureBinding) wireAddComputedColumn() {
	step, _ := ct.columnsBody.(*inputs.Container)
	if step == nil {
		return
	}
	if btn, ok := core.FindByID(ct, "AddComputedCol").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { ct.addComputedColumn() })
	}
	ct.refreshAddComputedColumn()
}

// refreshAddComputedColumn hides the Add button when no string function is
// seedable from the current source — a control that cannot work must not
// invite clicking.
func (ct *ConfigureBinding) refreshAddComputedColumn() {
	btn, _ := core.FindByID(ct, "AddComputedCol").(*inputs.Button)
	if btn == nil {
		return
	}
	// An option list labels each option from one field — a computed column
	// carries no field, so the button would author an empty label. Rows only.
	if ct.cx.kind == bindOptions {
		btn.Base().SetVisible(false)
		return
	}
	tableCols := ct.tableColumns()
	seedable := false
	for _, def := range datasetio.MatchingFuncs("string") {
		taken := []string{}
		ok := true
		for _, at := range def.Args {
			found := false
			for _, sc := range tableCols {
				if sc.Name == "" || indexOfString(taken, sc.Name) >= 0 {
					continue
				}
				if columnMatchesInput(sc.Base, at) {
					taken = append(taken, sc.Name)
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if ok {
			seedable = true
			break
		}
	}
	btn.Base().SetVisible(seedable)
}

// badgeGap is the breathing room around a type badge: the chip's own
// border-to-text inset, so the space outside the pill reads the same as the
// space inside it.
func badgeGap() int { return theme.Active().Tokens.Space(2) }

// setBadgeRowMetrics gives every row the same margin on every side that a type
// badge has inside itself. Both axes come from the one spacing token, so the
// pill is inset from its row exactly as its text is inset from its own border.
//
// The rows carry no widgets to measure any more — the tick, the badge and the
// header editor are declared column forms, not built cells — so there is no
// per-row height to unify: every row takes the Tree's one row height, the
// rhythm the measuring used to produce.
func (ct *ConfigureBinding) setBadgeRowMetrics(tree *inputs.Tree) {
	pad := badgeGap()
	tree.CellPad = pad
	tree.RowHeightFn = nil
}

// captureRelExpansion records which relation groups are open before the rows
// are rebuilt. Every commit re-runs populateColumns with fresh nodes, so
// without this a tick inside a group would snap that group shut under the
// pointer.
func (ct *ConfigureBinding) captureRelExpansion() {
	if ct.relExpanded == nil {
		ct.relExpanded = map[string]bool{}
	}
	if ct.colsTree == nil || ct.colsTree.Root() == nil {
		return
	}
	for _, n := range ct.colsTree.Root().Children {
		if name := ct.relNodeName[n]; name != "" {
			ct.relExpanded[name] = n.Expanded
		}
	}
}

// populateColumns fills Tree8 — the whole Columns step — with one row per field
// the source offers: a tick for whether it is used, its name, its type, and, for
// a target that persists per-column display props, an editable header and a
// styling gear. Used fields sort to the top in column order and are the only
// rows that reorder; the rest follow. One list for every source and target kind,
// so the step behaves the same way everywhere.
//
// A foreign key appears as a collapsed relation group holding the joined
// table's fields (see columnRows). Groups sit below the plain fields and never
// among the used run, so the reorder index math stays a walk over top-level
// rows.
func (ct *ConfigureBinding) populateColumns(ds *models.Dataset) {
	ct.captureRelExpansion()
	ct.colRowIndex = map[*inputs.TreeNode]int{}
	ct.rowFieldByNode = map[*inputs.TreeNode]string{}
	ct.relNodeName = map[*inputs.TreeNode]string{}
	ct.colGear = map[*inputs.TreeNode]func(anchor core.Widget){}
	ct.colRemovable = map[*inputs.TreeNode]bool{}
	ct.colGearCol = -1
	ct.includedRows = 0
	ct.colsTree.HideRoot = true

	// An action column lives on the authored Columns prop of a rows target, so
	// it is offered only where one exists to write to — never for a container /
	// option target, and never for a fence block whose body can't persist it.
	if ct.addActionCol != nil {
		node := ct.cx.doc().FindByID(ct.nodeID)
		ct.addActionCol.SetVisible(ds != nil && node != nil && ct.cx.kind == bindRows && !ct.cx.fenceTable)
	}

	rows := ct.columnRows(ds)
	if len(rows) == 0 {
		ct.setColumnsChrome("", ct.emptyColumnsHelp(ds))
		ct.colsTree.SuppressHierarchy = true
		ct.colsTree.RowReorder = inputs.RowReorderOff
		ct.colsTree.RowDragAlways = false
		ct.colsTree.SetColumns([]inputs.TreeColumn{{Title: "Field", Sizing: inputs.ColumnContent, Field: "label"}})
		ct.colsTree.SetRoot(&inputs.TreeNode{Expanded: true})
		return
	}
	// The list is a flat grid unless a foreign key put a relation group in it —
	// only then is a caret worth the width it costs in column 0.
	groups := false
	for _, r := range rows {
		if r.Rel {
			groups = true
			break
		}
	}
	ct.colsTree.SuppressHierarchy = !groups

	// What the target can carry decides which controls a row shows. A header and
	// the display gear both write the authored Columns prop, which only a rows
	// target has — and a fence block's body persists neither, so they are absent
	// there rather than shown inert. A function source's fields carry no schema
	// type, so the type column goes with them.
	node := ct.cx.doc().FindByID(ct.nodeID)
	isFunc := ds != nil && ds.SourceFunc != nil
	showType := !isFunc
	showHeader := ct.cx.kind == bindRows && !ct.cx.fenceTable && node != nil
	showGear := showHeader
	if showHeader && !isFunc {
		ct.alignColMaps(ds, node)
	}
	maps := colMaps(node)

	tk := theme.Active().Tokens
	// Field is ColumnAuto: a field name is the content the user reads here, so it
	// takes its own measured width AND every pixel the other columns don't need
	// — "createdAt" was clipping to "createdA" in a list wide enough to hold it.
	// Type shrink-wraps its widest badge; Header is Auto alongside Field so the
	// two share the surplus evenly.
	// The control columns are ColumnContent — they shrink-wrap their widget
	// rather than take a guessed width: a column pinned narrower than its
	// content plus cell padding is dropped from layout entirely, so the control
	// silently never appears.
	// Column 0 needs no hand-set floor for its lead — the reorder grip, the
	// caret and one indent step per level are the Tree's own reservation, and it
	// now folds them into the column's width itself.
	cols := []inputs.TreeColumn{
		{Title: "", Sizing: inputs.ColumnContent, Align: inputs.ColumnAlignCenter, Field: "used", Editor: inputs.CellEditor{Kind: inputs.EditBool}},
		{Title: "Field", MinWidth: tk.Space(24), Field: "label"},
	}
	if showType {
		// ColumnContent shrink-wraps the widest chip, which is narrower than the
		// column's own heading plus the caret slot the header band reserves —
		// floor it wide enough that "Type" isn't clipped.
		cols = append(cols, inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnContent, MinWidth: tk.Space(18), Align: inputs.ColumnAlignCenter, Field: "badge", ValueStyle: inputs.ValueStyleChip})
	}
	if showHeader {
		cols = append(cols, inputs.TreeColumn{Title: "Header", Field: "title", Editor: inputs.CellEditor{Kind: inputs.EditText}})
	}
	if showGear {
		ct.colGearCol = len(cols)
		cols = append(cols, inputs.TreeColumn{Title: "", Sizing: inputs.ColumnContent, MinWidth: tk.Space(10), Align: inputs.ColumnAlignCenter, CellTemplate: &inputs.CellTemplate{
			Widget:  "Button",
			Variant: "Icon",
			Set:     map[string]string{"IconName": theme.IconSettings, "Tooltip": "Column settings"},
			Props:   map[string]string{"Visible": "hasGear"},
		}})
	}
	ct.colsTree.SetColumns(cols)

	rowNode := func(r columnRow) *inputs.TreeNode {
		field, idx := r.Field, r.ColIdx
		// The row is a record, not a bundle of built cells: the tick, the type
		// badge and the header editor are the column's declared form (Field,
		// Editor, ValueStyle), and the gear is the gear column's CellTemplate.
		rec := map[string]any{"label": r.Label}
		if !r.Rel {
			// A relation group binds nothing — it is the caret onto the joined
			// table's fields — so it carries no tick to leave inert.
			rec["used"] = idx >= 0
		}
		if showType && r.Badge != "" {
			rec["badge"] = r.Badge
		}
		if showHeader && idx >= 0 {
			rec["title"] = entryString(maps, idx, "Title")
		}
		var hasGear bool
		if showGear {
			hasGear = r.Action || r.Computed || idx >= 0
			rec["hasGear"] = hasGear
		}
		n := &inputs.TreeNode{Label: r.Label, Record: rec}
		if hasGear {
			switch {
			case r.Action:
				ct.colGear[n] = func(a core.Widget) { ct.openColumnAction(idx, a) }
			case r.Computed:
				ct.colGear[n] = func(a core.Widget) { ct.openColumnFunc(idx, a) }
			case idx >= 0:
				ct.colGear[n] = func(a core.Widget) { ct.openColumnDisplay(idx, field, a) }
			}
		}
		if r.Action || r.Computed {
			// Neither is a schema field, so there is nothing to
			// re-tick it from — unticking drops the column outright.
			ct.colRemovable[n] = true
		}
		if r.Rel {
			// The Tree renders node.Label itself for a row whose column-0 cell is
			// nil, which would print the relation's name a second time outside the
			// Field column. It also has to stay out of rowField: a drag reads that
			// to decide which field to include, and a relation name is not one.
			n.Label = ""
			ct.relNodeName[n] = r.Label
		}
		ct.rowFieldByNode[n] = field
		if idx >= 0 {
			ct.colRowIndex[n] = idx
			ct.includedRows++
		}
		return n
	}

	var kids []*inputs.TreeNode
	for _, r := range rows {
		n := rowNode(r)
		if r.Rel {
			n.Expanded = ct.relExpanded[r.Label]
			for _, c := range r.Children {
				n.Children = append(n.Children, rowNode(c))
			}
		}
		kids = append(kids, n)
	}
	ct.setBadgeRowMetrics(ct.colsTree)
	ct.colsTree.SetRoot(&inputs.TreeNode{Expanded: true, Children: kids})

	// Only a run of two or more used fields has an order to change; below that
	// the grips would be a dead affordance.
	if ct.includedRows > 1 {
		ct.colsTree.RowReorder = inputs.RowReorderFlat
		ct.colsTree.RowDragAlways = true
	} else {
		ct.colsTree.RowReorder = inputs.RowReorderOff
		ct.colsTree.RowDragAlways = false
	}
	if ct.cx.kind == bindOptions {
		ct.setColumnsChrome(colsHintOptions, ct.columnsHelp(ds))
	} else {
		ct.setColumnsChrome(colsHintDefault, ct.columnsHelp(ds))
	}
}

// onColumnCellEdited applies the Columns list's in-cell edits: the tick
// (field "used") includes a field or drops an action/computed column, and the
// header editor (field "title") renames its column. Both arrive once here —
// the Tree publishes DesignerCellEdited when an editor commits.
func (ct *ConfigureBinding) onColumnCellEdited(ev inputs.DesignerCellEditedEvent) {
	if ct.colsTree == nil {
		return
	}
	cols := ct.colsTree.Columns()
	if ev.Col < 0 || ev.Col >= len(cols) {
		return
	}
	switch cols[ev.Col].Field {
	case "used":
		on := ev.Text == "true"
		if ct.colRemovable[ev.Node] {
			if idx, ok := ct.colRowIndex[ev.Node]; ok && !on {
				ct.removeColumnAt(idx)
			}
		} else if f := ct.rowField(ev.Node, ev.Node.Label); f != "" {
			ct.toggleField(f, on)
		}
	case "title":
		if idx, ok := ct.colRowIndex[ev.Node]; ok {
			ct.setColumnProp(idx, "Title", ev.Text)
		} else {
			// A header on an unused field has no column to write: put the
			// empty value back.
			delete(ev.Node.Record, "title")
			ct.colsTree.Refresh()
		}
	}
}

// onColumnRowAction routes a gear click to its row's opener. The Tree
// publishes RowAction when the gear column's CellTemplate button fires,
// carrying the clicked button as Cell — the popover's anchor.
func (ct *ConfigureBinding) onColumnRowAction(ev inputs.RowActionEvent) {
	if ev.Col != ct.colGearCol || ev.Cell == nil {
		return
	}
	if open := ct.colGear[ev.Row.Node]; open != nil {
		open(ev.Cell)
	}
}

// columnsHelp is the caption under the Columns list: the option-target
// variant names the label pick, the function-source variant names the
// function that owns the rows, since its cell widgets are code-owned rather
// than chosen here.
func (ct *ConfigureBinding) columnsHelp(ds *models.Dataset) string {
	if ct.cx.kind == bindOptions {
		if ds != nil && ds.SourceFunc != nil {
			return ds.SourceFunc.Name + "() supplies the rows; tick the field each option shows."
		}
		return columnsHelpOptions
	}
	if ds != nil && ds.SourceFunc != nil {
		return ds.SourceFunc.Name + "() supplies the rows; each column reads its cell from that field. The header is yours to set."
	}
	return columnsHelpDefault
}

// emptyColumnsHelp explains an empty field list: no source picked yet, or a
// source whose fields aren't reachable. The option-target variant promises a
// label pick, not columns.
func (ct *ConfigureBinding) emptyColumnsHelp(ds *models.Dataset) string {
	table := ct.currentTable()
	switch {
	case ds == nil || (table == "" && ds.SourceFunc == nil):
		if ct.cx.kind == bindOptions {
			return "Pick a source in the Source step — its fields appear here to label the options."
		}
		return "Pick a source in the Source step — its fields appear here to use as columns."
	case ds.SourceFunc != nil:
		return ds.SourceFunc.Name + "() builds each row in code and declares no field menu — nothing to pick here."
	default:
		return fmt.Sprintf("No fields found for %q. Fields load from the omni server (or a local schema) — check the connection.", table)
	}
}

// toggleField binds or unbinds one schema field for the target.
func (ct *ConfigureBinding) toggleField(field string, on bool) {
	ds := ct.dataset()
	if ds == nil {
		return
	}
	// A function source's columns live only on the target's Columns prop (the
	// function owns the rows) — add/remove there, no dataset ColumnBinding.
	if ds.SourceFunc != nil {
		if on {
			ct.addFuncColumnAt(field, len(colMaps(ct.cx.doc().FindByID(ct.nodeID))))
		} else {
			ct.removeFuncColumn(field)
		}
		return
	}
	switch ct.cx.kind {
	case bindItems:
		if on {
			widgetIDs, _ := ct.cx.template()
			if len(widgetIDs) == 0 {
				return
			}
			// The Template panel seeds the first mapping on Configure — a
			// tick on the same pair keeps it, never duplicates it.
			for _, b := range ds.ItemBindings {
				if b.Target == widgetIDs[0] && b.Column == field {
					return
				}
			}
			prop := ""
			if node := ct.cx.doc().FindByID(widgetIDs[0]); node != nil {
				prop = primaryProperty(node.Type)
			}
			ds.ItemBindings = append(ds.ItemBindings, models.RecordFieldBinding{Target: widgetIDs[0], Column: field, Field: prop})
		} else {
			kept := ds.ItemBindings[:0]
			for _, b := range ds.ItemBindings {
				if b.Column != field {
					kept = append(kept, b)
				}
			}
			ds.ItemBindings = kept
		}
	case bindOptions:
		// A ComboBox has exactly one option-label field — picking one replaces
		// any prior choice.
		if on {
			ds.Columns = []models.ColumnBinding{{Field: field}}
		} else {
			ds.Columns = nil
		}
	default: // bindRows
		if on {
			ct.addTreeColumn(ds, field)
		} else {
			ct.removeTreeColumn(ds, field)
		}
	}
	ct.commit()
}

// filterSourceFor resolves a bound field's value-picker source from the host's
// typed schema — enum values, or an FK relation (workflowStates included) — or
// nil for a plain column. It is the same classifier the canvas kebab
// (setColumnField) applies, lifted so the wizard's add paths seed it too:
// without it a wizard-added enum / relation / workflow-state column stays plain
// text, so its filter funnel and its in-cell dropdown (columnDropdownKind) never
// light up. A column added and then persisted keeps it via the datasetio
// round-trip.
func (ct *ConfigureBinding) filterSourceFor(field string) *models.ColumnFilterSource {
	// A relation path is the case that most needs one: the column displays
	// "assignee.name" but everything downstream — the funnel predicate, the
	// dropdown's committed value, the extra FK selection the query needs — keys
	// off the foreign key on this side of the join.
	if fk, tail, ok := splitRelationPath(field, ct.tableColumns()); ok {
		return relationSource(fk, tail, ct.relatedColumns(fk))
	}
	if col, ok := ct.schemaColumnFor(field); ok {
		return columnFilterSource(col, ct.relatedColumns(col))
	}
	return nil
}

// relatedColumns is the typed schema of a foreign key's target table, or nil
// when the column is not an FK / the host wires no columnsMeta.
func (ct *ConfigureBinding) relatedColumns(col schemaColumn) []schemaColumn {
	if col.FKTable == "" || ct.cx.columnsMeta == nil {
		return nil
	}
	return ct.cx.columnsMeta(col.FKTable)
}

// addTreeColumn appends a column bound to field and grows the target widget's
// authored Columns prop to cover it (a default header seeded from the field).
// Including a field already used is a no-op, not a second column.
func (ct *ConfigureBinding) addTreeColumn(ds *models.Dataset, field string) {
	for _, c := range ds.Columns {
		if c.Field == field {
			return
		}
	}
	ds.Columns = append(ds.Columns, models.ColumnBinding{Field: field, FilterSource: ct.filterSourceFor(field)})
	if node := ct.cx.doc().FindByID(ct.nodeID); node != nil {
		ct.alignColMaps(ds, node)
	}
}

// removeTreeColumn drops the column bound to field from both the dataset and
// the index-aligned authored Columns prop.
func (ct *ConfigureBinding) removeTreeColumn(ds *models.Dataset, field string) {
	idx := -1
	for i, c := range ds.Columns {
		if c.Field == field {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	ds.Columns = append(ds.Columns[:idx], ds.Columns[idx+1:]...)
	if node := ct.cx.doc().FindByID(ct.nodeID); node != nil {
		maps := colMaps(node)
		if idx < len(maps) {
			node.Props["Columns"] = append(maps[:idx], maps[idx+1:]...)
		}
	}
	ct.remapActionWireCases(remapAfterColumnRemoval(idx))
}

// setColumnProp writes one key (Title / CellType) on the target widget's
// authored column map at idx, then commits without rebuilding the wizard (so a
// header text input keeps focus while you type).
func (ct *ConfigureBinding) setColumnProp(idx int, key, val string) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	if idx < 0 || idx >= len(maps) {
		return
	}
	m, ok := maps[idx].(map[string]interface{})
	if !ok {
		m = map[string]interface{}{}
		maps[idx] = m
	}
	m[key] = val
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	ct.commitDataOnly()
}

// onColumnRowMoved persists a Tree8 row drag into the authored column order.
// The drag has already permuted the Tree's nodes; colRowIndex maps the moved
// node back to its column index.
//
// Every row is grabbable, so the gesture has to mean something on an unused
// one too: dragging it into the used run includes the field at that position,
// which is what grabbing a row and dropping it among the columns looks like it
// should do. Only the used run has an order, so a used row dropped past it
// lands at the end of that run rather than appearing to do nothing.
func (ct *ConfigureBinding) onColumnRowMoved(node *inputs.TreeNode, _ *inputs.TreeNode, index int) {
	from, used := ct.colRowIndex[node]
	if !used {
		ct.includeAt(ct.rowField(node, node.Label), index)
		return
	}
	if ct.includedRows > 0 && index >= ct.includedRows {
		index = ct.includedRows - 1
	}
	if index < 0 {
		index = 0
	}
	if ds := ct.dataset(); ds != nil && ds.SourceFunc != nil {
		ct.reorderFuncColumns(from, index)
		return
	}
	ct.reorderColumns(from, index)
}

// includeAt includes field as a column at position idx — the drag-an-unused-row
// gesture. Appending and then moving keeps one code path for the ordering rules
// (and their dataset / authored-map alignment) instead of a second insert path.
func (ct *ConfigureBinding) includeAt(field string, idx int) {
	if field == "" || ct.fieldIncluded(field) {
		return
	}
	ct.toggleField(field, true)
	last := ct.includedRows - 1 // populateColumns recounted during the commit
	if last < 0 || idx < 0 || idx >= last {
		return // already at the end of the used run
	}
	if ds := ct.dataset(); ds != nil && ds.SourceFunc != nil {
		ct.reorderFuncColumns(last, idx)
		return
	}
	ct.reorderColumns(last, idx)
}

// reorderColumns moves the column at from to position to, permuting both the
// dataset field bindings and the index-aligned authored Columns prop.
func (ct *ConfigureBinding) reorderColumns(from, to int) {
	ds := ct.dataset()
	if ds == nil || ct.cx.kind != bindRows {
		return
	}
	if from < 0 || from >= len(ds.Columns) || to < 0 || to >= len(ds.Columns) || from == to {
		return
	}
	col := ds.Columns[from]
	ds.Columns = append(ds.Columns[:from], ds.Columns[from+1:]...)
	ds.Columns = append(ds.Columns[:to], append([]models.ColumnBinding{col}, ds.Columns[to:]...)...)
	if node := ct.cx.doc().FindByID(ct.nodeID); node != nil {
		maps := colMaps(node)
		if from < len(maps) && to < len(maps) {
			m := maps[from]
			maps = append(maps[:from], maps[from+1:]...)
			node.Props["Columns"] = append(maps[:to], append([]interface{}{m}, maps[to:]...)...)
		}
	}
	ct.remapActionWireCases(func(o int) (int, bool) {
		switch {
		case o == from:
			return to, true
		case from < to && o > from && o <= to:
			return o - 1, true
		case to < from && o >= to && o < from:
			return o + 1, true
		}
		return o, true
	})
	ct.commit()
}

// colMaps returns the target widget's authored Columns prop as a slice of
// per-column maps (Title / CellType / Width / …), normalising whatever shape it
// was stored in. Nil when the node has no authored columns yet.
func colMaps(node *models.NodeJSON) []interface{} {
	if node == nil || node.Props == nil {
		return nil
	}
	return nodeops.AsInterfaceSlice(node.Props["Columns"])
}

// seedNumericValueKind marks a freshly authored column map with ValueKind
// "number" when the bound field's DSL base carries numbers ("int" or
// "decimal"), so the table right-aligns it by default. It only ever writes the
// new map's ValueKind — the author's Align, Title, and every other choice stay
// exactly as authored, and a map that already exists is never rewritten.
func seedNumericValueKind(entry map[string]interface{}, base string) {
	if base == "int" || base == "decimal" {
		entry["ValueKind"] = "number"
	}
}

// alignColMaps grows the target widget's authored Columns prop so there is one
// map per bound column, seeding a humanised header for each new column. It never
// truncates — extra authored columns (Width, Align, …) beyond the current field
// bindings survive and re-attach as fields are added.
func (ct *ConfigureBinding) alignColMaps(ds *models.Dataset, node *models.NodeJSON) {
	maps := colMaps(node)
	for i := len(maps); i < len(ds.Columns); i++ {
		entry := map[string]interface{}{"Title": humanizeField(ds.Columns[i].Field)}
		if sc, ok := ct.schemaColumnFor(ds.Columns[i].Field); ok {
			seedNumericValueKind(entry, sc.Base)
		}
		maps = append(maps, entry)
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
}

// typeBadge is the short type label shown on an Available field (int / num /
// bool / date / enum / rel / text), or "" when the field's type is unknown.
func typeBadge(sc schemaColumn) string {
	if sc.IsFK {
		return "rel"
	}
	switch sc.Base {
	case "int":
		return "int"
	case "decimal":
		return "num"
	case "bool":
		return "bool"
	case "date", "time", "timestamptz":
		return "date"
	case "enum":
		return "enum"
	case "":
		return ""
	default: // text, uuid, ltree, jsonb, vector
		return "text"
	}
}

// humanizeField turns a camelCase GraphQL field into a Title-cased header
// default (createdAt → "Created At", title → "Title").
func humanizeField(field string) string {
	if field == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range field {
		if i == 0 && r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		} else if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ---- Display step -------------------------------------------------------

// cellTypeCandidates lists the catalog widgets that can render goType as a
// cell — the entries whose DisplayTypes name it — with Label first (it renders
// every scalar, so it is the default) and the rest alphabetical. An empty
// goType means "any", the fallback when the field's type isn't known.
//
// Read from the catalog rather than listed here: a widget that gains or loses
// a renderable type changes this menu with it, and a widget that declares no
// DisplayTypes at all can't be a cell and is never offered. The hand-written
// list this replaced was wrong both ways — it offered Button / ProgressBar /
// Avatar / Icon / Image, none of which are cell widgets, and omitted ComboBox,
// TextInput, Switch and NumberInput, which are.
func cellTypeCandidates(goType string) []string {
	reg := catalog.New()
	var out []string
	for _, t := range reg.Types() {
		e := reg.Get(t)
		if e == nil || len(e.DisplayTypes) == 0 || e.Type == comboBoxCellType {
			continue
		}
		if goType != "" && !containsString(e.DisplayTypes, goType) {
			continue
		}
		out = append(out, e.Type)
	}
	sort.Strings(out)
	for i, n := range out {
		if n == labelCellType {
			copy(out[1:i+1], out[:i])
			out[0] = labelCellType
			break
		}
	}
	return out
}

// labelCellType renders a value as read-only text. It is what a cell does
// before anyone picks a type, so it leads the menu wherever it is offered.
const labelCellType = "Label"

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// dropdownCellType is the CellType a column carries when it is edited in place
// through an in-cell dropdown; picking it in the display popover also sets the
// column's models.ColumnBinding.Dropdown so the generated bindData installs the
// CellDropdownFor factory (see setColumnDropdown).
const dropdownCellType = "Dropdown"

// iconCellType is the CellType pick that draws an icon per value instead of
// text. It is a choice in the wizard only, never stored on the column:
// glimmer draws the icons from ValueIcons alone, and a stored CellType would
// send the cell through the canvas's CellFromType hook instead.
const iconCellType = "Icon"

// richTextCellType is the CellType pick that draws several row fields on one
// line (TreeColumn.TextParts). Like Icon it is a wizard choice only, never
// stored as the column's CellType: the TextParts list alone makes the cell.
const richTextCellType = "Rich text"

// comboBoxCellType is never offered as a cell: a bare ComboBox cell has no
// options to show, so it is the unpopulated twin of dropdownCellType, which
// carries the field's own values. Offering both read as two names for one
// thing; the one that works is kept.
const comboBoxCellType = "ComboBox"

// chipCellType displays a value as a compact badge — the read-only treatment
// for a field whose value is one of a known set.
const chipCellType = "Chip"

// columnDropdownKind reports the in-cell dropdown a bound column supports from
// its STORED FilterSource, or "" when it has none. A workflow-state column (an
// FK to workflowStates) offers only its legal transitions ("transitions"); any
// other enum or FK column offers its full value list ("options"). A plain
// free-text column has no dropdown.
func columnDropdownKind(ds *models.Dataset, col int) string {
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return ""
	}
	return dropdownKindForSource(ds.Columns[col].FilterSource)
}

func dropdownKindForSource(fs *models.ColumnFilterSource) string {
	return models.DropdownKindFor(fs)
}

// dropdownKind is columnDropdownKind with a live-schema fallback. A column's
// FilterSource is seeded when its field is first included and does not survive
// the round-trip through generated source, so a reopened design would offer no
// dropdown for an enum that plainly has one. The schema is the durable answer.
func (ct *ConfigureBinding) dropdownKind(ds *models.Dataset, col int) string {
	if k := columnDropdownKind(ds, col); k != "" {
		return k
	}
	return dropdownKindForSource(ct.schemaFilterSource(ds, col))
}

// schemaFilterSource re-derives column col's value source from the live schema,
// or nil when the field is plain (or its schema isn't reachable).
func (ct *ConfigureBinding) schemaFilterSource(ds *models.Dataset, col int) *models.ColumnFilterSource {
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return nil
	}
	return ct.filterSourceFor(ds.Columns[col].Field)
}

// columnIconValues returns the known values a column can show an icon for:
// the enum values for a field whose schema base is enum, "true" / "false" for
// one whose base is bool, nothing otherwise (a free-text column has no value
// list at design time, and a relation path such as state.name is not resolved
// by schemaColumnFor).
func (ct *ConfigureBinding) columnIconValues(ds *models.Dataset, col int) []string {
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return nil
	}
	sc, ok := ct.schemaColumnFor(ds.Columns[col].Field)
	if !ok {
		return nil
	}
	switch sc.Base {
	case "enum":
		return append([]string(nil), sc.EnumValues...)
	case "bool":
		return []string{"true", "false"}
	}
	return nil
}

// cellTypesForColumn is the Cell Type vocabulary offered for one column.
//
// A field whose value must be one of a known set — an enum, or a foreign key's
// rows — offers only the picker over that set. The Go type alone is too coarse
// a filter here: an enum is a string, so it would otherwise offer free-text
// cells that can hold a value the field cannot take. Every other field takes
// the widgets that can render its type.
//
// A column whose values the wizard knows (an enum field, a yes/no field)
// additionally offers the Icon cell type, which draws one icon per value from
// the column's ValueIcons list.
func (ct *ConfigureBinding) cellTypesForColumn(ds *models.Dataset, col int) []string {
	field := ""
	if ds != nil && col >= 0 && col < len(ds.Columns) {
		field = ds.Columns[col].Field
	}
	withIcon := func(types []string) []string {
		if field != "" {
			types = append(types, richTextCellType)
		}
		switch ct.valuesSource(ds, col) {
		case valuesEnum, valuesBool, valuesText:
			types = append(types, iconCellType, statusChipCellType)
		}
		return types
	}
	if ct.dropdownKind(ds, col) != "" {
		// A relation path is the one picker-backed column that also has a
		// meaningful read-only form: it displays a name off the joined row, which
		// is what it does until someone chooses otherwise here. Making the cell a
		// Dropdown additionally lets the row be re-pointed at another related
		// row — and, because a dropdown column makes the table commit edits,
		// that is a choice rather than a default. A same-table enum has no such
		// split: its value IS the choice.
		if _, _, ok := splitRelationPath(field, ct.tableColumns()); ok {
			return withIcon([]string{labelCellType, dropdownCellType})
		}
		return withIcon([]string{dropdownCellType})
	}
	goType := "" // unknown field type — offer every cell widget rather than guess
	if sc, ok := ct.schemaColumnFor(field); ok {
		goType = dslBaseToGoType(sc.Base)
	}
	return withIcon(cellTypeCandidates(goType))
}

// alignNames index-aligns the segmented Alignment control with the string form
// sourcetrip round-trips ("Auto" is the default: it maps to ColumnAlignAuto,
// which right-aligns number columns, and stays implicit in saved source).
var alignNames = []string{"Auto", "Left", "Center", "Right"}

func alignIndex(name string) int {
	switch name {
	case "Left", "ColumnAlignLeft":
		return 1
	case "Center", "ColumnAlignCenter":
		return 2
	case "Right", "ColumnAlignRight":
		return 3
	}
	return 0
}

func alignFromName(name string) inputs.ColumnAlign {
	switch alignIndex(name) {
	case 1:
		return inputs.ColumnAlignLeft
	case 2:
		return inputs.ColumnAlignCenter
	case 3:
		return inputs.ColumnAlignRight
	}
	return inputs.ColumnAlignAuto
}

// mapEntry returns column i's authored map, or nil.
func mapEntry(maps []interface{}, i int) map[string]interface{} {
	if i < 0 || i >= len(maps) {
		return nil
	}
	m, _ := maps[i].(map[string]interface{})
	return m
}

func mapInt(maps []interface{}, i int, key string) int {
	m := mapEntry(maps, i)
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func mapBool(maps []interface{}, i int, key string) bool {
	m := mapEntry(maps, i)
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

// valueIconsFromMap reads column i's authored ValueIcons list (a []interface{}
// of {"Value", "Icon", optional "Color"} maps) into live inputs.ValueIcon entries, in stored
// order. Empty when the column carries none.
func valueIconsFromMap(maps []interface{}, i int) []inputs.ValueIcon {
	m := mapEntry(maps, i)
	if m == nil {
		return nil
	}
	var out []inputs.ValueIcon
	switch v := m["ValueIcons"].(type) {
	case []interface{}:
		for _, raw := range v {
			em, _ := raw.(map[string]interface{})
			if em == nil {
				continue
			}
			out = append(out, valueIconEntry(em))
		}
	case []map[string]interface{}:
		for _, em := range v {
			out = append(out, valueIconEntry(em))
		}
	}
	return out
}

// valueIconEntry reads one authored value-icon map: Value, Icon and the
// optional Color, Label and Tone (the tone's wire word).
func valueIconEntry(em map[string]interface{}) inputs.ValueIcon {
	val, _ := em["Value"].(string)
	ico, _ := em["Icon"].(string)
	label, _ := em["Label"].(string)
	tone, _ := em["Tone"].(string)
	return inputs.ValueIcon{Value: val, Icon: ico, Color: valueIconColor(em), Label: label, Tone: inputs.ParseTone(tone)}
}

// valueIconColor reads a value-icon map's optional "Color" (the canonical
// theme.ColorValue string); zero when absent or unparseable.
func valueIconColor(em map[string]interface{}) theme.ColorValue {
	s, _ := em["Color"].(string)
	if s == "" {
		return theme.ColorValue{}
	}
	cv, _ := theme.ParseColorValue(s)
	return cv
}

// displayColumns builds the preview Tree's columns from the target's authored
// Columns prop, so the preview reflects every display choice (header, cell
// type, alignment, width). Index-aligned with pickedFields(ds).
func (ct *ConfigureBinding) displayColumns(ds *models.Dataset) []inputs.TreeColumn {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return nil
	}
	ct.alignColMaps(ds, node)
	maps := colMaps(node)
	cols := make([]inputs.TreeColumn, len(maps))
	for i := range maps {
		title := entryString(maps, i, "Title")
		if title == "" && i < len(ds.Columns) {
			title = humanizeField(ds.Columns[i].Field)
		}
		cols[i] = inputs.TreeColumn{
			Title:      title,
			CellType:   entryString(maps, i, "CellType"),
			Align:      alignFromName(entryString(maps, i, "Align")),
			ValueKind:  entryString(maps, i, "ValueKind"),
			Editor:     widgets.ColumnEditorFromProps(mapEntry(maps, i)),
			Width:      mapInt(maps, i, "Width"),
			MinWidth:   mapInt(maps, i, "MinWidth"),
			Sortable:   mapBool(maps, i, "Sortable"),
			Resizable:  mapBool(maps, i, "Resizable"),
			HideTitle:  mapBool(maps, i, "HideTitle"),
			RowIcon:    mapBool(maps, i, "RowIcon"),
			Sizing:     inputs.ColumnContent,
			ValueIcons: valueIconsFromMap(maps, i),
			ValueStyle: valueStyleFromMap(maps, i),
			TextParts:  textPartsFromMap(maps, i),
			Aggregate:  aggregateFromName(entryString(maps, i, "Aggregate")),
		}
	}
	return cols
}

// textPartsFromMap reads column i's authored TextParts list (a []interface{}
// of {"Field","Style","Separator"} maps, or []map[string]interface{}) into the
// form's pure-data parts, in stored order.
func textPartsFromMap(maps []interface{}, i int) []inputs.TextPart {
	m := mapEntry(maps, i)
	if m == nil {
		return nil
	}
	var raw []map[string]interface{}
	switch v := m["TextParts"].(type) {
	case []interface{}:
		for _, e := range v {
			if em, ok := e.(map[string]interface{}); ok {
				raw = append(raw, em)
			}
		}
	case []map[string]interface{}:
		raw = v
	}
	var out []inputs.TextPart
	for _, em := range raw {
		field, _ := em["Field"].(string)
		style, _ := em["Style"].(string)
		sep, _ := em["Separator"].(string)
		st := inputs.TextPartBody
		for k, name := range textPartStyleNames {
			if name == style {
				st = inputs.TextPartStyle(k)
			}
		}
		out = append(out, inputs.TextPart{Field: field, Style: st, Separator: sep})
	}
	return out
}

// textPartStyleNames names inputs.TextPartStyle values by index, as the form's
// Style picker and the authored maps spell them.
var textPartStyleNames = []string{"Body", "Strong", "Muted", "Caption"}

// textPartsForForm reads column col's authored parts into the form's data.
func textPartsForForm(maps []interface{}, col int) []cards.ColumnTextPart {
	var out []cards.ColumnTextPart
	for _, p := range textPartsFromMap(maps, col) {
		out = append(out, cards.ColumnTextPart{Field: p.Field, Style: textPartStyleNames[p.Style], Separator: p.Separator})
	}
	return out
}

// textPartsToMaps converts the form's emitted full list into the authored
// shape; Separator is written only when non-empty.
func textPartsToMaps(val any) []interface{} {
	list, _ := val.([]cards.ColumnTextPart)
	out := make([]interface{}, 0, len(list))
	for _, p := range list {
		em := map[string]interface{}{"Field": p.Field, "Style": p.Style}
		if p.Separator != "" {
			em["Separator"] = p.Separator
		}
		out = append(out, em)
	}
	return out
}

// partFieldsFor lists the row fields a part can read: the dataset's picked
// fields plus the table's other columns, each once.
func (ct *ConfigureBinding) partFieldsFor(ds *models.Dataset) []string {
	var out []string
	seen := map[string]bool{}
	add := func(f string) {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	for _, f := range ct.pickedFields(ds) {
		add(f)
	}
	for _, c := range ct.tableColumns() {
		if !c.IsFK {
			add(c.Name)
		}
	}
	return out
}

// openColumnDisplay opens the display-settings popover for column col, anchored
// on the row's gear button. Every control writes its value into the target's
// authored Columns prop and re-styles the preview live; the read-only binding
// line shows which field the column reads.
func (ct *ConfigureBinding) openColumnDisplay(col int, field string, anchor core.Widget) {
	if ct.displayPopover != nil {
		ct.displayPopover.Dismiss()
		ct.displayPopover = nil
	}
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	if col < 0 || col >= len(maps) {
		return
	}
	ds := ct.dataset()
	if ds != nil && col < len(ds.Columns) && ds.Columns[col].Field != "" {
		field = ds.Columns[col].Field
	}

	// A column already marked as an in-cell dropdown shows "Dropdown" as its
	// CellType (the two are kept in lock-step: the prop CellType drives the
	// runtime nil-cell routing, the dataset Dropdown drives the emit).
	cellType := entryString(maps, col, "CellType")
	if ds != nil && col < len(ds.Columns) && ds.Columns[col].Dropdown != "" {
		cellType = dropdownCellType
	}
	// An unset CellType is not "no cell type" — the cell renders as read-only
	// text. Show that as the current pick rather than an empty control.
	cellTypes := ct.cellTypesForColumn(ds, col)
	if cellType == "" && len(cellTypes) > 0 && cellTypes[0] == labelCellType {
		cellType = labelCellType
	}
	// Icon is a choice in the wizard, not a CellType stored on the column:
	// glimmer draws the icons from ValueIcons alone. A column carrying the
	// list reopens with Icon selected.
	if hasValueIcons(maps, col) {
		cellType = iconCellType
	}
	if entryString(maps, col, "ValueStyle") == valueStyleChip {
		cellType = statusChipCellType
	}

	// Rich text, likewise, is a wizard choice: a column carrying TextParts
	// reopens on it (ahead of the Icon check — a column never has both).
	if len(textPartsFromMap(maps, col)) > 0 {
		cellType = richTextCellType
	}
	var partSample map[string]string
	if ct.cx.previewRow != nil {
		partSample = ct.cx.previewRow()
	}

	// The form's layout lives in the hand-editable glimmer file
	// column_display_form.glimmer.go; it emits generic cards.ColumnDisplayChange
	// events, which we map onto the authored Columns prop keys here (Header →
	// Title, Align index → the string sourcetrip round-trips).
	scopeFields, scopeValues, scopeField, scopeValue := ct.optionScopeFor(ds, col, field)
	form := cards.NewColumnDisplayForm()
	vp := ct.newValuesPanel(col, form)
	readout := vp.readout()
	form.SetValues(cards.ColumnDisplayValues{
		Readout:      &readout,
		HasValueList: hasValueIcons(maps, col),

		OptionScopeFields: scopeFields,
		OptionScopeField:  scopeField,
		OptionScopeValues: scopeValues,
		OptionScopeValue:  scopeValue,

		Binding:        field,
		Header:         entryString(maps, col, "Title"),
		CellType:       cellType,
		CellTypes:      cellTypes,
		IconValues:     vp.known(),
		ValueIcons:     vp.rows(),
		TextParts:      textPartsForForm(maps, col),
		PartFields:     ct.partFieldsFor(ds),
		PartSample:     partSample,
		AlignmentRadio: alignIndex(entryString(maps, col, "Align")),
		Sizing:         entryString(maps, col, "Sizing"),
		Aggregate:      entryString(maps, col, "Aggregate"),
		Width:          mapInt(maps, col, "Width"),
		Flex:           mapInt(maps, col, "Flex"),
		MinWidth:       mapInt(maps, col, "MinWidth"),
		MaxWidth:       mapInt(maps, col, "MaxWidth"),
		Sortable:       mapBool(maps, col, "Sortable"),
		Resizable:      mapBool(maps, col, "Resizable"),
		ShowHeader:     !mapBool(maps, col, "HideTitle"),
		RowIcon:        mapBool(maps, col, "RowIcon"),
		Editor:         widgets.ColumnEditorFromProps(mapEntry(maps, col)),
	})
	form.SubscribeChanged(func(ch cards.ColumnDisplayChange) {
		if vp.onChange(ch) {
			return
		}
		switch ch.Field {
		case "Editor":
			ed, _ := ch.Value.(inputs.CellEditor)
			// A column with a value list owns a Choice's options: they are the
			// list's values, never a second hand-typed copy.
			list := vp.fileRows()
			if ed.Kind == inputs.EditChoice && len(list) > 0 {
				ed.Options = nil
				for _, e := range list {
					ed.Options = append(ed.Options, e.Value)
				}
				form.SetEditor(ed, true)
			}
			ct.setColumnDisplayVal(col, "Editor", widgets.ColumnEditorProp(ed))
		case "Header":
			ct.setColumnDisplayVal(col, "Title", ch.Value)
		case "AlignmentRadio":
			if i, ok := ch.Value.(int); ok && i >= 0 && i < len(alignNames) {
				ct.setColumnDisplayVal(col, "Align", alignNames[i])
			}
		case "CellType":
			vp.pickCellType(ch.Value)
		case "ShowHeader":
			// HideTitle is the stored key; a shown header is the default, so
			// it writes nothing (setColumnDisplayVal removes a false HideTitle).
			shown, _ := ch.Value.(bool)
			ct.setColumnDisplayVal(col, "HideTitle", !shown)
		case "ValueIcons":
			ct.setColumnDisplayVal(col, "ValueIcons", valueIconsToMaps(ch.Value))
		case "TextParts":
			ct.setColumnTextParts(col, ch.Value)
		case "Aggregate":
			ct.setColumnAggregate(col, ch.Value)
		case "OptionScopeField", "OptionScopeValue":
			s, _ := ch.Value.(string)
			ct.setColumnOptionScope(col, ch.Field, s)
			// Re-offer the values: a new classifying field has its own.
			f, v, cf, cv := ct.optionScopeFor(ct.dataset(), col, field)
			form.SetOptionScope(f, v, cf, cv)
		default: // Sizing / Width / Flex / MinWidth / MaxWidth / Sortable / Resizable / RowIcon
			ct.setColumnDisplayVal(col, ch.Field, ch.Value)
		}
	})

	pop := inputs.NewPopover("coldisp-pop", anchor, form)
	pop.Fixed = true
	pop.MinWidth = theme.Active().Tokens.Space(65)
	pop.SetOnDismiss(func() {
		ct.displayPopover = nil
		delete(valuesPanels, ct)
	})
	ct.displayPopover = pop
	pop.Show()
	pop.Layout(render.Rect{})
	vp.openScan()
}

// colMapsOf is the target's authored Columns prop, nil when the node is gone.
func colMapsOf(ct *ConfigureBinding) []interface{} {
	return colMaps(ct.cx.doc().FindByID(ct.nodeID))
}

// setColumnAggregate writes the Total picker's choice onto column col: the
// "Aggregate" key holds the aggregate's name, and None deletes it.
func (ct *ConfigureBinding) setColumnAggregate(col int, val any) {
	name, _ := val.(string)
	if name == "" || name == "None" {
		node := ct.cx.doc().FindByID(ct.nodeID)
		if node == nil {
			return
		}
		maps := colMaps(node)
		if col < 0 || col >= len(maps) {
			return
		}
		if m, ok := maps[col].(map[string]interface{}); ok {
			delete(m, "Aggregate")
		}
		if node.Props == nil {
			node.Props = map[string]interface{}{}
		}
		node.Props["Columns"] = maps
		ct.commitDataOnly()
		return
	}
	ct.setColumnDisplayVal(col, "Aggregate", name)
}

// aggregateFromName maps a stored aggregate name to inputs.ColumnAggregate.
func aggregateFromName(name string) inputs.ColumnAggregate {
	switch name {
	case "Sum":
		return inputs.AggregateSum
	case "Count":
		return inputs.AggregateCount
	case "Average":
		return inputs.AggregateAverage
	case "Min":
		return inputs.AggregateMin
	case "Max":
		return inputs.AggregateMax
	}
	return inputs.AggregateNone
}

// setColumnDisplayVal writes an any-typed display value onto column col's
// authored Columns map and commits data-only (which re-stamps the real canvas
// widget without rebuilding the wizard, so the popover keeps focus and the
// styling shows on the canvas behind the dialog). Values match sourcetrip's
// applyTreeColumns: string for Title/CellType/Align, int for Width/MinWidth,
// bool for the toggles.
func (ct *ConfigureBinding) setColumnDisplayVal(col int, key string, val any) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	if col < 0 || col >= len(maps) {
		return
	}
	m, ok := maps[col].(map[string]interface{})
	if !ok {
		m = map[string]interface{}{}
		maps[col] = m
	}
	if off, isBool := val.(bool); isBool && !off && (key == "HideTitle" || key == "RowIcon") {
		delete(m, key)
	} else if em, isMap := val.(map[string]interface{}); key == "Editor" && (!isMap || em == nil) {
		delete(m, key)
	} else {
		m[key] = val
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	ct.commitDataOnly()
}

// hasValueIcons reports whether column col's authored map carries a
// ValueIcons list.
func hasValueIcons(maps []interface{}, col int) bool {
	m := mapEntry(maps, col)
	if m == nil {
		return false
	}
	switch v := m["ValueIcons"].(type) {
	case []interface{}:
		return len(v) > 0
	case []map[string]interface{}:
		return len(v) > 0
	}
	return false
}

// valueIconsForForm reads column col's authored ValueIcons list into the
// form's pure-data entries, in stored order.
func valueIconsForForm(maps []interface{}, col int) []cards.ColumnValueIcon {
	var out []cards.ColumnValueIcon
	for _, e := range valueIconsFromMap(maps, col) {
		out = append(out, cards.ColumnValueIcon{Value: e.Value, Icon: e.Icon, Color: e.Color, Label: e.Label, Tone: e.Tone})
	}
	return out
}

// valueIconsToMaps converts the form's emitted full list into the authored
// shape: a []interface{} of {"Value", "Icon"} maps plus a "Color" (the canonical
// ColorValue string), a "Label" and a "Tone" (its wire word) for an entry that
// has one, through setColumnDisplayVal. An Unmapped row is not an entry.
func valueIconsToMaps(val any) []interface{} {
	list, _ := val.([]cards.ColumnValueIcon)
	out := make([]interface{}, 0, len(list))
	for _, e := range list {
		if e.Unmapped {
			continue
		}
		em := map[string]interface{}{"Value": e.Value, "Icon": e.Icon}
		if !e.Color.IsZero() {
			em["Color"] = e.Color.String()
		}
		if e.Label != "" {
			em["Label"] = e.Label
		}
		if w := e.Tone.String(); w != "" {
			em["Tone"] = w
		}
		out = append(out, em)
	}
	return out
}

// setColumnCellType applies the display popover's CellType pick. Picking
// "Dropdown" turns the column into an in-cell editor: the prop CellType routes
// the runtime cell through CellDropdownFor and the dataset's Dropdown drives the
// generated factory, so the two are set (and cleared) together. Any other pick
// clears a previously-set Dropdown so the column reverts to a plain cell.
//
// Picking "Icon" stores one ValueIcons entry per known value (keeping icons
// already chosen) and clears the CellType key and the dataset Dropdown: the
// icons draw from ValueIcons alone, and a stored CellType would send the cell
// through the canvas's CellFromType hook instead. Any other pick removes the
// ValueIcons list.
func (ct *ConfigureBinding) setColumnCellType(col int, val any) {
	name := ""
	if s, ok := val.(string); ok {
		name = s
	}
	if name != richTextCellType {
		ct.clearColumnTextParts(col)
	}
	if name == richTextCellType {
		ct.pickRichText(col)
		return
	}
	if name == iconCellType || name == statusChipCellType {
		ct.pickValueCellType(col, name == statusChipCellType)
		return
	}
	if name == dropdownCellType {
		ds := ct.dataset()
		// The dropdown is offered off the live schema, so a column whose stored
		// value source was lost in a source round-trip must get it back here —
		// the generated CellDropdownFor reads it to populate the options, and
		// without it the cell would render an empty dropdown.
		if ds != nil && col >= 0 && col < len(ds.Columns) && ds.Columns[col].FilterSource == nil {
			if fs := ct.schemaFilterSource(ds, col); fs != nil {
				ds.Columns[col].FilterSource = fs
			}
		}
		ct.setColumnDropdown(col, ct.dropdownKind(ds, col))
		ct.clearColumnValueIcons(col)
		ct.setColumnDisplayVal(col, "CellType", dropdownCellType)
		return
	}
	if ds := ct.dataset(); ds != nil && col < len(ds.Columns) && ds.Columns[col].Dropdown != "" {
		ct.setColumnDropdown(col, "")
	}
	ct.clearColumnValueIcons(col)
	ct.setColumnDisplayVal(col, "CellType", name)
}

// pickRichText applies the "Rich text" pick: it clears the CellType, the
// ValueIcons list, the dataset Dropdown and CellTemplate, and seeds one Body
// part for the bound field when the column has no parts yet.
func (ct *ConfigureBinding) pickRichText(col int) {
	if ds := ct.dataset(); ds != nil && col >= 0 && col < len(ds.Columns) {
		if ds.Columns[col].Dropdown != "" {
			ct.setColumnDropdown(col, "")
		}
		ds.Columns[col].CellTemplate = nil
	}
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	m := mapEntry(maps, col)
	if m == nil {
		return
	}
	delete(m, "CellType")
	delete(m, "ValueIcons")
	ct.clearValueStyle(col)
	if len(textPartsFromMap(maps, col)) == 0 {
		field := ""
		if ds := ct.dataset(); ds != nil && col < len(ds.Columns) {
			field = ds.Columns[col].Field
		}
		m["TextParts"] = []interface{}{map[string]interface{}{"Field": field, "Style": "Body"}}
	}
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
	ct.commitDataOnly()
}

// setColumnTextParts writes the form's full parts list onto column col, and
// gives the column its first part's field as its own Field when it had none.
func (ct *ConfigureBinding) setColumnTextParts(col int, val any) {
	maps := []interface{}(nil)
	if node := ct.cx.doc().FindByID(ct.nodeID); node != nil {
		maps = colMaps(node)
	}
	if m := mapEntry(maps, col); m != nil {
		if own, _ := m["Field"].(string); own == "" {
			if list, _ := val.([]cards.ColumnTextPart); len(list) > 0 {
				m["Field"] = list[0].Field
			}
		}
	}
	ct.setColumnDisplayVal(col, "TextParts", textPartsToMaps(val))
}

// clearColumnTextParts removes column col's authored TextParts list, if any,
// without committing — the caller's commit covers it.
func (ct *ConfigureBinding) clearColumnTextParts(col int) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	if m := mapEntry(maps, col); m != nil {
		delete(m, "TextParts")
	}
}

// clearColumnValueIcons removes column col's authored ValueIcons list, if any,
// without committing — the caller's setColumnDisplayVal commit covers it.
func (ct *ConfigureBinding) clearColumnValueIcons(col int) {
	node := ct.cx.doc().FindByID(ct.nodeID)
	if node == nil {
		return
	}
	maps := colMaps(node)
	m := mapEntry(maps, col)
	if m == nil {
		return
	}
	ct.clearValueStyle(col)
	if _, ok := m["ValueIcons"]; !ok {
		return
	}
	delete(m, "ValueIcons")
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["Columns"] = maps
}

// optionScopeFor is the option-scope vocabulary for column col: the classifying
// fields on the far side of its relation, the values of whichever one is chosen,
// and the current pick. All empty for a column whose option list can't be
// narrowed — not a relation, or a related table that classifies its rows by
// nothing — which hides the control rather than offering an empty picker.
func (ct *ConfigureBinding) optionScopeFor(ds *models.Dataset, col int, field string) (fields, values []string, curField, curValue string) {
	fk, _, ok := splitRelationPath(field, ct.tableColumns())
	if !ok {
		return nil, nil, "", ""
	}
	classifiers := relationFilterFields(ct.relatedColumns(fk))
	if len(classifiers) == 0 {
		return nil, nil, "", ""
	}
	if ds != nil && col >= 0 && col < len(ds.Columns) {
		if fs := ds.Columns[col].FilterSource; fs != nil {
			curField, curValue = fs.OptionFilterField, fs.OptionFilterValue
		}
	}
	for _, c := range classifiers {
		fields = append(fields, c.Name)
		if c.Name == curField {
			values = append([]string(nil), c.EnumValues...)
		}
	}
	return fields, values, curField, curValue
}

// setColumnOptionScope narrows which related rows column col's picker offers, or
// stops narrowing when field is empty. Choosing a different classifying field
// clears the value beside it: a value belongs to the field it came from, and
// carrying it across would filter the list against a field that has no such
// value — an empty picker, which is the failure this control exists to prevent.
func (ct *ConfigureBinding) setColumnOptionScope(col int, key, val string) {
	ds := ct.dataset()
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return
	}
	fs := ds.Columns[col].FilterSource
	if fs == nil {
		return
	}
	switch key {
	case "OptionScopeField":
		if fs.OptionFilterField == val {
			return
		}
		fs.OptionFilterField, fs.OptionFilterValue = val, ""
	case "OptionScopeValue":
		fs.OptionFilterValue = val
	}
	ct.commitDataOnly()
}

// setColumnDropdown sets (or clears, when kind == "") a bound column's in-cell
// dropdown on the dataset and commits. It mutates models.ColumnBinding.Dropdown,
// unlike setColumnDisplayVal which writes the node's display-props map.
func (ct *ConfigureBinding) setColumnDropdown(col int, kind string) {
	ds := ct.dataset()
	if ds == nil || col < 0 || col >= len(ds.Columns) {
		return
	}
	ds.Columns[col].Dropdown = kind
	ct.commitDataOnly()
}

// ---- Filter step --------------------------------------------------------

// filterFields is the field vocabulary the Filter step offers — the current
// data source's fields, whichever kind of source it is: a function source's
// declared Field-keyed schema entries, else the bound table's columns. The
// filter is a data-source concept; the step never branches on source kind
// beyond where the names come from. Keyless (positional) function entries
// are omitted — a clause matches Record[Field], so a field with no key can
// never match and offering it would be a dead control.
func (ct *ConfigureBinding) filterFields(ds *models.Dataset) []string {
	if ds != nil && ds.SourceFunc != nil {
		var out []string
		for _, c := range ct.funcFieldSchema(ds) {
			if c.Field != "" {
				out = append(out, c.Field)
			}
		}
		return out
	}
	return ct.cx.columnsFor(ct.currentTable())
}

// rebuildFilter refills the clause rows from ds.Filter's editable entries —
// constant (with the field's enum/relation value picker), another widget's
// output, or a context key — and kicks a live match count when the server is
// reachable. Entries the step doesn't edit (a derived or record-scope
// clause) are stashed in passFilter and merged back by persistFilters, so
// the wizard never destroys what it can't show: an ungated `_in` category
// Derived clause renders as an editable checkbox row after the clause rows
// and before the read-only rows, and a `stateId` dataset with no clause
// shows an unchecked restore row. The rows own the edit state;
// persistFilters collects them back into ds.Filter without a rebuild so a
// keystroke in a value box doesn't steal focus.
func (ct *ConfigureBinding) rebuildFilter(ds *models.Dataset) {
	if ct.filterPanel == nil || ct.clausesHost == nil {
		return
	}
	// A chart's Filter slices a series through the panel's rule editor; the
	// clause rows are the row filter every other target edits.
	ct.filterPanel.SetSlice(ct.bindTarget == TargetChart)
	if ct.bindTarget == TargetChart {
		ct.clauses, ct.passFilter = nil, nil
		ct.filterPanel.SetDataset(ds)
		return
	}
	ct.filterCache.reset(ct.currentTable())
	fields := ct.filterFields(ds)
	ct.filterPanel.SetOptions(cards.FilterOptions{Audience: ct.bindTarget == TargetNotifications})
	ct.filterPanel.SetFields(fields)
	ct.filterPanel.SetDataset(ds)
	rows, pass := syncFilterClauseRows(ds, fields, ct.filterRefables(),
		ct.fieldFilterMeta, ct.persistFilters, ct.removeClause, "fl", ct.filterKinds()...)
	if ct.bindTarget == TargetNotifications {
		// The audience card owns its fields: their clauses ride passFilter
		// (ordinary dataset entries, preserved untouched) instead of clause
		// rows, so the step shows cards, not duplicate rows.
		rows, pass = splitAudienceClauses(ds, rows, pass)
	}
	ct.clauses, ct.passFilter = rows, pass
	ro := map[string]models.Ref{}
	var derived []core.Widget
	for _, key := range sortedFilterKeys(pass) {
		if ds != nil && isEditableDerivedCategory(pass[key]) {
			derived = append(derived, newDerivedCategoryRow("fl", key, pass[key], ct.setDerivedClause))
		} else {
			ro[key] = pass[key]
		}
	}
	if ds != nil && slices.Contains(fields, "stateId") {
		_, hasPass := pass["stateId"]
		hasRow := false
		for _, r := range rows {
			if r.fieldName == "stateId" {
				hasRow = true
				break
			}
		}
		if !hasPass && !hasRow {
			derived = append(derived, newEmptyDerivedCategoryRow("fl", "stateId", ct.setDerivedClause))
		}
	}
	rebuildFilterClauseHost(ct.clausesHost, ct.filterPanel.ClausesCaption(), ct.filterPanel.AddButton(), rows, derived, ds == nil, len(fields) == 0,
		ct.setFilterCount, "Pick a data source first.", "This source declares no filterable fields.",
		readOnlyFilterRows("fl", ro)...)
	if ds != nil && len(fields) > 0 {
		ct.refreshFilterCount(ds)
	}
}

// setDerivedClause is the editable Derived-category row's change path: a
// Derived category edit rides the pass-through map, so it persists and
// recounts through persistFilters, and unchecking every category removes
// the clause.
func (ct *ConfigureBinding) setDerivedClause(key string, ref models.Ref, keep bool) {
	if keep {
		if ct.passFilter == nil {
			ct.passFilter = map[string]models.Ref{}
		}
		ct.passFilter[key] = ref
	} else {
		delete(ct.passFilter, key)
	}
	ct.persistFilters()
}

// splitAudienceClauses moves the audience card's fields out of the clause
// rows and into pass-through: they are ordinary dataset entries the card
// authors, shown as cards — the rows beneath still list every other clause.
// Entries ride the live dataset, never the row UI, so a reopened dialog
// re-checks its own clauses instead of duplicating them.
func splitAudienceClauses(ds *models.Dataset, rows []*filterClauseRow, pass map[string]models.Ref) ([]*filterClauseRow, map[string]models.Ref) {
	keep := rows[:0]
	for _, r := range rows {
		if r == nil || !cards.IsNotificationsAudienceField(r.fieldName) {
			keep = append(keep, r)
			continue
		}
		if ds != nil {
			if ref, ok := ds.Filter[r.fieldName]; ok {
				if pass == nil {
					pass = map[string]models.Ref{}
				}
				pass[r.fieldName] = ref
			}
		}
	}
	return keep, pass
}

// seedNotificationsAudience gives a freshly bound feed its opening audience:
// everything addressed to the recipient with dismissed rows hidden. Only
// for a new binding — reopening an authored feed never re-seeds.
func (ct *ConfigureBinding) seedNotificationsAudience() {
	ds := ct.dataset()
	if ds == nil {
		return
	}
	if ds.Filter == nil {
		ds.Filter = map[string]models.Ref{}
	}
	if _, ok := ds.Filter[cards.NotificationsDismissedField]; !ok {
		ds.Filter[cards.NotificationsDismissedField] = cards.NotificationsNullClause()
	}
}

// isEditableFilterRef reports whether the Filter step edits ref in a clause
// row. Derived clauses (a switch-gated state set) and record-scope operands
// are authored elsewhere and pass through untouched.
func isEditableFilterRef(ref models.Ref) bool {
	switch ref.Kind {
	case models.RefKindConstant, models.RefKindWidget, models.RefKindContext:
		return true
	}
	return false
}

// refableWidgets resolves the host's widget-operand discovery, or nil.
func (ct *ConfigureBinding) refableWidgets() []refableWidget {
	if ct.cx.refable == nil {
		return nil
	}
	return ct.cx.refable()
}

// persistFilters rebuilds ds.Filter from the live clause rows and marks the
// doc dirty without rebuilding the wizard (a rebuild would steal focus from
// the row being edited). Incomplete rows (no field, or a widget clause with
// no widget picked) are held in the UI but not persisted. Entries the step
// doesn't edit (passFilter) merge back untouched.
func (ct *ConfigureBinding) persistFilters() {
	ds := ct.dataset()
	if ds == nil {
		return
	}
	ds.Filter = collectFilterClauses(ct.clauses, ct.passFilter)
	ct.commitDataOnly()
	ct.refreshFilterCount(ds)
}

// removeClause drops one clause row, persists, and rebuilds the host so the
// remaining rows renumber.
func (ct *ConfigureBinding) removeClause(r *filterClauseRow) {
	for i, c := range ct.clauses {
		if c == r {
			ct.clauses = append(ct.clauses[:i], ct.clauses[i+1:]...)
			break
		}
	}
	ct.persistFilters()
	ct.commit()
}

// ---- Constant-operand value pickers --------------------------------------
//
// A Constant clause on an enum or foreign-key field offers the known values
// instead of a blank box — the same classifier the column funnel uses
// (columnFilterSource), fed from the host's typed schema (columnsMeta).

// fieldFilterMeta classifies a filter field and resolves its value set — the
// pair a clause editor needs to offer the same operators and the same values a
// bound table's own column funnel offers over that column. Served by the
// shared filter-value cache (see filter_clause_list.go).
func (ct *ConfigureBinding) fieldFilterMeta(field string) (inputs.FilterKind, []inputs.ComboOption) {
	col, ok := ct.schemaColumnFor(field)
	if !ok {
		return inputs.FilterKindText, nil
	}
	related := ct.relatedColumns(col)
	opts, valued := ct.filterCache.lookup(field, col, true, related)
	return classifyFilterField(col, related, opts, valued)
}

// schemaColumnFor returns the current table's typed schema column named
// field, via the host's columnsMeta.
func (ct *ConfigureBinding) schemaColumnFor(field string) (schemaColumn, bool) {
	if ct.cx.columnsMeta == nil {
		return schemaColumn{}, false
	}
	for _, c := range ct.cx.columnsMeta(ct.currentTable()) {
		if c.Name == field {
			return c, true
		}
	}
	return schemaColumn{}, false
}

// drainValueOptions applies completed relation-value fetches through the
// shared cache — see filterValueCache.drain. Pumped by Poll.
func (ct *ConfigureBinding) drainValueOptions() {
	ct.filterCache.drain(ct.clauses)
}

// commitDataOnly marks the doc dirty without rebuilding the wizard — for
// per-keystroke edits (a clause value) where a rebuild would steal focus.
func (ct *ConfigureBinding) commitDataOnly() {
	if ct.cx.commit != nil {
		ct.cx.commit()
	}
}

// addClause appends a constant clause on the first unfiltered field, through
// the filter panel (which owns Add condition).
func (ct *ConfigureBinding) addClause() {
	if ct.filterPanel == nil {
		return
	}
	ct.filterPanel.SetFields(ct.filterFields(ct.dataset()))
	ct.filterPanel.AddClause()
}

// refreshFilterCount refetches the filter panel's live match count; the
// panel hides the caption when no server is configured (no dead affordance).
func (ct *ConfigureBinding) refreshFilterCount(ds *models.Dataset) {
	if ct.filterPanel == nil {
		return
	}
	ct.filterPanel.SetDataset(ds)
	ct.filterPanel.RefreshCount()
}

// setFilterCount shows "n rows match" on the filter panel, or hides it.
func (ct *ConfigureBinding) setFilterCount(n int) {
	if ct.filterPanel != nil {
		ct.filterPanel.SetCount(n)
	}
}

// ---- Samples (container targets) ---------------------------------------

// Poll drains every in-flight async source. The wizard shows detached from
// the tree (as a dialog), so it gets no per-frame Update — the host pumps
// this from its own OnUpdate while the wizard is open.
func (ct *ConfigureBinding) Poll() {
	if ct.filterPanel != nil {
		ct.filterPanel.Poll()
	}
	ct.drainValueOptions()
	ct.pollValues()
	for _, p := range ct.targetPanels() {
		if poller, ok := p.(cards.BindPoller); ok {
			poller.Poll()
		}
	}
}

// ---- helpers ------------------------------------------------------------

// bindCaption builds a wrapped caption label — empty-state text for a
// dynamic host section.
func bindCaption(id, text string) *inputs.Label {
	l := inputs.NewLabel(id, text)
	l.Typography = theme.UITextStyleCaption
	l.Wrap = true
	return l
}

// bindableTemplateWidgets walks a container's item template (its first
// authored child) and returns the ids of every descendant with a bindable
// Input, plus "id (Type)" display labels, in document order.
func bindableTemplateWidgets(reg *catalog.Registry, doc *models.Document, nodeID string) (ids, labels []string) {
	node := doc.FindByID(nodeID)
	if node == nil || len(node.Children) == 0 {
		return nil, nil
	}
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if e := reg.Get(n.Type); e != nil && len(e.Inputs) > 0 {
			ids = append(ids, n.ID)
			labels = append(labels, fmt.Sprintf("%s (%s)", n.ID, n.Type))
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&node.Children[0])
	return ids, labels
}

// containerRowChoices lives in configure_binding.go.

// openBindingWizard opens the ConfigureBinding page as a modal for nodeID.
// Installed as Canvas.OpenBindingWizard, so it's only reachable through the
// gear the canvas shows on bindable widgets.
//
// The dialog wraps the designed ConfigureBinding page (SetContent) exactly like
// showNewProjectDialog wraps NewProjectDialog — the wizard is a real
// .glimmer.go page, not a hand-built body. A shown dialog is detached from
// the widget tree, so it gets no per-frame Update: the async fetches are
// pumped off the Designer's OnUpdate while the wizard is open, and content
// changes re-measure the dialog via a guarded Hide/Show.
func (d *Designer) openBindingWizard(nodeID string) {
	doc := d.canvas.Doc()
	if doc == nil {
		return
	}
	node := doc.FindByID(nodeID)
	if node == nil {
		return
	}
	// Value functions refresh on every wizard open so the mapping steps
	// offer the author's current helpers, not last session's.
	d.syncValueFuncs()
	e := d.registry.Get(node.Type)
	// Which dialog a widget gets is one table — bindTargetFor: a catalog
	// DataShape wins, then the widget-key flows, then the rows/options/value
	// fallback. A new widget arrives already routed by what it declares.
	target := bindTargetFor(e, node.Type)
	// Every target opens the one binding dialog now: the rail is the
	// target's row of bindStepTable and each step's body is the target's
	// panel. There are no per-target wizards left to route to.
	ct, shell := d.bindingDialog(nodeID, target)
	// A file inside the glimmer module cannot carry saved bindings (gowrite
	// refuses the models import as an import cycle), so say so on the Source
	// step instead of letting the wizard look settable: data for such files
	// stays code-owned (a bindData function calling a row-source function).
	// Picks still preview in-session; they are discarded if the file is saved.
	if isGlimmerModuleFile(d.canvas.Path) && ct.picker != nil {
		ct.picker.SetHint("This file lives in the glimmer module: bindings are code-owned (see bindData) and can't be saved here — picks preview only and are discarded on save.")
	}
	shell.show()
}

// firstPreviewRow is the first row the canvas's live table for nodeID holds,
// as field → display string — the Display step's Rich text preview reads its
// sample from it. Nil when the node has no live table or it holds no rows yet.
func (d *Designer) firstPreviewRow(nodeID string) map[string]string {
	cn := d.canvas.FindCanvasNode(nodeID)
	if cn == nil {
		return nil
	}
	tt := treeOf(cn.Widget)
	if tt == nil {
		return nil
	}
	nodes := tt.VisibleNodes()
	if len(nodes) == 0 || nodes[0].Record == nil {
		return nil
	}
	out := make(map[string]string, len(nodes[0].Record))
	for k, v := range nodes[0].Record {
		if v != nil {
			out[k] = fmt.Sprint(v)
		}
	}
	return out
}

// bindingDialog builds — but does not show — the one binding dialog for
// nodeID with target, inside the designer's wizard modal: the target sets the
// rail before Configure supplies the host context, so the dialog opens on the
// target's steps, subtitles and panels.
func (d *Designer) bindingDialog(nodeID string, target BindTarget) (*ConfigureBinding, *wizardShell) {
	ct := NewConfigureBinding()
	ct.SetTarget(target)
	// The Hierarchy step only applies to Trees — thread the node's widget
	// type so Configure can prune it everywhere else.
	targetType := ""
	if n := d.canvas.Doc().FindByID(nodeID); n != nil {
		targetType = n.Type
	}
	// The chrome — modal, close affordance, async pump, re-measure — is the
	// one thing the two binding wizards share, so it lives in wizardShell.
	shell := newWizardShell(d, "configure-data", dialogTitle(target, nodeID), ct, ct.Poll)
	// Every step's Done button is a terminal affordance — each ends the flow
	// exactly like the title-bar X (edits already committed live).
	shell.closeWhenFinished(ct.SubscribeFinished)

	ct.Configure(nodeID, bindingContext{
		doc: d.canvas.Doc,
		tables: func() []string {
			// Server schema is authoritative; fall back to the local .dsl when
			// the server is unreachable so the picker still populates offline.
			if t := d.queryTableNames(); len(t) > 0 {
				return t
			}
			return localSchemaTables()
		},
		columnsFor: func(table string) []string {
			if c := columnNames(d.schemaColumnsFor(table)); len(c) > 0 {
				return c
			}
			return localSchemaColumns(table)
		},
		template: func() (ids, labels []string) {
			return bindableTemplateWidgets(d.registry, d.canvas.Doc(), nodeID)
		},
		functionSources: func() []models.FuncSource { return d.rowSourcesInScope(nodeID) },
		columnsMeta:     func(table string) []schemaColumn { return d.schemaColumnsFor(table) },
		funcColumns:     func(recv, name string) []funcColumn { return d.funcSourceColumns(recv, name) },
		actionMethods:   d.actionMethodNames,
		previewRow:      func() map[string]string { return d.firstPreviewRow(nodeID) },
		rowBehavior: func(targetID string) *cards.SignalConnector {
			node := d.canvas.Doc().FindByID(targetID)
			if node == nil {
				return nil
			}
			// Provisioned exactly like the Connect tab's connector — same
			// registry, same handler/dialog discovery, same undo/dirty hooks —
			// then scoped to the row-level signals. Both surfaces author the
			// same doc.Wires; this one just shows the table's slice of them.
			sc := cards.NewSignalConnector("configure-row-behavior", d.registry, d.canvas.Doc())
			if d.canvas.Path != "" {
				byRecv := projectmethods.Scan(filepath.Dir(d.canvas.Path))
				sc.SetPageHandlers(byRecv[d.canvas.Doc().Root.Type])
			}
			sc.OnWireAdded = func(_ models.Wire) {
				pre := d.canvas.Doc().Clone()
				if n := len(pre.Wires); n > 0 {
					pre.Wires = pre.Wires[:n-1]
				}
				d.canvas.RecordSnapshot(pre, "Edit wires")
				d.canvas.FireMutate()
			}
			sc.OnWireRemoved = func(pre []models.Wire) {
				preDoc := d.canvas.Doc().Clone()
				preDoc.Wires = pre
				d.canvas.RecordSnapshot(preDoc, "Edit wires")
				d.canvas.FireMutate()
			}
			sc.OnWireEdited = func(pre []models.Wire) {
				preDoc := d.canvas.Doc().Clone()
				preDoc.Wires = pre
				d.canvas.RecordSnapshot(preDoc, "Edit wires")
				d.canvas.FireMutate()
			}
			// Wire edits rebuild the tree in place; re-measure the dialog so
			// the new rows gain bounds and paint (without this the rows area
			// paints blank until anything re-lays-out). Keystroke arg edits
			// never reach this hook — they rebuild nothing and keep focus.
			sc.OnStructureChanged = shell.relayout
			sc.SetSignalFilter(actionSignalsFor(target))
			sc.SetSource(targetID, node.Type)
			return sc
		},
		toolbarBehavior: func(sectionID string) *cards.SignalConnector {
			node := d.canvas.Doc().FindByID(sectionID)
			if node == nil {
				return nil
			}
			// Provisioned exactly like the Connect tab's connector — same
			// registry, same handler discovery, same undo/dirty hooks —
			// then scoped to the section (rescopeToolbarBehavior sets the
			// per-type filter). Each surface authors the same doc.Wires.
			sc := cards.NewSignalConnector("configure-toolbar-behavior", d.registry, d.canvas.Doc())
			if d.canvas.Path != "" {
				byRecv := projectmethods.Scan(filepath.Dir(d.canvas.Path))
				sc.SetPageHandlers(byRecv[d.canvas.Doc().Root.Type])
			}
			sc.OnWireAdded = func(_ models.Wire) {
				pre := d.canvas.Doc().Clone()
				if n := len(pre.Wires); n > 0 {
					pre.Wires = pre.Wires[:n-1]
				}
				d.canvas.RecordSnapshot(pre, "Edit wires")
				d.canvas.FireMutate()
			}
			sc.OnWireRemoved = func(pre []models.Wire) {
				preDoc := d.canvas.Doc().Clone()
				preDoc.Wires = pre
				d.canvas.RecordSnapshot(preDoc, "Edit wires")
				d.canvas.FireMutate()
			}
			sc.OnWireEdited = func(pre []models.Wire) {
				preDoc := d.canvas.Doc().Clone()
				preDoc.Wires = pre
				d.canvas.RecordSnapshot(preDoc, "Edit wires")
				d.canvas.FireMutate()
			}
			sc.OnStructureChanged = shell.relayout
			return sc
		},
		refable: func() []refableWidget {
			return refableWidgets(d.canvas.Doc(), nodeID, d.registry)
		},
		columnsForWidget: func(id string) []string {
			doc := d.canvas.Doc()
			if doc == nil {
				return nil
			}
			for i := range doc.Datasets {
				ds := &doc.Datasets[i]
				if ds.Target != id {
					continue
				}
				var out []string
				for _, c := range ds.Columns {
					if strings.TrimSpace(c.Field) != "" {
						out = append(out, c.Field)
					}
				}
				return out
			}
			return nil
		},
		rowWidgets:  func() []rowWidgetChoice { return containerRowChoices(d.registry) },
		reg:         d.registry,
		statesFor:   d.stepperWorkflowStates,
		statesForID: stepperWorkflowStatesForID,
		workflows:   listStepperWorkflows,
		kind:        kindForTarget(target),
		targetType:  targetType,
		commit: func() {
			d.canvas.FireMutate()
			d.canvas.Reset(d.canvas.Doc())
		},
		resize: shell.relayout,
	})
	// The Source step gains "New server table" when any fragment is
	// alterable — hidden otherwise, so the step never offers what the
	// server would refuse.
	ct.offerNewServerTable(d)
	return ct, shell
}
