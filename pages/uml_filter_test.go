package pages

import (
	"testing"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"
)

// filterFixture imports two tables under distinct fragments plus an
// ungrouped third, with the chip row built.
func filterFixture(t *testing.T, doc *models.Document) *Uml {
	t.Helper()
	// The fixture shows both fragment groups explicitly: the
	// never-set first-open default no longer shows everything.
	if doc.ShownGroups == nil {
		doc.ShownGroups = []string{"frag:g1", "frag:g2"}
	}
	u := newUmlForImportTest(doc)
	u.pendingUI = make(chan func(), 16) // as NewUml builds it; post() blocks on nil
	u.Build()
	u.buildGroupRow()
	base := "# --- g1.dsl ---\ntable A {\n}\n\n# --- g2.dsl ---\ntable B {\n}\ntable C {\n}\n"
	tables := []models.Table{
		{NodeID: "A", Name: "A"}, {NodeID: "B", Name: "B"}, {NodeID: "C", Name: "C"},
	}
	importFixture(u, doc, base, nil, tables)
	if len(u.groups) == 0 {
		t.Fatal("setup: import derived no groups")
	}
	return u
}

func nodeHidden(t *testing.T, u *Uml, id string) bool {
	t.Helper()
	n := u.binder.diagram.Graph().Node(id)
	if n == nil {
		t.Fatalf("setup: node %s missing", id)
	}
	return n.Hidden
}

// TestGroupFilter_ToggleHidesNodes: hiding a fragment group hides exactly
// its members; unhiding restores them.
func TestGroupFilter_ToggleHidesNodes(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)

	u.setGroupHidden("frag:g1", true)
	if !nodeHidden(t, u, "A") {
		t.Error("hiding frag:g1 left A visible")
	}
	if nodeHidden(t, u, "B") || nodeHidden(t, u, "C") {
		t.Error("hiding frag:g1 hid tables outside it")
	}

	u.setGroupHidden("frag:g1", false)
	if nodeHidden(t, u, "A") {
		t.Error("unhiding frag:g1 left A hidden")
	}
}

// TestGroupFilter_PersistsToDoc: toggles write the sorted shown set to the
// document synchronously while the save itself waits for a quiet spell, so
// revisits re-apply the filter at seed and rapid clicks write the file once.
func TestGroupFilter_PersistsToDoc(t *testing.T) {
	oldSave := filterSaveDebounce
	filterSaveDebounce = 20 * time.Millisecond
	defer func() { filterSaveDebounce = oldSave }()

	doc := models.New()
	u := filterFixture(t, doc)
	saves := 0
	u.onSave = func() { saves++ }

	u.setGroupHidden("frag:g2", true)
	u.setGroupHidden("frag:g1", true)
	if doc.ShownGroups == nil || len(doc.ShownGroups) != 0 {
		t.Errorf("doc.ShownGroups = %v, want non-nil empty (set, nothing shown)", doc.ShownGroups)
	}
	if saves != 0 {
		t.Errorf("toggles saved synchronously %d times; the write must wait", saves)
	}

	u.setGroupHidden("frag:g1", false)
	if len(doc.ShownGroups) != 1 || doc.ShownGroups[0] != "frag:g1" {
		t.Errorf("after unhide doc.ShownGroups = %v, want [frag:g1]", doc.ShownGroups)
	}

	time.Sleep(150 * time.Millisecond)
	u.Update()
	if saves != 1 {
		t.Errorf("burst saved %d times, want exactly 1 coalesced write", saves)
	}
}

// TestShowTable_ShowsGhostNode: a ghost-pill click shows exactly that
// table, leaving its groups untouched.
func TestShowTable_ShowsGhostNode(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)

	u.setGroupHidden("frag:g1", true)
	if !nodeHidden(t, u, "A") {
		t.Fatal("setup: A should be hidden")
	}
	u.showTable("A")
	if nodeHidden(t, u, "A") {
		t.Error("ghost reveal left A hidden")
	}
	if !u.shownTables["A"] {
		t.Errorf("shownTables = %v, want A individually shown", u.shownTables)
	}
	if u.shownGroups["frag:g1"] {
		t.Error("ghost reveal showed frag:g1; only the one table may appear")
	}
}

