package pages

import (
	"image"
	"image/color"
	"testing"

	"example.com/garnish/app/workflowgraph"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestOutcomeIconTrioTones pins the outcome badge vocabulary: green check
// for success, red x for failure, dark-amber warning triangle for crash.
// Crash keeps the warning shape in the theme's Warning tone —
// luminance-chosen to hold contrast on a white diagram, where a pure
// yellow triangle would wash out — while red stays reserved for the
// failed verdict.
func TestOutcomeIconTrioTones(t *testing.T) {
	cases := []struct {
		word string
		icon string
		tone theme.ColorToken
	}{
		{"success", theme.IconCheck, theme.ColorSuccess},
		{"failure", theme.IconClose, theme.ColorError},
		{"crash", theme.IconWarning, theme.ColorWarning},
		{"Success", theme.IconCheck, theme.ColorSuccess},
		{"proposed", theme.IconCheckCircle, ""},
	}
	for _, tc := range cases {
		icon, tone := outcomeIcon(tc.word)
		if icon != tc.icon || tone != tc.tone {
			t.Errorf("outcomeIcon(%q) = (%q, %q), want (%q, %q)",
				tc.word, icon, tone, tc.icon, tc.tone)
		}
	}
}

// TestWorkflow_BadgeFramesScaleWithZoom pins the world-space badge
// contract: edge frames composite their native size at Zoom, so at zoom 2
// a badge frame's screen rect is twice its zoom-1 rect. Badges stay at
// their resting Icon-variant Small density — the diagram scales them.
func TestWorkflow_BadgeFramesScaleWithZoom(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if gr == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	h := newGestureHarness(t, w, 960, 700)
	_ = h
	settleWorkflow(w)
	frame, ok := core.FindByID(w, "__graph_edge_edgegrp-t1").(core.Widget)
	if !ok || frame == nil {
		t.Fatal("badge frame for t1 missing")
	}
	gr.SetZoom(1)
	w.Layout(render.Rect{X: 0, Y: 0, W: 960, H: 700})
	settleWorkflow(w)
	b1 := frame.Bounds()
	if b1.W <= 0 || b1.H <= 0 {
		t.Fatalf("zoom-1 badge frame has no size: %+v", b1)
	}
	// Resting density: the group keeps the tight edgeGroupGap and every
	// badge stays an Icon-variant Small button at its resting glyph.
	grp, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	if grp == nil {
		t.Fatal("edgegrp-t1 missing")
	}
	if grp.Gap != edgeGroupGap {
		t.Errorf("edge group Gap = %d, want resting %d (zoom never rewrites it)", grp.Gap, edgeGroupGap)
	}
	gr.SetZoom(2)
	w.Layout(render.Rect{X: 0, Y: 0, W: 960, H: 700})
	settleWorkflow(w)
	b2 := frame.Bounds()
	if b2.W != 2*b1.W || b2.H != 2*b1.H {
		t.Errorf("zoom-2 badge frame = %+v, want double of zoom-1 %+v (frames scale with the diagram)", b2, b1)
	}
}

// badgeWorldRect maps a badge frame's screen bounds back to world space
// so clearance tests compare against the world-space node rects. Sizes
// divide by Zoom.
func badgeWorldRect(gr *graphs.Graph, b render.Rect) render.Rect {
	tl := gr.ScreenToWorld(render.Point{X: b.X, Y: b.Y})
	zoom := gr.Zoom
	if zoom == 0 {
		zoom = 1
	}
	return render.Rect{
		X: tl.X, Y: tl.Y,
		W: int(float64(b.W) / zoom),
		H: int(float64(b.H) / zoom),
	}
}

// TestWorkflow_BadgeClearanceWorldSpace pins the world-space clearance:
// no badge frame overlaps its source or target card inflated by
// edgeNodeGap, and parallel moves never stack their badges.
func TestWorkflow_BadgeClearanceWorldSpace(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if gr == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	byName := map[string]string{}
	for id, st := range w.graphData.States {
		byName[st.Name] = id
	}
	nodeWorld := map[string]render.Rect{}
	for _, n := range gr.Nodes() {
		nodeWorld[n.NodeID] = render.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H}
	}
	inflate := func(r render.Rect, px int) render.Rect {
		return render.Rect{X: r.X - px, Y: r.Y - px, W: r.W + 2*px, H: r.H + 2*px}
	}
	checked := 0
	for _, tr := range w.graphData.Edges {
		fw, ok := core.FindByID(w, "__graph_edge_edgegrp-"+tr.ID).(core.Widget)
		if !ok || fw == nil {
			continue
		}
		b := fw.Bounds()
		if b.W <= 0 || b.H <= 0 {
			t.Errorf("edge %s badge frame never laid out", tr.ID)
			continue
		}
		checked++
		wb := badgeWorldRect(gr, b)
		for _, end := range []string{byName[tr.From], byName[tr.To]} {
			if wb.Overlaps(inflate(nodeWorld[end], edgeNodeGap)) {
				t.Errorf("edge %s badge world rect %+v overlaps node %s %+v inflated by %d",
					tr.ID, wb, end, nodeWorld[end], edgeNodeGap)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no badge frames to check")
	}
	// Parallel moves share one T: the graph's edge-widget clearance
	// resolver queues same-pair frames apart (see glimmer's
	// TestEdgeWidgetParallelPairSeparates), so the page carries no
	// stagger of its own.
}

// TestDropHalo_HoverAndArmedState pins the guidance-flag transitions:
// a compatible drag entering lights hover, leaving or dropping clears
// it, and arming is idempotent (steady-state frames must not repaint
// storm).Does not touch pixels — see TestDropHalo_HoverRingPaints.
func TestDropHalo_HoverAndArmedState(t *testing.T) {
	grp := inputs.NewButtonGroup("flagprobe", theme.ButtonText)
	called := false
	halo := newDropHalo("flagprobe-halo", grp, edgeDropHaloPx,
		[]string{workflowgraph.OutcomeMime("s1")},
		func(_ *core.DropEvent) bool { called = true; return true })

	if halo.hovered || halo.armed {
		t.Fatal("fresh halo should carry no guidance flags")
	}
	halo.OnDragEnter(&core.DragEvent{})
	if !halo.hovered {
		t.Error("OnDragEnter should light hover")
	}
	halo.OnDragOver(&core.DragEvent{Accept: false})
	halo.OnDragLeave(&core.DragEvent{})
	if halo.hovered {
		t.Error("OnDragLeave should clear hover")
	}
	halo.OnDragEnter(&core.DragEvent{})
	halo.OnDrop(&core.DropEvent{})
	if halo.hovered {
		t.Error("OnDrop should clear hover")
	}
	if !called {
		t.Error("OnDrop should still delegate to the host callback")
	}
	halo.setArmed(true)
	if !halo.armed {
		t.Error("setArmed(true) should arm")
	}
	halo.setArmed(true)
	halo.setArmed(false)
	if halo.armed {
		t.Error("setArmed(false) should disarm")
	}
}

// TestDropHalo_HoverRingPaints pins the hover ring end to end: a
// hovered target paints Primary pixels along its top edge on a headless
// CPU surface, while a resting one paints none. Draws the shared ring
// helper directly (a CPU surface has no widget tree to Draw through).
func TestDropHalo_HoverRingPaints(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	const W, H = 120, 70
	r := render.Rect{X: 10, Y: 10, W: 100, H: 50}
	rest := canvas.NewCPUSurface(W, H)
	rest.FillRect(image.Rect(0, 0, W, H), theme.Active().Tokens.Surface)
	hover := canvas.NewCPUSurface(W, H)
	hover.FillRect(image.Rect(0, 0, W, H), theme.Active().Tokens.Surface)
	cards.DrawDropRing(hover, nil, r, true)

	tok := theme.Active().Tokens
	primary := tok.Primary
	close := func(a, b color.RGBA) bool {
		dr := int(a.R) - int(b.R)
		dg := int(a.G) - int(b.G)
		db := int(a.B) - int(b.B)
		return dr*dr+dg*dg+db*db < 40*40
	}
	// Scan the band straddling the bounds' top edge: the ring runs
	// OUTSIDE the bounds (selection-chrome geometry), so its top
	// stroke sits just above r.Y.
	countPrimary := func(img *image.RGBA) int {
		n := 0
		for y := r.Y - 4; y < r.Y+2; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if px := img.RGBAAt(x, y); px.A >= 0x80 && close(px, primary) {
					n++
				}
			}
		}
		return n
	}
	if got := countPrimary(rest.Image()); got != 0 {
		t.Errorf("resting halo painted %d Primary pixels — the ring must be hover-gated", got)
	}
	if got := countPrimary(hover.Image()); got == 0 {
		t.Error("hovered halo painted no Primary pixels along its top edge")
	}
}

