package pages

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// designTestRow is a list row as the server returns it.
func designTestRow(id, name, designKind, state string) map[string]any {
	return map[string]any{"id": id, "kind": "designs", "designKind": designKind, "name": name,
		"stateId": "s-" + state, "state": map[string]any{"name": state}, "updatedAt": "2026-11-07"}
}

func openOfflineDesign(t *testing.T, d *Designer, id string, row map[string]any, b designs.Bundle) *cards.DesignTicketPanel {
	t.Helper()
	d.OpenDesignTab(id, row)
	panel := d.ActiveDesign()
	if panel == nil {
		t.Fatal("no active design panel after OpenDesignTab")
	}
	panel.SetBundleForID(func(context.Context, string) (pagedesign.Bundle, bool) { return pagedesign.Bundle{}, false })
	panel.SetDesignBundleFor(func(context.Context, string) (designs.Bundle, bool) { return b, true })
	return panel
}

func runningBundle(id, name string) designs.Bundle {
	return designs.Bundle{TicketID: id, Name: name, Kind: "widget", State: "designing",
		Running: &designs.Running{State: "designing", Step: "round"}}
}

func TestDesigner_LeftTabs(t *testing.T) {
	d := newTestDesigner(t)
	left, _ := core.FindByID(d, "designer-left-tabs").(*inputs.TabView)
	if left == nil {
		t.Fatal("no designer-left-tabs")
	}
	if left.RailLen() != 2 {
		t.Fatalf("left tabs = %d, want 2", left.RailLen())
	}
	labels := []string{left.HeaderButton(0).Text, left.HeaderButton(1).Text}
	if labels[0] != "Files" || labels[1] != "Designs" {
		t.Fatalf("left tab labels = %v, want Files, Designs", labels)
	}
	if left.Active() != 0 {
		t.Fatalf("left tab active = %d, want 0 (Files)", left.Active())
	}
	if core.FindByID(left.Stack().PageAt(0), "file-explorer") == nil {
		t.Fatal("file-explorer is not under the Files tab")
	}
	if core.FindByID(left.Stack().PageAt(1), "designs-list") == nil {
		t.Fatal("designs-list is not under the Designs tab")
	}
	for _, id := range []string{"explorer-title", "designs-chat-sheet", "DesignsSplit", "designs-detail"} {
		if core.FindByID(d, id) != nil {
			t.Fatalf("widget %s still exists in the Designer", id)
		}
	}
}

func TestDesigner_OpenDesignTabDeduplicates(t *testing.T) {
	d := newTestDesigner(t)
	row := designTestRow("w-1", "stat-tile", "widget", "review")
	before := d.canvasTabs.Stack().Count()
	panel := openOfflineDesign(t, d, "w-1", row, designs.Bundle{TicketID: "w-1", Name: "stat-tile", Kind: "widget", State: "review"})
	panel.SetRecordID("w-1")
	testwait.Until(t, 2*time.Second, "design opened", func() bool { panel.Update(); return panel.Opened("w-1") })
	if got := d.canvasTabs.Stack().Count(); got != before+1 {
		t.Fatalf("tabs = %d, want %d after one design tab", got, before+1)
	}
	if d.canvasTabs.HeaderButton(d.canvasTabs.Active()).Text != "stat-tile" {
		t.Fatalf("design tab title = %q, want stat-tile", d.canvasTabs.HeaderButton(d.canvasTabs.Active()).Text)
	}
	if got := d.canvasTabs.HeaderButton(d.canvasTabs.Active()).IconName; got != "widgets" {
		t.Fatalf("design tab icon = %q, want widgets (the widget kind icon)", got)
	}
	if d.ActiveDesign() != panel {
		t.Fatal("ActiveDesign is not the opened panel")
	}
	// Same row again: no new tab, and it selects the existing one.
	d.OpenDesignTab("w-1", row)
	if got := d.canvasTabs.Stack().Count(); got != before+1 {
		t.Fatalf("tabs = %d after re-activating, want %d", got, before+1)
	}
	if d.ActiveDesign() != panel {
		t.Fatal("re-activation did not select the design tab")
	}
	// A file tab clears ActiveDesign.
	d.OpenCanvasTab("")
	if d.ActiveDesign() != nil {
		t.Fatal("ActiveDesign is non-nil on a file tab")
	}
}

