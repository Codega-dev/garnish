package pages

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func boardPNGBytes(c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 480, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 480; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func widgetDesignBundle(id string) designs.Bundle {
	return designs.Bundle{
		TicketID: id, Name: "stat-tile", Kind: "widget", Repo: "glimmer", State: "review",
		CanvasURL:   "https://canvas.example/stat-tile",
		Description: "A stat tile with a value, a label and a delta.",
		Boards: []designs.Board{
			{ID: "tile-light", Title: "Light", W: 480, H: 300, PNG: boardPNGBytes(color.RGBA{214, 226, 250, 255})},
			{ID: "tile-dark", Title: "Dark", W: 480, H: 300, PNG: boardPNGBytes(color.RGBA{34, 42, 70, 255})},
		},
		Questions: []string{"Should the delta be colored?"},
		Decisions: []string{"The delta uses the Success and Error tones"},
		Gaps:      []string{"The catalog has no sparkline widget"},
	}
}

// offlineDesigns builds a Designs page whose panel loaders answer from
// memory: nothing reaches the network.
func offlineDesigns(t *testing.T, b designs.Bundle) *Designs {
	t.Helper()
	theme.SetTheme(themes.Light())
	page := unmountAtEnd(t, NewDesigns())
	page.Panel().BundleForID = func(context.Context, string) (pagedesign.Bundle, bool) { return pagedesign.Bundle{}, false }
	page.Panel().DesignBundleFor = func(context.Context, string) (designs.Bundle, bool) { return b, true }
	return page
}

// designRecord is a list row as the server returns it: kind is the ticket
// kind ("designs"), designKind is the design's own kind.
func designRecord(id, name, designKind, state string) map[string]any {
	return map[string]any{"id": id, "kind": "designs", "designKind": designKind, "name": name,
		"stateId": "s-" + state, "state": map[string]any{"name": state}, "updatedAt": "2026-11-07"}
}

func withExecutor(rec map[string]any, executor string) map[string]any {
	rec["executor"] = executor
	return rec
}

// A page-kind design run by Claude Design (no executor) opens the board
// view through mci.design.bundle and never asks the page model.
func TestDesigns_PageKindClaudeDesignOpensBoards(t *testing.T) {
	page := offlineDesigns(t, widgetDesignBundle("cd-1"))
	var mu sync.Mutex
	pageAsked := 0
	page.Panel().BundleForID = func(context.Context, string) (pagedesign.Bundle, bool) {
		mu.Lock()
		defer mu.Unlock()
		pageAsked++
		return pagedesign.Bundle{}, false // mci.page.bundle refuses a non-pagemodel design
	}
	page.Panel().DesignBundleFor = func(_ context.Context, id string) (designs.Bundle, bool) {
		return widgetDesignBundle(id), true
	}
	page.selectDesignRow(inputs.RowActivated{Key: "cd-1", Node: &inputs.TreeNode{Record: withExecutor(designRecord("cd-1", "canvas", "page", "review"), "")}})
	waitUntil(t, func() bool { page.drain(); return page.Panel().Board().Base().IsVisible() })
	mu.Lock()
	defer mu.Unlock()
	if pageAsked != 0 {
		t.Fatalf("a page-kind Claude Design row asked the page model %d times", pageAsked)
	}
}

// The list's Kind column and kind filter, and the row routing, read
// designKind; kind is always "designs" on a typed designs row.
func TestDesigns_ReadsDesignKindNotKind(t *testing.T) {
	ds := DesignsTreeDataset
	hasDesignKind := false
	for _, c := range ds.Columns {
		if c.Field == "kind" {
			t.Fatal("a Designs column reads kind, which is always \"designs\"")
		}
		hasDesignKind = hasDesignKind || c.Field == "designKind"
	}
	if !hasDesignKind {
		t.Fatal("no Designs column reads designKind")
	}
	for _, c := range ds.Columns {
		if c.Field != "designKind" {
			continue
		}
		if c.FilterSource == nil || c.FilterSource.Kind != "enum" {
			t.Fatalf("designKind column needs an enum filter source, got %+v", c.FilterSource)
		}
		want := []string{"page", "widget", "card"}
		if len(c.FilterSource.EnumValues) != len(want) {
			t.Fatalf("designKind enum values = %v, want %v", c.FilterSource.EnumValues, want)
		}
		for i := range want {
			if c.FilterSource.EnumValues[i] != want[i] {
				t.Fatalf("designKind enum values = %v, want %v", c.FilterSource.EnumValues, want)
			}
		}
	}
	hasUpdated := false
	for _, c := range ds.Columns {
		if c.Field == "createdAt" {
			t.Fatal("the Updated column binds createdAt, the creation time")
		}
		hasUpdated = hasUpdated || c.Field == "updatedAt"
	}
	if !hasUpdated {
		t.Fatal("no Designs column reads updatedAt; the Tickets anchor's @timestamps give every ticket type one")
	}
	var mu sync.Mutex
	var pageAsked, boardAsked []string
	page := offlineDesigns(t, widgetDesignBundle("w-1"))
	page.Panel().BundleForID = func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		mu.Lock()
		defer mu.Unlock()
		pageAsked = append(pageAsked, id)
		return pagedesign.Bundle{}, true
	}
	page.Panel().DesignBundleFor = func(_ context.Context, id string) (designs.Bundle, bool) {
		mu.Lock()
		defer mu.Unlock()
		boardAsked = append(boardAsked, id)
		return widgetDesignBundle(id), true
	}
	counts := func() (int, int) { mu.Lock(); defer mu.Unlock(); return len(pageAsked), len(boardAsked) }
	page.selectDesignRow(inputs.RowActivated{Key: "w-1", Node: &inputs.TreeNode{Record: designRecord("w-1", "stat-tile", "widget", "review")}})
	waitUntil(t, func() bool { page.drain(); return page.Panel().Board().Base().IsVisible() })
	if p, _ := counts(); p != 0 {
		t.Fatalf("a widget design went down the page path: %v", pageAsked)
	}
	page.selectDesignRow(inputs.RowActivated{Key: "p-1", Node: &inputs.TreeNode{Record: withExecutor(designRecord("p-1", "settings", "page", "handoff"), "pagemodel")}})
	waitUntil(t, func() bool { page.drain(); p, _ := counts(); return p == 1 })
	mu.Lock()
	defer mu.Unlock()
	if pageAsked[0] != "p-1" {
		t.Fatalf("page bundle asked for %v", pageAsked)
	}
	if len(boardAsked) != 1 {
		t.Fatalf("a page design was fetched as boards: %v", boardAsked)
	}
}

