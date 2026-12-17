package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/garnishemit"
	"example.com/garnish/app/notify"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// seedCanvasFile writes an empty Document to <dir>/<name>.garnish so
// OpenCanvasTab(path) has a real file to load.
func seedCanvasFile(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name+".garnish")
	if err := garnishemit.SaveFile(path, models.New()); err != nil {
		t.Fatalf("seed %s: %v", path, err)
	}
	return path
}

func canvasPathOrEmpty(c *widgets.Canvas) string {
	if c == nil {
		return "<nil>"
	}
	return c.Path
}

// TestDesigner_CanvasTabsBootOpensUntitledTab guards the bootstrap contract
// that other tests rely on: a freshly-Wired Designer ends with one Untitled
// tab so d.canvas is always non-nil.
func TestDesigner_CanvasTabsBootOpensUntitledTab(t *testing.T) {
	d := newTestDesigner(t)
	if d.canvasTabs == nil {
		t.Fatalf("designer page should have a canvasTabs TabView")
	}
	if got := d.canvasTabs.Stack().Count(); got != 1 {
		t.Fatalf("boot should open one Untitled tab, got %d", got)
	}
	if d.canvas == nil {
		t.Fatalf("activateCanvasTab should have bound d.canvas after boot")
	}
	if d.canvas.Path != "" {
		t.Fatalf("boot tab should be untitled, got Path=%q", d.canvas.Path)
	}
}

// TestDesigner_OpenTwoFilesYieldsTwoNewTabs covers the multi-file editor
// pattern: opening two distinct files adds a tab per file and activates
// the most recently opened one.
func TestDesigner_OpenTwoFilesYieldsTwoNewTabs(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")
	b := seedCanvasFile(t, dir, "b")

	d := newTestDesigner(t)
	startCount := d.canvasTabs.Stack().Count()

	d.OpenCanvasTab(a)
	d.OpenCanvasTab(b)

	if got := d.canvasTabs.Stack().Count(); got != startCount+2 {
		t.Fatalf("expected %d tabs after opening two files, got %d", startCount+2, got)
	}
	if d.canvas == nil || d.canvas.Path != b {
		t.Fatalf("active canvas should track the most recent open; got Path=%q want %q",
			canvasPathOrEmpty(d.canvas), b)
	}
}

// TestDesigner_OpenSamePathActivatesExisting prevents duplicate tabs for
// the same disk path — a re-open from the explorer must surface the
// existing edit, not blow away its in-memory state.
func TestDesigner_OpenSamePathActivatesExisting(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")
	b := seedCanvasFile(t, dir, "b")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	aIdx := d.canvasTabs.Active()
	d.OpenCanvasTab(b)
	countAfterB := d.canvasTabs.Stack().Count()

	d.OpenCanvasTab(a)

	if got := d.canvasTabs.Stack().Count(); got != countAfterB {
		t.Errorf("re-opening a path should not add a tab; count went %d → %d",
			countAfterB, got)
	}
	if got := d.canvasTabs.Active(); got != aIdx {
		t.Errorf("re-opening a path should activate its existing tab; want %d, got %d", aIdx, got)
	}
	if d.canvas == nil || d.canvas.Path != a {
		t.Errorf("d.canvas should mirror the activated tab; got Path=%q want %q",
			canvasPathOrEmpty(d.canvas), a)
	}
}

// TestDesigner_TabSwitchActivatesCanvas verifies the activation hook
// keeps d.canvas aligned with the live tab.
func TestDesigner_TabSwitchActivatesCanvas(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")
	b := seedCanvasFile(t, dir, "b")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	aIdx := d.canvasTabs.Active()
	d.OpenCanvasTab(b)
	bIdx := d.canvasTabs.Active()

	if aIdx == bIdx {
		t.Fatalf("setup: distinct opens should land on distinct indices")
	}

	d.canvasTabs.Select(aIdx)
	if d.canvas == nil || d.canvas.Path != a {
		t.Errorf("after Select(aIdx): want Path=%q, got %q", a, canvasPathOrEmpty(d.canvas))
	}

	d.canvasTabs.Select(bIdx)
	if d.canvas == nil || d.canvas.Path != b {
		t.Errorf("after Select(bIdx): want Path=%q, got %q", b, canvasPathOrEmpty(d.canvas))
	}
}

