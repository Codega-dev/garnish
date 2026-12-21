package cards

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// ChartBindPanel is a chart's Bind step ("Window & Plot") in the binding
// dialog: over what window and at what resolution the series is asked for,
// the per-bucket reductions, the split into one series per value, and which
// returned column plays which visual role and how it is drawn. Carved out
// of the chart wizard's Bind step; the wizard's Source and Filter are the
// shared panels now (Filter in its series Slice mode).
//
// Everything after Source arrives pre-filled: because omni's resources are
// DSL-defined the panel knows each column's real type, so Seed proposes the
// binding and the controls are there to correct it rather than to author it
// from nothing.
//
// **invariant:** mirroring the dataset onto the controls never reads as an
// edit (the seeding guard), so a rebuild publishes nothing.
// **invariant:** the channel table lists the columns the QUERY returns —
// time plus one per requested aggregate — not the table's raw columns. After
// bucketing those are the only columns that exist, and offering the raw ones
// would bind a channel to something the frame never contains.
type ChartBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	rangeCombo    *inputs.ComboBox
	bucketCombo   *inputs.ComboBox
	aggsRow       *inputs.Container
	aggsBoxes     []*inputs.Checkbox
	aggsHelp      *inputs.Label
	groupCombo    *inputs.ComboBox
	groupCols     *data.Strings
	fillCombo     *inputs.ComboBox
	formatCombo   *inputs.ComboBox
	decimalsCombo *inputs.ComboBox

	channels     *inputs.SliceSource[chartChannelRow]
	channelsTree *inputs.Tree
	markCombo    *inputs.ComboBox
	strokeCombo  *inputs.ComboBox
	uncCombo     *inputs.ComboBox
	levelCombo   *inputs.ComboBox
	plotHelp     *inputs.Label
	goalInput    *inputs.TextInput

	seeding bool
	// arcSwitched records that choosing Pie or Donut moved the primary
	// aggregate to Count, so the help can say why.
	arcSwitched bool

	changed core.Publisher[BindChange]
}