// The panel's fetch goroutines only load; the widget changes land on the UI
// thread. The test goroutine is the UI thread: it pumps drain and reads the
// state the goroutines used to write, so `go test -race` catches a
// goroutine that still changes a widget.
func TestDesigns_LoadsLandOnUIThread(t *testing.T) {
	page := offlineDesigns(t, widgetDesignBundle("w-1"))
	page.Panel().BundleForID = func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		if id == "w-1" {
			return pagedesign.Bundle{}, false
		}
		return pagedesign.Bundle{Ticket: id, Alts: []pagedesign.Alternative{{ID: "alt1"}}}, true
	}
	page.OpenDesign("w-1")
	waitUntil(t, func() bool {
		page.drain()
		_ = page.Panel().Board().Running()
		return page.Panel().Board().TicketID() == "w-1" && page.Panel().Board().Base().IsVisible()
	})
	page.OpenDesign("p-1")
	waitUntil(t, func() bool {
		page.drain()
		_ = page.Panel().Board().BoardCount()
		return page.Panel().Page().TicketID() == "p-1" && page.Panel().Page().Base().IsVisible()
	})
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 400 && !cond(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if !cond() {
		t.Fatal("condition never held")
	}
}

// No New design form remains: no widget id on the page starts with
// designs-new. Designs are created from chat now.
func TestDesigns_HasNoNewDesignForm(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})
	var bad []string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if strings.HasPrefix(w.ID(), "designs-new") {
			bad = append(bad, w.ID())
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(page)
	if len(bad) > 0 {
		t.Fatalf("New design form widgets remain: %v", bad)
	}
}

// The header row holds the title and the New design button: the Outlined
// button with the comment start icon that opens the chat sheet.
func TestDesigns_HeaderRow(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})
	title, _ := core.FindByID(page, "designs-title").(*inputs.Label)
	if title == nil {
		t.Fatal("no designs-title")
	}
	if title.Text != "Designs" {
		t.Fatalf("title = %q, want Designs", title.Text)
	}
	if title.Typography != theme.UITextStyleHeadline {
		t.Fatal("the Designs title is not Headline typography (the page-title role)")
	}
	btn, _ := core.FindByID(page, "designs-open-chat").(*inputs.Button)
	if btn == nil {
		t.Fatal("no designs-open-chat")
	}
	if btn.Label.Text != "New design" {
		t.Fatalf("button label = %q, want New design", btn.Label.Text)
	}
	if btn.IconName != "comment" {
		t.Fatalf("button start icon = %q, want comment", btn.IconName)
	}
}

