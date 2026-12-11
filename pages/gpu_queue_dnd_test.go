package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/gpuqueue"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Groups mirror the server's move scope: tier, lane, and pool. The same
// triple reorders; anything else refuses at hover, before the server ever
// sees it.
func TestGPUDropScope(t *testing.T) {
	base := gpuqueue.QueuedJob{Key: "a", Tier: 1, Lane: gpuqueue.LaneGPU}
	if gpuDropScope(base) != gpuDropScope(base) {
		t.Fatal("same row scopes differently")
	}
	otherTier := base
	otherTier.Tier = 2
	if gpuDropScope(base) == gpuDropScope(otherTier) {
		t.Error("tier differs but scopes match")
	}
	otherLane := base
	otherLane.Lane = gpuqueue.LaneCPU
	if gpuDropScope(base) == gpuDropScope(otherLane) {
		t.Error("lane differs but scopes match")
	}
	pinned := base
	pinned.PinnedGPU, pinned.GPU = true, 1
	if gpuDropScope(base) == gpuDropScope(pinned) {
		t.Error("pinned and unpinned share a scope")
	}
	u1, u2 := pinned, pinned
	u1.GPUUUID, u2.GPUUUID = "GPU-a", "GPU-a"
	if gpuDropScope(u1) != gpuDropScope(u2) {
		t.Error("same UUID pins scope apart")
	}
	u2.GPUUUID = "GPU-b"
	if gpuDropScope(u1) == gpuDropScope(u2) {
		t.Error("different UUID pins scope together")
	}
}

// A reorder needs both rows queued, in the same group, and not the same
// row. Unknown keys refuse — including mid-drag rebuilds where the target
// row is gone.
func TestGPUSameScope(t *testing.T) {
	items := []gpuqueue.QueuedJob{
		{Key: "a", Tier: 1, Lane: gpuqueue.LaneGPU},
		{Key: "b", Tier: 1, Lane: gpuqueue.LaneGPU},
		{Key: "c", Tier: 3, Lane: gpuqueue.LaneGPU},
	}
	if !gpuSameScope(items, "a", "b") {
		t.Error("same-group reorder refused")
	}
	for _, tc := range []struct{ d, tgt string }{
		{"a", "a"},       // onto itself
		{"a", "c"},       // across tiers
		{"a", "missing"}, // stale target
		{"missing", "b"}, // stale drag
		{"", "b"},        // empty payload
	} {
		if gpuSameScope(items, tc.d, tc.tgt) {
			t.Errorf("reorder %q → %q accepted", tc.d, tc.tgt)
		}
	}
}

// Index math: post-removal insertion positions — front, middle, back, and
// After the last row (the drag-to-bottom To-back path).
func TestGPUReorderIndex(t *testing.T) {
	items := []gpuqueue.QueuedJob{
		{Key: "a", Tier: 1, Lane: gpuqueue.LaneGPU},
		{Key: "b", Tier: 1, Lane: gpuqueue.LaneGPU},
		{Key: "c", Tier: 1, Lane: gpuqueue.LaneGPU},
	}
	for _, tc := range []struct {
		drag, target string
		after        bool
		want         int
	}{
		{"c", "a", false, 0},
		{"a", "b", false, 0},
		{"a", "b", true, 1},
		{"a", "c", true, 2},
		{"b", "c", true, 2},
	} {
		if got, ok := gpuReorderIndex(items, tc.drag, tc.target, tc.after); !ok || got != tc.want {
			t.Errorf("drop %q %s %q = %d,%v want %d,true",
				tc.drag, map[bool]string{true: "after", false: "before"}[tc.after], tc.target, got, ok, tc.want)
		}
	}
	if _, ok := gpuReorderIndex(items, "a", "missing", false); ok {
		t.Error("stale target produced an index")
	}
}