func TestDesigner_DesignTabFileCommands(t *testing.T) {
	d := newTestDesigner(t)
	dir := t.TempDir()
	path := seedCanvasFile(t, dir, "a")
	d.OpenCanvasTab(path)
	// Drop the boot untitled tab so SaveAllCanvases only saves the file tab.
	if c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(0)); c != nil && c.Path == "" {
		d.removeCanvasTab(0)
	}
	// Make the file tab dirty.
	c := d.canvas
	if c == nil {
		t.Fatal("no canvas after opening a file")
	}
	c.FireMutate()
	before := d.canvasTabs.Stack().Count()
	openOfflineDesign(t, d, "w-1", designTestRow("w-1", "stat-tile", "widget", "review"), designs.Bundle{})
	if d.ActivePath() != "" || d.ActiveDoc() != nil {
		t.Fatalf("ActivePath/ActiveDoc = %q/%v on a design tab, want empty/nil", d.ActivePath(), d.ActiveDoc())
	}
	var notes []notify.Note
	d.Save(notify.Func(func(n notify.Note) { notes = append(notes, n) }))
	found := false
	for _, n := range notes {
		if n.Text == "Nothing to save." {
			found = true
		}
	}
	if !found {
		t.Fatalf("Save notes = %v, want Nothing to save.", notes)
	}
	saved, failures := d.SaveAllCanvases()
	if saved < 1 || len(failures) != 0 {
		t.Fatalf("SaveAllCanvases = %d saved, %v failures; want at least 1, none", saved, failures)
	}
	if c.IsDirty() {
		t.Fatal("the dirty file tab was not saved")
	}
	d.OpenCanvasTab(path)
	if got := d.canvasTabs.Stack().Count(); got != before+1 {
		t.Fatalf("tabs = %d, want %d (re-open selects the existing file tab)", got, before+1)
	}
	if _, ok := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(d.canvasTabs.Active())); !ok {
		t.Fatal("re-opened file path did not select its canvas tab")
	}
	// Design tab context menu: Close, no Rename.
	d.OpenDesignTab("w-1", designTestRow("w-1", "stat-tile", "widget", "review"))
	d.showCanvasTabMenu(d.canvasTabs.Active(), render.Point{})
	if d.canvasTabMenu == nil {
		t.Fatal("no context menu on a design tab")
	}
	var labels []string
	for _, it := range d.canvasTabMenu.Items {
		labels = append(labels, it.Label)
	}
	if len(labels) != 1 || labels[0] != "Close" {
		t.Fatalf("design tab menu = %v, want [Close]", labels)
	}
}

func sideTabIndex(t *testing.T, d *Designer, label string) int {
	t.Helper()
	tabs := d.sideTabs
	if tabs == nil {
		t.Fatal("no side tabs")
	}
	for i := 0; i < tabs.RailLen(); i++ {
		if tabs.HeaderButton(i).Text == label {
			return i
		}
	}
	t.Fatalf("side tab %q not found", label)
	return -1
}

func TestDesigner_SideTabsFollowDesignTab(t *testing.T) {
	d := newTestDesigner(t)
	inspector := sideTabIndex(t, d, "Inspector")
	d.sideTabs.Select(inspector)
	openOfflineDesign(t, d, "w-1", designTestRow("w-1", "stat-tile", "widget", "review"), designs.Bundle{})
	for _, label := range []string{"Inspector", "Widgets", "Connect", "Variants"} {
		if !d.sideTabs.TabHidden(sideTabIndex(t, d, label)) {
			t.Fatalf("%s not hidden on a design tab", label)
		}
	}
	if d.sideTabs.Active() != sideTabIndex(t, d, "Chat") {
		t.Fatal("Chat not selected when a hidden tab was selected")
	}
	// File tab: all shown again.
	d.OpenCanvasTab("")
	for _, label := range []string{"Inspector", "Widgets", "Connect", "Variants", "Chat"} {
		if d.sideTabs.TabHidden(sideTabIndex(t, d, label)) {
			t.Fatalf("%s hidden on a file tab", label)
		}
	}
	// No tab open: all shown.
	for d.canvasTabs.Stack().Count() > 0 {
		d.removeCanvasTab(d.canvasTabs.Stack().Count() - 1)
	}
	if d.canvasTabs.Stack().Count() != 0 {
		t.Fatal("tabs remain after removing all")
	}
	for _, label := range []string{"Inspector", "Widgets", "Connect", "Variants", "Chat"} {
		if d.sideTabs.TabHidden(sideTabIndex(t, d, label)) {
			t.Fatalf("%s hidden with no tab open", label)
		}
	}
}

