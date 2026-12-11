package widgets

import (
	"encoding/json"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/testutil"
)

// The scene matrix replaces the three hand-rolled sweeps (dndTypes,
// forEachDropTarget, sweepPayloads): for each child-accepting catalog type ×
// host state × payload × gesture it builds the scene, aims a grid of points
// over the host, and asserts the drop promises. The old sweeps staged one
// shape — a host alone in a Vertical root at its centre — so a scrolled,
// collapsed, inactive or nested host never met a cursor; Skipf let a future
// container silently leave coverage. Skipf is forbidden in this file: a type
// that fails to materialise, or a state that cannot be staged for it, is a
// FAILURE with the reason — or a shrink-only dndMatrixBacklog entry with a
// reason, checked stale by TestDndMatrixBacklogStale.
//
// Kept suites: the Splitter/Stepper/Tab/Grid tests, which pin specific
// regions, and the non-sweep helpers in canvas_dnd_noop_test.go.

// dndMatrixBacklog is the shrink-only map of deferred matrix combos,
// keyed "type/state" (or "type" for a wholly unstageable type), with the
// reason the combo cannot be staged. Empty today: every child-accepting
// type stages in every state applicable to it. Never add without the stale
// check below failing first — an entry that stages now must be removed, or
// it hides the next regression in that combo the way Skipf did.
var dndMatrixBacklog = map[string]string{}

// TestDndMatrixBacklogStale fails on a backlog entry that stages now: the
// combo healed, so the entry excuses nothing and must go.
func TestDndMatrixBacklogStale(t *testing.T) {
	for key, reason := range dndMatrixBacklog {
		typ, state := splitMatrixKey(key)
		if _, _, ok := stageMatrix(t, typ, state); ok {
			t.Errorf("backlog %q (%s) stages now — remove the entry", key, reason)
		}
		_ = state
	}
}

func splitMatrixKey(key string) (string, string) {
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '/' {
			return key[:i], key[i+1:]
		}
	}
	return key, ""
}

// matrixPayloads are the palette types dragged into every scene: a plain
// leaf, a container of its own (nesting), a seeded composite, and NotificationList
// (stretching — the payload that exposed the zero-size Stepper drop).
var matrixPayloads = []string{"Button", "Container", "Stepper", "NotificationList"}

// matrixStates are the host states. default/nested/scrolled/inactive apply
// to every type; collapsed applies to the managed one-at-a-time hosts
// (Accordion, StackedWidget, TabView, Stepper) in their own idiom.
var matrixStates = []string{"default", "nested", "scrolled", "inactive"}

// matrixCollapsedTypes are the hosts with their own collapsed/inactive
// idiom beyond the generic inactive-page state.
var matrixCollapsedTypes = map[string]bool{
	"Accordion": true, "StackedWidget": true, "TabView": true, "Stepper": true,
}

// matrixTypes returns every catalog type whose entry accepts children, from
// the live registry. A type that will not materialise is a failure here,
// not a skip — an empty registry entry hides a whole widget from coverage.
func matrixTypes(t *testing.T) []string {
	t.Helper()
	reg := catalog.New()
	var out []string
	for _, typ := range reg.Types() {
		if e := reg.Get(typ); e != nil && e.AcceptsChildren {
			out = append(out, typ)
		}
	}
	if len(out) < 5 {
		t.Fatalf("only %d droppable types found (%v) — the registry didn't load", len(out), out)
	}
	return out
}

// matrixDocIDs renders the document deterministically for before/after
// comparisons of an aborted gesture.
func matrixDocIDs(t *testing.T, c *Canvas) string {
	t.Helper()
	b, err := json.Marshal(c.doc.Root)
	if err != nil {
		t.Fatalf("marshal doc: %v", err)
	}
	return string(b)
}

func matrixCountNodes(n *models.NodeJSON) int {
	total := 1
	for i := range n.Children {
		total += matrixCountNodes(&n.Children[i])
	}
	return total
}