// planDrop offers a retarget only where the job's fits say yes: dropping on
// the Queued group of a card the job does not fit, or one it already sits
// under, or a lane that is not a card, plans nothing.
func TestGPUPlanDrop(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	queuedGroup := func(pool string) gpuRow { return gpuRow{kind: gpuRowGroup, pool: pool, group: gpuGroupQueued} }

	// q2 is pinned to the small card and fits the big one: offered.
	plan := g.planDrop("q2", queuedGroup("gpu0"), false)
	if plan.kind != gpuDropRetarget || plan.uuid != "GPU-a" {
		t.Errorf("q2 → gpu0 queue = %+v, want a retarget to GPU-a", plan)
	}
	// q3 does not fit the small card: refused, with the server's reason in
	// its fits table rather than a drop that would be turned away.
	if plan := g.planDrop("q3", queuedGroup("gpu1"), false); plan.kind != gpuDropNone {
		t.Errorf("q3 → gpu1 queue = %+v, want nothing (not in its fits)", plan)
	}
	// Dropping on the group a job already sits under changes nothing.
	if plan := g.planDrop("q2", queuedGroup("gpu1"), false); plan.kind != gpuDropNone {
		t.Errorf("q2 → its own group = %+v, want nothing", plan)
	}
	// CPU, Cloud, Unassigned and Waiting are not pin targets.
	for _, pool := range []string{"cpu", "cloud", "unassigned", "waiting"} {
		if plan := g.planDrop("q2", queuedGroup(pool), false); plan.kind != gpuDropNone {
			t.Errorf("q2 → %s = %+v, want nothing", pool, plan)
		}
	}
	// Other groups of a card (Running, Resident, Routes here) take nothing.
	for _, grp := range []string{gpuGroupRunning, gpuGroupResident, gpuGroupRoutes} {
		if plan := g.planDrop("q2", gpuRow{kind: gpuRowGroup, pool: "gpu0", group: grp}, false); plan.kind != gpuDropNone {
			t.Errorf("q2 → %s group = %+v, want nothing", grp, plan)
		}
	}
	// A fit with no UUID cannot be pinned to: refused rather than guessed.
	g.view.Queued[1].Fits[0].GPUUUID = ""
	if plan := g.planDrop("q2", queuedGroup("gpu0"), false); plan.kind != gpuDropNone {
		t.Errorf("a fit with no card UUID planned %+v", plan)
	}
	g.view = gpuPageView()

	// A queued row in the same tier group reorders (an unpinned eval job
	// among its unpinned tier-mates); one in a different group on a fitting
	// card retargets; one on a card that does not fit refuses.
	g.view.Queued = append(g.view.Queued, gpuqueue.QueuedJob{
		Key: "q4", Label: "second eval", Tier: 3, Lane: gpuqueue.LaneGPU, Kind: "eval", Rule: "eval|*|gpu→GPU-a",
	})
	if plan := g.planDrop("q3", gpuRow{kind: gpuRowQueued, pool: "gpu0", key: "q4"}, false); plan.kind != gpuDropReorder || plan.index != 0 {
		t.Errorf("q3 → before q4 (same tier group) = %+v, want a reorder to index 0", plan)
	}
	if plan := g.planDrop("q3", gpuRow{kind: gpuRowQueued, pool: "gpu0", key: "q4"}, true); plan.kind != gpuDropReorder || plan.index != 1 {
		t.Errorf("q3 → after q4 = %+v, want a reorder to index 1", plan)
	}
	bug := gpuRow{kind: gpuRowQueued, pool: "gpu0", key: "bug:b1:open"}
	if plan := g.planDrop("q2", bug, false); plan.kind != gpuDropRetarget || plan.uuid != "GPU-a" {
		t.Errorf("q2 → bug fix row = %+v, want a retarget onto its card", plan)
	}
	if plan := g.planDrop("bug:b1:open", gpuRow{kind: gpuRowQueued, pool: "gpu1", key: "q2"}, false); plan.kind != gpuDropNone {
		t.Errorf("bug fix → a row on a card its skill is not resident on = %+v, want nothing", plan)
	}

	// Running rows, headers and rules never take a drop; running jobs
	// never drag in as queued ones.
	for _, row := range []gpuRow{
		{kind: gpuRowRunning, pool: "gpu0", key: "sft:run1"},
		{kind: gpuRowResource, pool: "gpu0"},
		{kind: gpuRowRule, pool: "gpu0", rule: 0},
		{kind: gpuRowResident, pool: "gpu0"},
	} {
		if plan := g.planDrop("q2", row, false); plan.kind != gpuDropNone {
			t.Errorf("q2 → kind %d row = %+v, want nothing", row.kind, plan)
		}
	}
	if plan := g.planDrop("sft:run1", queuedGroup("gpu1"), false); plan.kind != gpuDropNone {
		t.Errorf("a running job planned %+v", plan)
	}
	if plan := g.planDrop("missing", queuedGroup("gpu1"), false); plan.kind != gpuDropNone {
		t.Errorf("a stale drag planned %+v", plan)
	}
}

