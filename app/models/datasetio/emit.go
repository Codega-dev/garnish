package datasetio

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/inputs"
)

// DatasetVarName is the package-level dataset var with a scope disambiguator: the dataset
// Name (the target widget's id) is only unique within a page, but the emitted
// var is package-level, so two pages in the same package that each target a
// "Tree1" would both emit "Tree1Dataset" and fail to compile. prefix (the page
// type name, e.g. "Bugs") makes it package-unique — "BugsTree1Dataset". Still
// cosmetic to round-trip: Parse keys on the Name field, and stripDataSection
// removes the var by its models.Dataset type, not its identifier. prefix ""
// reproduces the legacy unprefixed name.
func DatasetVarName(ds models.Dataset, prefix string) string {
	// exportIdent("") is "Dataset" (its empty-Name fallback), so only prepend a
	// prefix that's actually set — an empty prefix must reproduce the legacy
	// unprefixed name exactly.
	if prefix == "" {
		return exportIdent(ds.Name) + "Dataset"
	}
	return exportIdent(prefix) + exportIdent(ds.Name) + "Dataset"
}

// Emit renders ds as a gofmt-friendly `var <Name>Dataset = models.Dataset{…}`
// declaration. The output parses back to an equal Dataset via Parse.
func Emit(ds models.Dataset) string { return EmitVar(ds, "") }

