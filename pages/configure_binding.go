package pages

import (
	"sort"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/workflowgraph"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ConfigureBinding is the root of pages/configure_binding.glimmer.go: the one
// binding dialog. Build() (in that file) lays out the stepper with one page
// per step of the dialog's vocabulary — Source · Filter · Bind · Actions —
// each holding a body slot and its nav row; the shell mounts the target's
// panel into each slot and wires it to the widget's Dataset.
//
// The shell owns the Stepper, the nav, the status line, and the commit model;
// a target (SetTarget) decides which steps the rail shows (BindSteps — steps
// the target lacks are absent, never disabled), what each step's subtitle
// says, and which panel fills each page (bindPanelFor). Panels never commit:
// the shell runs its commit path off each panel's Changed publisher.
//
// This file holds the constructor and the target/rail code: which steps the
// rail shows, which panel fills each step, and how steps prune and restore.
// The large step bodies (columns, filter clauses, hierarchy, aggregate,
// standalone, source choices, stepper record scope, toolbar selection) stay
// in configure_data.go.
//
// **invariant:** every mutation goes through the doc's dataset (resolved
// fresh by node id on each edit) followed by the host commit hook, so the
// canvas preview and the eventual save always see the same state.
// **invariant:** the rail is always a subsequence of BindSteps(Target()) in
// table order — runtime pruning (no dataset to filter, no row signals to
// wire) only removes steps, never reorders or adds foreign ones.
type ConfigureBinding struct {
	*core.BaseWidget

	// nodeID is the canvas node the dialog binds.
	nodeID string
	cx     bindingContext

	// bindTarget is the target kind the rail serves; targetSet records that
	// the host chose it (SetTarget) rather than leaving Configure to derive
	// it from the context's bind kind.
	bindTarget BindTarget
	targetSet  bool

	// columnsBody / behaviorBody are the rows target's own Bind and Actions
	// bodies (the field list and the row-signal connector), authored in
	// Build; mounted holds whichever body each step page currently shows.
	columnsBody  core.Widget
	behaviorBody core.Widget

	// behaviorEmpty is the Actions host's declared empty state, put back
	// whenever no connector is shown.
	behaviorEmpty *inputs.EmptyState

	mounted map[string]core.Widget

	// behaviorStep is the Actions step page, retained across prune/restore
	// like the Filter and Bind pages.
	behaviorStep core.Widget

	// subtitles records the caption each rail step shows beneath its name,
	// as applied from BindSteps.
	subtitles map[string]string

	// panels caches the per-target Bind and Actions panels bindPanelFor
	// built, keyed by (step, target): one panel per pair per dialog, so its
	// subscriptions never stack across rail rebuilds.
	panels map[panelKey]cards.BindPanel

	// template is the shared "which widget shows each row?" picker the graph
	// panel embeds (it reads the project's widget registry, so it stays
	// page-side and is attached to the panel's authored combo).
	template templatePicker

	// Handles resolved from Build() by the IDs authored in
	// configure_binding.glimmer.go. The Source step's
	// question lives in the shared DataSourcePicker (data_source_picker.go),
	// so this holds the picker, not its inner controls.
	stepper *inputs.Stepper
	picker  *DataSourcePicker

	// sourcePanel / filterPanel are the shared Source and Filter step bodies
	// (cards/bind_source_panel.go, cards/bind_filter_panel.go), mounted ahead
	// of each step's nav row. The picker sits in the source panel's slot; the
	// filter panel hosts the clause rows this page stamps.
	sourcePanel *cards.BindSourcePanel
	filterPanel *cards.BindFilterPanel

	// columnsStep / filterStep are the Columns and Filter step pages,
	// retained across prune/restore: RemoveStep detaches but never destroys,
	// so a standalone option target drops the steps and a returning query
	// source re-inserts the same pages (with their subscriptions intact).
	columnsStep core.Widget
	filterStep  core.Widget

	// aggColumn is the source panel's sum/avg column picker (value sinks
	// only), resolved for callers that assert its visibility.
	aggColumn *inputs.ComboBox

	// colsTree ("Tree8") is the Columns step: ONE list of every field the source
	// offers — a tick to use it, its name and type, and (where the target can
	// carry them) an editable header and a styling gear. Included fields sort to
	// the top and reorder by drag; excluded ones follow.
	colsTree *inputs.Tree

	// colRowIndex maps each INCLUDED colsTree row node back to its column index,
	// so a row-reorder drag (Tree.Designer.OnRowMoved) can permute the columns.
	// Excluded rows are absent — they have no column to move.
	colRowIndex map[*inputs.TreeNode]int

	// includedRows is how many rows at the top of colsTree are included columns;
	// a reorder that lands past them clamps back into the included run.
	includedRows int

	// rowFieldByNode maps each Columns row node to the field it carries, so a
	// double-click toggles the right field regardless of the row's display label.
	rowFieldByNode map[*inputs.TreeNode]string

	// colGearCol is the index of the gear column among colsTree's declared
	// columns, -1 when the target carries no gear.
	colGearCol int

	// colGear maps each row that shows a gear to the opener its click runs,
	// anchored on the clicked button (RowActionEvent.Cell).
	colGear map[*inputs.TreeNode]func(anchor core.Widget)

	// colRemovable reports whether unticking an included row removes its
	// column (action and computed rows): neither is a schema field, so there
	// is nothing to re-tick it from.
	colRemovable map[*inputs.TreeNode]bool

	// relExpanded remembers which relation groups the user opened, keyed by
	// relationship name. populateColumns rebuilds every node on each commit, so
	// without this a tick inside a group would collapse the group it was in.
	relExpanded map[string]bool

	// relNodeName names each relation group's row node. A group row carries no
	// Label — the Tree paints node.Label into column 0 for a cell-less row, which
	// would repeat the name outside the Field column — so its identity lives
	// here instead.
	relNodeName map[*inputs.TreeNode]string

	// displayPopover is the per-column popover a Columns row's gear opens —
	// styling for a bound field (openColumnDisplay), handler wiring for an
	// action column (openColumnAction). Only one is ever open.
	displayPopover *inputs.Popover

	// addActionCol adds an unbound per-row Button column. Shown only for a
	// target that can carry one.
	addActionCol *inputs.Button

	// rowBehavior is the embedded SignalConnector the cx.rowBehavior factory
	// built — the actual Connect-tab widget, filtered to the row-level
	// signals. Nil when the host offers none (its step is then dropped).
	rowBehavior *cards.SignalConnector

	clausesHost *inputs.Container
	filterCount *inputs.Label
	// clauses are the live filter-clause editors, one per EDITABLE ds.Filter
	// entry — the constant / widget / context operands. They own the edit
	// state; persistFilters collects them back into ds.Filter.
	clauses []*filterClauseRow
	// passFilter carries the ds.Filter entries the step doesn't edit — a
	// switch-gated derived clause, a record-scope operand — so
	// opening the wizard never destroys what it can't show. persistFilters
	// merges them back untouched.
	passFilter map[string]models.Ref

	// valueCache warms Constant-operand value pickers (shared filter-clause
	// machinery — see filter_clause_list.go): enum values synchronously,
	// foreign-key rows async via Poll. Reset on table switch so a shared
	// field name can't reuse the wrong table's values.
	filterCache filterValueCache

	// Nav buttons, resolved once in wire(): refreshNav hides the Continue on
	// whichever step is currently last (steps prune per target) and makes the
	// Done solid only there — every earlier step keeps Continue solid with a
	// Text Done. Each step owns its own pair; edits apply live, Done only closes.
	sourceNext   *inputs.Button
	filterNext   *inputs.Button
	columnsNext  *inputs.Button
	sourceDone   *inputs.Button
	filterDone   *inputs.Button
	columnsDone  *inputs.Button
	behaviorDone *inputs.Button
	// Hierarchy step handles (code-built page — see
	// configure_data_hierarchy.go): the retained step plus its live hosts.
	// hierarchyDone joins refreshNav so the Done goes solid on the last step.
	hierarchyStep    core.Widget
	hierarchyHost    *inputs.Container
	hierarchyHelp    *inputs.Label
	hierarchyAdd     *inputs.Button
	hierarchyFlatten *inputs.Button
	hierarchyDone    *inputs.Button

	// tableOptions is the source combo's current option list (server + local
	// schema), so a kind switch can read the selected table by index.
	tableOptions []string

	// funcSources is the Function Call combo's current option list (in-scope
	// row-source functions), so a pick reads the chosen FuncSource by index.
	funcSources []models.FuncSource

	// toolbarSelected is the toolbar section the Content and Actions steps
	// follow; empty means nothing selected yet. Owned by the shell, driven
	// by the Sections panel's selection.
	toolbarSelected string

	// stepperExplicit overrides auto-resolution when the ticket table names
	// no workflow on its own. Wizard-instance state (not a session map): it
	// dies with the modal, while the seeded step keys carry the workflow
	// permanently.
	stepperExplicit    workflowgraph.WorkflowID
	stepperHasExplicit bool

	// extraPages are the step pages Build() declares for rail steps the rows
	// rail does not use (Sections, Content, Steps, Fields, Pages — like the
	// Hierarchy page), resolved by id in buildExtraStepPages. Each holds its
	// body slot plus nav row.
	extraPages map[string]*extraStepPage

	// finished fires when the user ends the wizard from any step's Done
	// button. Edits already committed live, so the host only has to dismiss
	// the modal — there is nothing to apply on close.
	finished core.Publisher[struct{}]
}

// extraStepPage is one step page declared in Build and resolved by id: the
// step's container plus its nav buttons, so refreshNav can walk it like a
// designed step.
type extraStepPage struct {
	page core.Widget
	back *inputs.Button
	next *inputs.Button
	done *inputs.Button
}

// ConfigureData is the pre-rename name of the one binding dialog.
//
// Deprecated: use ConfigureBinding. Kept for one release so external
// .glimmer.go files that name it keep parsing.
type ConfigureData = ConfigureBinding

// NewConfigureBinding constructs the dialog: seeds the base widget, runs
// Build() (the designer-authored layout), then resolves the widget handles.
// Nullary so the project-widget builder can still preview it on the canvas;
// the host calls Configure to bind it to a selection.
func NewConfigureBinding() *ConfigureBinding {
	ct := &ConfigureBinding{BaseWidget: core.NewBaseWidget("configure-data")}
	ct.Build()
	ct.wire()
	return ct
}

// NewConfigureData constructs the binding dialog under its pre-rename name.
//
// Deprecated: use NewConfigureBinding. Kept for one release so external
// .glimmer.go files that name it keep parsing.
func NewConfigureData() *ConfigureBinding { return NewConfigureBinding() }

// SubscribeFinished registers fn to run when the dialog's Done button ends
// the flow; the host uses it to dismiss the modal. Returns an unsubscribe
// handle.
func (ct *ConfigureBinding) SubscribeFinished(fn func()) func() {
	return ct.finished.Subscribe(func(struct{}) { fn() })
}

// ---- Target and rail -----------------------------------------------------

// Target reports the target kind the dialog serves.
func (ct *ConfigureBinding) Target() BindTarget { return ct.bindTarget }

// SetTarget points the dialog at target: the rail is rebuilt from
// BindSteps(target), each present step's page gets the target's panel, and
// every step's subtitle is the target's. A host calls it before Configure;
// without it Configure derives the target from the context's bind kind.
func (ct *ConfigureBinding) SetTarget(target BindTarget) {
	ct.bindTarget = target
	ct.targetSet = true
	ct.applyRail()
	if ct.cx.doc == nil {
		return // Configure finishes the job once the host context arrives
	}
	ct.cx.kind = kindForTarget(target)
	ct.refreshOptionSteps()
	ct.Rebuild()
}

// targetForKind is the target a bind kind serves when the host named none.
func targetForKind(k bindKind) BindTarget {
	switch k {
	case bindItems:
		return TargetContainer
	case bindOptions:
		return TargetOptions
	case bindValue:
		return TargetValue
	}
	return TargetRows
}

// kindForTarget is the bind kind the column logic reads for target: the rows
// family's own kinds, else rows (a target whose Bind step is its own panel
// never reaches the column logic).
func kindForTarget(t BindTarget) bindKind {
	switch t {
	case TargetContainer:
		return bindItems
	case TargetOptions:
		return bindOptions
	case TargetValue:
		return bindValue
	}
	return bindRows
}

// columnsBound reports whether the Bind step shows the rows family's field
// list (and so whether the column logic runs at all).
func (ct *ConfigureBinding) columnsBound() bool {
	return ct.mounted[StepBind] == ct.columnsBody && ct.stepPresent(StepBind)
}

// bindPanelFor is the panel registry: the body that fills step's page for
// target. A switch, not reflection — a target joins the dialog by gaining
// its rows here. Nil means the dialog does not serve the pair; such a step is
// absent from the rail (TestBindPanelFor_Matrix proves every pair of a served
// target resolves).
func (ct *ConfigureBinding) bindPanelFor(step BindStep, target BindTarget) core.Widget {
	switch step.Name {
	case StepSource:
		switch target {
		case TargetRows, TargetOptions, TargetValue, TargetContainer, TargetBoard, TargetGraph, TargetDiagram, TargetChart, TargetButtonGroup, TargetStepper, TargetCondition, TargetNotifications, TargetTimeline:
			return ct.sourcePanel
		}
	case StepFilter:
		switch target {
		case TargetRows, TargetOptions, TargetValue, TargetContainer, TargetBoard, TargetGraph, TargetDiagram, TargetChart, TargetButtonGroup, TargetNotifications, TargetTimeline:
			return ct.filterPanel
		}
	case StepBind:
		switch target {
		case TargetRows, TargetOptions:
			return ct.columnsBody
		case TargetContainer:
			return ct.targetPanel(step.Name, target, ct.newContainerPanel)
		case TargetButtonGroup:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewButtonGroupBindPanel(env) })
		case TargetBoard:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewBoardBindPanel(env) })
		case TargetGraph:
			return ct.targetPanel(step.Name, target, ct.newGraphPanel)
		case TargetDiagram:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewDiagramBindPanel(env) })
		case TargetChart:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewChartBindPanel(env) })
		case TargetNotifications:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewNotificationsBindPanel(env) })
		case TargetTimeline:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewTimelineBindPanel(env) })
		}
	case StepActions:
		switch target {
		case TargetRows, TargetContainer, TargetButtonGroup, TargetToolbar, TargetNotifications:
			return ct.behaviorBody
		case TargetBoard:
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewBoardMovesPanel(env) })
		}
	case StepSections:
		if target == TargetToolbar {
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewToolbarSectionsPanel(env) })
		}
	case StepContent:
		if target == TargetToolbar {
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewToolbarContentPanel(env) })
		}
	case StepSteps:
		if target == TargetStepper {
			return ct.targetPanel(step.Name, target, ct.newStepperPanel)
		}
	case StepFields:
		if target == TargetCondition {
			return ct.targetPanel(step.Name, target, func(env cards.BindEnv) cards.BindPanel { return cards.NewConditionFieldsPanel(env) })
		}
	}
	return nil
}