// rowCenter finds a node's visible row and the tree-local point at its
// vertical centre.
func rowCenter(t *testing.T, tree *inputs.Tree, n *inputs.TreeNode) render.Point {
	t.Helper()
	for i, v := range tree.VisibleNodes() {
		if v == n {
			cy, ok := tree.RowCenterY(i)
			if !ok {
				t.Fatalf("row %d (%q) has no centre", i, n.Label)
			}
			return render.Point{X: 20, Y: cy}
		}
	}
	t.Fatalf("node %q is not visible", n.Label)
	return render.Point{}
}

// The delegate refuses a drop on a resource not in the job's fits and
// accepts one that is, end to end through the tree's real geometry: the
// hover verdict (no gap, no drop) and the commit agree.
func TestGPUTreeDnDOffersDropsOnlyWhereFitsSayYes(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.retarget": `{"ok":true,"running":[],"queued":[{"key":"q2","label":"sft qwen","tier":3,"tier_name":"conformance","lane":1,"lane_name":"gpu","kind":"training","pinned_gpu":true,"gpu":0,"gpu_uuid":"GPU-a","rule":"pin","fits":[]}]}`,
	})
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	layoutGPUPage(g, 1280, 900)
	tree := g.tree()
	d := &gpuTreeDnD{g: g, tree: tree}

	root := tree.Root()
	bigQueue := childByLabel(t, childByLabel(t, root, "RTX 5060 Ti"), "Queued (2)")
	smallQueue := childByLabel(t, childByLabel(t, root, "GTX 1660 SUPER"), "Queued (1)")

	over := func(key string, n *inputs.TreeNode) bool {
		ev := &core.DragEvent{Pos: rowCenter(t, tree, n), Payload: key}
		d.OnDragOver(ev)
		return ev.Accept
	}
	// q2 (pinned small, fits both) onto the big card's Queued group: yes.
	if !over("q2", bigQueue) {
		t.Error("q2 over the big card's Queued group was refused; the big card is in its fits")
	}
	// q3 (fits only the big card) onto the small card's Queued group: no gap.
	if over("q3", smallQueue) {
		t.Error("q3 over the small card's Queued group was accepted; the small card is not in its fits")
	}
	// Headers and running rows never take a drop (rules, folded here, are
	// covered by TestGPUPlanDrop).
	big := childByLabel(t, root, "RTX 5060 Ti")
	for _, n := range []*inputs.TreeNode{big, childByLabel(t, big, "Running (1)").Children[0]} {
		if over("q2", n) {
			t.Errorf("a drop on %q was offered", n.Label)
		}
	}
	// The drag payload type is the job MIME only.
	if got := d.AcceptedTypes(); len(got) != 1 || got[0] != gpuJobMIME {
		t.Errorf("accepted types = %v", got)
	}

	// Commit: the accepted drop is one retarget call pinning q2 to the big
	// card's UUID; the refused one calls nothing.
	if d.OnDrop(&core.DropEvent{Pos: rowCenter(t, tree, smallQueue), Payload: "q3"}) {
		t.Error("the refused drop committed")
	}
	if !d.OnDrop(&core.DropEvent{Pos: rowCenter(t, tree, bigQueue), Payload: "q2"}) {
		t.Fatal("the accepted drop did not commit")
	}
	pumpGPU(t, g, func() bool { return len(stub.calls("/plugin/gpu.retarget")) == 1 })
	if b := stub.calls("/plugin/gpu.retarget")[0]; b["key"] != "q2" || b["gpu_uuid"] != "GPU-a" {
		t.Errorf("retarget body = %v, want q2 pinned to GPU-a", b)
	}
	// The tree re-renders from the reply: q2 now sits under the big card.
	pumpGPU(t, g, bigQueuedHasOne(g))
	big = childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	if got := childLabels(childByLabel(t, big, "Queued (1)")); !sameStrings(got, []string{"sft qwen"}) {
		t.Errorf("big card queue after the retarget = %v, want [sft qwen]", got)
	}
	small := childByLabel(t, g.tree().Root(), "GTX 1660 SUPER")
	if got := childLabels(childByLabel(t, small, "Queued (0)")); len(got) != 0 {
		t.Errorf("small card queue after the retarget = %v, want empty", got)
	}
}

// bigQueuedHasOne is a pumpGPU condition: the big card has a Queued (1) group
// with one child. It is non-fatal because it is polled before the reply lands.
func bigQueuedHasOne(g *GpuQueue) func() bool {
	return func() bool {
		q := findChild(findChild(g.tree().Root(), "RTX 5060 Ti"), "Queued (1)")
		return q != nil && len(q.Children) == 1
	}
}

