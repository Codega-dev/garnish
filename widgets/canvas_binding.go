package widgets

import (
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/cards"
	"github.com/ricochet2200/ariadne/layered"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"
)

// stringSourceSetter is the live-widget seam a shared static label list drives:
// every string-source widget (the SelectableList family — RadioButton,
// Checkbox — and ComboBox) exposes SetSource(data.PagedSource[string]).
type stringSourceSetter interface {
	SetSource(data.PagedSource[string])
}

// staticDatasetForNode returns the static (shared label-list) dataset that feeds
// nodeID — one whose Targets contains it — or nil. Distinct from datasetForNode,
// which keys on the single Target of a query/rows dataset.
func (c *Canvas) staticDatasetForNode(nodeID string) *models.Dataset {
	if c.doc == nil {
		return nil
	}
	for i := range c.doc.Datasets {
		ds := &c.doc.Datasets[i]
		if !ds.IsStatic() {
			continue
		}
		for _, t := range ds.Targets {
			if t == nodeID {
				return ds
			}
		}
	}
	return nil
}

// PromoteToSharedList extracts nodeID's own literal option list into a NEW named
// static dataset and makes the widget its first target — the "extract to shared
// source" refactor (the document operation, not a runtime pointer handoff). The
// widget's literal Options prop is cleared: its labels now come from the shared
// list via SetSource. Returns the new dataset name, or "" when the node can't be
// promoted (missing, or already a shared-list target). The caller commits +
// rebuilds so the canvas re-binds.
func (c *Canvas) PromoteToSharedList(nodeID string) string {
	node := c.doc.FindByID(nodeID)
	if node == nil || c.staticDatasetForNode(nodeID) != nil {
		return ""
	}
	pre := c.doc.Clone()
	name := c.uniqueDatasetName(nodeID)
	c.doc.Datasets = append(c.doc.Datasets, models.Dataset{
		Name:        name,
		StaticItems: nodeops.PropStrings(node.Props["Options"]),
		Targets:     []string{nodeID},
	})
	clearOwnOptionList(node)
	c.RecordSnapshot(pre)
	return name
}

// ShareWidgetList is the designer-facing promotion action: it extracts nodeID's
// literal options into a new shared static list (PromoteToSharedList), rebinds
// the live widget to that shared source, and fires a mutate so the inspector
// refreshes over the now-shared list. Returns the new dataset name, or "" when
// the node couldn't be promoted. One entry point for the inspector's "Share this
// list…" footer.
func (c *Canvas) ShareWidgetList(nodeID string) string {
	name := c.PromoteToSharedList(nodeID)
	if name == "" {
		return ""
	}
	c.refreshNodeWidget(nodeID)
	c.relayout()
	c.FireMutate()
	c.Repaint()
	return name
}

// JoinSharedList adds nodeID as a target of the existing static list datasetName
// (so it displays the same labels as the list's other members) and drops its own
// literal options. Returns false when no such static dataset exists. The caller
// commits + rebuilds.
func (c *Canvas) JoinSharedList(nodeID, datasetName string) bool {
	node := c.doc.FindByID(nodeID)
	if node == nil {
		return false
	}
	for i := range c.doc.Datasets {
		ds := &c.doc.Datasets[i]
		if !ds.IsStatic() || ds.Name != datasetName {
			continue
		}
		for _, t := range ds.Targets {
			if t == nodeID {
				return true // already a member
			}
		}
		pre := c.doc.Clone()
		ds.Targets = append(ds.Targets, nodeID)
		clearOwnOptionList(node)
		c.RecordSnapshot(pre)
		return true
	}
	return false
}

// SharedListNames returns the names of every static (shared label-list) dataset
// in the document, for a "join an existing list" picker. Sorted for a stable
// menu.
func (c *Canvas) SharedListNames() []string {
	if c.doc == nil {
		return nil
	}
	var names []string
	for i := range c.doc.Datasets {
		if c.doc.Datasets[i].IsStatic() {
			names = append(names, c.doc.Datasets[i].Name)
		}
	}
	sort.Strings(names)
	return names
}

