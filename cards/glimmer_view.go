package cards

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/review"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// GlimmerView renders a plugin-served view doc as a live widget: layout via
// Materialize (no designer chrome, so it reads exactly as designed), list
// datasets bound through gqlsource like generated bindData, record scopes
// attached with a generic field Apply, series bound to charts with an
// optional goal line, and wires resolved to scope commands. It is the
// shared host for plugin views on the tickets page (descriptor bottom
// views) and the plugins page (config/status docs).
//
// v1 limits, each degrading rather than failing: datasets target Tree
// widgets with no filters; record fields fill Label / TextInput / Editor /
// ComboBox (relation option lists and transition pickers stay compiled —
// the field still shows the raw value), while value functions feed Label /
// TextInput / Editor only; series bind charts with an optional goal line;
// funnels bind charts to the ticket funnel; wires install only
// Button/Clicked, Card/Clicked, and Tree/RowClicked + Tree/Activated.
// Anything else in the doc renders; its live half is skipped.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear every scope —
// the host clears the hidden view whenever it shows another.
// **invariant:** an unknown command, sender, or signal is a no-op — a doc
// can name anything without breaking the tree.
type GlimmerView struct {
	*core.BaseWidget

	reg   *catalog.Registry
	scope *views.Scope
	doc   *views.Doc

	scopes []core.Widget
	polls  []func()
	cancel context.CancelFunc

	// seriesByScope indexes the doc's chart bindings by the record scope
	// whose row drives them, so each arriving row rebinds its charts.
	// Const-only series (no scope) bind once at SetViewDoc time.
	seriesByScope map[string][]boundSeries
	// seriesFlat retains the unscoped chart bindings, repainted by Refresh
	// and by driven-filter subscriptions - they have no row push to ride.
	seriesFlat []boundSeries

	// live stages one interactive widget per LiveWidget node per scope
	// row, rebuilt when the row's component changes. Reset on teardown
	// beside scopes; the apply closure refreshes its own scope's hosts
	// after reselect, so a variant remount stages into fresh hosts.
	live []boundLive

	// evidence stages one finding per staged node per scope row, rebuilt
	// when the row id changes. Reset on teardown beside live; the apply
	// closure refreshes its own scope's hosts the same way.
	evidence []boundEvidence

	// reloads force-refetches every fetching record scope on Refresh/Reload
	// so a write outside the view (a ticket transition) pulls the row the
	// server now holds. Built with the scope bindings, cleared on teardown.
	reloads []func()

	// details holds every TicketDetails part the mounted doc declares
	// (a view file places the default ticket view with
	// NewTicketDetails("details")). The host's own SetRow/SetRecordID
	// calls drive them exactly as they drive the compiled default
	// panel, so a file that places the part shows the selected ticket
	// where it declared it. Reset on teardown beside details' siblings.
	details []*TicketDetails

	// variants holds per-state view docs when the view mounts a served
	// kind spec (see SetViewSpec): normalized state name to doc. Nil in
	// single-doc mode, where every row renders the same doc. defDoc is
	// the default for states with no entry; mounted is the doc on screen.
	// lastRow/lastID retain the latest row so a remount re-pushes it and
	// Refresh can refetch it after an out-of-band write. mounting guards
	// reselect across a remount: binding the fresh scopes applies a blank
	// row once (clearing designer text), and that blank must not reselect
	// mid-mount — the mounter pushes the real row right after.
	variants map[string]*views.Doc
	defDoc   *views.Doc
	mounted  *views.Doc
	lastRow  map[string]any
	lastID   string
	mounting bool

	// notice is the persistent result line proxied commands report
	// through. It survives SetViewDoc — teardown clears content, never
	// the notice.
	notice *inputs.Label
	// noteState is the honest empty state Build declares: it shows when
	// no doc is mounted, and a mounted doc replaces it with content.
	noteState *inputs.EmptyState
	// content is the Container Build declares for the materialized doc:
	// mount fills it with SetContent, teardown empties it.
	content *inputs.Container
}

var _ tickets.View = (*GlimmerView)(nil)

