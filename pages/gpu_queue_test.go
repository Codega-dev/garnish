package pages

import (
	"encoding/json"
	"image"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/gpuqueue"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// gpuPageView is the fake server picture every page test renders: two
// cards, one running job, and three queued jobs that differ in how they got
// where they are — q1 routed by rule to the big card, q2 pinned to the
// small card but able to run on the big one, q3 routed to the big card and
// unable to run on the small one.
func gpuPageView() gpuqueue.View {
	tierConf := gpuqueue.TierConformance
	rules := []gpuqueue.Rule{
		{Kind: "training", Lane: gpuqueue.LaneGPU, GPUUUID: "GPU-a", Tier: &tierConf, VRAMMB: 14000},
		{Kind: "eval", Lane: gpuqueue.LaneGPU, GPUUUID: "GPU-a"},
		{Skill: "code-*", Lane: gpuqueue.LaneSmall, GPUUUID: "GPU-b"},
		{Skill: "qwen3:*", Lane: gpuqueue.LaneGPU, GPUUUID: "GPU-a"},
	}
	fit := func(res, uuid string, idx int, ok bool, why string) gpuqueue.Fit {
		return gpuqueue.Fit{Resource: res, GPU: idx, GPUUUID: uuid, Lane: gpuqueue.LaneGPU, OK: ok, Why: why}
	}
	cpu := gpuqueue.Fit{Resource: "cpu", GPU: -1, Lane: gpuqueue.LaneCPU, Why: "gpu work needs a card"}
	cloud := gpuqueue.Fit{Resource: "cloud", GPU: -1, Lane: gpuqueue.LaneCloud, Why: "gpu work needs a card"}
	return gpuqueue.View{
		GPUs: []gpuqueue.GPUInfo{
			{Index: 0, UUID: "GPU-a", Name: "NVIDIA GeForce RTX 5060 Ti", UtilPct: 94, MemUsedMB: 15234, MemTotalMB: 16384, TempC: 71, PowerW: 148, Accepts: []int{0, 1, 3}, HeldBy: "sft:run1"},
			{Index: 1, UUID: "GPU-b", Name: "NVIDIA GeForce GTX 1660 SUPER", UtilPct: 5, MemUsedMB: 512, MemTotalMB: 6144, TempC: 40, PowerW: 20, Accepts: []int{2}},
		},
		Rules: rules,
		Skills: []gpuqueue.ResidentSkill{
			{Skill: "qwen3:27b", Lane: gpuqueue.LaneGPU, GPU: 0, GPUUUID: "GPU-a"},
			{Skill: "gemma3:4b", Lane: gpuqueue.LaneSmall, GPU: 1, GPUUUID: "GPU-b"},
		},
		Running: []gpuqueue.RunningJob{
			{Key: "sft:run1", Label: "sft llama", Tier: 3, TierName: "conformance", Lane: gpuqueue.LaneGPU, LaneName: "gpu", Kind: "training", Skill: "llama-3b", GPU: 0, ElapsedSec: 125},
		},
		Queued: []gpuqueue.QueuedJob{
			{Key: "bug:b1:open", Ticket: "b1", TicketKind: "bugs", Label: "bug fix", Tier: 1, TierName: "bugs", Lane: gpuqueue.LaneGPU, LaneName: "gpu", Kind: "inference", Skill: "qwen3:27b", Order: 1, WaitSec: 65,
				Rule: "*|qwen3:*|gpu→GPU-a",
				Fits: []gpuqueue.Fit{fit("gpu0", "GPU-a", 0, true, ""), fit("gpu1", "GPU-b", 1, false, "skill not resident; resident: gemma3:4b"), cpu, cloud}},
			{Key: "q2", Label: "sft qwen", Tier: 3, TierName: "conformance", Lane: gpuqueue.LaneGPU, LaneName: "gpu", Kind: "training", Skill: "qwen3-base", GPU: 1, PinnedGPU: true, GPUUUID: "GPU-b", Order: 2, WaitSec: 30,
				Rule: "pin",
				Fits: []gpuqueue.Fit{fit("gpu0", "GPU-a", 0, true, ""), fit("gpu1", "GPU-b", 1, true, ""), cpu, cloud}},
			{Key: "q3", Label: "eval holdout", Tier: 3, TierName: "conformance", Lane: gpuqueue.LaneGPU, LaneName: "gpu", Kind: "eval", Skill: "qwen3-base", Order: 3, WaitSec: 5,
				Rule: "eval|*|gpu→GPU-a",
				Fits: []gpuqueue.Fit{fit("gpu0", "GPU-a", 0, true, ""), fit("gpu1", "GPU-b", 1, false, "needs 8 GB, card has 2"), cpu, cloud}},
		},
	}
}

// newGPUPageForTest builds the page with the light theme set (headless
// render with no theme is a blank image with no error) and a view loaded.
func newGPUPageForTest(t *testing.T, v gpuqueue.View) *GpuQueue {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	g := unmountAtEnd(t, NewGpuQueue())
	g.view = v
	g.render()
	return g
}

// layoutGPUPage lays the page out at a desktop size, which the drag tests
// need for row geometry and the render tests need for ink.
func layoutGPUPage(g *GpuQueue, w, h int) {
	g.Measure(render.Constraints{MaxW: w, MaxH: h})
	g.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
}

// childLabels lists a node's children's labels.
func childLabels(n *inputs.TreeNode) []string {
	var out []string
	for _, c := range n.Children {
		out = append(out, c.Label)
	}
	return out
}

// findChild finds a direct child by label: nil on a miss, and nil for a nil
// parent so lookups chain.
func findChild(n *inputs.TreeNode, label string) *inputs.TreeNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Label == label {
			return c
		}
	}
	return nil
}