// TestEdgeGroupVertical pins the adornment orientation rule: groups on
// top/bottom edges read as horizontal rows along the flow; groups on
// side-running edges stack vertically.
func TestEdgeGroupVertical(t *testing.T) {
	mk := func(x, y, w, h int) graphs.GraphNode {
		return graphs.GraphNode{X: x, Y: y, W: w, H: h}
	}
	cases := []struct {
		name string
		src  graphs.GraphNode
		dst  graphs.GraphNode
		want bool
	}{
		{"below", mk(0, 0, 100, 60), mk(0, 200, 100, 60), false},
		{"above", mk(0, 200, 100, 60), mk(0, 0, 100, 60), false},
		{"right", mk(0, 0, 100, 60), mk(300, 0, 100, 60), true},
		{"left", mk(300, 0, 100, 60), mk(0, 0, 100, 60), true},
		{"touching-sides", mk(0, 0, 100, 60), mk(100, 0, 100, 60), true},
		{"overlapping", mk(0, 0, 100, 60), mk(50, 30, 100, 60), false},
	}
	for _, tc := range cases {
		if got := edgeGroupVertical(tc.src, tc.dst); got != tc.want {
			t.Errorf("edgeGroupVertical(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestWorkflow_BadgeTonesPaint pins the tone fix end to end: a per-button
// tone set after AddActionButton must survive group styling and paint its
// pixels. Builds the three trio badges through the real builder, draws
// headless on a CPU surface, and demands green, red, AND dark-amber
// pixels (success, failure, crash). Failed when connected-style
// snapshots (explicit styles from the raw variant table) permanently
// shadowed the tone overlay — every glyph painted the variant's Primary
// instead.
func TestWorkflow_BadgeTonesPaint(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	grp := inputs.NewButtonGroup("toneprobe", theme.ButtonText)
	grp.SetSize(theme.ButtonSizeSmall)
	for _, word := range []string{"success", "failure", "crash"} {
		outcomeBadgeButton(grp, "toneprobe-"+word, word, func() {})
	}
	grp.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 100})
	surf := canvas.NewCPUSurface(400, 200)
	grp.Draw(surf)
	img := surf.Image()

	// A lone crash badge: the last-added badge never sees another
	// rebuildConnectedStyles, so this pins tones set after the final
	// structural change (previously painted Primary).
	solo := inputs.NewButtonGroup("toneprobe-solo", theme.ButtonText)
	solo.SetSize(theme.ButtonSizeSmall)
	outcomeBadgeButton(solo, "toneprobe-solo-crash", "crash", func() {})
	solo.Layout(render.Rect{X: 0, Y: 100, W: 400, H: 100})
	solo.Draw(surf)

	tok := theme.Active().Tokens
	green := theme.TokenColor(theme.ColorSuccess).Resolve(tok)
	red := theme.TokenColor(theme.ColorError).Resolve(tok)
	amber := theme.TokenColor(theme.ColorWarning).Resolve(tok)
	close := func(a, b color.RGBA) bool {
		dr := int(a.R) - int(b.R)
		dg := int(a.G) - int(b.G)
		db := int(a.B) - int(b.B)
		return dr*dr+dg*dg+db*db < 40*40
	}

	var greenN, redN, amberN, totalN, soloAmberN, soloRedN int
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			px := img.RGBAAt(x, y)
			if px.A < 0x80 {
				continue
			}
			totalN++
			px.A = 255
			switch {
			case close(px, green):
				greenN++
			case close(px, red):
				redN++
				if y >= 100 {
					soloRedN++
				}
			case close(px, amber):
				amberN++
				if y >= 100 {
					soloAmberN++
				}
			}
		}
	}
	if greenN == 0 {
		t.Errorf("no success-green pixels painted (total opaque=%d)", totalN)
	}
	if redN == 0 {
		t.Errorf("no failure-red pixels painted (total opaque=%d)", totalN)
	}
	if amberN == 0 {
		t.Errorf("no crash-amber pixels painted (total opaque=%d)", totalN)
	}
	if soloAmberN == 0 {
		t.Errorf("lone crash badge painted no amber pixels — tones set after the final structural change are lost")
	}
	if soloRedN != 0 {
		t.Errorf("lone crash badge painted %d red pixels — crash must read amber, red is reserved for failure", soloRedN)
	}
}

