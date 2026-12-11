package pages

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/gpuqueue"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// GpuQueue is the root widget defined by gpu_queue.glimmer.go: one tree of
// the machine's compute resources and what is resident, routed, running and
// queued on each. Build() (in that file) lays out the initial child tree;
// the behaviour below fills it from mci's gpu.queue reply.
//
// The tree reads top to bottom as a question and its answer. A resource is a
// card (by display name), CPU, Cloud, Unassigned or Waiting. Under a card:
// Resident (the skills it keeps loaded), Routes here (the placement rules
// that name it), Running, and Queued in drain order. Every queued row shows
// the resources that would take it (the Fits cell), and the detail pane
// beside the tree spells out why each resource does or does not.
//
// **invariant:** the server is truth. Nothing here reorders, re-targets or
// edits rules locally: every change is one call to mci, and the tree
// re-renders from the reply (or from the next fetch). A refusal reads in the
// status line and leaves the tree as the server last said it.
// **invariant:** widget state is mutated only on the UI goroutine — fetch
// and mutation goroutines marshal every change through pendingUI, drained by
// Update each frame (the Models discipline).
// **invariant:** rows maps every live tree node to what it stands for; it is
// replaced wholesale by each render, so a node from an earlier render maps
// to nothing and a gesture on it (a drag started before a poll rebuilt the
// tree) refuses instead of acting on a stale row.
type GpuQueue struct {
	*core.BaseWidget

	pendingUI chan func()
	cfg       appsettings.Settings

	// view is the last server picture: the fetch, with moves and retargets
	// replacing its running and queued lists.
	view gpuqueue.View
	// rows maps tree nodes to their meaning (see the type invariant).
	rows map[*inputs.TreeNode]gpuRow
	// sel is what the detail pane shows.
	sel gpuSelection
	// status is the last status-line text.
	status string
	// pollStop ends the refresh ticker; nil while the page is hidden.
	pollStop func()
	// presence gates loads while the shell hides this tab: with mci
	// absent a hidden tab does not load. Nil (standalone pages, older
	// tests) means ungated — the page loads exactly as before.
	presence *PresenceWatcher

	// TicketRoutes opens a job's ticket, keyed by ticket kind
	// ("sfttrainings" → the Training page). A kind with no route hides
	// the link: the shell has no surface that opens that kind by id.
	TicketRoutes map[string]func(id string)
}

// gpuPollInterval is the visible-page refresh: the sampler probes every 5s
// server-side, so 15s redraws smooth lines without hammering /plugin/ while
// the page is on screen (the ticker runs only while it shows).
const gpuPollInterval = 15 * time.Second

// Pool keys name the resources a row can sit under. Cards are "gpu<N>" by
// index — the same names the server's fits use for their resources.
const (
	gpuPoolCPU        = "cpu"
	gpuPoolCloud      = "cloud"
	gpuPoolUnassigned = "unassigned"
	gpuPoolWaiting    = "waiting"
)

// gpuRowKind says what a tree row stands for.
type gpuRowKind int

const (
	gpuRowResource gpuRowKind = iota + 1
	gpuRowGroup
	gpuRowResident
	gpuRowRule
	gpuRowRunning
	gpuRowQueued
	gpuRowParked
)

// The groups under a resource.
const (
	gpuGroupResident = "resident"
	gpuGroupRoutes   = "routes"
	gpuGroupRunning  = "running"
	gpuGroupQueued   = "queued"
)

// gpuRow is what one tree node means: the resource it sits under and, by
// kind, its group, job key, rule index or resident skill.
type gpuRow struct {
	kind  gpuRowKind
	pool  string
	group string
	key   string
	rule  int
	skill string
}

// gpuSelKind says what the detail pane shows.
type gpuSelKind int

const (
	gpuSelNone gpuSelKind = iota
	gpuSelJob
	gpuSelCard
	gpuSelRule
)

// gpuSelection is the detail pane's subject: a job by key, a card by pool
// key, or a rule by index (-1 for one not yet saved).
type gpuSelection struct {
	kind gpuSelKind
	pool string
	key  string
	rule int
}

// The detail stack's pages, in the order Build adds them.
const (
	gpuPageJob = iota
	gpuPageCard
	gpuPageRule
)

// NewGpuQueue constructs a GpuQueue: seeds the base widget, runs Build() to
// install the designer-defined layout, then performs the wiring Build
// cannot declare. Nothing is fetched until the page first shows.
func NewGpuQueue() *GpuQueue {
	gpuQueue := &GpuQueue{
		BaseWidget: core.NewBaseWidget("gpu-queue"),
		pendingUI:  make(chan func(), 64),
		cfg:        appsettings.Load(),
		rows:       map[*inputs.TreeNode]gpuRow{},
	}
	gpuQueue.Hints.StretchH, gpuQueue.Hints.StretchV = 1, 1
	gpuQueue.Build()
	gpuQueue.mountRuleForm()
	gpuQueue.wire()
	return gpuQueue
}

// mountRuleForm adds the rule editor as the detail view's third tab. It is
// mounted here rather than declared in Build() because the form is a card
// with a constructor that takes its id (it needs its host's targets and
// handlers, so it is not on the designer palette), and a Build() that names
// a constructor the catalog does not know cannot be parsed headless — the
// designer, the page check and the render sweep would all skip the page.
// The card's own fields are its glimmer file's; this only seats it.
func (g *GpuQueue) mountRuleForm() {
	if stack := g.detailStack(); stack != nil {
		stack.AddTab("Rule", cards.NewGpuRuleForm("gpu-rule-card"))
	}
}

// Update drains the work goroutines marshalled onto the UI thread.
func (g *GpuQueue) Update() {
	for {
		select {
		case fn := <-g.pendingUI:
			fn()
		default:
			g.BaseWidget.Update()
			return
		}
	}
}

// post marshals fn back to the UI thread (run by Update).
func (g *GpuQueue) post(fn func()) { g.pendingUI <- fn }

// wire connects what Build declares: the charts' layers, the tree's
// gestures, the header buttons, the rule form, and the page lifecycle.
func (g *GpuQueue) wire() {
	g.wireCharts()
	g.wireTree()
	if b, ok := core.FindByID(g, "gpu-reload").(*inputs.Button); ok {
		b.SubscribeClicked(g.load)
	}
	if b, ok := core.FindByID(g, "gpu-new-rule").(*inputs.Button); ok {
		b.SubscribeClicked(func() { g.showRule(-1) })
	}
	if l, ok := core.FindByID(g, "gpu-ticket-link").(*inputs.Link); ok {
		l.SubscribeClicked(g.openTicket)
	}
	if f := g.ruleForm(); f != nil {
		f.SubscribeSaved(g.saveRule)
		f.SubscribeDeleted(g.deleteRule)
	}
	// The poll runs only while the page shows: OnAppear starts it and
	// loads at once, OnDisappear pauses it, OnUnmount ends it for good.
	g.OnAppear = func() {
		g.load()
		g.startPoll()
	}
	g.OnDisappear = g.stopPoll
	g.OnUnmount = g.stopPoll
}