func TestDesigner_NewDesignTab(t *testing.T) {
	d := newTestDesigner(t)
	last := d.sideTabs.RailLen() - 1
	if d.sideTabs.HeaderButton(last).Text != "New design" {
		t.Fatalf("last side tab = %q, want New design", d.sideTabs.HeaderButton(last).Text)
	}
	chat, _ := core.FindByID(d, "designs-chat").(*cards.ChatTabsPanel)
	if chat == nil {
		t.Fatal("no designs-chat ChatTabsPanel")
	}
	if got := chat.Profile(); got != "design-intake" {
		t.Fatalf("designs-chat profile = %q, want design-intake", got)
	}
	if !d.sideTabs.TabHidden(last) {
		t.Fatal("New design tab visible at start")
	}
	btn, _ := core.FindByID(d, "designs-open-chat").(*inputs.Button)
	if btn == nil {
		t.Fatal("no designs-open-chat")
	}
	btn.TriggerClick()
	if d.sideTabs.TabHidden(last) || d.sideTabs.Active() != last {
		t.Fatal("New design tab not shown and selected after pressing designs-open-chat")
	}
	btn.TriggerClick()
	if d.sideTabs.TabHidden(last) || d.sideTabs.Active() != last {
		t.Fatal("New design tab not kept shown and selected on a second press")
	}
}

func TestDesigner_OpenInCanvasFromDesignTab(t *testing.T) {
	d := newTestDesigner(t)
	dir := t.TempDir()
	path := seedCanvasFile(t, dir, "approved")
	d.OpenDesignTab("p-1", designTestRow("p-1", "settings", "page", "review"))
	panel := d.ActiveDesign()
	view := panel.Page()
	view.SetTicket("p-1", "review", pagedesign.Bundle{Ticket: "p-1", Alts: []pagedesign.Alternative{{ID: "alt1"}}})
	// Fake client approves and writes the path.
	view.SetClient(designApproveClient{path: path})
	if err := view.Approve(); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, 2*time.Second, "written path", func() bool { view.Update(); return view.WrittenPath() == path })
	before := d.canvasTabs.Stack().Count()
	view.OpenInCanvas()
	if got := d.canvasTabs.Stack().Count(); got != before+1 {
		t.Fatalf("tabs = %d, want %d after OpenInCanvas", got, before+1)
	}
	if _, ok := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(d.canvasTabs.Active())); !ok {
		t.Fatal("OpenInCanvas did not open a file tab")
	}
	if strings.Contains(view.Status(), "no canvas host") {
		t.Fatal("view status says no canvas host")
	}
}

type designApproveClient struct{ path string }

func (c designApproveClient) Bundle(context.Context, string, int) (pagedesign.Bundle, error) {
	return pagedesign.Bundle{}, nil
}
func (c designApproveClient) UpdateBrief(context.Context, string, pagedesign.Brief) (pagedesign.Bundle, error) {
	return pagedesign.Bundle{}, nil
}
func (c designApproveClient) Revise(context.Context, string, pagedesign.Feedback) (pagedesign.Bundle, error) {
	return pagedesign.Bundle{}, nil
}
func (c designApproveClient) Approve(context.Context, string, string) (pagedesign.ApproveResult, error) {
	return pagedesign.ApproveResult{Path: c.path}, nil
}

type countingDesignClient struct {
	mu sync.Mutex
	// counts is guarded by mu: Bundle runs on the goroutine Refresh
	// starts, the test reads on its own goroutine.
	counts map[string]int
	b      designs.Bundle
}

func (c *countingDesignClient) Bundle(_ context.Context, id string) (designs.Bundle, error) {
	c.mu.Lock()
	c.counts[id]++
	c.mu.Unlock()
	return c.b, nil
}

// calls reports how many times Bundle was called for id.
func (c *countingDesignClient) calls(id string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[id]
}
func (c *countingDesignClient) Revise(context.Context, string, string, string) (string, error) {
	return "", nil
}
func (c *countingDesignClient) Approve(context.Context, string) (string, error) { return "", nil }
func (c *countingDesignClient) SaveBrief(context.Context, string, string) error { return nil }