// TestDesigner_MutateShowsBadge_SaveHides walks the dirty-indicator
// lifecycle: drop a widget on a fresh canvas → tab gains a visible badge;
// MarkSaved + refresh → badge hides. This is the user-visible signal that
// the file has unsaved changes.
func TestDesigner_MutateShowsBadge_SaveHides(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	idx := d.canvasTabs.Active()

	if b := d.canvasTabs.TabBadge(idx); b != nil && b.IsVisible() {
		t.Fatalf("clean canvas should not show a dirty badge")
	}

	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("drop should succeed")
	}

	badge := d.canvasTabs.TabBadge(idx)
	if badge == nil {
		t.Fatalf("mutate should lazily create a dirty badge on the active tab")
	}
	if !badge.IsVisible() {
		t.Errorf("dirty badge should be visible after a mutate")
	}
	if !d.canvas.IsDirty() {
		t.Errorf("Canvas.IsDirty should be true after a mutate")
	}

	d.canvas.MarkSaved()
	d.RefreshCanvasDirtyTab(idx)

	if d.canvas.IsDirty() {
		t.Errorf("MarkSaved should clear Canvas.dirty")
	}
	if badge.IsVisible() {
		t.Errorf("dirty badge should hide after save+refresh")
	}
}

// TestDesigner_NonDropMutationsDirtyTheTab covers the family of canvas
// edits that aren't a palette drop — adding a tree row, adding a tab,
// renaming a node — all of which previously refreshed the tab badge but
// left Canvas.dirty false (so the dot never appeared). Each must flip
// IsDirty and surface a visible badge.
func TestDesigner_NonDropMutationsDirtyTheTab(t *testing.T) {
	check := func(name string, mutate func(d *Designer)) {
		t.Run(name, func(t *testing.T) {
			d := newTestDesigner(t)
			d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
			idx := d.canvasTabs.Active()
			if b := d.canvasTabs.TabBadge(idx); b != nil && b.IsVisible() {
				t.Fatalf("fresh canvas should not be dirty")
			}
			mutate(d)
			if !d.canvas.IsDirty() {
				t.Errorf("%s should have marked the canvas dirty", name)
			}
			b := d.canvasTabs.TabBadge(idx)
			if b == nil || !b.IsVisible() {
				t.Errorf("%s should have shown a dirty badge on the tab", name)
			}
		})
	}

	check("add tree row", func(d *Designer) {
		if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
			t.Fatalf("drop should succeed")
		}
		// The drop itself dirties it; clear, then add a row — the row add
		// is the path under test.
		d.canvas.MarkSaved()
		d.RefreshCanvasDirtyTab(d.canvasTabs.Active())
		treeID := d.canvas.Doc().Root.Children[0].ID
		d.canvas.CanvasAddTreeRow(treeID)
	})
	check("add tab", func(d *Designer) {
		if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
			t.Fatalf("drop should succeed")
		}
		d.canvas.MarkSaved()
		d.RefreshCanvasDirtyTab(d.canvasTabs.Active())
		tabID := d.canvas.Doc().Root.Children[0].ID
		d.canvas.CanvasAddTab(tabID)
	})
	check("rename node", func(d *Designer) {
		if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
			t.Fatalf("drop should succeed")
		}
		d.canvas.MarkSaved()
		d.RefreshCanvasDirtyTab(d.canvasTabs.Active())
		oldID := d.canvas.Doc().Root.Children[0].ID
		d.canvas.RenameNode(oldID, oldID+"_renamed")
	})
}