// A retarget drop moves nothing locally: between the request being recorded
// and its reply landing the tree is still as the server last said it, and the
// reply then re-renders it.
func TestGPUTreeDnDRetargetKeepsTheTreeUntilTheReplyLands(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.retarget": `{"ok":true,"running":[],"queued":[{"key":"q2","label":"sft qwen","tier":3,"tier_name":"conformance","lane":1,"lane_name":"gpu","kind":"training","pinned_gpu":true,"gpu":0,"gpu_uuid":"GPU-a","rule":"pin","fits":[]}]}`,
	})
	stub.hold["/plugin/gpu.retarget"] = make(chan struct{})
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	layoutGPUPage(g, 1280, 900)
	tree := g.tree()
	d := &gpuTreeDnD{g: g, tree: tree}
	root := tree.Root()
	bigQueue := childByLabel(t, childByLabel(t, root, "RTX 5060 Ti"), "Queued (2)")

	if !d.OnDrop(&core.DropEvent{Pos: rowCenter(t, tree, bigQueue), Payload: "q2"}) {
		t.Fatal("the accepted drop did not commit")
	}
	pumpGPU(t, g, func() bool { return len(stub.calls("/plugin/gpu.retarget")) == 1 })

	// Request recorded, reply held: the tree is untouched.
	g.Update()
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	small := childByLabel(t, g.tree().Root(), "GTX 1660 SUPER")
	if got := childLabels(childByLabel(t, big, "Queued (2)")); !sameStrings(got, []string{"bug fix", "eval holdout"}) {
		t.Errorf("big card queue before the reply = %v, want unchanged", got)
	}
	if got := childLabels(childByLabel(t, small, "Queued (1)")); !sameStrings(got, []string{"sft qwen"}) {
		t.Errorf("small card queue before the reply = %v, want unchanged", got)
	}
	if !strings.Contains(g.status, "retarget q2") {
		t.Errorf("status = %q, want it to name the retarget in flight", g.status)
	}

	stub.release("/plugin/gpu.retarget")
	pumpGPU(t, g, bigQueuedHasOne(g))
	big = childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	if got := childLabels(childByLabel(t, big, "Queued (1)")); !sameStrings(got, []string{"sft qwen"}) {
		t.Errorf("big card queue after the reply = %v, want [sft qwen]", got)
	}
	if g.status != "" {
		t.Errorf("status = %q after the reply, want empty", g.status)
	}
}

// A reorder drop is one position call, indexed without the dragged row; the
// press-and-drag arming covers queued and running rows but not headers.
func TestGPUTreeDnDReorderAndArming(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.move": `{"ok":true,"running":[],"queued":[]}`,
	})
	v := gpuPageView()
	v.Queued = append(v.Queued, gpuqueue.QueuedJob{
		Key: "q4", Label: "second eval", Tier: 3, TierName: "conformance", Lane: gpuqueue.LaneGPU, Kind: "eval",
		Rule: "eval|*|gpu→GPU-a", WaitSec: 2,
	})
	g := newGPUPageForTest(t, v)
	g.cfg = cfg
	layoutGPUPage(g, 1280, 900)
	tree := g.tree()
	d := &gpuTreeDnD{g: g, tree: tree}
	bigQueue := childByLabel(t, childByLabel(t, tree.Root(), "RTX 5060 Ti"), "Queued (3)")
	q3, q4 := bigQueue.Children[1], bigQueue.Children[2]

	// Dropping q3 below q4: the group without q3 (unpinned conformance work)
	// holds only q4, so "after q4" is index 1.
	pos := rowCenter(t, tree, q4)
	pos.Y += 3 // below the row's centre: the After zone
	ev := &core.DragEvent{Pos: pos, Payload: "q3"}
	d.OnDragOver(ev)
	if !ev.Accept {
		t.Fatal("a same-group drop below q4 was refused")
	}
	if !d.OnDrop(&core.DropEvent{Pos: pos, Payload: "q3"}) {
		t.Fatal("the reorder did not commit")
	}
	pumpGPU(t, g, func() bool { return len(stub.calls("/plugin/gpu.move")) == 1 })
	if b := stub.calls("/plugin/gpu.move")[0]; b["key"] != "q3" || b["to"] != "position" || b["index"] != float64(1) {
		t.Errorf("move body = %v, want q3 to position 1", b)
	}
	_ = q3

	// Arming: queued and running rows lift, headers and stale nodes refuse.
	g.view = v
	g.render()
	d = &gpuTreeDnD{g: g, tree: g.tree()}
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	queued := childByLabel(t, big, "Queued (3)")
	if key, ok := d.dragKeyOf(queued.Children[0]); !ok || key != "bug:b1:open" {
		t.Errorf("queued dragKeyOf = %q,%v", key, ok)
	}
	if key, ok := d.dragKeyOf(childByLabel(t, big, "Running (1)").Children[0]); !ok || key != "sft:run1" {
		t.Errorf("running dragKeyOf = %q,%v", key, ok)
	}
	if _, ok := d.dragKeyOf(big); ok {
		t.Error("a resource header armed a drag")
	}
	if _, ok := d.dragKeyOf(queued); ok {
		t.Error("a group header armed a drag")
	}
	if _, ok := d.dragKeyOf(nil); ok {
		t.Error("nil node armed a drag")
	}
	// A node from before the last render is stale: it maps to nothing.
	stale := queued.Children[0]
	g.render()
	if _, ok := d.dragKeyOf(stale); ok {
		t.Error("a node from an earlier render armed a drag")
	}
}

