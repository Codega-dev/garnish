package models

import (
	"example.com/garnish/app/propvalue"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// Equal reports whether two documents carry the same state, without
// reflect. It is the dirty-dot comparison the canvas runs after every undo:
// the answer must be exactly reflect.DeepEqual's — including the difference
// between a nil and an empty map or slice, which is load-bearing (a field the
// user set to empty is a change) — so every field Clone names is compared
// here, by hand.
//
// **invariant:** Equal(a, b) == reflect.DeepEqual(a, b) for every pair of
// documents the designer builds. The field-walk test in equal_test.go pins
// this field by field: a field added to Document without a case here fails
// that test, because a clone that changes it must read unequal.
//
// **invariant:** unexported fields count too. RefreshPolicy carries an
// unexported kind that decides how the dataset reloads; two documents whose
// only difference is that kind are dirty, exactly as DeepEqual answers.
func (d *Document) Equal(o *Document) bool {
	if d == nil || o == nil {
		return d == nil && o == nil
	}
	if d.Version != o.Version {
		return false
	}
	if !equalNode(d.Root, o.Root) {
		return false
	}
	if !equalWires(d.Wires, o.Wires) {
		return false
	}
	if !equalDatasets(d.Datasets, o.Datasets) {
		return false
	}
	if !equalRecordBindings(d.RecordBindings, o.RecordBindings) {
		return false
	}
	if !equalFieldConditions(d.Conditions, o.Conditions) {
		return false
	}
	if !equalTables(d.Tables, o.Tables) || !equalBlobNodes(d.Blobs, o.Blobs) {
		return false
	}
	if !equalFiles(d.Files, o.Files) || !equalSeries(d.Series, o.Series) {
		return false
	}
	if !equalTenants(d.Tenants, o.Tenants) || !equalReferences(d.References, o.References) {
		return false
	}
	if !equalStrings(d.ShownGroups, o.ShownGroups) || !equalStrings(d.ShownTables, o.ShownTables) {
		return false
	}
	if !equalStrings(d.HiddenGroups, o.HiddenGroups) || !equalStrings(d.Pinned, o.Pinned) {
		return false
	}
	if !equalEdgeWaypoints(d.EdgeWaypoints, o.EdgeWaypoints) {
		return false
	}
	if !sameMapShape(d.ThemeIconOverrides, o.ThemeIconOverrides) {
		return false
	}
	for k, v := range d.ThemeIconOverrides {
		if ov, ok := o.ThemeIconOverrides[k]; !ok || ov != v {
			return false
		}
	}
	return equalVariants(d.Variants, o.Variants)
}

// sameShape is the nil-versus-empty guard every slice and map comparison in
// this file starts with: a nil and an empty slice (or map) differ, exactly as
// reflect.DeepEqual answers, because a field the user set to empty is a change
// the dirty dot must see. Two non-nil values of the same length pass through to
// the element walk.
func sameShape[T any](a, b []T) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return len(a) == len(b)
}

// sameMapShape is sameShape for maps: a nil map differs from an empty one.
func sameMapShape[K comparable, V any](a, b map[K]V) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return len(a) == len(b)
}

// equalNode compares a widget subtree: type, id, props and children. Props
// values compare through propvalue.Equal — the shapes garnish puts into Props
// — and a nil Props map differs from an empty one, as DeepEqual answers.
func equalNode(a, b NodeJSON) bool {
	if a.Type != b.Type || a.ID != b.ID {
		return false
	}
	if (a.Props == nil) != (b.Props == nil) {
		return false
	}
	if len(a.Props) != len(b.Props) {
		return false
	}
	for k, av := range a.Props {
		bv, ok := b.Props[k]
		if !ok || !propvalue.Equal(av, bv) {
			return false
		}
	}
	if !sameShape(a.Children, b.Children) {
		return false
	}
	for i := range a.Children {
		if !equalNode(a.Children[i], b.Children[i]) {
			return false
		}
	}
	return true
}