// wireCharts gives the three strip charts and the card sparklines their
// layers; Build declares the charts and their titles.
func (g *GpuQueue) wireCharts() {
	for id, y := range map[string]string{
		"gpu-chart-util": "util", "gpu-chart-mem": "mem", "gpu-chart-spill": "spill",
		"gpu-card-spark": "v", "gpu-card-spark-mem": "v", "gpu-card-spark-temp": "v",
	} {
		if ch, ok := core.FindByID(g, id).(*charts.Chart); ok {
			ch.Layers = []charts.Layer{{Mark: charts.MarkLine, X: "t", Y: y}}
		}
	}
}

// ---- lifecycle and fetching ------------------------------------------------

// SetPresenceWatcher attaches the shell's mci presence watcher. While it
// reports absent the page starts no loads — neither the appear-load nor
// the poll tick. Nil clears the gate (standalone use loads
// unconditionally).
func (g *GpuQueue) SetPresenceWatcher(w *PresenceWatcher) {
	g.presence = w
}

// mciAllowed reports whether the page may start a load: the hidden tab
// does not load, so with mci absent every load entry point holds.
func (g *GpuQueue) mciAllowed() bool {
	return g.presence == nil || g.presence.Present()
}

// load fetches the whole page in one call. A failed fetch raises the
// banner and keeps the last render — one failed poll must not blank an
// hour of lines.
func (g *GpuQueue) load() {
	if !g.mciAllowed() {
		return
	}
	cfg := g.cfg
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		v, err := gpuqueue.Fetch(ctx, cfg)
		g.post(func() { g.applyFetch(v, err) })
	}()
}

// applyFetch lands a fetch on the UI thread.
func (g *GpuQueue) applyFetch(v gpuqueue.View, err error) {
	if err != nil {
		g.setBanner(true)
		g.setStatus(reviewOpStatus("load the gpu queue", "reload", err))
		return
	}
	g.setBanner(false)
	if v.Queued == nil {
		v.Queued = []gpuqueue.QueuedJob{}
	}
	g.view = v
	g.render()
	g.setStatus("")
}

// startPoll refreshes while the page shows. Idempotent: showing the page
// twice never stacks tickers.
func (g *GpuQueue) startPoll() {
	if g.pollStop != nil {
		return
	}
	stop := make(chan struct{})
	g.pollStop = func() { close(stop) }
	go func() {
		t := time.NewTicker(gpuPollInterval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				g.post(g.load)
			}
		}
	}()
}

// stopPoll ends the refresh ticker when the page hides.
func (g *GpuQueue) stopPoll() {
	if g.pollStop != nil {
		g.pollStop()
		g.pollStop = nil
	}
}

// setStatus writes the status line in the header.
func (g *GpuQueue) setStatus(s string) {
	g.status = s
	if l, ok := core.FindByID(g, "gpu-status").(*inputs.Label); ok {
		l.SetText(s)
	}
}

// setBanner shows or hides the "mci is not answering" alert.
func (g *GpuQueue) setBanner(show bool) {
	a, ok := core.FindByID(g, "gpu-banner").(*inputs.NotificationList)
	if !ok {
		return
	}
	if show {
		a.ShowError("mci is not answering. The GPU queue cannot be read.")
	} else {
		a.Hide()
	}
}

// ---- pools: which resource a job sits under --------------------------------

// gpuResource is one resource's slice of the picture.
type gpuResource struct {
	key     string
	card    *gpuqueue.GPUInfo // nil for CPU, Cloud, Unassigned, Waiting
	running []gpuqueue.RunningJob
	queued  []gpuqueue.QueuedJob
}

// gpuPoolKey is the pool key for a card index.
func gpuPoolKey(idx int) string { return fmt.Sprintf("gpu%d", idx) }

// gpuCardOf resolves a card pool key to its index; false for the other
// pools (parsing "cpu" into -1 is what once rendered a phantom card).
func gpuCardOf(pool string) (int, bool) {
	var idx int
	if _, err := fmt.Sscanf(pool, "gpu%d", &idx); err != nil || idx < 0 {
		return 0, false
	}
	return idx, true
}

// gpuCardPoolByUUID is the pool of the card a UUID names, or fallback when
// the inventory does not list it (a pin to a card the probe no longer sees
// keeps the index it recorded).
func gpuCardPoolByUUID(uuid string, fallbackIdx int, v gpuqueue.View) string {
	if uuid != "" {
		for _, c := range v.GPUs {
			if c.UUID == uuid {
				return gpuPoolKey(c.Index)
			}
		}
	}
	return gpuPoolKey(fallbackIdx)
}

// gpuPoolOfQueued is the resource a queued job sits under. CPU and cloud
// work belong to their lanes. A pin is the person's word and names its card.
// Otherwise the server's own placement decides: Rule is the rendering of the
// rule that placed the job, and the rule's target is the card (a lane-default
// target is the card hosting that lane's resident skill). Small-lane work
// with no rule still reads on the small skill's card, as the server runs it;
// anything else with no rule reads Unassigned — "add a rule or load the
// skill", never a guessed card.
func gpuPoolOfQueued(it gpuqueue.QueuedJob, v gpuqueue.View) string {
	switch it.Lane {
	case gpuqueue.LaneCPU:
		return gpuPoolCPU
	case gpuqueue.LaneCloud:
		return gpuPoolCloud
	}
	if it.PinnedGPU {
		return gpuCardPoolByUUID(it.GPUUUID, it.GPU, v)
	}
	if pool, ok := gpuRulePool(it.Rule, v); ok {
		return pool
	}
	if it.Lane == gpuqueue.LaneSmall {
		if pool, ok := gpuLanePool(gpuqueue.LaneSmall, v); ok {
			return pool
		}
	}
	return gpuPoolUnassigned
}

// gpuRulePool resolves a placing rule's rendering to the card it targets.
func gpuRulePool(rule string, v gpuqueue.View) (string, bool) {
	if rule == "" || rule == "pin" || rule == gpuPoolUnassigned {
		return "", false
	}
	for _, r := range v.Rules {
		if r.String() != rule {
			continue
		}
		if r.GPUUUID != "" {
			for _, c := range v.GPUs {
				if c.UUID == r.GPUUUID {
					return gpuPoolKey(c.Index), true
				}
			}
			return "", false
		}
		return gpuLanePool(r.Lane, v)
	}
	return "", false
}

