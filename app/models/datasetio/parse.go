package datasetio

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/inputs"
)

// Parse recovers every `var … = models.Dataset{…}` declaration from a Go
// source file's bytes, in declaration order. Unrelated declarations are
// ignored; a malformed Dataset literal is an error.
func Parse(filename string, src []byte) ([]models.Dataset, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, fmt.Errorf("datasetio: parse %s: %w", filename, err)
	}
	var out []models.Dataset
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, val := range vs.Values {
				cl, ok := val.(*ast.CompositeLit)
				if !ok || !isQualifiedType(cl.Type, "models", "Dataset") {
					continue
				}
				ds, err := decodeDataset(cl)
				if err != nil {
					return nil, err
				}
				out = append(out, ds)
			}
		}
	}
	return out, nil
}

func decodeDataset(cl *ast.CompositeLit) (models.Dataset, error) {
	var ds models.Dataset
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Name":
			s, err := decodeString(kv.Value)
			if err != nil {
				return ds, fmt.Errorf("datasetio: Name: %w", err)
			}
			ds.Name = s
		case "Target":
			s, err := decodeString(kv.Value)
			if err != nil {
				return ds, fmt.Errorf("datasetio: Target: %w", err)
			}
			ds.Target = s
		case "Targets":
			ds.Targets = decodeStringSlice(kv.Value)
		case "StaticItems":
			ds.StaticItems = decodeStringSlice(kv.Value)
		case "Op":
			op, err := decodeOp(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Op = op
		case "Filter":
			f, err := decodeFilter(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Filter = f
		case "OrderBy":
			ob, err := decodeOrderBy(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.OrderBy = ob
		case "Columns":
			ds.Columns = decodeColumns(kv.Value)
		case "Levels":
			lvls, err := decodeLevels(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Levels = lvls
		case "Display":
			// Legacy: a pre-ColumnBinding page stored the per-column fields as a
			// flat []string. Migrate each into a Field-only ColumnBinding so old
			// pages keep loading; the next emit rewrites them as Columns.
			for _, f := range decodeStringSlice(kv.Value) {
				ds.Columns = append(ds.Columns, models.ColumnBinding{Field: f})
			}
		case "Refresh":
			ds.Refresh = decodeRefresh(kv.Value)
		case "Aggregate":
			agg, err := decodeAggregate(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Aggregate = agg
		case "Create":
			cs, err := decodeCreate(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Create = cs
		case "Series":
			spec, err := decodeSeriesSpec(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Series = spec
		case "ChartLayers":
			layers, err := decodeChartLayers(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.ChartLayers = layers
		case "Board":
			spec, err := decodeBoardSpec(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Board = spec
		case "BoardLanes":
			lanes, err := decodeBoardLanes(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.BoardLanes = lanes
		case "Timeline":
			spec, err := decodeTimelineSpec(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Timeline = spec
		case "Edge":
			edge, err := decodeEdgeSource(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Edge = edge
		case "UML":
			spec, err := decodeUMLSpec(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.UML = spec
		case "Schema":
			spec, err := decodeSchemaSpec(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.Schema = spec
		case "UMLEdges":
			edges, err := decodeUMLEdge(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.UMLEdges = edges
		case "GraphLayout":
			layout, err := decodeGraphLayout(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.GraphLayout = layout
		case "GraphPins":
			pins, err := decodeGraphPins(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.GraphPins = pins
		case "ItemBindings":
			ib, err := decodeItemBindings(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.ItemBindings = ib
		case "ItemWires":
			w, err := decodeItemWires(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.ItemWires = w
		case "SampleRows":
			rows, err := decodeSampleRows(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.SampleRows = rows
		case "SourceFunc":
			fs, err := decodeFuncSource(kv.Value)
			if err != nil {
				return ds, err
			}
			ds.SourceFunc = fs
		}
	}
	return ds, nil
}

// decodeFuncSource reads `&models.FuncSource{Recv: "...", Name: "..."}` (Recv
// optional for a package-level function).
func decodeFuncSource(e ast.Expr) (*models.FuncSource, error) {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: SourceFunc is not a struct literal")
	}
	var fs models.FuncSource
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		s, err := decodeString(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("datasetio: SourceFunc.%s: %w", id.Name, err)
		}
		switch id.Name {
		case "Recv":
			fs.Recv = s
		case "Name":
			fs.Name = s
		}
	}
	return &fs, nil
}

// decodeItemBindings reads `[]models.RecordFieldBinding{{Target: "...",
// Column: "...", Field: "..."}, …}`. Func decodes alongside the plain columns.
func decodeItemBindings(e ast.Expr) ([]models.RecordFieldBinding, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: ItemBindings is not a slice literal")
	}
	var out []models.RecordFieldBinding
	for _, el := range cl.Elts {
		entry, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var b models.RecordFieldBinding
		for _, felt := range entry.Elts {
			kv, ok := felt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			if id.Name == "Func" {
				b.Func = decodeFuncCall(kv.Value)
				continue
			}
			if id.Name == "TabIndex" {
				n, err := decodeInt(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: ItemBindings.TabIndex: %w", err)
				}
				b.TabIndex = n
				continue
			}
			s, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: ItemBindings.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "Target":
				b.Target = s
			case "Column":
				b.Column = s
			case "Field":
				b.Field = s
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// decodeItemWires reads `[]models.ItemWire{{Sender: …, Signal: …, …}, …}`.
// Malformed entries fail the parse — a wire names behaviour, and a
// half-read wire would emit a subscription to the wrong method.
func decodeItemWires(e ast.Expr) ([]models.ItemWire, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: ItemWires is not a slice literal")
	}
	var out []models.ItemWire
	for _, el := range cl.Elts {
		entry, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var w models.ItemWire
		for _, felt := range entry.Elts {
			kv, ok := felt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Sender", "Signal", "Method":
				s, err := decodeString(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: ItemWires.%s: %w", id.Name, err)
				}
				switch id.Name {
				case "Sender":
					w.Sender = s
				case "Signal":
					w.Signal = s
				case "Method":
					w.Method = s
				}
			case "Args":
				w.Args = decodeStringSlice(kv.Value)
			case "PassKey":
				w.PassKey = decodeBool(kv.Value)
			case "PassPayload":
				w.PassPayload = decodeBool(kv.Value)
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// decodeFuncCall reads `&models.FuncCall{Func: "…", Args: []string{…}}`.
// Nil on any malformed shape — callers treat it as absent, and validation
// (not parsing) reports the unknown function or bad arity.
func decodeFuncCall(e ast.Expr) *models.FuncCall {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	f := &models.FuncCall{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Func":
			f.Func, _ = decodeString(kv.Value)
		case "Args":
			f.Args = decodeStringSlice(kv.Value)
		}
	}
	if f.Func == "" {
		return nil
	}
	return f
}

// decodeSampleRows reads `[]map[string]any{…}`. Values accept the shapes
// emitSampleValue writes (string / number / bool / nil / nested map /
// []any) plus hand-edits in those same shapes.
func decodeSampleRows(e ast.Expr) ([]map[string]any, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: SampleRows is not a slice literal")
	}
	var out []map[string]any
	for _, el := range cl.Elts {
		m, err := decodeSampleMap(el)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func decodeSampleMap(e ast.Expr) (map[string]any, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: sample row is not a map literal")
	}
	out := map[string]any{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, err := decodeString(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("datasetio: sample row key: %w", err)
		}
		v, err := decodeSampleValue(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("datasetio: sample row %q: %w", key, err)
		}
		out[key] = v
	}
	return out, nil
}

func decodeSampleValue(e ast.Expr) (any, error) {
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.STRING:
			return strconv.Unquote(x.Value)
		case token.INT:
			// Numbers round-trip as float64, matching JSON-decoded rows.
			n, err := strconv.ParseFloat(x.Value, 64)
			return n, err
		case token.FLOAT:
			return strconv.ParseFloat(x.Value, 64)
		}
		return nil, fmt.Errorf("unsupported literal %s", x.Value)
	case *ast.Ident:
		switch x.Name {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "nil":
			return nil, nil
		}
		return nil, fmt.Errorf("unsupported ident %s", x.Name)
	case *ast.UnaryExpr:
		// Negative numbers arrive as unary minus over a literal.
		if x.Op == token.SUB {
			v, err := decodeSampleValue(x.X)
			if err != nil {
				return nil, err
			}
			if f, ok := v.(float64); ok {
				return -f, nil
			}
		}
		return nil, fmt.Errorf("unsupported unary expr")
	case *ast.CompositeLit:
		if _, ok := x.Type.(*ast.MapType); ok {
			return decodeSampleMap(x)
		}
		if _, ok := x.Type.(*ast.ArrayType); ok {
			var out []any
			for _, el := range x.Elts {
				v, err := decodeSampleValue(el)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			return out, nil
		}
		return nil, fmt.Errorf("unsupported composite literal")
	}
	return nil, fmt.Errorf("unsupported sample value expression")
}

// decodeOp reads `ops.TableQuery{Field: "xxx"}` and returns an ops.TableQuery.
func decodeOp(e ast.Expr) (gql.Operation, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok || selectorName(cl.Type, "ops") != "TableQuery" {
		return nil, fmt.Errorf("datasetio: Op is not an ops.TableQuery{} literal")
	}
	for _, elt := range cl.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Field" {
			field, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: ops.TableQuery Field: %w", err)
			}
			return ops.TableQuery{Field: field}, nil
		}
	}
	return nil, fmt.Errorf("datasetio: ops.TableQuery has no Field key")
}

func decodeFilter(e ast.Expr) (map[string]models.Ref, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: Filter is not a map literal")
	}
	out := map[string]models.Ref{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, err := decodeString(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("datasetio: Filter key: %w", err)
		}
		ref, err := decodeRef(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("datasetio: Filter[%q]: %w", key, err)
		}
		out[key] = ref
	}
	return out, nil
}

// decodeRef reads either a helper call (models.RefWidget / RefConstant /
// RefContext) or a full struct literal (models.Ref{…}).
func decodeRef(e ast.Expr) (models.Ref, error) {
	switch x := e.(type) {
	case *ast.CallExpr:
		name := selectorName(x.Fun, "models")
		// A table's own column filters reach its source through the Tree
		// (inputs.FilteringSource), so a dataset clause for them would apply
		// the same rule twice. Say so instead of failing on the int argument.
		if name == "RefOwnFilter" {
			return models.Ref{}, fmt.Errorf("datasetio: models.RefOwnFilter was removed — a table's column filters reach its source through the Tree; delete the clause")
		}
		args := make([]string, 0, len(x.Args))
		for _, a := range x.Args {
			s, err := decodeString(a)
			if err != nil {
				return models.Ref{}, fmt.Errorf("ref arg: %w", err)
			}
			args = append(args, s)
		}
		switch name {
		case "RefConstant":
			if len(args) == 1 {
				return models.RefConstant(args[0]), nil
			}
		case "RefWidget":
			if len(args) == 2 {
				return models.RefWidget(args[0], args[1]), nil
			}
		case "RefContext":
			if len(args) == 2 {
				return models.RefContext(args[0], args[1]), nil
			}
		}
		return models.Ref{}, fmt.Errorf("unsupported ref constructor %q", name)
	case *ast.CompositeLit:
		var r models.Ref
		for _, el := range x.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			fieldName, _ := kv.Key.(*ast.Ident)
			if fieldName == nil {
				continue
			}
			switch fieldName.Name {
			case "Kind":
				r.Kind = decodeRefKind(kv.Value)
			case "Source":
				r.Source, _ = decodeString(kv.Value)
			case "Field":
				r.Field, _ = decodeString(kv.Value)
			case "Op":
				r.Op = decodeFilterOp(kv.Value)
			case "OnEmpty":
				r.OnEmpty = decodeEmptyPolicy(kv.Value)
			case "Derived":
				r.Derived = decodeStatePredicates(kv.Value)
			}
		}
		return r, nil
	}
	return models.Ref{}, fmt.Errorf("datasetio: ref is neither a call nor a struct literal")
}

func decodeRefKind(e ast.Expr) models.RefKind {
	switch selectorName(e, "models") {
	case "RefKindWidget":
		return models.RefKindWidget
	case "RefKindContext":
		return models.RefKindContext
	case "RefKindRecord":
		return models.RefKindRecord
	case "RefKindDerived":
		return models.RefKindDerived
	default:
		return models.RefKindConstant
	}
}

func decodeFilterOp(e ast.Expr) models.FilterOp {
	if s, err := decodeString(e); err == nil {
		// The quoted-op form the emitter writes for operators the model
		// doesn't name (a null test like _is_null).
		return models.FilterOp(s)
	}
	switch selectorName(e, "models") {
	case "OpNeq":
		return models.OpNeq
	case "OpSearch":
		return models.OpSearch
	case "OpILike":
		return models.OpILike
	case "OpLike":
		return models.OpLike
	case "OpGt":
		return models.OpGt
	case "OpGte":
		return models.OpGte
	case "OpLt":
		return models.OpLt
	case "OpLte":
		return models.OpLte
	case "OpNin":
		return models.OpNin
	case "OpIn":
		return models.OpIn
	default:
		return models.OpEq
	}
}

func decodeEmptyPolicy(e ast.Expr) models.EmptyPolicy {
	switch selectorName(e, "models") {
	case "EmptyDropClause":
		return models.EmptyDropClause
	case "EmptySkipQuery":
		return models.EmptySkipQuery
	default:
		return models.EmptyUseValue
	}
}

func decodeOrderBy(e ast.Expr) ([]models.OrderClause, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: OrderBy is not a slice literal")
	}
	var out []models.OrderClause
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var oc models.OrderClause
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			fieldName, _ := kv.Key.(*ast.Ident)
			if fieldName == nil {
				continue
			}
			switch fieldName.Name {
			case "Field":
				oc.Field, _ = decodeString(kv.Value)
			case "Dir":
				if selectorName(kv.Value, "models") == "Desc" {
					oc.Dir = models.Desc
				} else {
					oc.Dir = models.Asc
				}
			}
		}
		out = append(out, oc)
	}
	return out, nil
}

// decodeLevels reads `[]models.LevelBinding{{Table, Label, ...}, ...}` —
// the shape emitLevelBinding writes. Unknown keys are skipped so newer
// level options load (dropping what this binary can't use) rather than
// failing the whole dataset.
func decodeLevels(e ast.Expr) ([]models.LevelBinding, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: Levels is not a slice literal")
	}
	var out []models.LevelBinding
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var lb models.LevelBinding
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			fieldName, _ := kv.Key.(*ast.Ident)
			if fieldName == nil {
				continue
			}
			switch fieldName.Name {
			case "Table":
				lb.Table, _ = decodeString(kv.Value)
			case "Label":
				lb.Label, _ = decodeString(kv.Value)
			case "ParentField":
				lb.ParentField, _ = decodeString(kv.Value)
			case "ParentValue":
				lb.ParentValue, _ = decodeString(kv.Value)
			case "Extra":
				lb.Extra = decodeStringSlice(kv.Value)
			case "Columns":
				lb.Columns = decodeStringSlice(kv.Value)
			case "ReadOnly":
				lb.ReadOnly = decodeBool(kv.Value)
			}
		}
		out = append(out, lb)
	}
	return out, nil
}

func decodeRefresh(e ast.Expr) models.RefreshPolicy {
	switch x := e.(type) {
	case *ast.CallExpr:
		if selectorName(x.Fun, "models") == "RefreshOnEvent" && len(x.Args) == 1 {
			if ev, err := decodeString(x.Args[0]); err == nil {
				return models.RefreshOnEvent(ev)
			}
		}
	case *ast.SelectorExpr:
		switch selectorName(e, "models") {
		case "RefreshManual":
			return models.RefreshManual
		case "RefreshOnMount":
			return models.RefreshOnMount
		}
	}
	return models.RefreshOnMount
}

// decodeCreate reads `&models.CreateSpec{Fields: map[string]models.Ref{…}}`.
func decodeCreate(e ast.Expr) (*models.CreateSpec, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "CreateSpec") {
		return nil, fmt.Errorf("datasetio: Create is not a models.CreateSpec literal")
	}
	cs := &models.CreateSpec{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		fieldName, _ := kv.Key.(*ast.Ident)
		if fieldName == nil || fieldName.Name != "Fields" {
			continue
		}
		f, err := decodeFilter(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("datasetio: Create.Fields: %w", err)
		}
		cs.Fields = f
	}
	return cs, nil
}

func decodeAggregate(e ast.Expr) (*models.Aggregate, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "Aggregate") {
		return nil, fmt.Errorf("datasetio: Aggregate is not a models.Aggregate literal")
	}
	agg := &models.Aggregate{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		fieldName, _ := kv.Key.(*ast.Ident)
		if fieldName == nil {
			continue
		}
		switch fieldName.Name {
		case "Func":
			agg.Func = decodeAggFunc(kv.Value)
		case "Column":
			agg.Column, _ = decodeString(kv.Value)
		case "Format":
			agg.Format, _ = decodeString(kv.Value)
		case "Decimals":
			agg.Decimals, _ = decodeInt(kv.Value)
		case "FromFraction":
			agg.FromFraction = decodeBool(kv.Value)
		}
	}
	return agg, nil
}

func decodeAggFunc(e ast.Expr) models.AggregateFunc {
	switch selectorName(e, "models") {
	case "AggSum":
		return models.AggSum
	case "AggAvg":
		return models.AggAvg
	default:
		return models.AggCount
	}
}

// decodeColumns reads a `[]models.ColumnBinding{{Field: "x"}, …}` slice
// literal into ColumnBindings, in order. A non-struct element is skipped.
func decodeColumns(e ast.Expr) []models.ColumnBinding {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []models.ColumnBinding
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var cb models.ColumnBinding
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Field":
				cb.Field, _ = decodeString(kv.Value)
			case "Func":
				cb.Func = decodeFuncCall(kv.Value)
			case "FilterSource":
				cb.FilterSource = decodeColumnFilterSource(kv.Value)
			case "Action":
				cb.Action = decodeColumnAction(kv.Value)
			case "Values":
				cb.Values = decodeColumnValues(kv.Value)
			case "Dropdown":
				cb.Dropdown, _ = decodeString(kv.Value)
			case "CellTemplate":
				cb.CellTemplate = decodeCellTemplate(kv.Value)
			}
		}
		out = append(out, cb)
	}
	return out
}

// decodeCellTemplate reads `&inputs.CellTemplate{Widget: "…", Variant: "…",
// Set: map[string]string{…}, Props: map[string]string{…}}` — the shape
// emitCellTemplate writes. Nil on any malformed shape — callers treat it as
// absent, and a template naming an unknown widget renders the plain text cell
// at runtime rather than failing the whole dataset.
func decodeCellTemplate(e ast.Expr) *inputs.CellTemplate {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	t := &inputs.CellTemplate{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Widget":
			t.Widget, _ = decodeString(kv.Value)
		case "Variant":
			t.Variant, _ = decodeString(kv.Value)
		case "Set":
			t.Set = decodeStringMap(kv.Value)
		case "Props":
			t.Props = decodeStringMap(kv.Value)
		}
	}
	if t.Widget == "" {
		return nil
	}
	return t
}

// decodeStringMap reads a `map[string]string{"k": "v", …}` composite literal,
// skipping any entry whose key or value is not a string. An empty (or absent)
// literal decodes as nil.
func decodeStringMap(e ast.Expr) map[string]string {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	m := map[string]string{}
	for _, p := range cl.Elts {
		pkv, ok := p.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, err := decodeString(pkv.Key)
		if err != nil {
			continue
		}
		v, err := decodeString(pkv.Value)
		if err != nil {
			continue
		}
		m[k] = v
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// decodeColumnAction reads `&models.ColumnAction{Label: …, Kind: …, …}`.
func decodeColumnAction(e ast.Expr) *models.ColumnAction {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	a := &models.ColumnAction{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		// Behaviour fields an older file may carry (Kind/Receiver/Method/
		// Dialog) fall through unmatched and drop: behaviour now lives in
		// doc.Wires as a cased RowAction wire, not on the column.
		switch id.Name {
		case "Label":
			a.Label, _ = decodeString(kv.Value)
		case "Icon":
			a.Icon, _ = decodeString(kv.Value)
		}
	}
	return a
}

// decodeColumnValues reads `&models.ColumnValues{Source: …, At: …, Rows: …}` —
// the shape emitColumnValues writes. Nil on a malformed shape, so a note the
// parser can't read is treated as absent rather than failing the dataset.
func decodeColumnValues(e ast.Expr) *models.ColumnValues {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	v := &models.ColumnValues{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Source":
			v.Source, _ = decodeString(kv.Value)
		case "At":
			v.At, _ = decodeString(kv.Value)
		case "Rows":
			v.Rows, _ = decodeInt(kv.Value)
		}
	}
	return v
}

// decodeColumnFilterSource reads `&models.ColumnFilterSource{Kind: …, …}`.
func decodeColumnFilterSource(e ast.Expr) *models.ColumnFilterSource {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	fs := &models.ColumnFilterSource{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Kind":
			fs.Kind, _ = decodeString(kv.Value)
		case "EnumValues":
			fs.EnumValues = decodeStringSlice(kv.Value)
		case "Table":
			fs.Table, _ = decodeString(kv.Value)
		case "LabelField":
			fs.LabelField, _ = decodeString(kv.Value)
		case "LabelFallback":
			fs.LabelFallback, _ = decodeString(kv.Value)
		case "OptionFilterField":
			fs.OptionFilterField, _ = decodeString(kv.Value)
		case "OptionFilterValue":
			fs.OptionFilterValue, _ = decodeString(kv.Value)
		case "FKField":
			fs.FKField, _ = decodeString(kv.Value)
		}
	}
	return fs
}

// --- low-level helpers ---

// decodeStatePredicates reads a `[]models.StatePredicate{{Gate: …,
// Field: …, Value: …}, …}` composite literal, skipping any element that
// names no workflow field.
func decodeStatePredicates(e ast.Expr) []models.StatePredicate {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []models.StatePredicate
	for _, el := range cl.Elts {
		lit, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var p models.StatePredicate
		for _, f := range lit.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, _ := kv.Key.(*ast.Ident)
			if id == nil {
				continue
			}
			s, err := decodeString(kv.Value)
			if err != nil {
				continue
			}
			switch id.Name {
			case "Gate":
				p.Gate = s
			case "Field":
				p.Field = s
			case "Value":
				p.Value = s
			}
		}
		if p.Field == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

// decodeStringSlice reads a `[]string{"a", "b"}` composite literal, skipping
// any non-string element.
func decodeStringSlice(e ast.Expr) []string {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []string
	for _, el := range cl.Elts {
		if s, err := decodeString(el); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func decodeString(e ast.Expr) (string, error) {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", fmt.Errorf("not a string literal")
	}
	return strconv.Unquote(bl.Value)
}

// decodeBool reads a `true`/`false` ident. Anything else reads false —
// PassKey is additive metadata, never load-bearing on its own.
func decodeBool(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "true"
}

// decodeSeriesSpec reads a `&models.SeriesSpec{…}` literal — the shape
// seriesSpecLiteral writes. Start/End arrive as time.Unix calls, matching
// the emitter.
func decodeSeriesSpec(e ast.Expr) (*models.SeriesSpec, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "SeriesSpec") {
		return nil, fmt.Errorf("datasetio: Series is not a models.SeriesSpec literal")
	}
	spec := &models.SeriesSpec{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Relative", "Bucket", "Fill", "ValueColumn", "Unit", "Format", "QueryField":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Series.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "Relative":
				spec.Relative = v
			case "Bucket":
				spec.Bucket = v
			case "Fill":
				spec.Fill = v
			case "ValueColumn":
				spec.ValueColumn = v
			case "Unit":
				spec.Unit = v
			case "Format":
				spec.Format = v
			case "QueryField":
				spec.QueryField = v
			}
		case "Decimals":
			spec.Decimals, _ = decodeInt(kv.Value)
		case "FromFraction":
			spec.FromFraction = decodeBool(kv.Value)
		case "Start", "End":
			t, err := decodeUnixTime(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Series.%s: %w", id.Name, err)
			}
			if id.Name == "Start" {
				spec.Start = t
			} else {
				spec.End = t
			}
		case "Aggregates":
			spec.Aggregates = decodeStringSlice(kv.Value)
		case "Filter":
			f, err := decodeSeriesFilter(kv.Value)
			if err != nil {
				return nil, err
			}
			spec.Filter = f
		case "GroupBy":
			g, err := decodeSeriesGroupBy(kv.Value)
			if err != nil {
				return nil, err
			}
			spec.GroupBy = g
		}
	}
	return spec, nil
}

