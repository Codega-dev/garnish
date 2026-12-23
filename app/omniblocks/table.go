package omniblocks

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
	"example.com/omni/omnitable"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// tableEmbed renders a generic Dataset-bound table for one omni table. It is
// wired exactly like a designer-generated bindData block: gqlsource source +
// databinding filters + per-column distinct filter options, with the block's
// static filter JSON folded in as constant clauses.
//
// Edit affordances (insert / in-place edit / delete via the dataset's
// generic create/update/delete GraphQL mutations) appear only when
// canPerform(<table>, write) is true.
//
// **invariant:** body is the fence body the embed currently reflects (built
// with, or last committed via commitConfig) — the FenceEmbed contract.
type tableEmbed struct {
	body string
	blk  omnitable.Block
	host editors.FenceEmbedHost
	d    deps

	root *embedWidget
	tree *inputs.Tree
	src  *gqlsource.Source // flat mode only; nil in hierarchy mode
	ds   models.Dataset

	// mut is the source behind the edit affordances (create / update / delete).
	// It is the flat Source in flat mode and the HierarchicalSource in hierarchy
	// mode — both implement the same GraphQL mutation methods, so applyPerms is
	// mode-oblivious.
	mut rowSource

	// parentField is the self-referential FK column in hierarchy mode (the
	// block's `hierarchy:` value), or "" in flat mode. When set and the table
	// is writable, a row's context menu offers "Add child row", which creates a
	// row whose parentField points at the right-clicked row so it nests under
	// it — the generic-table equivalent of the retired requirements embed's
	// "Add child requirement".
	parentField string
	menu        *inputs.Menu

	// insertDefaults are field values stamped onto every new row (root or child)
	// so it lands in the table's scope — e.g. requirements carry the page's
	// component, which the engine does not derive from the parent. Parsed from
	// the block's `insertDefaults:` JSON. User-entered cells win over a default.
	insertDefaults map[string]any

	// cancel stops the previous source's Watch subscription when the
	// binding is rebuilt after a config edit. nil in hierarchy mode (the
	// hierarchical source pages on demand and has no Watch subscription).
	cancel context.CancelFunc

	perms      perms
	permsKnown bool

	// childTitles remembers the "New row N" titles handed out per parent so
	// consecutive "Add child row" clicks stay unique even before a reload
	// brings the saved sibling back into the tree.
	childTitles map[string]map[string]bool
}

// rowSource is the GraphQL mutation surface the table's edit affordances drive.
// Both *gqlsource.Source (flat) and *gqlsource.HierarchicalSource (hierarchy)
// satisfy it, so the mutator wiring is identical in either mode.
type rowSource interface {
	Create(ctx context.Context, fields map[string]any) (string, error)
	Update(ctx context.Context, id string, fields map[string]any) error
	Delete(ctx context.Context, id string) error
}

// validateTableBlock reports why a table block can't render, or "" when it
// can. Columns are required — there is no "guess some columns" default.
// Every name the block contributes to a GraphQL document is checked before a
// source is built, and malformed filter/insertDefaults JSON is reported rather
// than silently ignored.
func validateTableBlock(blk omnitable.Block) string {
	table := strings.TrimSpace(blk.Params["table"])
	if table == "" {
		return `omni-table: query "table" requires a table (table: <name>)`
	}
	if err := gqlsource.ValidateGraphQLName("table", table); err != nil {
		return "omni-table: " + err.Error()
	}
	if len(blk.Columns) == 0 {
		return `omni-table: query "table" requires columns (columns: [a, b, c])`
	}
	for _, col := range blk.Columns {
		if err := validateBlockFieldPath("columns", col); err != nil {
			return "omni-table: " + err.Error()
		}
	}
	if h := strings.TrimSpace(blk.Params["hierarchy"]); h != "" {
		if err := gqlsource.ValidateGraphQLName("hierarchy", h); err != nil {
			return "omni-table: " + err.Error()
		}
	}
	if f := strings.TrimSpace(blk.Params["filter"]); f != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(f), &m); err != nil {
			return "omni-table: filter is not a JSON object: " + err.Error()
		}
		if err := validateFilterNames("filter", m); err != nil {
			return "omni-table: " + err.Error()
		}
	}
	if d := strings.TrimSpace(blk.Params["insertDefaults"]); d != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(d), &m); err != nil {
			return "omni-table: insertDefaults is not a JSON object: " + err.Error()
		}
		for k := range m {
			if err := gqlsource.ValidateGraphQLName("insertDefaults", k); err != nil {
				return "omni-table: " + err.Error()
			}
		}
	}
	return ""
}