// gpuLanePool is the card hosting a lane's resident skill: the lane's
// default target.
func gpuLanePool(lane int, v gpuqueue.View) (string, bool) {
	for _, sk := range v.Skills {
		if sk.Lane != lane {
			continue
		}
		return gpuCardPoolByUUID(sk.GPUUUID, sk.GPU, v), true
	}
	return "", false
}

// gpuPoolOfRunning is the resource an in-flight job holds: its lane, or the
// card it recorded at takeoff.
func gpuPoolOfRunning(run gpuqueue.RunningJob) string {
	switch run.Lane {
	case gpuqueue.LaneCPU:
		return gpuPoolCPU
	case gpuqueue.LaneCloud:
		return gpuPoolCloud
	}
	return gpuPoolKey(run.GPU)
}

// gpuResources lays the picture out by resource, in display order: cards by
// index (inventoried, working, or pinned — an idle card reads as idle
// rather than missing), then Unassigned, then Waiting (keys parked on
// remote work), then CPU, then Cloud. Cloud always renders, even empty: it
// carries the allowance, so "nothing sent to cloud" and "no credential"
// read differently instead of both reading as absent.
func gpuResources(v gpuqueue.View) []gpuResource {
	byKey := map[string]*gpuResource{}
	var cardKeys []string
	card := func(key string) *gpuResource {
		if p, ok := byKey[key]; ok {
			return p
		}
		p := &gpuResource{key: key}
		byKey[key] = p
		cardKeys = append(cardKeys, key)
		return p
	}
	for i := range v.GPUs {
		g := v.GPUs[i]
		card(gpuPoolKey(g.Index)).card = &g
	}
	other := func(key string) *gpuResource {
		if p, ok := byKey[key]; ok {
			return p
		}
		p := &gpuResource{key: key}
		byKey[key] = p
		return p
	}
	place := func(key string) *gpuResource {
		if _, ok := gpuCardOf(key); ok {
			return card(key)
		}
		return other(key)
	}
	for _, run := range v.Running {
		p := place(gpuPoolOfRunning(run))
		p.running = append(p.running, run)
	}
	for _, it := range v.Queued {
		p := place(gpuPoolOfQueued(it, v))
		p.queued = append(p.queued, it)
	}
	sort.Slice(cardKeys, func(i, j int) bool {
		a, _ := gpuCardOf(cardKeys[i])
		b, _ := gpuCardOf(cardKeys[j])
		return a < b
	})
	var out []gpuResource
	for _, k := range cardKeys {
		out = append(out, *byKey[k])
	}
	if p, ok := byKey[gpuPoolUnassigned]; ok {
		out = append(out, *p)
	}
	if len(v.Parked) > 0 {
		out = append(out, gpuResource{key: gpuPoolWaiting})
	}
	if p, ok := byKey[gpuPoolCPU]; ok {
		out = append(out, *p)
	}
	cloud := gpuResource{key: gpuPoolCloud}
	if p, ok := byKey[gpuPoolCloud]; ok {
		cloud = *p
	}
	return append(out, cloud)
}

// ---- names and text --------------------------------------------------------

// gpuShortName shortens "NVIDIA GeForce RTX 5060 Ti" to "RTX 5060 Ti". An
// unknown name falls back to "GPU <idx>" — never a blank header.
func gpuShortName(name string, idx int) string {
	if short := strings.TrimSpace(strings.TrimPrefix(name, "NVIDIA GeForce ")); short != "" {
		return short
	}
	return fmt.Sprintf("GPU %d", idx)
}

// gpuCardLabels maps card indexes to display names: the short model name,
// with the index appended when two cards share a model ("RTX 5060 Ti 0" /
// " 1"). Index-suffixed only on real duplicates — a lone card never wears a
// number. extra lists indexes known only from jobs, which read "GPU <idx>".
func gpuCardLabels(gpus []gpuqueue.GPUInfo, extra []int) map[int]string {
	base := map[int]string{}
	counts := map[string]int{}
	add := func(idx int, name string) {
		if _, ok := base[idx]; ok {
			return
		}
		b := gpuShortName(name, idx)
		base[idx] = b
		counts[b]++
	}
	for _, g := range gpus {
		add(g.Index, g.Name)
	}
	for _, idx := range extra {
		add(idx, "")
	}
	out := map[int]string{}
	for idx, b := range base {
		if counts[b] > 1 {
			out[idx] = fmt.Sprintf("%s %d", b, idx)
		} else {
			out[idx] = b
		}
	}
	return out
}

// gpuPoolNames titles every pool: cards by model, the rest by fixed names.
func gpuPoolNames(pools []gpuResource, v gpuqueue.View) map[string]string {
	var extra []int
	for _, p := range pools {
		if idx, ok := gpuCardOf(p.key); ok && p.card == nil {
			extra = append(extra, idx)
		}
	}
	labels := gpuCardLabels(v.GPUs, extra)
	out := map[string]string{
		gpuPoolCPU: "CPU", gpuPoolCloud: "Cloud",
		gpuPoolUnassigned: "Unassigned", gpuPoolWaiting: "Waiting",
	}
	for idx, name := range labels {
		out[gpuPoolKey(idx)] = name
	}
	return out
}

// gpuWaitText renders seconds as a glanceable wait: 45s, 3m, 2h14m.
// Negative (clock skew between server and GUI) reads as 0s, never -3s.
func gpuWaitText(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	d := float64(int(sec))
	switch {
	case d < 60:
		return fmt.Sprintf("%ds", int(d))
	case d < 3600:
		return fmt.Sprintf("%dm", int(d/60))
	default:
		return fmt.Sprintf("%dh%dm", int(d/3600), int(d/60)%60)
	}
}

// gpuCloudText renders the allowance fragment of the Cloud row: spent
// share when budgeted, "no credential" when the lane is off — never a bare
// zero that reads as exhausted.
func gpuCloudText(cloud gpuqueue.CloudStatus) string {
	if !cloud.Budgeted {
		return "no credential"
	}
	s := fmt.Sprintf("%.0f%% of 5h spent", cloud.Share*100)
	if cloud.Refused > 0 {
		s += fmt.Sprintf(", %d deferred for budget", cloud.Refused)
	}
	return s
}

// gpuMemText renders a card's memory and load: "14.9 / 16.0 GB · 94%". A
// card that reports no capacity shows only what it reported.
func gpuMemText(c gpuqueue.GPUInfo) string {
	if c.MemTotalMB <= 0 {
		return fmt.Sprintf("%d%%", c.UtilPct)
	}
	return fmt.Sprintf("%.1f / %.1f GB · %d%%", float64(c.MemUsedMB)/1024, float64(c.MemTotalMB)/1024, c.UtilPct)
}