// shellServes reports whether the one dialog serves target end to end; the
// tab target still binds per-tab through its own flow.
func shellServes(target BindTarget) bool {
	switch target {
	case TargetRows, TargetOptions, TargetValue, TargetContainer, TargetBoard, TargetGraph, TargetDiagram, TargetChart, TargetButtonGroup, TargetToolbar, TargetStepper, TargetCondition, TargetNotifications, TargetTimeline:
		return true
	}
	return false
}

// actionSignalsFor parametrises the shared Actions body: row targets wire
// row clicks, button rails wire member clicks plus the group signals, notice
// feeds wire their action/dismiss/read signals. Same panel, different signal
// names — never a fork.
func actionSignalsFor(target BindTarget) []string {
	if target == TargetButtonGroup {
		return []string{"Clicked", "Changed", "ActionPressed"}
	}
	if target == TargetNotifications {
		return []string{"ActionTapped", "Dismissed", "MarkedRead", "RowClicked"}
	}
	return []string{"RowClicked", "Activated", "RowAction"}
}

// newContainerPanel builds the container's Bind panel with the shared
// template picker attached to its row-widget combo.
func (ct *ConfigureBinding) newContainerPanel(env cards.BindEnv) cards.BindPanel {
	p := cards.NewContainerBindPanel(env)
	ct.template.Attach(p.WidgetCombo(), p.WidgetOptions(), p.WidgetHelp())
	ct.template.Wire()
	ct.bindTemplate()
	p.AttachTemplate(&ct.template)
	return p
}