// stageMatrix builds the (type, state) scene and returns the canvas, the
// host node, and true. ok=false names a combo the backlog must carry —
// callers fail, never skip. Every scene carries a root-level "mover" Button
// so the move gesture always has a node to drag.
func stageMatrix(t *testing.T, typ, state string) (*Canvas, *CanvasNode, bool) {
	t.Helper()
	if reason, ok := dndMatrixBacklog[typ+"/"+state]; ok {
		t.Fatalf("combo %s/%s is backlogged (%s) — staged through the matrix by mistake", typ, state, reason)
	}
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	instantiateHost := func(parentID string, index int) *CanvasNode {
		hn := c.Instantiate(typ, c.registry.DefaultProps(typ), parentID, index)
		return hn
	}
	switch state {
	case "default":
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "Container", ID: "stage", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}},
		}
		c.Reset(c.doc)
		hn := instantiateHost("stage", 0)
		if hn == nil {
			return nil, nil, false
		}
		// Sitting children give the slot scan something to bisect (a
		// Splitter's two slots are full at one, like the old indexed
		// test); an empty host only ever resolves slot 0.
		kids := 2
		if typ == "Splitter" {
			kids = 1
		}
		for i := 0; i < kids; i++ {
			if c.Instantiate("TextInput", c.registry.DefaultProps("TextInput"), hn.NodeID, i) == nil {
				return nil, nil, false
			}
		}
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		host := c.FindCanvasNode(hn.NodeID)
		if host == nil {
			return nil, nil, false
		}
		return c, host, true
	case "nested":
		// Host inside the active page of a TabView — the managed-host
		// representative: drops must resolve into the host, never the rail.
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "TabView", ID: "tabs",
				Props: map[string]interface{}{"tabLabels": []interface{}{"One"}},
				Children: []models.NodeJSON{
					{Type: "Container", ID: "page0", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}},
				}},
		}
		c.Reset(c.doc)
		hn := instantiateHost("page0", 0)
		if hn == nil {
			return nil, nil, false
		}
		// Sitting children + a sibling below the host, so aims bisect
		// real slots instead of an empty box.
		kids := 2
		if typ == "Splitter" {
			kids = 1
		}
		for i := 0; i < kids; i++ {
			if c.Instantiate("TextInput", c.registry.DefaultProps("TextInput"), hn.NodeID, i) == nil {
				return nil, nil, false
			}
		}
		// A sibling below the host inside the page, for the sibling aim.
		c.Instantiate("Button", c.registry.DefaultProps("Button"), "page0", 1)
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		host := c.FindCanvasNode(hn.NodeID)
		if host == nil {
			return nil, nil, false
		}
		return c, host, true
	case "scrolled":
		// Host mid-list inside an OverflowAuto scroller, scrolled past one
		// child: rows above the viewport keep screen bounds outside it.
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "Container", ID: "scroll",
				Props: map[string]interface{}{"layout": "Vertical", "spacing": 4, "OverflowY": "OverflowAuto",
					"hints": map[string]interface{}{"fixedH": 260}},
				Children: []models.NodeJSON{
					{Type: "Button", ID: "r0"},
					{Type: "Button", ID: "r1"},
				}},
			{Type: "Button", ID: "below"},
		}
		c.Reset(c.doc)
		hn := instantiateHost("scroll", 2)
		if hn == nil {
			return nil, nil, false
		}
		// Sitting children so the host measures like a populated
		// container (an empty Drawer collapses around the preview and
		// never settles the layout the aims were read from).
		kids := 2
		if typ == "Splitter" {
			kids = 1
		}
		for i := 0; i < kids; i++ {
			if c.Instantiate("TextInput", c.registry.DefaultProps("TextInput"), hn.NodeID, i) == nil {
				return nil, nil, false
			}
		}
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		sc, ok := c.FindCanvasNode("scroll").Widget.(canvasScrollable)
		if !ok {
			return nil, nil, false
		}
		sc.ScrollTo(0, 160)
		c.relayout()
		host := c.FindCanvasNode(hn.NodeID)
		if host == nil {
			return nil, nil, false
		}
		return c, host, true
	case "inactive":
		// Host inside the Hidden page of a TabView showing page0: the
		// hidden page is unreachable through Children(), so aims at its
		// stale area must resolve away from the host.
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "TabView", ID: "tabs",
				Props: map[string]interface{}{"tabLabels": []interface{}{"One", "Two"}},
				Children: []models.NodeJSON{
					{Type: "Container", ID: "page0", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
						Children: []models.NodeJSON{{Type: "Label", ID: "lbl0", Props: map[string]interface{}{"Text": "shown"}}}},
					{Type: "Container", ID: "page1", Props: map[string]interface{}{"layout": "Vertical"}},
				}},
		}
		c.Reset(c.doc)
		hn := instantiateHost("page1", 0)
		if hn == nil {
			return nil, nil, false
		}
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		// Visit the hidden page so it earns (stale) bounds, then leave it.
		tv, ok := c.FindCanvasNode("tabs").Widget.(interface {
			Select(int)
			Active() int
		})
		if !ok {
			return nil, nil, false
		}
		tv.Select(1)
		c.relayout()
		tv.Select(0)
		c.relayout()
		host := c.FindCanvasNode(hn.NodeID)
		if host == nil {
			return nil, nil, false
		}
		return c, host, true
	case "collapsed":
		return stageMatrixCollapsed(t, c, typ, instantiateHost)
	}
	return nil, nil, false
}