// gpuFitsText lists the resources that take a job: the Fits cell. Jobs the
// server sent no fits for (an older server) read blank; jobs nothing takes
// read "none".
func gpuFitsText(it gpuqueue.QueuedJob, names map[string]string) string {
	if len(it.Fits) == 0 {
		return ""
	}
	var ok []string
	for _, f := range it.Fits {
		if f.OK {
			name := names[f.Resource]
			if name == "" {
				name = f.Resource
			}
			ok = append(ok, name)
		}
	}
	if len(ok) == 0 {
		return "none"
	}
	return strings.Join(ok, ", ")
}

// gpuRuleKindText and gpuRuleSkillText render a rule's match cells: the
// empty string matches everything, which reads "any".
func gpuRuleKindText(r gpuqueue.Rule) string {
	if r.Kind == "" {
		return "any"
	}
	return r.Kind
}

func gpuRuleSkillText(r gpuqueue.Rule) string {
	if r.Skill == "" {
		return "any"
	}
	return r.Skill
}

// gpuResidentSkills lists the skills a card keeps loaded.
func gpuResidentSkills(c gpuqueue.GPUInfo, v gpuqueue.View) []gpuqueue.ResidentSkill {
	var out []gpuqueue.ResidentSkill
	for _, sk := range v.Skills {
		if sk.GPUUUID != "" && c.UUID != "" {
			if sk.GPUUUID == c.UUID {
				out = append(out, sk)
			}
			continue
		}
		if sk.GPU == c.Index {
			out = append(out, sk)
		}
	}
	return out
}

// ---- the tree ---------------------------------------------------------------

// tree resolves the main tree.
func (g *GpuQueue) tree() *inputs.Tree {
	t, _ := core.FindByID(g, "gpu-tree").(*inputs.Tree)
	return t
}

// ruleForm resolves the rule editor card.
func (g *GpuQueue) ruleForm() *cards.GpuRuleForm {
	f, _ := core.FindByID(g, "gpu-rule-card").(*cards.GpuRuleForm)
	return f
}

// gpuRowKey identifies a resource or group row across renders, so a person's
// expand and collapse survive a poll.
func gpuRowKey(r gpuRow) string {
	if r.kind == gpuRowGroup {
		return "g:" + r.pool + ":" + r.group
	}
	return "r:" + r.pool
}

// gpuExpandedByDefault says which rows open on first sight: resources, and
// the groups people act on. Resident and Routes here stay folded until
// asked for.
func gpuExpandedByDefault(r gpuRow) bool {
	if r.kind == gpuRowResource {
		return true
	}
	return r.group == gpuGroupRunning || r.group == gpuGroupQueued
}

// wireTree installs the tree's gestures: row clicks pick the detail
// subject, the kebab runs the per-row actions, and delete and drag go
// through the same server calls.
func (g *GpuQueue) wireTree() {
	tree := g.tree()
	if tree == nil {
		return
	}
	// The kebab's action columns are wiring, not layout: they carry no data
	// and fold into one trailing button, so they are appended here rather
	// than declared in Build() (where the designer's preview would draw a
	// sample cell in each).
	cols := tree.Columns()
	if len(cols) == gpuActionCol {
		for i := 0; i < gpuActionCount; i++ {
			cols = append(cols, inputs.TreeColumn{CellType: "action", Sizing: inputs.ColumnFixed, Width: 32})
		}
		tree.SetColumns(cols)
	}
	// The Table variant flattens the grid — no carets, no nesting. This tree
	// is the hierarchy (resource, group, row), so the nesting comes back.
	tree.SuppressHierarchy = false
	tree.SetActionsOverflow(inputs.ActionsOverflowAlways)
	tree.SubscribeRowClicked(func(ev inputs.RowActivated) { g.onRowClicked(ev.Node) })
	tree.SubscribeRowAction(func(ev inputs.RowActionEvent) { g.onRowAction(ev) })
	tree.Designer.CellFromType = g.actionCell
	// Remove lives in the kebab, not in the tree's own hover ✕: the ✕ shares the
	// last column's trailing slot with the kebab and would squeeze it to a
	// sliver.
	tree.SetDnDDelegate(&gpuTreeDnD{g: g, tree: tree})
}

// render paints the whole page from g.view: charts, tree, header, detail.
func (g *GpuQueue) render() {
	g.renderCharts()
	g.renderHeader()
	g.renderTree()
	g.renderTargets()
	g.fillDetail()
}

// renderHeader writes the parked chip: the count of keys waiting on remote
// work, hidden at zero.
func (g *GpuQueue) renderHeader() {
	chip, ok := core.FindByID(g, "gpu-paused-chip").(*inputs.Chip)
	if !ok {
		return
	}
	n := len(g.view.Parked)
	chip.SetVisible(n > 0)
	chip.SetText(fmt.Sprintf("%d parked", n))
}

// renderTree rebuilds the tree: resource → group → row.
func (g *GpuQueue) renderTree() {
	tree := g.tree()
	if tree == nil {
		return
	}
	expanded := map[string]bool{}
	for n, row := range g.rows {
		if row.kind == gpuRowResource || row.kind == gpuRowGroup {
			expanded[gpuRowKey(row)] = n.Expanded
		}
	}
	rows := map[*inputs.TreeNode]gpuRow{}
	pools := gpuResources(g.view)
	names := gpuPoolNames(pools, g.view)
	root := &inputs.TreeNode{Expanded: true}
	// mk makes one node and records what it stands for.
	mk := func(row gpuRow, label string, texts ...string) *inputs.TreeNode {
		n := &inputs.TreeNode{Label: label, Texts: append([]string{""}, texts...)}
		if row.kind == gpuRowResource || row.kind == gpuRowGroup {
			n.Expanded = gpuExpandedByDefault(row)
			if open, ok := expanded[gpuRowKey(row)]; ok {
				n.Expanded = open
			}
		}
		rows[n] = row
		return n
	}
	for _, p := range pools {
		root.Children = append(root.Children, g.resourceNode(p, names, mk))
	}
	g.rows = rows
	tree.SetRoot(root)
	g.reselect()
}

