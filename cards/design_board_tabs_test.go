package cards

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// nineBoardBundle builds a bundle with nine long-titled boards: the tab
// strip overflows at the view's width and pans instead of shrinking.
func nineBoardBundle() designs.Bundle {
	b := widgetBundle()
	b.TicketID = "w-9"
	b.Name = "nine-board design"
	b.Boards = nil
	for i := 1; i <= 9; i++ {
		b.Boards = append(b.Boards, designs.Board{
			ID:    fmt.Sprintf("board-%d", i),
			Title: fmt.Sprintf("Exploration round seven variant number %d with a long descriptive title", i),
			W:     320, H: 200,
			PNG: boardPNG(color.RGBA{uint8(20 * i), 120, 200, 255}),
		})
	}
	return b
}

// Nine boards give nine tabs; at the view's width the strip reports that
// it overflows, and every tab stays reachable through the strip: selecting
// the last tab makes it the active tab and picks its board.
func TestDesignBoardView_NineBoardsOverflowTabs(t *testing.T) {
	useLightTheme()
	v, _, _ := testBoardView(t, nineBoardBundle())
	if v.BoardCount() != 9 {
		t.Fatalf("tabs = %d, want 9", v.BoardCount())
	}
	v.Measure(render.Constraints{MaxW: 1030, MaxH: 4000})
	v.Layout(render.Rect{W: 1030, H: 4000})
	if !v.tabs.StripOverflows() {
		t.Fatal("nine long-titled tabs must overflow the strip at 1030px")
	}
	v.tabs.Select(9)
	if v.tabs.Active() != 9 {
		t.Fatalf("active tab = %d, want the last tab", v.tabs.Active())
	}
	if v.Picked() != "board-9" {
		t.Fatalf("picked = %q, want board-9 after selecting the last tab", v.Picked())
	}
}

// The skeleton owns the tab host but no strip: the strip titles and every
// stamped strip id are gone, while the header line, the tab host, the
// brief area with its editor, Save brief and the notes host, and the
// actions row stay. The description host above the tabs is gone, and with
// it any description or change-request card stamped there. The overlay's picked-board image
// (db-board-image-*) is content, not a strip row, so only it may carry the
// db-board- prefix.
func TestDesignBoardView_TabSkeletonIDs(t *testing.T) {
	useLightTheme()
	v, _, _ := testBoardView(t, widgetBundle())

	ids := collectChildIDs(v)
	for _, want := range []string{
		// Static skeleton from Build.
		"db-head", "db-title", "db-subhead", "db-progress", "db-tabs",
		"db-tools", "db-live", "db-overlay", "db-live-reason", "db-live-note",
		"db-brief", "db-brief-editor", "db-brief-changed", "db-brief-save", "db-notes",
		"db-revise-text", "db-actions", "db-revise", "db-approve",
		"db-open-canvas", "db-status",
		// Stamped read-only cards.
		"db-questions", "db-decisions", "db-gaps",
	} {
		if !ids[want] {
			t.Errorf("child id %q missing after SetBundle", want)
		}
	}
	for _, gone := range []string{"db-boards-title", "db-boards", "db-live-title", "db-description", "db-description-card"} {
		if ids[gone] {
			t.Errorf("strip id %q survives the tab conversion", gone)
		}
	}
	for id := range ids {
		if strings.HasPrefix(id, "db-annotate") {
			t.Errorf("annotations panel id %q survives — a note lives on its mark", id)
		}
		if strings.HasPrefix(id, "db-thumb-") || strings.HasPrefix(id, "db-pick-") {
			t.Errorf("strip row id %q survives the tab conversion", id)
		}
		if strings.HasPrefix(id, "db-board-") && !strings.HasPrefix(id, "db-board-image-") {
			t.Errorf("strip row id %q survives the tab conversion", id)
		}
	}
	// The change-request card lives under the notes host, never under a
	// description host.
	b := widgetBundle()
	b.ChangeRequest = "bigger number"
	v.SetBundle(b.TicketID, b)
	if findWidgetByID(findWidgetByID(v, "db-notes"), "db-change-card") == nil {
		t.Error("the change-request card must stamp under db-notes")
	}
	if v.reason == nil || v.reason.Base().IsVisible() {
		t.Error("the board-area reason label must exist hidden while the picked board has an image")
	}
}