// decodeUnixTime reads `time.Unix(sec, 0)` — the shape the emitter writes
// for absolute range bounds.
func decodeUnixTime(e ast.Expr) (t time.Time, err error) {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return t, fmt.Errorf("not a time.Unix call")
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return t, fmt.Errorf("not a time.Unix call")
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "time" || sel.Sel.Name != "Unix" || len(call.Args) != 2 {
		return t, fmt.Errorf("not a time.Unix call")
	}
	sec, err := decodeInt(call.Args[0])
	if err != nil {
		return t, err
	}
	return time.Unix(int64(sec), 0), nil
}

// decodeSeriesFilter reads the Filter field seriesSpecLiteral writes — a
// canonical predicate string — or the legacy `&models.SeriesFilter{Column:
// "…", Value: "…"}` shape, migrated to the equality it names. Empty reads
// back "", matching what the emitter omits.
func decodeSeriesFilter(e ast.Expr) (string, error) {
	if _, ok := e.(*ast.BasicLit); ok {
		s, err := decodeString(e)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(s) == "" {
			return "", nil
		}
		if _, err := models.DecodeSeriesFilter(s); err != nil {
			return "", fmt.Errorf("datasetio: Filter is not a predicate: %w", err)
		}
		return s, nil
	}
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "SeriesFilter") {
		return "", fmt.Errorf("datasetio: Filter is not a predicate string or models.SeriesFilter literal")
	}
	var column, value string
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Column":
			column, _ = decodeString(kv.Value)
		case "Value":
			value, _ = decodeString(kv.Value)
		}
	}
	return models.SeriesFilterCanonical(column, value), nil
}

