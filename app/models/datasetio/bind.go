package datasetio

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// BindContext supplies what EmitBindData needs beyond the datasets themselves:
// the page receiver var, the catalog (for widget types + bindable I/O), and a
// resolver from a widget id to its Type (so it can emit the right FindByID
// assertion and look up outputs/inputs).
type BindContext struct {
	Reg         *catalog.Registry
	RecvVar     string                 // page receiver, e.g. "p"
	PackageName string                 // Go package of the file being written; qualifies cross-package dialog ctors
	NodeType    func(id string) string // widget id → Type, "" when unknown

	// RootID is the document root's widget id. The root is not a child to look
	// up — it IS the receiver — so a binding that targets it uses RecvVar
	// directly. Emitting core.FindByID(recv, "<root>") instead produced a
	// self-shadowing declaration typed against the page's own struct, which
	// doesn't compile. Empty means "no root known": every id is looked up, the
	// behaviour before a root-scoped binding was possible.
	RootID string

	// Prefix disambiguates the package-level dataset var names so two pages
	// in the same package that target same-named widgets (both "Tree1") don't
	// emit a colliding "Tree1Dataset". Set by gowrite to the page type name;
	// must match the prefix emitDatasetVars uses for the var declarations.
	// See DatasetVarName.
	Prefix string

	// Deletable / Insertable report whether the target widget has the matching
	// prop set, so the binding installs a gqlsource.Mutator with the delete
	// (confirm → Delete → reload) and/or inline insert (draft cells → Create)
	// behaviour. nil / false means that affordance is omitted. Supplied by
	// gowrite from the node props.
	Deletable  func(id string) bool
	Insertable func(id string) bool
	Editable   func(id string) bool

	// EmitItemTemplate renders the construction statements for a bound
	// container's item template — its first authored child's subtree — and
	// returns them with the subtree root's local var name. Supplied by
	// gowrite, which owns the widget-tree emitter; when nil a container-
	// target dataset is an emit error (validDatasets shouldn't have kept it).
	EmitItemTemplate func(ds models.Dataset) (body string, rootVar string, err error)

	// EmitItemWires renders a bound container's per-row behaviour: one
	// subscription per ItemWire, installed inside the item-template closure
	// where the stamped instance (not the prototype) exists to subscribe.
	// Supplied by gowrite, which resolves template-child vars through the
	// same namer the template emitter uses; nil installs nothing and the
	// closure keeps its unwrapped shape. The emitted block runs after the
	// template construction with rowData (the instance's current row) in
	// scope; handlers read it for key and column args.
	EmitItemWires func(ds models.Dataset) (string, error)
}

// containerRegistryKey is the Go type a widget-per-row dataset target must
// resolve to — Container.SetSource is the only per-row child seam glimmer
// ships. Tree/Table/List keep the column-shaped SetSource path.
const containerRegistryKey = "*inputs.Container"

// comboRegistryKey is the Go type an options dataset target must resolve to —
// ComboBox.SetSource(data.PagedSource[string]) is glimmer's option-list seam.
const comboRegistryKey = "*inputs.ComboBox"

// optionsTargetKeys are every widget whose SetSource(data.PagedSource[string])
// makes it a query-options sink: ComboBox, the SelectableList family, and
// ButtonGroup. A segmented RadioButton bound to a query is the "tab strip
// whose labels come from the same data as the list" case — the choice-list
// binding shape. A ButtonGroup bound to a query is the same shape with clicks:
// each row's label becomes one destination button, wired via Changed(int) /
// ActionPressed at group level.
var optionsTargetKeys = map[string]bool{
	comboRegistryKey:      true,
	"*inputs.RadioButton": true,
	"*inputs.Checkbox":    true,
	"*inputs.ButtonGroup": true,
}

// IsContainerRowsTarget reports whether ds is a rows dataset whose target is
// a stamping container (widget-per-row) rather than a Tree/Table/List.
func IsContainerRowsTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if ds.Aggregate != nil {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	return e != nil && e.RegistryKey() == containerRegistryKey
}

// IsOptionsTarget reports whether ds populates a widget's option list from a
// query (each row's label becomes one option) rather than a rows/items sink —
// a ComboBox, a SelectableList-family widget (radio / checkbox / segmented),
// or a ButtonGroup (each label becomes one destination button). A notification
// feed also answers true here: its dataset is rows-shaped and validDatasets
// keeps rows-shaped datasets through this gate. The feed is not an options
// sink — emitDatasetBinding branches to the feed emitter first via
// IsNotificationsTarget, so this never emits an options binding for a feed.
func IsOptionsTarget(ds models.Dataset, reg *catalog.Registry, nodeType func(string) string) bool {
	if ds.Aggregate != nil {
		return false
	}
	e := reg.Get(nodeType(ds.Target))
	if e == nil {
		return false
	}
	if e.DataShape == glimcat.DataShapeNotifications {
		return true
	}
	return optionsTargetKeys[e.RegistryKey()]
}