// newGraphPanel builds the graph's Bind panel with the shared template
// picker attached to its node-widget combo.
func (ct *ConfigureBinding) newGraphPanel(env cards.BindEnv) cards.BindPanel {
	p := cards.NewGraphBindPanel(env)
	ct.template.Attach(p.WidgetCombo(), p.WidgetOptions(), p.WidgetHelp())
	ct.template.Wire()
	ct.bindTemplate()
	p.AttachTemplate(&ct.template)
	return p
}

// bindTemplate targets the template picker at the bound node with the host's
// closures, once the host context exists.
func (ct *ConfigureBinding) bindTemplate() {
	if ct.cx.doc == nil {
		return
	}
	ct.template.Bind(ct.nodeID, templatePickerHost{
		Doc:           ct.cx.doc,
		RowWidgets:    ct.cx.rowWidgets,
		SourceColumns: ct.graphSourceColumns,
		Commit:        ct.commit,
		HelpText:      graphWidgetHelpText,
	})
}

// graphSourceColumns returns the node source's columns for the template
// picker: a function source's declared fields, else the typed-or-bare table
// view both stamping flows share.
func (ct *ConfigureBinding) graphSourceColumns() ([]schemaColumn, bool) {
	if ds := ct.dataset(); ds != nil && ds.SourceFunc != nil && ct.cx.funcColumns != nil {
		var out []schemaColumn
		for _, c := range ct.cx.funcColumns(ds.SourceFunc.Recv, ds.SourceFunc.Name) {
			if c.Field != "" {
				out = append(out, schemaColumn{Name: c.Field})
			} else if c.Name != "" {
				out = append(out, schemaColumn{Name: c.Name})
			}
		}
		return out, false
	}
	return templateSourceColumns(ct.cx.columnsMeta, ct.currentTable(), ct.cx.columnsFor)
}

