package datasetio

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// graphRegistryKey is the Go type a stamping-graph dataset target must
// resolve to — Graph.AddNode is the only per-node seam glimmer ships.
const graphRegistryKey = "*graphs.Graph"

// IsGraphTarget reports whether ds stamps graph nodes rather than any
// rows/series/board sink: it carries an edge source (possibly empty, for
// nodes-only) and its target is a Graph.
func IsGraphTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if !ds.IsGraph() {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.RegistryKey() == graphRegistryKey
}

// emitGraphBinding renders the wiring for a Graph whose nodes come from a
// query: the nodes source projects the item-binding fields, each row stamps
// the item template into a node, the edge source connects them, and the
// graph arranges. It reuses the container's template machinery verbatim —
// the construction statements and the per-row updater — and only places
// differently: nodes on a canvas instead of widgets in a layout.
//
// There is no databinding.Bind: without a filter UI only constant filter
// clauses can exist, and those the server applies from the dataset var. A
// dynamic (widget/context/record/derived) clause would silently never apply,
// so it is refused rather than emitted dead.
func emitGraphBinding(ds models.Dataset, bc BindContext, srcVar, targetVar, dsVar, appear, watch string) (string, error) {
	if bc.EmitItemTemplate == nil {
		return "", fmt.Errorf("databinding bind: dataset %q targets graph %q but no item-template emitter is available", ds.Name, ds.Target)
	}
	for _, ref := range ds.Filter {
		if ref.Kind != models.RefKindConstant {
			return "", fmt.Errorf("databinding bind: graph %q supports constant filter clauses only", ds.Target)
		}
	}
	// Edges exist as soon as an endpoint field is authored; picking an edges
	// table alone is "not yet configured" and stays inert. An endpoint half
	// that names no partner can never connect, so it is refused rather than
	// emitted into a diagram that renders nodes without edges. A wholly
	// empty edge source is the nodes-only graph, which is valid.
	if e := ds.Edge; e != nil && (e.FromField != "" || e.ToField != "" || e.LabelField != "") {
		if e.FromField == "" || e.ToField == "" {
			return "", fmt.Errorf("databinding bind: graph %q names edge fields without both endpoints — set From and To in the Edges step", ds.Target)
		}
	}
	body, rootVar, err := bc.EmitItemTemplate(ds)
	if err != nil {
		return "", err
	}
	updater, err := emitItemUpdater(ds, bc)
	if err != nil {
		return "", err
	}
	// A function-owned nodes source has no Activate/Watch affordance, so the
	// precomputed appear/watch lines (written against a query source) do not
	// apply — the function owns its own state.
	if ds.SourceFunc != nil {
		appear = ""
		watch = ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t// %s ← %s (graph)\n", ds.Target, dsVar)

	nodesDecl, nodesWatch, nodesPoll := graphNodesSource(ds, bc, srcVar, dsVar)
	b.WriteString(nodesDecl)
	edgeDecl, edgeWatch, edgePoll, err := graphEdgeSource(ds)
	if err != nil {
		return "", err
	}
	b.WriteString(edgeDecl)
	fmt.Fprintf(&b, "\tbuildGraphNode := func(r data.Row) *graphs.GraphNode {\n")
	b.WriteString(body)
	fmt.Fprintf(&b, "\t\t(%s)(r)\n", updater)
	fmt.Fprintf(&b, "\t\treturn &graphs.GraphNode{NodeID: string(r.Key), Widget: %s}\n", rootVar)
	b.WriteString("\t}\n")
	fmt.Fprintf(&b, "\tedgeFields := gqlsource.GraphEdgeFields{FromField: %s, ToField: %s, LabelField: %s}\n",
		strconv.Quote(edgeFrom(ds)), strconv.Quote(edgeTo(ds)), strconv.Quote(edgeLabel(ds)))
	fmt.Fprintf(&b, "\tgqlsource.LiveGraph(%s, %s, %s, buildGraphNode, edgeFields, %s, %s, %s)\n",
		targetVar, nodesPoll, edgePoll, emitGraphPinned(ds.GraphLayout), strconv.Quote(graphPinX(ds)), strconv.Quote(graphPinY(ds)))
	fmt.Fprintf(&b, "\t%s.OnUpdate = func() { gqlsource.PollGraph(%s, %s) }\n", targetVar, nodesPoll, edgePoll)
	b.WriteString(appear)
	b.WriteString(nodesWatch)
	b.WriteString(edgeWatch)
	return b.String(), nil
}

// graphNodesSource declares the nodes source: a table query through the
// dataset var, or the author's function. Returns the declaration lines, the
// Watch line (tables only — a function owns its own state), and the poll
// expression for PollGraph.
func graphNodesSource(ds models.Dataset, bc BindContext, srcVar, dsVar string) (decl, watch, poll string) {
	if ds.SourceFunc != nil {
		fn := ds.SourceFunc.Name + "()"
		if ds.SourceFunc.Recv != "" {
			recv := bc.RecvVar
			if recv == "" {
				recv = "recv"
			}
			fn = recv + "." + fn
		}
		return fmt.Sprintf("\t%s := %s\n", srcVar, fn), "", srcVar
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames(%s.ItemFields()))\n",
		srcVar, dsVar, dsVar)
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	watch = fmt.Sprintf("\tgo %s.Watch(ctx)\n", srcVar)
	return b.String(), watch, srcVar
}

