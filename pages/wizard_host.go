package pages

import (
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// bindKindFor resolves which binding flow a widget wants: the declaration on the
// widget (catalog DataShape) wins, with the secondary-appetite fallback for the
// inline-edited selectors that reach the wizard on demand. A nil entry reads as
// rows.
func bindKindFor(e *catalog.Entry, nodeType string) bindKind {
	kind := bindRows
	if e == nil {
		return kind
	}
	switch e.DataShape {
	case glimcat.DataShapeOptions:
		// Every string-option sink picks a single option-label field. A
		// segmented RadioButton bound here is the "tab strip whose labels come
		// from the same query as the list" case.
		return bindOptions
	case glimcat.DataShapeValue:
		return bindValue
	}
	if cards.SecondaryOptionsBindable(e.Type) {
		// Radio/Checkbox/ToggleGroup deliberately declare no DataShapeOptions:
		// their inspector gear edits the static list inline, with the wizard
		// reachable on demand via "Bind to data…". This fallback routes that
		// on-demand path (and right-click) to the options flow.
		return bindOptions
	}
	switch nodeType {
	case "Tree", "Table", "List":
		// rows
	default:
		// Anything else with a bindable Input (Label, Badge) is a value
		// sink: one scalar aggregate. Same predicate as gowrite's
		// validDatasets, so the wizard only authors what emit accepts.
		if len(e.Inputs) > 0 {
			kind = bindValue
		}
	}
	return kind
}

// The binding wizards (ConfigureData for rows/options/value, ConfigureContainerData
// for stamped rows) share their host plumbing: source-picker seeding, stepper
// navigation wiring, and named-step activation. The steps themselves stay
// per-wizard — a table's columns and a container's row widget are different
// questions — so this file holds only the chrome the wizards share. ConfigureSeries
// is intentionally excluded: a chart's window/plot questions share almost nothing
// with the rows family.

// activateWizardStep activates the step labelled label, addressing the stepper by
// label because Configure prunes the steps a bind kind can't use.
func activateWizardStep(stepper *inputs.Stepper, label string) {
	if stepper == nil {
		return
	}
	for i := 0; i < stepper.Count(); i++ {
		if stepper.StepLabel(i) == label {
			stepper.SetActiveStep(i)
			return
		}
	}
}

// wireWizardNav subscribes each button id in moves to its navigation action.
func wireWizardNav(host core.Widget, moves map[string]func()) {
	for id, move := range moves {
		if btn, ok := core.FindByID(host, id).(*inputs.Button); ok {
			btn.SubscribeClicked(move)
		}
	}
}

// seedWizardPicker fills the shared source picker from the host context: the
// inclusive table list, the dataset's kind, the per-target hint, and the
// inclusive function-source list. It reports the option lists back so a choice
// resolves the same pick the combos show.
func seedWizardPicker(p *DataSourcePicker, cx bindingContext, target, hint string) ([]string, []models.FuncSource) {
	current := dataSourceField(cx.doc(), target)
	tables := inclusiveStrings(cx.tables(), current)
	if p != nil {
		p.SetTables(tables, current)
		p.SetKind(sourceKindOf(datasetForTarget(cx.doc(), target)))
		p.SetHint(hint)
	}
	var funcs []models.FuncSource
	if cx.functionSources != nil {
		funcs = cx.functionSources()
	}
	if ds := datasetForTarget(cx.doc(), target); ds != nil && ds.SourceFunc != nil {
		funcs = inclusiveFuncSources(funcs, ds.SourceFunc)
	}
	if p != nil {
		selected := -1
		if ds := datasetForTarget(cx.doc(), target); ds != nil && ds.SourceFunc != nil {
			selected = indexOfFuncSource(funcs, *ds.SourceFunc)
		}
		p.SetFuncSources(funcs, selected)
	}
	return tables, funcs
}