// EmitBindData renders the body of the page's generated bindData method: it
// resolves every referenced widget once via FindByID, then per dataset builds
// the source, installs the databinding, and starts the live subscription. The
// returned text is the statements inside `func (recv *T) bindData() { … }`.
//
// A rows dataset → gqlsource.NewFromDataset + SetSource + databinding.Bind +
// OnReload. A scalar dataset → gqlsource.NewAggregateSource + databinding.
// BindValue + the value-sink's OnUpdate poll. RefreshManual omits the Watch
// subscription (the user drives refresh); otherwise the source watches its
// table's events for live updates.
func EmitBindData(datasets []models.Dataset, bc BindContext) (string, error) {
	if len(datasets) == 0 {
		return "", nil
	}
	recv := bc.RecvVar
	if recv == "" {
		recv = "recv"
	}

	// Build the body first, then emit only the preamble vars it actually
	// references. A page whose datasets are all function sources touches
	// neither cfg (no gqlsource / appsettings) nor ctx (nothing watches), so
	// declaring them unconditionally is a "declared and not used" compile
	// error — one goimports can't fix, since they're locals, not imports.
	var body strings.Builder

	// Resolve every referenced widget (targets + filter operands) once.
	ids, err := collectWidgetIDs(datasets, bc)
	if err != nil {
		return "", err
	}
	if len(ids) > 0 {
		body.WriteString("\n")
		for _, id := range ids {
			e := bc.Reg.Get(bc.NodeType(id))
			fmt.Fprintf(&body, "\t%s, _ := core.FindByID(%s, %s).(%s)\n",
				catalog.VarName(id), recv, strconv.Quote(id), e.RegistryKey())
		}
	}

	wc := WireContext{Reg: bc.Reg, WidgetType: bc.NodeType, RootID: bc.RootID, RecvVar: bc.RecvVar}
	for _, ds := range datasets {
		block, err := emitDatasetBinding(ds, bc, wc)
		if err != nil {
			return "", err
		}
		body.WriteString("\n")
		body.WriteString(block)
	}
	bodyStr := body.String()

	// cfg appears in generated code as cfg.ServerURL / cfg.DataToken() and
	// now as the saved-filter store's ForTree(cfg, …); the ctx var only as
	// the argument to a live source's Watch(ctx) (inline
	// context.Background() calls in mutators declare their own).
	var b strings.Builder
	if strings.Contains(bodyStr, "cfg.") || strings.Contains(bodyStr, "(cfg,") {
		b.WriteString("\tcfg := appsettings.Load()\n")
	}
	// The watch context is cancellable and its cancel is registered on the
	// page receiver, so FireUnmount (a permanent RemoveChild) stops every
	// source this bindData started watching. context.Background() cannot be
	// cancelled, so those subscriptions and their goroutines outlived the
	// page — and each shell rebuild adds a fresh set.
	if strings.Contains(bodyStr, "Watch(ctx)") {
		b.WriteString("\tctx, cancel := context.WithCancel(context.Background())\n")
		fmt.Fprintf(&b, "\t%s.AddUnmountCancel(cancel)\n", recv)
	}
	if b.Len() == 0 {
		// No preamble: drop the body's leading blank line so bindData doesn't
		// open with an empty line.
		return strings.TrimPrefix(bodyStr, "\n"), nil
	}
	b.WriteString(bodyStr)
	return b.String(), nil
}