func TestDesigner_PollOnlyActiveDesignTab(t *testing.T) {
	d := newTestDesigner(t)
	a := openOfflineDesign(t, d, "a-1", designTestRow("a-1", "alpha", "widget", "designing"), runningBundle("a-1", "alpha"))
	b := openOfflineDesign(t, d, "b-1", designTestRow("b-1", "beta", "widget", "designing"), runningBundle("b-1", "beta"))
	ca := &countingDesignClient{counts: map[string]int{}, b: runningBundle("a-1", "alpha")}
	cb := &countingDesignClient{counts: map[string]int{}, b: runningBundle("b-1", "beta")}
	a.Board().SetClient(ca)
	b.Board().SetClient(cb)
	// Land the initial boards (both running) so RefreshRunning can fire.
	for _, p := range []*cards.DesignTicketPanel{a, b} {
		id := ""
		if p == a {
			id = "a-1"
		} else {
			id = "b-1"
		}
		p.SetRecordID(id)
		testwait.Until(t, 2*time.Second, "board running", func() bool {
			p.Update()
			return p.Board().Running() && p.Board().Base().IsVisible()
		})
	}
	d.OpenDesignTab("b-1", designTestRow("b-1", "beta", "widget", "designing"))
	if d.ActiveDesign() != b {
		t.Fatal("b is not the active design")
	}
	d.lastDesignPoll = time.Now().Add(-10 * time.Second)
	d.pumpDesignTabs()
	testwait.Until(t, 2*time.Second, "active tab refreshed", func() bool {
		d.pumpDesignTabs()
		return cb.calls("b-1") > 0
	})
	if ca.calls("a-1") != 0 {
		t.Fatalf("inactive tab refreshed %d times, want 0", ca.calls("a-1"))
	}
	if !b.Board().Running() {
		t.Fatal("active board no longer running after the refresh landed")
	}
	// Both panels' queued results land: the poll pumps every open design
	// tab, so a bundle the inactive panel fetched off the UI thread still
	// reaches its board even though it was not polled.
	bundleA := runningBundle("a-1", "alpha")
	a.Board().SetClient(&countingDesignClient{counts: map[string]int{}, b: bundleA})
	a.Board().SetBundle("a-1", bundleA)
	b.Board().SetClient(&countingDesignClient{counts: map[string]int{}, b: runningBundle("b-1", "beta")})
	b.Board().SetBundle("b-1", runningBundle("b-1", "beta"))
	for _, p := range []*cards.DesignTicketPanel{a, b} {
		id := ""
		if p == a {
			id = "a-1"
		} else {
			id = "b-1"
		}
		p.SetRecordID(id)
		testwait.Until(t, 2*time.Second, "queued results land on both panels", func() bool {
			d.pumpDesignTabs()
			return p.Opened(id) && p.Board().Base().IsVisible() && p.Board().Ticket().TicketID == id
		})
	}
}

// A list reload keeps the open design: the tree follows its source without
// a Designer rebuild, and the active design tab keeps showing its design.
func TestDesigner_DesignListReloadKeepsOpenDesign(t *testing.T) {
	d := newTestDesigner(t)
	panel := openOfflineDesign(t, d, "w-1", designTestRow("w-1", "stat-tile", "widget", "review"), designs.Bundle{})
	panel.SetRecordID("w-1")
	testwait.Until(t, 2*time.Second, "design opened", func() bool {
		d.pumpDesignTabs()
		return panel.Opened("w-1")
	})
	left, _ := core.FindByID(d, "designer-left-tabs").(*inputs.TabView)
	list := core.FindByID(left.Stack().PageAt(1), "designs-list")
	if list == nil {
		t.Fatal("designs-list is not under the Designs tab")
	}
	tree, _ := core.FindByID(list, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree in the Designer")
	}
	src := &inputs.SliceSource[inputs.Row]{
		Items: []inputs.Row{
			{Key: "w-1", Label: "widget",
				Texts:  []string{"widget", "stat-tile", "review"},
				Record: designTestRow("w-1", "stat-tile", "widget", "review")},
		},
		Key: func(r inputs.Row) inputs.RowKey { return r.Key },
		Row: func(r inputs.Row) inputs.Row { return r },
	}
	tree.SetSource(src)
	tree.Update()
	src.Append(inputs.Row{Key: "c-1", Label: "card",
		Texts:  []string{"card", "invoice-card", "designing"},
		Record: designTestRow("c-1", "invoice-card", "card", "designing")})
	src.Reload()
	tree.Update()
	found := false
	for _, n := range tree.VisibleNodes() {
		if n.Record != nil && n.Texts[1] == "invoice-card" {
			found = true
		}
	}
	if !found {
		t.Fatal("the row the source published never reached the tree")
	}
	if d.ActiveDesign() != panel {
		t.Fatal("a list reload changed the active design tab")
	}
	d.pumpDesignTabs()
	if !panel.Opened("w-1") {
		t.Fatal("the open design w-1 no longer shows after a list reload")
	}
}