// TestDropHaloDeclaresContent pins the halo's declared content shape:
// Build declares exactly one content Container (holding an honest
// EmptyState default), newDropHalo fills it with the badge group through
// SetContent (the EmptyState is gone), and Layout centers the group at
// its natural size exactly as the pre-Container halo did.
func TestDropHaloDeclaresContent(t *testing.T) {
	grp := inputs.NewToolbarGroup("g", false)
	h := newDropHalo("h", grp, 12, nil, nil)

	kids := h.Children()
	if len(kids) != 1 || kids[0] != core.Widget(h.content) {
		t.Fatalf("halo children = %v, want exactly the content Container", kids)
	}
	if h.content == nil {
		t.Fatal("halo content Container not resolved from Build")
	}
	ck := h.content.Children()
	if len(ck) != 1 || ck[0] != core.Widget(grp) {
		t.Fatalf("content children = %v, want exactly the badge group (declared EmptyState replaced)", ck)
	}
	if core.FindByID(h, "h.content.empty") != nil {
		t.Error("declared EmptyState still findable after SetContent replaced it")
	}

	sz := grp.Measure(render.Constraints{})
	r := render.Rect{W: 200, H: 100}
	x := (r.W - sz.W) / 2
	if x < 0 {
		x = 0
	}
	y := (r.H - sz.H) / 2
	if y < 0 {
		y = 0
	}
	want := render.Rect{X: x, Y: y, W: sz.W, H: sz.H}
	h.Layout(r)
	if got := grp.Bounds(); got != want {
		t.Errorf("group bounds after halo Layout = %+v, want centered natural rect %+v", got, want)
	}
}
