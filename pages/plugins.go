package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/server/pluginadmin"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/action"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// cardTitleColumns is the emittable columns→scalar form of configCardTitle:
// the value-function registry speaks row columns, not decoded row structs,
// so authored title bindings resolve here while hand-written code keeps
// calling configCardTitle directly. Registered below for both Configure
// dialogs' function offerings.
func cardTitleColumns(name, version string, connected bool, status, lastSeenAt string, enabled bool) string {
	row := pluginConfigRow{Name: name, Version: version, Connected: connected, Status: status, LastSeenAt: lastSeenAt}
	row.Enabled = &enabled
	row.Connected = pluginLive(row, time.Now())
	return configCardTitle(row)
}

func init() {
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name:    "pluginCardTitle",
		Args:    []string{"string", "string", "bool", "string", "string", "bool"},
		Returns: "string",
		GoName:  "cardTitleColumns",
		Call: func(args []any) (any, error) {
			if len(args) != 6 {
				return nil, fmt.Errorf("pluginCardTitle takes 6 args, got %d", len(args))
			}
			name, _ := args[0].(string)
			version, _ := args[1].(string)
			connected, _ := args[2].(bool)
			status, _ := args[3].(string)
			lastSeenAt, _ := args[4].(string)
			// Absent-or-mistyped reads enabled: the safe direction for a
			// switch the function cannot see.
			enabled, ok := args[5].(bool)
			if !ok {
				enabled = true
			}
			return cardTitleColumns(name, version, connected, status, lastSeenAt, enabled), nil
		},
	})
}

// Plugins is the root widget defined by plugins.glimmer.go. Build() (in that
// file) lays out the initial child tree — fleet header, roster/detail split;
// wireShell (below) fills the chrome, wireRosterSection stamps the rows.
//
// **invariant:** selected is empty or names a key of rows; the roster
// container's children are exactly the visible rows in sort order.
type Plugins struct {
	*core.BaseWidget

	// pending carries closures produced on background goroutines (the async
	// lifecycle calls) that must run on the UI goroutine. drain empties it each
	// frame from the page's OnUpdate — the same "do it on the next tick"
	// bridge the schemaadmin button flows use, kept page-local since the
	// plugins page has no other pump.
	mu      sync.Mutex
	pending []func()

	// rosterSeq numbers the stamped roster rows so every template
	// instance (and its children) carries a unique widget ID.
	rosterSeq int

	// rosterAppeared records whether the roster container has appeared.
	// Appear and source construction race (construction waits on a
	// background introspection round-trip): whichever wins, the source
	// activates — Activate is idempotent, so both paths call it.
	rosterAppeared bool

	// rosterSrc is the registrations source feeding the stamped roster,
	// kept for headless pumping in tests (and the Refresh-all action).
	rosterSrc *gqlsource.Source

	// stopWatch cancels the live subscription of rosterSrc. A rebind starts
	// a new watch only after cancelling the previous one, and unmounting the
	// page cancels the last.
	stopWatch context.CancelFunc

	// unmounted records that the page left the tree, so a roster bind
	// arriving late starts no watch.
	unmounted bool

	// viewReg is the widget registry served docs materialize against,
	// shared by the detail About tab's GlimmerView.
	viewReg *catalog.Registry

	// rows holds the latest delivered row per plugin name, in arrival
	// (NAME query) order. Filter/sort gestures and the metrics pass rebuild
	// the roster container's children from this map; deliveries only
	// materialize their own row, so the framework's keyed insert/update /
	// remove bookkeeping never fights a manual order: order lives here,
	// stamping only feeds it.
	rows  map[string]*rosterRow
	order []string

	// selected is the plugin name the detail column shows. Empty means
	// nothing delivered yet - the first delivery selects the first row.
	selected string

	// Roster and fleet chrome, resolved from Build in wireShell.
	roster      *inputs.Container
	fleetBox    *inputs.Container
	fleetCount  *inputs.Label
	rangePicker *charts.TimeSpanPicker
	refreshAll  *inputs.Button

	// Detail chrome, built once in wireShell and driven by selectPlugin.
	detTitle, detBeat, detMsg *inputs.Label
	detTabs                   *inputs.TabView
	healthPage                *inputs.Container
	aboutView                 *cards.GlimmerView
	aboutMsg                  *inputs.Label
	viewDoc                   *views.Doc
	// viewScope is the About tab view's sealed command scope, rebuilt on
	// every mount and closed on replace so unmounting the view removes
	// its seal, handlers and fallback from the registry.
	viewScope *views.Scope
	// commands is the application action registry the view scope seals
	// onto. Nil (tests, standalone embeds) resolves through the MainPage
	// ancestor or falls back to a private registry — see viewCommands.
	commands             *action.Registry
	healthCPU, healthMem *charts.Chart
	healthStats          [4]*inputs.Label
	compareRows          [5]*compareRow
	detForm              *cards.PluginConfig
	detRow               pluginConfigRow
	detRowSchema         json.RawMessage
	detRowConfig         json.RawMessage
	detRowSecrets        json.RawMessage
	detLiveLoaded        bool
	activityMsg          *inputs.Label
	btnRestart, btnStop  *inputs.Button
	btnStart, btnDisable *inputs.Button
	btnEnable            *inputs.Button
	// btnApprove/btnReject are the designer trust-verdict buttons,
	// resolved like the lifecycle ones and nil until the designer adds
	// them. The header rail's Approve/Reject labels work without them.
	btnApprove, btnReject *inputs.Button
	// btnUnregister withdraws a plugin's registration: the server forgets
	// the identity its row is bound to and returns it to pending, so the
	// plugin re-registers and is approved afresh. Shown only when there is
	// something to withdraw (see syncDetailActions).
	btnUnregister *inputs.Button
	// btnReviewSchema opens the schema review for a needs-schema plugin:
	// it plans the plugin's announced proposal in its own fragment and
	// offers to apply it (see reviewPluginSchema). Shown only while the
	// selected row's status is needs-schema (see syncDetailActions).
	btnReviewSchema *inputs.Button

	// showRejected lifts the rejected filter: rejected rows hide from
	// the roster order and Tree1 by default, and the admin flips this
	// to audit and rehabilitate them. Pending always shows — an unseen
	// pending plugin can never be approved.
	showRejected bool

	// alert is the page-level Alert3 strip: every lifecycle/config
	// failure surfaces here through showAlert, so one strip covers all
	// actions. Nil while the designer tree carries no Alert3.
	alert *inputs.NotificationList
	// actionRail is the designer ButtonGroup1 rail (Restart / Stop /
	// Stop), bound in code to onHeaderAction. Nil when absent.
	actionRail *inputs.ButtonGroup
	// enabledBox is the designer Checkbox1 switch, bound in code to
	// setEnabledPlugin for the selected plugin. Nil when absent.
	enabledBox *inputs.Checkbox

	// cpuByName and memByName carry the latest health-telemetry values
	// per plugin (percent of one core, RSS bytes), refreshed from the
	// fleet charts' frames on healthRefreshEvery. lastMetrics throttles
	// the pass inside drain, which runs every frame.
	cpuByName   map[string]float64
	memByName   map[string]float64
	lastMetrics time.Time

	// Confirm-dialog state held between opening a dialog and its button
	// click (wired in plugins.glimmer.go).
	confirmID         string
	bounceID          string
	bounceVerb        string
	schemaName        string
	schemaDSL         string
	schemaDestructive bool

	// setEnabledHook, when set, replaces the server call in
	// setEnabledPlugin; tests use it to observe which plugin a confirm
	// acted on. Nil in production.
	setEnabledHook func(id string, on bool)
}

// rosterRow is one stamped roster entry: status dot (shape, not hue
// alone), name button (selects the detail), memory, version·cpu line.
type rosterRow struct {
	root *inputs.Container
	dot  *inputs.Label
	pick *inputs.Button
	mem  *inputs.Label
	sub  *inputs.Label
	row  pluginConfigRow
}

// compareRow is one fleet-comparison line on the Health tab: name,
// memory bar, value. Five are built; extras hide.
type compareRow struct {
	root  *inputs.Container
	name  *inputs.Label
	bar   *inputs.ProgressBar
	value *inputs.Label
}

// NewPlugins constructs a Plugins: seeds the base widget, runs Build() to install
// the designer-defined layout, then performs any further wiring.
func NewPlugins() *Plugins {
	plugins := &Plugins{
		BaseWidget: core.NewBaseWidget("plugins"),
		rows:       map[string]*rosterRow{},
		cpuByName:  map[string]float64{},
		memByName:  map[string]float64{},
	}
	plugins.Build()
	plugins.wireShell()
	plugins.wireHealthSection()
	plugins.wireRosterSection()
	// Drain background-goroutine callbacks onto the UI goroutine. Build and
	// the wiring helpers leave the page's own OnUpdate free (they set it on
	// child widgets), so this never clobbers existing behaviour.
	plugins.OnUpdate = plugins.drain
	plugins.OnUnmount = plugins.unmount
	plugins.OnAppear = plugins.refreshRequestCount
	return plugins
}

// pluginsWatch runs one source's live subscription until ctx ends. A var so
// tests can record the context a watch was given.
var pluginsWatch = func(ctx context.Context, src *gqlsource.Source) { src.Watch(ctx) }

// unmount ends the roster subscription and keeps a late bind from starting a
// new one.
func (p *Plugins) unmount() {
	p.unmounted = true
	p.cancelRosterWatch()
}

// startRosterWatch starts src's subscription on a context the page owns,
// ending the previous roster watch first. Nothing starts after unmount.
func (p *Plugins) startRosterWatch(src *gqlsource.Source) {
	if p.unmounted {
		return
	}
	p.cancelRosterWatch()
	ctx, cancel := context.WithCancel(context.Background())
	p.stopWatch = cancel
	go pluginsWatch(ctx, src)
}

// cancelRosterWatch ends the roster subscription, if one runs.
func (p *Plugins) cancelRosterWatch() {
	if p.stopWatch != nil {
		p.stopWatch()
		p.stopWatch = nil
	}
}

// enqueue schedules fn to run on the UI goroutine at the next frame.
func (p *Plugins) enqueue(fn func()) {
	p.mu.Lock()
	p.pending = append(p.pending, fn)
	p.mu.Unlock()
}

func (p *Plugins) drain() {
	p.mu.Lock()
	fns := p.pending
	p.pending = nil
	p.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
	// The headless roster feed has no container to pump it: Poll the
	// source here so background Watch results marshal onto this
	// goroutine and reach reloadRosterRows.
	if p.rosterSrc != nil {
		p.rosterSrc.Poll()
	}
	// Inactive tabs are hidden from the dispatcher, so the Health charts
	// would never pump while another tab shows — and roster telemetry
	// starves with them. Pump explicitly instead: Poll only collects
	// finished fetches (idempotent), and each chart's own OnUpdate
	// throttle still gates re-queries.
	if p.healthCPU != nil {
		p.healthCPU.Update()
	}
	if p.healthMem != nil {
		p.healthMem.Update()
	}
	// Telemetry lands in the fleet charts' frames on their own pumps;
	// fan it out to roster, fleet header and Health stats at most once
	// per heartbeat cadence — faster cannot surface new samples.
	if time.Since(p.lastMetrics) >= healthRefreshEvery {
		p.lastMetrics = time.Now()
		p.refreshMetrics()
	}
}