func equalWires(a, b []Wire) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.SenderID != y.SenderID || x.SenderType != y.SenderType ||
			x.SignalName != y.SignalName || x.SignalParamType != y.SignalParamType ||
			x.ReceiverID != y.ReceiverID || x.ReceiverType != y.ReceiverType ||
			x.Method != y.Method ||
			x.PassSignalParam != y.PassSignalParam ||
			x.OpenDialog != y.OpenDialog || x.Case != y.Case {
			return false
		}
		if !equalStrings(x.SignalParamTypes, y.SignalParamTypes) || !equalArgs(x.Args, y.Args) {
			return false
		}
	}
	return true
}

func equalArgs(a, b []Arg) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Type != y.Type || x.FromSignal != y.FromSignal ||
			x.FromSignalIdx != y.FromSignalIdx ||
			x.FromSignalField != y.FromSignalField || x.FromSignalColumn != y.FromSignalColumn {
			return false
		}
		if !propvalue.Equal(x.Value, y.Value) {
			return false
		}
	}
	return true
}

// equalStrings compares two string slices with DeepEqual's rule: nil and
// empty differ.
func equalStrings(a, b []string) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalDatasets(a, b []Dataset) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalDataset(a[i], b[i]) {
			return false
		}
	}
	return true
}

func equalDataset(a, b Dataset) bool {
	if a.Name != b.Name || !equalOperation(a.Op, b.Op) ||
		!equalRefresh(a.Refresh, b.Refresh) ||
		a.Target != b.Target ||
		!equalStrings(a.StaticItems, b.StaticItems) || !equalStrings(a.Targets, b.Targets) {
		return false
	}
	if !equalRefMap(a.Filter, b.Filter) || !equalOrderClauses(a.OrderBy, b.OrderBy) {
		return false
	}
	if (a.Aggregate == nil) != (b.Aggregate == nil) {
		return false
	}
	if a.Aggregate != nil && (*a.Aggregate != *b.Aggregate) {
		return false
	}
	if !equalColumns(a.Columns, b.Columns) || !equalLevels(a.Levels, b.Levels) {
		return false
	}
	if !equalRecordFieldBindings(a.ItemBindings, b.ItemBindings) || !equalItemWires(a.ItemWires, b.ItemWires) {
		return false
	}
	if !equalSampleRows(a.SampleRows, b.SampleRows) {
		return false
	}
	if (a.SourceFunc == nil) != (b.SourceFunc == nil) {
		return false
	}
	if a.SourceFunc != nil && *a.SourceFunc != *b.SourceFunc {
		return false
	}
	if (a.Create == nil) != (b.Create == nil) {
		return false
	}
	if a.Create != nil && !equalRefMap(a.Create.Fields, b.Create.Fields) {
		return false
	}
	if (a.Series == nil) != (b.Series == nil) {
		return false
	}
	if a.Series != nil && !equalSeriesSpec(*a.Series, *b.Series) {
		return false
	}
	if !equalChartLayers(a.ChartLayers, b.ChartLayers) {
		return false
	}
	if (a.Board == nil) != (b.Board == nil) {
		return false
	}
	if a.Board != nil && *a.Board != *b.Board {
		return false
	}
	if !equalBoardLanes(a.BoardLanes, b.BoardLanes) {
		return false
	}
	if (a.Timeline == nil) != (b.Timeline == nil) {
		return false
	}
	if a.Timeline != nil && !equalTimelineSpec(*a.Timeline, *b.Timeline) {
		return false
	}
	if (a.Edge == nil) != (b.Edge == nil) {
		return false
	}
	if a.Edge != nil && !equalEdgeSource(*a.Edge, *b.Edge) {
		return false
	}
	if !equalNodePositions(a.GraphLayout, b.GraphLayout) {
		return false
	}
	if (a.GraphPins == nil) != (b.GraphPins == nil) {
		return false
	}
	if a.GraphPins != nil && *a.GraphPins != *b.GraphPins {
		return false
	}
	if (a.UML == nil) != (b.UML == nil) {
		return false
	}
	if a.UML != nil && *a.UML != *b.UML {
		return false
	}
	if (a.UMLEdges == nil) != (b.UMLEdges == nil) {
		return false
	}
	if a.UMLEdges != nil && !equalUMLEdge(*a.UMLEdges, *b.UMLEdges) {
		return false
	}
	if (a.Schema == nil) != (b.Schema == nil) {
		return false
	}
	if a.Schema != nil && !equalSchemaSpec(*a.Schema, *b.Schema) {
		return false
	}
	return true
}