// graphWidgetHelpText is the caption under the graph's node-widget combo:
// what the pick does, or why it offers nothing (no source yet, no host
// discovery, or no widget whose input fits the source's columns).
func graphWidgetHelpText(ds *models.Dataset, cols []schemaColumn, typed bool, n int) string {
	switch {
	case ds == nil:
		return "Pick a data source first — widgets that fit its rows appear here."
	case n == 0 && !typed:
		return "No node widget is reachable. The host offers the project widgets that declare a bindable input."
	case n == 0:
		return "No node widget fits this source. Declare a record input on the widget to offer it here."
	default:
		return "Each row stamps one node of these. The widget's fields map to the source columns in the inspector."
	}
}

// containerRowChoices lists the project widgets offerable as a container's
// row template, in a stable order. The shell's template picker builds from
// it.
func containerRowChoices(reg *catalog.Registry) []rowWidgetChoice {
	var out []rowWidgetChoice
	for name := range projectwidgets.Builders {
		if projectwidgets.DialogBuilders[name] {
			continue
		}
		e := reg.Get(name)
		if e == nil || len(e.Inputs) == 0 {
			continue
		}
		out = append(out, rowWidgetChoice{Type: name, InputType: e.Inputs[0].Type})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })
	return out
}

// stepPage is the stepper page (body slot plus nav row) for a step name. The
// pages are retained across prune/restore: RemoveStep detaches a page but
// never destroys it, so a returning step re-inserts the same page with its
// subscriptions intact.
func (ct *ConfigureBinding) stepPage(name string) core.Widget {
	switch name {
	case StepSource:
		return core.FindByID(ct, "SourceStep")
	case StepFilter:
		return ct.filterStep
	case StepBind:
		return ct.columnsStep
	case StepActions:
		return ct.behaviorStep
	}
	if ct.extraPages != nil {
		if ep, ok := ct.extraPages[name]; ok {
			return ep.page
		}
	}
	return nil
}