// EmitVar is Emit with a package-scope prefix on the generated var name (see
// DatasetVarName). Callers emitting into a shared package (gowrite, one file
// per page) pass the page type so datasets that target same-named widgets on
// different pages don't collide.
func EmitVar(ds models.Dataset, prefix string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = models.Dataset{\n", DatasetVarName(ds, prefix))
	fmt.Fprintf(&b, "\tName: %s,\n", strconv.Quote(ds.Name))
	if ds.Target != "" {
		fmt.Fprintf(&b, "\tTarget: %s,\n", strconv.Quote(ds.Target))
	}
	if len(ds.Targets) > 0 {
		fmt.Fprintf(&b, "\tTargets: %s,\n", emitStringSlice(ds.Targets))
	}
	if len(ds.StaticItems) > 0 {
		fmt.Fprintf(&b, "\tStaticItems: %s,\n", emitStringSlice(ds.StaticItems))
	}
	if lq, ok := ds.Op.(gql.ListQuery); ok {
		fmt.Fprintf(&b, "\tOp:   ops.TableQuery{Field: %s},\n", strconv.Quote(lq.QueryField()))
	}
	if ds.SourceFunc != nil {
		if ds.SourceFunc.Recv != "" {
			fmt.Fprintf(&b, "\tSourceFunc: &models.FuncSource{Recv: %s, Name: %s},\n",
				strconv.Quote(ds.SourceFunc.Recv), strconv.Quote(ds.SourceFunc.Name))
		} else {
			fmt.Fprintf(&b, "\tSourceFunc: &models.FuncSource{Name: %s},\n", strconv.Quote(ds.SourceFunc.Name))
		}
	}
	if len(ds.Filter) > 0 {
		b.WriteString("\tFilter: map[string]models.Ref{\n")
		for _, k := range sortedKeys(ds.Filter) {
			fmt.Fprintf(&b, "\t\t%s: %s,\n", strconv.Quote(k), emitRef(ds.Filter[k]))
		}
		b.WriteString("\t},\n")
	}
	if len(ds.OrderBy) > 0 {
		b.WriteString("\tOrderBy: []models.OrderClause{\n")
		for _, oc := range ds.OrderBy {
			fmt.Fprintf(&b, "\t\t{Field: %s, Dir: %s},\n", strconv.Quote(oc.Field), emitOrderDir(oc.Dir))
		}
		b.WriteString("\t},\n")
	}
	if len(ds.Columns) > 0 {
		cols := make([]string, len(ds.Columns))
		for i, c := range ds.Columns {
			cols[i] = emitColumnBinding(c)
		}
		fmt.Fprintf(&b, "\tColumns: []models.ColumnBinding{%s},\n", strings.Join(cols, ", "))
	}
	if len(ds.Levels) > 0 {
		lvls := make([]string, len(ds.Levels))
		for i, l := range ds.Levels {
			lvls[i] = emitLevelBinding(l)
		}
		fmt.Fprintf(&b, "\tLevels: []models.LevelBinding{%s},\n", strings.Join(lvls, ", "))
	}
	if len(ds.ItemBindings) > 0 {
		b.WriteString("\tItemBindings: []models.RecordFieldBinding{\n")
		for _, ib := range ds.ItemBindings {
			field := fmt.Sprintf("{Target: %s, Column: %s",
				strconv.Quote(ib.Target), strconv.Quote(ib.Column))
			if ib.Field != "" {
				field += ", Field: " + strconv.Quote(ib.Field)
			}
			if ib.Field == "TabBadgeCount" {
				field += fmt.Sprintf(", TabIndex: %d", ib.TabIndex)
			}
			if ib.Func != nil {
				field += ", Func: " + emitFuncCallValue(ib.Func)
			}
			fmt.Fprintf(&b, "\t\t%s},\n", field)
		}
		b.WriteString("\t},\n")
	}
	if len(ds.ItemWires) > 0 {
		b.WriteString("\tItemWires: []models.ItemWire{\n")
		for _, w := range ds.ItemWires {
			parts := []string{
				"Sender: " + strconv.Quote(w.Sender),
				"Signal: " + strconv.Quote(w.Signal),
				"Method: " + strconv.Quote(w.Method),
			}
			if len(w.Args) > 0 {
				parts = append(parts, "Args: "+emitStringSlice(w.Args))
			}
			if w.PassKey {
				parts = append(parts, "PassKey: true")
			}
			if w.PassPayload {
				parts = append(parts, "PassPayload: true")
			}
			fmt.Fprintf(&b, "\t\t{%s},\n", strings.Join(parts, ", "))
		}
		b.WriteString("\t},\n")
	}
	if len(ds.SampleRows) > 0 {
		b.WriteString("\tSampleRows: []map[string]any{\n")
		for _, row := range ds.SampleRows {
			fmt.Fprintf(&b, "\t\t%s,\n", emitSampleMap(row))
		}
		b.WriteString("\t},\n")
	}
	if ds.Create != nil && len(ds.Create.Fields) > 0 {
		b.WriteString("\tCreate: &models.CreateSpec{Fields: map[string]models.Ref{\n")
		for _, k := range sortedKeys(ds.Create.Fields) {
			fmt.Fprintf(&b, "\t\t%s: %s,\n", strconv.Quote(k), emitRef(ds.Create.Fields[k]))
		}
		b.WriteString("\t}},\n")
	}
	if ds.Aggregate != nil {
		b.WriteString("\tAggregate: " + emitAggregate(*ds.Aggregate) + ",\n")
	}
	if ds.Series != nil {
		b.WriteString("\tSeries: &" + seriesSpecLiteral(*ds.Series) + ",\n")
	}
	if ds.Board != nil {
		b.WriteString("\tBoard: &" + boardSpecLiteral(*ds.Board) + ",\n")
	}
	if len(ds.BoardLanes) > 0 {
		b.WriteString("\tBoardLanes: []models.BoardLane{\n")
		for _, l := range ds.BoardLanes {
			fmt.Fprintf(&b, "\t\t%s,\n", emitBoardLaneValue(l))
		}
		b.WriteString("\t},\n")
	}
	if ds.Timeline != nil {
		b.WriteString("\tTimeline: &" + timelineSpecLiteral(*ds.Timeline) + ",\n")
	}
	if ds.Edge != nil {
		b.WriteString("\tEdge: &" + edgeSourceLiteral(*ds.Edge) + ",\n")
	}
	if ds.UML != nil {
		b.WriteString("\tUML: &" + umlSpecLiteral(*ds.UML) + ",\n")
	}
	if ds.Schema != nil {
		b.WriteString("\tSchema: &" + schemaSpecLiteral(*ds.Schema) + ",\n")
	}
	if ds.UMLEdges != nil {
		b.WriteString("\tUMLEdges: &" + umlEdgeLiteral(*ds.UMLEdges) + ",\n")
	}
	if len(ds.GraphLayout) > 0 {
		keys := make([]string, 0, len(ds.GraphLayout))
		for k := range ds.GraphLayout {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\tGraphLayout: map[string]models.NodePosition{\n")
		for _, k := range keys {
			p := ds.GraphLayout[k]
			fmt.Fprintf(&b, "\t\t%s: {X: %d, Y: %d},\n", strconv.Quote(k), p.X, p.Y)
		}
		b.WriteString("\t},\n")
	}
	if ds.GraphPins != nil && (ds.GraphPins.XField != "" || ds.GraphPins.YField != "") {
		fmt.Fprintf(&b, "\tGraphPins: &models.GraphPinFields{XField: %s, YField: %s},\n",
			strconv.Quote(ds.GraphPins.XField), strconv.Quote(ds.GraphPins.YField))
	}
	if len(ds.ChartLayers) > 0 {
		b.WriteString("\tChartLayers: []models.ChartLayer{\n")
		for _, l := range ds.ChartLayers {
			fmt.Fprintf(&b, "\t\t%s,\n", emitChartLayerValue(l))
		}
		b.WriteString("\t},\n")
	}
	if refresh := emitRefresh(ds.Refresh); refresh != "" {
		fmt.Fprintf(&b, "\tRefresh: %s,\n", refresh)
	}
	b.WriteString("}\n")
	return b.String()
}

// emitStringSlice renders `[]string{"a", "b"}`, the shape decodeStringSlice
// reads back.
func emitStringSlice(ss []string) string {
	quoted := make([]string, len(ss))
	for i, s := range ss {
		quoted[i] = strconv.Quote(s)
	}
	return "[]string{" + strings.Join(quoted, ", ") + "}"
}

// emitRef renders one filter Ref. A ref with the default operator (_eq) and
// the default empty-policy uses the readable helper constructors; any
// non-default Op or OnEmpty falls back to a full struct literal so they
// survive the round trip.
func emitRef(r models.Ref) string {
	if isDefaultOp(r.Op) && r.OnEmpty == models.EmptyUseValue {
		switch r.Kind {
		case models.RefKindConstant:
			return fmt.Sprintf("models.RefConstant(%s)", strconv.Quote(r.Source))
		case models.RefKindWidget:
			return fmt.Sprintf("models.RefWidget(%s, %s)", strconv.Quote(r.Source), strconv.Quote(r.Field))
		case models.RefKindContext:
			return fmt.Sprintf("models.RefContext(%s, %s)", strconv.Quote(r.Source), strconv.Quote(r.Field))
		}
	}
	if r.Kind == models.RefKindDerived {
		// A derived clause is always a full struct literal: the predicate set
		// has no helper constructor.
		return emitDerivedRef(r)
	}
	var parts []string
	parts = append(parts, "Kind: "+emitRefKind(r.Kind))
	parts = append(parts, "Source: "+strconv.Quote(r.Source))
	if r.Field != "" {
		parts = append(parts, "Field: "+strconv.Quote(r.Field))
	}
	if !isDefaultOp(r.Op) {
		parts = append(parts, "Op: "+emitFilterOp(r.Op))
	}
	if r.OnEmpty != models.EmptyUseValue {
		parts = append(parts, "OnEmpty: "+emitEmptyPolicy(r.OnEmpty))
	}
	return "models.Ref{" + strings.Join(parts, ", ") + "}"
}

// emitDerivedRef renders a RefKindDerived clause: operator + empty-policy +
// the state-predicate set. Always a full struct literal — the set has no
// helper constructor.
func emitDerivedRef(r models.Ref) string {
	parts := []string{"Kind: models.RefKindDerived"}
	parts = append(parts, "Op: "+emitFilterOp(r.Op))
	if r.OnEmpty != models.EmptyUseValue {
		parts = append(parts, "OnEmpty: "+emitEmptyPolicy(r.OnEmpty))
	}
	preds := make([]string, len(r.Derived))
	for i, p := range r.Derived {
		pp := []string{"Gate: " + strconv.Quote(p.Gate)}
		pp = append(pp, "Field: "+strconv.Quote(p.Field))
		pp = append(pp, "Value: "+strconv.Quote(p.Value))
		preds[i] = "{" + strings.Join(pp, ", ") + "}"
	}
	parts = append(parts, "Derived: []models.StatePredicate{"+strings.Join(preds, ", ")+"}")
	return "models.Ref{" + strings.Join(parts, ", ") + "}"
}

// isDefaultOp reports whether op is the equality default ("" or _eq).
func isDefaultOp(op models.FilterOp) bool {
	return op == "" || op == models.OpEq
}

func emitFilterOp(op models.FilterOp) string {
	switch op {
	case models.OpNeq:
		return "models.OpNeq"
	case models.OpSearch:
		return "models.OpSearch"
	case models.OpILike:
		return "models.OpILike"
	case models.OpLike:
		return "models.OpLike"
	case models.OpGt:
		return "models.OpGt"
	case models.OpGte:
		return "models.OpGte"
	case models.OpLt:
		return "models.OpLt"
	case models.OpLte:
		return "models.OpLte"
	case models.OpNin:
		return "models.OpNin"
	case models.OpIn:
		return "models.OpIn"
	case models.OpEq, "":
		return "models.OpEq"
	default:
		// An operator the model doesn't name (a null test like _is_null,
		// authored through the audience card) persists as a quoted string:
		// models.FilterOp is a string type, so the literal converts
		// implicitly, and the parser reads it back verbatim.
		return strconv.Quote(string(op))
	}
}

func emitRefKind(k models.RefKind) string {
	switch k {
	case models.RefKindWidget:
		return "models.RefKindWidget"
	case models.RefKindContext:
		return "models.RefKindContext"
	case models.RefKindRecord:
		return "models.RefKindRecord"
	case models.RefKindDerived:
		return "models.RefKindDerived"
	default:
		return "models.RefKindConstant"
	}
}

func emitEmptyPolicy(p models.EmptyPolicy) string {
	switch p {
	case models.EmptyDropClause:
		return "models.EmptyDropClause"
	case models.EmptySkipQuery:
		return "models.EmptySkipQuery"
	default:
		return "models.EmptyUseValue"
	}
}

func emitOrderDir(d models.OrderDir) string {
	if d == models.Desc {
		return "models.Desc"
	}
	return "models.Asc"
}

// emitChartLayerValue renders the persisted form of one chart layer —
// models.ChartLayer, not the runtime charts.Layer the binding emits.
// Only set fields are written, so hand-maintained datasets stay readable;
// decodeChartLayers reads back exactly this shape.
func emitChartLayerValue(l models.ChartLayer) string {
	var f []string
	str := func(name, v string) {
		if v != "" {
			f = append(f, name+": "+strconv.Quote(v))
		}
	}
	str("Mark", l.Mark)
	str("X", l.X)
	str("Y", l.Y)
	str("Lo", l.Lo)
	str("Hi", l.Hi)
	str("Spread", l.Spread)
	str("Count", l.Count)
	str("Color", l.Color)
	str("Label", l.Label)
	str("Stat", l.Stat)
	str("Uncertainty", l.Uncertainty)
	str("Step", l.Step)
	str("Nulls", l.Nulls)
	str("ConnectUnder", l.ConnectUnder)
	str("Stack", l.Stack)
	if l.Stroke != "solid" {
		str("Stroke", l.Stroke)
	}
	str("BinRule", l.BinRule)
	num := func(name string, v int) {
		if v != 0 {
			f = append(f, name+": "+strconv.Itoa(v))
		}
	}
	num("Window", l.Window)
	num("BinCount", l.BinCount)
	num("Degree", l.Degree)
	num("YAxis", l.YAxis)
	flt := func(name string, v float64) {
		if v != 0 {
			f = append(f, name+": "+strconv.FormatFloat(v, 'g', -1, 64))
		}
	}
	flt("Alpha", l.Alpha)
	flt("Level", l.Level)
	flt("Value", l.Value)
	flt("InnerRadius", l.InnerRadius)
	if l.Horizontal {
		f = append(f, "Horizontal: true")
	}
	if l.Hidden {
		f = append(f, "Hidden: true")
	}
	return "{" + strings.Join(f, ", ") + "}"
}

// emitColumnBinding renders one ColumnBinding literal — just {Field: …} unless
// the column carries a FilterSource (a value-picker), a Dropdown (in-cell
// editor), an Action (unbound action column), a CellTemplate (widget cell), a
// Func (computed cell), or a Values (design-time provenance note). Each
// optional part is omitted when zero so pre-existing datasets emit
// byte-identically.
func emitColumnBinding(c models.ColumnBinding) string {
	parts := []string{fmt.Sprintf("Field: %s", strconv.Quote(c.Field))}
	if c.FilterSource != nil {
		parts = append(parts, "FilterSource: "+emitColumnFilterSource(*c.FilterSource))
	}
	if c.Values != nil {
		parts = append(parts, "Values: "+emitColumnValues(*c.Values))
	}
	if c.Action != nil {
		parts = append(parts, "Action: "+emitColumnAction(*c.Action))
	}
	if c.Dropdown != "" {
		parts = append(parts, "Dropdown: "+strconv.Quote(c.Dropdown))
	}
	if c.CellTemplate != nil {
		parts = append(parts, "CellTemplate: "+emitCellTemplate(c.CellTemplate))
	}
	if c.Func != nil {
		parts = append(parts, "Func: "+emitFuncCallValue(c.Func))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// emitLevelBinding renders one LevelBinding literal — just {Table, Label}
// unless the level scopes to a parent (ParentField/ParentValue), carries
// machine Extra fields, names its own Columns, or is ReadOnly. Each optional part is omitted when zero so flat
// datasets emit byte-identically.
func emitLevelBinding(l models.LevelBinding) string {
	parts := []string{
		fmt.Sprintf("Table: %s", strconv.Quote(l.Table)),
		fmt.Sprintf("Label: %s", strconv.Quote(l.Label)),
	}
	if l.ParentField != "" {
		parts = append(parts, "ParentField: "+strconv.Quote(l.ParentField))
	}
	if l.ParentValue != "" {
		parts = append(parts, "ParentValue: "+strconv.Quote(l.ParentValue))
	}
	if len(l.Extra) > 0 {
		parts = append(parts, "Extra: "+emitStringSlice(l.Extra))
	}
	if len(l.Columns) > 0 {
		parts = append(parts, "Columns: "+emitStringSlice(l.Columns))
	}
	if l.ReadOnly {
		parts = append(parts, "ReadOnly: true")
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// emitCellTemplate renders a CellTemplate literal — the shape
// decodeCellTemplate reads back: `&inputs.CellTemplate{Widget: "…", Variant:
// "…", Set: map[string]string{…}, Props: map[string]string{…}}`. Variant (the
// fixed look) is omitted when empty; Set (fixed data values) and Props (row
// bindings) are omitted when empty. Set and Props keys are sorted so
// re-saving without a template edit is byte-stable; an empty map reads back
// nil, which compares equal by length.
func emitCellTemplate(t *inputs.CellTemplate) string {
	parts := []string{"Widget: " + strconv.Quote(t.Widget)}
	if t.Variant != "" {
		parts = append(parts, "Variant: "+strconv.Quote(t.Variant))
	}
	if len(t.Set) > 0 {
		keys := make([]string, 0, len(t.Set))
		for k := range t.Set {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		pairs := make([]string, len(keys))
		for i, k := range keys {
			pairs[i] = fmt.Sprintf("%s: %s", strconv.Quote(k), strconv.Quote(t.Set[k]))
		}
		parts = append(parts, "Set: map[string]string{"+strings.Join(pairs, ", ")+"}")
	}
	if len(t.Props) > 0 {
		keys := make([]string, 0, len(t.Props))
		for k := range t.Props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		pairs := make([]string, len(keys))
		for i, k := range keys {
			pairs[i] = fmt.Sprintf("%s: %s", strconv.Quote(k), strconv.Quote(t.Props[k]))
		}
		parts = append(parts, "Props: map[string]string{"+strings.Join(pairs, ", ")+"}")
	}
	return "&inputs.CellTemplate{" + strings.Join(parts, ", ") + "}"
}

// emitFuncCallValue renders a FuncCall literal — the shape decodeFuncCall
// reads back. Empty (not nil) args still emit the slice so arg order is
// explicit.
func emitFuncCallValue(f *models.FuncCall) string {
	return fmt.Sprintf("&models.FuncCall{Func: %s, Args: %s}",
		strconv.Quote(f.Func), emitStringSlice(f.Args))
}

// emitColumnAction renders a ColumnAction literal, omitting zero fields.
func emitColumnAction(a models.ColumnAction) string {
	var parts []string
	if a.Label != "" {
		parts = append(parts, "Label: "+strconv.Quote(a.Label))
	}
	if a.Icon != "" {
		parts = append(parts, "Icon: "+strconv.Quote(a.Icon))
	}
	return "&models.ColumnAction{" + strings.Join(parts, ", ") + "}"
}

// emitColumnValues renders a ColumnValues literal — the shape
// decodeColumnValues reads back: `&models.ColumnValues{Source: "data", At:
// "2026-11-27", Rows: 4}`. Zero parts are omitted, so a "schema" note is just
// `&models.ColumnValues{Source: "schema"}`.
func emitColumnValues(v models.ColumnValues) string {
	parts := []string{"Source: " + strconv.Quote(v.Source)}
	if v.At != "" {
		parts = append(parts, "At: "+strconv.Quote(v.At))
	}
	if v.Rows > 0 {
		parts = append(parts, "Rows: "+strconv.Itoa(v.Rows))
	}
	return "&models.ColumnValues{" + strings.Join(parts, ", ") + "}"
}

func emitColumnFilterSource(fs models.ColumnFilterSource) string {
	parts := []string{"Kind: " + strconv.Quote(fs.Kind)}
	if len(fs.EnumValues) > 0 {
		quoted := make([]string, len(fs.EnumValues))
		for i, v := range fs.EnumValues {
			quoted[i] = strconv.Quote(v)
		}
		parts = append(parts, "EnumValues: []string{"+strings.Join(quoted, ", ")+"}")
	}
	if fs.Table != "" {
		parts = append(parts, "Table: "+strconv.Quote(fs.Table))
	}
	if fs.LabelField != "" {
		parts = append(parts, "LabelField: "+strconv.Quote(fs.LabelField))
	}
	if fs.LabelFallback != "" {
		parts = append(parts, "LabelFallback: "+strconv.Quote(fs.LabelFallback))
	}
	if fs.OptionFilterField != "" {
		parts = append(parts, "OptionFilterField: "+strconv.Quote(fs.OptionFilterField))
	}
	if fs.OptionFilterValue != "" {
		parts = append(parts, "OptionFilterValue: "+strconv.Quote(fs.OptionFilterValue))
	}
	if fs.FKField != "" {
		parts = append(parts, "FKField: "+strconv.Quote(fs.FKField))
	}
	return "&models.ColumnFilterSource{" + strings.Join(parts, ", ") + "}"
}

func emitAggregate(a models.Aggregate) string {
	parts := []string{"Func: " + emitAggFunc(a.Func)}
	if a.Column != "" {
		parts = append(parts, "Column: "+strconv.Quote(a.Column))
	}
	if a.Format != "" {
		parts = append(parts, "Format: "+strconv.Quote(a.Format))
	}
	if a.Decimals != 0 {
		parts = append(parts, "Decimals: "+strconv.Itoa(a.Decimals))
	}
	if a.FromFraction {
		parts = append(parts, "FromFraction: true")
	}
	return "&models.Aggregate{" + strings.Join(parts, ", ") + "}"
}

func emitAggFunc(f models.AggregateFunc) string {
	switch f {
	case models.AggSum:
		return "models.AggSum"
	case models.AggAvg:
		return "models.AggAvg"
	default:
		return "models.AggCount"
	}
}

// emitRefresh renders a RefreshPolicy. The OnMount default emits "" so it is
// omitted (the Dataset zero value is RefreshOnMount).
func emitRefresh(p models.RefreshPolicy) string {
	if ev := p.EventName(); ev != "" {
		return fmt.Sprintf("models.RefreshOnEvent(%s)", strconv.Quote(ev))
	}
	if p == models.RefreshManual {
		return "models.RefreshManual"
	}
	if p == models.RefreshOnMount {
		return "" // default; omit
	}
	return "models.RefreshOnMount"
}

func sortedKeys(m map[string]models.Ref) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// emitSampleMap renders one SampleRows entry as a map[string]any literal.
// Keys are sorted so re-saving without a sample refresh is byte-stable.
func emitSampleMap(row map[string]any) string {
	keys := make([]string, 0, len(row))
	for k := range row {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s: %s", strconv.Quote(k), emitSampleValue(row[k]))
	}
	return "map[string]any{" + strings.Join(parts, ", ") + "}"
}

// emitSampleValue renders one sample scalar / nested value. The shapes are
// the ones a decoded GraphQL row can carry (string, float64, bool, nil,
// nested object, array); anything exotic degrades to its string form so
// the emitted file still compiles.
func emitSampleValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case string:
		return strconv.Quote(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int:
		return strconv.Itoa(x)
	case map[string]any:
		return emitSampleMap(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = emitSampleValue(e)
		}
		return "[]any{" + strings.Join(parts, ", ") + "}"
	default:
		return strconv.Quote(fmt.Sprint(x))
	}
}

// exportIdent upper-cases the first rune of s so it forms an exported Go
// identifier; non-letter leads get an "X" prefix. Hyphens become camel humps.
func exportIdent(s string) string {
	var b strings.Builder
	upNext := true
	for _, r := range s {
		switch {
		case r == '-' || r == '_' || r == ' ':
			upNext = true
		case upNext:
			b.WriteString(strings.ToUpper(string(r)))
			upNext = false
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "Dataset"
	}
	if c := out[0]; !(c >= 'A' && c <= 'Z') {
		out = "X" + out
	}
	return out
}
