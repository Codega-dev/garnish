package pages

import (
	"strings"

	"example.com/garnish/app/catalog"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// bind_targets is the hardcoded steps-per-target table for the unified
// Configure data dialog (design configure-data-unified, rounds 1–3).
//
// One step vocabulary — Source · Filter · Bind · Actions · Pages — where a
// target changes a step's subtitle and its rows, never its name. Steps a
// target cannot use are absent, never disabled. There is no Preview step:
// the canvas draws the widget's own Preview() offline, and captured sample
// snapshots were cut (no sample_rows anywhere in the design file).
//
// needs_actions is deliberately hardcoded here rather than declared on the
// catalog entry (round-3 ruling): when a plugin ships a twelfth target,
// this table gains a row in a code change. The table itself is the answer,
// so the Shell board's matrix is generated from it, never kept by hand.

// BindStep names the dialog's step vocabulary. The rail shows a step's Name
// with the target's subtitle beneath it ("Bind · Columns"). Two flows keep
// their own names for steps that are not row bindings at all: the stepper's
// Steps (a record scope synced to workflow states, not a dataset) and the
// condition's Fields (a column list with kinds, not rows).
type BindStep struct {
	Name     string
	Subtitle string
}

// Step names — the only step names the row-binding dialog may show.
const (
	StepSource  = "Source"
	StepFilter  = "Filter"
	StepBind    = "Bind"
	StepActions = "Actions"
	StepPages   = "Pages"
	// StepSteps is the stepper's rail step: one ticket row bound to workflow
	// states. Not a dataset step — the stepper binds a record scope.
	StepSteps = "Steps"
	// StepFields is the condition's list step: columns with kinds, no rows.
	StepFields = "Fields"
	// StepSections is the toolbar's section step: the bar's groups,
	// dividers, and embedded widgets in order, with per-section fold
	// policy. Not a dataset step — the bar binds no query itself; its
	// sections bind through their own flows.
	StepSections = "Sections"
	// StepContent is the toolbar's inline section editor: member buttons
	// for group sections, options for option-widget sections. Not a
	// dataset step either — content is authored, then bound per section.
	StepContent = "Content"
)

// BindTarget is one bindable target kind the dialog serves. Wiki fence
// blocks are out of scope (a document, not a canvas node — no binding),
// so there is no fence target here.
type BindTarget int

const (
	// TargetRows is a rows collection: Tree, Table, List.
	TargetRows BindTarget = iota
	// TargetOptions is an option list: ComboBox, RadioButton, Checkbox.
	// Choices come from rows; a choice is not a row a person acts on, so
	// there is no Actions step.
	TargetOptions
	// TargetValue is a value sink: Label, Badge. One scalar aggregate of
	// a query, shown on the canvas target itself. Clicks wire in the
	// Connect tab (widget-level), so there is no row Actions step.
	TargetValue
	// TargetContainer is a layout stamping a template per row: Container
	// and siblings. Field→template-widget mapping otherwise lives in the
	// inspector; the Bind step seeds the first binding.
	TargetContainer
	// TargetBoard is a Kanban: lanes are data values routed from rows.
	// A lane-drag is a write-field action the widget may refuse over a
	// WIP cap before the action runs; the Moves step authors that mapping.
	TargetBoard
	// TargetGraph stamps one node per row and connects an edges query.
	// Pins persist via Omni (two writable number columns); the Pins card
	// is absent for Function/Manual origins, which have nothing to write
	// back to. Node templates carry no per-row wiring yet, so there is no
	// Actions step.
	TargetGraph
	// TargetDiagram is a UML diagram: one class per row plus typed
	// associations. Attributes read the class row's own Omni fields —
	// no child join, no nested source. Methods are out (may return later).
	// Conditional formatting is inspector-only; Bind never paints. Classes
	// render from data (no widgets, no signals), so there is no Actions step.
	TargetDiagram
	// TargetChart binds bucketed time series, not rows. The Bind step holds
	// the Window card and the Plot card. A plotted point is not acted on,
	// so there is no Actions step.
	TargetChart
	// TargetTabs binds TabView headers to a source. Each tab page keeps its
	// own sub-binding via the Pages step — the per-tab dialog, mocked by
	// the stepper's per-step binding today.
	TargetTabs
	// TargetStepper syncs its rail to a ticket workflow's states; each step
	// binds the ticket record. It binds a record scope, not a dataset, so
	// its rail is Source · Steps rather than the dataset vocabulary.
	TargetStepper
	// TargetCondition builds a field list with kinds, not rows: which
	// columns may be compared. A field list is not acted on.
	TargetCondition
	// TargetButtonGroup binds a button rail: each row's label becomes one
	// destination button (query, function, or the manual member list), and
	// clicks wire per button (manual OnClick names) plus the group signals
	// Changed / ActionPressed. Unlike options — picked, not acted on — a rail
	// keeps its Actions step in every mode.
	TargetButtonGroup
	// TargetToolbar binds a toolbar bar: its sections (groups, dividers,
	// embedded widgets) are managed, edited inline, and wired per section.
	// The bar itself binds no dataset — sections bind through their own
	// flows — so its rail is Sections · Content · Actions, with the Actions
	// step scoping the SignalConnector per section.
	TargetToolbar
	// TargetNotifications is a notification feed: one row per notice copy
	// from the known Notifications table. A feed is rows with a fixed
	// vocabulary — Bind is a field mapping prefilled by name, not a column
	// picker — and its Filter speaks audience (who the notices are for) on
	// top of ordinary conditions.
	TargetNotifications
	// TargetTimeline is an event feed: one event per row. Bind maps the
	// event's fields — actor, action, target, title, body, time — plus a
	// mark value list routing each event's icon and tone by its mark value.
	// A feed reads an Omni table only; an event is not a row a person acts
	// on, so there is no Actions step.
	TargetTimeline
)

// bindStepTable is the whole matrix: one entry per target, steps in rail
// order. Pages comes last for the two targets that have it.
var bindStepTable = map[BindTarget][]BindStep{
	TargetRows: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Columns"},
		{Name: StepActions, Subtitle: "Row actions"},
	},
	TargetOptions: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Option label"},
	},
	TargetValue: {
		{Name: StepSource, Subtitle: "Omni · aggregate"},
		{Name: StepFilter, Subtitle: "Conditions"},
	},
	TargetContainer: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Template"},
		{Name: StepActions, Subtitle: "Row actions"},
	},
	TargetBoard: {
		{Name: StepSource, Subtitle: "Omni · function"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Cards & Lanes"},
		{Name: StepActions, Subtitle: "Moves"},
	},
	TargetGraph: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepFilter, Subtitle: "Constants"},
		{Name: StepBind, Subtitle: "Nodes · Pins · Edges"},
	},
	TargetDiagram: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepFilter, Subtitle: "Constants"},
		{Name: StepBind, Subtitle: "Classes · Associations"},
	},
	TargetChart: {
		{Name: StepSource, Subtitle: "Omni series"},
		{Name: StepFilter, Subtitle: "Slice"},
		{Name: StepBind, Subtitle: "Window & Plot"},
	},
	TargetTabs: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepPages, Subtitle: "Per-tab binding"},
	},
	TargetStepper: {
		{Name: StepSource, Subtitle: "Ticket workflow"},
		{Name: StepSteps, Subtitle: "Rail & record"},
	},
	TargetCondition: {
		{Name: StepSource, Subtitle: "Omni table"},
		{Name: StepFields, Subtitle: "Fields"},
	},
	TargetButtonGroup: {
		{Name: StepSource, Subtitle: "Omni · function · manual"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Button label"},
		{Name: StepActions, Subtitle: "Button actions"},
	},
	TargetToolbar: {
		{Name: StepSections, Subtitle: "Bar sections"},
		{Name: StepContent, Subtitle: "Section content"},
		{Name: StepActions, Subtitle: "Section actions"},
	},
	TargetNotifications: {
		{Name: StepSource, Subtitle: "Notifications table"},
		{Name: StepFilter, Subtitle: "Audience & conditions"},
		{Name: StepBind, Subtitle: "Notice fields"},
		{Name: StepActions, Subtitle: "Notice actions"},
	},
	TargetTimeline: {
		{Name: StepSource, Subtitle: "Omni table"},
		{Name: StepFilter, Subtitle: "Conditions"},
		{Name: StepBind, Subtitle: "Event fields"},
	},
}