// NewChartBindPanel builds the panel over env. Not nullary: a panel needs
// the host's services, so it is mounted by the binding dialog rather than
// dropped from the palette.
func NewChartBindPanel(env BindEnv) *ChartBindPanel {
	p := &ChartBindPanel{BaseWidget: core.NewBaseWidget("chart-bind-panel"), env: env}
	p.Build()
	p.rangeCombo, _ = core.FindByID(p, "ChartRange").(*inputs.ComboBox)
	p.bucketCombo, _ = core.FindByID(p, "ChartBucket").(*inputs.ComboBox)
	p.aggsRow, _ = core.FindByID(p, "ChartAggsRow").(*inputs.Container)
	p.collectAggBoxes()
	p.aggsHelp, _ = core.FindByID(p, "ChartAggsHelp").(*inputs.Label)
	p.groupCombo, _ = core.FindByID(p, "ChartGroup").(*inputs.ComboBox)
	p.groupCols = data.NewStrings()
	if p.groupCombo != nil {
		p.groupCombo.SetSource(p.groupCols)
	}
	p.fillCombo, _ = core.FindByID(p, "ChartFill").(*inputs.ComboBox)
	p.formatCombo, _ = core.FindByID(p, "ChartFormat").(*inputs.ComboBox)
	p.decimalsCombo, _ = core.FindByID(p, "ChartDecimals").(*inputs.ComboBox)
	p.channelsTree, _ = core.FindByID(p, "ChartChannels").(*inputs.Tree)
	p.channels = &inputs.SliceSource[chartChannelRow]{Key: func(r chartChannelRow) inputs.RowKey { return inputs.RowKey(r.Column) }, Row: chartChannelRowOf, SetField: chartChannelRowSetField}
	if p.channelsTree != nil {
		p.channelsTree.SetSource(p.channels)
	}
	p.channels.Changes().Subscribe(p.onChannelChanged)
	p.markCombo, _ = core.FindByID(p, "ChartMark").(*inputs.ComboBox)
	p.uncCombo, _ = core.FindByID(p, "ChartUncertainty").(*inputs.ComboBox)
	p.levelCombo, _ = core.FindByID(p, "ChartLevel").(*inputs.ComboBox)
	p.plotHelp, _ = core.FindByID(p, "ChartPlotHelp").(*inputs.Label)
	p.goalInput, _ = core.FindByID(p, "ChartGoal").(*inputs.TextInput)

	// The option lists are static, so they are set once here; SetDataset
	// only moves the selection.
	p.setChoices(p.rangeCombo, chartRanges())
	p.setChoices(p.bucketCombo, chartBuckets())
	p.setChoices(p.fillCombo, chartFills())
	p.setChoices(p.formatCombo, chartFormats())
	p.setChoices(p.markCombo, chartMarks())
	// The line-style picker is built here rather than in the .glimmer.go
	// file: it sits in the mark row beside the mark choice.
	p.strokeCombo, _ = core.FindByID(p, "ChartStroke").(*inputs.ComboBox)
	p.setChoices(p.strokeCombo, chartStrokes())
	p.setChoices(p.uncCombo, chartUncertainties())
	p.setChoices(p.levelCombo, chartLevels())

	// The nine static combos are wired in Build() as designer wires; each
	// wire calls its on*Changed handler below, which carries the seeding
	// guard so the wire itself stays a single handler call.

	if p.goalInput != nil {
		p.goalInput.SubscribeChanged(func(text string) { p.applyGoal(text) })
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *ChartBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

// collectAggBoxes gathers the per-aggregate single-option checkboxes the
// compact bind panel declares. Each box carries one aggregate name as its
// single option; the panel reads the ticked boxes directly.
func (p *ChartBindPanel) collectAggBoxes() {
	ids := []string{"ChartAggAvg", "ChartAggSum", "ChartAggMin", "ChartAggMax", "ChartAggCount", "ChartAggStddev", "ChartAggFirst", "ChartAggLast"}
	for _, id := range ids {
		box, _ := core.FindByID(p, id).(*inputs.Checkbox)
		if box == nil {
			continue
		}
		p.aggsBoxes = append(p.aggsBoxes, box)
	}
	if len(p.aggsBoxes) == 0 {
		return
	}
	for _, box := range p.aggsBoxes {
		box.SubscribeChanged(func(_ []int) { p.applyAggBoxes() })
	}
}

// applyAggBoxes records the aggregates ticked across the per-aggregate
// checkboxes. It mirrors applyAggregates with names rather than indices.
func (p *ChartBindPanel) applyAggBoxes() {
	if p.seeding {
		return
	}
	spec := p.spec()
	if spec == nil {
		return
	}
	var picked []string
	for _, box := range p.aggsBoxes {
		if box.Checked() {
			picked = append(picked, box.Options[0])
		}
	}
	if len(picked) == 0 {
		picked = []string{"avg"}
		if p.arcActive() {
			picked = []string{"count"}
		}
	}
	spec.Aggregates = picked
	p.arcSwitched = false
	p.rebindLayerColumns(spec)
	p.syncAggBoxes(spec)
	p.structural()
}

// syncAggBoxes mirrors the arc offer onto the per-aggregate checkboxes,
// hiding and unchecking the reductions an arc cannot draw.
func (p *ChartBindPanel) syncAggBoxes(spec *models.SeriesSpec) {
	if len(p.aggsBoxes) == 0 || spec == nil {
		return
	}
	names := p.aggsNames()
	allowed := map[string]bool{}
	for _, n := range names {
		allowed[n] = true
	}
	for _, box := range p.aggsBoxes {
		if len(box.Options) == 0 {
			continue
		}
		name := box.Options[0]
		if p.arcActive() && !allowed[name] {
			box.SetVisible(false)
			box.SetChecked(false)
			continue
		}
		box.SetVisible(true)
		box.SetChecked(chartContainsString(spec.Aggregates, name))
	}
}

// SetDataset rebuilds the Window and Plot controls from ds (nil, or a
// dataset with no series spec, shows why the steps after Source are empty
// rather than controls whose writes would go nowhere).
func (p *ChartBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.seeding = true
	defer func() { p.seeding = false }()
	var spec *models.SeriesSpec
	if ds != nil {
		spec = ds.Series
	}
	p.rebuildWindow(spec)
	p.rebuildPlot(spec, ds)
}

// Seed fills in a chart's series query and layer recipe from the bound
// table's schema. It is idempotent: a spec that already exists is left
// alone, so re-entering the dialog never silently reverts an edit. Seeding
// publishes nothing — it is not an edit.
func (p *ChartBindPanel) Seed(ds *models.Dataset) {
	if ds == nil || ds.Series != nil {
		return
	}
	fields := chartTableFields(p.env.schema(p.env.table()))
	if len(fields) == 0 {
		return
	}
	plan := models.InferChannels(fields)
	if plan.X == "" || len(plan.Y) == 0 {
		// Without a position column and at least one measurement there is
		// nothing to plot. Leaving the dataset unseeded is better than
		// guessing: the Plot step then reports that this table is not time
		// series, which is honest.
		return
	}
	spec := models.InferSeriesSpec(p.seriesQueryField(), plan)
	ds.Series = spec
	ds.ChartLayers = models.InferChartLayers(plan, spec)
}

// seriesQueryField is the server field a chart's query reads. The codegen
// server exposes a series as "<table>Series".
func (p *ChartBindPanel) seriesQueryField() string {
	t := p.env.table()
	if t == "" {
		return ""
	}
	return t + "Series"
}

// spec is the target's series query, or nil when the chart is unbound.
func (p *ChartBindPanel) spec() *models.SeriesSpec {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return nil
	}
	return ds.Series
}

// setChoices fills a combo from a choice table.
func (p *ChartBindPanel) setChoices(c *inputs.ComboBox, choices []chartChoice) {
	if c != nil {
		c.SetOptions(chartChoiceLabels(choices))
	}
}

// The handlers below are connected as wires in Build(). Each carries the
// seeding guard so the wire itself stays a single handler call.
func (p *ChartBindPanel) onRangeChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	spec := p.spec()
	if spec == nil {
		return
	}
	spec.Relative = chartValueAt(chartRanges(), ev.Index)
	// A relative window and a pinned one are alternatives, not a pair:
	// leaving stale absolute bounds behind would silently win the next
	// time the relative expression failed to parse.
	spec.Start, spec.End = time.Time{}, time.Time{}
	p.structural()
}