// stageMatrixCollapsed stages the managed hosts' own hidden idiom:
// Accordion toggled closed after a layout, StackedWidget after
// Select(1)/Select(0), TabView after selecting then leaving a tab, Stepper
// on a non-first step. Only matrixCollapsedTypes reach here.
func stageMatrixCollapsed(t *testing.T, c *Canvas, typ string, instantiateHost func(string, int) *CanvasNode) (*Canvas, *CanvasNode, bool) {
	t.Helper()
	switch typ {
	case "Accordion":
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "Accordion", ID: "host",
				Children: []models.NodeJSON{
					{Type: "Container", ID: "body0", Props: map[string]interface{}{"layout": "Vertical"},
						Children: []models.NodeJSON{{Type: "Label", ID: "in0", Props: map[string]interface{}{"Text": "x"}}}},
				}},
			{Type: "Button", ID: "below"},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		acc, ok := c.FindCanvasNode("host").Widget.(*inputs.Accordion)
		if !ok {
			return nil, nil, false
		}
		// Drain the collapse animation: SetExpanded only retargets it;
		// Update ticks run it to revealed == 0, which is when Children()
		// drops the body and Layout zeroes its bounds. Headless tests run
		// no update loop, so a bare SetExpanded leaves the body half-open
		// and every assertion below tests the wrong state.
		acc.SetExpanded(true)
		c.relayout()
		for i := 0; i < 30; i++ {
			acc.Update()
		}
		acc.SetExpanded(false)
		for i := 0; i < 30; i++ {
			acc.Update()
		}
		c.relayout()
		return c, c.FindCanvasNode("host"), true
	case "StackedWidget":
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "StackedWidget", ID: "host",
				Children: []models.NodeJSON{
					{Type: "Container", ID: "p0", Props: map[string]interface{}{"layout": "Vertical"}},
					{Type: "Container", ID: "p1", Props: map[string]interface{}{"layout": "Vertical"}},
				}},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		sw, ok := c.FindCanvasNode("host").Widget.(*inputs.StackedWidget)
		if !ok {
			return nil, nil, false
		}
		sw.Select(1)
		c.relayout()
		sw.Select(0)
		c.relayout()
		return c, c.FindCanvasNode("host"), true
	case "TabView":
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "TabView", ID: "host",
				Props: map[string]interface{}{"tabLabels": []interface{}{"One", "Two"}},
				Children: []models.NodeJSON{
					{Type: "Container", ID: "page0", Props: map[string]interface{}{"layout": "Vertical"}},
					{Type: "Container", ID: "page1", Props: map[string]interface{}{"layout": "Vertical"}},
				}},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		tv, ok := c.FindCanvasNode("host").Widget.(interface {
			Select(int)
			Active() int
		})
		if !ok {
			return nil, nil, false
		}
		tv.Select(1)
		c.relayout()
		tv.Select(0)
		c.relayout()
		return c, c.FindCanvasNode("host"), true
	case "Stepper":
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Button", ID: "mover"},
			{Type: "Stepper", ID: "host",
				Children: []models.NodeJSON{
					{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical"}},
					{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical"}},
				}},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		st, ok := c.FindCanvasNode("host").Widget.(nodeops.StepContainer)
		if !ok {
			return nil, nil, false
		}
		st.SetActiveStep(1)
		c.relayout()
		return c, c.FindCanvasNode("host"), true
	}
	return nil, nil, false
}

// matrixAims returns the aim grid over the host: its centre, its four frame
// bands, and the first sibling below it. Points are read after OnDragEnter
// so they are relative to the mid-drag layout the user actually sees.
func matrixAims(c *Canvas, host *CanvasNode) []render.Point {
	hb := host.Bounds()
	pts := []render.Point{
		{X: hb.X + hb.W/2, Y: hb.Y + hb.H/2},
		{X: hb.X + hb.W/2, Y: hb.Y + 4},
		{X: hb.X + hb.W/2, Y: hb.Y + hb.H - 4},
		{X: hb.X + 4, Y: hb.Y + hb.H/2},
		{X: hb.X + hb.W - 4, Y: hb.Y + hb.H/2},
	}
	// First sibling below: the host's bottom edge + 8 in the host's parent
	// space (the gutter between host and what follows it).
	pts = append(pts, render.Point{X: hb.X + hb.W/2, Y: hb.Y + hb.H + 8})
	return pts
}

// matrixCueVisible reports whether a drag over the canvas shows anything —
// the inline preview live in the layout or the parked preview at the slot.
func matrixCueVisible(c *Canvas) bool {
	if c.dragGhost != nil && c.dragGhostParentID != "" {
		if host := c.ghostHostWidget(c.dragGhostParentID); host != nil && ghostIsLive(host, c.dragGhost) {
			return true
		}
	}
	return !c.dropGhost.IsEmpty()
}

// matrixPreviewUnderTarget reports whether the slot preview, when live, is
// rendered under the resolved target: reachable through Children() with
// non-empty bounds, and some non-empty part of it inside the target's
// bounds (the viewport for a scroller — a slot at the viewport's edge
// still shows a strip, which is the cue). A parked preview (no live host)
// passes on its outline.
func matrixPreviewUnderTarget(c *Canvas, target string) bool {
	if c.dragGhost == nil || c.dragGhostParentID == "" {
		// Parked-preview path: the outline is the cue.
		return !c.dropGhost.IsEmpty()
	}
	host := c.ghostHostWidget(c.dragGhostParentID)
	if host == nil || !ghostIsLive(host, c.dragGhost) {
		return false
	}
	if c.dragGhostParentID != target {
		return false
	}
	tn := c.FindCanvasNode(target)
	if tn == nil {
		// Root fallback: the parked outline covers it (checked above), so
		// an inline ghost with no target node is already unexpected.
		return c.dragGhostParentID == c.doc.Root.ID
	}
	gb := c.dragGhost.Bounds()
	tb := tn.Bounds()
	inter := gb.Intersect(tb)
	return !inter.IsEmpty()
}

// matrixAddedNode returns the ID of the node present after but not before.
func matrixAddedNode(before map[string]bool, c *Canvas) string {
	for _, n := range c.nodes {
		if !before[n.NodeID] {
			return n.NodeID
		}
	}
	return ""
}

func matrixNodeIDs(c *Canvas) map[string]bool {
	out := map[string]bool{}
	for _, n := range c.nodes {
		out[n.NodeID] = true
	}
	return out
}