// decodeSeriesGroupBy reads `[]models.SeriesGroupBy{{Column: "x", Depth:
// n}, …}`.
func decodeSeriesGroupBy(e ast.Expr) ([]models.SeriesGroupBy, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: GroupBy is not a slice literal")
	}
	var out []models.SeriesGroupBy
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var g models.SeriesGroupBy
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Column":
				g.Column, _ = decodeString(kv.Value)
			case "Depth":
				g.Depth, _ = decodeInt(kv.Value)
			}
		}
		if g.Column == "" {
			continue
		}
		out = append(out, g)
	}
	return out, nil
}

// decodeChartLayers reads `[]models.ChartLayer{{…}, …}` — the shape
// emitChartLayerValue writes. An unknown field is an error, so a layer is never
// silently reinterpreted.
func decodeChartLayers(e ast.Expr) ([]models.ChartLayer, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: ChartLayers is not a slice literal")
	}
	var out []models.ChartLayer
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var l models.ChartLayer
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Mark", "X", "Y", "Lo", "Hi", "Spread", "Count", "Color",
				"Label", "Stat", "Uncertainty", "Step", "Nulls", "ConnectUnder",
				"Stack", "BinRule", "Stroke":
				v, err := decodeString(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: ChartLayer.%s: %w", id.Name, err)
				}
				switch id.Name {
				case "Mark":
					l.Mark = v
				case "X":
					l.X = v
				case "Y":
					l.Y = v
				case "Lo":
					l.Lo = v
				case "Hi":
					l.Hi = v
				case "Spread":
					l.Spread = v
				case "Count":
					l.Count = v
				case "Color":
					l.Color = v
				case "Label":
					l.Label = v
				case "Stat":
					l.Stat = v
				case "Uncertainty":
					l.Uncertainty = v
				case "Step":
					l.Step = v
				case "Nulls":
					l.Nulls = v
				case "ConnectUnder":
					l.ConnectUnder = v
				case "Stack":
					l.Stack = v
				case "BinRule":
					l.BinRule = v
				case "Stroke":
					l.Stroke = v
				}
			case "Window", "BinCount", "Degree", "YAxis":
				v, err := decodeInt(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: ChartLayer.%s: %w", id.Name, err)
				}
				switch id.Name {
				case "Window":
					l.Window = v
				case "BinCount":
					l.BinCount = v
				case "Degree":
					l.Degree = v
				case "YAxis":
					l.YAxis = v
				}
			case "Alpha", "Level", "Value", "InnerRadius":
				v, err := decodeFloat(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: ChartLayer.%s: %w", id.Name, err)
				}
				switch id.Name {
				case "Alpha":
					l.Alpha = v
				case "Level":
					l.Level = v
				case "Value":
					l.Value = v
				case "InnerRadius":
					l.InnerRadius = v
				}
			case "Horizontal":
				l.Horizontal = decodeBool(kv.Value)
			case "Hidden":
				l.Hidden = decodeBool(kv.Value)
			default:
				return nil, fmt.Errorf("datasetio: ChartLayer has no field %s", id.Name)
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// decodeBoardSpec reads a `&models.BoardSpec{…}` literal — the shape
// boardSpecLiteral writes. Absent slots stay empty. The pre-method
// `PersistMoves: true` flag still reads (as a save) so boards saved before
// page-method moves load; nothing writes it anymore.
func decodeBoardSpec(e ast.Expr) (*models.BoardSpec, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "BoardSpec") {
		return nil, fmt.Errorf("datasetio: Board is not a models.BoardSpec literal")
	}
	spec := &models.BoardSpec{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "TitleField", "BadgeField", "LabelsField", "AssigneesField", "ColumnField":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Board.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "TitleField":
				spec.TitleField = v
			case "BadgeField":
				spec.BadgeField = v
			case "LabelsField":
				spec.LabelsField = v
			case "AssigneesField":
				spec.AssigneesField = v
			case "ColumnField":
				spec.ColumnField = v
			}
		case "Move", "MoveMethod":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Board.%s: %w", id.Name, err)
			}
			if id.Name == "Move" {
				spec.Move = models.BoardMoveKind(v)
			} else {
				spec.MoveMethod = v
			}
		case "PersistMoves":
			if decodeBool(kv.Value) {
				spec.Move = models.BoardMoveSave
			}
		}
	}
	return spec, nil
}