// buildExtraStepPages resolves the step pages Build() declares for the rail
// steps the rows rail does not use (toolbar Sections/Content, stepper Steps,
// condition Fields, tabs Pages), wires their nav once so subscriptions never
// stack, and takes each page off the stepper: applyRail re-inserts the ones
// the target's rail has, so a fresh dialog shows only the four designed steps.
func (ct *ConfigureBinding) buildExtraStepPages() {
	if ct.extraPages == nil {
		ct.extraPages = map[string]*extraStepPage{}
	}
	for _, name := range []string{StepSections, StepContent, StepSteps, StepFields, StepPages} {
		ep := ct.resolveExtraStepPage(name)
		if ep == nil {
			continue
		}
		ct.extraPages[name] = ep
		ct.removeStepByLabel(name)
	}
}

// resolveExtraStepPage finds one declared step page (<name>Step) and its nav
// buttons (<name>Back, <name>Done, <name>Next) and wires the buttons. Nil when
// Build did not declare the page.
func (ct *ConfigureBinding) resolveExtraStepPage(name string) *extraStepPage {
	page, _ := core.FindByID(ct, name+"Step").(*inputs.Container)
	if page == nil {
		return nil
	}
	back, _ := core.FindByID(page, name+"Back").(*inputs.Button)
	done, _ := core.FindByID(page, name+"Done").(*inputs.Button)
	next, _ := core.FindByID(page, name+"Next").(*inputs.Button)
	if back != nil {
		back.SubscribeClicked(func() { ct.stepper.Back() })
	}
	if done != nil {
		done.SubscribeClicked(func() { ct.finished.Publish(struct{}{}) })
	}
	if next != nil {
		next.SubscribeClicked(func() { ct.stepper.Next() })
	}
	return &extraStepPage{page: page, back: back, next: next, done: done}
}

