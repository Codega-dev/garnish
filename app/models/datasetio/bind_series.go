package datasetio

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// Series bindings emit a different shape from every other dataset: a chart
// consumes columnar frames, not rows, so the generated code builds a
// gqlsource.FrameSource, hands the chart its query and its layer recipe, and
// lets the chart's own Update pump drain the async result.
//
// It lives in its own file because the emitted shape shares nothing with the
// rows/options/value paths beyond the dataset header — folding it into
// emitDatasetBinding's chain would mean threading rows-specific plumbing
// (column bindings, cell widgets, row clauses) past a consumer that has no
// rows.

// emitSeriesBinding generates the binding for a bucketed time-series dataset.
func emitSeriesBinding(ds models.Dataset, bc BindContext) (string, error) {
	if ds.Series == nil {
		return "", fmt.Errorf("datasetio: %s has no series spec", ds.Name)
	}
	if ds.Target == "" {
		return "", fmt.Errorf("datasetio: series dataset %s has no target", ds.Name)
	}
	spec := *ds.Series
	base := catalog.VarName(ds.Name)
	srcVar := base + "Src"
	targetVar := catalog.VarName(ds.Target)

	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFrameSource(gqlsource.FrameConfig{\n", srcVar)
	b.WriteString("\t\tSeriesConfig: gqlsource.SeriesConfig{\n")
	b.WriteString("\t\t\tEndpoint:   cfg.ServerURL,\n")
	b.WriteString("\t\t\tAPIKey:     cfg.DataToken(),\n")
	fmt.Fprintf(&b, "\t\t\tQueryField: %q,\n", seriesQueryField(ds))
	b.WriteString("\t\t},\n")
	if spec.Unit != "" {
		fmt.Fprintf(&b, "\t\tUnit: %q,\n", spec.Unit)
	}
	if spec.Format != "" {
		fmt.Fprintf(&b, "\t\tFormat: %q,\n", spec.Format)
	}
	if spec.Decimals != 0 {
		fmt.Fprintf(&b, "\t\tDecimals: %d,\n", spec.Decimals)
	}
	if spec.FromFraction {
		b.WriteString("\t\tFromFraction: true,\n")
	}
	b.WriteString("\t})\n")

	drivers, err := seriesDrivers(ds, bc)
	if err != nil {
		return "", err
	}

	// The query is rebuilt on every refresh rather than captured once, so a
	// relative range ("last 6h") keeps meaning the last six hours instead of
	// freezing at the moment the page was built.
	if len(drivers) == 0 {
		fmt.Fprintf(&b, "\t%sQuery := func() data.SeriesQuery {\n", base)
		fmt.Fprintf(&b, "\t\treturn %s.Query(time.Now())\n", seriesSpecLiteral(spec))
		b.WriteString("\t}\n")

		fmt.Fprintf(&b, "\t%s.Query = %sQuery()\n", targetVar, base)
	} else {
		if err := emitSeriesRefresh(&b, ds, spec, base, targetVar, drivers, bc); err != nil {
			return "", err
		}
	}
	if layers := ds.ChartLayers; len(layers) > 0 {
		fmt.Fprintf(&b, "\t%s.Layers = []charts.Layer{\n", targetVar)
		for _, l := range layers {
			fmt.Fprintf(&b, "\t\t%s,\n", chartLayerLiteral(l))
		}
		b.WriteString("\t}\n")
	}
	if len(drivers) == 0 {
		fmt.Fprintf(&b, "\t%s.OnAppear = func() {\n", targetVar)
		fmt.Fprintf(&b, "\t\t%s.Query = %sQuery()\n", targetVar, base)
		fmt.Fprintf(&b, "\t\t%s.Refresh()\n", targetVar)
		b.WriteString("\t}\n")
		fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, srcVar)
		return b.String(), nil
	}
	fmt.Fprintf(&b, "\t%sRefreshSeries()\n", base)
	fmt.Fprintf(&b, "\t%s.OnAppear = func() {\n", targetVar)
	fmt.Fprintf(&b, "\t\t%sRefreshSeries()\n", base)
	b.WriteString("\t}\n")
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, srcVar)
	for _, d := range drivers {
		fmt.Fprintf(&b, "\t%s.%s(func(%s) { %sRefreshSeries() })\n",
			catalog.VarName(d.ref.Widget), d.out.Subscribe, seriesDriverCallback(d, bc), base)
	}
	return b.String(), nil
}