// bindTargetFor resolves which binding flow a widget wants: the declaration
// on the widget (catalog DataShape) wins, then the widget-key flows
// (container, stepper, graph), then the rows/options/value fallback — the
// same order openBindingWizard routes in. A nil entry reads as rows.
// Keeping this beside the matrix (instead of scattered across openBindingWizard)
// means a new widget answers "which dialog?" in one place.
func bindTargetFor(e *catalog.Entry, nodeType string) BindTarget {
	if e != nil {
		switch e.DataShape {
		case glimcat.DataShapeSeries:
			return TargetChart
		case glimcat.DataShapeBoard:
			return TargetBoard
		case glimcat.DataShapeDiagram:
			return TargetDiagram
		case glimcat.DataShapeSchema:
			return TargetCondition
		case glimcat.DataShapeOptions:
			return TargetOptions
		case glimcat.DataShapeValue:
			return TargetValue
		case glimcat.DataShapeNotifications:
			return TargetNotifications
		}
		if e.RegistryKey() == "*inputs.Container" {
			return TargetContainer
		}
		if e.RegistryKey() == "*inputs.Stepper" {
			return TargetStepper
		}
		if e.RegistryKey() == "*graphs.Graph" {
			return TargetGraph
		}
		if e.RegistryKey() == "*inputs.ButtonGroup" {
			return TargetButtonGroup
		}
		if e.RegistryKey() == "*inputs.Toolbar" {
			return TargetToolbar
		}
		if e.RegistryKey() == "*inputs.Timeline" {
			return TargetTimeline
		}
	}
	switch bindKindFor(e, nodeType) {
	case bindOptions:
		return TargetOptions
	case bindValue:
		return TargetValue
	default:
		return TargetRows
	}
}