func (p *ChartBindPanel) onBucketChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	spec := p.spec()
	if spec == nil {
		return
	}
	spec.Bucket = chartValueAt(chartBuckets(), ev.Index)
	p.structural()
}

func (p *ChartBindPanel) onFillChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	spec := p.spec()
	if spec == nil {
		return
	}
	spec.Fill = chartValueAt(chartFills(), ev.Index)
	p.structural()
}

func (p *ChartBindPanel) onFormatChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	p.ApplyFormat(ev.Index)
}

func (p *ChartBindPanel) onDecimalsChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	p.ApplyDecimals(ev.Index)
}

// ApplyFormat maps the Format picker's selection onto the series spec. A unit
// choice sets Unit and clears Format/Decimals/FromFraction; the format
// choices set Format (and FromFraction for Percent of 1) and clear Unit;
// Decimals is kept when moving between Number/Currency/Percent of 1. A
// cleared combo (idx < 0) clears all four.
func (p *ChartBindPanel) ApplyFormat(idx int) {
	spec := p.spec()
	formats := chartFormats()
	if idx < 0 {
		if spec != nil {
			spec.Unit = ""
			spec.Format = ""
			spec.Decimals = 0
			spec.FromFraction = false
		}
		if p.formatCombo != nil {
			p.formatCombo.Selected = -1
			p.formatCombo.SetValue("")
		}
		if p.decimalsCombo != nil {
			p.decimalsCombo.SetVisible(spec != nil && spec.Format != "")
		}
		p.structural()
		return
	}
	if idx >= len(formats) {
		return
	}
	val := formats[idx].value
	if spec != nil {
		switch val {
		case "bytes", "%", "ms", "s":
			spec.Unit = val
			spec.Format = ""
			spec.Decimals = 0
			spec.FromFraction = false
		case "number":
			spec.Format = "number"
			spec.FromFraction = false
			spec.Unit = ""
		case "currency":
			spec.Format = "currency"
			spec.FromFraction = false
			spec.Unit = ""
		case "percent":
			spec.Format = "percent"
			spec.FromFraction = true
			spec.Unit = ""
		}
	}
	if p.formatCombo != nil {
		p.formatCombo.Selected = idx
		p.formatCombo.SetValue(formats[idx].label)
	}
	if p.decimalsCombo != nil {
		p.decimalsCombo.SetVisible(spec != nil && spec.Format != "")
	}
	p.structural()
}

// ApplyDecimals stores the Decimals picker's selection as the digit count.
func (p *ChartBindPanel) ApplyDecimals(idx int) {
	if idx < 0 {
		return
	}
	spec := p.spec()
	if spec != nil {
		spec.Decimals = idx
	}
	if p.decimalsCombo != nil {
		p.decimalsCombo.Selected = idx
		if idx >= 0 && idx <= 4 {
			p.decimalsCombo.SetValue(strconv.Itoa(idx))
		}
	}
	p.structural()
}

func (p *ChartBindPanel) onGroupChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	p.applyGroupBy(ev.Value)
}

func (p *ChartBindPanel) onMarkChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	p.applyMark(chartValueAt(chartMarks(), ev.Index))
}

func (p *ChartBindPanel) onStrokeChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	p.applyStroke(chartValueAt(chartStrokes(), ev.Index))
}

func (p *ChartBindPanel) onUncertaintyChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	p.applyUncertainty(chartValueAt(chartUncertainties(), ev.Index))
}

func (p *ChartBindPanel) onLevelChanged(ev inputs.ComboChangeEvent) {
	if p.seeding {
		return
	}
	lvl := parseChartLevel(chartValueAt(chartLevels(), ev.Index))
	p.applyToLayers(func(l *models.ChartLayer) { l.Level = lvl })
}

func (p *ChartBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// applyAggregates records the per-bucket reductions requested. The first
// one checked is the primary — the value the chart draws — and the rest
// are supplementary columns a band can read.
func (p *ChartBindPanel) applyAggregates(sel []int) {
	if p.seeding {
		return
	}
	spec := p.spec()
	if spec == nil {
		return
	}
	names := p.aggsNames()
	var picked []string
	for _, i := range sel {
		if i >= 0 && i < len(names) {
			picked = append(picked, names[i])
		}
	}
	if len(picked) == 0 {
		// A query has to reduce each bucket somehow; unticking the last one
		// falls back to the average rather than asking for nothing.
		picked = []string{"avg"}
		if p.arcActive() {
			picked = []string{"count"}
		}
	}
	spec.Aggregates = picked
	p.arcSwitched = false
	// The layers named the old aggregate columns, which may no longer exist.
	p.rebindLayerColumns(spec)
	p.syncAggBoxes(spec)
	p.structural()
}

// aggsNames is the reduction list on offer: every aggregate, or only
// the additive ones while an arc is chosen — slices are summed, which is
// honest for a count or a sum and meaningless for an average or a maximum.
func (p *ChartBindPanel) aggsNames() []string {
	if !p.arcActive() {
		return models.AggregateNames()
	}
	return []string{"count", "sum"}
}

// arcActive reports whether the chart's data layers draw an arc.
func (p *ChartBindPanel) arcActive() bool {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return false
	}
	for _, l := range ds.ChartLayers {
		if l.Mark != "rule" {
			return l.Mark == "arc"
		}
	}
	return false
}