// wireShell looks up the Build-declared chrome and subscribes behavior:
// lifecycle buttons, refresh-all, tab wiring. Construction lives in
// plugins.glimmer.go Build so the designer sees the whole tree; this
// function only resolves IDs into struct fields. Rows, chart queries and
// the config save hook arrive in their own helpers. Every lookup tolerates
// a missing widget — the designer owns the tree and may still be mid-edit —
// so a half-finished Build wires what exists instead of failing the page.
// The designed file is the authority: IDs renamed there (Tree1,
// PluginSplit, PluginDetail, pluginDetailHead, pluginAboutMsg) are resolved
// here, and retired fleet/detail chrome stays nil through its guards.
func (p *Plugins) wireShell() {
	// The fleet header was cut per the redlines — the designed tree carries
	// PluginSplit (roster/detail) with no fleet box, count, window row, or
	// refresh-all. Those fields stay nil: setFleetCount and the range picker
	// are nil-tolerant.

	// Roster: the designer-owned Tree1 carries the list now; there is no
	// stamped container in the designed tree. Headless feed covers data
	// (see wireRosterSection), so no lookup here.

	// Detail column: the designed tree carries PluginDetail with
	// pluginDetailHead and the four tabs. The retired title/beat/banner
	// labels are gone — detail failures surface through Alert3, and the
	// About title arrives via the pluginTabAbout record binding.
	lifecycle := []struct {
		id  string
		dst **inputs.Button
		fn  func()
	}{
		{"pluginRestart", &p.btnRestart, func() { p.confirmRestart(p.selected) }},
		{"pluginStop", &p.btnStop, func() { p.setEnabledPlugin(p.selected, false) }},
		{"pluginStart", &p.btnStart, func() { p.confirmStart(p.selected) }},
		{"pluginDisable", &p.btnDisable, func() { p.setEnabledPlugin(p.selected, false) }},
		{"pluginEnable", &p.btnEnable, func() { p.setEnabledPlugin(p.selected, true) }},
		{"pluginApprove", &p.btnApprove, func() { p.confirmApprove(p.selected) }},
		{"pluginReject", &p.btnReject, func() { p.confirmReject(p.selected) }},
		{"pluginUnregister", &p.btnUnregister, func() { p.confirmUnregister(p.selected) }},
		{"pluginReviewSchema", &p.btnReviewSchema, func() { p.reviewPluginSchema(p.selected) }},
	}
	for _, lc := range lifecycle {
		if btn, ok := core.FindByID(p, lc.id).(*inputs.Button); ok {
			*lc.dst = btn
			btn.SubscribeClicked(lc.fn)
		}
	}
	// Page alert strip: failures from every action below surface here
	// through showAlert. Absent while the tree is mid-redesign.
	p.alert, _ = core.FindByID(p, "Alert3").(*inputs.NotificationList)
	// Current header chrome: the ButtonGroup1 rail (Start / Stop /
	// Restart) and the Checkbox1 Enabled switch. These are resolved
	// here so handlers can read them — they are OWNED by designer
	// wires (rail Changed(int) → onHeaderAction, switch Changed →
	// toggleSelectedPluginEnabled). Code must never subscribe to
	// them: a code subscription plus a designer wire fires every
	// gesture twice, and nothing in the framework arbitrates that.
	// Absent while the tree is mid-redesign.
	p.actionRail, _ = core.FindByID(p, "ButtonGroup1").(*inputs.ButtonGroup)
	p.enabledBox, _ = core.FindByID(p, "Checkbox1").(*inputs.Checkbox)

	p.aboutMsg, _ = core.FindByID(p, "pluginAboutMsg").(*inputs.Label)
	if p.aboutMsg == nil {
		// Older trees carry the label as "name".
		p.aboutMsg, _ = core.FindByID(p, "name").(*inputs.Label)
	}
	if av, ok := core.FindByID(p, "pluginAboutView").(*cards.GlimmerView); ok && av != nil {
		// Build declares the view; it starts hidden until a served doc arrives.
		av.Base().SetVisible(false)
		p.aboutView = av
	}
	for i := range p.healthStats {
		p.healthStats[i], _ = core.FindByID(p, fmt.Sprintf("pluginHealthStatVal%d", i)).(*inputs.Label)
	}
	for i := range p.compareRows {
		id := fmt.Sprintf("pluginCompare%d", i)
		root, _ := core.FindByID(p, id).(*inputs.Container)
		name, _ := core.FindByID(p, id+"-name").(*inputs.Label)
		bar, _ := core.FindByID(p, id+"-bar").(*inputs.ProgressBar)
		value, _ := core.FindByID(p, id+"-value").(*inputs.Label)
		p.compareRows[i] = &compareRow{root: root, name: name, bar: bar, value: value}
		if root != nil {
			root.Base().SetVisible(false)
		}
	}
	if host, ok := core.FindByID(p, "pluginConfigFormHost").(*inputs.Container); ok {
		// The form outgrows the tab once a plugin declares a dozen fields:
		// make the host the scroll viewport so rows keep natural height
		// instead of compressing (compressed rows erode label rows and
		// clip helper text). Set here, not in Build: the designer
		// regenerates Build in place and doesn't round-trip Overflow.
		host.OverflowY = inputs.OverflowAuto
		host.SetStretch(1, 1)
		// Chrome-free like the form itself: three nested default-chrome
		// containers (tab, host, form) stack ~48px of padding that reads
		// as dead air around and between rows.
		glimcat.ApplyVariant(host, "Container", "Plain")
		// Build declares the form; wire the save hook and keep the ref.
		form, _ := core.FindByID(host, "pluginConfigForm").(*cards.PluginConfig)
		if form != nil {
			form.SetOnSave(func(pending map[string]any) { p.savePluginConfig(pending) })
			p.detForm = form
		}
	}
	p.activityMsg, _ = core.FindByID(p, "pluginActivityMsg").(*inputs.Label)

	if tv, ok := core.FindByID(p, "pluginTabs").(*inputs.TabView); ok {
		p.detTabs = tv
	}
	if cfg, ok := core.FindByID(p, "pluginTabConfigure").(*inputs.Container); ok {
		// Chrome-free with the host and form: one stacked padding layer,
		// not three (see the host wiring above).
		glimcat.ApplyVariant(cfg, "Container", "Plain")
	}
	if hp, ok := core.FindByID(p, "pluginTabHealth").(*inputs.Container); ok {
		p.healthPage = hp
	}
	p.syncDetailActions()
	p.syncTreeVerdictFilter()
}

// fleetCount labels the header band ("9 REGISTERED"). Kept on the struct
// (not a local) because refreshMetrics rewrites it every telemetry pass.
func (p *Plugins) setFleetCount(name int) {
	if p.fleetCount == nil {
		return
	}
	if name <= 0 {
		p.fleetCount.SetText("— registered")
		return
	}
	p.fleetCount.SetText(fmt.Sprintf("%d REGISTERED", name))
}

// healthRefreshEvery is how often the state-of-health charts slide their
// range and re-query. Matches the plugins' 30s heartbeat cadence —
// refreshing faster cannot surface new samples.
const healthRefreshEvery = 30 * time.Second

// wireHealthSection mounts the per-plugin CPU and RSS charts on the Health
// tab. Hand-wired (not designer-generated): the pluginHealthSeries field
// is a bespoke server query with no dataset representation, so it is bound
// in code rather than through the designer's wizard. SeriesSource has no
// live-subscription path, so refresh is timer-driven off OnUpdate;
// Chart.Update drains the source's async HTTP results onto the UI goroutine
// each frame (its own Poll pump), so OnUpdate only slides the range. The
// fleet window picker lives in the fleet header (wireShell) and drives both
// charts at once — CPU and memory are two views of the same moment.
//
// The charts carry a ±1σ band: the server returns the spread alongside the
// mean for each bucket, so the band is measured rather than estimated. A
// plugin whose CPU is erratic reads differently from one that is steadily
// busy, and the mean alone cannot tell those apart.
func (p *Plugins) wireHealthSection() {
	cfg := appsettings.Load()
	tok := theme.Active().Tokens
	if p.healthPage == nil {
		return
	}
	picker := p.rangePicker
	// Without a picker each chart reads its own authored window (the
	// Bind-step range), falling back to the last hour; with one, both
	// charts read the picker so they never drift apart. Either way the
	// wizard's window applies with no per-chart wiring - the fallback is
	// the spec, never a hardcoded span.
	windowFor := func(c *charts.Chart) data.Range {
		if picker != nil {
			return picker.Range()
		}
		return chartWindow(c.ID())
	}

	// One picker drives both charts: CPU and memory are two views of the same
	// moment, and letting them drift to different windows makes them
	// uncomparable — which is the only reason to show them together.
	var health []*charts.Chart
	// CPU and memory are two views of the same plugins, so a plugin has to
	// read the same on both. Sharing one scale makes the series' NAME carry
	// its colour instead of its position, which otherwise gave a plugin one
	// colour on the panel where it was alone and another where it had company.
	palette := charts.NewColorScale()

	addChart := func(id, title, metric, unit string) {
		c, _ := core.FindByID(p, id).(*charts.Chart)
		if c == nil {
			return
		}
		src := gqlsource.NewFrameSource(gqlsource.FrameConfig{
			SeriesConfig: gqlsource.SeriesConfig{
				Endpoint:   cfg.ServerURL,
				APIKey:     cfg.DataToken(),
				QueryField: "pluginHealthSeries",
			},
			Unit: unit,
		})
		c.Title = title
		c.Colors = palette
		// The window comes from the shared picker when one exists, else the
		// chart's own authored range - resolved against the clock on every
		// read so "the last 7 days" keeps meaning that as the page sits
		// open.
		c.Query = data.SeriesQuery{
			Range:  windowFor(c),
			Bucket: healthBucket(windowFor(c)),
			// Asking for the spread alongside the mean is what makes the band
			// below measured rather than estimated. A server that declines an
			// aggregate simply omits its column, and the band goes away — the
			// chart never invents one.
			Aggregate:  data.AggAvg,
			Aggregates: []data.AggregateKind{data.AggAvg, data.AggStdDev, data.AggCount},
			Fill:       data.FillNone,
			GroupBy:    []data.SeriesGroupBy{{Column: "plugin"}},
			Filter:     map[string]any{"metric": map[string]any{"_eq": metric}},
		}
		c.Layers = []charts.Layer{{
			Mark: charts.MarkLine,
			Y:    gqlsource.PrimaryValueColumn(c.Query),
			// Fill is off, so a plugin that stops reporting shows a gap
			// rather than a flat line implying it kept running.
			Nulls:       charts.NullGap,
			Spread:      data.AggStdDev.Wire(),
			Count:       data.AggCount.Wire(),
			Uncertainty: charts.UncertaintySD,
		}}
		var lastRefresh time.Time
		c.OnUpdate = func() {
			// Sliding the range while the reader has zoomed in would yank the
			// view out from under them, so the auto-refresh stands down until
			// they reset.
			if c.Zoomed() {
				return
			}
			if time.Since(lastRefresh) >= healthRefreshEvery {
				lastRefresh = time.Now()
				setWindow(c, windowFor(c))
				c.Refresh()
			}
		}
		c.OnAppear = func() {
			setWindow(c, windowFor(c))
			c.Refresh()
		}
		c.SetFixedSize(0, tok.Space(50)) // height only; width follows the page

		health = append(health, c)
		if id == "pluginCpuChart" {
			p.healthCPU = c
		}
		if id == "pluginRssChart" {
			p.healthMem = c
		}
		c.SetSource(src) // fires the initial Query
	}

	addChart("pluginCpuChart", "CPU (% of one core, avg)", "cpu", "%")
	addChart("pluginRssChart", "Memory (RSS, avg)", "rss", "bytes")

	// Picking a window re-queries every chart at once. Subscribed after the
	// charts exist so the initial query each one already issued still stands.
	// Skipped when the tree has no picker yet.
	if picker != nil {
		p.seedRangePicker(picker)
		picker.SubscribeRange(func(r data.Range) {
			for _, c := range health {
				c.ResetZoom()
				setWindow(c, r)
				c.Refresh()
			}
		})
	}
}