// resourceNode builds one resource row and the groups beneath it.
func (g *GpuQueue) resourceNode(p gpuResource, names map[string]string, mk func(gpuRow, string, ...string) *inputs.TreeNode) *inputs.TreeNode {
	v := g.view
	title := names[p.key]
	if title == "" {
		title = p.key
	}
	var skill, state string
	switch {
	case p.card != nil:
		var skills []string
		for _, sk := range gpuResidentSkills(*p.card, v) {
			skills = append(skills, sk.Skill)
		}
		skill = strings.Join(skills, ", ")
		state = gpuMemText(*p.card)
	case p.key == gpuPoolCloud:
		state = gpuCloudText(v.Cloud)
	}
	res := mk(gpuRow{kind: gpuRowResource, pool: p.key}, title, "", "", skill, "", state)

	if p.key == gpuPoolWaiting {
		for _, it := range v.Parked {
			label := it.Label
			if it.Reason != "" {
				label += " — " + it.Reason
			}
			n := mk(gpuRow{kind: gpuRowParked, pool: p.key, key: it.Key}, label,
				it.Kind, it.TierName, it.Skill, gpuWaitText(it.SinceSec), "")
			res.Children = append(res.Children, n)
		}
		return res
	}

	group := func(name, label string, kids []*inputs.TreeNode) {
		gn := mk(gpuRow{kind: gpuRowGroup, pool: p.key, group: name}, fmt.Sprintf("%s (%d)", label, len(kids)))
		gn.Children = kids
		res.Children = append(res.Children, gn)
	}
	if p.card != nil {
		var kids []*inputs.TreeNode
		for _, sk := range gpuResidentSkills(*p.card, v) {
			kids = append(kids, mk(gpuRow{kind: gpuRowResident, pool: p.key, skill: sk.Skill}, sk.Skill,
				gpuqueue.LaneName(sk.Lane), "", sk.Skill, "", ""))
		}
		group(gpuGroupResident, "Resident", kids)
		kids = nil
		for _, i := range p.card.Accepts {
			if i < 0 || i >= len(v.Rules) {
				continue
			}
			r := v.Rules[i]
			tier := ""
			if r.Tier != nil {
				tier = gpuqueue.TierName(*r.Tier)
			}
			kids = append(kids, mk(gpuRow{kind: gpuRowRule, pool: p.key, rule: i}, fmt.Sprintf("Rule %d", i+1),
				gpuRuleKindText(r), tier, gpuRuleSkillText(r), "", gpuqueue.LaneName(r.Lane)))
		}
		group(gpuGroupRoutes, "Routes here", kids)
	}
	var kids []*inputs.TreeNode
	for _, run := range p.running {
		n := mk(gpuRow{kind: gpuRowRunning, pool: p.key, key: run.Key}, run.Label,
			run.Kind, run.TierName, run.Skill, gpuWaitText(run.ElapsedSec), "")
		n.Icon = theme.IconSync
		kids = append(kids, n)
	}
	group(gpuGroupRunning, "Running", kids)
	kids = nil
	for _, it := range p.queued {
		kids = append(kids, mk(gpuRow{kind: gpuRowQueued, pool: p.key, key: it.Key}, it.Label,
			it.Kind, it.TierName, it.Skill, gpuWaitText(it.WaitSec), gpuFitsText(it, names)))
	}
	group(gpuGroupQueued, "Queued", kids)
	return res
}

// reselect puts the tree's highlight back on the selection after a render
// replaced every node.
func (g *GpuQueue) reselect() {
	tree := g.tree()
	if tree == nil {
		return
	}
	for n, row := range g.rows {
		if g.sel.matches(row) {
			tree.Select(n)
			return
		}
	}
}

// matches reports whether a row is the selection's subject.
func (s gpuSelection) matches(r gpuRow) bool {
	switch s.kind {
	case gpuSelJob:
		return (r.kind == gpuRowQueued || r.kind == gpuRowRunning) && r.key == s.key
	case gpuSelCard:
		return r.kind == gpuRowResource && r.pool == s.pool
	case gpuSelRule:
		return r.kind == gpuRowRule && r.rule == s.rule
	}
	return false
}

// onRowClicked picks the detail subject. A click on anything without a
// detail of its own (a group, a resident skill, CPU, Cloud) keeps the
// current subject: clearing it would punish anyone who expands a group to
// find their row.
func (g *GpuQueue) onRowClicked(n *inputs.TreeNode) {
	row, ok := g.rows[n]
	if !ok {
		return
	}
	switch row.kind {
	case gpuRowQueued, gpuRowRunning:
		g.sel = gpuSelection{kind: gpuSelJob, key: row.key}
	case gpuRowResource:
		if _, isCard := gpuCardOf(row.pool); !isCard {
			return
		}
		g.sel = gpuSelection{kind: gpuSelCard, pool: row.pool}
	case gpuRowRule:
		g.showRule(row.rule)
		return
	default:
		return
	}
	g.fillDetail()
}

// ---- the detail pane ---------------------------------------------------------

// detailStack resolves the tab view of job, card and rule pages.
func (g *GpuQueue) detailStack() *inputs.TabView {
	s, _ := core.FindByID(g, "gpu-detail").(*inputs.TabView)
	return s
}

// fillDetail shows the selection. The rule page is not refilled here: its
// fields hold what a person is typing, and a poll must not eat it.
func (g *GpuQueue) fillDetail() {
	stack := g.detailStack()
	if stack == nil {
		return
	}
	switch g.sel.kind {
	case gpuSelJob:
		if g.fillJob(g.sel.key) {
			stack.Select(gpuPageJob)
			return
		}
	case gpuSelCard:
		if g.fillCard(g.sel.pool) {
			stack.Select(gpuPageCard)
			return
		}
	case gpuSelRule:
		stack.Select(gpuPageRule)
		return
	}
	g.sel = gpuSelection{}
	g.fillHint()
	stack.Select(gpuPageJob)
}

// fillHint is the empty detail: nothing selected, or the subject left.
func (g *GpuQueue) fillHint() {
	g.setLabel("gpu-job-title", "Select a job, a card or a rule.")
	g.setLabel("gpu-job-facts", "")
	if t, ok := core.FindByID(g, "gpu-fits-table").(*inputs.Tree); ok {
		t.SetVisible(false)
	}
	if l, ok := core.FindByID(g, "gpu-ticket-link").(*inputs.Link); ok {
		l.SetVisible(false)
	}
}

func (g *GpuQueue) setLabel(id, text string) {
	if l, ok := core.FindByID(g, id).(*inputs.Label); ok {
		l.SetText(text)
	}
}