// NewGlimmerView constructs an empty view: no doc, no bindings, placeholder
// text. Mount content with SetViewDoc.
func NewGlimmerView(id string) *GlimmerView {
	if id == "" {
		id = "glimmer-view"
	}
	v := &GlimmerView{BaseWidget: core.NewBaseWidget(id)}
	// The view is an action scope root (see views.Scope): children must
	// parent to the outer widget so registry walks from a wire sender
	// reach the bound handlers and the seal.
	v.SetSelf(v)
	v.Hints.StretchH, v.Hints.StretchV = 1, 1
	v.Build()
	v.notice, _ = core.FindByID(v, id+"-notice").(*inputs.Label)
	v.noteState, _ = core.FindByID(v, id+"-note").(*inputs.EmptyState)
	v.content, _ = core.FindByID(v, id+".content").(*inputs.Container)
	// An empty host renders its placeholder note (same as mount(nil)), so a
	// freshly-dropped GlimmerView measures non-zero: its palette ghost,
	// inline preview, and dropped node all render instead of blank.
	v.note("No view.")
	// The placeholder note is also the view's size floor. Measure it once so
	// the EmptyState publishes its intrinsic minimum, then declare that as the
	// view's own minimum on both axes: the note's icon and title need that
	// much room, and a host laying the view out smaller would squeeze them
	// past the view's bounds. The clipping conformance rule raises a hostile
	// rect to a widget's declared minimum, so this is what keeps the empty
	// state inside the view at every size.
	v.noteState.Measure(render.Constraints{})
	nm := v.noteState.Base().Hints.Min
	if nm.H > v.Hints.Min.H {
		v.Hints.Min.H = nm.H
	}
	if nm.W > v.Hints.Min.W {
		v.Hints.Min.W = nm.W
	}
	v.OnUpdate = v.poll
	return v
}

// FitContent has the view measure as large as the screen in it, for a host that
// gives it the height it asks for, such as a dialog. Without it the view asks only
// for the room of its placeholder, and fills what its host has.
func (v *GlimmerView) FitContent() { v.content.SetLayout(layout.NewVerticalLayout(0)) }

// SetNotice shows one human line from a proxied command result, or clears
// it on empty. The notice persists across SetViewDoc calls.
func (v *GlimmerView) SetNotice(msg string) {
	if v.notice == nil {
		return
	}
	v.notice.SetText(msg)
	v.notice.Base().SetVisible(strings.TrimSpace(msg) != "")
}

// SetViewDoc replaces the view's content with doc rendered through reg and
// bound under scope. A nil doc clears to the placeholder. Previous sources
// are unwatched and the content Container's content is replaced.
func (v *GlimmerView) SetViewDoc(doc *views.Doc, reg *catalog.Registry, scope *views.Scope) {
	v.variants = nil
	v.defDoc = nil
	v.mount(doc, reg, scope)
}

// SetViewSpec mounts a served kind spec: the default doc now, per-state
// variant docs as rows arrive (see reselect). The host mounts once per
// kind and drives rows through SetRow/SetRecordID; state switches remount
// internally without host involvement.
func (v *GlimmerView) SetViewSpec(spec tickets.Spec, reg *catalog.Registry, scope *views.Scope) {
	v.variants = spec.StateDocs
	v.defDoc = spec.Doc
	v.mount(spec.Doc, reg, scope)
}

// mount replaces the view's content with doc, rebound from scratch.
// Previous sources are unwatched and the content Container's content is
// replaced, except the persistent notice.
func (v *GlimmerView) mount(doc *views.Doc, reg *catalog.Registry, scope *views.Scope) {
	v.teardown()
	v.doc, v.reg, v.scope = doc, reg, scope
	v.mounted = doc
	if doc == nil || reg == nil {
		v.note("No view.")
		return
	}
	ensureTicketDetailsConstructible(reg, doc.Root)
	root := Materialize(reg, &models.Document{Root: doc.Root})
	if root == nil {
		v.note("This view names no known widget.")
		return
	}
	v.details = findTicketDetails(root)
	v.noteState.Base().SetVisible(false)
	v.content.Base().SetVisible(true)
	v.content.SetContent(root)
	cfg := appsettings.Load()
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	for _, ds := range doc.Datasets {
		v.bindDataset(ctx, cfg, ds)
	}
	for _, rec := range doc.Records {
		v.bindRecord(cfg, rec)
	}
	for _, s := range doc.Series {
		v.bindSeries(cfg, s)
	}
	for _, f := range doc.Funnels {
		v.bindFunnel(cfg, f)
	}
	for _, w := range doc.Wires {
		v.installWire(w)
	}
}

// SetRow pushes a row the caller already holds into every record scope, or
// clears them on nil. No query. The row's state reselects the variant doc
// in variant mode.
func (v *GlimmerView) SetRow(row map[string]any) {
	v.lastRow = row
	if row == nil {
		v.lastID = ""
	} else if id, _ := row["id"].(string); id != "" {
		v.lastID = id
	}
	v.pushRow(row)
	v.reselect(row)
}