// applyMark sets the mark across the layers. Pie and Donut both write the
// arc mark, differing by InnerRadius (read from glimmer's recipes); an arc
// also forces an additive primary aggregate and drops the band.
func (p *ChartBindPanel) applyMark(value string) {
	switch value {
	case "pie", "donut":
		radius := chartArcRadius(value)
		p.applyToLayers(func(l *models.ChartLayer) {
			l.Mark, l.InnerRadius = "arc", radius
			l.Stroke = ""
			l.Uncertainty, l.Level = "", 0
		})
		if spec := p.spec(); spec != nil {
			if pc := spec.PrimaryColumn(); pc != "count" && pc != "sum" {
				spec.Aggregates = []string{"count"}
				p.arcSwitched = true
				p.rebindLayerColumns(spec)
			}
		}
	default:
		p.arcSwitched = false
		p.applyToLayers(func(l *models.ChartLayer) { l.Mark, l.InnerRadius = value, 0 })
	}
	p.refresh()
}

// applyStroke sets the line style across the line layers; solid is stored
// as empty.
func (p *ChartBindPanel) applyStroke(value string) {
	if value == "solid" {
		value = ""
	}
	p.applyToLayers(func(l *models.ChartLayer) { l.Stroke = value })
}

// refresh re-mirrors the dataset onto the controls after an edit that
// changes which controls apply.
func (p *ChartBindPanel) refresh() {
	was := p.seeding
	p.seeding = true
	defer func() { p.seeding = was }()
	ds := p.env.dataset(p.ds)
	var spec *models.SeriesSpec
	if ds != nil {
		spec = ds.Series
	}
	p.rebuildWindow(spec)
	p.rebuildPlot(spec, ds)
}

// chartArcRadius is the InnerRadius of glimmer's Pie or Donut recipe.
func chartArcRadius(value string) float64 {
	name := "Pie"
	if value == "donut" {
		name = "Donut"
	}
	if v, ok := charts.LookupChartVariant(name); ok && len(v.Layers) > 0 {
		return v.Layers[0].InnerRadius
	}
	return 0
}

// chartMarkChoice reads a layer back to the mark choice that wrote it.
func chartMarkChoice(l models.ChartLayer) string {
	if l.Mark == "arc" {
		if l.InnerRadius > 0 {
			return "donut"
		}
		return "pie"
	}
	return l.Mark
}

// applyGroupBy sets (or clears) the column that splits one series into many.
func (p *ChartBindPanel) applyGroupBy(column string) {
	spec := p.spec()
	if spec == nil {
		return
	}
	if column == "" {
		spec.GroupBy = nil
	} else {
		spec.GroupBy = []models.SeriesGroupBy{{Column: column}}
	}
	p.structural()
}

// applyUncertainty sets the band kind across the layers. An interval is
// parameterised by a level, so choosing one without a level set picks the
// conventional 95% rather than leaving a zero that would draw nothing.
func (p *ChartBindPanel) applyUncertainty(kind string) {
	if kind == "none" {
		kind = ""
	}
	p.applyToLayers(func(l *models.ChartLayer) {
		l.Uncertainty = kind
		if chartLevelNeedsChoice(kind) && l.Level <= 0 {
			l.Level = defaultChartConfidenceLevel
		}
	})
}

// defaultChartConfidenceLevel is the interval everyone means when they say
// "confidence interval" without qualifying it.
const defaultChartConfidenceLevel = 0.95

// applyToLayers edits every data layer and publishes once. Goal rule layers
// are skipped: a rule has no channels, and stamping a mark or an
// uncertainty onto it would silently convert the goal into data.
func (p *ChartBindPanel) applyToLayers(edit func(*models.ChartLayer)) {
	ds := p.env.dataset(p.ds)
	if ds == nil || len(ds.ChartLayers) == 0 {
		return
	}
	for i := range ds.ChartLayers {
		if ds.ChartLayers[i].Mark == "rule" {
			continue
		}
		edit(&ds.ChartLayers[i])
	}
	p.structural()
}

// chartGoalLayerIndex returns the goal rule layer's index, or -1 when the
// chart has no goal line.
func chartGoalLayerIndex(layers []models.ChartLayer) int {
	for i := range layers {
		if layers[i].Mark == "rule" {
			return i
		}
	}
	return -1
}