// decodeBoardLanes reads `[]models.BoardLane{{…}, …}` — the shape the
// dataset emitter writes. Unknown fields are skipped so a newer lane
// vocabulary still loads.
func decodeBoardLanes(e ast.Expr) ([]models.BoardLane, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: BoardLanes is not a slice literal")
	}
	var out []models.BoardLane
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var l models.BoardLane
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Key", "Title":
				v, err := decodeString(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: BoardLane.%s: %w", id.Name, err)
				}
				if id.Name == "Key" {
					l.Key = v
				} else {
					l.Title = v
				}
			case "WipLimit":
				v, err := decodeInt(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("datasetio: BoardLane.%s: %w", id.Name, err)
				}
				l.WipLimit = v
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// decodeTimelineSpec reads a `&models.TimelineSpec{…}` literal — the shape
// timelineSpecLiteral writes. Absent slots stay empty. A mark's Color is
// refused wherever it appears: a mark's colour is its tone, and a
// hand-authored colour would silently diverge from what the Bind panel
// writes back.
func decodeTimelineSpec(e ast.Expr) (*models.TimelineSpec, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "TimelineSpec") {
		return nil, fmt.Errorf("datasetio: Timeline is not a models.TimelineSpec literal")
	}
	spec := &models.TimelineSpec{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "ActorField", "ActionField", "TargetField", "TitleField", "BodyField", "TimeField", "MarkField":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Timeline.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "ActorField":
				spec.ActorField = v
			case "ActionField":
				spec.ActionField = v
			case "TargetField":
				spec.TargetField = v
			case "TitleField":
				spec.TitleField = v
			case "BodyField":
				spec.BodyField = v
			case "TimeField":
				spec.TimeField = v
			case "MarkField":
				spec.MarkField = v
			}
		case "Marks":
			marks, err := decodeValueIcons(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Timeline.Marks: %w", err)
			}
			spec.Marks = marks
		default:
			return nil, fmt.Errorf("datasetio: TimelineSpec has no field %s — a mark's colour is its tone", id.Name)
		}
	}
	return spec, nil
}