// TestDesigner_CloseLastRestoresPlaceholder closes every open tab and
// confirms the "Open a .glimmer.go file" placeholder reappears so the
// designer page never renders an empty void.
func TestDesigner_CloseLastRestoresPlaceholder(t *testing.T) {
	d := newTestDesigner(t)
	if d.canvasPlaceholder == nil {
		t.Fatalf("placeholder label should be declared in Build")
	}
	if d.canvasPlaceholder.IsVisible() {
		t.Errorf("placeholder should be hidden while a tab is open")
	}

	for d.canvasTabs.Stack().Count() > 0 {
		d.closeCanvasTab(0)
	}

	if d.canvasTabs.Stack().Count() != 0 {
		t.Fatalf("expected zero tabs after closing all, got %d", d.canvasTabs.Stack().Count())
	}
	if d.canvas != nil {
		t.Errorf("d.canvas should be nil with no open tabs")
	}
	if d.canvasPlaceholder == nil {
		t.Fatalf("placeholder label should still be declared")
	}
	if !d.canvasPlaceholder.IsVisible() {
		t.Errorf("placeholder should be visible with no open tabs")
	}
	slot := core.FindByID(d, "canvas-slot")
	found := false
	for _, ch := range slot.Children() {
		if ch == d.canvasPlaceholder {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("placeholder should be a child of canvas-slot")
	}
	if d.canvasPlaceholder.ID() != "designer-placeholder" {
		t.Errorf("placeholder id = %q, want designer-placeholder", d.canvasPlaceholder.ID())
	}
	// Opening a tab hides the placeholder again.
	d.OpenCanvasTab("")
	if d.canvasPlaceholder.IsVisible() {
		t.Errorf("placeholder should be hidden again once a tab is open")
	}
}

// TestDesigner_OpenLoadFailureLeavesNoOrphanTab guards the error path in
// openCanvasTab: a failed disk load reports through the shell note and the
// designer's alert, and must NOT add a half-baked tab.
func TestDesigner_OpenLoadFailureLeavesNoOrphanTab(t *testing.T) {
	d := newTestDesigner(t)
	startCount := d.canvasTabs.Stack().Count()

	missing := filepath.Join(t.TempDir(), "nope.garnish")
	if _, err := os.Stat(missing); err == nil {
		t.Fatalf("setup: %s should not exist", missing)
	}

	d.OpenCanvasTab(missing)

	if got := d.canvasTabs.Stack().Count(); got != startCount {
		t.Errorf("failed open should not add a tab; count went %d → %d", startCount, got)
	}
	// The failure reason is surfaced in the designer's alert banner so the user
	// sees why the file didn't open.
	if d.openAlert == nil {
		t.Fatal("Wire should resolve the designer's Alert1 banner")
	}
	if !d.openAlert.Open || d.openAlert.BodyText() == "" {
		t.Errorf("a failed open should show the error in the alert; Open=%v Body=%q", d.openAlert.Open, d.openAlert.BodyText())
	}
}

// TestDesigner_InspectorBaselineCoalescesEdits confirms a session of
// inspector edits collapses to one undo step: refreshInspector arms a
// baseline, the first onChange consumes it (one history push), further
// edits don't push again until the next selection.
func TestDesigner_InspectorBaselineCoalescesEdits(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("drop failed")
	}
	id := d.canvas.Doc().Root.Children[0].ID
	d.canvas.SelectNode(id) // triggers onCanvasSelect -> refreshInspector (arms baseline)

	if d.inspectorBaseline == nil {
		t.Fatal("refreshInspector did not arm the inspector baseline")
	}
	pre := d.inspectorBaseline
	d.canvas.Doc().FindByID(id).Props["text"] = "First"
	d.canvas.RecordSnapshot(pre)
	d.inspectorBaseline = nil

	depthBefore := d.canvas.History().CanUndo()
	d.canvas.Doc().FindByID(id).Props["text"] = "Second"
	if d.canvas.History().CanUndo() != depthBefore {
		t.Error("second same-session edit unexpectedly changed undo depth")
	}

	if !d.canvas.Undo() {
		t.Fatal("Undo returned false")
	}
	got, _ := d.canvas.Doc().FindByID(id).Props["text"].(string)
	if got == "First" || got == "Second" {
		t.Errorf("session edits not fully reverted: text is %q", got)
	}
}