// The chat sheet sits beside the list and the design in a zero-gap row:
// closed by default the splitter takes the full width; opening the sheet
// narrows the splitter by the drawer's size with the drawer at the right
// edge; closing restores the full width.
func TestDesigns_ChatSheetToggleLayout(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	page := offlineDesigns(t, designs.Bundle{})
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	tree.SetSource(nil)
	split, _ := core.FindByID(page, "DesignsSplit").(*inputs.Splitter)
	body := core.FindByID(page, "designs-body")
	drawer, _ := core.FindByID(page, "designs-chat-sheet").(*inputs.Drawer)
	btn, _ := core.FindByID(page, "designs-open-chat").(*inputs.Button)
	if split == nil || body == nil || drawer == nil || btn == nil {
		t.Fatal("header, splitter row or chat sheet missing")
	}
	if drawer.Anchor != inputs.DrawerRight {
		t.Fatalf("chat sheet anchor = %v, want right", drawer.Anchor)
	}
	if drawer.Variant() != inputs.DrawerPersistent {
		t.Fatalf("chat sheet variant = %v, want Persistent", drawer.Variant())
	}
	if drawer.Size != 420 {
		t.Fatalf("chat sheet size = %d, want 420", drawer.Size)
	}
	if drawer.Open {
		t.Fatal("the chat sheet is open by default")
	}
	const w, h = 1400, 900
	pass := func() {
		page.Measure(render.Constraints{MaxW: w, MaxH: h})
		page.Layout(render.Rect{W: w, H: h})
	}
	pass()
	if got := split.Bounds().W; got != body.Bounds().W {
		t.Fatalf("closed: splitter width %d, want the full row width %d", got, body.Bounds().W)
	}
	left := core.FindByID(page, "DesignsLeft")
	detail := core.FindByID(page, "designs-detail")
	listW, designW := left.Bounds().W, detail.Bounds().W
	btn.TriggerClick()
	if !drawer.Open {
		t.Fatal("New design did not open the chat sheet")
	}
	pass()
	if got := left.Bounds().W; got != listW {
		t.Fatalf("open: list width %d, want it unchanged at %d", got, listW)
	}
	if got := designW - detail.Bounds().W; got != 420 {
		t.Fatalf("open: the design pane gave up %d, want 420", got)
	}
	if got := drawer.Bounds().W; got != 420 {
		t.Fatalf("open: drawer width %d, want 420", got)
	}
	narrow := split.Bounds().W
	if body.Bounds().W-narrow != 420 {
		t.Fatalf("open: splitter width %d, want the full row width %d less 420", narrow, body.Bounds().W)
	}
	right := body.Bounds().X + body.Bounds().W
	if got := drawer.Bounds().X + drawer.Bounds().W; got != right {
		t.Fatalf("open: drawer right edge %d, want the row's right edge %d", got, right)
	}
	if got := split.Bounds().X + narrow + drawer.Bounds().W; got != right {
		t.Fatalf("open: splitter plus drawer width %d, want the row's right edge %d", got, right)
	}
	btn.TriggerClick()
	if drawer.Open {
		t.Fatal("New design did not close the chat sheet")
	}
	pass()
	if got := split.Bounds().W; got != body.Bounds().W {
		t.Fatalf("reclosed: splitter width %d, want the full row width %d", got, body.Bounds().W)
	}
}

// The sheet's only child is the chat, starting unbound: its first message
// opens a session. It is a design-intake chat (the DesignIntake variant in
// designs.glimmer.go), the ordinary chat until the plugin lists the strong
// tier.
func TestDesigns_ChatSheetChildIsTicketChatPanel(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})
	drawer, _ := core.FindByID(page, "designs-chat-sheet").(*inputs.Drawer)
	if drawer == nil {
		t.Fatal("no designs-chat-sheet")
	}
	if len(drawer.Children()) != 1 {
		t.Fatalf("chat sheet has %d children, want exactly the chat panel", len(drawer.Children()))
	}
	chat, _ := core.FindByID(page, "designs-chat").(*cards.ChatTabsPanel)
	if chat == nil {
		t.Fatalf("designs-chat = %T, want *cards.ChatTabsPanel", core.FindByID(page, "designs-chat"))
	}
	if got := chat.Profile(); got != "design-intake" {
		t.Fatalf("sheet chat profile = %q, want design-intake", got)
	}
	// The tab strip starts empty until the shell's boot calls Start; with a
	// test store the restore is synchronous and leaves one unkeyed tab.
	chat.SetSessionStore(chatTabFakeStore{})
	chat.Start()
	chat.Update()
	panels := chat.Panels()
	if len(panels) != 1 {
		t.Fatalf("sheet chat panels = %d, want 1", len(panels))
	}
	if panels[0].TicketID() != "" {
		t.Fatalf("sheet chat bound to %q, want unbound", panels[0].TicketID())
	}
	if got := panels[0].Chat().Placeholder(); got != "Ask about the project…" {
		t.Fatalf("sheet chat placeholder before any reply = %q, want the ordinary one", got)
	}
}

