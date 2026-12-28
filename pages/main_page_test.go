package pages

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/garnishemit"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// --- MainPage layout: slots, edit round-trip --------------------------------

// expectedSlotIDs are the named widgets the shell constructor looks up in the shell
// layout (pages/main_page.glimmer.go): main-shell (the AppShell that owns the
// nav rail, the chrome areas and the page stack) and the sub-pages (each
// carrying the seed ID its New<Page>() constructor assigns; the sub-pages are
// the shell's pages).
// The workflow page was removed; the shell constructor no longer looks it up.
var expectedSlotIDs = []string{
	"main-shell",
	"designer",
	"uml",
	"files",
	"settings",
}

// TestMainPage_BuildHasSlots confirms a freshly-built MainPage exposes
// every slot id the shell constructor expects. First line of defence against a
// layout edit that drops a structural slot.
func TestMainPage_BuildHasSlots(t *testing.T) {
	mp := &MainPage{BaseWidget: core.NewBaseWidget("mainPage")}
	mp.Build()
	for _, id := range expectedSlotIDs {
		if w := core.FindByID(mp, id); w == nil {
			t.Errorf("Build: missing slot widget with id %q", id)
		}
	}
}

// TestMainPage_LayoutEditRoundTrip simulates the dogfood flow end-to-end:
// parse the layout file, mutate a prop (as the inspector would), write to
// a temp file, re-parse, and confirm the edit landed.
func TestMainPage_LayoutEditRoundTrip(t *testing.T) {
	src := "main_page.glimmer.go"
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(src, reg)
	if err != nil {
		t.Fatalf("initial parse: %v", err)
	}
	body := findNodeByID(&doc.Root, "main-shell")
	if body == nil {
		t.Fatal("main-shell missing from parsed doc")
	}
	// Edit an AppShell prop the way the inspector would; it must survive the
	// gowrite → goread round-trip (the shell's Nav is captured by the
	// AppShell shapes).
	body.Props["Nav"] = "ShellSidebar"

	tmp := filepath.Join(t.TempDir(), "main_page.glimmer.go")
	if data, err := os.ReadFile(src); err == nil {
		os.WriteFile(tmp, data, 0o644)
	}
	out, err := gowrite.Build(tmp, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		t.Fatalf("write tmp: %v", err)
	}

	doc2, err := goread.Parse(tmp, reg)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	body2 := findNodeByID(&doc2.Root, "main-shell")
	if body2 == nil {
		t.Fatal("main-shell missing from re-parsed doc")
	}
	if got, _ := body2.Props["Nav"].(string); got != "ShellSidebar" {
		t.Errorf("Nav after round-trip: got %v, want ShellSidebar", got)
	}
}