// uniqueDatasetName derives a doc-unique static-list dataset name from a seed
// (the promoting widget's id + "Options"), suffixing a counter on collision.
func (c *Canvas) uniqueDatasetName(seed string) string {
	base := seed + "Options"
	taken := map[string]bool{}
	for i := range c.doc.Datasets {
		taken[c.doc.Datasets[i].Name] = true
	}
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		cand := base + strconv.Itoa(n)
		if !taken[cand] {
			return cand
		}
	}
}

// clearOwnOptionList drops a widget's literal label arrays once its labels come
// from a shared source, so emit builds the widget with no options and bindData's
// SetSource is the single source of truth. RadioButton's parallel arrays go too.
func clearOwnOptionList(node *models.NodeJSON) {
	delete(node.Props, "Options")
	delete(node.Props, "Descriptions")
	delete(node.Props, "Trailing")
}

// StaticDatasetForNode is the exported form of staticDatasetForNode, so the
// designer can hand the inspector's header gear the shared list a widget is a
// target of (returns a pointer into doc.Datasets, so the gear's edits persist).
func (c *Canvas) StaticDatasetForNode(nodeID string) *models.Dataset {
	return c.staticDatasetForNode(nodeID)
}

// applyStaticListSource binds w to its shared static label list when node is a
// target of one, so the canvas renders the shared options live. A fresh
// data.Strings per pass is correct in the designer (every edit rebuilds the
// affected widgets); the emitted app shares one instance across targets via
// bindData. Non-string-source targets are ignored (validDatasets already pruned
// them from emit; this is the render-side guard).
func (c *Canvas) applyStaticListSource(w core.Widget, node *models.NodeJSON) {
	if node == nil {
		return
	}
	ds := c.staticDatasetForNode(node.ID)
	if ds == nil {
		return
	}
	if s, ok := w.(stringSourceSetter); ok {
		s.SetSource(data.NewStrings(ds.StaticItems...))
	}
}

// applyBoardConfig configures a freshly built board from its board dataset:
// the slot mapping, the authored lanes, and the sample rows projected to
// cards. It runs wherever a widget is rebuilt from the document, so the
// canvas preview shows what the binding actually produces rather than the
// widget's unbound defaults. Sample rows stand in for the live query — the
// canvas has no server connection — so a bound board reads as a board of
// the right shape while the real data waits for runtime.
func (c *Canvas) applyBoardConfig(w core.Widget, node *models.NodeJSON) {
	if node == nil || c.doc == nil {
		return
	}
	kb, ok := w.(*inputs.Kanban)
	if !ok || kb == nil {
		return
	}
	var ds *models.Dataset
	for i := range c.doc.Datasets {
		if c.doc.Datasets[i].Target == node.ID && c.doc.Datasets[i].IsBoard() {
			ds = &c.doc.Datasets[i]
			break
		}
	}
	if ds == nil || ds.Board == nil {
		return
	}
	spec := ds.Board
	kb.SetCardMapping(inputs.KanbanCardMapping{
		TitleField: spec.TitleField, BadgeField: spec.BadgeField,
		LabelsField: spec.LabelsField, AssigneesField: spec.AssigneesField,
		ColumnField: spec.ColumnField,
	})
	cols := make([]inputs.KanbanColumn, len(ds.BoardLanes))
	for i, l := range ds.BoardLanes {
		title := l.Title
		if title == "" {
			title = l.Key
		}
		cols[i] = inputs.KanbanColumn{Key: data.Key(l.Key), Title: title, WipLimit: l.WipLimit}
	}
	kb.SetColumns(cols)
	mapping := inputs.KanbanCardMapping{
		TitleField: spec.TitleField, BadgeField: spec.BadgeField,
		LabelsField: spec.LabelsField, AssigneesField: spec.AssigneesField,
		ColumnField: spec.ColumnField,
	}
	cards := make([]inputs.KanbanCard, 0, len(ds.SampleRows))
	for i, row := range ds.SampleRows {
		cards = append(cards, gqlsource.ProjectKanbanCard(data.Key(fmt.Sprintf("sample-%d", i)), row, mapping))
	}
	kb.SetCards(cards)
}