// fillJob shows one job: its facts, the rule that placed it, and the full
// fits table with the server's reason for every "no". False when the job
// is no longer in the picture.
func (g *GpuQueue) fillJob(key string) bool {
	v := g.view
	pools := gpuResources(v)
	names := gpuPoolNames(pools, v)
	var facts []string
	var fits []gpuqueue.Fit
	title := ""
	if it, ok := findQueued(v.Queued, key); ok {
		title = it.Label
		fits = it.Fits
		facts = append(facts,
			"Queued",
			"Kind: "+orDash(it.Kind),
			"Tier: "+orDash(it.TierName),
			"Lane: "+orDash(it.LaneName),
			"Skill: "+orDash(it.Skill),
			"Placed by: "+gpuPlacedBy(it, v, names),
			"Waiting "+gpuWaitText(it.WaitSec))
	} else if run, ok := findRunning(v.Running, key); ok {
		title = run.Label
		facts = append(facts,
			"Running on "+g.poolTitle(gpuPoolOfRunning(run), names),
			"Kind: "+orDash(run.Kind),
			"Tier: "+orDash(run.TierName),
			"Lane: "+orDash(run.LaneName),
			"Skill: "+orDash(run.Skill),
			"Elapsed "+gpuWaitText(run.ElapsedSec))
	} else {
		return false
	}
	facts = append(facts, "Key: "+key)
	g.setLabel("gpu-job-title", title)
	g.setLabel("gpu-job-facts", strings.Join(facts, " · "))

	if t, ok := core.FindByID(g, "gpu-fits-table").(*inputs.Tree); ok {
		// A running job has already chosen; only a queued one has fits.
		t.SetVisible(len(fits) > 0)
		root := &inputs.TreeNode{Expanded: true}
		for _, f := range fits {
			name := names[f.Resource]
			if name == "" {
				name = f.Resource
			}
			verdict := "no"
			if f.OK {
				verdict = "yes"
			}
			root.Children = append(root.Children, &inputs.TreeNode{
				Label: name, Texts: []string{"", verdict, f.Why},
			})
		}
		t.SetRoot(root)
	}
	if l, ok := core.FindByID(g, "gpu-ticket-link").(*inputs.Link); ok {
		kind, id := g.ticketOf(key)
		l.SetVisible(g.TicketRoutes[kind] != nil && id != "")
		if id != "" {
			l.SetText(gpuTicketLinkText(kind, id))
		}
	}
	return true
}

// ticketOf is the ticket kind and id the server named for a job, empty when
// it serves none or is no longer in the picture.
func (g *GpuQueue) ticketOf(key string) (kind, id string) {
	if it, ok := findQueued(g.view.Queued, key); ok {
		return it.TicketKind, it.Ticket
	}
	if run, ok := findRunning(g.view.Running, key); ok {
		return run.TicketKind, run.Ticket
	}
	return "", ""
}

// gpuTicketLinkText says where the link goes: a training job opens its run.
func gpuTicketLinkText(kind, id string) string {
	if kind == "sfttrainings" {
		return "Open run " + id
	}
	return "Open ticket " + id
}

// gpuPlacedBy says what placed a queued job, in words: a pin names its card,
// a rule is quoted as the server renders it, and no rule reads unassigned.
func gpuPlacedBy(it gpuqueue.QueuedJob, v gpuqueue.View, names map[string]string) string {
	switch {
	case it.PinnedGPU:
		pool := gpuCardPoolByUUID(it.GPUUUID, it.GPU, v)
		if n := names[pool]; n != "" {
			return "pinned to " + n
		}
		return "pinned to " + pool
	case it.Rule == "" || it.Rule == gpuPoolUnassigned:
		return "no rule matches (unassigned)"
	}
	return it.Rule
}

// openTicket follows the ticket link of the selected job.
func (g *GpuQueue) openTicket() {
	if g.sel.kind != gpuSelJob {
		return
	}
	kind, id := g.ticketOf(g.sel.key)
	if open := g.TicketRoutes[kind]; open != nil && id != "" {
		open(id)
	}
}