// emitDatasetBinding renders one dataset's binding block.
func emitDatasetBinding(ds models.Dataset, bc BindContext, wc WireContext) (string, error) {
	if ds.IsStatic() {
		return emitStaticOptionsBinding(ds, bc), nil
	}
	// A field-list dataset reads no rows: its binding is a schema literal, so
	// it skips the filters, source and refresh plumbing below entirely.
	if IsSchemaTarget(ds, bc.Reg, bc.NodeType) {
		block, err := emitSchemaBinding(ds, catalog.VarName(ds.Target))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("\t// %s ← %s\n", ds.Target, DatasetVarName(ds, bc.Prefix)) + block, nil
	}
	// A table's own column filters need no clauses here: the Tree hands its
	// rules and sort to the bound gqlsource (an inputs.FilteringSource /
	// SortingSource), which ANDs them with the clauses below. This emits only
	// what the author put in ds.Filter. Derived clauses resolve against the
	// rows target widget; expose its var for them. Value-sink (Aggregate)
	// datasets have no rows target.
	if ds.Aggregate == nil && ds.Target != "" {
		wc.TargetVar = catalog.VarName(ds.Target)
	}
	filters, err := emitFilters(ds, wc)
	if err != nil {
		return "", err
	}
	base := catalog.VarName(ds.Name)
	srcVar := base + "Src"
	bindingVar := base + "Binding"
	targetVar := catalog.VarName(ds.Target)
	// Package-level dataset var (declared by emitDatasetVars with the same
	// prefix); every reference below must use this exact name.
	dsVar := DatasetVarName(ds, bc.Prefix)
	manual := ""
	if ds.Refresh == models.RefreshManual {
		manual = "Manual: true, "
	}
	watch := ""
	appear := ""
	if ds.Refresh != models.RefreshManual {
		watch = fmt.Sprintf("\tgo %s.Watch(ctx)\n", srcVar)
		appear = fmt.Sprintf("\t%s.OnAppear = func() { %s.Activate() }\n", targetVar, srcVar)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\t// %s ← %s\n", ds.Target, dsVar)

	// A series dataset feeds a chart columnar frames rather than rows, so it
	// takes its own emitter (bind_series.go) rather than threading through the
	// rows plumbing below. Board and graph datasets likewise take their own
	// emitters — and all three precede the function-source branch, so a
	// function-backed board or graph routes to its own flow rather than the
	// Tree/container function path.
	if ds.IsSeries() {
		series, err := emitSeriesBinding(ds, bc)
		if err != nil {
			return "", err
		}
		b.WriteString(series)
		return b.String(), nil
	}

	// A board dataset projects rows onto cards grouped into lanes, so it
	// takes its own emitter (bind_board.go): the rows plumbing below would
	// author per-column display config a board has no use for.
	if IsBoardTarget(ds, bc.Reg, bc.NodeType) {
		board, err := emitBoardBinding(ds, bc, srcVar, targetVar, dsVar, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(board)
		return b.String(), nil
	}

	// An event-feed dataset projects rows onto TimelineEvents through a
	// typed field mapping, so it takes its own emitter (bind_timeline.go):
	// the rows plumbing below would author per-column display config a
	// timeline has no use for.
	if IsTimelineTarget(ds, bc.Reg, bc.NodeType) {
		timeline, err := emitTimelineBinding(ds, bc, srcVar, targetVar, dsVar, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(timeline)
		return b.String(), nil
	}

	// A graph dataset stamps one node per row through the item template and
	// connects them through the edge source (bind_graph.go): neither the
	// column-shaped rows plumbing nor the stamping-container path below
	// knows about edges or arrangement.
	if IsGraphTarget(ds, bc.Reg, bc.NodeType) {
		graph, err := emitGraphBinding(ds, bc, srcVar, targetVar, dsVar, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(graph)
		return b.String(), nil
	}

	// A diagram dataset renders class rows through a typed slot mapping and
	// connects them with typed UML edges (bind_uml.go) — fixed slots, not
	// columns and not template widgets.
	if IsUMLTarget(ds, bc.Reg, bc.NodeType) {
		diagram, err := emitUMLBinding(ds, bc, srcVar, targetVar, dsVar, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(diagram)
		return b.String(), nil
	}

	// A notification feed binds rows through the widget's field mapping
	// (bind_notifications.go): the mapped columns projected, SetSource
	// onto the feed, no column UI. Branches before the options gate, which
	// the feed rides only so validDatasets keeps it.
	if IsNotificationsTarget(ds, bc.Reg, bc.NodeType) {
		feed, err := emitNotificationsBinding(ds, srcVar, bindingVar, targetVar, dsVar, manual, filters, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(feed)
		return b.String(), nil
	}

	if ds.SourceFunc != nil {
		out, err := emitFuncSourceBinding(ds, bc, targetVar)
		if err != nil {
			return "", err
		}
		b.WriteString(out)
		return b.String(), nil
	}

	if ds.Aggregate != nil {
		set, err := emitSetExpr(bc.Reg, targetVar, bc.NodeType(ds.Target), ds.Aggregate)
		if err != nil {
			return "", err
		}
		agg, err := emitAggregateConfig(ds)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\t%s := gqlsource.NewAggregateSource(%s)\n", srcVar, agg)
		fmt.Fprintf(&b, "\t%s := databinding.BindValue(databinding.ValueConfig{Source: %s, %sSet: %s, Filters: %s})\n",
			bindingVar, srcVar, manual, set, filters)
		fmt.Fprintf(&b, "\t%s.SubscribeUpdate(%s.Poll)\n", targetVar, bindingVar)
		b.WriteString(watch)
		return b.String(), nil
	}

	if IsContainerRowsTarget(ds, bc.Reg, bc.NodeType) {
		block, err := emitContainerBinding(ds, bc, srcVar, bindingVar, targetVar, dsVar, manual, filters, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(block)
		return b.String(), nil
	}

	if IsOptionsTarget(ds, bc.Reg, bc.NodeType) {
		block, err := emitOptionsBinding(ds, srcVar, targetVar, dsVar, appear, watch)
		if err != nil {
			return "", err
		}
		b.WriteString(block)
		return b.String(), nil
	}

	// A chained-levels dataset drives its Tree depth by depth (users →
	// memberships → role) through one inputs.ChainedSource instead of the
	// flat single-table source below. Only Tree targets take it — other
	// rows widgets have no expand affordance for deeper levels.
	if len(ds.Levels) > 0 {
		if bc.NodeType(ds.Target) != "Tree" {
			return "", fmt.Errorf("databinding bind: dataset %q has Levels but targets %q, not a Tree", ds.Name, ds.Target)
		}
		if err := ValidateLevels(ds); err != nil {
			return "", err
		}
		b.WriteString(emitChainBinding(ds, bc, srcVar, bindingVar, targetVar, dsVar, manual, filters))
		b.WriteString(appear)
		b.WriteString(watch)
		return b.String(), nil
	}

	// Display holds the per-column field bindings the table's kebab authored,
	// index-aligned with the widget's columns; zip them with the live columns
	// (set by Build before bindData runs) so the source advertises the
	// authored columns, each reading the field its kebab bound it to.
	b.WriteString(emitDerivedStatesConstruction(ds, targetVar))
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromColumns(%s.Columns(), %s.Fields()))\n",
		srcVar, dsVar, targetVar, dsVar)
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, srcVar)
	b.WriteString(savedFilterLine(bc, ds, targetVar))
	fmt.Fprintf(&b, "\t%s := databinding.Bind(databinding.Config{Source: %s, %sFilters: %s})\n",
		bindingVar, srcVar, manual, filters)
	fmt.Fprintf(&b, "\t%s.SubscribeReload(%s.Refresh)\n", targetVar, bindingVar)
	// Pump the binding's debounce each frame off the Tree's per-frame Update,
	// the way a value sink pumps Poll off its Label/Badge OnUpdate.
	fmt.Fprintf(&b, "\t%s.SubscribeUpdate(%s.Poll)\n", targetVar, bindingVar)
	b.WriteString(emitColumnOptions(ds, base, srcVar, targetVar))
	b.WriteString(emitDropdownCells(ds, base, targetVar))
	actionCellsRecv := bc.RecvVar
	if actionCellsRecv == "" {
		actionCellsRecv = "recv"
	}
	actionCells, err := emitActionCells(ds, targetVar, actionCellsRecv, bc.Prefix)
	if err != nil {
		return "", err
	}
	b.WriteString(actionCells)
	b.WriteString(emitLockedColumns(ds, targetVar))
	b.WriteString(emitDerivedStates(ds, base, targetVar, bindingVar))
	if ds.Create != nil && len(ds.Create.Fields) > 0 {
		create, err := emitCreate(ds, srcVar, targetVar, wc)
		if err != nil {
			return "", err
		}
		b.WriteString(create)
	}
	insertable := bc.Insertable != nil && bc.Insertable(ds.Target)
	deletable := bc.Deletable != nil && bc.Deletable(ds.Target)
	editable := bc.Editable != nil && bc.Editable(ds.Target)
	if insertable || deletable || editable || hasDropdownColumns(ds) {
		recv := bc.RecvVar
		if recv == "" {
			recv = "recv"
		}
		b.WriteString(emitMutator(ds, base, dsVar, srcVar, targetVar, recv, insertable, deletable, editable))
	}
	b.WriteString(appear)
	b.WriteString(watch)
	return b.String(), nil
}

// isTreeTarget reports whether ds binds a Tree-family widget: the only
// targets whose SetSource takes a filterable table source and whose filter
// state a saved filter can restore. The registry resolves the legacy
// aliases (Table, List, …) to the same Tree entry the emitter asserts.
func isTreeTarget(bc BindContext, target string) bool {
	if bc.Reg == nil || bc.NodeType == nil || target == "" {
		return false
	}
	e := bc.Reg.Get(bc.NodeType(target))
	return e != nil && e.RegistryKey() == "*inputs.Tree"
}

// savedFilterScope is the SavedTreeFilters scope_key for ds: the page
// package and type plus the target widget id (e.g.
// "pages.Tickets/Tree1"), so one person's filters for one table stay with
// that table. Without a package and page prefix the target id is the
// whole scope (the emit-test shape).
func savedFilterScope(bc BindContext, target string) string {
	if bc.PackageName == "" && bc.Prefix == "" {
		return target
	}
	return bc.PackageName + "." + bc.Prefix + "/" + target
}

// savedFilterLine renders the saved-filter store install for a Tree
// target, right after its SetSource: the store is skipped in the designer
// canvas (InDesigner) and without a token or server URL ForTree returns
// nil, which removes the picker instead of installing a broken one.
func savedFilterLine(bc BindContext, ds models.Dataset, targetVar string) string {
	if !isTreeTarget(bc, ds.Target) {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\tif !%s.Designer.InDesigner {\n", targetVar)
	fmt.Fprintf(&b, "\t\t%s.SetSavedFilters(savedfilters.ForTree(cfg, %s))\n", targetVar, strconv.Quote(savedFilterScope(bc, ds.Target)))
	b.WriteString("\t}\n")
	return b.String()
}

// emitContainerBinding renders the widget-per-row wiring for a rows dataset
// targeting a container: the source (projecting the item-binding fields),
// SetSource with the item-template closure (template construction statements
// from gowrite + the field updater), and the filter binding pumped off the
// container's OnUpdate. Containers have no column funnels, mutators, or
// OnReload affordance — those stay Tree-only.
func emitContainerBinding(ds models.Dataset, bc BindContext, srcVar, bindingVar, targetVar, dsVar, manual, filters, appear, watch string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames(%s.ItemFields()))\n",
		srcVar, dsVar, dsVar)
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	if err := emitItemTemplateSetSource(&b, ds, bc, targetVar, srcVar); err != nil {
		return "", err
	}
	fmt.Fprintf(&b, "\t%s := databinding.Bind(databinding.Config{Source: %s, %sFilters: %s})\n",
		bindingVar, srcVar, manual, filters)
	// Container rows pump off the container's own per-frame hook (the
	// BaseWidget OnUpdate a Container carries — Containers expose no
	// update signal of their own).
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", targetVar, bindingVar)
	b.WriteString(appear)
	b.WriteString(watch)
	return b.String(), nil
}

// emitItemTemplateSetSource writes the container's SetSource call with the
// item-template closure: the template construction (from bc.EmitItemTemplate),
// the per-row field updater (emitItemUpdater), and, when present, the
// per-row wires (bc.EmitItemWires) wrapped around the updater. srcExpr is
// the source expression the container consumes (a gqlsource var or a
// function result, possibly filtered).
func emitItemTemplateSetSource(b *strings.Builder, ds models.Dataset, bc BindContext, targetVar, srcExpr string) error {
	if bc.EmitItemTemplate == nil {
		return fmt.Errorf("databinding bind: dataset %q targets container %q but no item-template emitter is available", ds.Name, ds.Target)
	}
	body, rootVar, err := bc.EmitItemTemplate(ds)
	if err != nil {
		return err
	}
	updater, err := emitItemUpdater(ds, bc)
	if err != nil {
		return err
	}
	wires := ""
	if bc.EmitItemWires != nil {
		wires, err = bc.EmitItemWires(ds)
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(b, "\t%s.SetSource(%s, func() (core.Widget, func(data.Row)) {\n", targetVar, srcExpr)
	b.WriteString(body)
	if wires != "" {
		// Behaviour installs per instance with the row captured: handlers
		// read rowData (key + record) while the updater below refreshes
		// content. The wrapper preserves updater identity — place() calls
		// the returned closure for both construction-time and delta
		// updates, so one path serves both.
		b.WriteString("\t\tvar rowData data.Row\n")
		b.WriteString(wires)
		fmt.Fprintf(b, "\t\tinnerUpdate := %s\n", updater)
		fmt.Fprintf(b, "\t\treturn %s, func(r data.Row) { rowData = r; innerUpdate(r) }\n", rootVar)
	} else {
		fmt.Fprintf(b, "\t\treturn %s, %s\n", rootVar, updater)
	}
	b.WriteString("\t})\n")
	return nil
}

// emitFuncSourceBinding renders a function-backed source: the target's rows come
// from calling the chosen Go function (recv.Name() for a page method, Name()
// for a package function), which returns data.PagedSource[data.Row]. For a
// container target that declares ItemBindings or ItemWires it stamps the
// authored item template (first child) through those, exactly like a query
// rows dataset; a function source with neither falls back to stamping each
// Row's Cells (the legacy go-built-cells form). A Tree/Table/List consumes
// the source directly — it reads Columns() and each Row's Cells. Constant
// filter clauses wrap the returned source in glimmer's clause-filtered view.
// There is no gqlsource or reload wiring — the function owns its own state
// and the container pumps the source's Poll each frame from its Update.
func emitFuncSourceBinding(ds models.Dataset, bc BindContext, targetVar string) (string, error) {
	fn := ds.SourceFunc.Name + "()"
	if ds.SourceFunc.Recv != "" {
		recv := bc.RecvVar
		if recv == "" {
			recv = "recv"
		}
		fn = recv + "." + fn
	}
	clauses := emitRowClauses(ds)
	var b strings.Builder
	// A Tree/Table/List consumes the source directly — it reads Columns() and
	// each Row's Cells — so SetSource takes one arg (the func must return
	// inputs.DataSource). A stamping Container has no columns; it needs an item
	// template that lays each Row's Cells out per row.
	if !IsContainerRowsTarget(ds, bc.Reg, bc.NodeType) {
		if clauses != "" {
			// inputs.FilterSource keeps the source's Columns() so the Tree
			// renders identically minus the filtered rows.
			fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, fmt.Sprintf("inputs.FilterSource(%s, %s)", fn, clauses))
		} else {
			fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, fn)
		}
		b.WriteString(savedFilterLine(bc, ds, targetVar))
		return b.String(), nil
	}
	// A container target that declares item bindings or item wires stamps the
	// authored template instead of building each row's cells in Go.
	if len(ds.ItemBindings) > 0 || len(ds.ItemWires) > 0 {
		if clauses != "" {
			fn = fmt.Sprintf("data.FilterRows(%s, %s)", fn, clauses)
		}
		if err := emitItemTemplateSetSource(&b, ds, bc, targetVar, fn); err != nil {
			return "", err
		}
		return b.String(), nil
	}
	if clauses != "" {
		fn = fmt.Sprintf("data.FilterRows(%s, %s)", fn, clauses)
	}
	fmt.Fprintf(&b, "\t%s.SetSource(%s, func() (core.Widget, func(data.Row)) {\n", targetVar, fn)
	b.WriteString("\t\trow := inputs.NewContainer(\"\")\n")
	b.WriteString("\t\trow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))\n")
	b.WriteString("\t\treturn row, func(r data.Row) {\n")
	b.WriteString("\t\t\toldCells := row.DetachChildren()\n")
	b.WriteString("\t\t\tfor _, prev := range oldCells {\n")
	b.WriteString("\t\t\t\tkeep := false\n")
	b.WriteString("\t\t\t\tfor _, cell := range r.Cells {\n")
	b.WriteString("\t\t\t\t\tif cell == prev {\n")
	b.WriteString("\t\t\t\t\t\tkeep = true\n")
	b.WriteString("\t\t\t\t\t\tbreak\n")
	b.WriteString("\t\t\t\t\t}\n")
	b.WriteString("\t\t\t\t}\n")
	b.WriteString("\t\t\t\tif !keep {\n")
	b.WriteString("\t\t\t\t\tcore.FireUnmount(prev)\n")
	b.WriteString("\t\t\t\t}\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t\tfor _, cell := range r.Cells {\n")
	b.WriteString("\t\t\t\trow.AddChild(cell)\n")
	b.WriteString("\t\t\t}\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t})\n")
	return b.String(), nil
}

// emitRowClauses renders ds's constant filter clauses as data.RowClause
// literals ("" when there are none) for wrapping a function source in
// glimmer's clause-filtered view. Only constant operands apply — dynamic
// (widget/context) operands are a server-query concept and out of scope for
// a function source, as are the ordering ops (Gt/Lt/…) the wizard doesn't
// offer. RowEq is the RowClause zero value, so the default op emits no Op
// field (mirrors emitRef's minimalism).
func emitRowClauses(ds models.Dataset) string {
	var parts []string
	for _, k := range sortedKeys(ds.Filter) {
		r := ds.Filter[k]
		if r.Kind != models.RefKindConstant {
			continue
		}
		// A blank constant value is the designer's "clause added, value not yet
		// typed" placeholder (addClause seeds RefConstant("")), which means no
		// constraint — not "equals empty string". Emitting it would wrap the
		// source in an equals-"" clause that rejects every row.
		if r.Source == "" {
			continue
		}
		op := ""
		switch r.Op {
		case models.OpNeq:
			op = ", Op: data.RowNeq"
		case models.OpSearch, models.OpILike, models.OpLike:
			op = ", Op: data.RowContains"
		default:
			if !isDefaultOp(r.Op) {
				continue
			}
		}
		parts = append(parts, fmt.Sprintf("data.RowClause{Field: %s%s, Value: %s}",
			strconv.Quote(k), op, strconv.Quote(r.Source)))
	}
	return strings.Join(parts, ", ")
}

// emitStaticOptionsBinding renders the wiring for a shared static label list:
// one data.NewStrings built from the dataset's baked-in items, then a SetSource
// on every target widget. N widgets naming one dataset therefore observe a
// single source — the "display the same list, don't each own it" shape. No
// server source, cfg, or Watch: the items are compile-time literals.
func emitStaticOptionsBinding(ds models.Dataset, bc BindContext) string {
	dsVar := DatasetVarName(ds, bc.Prefix)
	srcVar := catalog.VarName(ds.Name) + "Strings"
	var b strings.Builder
	fmt.Fprintf(&b, "\t// %s ← %s (shared static list)\n", strings.Join(ds.Targets, ", "), dsVar)
	fmt.Fprintf(&b, "\t%s := data.NewStrings(%s.StaticItems...)\n", srcVar, dsVar)
	for _, t := range ds.Targets {
		fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", catalog.VarName(t), srcVar)
	}
	return b.String()
}

// emitOptionsBinding renders the wiring for an option-list widget whose options
// come from a query: the source projects the single label field, a
// StringAdapter turns each row's Label into an option, and SetSource binds it.
// The target pumps the adapter itself from its own Update, so — unlike
// Tree/Container — there is no host-driven OnUpdate/Poll wiring. Constant
// filter clauses are baked into the dataset query; dynamic (widget/context)
// operands are out of scope for an options list.
func emitOptionsBinding(ds models.Dataset, srcVar, targetVar, dsVar, appear, watch string) (string, error) {
	label := optionsLabelField(ds)
	if label == "" {
		return "", fmt.Errorf("databinding bind: %q has no options label field — pick one in the Bind step", ds.Target)
	}
	optsVar := strings.TrimSuffix(srcVar, "Src") + "Options"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), %s, gqlsource.FieldsFromNames([]string{%s}))\n",
		srcVar, dsVar, strconv.Quote(label))
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", srcVar)
	fmt.Fprintf(&b, "\t%s.SetAuthFailFn(authstate.Fail)\n", srcVar)
	fmt.Fprintf(&b, "\t%s := gqlsource.NewStringAdapter(%s)\n", optsVar, srcVar)
	fmt.Fprintf(&b, "\t%s.SetSource(%s)\n", targetVar, optsVar)
	b.WriteString(appear)
	b.WriteString(watch)
	return b.String(), nil
}