// validateBlockFieldPath validates a block field, which may be a dotted
// relation path, segment by segment.
func validateBlockFieldPath(param, path string) error {
	for _, seg := range strings.Split(path, ".") {
		if err := gqlsource.ValidateGraphQLName(param, seg); err != nil {
			return err
		}
	}
	return nil
}

// validateFilterNames checks every key at every nesting depth of a
// JSON-decoded block filter, including combinator and operator names.
func validateFilterNames(param string, m map[string]any) error {
	for k, v := range m {
		if err := gqlsource.ValidateGraphQLName(param, k); err != nil {
			return err
		}
		if err := validateFilterValue(param, v); err != nil {
			return err
		}
	}
	return nil
}

func validateFilterValue(param string, v any) error {
	switch x := v.(type) {
	case map[string]any:
		return validateFilterNames(param, x)
	case []any:
		for _, e := range x {
			if err := validateFilterValue(param, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// newTableEmbed builds the table embed. A block that isn't yet renderable
// (no table/columns, or invalid filter JSON) is NOT a dead error: it renders
// a configurable placeholder that still carries the gear, so the binding can
// be filled in place — the "insert a table, then configure it" flow. Only a
// genuine parse failure (handled upstream in build) becomes an error embed.
func newTableEmbed(blk omnitable.Block, body string, host editors.FenceEmbedHost, d deps) editors.FenceEmbed {
	e := &tableEmbed{body: body, blk: blk, host: host, d: d}
	e.root = newEmbedWidget(nextID("omnitbl")+"-root", e.buildContent())
	e.root.onFrame = e.d.rpc.poll
	// The gear opens the app-installed Configure-data wizard; without one
	// (headless tests) there is no binding editor, so no gear either.
	if ConfigureTableBinding != nil {
		e.root.installGear(e.openConfig)
	}
	if e.configured() {
		e.fetchPerms()
	}
	return e
}

// configured reports whether the block has enough to render a live table.
func (e *tableEmbed) configured() bool { return validateTableBlock(e.blk) == "" }

// buildContent returns the bound tree for a configured block, or a subdued
// placeholder (with the reason) prompting the user to bind it via the gear.
// The placeholder leaves tree/src/ds nil — the methods that touch them guard
// for it.
func (e *tableEmbed) buildContent() core.Widget {
	if e.configured() {
		return e.buildTree()
	}
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	e.tree, e.src, e.ds, e.mut, e.parentField = nil, nil, models.Dataset{}, nil, ""
	lbl := inputs.NewLabel(nextID("omnitbl-ph"),
		"Unconfigured table — click the gear to choose a table and columns.\n"+validateTableBlock(e.blk))
	lbl.SetTextColor(theme.Active().Tokens.OnSurfaceVariant)
	return lbl
}

// buildTree constructs the tree + source + binding for the current block
// config (assumed pre-validated) and records them on the embed. Any previous
// source's Watch subscription is cancelled first.
//
// The block's optional `hierarchy: <parentField>` key selects hierarchy mode:
// rows nest under the row named by <parentField> (a self-referential FK) and
// the tree shows the expand/collapse affordance. Without it the tree is flat,
// exactly as before. Both modes keep the Configure-data gear, the block's
// static filter, and the canPerform-gated edit affordances.
func (e *tableEmbed) buildTree() *inputs.Tree {
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	table := strings.TrimSpace(e.blk.Params["table"])
	var filter map[string]any
	if f := strings.TrimSpace(e.blk.Params["filter"]); f != "" {
		_ = json.Unmarshal([]byte(f), &filter)
	}
	e.insertDefaults = nil
	e.childTitles = nil
	if d := strings.TrimSpace(e.blk.Params["insertDefaults"]); d != "" {
		_ = json.Unmarshal([]byte(d), &e.insertDefaults)
	}

	id := nextID("omnitbl")
	tree := inputs.NewTree(id)
	tree.FlatHeader = true
	cols := make([]inputs.TreeColumn, len(e.blk.Columns))
	for i, f := range e.blk.Columns {
		cols[i] = inputs.TreeColumn{Title: f, Resizable: true, Sortable: true}
	}
	tree.SetColumns(cols)

	// ds carries the table + column→field mapping. It backs the flat source and,
	// in either mode, the mutator's positional cell→field mapping.
	colBindings := make([]models.ColumnBinding, len(e.blk.Columns))
	for i, f := range e.blk.Columns {
		colBindings[i] = models.ColumnBinding{Field: f}
	}
	ds := models.Dataset{
		Name:    id,
		Target:  id,
		Op:      ops.TableQuery{Field: table},
		Columns: colBindings,
	}

	if parentField := strings.TrimSpace(e.blk.Params["hierarchy"]); parentField != "" {
		return e.bindHierarchical(tree, table, filter, ds, parentField)
	}
	return e.bindFlat(tree, table, filter, ds)
}

// requirementsMut returns the mci-backed row source for a requirements block
// and nil for every other table. Reads stay on the GraphQL source; only edits
// are redirected to mci.
func (e *tableEmbed) requirementsMut(table, parentField string) rowSource {
	if table != "requirements" {
		return nil
	}
	titleField := "title"
	if !slices.Contains(e.blk.Columns, titleField) && len(e.blk.Columns) > 0 {
		titleField = e.blk.Columns[0]
	}
	return newRequirementsSource(e.d.plugin, stringValue(e.insertDefaults["component"]), parentField, titleField)
}

// bindHierarchical wires the tree to a self-referential HierarchicalSource
// (eager: one query pulls the filtered scope and the tree is assembled in
// memory, so HasKids is exact). The block's static filter becomes the source's
// BaseFilter — applied to every fetch — which is how the requirements table
// scopes to a component's ancestor prefixes. Interactive per-column filter
// funnels are a flat-table feature (a hierarchical source has no live SetFilter
// and column-filtering a tree would orphan children), so they stay off here —
// no dead controls.
func (e *tableEmbed) bindHierarchical(tree *inputs.Tree, table string, filter map[string]any, ds models.Dataset, parentField string) *inputs.Tree {
	tree.SuppressHierarchy = false

	hsrc := gqlsource.NewHierarchical(gqlsource.HierarchyConfig{
		Endpoint:    e.d.endpoint,
		APIKey:      e.d.apiKeyFn(),
		Query:       table,
		Fields:      gqlsource.FieldsFromColumns(tree.Columns(), ds.Fields()),
		ParentField: parentField,
		BaseFilter:  filter,
	})
	hsrc.SetAPIKeyFn(e.d.apiKeyFn)
	tree.SetSource(hsrc) // kicks the initial root-page fetch; Tree.Update pumps Poll
	tree.SubscribeReload(hsrc.Reload)
	if !tree.Designer.InDesigner {
		tree.SetSavedFilters(savedfilters.ForTree(e.filterSettings(), omniblocksScope(table)))
	}

	e.tree, e.src, e.ds, e.mut, e.parentField = tree, nil, ds, hsrc, parentField
	if mut := e.requirementsMut(table, parentField); mut != nil {
		e.mut = mut
	}
	return tree
}

// bindFlat wires the tree to a flat Dataset-bound Source — the original
// data-connect table: gqlsource source + databinding filters + per-column
// distinct filter options, with the block's static filter folded in as
// constant clauses.
func (e *tableEmbed) bindFlat(tree *inputs.Tree, table string, filter map[string]any, ds models.Dataset) *inputs.Tree {
	tree.SuppressHierarchy = true
	tree.ShowSort = true
	tree.ShowFilter = true

	src := gqlsource.NewFromDataset(e.d.endpoint, e.d.apiKeyFn(), ds,
		gqlsource.FieldsFromColumns(tree.Columns(), ds.Fields()))
	src.SetAPIKeyFn(e.d.apiKeyFn)
	if e.d.authFail != nil {
		src.SetAuthFailFn(e.d.authFail)
	}
	tree.SetSource(src)
	if !tree.Designer.InDesigner {
		tree.SetSavedFilters(savedfilters.ForTree(e.filterSettings(), omniblocksScope(table)))
	}

	// Filter bindings: one constant clause per key of the block's static
	// filter. The tree's own column filters and sort need none: the tree
	// hands them to src (an inputs.FilteringSource / SortingSource), which
	// ANDs them with these clauses over the whole table.
	var fbs []databinding.FilterBinding
	for k, v := range filter {
		fbs = append(fbs, databinding.FilterBinding{Key: k, Const: v, OnEmpty: databinding.DropClause})
	}
	binding := databinding.Bind(databinding.Config{Source: src, Filters: fbs})
	tree.SubscribeReload(binding.Refresh)
	tree.SubscribeUpdate(binding.Poll)

	specs := map[int]gqlsource.ColumnOptionSpec{}
	for i, f := range e.blk.Columns {
		specs[i] = gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: table, Field: f}
	}
	colOpts := gqlsource.NewColumnOptions(e.d.endpoint, e.d.apiKeyFn(), nil, specs)
	tree.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		if colOpts.Overflow(col) {
			return nil
		}
		opts := colOpts.For(col)
		out := make([]inputs.ComboOption, len(opts))
		for i, o := range opts {
			out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}
		}
		return out
	}
	go colOpts.Prefetch(context.Background())

	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	tree.OnAppear = func() { src.Activate() }
	go src.Watch(ctx)
	// Embeds inside an editor don't reliably receive OnAppear (it is fired by
	// StackedWidget page switches), so activate the source immediately too.
	src.Activate()

	e.tree, e.src, e.ds, e.mut, e.parentField = tree, src, ds, src, ""
	if mut := e.requirementsMut(table, ""); mut != nil {
		e.mut = mut
	}
	return tree
}

// filterSettings is the saved-filter store's view of the embed's server
// plumbing: the endpoint plus the current token. ForTree re-reads the
// token per request, so a re-auth picks up without rebinding the table.
func (e *tableEmbed) filterSettings() appsettings.Settings {
	return appsettings.Settings{ServerURL: e.d.endpoint, APIKey: e.d.apiKeyFn()}
}

// omniblocksScope is the SavedTreeFilters scope_key for a table block:
// the omni table it renders. Two blocks over the same table share one
// filter set — the filters name that table's columns, so they apply
// wherever those columns render.
func omniblocksScope(table string) string {
	return "omniblocks/" + table
}

// rebind rebuilds the tree for an edited block config and swaps it into the
// (stable) root widget, then re-resolves permissions — the table name may
// have changed.
func (e *tableEmbed) rebind() {
	e.permsKnown = false
	e.root.swapContent(e.buildContent())
	if e.configured() {
		e.fetchPerms()
	}
}

func (e *tableEmbed) fetchPerms() {
	table := strings.TrimSpace(e.blk.Params["table"])
	go func() {
		p := fetchPerms(context.Background(), e.d.exec, table)
		e.d.rpc.enqueue(func() { e.applyPerms(p) })
	}()
}

// --- FenceEmbed ------------------------------------------------------------

func (e *tableEmbed) Kind() string                       { return omnitable.Fence }
func (e *tableEmbed) Body() string                       { return e.body }
func (e *tableEmbed) Widget() core.Widget                { return e.root }
func (e *tableEmbed) Paint(canvas.Surface, render.Point) {}

// Measure reports the tree's natural size, floored at a header plus a few
// rows so a still-loading embed doesn't collapse to a sliver (row and header
// heights come from the tree's own metrics).
func (e *tableEmbed) Measure() render.Size {
	if e.tree == nil { // unconfigured: size the placeholder label
		return e.root.content.Measure(render.Constraints{})
	}
	sz := e.tree.Measure(render.Constraints{})
	if min := e.tree.HeaderHeightPx() + 3*e.tree.RowHeightPx(); sz.H < min {
		sz.H = min
	}
	return sz
}

// --- editing ----------------------------------------------------------------

// applyPerms turns on the edit affordances when the table is writable. The
// mutator mirrors the designer-generated bindData mutator: create/update/
// delete through the source's generic GraphQL mutations, row ids resolved
// via the tree's RowKeyOf. It runs through e.mut, so it is identical in flat
// and hierarchy mode.
//
// The pinned "+ row" inserts a root-level row (no parentField). In hierarchy
// mode a row's context menu additionally offers "Add child row", which creates
// a row parented to the right-clicked row so it nests under it (see rowMenu).
func (e *tableEmbed) applyPerms(p perms) {
	e.perms, e.permsKnown = p, true
	if !p.write || e.tree == nil || e.mut == nil {
		return
	}
	tree, mut, ds := e.tree, e.mut, e.ds
	// The permission flags arrive from a background fetch with no input that
	// frame, and the add-row / delete affordances they unlock are built on the
	// tree's next Measure: mark it, or an idle window never lays it out.
	defer tree.Repaint()
	// A declared column is editable only with an Editor: every column that
	// maps to a field edits as text — except on a requirements block, where
	// mci computes origin and coverageState and only title is a person's to
	// edit.
	table := strings.TrimSpace(e.blk.Params["table"])
	cols := tree.Columns()
	for i, f := range ds.Fields() {
		if i < len(cols) && f != "" {
			if table == "requirements" && f != "title" {
				continue
			}
			cols[i].Editor = inputs.CellEditor{Kind: inputs.EditText}
		}
	}
	tree.SetColumns(cols)
	tree.Insertable = true
	tree.Deletable = true
	if e.parentField != "" {
		tree.SubscribeDesignerRowMenu(func(ev inputs.DesignerRowMenuEvent) { e.rowMenu(ev.Index, ev.Pos) })
	}
	// The tree commits by Field, the index path writes through the same commit.
	commit := func(n *inputs.TreeNode, f, text string) {
		if f == "" {
			return
		}
		id := string(tree.RowKeyOf(n))
		if id == "" {
			return
		}
		go func() {
			if err := mut.Update(context.Background(), id, map[string]any{f: text}); err != nil {
				log.Printf("omniblocks: update row: %v", err)
				e.d.rpc.enqueue(func() { tree.Reload() })
			}
		}()
	}
	tree.Mutator = gqlsource.Mutator{
		Update: func(n *inputs.TreeNode, col int, text string) {
			if col >= 0 && col < len(ds.Fields()) {
				commit(n, ds.Fields()[col], text)
			}
		},
		UpdateByField: func(n *inputs.TreeNode, field, text string) {
			if slices.Contains(ds.Fields(), field) {
				commit(n, field, text)
			}
		},
		Insert: func(cells []string, done func(ok bool)) {
			fields := map[string]any{}
			for i, f := range ds.Fields() {
				if i < len(cells) && f != "" {
					fields[f] = cells[i]
				}
			}
			e.applyInsertDefaults(fields)
			go func() {
				_, err := mut.Create(context.Background(), fields)
				if err != nil {
					log.Printf("omniblocks: insert row: %v", err)
					e.d.rpc.enqueue(func() { tree.Reload() })
				}
				done(err == nil)
			}()
		},
		Delete: func(n *inputs.TreeNode) {
			id := string(tree.RowKeyOf(n))
			if id == "" {
				return
			}
			go func() {
				if err := mut.Delete(context.Background(), id); err != nil {
					e.d.rpc.enqueue(func() { tree.NotifyDeleteError(err.Error()) })
				}
			}()
		},
	}
}

// applyInsertDefaults stamps the block's insertDefaults onto a new row's
// fields, without overwriting a value the user actually entered.
func (e *tableEmbed) applyInsertDefaults(fields map[string]any) {
	for k, v := range e.insertDefaults {
		if _, ok := fields[k]; !ok {
			fields[k] = v
		}
	}
}

// rowMenu is the hierarchy-mode row context menu (wired only when the table is
// writable). It offers "Add child row", which creates a row parented to the
// right-clicked row so it nests under it. idx indexes the tree's visible rows.
func (e *tableEmbed) rowMenu(idx int, pos render.Point) {
	if e.tree == nil || e.parentField == "" {
		return
	}
	vis := e.tree.VisibleNodes()
	if idx < 0 || idx >= len(vis) {
		return
	}
	parentKey := string(e.tree.RowKeyOf(vis[idx]))
	if parentKey == "" {
		return
	}
	items := []menus.MenuItem{{
		Label:    "Add child row",
		IconName: theme.IconAdd,
		OnClick:  func() { e.insertChild(parentKey) },
	}}
	e.menu = inputs.NewMenu(e.tree.ID()+"-ctx", items)
	e.menu.SetParent(e.root)
	e.menu.Show(pos)
}

// insertChild creates a row parented to parentKey. The new row carries the
// block's insertDefaults (so it stays in scope — e.g. the page's component)
// plus a placeholder in the first column; the cell is editable, so the user
// renames it in place. The placeholder is unique among the parent's siblings
// ("New row", "New row 2", ...), since mci's insert deduplicates identical
// text under one parent. On success the tree reloads and the child pages in
// under its parent.
func (e *tableEmbed) insertChild(parentKey string) {
	mut := e.mut
	if mut == nil || e.parentField == "" {
		return
	}
	fields := map[string]any{}
	e.applyInsertDefaults(fields)
	fields[e.parentField] = parentKey
	if f := e.ds.Fields(); len(f) > 0 && f[0] != "" {
		title := e.nextChildTitle(parentKey)
		e.reserveChildTitle(parentKey, title)
		fields[f[0]] = title
	}
	tree := e.tree
	go func() {
		if _, err := mut.Create(context.Background(), fields); err != nil {
			log.Printf("omniblocks: add child row: %v", err)
			e.d.rpc.enqueue(func() { tree.Reload() })
			return
		}
		e.d.rpc.enqueue(func() { tree.Reload() })
	}()
}

// nextChildTitle picks the first title among "New row", "New row 2", ... that
// no loaded sibling of parentKey and no title already handed out uses.
func (e *tableEmbed) nextChildTitle(parentKey string) string {
	used := map[string]bool{}
	e.collectChildTitles(parentKey, used)
	for title := range e.childTitles[parentKey] {
		used[title] = true
	}
	title := "New row"
	for n := 2; used[title]; n++ {
		title = fmt.Sprintf("New row %d", n)
	}
	return title
}

func (e *tableEmbed) reserveChildTitle(parentKey, title string) {
	if e.childTitles == nil {
		e.childTitles = map[string]map[string]bool{}
	}
	if e.childTitles[parentKey] == nil {
		e.childTitles[parentKey] = map[string]bool{}
	}
	e.childTitles[parentKey][title] = true
}

// collectChildTitles gathers the titles of parentKey's loaded children — both
// from the parent node's children and from any row whose parent field points at
// parentKey.
func (e *tableEmbed) collectChildTitles(parentKey string, used map[string]bool) {
	if e.tree == nil {
		return
	}
	add := func(n *inputs.TreeNode) {
		if n == nil {
			return
		}
		if n.Label != "" {
			used[n.Label] = true
		}
		if t := stringValue(n.Record["title"]); t != "" {
			used[t] = true
		}
		if t := stringValue(e.tree.CellRawValue(n, 0)); t != "" {
			used[t] = true
		}
	}
	var walk func(n *inputs.TreeNode)
	walk = func(n *inputs.TreeNode) {
		if n == nil {
			return
		}
		if e.parentField != "" && stringValue(n.Record[e.parentField]) == parentKey {
			add(n)
		}
		if string(e.tree.RowKeyOf(n)) == parentKey {
			for _, child := range n.Children {
				add(child)
			}
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(e.tree.Root())
	for _, n := range e.tree.VisibleNodes() {
		walk(n)
	}
}