// healthMaxPoints is the most points one plugin's line asks for: more than a
// page-wide chart can show, and little enough that a week of samples costs
// the server a fraction of a second.
const healthMaxPoints = 700

// healthBucket is the averaging interval for a window: the shortest step of a
// readable ladder that keeps a line within healthMaxPoints. A minute is the
// floor, which is about how often a plugin reports.
func healthBucket(r data.Range) time.Duration {
	span := r.End.Sub(r.Start)
	for _, b := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour} {
		if span <= b*healthMaxPoints {
			return b
		}
	}
	return 24 * time.Hour
}

// setWindow points a health chart at a window, at the interval that suits it.
func setWindow(c *charts.Chart, r data.Range) {
	c.Query.Range = r
	c.Query.Bucket = healthBucket(r)
}

// seedRangePicker applies the authored window to a freshly built range
// picker: the picker owns the live window (both charts must read the same
// moment), so an authored range applies by becoming the picker's span
// rather than by reaching the charts directly - every refresh path above
// resolves through windowFor. Split out for tests: headless trees often
// lack the window row the picker is built into.
func (p *Plugins) seedRangePicker(picker *charts.TimeSpanPicker) {
	if picker == nil {
		return
	}
	if span := healthSpecSpan(); span > 0 {
		picker.SetSpan(span)
	}
}

// healthSpecSpan reads the authored window off the CPU chart's dataset for
// seeding the shared range picker. Zero when the spec names no parseable
// range - the picker keeps whatever it holds. Seeding needs a duration
// (picker presets are relative), so absolute bounds do not apply here;
// chartWindow below resolves the full window per query.
func healthSpecSpan() time.Duration {
	if PluginsPluginCpuChartDataset.Series == nil {
		return 0
	}
	return models.ParseDurationOr(PluginsPluginCpuChartDataset.Series.Relative, 0)
}

// chartWindow resolves one health chart's window without a picker: its own
// authored range via the spec (relative, absolute, or the default hour),
// so the Bind step always wins when no picker rules both charts.
func chartWindow(id string) data.Range {
	var spec *models.SeriesSpec
	switch id {
	case "pluginCpuChart":
		spec = PluginsPluginCpuChartDataset.Series
	case "pluginRssChart":
		spec = PluginsPluginRssChartDataset.Series
	}
	now := time.Now()
	if spec != nil {
		return spec.Window(now)
	}
	return data.Range{Start: now.Add(-time.Hour), End: now}
}

// confirmRestart shows a modal confirming the bounce, then POSTs to
// /plugins/restart via the pluginadmin client (same adminGate as the
// schema endpoints; DataToken authorizes when it is the super-admin
// token or a system_admin user's key). The call runs on a background
// goroutine and reports back through the page's UI-goroutine bridge. On
// success the modal closes and the cards update themselves — the
// server's disconnect path publishes pluginregistrations.updated, which
// the bound source's live subscription already refreshes on. The id
// addresses the row; human text shows the row's name.
func (p *Plugins) confirmRestart(id string) {
	p.confirmBounce(id, "Restart")
}

// confirmStart shows the same modal with Start wording for a stopped but
// enabled plugin. The endpoint is the same bounce — the supervisor
// converges toward the enabled switch and starts a fresh process, and
// queued work resumes where it stopped.
func (p *Plugins) confirmStart(name string) {
	p.confirmBounce(name, "Start")
}

// confirmStop shows the same modal with Stop wording for a live plugin,
// then disables it (the process stops; enabling starts it again). It is
// the modal counterpart to the roster switch's immediate disable — the
// rail routes through here so Stop asks first like Start and Restart do.
// The id addresses the row; human text shows the row's name.
func (p *Plugins) confirmStop(id string) {
	p.confirmID = id
	display := p.displayName(id)
	if status, ok := core.FindByID(p, "plugin-stop-status").(*inputs.Label); ok {
		status.SetText("Stop \"" + display + "\"? It will stop running until enabled again.")
	}
	if dlg, ok := core.FindByID(p, "plugin-stop-confirm").(*dialogs.Dialog); ok {
		dlg.Show(pickerBounds(p))
	}
}