func (g *GpuQueue) poolTitle(pool string, names map[string]string) string {
	if n := names[pool]; n != "" {
		return n
	}
	return pool
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func findQueued(items []gpuqueue.QueuedJob, key string) (gpuqueue.QueuedJob, bool) {
	for _, it := range items {
		if it.Key == key {
			return it, true
		}
	}
	return gpuqueue.QueuedJob{}, false
}

func findRunning(items []gpuqueue.RunningJob, key string) (gpuqueue.RunningJob, bool) {
	for _, it := range items {
		if it.Key == key {
			return it, true
		}
	}
	return gpuqueue.RunningJob{}, false
}

// fillCard shows one card's inventory and its three sparklines. False when
// the card left the picture.
func (g *GpuQueue) fillCard(pool string) bool {
	v := g.view
	idx, ok := gpuCardOf(pool)
	if !ok {
		return false
	}
	var card *gpuqueue.GPUInfo
	for i := range v.GPUs {
		if v.GPUs[i].Index == idx {
			card = &v.GPUs[i]
		}
	}
	if card == nil {
		return false
	}
	pools := gpuResources(v)
	names := gpuPoolNames(pools, v)
	var skills []string
	for _, sk := range gpuResidentSkills(*card, v) {
		skills = append(skills, sk.Skill)
	}
	held := "nothing"
	if card.HeldBy != "" {
		held = card.HeldBy
		if run, ok := findRunning(v.Running, card.HeldBy); ok {
			held = run.Label
		}
	}
	queued := 0
	for _, p := range pools {
		if p.key == pool {
			queued = len(p.queued)
		}
	}
	facts := []string{
		"Memory " + gpuMemText(*card),
		fmt.Sprintf("%.0f C", card.TempC),
		fmt.Sprintf("%.0f W", card.PowerW),
		"Resident: " + orDash(strings.Join(skills, ", ")),
		fmt.Sprintf("Routes here: %d rule(s)", len(v.AcceptedRules(*card))),
		"Held by: " + held,
		fmt.Sprintf("Queued: %d", queued),
	}
	g.setLabel("gpu-card-title", names[pool])
	g.setLabel("gpu-card-facts", strings.Join(facts, " · "))
	spark := func(id, name string, val func(gpuqueue.GPUSample) float64) {
		if ch, ok := core.FindByID(g, id).(*charts.Chart); ok {
			if f := gpuCardFrame(v.History, idx, name, val); f != nil {
				ch.SetFrames(*f)
			}
		}
	}
	spark("gpu-card-spark", "Utilization %", func(s gpuqueue.GPUSample) float64 { return float64(s.UtilPct) })
	spark("gpu-card-spark-mem", "Memory %", gpuSampleMemPct)
	spark("gpu-card-spark-temp", "Temperature C", func(s gpuqueue.GPUSample) float64 { return s.TempC })
	return true
}

// ---- charts ------------------------------------------------------------------

// renderCharts rebuilds the strip from the last fetch: one frame per card
// (utilization, memory) and one per resident model (spill), so series
// colours stay keyed across refreshes (the charts package's identity
// invariant). An empty ring leaves the previous render — a failed poll must
// not blank an hour of lines — while a chart that has never had a sample
// (no spill on this box yet) stays hidden rather than drawing an empty axis.
func (g *GpuQueue) renderCharts() {
	util, mem := gpuUtilMemFrames(g.view)
	g.setStripChart("gpu-chart-util", util)
	g.setStripChart("gpu-chart-mem", mem)
	g.setStripChart("gpu-chart-spill", gpuSpillSeries(g.view.Spill))
}

// setStripChart gives one strip chart its frames, showing it; with none it
// keeps the last render, or hides a chart that never had one.
func (g *GpuQueue) setStripChart(id string, frames []data.Frame) {
	ch, ok := core.FindByID(g, id).(*charts.Chart)
	if !ok {
		return
	}
	if len(frames) > 0 {
		ch.SetFrames(frames...)
		ch.SetVisible(true)
		return
	}
	if len(ch.Frames()) == 0 {
		ch.SetVisible(false)
	}
}

// gpuSampleMemPct renders a sample as memory percent so the charts share
// units. Zero total (a probe that never reports capacity) reads as NaN —
// the frame contract's gap value — never as 0% used or +Inf.
func gpuSampleMemPct(s gpuqueue.GPUSample) float64 {
	if s.MemTotalMB <= 0 {
		return math.NaN()
	}
	return float64(s.MemUsedMB) / float64(s.MemTotalMB) * 100
}

// gpuUtilMemFrames groups samples by card (index order) into one frame per
// card per chart: time plus the charted value, ascending — the frame
// contract's ordering invariant, which the ring already guarantees and
// this re-checks by construction order. Unparseable timestamps drop their
// sample, never the fetch. A card the inventory probe did not list is named
// from its samples.
func gpuUtilMemFrames(v gpuqueue.View) (util, mem []data.Frame) {
	type series struct {
		times []time.Time
		utils []float64
		mems  []float64
	}
	byGPU := map[int]*series{}
	var order []int
	gpus := append([]gpuqueue.GPUInfo(nil), v.GPUs...)
	known := map[int]bool{}
	for _, c := range v.GPUs {
		known[c.Index] = true
	}
	for _, s := range v.History {
		at, err := time.Parse(time.RFC3339, s.At)
		if err != nil {
			continue
		}
		se, ok := byGPU[s.Index]
		if !ok {
			se = &series{}
			byGPU[s.Index] = se
			order = append(order, s.Index)
			if !known[s.Index] {
				known[s.Index] = true
				gpus = append(gpus, gpuqueue.GPUInfo{Index: s.Index, Name: s.Name})
			}
		}
		se.times = append(se.times, at)
		se.utils = append(se.utils, float64(s.UtilPct))
		se.mems = append(se.mems, gpuSampleMemPct(s))
	}
	sort.Ints(order)
	labels := gpuCardLabels(gpus, nil)
	for _, idx := range order {
		se := byGPU[idx]
		util = append(util, data.NewFrame(labels[idx],
			data.TimeField("t", se.times), data.NumberField("util", se.utils)))
		mem = append(mem, data.NewFrame(labels[idx],
			data.TimeField("t", se.times), data.NumberField("mem", se.mems)))
	}
	return util, mem
}

// gpuSpillSeries groups spill samples by model into one frame per model,
// ascending. Models come and go with residency pins; a model seen once
// keeps its series (and colour) for the fetch. Bad timestamps drop their
// sample, never the fetch.
func gpuSpillSeries(samples []gpuqueue.SpillSample) []data.Frame {
	type series struct {
		times []time.Time
		vals  []float64
	}
	order := []string{}
	byModel := map[string]*series{}
	for _, s := range samples {
		at, err := time.Parse(time.RFC3339, s.At)
		if err != nil {
			continue
		}
		se, ok := byModel[s.Model]
		if !ok {
			se = &series{}
			byModel[s.Model] = se
			order = append(order, s.Model)
		}
		se.times = append(se.times, at)
		se.vals = append(se.vals, s.SpilledMB)
	}
	sort.Strings(order)
	var out []data.Frame
	for _, model := range order {
		se := byModel[model]
		out = append(out, data.NewFrame(model,
			data.TimeField("t", se.times), data.NumberField("spill", se.vals)))
	}
	return out
}

// gpuCardFrame is one card's series for a sparkline: the samples of that
// card, time ascending, one value each. Nil when the card has no samples.
func gpuCardFrame(samples []gpuqueue.GPUSample, idx int, name string, val func(gpuqueue.GPUSample) float64) *data.Frame {
	var times []time.Time
	var vals []float64
	for _, s := range samples {
		if s.Index != idx {
			continue
		}
		at, err := time.Parse(time.RFC3339, s.At)
		if err != nil {
			continue
		}
		times = append(times, at)
		vals = append(vals, val(s))
	}
	if len(times) == 0 {
		return nil
	}
	f := data.NewFrame(name, data.TimeField("t", times), data.NumberField("v", vals))
	return &f
}

// ---- rules -------------------------------------------------------------------

// renderTargets lists the cards in the rule form's target picker.
func (g *GpuQueue) renderTargets() {
	f := g.ruleForm()
	if f == nil {
		return
	}
	labels := gpuCardLabels(g.view.GPUs, nil)
	var targets []cards.GpuRuleTarget
	for _, c := range g.view.GPUs {
		if c.UUID == "" {
			continue
		}
		targets = append(targets, cards.GpuRuleTarget{UUID: c.UUID, Label: labels[c.Index]})
	}
	f.SetTargets(targets)
}

// showRule opens the rule form on rule i (-1 for a new one) and makes it
// the selection.
func (g *GpuQueue) showRule(i int) {
	f, stack := g.ruleForm(), g.detailStack()
	if f == nil || stack == nil {
		return
	}
	rule := gpuqueue.Rule{Lane: gpuqueue.LaneGPU}
	if i >= 0 {
		if i >= len(g.view.Rules) {
			return
		}
		rule = g.view.Rules[i]
	}
	g.sel = gpuSelection{kind: gpuSelRule, rule: i}
	f.Edit(i, rule)
	stack.Select(gpuPageRule)
}

// saveRule posts the whole rule list with edit applied: the server takes
// the policy whole or refuses it by naming the offending rule.
func (g *GpuQueue) saveRule(edit cards.GpuRuleEdit) {
	rules := append([]gpuqueue.Rule(nil), g.view.Rules...)
	at := edit.Index
	if at < 0 || at >= len(rules) {
		rules = append(rules, edit.Rule)
		at = len(rules) - 1
	} else {
		rules[at] = edit.Rule
	}
	g.setPlacement("save the rule", rules, at)
}

// deleteRule posts the whole rule list without rule i.
func (g *GpuQueue) deleteRule(i int) {
	if i < 0 || i >= len(g.view.Rules) {
		return
	}
	rules := append([]gpuqueue.Rule(nil), g.view.Rules[:i]...)
	rules = append(rules, g.view.Rules[i+1:]...)
	g.setPlacement("delete the rule", rules, -1)
}

// setPlacement is the one write path for rules. keep is the index to leave
// the form on afterwards (-1 returns the detail to the hint). A refusal
// leaves the form as typed so the person can correct the rule it names.
func (g *GpuQueue) setPlacement(op string, rules []gpuqueue.Rule, keep int) {
	g.setStatus(op + "…")
	cfg := g.cfg
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		saved, err := gpuqueue.SetPlacement(ctx, cfg, rules)
		g.post(func() {
			if err != nil {
				g.setStatus(reviewOpStatus(op, "save again", err) + " — the rules are unchanged")
				return
			}
			g.view.Rules = saved
			if keep >= 0 && keep < len(saved) {
				g.showRule(keep)
			} else {
				g.sel = gpuSelection{}
				g.fillDetail()
			}
			g.setStatus("")
			// Cards' accepts and every job's rule and fits moved with
			// the policy: refetch rather than patch.
			g.load()
		})
	}()
}