// applyGoal sets (or clears) the const goal line. Empty clears the rule;
// unparsable input changes nothing, and the rebuild mirroring reverts the
// control to the stored value. A goal of zero is a goal — only empty
// removes the line.
func (p *ChartBindPanel) applyGoal(text string) {
	if p.seeding {
		return
	}
	ds := p.env.dataset(p.ds)
	spec := p.spec()
	if ds == nil || spec == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		if i := chartGoalLayerIndex(ds.ChartLayers); i >= 0 {
			ds.ChartLayers = append(ds.ChartLayers[:i], ds.ChartLayers[i+1:]...)
			p.structural()
		}
		return
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return
	}
	if i := chartGoalLayerIndex(ds.ChartLayers); i >= 0 {
		ds.ChartLayers[i].Value = v
		ds.ChartLayers[i].Horizontal = true
	} else {
		p.ensureLineLayer()
		ds.ChartLayers = append(ds.ChartLayers, models.ChartLayer{Mark: "rule", Value: v})
	}
	p.structural()
}

// ensureLineLayer guarantees a data layer for the goal to sit beside: a
// goal appended to an empty composition would become ChartLayers[0], which
// the plot step reads as the data layer.
func (p *ChartBindPanel) ensureLineLayer() {
	ds := p.env.dataset(p.ds)
	spec := p.spec()
	if ds == nil || spec == nil {
		return
	}
	for i := range ds.ChartLayers {
		if ds.ChartLayers[i].Mark != "rule" {
			return
		}
	}
	ds.ChartLayers = append([]models.ChartLayer{{
		Mark: "line", X: models.SeriesTimeColumn, Y: spec.PrimaryColumn(), Nulls: "gap",
	}}, ds.ChartLayers...)
}

// rebindLayerColumns repoints a layer's channels at the columns the query
// now returns. Changing which aggregates are requested changes the frame's
// column names, and a channel left pointing at a column that no longer
// exists is a silently blank chart.
func (p *ChartBindPanel) rebindLayerColumns(spec *models.SeriesSpec) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	if len(ds.ChartLayers) == 0 {
		ds.ChartLayers = []models.ChartLayer{{Mark: "line", X: models.SeriesTimeColumn, Nulls: "gap"}}
	}
	available := map[string]bool{models.SeriesTimeColumn: true}
	for _, a := range spec.Aggregates {
		available[a] = true
	}
	for i := range ds.ChartLayers {
		l := &ds.ChartLayers[i]
		if l.Mark == "rule" {
			continue
		}
		l.X = models.SeriesTimeColumn
		if !available[l.Y] {
			l.Y = spec.PrimaryColumn()
		}
		if !available[l.Spread] {
			l.Spread = spec.SpreadColumn()
		}
		if !available[l.Count] {
			l.Count = spec.CountColumn()
		}
		// An uncertainty with nothing to compute it from is not a band, it
		// is a silent no-op. Drop it rather than leave the control claiming
		// one.
		if l.Spread == "" && l.Lo == "" && (l.Uncertainty == "sd" || l.Uncertainty == "sem") {
			l.Uncertainty = ""
		}
	}
}

// applyChannel assigns column to a visual role across the data layers.
// Goal rule layers carry no channels and are left alone.
func (p *ChartBindPanel) applyChannel(column string, ch models.ChartChannel) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	if len(ds.ChartLayers) == 0 {
		ds.ChartLayers = []models.ChartLayer{{Mark: "line", Nulls: "gap"}}
	}
	for i := range ds.ChartLayers {
		if ds.ChartLayers[i].Mark == "rule" {
			continue
		}
		models.ApplyChannel(&ds.ChartLayers[i], column, ch)
	}
	p.structural()
}

// onChannelChanged writes a committed role pick back into the dataset: the
// Tree has already written the pick into the source's item, so the handler
// only has to find the row and re-apply the channel it names. Reloads the
// panel publishes itself are not edits.
func (p *ChartBindPanel) onChannelChanged(c inputs.Change) {
	if p.seeding || c.Kind != inputs.ChangeUpdate {
		return
	}
	var item *chartChannelRow
	for i := range p.channels.Items {
		if inputs.RowKey(p.channels.Items[i].Column) == c.Key {
			item = &p.channels.Items[i]
			break
		}
	}
	if item == nil {
		return
	}
	var ch models.ChartChannel
	found := false
	for _, candidate := range models.ChartChannels() {
		if candidate.Label() == item.Role {
			ch = candidate
			found = true
			break
		}
	}
	if !found {
		return
	}
	p.applyChannel(item.Column, ch)
}