// TestPollImport_AppliesPersistedFilterAtSeed: a revisit with shown groups
// in the document hides the rest before first paint — no toggle needed.
func TestPollImport_AppliesPersistedFilterAtSeed(t *testing.T) {
	doc := models.New()
	doc.ShownGroups = []string{"frag:g1"}
	u := newUmlForImportTest(doc)
	u.Build()
	u.buildGroupRow()
	u.shownGroups = idSet(doc.ShownGroups)

	base := "# --- g1.dsl ---\ntable A {\n}\n\n# --- g2.dsl ---\ntable B {\n}\n"
	importFixture(u, doc, base, nil, []models.Table{
		{NodeID: "A", Name: "A"}, {NodeID: "B", Name: "B"},
	})
	if !nodeHidden(t, u, "B") {
		t.Error("persisted filter did not hide B at seed")
	}
	if nodeHidden(t, u, "A") {
		t.Error("persisted filter hid A, which is in no hidden group")
	}
	if chip := core.FindByID(u, "uml-group-frag:g2"); chip == nil {
		t.Error("chip row has no chip for frag:g2")
	}
}

// TestGhostClick_RevealsThroughGraphHandler: the full chain — group hide,
// headless draw recording the pill, click through the graph's own mouse
// handler, ghost callback, group reveal.
func TestGhostClick_RevealsThroughGraphHandler(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)
	u.Build()
	u.buildGroupRow()
	u.binder.diagram.Graph().SubscribeNodeActivated(func(id string) { u.showTable(id) })

	base := "# --- g1.dsl ---\ntable A {\n}\n\n# --- g2.dsl ---\ntable B {\n}\n"
	importFixture(u, doc, base, nil, []models.Table{
		{NodeID: "A", Name: "A"},
		{NodeID: "B", Name: "B", Fields: []models.TableField{
			{Name: "a_id", Type: "uuid", Reference: "A"},
		}},
	})
	u.setGroupHidden("frag:g2", true)
	g := u.binder.diagram.Graph()
	if n := g.Node("B"); n == nil || !n.Hidden {
		t.Fatal("setup: B should be hidden")
	}

	u.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 800})
	surf := canvas.NewCPUSurface(1200, 800)
	// Drive the graph directly: Uml.Draw does not recurse into children, and
	// the pill records during the graph's own Draw. One Update first so the
	// deferred edge reveal (armed by the import) runs, as in production.
	u.Update()
	g.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 800})
	g.Draw(surf)

	rect, ok := g.GhostRect("B")
	if !ok {
		t.Fatal("setup: no pill recorded for B")
	}
	ev := &core.MouseEvent{
		Button: core.MouseButtonLeft,
		Pos:    render.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2},
	}
	ev.ScreenPos = ev.Pos
	if g.OnMouseDown == nil {
		t.Fatal("setup: graph has no OnMouseDown")
	}
	g.OnMouseDown(ev)
	if !ev.Handled {
		t.Error("pill click was not consumed")
	}
	if g.Node("B").Hidden {
		t.Error("pill click did not reveal B")
	}
}