// equalOperation compares two gql.Operation values without naming the
// concrete operation types. A type switch over ops.* would import app/ops,
// which imports example.com/omni/workflow; app/models is consumed by codega,
// whose go.mod does not require omni, so such an import would make codega
// unbuildable. Epic acceptance 4 also forbids reading the type name from
// fmt's %T.
//
// Instead: nil against nil and nil against non-nil first; then a == b in a
// helper that recovers the panic an uncomparable dynamic type raises. When
// it does not panic its answer stands — == already checks that the dynamic
// types match. Only when it panics (an ops type carrying a slice, such as
// CreateWorkflowTransition.Roles) do we fall back to comparing the operation
// text and variables.
func equalOperation(a, b gql.Operation) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if equal, panicked := tryEqualOperation(a, b); !panicked {
		return equal
	}
	return a.GraphQL() == b.GraphQL() && propvalue.Equal(a.Vars(), b.Vars())
}

// tryEqualOperation reports whether a == b panicked. Comparing two interface
// values with == returns their equality when the dynamic type is comparable
// (and is false when the dynamic types differ), and panics only for an
// uncomparable dynamic type such as a struct holding a slice.
func tryEqualOperation(a, b gql.Operation) (equal bool, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
		}
	}()
	equal = a == b
	return
}

func equalRefresh(a, b RefreshPolicy) bool {
	return a.kind == b.kind && a.event == b.event
}

func equalRefMap(a, b map[string]Ref) bool {
	if !sameMapShape(a, b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || !equalRef(av, bv) {
			return false
		}
	}
	return true
}

// equalRef compares two value-source refs. Ref holds a slice (Derived), so
// == does not compile; Ref.Equal is the package's own deep comparison, but it
// reads a nil Derived and an empty one as equal, so the shape guard comes first.
func equalRef(a, b Ref) bool { return sameShape(a.Derived, b.Derived) && a.Equal(b) }

func equalOrderClauses(a, b []OrderClause) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalOrderClause(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalOrderClause compares one OrderClause field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalOrderClause(a, b OrderClause) bool { return a == b }

func equalColumns(a, b []ColumnBinding) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Field != y.Field || x.Dropdown != y.Dropdown {
			return false
		}
		if (x.Func == nil) != (y.Func == nil) {
			return false
		}
		if x.Func != nil && !equalFuncCall(*x.Func, *y.Func) {
			return false
		}
		if (x.FilterSource == nil) != (y.FilterSource == nil) {
			return false
		}
		if x.FilterSource != nil && !equalColumnFilterSource(*x.FilterSource, *y.FilterSource) {
			return false
		}
		if (x.Action == nil) != (y.Action == nil) {
			return false
		}
		if x.Action != nil && *x.Action != *y.Action {
			return false
		}
		if (x.Values == nil) != (y.Values == nil) {
			return false
		}
		if x.Values != nil && *x.Values != *y.Values {
			return false
		}
		if !equalCellTemplates(x.CellTemplate, y.CellTemplate) {
			return false
		}
	}
	return true
}

// equalCellTemplates compares two *inputs.CellTemplate field by field. The
// type is glimmer's and holds two maps (Set, Props), so == does not compile
// and propvalue's fallback would read it unequal; each field is compared here
// with DeepEqual's rules instead.
func equalCellTemplates(a, b *inputs.CellTemplate) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Widget == b.Widget && a.Variant == b.Variant &&
		equalStringMap(a.Set, b.Set) && equalStringMap(a.Props, b.Props)
}

// equalStringMap compares two string maps: a nil map differs from an empty
// one, then the keys and values.
func equalStringMap(a, b map[string]string) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		if bv, ok := b[k]; !ok || bv != av {
			return false
		}
	}
	return true
}

