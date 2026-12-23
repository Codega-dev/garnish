package datasetio

import (
	"fmt"
	"strconv"

	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// requiresField reports whether bindings to target must name a property:
// the widget's type declares bindable (Fields-list) properties. Types
// without any keep the legacy primary-input path.
func requiresField(bc BindContext, target string) bool {
	e, ok := glimcat.Get(bc.NodeType(target))
	return ok && len(e.Fields) > 0
}

// takesOptions reports whether bindings to target may carry an option
// list: the widget renders one (ComboBox-family pickers). Unknown types
// don't — a list emitted against a widget without SetOptionPairs would
// not compile.
func takesOptions(bc BindContext, target string) bool {
	e, ok := glimcat.Get(bc.NodeType(target))
	return ok && e.TakesOptions()
}

// PrimaryProperty resolves a widget type's primary input to the Fields
// property it feeds, via the input's Property declaration. "" when the
// primary input maps nowhere — types without bindable properties keep the
// legacy path. Unlike first-Fields heuristics, this is authoritative: the
// declaration states which property the setter writes.
func PrimaryProperty(nodeType string) string {
	e, ok := glimcat.Get(nodeType)
	if !ok || len(e.Inputs) == 0 {
		return ""
	}
	prop := e.Inputs[0].Property
	if prop == "" {
		return ""
	}
	if _, ok := e.LookupField(prop); !ok || e.Group(prop) != "Fields" {
		return ""
	}
	return prop
}

// coerceKind maps a bindable property's FieldType to the recordCoercer
// input type. String and icon properties coerce from anything AsString
// does; numeric and bool properties use the matching scalar coercion.
// Colors, dims, and enums need token-valued or per-option handling —
// style stays code- and variant-driven by design (see below) — and are
// refused.
func coerceKind(t glimcat.FieldType) (string, bool) {
	switch t {
	case glimcat.FieldString, glimcat.FieldIcon:
		return "string", true
	case glimcat.FieldInt:
		return "int", true
	case glimcat.FieldFloat:
		return "float64", true
	case glimcat.FieldBool:
		return "bool", true
	}
	return "", false
}

// defaultIsList reports whether a catalog default carries a list value: one
// of the slice types the widget schema names. Kept as a type switch so the
// dataset emitter stays free of the generated widget schema (importing
// app/widgetschema would pull the whole schema into this package).
func defaultIsList(v any) bool {
	switch v.(type) {
	case []*inputs.Accordion, []*inputs.TreeNode, []core.Widget,
		[]datetime.CalendarView, []datetime.ClockView, []datetime.DurationUnit,
		[]datetime.PickerShortcut, []files.FileFilter, []files.Place,
		[]inputs.ComboChip, []inputs.CondRule, []inputs.KanbanCard,
		[]inputs.KanbanCardField, []inputs.KanbanColumn, []inputs.KanbanFilterField,
		[]inputs.KanbanValue, []inputs.PaletteItem, []inputs.SliderMark,
		[]inputs.Stroke, []inputs.TextPart, []inputs.TimelineEvent,
		[]inputs.TreeColumn, []inputs.ValueIcon, []int, []menus.MenuItem,
		[]string, []theme.Palette:
		return true
	}
	return false
}

// lookupCommonField searches the fields every widget carries by virtue of
// being one (glimmer/catalog.CommonFields) and returns the spec named name.
// The common fields are data a row may drive: Visible shows or hides the
// widget for that row. Checked after the widget's own lists.
func lookupCommonField(name string) (glimcat.FieldSpec, bool) {
	for _, f := range glimcat.CommonFields() {
		if f.Name == name {
			return f, true
		}
	}
	return glimcat.FieldSpec{}, false
}

// emitFieldBinding renders one property-addressed binding statement: a
// databinding.SetWidgetField call feeding a catalog Fields (data) property
// from a coerced column or a registry value function. It returns the
// statement plus the projection columns the query must select.
//
// An empty Field is legacy and never reaches here — callers branch to the
// primary-input path. Everything else is validated up front in the refusal
// style: unknown type or property, a non-Fields property, a non-scalar
// property, and the list-bound auxiliaries (Options/Display/Format), which
// belong to primary-input controls with option lists, never to a named
// property. A common field (Visible) is bindable on every widget. A property
// whose catalog default is a []string (a picker's Options) binds from a
// column holding a list, through the AsStrings coercer; any other list is
// refused.
func emitFieldBinding(bc BindContext, f models.RecordFieldBinding, widgetVar, rowExpr, what string) (string, []string, error) {
	fail := func(format string, args ...any) (string, []string, error) {
		return "", nil, fmt.Errorf(what+" %q: "+format, append([]any{f.Target}, args...)...)
	}
	typ := bc.NodeType(f.Target)
	// TabBadgeCount is not a catalog property: it addresses one rail slot
	// of a TabView (f.TabIndex) and emits SetTabBadgeCount directly, so it
	// is handled before the catalog lookup — on any other type it refuses,
	// naming the type, rather than emitting a call that cannot compile.
	tabBadge := f.Field == "TabBadgeCount"
	if tabBadge && typ != "TabView" {
		return fail("TabBadgeCount feeds a TabView's tab badge — target type is %q, not a TabView", typ)
	}
	e, ok := glimcat.Get(typ)
	if !ok && !tabBadge {
		return fail("type %q has no catalog property list — register the widget's properties to address them", typ)
	}
	var spec glimcat.FieldSpec
	kind := "int"
	if !tabBadge {
		spec, ok = e.LookupField(f.Field)
		common := false
		if !ok {
			spec, ok = lookupCommonField(f.Field)
			common = ok
		}
		if !ok {
			return fail("type %q declares no property %q", typ, f.Field)
		}
		if !common && e.Group(f.Field) != "Fields" {
			return fail("property %q is a %s property — bindings feed Fields (data) only", f.Field, e.Group(f.Field))
		}
		kind, ok = coerceKind(spec.Type)
		if !ok {
			return fail("property %q is %v — enum properties need per-option validation", f.Field, spec.Type)
		}
	}
	coerce, err := recordCoercer(kind)
	if err != nil {
		return fail("%w", err)
	}
	_, stringList := spec.Default.([]string)
	if spec.Default != nil && !stringList && defaultIsList(spec.Default) {
		return fail("property %q holds a list — bind its items, not a scalar column", f.Field)
	}
	if stringList {
		coerce = "databinding.AsStrings"
		if f.Func != nil {
			return fail("property %q holds a list of strings — feed it from a column holding a list, not a function value", f.Field)
		}
	}
	if f.Options != nil && !takesOptions(bc, f.Target) {
		return fail("property %q takes a column or function value — option lists belong to controls that render them", f.Field)
	}
	if f.Display != "" || f.Format != "" {
		return fail("property %q takes a column or function value — display paths and fence formats belong to primary-input controls", f.Field)
	}
	var (
		value string
		cols  []string
	)
	if f.Func != nil {
		if f.Column != "" {
			return "", nil, fmt.Errorf(what+" %q: Func and Column are mutually exclusive", f.Target)
		}
		def := LookupFunc(f.Func.Func)
		if err := ValidateFuncCallForPage(kind, f.Func, bc.Prefix); err != nil {
			return fail("%w", err)
		}
		call, err := emitFuncCall(def, bc.RecvVar, rowExpr, f.Func.Args)
		if err != nil {
			return fail("%w", err)
		}
		value = call
		for _, col := range f.Func.Args {
			if col != "" {
				cols = append(cols, col)
			}
		}
	} else {
		if f.Column == "" {
			return fail("property %q needs a column or function value", f.Field)
		}
		value = fmt.Sprintf("%s(gqlsource.RecordValue(%s, %s))", coerce, rowExpr, strconv.Quote(f.Column))
		cols = append(cols, f.Column)
	}
	if tabBadge {
		return fmt.Sprintf("%s.SetTabBadgeCount(%d, %s)", widgetVar, f.TabIndex, value), cols, nil
	}
	stmt := fmt.Sprintf("databinding.SetWidgetField(%s, %s, %s, %s)",
		widgetVar, strconv.Quote(typ), strconv.Quote(f.Field), value)
	return stmt, cols, nil
}