// optionsLabelField is the single field whose value becomes each option's
// label. gqlsource.Source sets Row.Label from the first projected field, so an
// options dataset records exactly one column.
func optionsLabelField(ds models.Dataset) string {
	if f := ds.Fields(); len(f) > 0 {
		return f[0]
	}
	return ""
}

// emitItemUpdater renders the per-row updater closure: one setter call per
// item binding, each coercing the row's Record field to the widget input's
// type — the rows-mode mirror of emitRecordApply.
func emitItemUpdater(ds models.Dataset, bc BindContext) (string, error) {
	var stmts []string
	for _, f := range ds.ItemBindings {
		if f.Target == "" {
			continue
		}
		if f.Field != "" {
			stmt, _, err := emitFieldBinding(bc, f, catalog.VarName(f.Target), "r.Record", "item field")
			if err != nil {
				return "", err
			}
			stmts = append(stmts, stmt)
			continue
		}
		typ := bc.NodeType(f.Target)
		e := bc.Reg.Get(typ)
		if e == nil || len(e.Inputs) == 0 {
			return "", fmt.Errorf("item field widget %q (%s) has no bindable input", f.Target, typ)
		}
		// Option-list-driven controls keep the primary path (see bindrecord.go).
		if f.Options == nil && requiresField(bc, f.Target) {
			return "", fmt.Errorf("item field %q: type %s has bindable properties — address one with Field (e.g. Field: %q)", f.Target, typ, PrimaryProperty(bc.NodeType(f.Target)))
		}
		in := e.Inputs[0]
		// Function values mirror the record path: the registry function
		// applied to its arg columns feeds the setter; Column stays empty.
		if f.Func != nil {
			if f.Column != "" {
				return "", fmt.Errorf("item field %q: Func and Column are mutually exclusive", f.Target)
			}
			def := LookupFunc(f.Func.Func)
			if err := ValidateFuncCallForPage(in.Type, f.Func, bc.Prefix); err != nil {
				return "", fmt.Errorf("item field %q: %w", f.Target, err)
			}
			call, err := emitFuncCall(def, bc.RecvVar, "r.Record", f.Func.Args)
			if err != nil {
				return "", fmt.Errorf("item field %q: %w", f.Target, err)
			}
			stmts = append(stmts, fmt.Sprintf("%s.%s(%s)",
				catalog.VarName(f.Target), in.Setter, call))
			continue
		}
		if f.Column == "" {
			continue
		}
		coerce, err := recordCoercer(in.Type)
		if err != nil {
			return "", fmt.Errorf("item field %q: %w", f.Target, err)
		}
		stmts = append(stmts, fmt.Sprintf("%s.%s(%s(gqlsource.RecordValue(r.Record, %s)))",
			catalog.VarName(f.Target), in.Setter, coerce, strconv.Quote(f.Column)))
	}
	if len(stmts) == 0 {
		return "func(data.Row) {}", nil
	}
	var b strings.Builder
	b.WriteString("func(r data.Row) {\n")
	for _, s := range stmts {
		fmt.Fprintf(&b, "\t\t\t%s\n", s)
	}
	b.WriteString("\t\t}")
	return b.String(), nil
}