// BindSteps returns the rail for target in order. The returned slice is a
// copy — callers may not mutate the table.
func BindSteps(target BindTarget) []BindStep {
	steps := bindStepTable[target]
	out := make([]BindStep, len(steps))
	copy(out, steps)
	return out
}

// NeedsActions reports whether target gets an Actions step. Hardcoded by
// ruling: row-level behaviour is authored for rows collections (row clicks,
// action columns), stamping containers (template signals), boards (moves),
// and button rails (per-button actions plus group signals). Everything else
// wires elsewhere or not at all.
func NeedsActions(target BindTarget) bool {
	for _, s := range bindStepTable[target] {
		if s.Name == StepActions {
			return true
		}
	}
	return false
}

// AllBindTargets lists every target the dialog serves, in table order.
func AllBindTargets() []BindTarget {
	return []BindTarget{
		TargetRows,
		TargetOptions,
		TargetValue,
		TargetContainer,
		TargetBoard,
		TargetGraph,
		TargetDiagram,
		TargetChart,
		TargetTabs,
		TargetStepper,
		TargetCondition,
		TargetButtonGroup,
		TargetToolbar,
		TargetNotifications,
		TargetTimeline,
	}
}

// SourceModes is the subset of source origins the Source step offers a
// target. Most targets offer every origin; a target whose query needs an
// omni table (a series, a field list) drops Function, and a record scope
// (a stepper) adds the Ticket-workflow card.
type SourceModes struct {
	Table         bool
	Standalone    bool
	Function      bool
	Workflow      bool
	Notifications bool
}