// applyGraphConfig stamps a freshly built graph from its graph dataset: one
// node per sample row through the template child, edges resolved by key,
// then arranged. It runs wherever a widget is rebuilt from the document, so
// the canvas preview shows what the binding actually produces rather than
// the widget's unbound defaults. Sample rows stand in for the live query —
// the canvas has no server connection. The template child itself never
// renders (it is a stamping prototype; see the materialize skip).
func (c *Canvas) applyGraphConfig(w core.Widget, node *models.NodeJSON) {
	if node == nil || c.doc == nil || len(node.Children) == 0 {
		return
	}
	g, ok := w.(*graphs.Graph)
	if !ok || g == nil {
		return
	}
	var ds *models.Dataset
	for i := range c.doc.Datasets {
		if c.doc.Datasets[i].Target == node.ID && c.doc.Datasets[i].IsGraph() {
			ds = &c.doc.Datasets[i]
			break
		}
	}
	if ds == nil {
		return
	}
	tmpl := &node.Children[0]
	title := ""
	for _, b := range ds.ItemBindings {
		if b.Column != "" {
			title = b.Column
			break
		}
	}
	stamped := map[string]bool{}
	for i, row := range ds.SampleRows {
		key := sampleRowKey(row, i)
		if key == "" || stamped[key] {
			continue
		}
		stamped[key] = true
		inst := c.buildSampleInstance(tmpl, row, ds.ItemBindings, i)
		if inst == nil {
			continue
		}
		label := gqlsource.FormatRecordValue(row, title)
		if label == "" {
			label = key
		}
		_ = g.AddNode(&graphs.GraphNode{NodeID: key, Widget: inst, Label: label})
	}
	edgeRows := ds.SampleRows
	if ds.Edge != nil && ds.Edge.Table != "" {
		edgeRows = ds.Edge.SampleRows
	}
	var from, to, label string
	if ds.Edge != nil {
		from, to, label = ds.Edge.FromField, ds.Edge.ToField, ds.Edge.LabelField
	}
	for _, row := range edgeRows {
		f := gqlsource.FormatRecordValue(row, from)
		t := gqlsource.FormatRecordValue(row, to)
		if f == "" || t == "" || !stamped[f] || !stamped[t] {
			continue
		}
		id, _ := row["id"].(string)
		if id == "" {
			id = f + ">" + t
		}
		_ = g.AddEdge(&graphs.GraphEdge{
			EdgeID: id, FromID: f, ToID: t,
			Label: gqlsource.FormatRecordValue(row, label),
		})
	}
	g.AutoArrange(layered.Options{})
	// Author-captured positions restore over the arrangement: pinned nodes
	// stay put, new nodes keep their layered spots. Omni-mapped pin columns
	// win per node over the designer-local map.
	pos := make(map[string]render.Point, len(ds.GraphLayout))
	for k, p := range ds.GraphLayout {
		pos[k] = render.Point{X: p.X, Y: p.Y}
	}
	if ds.GraphPins != nil {
		for i, row := range ds.SampleRows {
			key := sampleRowKey(row, i)
			if key == "" {
				continue
			}
			x, ok := gqlsource.PinNumber(row[ds.GraphPins.XField])
			if !ok {
				continue
			}
			y, ok := gqlsource.PinNumber(row[ds.GraphPins.YField])
			if !ok {
				continue
			}
			pos[key] = render.Point{X: x, Y: y}
		}
	}
	if len(pos) > 0 {
		g.SetNodePositions(pos)
	}
}

// addUmlEdge connects two stamped classes with the UML edge kind naming,
// defaulting a blank kind to an association. Unknown kinds drop — resolved
// through the same normalizer the refresh runtime applies.
func addUmlEdge(d *uml.Diagram, kind, from, to, label string) {
	if kind == "" {
		kind = "association"
	} else {
		kind = gqlsource.NormalizeUMLKind(kind)
		if kind == "" {
			return
		}
	}
	switch kind {
	case "association":
		_ = d.AddAssociation(from, to, label)
	case "inheritance":
		_ = d.AddInheritance(from, to)
	case "realization":
		_ = d.AddRealization(from, to)
	case "composition":
		_ = d.AddComposition(from, to, label)
	case "aggregation":
		_ = d.AddAggregation(from, to, label)
	case "dependency":
		_ = d.AddDependency(from, to, label)
	}
}

// sampleRowKey reads a sample row's identity: the record id, falling back
// to the sample index. The same identity the emitted binding addresses rows
// by (and the wizard preview stamps by).
func sampleRowKey(row map[string]any, i int) string {
	if id, ok := row["id"].(string); ok && id != "" {
		return id
	}
	return fmt.Sprintf("sample-%d", i)
}