// TestMainPage_GlimmerFileRoundTripsByteIdentically pins the designer save: a
// parse of main_page.glimmer.go written straight back changes no byte — the
// AppShell's Nav, area children, and every page's title and icon (the
// project-widget pages included) survive.
func TestMainPage_GlimmerFileRoundTripsByteIdentically(t *testing.T) {
	src := "main_page.glimmer.go"
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(src, reg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := gowrite.Build(src, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	want, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(want) {
		t.Errorf("rewrite of %s differs from the file (%d vs %d bytes)", src, len(out), len(want))
	}
}

func findNodeByID(n *models.NodeJSON, id string) *models.NodeJSON {
	if n.ID == id {
		return n
	}
	for i := range n.Children {
		if r := findNodeByID(&n.Children[i], id); r != nil {
			return r
		}
	}
	return nil
}

// mainToasts reads the shell's toast sink: the notices main-toasts shows.
func mainToasts(t *testing.T, s *MainPage) []*inputs.Notice {
	t.Helper()
	list, ok := core.FindByID(s, "main-toasts").(*inputs.NotificationList)
	if !ok || list == nil {
		t.Fatal("main-toasts NotificationList not found")
	}
	host, ok := core.FindByID(list, list.ID()+".stack").(*inputs.Container)
	if !ok || host == nil {
		t.Fatal("main-toasts stack host not found")
	}
	var out []*inputs.Notice
	for _, ch := range host.Children() {
		if n, ok := ch.(*inputs.Notice); ok {
			out = append(out, n)
		}
	}
	return out
}

// TestMainPage_ToastSlotPresent pins the shell message surface: Build
// installs the main-toasts NotificationList, showNote puts a Note under its
// Topic, and an empty Text takes the Topic's toast away.
func TestMainPage_ToastSlotPresent(t *testing.T) {
	mp := bareShell(t)
	if _, ok := core.FindByID(mp, "main-toasts").(*inputs.NotificationList); !ok {
		t.Fatal("Build: missing NotificationList with id main-toasts")
	}
	mp.showNote(notify.Note{Topic: "save:/tmp/a.md", Kind: notify.Success, Text: "Saved /tmp/a.md"})
	notices := mainToasts(t, mp)
	if len(notices) != 1 || notices[0].Body != "Saved /tmp/a.md" || notices[0].Severity != inputs.NoticeSuccess {
		t.Fatalf("toasts = %+v, want the single success toast", notices)
	}
	// An empty Text removes the Topic's toast.
	mp.showNote(notify.Note{Topic: "save:/tmp/a.md"})
	if got := mainToasts(t, mp); len(got) != 0 {
		t.Errorf("toasts after Clear = %+v, want none", got)
	}
	// A layout without the slot degrades gracefully instead of panicking.
	bare := &MainPage{BaseWidget: core.NewBaseWidget("mainPage")}
	bare.showNote(notify.Note{Topic: "t", Kind: notify.Error, Text: "boom"})
}

// TestMainPage_MessageDoesNotMoveOtherChildren pins that showing a message
// never reflows the shell: toasts float in an overlay, so every other child
// keeps the bounds it had with no message showing.
func TestMainPage_MessageDoesNotMoveOtherChildren(t *testing.T) {
	s := bareShell(t)
	frame := render.Rect{X: 0, Y: 0, W: 1280, H: 800}
	s.Measure(render.Constraints{MaxW: frame.W, MaxH: frame.H})
	s.Layout(frame)
	before := childBounds(s)
	if len(before) == 0 {
		t.Fatal("no children to compare")
	}
	s.showNote(notify.Note{Topic: "save:/x.md", Kind: notify.Error, Text: "Save failed: boom"})
	s.Measure(render.Constraints{MaxW: frame.W, MaxH: frame.H})
	s.Layout(frame)
	after := childBounds(s)
	for id, want := range before {
		if got := after[id]; got != want {
			t.Errorf("child %s bounds = %+v with a message showing, want %+v", id, got, want)
		}
	}
}

// childBounds maps every child of the shell except the toast sink (which
// owns no inline space) to its laid-out bounds.
func childBounds(s *MainPage) map[string]render.Rect {
	out := map[string]render.Rect{}
	for _, ch := range s.Children() {
		if ch.ID() == "main-toasts" {
			continue
		}
		out[ch.ID()] = ch.Bounds()
	}
	return out
}

// TestMainPage_ToastKindsStayOrExpire pins the toast rule: Error, Warning
// and Progress stay until closed, Info and Success time out — after 10 full
// AutoHideDuration updates only the persistent kinds still show. A Success
// that replaces a Progress on its Topic times out like any Success.
func TestMainPage_ToastKindsStayOrExpire(t *testing.T) {
	s := bareShell(t)
	list, ok := core.FindByID(s, "main-toasts").(*inputs.NotificationList)
	if !ok || list == nil {
		t.Fatal("main-toasts NotificationList not found")
	}
	list.MaxVisible = 6 // keep the fold cap out of this test's way
	s.showNote(notify.Note{Topic: "info", Kind: notify.Info, Text: "Nothing to save."})
	s.showNote(notify.Note{Topic: "success", Kind: notify.Success, Text: "Saved /x.md"})
	s.showNote(notify.Note{Topic: "warning", Kind: notify.Warning, Text: "Stale bound columns."})
	s.showNote(notify.Note{Topic: "error", Kind: notify.Error, Text: "Save failed: boom"})
	s.showNote(notify.Note{Topic: "schema:A", Kind: notify.Progress, Text: "Applying the schema change to A…"})
	s.showNote(notify.Note{Topic: "schema:B", Kind: notify.Progress, Text: "Applying the schema change to B…"})
	s.showNote(notify.Note{Topic: "schema:B", Kind: notify.Success, Text: "B changed."})
	for i := 0; i < 10*list.AutoHideDuration; i++ {
		list.Update()
	}
	var got []string
	for _, n := range mainToasts(t, s) {
		got = append(got, n.Body)
	}
	sort.Strings(got)
	want := []string{"Applying the schema change to A…", "Save failed: boom", "Stale bound columns."}
	if len(got) != len(want) {
		t.Fatalf("toasts after 10 timeouts = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("toasts after 10 timeouts = %v, want %v", got, want)
		}
	}
}

// TestWindowTitleForDir pins the OS window title rule: the project's
// display name verbatim (its garnish.json name, else the folder base),
// plain product name with no project. No suffix, no display-time
// casing — capitalization happens at the source (project creation).
func TestWindowTitleForDir(t *testing.T) {
	if got := windowTitleForDir(""); got != "Garnish" {
		t.Errorf("empty dir title = %q, want Garnish", got)
	}
	dir := t.TempDir()
	if got := windowTitleForDir(dir); got != filepath.Base(dir) {
		t.Errorf("markerless title = %q, want folder base", got)
	}
	markerDir := t.TempDir()
	raw, _ := json.Marshal(map[string]any{"version": 1, "name": "Codega", "entry": "pages/main_widget.glimmer.go"})
	if err := os.WriteFile(filepath.Join(markerDir, "garnish.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := windowTitleForDir(markerDir); got != "Codega" {
		t.Errorf("marker title = %q, want Codega", got)
	}
}

// TestInOneShell runs what needs a live shell but nothing that another test leaves in it: a
// shell is the dearest thing to build here (shell_budget_test.go), so these take turns in
// one, and each finds it with a single empty page and nothing else open (emptyShell).
func TestInOneShell(t *testing.T) {
	s := newTestShell(t)
	for _, part := range []struct {
		name string
		test func(*testing.T, *MainPage)
	}{
		{"MainPageInstallsRouter", mainPageInstallsRouter},
		{"MainRail_HasNoAssistantTab_DesignerKeepsChatTab", mainRailHasNoAssistantTab},
		{"TopBarProjectMenu", topBarProjectMenu},
		{"RefreshWindowTitle_FollowsOpenProject", windowTitleFollowsOpenProject},
		{"RefreshWindowTitle_LauncherSequence", windowTitleLauncherSequence},
		{"MainPage_CtrlS_SavesActiveCanvas", onEachPlatform(ctrlSSavesActiveCanvas)},
		{"MainPage_CtrlS_SavesWithCanvasEditorFocused", onEachPlatform(ctrlSSavesWithCanvasEditorFocused)},
		{"MainPage_DragDropExportFlow", dragDropExportFlow},
		{"MainPage_GoFormatRoundTrip", goFormatRoundTrip},
		{"MainPage_GoFormatPreservesUserHelpers", goFormatPreservesUserHelpers},
		{"MainPage_NewClearsCanvas", newClearsCanvas},
		{"MainPage_CanvasResetRebuildsFromDoc", canvasResetRebuildsFromDoc},
		{"MainPage_GPUTrainingJobOpensItsRun", gpuTrainingJobOpensItsRun},
		{"Shortcuts_CtrlS_FocusedFileEditorSavesItselfNotTheCanvas", onEachPlatform(ctrlSFocusedFileEditorSavesItself)},
		{"Shortcuts_SaveCommand_PrefersTheFocusedEditorOverTheCanvas", saveCommandPrefersTheFocusedEditor},
		{"Shortcuts_CtrlZ_CanvasEditorFocusStillUndoesTheCanvas", ctrlZWithCanvasEditorFocusUndoesTheCanvas},
		{"Shortcuts_CtrlY_RedoesTheCanvas", ctrlYRedoesTheCanvas},
		{"Shortcuts_CtrlZ_FileEditorWithHistoryKeepsTheKey", ctrlZFileEditorWithHistoryKeepsTheKey},
		{"ActionFocus_FileSaveRoutesByFocus", fileSaveRoutesByFocus},
		{"Designer_FileActionsTakePathArg", filePathArgsRoundTrip},
		{"MainPage_HasUnsavedChangesAggregatesDesigner", unsavedChangesAggregateDesigner},
		{"TopBarProjectMenuStaysOnBrand", topBarProjectMenuStaysOnBrand},
	} {
		emptyShell(s)
		t.Run(part.name, func(t *testing.T) { part.test(t, s) })
	}
}

// onEachPlatform runs test as on a Mac, where Cmd saves, and as elsewhere.
func onEachPlatform(test func(*testing.T, *MainPage)) func(*testing.T, *MainPage) {
	return func(t *testing.T, s *MainPage) {
		for name, p := range map[string]core.Platform{"Mac": core.PlatformMac, "other": core.PlatformOther} {
			t.Run(name, func(t *testing.T) {
				defer core.SetPlatformForTest(p)()
				emptyShell(s)
				test(t, s)
			})
		}
	}
}

func primaryKey() core.Key {
	if core.PrimaryModifier() == core.ModMeta {
		return core.KeyMeta
	}
	return core.KeyControl
}

// emptyShell closes what is open in s and begins an empty page, as in a shell that was built
// just now.
func emptyShell(s *MainPage) {
	d := s.designer
	d.closeAllCanvases()
	d.SetProjectRoot("")
	d.pickFile, s.ApplyWindowTitle = nil, nil
	s.RefreshWindowTitle()
	s.filesPage.docs.CloseAllEditors()
	s.shell.Select(0)
	d.OpenCanvasTab("")
}

// windowTitleFollowsOpenProject pins the MainPage half:
// no project keeps the product name; an open project retitles through
// the launcher-owned hook (nil hook is a silent no-op for embeds).
func windowTitleFollowsOpenProject(t *testing.T, s *MainPage) {
	var got []string
	s.ApplyWindowTitle = func(title string) { got = append(got, title) }
	s.RefreshWindowTitle()
	if len(got) != 1 || got[0] != "Garnish" {
		t.Fatalf("titles = %v, want [Garnish] with no project open", got)
	}
	d := designerOf(t, s)
	d.SetProjectRoot(filepath.Join(t.TempDir(), "codega"))
	s.RefreshWindowTitle()
	if len(got) != 2 || got[1] != "codega" {
		t.Fatalf("titles = %v, want codega after open", got)
	}

	s.ApplyWindowTitle = nil
	s.RefreshWindowTitle() // must not panic without the hook
}

// windowTitleLauncherSequence pins the boot ordering bug:
// the constructor runs before the launcher can assign ApplyWindowTitle,
// so the boot-time refresh inside the shell constructor always sees a nil hook and
// the launcher must refresh explicitly after installing it. Without that
// explicit refresh the window keeps the default title forever.
func windowTitleLauncherSequence(t *testing.T, s *MainPage) {
	d := designerOf(t, s)
	d.SetProjectRoot(filepath.Join(t.TempDir(), "codega"))

	// Boot state: hook not yet installed (constructor already ran).
	var got []string
	if s.ApplyWindowTitle != nil {
		t.Fatal("setup: hook should start nil so this test mirrors boot")
	}
	s.RefreshWindowTitle()
	if len(got) != 0 {
		t.Fatalf("titles = %v, want none without the hook", got)
	}
	// Launcher installs the hook, then refreshes: title appears.
	s.ApplyWindowTitle = func(title string) { got = append(got, title) }
	s.RefreshWindowTitle()
	if len(got) != 1 || got[0] != "codega" {
		t.Fatalf("titles = %v, want [codega] after hook install", got)
	}
}

// --- MainPage boot + cross-page command routing -----------------------------

// TestMainPage_BootFindsAllSubPagesAndNavRail is the boot-time canary:
// the shell constructor must locate every sub-page widget it needs to wire and the
// nav-rail TabView. Without these, the MainPage's cross-page routing
// (uml.SetDocument, rail.Select, designer hooks) silently no-ops.
func TestMainPage_BootFindsAllSubPagesAndNavRail(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the shell constructor panicked: %v", r)
		}
	}()
	s := bootedShell(t)
	d := designerOf(t, s)
	if d.canvas == nil {
		t.Error("designer.canvas was not constructed")
	}
	if d.inspectorBody == nil {
		t.Error("designer.inspectorBody was not constructed")
	}
	if mainShellOf(t, s) == nil {
		t.Error("main-shell not found in layout")
	}
}

// ctrlSSavesActiveCanvas covers the Ctrl+S shortcut: with
// the canvas focused, a Ctrl+S keydown through the dispatcher must save
// the active canvas document to its path. The chord is bound on the action
// registry (dispatch.SetActions); a widget that handles the key first still
// wins, repeats never fire.
func ctrlSSavesActiveCanvas(t *testing.T, s *MainPage) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.glimmer.go")

	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.Path = path
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("OnDrop should have accepted the Button payload")
	}

	script := dispatch.NewScriptInput()
	prevInput := dispatch.SetInputSource(script)
	defer dispatch.SetInputSource(prevInput)
	d := dispatch.NewDispatcher()
	prevDispatcher := dispatch.SetActiveDispatcher(d)
	defer dispatch.SetActiveDispatcher(prevDispatcher)

	d.SetFocus(c)
	script.SetKey(primaryKey(), true)
	script.SetKey(core.KeyS, true)
	d.DispatchFrame(s)

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Ctrl+S should have written %s, got %v", path, err)
	}
}