// TestDesignsChatIsTabbed proves the Designs page's chat sheet hosts a
// ChatTabsPanel with the DesignIntake variant applied: the profile names
// the chat every tab runs under, and the drawer holds exactly the panel.
func TestDesignsChatIsTabbed(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})
	chat, ok := core.FindByID(page, "designs-chat").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("designs-chat = %T, want *cards.ChatTabsPanel", core.FindByID(page, "designs-chat"))
	}
	if got := chat.Profile(); got != chatprofiles.DesignIntake {
		t.Fatalf("designs-chat profile = %q, want design-intake", got)
	}
	drawer, _ := core.FindByID(page, "designs-chat-sheet").(*inputs.Drawer)
	if drawer == nil {
		t.Fatal("no designs-chat-sheet")
	}
	if len(drawer.Children()) != 1 {
		t.Fatalf("chat sheet has %d children, want exactly the chat panel", len(drawer.Children()))
	}
	if drawer.Children()[0] != core.Widget(chat) {
		t.Error("chat sheet holds a different widget than designs-chat")
	}
	chat.SetSessionStore(chatTabFakeStore{})
	chat.Start()
	chat.Update()
	panels := chat.Panels()
	if len(panels) != 1 {
		t.Fatalf("designs-chat panels = %d, want 1", len(panels))
	}
	if got := panels[0].Profile(); got != chatprofiles.DesignIntake {
		t.Errorf("tab panel profile = %q, want design-intake", got)
	}
}

// The Kind column carries the three value icons, and a laid-out row of each
// kind gets its icon cell.
func TestDesigns_KindColumnValueIcons(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	page := offlineDesigns(t, designs.Bundle{})
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	kind := -1
	for i, c := range tree.Columns() {
		if c.Title == "Kind" {
			kind = i
		}
	}
	if kind != 0 {
		t.Fatalf("Kind column at %d, want 0", kind)
	}
	if !tree.Columns()[kind].HideTitle {
		t.Fatal("Kind column shows a header")
	}
	var order []string
	for _, c := range tree.Columns() {
		order = append(order, c.Title)
	}
	if strings.Join(order, ",") != "Kind,Name,State,Updated" {
		t.Fatalf("column order = %v", order)
	}
	filterable := false
	for _, c := range tree.FilterableColumns() {
		if c.Title == "Kind" {
			filterable = true
		}
	}
	if !filterable {
		t.Fatal("Kind is not in FilterableColumns")
	}
	want := []inputs.ValueIcon{
		{Value: "page", Icon: "description", Color: theme.ColorValue{Token: "Primary"}},
		{Value: "widget", Icon: "widgets", Color: theme.ColorValue{Token: "Primary"}},
		{Value: "card", Icon: "label", Color: theme.ColorValue{Token: "Primary"}},
	}
	got := tree.Columns()[kind].ValueIcons
	if len(got) != len(want) {
		t.Fatalf("Kind value icons = %+v, want page/widget/card", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Kind value icons = %+v, want %+v", got, want)
		}
	}
	tree.SetSource(nil)
	row := func(id, designKind string) *inputs.TreeNode {
		return &inputs.TreeNode{Label: designKind,
			Texts:  []string{designKind, id, "review", "2026-11-07"},
			Record: designRecord(id, id, designKind, "review")}
	}
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		row("p-1", "page"), row("w-1", "widget"), row("c-1", "card")}})
	const w, h = 1400, 900
	tree.Measure(render.Constraints{MaxW: w, MaxH: h})
	tree.Layout(render.Rect{W: w, H: h})
	icons := map[string]bool{}
	var walk func(cw core.Widget)
	walk = func(cw core.Widget) {
		if lbl, ok := cw.(*inputs.Label); ok && lbl.IconName != "" {
			icons[lbl.IconName] = true
		}
		for _, ch := range cw.Children() {
			walk(ch)
		}
	}
	walk(tree)
	for _, e := range want {
		if !icons[e.Icon] {
			t.Fatalf("no %q icon cell under the tree, have %v", e.Icon, icons)
		}
		if theme.Active().Icons.Get(e.Icon, theme.Active().Tokens.Space(theme.IconUnitSm)) == nil {
			t.Fatalf("icon %q does not resolve in the active theme", e.Icon)
		}
	}
}