// decodeValueIcons reads a `[]inputs.ValueIcon{…}` mark list — each entry a
// value, an icon and a tone. A Color entry is refused: marks carry no
// colour of their own.
func decodeValueIcons(e ast.Expr) ([]inputs.ValueIcon, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("Marks is not a slice literal")
	}
	var out []inputs.ValueIcon
	for _, el := range cl.Elts {
		ecl, ok := el.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var v inputs.ValueIcon
		for _, f := range ecl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Value", "Icon":
				s, err := decodeString(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("ValueIcon.%s: %w", id.Name, err)
				}
				if id.Name == "Value" {
					v.Value = s
				} else {
					v.Icon = s
				}
			case "Tone":
				tone, err := decodeTone(kv.Value)
				if err != nil {
					return nil, fmt.Errorf("ValueIcon.Tone: %w", err)
				}
				v.Tone = tone
			case "Color":
				return nil, fmt.Errorf("ValueIcon.Color: a mark's colour is its tone — drop the colour")
			default:
				return nil, fmt.Errorf("ValueIcon has no field %s", id.Name)
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// decodeTone reads a mark's tone in either authored form: the declared
// constant `inputs.ToneSuccess`, the shape emitValueIconValue writes, or an
// inputs.ParseTone("success") call. A word no tone answers to is refused
// rather than silently dropped to neutral.
func decodeTone(e ast.Expr) (inputs.Tone, error) {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "inputs" {
			return inputs.ToneNeutral, fmt.Errorf("tone is not an inputs.Tone… constant or inputs.ParseTone call")
		}
		name := sel.Sel.Name
		if !strings.HasPrefix(name, "Tone") {
			return inputs.ToneNeutral, fmt.Errorf("tone is not an inputs.Tone… constant or inputs.ParseTone call")
		}
		word := strings.ToLower(strings.TrimPrefix(name, "Tone"))
		for _, t := range inputs.Tones() {
			if t != inputs.ToneNeutral && t.String() == word {
				return t, nil
			}
		}
		return inputs.ToneNeutral, fmt.Errorf("unknown tone %q", word)
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return inputs.ToneNeutral, fmt.Errorf("tone is not an inputs.Tone… constant or inputs.ParseTone call")
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return inputs.ToneNeutral, fmt.Errorf("tone is not an inputs.ParseTone call")
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "inputs" || sel.Sel.Name != "ParseTone" {
		return inputs.ToneNeutral, fmt.Errorf("tone is not an inputs.ParseTone call")
	}
	word, err := decodeString(call.Args[0])
	if err != nil {
		return inputs.ToneNeutral, err
	}
	for _, t := range inputs.Tones() {
		if strings.EqualFold(strings.TrimSpace(word), t.String()) {
			return t, nil
		}
	}
	return inputs.ToneNeutral, fmt.Errorf("unknown tone %q", word)
}

// decodeEdgeSource reads a `&models.EdgeSource{…}` literal — the shape
// edgeSourceLiteral writes. Absent fields stay empty (no Table reads back
// as self-edges); unknown fields are skipped so a newer edge vocabulary
// still loads.
func decodeEdgeSource(e ast.Expr) (*models.EdgeSource, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "EdgeSource") {
		return nil, fmt.Errorf("datasetio: Edge is not a models.EdgeSource literal")
	}
	edge := &models.EdgeSource{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Table", "FromField", "ToField", "LabelField":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Edge.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "Table":
				edge.Table = v
			case "FromField":
				edge.FromField = v
			case "ToField":
				edge.ToField = v
			case "LabelField":
				edge.LabelField = v
			}
		case "SampleRows":
			rows, err := decodeSampleRows(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Edge.SampleRows: %w", err)
			}
			edge.SampleRows = rows
		case "Filter":
			filter, err := decodeFilter(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: Edge.Filter: %w", err)
			}
			edge.Filter = filter
		}
	}
	return edge, nil
}