// TestDesigner_SignalWireAddIsUndoable covers the connector path: when
// the SignalConnector commits a wire and fires OnWireAdded, the wired
// callback records an undo step. Undo must drop the wire.
func TestDesigner_SignalWireAddIsUndoable(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	// OnWireAdded marks the tab dirty and records an undo step; it no longer
	// auto-saves, so nothing touches disk here.
	d.canvas.Path = filepath.Join(t.TempDir(), "wire.glimmer.go")

	w := models.Wire{
		SenderID:   "a",
		SignalName: "Clicked",
		ReceiverID: "b",
		Method:     "DoThing",
	}
	d.canvas.Doc().Wires = append(d.canvas.Doc().Wires, w)
	if d.signalConnector == nil || d.signalConnector.OnWireAdded == nil {
		t.Fatal("populateConnector did not wire OnWireAdded")
	}
	d.signalConnector.OnWireAdded(w)

	if got := len(d.canvas.Doc().Wires); got != 1 {
		t.Fatalf("post-add wires: got %d, want 1", got)
	}
	if !d.canvas.Undo() {
		t.Fatal("Undo after wire add returned false")
	}
	if got := len(d.canvas.Doc().Wires); got != 0 {
		t.Errorf("post-undo wires: got %d, want 0", got)
	}
}

// TestDesigner_SignalWireRemoveIsUndoable covers the connector remove path:
// OnWireRemoved now receives the pre-removal wire list so Undo restores it.
// Previously the shell snapshotted post-removal state and Undo was a no-op.
func TestDesigner_SignalWireRemoveIsUndoable(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if d.signalConnector == nil || d.signalConnector.OnWireRemoved == nil {
		t.Fatal("populateConnector did not wire OnWireRemoved")
	}

	w := models.Wire{SenderID: "a", SignalName: "Clicked", ReceiverID: "b", Method: "DoThing"}
	d.canvas.Doc().Wires = []models.Wire{w}
	d.signalConnector.UpdateDocument(d.canvas.Doc())
	pre := append([]models.Wire(nil), d.canvas.Doc().Wires...)
	d.canvas.Doc().Wires = nil
	d.signalConnector.OnWireRemoved(pre)

	if got := len(d.canvas.Doc().Wires); got != 0 {
		t.Fatalf("post-remove wires: got %d, want 0", got)
	}
	if !d.canvas.Undo() {
		t.Fatal("Undo after wire remove returned false")
	}
	if got := len(d.canvas.Doc().Wires); got != 1 {
		t.Fatalf("post-undo wires: got %d, want 1", got)
	}
}

// TestDesigner_SignalWireEditIsUndoable covers the connector arg-edit path:
// OnWireEdited receives the pre-edit wire list so Undo restores the old arg.
func TestDesigner_SignalWireEditIsUndoable(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if d.signalConnector == nil || d.signalConnector.OnWireEdited == nil {
		t.Fatal("populateConnector did not wire OnWireEdited")
	}

	d.canvas.Doc().Wires = []models.Wire{{
		SenderID: "a", SignalName: "Clicked", ReceiverID: "b", Method: "DoThing",
		Args: []models.Arg{{Type: "int", Value: 1}},
	}}
	d.signalConnector.UpdateDocument(d.canvas.Doc())
	pre := []models.Wire{{
		SenderID: "a", SignalName: "Clicked", ReceiverID: "b", Method: "DoThing",
		Args: []models.Arg{{Type: "int", Value: 1}},
	}}
	d.canvas.Doc().Wires[0].Args[0] = models.Arg{Type: "int", Value: 2}
	d.signalConnector.OnWireEdited(pre)

	if got := d.canvas.Doc().Wires[0].Args[0].Value; got != 2 {
		t.Fatalf("post-edit arg: got %v, want 2", got)
	}
	if !d.canvas.Undo() {
		t.Fatal("Undo after wire edit returned false")
	}
	if got := d.canvas.Doc().Wires[0].Args[0].Value; got != 1 {
		t.Errorf("post-undo arg: got %v, want 1", got)
	}
}