// TestGhostClick_ThroughDispatchHitTest: same as above but through the
// real dispatcher HitTest with the page nested at an offset, proving the
// pill rects and the delivered event positions live in the same space.
// Unlike the other helpers here this binds the DISPLAYED canvas diagram
// (what Wire does in production), so HitTest walks the live tree.
func TestGhostClick_ThroughDispatchHitTest(t *testing.T) {
	doc := models.New()
	u := &Uml{
		BaseWidget:   core.NewBaseWidget("uml"),
		autoArranged: map[*models.Document]bool{},
	}
	u.Build()
	u.buildGroupRow()
	u.doc = doc
	d, ok := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if !ok {
		t.Fatal("setup: displayed uml-canvas missing")
	}
	u.binder = NewUMLBinder(d, doc, nil, nil)
	u.binder.diagram.Graph().SubscribeNodeActivated(func(id string) { u.showTable(id) })

	base := "# --- g1.dsl ---\ntable A {\n}\n\n# --- g2.dsl ---\ntable B {\n}\n"
	importFixture(u, doc, base, nil, []models.Table{
		{NodeID: "A", Name: "A"},
		{NodeID: "B", Name: "B", Fields: []models.TableField{
			{Name: "a_id", Type: "uuid", Reference: "A"},
		}},
	})
	u.setGroupHidden("frag:g2", true)
	u.Update()
	g := u.binder.diagram.Graph()

	root := core.NewBaseWidget("root")
	root.SetBounds(render.Rect{X: 0, Y: 0, W: 1600, H: 1000})
	root.AddChild(u)
	// Manual bounds down the chain (headless has no app layout pass); the
	// graph itself lays out for real at a nested offset.
	u.SetBounds(render.Rect{X: 100, Y: 60, W: 1200, H: 800})
	bounded, ok := core.FindByID(u, "uml-canvas").(interface{ SetBounds(render.Rect) })
	if !ok {
		t.Fatal("setup: uml-canvas missing")
	}
	bounded.SetBounds(render.Rect{X: 100, Y: 116, W: 1200, H: 744})
	u.Update()
	g.Layout(render.Rect{X: 100, Y: 116, W: 1200, H: 744})
	surf := canvas.NewCPUSurface(1600, 1000)
	g.Draw(surf)

	rect, ok := g.GhostRect("B")
	if !ok {
		t.Fatal("setup: no pill recorded for B")
	}
	cursor := render.ScreenPoint{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}
	hit := dispatch.HitTest(root, render.Point(cursor))
	if hit != core.Widget(g) {
		t.Fatalf("pill point hit %T, want the graph itself", hit)
	}
	ev := &core.MouseEvent{
		Button:    core.MouseButtonLeft,
		Pos:       dispatch.CursorInWidgetSpace(g, cursor),
		ScreenPos: render.Point(cursor),
	}
	g.OnMouseDown(ev)
	if g.Node("B").Hidden {
		t.Error("dispatch-delivered pill click did not reveal B")
	}
}

// TestGroupPanel_MirrorsChips: a successful import installs a floating panel
// with one checkbox per group, checked exactly for the visible ones.
func TestGroupPanel_MirrorsChips(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	panel := u.binder.diagram.Panel()
	if panel == nil {
		t.Fatal("import installed no floating panel")
	}
	checks, ok := core.FindByID(panel, "uml-filter-checks").(*inputs.Checkbox)
	if !ok {
		t.Fatal("panel has no checkbox list")
	}
	if len(checks.Options) != len(u.groups) {
		t.Errorf("panel has %d options for %d groups", len(checks.Options), len(u.groups))
	}
	for i := range u.groups {
		if !checks.Selected[i] {
			t.Errorf("option %d (%s) unchecked while its group is visible", i, u.groups[i].label)
		}
	}
}

// TestGroupPanel_SelectionHidesNodes: unchecking through the panel handler
// hides exactly the unchecked groups' exclusive members, with one debounced
// save for the whole gesture.
func TestGroupPanel_SelectionHidesNodes(t *testing.T) {
	oldSave := filterSaveDebounce
	filterSaveDebounce = 20 * time.Millisecond
	defer func() { filterSaveDebounce = oldSave }()

	doc := models.New()
	u := filterFixture(t, doc)
	saves := 0
	u.onSave = func() { saves++ }

	// filterFixture: frag:g1=[A], frag:g2=[B,C] — uncheck index 0 only.
	u.setGroupsHiddenFromPanel([]int{1})
	if !nodeHidden(t, u, "A") {
		t.Error("unchecking group 0 left A visible")
	}
	if nodeHidden(t, u, "B") || nodeHidden(t, u, "C") {
		t.Error("panel selection hid tables outside the unchecked group")
	}
	if saves != 0 {
		t.Errorf("panel gesture saved synchronously %d times; the write must wait", saves)
	}
	time.Sleep(150 * time.Millisecond)
	u.Update()
	if saves != 1 {
		t.Errorf("panel gesture saved %d times, want 1", saves)
	}
	if chip := core.FindByID(u, "uml-group-frag:g1"); chip == nil {
		t.Error("panel change did not refresh the chip row")
	} else if v, ok := chip.(*inputs.Chip); !ok || v.ChipVariant != inputs.ChipOutlined {
		t.Error("chip for the panel-hidden group does not read as off")
	}
}