// pushRow drives row into every record scope without touching the
// retained row or the mounted variant — the remount path's re-push.
func (v *GlimmerView) pushRow(row map[string]any) {
	for _, s := range v.scopes {
		databinding.SetRecordRow(s, row)
	}
	for _, td := range v.details {
		td.SetRow(row)
	}
}

// SetRecordID points every fetching record scope at id, or clears every
// scope on empty. The arriving row reselects the variant doc in variant
// mode; clearing resets to the default doc.
func (v *GlimmerView) SetRecordID(id string) {
	v.lastID = id
	if id == "" {
		v.lastRow = nil
	}
	for _, td := range v.details {
		td.SetRecordID(id)
	}
	for _, s := range v.scopes {
		if id == "" {
			databinding.SetRecordRow(s, nil)
			continue
		}
		databinding.SetRecordID(s, id)
	}
	if id == "" {
		v.reselect(nil)
	}
}

// Refresh re-drives the view after an out-of-band write (a proxied view
// command): fetching scopes refetch the row, whose arrival reselects the
// variant; a push-only view reselects from the retained row. Unscoped
// charts repaint too - a driven filter reads live widgets, so a widget
// write without a row push must still move them.
func (v *GlimmerView) Refresh() {
	if v.lastID != "" {
		v.SetRecordID(v.lastID)
		return
	}
	v.reselect(v.lastRow)
	for _, b := range v.seriesFlat {
		v.paintSeries(b, nil)
	}
}

// ReloadRecords force-refetches every fetching record scope and clears the
// staged-node row guard, so the rows the server now holds rebuild the staged
// blocks even though their ids are unchanged. It is what a ticket action
// calls after a transition so the state line and the block follow the new
// state.
func (v *GlimmerView) ReloadRecords() {
	for i := range v.evidence {
		v.evidence[i].staged = ""
	}
	for _, reload := range v.reloads {
		if reload != nil {
			reload()
		}
	}
}

// reselect remounts the variant doc matching row's workflow state and
// pushes the row into the fresh scopes. Same-doc rows only update the
// retained row — repeat selections never rebuild a live tree. A nil row
// (or a state with no variant) mounts the default doc.
func (v *GlimmerView) reselect(row map[string]any) {
	if v.mounting {
		return
	}
	v.lastRow = row
	if v.variants == nil {
		return
	}
	doc := v.defDoc
	if key := tickets.NormalizeState(row); key != "" {
		if d, hit := v.variants[key]; hit && d != nil {
			doc = d
		}
	}
	if doc == v.mounted {
		return
	}
	reg, scope := v.reg, v.scope
	v.mounting = true
	v.mount(doc, reg, scope)
	v.mounting = false
	if row != nil {
		v.pushRow(row)
	}
}

func (v *GlimmerView) poll() {
	for _, p := range v.polls {
		p()
	}
}

func (v *GlimmerView) teardown() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.scopes = nil
	v.polls = nil
	v.seriesByScope = nil
	v.seriesFlat = nil
	v.live = nil
	v.evidence = nil
	v.reloads = nil
	v.details = nil
	v.content.SetContent(nil)
}

func (v *GlimmerView) note(msg string) {
	v.noteState.SetTitle(msg)
	v.noteState.Base().SetVisible(true)
	v.content.Base().SetVisible(false)
}

// ensureTicketDetailsConstructible makes a TicketDetails node in doc
// materialize the real cards.TicketDetails: the parse registry's staged
// entry (Qualifier "views") names a spelling, not a constructor, so a
// registry carrying only that entry (or none) would drop the node. When
// the doc declares the part and the registry cannot construct it under
// the cards key, register the constructible entry — Materialize then
// builds the part in place, between the siblings the file declared
// around it.
func ensureTicketDetailsConstructible(reg *catalog.Registry, root models.NodeJSON) {
	if reg == nil || !docDeclaresTicketDetails(root) {
		return
	}
	if entry := reg.Get(views.TicketDetailsType); entry != nil && entry.ConstructKey() == "*cards.TicketDetails" {
		return
	}
	reg.Register(&catalog.Entry{
		Type:            views.TicketDetailsType,
		Constructor:     "NewTicketDetails",
		Qualifier:       "cards",
		AcceptsChildren: false,
	})
}

func docDeclaresTicketDetails(n models.NodeJSON) bool {
	if n.Type == views.TicketDetailsType {
		return true
	}
	for i := range n.Children {
		if docDeclaresTicketDetails(n.Children[i]) {
			return true
		}
	}
	return false
}