// applyUmlConfig stamps a freshly built diagram from its diagram dataset:
// one class per sample row through the slot mapping, associations resolved
// by key and kind, then arranged. It runs wherever a widget is rebuilt from
// the document, so the canvas preview shows what the binding actually
// produces rather than the widget's unbound defaults. Sample rows stand in
// for the live query — the canvas has no server connection.
func (c *Canvas) applyUmlConfig(w core.Widget, node *models.NodeJSON) {
	if node == nil || c.doc == nil {
		return
	}
	d, ok := w.(*uml.Diagram)
	if !ok || d == nil {
		return
	}
	var ds *models.Dataset
	for i := range c.doc.Datasets {
		if c.doc.Datasets[i].Target == node.ID && c.doc.Datasets[i].IsUML() {
			ds = &c.doc.Datasets[i]
			break
		}
	}
	if ds == nil || ds.UML == nil {
		return
	}
	spec := ds.UML
	mapping := gqlsource.UMLMapping{
		ClassField: spec.ClassField, AttrsField: spec.AttrsField,
		MethodsField: spec.MethodsField, PackageField: spec.PackageField,
		StereoField: spec.StereoField,
	}
	for i, row := range ds.SampleRows {
		key := sampleRowKey(row, i)
		if key == "" {
			continue
		}
		class := gqlsource.ProjectClass(key, row, mapping)
		if class.Name == "" {
			continue
		}
		_ = d.AddClass(class)
	}
	stamped := map[string]bool{}
	for _, n := range d.Graph().Nodes() {
		stamped[n.NodeID] = true
	}
	edgeRows := ds.SampleRows
	if ds.UMLEdges != nil && ds.UMLEdges.Table != "" {
		edgeRows = ds.UMLEdges.SampleRows
	}
	var fields gqlsource.UMLEdgeFields
	if ds.UMLEdges != nil {
		fields = gqlsource.UMLEdgeFields{
			FromField: ds.UMLEdges.FromField, ToField: ds.UMLEdges.ToField,
			KindField: ds.UMLEdges.KindField, LabelField: ds.UMLEdges.LabelField,
		}
	}
	// connectUML is unexported; the canvas resolves the same rule inline:
	// known endpoints and known-or-blank kinds connect, the rest drop.
	for _, row := range edgeRows {
		f := gqlsource.FormatRecordValue(row, fields.FromField)
		t := gqlsource.FormatRecordValue(row, fields.ToField)
		if f == "" || t == "" || !stamped[f] || !stamped[t] {
			continue
		}
		addUmlEdge(d, gqlsource.FormatRecordValue(row, fields.KindField),
			f, t, gqlsource.FormatRecordValue(row, fields.LabelField))
	}
	d.Graph().AutoArrange(layered.Options{})
}

// applyConditionConfig previews a widget's instance per-row conditions on the
// canvas: a table bound to sample rows shows the row fills and hidden rows its
// conditions produce. Widget-level conditions are not previewed — they read
// page state the canvas does not run, so each widget shows its plain value.
func (c *Canvas) applyConditionConfig(w core.Widget, node *models.NodeJSON) {
	if node == nil || c.doc == nil {
		return
	}
	host, ok := w.(glimcat.RowConditionalHost)
	if !ok {
		return
	}
	for _, fc := range c.doc.Conditions {
		if fc.Target == node.ID && datasetio.IsPerRowField(c.registry, node.Type, fc.Field) {
			host.SetRowConditionals(fc.Field, fc.Rows)
		}
	}
}

// applySchemaConfig hands a freshly built schema consumer (a Condition) the
// field list its dataset carries, so the canvas shows the field picker the
// built page will — the same schema the generated binding emits.
func (c *Canvas) applySchemaConfig(w core.Widget, node *models.NodeJSON) {
	if node == nil || c.doc == nil {
		return
	}
	cond, ok := w.(*inputs.Condition)
	if !ok || cond == nil {
		return
	}
	for i := range c.doc.Datasets {
		if ds := c.doc.Datasets[i]; ds.Target == node.ID && ds.IsSchema() {
			cond.SetSchema(ds.Schema.Predicate())
			return
		}
	}
}