// mountBody makes body the content of step's page's declared <page>Panel
// Container: it replaces the empty state or the previous body, whose unmount
// handlers run as before. The rows family's own bodies are declared on the
// page beside the panel instead (declaredBody): mounting one shows it and
// parks the panel, mounting any other body shows the panel with it and hides
// the declared body, so the page renders exactly one body either way. No-op
// when the page already shows body.
func (ct *ConfigureBinding) mountBody(step string, body core.Widget) {
	page := ct.stepPage(step)
	if page == nil || body == nil || ct.mounted[step] == body {
		return
	}
	panel, _ := core.FindByID(page, page.ID()+"Panel").(*inputs.Container)
	if panel == nil {
		return
	}
	declared := ct.declaredBody(step)
	if declared != nil && declared == body {
		declared.Base().SetVisible(true)
		panel.SetVisible(false)
	} else {
		if declared != nil {
			declared.Base().SetVisible(false)
		}
		panel.SetContent(body)
		panel.SetVisible(true)
	}
	ct.mounted[step] = body
}

// declaredBody is the body Build declares on the step page itself rather than
// mounting through its panel: the rows family's Bind field list (ColumnsBody)
// and Actions connector body (BehaviorBody). Nil for every other step.
func (ct *ConfigureBinding) declaredBody(step string) core.Widget {
	switch step {
	case StepBind:
		return ct.columnsBody
	case StepActions:
		return ct.behaviorBody
	}
	return nil
}

// stepPresent reports whether the stepper currently shows the step labelled
// label. The rail prunes per target and per source, so callers address steps
// by label.
func (ct *ConfigureBinding) stepPresent(label string) bool {
	if ct.stepper == nil {
		return false
	}
	for i := 0; i < ct.stepper.Count(); i++ {
		if ct.stepper.StepLabel(i) == label {
			return true
		}
	}
	return false
}

// removeStepByLabel detaches the named step; its page survives for a later
// re-insert. No-op when absent.
func (ct *ConfigureBinding) removeStepByLabel(label string) {
	if ct.stepper == nil {
		return
	}
	for i := 0; i < ct.stepper.Count(); i++ {
		if ct.stepper.StepLabel(i) == label {
			ct.stepper.RemoveStep(i)
			return
		}
	}
}

// stepInsertIndex returns the canonical position for label: the count of its
// predecessors in the target's rail (BindSteps order) currently present. A
// label the rail does not know (the Tree-only Hierarchy step) lands after
// every present rail step.
func (ct *ConfigureBinding) stepInsertIndex(label string) int {
	want := 0
	for _, s := range BindSteps(ct.bindTarget) {
		if s.Name == label {
			break
		}
		if ct.stepPresent(s.Name) {
			want++
		}
	}
	return want
}