// TestArrangeVisible_ReflowsVisibleKeepsHidden: the debounced reflow moves
// visible cards into a fresh layout while hidden ones stay pinned, syncs
// the moved positions into the document, and says so.
func TestArrangeVisible_ReflowsVisibleKeepsHidden(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	// The fixture base carries inter-block markers (as the raw server text
	// does); mergeDraft would strip those before the drift check, but the
	// fixture bypasses it — clear the resulting tripwire so the arrange
	// path, not the drift guard, is what this test exercises.
	u.driftReason = ""
	u.setGroupHidden("frag:g2", true)

	g := u.binder.diagram.Graph()
	g.SetNodePosition("A", 9000, 9000)
	for i := range doc.Tables {
		if doc.Tables[i].NodeID == "A" {
			doc.Tables[i].X, doc.Tables[i].Y = 9000, 9000
		}
	}
	bx, by := g.Node("B").X, g.Node("B").Y

	u.arrangeVisible()

	if got := g.Node("B"); got.X != bx || got.Y != by {
		t.Errorf("hidden B moved to (%d,%d), want it pinned", got.X, got.Y)
	}
	if got := g.Node("A"); got.X == 9000 && got.Y == 9000 {
		t.Error("visible A was not reflowed from its scrambled position")
	}
	if want := g.Node("A"); want.X != doc.Tables[0].X || want.Y != doc.Tables[0].Y {
		t.Error("reflowed positions did not sync back into the document")
	}
	if got := umlStatus(u); got != "Auto-arranged 1 visible table(s)." {
		t.Errorf("status = %q, want the visible reflow notice", got)
	}
}

// TestArrangeVisible_AllFilteredOut: reflowing an empty visible set reports
// itself instead of running the layout on nothing.
func TestArrangeVisible_AllFilteredOut(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	u.setGroupHidden("frag:g1", true)
	u.setGroupHidden("frag:g2", true)

	u.arrangeVisible()
	if got := umlStatus(u); got != emptyStateText {
		t.Errorf("status = %q, want the empty-view pointer", got)
	}
}

// TestFilterToggle_DebouncesReflow: rapid toggles coalesce — after the wait
// plus one Update the diagram is arranged exactly once per final state, and
// the status reflects the reflow rather than an intermediate toggle.
func TestFilterToggle_DebouncesReflow(t *testing.T) {
	old := filterArrangeDebounce
	filterArrangeDebounce = 20 * time.Millisecond
	defer func() { filterArrangeDebounce = old }()

	doc := models.New()
	u := filterFixture(t, doc)
	// Same marker-strip note as above: the tripwire would otherwise mask
	// the debounce behavior under test.
	u.driftReason = ""

	u.setGroupHidden("frag:g1", true)
	time.Sleep(10 * time.Millisecond) // re-arm before the first timer fires
	u.setGroupHidden("frag:g1", false)
	u.setGroupHidden("frag:g2", true)
	time.Sleep(150 * time.Millisecond) // let the single timer fire...
	u.Update()                         // ...and drain it onto the UI thread
	if got := umlStatus(u); got != "Auto-arranged 1 visible table(s)." {
		t.Errorf("status = %q, want one coalesced reflow of the final filter", got)
	}
	// Final filter hides frag:g2 = {B, C}: A visible, B and C hidden.
	if n := u.binder.diagram.Graph().Node("A"); n.Hidden {
		t.Error("A should be visible (only frag:g2 hidden at fire time)")
	}
	if n := u.binder.diagram.Graph().Node("B"); !n.Hidden {
		t.Error("B should be hidden (frag:g2)")
	}
}