func (p *Plugins) cancelStopConfirm() {
	if dlg, ok := core.FindByID(p, "plugin-stop-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

func (p *Plugins) doStopConfirm() {
	id := p.confirmID
	if dlg, ok := core.FindByID(p, "plugin-stop-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.setEnabledPlugin(id, false)
}

// confirmApprove shows the same modal with Approve wording for a pending
// or rejected plugin, then flips its trust verdict (the supervisor picks
// it up, converge runs on its next start). The id addresses the row;
// human text shows the row's name.
func (p *Plugins) confirmApprove(id string) {
	p.confirmID = id
	display := p.displayName(id)
	if status, ok := core.FindByID(p, "plugin-approve-status").(*inputs.Label); ok {
		status.SetText("Trust \"" + display + "\"? It will start, route, and show once approved.")
	}
	if dlg, ok := core.FindByID(p, "plugin-approve-confirm").(*dialogs.Dialog); ok {
		dlg.Show(pickerBounds(p))
	}
}

func (p *Plugins) cancelApproveConfirm() {
	if dlg, ok := core.FindByID(p, "plugin-approve-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

func (p *Plugins) doApproveConfirm() {
	id := p.confirmID
	if dlg, ok := core.FindByID(p, "plugin-approve-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.setApprovedPlugin(id, true)
}

// confirmReject shows the same modal with Reject wording for a pending
// (or approved) plugin, then flips its verdict to rejected: a live
// session stops now, re-registrations are refused with a message, and
// the row hides from the standard list until the admin lifts the
// rejected filter. The id addresses the row; human text shows the name.
func (p *Plugins) confirmReject(id string) {
	p.confirmID = id
	display := p.displayName(id)
	if status, ok := core.FindByID(p, "plugin-reject-status").(*inputs.Label); ok {
		status.SetText("Reject \"" + display + "\"? It will stop now and stay refused until approved again.")
	}
	if dlg, ok := core.FindByID(p, "plugin-reject-confirm").(*dialogs.Dialog); ok {
		dlg.Show(pickerBounds(p))
	}
}

func (p *Plugins) cancelRejectConfirm() {
	if dlg, ok := core.FindByID(p, "plugin-reject-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

func (p *Plugins) doRejectConfirm() {
	id := p.confirmID
	if dlg, ok := core.FindByID(p, "plugin-reject-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.setApprovedPlugin(id, false)
}

// confirmUnregister asks before withdrawing a plugin's registration, then
// clears the identity its row is bound to and returns it to pending. Its
// live session stops; the next time it starts it registers again and
// waits for approval. This is the fix when an approval is tied to the
// wrong identity, which no verdict flip can repair.
func (p *Plugins) confirmUnregister(id string) {
	p.confirmID = id
	display := p.displayName(id)
	if status, ok := core.FindByID(p, "plugin-unregister-status").(*inputs.Label); ok {
		status.SetText("Unregister \"" + display + "\"? It stops now and its approval is withdrawn. Next time it starts it registers again and waits for approval.")
	}
	if dlg, ok := core.FindByID(p, "plugin-unregister-confirm").(*dialogs.Dialog); ok {
		dlg.Show(pickerBounds(p))
	}
}

func (p *Plugins) cancelUnregisterConfirm() {
	if dlg, ok := core.FindByID(p, "plugin-unregister-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

func (p *Plugins) doUnregisterConfirm() {
	id := p.confirmID
	if dlg, ok := core.FindByID(p, "plugin-unregister-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.unregisterPlugin(id)
}

// unregisterPlugin asks the server to forget row id's registration on a
// background goroutine, with the lifecycle buttons busy meanwhile. Like
// the verdict flips, success needs no UI work: the server publishes the
// row update, whose delivery re-renders the detail. Failure lands on the
// detail banner and the page alert strip.
func (p *Plugins) unregisterPlugin(id string) {
	if id == "" {
		return
	}
	display := p.displayName(id)
	p.setLifecycleBusy(true)
	cfg := appsettings.Load()
	go func() {
		client, err := pluginadmin.New(cfg.ServerURL, cfg.DataToken())
		if err == nil {
			_, err = client.Rebind(context.Background(), id)
		}
		p.enqueue(func() {
			p.setLifecycleBusy(false)
			if err == nil {
				p.clearAlert()
				return
			}
			msg := "Unregister failed: " + err.Error()
			if errors.Is(err, pluginadmin.ErrUnauthorized) {
				msg = "Not authorized - needs the system_admin role."
			}
			if p.detMsg != nil {
				p.detMsg.SetText(msg)
			}
			p.showAlert("Unregister "+display, msg)
		})
	}()
}

// displayName is the human name for a row id (dialogs, banners), falling
// back to the id itself when the row is unknown.
func (p *Plugins) displayName(id string) string {
	if rr, ok := p.rows[id]; ok && rr.row.Name != "" {
		return rr.row.Name
	}
	return id
}

// confirmBounce confirms and performs one lifecycle bounce under verb
// wording ("Restart" for a live plugin, "Start" for a stopped one).
// The id addresses the row; human text shows the row's name.
func (p *Plugins) confirmBounce(id, verb string) {
	p.bounceID = id
	p.bounceVerb = verb
	display := p.displayName(id)
	key := "plugin-" + strings.ToLower(verb)
	// The dialog is persistent: a previous successful bounce left its
	// confirm button disabled (doBounceConfirm disables it while the
	// request runs and re-enables only on failure). Re-enable before
	// showing so this open can be confirmed.
	if confirm, ok := core.FindByID(p, key+"-confirm-btn").(*inputs.Button); ok {
		confirm.SetEnabled(true)
	}
	if status, ok := core.FindByID(p, key+"-status").(*inputs.Label); ok {
		status.SetText(verb + " \"" + display + "\"? It will stop and start again.")
	}
	if dlg, ok := core.FindByID(p, key+"-confirm").(*dialogs.Dialog); ok {
		dlg.Show(pickerBounds(p))
	}
}

func (p *Plugins) cancelBounceConfirm(verb string) {
	if dlg, ok := core.FindByID(p, "plugin-"+strings.ToLower(verb)+"-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

func (p *Plugins) doBounceConfirm(verb string) {
	id := p.bounceID
	display := p.displayName(id)
	key := "plugin-" + strings.ToLower(verb)
	status, _ := core.FindByID(p, key+"-status").(*inputs.Label)
	confirm, _ := core.FindByID(p, key+"-confirm-btn").(*inputs.Button)
	dlg, _ := core.FindByID(p, key+"-confirm").(*dialogs.Dialog)
	cfg := appsettings.Load()
	if confirm != nil {
		confirm.SetEnabled(false)
	}
	if status != nil {
		status.SetText(verb + "ing \"" + display + "\"…")
	}
	go func() {
		var res pluginadmin.RestartResult
		client, err := pluginadmin.New(cfg.ServerURL, cfg.DataToken())
		if err == nil {
			res, err = client.Restart(context.Background(), id)
		}
		p.enqueue(func() {
			fail := func(msg string) {
				if status != nil {
					status.SetText(msg)
				}
				if confirm != nil {
					confirm.SetEnabled(true)
				}
				p.showAlert(verb+" "+display, msg)
			}
			switch {
			case errors.Is(err, pluginadmin.ErrUnauthorized):
				fail("Not authorized — needs the system_admin role.")
			case errors.Is(err, pluginadmin.ErrDisabled):
				fail("Plugin is disabled — enable it first.")
			case err != nil:
				fail("Failed: " + err.Error())
			case !res.Restarted:
				// 404: already gone. The row shows disconnected anyway —
				// a benign race, not an alert.
				if dlg != nil {
					dlg.Close()
				}
			default:
				p.clearAlert()
				if dlg != nil {
					dlg.Close()
				}
			}
		})
	}()
}

func (p *Plugins) cancelRestartConfirm() { p.cancelBounceConfirm("Restart") }
func (p *Plugins) doRestartConfirm()     { p.doBounceConfirm("Restart") }
func (p *Plugins) cancelStartConfirm()   { p.cancelBounceConfirm("Start") }
func (p *Plugins) doStartConfirm()       { p.doBounceConfirm("Start") }

// ── Plugin configuration ───────────────────────────────────────────────
// Each plugin owns its configuration: it declares the schema and current
// values in every registration frame, and the server only caches them
// (on a mismatch the announcement wins — normally a plugin update).
// Each stamped card shows the schema-driven form (cards.PluginConfig)
// built through the same scalar editors the designer inspector uses.
// Expanding a card loads the live schema from the plugin itself
// ("<name>.config.describe"); offline plugins show the cached
// registration row read-only. Saving goes to the live plugin
// ("<name>.config.set"), which validates, persists to its ini file, and
// reports whether a restart is needed — the header Restart action then
// bounces it.

// pluginConfigRow is one plugins row with the cached config
// columns. Id is the row uuid every API contract addresses; Name is the
// stable cross-install identity humans read. ConfigSchema arrives as text
// (a JSON array string), Config/ConfigSecretsSet as jsonb (objects) —
// normalizeJSON tolerates either shape. Enabled is a pointer so a server
// predating the column (or a projection without it) decodes nil, which
// rowEnabled reads as enabled — the server-side default.
type pluginConfigRow struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Version          string          `json:"version"`
	Connected        bool            `json:"connected"`
	Enabled          *bool           `json:"enabled,omitempty"`
	Approved         *string         `json:"approved,omitempty"`
	RejectedAttempts *int            `json:"rejectedAttempts,omitempty"`
	Identity         *string         `json:"identity,omitempty"`
	Status           string          `json:"status"`
	StatusMessage    string          `json:"statusMessage"`
	LastSeenAt       string          `json:"lastSeenAt"`
	ConfigSchema     json.RawMessage `json:"configSchema"`
	Config           json.RawMessage `json:"config"`
	ConfigSecretsSet json.RawMessage `json:"configSecretsSet"`
}

// rosterKey is the map key for a decoded row: the row uuid the API
// contracts address, falling back to the name for id-less records (hand
// fabrication in tests, servers predating the id mandate). Production
// rows always carry id — the query builder selects it unconditionally —
// so the fallback never fires outside tests.
func rosterKey(row pluginConfigRow) string {
	if row.ID != "" {
		return row.ID
	}
	return row.Name
}

// rowEnabled reads the operator switch: nil (old server, ungated
// projection) means enabled. The page must never switch off a plugin it
// never saw the switch for.
func rowEnabled(row pluginConfigRow) bool {
	return row.Enabled == nil || *row.Enabled
}

// rowApproved reads the trust verdict: nil (old server, ungated
// projection) means approved. The page must never hide or gate a plugin
// it never saw the verdict for — pre-gate servers predate the whole
// notion, and every row on them is grandfathered by definition.
func rowApproved(row pluginConfigRow) bool {
	return row.Approved == nil || *row.Approved == "approved"
}

// rowVerdict is the human verdict for badges and banners: approved
// reads as "" (no badge — the normal state needs no ink), anything else
// names itself. Nil (old server) is approved, so no badge.
// rowUnregisterable reports whether Unregister has anything to withdraw:
// an approved row (its approval goes back to pending) or a pending row
// already bound to an identity (the binding goes). A rejected row is
// rehabilitated with Approve instead, and a pending row nobody has bound
// yet has nothing to undo.
func rowUnregisterable(row pluginConfigRow) bool {
	switch rowVerdict(row) {
	case "":
		return true
	case "pending":
		return row.Identity != nil && *row.Identity != ""
	}
	return false
}

func rowVerdict(row pluginConfigRow) string {
	if row.Approved == nil || *row.Approved == "approved" {
		return ""
	}
	return *row.Approved
}

// rowVisibleInList reports whether a row shows in the roster under the
// rejected filter: rejected hides unless the admin lifts it. Pending
// always shows — an unseen pending plugin can never be approved.
func rowVisibleInList(row pluginConfigRow, showRejected bool) bool {
	if row.Approved != nil && *row.Approved == "rejected" && !showRejected {
		return false
	}
	return true
}

// heartbeatFreshWindow is how recently a heartbeat must have landed for a
// plugin to read live despite a closed registration socket. Plugins beat
// every 30s, so three missed beats means gone — while a fresh beat with a
// stale connected=false flag (exclusive handlers still routing) means the
// flag lied, not the plugin.
const heartbeatFreshWindow = 90 * time.Second

// pluginLive reports whether a row reads live: the socket flag, or a fresh
// heartbeat. now is a parameter (not time.Now inside) so tests pin the
// boundary without sleeping.
func pluginLive(row pluginConfigRow, now time.Time) bool {
	if row.Connected {
		return true
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", time.DateTime} {
		if t, err := time.Parse(layout, row.LastSeenAt); err == nil {
			return now.Sub(t) <= heartbeatFreshWindow
		}
	}
	return false
}

// ── Roster ───────────────────────────────────────────────────────────────
// The PluginRoster container stamps one row per plugins row
// through the item template below — the runtime half of the
// Configure-container-data pattern (one widget per row, bound by Record
// field). The template builds the row skeleton once per plugin; the
// updater records each delivery in p.rows. Selecting a row drives the
// detail column (selectPlugin).

// wireRosterSection binds the roster container to the registrations query
// (PluginsRosterDataset, name-ordered so stamped rows arrive sorted) with
// a row-stamping item template. The container pumps the source's Poll from
// its own Update and the live subscription refreshes rows in place.
//
// The projection is introspection-gated (see PluginRosterConfigColumns):
// servers predate the cached-config columns, and one unknown field fails
// the whole query — an empty page with live plugins. So the source builds
// after one background introspection round-trip, selecting the config
// columns only when the live schema carries them.
func (p *Plugins) wireRosterSection() {
	roster := p.roster
	if roster == nil {
		// No stamped container in this tree (designer Tree1 carries the
		// visible list): feed rows headlessly so selection, detail,
		// config and health keep working off the same deliveries. Tree1
		// owns what the eye sees; this owns the data behind it.
		go func() {
			withConfig := serverHasPluginConfigColumns()
			withApproval := serverHasPluginApprovalColumns()
			p.enqueue(func() { p.bindRosterHeadless(withConfig, withApproval) })
		}()
		return
	}
	// Installed synchronously: appear may fire before the introspected
	// source exists (or long after), and either order must activate.
	roster.OnAppear = func() {
		p.rosterAppeared = true
		if p.rosterSrc != nil {
			p.rosterSrc.Activate()
		}
	}
	go func() {
		withConfig := serverHasPluginConfigColumns()
		withApproval := serverHasPluginApprovalColumns()
		p.enqueue(func() { p.bindRosterSource(roster, withConfig, withApproval) })
	}()
}

// serverHasPluginConfigColumns reports whether the live schema carries all
// three cached-config columns on Plugins. Any failure reads
// as absent — the page works without cached values, it just shows live
// describe (or nothing offline) instead.
func serverHasPluginConfigColumns() bool {
	cfg := appsettings.Load()
	client := gql.New(cfg.ServerURL, cfg.DataToken())
	raw, err := client.Execute(context.Background(),
		`{ __type(name: "Plugins") { fields { name } } }`, nil)
	if err != nil {
		return false
	}
	var resp struct {
		Type struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return false
	}
	have := map[string]bool{}
	for _, f := range resp.Type.Fields {
		have[f.Name] = true
	}
	for _, c := range PluginRosterConfigColumns {
		if !have[c.Field] {
			return false
		}
	}
	return true
}

// PluginRosterApprovalColumns are the trust-verdict columns a current
// server also selects: the operator's verdict plus the quiet refusal
// counter. Older servers predate them (the whole query fails on unknown
// fields), so the roster binds them only when the live schema carries
// both — rows on old servers read approved instead of blanking the
// page. Lives here (not in the generated file) for the same reason the
// roster dataset does: the wizard drops what it doesn't know on save.
var PluginRosterApprovalColumns = []models.ColumnBinding{
	{Field: "approved"},
	{Field: "rejectedAttempts"},
	// The account the row's approval is bound to; decides whether
	// Unregister has anything to withdraw. Older than the verdict columns,
	// so any server carrying them carries it.
	{Field: "identity"},
}

// serverHasPluginApprovalColumns reports whether the live schema carries
// the trust-verdict columns on Plugins. Any failure reads as
// absent — fail open to approved, like rowApproved.
func serverHasPluginApprovalColumns() bool {
	cfg := appsettings.Load()
	client := gql.New(cfg.ServerURL, cfg.DataToken())
	raw, err := client.Execute(context.Background(),
		`{ __type(name: "Plugins") { fields { name } } }`, nil)
	if err != nil {
		return false
	}
	var resp struct {
		Type struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return false
	}
	have := map[string]bool{}
	for _, f := range resp.Type.Fields {
		have[f.Name] = true
	}
	for _, c := range PluginRosterApprovalColumns {
		if !have[c.Field] {
			return false
		}
	}
	return true
}

// PluginsRosterDataset is the registrations query behind the roster, in
// arrival (NAME) order with the base projection; the config columns join
// the projection only when the live schema carries them (see
// PluginRosterConfigColumns). It lives here rather than beside Build
// because it is hand-managed: the designer's wizard drops dataset vars it
// doesn't know on save, which broke the build twice. The generated
// PluginsTree1Dataset in plugins.glimmer.go is the designer-owned Tree1
// binding and stays untouched.
var PluginsRosterDataset = models.Dataset{
	Name:   "roster",
	Target: "PluginRoster",
	Op:     ops.TableQuery{Field: "plugins"},
	Columns: []models.ColumnBinding{
		{Field: "id"},
		{Field: "name"},
		{Field: "version"},
		{Field: "connected"},
		{Field: "status"},
		{Field: "statusMessage"},
		{Field: "lastSeenAt"},
	},
	// The container stamps rows in arrival order, so the name sort the old
	// table applied client-side moves into the query. The field is the
	// engine's UPPER_SNAKE order enum (NAME), not the camelCase column —
	// verified against the live schema's PluginsOrderField.
	OrderBy: []models.OrderClause{{Field: "NAME", Dir: models.Asc}},
}

// bindRosterSource builds the roster source with the gated projection and
// stamps the row template. Kept separate so tests (and Refresh-all) can
// drive it without the introspection hop. The source is kept on the page
// so tests can Activate and pump it headlessly.
func (p *Plugins) bindRosterSource(roster *inputs.Container, withConfig, withApproval bool) {
	cfg := appsettings.Load()
	fields := append([]string(nil), PluginsRosterDataset.Fields()...)
	if withConfig {
		for _, c := range PluginRosterConfigColumns {
			fields = append(fields, c.Field)
		}
	}
	if withApproval {
		for _, c := range PluginRosterApprovalColumns {
			fields = append(fields, c.Field)
		}
	}
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(),
		PluginsRosterDataset, gqlsource.FieldsFromNames(fields))
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)
	p.rosterSrc = src
	roster.SetSource(src, func() (core.Widget, func(data.Row)) {
		rr := p.newRosterRow()
		return rr.root, func(r data.Row) { p.applyRosterRow(rr, r) }
	})
	// The appear handler (installed synchronously in wireRosterSection)
	// covers appear-after-bind; this covers bind-after-appear.
	if p.rosterAppeared {
		src.Activate()
	}
	p.startRosterWatch(src)
}

// headlessRosterPageLimit bounds one headless reload window. The roster
// is a handful of plugins; a single window covers it with no paging
// chain, and every change re-pages from zero — reload cost is trivial
// and no delta bookkeeping can drift.
const headlessRosterPageLimit = 64

// bindRosterHeadless builds the same registrations source as
// bindRosterSource but consumes it without stamping widgets: the
// designer Tree1 owns the visible list, this owns the rows behind
// selection and detail. Every published change re-pages and reconciles
// p.rows/p.order in place; delivery runs on the UI goroutine (Watch
// results marshal through Poll, pumped from drain like every other
// source), so no enqueue bridge is needed. Refresh-all reaches it
// through p.rosterSrc like the container variant.
func (p *Plugins) bindRosterHeadless(withConfig, withApproval bool) {
	cfg := appsettings.Load()
	fields := append([]string(nil), PluginsRosterDataset.Fields()...)
	if withConfig {
		for _, c := range PluginRosterConfigColumns {
			fields = append(fields, c.Field)
		}
	}
	if withApproval {
		for _, c := range PluginRosterApprovalColumns {
			fields = append(fields, c.Field)
		}
	}
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(),
		PluginsRosterDataset, gqlsource.FieldsFromNames(fields))
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)
	p.rosterSrc = src
	src.Changes().Subscribe(func(inputs.Change) { p.reloadRosterRows() })
	src.Activate()
	p.startRosterWatch(src)
}

// reloadRosterRows re-pages the roster window and reconciles rows/order:
// every delivered row is upserted, vanished names are dropped, the
// selection sticks to its row when it survives, and the first row is
// auto-selected when nothing is — the headless shape of what
// applyRosterRow + applyRosterView do for the stamped tree.
func (p *Plugins) reloadRosterRows() {
	src := p.rosterSrc
	if src == nil {
		return
	}
	var ps data.PagedSource[data.Row] = src
	ps.Page("", 0, headlessRosterPageLimit, func(pg data.Page[data.Row], err error) {
		if err != nil || p.rosterSrc != src {
			return
		}
		p.applyRosterPage(pg)
	})
}

// applyRosterPage reconciles rows/order with one delivered page and
// re-renders the detail when the selection is (still) present. Split
// from the fetch so tests drive it without HTTP.
func (p *Plugins) applyRosterPage(pg data.Page[data.Row]) {
	seen := map[string]bool{}
	p.order = p.order[:0]
	for _, r := range pg.Items {
		row := cardRowFromRecord(r.Record)
		if row.Name == "" {
			continue
		}
		key := rosterKey(row)
		seen[key] = true
		if rr, ok := p.rows[key]; ok {
			rr.row = row
		} else {
			p.rows[key] = &rosterRow{row: row}
		}
		// The rows map keeps everything (detail renders any selection,
		// including a rejected row clicked before it hid); the order
		// carries only what the list shows.
		if rowVisibleInList(row, p.showRejected) {
			p.order = append(p.order, key)
		}
	}
	for key := range p.rows {
		if !seen[key] {
			delete(p.rows, key)
		}
	}
	if _, ok := p.rows[p.selected]; !ok {
		p.selected = ""
	}
	if p.selected == "" && len(p.order) > 0 {
		p.selectPlugin(p.order[0])
	} else if p.selected != "" {
		p.renderDetail()
	}
}

// setOrderVisible adds or drops key from the visible order. Drops keep
// the rows-map entry (and any stamped widget): hiding is a view concern,
// and the detail still renders a hidden selection — approving a rejected
// row from its own detail must not lose the row first.
func (p *Plugins) setOrderVisible(key string, visible bool) {
	for i, k := range p.order {
		if k == key {
			if visible {
				return
			}
			p.order = append(p.order[:i], p.order[i+1:]...)
			return
		}
	}
	if visible {
		p.order = append(p.order, key)
	}
}

// SetShowRejected lifts or drops the rejected filter across every list
// the page owns: the visible order (stamped and headless) and Tree1's
// row-visibility rule. The designer binds its toggle here; tests drive
// it directly.
func (p *Plugins) SetShowRejected(show bool) {
	if p.showRejected == show {
		return
	}
	p.showRejected = show
	for key, rr := range p.rows {
		p.setOrderVisible(key, rowVisibleInList(rr.row, show))
	}
	p.syncTreeVerdictFilter()
	p.applyRosterView()
}

// syncTreeVerdictFilter installs or clears Tree1's RowVisible rule hiding
// rejected rows, following showRejected. It activates only when Tree1's
// projection carries the verdict field (a designer-added Approved
// column): without the field the predicate never matches and every row
// stays visible — the admin adds the column through the Configure data
// wizard, no code change, and the rule starts working on the next bind.
func (p *Plugins) syncTreeVerdictFilter() {
	tree, ok := core.FindByID(p, "Tree1").(*inputs.Tree)
	if !ok || tree == nil {
		return
	}
	if p.showRejected || !treeProjectsApproval() {
		tree.SetRowConditionals("RowVisible", nil)
		return
	}
	tree.SetRowConditionals("RowVisible", []glimcat.Conditional{{
		When:  predicate.Node{Op: predicate.OpEq, Ref: "approved", Val: "rejected"}.Canonical(),
		Value: "false",
	}})
}

// treeProjectsApproval reports whether the designer Tree1 dataset
// selects the verdict field. The RowVisible rule keys on it; without the
// projection the rule would hide nothing and lie about doing so.
func treeProjectsApproval() bool {
	for _, f := range PluginsTree1Dataset.Fields() {
		if strings.EqualFold(f, "approved") {
			return true
		}
	}
	return false
}

// newRosterRow stamps one roster row card: the skeleton is declared in
// plugin_roster_row.glimmer.go Build and resolved here by receiver-id
// ids; row content lands through applyRosterRow on the first delivery.
// Ids come from a sequence so every stamped instance (and child) stays
// unique for FindByID.
func (p *Plugins) newRosterRow() *rosterRow {
	p.rosterSeq++
	row := NewPluginRosterRow(fmt.Sprintf("plugin-row-%d", p.rosterSeq))
	dot, _ := core.FindByID(row, row.ID()+"-dot").(*inputs.Label)
	pick, _ := core.FindByID(row, row.ID()+"-pick").(*inputs.Button)
	mem, _ := core.FindByID(row, row.ID()+"-mem").(*inputs.Label)
	sub, _ := core.FindByID(row, row.ID()+"-sub").(*inputs.Label)
	rr := &rosterRow{root: row.Container, dot: dot, pick: pick, mem: mem, sub: sub}
	pick.SubscribeClicked(func() { p.selectPlugin(rr.row.Name) })
	return rr
}

// applyRosterRow applies one delivery of a roster row: records it, repaints
// the stamped widgets, rebuilds the visible order, and re-renders the
// detail when the delivery is for the selected plugin. Nameless rows carry
// no routable identity and are skipped.
func (p *Plugins) applyRosterRow(rr *rosterRow, r data.Row) {
	row := cardRowFromRecord(r.Record)
	if row.Name == "" {
		return
	}
	key := rosterKey(row)
	rr.row = row
	p.rows[key] = rr
	// A delivery can flip a row's verdict (approved while listed), so
	// order membership reconciles every delivery, not just first sight:
	// hidden rows keep their widgets and map entries, only the visible
	// order drops them (applyRosterView rebuilds children from order).
	p.setOrderVisible(key, rowVisibleInList(row, p.showRejected))
	rr.dot.IconName = rosterIcon(row)
	rr.dot.Repaint()
	rr.pick.SetText(row.Name + " " + row.Version)
	rr.pick.SetVariant(theme.ButtonText)
	p.highlightRosterRow(rr, key == p.selected)
	rr.mem.SetText(formatBytes(p.memByName[row.Name]))
	if _, ok := p.memByName[row.Name]; !ok {
		rr.mem.SetText("—")
	}
	subCPU := "—"
	if cpu, ok := p.cpuByName[row.Name]; ok {
		subCPU = formatCPU(cpu) + " cpu"
	}
	rr.sub.SetText(row.Version + " · " + subCPU)
	// Membership is the framework's: place() inserts what the template
	// builds, keyed by row. This updater only repaints — an AddChild here
	// would parent every row twice and throw the scroll layout
	// off-viewport. Order (and pruning) belongs to applyRosterView, which
	// runs on gestures and the metrics pass, never mid-insert.
	if p.selected == "" {
		p.selectPlugin(key)
	} else if key == p.selected {
		p.renderDetail()
	}
}

// rosterIcon is the roster's status mark — shape, not hue alone, so every
// state differs for a colour-blind reader: a Label carrying an icon instead
// of a text glyph. The verdict wins over liveness: a refused plugin's mark
// says so even mid-session, and a pending one's says waiting even while
// connected and ready.
func rosterIcon(row pluginConfigRow) string {
	if v := rowVerdict(row); v == "rejected" {
		return "cancel"
	}
	if v := rowVerdict(row); v == "pending" {
		return "pending"
	}
	if !rowEnabled(row) {
		return "do_not_disturb_on"
	}
	if !row.Connected {
		return "radio_button_unchecked"
	}
	if row.Status != "" && row.Status != "ready" {
		return "warning"
	}
	return "fiber_manual_record_fill"
}

// selectedName is the human name for the selection (dialogs, banners,
// activity line). Empty when nothing — or nothing known — is selected.
func (p *Plugins) selectedName() string {
	if rr, ok := p.rows[p.selected]; ok {
		return rr.row.Name
	}
	return ""
}

// selectPlugin drives the detail column from one roster row: title, beat
// line, banner, lifecycle buttons, About view, Health stats, cached config
// (plus a live describe when connected), and the Activity empty state.
// The selection is recorded even when the row has not delivered yet (a
// Tree click racing the first fetch): renderDetail renders nothing until
// the row arrives, and the delivery re-renders through the selected-name
// path. Dropping an unknown selection would lose the user's click with
// no recovery.
func (p *Plugins) selectPlugin(name string) {
	if name == "" {
		return
	}
	p.selected = name
	p.detLiveLoaded = false
	p.clearAlert()
	// The headless roster has no container pumping it on selection: refresh
	// the row behind this click so the detail never sits on a stale
	// delivery while the separately-bound tree already moved on. The fetch
	// is async and delivery re-renders through the normal path; with no
	// source yet (or a stamped roster) this is a no-op.
	if p.roster == nil {
		p.reloadRosterRows()
	}
	for key, rr := range p.rows {
		p.highlightRosterRow(rr, key == p.selected)
	}
	p.renderDetail()
}

// highlightRosterRow tints the selected row filled and leaves the rest
// plain — the mockup's light selected row, not a solid button. The name
// button itself always stays Text: it is a label that clicks, not chrome.
// Headless rows (no stamped widgets) carry nothing to tint.
func (p *Plugins) highlightRosterRow(rr *rosterRow, selected bool) {
	if rr == nil || rr.pick == nil {
		return
	}
	if selected {
		catalog.ApplyVariant(rr.root, "Container", "Filled")
	} else {
		catalog.ApplyVariant(rr.root, "Container", "Plain")
	}
}

// renderDetail repaints the detail column for p.selected. Deliveries for
// the selected plugin re-enter here; the cached config re-seeds only when
// the delivered schema or values actually moved, so a heartbeat never
// wipes a live edit in progress.
func (p *Plugins) renderDetail() {
	row, ok := p.rows[p.selected]
	if !ok {
		return
	}
	p.detRow = row.row
	now := time.Now()
	// Title, beat line and banner write only where the designer tree has
	// them; the data path below (actions, view, health, config, activity)
	// runs regardless so a tree without title chrome still seeds, mounts
	// and describes.
	if p.detTitle != nil {
		p.detTitle.SetText(configCardTitle(row.row))
	}
	if p.detBeat != nil {
		if ago, ok := stoppedAgo(row.row, now); ok {
			p.detBeat.SetText("last beat " + ago + " ago")
		} else {
			p.detBeat.SetText("last beat —")
		}
	}
	if p.detMsg != nil {
		p.detMsg.SetText(cardStatusLine(row.row, now))
	}
	p.syncDetailActions()
	p.syncDetailView()
	p.refreshDetailHealth()
	p.seedDetailConfig(row.row)
	if p.activityMsg != nil {
		p.activityMsg.SetText("Activity for " + p.selectedName() + " is not served by this plugin version.")
	}
}

// seedDetailConfig seeds the Configure tab from a delivered row, live when
// connected and cached read-only otherwise. The tab and form reset only
// when the schema or values actually moved — heartbeats carrying identical
// config must never wipe a live edit in progress — while the live describe
// fires at most once per selection.
func (p *Plugins) seedDetailConfig(row pluginConfigRow) {
	if p.detForm == nil {
		return
	}
	fields, values, secrets := parseCachedConfig(row)
	p.syncConfigTab(len(fields))
	if string(row.ConfigSchema) == string(p.detRowSchema) && string(row.Config) == string(p.detRowConfig) && string(row.ConfigSecretsSet) == string(p.detRowSecrets) {
		if !row.Connected {
			p.detForm.SetStatus("Plugin offline — cached values.")
		} else if !p.detLiveLoaded {
			p.detLiveLoaded = true
			p.loadLiveConfig()
		}
		return
	}
	p.detRowSchema = row.ConfigSchema
	p.detRowConfig = row.Config
	p.detRowSecrets = row.ConfigSecretsSet
	p.detForm.SetSchema(fields, values, secrets, false)
	if row.Connected {
		p.detLiveLoaded = true
		p.loadLiveConfig()
	} else {
		p.detLiveLoaded = false
		p.detForm.SetStatus("Plugin offline — cached values.")
	}
}

// applyRosterView hides the rows the list filters out: the container
// places rows in source order (the roster query orders by NAME, the same
// order p.order records), so only the filtering is left — rejected rows
// hide unless showRejected. It runs on the metrics pass — never on a
// delivery, where the framework is mid-insert — prunes map entries whose
// widget left the tree, and selects the first row when nothing is
// selected.
func (p *Plugins) applyRosterView() {
	if p.roster == nil {
		return // headless: reloadRosterRows owns order and selection
	}
	live := map[core.Widget]bool{}
	for _, ch := range p.roster.Children() {
		live[ch] = true
	}
	kept := make([]string, 0, len(p.order))
	for _, name := range p.order {
		if rr, ok := p.rows[name]; ok && live[rr.root] {
			kept = append(kept, name)
		} else {
			delete(p.rows, name)
		}
	}
	p.order = kept
	if _, ok := p.rows[p.selected]; !ok {
		p.selected = ""
	}
	visible := map[string]bool{}
	for _, name := range p.order {
		visible[name] = true
	}
	for key, rr := range p.rows {
		rr.root.Base().SetVisible(visible[key])
	}
	if p.selected == "" && len(p.order) > 0 {
		p.selectPlugin(p.order[0])
	}
}

// onHeaderAction dispatches the ButtonGroup1 rail for the selected
// plugin by button label — "Restart" bounces it, "Start" starts a
// stopped-but-enabled one, "Stop" flips the roster switch off,
// "Approve"/"Reject" flip the trust verdict — so relabelling or
// reordering the rail in the designer keeps working. An unrecognised
// label falls back to the current positional order
// (Start/Stop/Restart).
//
// Designer entry: wire the rail's Changed(int) to this method with the
// payload bound (arg0) — the single-arg pass-through the picker
// offers. It is the rail's only owner; nothing in code subscribes to
// the rail.
//
// The rail is reset to none after every action,
// so each press is a fresh selection change — without the reset a
// re-press of the settled button publishes nothing and the action
// would only fire every other click. The reset's own -1 publication
// lands here too and is ignored like any unknown index.
func (p *Plugins) onHeaderAction(idx int) {
	if idx < 0 {
		return
	}
	label := ""
	if p.actionRail != nil {
		if b := p.actionRail.Button(idx); b != nil {
			label = strings.ToLower(strings.TrimSpace(b.Text))
		}
	}
	if p.selected == "" {
		if p.actionRail != nil {
			p.actionRail.Deselect()
		}
		return
	}
	act := label
	if act == "" {
		// Unrecognised label: positional fallback for the
		// Start/Stop/Restart order.
		switch idx {
		case 0:
			act = "start"
		case 1:
			act = "stop"
		case 2:
			act = "restart"
		}
	}
	switch act {
	case "restart":
		p.confirmRestart(p.selected)
	case "start":
		p.confirmStart(p.selected)
	case "stop":
		p.confirmStop(p.selected)
	case "approve":
		p.confirmApprove(p.selected)
	case "reject":
		p.confirmReject(p.selected)
	default:
	}
	if p.actionRail != nil {
		p.actionRail.Deselect()
	}
}

// toggleSelectedPluginEnabled flips the roster switch for the selected
// plugin from the Enabled checkbox state.
//
// Designer entry: wire the switch's Changed to this method (nullary —
// the payload is discarded and the state is read off the box). It is
// the switch's only owner; nothing in code subscribes to it.
// Programmatic SetChecked (in syncDetailActions) never publishes, so
// syncing the box to the roster never re-fires this.
func (p *Plugins) toggleSelectedPluginEnabled() {
	if p.selected == "" || p.enabledBox == nil {
		return
	}
	on := false
	for _, i := range p.enabledBox.SelectedIndexes() {
		if i == 0 {
			on = true
		}
	}
	p.setEnabledPlugin(p.selected, on)
}

// setEnabledPlugin drives the detail Stop/Disable/Enable buttons (and the
// Enabled checkbox) for one row id: it talks to the server (POST
// /plugins/enable or /plugins/disable on a background goroutine) while
// the lifecycle buttons go busy against double presses. Success needs no
// UI work: the server publishes pluginregistrations.updated, whose
// delivery re-renders the detail through renderDetail. Failure lands on
// the detail banner and the page alert strip until the next delivery
// replaces it. Human-facing text uses the row's name, never the id.
func (p *Plugins) setEnabledPlugin(id string, on bool) {
	if id == "" {
		return
	}
	if p.setEnabledHook != nil {
		p.setEnabledHook(id, on)
		return
	}
	display := p.displayName(id)
	p.setLifecycleBusy(true)
	cfg := appsettings.Load()
	go func() {
		client, err := pluginadmin.New(cfg.ServerURL, cfg.DataToken())
		if err == nil {
			if on {
				_, err = client.Enable(context.Background(), id)
			} else {
				_, err = client.Disable(context.Background(), id)
			}
		}
		p.enqueue(func() {
			p.setLifecycleBusy(false)
			if err == nil {
				p.clearAlert()
				return
			}
			msg := "Switch failed: " + err.Error()
			if errors.Is(err, pluginadmin.ErrUnauthorized) {
				msg = "Not authorized — needs the system_admin role."
			}
			if p.detMsg != nil {
				p.detMsg.SetText(msg)
			}
			p.showAlert("Switch "+display, msg)
		})
	}()
}

// setApprovedPlugin drives the detail Approve/Reject buttons for one row
// id: it talks to the server (POST /plugins/approve on a background
// goroutine) while the lifecycle buttons go busy against double presses.
// Success needs no UI work: the server publishes
// pluginregistrations.updated, whose delivery re-renders the detail
// through renderDetail. Failure lands on the detail banner and the page
// alert strip until the next delivery replaces it. Human-facing text
// uses the row's name, never the id.
func (p *Plugins) setApprovedPlugin(id string, approved bool) {
	if id == "" {
		return
	}
	verb := "Approve"
	if !approved {
		verb = "Reject"
	}
	display := p.displayName(id)
	p.setLifecycleBusy(true)
	cfg := appsettings.Load()
	go func() {
		client, err := pluginadmin.New(cfg.ServerURL, cfg.DataToken())
		if err == nil {
			_, err = client.SetApproved(context.Background(), id, approved)
		}
		p.enqueue(func() {
			p.setLifecycleBusy(false)
			if err == nil {
				p.clearAlert()
				return
			}
			msg := verb + " failed: " + err.Error()
			if errors.Is(err, pluginadmin.ErrUnauthorized) {
				msg = "Not authorized - needs the system_admin role."
			}
			if p.detMsg != nil {
				p.detMsg.SetText(msg)
			}
			p.showAlert(verb+" "+display, msg)
		})
	}()
}

// setLifecycleBusy freezes the detail lifecycle buttons while a
// request is in flight - both as working state and against double
// presses. Nil guards headless tests that drive selection without the
// full chrome.
func (p *Plugins) setLifecycleBusy(busy bool) {
	for _, b := range []*inputs.Button{p.btnRestart, p.btnStop, p.btnStart, p.btnDisable, p.btnEnable, p.btnApprove, p.btnReject, p.btnUnregister, p.btnReviewSchema} {
		if b != nil {
			b.SetEnabled(!busy)
		}
	}
	if p.enabledBox != nil {
		p.enabledBox.SetEnabled(!busy)
	}
}

// showAlert raises the page alert strip with a titled error: the single
// fan-in every action failure reports through, so one strip covers
// Restart, Stop, Start, Disable, Enable and config save. Success paths
// and selection changes clear it via clearAlert — a resolved failure
// must never trail the page.
func (p *Plugins) showAlert(title, msg string) {
	if p.alert == nil {
		return
	}
	catalog.ApplyVariant(p.alert, "NotificationList", "Stack")
	p.alert.SetSeverity(inputs.NoticeError)
	p.alert.SetTitle(title)
	p.alert.SetBody(msg)
	p.alert.Show()
}

// clearAlert collapses the page alert strip.
func (p *Plugins) clearAlert() {
	if p.alert == nil {
		return
	}
	p.alert.Hide()
}

// syncDetailActions matches the detail header buttons to lifecycle and
// trust state: a rejected plugin offers Approve only (rehabilitation);
// a pending one offers Approve and Reject; Unregister shows wherever a
// registration exists to withdraw (rowUnregisterable); an approved one takes the
// lifecycle set (connected+enabled: Restart and Stop; enabled but
// offline: Start and Disable; disabled: Enable only). Review schema shows
// only for a needs-schema row, whatever its verdict, since the proposal
// waits on the operator either way. Buttons that
// cannot act hide - absent, never greyed.
func (p *Plugins) syncDetailActions() {
	row, ok := p.rows[p.selected]
	verdict := ""
	if ok {
		verdict = rowVerdict(row.row)
	}
	running := ok && verdict == "" && row.row.Connected && rowEnabled(row.row)
	stopped := ok && verdict == "" && !row.row.Connected && rowEnabled(row.row)
	disabled := ok && verdict == "" && !rowEnabled(row.row)
	setVisible := func(b *inputs.Button, v bool) {
		if b != nil {
			b.Base().SetVisible(v)
		}
	}
	setVisible(p.btnRestart, running)
	setVisible(p.btnStop, running)
	setVisible(p.btnStart, stopped)
	setVisible(p.btnDisable, stopped)
	setVisible(p.btnEnable, disabled)
	setVisible(p.btnApprove, ok && verdict != "")
	setVisible(p.btnReject, ok && verdict == "pending")
	setVisible(p.btnUnregister, ok && rowUnregisterable(row.row))
	setVisible(p.btnReviewSchema, ok && rowNeedsSchema(row.row))
	// The Enabled switch always shows and always mirrors the roster
	// switch. SetChecked writes the map without publishing, so syncing
	// here never re-fires the SubscribeChanged toggle above.
	if ok && p.enabledBox != nil {
		p.enabledBox.SetChecked(rowEnabled(row.row))
	}
}

// cardRowFromRecord decodes a delivered row's Record into the cached-config
// shape. The Record carries the decoded GraphQL node, so a JSON round-trip
// lands every projected column on its tag; normalizeJSON downstream
// tolerates text-vs-jsonb shapes either way.
//
// Decode also normalizes liveness: a fresh heartbeat overrides a stale
// connected=false (the server's socket flag observably lags exclusive
// handlers still routing), so titles, Start/Restart, and live describe all
// read one effective state downstream.
func cardRowFromRecord(record map[string]any) pluginConfigRow {
	var row pluginConfigRow
	if len(record) == 0 {
		return row
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return row
	}
	_ = json.Unmarshal(raw, &row)
	row.Connected = pluginLive(row, time.Now())
	return row
}

// ── Detail: Configure ──────────────────────────────────────────────────
// The detail Configure tab hosts the schema-driven form (cards.PluginConfig)
// built through the same scalar editors the designer inspector uses.
// Selecting a plugin seeds the cached schema and loads the live one when
// connected ("<name>.config.describe"); offline plugins show the cached
// registration row read-only. Saving goes to the live plugin
// ("<name>.config.set"), which validates, persists to its ini file, and
// reports whether a restart is needed — the detail Restart button then
// bounces it. A plugin declaring no schema gets no Configure tab at all
// (syncConfigTab), never an empty one.

// loadLiveConfig replaces the detail form's cached schema with the live
// plugin's describe. Offline or schema-less plugins keep the cached form.
func (p *Plugins) loadLiveConfig() {
	row := p.detRow
	name := row.Name
	if name == "" || p.detForm == nil {
		return
	}
	if !row.Connected {
		fields, values, secrets := parseCachedConfig(row)
		p.detForm.SetSchema(fields, values, secrets, false)
		p.detForm.SetStatus("Plugin offline — cached values.")
		return
	}
	p.detForm.SetStatus("Loading live configuration…")
	cfg := appsettings.Load()
	go func() {
		client, err := pluginadmin.New(cfg.ServerURL, cfg.DataToken())
		var desc pluginadmin.PluginConfigDescribe
		if err == nil {
			desc, err = client.DescribeConfig(context.Background(), name)
		}
		p.enqueue(func() {
			if err != nil {
				if errors.Is(err, pluginadmin.ErrNotConnected) {
					fields, values, secrets := parseCachedConfig(p.detRow)
					p.detForm.SetSchema(fields, values, secrets, false)
					p.detForm.SetStatus(unconfiguredStatus(p.detRow))
					return
				}
				msg := "Couldn't load: " + err.Error()
				p.detForm.SetStatus(msg)
				p.showAlert("Load "+name+" config", msg)
				return
			}
			p.detForm.SetSchema(desc.Fields, desc.Values, desc.SecretsSet, true)
			p.detForm.SetEditable(true)
			p.detForm.SetStatus("")
			p.syncConfigTab(len(desc.Fields))
		})
	}()
}

// unconfiguredStatus names why a connected plugin serves no live
// configuration: it is alive but claims no config handler — normally
// needs-configuration, reported with the row's own reason. A truly
// handlerless version (or a row with no status at all) falls back to the
// honest generic instead of crying offline.
func unconfiguredStatus(row pluginConfigRow) string {
	if row.StatusMessage != "" {
		return "Needs configuration — cached values. " + row.StatusMessage
	}
	if row.Status != "" && row.Status != "ready" {
		return "Needs configuration (" + row.Status + ") — cached values."
	}
	return "Plugin has no live configuration — cached values."
}

// savePluginConfig writes pending edits to the live plugin and reports
// the outcome on the form, revealing Restart when a restart is needed.
func (p *Plugins) savePluginConfig(pending map[string]any) {
	name := p.detRow.Name
	if name == "" || p.detForm == nil {
		return
	}
	p.detForm.SetSaving(true)
	p.detForm.SetStatus("Saving…")
	cfg := appsettings.Load()
	go func() {
		client, err := pluginadmin.New(cfg.ServerURL, cfg.DataToken())
		var res pluginadmin.PluginConfigResult
		if err == nil {
			res, err = client.SetConfig(context.Background(), name, pending)
		}
		p.enqueue(func() {
			p.detForm.SetSaving(false)
			if err != nil {
				msg := "Save failed: " + err.Error()
				p.detForm.SetStatus(msg)
				p.showAlert("Save "+name+" config", msg)
				return
			}
			p.clearAlert()
			p.detForm.MarkSaved(res)
			msg := res.Message
			if res.RestartRequired {
				// A live save means connected, so the detail already offers
				// Restart — re-sync to hold the invariant if anything hid it.
				p.syncDetailActions()
				if msg == "" {
					msg = "Saved. Restart the plugin to apply."
				}
			} else if msg == "" {
				msg = "Saved."
			}
			p.detForm.SetStatus(msg)
		})
	}()
}

// configCardTitle names an accordion "name version — state", giving an
// unconfigured or switched-off plugin a visible reason without opening
// it. Disabled wins over liveness: a disabled-but-connected plugin is
// about to stop, so the switch state is the honest headline. The trust
// verdict wins over both: a pending or rejected plugin's headline names
// the verdict, so it reads refused or waiting even while connected.
func configCardTitle(row pluginConfigRow) string {
	title := row.Name
	if row.Version != "" {
		title += " " + row.Version
	}
	if v := rowVerdict(row); v != "" {
		return title + " — " + v
	}
	if !rowEnabled(row) {
		return title + " — disabled"
	}
	state := row.Status
	if state == "" || state == "ready" {
		state = "connected"
	}
	if !row.Connected {
		state = "offline"
	}
	return title + " — " + state
}

// cardStatusLine is the card's status line: the server's message while
// live; the relay About board's staleness banner while stopped but wanted
// on ("Stopped 2 h 14 m ago — showing cached values"), so a dead plugin's
// figures read last-reported instead of live. Disabled wins the same way
// it wins the title, but it banners the switch instead of staying silent:
// an approved verdict with no badge otherwise reads as "fine" while the
// server refuses the plugin's subscriptions.
func cardStatusLine(row pluginConfigRow, now time.Time) string {
	if v := rowVerdict(row); v == "rejected" {
		line := "Rejected by the administrator - re-registrations are refused."
		if row.RejectedAttempts != nil && *row.RejectedAttempts > 0 {
			line += " Refused attempts since the verdict: " + fmt.Sprintf("%d", *row.RejectedAttempts) + "."
		}
		return line
	}
	if v := rowVerdict(row); v == "pending" {
		return "Awaiting administrator approval - recorded, receiving no work."
	}
	if rowVerdict(row) == "" && !rowEnabled(row) {
		line := "Disabled by the operator — approved, but receiving no work until enabled."
		if row.StatusMessage != "" {
			return line + " " + row.StatusMessage
		}
		return line
	}
	if rowEnabled(row) && !row.Connected {
		banner := "Stopped — showing cached values."
		if ago, ok := stoppedAgo(row, now); ok {
			banner = "Stopped " + ago + " ago — showing cached values."
		}
		if row.StatusMessage != "" {
			return banner + " " + row.StatusMessage
		}
		return banner
	}
	return row.StatusMessage
}

// stoppedAgo reports how long since the row's last heartbeat ("2 h 14 m"),
// false when LastSeenAt parses as nothing. now is a parameter (not
// time.Now inside) so tests pin the text without sleeping — the same
// seam pluginLive uses.
func stoppedAgo(row pluginConfigRow, now time.Time) (string, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", time.DateTime} {
		if t, err := time.Parse(layout, row.LastSeenAt); err == nil {
			d := now.Sub(t)
			if d < 0 {
				d = 0
			}
			return shortDuration(d), true
		}
	}
	return "", false
}

// shortDuration renders d in whole units ("2 h 14 m", "3 d", "20 s") for
// the staleness banner. Two units only where both carry news — a stopped
// "2 h 0 m" ago reads worse than "2 h".
func shortDuration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	secs := int(d.Seconds()) % 60
	switch {
	case days > 0:
		if hours > 0 {
			return fmt.Sprintf("%d d %d h", days, hours)
		}
		return fmt.Sprintf("%d d", days)
	case hours > 0:
		if mins > 0 {
			return fmt.Sprintf("%d h %d m", hours, mins)
		}
		return fmt.Sprintf("%d h", hours)
	case mins > 0:
		return fmt.Sprintf("%d m", mins)
	default:
		return fmt.Sprintf("%d s", secs)
	}
}

// parseCachedConfig decodes a row's cached config columns into the form's
// schema. Unparseable columns read as no schema rather than an error:
// the server caches verbatim and an older row may predate the columns.
func parseCachedConfig(row pluginConfigRow) ([]pluginadmin.PluginConfigField, map[string]any, map[string]bool) {
	var fields []pluginadmin.PluginConfigField
	if raw := normalizeJSON(row.ConfigSchema); len(raw) > 0 {
		_ = json.Unmarshal(raw, &fields)
	}
	values := map[string]any{}
	if raw := normalizeJSON(row.Config); len(raw) > 0 {
		_ = json.Unmarshal(raw, &values)
	}
	secrets := map[string]bool{}
	if raw := normalizeJSON(row.ConfigSecretsSet); len(raw) > 0 {
		_ = json.Unmarshal(raw, &secrets)
	}
	return fields, values, secrets
}

// normalizeJSON tolerates a column arriving as a JSON string (text
// columns surface quoted) or as raw JSON (jsonb surfaces an object).
func normalizeJSON(raw json.RawMessage) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if s == "" {
			return nil
		}
		return []byte(s)
	}
	return []byte(raw)
}

// ── Plugin views ─────────────────────────────────────────────────────────
// Plugins that serve view docs (see app/views) render them on the detail
// About tab through the shared GlimmerView renderer — the same renderer
// the tickets page mounts for descriptor bottom views. Ids are prefixed per
// plugin so docs never collide with each other or the compiled page.
//
// PluginViewDocs is the doc source seam: nil (the default) means no
// plugin serves docs and every card hides its view. Tests and future
// server plumbing supply it. v1 controller resolves host commands only
// ("refresh"); plugin-prefixed commands proxy through the reverse-RPC
// transport below — status display needs no commands, so docs render
// fully while their actions wait.

// PluginViewDocs, when non-nil, supplies one view doc per plugin name
// for the card views below.
var PluginViewDocs func() map[string]*views.Doc

// PluginViewCall performs one proxied view command against its reverse-RPC
// handler, returning the human line the card shows. Overridden in tests;
// the default carries the user's own bearer.
var PluginViewCall func(ctx context.Context, handler string, args []any) (string, error) = callPluginViewCommand

func callPluginViewCommand(ctx context.Context, handler string, args []any) (string, error) {
	cfg := appsettings.Load()
	client := gql.New(cfg.ServerURL, cfg.DataToken())
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, err := client.PluginCall(ctx, handler, map[string]any{"args": args})
	if err != nil {
		return "", err
	}
	var out struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Message) == "" {
		return "ok", nil
	}
	return out.Message, nil
}

// syncDetailView matches the About tab's served view to the selected
// plugin: no doc (or no seam) hides the view, a changed doc remounts it.
// The selection supplies the plugin name, so views follow renames and
// removals with the detail itself — no separate reconciliation pass.
func (p *Plugins) syncDetailView() {
	if PluginViewDocs == nil {
		p.mountDetailView(nil, false)
		return
	}
	p.mountDetailView(PluginViewDocs()[p.selectedName()], false)
}

// mountDetailView mounts doc in the About tab's view (or clears it on
// nil), building the controller that resolves its wires. A doc pointer
// the tab already shows is left alone unless force rebuilds it — the
// view's refresh command passes force, row updates don't. Every mount
// pushes the selected row into the view's push-only scopes, so served
// status views render the registration values with no fetch of their own.
func (p *Plugins) mountDetailView(doc *views.Doc, force bool) {
	if p.aboutView == nil {
		return
	}
	if doc == nil {
		p.viewDoc = nil
		p.aboutView.Base().SetVisible(false)
		if p.aboutMsg == nil {
			return
		}
		if p.selected == "" {
			p.aboutMsg.SetText("Select a plugin to inspect it.")
		} else {
			p.aboutMsg.SetText("No panel served by " + p.selectedName() + ".")
		}
		return
	}
	if p.aboutMsg != nil {
		p.aboutMsg.SetText("")
	}
	p.aboutView.Base().SetVisible(true)
	if p.viewDoc == doc && !force {
		return
	}
	if p.viewReg == nil {
		p.viewReg = catalog.New()
		projectwidgets.RegisterAll(p.viewReg)
	}
	name := p.selectedName()
	p.viewDoc = doc
	if p.viewScope != nil {
		p.viewScope.Close()
	}
	cmds := p.commands
	if cmds == nil {
		cmds = viewCommands(p)
	}
	scope := views.NewScope(cmds, p.aboutView)
	scope.Bind("refresh", func([]any) { p.mountDetailView(PluginViewDocs()[p.selectedName()], true) })
	scope.Fallback(views.Proxy(views.DottedIDs, func(handler string, args []any) (string, error) {
		return PluginViewCall(context.Background(), handler, args)
	}, func(line string) {
		p.enqueue(func() {
			if p.aboutMsg != nil {
				p.aboutMsg.SetText(line)
			}
		})
	}))
	p.viewScope = scope
	p.aboutView.SetViewDoc(views.PrefixIDs(doc, "view-"+name+"/"), p.viewReg, scope)
	p.aboutView.SetRow(cardRowMap(p.detRow))
}

// refreshMetrics fans the fleet charts' frames out to everything derived:
// latest per-plugin CPU/memory, roster memory/cpu/share texts, the fleet
// header, the top-offender alert, the Health stats and the fleet
// comparison. Empty frames (charts not yet fetched) leave every previous
// value standing — absence of telemetry is never rendered as zero.
func (p *Plugins) refreshMetrics() {
	// The count needs no telemetry: refresh it every pass so the header
	// never waits on the charts' first fetch to paint.
	p.setFleetCount(len(p.rows))
	if p.healthCPU == nil || p.healthMem == nil {
		return
	}
	cpu := latestByPlugin(p.healthCPU)
	mem := latestByPlugin(p.healthMem)
	if len(cpu) == 0 && len(mem) == 0 {
		return
	}
	p.cpuByName, p.memByName = cpu, mem
	var totalMem float64
	for _, rr := range p.rows {
		if rr == nil {
			continue
		}
		// Health frames are grouped by plugin name server-side; the
		// roster maps are keyed by row id, so join through the row.
		if v, ok := cpu[rr.row.Name]; ok && rr.sub != nil {
			rr.sub.SetText(rr.row.Version + " · " + formatCPU(v) + " cpu")
		}
		if v, ok := mem[rr.row.Name]; ok && rr.mem != nil {
			rr.mem.SetText(formatBytes(v))
		}
		totalMem += mem[rr.row.Name]
	}
	p.refreshDetailHealth()
	p.refreshCompare(totalMem)
	p.applyRosterView()
}

// refreshDetailHealth recomputes the Health tab's stat strip for the
// selected plugin from the fleet charts' frames: current and peak CPU,
// current memory, and growth since the window opened.
func (p *Plugins) refreshDetailHealth() {
	if p.selected == "" || p.healthCPU == nil || p.healthMem == nil {
		return
	}
	// Series are grouped by plugin name; selection holds the row id.
	name := p.selectedName()
	if name == "" {
		return
	}
	cpuNums := frameNums(p.healthCPU, name)
	memNums := frameNums(p.healthMem, name)
	setStat := func(i int, text string) {
		if p.healthStats[i] != nil {
			p.healthStats[i].SetText(text)
		}
	}
	if len(cpuNums) > 0 {
		peak := cpuNums[0]
		for _, v := range cpuNums[1:] {
			if v > peak {
				peak = v
			}
		}
		setStat(0, formatCPU(cpuNums[len(cpuNums)-1])+" of a core")
		setStat(1, formatCPU(peak))
	} else {
		setStat(0, "—")
		setStat(1, "—")
	}
	if len(memNums) > 0 {
		first, last := memNums[0], memNums[len(memNums)-1]
		setStat(2, formatBytes(last))
		growth := last - first
		if growth >= 0 {
			setStat(3, "+"+formatBytes(growth))
		} else {
			setStat(3, "−"+formatBytes(-growth))
		}
	} else {
		setStat(2, "—")
		setStat(3, "—")
	}
}

// refreshCompare fills the five fleet-comparison rows with the top memory
// holders, bars scaled to the leader. Fewer than five plugins leaves the
// spare rows hidden.
func (p *Plugins) refreshCompare(totalMem float64) {
	type holder struct {
		name string
		mem  float64
	}
	var holders []holder
	for _, key := range p.order {
		if rr, ok := p.rows[key]; ok && rr.row.Connected {
			holders = append(holders, holder{rr.row.Name, p.memByName[rr.row.Name]})
		}
	}
	sort.Slice(holders, func(i, j int) bool {
		if holders[i].mem != holders[j].mem {
			return holders[i].mem > holders[j].mem
		}
		return holders[i].name < holders[j].name
	})
	top := 0.0
	if len(holders) > 0 {
		top = holders[0].mem
	}
	for i := range p.compareRows {
		row := p.compareRows[i]
		if row == nil || row.root == nil || row.name == nil || row.bar == nil || row.value == nil {
			continue
		}
		if i >= len(holders) {
			row.root.Base().SetVisible(false)
			continue
		}
		row.root.Base().SetVisible(true)
		row.name.SetText(holders[i].name)
		row.value.SetText(formatBytes(holders[i].mem))
		row.bar.Value = 0
		if top > 0 {
			row.bar.Value = holders[i].mem / top
		}
	}
}

// latestByPlugin reads each frame's last primary-value point, keyed by
// the frame's group name (the plugin). Frames name their group; a frame
// without one falls back to a "plugin" string column when present.
func latestByPlugin(c *charts.Chart) map[string]float64 {
	out := map[string]float64{}
	if c == nil {
		return out
	}
	col := gqlsource.PrimaryValueColumn(c.Query)
	for _, fr := range c.Frames() {
		key := fr.Name
		if key == "" {
			if f, ok := fr.Field("plugin"); ok && f.Len() > 0 {
				key = f.Str(f.Len() - 1)
			}
		}
		if key == "" {
			continue
		}
		if vf, ok := fr.Field(col); ok && vf.Len() > 0 {
			out[key] = vf.Num(vf.Len() - 1)
		}
	}
	return out
}

// frameNums returns a frame's full primary-value series for one plugin,
// empty when the chart has not fetched it yet.
func frameNums(c *charts.Chart, plugin string) []float64 {
	if c == nil {
		return nil
	}
	col := gqlsource.PrimaryValueColumn(c.Query)
	for _, fr := range c.Frames() {
		key := fr.Name
		if key == "" {
			if f, ok := fr.Field("plugin"); ok && f.Len() > 0 {
				key = f.Str(f.Len() - 1)
			}
		}
		if key != plugin {
			continue
		}
		if vf, ok := fr.Field(col); ok && vf.Len() > 0 {
			return vf.Nums
		}
	}
	return nil
}

// configureTab is the Configure tab's place in the detail tabs, fixed by the
// page's Build (About, Health, Configure, Activity, Access).
const configureTab = 2

// syncConfigTab keeps the Configure tab matched to the schema: present
// with a field count, absent without one — never an empty tab. It hides the
// tab rather than removing it, so no other tab changes place.
func (p *Plugins) syncConfigTab(nfields int) {
	if p.detTabs == nil {
		return
	}
	p.detTabs.SetTabHidden(configureTab, nfields <= 0)
	if nfields > 0 {
		p.detTabs.SetTabLabel(configureTab, fmt.Sprintf("Configure %d", nfields))
	}
}

// formatBytes renders RSS bytes the roster's way: whole MB, one-decimal
// GB, matching the detail Health strip exactly.
func formatBytes(b float64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", b/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0f MB", b/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", b/(1<<10))
	default:
		return fmt.Sprintf("%.0f B", b)
	}
}

// formatCPU renders percent-of-one-core the roster's way: whole above ten,
// one decimal below ("12%", "0.3%").
func formatCPU(v float64) string {
	if v >= 10 {
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.1f%%", v)
}

// cardRowMap renders a row as the string-keyed map push-only scopes
// consume: the JSON round-trip lands every projected column on its tag,
// and secret-carrying columns arrive redacted exactly as the server sent
// them (secret values never leave the plugin process).
func cardRowMap(row pluginConfigRow) map[string]any {
	raw, err := json.Marshal(row)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// openAccessRequests opens the approvals page over this one. It is a method
// so the glimmer file's Clicked wire is the reader's `recv.Method()` shape;
// a bare function call there would be dropped on the next designer save.
func (p *Plugins) openAccessRequests() {
	dlg, _ := core.FindByID(p, "access-requests-dialog").(*dialogs.Dialog)
	page, _ := core.FindByID(p, "access-requests").(*AccessRequests)
	if dlg == nil || page == nil {
		return
	}
	page.refresh()
	dlg.Show(pickerBounds(p))
}

// rowNeedsSchema reports whether the plugin announced a schema proposal the
// operator has not applied yet: the server reports it as status needs-schema.
func rowNeedsSchema(row pluginConfigRow) bool { return row.Status == "needs-schema" }