// rebuildWindow mirrors the spec onto the Window controls.
func (p *ChartBindPanel) rebuildWindow(spec *models.SeriesSpec) {
	// Every control on this step edits the spec, so without one there is
	// nothing to edit: the whole step reports why rather than offering
	// controls whose writes would go nowhere.
	has := spec != nil
	for _, c := range []*inputs.ComboBox{p.rangeCombo, p.bucketCombo, p.groupCombo, p.fillCombo, p.formatCombo} {
		if c != nil {
			c.SetVisible(has)
		}
	}
	if p.decimalsCombo != nil {
		p.decimalsCombo.SetVisible(has && spec != nil && spec.Format != "")
	}
	if p.aggsRow != nil {
		p.aggsRow.SetVisible(has)
	}
	for _, box := range p.aggsBoxes {
		box.SetVisible(has)
	}
	if !has {
		if p.aggsHelp != nil {
			p.aggsHelp.SetText(p.unboundReason())
		}
		return
	}

	chartSelectChoice(p.rangeCombo, chartRanges(), spec.Relative)
	chartSelectChoice(p.bucketCombo, chartBuckets(), spec.Bucket)
	chartSelectChoice(p.fillCombo, chartFills(), spec.Fill)

	// Seed the format picker from the spec: a unit wins when set; otherwise
	// the format (number/currency/percent) decides, with Percent of 1 for a
	// from-fraction percent.
	if spec.Unit != "" {
		chartSelectChoice(p.formatCombo, chartFormats(), spec.Unit)
	} else {
		switch spec.Format {
		case "number":
			chartSelectChoice(p.formatCombo, chartFormats(), "number")
		case "currency":
			chartSelectChoice(p.formatCombo, chartFormats(), "currency")
		case "percent":
			if spec.FromFraction {
				chartSelectChoice(p.formatCombo, chartFormats(), "percent")
			} else {
				chartSelectChoice(p.formatCombo, chartFormats(), "%")
			}
		default:
			chartSelectChoice(p.formatCombo, chartFormats(), "")
		}
	}
	if p.decimalsCombo != nil {
		d := spec.Decimals
		if d < 0 {
			d = 0
		}
		if d > 4 {
			d = 4
		}
		showDecimals := spec.Format != ""
		p.decimalsCombo.SetVisible(showDecimals)
		if showDecimals {
			p.decimalsCombo.SetValue(strconv.Itoa(d))
			p.decimalsCombo.Selected = d
		}
	}

	arc := p.arcActive()
	names := p.aggsNames()
	allowed := map[string]bool{}
	for _, n := range names {
		allowed[n] = true
	}
	for _, box := range p.aggsBoxes {
		if len(box.Options) == 0 {
			continue
		}
		name := box.Options[0]
		if arc && !allowed[name] {
			box.SetVisible(false)
			box.SetChecked(false)
			continue
		}
		box.SetVisible(true)
		box.SetChecked(chartContainsString(spec.Aggregates, name))
	}
	if p.aggsHelp != nil {
		if arc {
			p.aggsHelp.SetText(chartArcAggregateHelp(p.arcSwitched))
		} else {
			p.aggsHelp.SetText(chartAggregateHelp(spec))
		}
	}

	if p.groupCombo != nil {
		var cols []string
		for _, c := range p.env.schema(p.env.table()) {
			if models.ClassifyField(SeriesTableField(c)) == models.RoleCategorical {
				cols = append(cols, c.Name)
			}
		}
		p.groupCols.SetAll(cols)
		cur := ""
		if len(spec.GroupBy) > 0 {
			cur = spec.GroupBy[0].Column
		}
		p.groupCombo.SetValue(cur)
	}
}

// rebuildPlot stamps the channel table and the mark controls.
func (p *ChartBindPanel) rebuildPlot(spec *models.SeriesSpec, ds *models.Dataset) {
	has := spec != nil
	if p.channelsTree != nil {
		p.channelsTree.SetVisible(has)
	}
	for _, c := range []*inputs.ComboBox{p.markCombo, p.strokeCombo, p.uncCombo, p.levelCombo} {
		if c != nil {
			c.SetVisible(has)
		}
	}
	if header, _ := core.FindByID(p, "ChartMarkHeader").(*inputs.Label); header != nil {
		header.SetVisible(has)
	}
	if !has {
		if p.plotHelp != nil {
			p.plotHelp.SetText(p.unboundReason())
		}
		if p.goalInput != nil {
			p.goalInput.SetVisible(has)
		}
		return
	}

	var layer models.ChartLayer
	if ds != nil && len(ds.ChartLayers) > 0 {
		layer = ds.ChartLayers[0]
	}

	if p.channels != nil {
		var rows []chartChannelRow
		for _, col := range chartFrameColumns(spec) {
			rows = append(rows, chartChannelRow{Column: col.name, Kind: col.kind, Role: models.ChannelOf(layer, col.name).Label()})
		}
		p.channels.Items = rows
		p.channels.Reload()
	}

	arc := layer.Mark == "arc"
	chartSelectChoice(p.markCombo, chartMarks(), chartMarkChoice(layer))
	if p.strokeCombo != nil {
		st := layer.Stroke
		if st == "" {
			st = "solid"
		}
		chartSelectChoice(p.strokeCombo, chartStrokes(), st)
	}
	unc := layer.Uncertainty
	if unc == "" {
		unc = "none"
	}
	chartSelectChoice(p.uncCombo, chartUncertainties(), unc)
	// The line style applies to lines and areas; an arc has no band, and a
	// level only means something for an interval — hidden rather than inert.
	showLevel := !arc && chartLevelNeedsChoice(unc)
	for c, vis := range map[*inputs.ComboBox]bool{
		p.strokeCombo: layer.Mark == "line" || layer.Mark == "area" || layer.Mark == "",
		p.uncCombo:    !arc,
		p.levelCombo:  showLevel,
	} {
		if c != nil {
			c.SetVisible(vis)
		}
	}
	if p.levelCombo != nil {
		if !arc && chartLevelNeedsChoice(unc) {
			lvl := layer.Level
			if lvl <= 0 {
				lvl = 0.95
			}
			chartSelectChoice(p.levelCombo, chartLevels(), fmt.Sprintf("%.2f", lvl))
		}
	}
	if p.goalInput != nil {
		p.goalInput.SetVisible(has)
		cur := ""
		if ds != nil {
			if i := chartGoalLayerIndex(ds.ChartLayers); i >= 0 {
				cur = strconv.FormatFloat(ds.ChartLayers[i].Value, 'g', -1, 64)
			}
		}
		if p.goalInput.Text() != cur {
			p.goalInput.SetText(cur)
		}
	}
	if p.plotHelp != nil {
		help := chartPlotHelp(spec, layer)
		if ds != nil {
			if i := chartGoalLayerIndex(ds.ChartLayers); i >= 0 {
				help += " A goal line at " + strconv.FormatFloat(ds.ChartLayers[i].Value, 'g', -1, 64) + "."
			}
		}
		p.plotHelp.SetText(help)
	}
}