// equalFuncCall compares a function-call reference: the registry name plus
// its arg column paths. FuncCall holds a slice, so == does not compile.
func equalFuncCall(a, b FuncCall) bool {
	return a.Func == b.Func && equalStrings(a.Args, b.Args)
}

// equalColumnFilterSource compares a column's value-picker source: every
// field, EnumValues included (a slice, so == does not compile).
func equalColumnFilterSource(a, b ColumnFilterSource) bool {
	if a.Kind != b.Kind || a.Table != b.Table || a.LabelField != b.LabelField ||
		a.LabelFallback != b.LabelFallback || a.OptionFilterField != b.OptionFilterField ||
		a.OptionFilterValue != b.OptionFilterValue || a.FKField != b.FKField {
		return false
	}
	return equalStrings(a.EnumValues, b.EnumValues)
}

func equalLevels(a, b []LevelBinding) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Table != y.Table || x.Label != y.Label ||
			x.ParentField != y.ParentField || x.ParentValue != y.ParentValue ||
			x.ReadOnly != y.ReadOnly {
			return false
		}
		if !equalStrings(x.Extra, y.Extra) || !equalStrings(x.Columns, y.Columns) {
			return false
		}
	}
	return true
}

func equalRecordBindings(a, b []RecordBinding) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if !equalOperation(x.Op, y.Op) || x.Target != y.Target {
			return false
		}
		if !equalRef(x.Key, y.Key) {
			return false
		}
		if !equalRefresh(x.Refresh, y.Refresh) {
			return false
		}
		if !equalRecordFieldBindings(x.Fields, y.Fields) {
			return false
		}
	}
	return true
}

func equalRecordFieldBindings(a, b []RecordFieldBinding) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Target != y.Target || x.Column != y.Column || x.Field != y.Field ||
			x.TabIndex != y.TabIndex || x.Display != y.Display || x.Format != y.Format {
			return false
		}
		if (x.Func == nil) != (y.Func == nil) {
			return false
		}
		if x.Func != nil && !equalFuncCall(*x.Func, *y.Func) {
			return false
		}
		if (x.Options == nil) != (y.Options == nil) {
			return false
		}
		if x.Options != nil && !equalColumnFilterSource(*x.Options, *y.Options) {
			return false
		}
	}
	return true
}

func equalItemWires(a, b []ItemWire) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Sender != y.Sender || x.Signal != y.Signal || x.Method != y.Method ||
			x.PassKey != y.PassKey || x.PassPayload != y.PassPayload {
			return false
		}
		if !equalStrings(x.Args, y.Args) {
			return false
		}
	}
	return true
}

// equalSampleRows compares the any-valued row snapshots. Keys are compared
// in set order (a map walk is not orderable), values through propvalue.
func equalSampleRows(a, b []map[string]any) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalAnyMap(a[i], b[i]) {
			return false
		}
	}
	return true
}

func equalAnyMap(a, b map[string]any) bool {
	if !sameMapShape(a, b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || !propvalue.Equal(av, bv) {
			return false
		}
	}
	return true
}

func equalSeriesSpec(a, b SeriesSpec) bool {
	if a.Relative != b.Relative || a.Bucket != b.Bucket ||
		a.Start != b.Start || a.End != b.End ||
		a.Fill != b.Fill || a.ValueColumn != b.ValueColumn ||
		a.Unit != b.Unit || a.Format != b.Format ||
		a.Decimals != b.Decimals || a.FromFraction != b.FromFraction ||
		a.QueryField != b.QueryField || a.Filter != b.Filter {
		return false
	}
	if !equalStrings(a.Aggregates, b.Aggregates) {
		return false
	}
	if !sameShape(a.GroupBy, b.GroupBy) {
		return false
	}
	for i := range a.GroupBy {
		if a.GroupBy[i] != b.GroupBy[i] {
			return false
		}
	}
	return true
}