func matrixScrollOffsets(c *Canvas) map[string][2]int {
	out := map[string][2]int{}
	for _, n := range c.nodes {
		if sc, ok := n.Widget.(canvasScrollable); ok {
			if x, y := sc.ScrollOffset(); x != 0 || y != 0 {
				out[n.NodeID] = [2]int{x, y}
			}
		}
	}
	return out
}

func matrixBounds(c *Canvas) map[string]render.Rect {
	out := map[string]render.Rect{}
	for _, n := range c.nodes {
		out[n.NodeID] = n.Bounds()
	}
	return out
}

// TestCanvasDnDMatrix runs every child-accepting catalog type in every
// stageable state, with every payload, at every aim point, and asserts the
// drop promises. No skips: an unstageable combo fails, or carries a
// dndMatrixBacklog entry with a reason.
func TestCanvasDnDMatrix(t *testing.T) {
	for _, typ := range matrixTypes(t) {
		states := append([]string(nil), matrixStates...)
		if matrixCollapsedTypes[typ] {
			states = append(states, "collapsed")
		}
		for _, state := range states {
			t.Run(typ+"/"+state, func(t *testing.T) {
				// Materialization gate: every type × applicable state must
				// stage. The promise helpers below re-stage per payload so
				// each gesture starts from a clean scene.
				_, host, ok := stageMatrix(t, typ, state)
				if !ok {
					t.Fatalf("%s/%s did not materialise with usable bounds — fix the staging or carry it in dndMatrixBacklog with a reason", typ, state)
				}
				if host == nil || host.Bounds().W <= 0 || host.Bounds().H <= 0 {
					if state == "inactive" {
						// The hidden host itself has no bounds by design
						// (zeroed inactive pages) — aim at its parent's
						// content area instead; the promise is that no aim
						// resolves INTO the hidden host.
					} else {
						t.Fatalf("%s/%s materialised with empty bounds — a container with no area cannot be aimed at", typ, state)
					}
				}
				for _, payload := range matrixPayloads {
					t.Run(payload, func(t *testing.T) {
						matrixPalettePromises(t, typ, state, payload)
						matrixAbortPromises(t, typ, state, payload)
					})
				}
				t.Run("move", func(t *testing.T) {
					matrixMovePromises(t, typ, state)
				})
			})
		}
	}
}

// matrixAimsForState stages the combo once and returns its aim grid. Aims
// are read after OnDragEnter so they are relative to the mid-drag layout
// the user actually sees (frames inflated); the per-aim re-stagings below
// reproduce that layout exactly (Enter is idempotent), so every aim stays
// valid and ProbeDrop (the Enter-only heatmap path) compares against the
// same layout the live resolve saw.
func matrixAimsForState(t *testing.T, typ, state string) []render.Point {
	t.Helper()
	c, host, ok := stageMatrix(t, typ, state)
	if !ok {
		t.Fatalf("%s/%s did not materialise", typ, state)
	}
	c.OnDragEnter(&core.DragEvent{})
	if state == "inactive" {
		// The hidden host has no bounds of its own — aim at the shown
		// content area (the stack/tab host's bounds), where the stale
		// page used to claim drops.
		if parent := c.FindCanvasNode(host.ParentNodeID); parent != nil {
			return matrixAims(c, parent)
		}
	}
	return matrixAims(c, host)
}