// ---- job actions ---------------------------------------------------------------

// act is the one write path for job changes: run work off the UI thread,
// then re-render from the server's reply. A refusal reads in the status
// line and leaves the tree as the server last said it — a drag never moves a
// node locally, so there is nothing to put back.
func (g *GpuQueue) act(doing, failVerb, retryHint, undone string, work func(ctx context.Context) (gpuqueue.View, error)) {
	g.setStatus(doing + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		v, err := work(ctx)
		g.post(func() {
			if err != nil {
				g.setStatus(reviewOpStatus(failVerb, retryHint, err) + " — " + undone)
				return
			}
			// Moves and retargets re-list the backlog, not inventory or
			// telemetry: those ride the fetch, so an action never blanks
			// the cards or the graphs.
			g.view.Running, g.view.Queued = v.Running, v.Queued
			if g.view.Queued == nil {
				g.view.Queued = []gpuqueue.QueuedJob{}
			}
			g.render()
			g.setStatus("")
		})
	}()
}

// moveTo relocates one queued job to an index within its tier group.
func (g *GpuQueue) moveTo(key string, index int) {
	cfg := g.cfg
	g.act("move "+key, "move that job", "drop it again", "nothing was reordered",
		func(ctx context.Context) (gpuqueue.View, error) { return gpuqueue.MoveTo(ctx, cfg, key, index) })
}

// retarget pins a queued job to a card, unpins it, or changes its tier.
func (g *GpuQueue) retarget(key, uuid string, unpin bool, tier string) {
	cfg := g.cfg
	g.act("retarget "+key, "move that job", "try again", "nothing was moved",
		func(ctx context.Context) (gpuqueue.View, error) {
			return gpuqueue.Retarget(ctx, cfg, key, uuid, unpin, tier)
		})
}

// remove drops one queued job. In-flight work is never touched
// server-side; removing a running key reports its refusal.
func (g *GpuQueue) remove(key string) {
	cfg := g.cfg
	g.setStatus("remove " + key + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		err := gpuqueue.Remove(ctx, cfg, key)
		g.post(func() {
			if err != nil {
				g.setStatus(reviewOpStatus("remove that job", "try again", err) + " — nothing was removed")
				return
			}
			if g.sel.kind == gpuSelJob && g.sel.key == key {
				g.sel = gpuSelection{}
			}
			g.load()
		})
	}()
}

// ---- the kebab ------------------------------------------------------------------

// The per-row actions, one tree action column each, in column order after
// the six data columns. The tree folds them into a single kebab, whose menu
// lists exactly the actions a row offers.
const (
	gpuActionCol    = 6 // first action column
	gpuActionUnpin  = 4 // after the four tier changes
	gpuActionRemove = 5
	gpuActionCount  = 6
)

// actionCell builds the button an action column shows for one row. The
// button is hidden when the row offers no such action: a tier change to the
// tier it already has, Unpin on an unpinned job, and every action on a row
// that is not a queued job. The tree lists in the kebab only the actions
// whose buttons are visible, and draws no kebab on a row with none — which
// is why an inapplicable action returns a hidden button rather than nothing:
// a nil cell falls through to the tree's default text cell, which the kebab
// would list as an entry named "Action".
func (g *GpuQueue) actionCell(n *inputs.TreeNode, col int, typeName string) core.Widget {
	if typeName != "action" {
		return nil
	}
	which := col - gpuActionCol
	label, ok := g.actionLabel(n, which)
	b := inputs.NewButton("gpu-act-"+strconv.Itoa(which)+"-"+g.actionKey(n), label)
	b.SetVariant(theme.ButtonText)
	if !ok {
		b.SetVisible(false)
		return b
	}
	if tree := g.tree(); tree != nil {
		b.SubscribeClicked(func() { tree.FireRowAction(col, n) })
	}
	return b
}

// actionKey names the row an action belongs to in its button's id.
func (g *GpuQueue) actionKey(n *inputs.TreeNode) string {
	if row, ok := g.rows[n]; ok {
		return row.key
	}
	return ""
}

// actionLabel is the kebab entry action number which offers on node n, or
// false when the row does not offer it.
func (g *GpuQueue) actionLabel(n *inputs.TreeNode, which int) (string, bool) {
	row, ok := g.rows[n]
	if !ok || row.kind != gpuRowQueued || which < 0 || which >= gpuActionCount {
		return "", false
	}
	it, ok := findQueued(g.view.Queued, row.key)
	if !ok {
		return "", false
	}
	switch {
	case which < len(gpuqueue.TierNames):
		if it.Tier == which+1 {
			return "", false
		}
		return "Tier: " + gpuqueue.TierNames[which], true
	case which == gpuActionUnpin:
		return "Unpin", it.PinnedGPU
	}
	return "Remove", true
}

// onRowAction runs the kebab entry a person picked.
func (g *GpuQueue) onRowAction(ev inputs.RowActionEvent) {
	row, ok := g.rows[ev.Row.Node]
	if !ok || row.kind != gpuRowQueued {
		return
	}
	switch which := ev.Col - gpuActionCol; {
	case which >= 0 && which < len(gpuqueue.TierNames):
		g.retarget(row.key, "", false, gpuqueue.TierNames[which])
	case which == gpuActionUnpin:
		g.retarget(row.key, "", true, "")
	case which == gpuActionRemove:
		g.remove(row.key)
	}
}