// The first tab is Brief, keyed so no board can collide with it; the rest
// are the boards in order. BoardCount still counts boards only.
func TestDesignBoardView_BriefIsFirstTab(t *testing.T) {
	useLightTheme()
	v, _, _ := testBoardView(t, nineBoardBundle())
	if v.BoardCount() != 9 || v.tabs.RailLen() != 10 {
		t.Fatalf("BoardCount = %d, tabs = %d; want 9 boards and 10 tabs", v.BoardCount(), v.tabs.RailLen())
	}
	if v.tabs.TabKey(0) != briefTabKey || v.tabs.HeaderButton(0).Text != "Brief" {
		t.Fatalf("tab 0 = %q %q, want the Brief tab", v.tabs.TabKey(0), v.tabs.HeaderButton(0).Text)
	}
	for i := 1; i <= 9; i++ {
		if got, want := v.tabs.TabKey(i), fmt.Sprintf("board-%d", i); got != want {
			t.Errorf("tab %d key = %q, want %q", i, got, want)
		}
	}
}

// A design with boards opens on its picked board; one with none (the first
// round still running) opens on Brief; a refresh for the same ticket keeps
// Brief open.
func TestDesignBoardView_OpenTabForNewTicket(t *testing.T) {
	useLightTheme()
	b := widgetBundle()
	b.Picked = "tile-dark"
	v, _, _ := testBoardView(t, b)
	if v.BriefOpen() || v.Picked() != "tile-dark" || v.tabs.Active() != v.tabs.IndexOfTabKey("tile-dark") {
		t.Fatalf("a design with boards must open on its picked board: brief %v picked %q active %d", v.BriefOpen(), v.Picked(), v.tabs.Active())
	}

	empty := widgetBundle()
	empty.TicketID = "w-2"
	empty.Boards = nil
	empty.State = "designing"
	empty.Running = &designs.Running{State: "designing", Step: "round 1"}
	v.SetBundle(empty.TicketID, empty)
	if !v.BriefOpen() || v.tabs.Active() != 0 || v.BoardCount() != 0 {
		t.Fatalf("a design with no boards must open on Brief: brief %v active %d boards %d", v.BriefOpen(), v.tabs.Active(), v.BoardCount())
	}

	v2, fake2, _ := testBoardView(t, widgetBundle())
	v2.tabs.Select(v2.tabs.IndexOfTabKey(briefTabKey))
	if !v2.BriefOpen() {
		t.Fatal("selecting the Brief tab must open the brief")
	}
	v2.SetBundle("w-1", widgetBundle())
	if !v2.BriefOpen() || v2.tabs.Active() != 0 {
		t.Fatal("SetBundle for the same ticket must keep Brief open")
	}
	fake2.mu.Lock()
	fake2.bundle = widgetBundle()
	fake2.mu.Unlock()
	refreshed := false
	v2.Refresh(func() { refreshed = true })
	waitPump(t, v2.update, func() bool { return refreshed })
	if !v2.BriefOpen() || v2.tabs.Active() != 0 {
		t.Fatal("Refresh for the same ticket must keep Brief open")
	}
}

// Reseeding to one board leaves one tab and it is picked; clearing the
// ticket leaves no tabs and no pick.
func TestDesignBoardView_TabReseed(t *testing.T) {
	useLightTheme()
	v, _, _ := testBoardView(t, widgetBundle())

	b := widgetBundle()
	b.Boards = b.Boards[:1]
	b.Questions, b.Decisions, b.Gaps = nil, nil, nil
	v.SetBundle(b.TicketID, b)
	if n := v.BoardCount(); n != 1 {
		t.Fatalf("tabs = %d, want 1 after reseed", n)
	}
	if v.Picked() != "tile-light" {
		t.Fatalf("picked = %q, want the remaining board", v.Picked())
	}
	if v.tabs.Active() != 1 {
		t.Fatalf("active tab = %d, want the remaining board's tab", v.tabs.Active())
	}

	v.SetBundle("", designs.Bundle{})
	if n := v.BoardCount(); n != 0 {
		t.Errorf("tabs = %d, want 0 after clear", n)
	}
	if v.Picked() != "" {
		t.Errorf("picked = %q, want no pick after clear", v.Picked())
	}
	if v.tabs.Active() != -1 {
		t.Errorf("active tab = %d, want none after clear", v.tabs.Active())
	}
}

// dropDark returns a same-ticket bundle that no longer has the picked
// board tile-dark.
func dropDark() designs.Bundle {
	b := widgetBundle()
	b.Boards = b.Boards[:1]
	return b
}