// unboundReason says why the steps after Source are empty.
func (p *ChartBindPanel) unboundReason() string {
	if p.env.table() == "" {
		return "Pick a table in the Source step first."
	}
	if len(p.env.schema(p.env.table())) == 0 {
		return "This table's columns aren't available — the panel needs the omni server's schema to propose a binding."
	}
	return "This table has no time column and no numeric column, so there is nothing to plot over time. Pick a table that records measurements against a timestamp."
}

// chartChoice is one value a Window or Plot picker offers: the label the
// person reads paired with the expression persisted for it. Free text would
// be more general and worse: "6h" and "6 hours" and "360m" all mean one
// thing, and a picker that accepts all three has to defend against the two
// that are typos.
type chartChoice struct{ label, value string }

func chartChoiceLabels(cs []chartChoice) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.label
	}
	return out
}

func chartChoiceIndex(cs []chartChoice, value string) int {
	for i, c := range cs {
		if c.value == value {
			return i
		}
	}
	return -1
}

func chartRanges() []chartChoice {
	return []chartChoice{
		{"Last 15 minutes", "15m"},
		{"Last hour", "1h"},
		{"Last 6 hours", "6h"},
		{"Last 24 hours", "24h"},
		{"Last 7 days", "7d"},
		{"Last 30 days", "30d"},
	}
}

func chartBuckets() []chartChoice {
	return []chartChoice{
		// The empty bucket is the default on purpose: the chart derives it
		// from its own pixel width, so zooming asks the server for finer
		// data rather than magnifying the points it already has.
		{"Auto (fit to width)", ""},
		{"30 seconds", "30s"},
		{"1 minute", "1m"},
		{"5 minutes", "5m"},
		{"1 hour", "1h"},
		{"1 day", "1d"},
	}
}

func chartFills() []chartChoice {
	return []chartChoice{
		{"Leave gaps", "NONE"},
		{"Hold last value", "LOCF"},
		{"Interpolate", "INTERPOLATE"},
	}
}

func chartFormats() []chartChoice {
	return []chartChoice{
		{"Bytes", "bytes"},
		{"Percent", "%"},
		{"Milliseconds", "ms"},
		{"Seconds", "s"},
		{"Number", "number"},
		{"Currency (USD)", "currency"},
		{"Percent of 1 (×100)", "percent"},
	}
}

func chartMarks() []chartChoice {
	return []chartChoice{
		{"Line", "line"},
		{"Area", "area"},
		{"Bar", "bar"},
		{"Points", "dot"},
		{"Pie", "pie"},
		{"Donut", "donut"},
	}
}

// chartStrokes are the line styles a line or area layer offers.
func chartStrokes() []chartChoice {
	return []chartChoice{
		{"Solid", "solid"},
		{"Dashed", "dashed"},
		{"Dotted", "dotted"},
	}
}

// chartUncertainties are the one-knob error-band choices. They are a single
// dropdown rather than a family of chart types because that is what they
// are: the same band, computed a different way.
func chartUncertainties() []chartChoice {
	return []chartChoice{
		{"None", "none"},
		{"Standard deviation", "sd"},
		{"Standard error", "sem"},
		{"Confidence interval", "ci"},
		{"Prediction interval", "pi"},
		{"Min–max", "minmax"},
		{"Interquartile range", "iqr"},
		{"5th–95th percentile", "p5p95"},
	}
}

func chartLevels() []chartChoice {
	return []chartChoice{
		{"68%", "0.68"},
		{"90%", "0.90"},
		{"95%", "0.95"},
		{"99%", "0.99"},
	}
}

// chartLevelNeedsChoice reports whether an uncertainty kind is
// parameterised by a confidence level. A standard deviation has no level
// to choose, so the control hides rather than sitting inert.
func chartLevelNeedsChoice(kind string) bool { return kind == "ci" || kind == "pi" }

func chartValueAt(choices []chartChoice, i int) string {
	if i < 0 || i >= len(choices) {
		return ""
	}
	return choices[i].value
}

func parseChartLevel(s string) float64 {
	var v float64
	if _, err := fmt.Sscanf(s, "%g", &v); err != nil {
		return 0.95
	}
	return v
}

func chartSelectChoice(c *inputs.ComboBox, choices []chartChoice, value string) {
	if c == nil {
		return
	}
	if i := chartChoiceIndex(choices, value); i >= 0 {
		c.SetValue(choices[i].label)
		return
	}
	c.SetValue("")
}