// The list follows its source on its own: a row added to the source
// appears after a reload event, with the selected design and the open
// panel unchanged. The page never reloads the tree on its own account.
func TestDesigns_ListFollowsSourceWithoutPageReload(t *testing.T) {
	page := offlineDesigns(t, widgetDesignBundle("w-1"))
	page.OpenDesign("w-1")
	waitUntil(t, func() bool {
		page.drain()
		return page.Panel().Board().Base().IsVisible() && page.Panel().Board().BoardCount() == 2
	})
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	src := &inputs.SliceSource[inputs.Row]{
		Items: []inputs.Row{
			{Key: "w-1", Label: "widget",
				Texts:  []string{"widget", "stat-tile", "review", "2026-11-07"},
				Record: designRecord("w-1", "stat-tile", "widget", "review")},
		},
		Key: func(r inputs.Row) inputs.RowKey { return r.Key },
		Row: func(r inputs.Row) inputs.Row { return r },
	}
	tree.SetSource(src)
	tree.Update()
	src.Append(inputs.Row{Key: "c-1", Label: "card",
		Texts:  []string{"card", "invoice-card", "designing", "2026-11-07"},
		Record: designRecord("c-1", "invoice-card", "card", "designing")})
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
	if page.SelectedID() != "w-1" {
		t.Fatalf("selected = %q, want the open design w-1 still selected", page.SelectedID())
	}
	if page.Panel().Board().TicketID() != "w-1" {
		t.Fatalf("panel shows %q, want the open design w-1 still shown", page.Panel().Board().TicketID())
	}
}

// The page goes idle with the sheet closed, and goes idle again after the
// sheet is opened and the slide has finished.
func TestDesigns_SheetOpensAndGoesIdle(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	in := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(in)
	t.Cleanup(func() { dispatch.SetInputSource(prevIn) })
	page := offlineDesigns(t, designs.Bundle{})
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	tree.SetSource(nil)
	mw := newTestWindow(t, page)
	t.Cleanup(mw.Close)
	const w, h = 1400, 900
	mw.MeasureAndLayout(w, h)
	frame := func() bool {
		gen := core.FrameGeneration()
		mw.LayoutIfChanged(w, h)
		mw.UpdateRoot()
		in.NextFrame()
		return core.FrameGeneration() != gen
	}
	settle := func() bool {
		quiet := 0
		for n := 0; n < 240 && quiet < 5; n++ {
			if frame() {
				quiet = 0
			} else {
				quiet++
			}
		}
		return quiet >= 5
	}
	if !settle() {
		t.Fatal("the Designs page never went idle with the sheet closed")
	}
	btn, _ := core.FindByID(page, "designs-open-chat").(*inputs.Button)
	if btn == nil {
		t.Fatal("no designs-open-chat")
	}
	btn.TriggerClick()
	if !settle() {
		t.Fatal("the Designs page never went idle after the sheet opened")
	}
}

// The segmented kind buttons are gone: the list filters through the
// Tree's own filter bar.
func TestDesigns_HasNoKindSegments(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})
	if w := core.FindByID(page, "DesignsKind"); w != nil {
		t.Fatalf("DesignsKind still exists: %T", w)
	}
}

// The Designs tree shows glimmer's own filter bar, and the Kind column's
// filter offers exactly Page, Widget and Card.
func TestDesigns_KindFilterOptions(t *testing.T) {
	page := offlineDesigns(t, designs.Bundle{})
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	if !tree.FilterEnabled() {
		t.Fatal("the Designs tree does not report filtering enabled")
	}
	opts := tree.ColumnFilterOptions(0)
	if len(opts) != 3 {
		t.Fatalf("Kind filter options = %v, want exactly page, widget, card", opts)
	}
	for i, want := range []string{"page", "widget", "card"} {
		if opts[i].Value != want || opts[i].Label != want {
			t.Fatalf("Kind filter options = %v, want exactly page, widget, card", opts)
		}
	}
}

// Outside the designer the tree still has its saved-filter store installed.
func TestDesigns_SavedFilterStoreInstalled(t *testing.T) {
	seedTestSettings(t, appsettings.Settings{ServerURL: "http://example.com/query", APIKey: "test-token"})
	page := offlineDesigns(t, designs.Bundle{})
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	if !tree.HasSavedFilterStore() {
		t.Fatal("the Designs tree lost its saved-filter store")
	}
}