// SourceModesFor reports the source origins the Source step offers target.
func SourceModesFor(target BindTarget) SourceModes {
	switch target {
	case TargetNotifications:
		// A feed reads one known table; Standalone unbinds; a function
		// cannot be addressed to the caller.
		return SourceModes{Table: true, Standalone: true, Notifications: true}
	case TargetChart:
		// A series needs an omni table — no function or standalone origin.
		return SourceModes{Table: true}
	case TargetCondition:
		// A field list needs typed columns — tables only; Standalone
		// unbinds, leaving the list to code.
		return SourceModes{Table: true, Standalone: true}
	case TargetTimeline:
		// An event feed projects a query's rows — tables only; Standalone
		// unbinds, leaving the feed to code.
		return SourceModes{Table: true, Standalone: true}
	case TargetStepper:
		// A record scope binds a ticket table (record-only) or syncs steps
		// to its workflow; Standalone clears the scope. Functions feed row
		// lists, never one ticket.
		return SourceModes{Table: true, Standalone: true, Workflow: true}
	default:
		return SourceModes{Table: true, Standalone: true, Function: true}
	}
}

// bindTargetDoc is one row of the knowledge-base target matrix: the human
// kind name and the widgets that serve as examples. The steps column is not
// stored — it renders live from bindStepTable, so the page cannot drift.
type bindTargetDoc struct {
	kind     string
	examples string
}

// bindTargetDocs names every target of AllBindTargets in table order.
var bindTargetDocs = map[BindTarget]bindTargetDoc{
	TargetRows:          {kind: "Rows collection", examples: "Tree, Table, List"},
	TargetOptions:       {kind: "Option list", examples: "ComboBox, RadioButton, Checkbox, ButtonGroup Segmented"},
	TargetValue:         {kind: "Value sink", examples: "Label, Badge (aggregate of a query)"},
	TargetContainer:     {kind: "Item template", examples: "Container stamping a template per row"},
	TargetBoard:         {kind: "Board", examples: "Kanban (lanes flow)"},
	TargetGraph:         {kind: "Graph", examples: "Graph (nodes plus edges)"},
	TargetDiagram:       {kind: "Diagram", examples: "Diagram (classes plus associations)"},
	TargetChart:         {kind: "Chart", examples: "Chart (bucketed time series)"},
	TargetTabs:          {kind: "Tabs", examples: "TabView (per-tab binding)"},
	TargetStepper:       {kind: "Stepper", examples: "Stepper (steps sync to a ticket workflow)"},
	TargetCondition:     {kind: "Field list", examples: "Condition (fields with kinds, no rows)"},
	TargetButtonGroup:   {kind: "Button rail", examples: "ButtonGroup (each row labels one button)"},
	TargetToolbar:       {kind: "Toolbar bar", examples: "Toolbar (sections managed, edited inline, wired per section)"},
	TargetNotifications: {kind: "Notification feed", examples: "NotificationList"},
	TargetTimeline:      {kind: "Event feed", examples: "Timeline (one event per row)"},
}

// BindMatrixMarkdown renders the knowledge-base target matrix from
// bindStepTable: one row per target in AllBindTargets order, each step with
// its subtitle. docs/kb/pages/configure-data.md carries this output between
// its bind-matrix markers verbatim; TestBindMatrix_MatchesKB fails when the
// page differs, so the page cannot drift from the table.
func BindMatrixMarkdown() string {
	var b strings.Builder
	b.WriteString("| Target kind | Examples | Steps |\n")
	b.WriteString("|---|---|---|\n")
	for _, t := range AllBindTargets() {
		doc := bindTargetDocs[t]
		steps := make([]string, 0, len(bindStepTable[t]))
		for _, s := range bindStepTable[t] {
			steps = append(steps, s.Name+" ("+s.Subtitle+")")
		}
		b.WriteString("| " + doc.kind + " | " + doc.examples + " | " + strings.Join(steps, " · ") + " |\n")
	}
	return b.String()
}