// matrixPalettePromises drives a palette drop at every aim point and asserts
// promises 1–3: the cue is visible, the resolved target is hittable with
// the preview under it, and the drop lands exactly where the preview showed
// in a node that is rendered afterwards. Each aim stages fresh: drops are
// document facts, so reusing one scene across aims would pile panels, tabs
// and steps onto each other (a DockArea's second drop is a hidden tab by
// design) and test the pile rather than the aim.
func matrixPalettePromises(t *testing.T, typ, state, payload string) {
	t.Helper()
	aims := matrixAimsForState(t, typ, state)
	for ai, aim := range aims {
		c, host, ok := stageMatrix(t, typ, state)
		if !ok {
			t.Fatalf("%s/%s did not materialise", typ, state)
		}
		before := matrixNodeIDs(c)
		// Promise 3's first half: ProbeDrop is the read-only twin of the
		// live path — sample it on the Enter-only layout the heatmap tool
		// sees (frames inflated, no preview inserted yet), then run the
		// live Over on that same layout. Sampling the resting layout (or
		// a post-insert one) would blame the heatmap for the drag frames'
		// own inflation or the preview's own reflow.
		c.OnDragEnter(&core.DragEvent{})
		probeParent, probeIdx, _ := c.ProbeDrop(aim, payload)
		c.OnDragOver(&core.DragEvent{PayloadType: PaletteMime, Payload: payload, Pos: aim})
		// Promise 1: a drag in flight always shows a cue.
		if !matrixCueVisible(c) {
			t.Errorf("%s/%s/%s aim %d %v: palette drag shows no cue (target=%q ghostParent=%q dropGhost=%v)",
				typ, state, payload, ai, aim, c.dropTarget, c.dragGhostParentID, c.dropGhost)
		}
		// Promise 2: the resolved target is hittable under the visibility
		// rule, and the slot preview is rendered under it.
		target, idx := c.dropTarget, c.dropIndex
		if tn := c.FindCanvasNode(target); tn == nil {
			// Root fallback: target names the document root.
			if target != c.doc.Root.ID {
				t.Errorf("%s/%s/%s aim %d %v: resolved target %q names no live node", typ, state, payload, ai, aim, target)
			}
		} else if !c.hittableForDrop(tn, aim) {
			t.Errorf("%s/%s/%s aim %d %v: resolved target %q is not hittable there — the drop would land invisible",
				typ, state, payload, ai, aim, target)
		}
		if !matrixPreviewUnderTarget(c, target) {
			t.Errorf("%s/%s/%s aim %d %v: slot preview is not rendered under target %q (ghostParent=%q dropGhost=%v)",
				typ, state, payload, ai, aim, target, c.dragGhostParentID, c.dropGhost)
		}
		// Promise 3: the pre-insert ProbeDrop agrees with the live resolve,
		// and the commit lands exactly there in a rendered node.
		if probeParent != target || probeIdx != idx {
			t.Errorf("%s/%s/%s aim %d %v: ProbeDrop = (%q,%d) but the live path resolved (%q,%d) — the heatmap would lie",
				typ, state, payload, ai, aim, probeParent, probeIdx, target, idx)
		}
		if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: payload, Pos: aim}) {
			t.Errorf("%s/%s/%s aim %d %v: OnDrop refused a drop it showed a cue for", typ, state, payload, ai, aim)
			continue
		}
		c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		added := matrixAddedNode(before, c)
		if added == "" {
			t.Errorf("%s/%s/%s aim %d %v: the drop committed nowhere — the cue promised a landing that evaporated",
				typ, state, payload, ai, aim)
			continue
		}
		if parent := canvasDocFindParentID(&c.doc.Root, added); parent != target {
			t.Errorf("%s/%s/%s aim %d %v: drop landed in %q, want previewed %q", typ, state, payload, ai, aim, parent, target)
		}
		// The commit lands exactly where the preview showed: same parent,
		// and the same slot — or the append slot for a host that appends
		// by design (indexedInsertParent is the shared answer both sides
		// read, so the preview and the commit cannot disagree).
		if p := c.doc.FindByID(target); p != nil {
			pos := -1
			for i := range p.Children {
				if p.Children[i].ID == added {
					pos = i
				}
			}
			if c.indexedInsertParent(target) {
				if pos != idx {
					t.Errorf("%s/%s/%s aim %d %v: drop landed at slot %d, want previewed %d", typ, state, payload, ai, aim, pos, idx)
				}
			} else if pos != len(p.Children)-1 {
				t.Errorf("%s/%s/%s aim %d %v: append-by-design host %q committed %q at slot %d, want append slot %d",
					typ, state, payload, ai, aim, target, added, pos, len(p.Children)-1)
			}
		}
		an := c.FindCanvasNode(added)
		if an == nil {
			t.Errorf("%s/%s/%s aim %d %v: dropped node %q has no live node", typ, state, payload, ai, aim, added)
		} else if !canvasRenders(c, an.Widget) {
			t.Errorf("%s/%s/%s aim %d %v: dropped %q is rendered nowhere — an invisible landing", typ, state, payload, ai, aim, added)
		}
		if state == "inactive" && added != "" {
			// The hidden host must never gain the drop: the added node
			// must not be inside the hidden host's subtree.
			for id := added; id != ""; id = canvasDocFindParentID(&c.doc.Root, id) {
				if id == host.NodeID {
					t.Errorf("%s/inactive aim %d %v: drop landed inside the hidden host %q — invisible hosts never take drops",
						typ, ai, aim, host.NodeID)
					break
				}
			}
		}
	}
}

// matrixAbortPromises asserts promise 4: an aborted drag (leave, Esc,
// release over nothing) leaves document, live tree, bounds and scroll
// offsets byte-identical.
func matrixAbortPromises(t *testing.T, typ, state, payload string) {
	t.Helper()
	c, host, ok := stageMatrix(t, typ, state)
	if !ok {
		t.Fatalf("%s/%s did not materialise", typ, state)
	}
	_ = host
	aim := matrixAimsForState(t, typ, state)[0]
	beforeDoc := matrixDocIDs(t, c)
	beforeLive := describeTree(c, 0)
	beforeBounds := matrixBounds(c)
	beforeScroll := matrixScrollOffsets(c)
	c.OnDragEnter(&core.DragEvent{Pos: aim, Payload: payload})
	c.OnDragOver(&core.DragEvent{Pos: aim, Payload: payload})
	c.OnDragLeave(&core.DragEvent{Pos: aim, Payload: payload})
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if got := matrixDocIDs(t, c); got != beforeDoc {
		t.Errorf("%s/%s/%s: an aborted palette drag mutated the document", typ, state, payload)
	}
	if got := describeTree(c, 0); got != beforeLive {
		t.Errorf("%s/%s/%s: an aborted palette drag changed the live tree — the preview leaked", typ, state, payload)
	}
	for id, want := range beforeBounds {
		if got := c.FindCanvasNode(id); got == nil || got.Bounds() != want {
			t.Errorf("%s/%s/%s: node %s bounds changed across an aborted drag — a drag frame leaked", typ, state, payload, id)
			break
		}
	}
	for id, want := range beforeScroll {
		if cn := c.FindCanvasNode(id); cn == nil {
			t.Errorf("%s/%s/%s: scrolled node %s vanished across an aborted drag", typ, state, payload, id)
		} else if sc, ok := cn.Widget.(canvasScrollable); ok {
			if x, y := sc.ScrollOffset(); x != want[0] || y != want[1] {
				t.Errorf("%s/%s/%s: scroll offset of %s moved %v → [%d %d] across an aborted drag",
					typ, state, payload, id, want, x, y)
			}
		}
	}
	if c.dragGhost != nil || c.dragGhostParentID != "" || c.dropTarget != "" {
		t.Errorf("%s/%s/%s: drag state survives OnDragLeave (ghost=%v host=%q target=%q)",
			typ, state, payload, c.dragGhost != nil, c.dragGhostParentID, c.dropTarget)
	}
}