// graphEdgeSource declares the edges source: a second table query through a
// synthetic dataset. Anything less than a table with both endpoints resolves
// to nil — self-edges read the node rows, and an unconfigured edges step
// (table picked, fields not yet chosen) stays inert rather than fetching a
// fieldless query. Returns the declaration lines, the Watch line, and the
// graphPinX/graphPinY read the omni pin columns for LiveGraph: empty when
// positions persist designer-locally (or not at all).
func graphPinX(ds models.Dataset) string {
	if ds.GraphPins == nil {
		return ""
	}
	return ds.GraphPins.XField
}

func graphPinY(ds models.Dataset) string {
	if ds.GraphPins == nil {
		return ""
	}
	return ds.GraphPins.YField
}

// LiveGraph/PollGraph edges argument.
func graphEdgeSource(ds models.Dataset) (decl, watch, arg string, err error) {
	if ds.Edge == nil || ds.Edge.Table == "" || ds.Edge.FromField == "" || ds.Edge.ToField == "" {
		return "", "", "nil", nil
	}
	base := catalog.VarName(ds.Target)
	dsVar := base + "EdgeDs"
	srcVar := base + "Edges"
	fields := ds.Edge.EdgeFields()
	quoted := make([]string, len(fields))
	for i, f := range fields {
		quoted[i] = strconv.Quote(f)
	}
	for _, ref := range ds.Edge.Filter {
		if ref.Kind != models.RefKindConstant {
			return "", "", "", fmt.Errorf("databinding bind: graph %q supports constant edge filters only", ds.Target)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := models.Dataset{Op: ops.TableQuery{Field: %s}%s}\n",
		dsVar, strconv.Quote(ds.Edge.Table), emitEdgeFilter(ds.Edge.EffectiveFilter()))
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames([]string{%s}))\n",
		srcVar, dsVar, strings.Join(quoted, ", "))
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	watch = fmt.Sprintf("\tgo %s.Watch(ctx)\n", srcVar)
	return b.String(), watch, srcVar, nil
}

// edgeFrom/edgeTo/edgeLabel read the edge field mapping, tolerating a
// nodes-only (empty) edge source.
func edgeFrom(ds models.Dataset) string {
	if ds.Edge == nil {
		return ""
	}
	return ds.Edge.FromField
}

// edgeTo reads the edge target field.
func edgeTo(ds models.Dataset) string {
	if ds.Edge == nil {
		return ""
	}
	return ds.Edge.ToField
}

// edgeLabel reads the edge label field.
func edgeLabel(ds models.Dataset) string {
	if ds.Edge == nil {
		return ""
	}
	return ds.Edge.LabelField
}

// emitEdgeFilter renders the `, Filter: map[string]models.Ref{…}` tail of
// the synthetic edges dataset literal — "" when there are no clauses, so an
// unfiltered edges query stays a bare table fetch.
func emitEdgeFilter(filter map[string]models.Ref) string {
	if len(filter) == 0 {
		return ""
	}
	var parts []string
	for _, k := range sortedKeys(filter) {
		parts = append(parts, fmt.Sprintf("%s: %s", strconv.Quote(k), emitRef(filter[k])))
	}
	return ", Filter: map[string]models.Ref{" + strings.Join(parts, ", ") + "}"
}

// emitGraphPinned renders the pinned-positions argument for LiveGraph: a
// `map[string]gqlsource.PinnedPoint` literal in sorted key order (map
// iteration is random, and the emitter must be deterministic), or nil when
// nothing is pinned.
func emitGraphPinned(layout map[string]models.NodePosition) string {
	if len(layout) == 0 {
		return "nil"
	}
	keys := make([]string, 0, len(layout))
	for k := range layout {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s: {X: %d, Y: %d}", strconv.Quote(k), layout[k].X, layout[k].Y)
	}
	return "map[string]gqlsource.PinnedPoint{" + strings.Join(parts, ", ") + "}"
}

// edgeSourceLiteral renders a `&models.EdgeSource{…}` value — the shape the
// dataset var carries. Empty fields are omitted (an empty Table reads back
// as self-edges); the parser tolerates every absence.
func edgeSourceLiteral(s models.EdgeSource) string {
	var f []string
	add := func(name, v string) {
		if v != "" {
			f = append(f, fmt.Sprintf("%s: %s", name, strconv.Quote(v)))
		}
	}
	add("Table", s.Table)
	add("FromField", s.FromField)
	add("ToField", s.ToField)
	add("LabelField", s.LabelField)
	if len(s.Filter) > 0 {
		var parts []string
		for _, k := range sortedKeys(s.Filter) {
			parts = append(parts, fmt.Sprintf("%s: %s", strconv.Quote(k), emitRef(s.Filter[k])))
		}
		f = append(f, "Filter: map[string]models.Ref{"+strings.Join(parts, ", ")+"}")
	}
	if len(s.SampleRows) > 0 {
		var rows []string
		for _, row := range s.SampleRows {
			rows = append(rows, emitSampleMap(row))
		}
		f = append(f, "SampleRows: []map[string]any{"+strings.Join(rows, ", ")+"}")
	}
	return "models.EdgeSource{" + strings.Join(f, ", ") + "}"
}