// childByLabel finds a direct child by label and fails the test on a miss. It
// must never run inside a pumpGPU condition (use findChild there): the
// condition is polled before the awaited state exists.
func childByLabel(t *testing.T, n *inputs.TreeNode, label string) *inputs.TreeNode {
	t.Helper()
	if c := findChild(n, label); c != nil {
		return c
	}
	t.Fatalf("no child %q under %q (have %v)", label, n.Label, childLabels(n))
	return nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Every anatomy id resolves: the wire-drift gate between gpu_queue.glimmer.go
// and the code that finds its controls by id.
func TestGPUQueueBuildsEveryAnatomyID(t *testing.T) {
	g := newGPUPageForTest(t, gpuqueue.View{})
	for _, id := range []string{
		"gpu-page", "gpu-header", "gpu-title", "gpu-paused-chip", "gpu-new-rule", "gpu-reload",
		"gpu-banner", "gpu-charts", "gpu-chart-util", "gpu-chart-mem", "gpu-chart-spill",
		"gpu-split", "gpu-tree", "gpu-detail", "gpu-job-detail", "gpu-fits-table",
		"gpu-ticket-link", "gpu-card-detail", "gpu-card-spark", "gpu-rule-form", "gpu-rule-kind",
		"gpu-rule-pattern", "gpu-rule-target", "gpu-rule-tier", "gpu-rule-save", "gpu-rule-delete",
	} {
		if core.FindByID(g, id) == nil {
			t.Errorf("anatomy id %q missing from the built page", id)
		}
	}
	// The hand-added controls the detail panes need.
	for _, id := range []string{"gpu-status", "gpu-job-title", "gpu-job-facts", "gpu-card-title", "gpu-card-facts", "gpu-rule-lane", "gpu-rule-vram"} {
		if core.FindByID(g, id) == nil {
			t.Errorf("control %q missing", id)
		}
	}
	stack := g.detailStack()
	if stack == nil || stack.Stack().Count() != 3 {
		t.Fatalf("detail stack = %v, want job, card and rule pages", stack)
	}
	if split, ok := core.FindByID(g, "gpu-split").(*inputs.Splitter); !ok || split.Ratio != 0.7 {
		t.Errorf("split = %v, want a 70/30 splitter", core.FindByID(g, "gpu-split"))
	}
	if core.FindByID(g, "review-gpuqueue") != nil {
		t.Error("the old pane's id is still built")
	}
}

// The fake view renders as resource → group → row, with a Fits cell on every
// queued row, and the page paints ink.
func TestGPUQueueRendersResourceGroupRowShape(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	tree := g.tree()
	if tree == nil {
		t.Fatal("tree missing")
	}
	root := tree.Root()
	if got, want := childLabels(root), []string{"RTX 5060 Ti", "GTX 1660 SUPER", "Cloud"}; !sameStrings(got, want) {
		t.Fatalf("resources = %v, want %v", got, want)
	}

	big := childByLabel(t, root, "RTX 5060 Ti")
	if got, want := childLabels(big), []string{"Resident (1)", "Routes here (3)", "Running (1)", "Queued (2)"}; !sameStrings(got, want) {
		t.Fatalf("big card groups = %v, want %v", got, want)
	}
	// Resource row: resident skill in the Skill column, memory and load in
	// the Fits column.
	if big.Texts[3] != "qwen3:27b" || big.Texts[5] != "14.9 / 16.0 GB · 94%" {
		t.Errorf("big card row texts = %q", big.Texts)
	}
	resident := childByLabel(t, big, "Resident (1)")
	if len(resident.Children) != 1 || resident.Children[0].Label != "qwen3:27b" || resident.Children[0].Texts[1] != "gpu" {
		t.Errorf("resident rows = %+v", resident.Children)
	}
	routes := childByLabel(t, big, "Routes here (3)")
	if got, want := childLabels(routes), []string{"Rule 1", "Rule 2", "Rule 4"}; !sameStrings(got, want) {
		t.Errorf("routes = %v, want the three rules naming this card", got)
	}
	// Rule 1 carries its kind, its tier override and its lane.
	if r := routes.Children[0]; r.Texts[1] != "training" || r.Texts[2] != "conformance" || r.Texts[3] != "any" || r.Texts[5] != "gpu" {
		t.Errorf("rule 1 row texts = %q", r.Texts)
	}
	running := childByLabel(t, big, "Running (1)")
	if len(running.Children) != 1 || running.Children[0].Label != "sft llama" || running.Children[0].Icon != theme.IconSync {
		t.Fatalf("running rows = %+v", running.Children)
	}
	if got := running.Children[0].Texts; got[1] != "training" || got[2] != "conformance" || got[4] != "2m" {
		t.Errorf("running row texts = %q", got)
	}
	queued := childByLabel(t, big, "Queued (2)")
	if got, want := childLabels(queued), []string{"bug fix", "eval holdout"}; !sameStrings(got, want) {
		t.Fatalf("big card queue = %v, want drain order %v", got, want)
	}
	// The Fits cell lists the resources that take the job.
	if got := queued.Children[0].Texts; got[1] != "inference" || got[2] != "bugs" || got[3] != "qwen3:27b" || got[4] != "1m" || got[5] != "RTX 5060 Ti" {
		t.Errorf("bug fix row texts = %q", got)
	}
	if got := queued.Children[1].Texts[5]; got != "RTX 5060 Ti" {
		t.Errorf("eval holdout fits = %q, want only the big card", got)
	}

	small := childByLabel(t, root, "GTX 1660 SUPER")
	smallQueue := childByLabel(t, small, "Queued (1)")
	if len(smallQueue.Children) != 1 || smallQueue.Children[0].Label != "sft qwen" {
		t.Fatalf("small card queue = %v", childLabels(smallQueue))
	}
	if got := smallQueue.Children[0].Texts[5]; got != "RTX 5060 Ti, GTX 1660 SUPER" {
		t.Errorf("sft qwen fits = %q, want both cards", got)
	}

	layoutGPUPage(g, 1280, 800)
	surf := canvas.NewCPUSurface(1280, 800)
	surf.FillRect(image.Rect(0, 0, 1280, 800), theme.Active().Tokens.SurfaceDim)
	g.Draw(surf)
	if !hasInk(surf.Image(), tree.Bounds()) {
		t.Error("the page drew nothing inside its tree")
	}
}

// hasInk reports whether the rectangle holds more than one colour: a blank
// frame is the failure a missing theme or a broken Draw leaves.
func hasInk(img *image.RGBA, r render.Rect) bool {
	b := img.Bounds()
	first := img.RGBAAt(b.Min.X+r.X+1, b.Min.Y+r.Y+1)
	for y := r.Y; y < r.Y+r.H && y < b.Dy(); y++ {
		for x := r.X; x < r.X+r.W && x < b.Dx(); x++ {
			if img.RGBAAt(b.Min.X+x, b.Min.Y+y) != first {
				return true
			}
		}
	}
	return false
}

// Absence reads honestly: no inventory leaves the always-present Cloud row
// carrying "no credential"; no fits (an older server) leave the Fits cell
// blank rather than claiming "none".
func TestGPUQueueAbsenceStates(t *testing.T) {
	g := newGPUPageForTest(t, gpuqueue.View{})
	root := g.tree().Root()
	if got, want := childLabels(root), []string{"Cloud"}; !sameStrings(got, want) {
		t.Fatalf("empty view resources = %v, want just Cloud", got)
	}
	if got := root.Children[0].Texts[5]; got != "no credential" {
		t.Errorf("Cloud state = %q, want no credential", got)
	}
	if got, want := childLabels(root.Children[0]), []string{"Running (0)", "Queued (0)"}; !sameStrings(got, want) {
		t.Errorf("Cloud groups = %v, want %v", got, want)
	}

	g.view.Cloud = gpuqueue.CloudStatus{Budgeted: true, Share: 0.9, Refused: 2}
	g.render()
	if got := g.tree().Root().Children[0].Texts[5]; got != "90% of 5h spent, 2 deferred for budget" {
		t.Errorf("budgeted Cloud state = %q", got)
	}

	v := gpuPageView()
	for i := range v.Queued {
		v.Queued[i].Fits = nil
	}
	g.view = v
	g.render()
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	queued := childByLabel(t, big, "Queued (2)")
	if got := queued.Children[0].Texts[5]; got != "" {
		t.Errorf("fits cell with no fits from the server = %q, want blank", got)
	}
	// A job nothing takes reads "none", not blank.
	v = gpuPageView()
	for i := range v.Queued[0].Fits {
		v.Queued[0].Fits[i].OK = false
	}
	g.view = v
	g.render()
	big = childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	queued = childByLabel(t, big, "Queued (2)")
	if got := queued.Children[0].Texts[5]; got != "none" {
		t.Errorf("fits cell of a job nothing takes = %q, want none", got)
	}
}

// Parked keys sit in their own Waiting resource with the reason, and raise
// the header chip; with none the chip stays hidden.
func TestGPUQueueWaitingAndChip(t *testing.T) {
	v := gpuPageView()
	g := newGPUPageForTest(t, v)
	chip := core.FindByID(g, "gpu-paused-chip").(*inputs.Chip)
	if chip.IsVisible() {
		t.Error("chip visible with nothing parked")
	}
	v.Parked = []gpuqueue.ParkedJob{{Key: "p1", Label: "distil batch", TierName: "coverage", Kind: "inference", Reason: "waiting on cloud", SinceSec: 3700}}
	g.view = v
	g.render()
	if !chip.IsVisible() || chip.Text != "1 parked" {
		t.Errorf("chip = visible %v text %q, want visible '1 parked'", chip.IsVisible(), chip.Text)
	}
	root := g.tree().Root()
	wait := childByLabel(t, root, "Waiting")
	if len(wait.Children) != 1 || wait.Children[0].Label != "distil batch — waiting on cloud" || wait.Children[0].Texts[4] != "1h1m" {
		t.Errorf("waiting rows = %+v", wait.Children)
	}
	// Parked rows are neither draggable nor given a kebab: they are not
	// queued jobs.
	if row := g.rows[wait.Children[0]]; row.kind != gpuRowParked {
		t.Errorf("parked row = %+v, want the parked kind", row)
	}
	if _, ok := (&gpuTreeDnD{g: g, tree: g.tree()}).dragKeyOf(wait.Children[0]); ok {
		t.Error("a parked row armed a drag")
	}
}

// CPU work and cloud work read under their lanes, never under a card — the
// phantom "GPU -1" came from exactly that.
func TestGPUQueueLanesAreResources(t *testing.T) {
	v := gpuPageView()
	v.Running = append(v.Running, gpuqueue.RunningJob{Key: "c1", Label: "consistency audit", TierName: "conformance", Lane: gpuqueue.LaneCPU, LaneName: "cpu", ElapsedSec: 180})
	v.Queued = append(v.Queued,
		gpuqueue.QueuedJob{Key: "c2", Label: "drift scan", TierName: "conformance", Lane: gpuqueue.LaneCPU, LaneName: "cpu", WaitSec: 60},
		gpuqueue.QueuedJob{Key: "d1", Label: "distil batch", TierName: "coverage", Lane: gpuqueue.LaneCloud, LaneName: "cloud", WaitSec: 10},
		gpuqueue.QueuedJob{Key: "u1", Label: "stray", TierName: "coverage", Lane: gpuqueue.LaneGPU, LaneName: "gpu", Kind: "inference", Skill: "mystery:7b", Rule: "unassigned", WaitSec: 8})
	g := newGPUPageForTest(t, v)
	root := g.tree().Root()
	if got, want := childLabels(root), []string{"RTX 5060 Ti", "GTX 1660 SUPER", "Unassigned", "CPU", "Cloud"}; !sameStrings(got, want) {
		t.Fatalf("resources = %v, want %v", got, want)
	}
	count := 0
	var walk func(n *inputs.TreeNode)
	walk = func(n *inputs.TreeNode) {
		if n.Label == "consistency audit" {
			count++
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	if count != 1 {
		t.Errorf("consistency audit renders %d times, want once (under CPU)", count)
	}
	cpu := childByLabel(t, root, "CPU")
	if got := childLabels(childByLabel(t, cpu, "Queued (1)")); !sameStrings(got, []string{"drift scan"}) {
		t.Errorf("CPU queue = %v", got)
	}
	if got := childLabels(childByLabel(t, childByLabel(t, root, "Unassigned"), "Queued (1)")); !sameStrings(got, []string{"stray"}) {
		t.Errorf("Unassigned queue = %v: no matching rule must read unassigned", got)
	}
	if got := childLabels(childByLabel(t, childByLabel(t, root, "Cloud"), "Queued (1)")); !sameStrings(got, []string{"distil batch"}) {
		t.Errorf("Cloud queue = %v", got)
	}
}

// Which resource a queued job sits under: lanes, pins (by UUID, falling
// back to the recorded index), and the placing rule's target — a UUID rule
// names its card, a lane-default rule the card hosting the lane's resident.
func TestGPUPoolOfQueued(t *testing.T) {
	v := gpuPageView()
	for _, tc := range []struct {
		name string
		it   gpuqueue.QueuedJob
		want string
	}{
		{"cpu lane", gpuqueue.QueuedJob{Lane: gpuqueue.LaneCPU}, "cpu"},
		{"cloud lane", gpuqueue.QueuedJob{Lane: gpuqueue.LaneCloud}, "cloud"},
		{"pin by uuid beats a stale index", gpuqueue.QueuedJob{Lane: gpuqueue.LaneGPU, PinnedGPU: true, GPUUUID: "GPU-b", GPU: 0}, "gpu1"},
		{"pin to a card the probe lost keeps its index", gpuqueue.QueuedJob{Lane: gpuqueue.LaneGPU, PinnedGPU: true, GPUUUID: "GPU-gone", GPU: 3}, "gpu3"},
		{"uuid rule", gpuqueue.QueuedJob{Lane: gpuqueue.LaneGPU, Rule: "eval|*|gpu→GPU-a"}, "gpu0"},
		{"lane-default rule lands on the lane's resident card", gpuqueue.QueuedJob{Lane: gpuqueue.LaneSmall, Rule: "*|*|small→lane default"}, "gpu1"},
		{"no rule", gpuqueue.QueuedJob{Lane: gpuqueue.LaneGPU, Rule: "unassigned"}, "unassigned"},
		{"a rule the policy no longer holds", gpuqueue.QueuedJob{Lane: gpuqueue.LaneGPU, Rule: "*|old|gpu→GPU-a"}, "unassigned"},
		{"small lane with no rule still reads on the small card", gpuqueue.QueuedJob{Lane: gpuqueue.LaneSmall, Rule: "unassigned"}, "gpu1"},
	} {
		if got := gpuPoolOfQueued(tc.it, v); got != tc.want {
			t.Errorf("%s: pool = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Expand and collapse survive a poll: the tree is rebuilt on every fetch,
// and a person's open groups must not snap back.
func TestGPUQueueKeepsExpansionAcrossRenders(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	resident := childByLabel(t, big, "Resident (1)")
	queued := childByLabel(t, big, "Queued (2)")
	if resident.Expanded || !queued.Expanded {
		t.Fatalf("defaults: Resident expanded %v (want folded), Queued expanded %v (want open)", resident.Expanded, queued.Expanded)
	}
	resident.Expanded = true
	queued.Expanded = false
	g.render()
	big = childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	if !childByLabel(t, big, "Resident (1)").Expanded {
		t.Error("an opened Resident group folded again after a render")
	}
	if childByLabel(t, big, "Queued (2)").Expanded {
		t.Error("a folded Queued group reopened after a render")
	}
}

// Clicking a row fills the detail pane with its subject: a job's facts and
// full fits table with reasons, a card's inventory, a rule's form. A click on
// something with no detail of its own keeps the subject.
func TestGPUQueueSelectionFillsDetail(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	root := g.tree().Root()
	big := childByLabel(t, root, "RTX 5060 Ti")
	queued := childByLabel(t, big, "Queued (2)")
	stack := g.detailStack()
	label := func(id string) string { return core.FindByID(g, id).(*inputs.Label).Text }

	g.onRowClicked(queued.Children[1]) // eval holdout
	if stack.Stack().ActivePage() != core.FindByID(g, "gpu-job-detail") {
		t.Fatal("clicking a job did not raise the job page")
	}
	if label("gpu-job-title") != "eval holdout" {
		t.Errorf("job title = %q", label("gpu-job-title"))
	}
	facts := label("gpu-job-facts")
	for _, want := range []string{"Kind: eval", "Tier: conformance", "Placed by: eval|*|gpu→GPU-a", "Waiting 5s", "Key: q3"} {
		if !strings.Contains(facts, want) {
			t.Errorf("job facts %q lack %q", facts, want)
		}
	}
	fits := core.FindByID(g, "gpu-fits-table").(*inputs.Tree)
	if !fits.IsVisible() {
		t.Fatal("fits table hidden for a queued job")
	}
	rows := fits.Root().Children
	if len(rows) != 4 {
		t.Fatalf("fits rows = %d, want one per resource", len(rows))
	}
	if rows[0].Label != "RTX 5060 Ti" || rows[0].Texts[1] != "yes" {
		t.Errorf("first fits row = %q %q", rows[0].Label, rows[0].Texts)
	}
	if rows[1].Label != "GTX 1660 SUPER" || rows[1].Texts[1] != "no" || rows[1].Texts[2] != "needs 8 GB, card has 2" {
		t.Errorf("second fits row = %q %q, want the server's reason", rows[1].Label, rows[1].Texts)
	}

	// A running job has chosen already: no fits table.
	running := childByLabel(t, big, "Running (1)")
	g.onRowClicked(running.Children[0])
	if fits.IsVisible() {
		t.Error("fits table shown for a running job")
	}
	if f := label("gpu-job-facts"); !strings.Contains(f, "Running on RTX 5060 Ti") || !strings.Contains(f, "Elapsed 2m") {
		t.Errorf("running facts = %q", f)
	}

	// A card.
	g.onRowClicked(big)
	if stack.Stack().ActivePage() != core.FindByID(g, "gpu-card-detail") {
		t.Fatal("clicking a card did not raise the card page")
	}
	if label("gpu-card-title") != "RTX 5060 Ti" {
		t.Errorf("card title = %q", label("gpu-card-title"))
	}
	cf := label("gpu-card-facts")
	for _, want := range []string{"Memory 14.9 / 16.0 GB · 94%", "Resident: qwen3:27b", "Routes here: 3 rule(s)", "Held by: sft llama", "Queued: 2"} {
		if !strings.Contains(cf, want) {
			t.Errorf("card facts %q lack %q", cf, want)
		}
	}

	// A group header has no detail: the card stays.
	g.onRowClicked(queued)
	if stack.Stack().ActivePage() != core.FindByID(g, "gpu-card-detail") {
		t.Error("clicking a group header changed the detail")
	}

	// A rule opens the form on that rule.
	routes := childByLabel(t, big, "Routes here (3)")
	g.onRowClicked(routes.Children[0])
	if stack.Stack().ActivePage() != core.FindByID(g, "gpu-rule-card") {
		t.Fatal("clicking a rule did not raise the rule page")
	}
	form := g.ruleForm()
	if form.Index() != 0 {
		t.Errorf("form edits rule %d, want 0", form.Index())
	}
	got := form.Rule()
	if got.Kind != "training" || got.Lane != gpuqueue.LaneGPU || got.GPUUUID != "GPU-a" || got.Tier == nil || *got.Tier != gpuqueue.TierConformance || got.VRAMMB != 14000 {
		t.Errorf("form shows %+v, want rule 1 whole", got)
	}

	// The selected job leaving the queue falls back to the hint.
	g.onRowClicked(childByLabel(t, big, "Queued (2)").Children[0])
	g.view.Queued = g.view.Queued[1:]
	g.render()
	if label("gpu-job-title") != "Select a job, a card or a rule." {
		t.Errorf("title after the job left = %q, want the hint", label("gpu-job-title"))
	}
}

// A job row offers its ticket only when the server named one and the shell
// gave the page a route for that ticket kind; the page never parses a key.
func TestGPUQueueTicketLink(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	link := core.FindByID(g, "gpu-ticket-link").(*inputs.Link)
	queued := childByLabel(t, childByLabel(t, g.tree().Root(), "RTX 5060 Ti"), "Queued (2)")

	g.onRowClicked(queued.Children[0]) // bug fix, ticket b1 of kind bugs
	if link.IsVisible() {
		t.Error("ticket link shown with no route to open it")
	}
	var opened string
	g.TicketRoutes = map[string]func(string){"sfttrainings": func(id string) { opened = "run " + id }}
	g.onRowClicked(queued.Children[0])
	if link.IsVisible() {
		t.Error("ticket link shown for a kind the shell has no route for")
	}
	g.TicketRoutes["bugs"] = func(id string) { opened = id }
	g.onRowClicked(queued.Children[0])
	if !link.IsVisible() || link.Text != "Open ticket b1" {
		t.Fatalf("ticket link = visible %v text %q", link.IsVisible(), link.Text)
	}
	g.openTicket()
	if opened != "b1" {
		t.Errorf("opened %q, want b1", opened)
	}
	g.onRowClicked(queued.Children[1]) // eval holdout: not a ticket job
	if link.IsVisible() {
		t.Error("ticket link shown for a job with no ticket")
	}
}

// gpuStubServer stands in for mci's gpu.* endpoints: it records each call's
// body per path and answers from replies; a path with an entry in fail
// answers 500 with that text.
type gpuStubServer struct {
	mu      sync.Mutex
	bodies  map[string][]map[string]any
	replies map[string]string
	fail    map[string]string
	// hold keeps a path's reply back, after its request is recorded, until
	// release(path) closes the channel.
	hold map[string]chan struct{}
}

func newGPUStub(t *testing.T, replies map[string]string) (*gpuStubServer, appsettings.Settings) {
	t.Helper()
	s := &gpuStubServer{bodies: map[string][]map[string]any{}, replies: replies, fail: map[string]string{}, hold: map[string]chan struct{}{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		s.mu.Lock()
		s.bodies[r.URL.Path] = append(s.bodies[r.URL.Path], body)
		msg, failing := s.fail[r.URL.Path]
		reply, ok := s.replies[r.URL.Path]
		held := s.hold[r.URL.Path]
		s.mu.Unlock()
		if held != nil {
			<-held
		}
		if failing {
			http.Error(w, msg, http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "no handler", http.StatusNotFound)
			return
		}
		w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	// Registered after srv.Close, so it runs first: a failing test must not
	// leave a handler blocked for srv.Close to wait on.
	t.Cleanup(func() {
		s.mu.Lock()
		paths := make([]string, 0, len(s.hold))
		for p := range s.hold {
			paths = append(paths, p)
		}
		s.mu.Unlock()
		for _, p := range paths {
			s.release(p)
		}
	})
	return s, appsettings.Settings{ServerURL: srv.URL + "/query"}
}

// release lets a held path's reply through; releasing twice, or a path never
// held, does nothing.
func (s *gpuStubServer) release(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, ok := s.hold[path]; ok {
		close(ch)
		delete(s.hold, path)
	}
}

func (s *gpuStubServer) calls(path string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.bodies[path]...)
}

// pump runs the page's UI queue until cond holds or the deadline passes. A
// condition is polled before the awaited state exists, so it must use
// findChild, never a fataling helper such as childByLabel.
func pumpGPU(t *testing.T, g *GpuQueue, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		g.Update()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	g.Update()
	if !cond() {
		t.Fatalf("condition not reached; status = %q", g.status)
	}
}

// A rule save posts the WHOLE list: the untouched rules ride along beside
// the edited one, every field of each, and the page lands the saved list
// and refetches.
func TestGPUQueueRuleSavePostsTheWholeList(t *testing.T) {
	want := gpuPageView().Rules
	edited := append([]gpuqueue.Rule(nil), want...)
	edited[1].Skill = "judge-*"
	echo, _ := json.Marshal(map[string]any{"rules": edited})
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.placement.set": string(echo),
		"/plugin/gpu.queue":         string(echo),
	})
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg

	g.showRule(1)
	form := g.ruleForm()
	core.FindByID(form, "gpu-rule-pattern").(*inputs.TextInput).SetText("judge-*")
	core.FindByID(form, "gpu-rule-save").(*inputs.Button).TriggerClick()

	// The save lands, then the page refetches (accepts and fits moved with
	// the policy); wait for the refetch to land too.
	pumpGPU(t, g, func() bool {
		return len(stub.calls("/plugin/gpu.queue")) > 0 && g.status == "" && len(g.view.Rules) == 4
	})
	calls := stub.calls("/plugin/gpu.placement.set")
	if len(calls) != 1 {
		t.Fatalf("placement.set calls = %d, want 1", len(calls))
	}
	posted, _ := calls[0]["rules"].([]any)
	if len(posted) != len(want) {
		t.Fatalf("posted %d rules, want the whole list of %d", len(posted), len(want))
	}
	first, _ := posted[0].(map[string]any)
	if first["kind"] != "training" || first["gpu_uuid"] != "GPU-a" || first["tier"] != float64(3) || first["vram_mb"] != float64(14000) {
		t.Errorf("untouched rule 1 came back changed: %v", first)
	}
	second, _ := posted[1].(map[string]any)
	if second["skill"] != "judge-*" || second["kind"] != "eval" || second["gpu_uuid"] != "GPU-a" {
		t.Errorf("edited rule 2 = %v, want only the glob changed", second)
	}
	third, _ := posted[2].(map[string]any)
	if third["skill"] != "code-*" || third["lane"] != float64(gpuqueue.LaneSmall) {
		t.Errorf("untouched rule 3 = %v", third)
	}
	if g.view.Rules[1].Skill != "judge-*" {
		t.Errorf("page rules[1].Skill = %q, want the saved list", g.view.Rules[1].Skill)
	}
}

// New rule opens the form empty (Delete hidden); saving appends it to the
// whole list. Deleting posts the list without that rule.
func TestGPUQueueNewAndDeleteRule(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.placement.set": `{"rules":[]}`,
		"/plugin/gpu.queue":         `{"gpus":[],"queued":[],"running":[],"rules":[]}`,
	})
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	core.FindByID(g, "gpu-new-rule").(*inputs.Button).TriggerClick()
	form := g.ruleForm()
	if g.detailStack().Stack().ActivePage() != core.FindByID(g, "gpu-rule-card") {
		t.Fatal("New rule did not raise the form")
	}
	if form.Index() != -1 {
		t.Errorf("new rule index = %d, want -1", form.Index())
	}
	if core.FindByID(form, "gpu-rule-delete").Base().IsVisible() {
		t.Error("Delete shown on a rule that does not exist yet")
	}
	core.FindByID(form, "gpu-rule-pattern").(*inputs.TextInput).SetText("judge-*")
	core.FindByID(form, "gpu-rule-save").(*inputs.Button).TriggerClick()
	pumpGPU(t, g, func() bool { return len(stub.calls("/plugin/gpu.placement.set")) == 1 })
	posted, _ := stub.calls("/plugin/gpu.placement.set")[0]["rules"].([]any)
	if len(posted) != 5 {
		t.Fatalf("posted %d rules, want the four existing plus the new one", len(posted))
	}
	last, _ := posted[4].(map[string]any)
	if last["skill"] != "judge-*" || last["lane"] != float64(gpuqueue.LaneGPU) {
		t.Errorf("new rule = %v", last)
	}

	g2 := newGPUPageForTest(t, gpuPageView())
	g2.cfg = cfg
	g2.showRule(2)
	if !core.FindByID(g2.ruleForm(), "gpu-rule-delete").Base().IsVisible() {
		t.Fatal("Delete hidden on an existing rule")
	}
	core.FindByID(g2.ruleForm(), "gpu-rule-delete").(*inputs.Button).TriggerClick()
	pumpGPU(t, g2, func() bool { return len(stub.calls("/plugin/gpu.placement.set")) == 2 })
	posted, _ = stub.calls("/plugin/gpu.placement.set")[1]["rules"].([]any)
	if len(posted) != 3 {
		t.Fatalf("delete posted %d rules, want 3", len(posted))
	}
	for _, r := range posted {
		if m, _ := r.(map[string]any); m["skill"] == "code-*" {
			t.Errorf("deleted rule 3 still posted: %v", m)
		}
	}
}

// A rule the server refuses reads in the status line with the server's
// wording (it names the rule), and the page keeps the rules it had.
func TestGPUQueueRuleRefusalReadsInStatus(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{})
	stub.fail["/plugin/gpu.placement.set"] = `gpu.placement.set: sched: rule 1 (*|*|gpu→GPU-x): unknown card "GPU-x"`
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	g.showRule(0)
	core.FindByID(g.ruleForm(), "gpu-rule-save").(*inputs.Button).TriggerClick()
	pumpGPU(t, g, func() bool { return strings.Contains(g.status, "unknown card") })
	if !strings.Contains(g.status, "rule 1") || !strings.Contains(g.status, "the rules are unchanged") {
		t.Errorf("status = %q, want the server's rule-naming refusal", g.status)
	}
	if len(g.view.Rules) != 4 {
		t.Errorf("rules after a refusal = %d, want the 4 it had", len(g.view.Rules))
	}
}

// An untouched form saved changes nothing: every rule field round-trips,
// including a target card the picker does not list.
func TestGPURuleFormRoundTripsEveryField(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	form := g.ruleForm()
	tier := gpuqueue.TierBackburner
	for _, r := range []gpuqueue.Rule{
		{},
		{Kind: "inference", Skill: "qwen3:*", Lane: gpuqueue.LaneSmall, GPUUUID: "GPU-b"},
		{Kind: "eval", Lane: gpuqueue.LaneCloud, Tier: &tier, VRAMMB: 8000},
		{Kind: "training", Lane: gpuqueue.LaneGPU, GPUUUID: "GPU-gone", VRAMMB: 14000},
	} {
		form.Edit(0, r)
		got := form.Rule()
		if got.Kind != r.Kind || got.Skill != r.Skill || got.Lane != r.Lane || got.GPUUUID != r.GPUUUID || got.VRAMMB != r.VRAMMB {
			t.Errorf("round trip of %+v gave %+v", r, got)
		}
		if (got.Tier == nil) != (r.Tier == nil) || (got.Tier != nil && *got.Tier != *r.Tier) {
			t.Errorf("tier round trip of %+v gave %+v", r.Tier, got.Tier)
		}
	}
}

// A failed fetch raises the banner and keeps the last render; the next good
// fetch hides it again.
func TestGPUQueueFetchFailureRaisesBanner(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{})
	stub.fail["/plugin/gpu.queue"] = "mci down"
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	banner := core.FindByID(g, "gpu-banner").(*inputs.NotificationList)
	if banner.Open {
		t.Fatal("banner open before any failure")
	}
	g.load()
	pumpGPU(t, g, func() bool { return banner.Open })
	// The banner paints the anatomy's text, not just its icon.
	if got := banner.BodyText(); got != "mci is not answering. The GPU queue cannot be read." {
		t.Errorf("banner text = %q", got)
	}
	if got := len(g.tree().Root().Children); got != 3 {
		t.Errorf("tree has %d resources after a failed fetch, want the 3 it had", got)
	}
	if g.status == "" {
		t.Error("failed fetch left the status line blank")
	}
	stub.mu.Lock()
	delete(stub.fail, "/plugin/gpu.queue")
	stub.replies["/plugin/gpu.queue"] = `{"gpus":[],"queued":[],"running":[],"rules":[]}`
	stub.mu.Unlock()
	g.load()
	pumpGPU(t, g, func() bool { return !banner.Open && g.status == "" })
}

// The poll ticker runs only while the page shows: appearing starts it and
// loads, disappearing stops it, and re-appearing never stacks a second.
func TestGPUPagePollLifecycle(t *testing.T) {
	_, cfg := newGPUStub(t, map[string]string{"/plugin/gpu.queue": `{"gpus":[],"queued":[],"running":[],"rules":[]}`})
	g := newGPUPageForTest(t, gpuqueue.View{})
	g.cfg = cfg
	if g.pollStop != nil {
		t.Fatal("ticker running before the page ever showed")
	}
	core.FireAppear(g)
	if g.pollStop == nil {
		t.Fatal("appearing started no ticker")
	}
	core.FireAppear(g)
	if g.pollStop == nil {
		t.Fatal("re-appearing stopped the ticker")
	}
	core.FireDisappear(g)
	if g.pollStop != nil {
		t.Fatal("disappearing left the ticker running")
	}
	core.FireAppear(g)
	core.FireUnmount(g)
	if g.pollStop != nil {
		t.Fatal("unmounting left the ticker running")
	}
}

// Constructing the page fetches nothing: no work goroutine is started, so
// nothing is queued for the UI thread. The first fetch waits for the page to
// show (OnAppear).
func TestGPUQueueConstructionFetchesNothing(t *testing.T) {
	g := newGPUPageForTest(t, gpuqueue.View{})
	time.Sleep(100 * time.Millisecond)
	if n := len(g.pendingUI); n != 0 {
		t.Errorf("constructing the page queued %d UI closures; a fetch started on its own", n)
	}
	if g.pollStop != nil {
		t.Error("constructing the page started the poll ticker")
	}
}

// The kebab offers only what a row can do: tier changes to other tiers,
// Unpin only on a pinned job, Remove — and nothing at all on rows that are
// not queued jobs.
func TestGPUQueueKebabActions(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	root := g.tree().Root()
	big := childByLabel(t, root, "RTX 5060 Ti")
	small := childByLabel(t, root, "GTX 1660 SUPER")
	labelsFor := func(n *inputs.TreeNode) []string {
		var out []string
		for col := gpuActionCol; col < gpuActionCol+gpuActionCount; col++ {
			if w := g.actionCell(n, col, "action"); w != nil && w.Base().IsVisible() {
				out = append(out, w.(*inputs.Button).Text)
			}
		}
		return out
	}
	bug := childByLabel(t, big, "Queued (2)").Children[0] // tier bugs, unpinned
	if got, want := labelsFor(bug), []string{"Tier: coverage", "Tier: conformance", "Tier: backburner", "Remove"}; !sameStrings(got, want) {
		t.Errorf("bug fix actions = %v, want %v", got, want)
	}
	sft := childByLabel(t, small, "Queued (1)").Children[0] // tier conformance, pinned
	if got, want := labelsFor(sft), []string{"Tier: bugs", "Tier: coverage", "Tier: backburner", "Unpin", "Remove"}; !sameStrings(got, want) {
		t.Errorf("pinned sft actions = %v, want %v", got, want)
	}
	for _, n := range []*inputs.TreeNode{big, childByLabel(t, big, "Queued (2)"), childByLabel(t, big, "Running (1)").Children[0], childByLabel(t, big, "Resident (1)").Children[0]} {
		if got := labelsFor(n); len(got) != 0 {
			t.Errorf("row %q offers actions %v; only queued jobs may", n.Label, got)
		}
	}
	if w := g.actionCell(bug, gpuActionCol, "Button"); w != nil {
		t.Error("a non-action cell type built an action button")
	}
}

// Picking a kebab entry calls the matching handler with the row's key: a
// tier change posts the tier name, Unpin the flag, Remove drops the job.
func TestGPUQueueKebabCallsHandlers(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{
		"/plugin/gpu.retarget": `{"ok":true,"running":[],"queued":[{"key":"q2","label":"sft qwen","tier":4,"tier_name":"backburner","lane":1,"lane_name":"gpu","kind":"training"}]}`,
		"/plugin/gpu.remove":   `{"ok":true}`,
		"/plugin/gpu.queue":    `{"gpus":[],"queued":[],"running":[],"rules":[]}`,
	})
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	small := childByLabel(t, g.tree().Root(), "GTX 1660 SUPER")
	sft := childByLabel(t, small, "Queued (1)").Children[0]

	g.onRowAction(inputs.RowActionEvent{Col: gpuActionCol + 3, Row: inputs.RowActivated{Node: sft}}) // backburner
	pumpGPU(t, g, func() bool { return len(stub.calls("/plugin/gpu.retarget")) == 1 })
	if b := stub.calls("/plugin/gpu.retarget")[0]; b["key"] != "q2" || b["tier"] != "backburner" {
		t.Errorf("tier change body = %v", b)
	}
	// The reply re-renders the tree: the job now reads its new tier.
	pumpGPU(t, g, func() bool {
		return len(g.view.Queued) == 1 && g.view.Queued[0].TierName == "backburner"
	})

	// Unpin posts the flag and no card.
	g2 := newGPUPageForTest(t, gpuPageView())
	g2.cfg = cfg
	small2 := childByLabel(t, g2.tree().Root(), "GTX 1660 SUPER")
	g2.onRowAction(inputs.RowActionEvent{Col: gpuActionCol + gpuActionUnpin, Row: inputs.RowActivated{Node: childByLabel(t, small2, "Queued (1)").Children[0]}})
	pumpGPU(t, g2, func() bool { return len(stub.calls("/plugin/gpu.retarget")) == 2 })
	if b := stub.calls("/plugin/gpu.retarget")[1]; b["key"] != "q2" || b["unpin"] != true || b["gpu_uuid"] != nil {
		t.Errorf("unpin body = %v", b)
	}

	// Remove calls gpu.remove, then refetches.
	g3 := newGPUPageForTest(t, gpuPageView())
	g3.cfg = cfg
	small3 := childByLabel(t, g3.tree().Root(), "GTX 1660 SUPER")
	g3.onRowAction(inputs.RowActionEvent{Col: gpuActionCol + gpuActionRemove, Row: inputs.RowActivated{Node: childByLabel(t, small3, "Queued (1)").Children[0]}})
	pumpGPU(t, g3, func() bool { return len(stub.calls("/plugin/gpu.remove")) == 1 })
	if b := stub.calls("/plugin/gpu.remove")[0]; b["key"] != "q2" {
		t.Errorf("remove body = %v", b)
	}

	// An action on a row that is not a queued job does nothing.
	before := len(stub.calls("/plugin/gpu.retarget"))
	g3.onRowAction(inputs.RowActionEvent{Col: gpuActionCol + 3, Row: inputs.RowActivated{Node: small3}})
	g3.Update()
	if len(stub.calls("/plugin/gpu.retarget")) != before {
		t.Error("a kebab action on a resource row called the server")
	}
}

// A refused retarget reads in the status line with the server's reason, and
// the tree stays as the server last said it.
func TestGPUQueueRetargetRefusalReadsInStatus(t *testing.T) {
	stub, cfg := newGPUStub(t, map[string]string{})
	stub.fail["/plugin/gpu.retarget"] = `gpu.retarget: "q3" does not fit gpu1: needs 8 GB, card has 2`
	g := newGPUPageForTest(t, gpuPageView())
	g.cfg = cfg
	g.retarget("q3", "GPU-b", false, "")
	pumpGPU(t, g, func() bool { return strings.Contains(g.status, "does not fit gpu1") })
	if !strings.Contains(g.status, "needs 8 GB, card has 2") || !strings.Contains(g.status, "nothing was moved") {
		t.Errorf("status = %q", g.status)
	}
	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	if got := childLabels(childByLabel(t, big, "Queued (2)")); !sameStrings(got, []string{"bug fix", "eval holdout"}) {
		t.Errorf("queue after a refusal = %v, want unchanged", got)
	}
}

// Display names shorten vendor prefixes and number duplicate models so
// resource rows read as cards, never as indexes.
func TestGPUCardLabels(t *testing.T) {
	gpus := []gpuqueue.GPUInfo{
		{Index: 0, Name: "NVIDIA GeForce RTX 5060 Ti"},
		{Index: 1, Name: "NVIDIA GeForce GTX 1660 SUPER"},
	}
	got := gpuCardLabels(gpus, nil)
	if got[0] != "RTX 5060 Ti" || got[1] != "GTX 1660 SUPER" {
		t.Errorf("labels = %v", got)
	}
	dupes := []gpuqueue.GPUInfo{
		{Index: 0, Name: "NVIDIA GeForce RTX 5060 Ti"},
		{Index: 1, Name: "NVIDIA GeForce RTX 5060 Ti"},
	}
	got = gpuCardLabels(dupes, nil)
	if got[0] != "RTX 5060 Ti 0" || got[1] != "RTX 5060 Ti 1" {
		t.Errorf("duplicate labels = %v", got)
	}
	// No inventory: an index fallback, never blank.
	got = gpuCardLabels(nil, []int{2})
	if got[2] != "GPU 2" {
		t.Errorf("fallback = %v", got)
	}
}

func TestGPUSampleMemPct(t *testing.T) {
	if got := gpuSampleMemPct(gpuqueue.GPUSample{MemUsedMB: 8192, MemTotalMB: 16384}); got != 50 {
		t.Errorf("half memory = %v, want 50", got)
	}
	// No capacity reported: a NaN gap, never 0% (a lie about an idle card)
	// or +Inf (a spike that wrecks the axis).
	for _, s := range []gpuqueue.GPUSample{{}, {MemUsedMB: 100}} {
		if got := gpuSampleMemPct(s); !math.IsNaN(got) {
			t.Errorf("zero total = %v, want NaN", got)
		}
	}
}

func TestGPUWaitText(t *testing.T) {
	for sec, want := range map[float64]string{0: "0s", 45: "45s", 65: "1m", 125: "2m", 3600: "1h0m", 7380: "2h3m", -3: "0s"} {
		if got := gpuWaitText(sec); got != want {
			t.Errorf("gpuWaitText(%v) = %q, want %q", sec, got, want)
		}
	}
}

// Samples interleave by card in the ring; frames regroup one series per
// card in index order with ascending times, so overlay colours stay keyed
// to the card. A bad timestamp drops its sample, never the fetch.
func TestGPUUtilMemFrames(t *testing.T) {
	v := gpuqueue.View{History: []gpuqueue.GPUSample{
		{At: "2026-09-08T10:00:00Z", Index: 1, Name: "1660", UtilPct: 12, MemUsedMB: 512, MemTotalMB: 12288},
		{At: "2026-09-08T10:00:00Z", Index: 0, Name: "5060", UtilPct: 94, MemUsedMB: 15234, MemTotalMB: 16384},
		{At: "2026-09-08T10:00:05Z", Index: 0, Name: "5060", UtilPct: 96, MemUsedMB: 15240, MemTotalMB: 16384},
		{At: "not-a-time", Index: 0, Name: "5060"},
		{At: "2026-09-08T10:00:05Z", Index: 1, Name: "1660", UtilPct: 14, MemUsedMB: 520, MemTotalMB: 12288},
	}}
	util, mem := gpuUtilMemFrames(v)
	if len(util) != 2 || len(mem) != 2 {
		t.Fatalf("frames = %d/%d, want 2/2", len(util), len(mem))
	}
	// Cards the inventory did not list are named from their samples.
	if util[0].Name != "5060" || util[1].Name != "1660" {
		t.Errorf("series = %q %q", util[0].Name, util[1].Name)
	}
	if n := util[0].Fields[1].Len(); n != 2 {
		t.Fatalf("gpu0 points = %d, want 2 (bad row dropped)", n)
	}
	if v := util[0].Fields[1].Num(0); v != 94 {
		t.Errorf("gpu0 first util = %v, want 94", v)
	}
	if v := mem[1].Fields[1].Num(1); math.Abs(v-100*520.0/12288.0) > 1e-9 {
		t.Errorf("gpu1 second mem = %v", v)
	}
	if t0, t1 := util[0].Fields[0].Time(0), util[0].Fields[0].Time(1); !t1.After(t0) {
		t.Errorf("times not ascending: %v %v", t0, t1)
	}
	if u, m := gpuUtilMemFrames(gpuqueue.View{}); len(u) != 0 || len(m) != 0 {
		t.Error("empty ring built frames")
	}
}

// Spill groups one series per resident model: a lift off zero is the moment
// a model stopped fitting the card.
func TestGPUSpillSeries(t *testing.T) {
	got := gpuSpillSeries([]gpuqueue.SpillSample{
		{At: "2026-09-08T10:00:00Z", Model: "qwen27b", SpilledMB: 0},
		{At: "2026-09-08T10:00:00Z", Model: "small", SpilledMB: 0},
		{At: "2026-09-08T10:00:05Z", Model: "qwen27b", SpilledMB: 973.5},
		{At: "not-a-time", Model: "qwen27b", SpilledMB: 0},
	})
	if len(got) != 2 || got[0].Name != "qwen27b" || got[1].Name != "small" {
		t.Fatalf("series = %+v", got)
	}
	if n := got[0].Fields[1].Len(); n != 2 || got[0].Fields[1].Num(1) != 973.5 {
		t.Errorf("qwen points = %d, last %v", n, got[0].Fields[1].Num(1))
	}
	if got[1].Fields[1].Num(0) != 0 {
		t.Error("a resident zero was not recorded as zero")
	}
	if got := gpuSpillSeries(nil); len(got) != 0 {
		t.Error("empty ring built frames")
	}
}

// The strip charts take their frames from the fetch, and selecting a card
// gives its three sparklines that card's series only. An empty ring leaves
// the previous render rather than blanking it.
func TestGPUQueueChartsAndSparklines(t *testing.T) {
	v := gpuPageView()
	v.History = []gpuqueue.GPUSample{
		{At: "2026-09-08T10:00:00Z", Index: 0, Name: "RTX 5060 Ti", UtilPct: 94, MemUsedMB: 15234, MemTotalMB: 16384, TempC: 71},
		{At: "2026-09-08T10:00:00Z", Index: 1, Name: "GTX 1660 SUPER", UtilPct: 5, MemUsedMB: 512, MemTotalMB: 6144, TempC: 40},
		{At: "2026-09-08T10:00:05Z", Index: 0, Name: "RTX 5060 Ti", UtilPct: 96, MemUsedMB: 15240, MemTotalMB: 16384, TempC: 72},
	}
	v.Spill = []gpuqueue.SpillSample{{At: "2026-09-08T10:00:00Z", Model: "qwen27b", SpilledMB: 100}}
	g := newGPUPageForTest(t, v)
	chart := func(id string) *charts.Chart { return core.FindByID(g, id).(*charts.Chart) }
	if n := len(chart("gpu-chart-util").Frames()); n != 2 {
		t.Errorf("util chart has %d series, want one per card", n)
	}
	if n := len(chart("gpu-chart-mem").Frames()); n != 2 {
		t.Errorf("memory chart has %d series, want one per card", n)
	}
	if n := len(chart("gpu-chart-spill").Frames()); n != 1 {
		t.Errorf("spill chart has %d series, want one per model", n)
	}

	big := childByLabel(t, g.tree().Root(), "RTX 5060 Ti")
	g.onRowClicked(big)
	for _, id := range []string{"gpu-card-spark", "gpu-card-spark-mem", "gpu-card-spark-temp"} {
		frames := chart(id).Frames()
		if len(frames) != 1 || frames[0].Fields[1].Len() != 2 {
			t.Errorf("%s frames = %d (points %v), want the big card's 2 samples", id, len(frames), frames)
		}
	}

	// A fetch with an empty ring keeps the lines it had.
	g.view.History = nil
	g.view.Spill = nil
	g.render()
	if n := len(chart("gpu-chart-util").Frames()); n != 2 {
		t.Errorf("util chart blanked to %d series on an empty ring", n)
	}
}

// The rail mounts the page as its own GPU destination, directly ahead of
// Review. Its icon is `dashboard`, not the plan's `memory`: the embedded Material set has no memory glyph.
func TestMainRailMountsGPUAheadOfReview(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	mp := &MainPage{BaseWidget: core.NewBaseWidget("mainPage")}
	mp.Build()
	rail, ok := core.FindByID(mp, "main-rail").(*inputs.TabView)
	if !ok || rail == nil {
		t.Fatal("main-rail nav rail not found in layout")
	}
	shell := WrapTabViewShell(rail, ShellRail)
	gpu := ShellPageIndex(shell, func(w core.Widget) bool { _, ok := w.(*GpuQueue); return ok })
	review := ShellPageIndex(shell, func(w core.Widget) bool { _, ok := w.(*Models); return ok })
	if gpu < 0 {
		t.Fatal("GPU page missing from the main rail")
	}
	if review != gpu+1 {
		t.Errorf("Review is at %d, GPU at %d; the GPU page belongs directly ahead of Review", review, gpu)
	}
	if btn := rail.HeaderButton(gpu); btn == nil || btn.IconName != "dashboard" {
		t.Errorf("GPU tab icon = %v, want dashboard", btn)
	}
	// The menu glyph lives on the bar's project button now, not on a rail
	// action: Build's literal lands on the button whatever the rail's tabs
	// number.
	btn, ok := core.FindByID(mp, topBarProjectID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("bar project button missing from layout")
	} else if btn.IconName != "menu" {
		t.Errorf("bar project button icon = %q, want menu", btn.IconName)
	}
}

// The Review page no longer builds, slots or polls a GPU pane: its Runs tab
// keeps the architecture catalog and the staging row, and nothing looks up
// review-gpuqueue.
func TestReviewPageHasNoGPUPane(t *testing.T) {
	r := NewModels()
	r.wireTabs()
	for _, id := range []string{"review-gpuqueue", "review-gpuqueue-tree", "review-gpuqueue-charts", "models-gpuqueue-slot"} {
		if core.FindByID(r, id) != nil {
			t.Errorf("the Review page still builds %q", id)
		}
	}
	runs := core.FindByID(r, "models-runs")
	for _, id := range []string{"models-arch-tree", "models-dataset-picker", "models-composition", "models-train"} {
		if core.FindByID(runs, id) == nil {
			t.Errorf("the Runs tab lost %q", id)
		}
	}
}

// The action columns fold into one kebab per queued row, end to end through
// the real Tree: after a layout and a draw each queued row carries a kebab,
// its menu lists exactly that row's actions, and non-job rows carry none.
func TestGPUQueueKebabFoldsIntoOneMenuPerQueuedRow(t *testing.T) {
	g := newGPUPageForTest(t, gpuPageView())
	layoutGPUPage(g, 1280, 900)
	surf := canvas.NewCPUSurface(1280, 900)
	g.Draw(surf)
	tree := g.tree()
	if !tree.ActionsFolded() {
		t.Fatal("the action columns did not fold into a kebab")
	}
	var kebabs []*inputs.Button
	for _, c := range tree.Children() {
		if b, ok := c.(*inputs.Button); ok && b.Text == "" {
			kebabs = append(kebabs, b)
		}
	}
	// Three queued rows carry a kebab; resources, groups and the running
	// row offer no action, so they draw none.
	if len(kebabs) != 3 {
		t.Fatalf("kebab buttons = %d, want one per queued row (3)", len(kebabs))
	}
	var menus []string
	for _, b := range kebabs {
		b.TriggerClick()
		m := tree.ActionsMenu()
		if m == nil {
			t.Fatal("pressing a kebab opened no menu")
		}
		var labels []string
		for _, it := range m.Items {
			labels = append(labels, it.Label)
		}
		menus = append(menus, strings.Join(labels, "|"))
	}
	joined := strings.Join(menus, "\n")
	for _, want := range []string{
		"Tier: coverage|Tier: conformance|Tier: backburner|Remove", // the unpinned bugs job
		"Tier: bugs|Tier: coverage|Tier: backburner|Unpin|Remove",  // the pinned conformance job
		"Tier: bugs|Tier: coverage|Tier: backburner|Remove",        // the unpinned conformance job
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("no kebab menu reads %q; menus:\n%s", want, joined)
		}
	}
}