// ctrlSSavesWithCanvasEditorFocused is the regression for a
// save that silently did nothing. Canvas nodes are live widgets, and the
// dispatcher focuses the deepest focusable widget under a click — so clicking
// an Editor node on the design canvas puts keyboard focus inside that editor.
// Key events bubble from the focused widget, and the editor's Ctrl+S binding
// used to report the key handled even with no OnSave wired, so the shortcut
// died at the editor and the registry binding never ran: no write, no error,
// no status line.
//
// Goes through a real Dispatcher because the defect lives entirely in the
// routing — the binding itself was never at fault.
func ctrlSSavesWithCanvasEditorFocused(t *testing.T, s *MainPage) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.glimmer.go")

	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.Path = path
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Editor"}) {
		t.Fatalf("OnDrop should have accepted the Editor payload")
	}
	nodeID := c.Doc().Root.Children[0].ID
	ed, _ := core.FindByID(c, nodeID).(*editors.Editor)
	if ed == nil {
		t.Fatalf("dropped node %q did not resolve to a live *editors.Editor", nodeID)
	}
	// The bubble only reaches the registry binding if the canvas node is really
	// parented into the shell; assert that separately so a broken parent chain
	// can't masquerade as the swallow this test is about.
	// Compare against s.Base(): the shell's children are parented to the
	// embedded BaseWidget, so that pointer is the real end of the bubble.
	reachesRoot := false
	for w := core.Widget(ed); w != nil; w = w.Parent() {
		if w.Base() == s.Base() {
			reachesRoot = true
			break
		}
	}
	if !reachesRoot {
		t.Fatalf("canvas Editor is not parented under the shell; key events could never bubble to the root")
	}

	script := dispatch.NewScriptInput()
	prevInput := dispatch.SetInputSource(script)
	defer dispatch.SetInputSource(prevInput)
	d := dispatch.NewDispatcher()
	prevDispatcher := dispatch.SetActiveDispatcher(d)
	defer dispatch.SetActiveDispatcher(prevDispatcher)

	d.SetFocus(ed) // what clicking the node on the canvas does
	script.SetKey(primaryKey(), true)
	script.SetKey(core.KeyS, true)
	d.DispatchFrame(s)

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Ctrl+S with a canvas Editor focused should have written %s: %v", path, err)
	}
}