// A same-ticket bundle that drops the picked board re-picks: through
// SetBundle, through Refresh, and through the reload after Revise. The
// open tab, the overlay and what Revise sends follow together.
func TestDesignBoardView_RepicksWhenPickedBoardDrops(t *testing.T) {
	useLightTheme()

	v, _, _ := testBoardView(t, widgetBundle())
	v.PickBoard("tile-dark")
	v.SetBundle("w-1", dropDark())
	if v.Picked() != "tile-light" {
		t.Fatalf("SetBundle: picked = %q, want tile-light", v.Picked())
	}
	if v.tabs.Active() != v.tabs.IndexOfTabKey("tile-light") {
		t.Fatal("SetBundle: the open tab is not the re-picked board's tab")
	}

	v2, fake2, _ := testBoardView(t, widgetBundle())
	v2.PickBoard("tile-dark")
	fake2.mu.Lock()
	fake2.bundle = dropDark()
	fake2.mu.Unlock()
	v2.Refresh(nil)
	waitPump(t, v2.update, func() bool { return v2.Picked() == "tile-light" })
	if v2.tabs.Active() != v2.tabs.IndexOfTabKey("tile-light") {
		t.Fatal("Refresh: the open tab is not the re-picked board's tab")
	}

	v3, fake3, _ := testBoardView(t, widgetBundle())
	v3.PickBoard("tile-dark")
	fake3.mu.Lock()
	fake3.bundle = dropDark()
	fake3.mu.Unlock()
	v3.reviseIn.SetText("drop dark")
	v3.Revise()
	waitPump(t, v3.update, func() bool { return v3.Running() && v3.Picked() == "tile-light" })
	if v3.tabs.Active() != v3.tabs.IndexOfTabKey("tile-light") {
		t.Fatal("after Revise: the open tab is not the re-picked board's tab")
	}
}

// A same-ticket bundle that still has the picked board keeps the open tab.
func TestDesignBoardView_KeepsOpenTabWhenPickedSurvives(t *testing.T) {
	useLightTheme()
	v, _, _ := testBoardView(t, widgetBundle())
	v.PickBoard("tile-dark")
	active := v.tabs.Active()
	b := widgetBundle()
	b.Description = "a new description, same boards"
	v.SetBundle("w-1", b)
	if v.Picked() != "tile-dark" {
		t.Fatalf("picked = %q, want tile-dark", v.Picked())
	}
	if v.tabs.Active() != active {
		t.Fatalf("active tab = %d, want the still-open tab %d", v.tabs.Active(), active)
	}
}

// A board with no image keeps its tab; when it is open the board area
// shows its reason text instead of an image. An untitled board's tab is
// labelled with its id.
func TestDesignBoardView_BoardWithoutImageKeepsTabAndShowsReason(t *testing.T) {
	useLightTheme()
	b := widgetBundle()
	b.Boards = []designs.Board{
		{ID: "blank", Title: "Blank", Reason: "export failed"},
		{ID: "no-title", W: 320, H: 200, PNG: boardPNG(color.RGBA{200, 220, 255, 255})},
	}
	v, _, _ := testBoardView(t, b)
	if v.BoardCount() != 2 {
		t.Fatalf("tabs = %d, want 2", v.BoardCount())
	}
	if got := v.tabs.HeaderButton(2).Text; got != "no-title" {
		t.Fatalf("untitled tab label = %q, want the board id", got)
	}
	if v.Picked() != "blank" {
		t.Fatalf("picked = %q, want the first board", v.Picked())
	}
	if v.Overlay().Content() != nil {
		t.Fatal("overlay must hold no image for a board with none")
	}
	if v.reason == nil || !v.reason.Base().IsVisible() {
		t.Fatal("the board area must show the reason when the open board has no image")
	}
	if got := v.reason.Text; got != "export failed" {
		t.Fatalf("reason = %q, want the board's reason", got)
	}
	// Picking the board with an image swaps the reason back for the image.
	v.PickBoard("no-title")
	if v.reason.Base().IsVisible() {
		t.Error("the reason must hide once a board with an image is open")
	}
	if _, ok := v.Overlay().Content().(*inputs.Image); !ok {
		t.Fatal("overlay must hold the picked board's image")
	}
}

// Selecting tabs while the view renders under its own lock must not
// deadlock: the tab-change signal is synchronous, so without the guard
// PickBoard would call back into itself on the same goroutine.
func TestDesignBoardView_TabSelectDuringRenderDoesNotDeadlock(t *testing.T) {
	useLightTheme()
	v, _, _ := testBoardView(t, widgetBundle())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			v.PickBoard("tile-dark")
			v.PickBoard("tile-light")
			v.SetBundle("w-1", widgetBundle())
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("picking boards deadlocked: the tab-change signal re-entered PickBoard")
	}
}