// findTicketDetails collects the TicketDetails parts a mounted tree
// built, in tree order, so the view can drive each from its own
// SetRow/SetRecordID.
func findTicketDetails(w core.Widget) []*TicketDetails {
	var out []*TicketDetails
	var walk func(x core.Widget)
	walk = func(x core.Widget) {
		if x == nil {
			return
		}
		if td, ok := x.(*TicketDetails); ok {
			out = append(out, td)
			return
		}
		for _, ch := range x.Children() {
			walk(ch)
		}
	}
	walk(w)
	return out
}

// bindDataset drives the doc's target Tree from a table query, mirroring
// generated bindData: source + binding + reload/update pumps + watch.
func (v *GlimmerView) bindDataset(ctx context.Context, cfg appsettings.Settings, ds views.DocDataset) {
	if ds.Target == "" || ds.Table == "" {
		return
	}
	tree, ok := core.FindByID(v, ds.Target).(*inputs.Tree)
	if !ok || tree == nil {
		return
	}
	if len(tree.Columns()) == 0 && len(ds.Columns) > 0 {
		cols := make([]inputs.TreeColumn, len(ds.Columns))
		for i, c := range ds.Columns {
			cols[i] = inputs.TreeColumn{Title: c}
		}
		tree.SetColumns(cols)
	}
	model := models.Dataset{
		Name:   ds.Name,
		Target: ds.Target,
		Op:     ops.TableQuery{Field: ds.Table},
	}
	for _, c := range ds.Columns {
		model.Columns = append(model.Columns, models.ColumnBinding{Field: c})
	}
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), model, gqlsource.FieldsFromNames(ds.Columns))
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)
	tree.SetSource(src)
	binding := databinding.Bind(databinding.Config{Source: src})
	tree.SubscribeReload(binding.Refresh)
	v.polls = append(v.polls, binding.Poll)
	src.Activate()
	go src.Watch(ctx)
}

// boundLive is one LiveWidget staging host: the container to fill, the
// record column naming the component path, the scope that owns it, and
// the component currently staged (so repeat rows never rebuild a live
// widget that already shows the right one).
type boundLive struct {
	scope  string
	host   *inputs.Container
	column string
	staged string
}

// resolveLiveComponent maps a component path to its catalog widget name.
// A variable so tests stage without linking every widget package.
var resolveLiveComponent = review.ComponentWidget

// constructLiveWidget builds one catalog-default widget instance. A
// variable so tests observe staging without constructing real widgets; a
// panicking constructor degrades to a failed build, never a dead view.
var constructLiveWidget = func(reg *catalog.Registry, id, name string) (w core.Widget, ok bool) {
	defer func() {
		_ = recover()
	}()
	if reg == nil {
		return nil, false
	}
	entry := reg.Get(name)
	if entry == nil {
		return nil, false
	}
	w = sourcetrip.Construct(entry.ConstructKey(), id, reg.DefaultProps(name))
	return w, w != nil
}

// bindRecord attaches a record scope to the doc's target container with a
// generic field Apply. An empty Table is push-only: no source, the host
// drives rows through SetRow.
func (v *GlimmerView) bindRecord(cfg appsettings.Settings, rec views.DocRecord) {
	if rec.Target == "" || len(rec.Fields) == 0 {
		return
	}
	scope := core.FindByID(v, rec.Target)
	if scope == nil {
		return
	}
	v.bindLive(rec.Target)
	v.bindEvidence(rec.Target)
	fields := append([]views.DocField(nil), rec.Fields...)
	apply := func(row map[string]any) {
		for _, f := range fields {
			applyRecordField(v, f, row)
		}
		v.applySeries(rec.Target, row)
		v.reselect(row)
		v.updateLive(rec.Target, row)
		v.updateEvidence(rec.Target, row)
	}
	if rec.Table == "" {
		databinding.AttachRecord(scope, databinding.BindRecord(databinding.RecordConfig{Apply: apply}))
	} else {
		columns := make([]string, 0, len(fields))
		seen := map[string]bool{}
		addColumn := func(col string) {
			if col == "" || seen[col] {
				return
			}
			seen[col] = true
			columns = append(columns, col)
		}
		for _, f := range fields {
			addColumn(f.Column)
			addColumn(f.Display)
			if f.Func != nil {
				for _, arg := range f.Func.Args {
					addColumn(arg)
				}
			}
		}
		// Series row knobs ride the projection exactly like bound
		// columns, so a chart never reads a column the query didn't
		// fetch.
		if v.doc != nil {
			for _, s := range v.doc.Series {
				if s.Scope != rec.Target {
					continue
				}
				addColumn(s.FilterFrom)
				addColumn(s.GoalFrom)
				addColumn(s.TitleFrom)
				addColumn(s.SpanFrom)
			}
		}
		// Live-widget component columns ride the projection exactly like
		// bound columns, so a staged widget never reads a column the
		// query didn't fetch.
		for _, col := range views.LiveWidgetColumns(v.doc, rec.Target) {
			addColumn(col)
		}
		// Evidence merge keys ride the projection the same way, so a
		// staged finding never reads a column the query didn't fetch.
		for _, col := range views.EvidenceColumns(v.doc, rec.Target) {
			addColumn(col)
		}
		// The pair's component column rides along too, so the before
		// side resolves without a second query.
		for _, col := range views.BeforeAfterColumns(v.doc, rec.Target) {
			addColumn(col)
		}
		src := gqlsource.NewRecord(gqlsource.RecordConfig{
			Endpoint: cfg.ServerURL,
			APIKey:   cfg.DataToken(),
			Query:    rec.Table,
			Fields:   columns,
		})
		src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
		v.polls = append(v.polls, src.Poll)
		v.reloads = append(v.reloads, src.Reload)
		databinding.AttachRecord(scope, databinding.BindRecord(databinding.RecordConfig{Source: src, Apply: apply}))
	}
	v.scopes = append(v.scopes, scope)
	apply(nil)
}