// applySeriesConfig configures a freshly built chart from its series dataset:
// the query it issues and the layers it draws. It runs wherever a widget is
// rebuilt from the document, so the canvas preview shows what the binding
// actually produces rather than the widget's unbound defaults — the difference
// between configuring a chart and guessing at one.
func (c *Canvas) applySeriesConfig(w core.Widget, node *models.NodeJSON) {
	if node == nil || c.doc == nil {
		return
	}
	chart, ok := w.(*charts.Chart)
	if !ok || chart == nil {
		return
	}
	var ds *models.Dataset
	for i := range c.doc.Datasets {
		if c.doc.Datasets[i].Target == node.ID && c.doc.Datasets[i].IsSeries() {
			ds = &c.doc.Datasets[i]
			break
		}
	}
	if ds == nil {
		return
	}
	chart.Query, _ = ds.Series.QueryResolved(time.Now(), c.seriesWidgetResolver())
	if len(ds.ChartLayers) > 0 {
		chart.Layers = models.ChartLayers(ds.ChartLayers)
	}
	// The canvas has no server connection, so the chart shows its synthesized
	// sample rather than a blank panel — the placed widget reads as a chart of
	// the right shape while the real data waits for runtime.
	chart.Preview()
}

// seriesWidgetResolver reads driven filter values from the canvas's live
// widgets for the preview, through the shared live-widget reader, so the
// preview shows the slice the binding will draw.
func (c *Canvas) seriesWidgetResolver() func(models.SeriesWidgetRef) any {
	return func(r models.SeriesWidgetRef) any {
		if c == nil {
			return nil
		}
		cn := c.FindCanvasNode(r.Widget)
		if cn == nil || cn.Widget == nil {
			return nil
		}
		return cards.ResolveSeriesWidget(cn.Widget, r)
	}
}

// bindingWizardLabel names the menu item for the wizard this widget opens.
// A chart gets the one binding dialog with its Window & Plot questions, so
// the item says so rather than promising a table's "Configure data…" and
// delivering a chart's questions. Same for a board: lanes are not columns.
func (c *Canvas) bindingWizardLabel(node *models.NodeJSON) string {
	if e := c.registry.Get(node.Type); e != nil {
		switch e.DataShape {
		case glimcat.DataShapeSeries:
			return "Configure chart…"
		case glimcat.DataShapeBoard:
			return "Configure board…"
		case glimcat.DataShapeDiagram:
			return "Configure diagram…"
		case glimcat.DataShapeSchema:
			return "Configure fields…"
		case glimcat.DataShapeNotifications:
			return "Configure notifications…"
		}
		if e.RegistryKey() == "*graphs.Graph" {
			return "Configure graph…"
		}
	}
	return "Configure data…"
}

// canvasContainerKey is the registry key of the one widget type whose rows
// binding stamps a template instance per row (Container.SetSource). Kept in
// sync with datasetio's containerRegistryKey.
const canvasContainerKey = "*inputs.Container"

// canvasComboKey is the registry key of the ComboBox, whose option list binds
// to a query. Kept in sync with datasetio's comboRegistryKey.
const canvasComboKey = "*inputs.ComboBox"

// canvasStepperKey is the registry key of the Stepper, whose steps sync to a
// ticket workflow while its scope binds the ticket record.
const canvasStepperKey = "*inputs.Stepper"

// canvasToolbarKey is the registry key of the Toolbar, whose sections
// (groups, dividers, embedded widgets) the toolbar wizard manages with
// per-section fold policy. The bar binds no query itself — like the
// stepper, it routes by key, not by shape.
const canvasToolbarKey = "*inputs.Toolbar"

// stepperParentOf returns the id of the Stepper node parenting id (a step
// page), or "" when id is not a direct step child. Step labels and keys ride
// on the child, so the parent is found structurally, not by prop.
func (c *Canvas) stepperParentOf(id string) string {
	if c.doc == nil {
		return ""
	}
	var walk func(n *models.NodeJSON) string
	walk = func(n *models.NodeJSON) string {
		for i := range n.Children {
			if n.Children[i].ID == id && n.Type == "Stepper" {
				return n.ID
			}
			if parent := walk(&n.Children[i]); parent != "" {
				return parent
			}
		}
		return ""
	}
	return walk(&c.doc.Root)
}