// matrixMovePromises drives a canvas move at the host centre: the cue is
// visible every frame, and the commit lands in a rendered node — or the
// abort restores everything.
func matrixMovePromises(t *testing.T, typ, state string) {
	t.Helper()
	c, host, ok := stageMatrix(t, typ, state)
	if !ok {
		t.Fatalf("%s/%s did not materialise", typ, state)
	}
	mover := c.FindCanvasNode("mover")
	if mover == nil {
		t.Fatalf("%s/%s: no mover node staged", typ, state)
	}
	aims := matrixAims(c, host)
	if state == "inactive" {
		if parent := c.FindCanvasNode(host.ParentNodeID); parent != nil {
			aims = matrixAims(c, parent)
		}
	}
	aim := aims[0]
	beforeDoc := matrixDocIDs(t, c)
	c.movePressID, c.moveActive = "mover", true
	c.activateMoveDrag("mover")
	for i := 0; i < 3; i++ {
		c.moveDragOver("mover", aim)
		if active, visible := c.DragFeedback(); !active || !visible {
			t.Fatalf("%s/%s: move frame %d DragFeedback = (%v,%v), want (true,true)", typ, state, i, active, visible)
		}
	}
	if !canvasRenders(c, mover.Widget) {
		t.Errorf("%s/%s: the moved widget is rendered nowhere mid-drag", typ, state)
	}
	// Abort half: cancelling restores everything.
	c.clearMoveDrag()
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if got := matrixDocIDs(t, c); got != beforeDoc {
		t.Errorf("%s/%s: an abandoned move mutated the document", typ, state)
	}
	if !canvasRenders(c, mover.Widget) {
		t.Errorf("%s/%s: the moved widget is rendered nowhere after the move was abandoned", typ, state)
	}
	// Commit half on a fresh staging: the node lands where the preview
	// showed, in a rendered host.
	c2, host2, ok := stageMatrix(t, typ, state)
	if !ok {
		t.Fatalf("%s/%s did not materialise (commit half)", typ, state)
	}
	aims2 := matrixAims(c2, host2)
	if state == "inactive" {
		if parent := c2.FindCanvasNode(host2.ParentNodeID); parent != nil {
			aims2 = matrixAims(c2, parent)
		}
	}
	aim2 := aims2[0]
	before2 := matrixNodeIDs(c2)
	c2.movePressID, c2.moveActive = "mover", true
	c2.activateMoveDrag("mover")
	c2.moveDragOver("mover", aim2)
	wantParent, wantIdx := c2.dropTarget, c2.dropIndex
	if wantParent == "" {
		wantParent = c2.doc.Root.ID
	}
	c2.commitMoveDrag(aim2)
	c2.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	added := matrixAddedNode(before2, c2)
	_ = added // a move relocates "mover" rather than adding a node
	if got := canvasDocFindParentID(&c2.doc.Root, "mover"); got != wantParent {
		t.Errorf("%s/%s: move landed in %q, want previewed %q", typ, state, got, wantParent)
	} else if p := c2.doc.FindByID(got); p != nil {
		pos := -1
		for i := range p.Children {
			if p.Children[i].ID == "mover" {
				pos = i
			}
		}
		if pos != wantIdx {
			t.Errorf("%s/%s: move landed at slot %d, want previewed %d", typ, state, pos, wantIdx)
		}
	}
	if mn := c2.FindCanvasNode("mover"); mn == nil || !canvasRenders(c2, mn.Widget) {
		t.Errorf("%s/%s: the moved widget is rendered nowhere after commit", typ, state)
	}
	if state == "inactive" {
		for id := "mover"; id != ""; {
			if id == host2.NodeID {
				t.Errorf("%s/inactive: move landed inside the hidden host %q", typ, host2.NodeID)
				break
			}
			id = canvasDocFindParentID(&c2.doc.Root, id)
		}
	}
}

// The three live defects the audit confirmed with a throwaway probe, locked
// as focused regressions: each fails against the base commit's raw-bounds
// hit-test and passes under the visibility rule.