// decodeGraphLayout reads `map[string]models.NodePosition{"id": {X: ..,
// Y: ..}, …}` — the shape the dataset emitter writes for pinned layouts.
func decodeGraphLayout(e ast.Expr) (map[string]models.NodePosition, error) {
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("datasetio: GraphLayout is not a map literal")
	}
	var out map[string]models.NodePosition
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, err := decodeString(kv.Key)
		if err != nil {
			continue
		}
		pos, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var p models.NodePosition
		for _, f := range pos.Elts {
			fkv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := fkv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			v, err := decodeInt(fkv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: GraphLayout.%s: %w", id.Name, err)
			}
			if id.Name == "X" {
				p.X = v
			} else if id.Name == "Y" {
				p.Y = v
			}
		}
		if out == nil {
			out = map[string]models.NodePosition{}
		}
		out[key] = p
	}
	return out, nil
}

// decodeGraphPins reads a `&models.GraphPinFields{…}` literal — the shape
// the dataset emitter writes. Absent slots stay empty.
func decodeGraphPins(e ast.Expr) (*models.GraphPinFields, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "GraphPinFields") {
		return nil, fmt.Errorf("datasetio: GraphPins is not a models.GraphPinFields literal")
	}
	pins := &models.GraphPinFields{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		v, err := decodeString(kv.Value)
		if err != nil {
			return nil, fmt.Errorf("datasetio: GraphPins.%s: %w", id.Name, err)
		}
		switch id.Name {
		case "XField":
			pins.XField = v
		case "YField":
			pins.YField = v
		}
	}
	return pins, nil
}