// emitSeriesRefresh renders the refresh closure for a driven filter: it
// resolves each widget output live, suppresses the query to a blank chart
// on a skip-policy empty, and re-queries otherwise. Driver changes
// re-enter through the subscriptions below.
func emitSeriesRefresh(b *strings.Builder, ds models.Dataset, spec models.SeriesSpec, base, targetVar string, drivers []seriesDriver, bc BindContext) error {
	fmt.Fprintf(b, "\t%sRefreshSeries := func() {\n", base)
	fmt.Fprintf(b, "\t\tspec := %s\n", seriesSpecLiteral(spec))
	b.WriteString("\t\tresolve := func(r models.SeriesWidgetRef) any {\n")
	b.WriteString("\t\t\tswitch models.SeriesRefKey(r) {\n")
	for _, d := range drivers {
		read, err := seriesDriverRead(d)
		if err != nil {
			return err
		}
		fmt.Fprintf(b, "\t\t\tcase %s:\n", strconv.Quote(models.SeriesRefKey(d.ref)))
		fmt.Fprintf(b, "\t\t\t\treturn %s\n", read)
	}
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\treturn nil\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tq, skip := spec.QueryResolved(time.Now(), resolve)\n")
	b.WriteString("\t\tif skip {\n")
	fmt.Fprintf(b, "\t\t\t%s.Clear()\n", targetVar)
	b.WriteString("\t\t\treturn\n")
	b.WriteString("\t\t}\n")
	fmt.Fprintf(b, "\t\t%s.Query = q\n", targetVar)
	fmt.Fprintf(b, "\t\t%s.Refresh()\n", targetVar)
	b.WriteString("\t}\n")
	return nil
}

// seriesDriver is one distinct widget output a driven filter reads,
// validated against the registry like a rows filter operand.
type seriesDriver struct {
	ref models.SeriesWidgetRef
	out *catalog.BindOutput
	typ string
}