// bindingWizardTargetable reports whether node can host a data binding the
// wizard edits: the Tree family (rows → columns), a plain Container (rows →
// stamped template instances), a ComboBox (rows → options), a Stepper (steps
// → workflow states, scope → ticket record), a Toolbar (sections → groups,
// dividers, and widgets with fold policy), or any widget
// with a bindable Input (Label, Badge — a scalar aggregate value sink). The
// right-click "Configure data…" item is the single entry point to the wizard
// for all of them — there is no floating gear affordance.
func (c *Canvas) bindingWizardTargetable(node *models.NodeJSON) bool {
	if node == nil {
		return false
	}
	e := c.registry.Get(node.Type)
	if e == nil {
		return false
	}
	// A widget that declares what data it wants routes itself. This is the
	// gate that used to be a list of type names; every entry added to that
	// list was a widget the designer already knew about but the wizard did
	// not, so the declaration lives on the widget now.
	if e.DataShape != glimcat.DataShapeNone {
		return true
	}
	switch e.RegistryKey() {
	case canvasContainerKey, canvasComboKey, canvasStepperKey, canvasToolbarKey:
		return true
	}
	// A widget with a bindable Input binds one scalar aggregate — the same
	// predicate gowrite's validDatasets accepts a value-sink dataset for.
	if len(e.Inputs) > 0 {
		return true
	}
	// The SelectableList family can bind its option labels to a query (the
	// segmented-radio-as-tab-strip case); the inspector routes them here only via
	// the popover's explicit "Bind to data…" action, not the default gear click.
	return nodeops.PromotableToSharedList(node.Type)
}

// QueryBoundTarget reports whether nodeID is the target of a query (non-static)
// dataset — used by the inspector to route an already-query-bound widget's gear
// straight to the configure-data wizard instead of the static options popover.
func (c *Canvas) QueryBoundTarget(nodeID string) bool {
	if c.doc == nil {
		return false
	}
	ds := c.datasetForNode(nodeID)
	return ds != nil && !ds.IsStatic()
}

// containerRowsNode reports whether node is a stamping container (the
// canvas-side twin of datasetio.IsContainerRowsTarget).
func (c *Canvas) containerRowsNode(node *models.NodeJSON) bool {
	if node == nil {
		return false
	}
	e := c.registry.Get(node.Type)
	return e != nil && e.RegistryKey() == canvasContainerKey
}

// canvasPageHost adapts one canvas document to nav.PageHost so the designer
// can read a selected widget's app URL: every root node is a page addressed
// by node id, with its descendants beneath it — the same page/widget shape a
// running app's shell serves. The inspector header reads the URL through it
// (nav.URLOf) and offers it for copy.
type canvasPageHost struct {
	canvas *Canvas
	active int
	mu     sync.Mutex
	subs   map[int64]func(int)
	nextID int64
}

// canvasRootNodes lists the canvas's root nodes in materialize order: the
// host's pages.
func (c *Canvas) canvasRootNodes() []*CanvasNode {
	var out []*CanvasNode
	for _, cn := range c.nodes {
		if cn != nil && cn.ParentNodeID == "" {
			out = append(out, cn)
		}
	}
	return out
}

// PageCount reports the canvas's root node count.
func (h *canvasPageHost) PageCount() int {
	if h == nil || h.canvas == nil {
		return 0
	}
	return len(h.canvas.canvasRootNodes())
}

// PageAt returns the i-th root node, or nil when out of range.
func (h *canvasPageHost) PageAt(i int) core.Widget {
	if h == nil || h.canvas == nil {
		return nil
	}
	roots := h.canvas.canvasRootNodes()
	if i < 0 || i >= len(roots) {
		return nil
	}
	return roots[i]
}

// Active reports the active page index.
func (h *canvasPageHost) Active() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.active
}

// Select makes page i active, publishing exactly once when it changes.
func (h *canvasPageHost) Select(i int) {
	if h == nil || h.canvas == nil {
		return
	}
	if i < 0 || i >= len(h.canvas.canvasRootNodes()) {
		return
	}
	h.mu.Lock()
	if i == h.active {
		h.mu.Unlock()
		return
	}
	h.active = i
	subs := make([]func(int), 0, len(h.subs))
	for _, fn := range h.subs {
		subs = append(subs, fn)
	}
	h.mu.Unlock()
	for _, fn := range subs {
		fn(i)
	}
}