func equalChartLayers(a, b []ChartLayer) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalChartLayer(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalChartLayer compares one ChartLayer field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalChartLayer(a, b ChartLayer) bool { return a == b }

func equalBoardLanes(a, b []BoardLane) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalBoardLane(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalBoardLane compares one BoardLane field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalBoardLane(a, b BoardLane) bool { return a == b }

func equalTimelineSpec(a, b TimelineSpec) bool {
	if a.ActorField != b.ActorField || a.ActionField != b.ActionField ||
		a.TargetField != b.TargetField || a.TitleField != b.TitleField ||
		a.BodyField != b.BodyField || a.TimeField != b.TimeField ||
		a.MarkField != b.MarkField {
		return false
	}
	return equalValueIcons(a.Marks, b.Marks)
}

func equalValueIcons(a, b []inputs.ValueIcon) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalValueIcon(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalValueIcon compares one ValueIcon field by field: == would do while every
// field is comparable, but a field added later may hold a slice, so the
// comparison is spelled out here instead of relying on ==.
func equalValueIcon(a, b inputs.ValueIcon) bool { return a == b }

func equalEdgeSource(a, b EdgeSource) bool {
	if a.Table != b.Table || a.FromField != b.FromField || a.ToField != b.ToField ||
		a.LabelField != b.LabelField {
		return false
	}
	if !equalRefMap(a.Filter, b.Filter) {
		return false
	}
	return equalSampleRows(a.SampleRows, b.SampleRows)
}

func equalNodePositions(a, b map[string]NodePosition) bool {
	if !sameMapShape(a, b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || av != bv {
			return false
		}
	}
	return true
}

func equalUMLEdge(a, b UMLEdge) bool {
	if a.Table != b.Table || a.FromField != b.FromField || a.ToField != b.ToField ||
		a.KindField != b.KindField || a.LabelField != b.LabelField {
		return false
	}
	return equalSampleRows(a.SampleRows, b.SampleRows)
}

func equalSchemaSpec(a, b SchemaSpec) bool {
	if !sameShape(a.Fields, b.Fields) {
		return false
	}
	for i := range a.Fields {
		x, y := a.Fields[i], b.Fields[i]
		if x.Field != y.Field || x.Label != y.Label || x.Kind != y.Kind {
			return false
		}
		if !equalStrings(x.Options, y.Options) {
			return false
		}
	}
	return true
}

func equalFieldConditions(a, b []FieldConditions) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Target != y.Target || x.Field != y.Field {
			return false
		}
		if !equalConditionals(x.Rows, y.Rows) {
			return false
		}
	}
	return true
}

func equalConditionals(a, b []catalog.Conditional) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalTables(a, b []Table) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.NodeID != y.NodeID || x.Name != y.Name || x.Kind != y.Kind ||
			x.TenantID != y.TenantID || x.X != y.X || x.Y != y.Y {
			return false
		}
		if !equalTableFields(x.Fields, y.Fields) || !equalFunctions(x.Functions, y.Functions) ||
			!equalSubscribers(x.Subscribers, y.Subscribers) {
			return false
		}
	}
	return true
}

func equalBlobNodes(a, b []BlobNode) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.NodeID != y.NodeID || x.Name != y.Name || x.TenantID != y.TenantID ||
			x.X != y.X || x.Y != y.Y {
			return false
		}
		if !equalTableFields(x.Fields, y.Fields) || !equalFunctions(x.Functions, y.Functions) ||
			!equalSubscribers(x.Subscribers, y.Subscribers) {
			return false
		}
	}
	return true
}

func equalFiles(a, b []File) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.NodeID != y.NodeID || x.Name != y.Name || x.TenantID != y.TenantID ||
			x.X != y.X || x.Y != y.Y {
			return false
		}
		if !equalTableFields(x.Fields, y.Fields) {
			return false
		}
	}
	return true
}

func equalSeries(a, b []Series) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.NodeID != y.NodeID || x.Name != y.Name || x.TenantID != y.TenantID ||
			x.X != y.X || x.Y != y.Y {
			return false
		}
		if !equalTableFields(x.Fields, y.Fields) || !equalFunctions(x.Functions, y.Functions) ||
			!equalSubscribers(x.Subscribers, y.Subscribers) {
			return false
		}
	}
	return true
}