// bindLive registers every LiveWidget staging host inside the scope's
// subtree, so arriving rows stage the component they name. Hosts resolve
// against the live tree (nil-tolerated: a renamed host simply never
// stages); columns resolve with the renderer default.
func (v *GlimmerView) bindLive(scope string) {
	if v.doc == nil {
		return
	}
	sub, ok := findDocNode(v.doc.Root, scope)
	if !ok {
		return
	}
	var walk func(n models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if n.Type == views.LiveWidgetType {
			column := views.DefaultLiveComponentColumn
			if n.Props != nil {
				if prop, _ := n.Props[views.LiveComponentColumnProp].(string); prop != "" {
					column = prop
				}
			}
			host, _ := core.FindByID(v, n.ID).(*inputs.Container)
			if host != nil {
				v.live = append(v.live, boundLive{scope: scope, host: host, column: column})
			}
		}
		for i := range n.Children {
			walk(n.Children[i])
		}
	}
	walk(sub)
}

// updateLive stages the scope's live hosts from one record row, skipping
// hosts already showing the row's component — repeat rows never rebuild a
// live widget the reviewer may be interacting with. A nil row clears every
// host outright: clearing drops everything, even an unchanged component.
func (v *GlimmerView) updateLive(scope string, row map[string]any) {
	for i := range v.live {
		if v.live[i].scope != scope {
			continue
		}
		if row == nil {
			v.live[i].host.SetContent(nil)
			v.live[i].staged = ""
			continue
		}
		v.stageLive(&v.live[i], row)
	}
}

// stageLive builds the row's component into one host, or an honest note
// when the component is empty, unknown, or unbuildable. A previous staging
// is always dropped first, so the host never shows two widgets for one
// row.
func (v *GlimmerView) stageLive(bound *boundLive, row map[string]any) {
	component := databinding.AsString(gqlsource.RecordValue(row, bound.column))
	if component == bound.staged {
		return
	}
	bound.staged = ""
	if strings.TrimSpace(component) == "" {
		bound.host.SetContent(liveNote(bound.host.ID()+"-note", "No component — nothing to stage."))
		return
	}
	name, ok := resolveLiveComponent(component)
	if !ok {
		bound.host.SetContent(liveNote(bound.host.ID()+"-note", component+" names no widget — a package path or a typo stages no preview."))
		return
	}
	w, ok := constructLiveWidget(v.reg, bound.host.ID()+"-live", name)
	if !ok {
		bound.host.SetContent(liveNote(bound.host.ID()+"-note", name+" could not be built here."))
		return
	}
	bound.host.SetContent(w)
	bound.staged = component
}

func liveNote(id, msg string) *inputs.Label {
	lbl := inputs.NewLabel(id, msg)
	lbl.SetSelectable(true)
	return lbl
}

func findDocNode(n models.NodeJSON, id string) (models.NodeJSON, bool) {
	if n.ID == id {
		return n, true
	}
	for i := range n.Children {
		if found, ok := findDocNode(n.Children[i], id); ok {
			return found, true
		}
	}
	return models.NodeJSON{}, false
}