// stubFilePicker overrides the designer's file picker seam so the Open,
// Save As and Export Go flows pick paths[title] synchronously instead of
// opening a modal. A title with no entry cancels (picks "").
func stubFilePicker(d *Designer, paths map[string]string) {
	d.pickFile = func(title, _, _ string, onPick func(path string)) {
		onPick(paths[title])
	}
}

// dragDropExportFlow runs the M9 acceptance scenario without
// a game loop: synthesize a drop on the canvas, mutate the resulting
// node's props, save, export Go, and validate the output parses.
func dragDropExportFlow(t *testing.T, s *MainPage) {
	dir := t.TempDir()
	stubFilePicker(designerOf(t, s), map[string]string{
		"Save As":   filepath.Join(dir, "doc.garnish"),
		"Export Go": filepath.Join(dir, "exported.go"),
	})
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{
		PayloadType: PaletteMime,
		Payload:     "Button",
	}) {
		t.Fatalf("OnDrop should have accepted the Button payload")
	}
	if got := len(c.Doc().Root.Children); got != 1 {
		t.Fatalf("expected 1 child after drop, got %d", got)
	}
	node := &c.Doc().Root.Children[0]
	if node.Type != "Button" {
		t.Fatalf("expected Button, got %s", node.Type)
	}

	node.Props["text"] = "Mutated"

	mustRunActionWith(t, s, "file.saveAs", map[string]any{"path": filepath.Join(dir, "doc.garnish")})
	if _, err := os.Stat(filepath.Join(dir, "doc.garnish")); err != nil {
		t.Fatalf("expected saved file, got %v", err)
	}

	loaded, err := garnishemit.LoadFile(filepath.Join(dir, "doc.garnish"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := loaded.Root.Children[0].Props["text"]; got != "Mutated" {
		t.Fatalf("expected Mutated to survive round-trip, got %v", got)
	}

	mustRunActionWith(t, s, "file.exportGo", map[string]any{"path": filepath.Join(dir, "exported.go")})
	exportedBytes, err := os.ReadFile(filepath.Join(dir, "exported.go"))
	if err != nil {
		t.Fatalf("expected exported file, got %v", err)
	}
	exported := string(exportedBytes)
	if !strings.Contains(exported, `"Mutated"`) {
		t.Errorf("expected Mutated to appear in exported source, got:\n%s", exported)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", exportedBytes, 0); err != nil {
		t.Fatalf("exported source did not parse: %v\n--- src ---\n%s", err, exported)
	}
}

// goFormatRoundTrip exercises the .glimmer.go path through
// the command registry: drop a widget, edit its props, save (which goes
// through gowrite because of the suffix), open with no tab left, and
// verify the doc came back intact.
func goFormatRoundTrip(t *testing.T, s *MainPage) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.glimmer.go")

	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("OnDrop should accept Button")
	}
	node := &c.Doc().Root.Children[0]
	node.Props["text"] = "Mutated"

	mustRunActionWith(t, s, "file.saveAs", map[string]any{"path": path})
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected saved file at %s, got %v", path, err)
	}
	if !strings.Contains(string(saved), "func (doc *Doc) Build()") {
		t.Fatalf("saved file should contain the Doc.Build method:\n%s", saved)
	}
	if !strings.Contains(string(saved), `"Mutated"`) {
		t.Fatalf("saved file should reference Mutated text:\n%s", saved)
	}

	emptyShell(s) // as after a restart: no tab has the page
	mustRunActionWith(t, s, "file.open", map[string]any{"path": path})
	doc2 := designerOf(t, s).ActiveCanvas().Doc()
	if len(doc2.Root.Children) != 1 {
		t.Fatalf("expected one child after reopen, got %d", len(doc2.Root.Children))
	}
	loaded := doc2.Root.Children[0]
	if loaded.Type != "Button" || loaded.Props["text"] != "Mutated" {
		t.Errorf("reopened node mismatch: %+v", loaded)
	}
}