// decodeUMLSpec reads a `&models.UMLSpec{…}` literal — the shape
// umlSpecLiteral writes. Absent slots stay empty.
func decodeUMLSpec(e ast.Expr) (*models.UMLSpec, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "UMLSpec") {
		return nil, fmt.Errorf("datasetio: UML is not a models.UMLSpec literal")
	}
	spec := &models.UMLSpec{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "ClassField", "AttrsField", "MethodsField", "PackageField", "StereoField":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: UML.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "ClassField":
				spec.ClassField = v
			case "AttrsField":
				spec.AttrsField = v
			case "MethodsField":
				spec.MethodsField = v
			case "PackageField":
				spec.PackageField = v
			case "StereoField":
				spec.StereoField = v
			}
		}
	}
	return spec, nil
}

// decodeUMLEdge reads a `&models.UMLEdge{…}` literal — the shape
// umlEdgeLiteral writes.
func decodeUMLEdge(e ast.Expr) (*models.UMLEdge, error) {
	if u, ok := e.(*ast.UnaryExpr); ok {
		e = u.X
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok || !isQualifiedType(cl.Type, "models", "UMLEdge") {
		return nil, fmt.Errorf("datasetio: UMLEdges is not a models.UMLEdge literal")
	}
	edge := &models.UMLEdge{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch id.Name {
		case "Table", "FromField", "ToField", "KindField", "LabelField":
			v, err := decodeString(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: UMLEdge.%s: %w", id.Name, err)
			}
			switch id.Name {
			case "Table":
				edge.Table = v
			case "FromField":
				edge.FromField = v
			case "ToField":
				edge.ToField = v
			case "KindField":
				edge.KindField = v
			case "LabelField":
				edge.LabelField = v
			}
		case "SampleRows":
			rows, err := decodeSampleRows(kv.Value)
			if err != nil {
				return nil, fmt.Errorf("datasetio: UMLEdge.SampleRows: %w", err)
			}
			edge.SampleRows = rows
		}
	}
	return edge, nil
}

// decodeInt reads an integer basic literal.
func decodeInt(e ast.Expr) (int, error) {
	bl, ok := e.(*ast.BasicLit)
	if !ok {
		return 0, fmt.Errorf("not an integer literal")
	}
	return strconv.Atoi(bl.Value)
}

// decodeFloat reads a float basic literal (an integer literal reads as its
// float value, so hand-written `Value: 3` still loads).
func decodeFloat(e ast.Expr) (float64, error) {
	bl, ok := e.(*ast.BasicLit)
	if !ok {
		return 0, fmt.Errorf("not a numeric literal")
	}
	return strconv.ParseFloat(bl.Value, 64)
}

// isQualifiedType reports whether t is the composite-literal type `pkg.name`.
func isQualifiedType(t ast.Expr, pkg, name string) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && sel.Sel.Name == name
}

// selectorName returns the selector tail of `pkg.Tail` (e.g. "models.Asc" →
// "Asc"), or "" when e is not a selector on pkg.
func selectorName(e ast.Expr, pkg string) string {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
		return sel.Sel.Name
	}
	return ""
}