// applyRecordField writes one record column into one field widget. A value
// function replaces the column as the value source: the registry call runs
// against the row and feeds Label / TextInput / Editor as display text. Any
// other shape keeps its content. A failed call keeps the field's content —
// evaluation is best-effort display, never load-bearing.
func applyRecordField(root core.Widget, f views.DocField, row map[string]any) {
	if f.Target == "" {
		return
	}
	w := core.FindByID(root, f.Target)
	if w == nil {
		return
	}
	if f.Func != nil {
		res, err := datasetio.InvokeCall(f.Func, row)
		if err != nil {
			return
		}
		switch t := w.(type) {
		case *inputs.Label:
			t.SetText(databinding.AsString(res))
		case *inputs.TextInput:
			t.SetText(databinding.AsString(res))
		case *editors.Editor:
			t.SetSource(databinding.AsString(res))
		}
		return
	}
	if f.Column == "" {
		return
	}
	val := databinding.AsString(gqlsource.RecordValue(row, f.Column))
	// A Display path names the human reading of the stored value (a
	// workflow state's name for its id). Labels and editors show the
	// reading when it resolves, falling back to the stored value.
	display := ""
	if strings.TrimSpace(f.Display) != "" {
		display = gqlsource.FormatRecordValue(row, f.Display)
	}
	switch t := w.(type) {
	case *inputs.Label:
		if display != "" {
			t.SetText(display)
		} else {
			t.SetText(val)
		}
	case *inputs.TextInput:
		t.SetText(val)
	case *editors.Editor:
		if display != "" {
			t.SetSource(display)
		} else {
			t.SetSource(val)
		}
	case *inputs.ComboBox:
		t.SetValue(val)
		if strings.TrimSpace(f.Display) != "" {
			t.RenderValue = gqlsource.ConstLabel(gqlsource.FormatRecordValue(row, f.Display))
		}
	}
}

// boundSeries is one chart binding the view owns: the served spec, its
// chart, and the frame source behind it.
type boundSeries struct {
	spec  views.DocSeries
	chart *charts.Chart
	src   *gqlsource.FrameSource
}

// bindFunnel binds one Flow chart to the ticket funnel: the source's
// stages-plus-links frames, which the chart's Sankey mark reads directly
// by frame name, mapped onto pillars and bands with backward moves
// taking the return lane. A missing or mistyped target skips silently —
// the doc renders, the funnel stays empty.
func (v *GlimmerView) bindFunnel(cfg appsettings.Settings, f views.DocFunnel) {
	if f.Target == "" {
		return
	}
	chart, _ := core.FindByID(v, f.Target).(*charts.Chart)
	if chart == nil {
		return
	}
	chart.SetFixedSize(0, theme.Active().Tokens.Space(70))
	src := gqlsource.NewFunnelSource(gqlsource.FunnelConfig{
		Endpoint: cfg.ServerURL,
		APIKey:   cfg.DataToken(),
		Filter: gqlsource.FunnelFilter{
			TicketKind: f.TicketKind,
			StateIDs:   append([]string(nil), f.StateIDs...),
			From:       f.From,
			To:         f.To,
		},
	})
	chart.SetSource(src)
	v.polls = append(v.polls, src.Poll)
}

// bindSeries materializes one chart binding: the frame source behind the
// chart and its pump. Row-driven series rebind on every row of their
// scope; const-only series bind immediately. A missing or mistyped target
// skips silently — the doc renders, the chart stays empty.
func (v *GlimmerView) bindSeries(cfg appsettings.Settings, s views.DocSeries) {
	if s.Target == "" || s.QueryField == "" {
		return
	}
	chart, _ := core.FindByID(v, s.Target).(*charts.Chart)
	if chart == nil {
		return
	}
	src := gqlsource.NewFrameSource(gqlsource.FrameConfig{
		SeriesConfig: gqlsource.SeriesConfig{
			Endpoint:   cfg.ServerURL,
			APIKey:     cfg.DataToken(),
			QueryField: s.QueryField,
		},
	})
	v.polls = append(v.polls, src.Poll)
	bound := boundSeries{spec: s, chart: chart, src: src}
	if v.seriesByScope == nil {
		v.seriesByScope = map[string][]boundSeries{}
	}
	if s.Scope == "" {
		v.paintSeries(bound, nil)
		v.seriesFlat = append(v.seriesFlat, bound)
		v.subscribeSeriesDrivers(bound)
		return
	}
	v.seriesByScope[s.Scope] = append(v.seriesByScope[s.Scope], bound)
}