func chartContainsString(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// SeriesTableField converts one host schema column into the model shape
// the field classifier reads. The shell's slice vocabulary shares it, so
// the slice editor classifies fields exactly like the panel's seed does.
func SeriesTableField(c BindColumn) models.TableField {
	f := models.TableField{
		Name:       c.Name,
		Type:       c.Base,
		Nullable:   c.Nullable,
		EnumValues: c.EnumValues,
	}
	if c.IsFK {
		f.Reference = c.FKTable
	}
	return f
}

// chartTableFields converts the host's typed schema view into the model
// shape the channel inference reads.
func chartTableFields(cols []BindColumn) []models.TableField {
	out := make([]models.TableField, 0, len(cols))
	for _, c := range cols {
		out = append(out, SeriesTableField(c))
	}
	return out
}

// chartFrameColumn is one column the bucketed query will return.
type chartFrameColumn struct {
	name string
	kind string // the type badge
}

//go:generate go run github.com/ricochet2200/glimmer/cmd/genfieldcodec -type chartChannelRow -out chart_channel_row_fields_gen.go

// chartChannelRow is one row of the channel table: a column the query
// returns, its type badge, and the label of the channel it plays.
type chartChannelRow struct {
	Column string
	Kind   string
	Role   string
}

// chartChannelRowOf adapts one row for the channel table's Tree.
func chartChannelRowOf(r chartChannelRow) inputs.Row {
	return inputs.Row{Key: inputs.RowKey(r.Column), Label: r.Column, Record: map[string]any{"column": r.Column, "kind": r.Kind, "role": r.Role}}
}

// chartFrameColumns lists what a spec's query produces: the time axis plus
// one column per aggregate, named by the aggregate itself.
func chartFrameColumns(spec *models.SeriesSpec) []chartFrameColumn {
	out := []chartFrameColumn{{name: models.SeriesTimeColumn, kind: "time"}}
	aggs := spec.Aggregates
	if len(aggs) == 0 {
		return append(out, chartFrameColumn{name: spec.PrimaryColumn(), kind: "number"})
	}
	for _, a := range aggs {
		out = append(out, chartFrameColumn{name: a, kind: "number"})
	}
	return out
}

// chartAggregateHelp explains what the current reduction set buys, naming
// the band it makes possible rather than restating the checkboxes.
func chartAggregateHelp(spec *models.SeriesSpec) string {
	primary := spec.PrimaryColumn()
	switch {
	case spec.SpreadColumn() != "" && spec.CountColumn() != "":
		return "Each bucket reports its " + primary + ". Asking for stddev and count alongside it is what lets the chart draw a real error band — spread cannot be recovered once the server has collapsed a bucket to one number."
	case spec.SpreadColumn() != "":
		return "Each bucket reports its " + primary + " and spread, so a standard-deviation band is available. Add count to unlock standard error and confidence intervals."
	default:
		return "Each bucket reports its " + primary + ". Add stddev to draw an error band around it."
	}
}

// chartArcAggregateHelp says why an arc offers only the additive reductions.
func chartArcAggregateHelp(switched bool) string {
	h := "Slices are summed, so only Count and Sum are offered: an average, minimum or maximum does not add up to a whole."
	if switched {
		h += " The primary aggregate was switched to Count."
	}
	return h
}

// chartPlotHelp reports what the current composition will draw, in the
// reader's terms rather than the model's.
func chartPlotHelp(spec *models.SeriesSpec, layer models.ChartLayer) string {
	if layer.Mark == "arc" {
		if len(spec.GroupBy) == 0 {
			return "The chart is one slice. Pick a Split by column: each value of Split by becomes one slice."
		}
		help := "Each value of Split by (" + spec.GroupBy[0].Column + ") becomes one slice, sized by the " + spec.PrimaryColumn() + " of each."
		if layer.InnerRadius > 0 {
			help += " The centre shows the total of the slices."
		}
		return help
	}
	if layer.Y == "" {
		return "Nothing is bound to the value role yet, so the chart has nothing to draw. Give one column the Value (y) role."
	}
	var b strings.Builder
	b.WriteString("One ")
	b.WriteString(chartMarkNoun(layer.Mark))
	b.WriteString(" of ")
	b.WriteString(layer.Y)
	b.WriteString(" over ")
	b.WriteString(layer.X)
	if len(spec.GroupBy) > 0 {
		b.WriteString(", one series per ")
		b.WriteString(spec.GroupBy[0].Column)
	}
	if layer.Uncertainty != "" && layer.Uncertainty != "none" {
		b.WriteString(", banded by ")
		b.WriteString(chartUncertaintyNoun(layer.Uncertainty))
	}
	b.WriteString(".")
	return b.String()
}

func chartMarkNoun(mark string) string {
	switch mark {
	case "area":
		return "filled area"
	case "bar":
		return "bar series"
	case "dot":
		return "scatter"
	}
	return "line"
}

func chartUncertaintyNoun(kind string) string {
	for _, c := range chartUncertainties() {
		if c.value == kind {
			return strings.ToLower(c.label)
		}
	}
	return kind
}