// SubscribePageChanged registers fn for page selection; returns an
// unsubscribe handle.
func (h *canvasPageHost) SubscribePageChanged(fn func(int)) func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[int64]func(int){}
	}
	id := h.nextID
	h.nextID++
	h.subs[id] = fn
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, id)
	}
}

// canvasRouters caches one nav.Router per canvas: URLOf needs a router over
// the canvas's page host, and a router subscribes to its host (plus browser
// history arrivals), so rebuilding one per read would stack subscriptions.
var canvasRouters = struct {
	sync.Mutex
	m map[*Canvas]*nav.Router
}{m: map[*Canvas]*nav.Router{}}

// canvasRouter returns the canvas's shared router over its page host,
// building it once.
func (c *Canvas) canvasRouter() *nav.Router {
	canvasRouters.Lock()
	defer canvasRouters.Unlock()
	if r, ok := canvasRouters.m[c]; ok {
		return r
	}
	r := nav.New(&canvasPageHost{canvas: c})
	canvasRouters.m[c] = r
	return r
}

// SelectedWidgetURL reports the app URL of the canvas's selected widget —
// #/<page-root-id> for a root node, #/<page-root-id>/<id> beneath one — read
// from nav.URLOf against the canvas's page host. False when nothing is
// selected or the selection has no live widget.
func (c *Canvas) SelectedWidgetURL() (string, bool) {
	if c == nil || c.selected == "" {
		return "", false
	}
	cn := c.FindCanvasNode(c.selected)
	if cn == nil || cn.Widget == nil {
		return "", false
	}
	// A selected page reads as its page URL (no widget segment); anything
	// beneath one carries its id.
	if cn.ParentNodeID == "" {
		return c.canvasRouter().URLOf(cn)
	}
	return c.canvasRouter().URLOf(cn.Widget)
}

// stampSamplePreviews appends non-interactive preview instances of a bound
// container's item template — one per authored SampleRows entry — after the
// real (selectable) template child, so the canvas shows the populated state
// the runtime binding produces. Previews are plain widget constructs, not
// CanvasNodes: they aren't selectable or serialized, clicks fall through to
// the container, and every rebuild path re-stamps them from the doc.
func (c *Canvas) stampSamplePreviews(parent core.Widget, node *models.NodeJSON) {
	if parent == nil || node == nil || len(node.Children) == 0 || !c.containerRowsNode(node) {
		return
	}
	ds := c.datasetForNode(node.ID)
	if ds == nil || len(ds.SampleRows) == 0 {
		return
	}
	tmpl := &node.Children[0]
	for i, row := range ds.SampleRows {
		if w := c.buildSampleInstance(tmpl, row, ds.ItemBindings, i); w != nil {
			parent.AddChild(w)
		}
	}
}

// buildSampleInstance constructs one preview copy of the template subtree,
// overriding each bound descendant's input prop with the sample row's value
// (string inputs get the formatted text; numeric/bool inputs the raw value).
// Widget ids get a "-sample<i>" suffix so live-tree ids stay unique.
func (c *Canvas) buildSampleInstance(tmpl *models.NodeJSON, row map[string]any, bindings []models.RecordFieldBinding, seq int) core.Widget {
	entry := c.registry.Get(tmpl.Type)
	if entry == nil {
		return nil
	}
	props := tmpl.Props
	for _, b := range bindings {
		if b.Target != tmpl.ID || b.Column == "" || len(entry.Inputs) == 0 {
			continue
		}
		in := entry.Inputs[0]
		overridden := make(map[string]interface{}, len(props)+1)
		for k, v := range props {
			overridden[k] = v
		}
		if in.Type == "string" {
			overridden[in.Field] = gqlsource.FormatRecordValue(row, b.Column)
		} else {
			overridden[in.Field] = gqlsource.RecordValue(row, b.Column)
		}
		props = overridden
	}
	w := sourcetrip.Construct(entry.ConstructKey(), fmt.Sprintf("%s-sample%d", tmpl.ID, seq), props)
	if w == nil {
		return nil
	}
	if base := w.Base(); base != nil {
		base.Resizable = false
	}
	for i := range tmpl.Children {
		if child := c.buildSampleInstance(&tmpl.Children[i], row, bindings, seq); child != nil {
			w.AddChild(child)
		}
	}
	return w
}