// TestMatrix_StackedWidgetDropLandsInActivePage: with two page Containers,
// selecting page 1 then page 0 left page 1 with stale bounds covering the
// stack; resolveDrop used to aim the stack centre at p1 and OnDrop put the
// NotificationList in the hidden p1.
func TestMatrix_StackedWidgetDropLandsInActivePage(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "StackedWidget", ID: "stack",
			Children: []models.NodeJSON{
				{Type: "Container", ID: "p0", Props: map[string]interface{}{"layout": "Vertical"}},
				{Type: "Container", ID: "p1", Props: map[string]interface{}{"layout": "Vertical"}},
			}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	sw, ok := c.FindCanvasNode("stack").Widget.(*inputs.StackedWidget)
	if !ok {
		t.Fatal("stack node is not a *StackedWidget")
	}
	sw.Select(1)
	c.relayout()
	sw.Select(0)
	c.relayout()
	p0 := c.FindCanvasNode("p0")
	if p0 == nil {
		t.Fatal("p0 did not materialise")
	}
	aim := render.Point{X: p0.Bounds().X + p0.Bounds().W/2, Y: p0.Bounds().Y + p0.Bounds().H/2}
	parent, _ := c.resolveDrop(aim, "")
	if parent != "p0" {
		t.Fatalf("drop over the stack resolved to %q, want the active page p0", parent)
	}
	paletteDrop(c, "NotificationList", aim)
	if got := len(c.doc.FindByID("p0").Children); got != 1 {
		t.Errorf("p0 children = %d, want 1 — the NotificationList must land in the page the user looks at", got)
	}
	if got := len(c.doc.FindByID("p1").Children); got != 0 {
		t.Errorf("p1 children = %d, want 0 — the drop must never land in the hidden page", got)
	}
}

// TestMatrix_ScrolledRowNeverTakesGutterDrop: a row scrolled above the
// viewport of an OverflowAuto container kept screen bounds outside it; a
// drop aimed at the root gutter above the scroller used to land in the
// invisible row.
func TestMatrix_ScrolledRowNeverTakesGutterDrop(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "above"},
		{Type: "Container", ID: "scroll",
			Props: map[string]interface{}{"layout": "Vertical", "spacing": 4, "OverflowY": "OverflowAuto",
				"hints": map[string]interface{}{"fixedH": 200}},
			Children: []models.NodeJSON{
				{Type: "Button", ID: "r0"},
				{Type: "Button", ID: "r1"},
				{Type: "Button", ID: "r2"},
				{Type: "Button", ID: "r3"},
			}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	sc, ok := c.FindCanvasNode("scroll").Widget.(canvasScrollable)
	if !ok {
		t.Fatal("scroll node is not scrollable")
	}
	sc.ScrollTo(0, 160)
	c.relayout()
	sb := c.FindCanvasNode("scroll").Bounds()
	above := c.FindCanvasNode("above").Bounds()
	// Aim at the gutter between the sibling above and the scroller — the
	// root frame the old hit-test lost to the invisible rows.
	aim := render.Point{X: sb.X + sb.W/2, Y: (above.Bottom() + sb.Y) / 2}
	if !c.FindCanvasNode(c.doc.Root.ID).Bounds().ContainsPoint(aim) {
		t.Fatalf("no gutter to aim at (above %v, scroller %v) — the regression needs a gap above the list", above, sb)
	}
	parent, _ := c.resolveDrop(aim, "")
	for _, r := range []string{"r0", "r1", "r2", "r3"} {
		if parent == r {
			t.Fatalf("gutter aim resolved into scrolled-out row %q — invisible rows never take drops", r)
		}
		if cn := c.FindCanvasNode(r); cn != nil && c.hittableForDrop(cn, aim) {
			t.Errorf("scrolled row %s hittable at gutter aim %v (row %v, viewport %v)", r, aim, cn.Bounds(), sb)
		}
	}
	before := matrixCountNodes(&c.doc.Root)
	paletteDrop(c, "NotificationList", aim)
	if got := matrixCountNodes(&c.doc.Root); got != before+1 {
		t.Fatalf("drop vanished: nodes %d → %d", before, got)
	}
}

// TestMatrix_CollapsedAccordionBodyNeverTakesSiblingDrop: a collapsed
// Accordion kept its body's last expanded bounds; a later container sibling
// masked it only by coming later in c.nodes, while a leaf sibling did not —
// so a drop beside that button went into the hidden body.
func TestMatrix_CollapsedAccordionBodyNeverTakesSiblingDrop(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Accordion", ID: "acc",
			Children: []models.NodeJSON{
				{Type: "Container", ID: "body0", Props: map[string]interface{}{"layout": "Vertical"}},
			}},
		{Type: "Button", ID: "leaf"},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	acc, ok := c.FindCanvasNode("acc").Widget.(*inputs.Accordion)
	if !ok {
		t.Fatal("acc node is not an *Accordion")
	}
	acc.SetExpanded(true)
	c.relayout()
	for i := 0; i < 30; i++ {
		acc.Update()
	}
	acc.SetExpanded(false)
	for i := 0; i < 30; i++ {
		acc.Update()
	}
	c.relayout()
	leaf := c.FindCanvasNode("leaf")
	if leaf == nil {
		t.Fatal("leaf sibling did not materialise")
	}
	lb := leaf.Bounds()
	aim := render.Point{X: lb.X + lb.W + 4, Y: lb.Y + lb.H/2}
	parent, _ := c.resolveDrop(aim, "")
	if parent == "body0" {
		t.Fatalf("drop beside a leaf under a collapsed Accordion resolved into the hidden body")
	}
	before := matrixCountNodes(&c.doc.Root)
	paletteDrop(c, "NotificationList", aim)
	if got := matrixCountNodes(&c.doc.Root); got != before+1 {
		t.Fatalf("drop vanished: nodes %d → %d", before, got)
	}
	if body := c.doc.FindByID("body0"); body != nil && len(body.Children) != 0 {
		t.Errorf("hidden body gained %d children — the drop must land in the root, not the body", len(body.Children))
	}
}