// seriesDrivers validates every widget ref a driven filter names and
// resolves its bindable output. Const filters need none. Unknown widgets
// and outputs are emit errors, never silent no-ops.
func seriesDrivers(ds models.Dataset, bc BindContext) ([]seriesDriver, error) {
	if ds.Series == nil {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []seriesDriver
	for _, r := range models.SeriesWidgetRefs(ds.Series.Filter) {
		key := r.Widget + "." + r.Field + "." + r.Column
		if seen[key] {
			continue
		}
		seen[key] = true
		typ := ""
		if bc.NodeType != nil {
			typ = bc.NodeType(r.Widget)
		}
		if typ == "" {
			return nil, fmt.Errorf("datasetio: series %q references unknown widget %q", ds.Name, r.Widget)
		}
		if bc.Reg == nil {
			return nil, fmt.Errorf("datasetio: series %q needs a registry to resolve %q", ds.Name, key)
		}
		resolved := findOutput(bc.Reg, typ, r.Field)
		if resolved == nil {
			return nil, fmt.Errorf("datasetio: %s has no bindable output %q", typ, r.Field)
		}
		out = append(out, seriesDriver{ref: r, out: resolved, typ: typ})
	}
	return out, nil
}

// seriesDriverRead renders one resolve case's read expression: the plain
// output accessor, or the row-field reader for a column-pinned row output.
// A column on any other output is an emit error - only Tree row outputs
// (selectedRow/activatedRow/actionRow) read a column.
func seriesDriverRead(d seriesDriver) (string, error) {
	v := catalog.VarName(d.ref.Widget)
	if d.ref.Column == "" {
		return fmt.Sprintf("%s.%s()", v, d.out.Accessor), nil
	}
	method, ok := seriesRowFieldReader(d.ref.Field)
	if !ok {
		return "", fmt.Errorf("datasetio: output %q takes no column", d.ref.Field)
	}
	return fmt.Sprintf("%s.%s(%s)", v, method, strconv.Quote(d.ref.Column)), nil
}

// seriesRowFieldReader maps a row output to its column reader. The widget
// type itself is not re-checked here: authoring only offers columns on
// Tree-family outputs, and anything else fails to compile naming a
// missing method - loud, at the use.
func seriesRowFieldReader(field string) (string, bool) {
	switch field {
	case "selectedRow":
		return "SelectedRowField", true
	case "activatedRow":
		return "ActivatedRowField", true
	case "actionRow":
		return "ActionRowField", true
	}
	return "", false
}

// seriesDriverCallback renders the subscribe closure's parameter list for
// one driver: empty for a nullary subscribe, the qualified event type
// otherwise. The payload is ignored - the refresh re-reads via accessors.
func seriesDriverCallback(d seriesDriver, bc BindContext) string {
	if d.out.EventArg == "" {
		return ""
	}
	arg := d.out.EventArg
	if needsQualifier(arg) {
		if e := bc.Reg.Get(d.typ); e != nil && e.Qualifier != "" {
			arg = qualifyTypeName(arg, e.Qualifier)
		}
	}
	return arg
}

// seriesQueryField is the server field this dataset reads, falling back to the
// dataset's own name when the spec did not name one.
func seriesQueryField(ds models.Dataset) string {
	if ds.Series != nil && ds.Series.QueryField != "" {
		return ds.Series.QueryField
	}
	return ds.Name
}

// seriesSpecLiteral renders the spec as a Go composite literal. The spec is
// authored data, so it is emitted as readable source a person can edit rather
// than as an encoded blob.
func seriesSpecLiteral(s models.SeriesSpec) string {
	var f []string
	if s.Relative != "" {
		f = append(f, fmt.Sprintf("Relative: %q", s.Relative))
	}
	if !s.Start.IsZero() {
		f = append(f, fmt.Sprintf("Start: time.Unix(%d, 0)", s.Start.Unix()))
	}
	if !s.End.IsZero() {
		f = append(f, fmt.Sprintf("End: time.Unix(%d, 0)", s.End.Unix()))
	}
	if s.Bucket != "" {
		f = append(f, fmt.Sprintf("Bucket: %q", s.Bucket))
	}
	if len(s.Aggregates) > 0 {
		f = append(f, "Aggregates: []string{"+quoteJoin(s.Aggregates)+"}")
	}
	if s.Fill != "" {
		f = append(f, fmt.Sprintf("Fill: %q", s.Fill))
	}
	if len(s.GroupBy) > 0 {
		var gs []string
		for _, g := range s.GroupBy {
			if g.Depth > 0 {
				gs = append(gs, fmt.Sprintf("{Column: %q, Depth: %d}", g.Column, g.Depth))
			} else {
				gs = append(gs, fmt.Sprintf("{Column: %q}", g.Column))
			}
		}
		f = append(f, "GroupBy: []models.SeriesGroupBy{"+strings.Join(gs, ", ")+"}")
	}
	if s.ValueColumn != "" {
		f = append(f, fmt.Sprintf("ValueColumn: %q", s.ValueColumn))
	}
	if s.Unit != "" {
		f = append(f, fmt.Sprintf("Unit: %q", s.Unit))
	}
	if s.Format != "" {
		f = append(f, fmt.Sprintf("Format: %q", s.Format))
	}
	if s.Decimals != 0 {
		f = append(f, fmt.Sprintf("Decimals: %d", s.Decimals))
	}
	if s.FromFraction {
		f = append(f, "FromFraction: true")
	}
	if s.QueryField != "" {
		f = append(f, fmt.Sprintf("QueryField: %q", s.QueryField))
	}
	if s.Filter != "" {
		f = append(f, fmt.Sprintf("Filter: %q", s.Filter))
	}
	return "models.SeriesSpec{" + strings.Join(f, ", ") + "}"
}

// chartLayerLiteral renders one layer as a charts.Layer composite literal.
// Only the fields the designer actually set are emitted, so the generated
// source states the configuration rather than restating every default.
func chartLayerLiteral(l models.ChartLayer) string {
	var f []string
	add := func(name, val string) { f = append(f, name+": "+val) }

	if m := l.Mark; m != "" && m != "line" {
		add("Mark", "charts."+markConst(m))
	}
	for _, p := range []struct{ name, v string }{
		{"X", l.X}, {"Y", l.Y}, {"Lo", l.Lo}, {"Hi", l.Hi},
		{"Spread", l.Spread}, {"Count", l.Count}, {"Color", l.Color}, {"Label", l.Label},
	} {
		if p.v != "" {
			add(p.name, strconv.Quote(p.v))
		}
	}
	if l.Stat != "" && l.Stat != "none" {
		add("Stat", "charts."+statConst(l.Stat))
	}
	if l.Window > 0 {
		add("Window", strconv.Itoa(l.Window))
	}
	if l.Alpha > 0 {
		add("Alpha", strconv.FormatFloat(l.Alpha, 'g', -1, 64))
	}
	if l.BinCount > 0 {
		add("BinCount", strconv.Itoa(l.BinCount))
	}
	if l.Degree > 1 {
		add("Degree", strconv.Itoa(l.Degree))
	}
	if l.Uncertainty != "" && l.Uncertainty != "none" {
		add("Uncertainty", "charts."+uncertaintyConst(l.Uncertainty))
	}
	if l.Level > 0 {
		add("Level", strconv.FormatFloat(l.Level, 'g', -1, 64))
	}
	if l.Step != "" && l.Step != "none" {
		add("Step", "charts."+stepConst(l.Step))
	}
	if l.Nulls != "" && l.Nulls != "gap" {
		add("Nulls", "charts."+nullConst(l.Nulls))
	}
	if l.Stack != "" && l.Stack != "none" {
		add("Stack", "charts."+stackConst(l.Stack))
	}
	if l.Stroke != "" && l.Stroke != "solid" {
		add("Stroke", "charts."+strokeConst(l.Stroke))
	}
	if l.InnerRadius > 0 {
		add("InnerRadius", strconv.FormatFloat(l.InnerRadius, 'g', -1, 64))
	}
	if l.YAxis > 0 {
		add("YAxis", strconv.Itoa(l.YAxis))
	}
	if l.Value != 0 {
		add("Value", strconv.FormatFloat(l.Value, 'g', -1, 64))
	}
	if l.Horizontal {
		add("Horizontal", "true")
	}
	return "charts.Layer{" + strings.Join(f, ", ") + "}"
}

// The const-name mappings below turn a persisted lowercase name into the Go
// identifier the emitted source needs. They are deliberately explicit rather
// than derived, so an unknown name produces a compile error in the generated
// file instead of a silently wrong default.

func markConst(s string) string {
	switch s {
	case "area":
		return "MarkArea"
	case "band":
		return "MarkBand"
	case "dot":
		return "MarkDot"
	case "bar":
		return "MarkBar"
	case "rule":
		return "MarkRule"
	case "funnel":
		return "MarkFunnel"
	case "arc":
		return "MarkArc"
	}
	return "MarkLine"
}

func statConst(s string) string {
	switch s {
	case "linreg":
		return "StatLinReg"
	case "rolling":
		return "StatRolling"
	case "bins":
		return "StatBins"
	case "ewma":
		return "StatEWMA"
	case "cumsum":
		return "StatCumSum"
	}
	return "StatNone"
}

func uncertaintyConst(s string) string {
	switch s {
	case "sd":
		return "UncertaintySD"
	case "sem":
		return "UncertaintySEM"
	case "ci":
		return "UncertaintyCI"
	case "pi":
		return "UncertaintyPI"
	case "minmax":
		return "UncertaintyMinMax"
	case "iqr":
		return "UncertaintyIQR"
	case "p5p95":
		return "UncertaintyP5P95"
	}
	return "UncertaintyNone"
}

func stepConst(s string) string {
	switch s {
	case "before":
		return "StepBefore"
	case "after":
		return "StepAfter"
	case "middle":
		return "StepMiddle"
	}
	return "StepNone"
}

func nullConst(s string) string {
	switch s {
	case "connect":
		return "NullConnect"
	case "connect-under":
		return "NullConnectUnder"
	case "zero":
		return "NullZero"
	}
	return "NullGap"
}

func strokeConst(s string) string {
	switch s {
	case "dashed":
		return "StrokeDashed"
	case "dotted":
		return "StrokeDotted"
	}
	return "StrokeSolid"
}

func stackConst(s string) string {
	switch s {
	case "normal":
		return "StackNormal"
	case "percent":
		return "StackPercent"
	}
	return "StackNone"
}

func quoteJoin(ss []string) string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strconv.Quote(s)
	}
	return strings.Join(out, ", ")
}