// A press on a job row arms a drag carrying the job key and a ghost; a press
// on a header or past the rows arms nothing. The press arrives in screen
// space, which for a page laid out at the origin is tree space.
func TestGPUTreeDnDStartDragArmsJobRowsOnly(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	layoutGPUPage(g, 1280, 900)
	tree := g.tree()
	d := &gpuTreeDnD{g: g, tree: tree}
	big := childByLabel(t, tree.Root(), "RTX 5060 Ti")
	queued := childByLabel(t, big, "Queued (2)")

	p := d.StartDrag(rowCenter(t, tree, queued.Children[1]))
	if p == nil {
		t.Fatal("pressing a queued row armed no drag")
	}
	if key, _ := p.Data.(string); key != "q3" || p.Type != gpuJobMIME {
		t.Errorf("payload = %q %v, want q3 as the job MIME", p.Type, p.Data)
	}
	if p := d.StartDrag(rowCenter(t, tree, childByLabel(t, big, "Running (1)").Children[0])); p == nil {
		t.Error("a running row must lift (it lands nowhere, but the grab works)")
	}
	if p := d.StartDrag(rowCenter(t, tree, big)); p != nil {
		t.Error("a resource header armed a drag")
	}
	if p := d.StartDrag(rowCenter(t, tree, queued)); p != nil {
		t.Error("a group header armed a drag")
	}
}

// Remove, from the row kebab, drops a queued job through gpu.remove and then
// refetches; a node the page does not know as a queued row refuses. (The
// tree's own hover ✕ is off: it would squeeze the kebab to a sliver.)
func TestGPUQueueKebabRemoveDropsQueuedJob(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.remove": `{"ok":true}`,
		"/plugin/gpu.queue":  `{"gpus":[],"queued":[],"running":[],"rules":[]}`,
	})
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	remove := func(n *inputs.TreeNode) {
		g.onRowAction(inputs.RowActionEvent{Col: gpuActionCol + gpuActionRemove, Row: inputs.RowActivated{Node: n}})
	}

	remove(childByLabel(t, big, "Running (1)").Children[0])
	g.Update()
	if n := len(stub.calls("/plugin/gpu.remove")); n != 0 {
		t.Fatalf("removing a running row called gpu.remove %d time(s)", n)
	}
	if g.tree().Deletable {
		t.Error("the tree's hover ✕ is on; it would squeeze the kebab")
	}

	remove(childByLabel(t, big, "Queued (2)").Children[1])
	pumpGPU(t, g, func() bool { return len(stub.calls("/plugin/gpu.remove")) == 1 })
	if b := stub.calls("/plugin/gpu.remove")[0]; b["key"] != "q3" {
		t.Errorf("remove body = %v, want q3", b)
	}
}

// A refused remove reads in the status line with the server's reason and
// leaves the tree as the server last said it.
func TestGPUQueueRefusedRemoveReportsAndKeepsTheRow(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{})
	stub.fail["/plugin/gpu.remove"] = `gpu.remove: "q3" is not queued (unknown key or already running)`
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	g.remove("q3")
	pumpGPU(t, g, func() bool { return strings.Contains(g.status, "nothing was removed") })
	if !strings.Contains(g.status, "is not queued") {
		t.Errorf("status = %q, want the server's reason", g.status)
	}
	big = childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	if got := childLabels(childByLabel(t, big, "Queued (2)")); !sameStrings(got, []string{"bug fix", "eval holdout"}) {
		t.Errorf("queue after a refused remove = %v, want unchanged", got)
	}
}