// applySeries rebinds every chart bound to one scope's row. A nil row, or
// a row missing a required filter value, paints nothing — a scoped chart
// must never flash another row's series while its own is in flight.
func (v *GlimmerView) applySeries(scope string, row map[string]any) {
	for _, b := range v.seriesByScope[scope] {
		v.paintSeries(b, row)
	}
}

// paintSeries resolves one binding against one row and pushes it into the
// chart: an average over the trailing span, filtered to the scope's slice
// of the series, with a goal rule when a goal resolves. The goal line
// paints in ThresholdLine and takes no colour slot.
func (v *GlimmerView) paintSeries(b boundSeries, row map[string]any) {
	s := b.spec
	span := 7 * 24 * time.Hour
	if s.SpanDays > 0 {
		span = time.Duration(s.SpanDays) * 24 * time.Hour
	}
	if d, ok := views.ParseSpan(s.Span); ok {
		span = d
	}
	if s.SpanFrom != "" && row != nil {
		if raw := gqlsource.RecordValue(row, s.SpanFrom); raw != nil {
			span = parseSpan(databinding.AsString(raw))
		}
	}
	bucket := 24 * time.Hour
	if s.BucketHours > 0 {
		bucket = time.Duration(s.BucketHours) * time.Hour
	}
	if d, ok := views.ParseSpan(s.Bucket); ok {
		bucket = d
	}
	now := time.Now()
	query := data.SeriesQuery{
		Range:     data.Range{Start: now.Add(-span), End: now},
		Bucket:    bucket,
		Aggregate: seriesAggregate(s.Aggregate),
		Fill:      data.FillNone,
	}
	if s.FilterExpr != "" {
		if m, skip := models.SeriesFilterMapResolved(s.FilterExpr, v.seriesWidgetResolver()); skip {
			b.chart.Clear()
			return
		} else if m != nil {
			query.Filter = m
		}
	} else if s.FilterColumn != "" {
		value, ok := seriesFilterValue(s, row)
		if !ok {
			return
		}
		query.Filter = map[string]any{s.FilterColumn: map[string]any{"_eq": value}}
	}
	if title := seriesTitle(s, row); title != "" {
		b.chart.Title = title
	}
	b.chart.Query = query
	b.chart.Layers = []charts.Layer{
		{Mark: charts.MarkLine, X: "time", Y: gqlsource.PrimaryValueColumn(query)},
	}
	if goal, ok := seriesGoal(s, row); ok {
		b.chart.Layers = append(b.chart.Layers,
			charts.Layer{Mark: charts.MarkRule, Value: goal})
	}
	b.chart.SetSource(b.src)
	// Title and layers are raw field writes, and Refresh repaints only when
	// the query succeeds: mark here so a failed query still shows the title.
	b.chart.Repaint()
	b.chart.Refresh()
}

// subscribeSeriesDrivers repaints an unscoped chart binding whenever a
// driven filter's widget fires. Scoped bindings need none: every row push
// re-resolves through applySeries already.
func (v *GlimmerView) subscribeSeriesDrivers(b boundSeries) {
	seen := map[string]bool{}
	for _, r := range models.SeriesWidgetRefs(b.spec.FilterExpr) {
		key := r.Widget + "." + r.Field
		if seen[key] {
			continue
		}
		seen[key] = true
		notify := func() { v.paintSeries(b, nil) }
		switch w := core.FindByID(v, r.Widget).(type) {
		case *inputs.ComboBox:
			if r.Field == "value" {
				w.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
			}
		case *inputs.Tree:
			switch r.Field {
			case "selectedRow":
				w.SubscribeSelectionChanged(func(*inputs.TreeNode) { notify() })
			case "activatedRow":
				w.SubscribeActivated(func(inputs.RowActivated) { notify() })
			case "actionRow":
				w.SubscribeRowAction(func(inputs.RowActionEvent) { notify() })
			}
		}
	}
}

// seriesWidgetResolver reads driven filter values from the rendered view's
// widgets through the shared live-widget reader.
func (v *GlimmerView) seriesWidgetResolver() func(models.SeriesWidgetRef) any {
	return func(r models.SeriesWidgetRef) any {
		return ResolveSeriesWidget(core.FindByID(v, r.Widget), r)
	}
}

// seriesFilterValue resolves the filter value: the const, or the row
// column. Absent means paint nothing when a filter column is set.
func seriesFilterValue(s views.DocSeries, row map[string]any) (string, bool) {
	if s.FilterFrom != "" {
		if row == nil {
			return "", false
		}
		raw := gqlsource.RecordValue(row, s.FilterFrom)
		if raw == nil {
			return "", false
		}
		if value := strings.TrimSpace(databinding.AsString(raw)); value != "" {
			return value, true
		}
		return "", false
	}
	if s.FilterValue != "" {
		return s.FilterValue, true
	}
	return "", false
}