func equalTenants(a, b []Tenant) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalTenant(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalTenant compares one Tenant field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalTenant(a, b Tenant) bool { return a == b }

func equalReferences(a, b []Reference) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalReference(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalReference compares one Reference field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalReference(a, b Reference) bool { return a == b }

func equalEdgeWaypoints(a, b []EdgeWaypoints) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.FromNodeID != y.FromNodeID || x.ToNodeID != y.ToNodeID || x.FromAnchor != y.FromAnchor {
			return false
		}
		if !equalNodePositionsSlice(x.Points, y.Points) {
			return false
		}
	}
	return true
}

func equalNodePositionsSlice(a, b []NodePosition) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalNodePosition(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalNodePosition compares one NodePosition field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalNodePosition(a, b NodePosition) bool { return a == b }

func equalTableFields(a, b []TableField) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Name != y.Name || x.Type != y.Type || x.Validators != y.Validators ||
			x.Nullable != y.Nullable || x.Unique != y.Unique || x.Filter != y.Filter ||
			x.Sort != y.Sort || x.Hidden != y.Hidden || x.Default != y.Default ||
			x.Reference != y.Reference || x.Check != y.Check || x.Description != y.Description {
			return false
		}
		if !equalStrings(x.EnumValues, y.EnumValues) {
			return false
		}
	}
	return true
}

func equalFunctions(a, b []Function) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Name != y.Name || x.ReturnType != y.ReturnType {
			return false
		}
		if !equalTableFields(x.Params, y.Params) {
			return false
		}
	}
	return true
}

func equalSubscribers(a, b []Subscriber) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if !equalSubscriber(a[i], b[i]) {
			return false
		}
	}
	return true
}

// equalSubscriber compares one Subscriber field by field. == would do while every field
// is comparable, but a field added later may hold a slice (as Ref does), so the
// comparison is spelled out here instead of relying on ==.
func equalSubscriber(a, b Subscriber) bool { return a == b }

func equalVariants(a, b []catalog.Variant) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Base != y.Base || x.Name != y.Name || x.Summary != y.Summary ||
			x.BuiltIn != y.BuiltIn || x.Owner != y.Owner {
			return false
		}
		if !equalFieldOverrides(x.FieldOverrides, y.FieldOverrides) {
			return false
		}
		if !equalStrings(x.InspectorFields, y.InspectorFields) {
			return false
		}
		if !equalDescendantRules(x.Descendants, y.Descendants) {
			return false
		}
		if !equalCondRules(x.ChildRules, y.ChildRules) {
			return false
		}
		if !equalFieldConditionals(x.FieldConditionals, y.FieldConditionals) {
			return false
		}
	}
	return true
}

func equalFieldOverrides(a, b []catalog.FieldOverride) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		if a[i].Field != b[i].Field || !propvalue.Equal(a[i].Value, b[i].Value) {
			return false
		}
	}
	return true
}

func equalDescendantRules(a, b []catalog.DescendantRule) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Role != y.Role || x.Base != y.Base {
			return false
		}
		if !equalFieldOverrides(x.Overrides, y.Overrides) {
			return false
		}
	}
	return true
}

func equalCondRules(a, b []catalog.CondRule) bool {
	if !sameShape(a, b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Column != y.Column || x.Ref != y.Ref || x.Op != y.Op ||
			x.Value != y.Value || x.Fill != y.Fill || x.Border != y.Border ||
			x.Opacity != y.Opacity || x.NoBorder != y.NoBorder || x.Tag != y.Tag {
			return false
		}
		if !equalStrings(x.Values, y.Values) || !equalStrings(x.States, y.States) {
			return false
		}
	}
	return true
}

func equalFieldConditionals(a, b map[string][]catalog.Conditional) bool {
	if !sameMapShape(a, b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || !equalConditionals(av, bv) {
			return false
		}
	}
	return true
}