// TestFilterToggle_DebouncesSave: the project save waits for a quiet
// spell — toggles persist to the document synchronously, but the disk
// write coalesces so rapid clicks never freeze the UI thread mid-gesture.
func TestFilterToggle_DebouncesSave(t *testing.T) {
	oldArr, oldSave := filterArrangeDebounce, filterSaveDebounce
	filterArrangeDebounce = 10 * time.Millisecond
	filterSaveDebounce = 20 * time.Millisecond
	defer func() { filterArrangeDebounce, filterSaveDebounce = oldArr, oldSave }()

	doc := models.New()
	u := filterFixture(t, doc)
	saves := 0
	u.onSave = func() { saves++ }

	u.setGroupHidden("frag:g1", true)
	u.setGroupHidden("frag:g2", true)
	if saves != 0 {
		t.Fatalf("toggles saved synchronously %d times; the write must wait", saves)
	}
	if doc.ShownGroups == nil || len(doc.ShownGroups) != 0 {
		t.Fatalf("doc.ShownGroups = %v, want both toggles persisted in memory as set-but-empty", doc.ShownGroups)
	}
	time.Sleep(150 * time.Millisecond)
	u.Update()
	if saves != 1 {
		t.Errorf("burst saved %d times, want exactly 1 coalesced write", saves)
	}
}

// TestArrangeVisible_KeepsZoomCentersView: the filtered reflow moves the
// visible cards toward the current viewport WITHOUT refitting — zoom and
// pan stay exactly where the user had them, hidden cards stay pinned, and
// positions sync back. (Exact centering math is pinned glimmer-side; here
// we assert the viewport contract a fit would violate.)
func TestArrangeVisible_KeepsZoomCentersView(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	// Fixture bases carry inter-block markers (as raw server text does);
	// clear the resulting tripwire so the viewport contract is exercised,
	// not the drift guard.
	u.driftReason = ""
	g := u.binder.diagram.Graph()
	g.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 800})
	g.Zoom = 1
	g.PanX, g.PanY = 5000, 5000 // looking at empty world far from the cards
	u.setGroupHidden("frag:g2", true)
	g.SetNodePosition("A", 9000, 9000)

	u.arrangeVisible()

	if g.Zoom != 1 || g.PanX != 5000 || g.PanY != 5000 {
		t.Errorf("reflow touched the viewport (zoom=%v pan=%v,%v); filter reflows must keep it", g.Zoom, g.PanX, g.PanY)
	}
	// A was scrambled to (9000,9000), far from the (5600,5400) view centre;
	// a viewport-centred reflow must have pulled it back toward the view.
	if n := g.Node("A"); n.X > 7000 || n.Y > 7000 {
		t.Errorf("visible A stayed at scrambled (%d,%d); reflow should centre it on the view", n.X, n.Y)
	}
	if got := umlStatus(u); got != "Auto-arranged 1 visible table(s)." {
		t.Errorf("status = %q", got)
	}
}

// TestSetDocument_ClearsPanel: switching documents drops the floating panel
// with the chips; the incoming import rebuilds both.
func TestSetDocument_ClearsPanel(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	if u.binder.diagram.Panel() == nil {
		t.Fatal("setup: expected a panel")
	}
	if core.FindByID(u, "uml-group-frag:g1") == nil {
		t.Fatal("setup: expected chips")
	}
	u.SetDocument(models.New())
	if u.binder.diagram.Panel() != nil {
		t.Error("switching documents left a stale floating panel behind")
	}
	if core.FindByID(u, "uml-group-frag:g1") != nil {
		t.Error("switching documents left stale group chips behind")
	}
}