// seriesGoal resolves the goal line: the row column, or the const. A goal
// of zero is a goal — only a missing column reads as absent.
func seriesGoal(s views.DocSeries, row map[string]any) (float64, bool) {
	if s.GoalFrom != "" {
		if row == nil {
			return 0, false
		}
		raw := gqlsource.RecordValue(row, s.GoalFrom)
		if raw == nil {
			return 0, false
		}
		return databinding.AsFloat(raw), true
	}
	if s.GoalValue != nil {
		return *s.GoalValue, true
	}
	return 0, false
}

// seriesTitle resolves the chart title: the row column, or the const.
func seriesTitle(s views.DocSeries, row map[string]any) string {
	if s.TitleFrom != "" && row != nil {
		if title := databinding.AsString(gqlsource.RecordValue(row, s.TitleFrom)); title != "" {
			return title
		}
	}
	return s.Title
}

// seriesAggregate maps the served aggregate name onto its kind. Unknown
// names cannot reach here — validation fails them closed — so the default
// is the average.
func seriesAggregate(name string) data.AggregateKind {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "sum":
		return data.AggSum
	case "min":
		return data.AggMin
	case "max":
		return data.AggMax
	case "first":
		return data.AggFirst
	case "last":
		return data.AggLast
	case "count":
		return data.AggCount
	default:
		return data.AggAvg
	}
}

// parseSpan parses the trailing span a series aggregates over ("7d" by
// default) into a duration. It understands a day suffix the time package
// does not; anything unparseable falls back to 7 days.
func parseSpan(s string) time.Duration {
	if s == "" {
		s = "7d"
	}
	var days int
	if _, err := fmt.Sscanf(s, "%dd", &days); err == nil && days > 0 {
		return time.Duration(days) * 24 * time.Hour
	}
	if d, err := time.ParseDuration(s); err == nil && d > 0 {
		return d
	}
	return 7 * 24 * time.Hour
}

// installWire subscribes the sender's allowlisted signal and routes it to
// the scope: the command runs through the action registry from the sender
// widget with its arguments in order, and a run that reports a message
// shows it on the notice line. Anything outside the allowlist is skipped
// silently, and an id that does not resolve inside the view is a no-op.
func (v *GlimmerView) installWire(w views.DocWire) {
	if v.scope == nil || w.SenderID == "" || w.Command == "" {
		return
	}
	sender := core.FindByID(v, w.SenderID)
	if sender == nil {
		return
	}
	fire := func(args []any) {
		res, err := v.scope.Fire(sender, w.Command, args)
		if err != nil {
			return
		}
		if res.Message != "" {
			v.SetNotice(res.Message)
		}
	}
	args := append([]views.DocArg(nil), w.Args...)
	switch s := sender.(type) {
	case *inputs.Button:
		if w.Signal != "Clicked" {
			return
		}
		s.SubscribeClicked(func() {
			fire(constArgs(args))
		})
	case *inputs.Card:
		if w.Signal != "Clicked" {
			return
		}
		// A clicked wire makes the card selectable: the served schema has
		// no Selectable field for Card, so without this the wire would
		// install onto a card that ignores clicks.
		s.Selectable = true
		s.SubscribeClicked(func() {
			fire(constArgs(args))
		})
	case *inputs.Tree:
		if w.Signal != "RowClicked" && w.Signal != "Activated" {
			return
		}
		do := func(ev inputs.RowActivated) {
			fire(rowArgs(args, ev))
		}
		if w.Signal == "RowClicked" {
			s.SubscribeRowClicked(do)
		} else {
			s.SubscribeActivated(do)
		}
	}
}

func constArgs(args []views.DocArg) []any {
	out := make([]any, 0, len(args))
	for _, a := range args {
		if a.FromKey || a.Column != "" {
			continue
		}
		out = append(out, a.Value)
	}
	return out
}

func rowArgs(args []views.DocArg, ev inputs.RowActivated) []any {
	out := make([]any, 0, len(args))
	for _, a := range args {
		switch {
		case a.FromKey:
			out = append(out, string(ev.Key))
		case a.Column != "":
			if ev.Node != nil {
				out = append(out, databinding.AsString(gqlsource.RecordValue(ev.Node.Record, a.Column)))
			} else {
				out = append(out, "")
			}
		default:
			out = append(out, a.Value)
		}
	}
	return out
}