// restoreStep re-inserts the named step at its rail position when the target
// has it and this host can fill it. Idempotent.
func (ct *ConfigureBinding) restoreStep(label string) {
	if ct.stepper == nil || ct.stepPresent(label) {
		return
	}
	for _, s := range BindSteps(ct.bindTarget) {
		if s.Name != label || !ct.stepLive(s) {
			continue
		}
		ct.mountBody(s.Name, ct.bindPanelFor(s, ct.bindTarget))
		ct.stepper.InsertStep(ct.stepInsertIndex(label), label, ct.stepPage(label))
		ct.refreshSubtitles()
		return
	}
}

// stepLive reports whether this host can fill step for the current target:
// the registry resolves a body, and the body has something to show here.
// The shared Actions body needs the host's connector factory.
func (ct *ConfigureBinding) stepLive(step BindStep) bool {
	if ct.bindPanelFor(step, ct.bindTarget) == nil {
		return false
	}
	if step.Name == StepActions && (ct.bindTarget == TargetRows || ct.bindTarget == TargetContainer || ct.bindTarget == TargetButtonGroup || ct.bindTarget == TargetNotifications) && ct.rowBehavior == nil {
		// The connector arrives in Configure; before it does (SetTarget runs
		// first) the step still counts as live so the rail builds it.
		if ct.cx.doc == nil {
			return true
		}
		return false
	}
	return true
}

// applyRail rebuilds the rail from BindSteps(Target()): steps the target
// lacks (or this host cannot fill) are removed, the rest get the target's
// body and are (re)inserted in table order, and every step carries the
// target's subtitle. Source-driven pruning (refreshOptionSteps) runs after.
func (ct *ConfigureBinding) applyRail() {
	if ct.stepper == nil {
		return
	}
	want := map[string]bool{}
	for _, s := range BindSteps(ct.bindTarget) {
		if ct.stepLive(s) {
			want[s.Name] = true
		}
	}
	for i := ct.stepper.Count() - 1; i >= 0; i-- {
		if !want[ct.stepper.StepLabel(i)] {
			ct.stepper.RemoveStep(i)
		}
	}
	for _, s := range BindSteps(ct.bindTarget) {
		if !want[s.Name] {
			continue
		}
		ct.mountBody(s.Name, ct.bindPanelFor(s, ct.bindTarget))
		if !ct.stepPresent(s.Name) {
			ct.stepper.InsertStep(ct.stepInsertIndex(s.Name), s.Name, ct.stepPage(s.Name))
		}
	}
	if ct.filterPanel != nil {
		ct.filterPanel.SetPrompt(ct.filterPrompt())
	}
	ct.refreshSubtitles()
}

// refreshSubtitles writes each present step's subtitle (the target's row of
// the steps table) beneath its name. Re-run after every insert: a re-inserted
// step is a fresh rail node.
func (ct *ConfigureBinding) refreshSubtitles() {
	if ct.stepper == nil {
		return
	}
	ct.subtitles = map[string]string{}
	for _, s := range BindSteps(ct.bindTarget) {
		for i := 0; i < ct.stepper.Count(); i++ {
			if ct.stepper.StepLabel(i) == s.Name {
				ct.stepper.SetStepOptional(i, s.Subtitle)
				ct.subtitles[s.Name] = s.Subtitle
			}
		}
	}
}

// stepSubtitle reports the subtitle the rail shows under label ("" when the
// step is absent).
func (ct *ConfigureBinding) stepSubtitle(label string) string { return ct.subtitles[label] }

// refreshOptionSteps prunes steps with no dataset to query. A standalone
// option target drops Bind and Filter (both lists are empty with no dataset —
// the Source step's manual editor plus its Done are the whole standalone
// flow). Every other kind drops Filter only: with no dataset there is nothing
// to filter, while Bind keeps its "pick a source first" guidance and Actions
// keeps any row wiring the host offers. Restores the same pages when a query
// source returns. Idempotent, so kind switches land cleanly from either side.
func (ct *ConfigureBinding) refreshOptionSteps() {
	if ct.stepper == nil {
		return
	}
	if ct.cx.kind == bindOptions {
		if ct.standaloneOptions() {
			ct.removeStepByLabel("Bind")
			ct.removeStepByLabel("Filter")
			return
		}
		ct.restoreStep(StepBind)
		ct.restoreStep(StepFilter)
		return
	}
	if ct.dataset() == nil {
		ct.removeStepByLabel(StepFilter)
		return
	}
	ct.restoreStep(StepFilter)
}