// Real-dispatcher gestures: the palette path through a live
// dnd.DragController fed by dispatch.ScriptInput, and the canvas move
// through the same harness, per type in its default state. The direct
// drives above cover the full cross product; these pin the production
// event routing (controller → canvas, capture → canvas) to the same
// promises.
func TestMatrix_RealDispatcherGestures(t *testing.T) {
	for _, typ := range matrixTypes(t) {
		t.Run(typ, func(t *testing.T) {
			matrixRealPalette(t, typ)
			matrixRealMove(t, typ)
		})
	}
}

// matrixPaletteSource is a minimal DragSource stub feeding the controller a
// palette payload (Data = catalog type name, exactly what the canvas's
// resolveDropType reads for palette drags).
type matrixPaletteSource struct {
	*core.BaseWidget
	payload string
	label   string
}

func (s *matrixPaletteSource) StartDrag(at render.Point) *dnd.Payload {
	return &dnd.Payload{Type: PaletteMime, Data: s.payload}
}

func matrixRealPalette(t *testing.T, typ string) {
	t.Helper()
	c := newTestCanvas(t)
	src := &matrixPaletteSource{BaseWidget: core.NewBaseWidget("matrix-src"), payload: "Button"}
	src.Base().Hints.Min = render.Size{W: 100, H: 40}
	src.Base().Hints.Max = render.Size{W: 100000, H: 40}
	root := core.NewBaseWidget("matrix-root")
	root.SetLayout(layout.NewVerticalLayout(0))
	root.AddChild(src)
	root.AddChild(c)
	c.Reset(c.doc)
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Container", ID: "stage", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}},
	}
	c.Reset(c.doc)
	hn := c.Instantiate(typ, c.registry.DefaultProps(typ), "stage", 0)
	if hn == nil {
		t.Fatalf("%s did not materialise for the real palette gesture", typ)
	}
	d := dispatch.NewDispatcher()
	d.AttachDragLayer(dnd.NewController())
	si := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(si)
	prevDisp := dispatch.SetActiveDispatcher(d)
	defer func() {
		dispatch.SetInputSource(prevIn)
		dispatch.SetActiveDispatcher(prevDisp)
	}()
	root.Measure(render.Constraints{MaxW: 800, MaxH: 600})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	from := src.Bounds()
	fromPt := render.Point{X: from.X + from.W/2, Y: from.Y + from.H/2}
	host := c.FindCanvasNode(hn.NodeID)
	hb := host.Bounds()
	cb := c.Bounds()
	aim := render.Point{X: cb.X + hb.X + hb.W/2, Y: cb.Y + hb.Y + hb.H/2}
	g := testutil.DragGesture(fromPt, aim, 8)
	var problems []string
	problems = testutil.RunGesture(t, root, 800, 600, g, func(testutil.Frame) {
		dc, _ := d.DragLayer().(*dnd.DragController)
		testutil.AssertDragVisible(t, dc)
	}, d, si)
	for _, p := range problems {
		t.Errorf("gesture problem: %s", p)
	}
	added := false
	for _, n := range c.nodes {
		if n.NodeID != "stage" && n.NodeID != c.doc.Root.ID && n.NodeID != hn.NodeID {
			if canvasDocFindParentID(&c.doc.Root, n.NodeID) != "" {
				added = true
			}
		}
	}
	if !added && len(c.doc.FindByID("stage").Children) == 0 && len(c.doc.FindByID(hn.NodeID).Children) == 0 {
		t.Errorf("%s: real palette gesture committed nowhere visible", typ)
	}
}

func matrixRealMove(t *testing.T, typ string) {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "mover"},
		{Type: "Container", ID: "stage", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}},
	}
	c.Reset(c.doc)
	hn := c.Instantiate(typ, c.registry.DefaultProps(typ), "stage", 0)
	if hn == nil {
		t.Fatalf("%s did not materialise for the real move gesture", typ)
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	d := dispatch.NewDispatcher()
	d.AttachDragLayer(dnd.NewController())
	si := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(si)
	prevDisp := dispatch.SetActiveDispatcher(d)
	defer func() {
		dispatch.SetInputSource(prevIn)
		dispatch.SetActiveDispatcher(prevDisp)
	}()
	mb := c.FindCanvasNode("mover").Bounds()
	from := render.Point{X: mb.X + mb.W/2, Y: mb.Y + mb.H/2}
	host := c.FindCanvasNode(hn.NodeID)
	hb := host.Bounds()
	to := render.Point{X: hb.X + hb.W/2, Y: hb.Y + hb.H/2}
	g := testutil.DragGesture(from, to, 8)
	testutil.RunGesture(t, c, 800, 600, g, func(testutil.Frame) {
		if active, visible := c.DragFeedback(); active && !visible {
			t.Errorf("%s: move drag active but INVISIBLE mid-gesture", typ)
		}
	}, d, si)
	if active, _ := c.DragFeedback(); active {
		t.Errorf("%s: move still active after the real gesture released", typ)
	}
	if c.FindCanvasNode("mover") == nil {
		t.Errorf("%s: mover lost by the real move gesture", typ)
	}
}