// TestDesigner_UndoSuccessSendsNoText verifies a working undo/redo sends
// the shell no Note with text: the canvas already shows the stepped
// change, and the Clear retires any earlier note on the operation's topic.
func TestDesigner_UndoSuccessSendsNoText(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatal("drop failed")
	}
	var notes []notify.Note
	collect := notify.Func(func(n notify.Note) { notes = append(notes, n) })
	d.Undo(collect)
	for _, n := range notes {
		if n.Text != "" {
			t.Errorf("Undo note = %+v, want no text on topic %q", n, n.Topic)
		}
	}
	notes = nil
	d.Redo(collect)
	for _, n := range notes {
		if n.Text != "" {
			t.Errorf("Redo note = %+v, want no text on topic %q", n, n.Topic)
		}
	}
}

// TestDesigner_SelectionSendsNoNote verifies selecting a widget and
// clearing the selection send the shell no Note with text — the canvas and
// the inspector already show the selection.
func TestDesigner_SelectionSendsNoNote(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatal("drop failed")
	}
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })

	id := d.canvas.Doc().Root.Children[0].ID
	d.canvas.SelectNode(id) // triggers onCanvasSelect
	d.canvas.SelectNode("") // clears it
	for _, n := range notes {
		if n.Text != "" {
			t.Errorf("selection note = %+v, want no text", n)
		}
	}
}

// TestDesigner_SaveFailureThenSuccessOneToast drives one path's save to
// fail and then succeed: both notes carry the same Topic (save:<path>),
// and the main page ends up holding a single toast — the success.
func TestDesigner_SaveFailureThenSuccessOneToast(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	dir := t.TempDir()
	page := filepath.Join(dir, "pages", "home.garnish") // pages/ absent: the write fails
	d.canvas.Path = page

	s := bareShell(t)
	var seen []notify.Note
	sink := notify.Func(func(n notify.Note) {
		seen = append(seen, n)
		s.showNote(n)
	})

	d.Save(sink)
	if len(seen) != 1 || seen[0].Kind != notify.Error || seen[0].Topic != "save:"+page {
		t.Fatalf("failed save reported %v, want one Error on save:%s", seen, page)
	}
	if err := os.MkdirAll(filepath.Dir(page), 0o755); err != nil {
		t.Fatal(err)
	}
	d.Save(sink)
	if len(seen) != 2 || seen[1].Kind != notify.Success || seen[1].Topic != seen[0].Topic {
		t.Fatalf("save notes = %v, want the success on the failure's topic", seen)
	}
	toasts := mainToasts(t, s)
	if len(toasts) != 1 || toasts[0].Body != "Saved "+page || toasts[0].Severity != inputs.NoticeSuccess {
		t.Fatalf("toasts = %+v, want the single success toast", toasts)
	}
}

// TestDesigner_SignalWireMarksDirtyNotAutoSaved verifies a connector wire
// change marks the tab dirty (like inspector / data edits) instead of silently
// auto-saving and clearing the dirty bit — so the tab's dirty badge actually
// reflects the unsaved connector edit. Regression for the connector
// auto-saving on every wire change.
func TestDesigner_SignalWireMarksDirtyNotAutoSaved(t *testing.T) {
	d := newTestDesigner(t)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	d.canvas.MarkSaved() // start from a clean slate
	if d.canvas.IsDirty() {
		t.Fatal("precondition: canvas should be clean after MarkSaved")
	}

	w := models.Wire{SenderID: "a", SignalName: "Clicked", ReceiverID: "b", Method: "DoThing"}
	d.canvas.Doc().Wires = append(d.canvas.Doc().Wires, w)
	if d.signalConnector == nil || d.signalConnector.OnWireAdded == nil {
		t.Fatal("populateConnector did not wire OnWireAdded")
	}
	d.signalConnector.OnWireAdded(w)

	if !d.canvas.IsDirty() {
		t.Errorf("connector wire add should leave the canvas dirty (badge visible), got clean")
	}
}