// emitCreate renders the target's OnCreate closure: read the authored
// create-form widgets into the create-input map on click (UI goroutine), then
// insert + reload off a background goroutine. The write-path mirror of the
// filter binding.
func emitCreate(ds models.Dataset, srcVar, targetVar string, wc WireContext) (string, error) {
	var fields []string
	for _, key := range sortedKeys(ds.Create.Fields) {
		val, err := emitOperandRead(ds.Create.Fields[key], wc)
		if err != nil {
			return "", fmt.Errorf("databinding create: field %q: %w", key, err)
		}
		fields = append(fields, fmt.Sprintf("%s: %s", strconv.Quote(key), val))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s.SubscribeCreate(func() {\n", targetVar)
	fmt.Fprintf(&b, "\t\tinput := map[string]any{%s}\n", strings.Join(fields, ", "))
	b.WriteString("\t\tgo func() {\n")
	fmt.Fprintf(&b, "\t\t\tif _, err := %s.Create(context.Background(), input); err == nil {\n", srcVar)
	fmt.Fprintf(&b, "\t\t\t\t%s.Reload()\n", targetVar)
	b.WriteString("\t\t\t}\n\t\t}()\n\t})\n")
	return b.String(), nil
}

// emitColumnOptions renders the value-picker wiring for a rows target whose
// columns carry a FilterSource: a gqlsource.ColumnOptions built from the per-
// column specs, installed behind the Tree's column-filter hook (mapping the
// cached options to inputs.ComboOption), and warmed in the background once
// srcVar activates (the page first shows), so the funnel dropdowns are
// populated before the user opens one. A relation column
// filtering by label also hands the options to srcVar, so the labels the
// picker commits lower to the ids carrying them. Returns "" when no column
// has a FilterSource — those funnels keep their free-text field.
func emitColumnOptions(ds models.Dataset, base, srcVar, targetVar string) string {
	specs := columnOptionSpecLiterals(ds)
	if len(specs) == 0 {
		return ""
	}
	optsVar := base + "ColumnOptions"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{\n", optsVar)
	for _, s := range specs {
		fmt.Fprintf(&b, "\t\t%s,\n", s)
	}
	b.WriteString("\t})\n")
	for _, spec := range gqlsource.SpecsFromDataset(ds) {
		if spec.FKTable != "" && spec.FKField != "" {
			fmt.Fprintf(&b, "\t%s.SetRelationLabels(%s)\n", srcVar, optsVar)
			break
		}
	}
	fmt.Fprintf(&b, "\t%s.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {\n", targetVar)
	// More distinct values than the cap → no useful picker; fall back to free text.
	fmt.Fprintf(&b, "\t\tif %s.Overflow(col) {\n\t\t\treturn nil\n\t\t}\n", optsVar)
	fmt.Fprintf(&b, "\t\topts := %s.FilterOptions(col)\n", optsVar)
	b.WriteString("\t\tout := make([]inputs.ComboOption, len(opts))\n")
	b.WriteString("\t\tfor i, o := range opts {\n")
	b.WriteString("\t\t\tout[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}\n")
	b.WriteString("\t\t}\n\t\treturn out\n\t}\n")
	// Fetch when the table's page first shows, not when Build runs: every
	// page is built at startup, and warming every table's options at once
	// drains omni's query budget for the requests a person is waiting on.
	fmt.Fprintf(&b, "\tgo %s.PrefetchWhen(context.Background(), %s.Activated())\n", optsVar, srcVar)
	return b.String()
}

// emitDerivedStatesConstruction builds the WorkflowStateIDs cache backing
// any RefKindDerived clause with union scope (no kinds): one unfiltered fetch
// covers every ticket kind plus template-owned states, and state ids are
// globally unique, so a category or kind predicate resolves on every page. A
// fetch scoped to the dataset's table would miss typed-kind states. It is
// emitted ahead of the binding because the clause Read closes over it. ""
// when the dataset carries no derived clause.
func emitDerivedStatesConstruction(ds models.Dataset, targetVar string) string {
	if !hasDerivedRefs(ds) {
		return ""
	}
	return "\t" + targetVar + "StateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)\n"
}

// emitDerivedStates subscribes the cache's Drain on the target's update
// signal: when the state ids land, the binding refreshes so the exclusion
// applies. Fan-out makes chaining unnecessary — the binding's own Poll
// subscription coexists. "" when the dataset carries no derived clause.
func emitDerivedStates(ds models.Dataset, base, targetVar, bindingVar string) string {
	if !hasDerivedRefs(ds) {
		return ""
	}
	statesVar := targetVar + "StateIDs"
	var b strings.Builder
	fmt.Fprintf(&b, "\t%s.SubscribeUpdate(func() {\n", targetVar)
	fmt.Fprintf(&b, "\t\tif %s.Drain() {\n\t\t\t%s.Refresh()\n\t\t}\n\t})\n", statesVar, bindingVar)
	return b.String()
}

// hasDerivedRefs reports whether any of ds's filter clauses resolves its
// value at runtime from workflow-state ids.
func hasDerivedRefs(ds models.Dataset) bool {
	for _, ref := range ds.Filter {
		if ref.Kind == models.RefKindDerived {
			return true
		}
	}
	return false
}

// emitLockedColumns marks every displayed column whose field is pinned by a
// fixed (constant) filter as NoFilter, so the runtime table hides its funnel
// affordance — the user can't add a redundant, no-op filter over a value the
// query hard-codes (the SQL-view case). Widget-operand clauses are
// user-facing and left filterable; only constant clauses lock a column.
func emitLockedColumns(ds models.Dataset, targetVar string) string {
	locked := map[string]bool{}
	for key, ref := range ds.Filter {
		if ref.Kind == models.RefKindConstant {
			locked[key] = true
		}
	}
	if len(locked) == 0 {
		return ""
	}
	cols := make([]int, 0, len(locked))
	for col, field := range ds.Fields() {
		if field != "" && locked[field] {
			cols = append(cols, col)
		}
	}
	sort.Ints(cols)
	var b strings.Builder
	for _, col := range cols {
		fmt.Fprintf(&b, "\t%s.SetColumnNoFilter(%d, true)\n", targetVar, col)
	}
	return b.String()
}

// columnOptionSpecLiterals renders one `<col>: gqlsource.ColumnOptionSpec{…}`
// per funnel-eligible column, in column order. The set is derived by
// gqlsource.SpecsFromDataset — the single source of truth the designer's preview
// shares — so the generated app and the canvas offer identical funnel options.
func columnOptionSpecLiterals(ds models.Dataset) []string {
	specs := gqlsource.SpecsFromDataset(ds)
	cols := make([]int, 0, len(specs))
	for col := range specs {
		cols = append(cols, col)
	}
	sort.Ints(cols)
	out := make([]string, 0, len(cols))
	for _, col := range cols {
		out = append(out, fmt.Sprintf("%d: %s", col, emitColumnOptionSpec(specs[col])))
	}
	return out
}

// emitColumnOptionSpec renders a gqlsource.ColumnOptionSpec value as a Go literal.
func emitColumnOptionSpec(spec gqlsource.ColumnOptionSpec) string {
	switch spec.Kind {
	case gqlsource.OptionsEnum:
		quoted := make([]string, len(spec.EnumValues))
		for i, v := range spec.EnumValues {
			quoted[i] = strconv.Quote(v)
		}
		return fmt.Sprintf("gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsEnum, EnumValues: []string{%s}}", strings.Join(quoted, ", "))
	case gqlsource.OptionsRelation:
		s := fmt.Sprintf("gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsRelation, Table: %s, Field: %s",
			strconv.Quote(spec.Table), strconv.Quote(spec.Field))
		if spec.Fallback != "" {
			s += ", Fallback: " + strconv.Quote(spec.Fallback)
		}
		if spec.FilterField != "" && spec.FilterValue != "" {
			s += ", FilterField: " + strconv.Quote(spec.FilterField) +
				", FilterValue: " + strconv.Quote(spec.FilterValue)
		}
		if spec.FKTable != "" && spec.FKField != "" {
			s += ", FKTable: " + strconv.Quote(spec.FKTable) +
				", FKField: " + strconv.Quote(spec.FKField)
		}
		return s + "}"
	case gqlsource.OptionsDistinct:
		return fmt.Sprintf("gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: %s, Field: %s}", strconv.Quote(spec.Table), strconv.Quote(spec.Field))
	}
	return "gqlsource.ColumnOptionSpec{}"
}

// emitMutator renders the target's gqlsource.Mutator: an UpdateField closure
// when the table has an editable column (or a dropdown column), an Insert
// closure when it is Insertable. The closure commits by the column's Field,
// not its index, so a column dragged in garnish or at run time still writes
// its own field: <target>WriteFields maps each column Field to the field the
// mutation sets. An index-keyed Update delegates to it for a column that
// declares no Field of its own (the tree then calls UpdateCell by index).
// Delete is intentionally omitted — it is the page's responsibility, wired
// via tree.OnDelete in Wire(). The tree now calls OnDelete before
// Mutator.DeleteRow, so a page that wires OnDelete owns the delete path
// completely.
func emitMutator(ds models.Dataset, base, dsVar, srcVar, targetVar, recv string, insertable, deletable, editable bool) string {
	var b strings.Builder
	// A dropdown column commits its pick too, so a table with no editable
	// column still needs an UpdateField closure when it has dropdown columns.
	wantUpdate := editable || hasDropdownColumns(ds)
	writeVar := targetVar + "WriteFields"
	labelVar := targetVar + "LabelPaths"
	colVar := targetVar + "FieldCols"
	mutVar := targetVar + "Mutator"
	labels := displayPathsFor(ds)
	if wantUpdate {
		// The write field can differ from the displayed field: a relation dropdown
		// shows a dotted label path but commits its FK id. Emit the per-Field
		// write fields so the closure maps the edited column to the field the
		// mutation should set. A column with no Field has no entry and never
		// writes.
		var writes, paths, cols []string
		seen := map[string]bool{}
		for i, c := range ds.Columns {
			if c.Field == "" || seen[c.Field] {
				continue
			}
			seen[c.Field] = true
			w := writeFieldFor(c)
			if w == "" {
				continue
			}
			writes = append(writes, fmt.Sprintf("%s: %s", strconv.Quote(c.Field), strconv.Quote(w)))
			if labels != nil && labels[i] != "" {
				paths = append(paths, fmt.Sprintf("%s: %s", strconv.Quote(c.Field), strconv.Quote(labels[i])))
				cols = append(cols, fmt.Sprintf("%s: %d", strconv.Quote(c.Field), i))
			}
		}
		fmt.Fprintf(&b, "\t%s := map[string]string{%s}\n", writeVar, strings.Join(writes, ", "))
		if labels != nil {
			fmt.Fprintf(&b, "\t%s := map[string]string{%s}\n", labelVar, strings.Join(paths, ", "))
			fmt.Fprintf(&b, "\t%s := map[string]int{%s}\n", colVar, strings.Join(cols, ", "))
		}
	}
	fmt.Fprintf(&b, "\t%s := gqlsource.Mutator{\n", mutVar)
	if wantUpdate {
		b.WriteString("\t\tUpdateByField: func(n *inputs.TreeNode, field, text string) {\n")
		fmt.Fprintf(&b, "\t\t\tf := %s[field]\n", writeVar)
		b.WriteString("\t\t\tif f == \"\" {\n\t\t\t\treturn\n\t\t\t}\n")
		fmt.Fprintf(&b, "\t\t\tid := string(%s.RowKeyOf(n))\n", targetVar)
		// Patch the row before the round-trip, on the UI goroutine: the record is
		// what a rebuilt cell reads, so leaving it stale makes the edit appear to
		// revert. A failed mutation reloads, which is the rollback.
		fmt.Fprintf(&b, "\t\t\tgqlsource.SetRecordValue(n.Record, f, text)\n")
		if labels != nil {
			fmt.Fprintf(&b, "\t\t\tif lp := %s[field]; lp != \"\" {\n", labelVar)
			fmt.Fprintf(&b, "\t\t\t\tgqlsource.SetRecordValue(n.Record, lp, gqlsource.OptionLabel(%sColumnOptions.For(%s[field]), text))\n", base, colVar)
			b.WriteString("\t\t\t}\n")
		}
		b.WriteString("\t\t\tgo func() {\n")
		fmt.Fprintf(&b, "\t\t\t\tif err := %s.Update(context.Background(), id, map[string]any{f: text}); err != nil {\n", srcVar)
		fmt.Fprintf(&b, "\t\t\t\t\t%s.Reload()\n", targetVar)
		b.WriteString("\t\t\t\t}\n\t\t\t}()\n\t\t},\n")
	}
	if insertable {
		b.WriteString("\t\tInsert: func(cells []string, done func(ok bool)) {\n")
		b.WriteString("\t\t\tfields := map[string]any{}\n")
		fmt.Fprintf(&b, "\t\t\tfor i, f := range %s.Fields() {\n", dsVar)
		b.WriteString("\t\t\t\tif i < len(cells) && f != \"\" {\n\t\t\t\t\tfields[f] = cells[i]\n\t\t\t\t}\n\t\t\t}\n")
		b.WriteString("\t\t\tgo func() {\n")
		fmt.Fprintf(&b, "\t\t\t\t_, err := %s.Create(context.Background(), fields)\n", srcVar)
		b.WriteString("\t\t\t\tdone(err == nil)\n\t\t\t}()\n\t\t},\n")
	}
	// Delete is handled by tree.OnDelete (wired in Wire()), not the Mutator.
	b.WriteString("\t}\n")
	if wantUpdate {
		fmt.Fprintf(&b, "\t%s.Update = func(n *inputs.TreeNode, col int, text string) {\n", mutVar)
		fmt.Fprintf(&b, "\t\tif fs := %s.Fields(); col >= 0 && col < len(fs) {\n", dsVar)
		fmt.Fprintf(&b, "\t\t\t%s.UpdateField(n, fs[col], text)\n\t\t}\n\t}\n", mutVar)
	}
	fmt.Fprintf(&b, "\t%s.Mutator = %s\n", targetVar, mutVar)
	return b.String()
}

// emitOperandRead renders the read expression for one create-field operand: a
// constant's literal, or a widget value accessor (<var>.<Accessor>()).
func emitOperandRead(ref models.Ref, wc WireContext) (string, error) {
	switch ref.Kind {
	case models.RefKindConstant, models.RefKindContext:
		return strconv.Quote(ref.Source), nil
	case models.RefKindRecord:
		// An insert nested inside a record scope inherits the scope's row as its
		// foreign key — a new comment's ticketId is the bug the form sits in.
		// Without this the composer could only ever post against a constant.
		if ref.Source == "" {
			return "", fmt.Errorf("record operand names no scope widget")
		}
		return fmt.Sprintf("databinding.RecordIDFor(%s)", scopeVarFor(ref.Source, wc.RootID, wc.RecvVar)), nil
	case models.RefKindWidget:
		typ := ""
		if wc.WidgetType != nil {
			typ = wc.WidgetType(ref.Source)
		}
		if typ == "" {
			return "", fmt.Errorf("references unknown widget %q", ref.Source)
		}
		out := findOutput(wc.Reg, typ, ref.Field)
		if out == nil {
			return "", fmt.Errorf("%s has no bindable output %q", typ, ref.Field)
		}
		return fmt.Sprintf("%s.%s()", catalog.VarName(ref.Source), out.Accessor), nil
	}
	return "", fmt.Errorf("unknown ref kind")
}

// emitAggregateConfig renders the gqlsource.AggregateConfig{…} for a scalar
// dataset. The query field is the list Op's QueryField + "Aggregate".
func emitAggregateConfig(ds models.Dataset) (string, error) {
	lq, ok := ds.Op.(gql.ListQuery)
	if !ok {
		return "", fmt.Errorf("databinding bind: scalar dataset %q has no list Op to derive the aggregate query", ds.Name)
	}
	parts := []string{
		"Endpoint: cfg.ServerURL",
		"APIKey: cfg.DataToken()",
		fmt.Sprintf("Query: %s", strconv.Quote(lq.QueryField()+"Aggregate")),
		"Func: " + emitAggFuncRef(ds.Aggregate.Func),
	}
	if ds.Aggregate.Column != "" {
		parts = append(parts, fmt.Sprintf("Column: %s", strconv.Quote(ds.Aggregate.Column)))
	}
	return "gqlsource.AggregateConfig{" + strings.Join(parts, ", ") + "}", nil
}

func emitAggFuncRef(f models.AggregateFunc) string {
	switch f {
	case models.AggSum:
		return "gqlsource.AggSum"
	case models.AggAvg:
		return "gqlsource.AggAvg"
	default:
		return "gqlsource.AggCount"
	}
}

// collectWidgetIDs returns every widget id a binding references — each
// dataset's Target plus every widget-kind filter operand — sorted and
// deduped. Errors when an id has no known Type (can't emit a FindByID).
func collectWidgetIDs(datasets []models.Dataset, bc BindContext) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	add := func(id string) error {
		if id == "" || seen[id] {
			return nil
		}
		if bc.Reg.Get(bc.NodeType(id)) == nil {
			return fmt.Errorf("databinding bind: widget %q has no known type", id)
		}
		seen[id] = true
		ids = append(ids, id)
		return nil
	}
	for _, ds := range datasets {
		if err := add(ds.Target); err != nil {
			return nil, err
		}
		// A shared static list feeds many widgets (SetSource per target).
		for _, t := range ds.Targets {
			if err := add(t); err != nil {
				return nil, err
			}
		}
		for _, key := range sortedKeys(ds.Filter) {
			// A record operand needs its scope widget declared too, or the emitted
			// RecordIDFor(<var>) names a var the binding never brought into scope.
			// A derived clause's gates are the same: the emitted Read names
			// their vars.
			if ref := ds.Filter[key]; ref.Kind == models.RefKindWidget || ref.Kind == models.RefKindRecord {
				if err := add(ref.Source); err != nil {
					return nil, err
				}
			}
			if ref := ds.Filter[key]; ref.Kind == models.RefKindDerived {
				for _, p := range ref.Derived {
					if err := add(p.Gate); err != nil {
						return nil, err
					}
				}
			}
		}
		if ds.Create != nil {
			for _, key := range sortedKeys(ds.Create.Fields) {
				if ref := ds.Create.Fields[key]; ref.Kind == models.RefKindWidget || ref.Kind == models.RefKindRecord {
					if err := add(ref.Source); err != nil {
						return nil, err
					}
				}
			}
		}
		// A driven series filter names its widgets inside the predicate
		// JSON — declare those vars too, or the emitted resolve closure
		// names a var the binding never brought into scope.
		if ds.Series != nil {
			for _, r := range models.SeriesWidgetRefs(ds.Series.Filter) {
				if err := add(r.Widget); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.Strings(ids)
	return ids, nil
}