// goFormatPreservesUserHelpers seeds a hand-edited file with
// a helper next to Build(), then a save cycle from garnish must keep the
// helper and any user-added comments/imports intact.
func goFormatPreservesUserHelpers(t *testing.T, s *MainPage) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.glimmer.go")
	original := `package main

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

// Page is the receiver type for this layout.
type Page struct{ *core.BaseWidget }

// PageHelper is the user's own utility — it must survive saves.
func PageHelper() string { return fmt.Sprintf("helper") }

func (page *Page) Build() {
	page.SetLayout(layout.NewVerticalLayout(0))
}
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	d := designerOf(t, s)
	stubFilePicker(d, map[string]string{"Open": path, "Save As": path})
	d.ActiveCanvas().Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	mustRunActionWith(t, s, "file.open", map[string]any{"path": path})
	if !d.ActiveCanvas().OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("OnDrop should accept Label")
	}
	mustRunActionWith(t, s, "file.saveAs", map[string]any{"path": path})
	out, _ := os.ReadFile(path)
	got := string(out)
	if !strings.Contains(got, "PageHelper") {
		t.Errorf("PageHelper was lost:\n%s", got)
	}
	if !strings.Contains(got, "user's own utility") {
		t.Errorf("user comment was lost:\n%s", got)
	}
	if !strings.Contains(got, `"fmt"`) {
		t.Errorf("user fmt import was lost:\n%s", got)
	}
	if !strings.Contains(got, "inputs.NewLabel") {
		t.Errorf("dropped Label is missing from rewritten Build:\n%s", got)
	}
}

// newClearsCanvas exercises the file.new command via the
// command registry — a genuine cross-page path (Designer's file.new
// handler spawns a fresh untitled tab via OpenCanvasTab).
func newClearsCanvas(t *testing.T, s *MainPage) {
	d := designerOf(t, s)
	c := d.ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	if len(c.Doc().Root.Children) != 1 {
		t.Fatalf("setup: expected 1 child, got %d", len(c.Doc().Root.Children))
	}
	mustRunAction(t, s, "file.new")
	newC := d.ActiveCanvas()
	if len(newC.Doc().Root.Children) != 0 {
		t.Fatalf("file.new should give a fresh document, got %d children", len(newC.Doc().Root.Children))
	}
}

// TestMainPage_ModelsTabHostsTraining pins the Training page (the run table
// over the run ticket's Stepper) on the Models destination, with the review
// UI on its own Review destination. Matched by page type, not index, so a
// shell reorder keeps routing to them and a layout edit that drops a tab
// fails loudly.
func TestMainPage_ModelsTabHostsTraining(t *testing.T) {
	mp := unmountAtEnd(t, &MainPage{BaseWidget: core.NewBaseWidget("mainPage")})
	mp.Build()
	shell, ok := core.FindByID(mp, "main-shell").(*inputs.AppShell)
	if !ok || shell == nil {
		t.Fatal("main-shell not found in layout")
	}
	if i := ShellPageIndex(shell, func(w core.Widget) bool {
		_, ok := w.(*Training)
		return ok
	}); i < 0 {
		t.Fatal("Training page missing from main rail")
	}
	if i := ShellPageIndex(shell, func(w core.Widget) bool {
		_, ok := w.(*Models)
		return ok
	}); i < 0 {
		t.Fatal("Review page missing from main rail")
	}
}

// canvasResetRebuildsFromDoc covers the bug where
// Canvas.Reset cleared the live tree but never reconstructed it from the
// loaded document. Drives the issue through file.saveAs + file.open
// because that's how it originally surfaced.
func canvasResetRebuildsFromDoc(t *testing.T, s *MainPage) {
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	tmp := filepath.Join(t.TempDir(), "doc.glimmer.go")

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("seed drop failed")
	}
	mustRunActionWith(t, s, "file.saveAs", map[string]any{"path": tmp})

	emptyShell(s) // as after a restart: no tab has the page
	mustRunActionWith(t, s, "file.open", map[string]any{"path": tmp})
	c2 := designerOf(t, s).ActiveCanvas()
	// 2 nodes: the root and the one Button child.
	if got := c2.NodeCount(); got != 2 {
		t.Errorf("canvas nodes after open: got %d, want 2", got)
	}
	if got := len(c2.BaseWidget.Children()); got != 1 {
		t.Errorf("canvas live children after open: got %d, want 1", got)
	}
}

// The GPU page's link for a training job raises the Training page: the shell
// routes the sfttrainings kind there, and gives no route for kinds it has no
// surface to open by id.
func gpuTrainingJobOpensItsRun(t *testing.T, s *MainPage) {
	gq, tr := shellPageOf[*GpuQueue](s.shell), shellPageOf[*Training](s.shell)
	if gq == nil || tr == nil || s.shell == nil {
		t.Fatal("the shell has no GPU page, Training page or rail")
	}
	open := gq.TicketRoutes["sfttrainings"]
	if open == nil {
		t.Fatal("no route from a training job to its run")
	}
	if gq.TicketRoutes["bugs"] != nil {
		t.Error("a bug route exists though no page opens a bug by id")
	}
	open("r1")
	if p := s.shell.PageAt(s.shell.Active()); p != core.Widget(tr) {
		t.Errorf("active page = %T, want the Training page", p)
	}
}