// An "is Page" filter on the Kind column reaches the bound source as a
// designKind equality with the enum literal, so the server pages the
// matches instead of the Tree filtering the loaded rows.
func TestDesigns_KindFilterReachesServer(t *testing.T) {
	op := func(name, typ, kind string) string {
		return fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":%q}}`, name, typ, kind)
	}
	textOps := strings.Join([]string{op("_eq", "String", "SCALAR"), op("_ilike", "String", "SCALAR"), op("_is_null", "Boolean", "SCALAR")}, ",")
	enumOps := strings.Join([]string{op("_eq", "designs_designKindEnum", "ENUM"), op("_in", "", "LIST"), op("_is_null", "Boolean", "SCALAR")}, ",")
	col := func(name, filterType, ops string) string {
		return fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":"INPUT_OBJECT","inputFields":[%s]}}`, name, filterType, ops)
	}
	types := fmt.Sprintf(`{"data":{"f":{"inputFields":[%s,%s,{"name":"_and","type":{"name":null,"kind":"LIST","inputFields":null}}]},"o":{"inputFields":[]}}}`,
		col("name", "TextFilter", textOps), col("designKind", "DesignsDesignKindEnumFilter", enumOps))
	root := `{"data":{"__schema":{"queryType":{"fields":[{"name":"designs","args":[` +
		`{"name":"filter","type":{"name":"DesignsFilter","kind":"INPUT_OBJECT","ofType":null}},` +
		`{"name":"orderBy","type":{"name":null,"kind":"LIST","ofType":null}}]}]}}}}`
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		switch {
		case strings.Contains(req.Query, "__schema"):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(root))
			return
		case strings.Contains(req.Query, "__type"):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(types))
			return
		}
		mu.Lock()
		seen = append(seen, req.Query)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"designs":[]}}`))
	}))
	t.Cleanup(srv.Close)

	page := offlineDesigns(t, widgetDesignBundle("w-1"))
	tree, _ := core.FindByID(page, "designs-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no designs-tree")
	}
	src := gqlsource.NewFromDataset(srv.URL, "test", DesignsTreeDataset, gqlsource.FieldsFromColumns(tree.Columns(), DesignsTreeDataset.Fields()))
	probe := predicate.Node{Op: predicate.OpEq, Ref: "Kind", Val: "x"}
	deadline := time.Now().Add(3 * time.Second)
	for !src.SupportsRule(0, probe) {
		if time.Now().After(deadline) {
			t.Fatal("introspection never landed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	tree.SetSource(src)
	src.Activate()
	tree.SetColumnFilter(0, inputs.ColumnFilter{Op: inputs.FilterEquals, Value: "page"})
	deadline = time.Now().Add(3 * time.Second)
	for {
		tree.Update()
		mu.Lock()
		queries := append([]string(nil), seen...)
		mu.Unlock()
		for _, q := range queries {
			if strings.Contains(q, "designKind") && strings.Contains(q, "page") {
				if strings.Contains(strings.ToLower(q), "round") {
					t.Fatalf("the query asks the server for round: %s", q)
				}
				if !strings.Contains(q, "designKind: {_eq: page}") {
					t.Fatalf("query carries designKind but not as an enum equality: %s", q)
				}
				if !tree.PushdownStatus(1) {
					t.Fatal("the Kind rule did not push down; the Tree would filter only loaded rows")
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no page query carried a designKind PAGE equality; queries: %v", queries)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestDesigns_SitsAfterDesignerOnTheRail(t *testing.T) {
	shell := bootedShell(t)
	if _, ok := shell.shell.PageAt(0).(*Designer); !ok {
		t.Fatalf("page 0 = %T", shell.shell.PageAt(0))
	}
	if _, ok := shell.shell.PageAt(1).(*Designs); !ok {
		t.Fatalf("page 1 = %T, want Designs right after Designer", shell.shell.PageAt(1))
	}
}

var updateDesignsGoldens = flag.Bool("update-designs", false, "rewrite the Designs page golden PNGs")

func pagesPNGDiff(got, want []byte) (int, error) {
	a, err := png.Decode(bytes.NewReader(got))
	if err != nil {
		return 0, err
	}
	b, err := png.Decode(bytes.NewReader(want))
	if err != nil {
		return 0, err
	}
	if a.Bounds() != b.Bounds() {
		return 0, fmt.Errorf("size %v, golden %v", a.Bounds(), b.Bounds())
	}
	abs := func(x, y uint32) uint32 {
		if x > y {
			return x - y
		}
		return y - x
	}
	const tol = 4 * 257
	n := 0
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			if abs(r1, r2) > tol || abs(g1, g2) > tol || abs(b1, b2) > tol || abs(a1, a2) > tol {
				n++
			}
		}
	}
	return n, nil
}

func renderDesignsPage(t *testing.T, dark bool) []byte {
	t.Helper()
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	if dark {
		theme.SetTheme(themes.Dark())
	} else {
		theme.SetTheme(themes.Light())
	}
	page := offlineDesigns(t, widgetDesignBundle("w-1"))
	if dark {
		theme.SetTheme(themes.Dark())
	}
	tree := core.FindByID(page, "designs-tree").(*inputs.Tree)
	tree.SetSource(nil)
	row := func(id, name, designKind, state string) *inputs.TreeNode {
		return &inputs.TreeNode{Label: designKind,
			Texts:  []string{designKind, name, state, "2026-11-07"},
			Record: designRecord(id, name, designKind, state)}
	}
	sel := row("w-1", "stat-tile", "widget", "review")
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		sel, row("c-1", "invoice-card", "card", "designing"), row("p-1", "settings", "page", "handoff")}})
	tree.Select(sel)
	page.OpenDesign("w-1")
	waitUntil(t, func() bool {
		page.drain()
		return page.Panel().Board().Base().IsVisible() && page.Panel().Board().BoardCount() == 2
	})

	const w, h = 1400, 1500
	page.Measure(render.Constraints{MaxW: w, MaxH: h})
	page.Layout(render.Rect{W: w, H: h})
	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.SurfaceDim)
	page.Draw(surf)
	var buf bytes.Buffer
	if err := png.Encode(&buf, surf.Image()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The Designs page with a widget design in review, headless on the CPU
// rasteriser in both themes: the header with New design, the list with the
// Tree's own filter bar and kind icons, the board view with its board tabs,
// overlay, annotation panel, notes and actions, and the closed chat sheet.
func TestDesignsPage_Goldens(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "designs_page_light.png"
		if dark {
			name = "designs_page_dark.png"
		}
		got := renderDesignsPage(t, dark)
		path := filepath.Join("testdata", name)
		if *updateDesignsGoldens {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s missing — re-run with -update-designs", path)
		}
		n, err := pagesPNGDiff(got, want)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if n > 32 {
			t.Fatalf("%s changed: %d pixels differ by more than 4/255 (allowed 32) — re-run with -update-designs after reviewing", path, n)
		}
	}
}

// Selecting a row opens its design from the Record; the row's Label (now
// the kind) is never read for the name.
func TestDesigns_SelectRowIgnoresLabel(t *testing.T) {
	page := offlineDesigns(t, widgetDesignBundle("w-1"))
	page.selectDesignRow(inputs.RowActivated{Key: "w-1", Node: &inputs.TreeNode{
		Label:  "widget",
		Texts:  []string{"widget", "stat-tile", "review", "2026-11-07"},
		Record: designRecord("w-1", "stat-tile", "widget", "review")}})
	if page.SelectedID() != "w-1" {
		t.Fatalf("selected = %q, want w-1", page.SelectedID())
	}
}

// layoutDesigns lays the page out at w x h with a few rows in the list.
func layoutDesigns(t *testing.T, page *Designs, w, h int) *inputs.Tree {
	t.Helper()
	tree := core.FindByID(page, "designs-tree").(*inputs.Tree)
	tree.SetSource(nil)
	row := func(id, name, designKind, state, updated string) *inputs.TreeNode {
		return &inputs.TreeNode{Label: designKind,
			Texts:  []string{designKind, name, state, updated},
			Record: designRecord(id, name, designKind, state)}
	}
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		row("w-1", "stat-tile", "widget", "review", "2026-11-07"),
		row("c-1", "invoice-card-with-a-long-name", "card", "designing", "2026-11-18"),
		row("p-1", "settings", "page", "handoff", "2026-11-12")}})
	page.Measure(render.Constraints{MaxW: w, MaxH: h})
	page.Layout(render.Rect{W: w, H: h})
	return tree
}

// The list is pinned at 400 and the design takes the rest at every page
// width, up to the chat sheet's edge when the sheet is open.
func TestDesigns_ListPinnedDesignTakesRest(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	for _, w := range []int{1400, 2000} {
		page := offlineDesigns(t, designs.Bundle{})
		layoutDesigns(t, page, w, 900)
		split := core.FindByID(page, "DesignsSplit").(*inputs.Splitter)
		left := core.FindByID(page, "DesignsLeft")
		detail := core.FindByID(page, "designs-detail")
		drawer := core.FindByID(page, "designs-chat-sheet").(*inputs.Drawer)
		btn := core.FindByID(page, "designs-open-chat").(*inputs.Button)
		if got := left.Bounds().W; got != 400 {
			t.Fatalf("w=%d: list width %d, want 400", w, got)
		}
		if detail.Bounds().X <= left.Bounds().X+400 {
			t.Fatalf("w=%d: design starts at %d, not after the list and handle", w, detail.Bounds().X)
		}
		edge := split.Bounds().X + split.Bounds().W
		if got := detail.Bounds().X + detail.Bounds().W; got != edge {
			t.Fatalf("w=%d: design right edge %d, want the splitter's %d", w, got, edge)
		}
		closedDetail := detail.Bounds().W
		btn.TriggerClick()
		page.Measure(render.Constraints{MaxW: w, MaxH: 900})
		page.Layout(render.Rect{W: w, H: 900})
		if got := left.Bounds().W; got != 400 {
			t.Fatalf("w=%d open: list width %d, want 400", w, got)
		}
		if got := closedDetail - detail.Bounds().W; got != drawer.Size {
			t.Fatalf("w=%d: opening the sheet took %d from the design, want %d", w, got, drawer.Size)
		}
		if got := detail.Bounds().X + detail.Bounds().W; got != drawer.Bounds().X {
			t.Fatalf("w=%d open: design right edge %d, want the sheet's edge %d", w, got, drawer.Bounds().X)
		}
		if w == 2000 && closedDetail <= 1400-400-20 {
			t.Fatalf("design pane %d did not grow with the page", closedDetail)
		}
	}
}

// State and Updated fit their content and never grow; Name takes the rest.
func TestDesigns_ColumnSizing(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	page := offlineDesigns(t, designs.Bundle{})
	tree := layoutDesigns(t, page, 1400, 900)
	cols := tree.Columns()
	for _, c := range cols {
		if strings.EqualFold(c.Title, "round") {
			t.Fatal("a Round column is back")
		}
	}
	for _, f := range DesignsTreeDataset.Fields() {
		if strings.Contains(strings.ToLower(f), "round") {
			t.Fatalf("dataset field %q", f)
		}
	}
	for i, title := range []string{"Kind", "Name", "State", "Updated"} {
		if cols[i].Title != title {
			t.Fatalf("column %d = %q, want %q", i, cols[i].Title, title)
		}
	}
	for _, i := range []int{2, 3} {
		if cols[i].Sizing != inputs.ColumnContent || !cols[i].Sortable {
			t.Fatalf("%s: sizing %v sortable %v", cols[i].Title, cols[i].Sizing, cols[i].Sortable)
		}
	}
	if cols[1].Sizing == inputs.ColumnContent {
		t.Fatal("Name must be the growing column")
	}
	widths := tree.ColumnWidths()
	widest := func(texts ...string) int {
		m := 0
		for _, s := range texts {
			if w := render.MeasureUITextWidth(s); w > m {
				m = w
			}
		}
		return m
	}
	// A column is as wide as its widest cell or its header (title plus the
	// sort caret and menu slots), whichever is larger, plus the cell padding each side.
	pad := 2 * theme.Active().Tokens.Space(float64(tree.RowPadV))
	const caret = 51 // the sort caret and the header menu/filter slots
	fits := func(col int, cells ...string) {
		content := widest(cells...)
		if h := widest(cols[col].Title) + caret; h > content {
			content = h
		}
		if widths[col] > content+pad {
			t.Fatalf("%s is %d wide, more than its content %d plus padding %d", cols[col].Title, widths[col], content, pad)
		}
	}
	fits(2, "review", "designing", "handoff")
	fits(3, "2026-11-07", "2026-11-18", "2026-11-12")
	wide := layoutDesigns(t, offlineDesigns(t, designs.Bundle{}), 2400, 900).ColumnWidths()
	if wide[2] != widths[2] || wide[3] != widths[3] {
		t.Fatalf("State/Updated grew with the page: %v at 1400, %v at 2400", widths, wide)
	}
	if widths[1] <= widths[2] || widths[1] <= widths[3] {
		t.Fatalf("Name %d does not take the rest (widths %v)", widths[1], widths)
	}
}

// A saved filter that names the removed Round column is harmless: the
// store the page installs drops the Round rules and sort, so the filter's
// other rules still apply and nothing for round is pushed down.
func TestDesigns_SavedFilterNamingRoundIsHarmless(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	page := offlineDesigns(t, designs.Bundle{})
	tree := layoutDesigns(t, page, 1400, 900)
	store := inputs.NewMemorySavedFilterStore()
	store.Save(inputs.SavedFilter{Name: "Round three", Query: inputs.TreeQuery{
		Where: predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
			{Op: predicate.OpEq, Ref: "Kind", Val: "widget"},
			{Op: predicate.OpGt, Ref: "Round", Val: 2},
		}},
		Sort: inputs.QuerySort{Field: "Round", Dir: inputs.SortDesc},
	}}, func(inputs.SavedFilter, error) {})
	tree.SetSavedFilters(withoutRemovedColumns(store))
	saved := tree.SavedFilters()
	if len(saved) != 1 {
		t.Fatalf("saved filters = %d, want 1", len(saved))
	}
	if err := tree.ApplySavedFilter(saved[0].ID); err != nil {
		t.Fatalf("applying the filter failed: %v", err)
	}
	if msg := tree.SavedFilterError(); msg != "" {
		t.Fatalf("saved-filter error: %s", msg)
	}
	q := tree.Query()
	if enc := inputs.EncodeTreeQuery(q); strings.Contains(strings.ToLower(enc), "round") {
		t.Fatalf("query still names round: %s", enc)
	}
	if got := tree.ColumnRule(0); got.Ref != "Kind" || got.Val != "widget" {
		t.Fatalf("the Kind rule did not survive: %+v", got)
	}
	if q.Sort.Dir != inputs.SortNone {
		t.Fatalf("sort on Round survived: %+v", q.Sort)
	}
	// A filter that is only Round leaves an empty query, not an error.
	only := pruneRemovedColumns(inputs.TreeQuery{Where: predicate.Node{Op: predicate.OpEq, Ref: "Round", Val: 1}})
	if !only.Equal(inputs.TreeQuery{}) {
		t.Fatalf("Round-only filter left %+v", only)
	}
	if withoutRemovedColumns(nil) != nil {
		t.Fatal("a nil store must stay nil")
	}
}
