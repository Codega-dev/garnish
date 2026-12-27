package cards

import (
	"context"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
)

// A page design with a page-model bundle shows the page design view.
func TestDesignTicketPanel_PageDesignShowsPageView(t *testing.T) {
	p := NewDesignTicketPanel()
	raw, _ := json.Marshal(fixtureBundle())
	row := map[string]any{
		"id":   "d-1",
		"kind": "designs",
		"data": map[string]any{"engine": "pagemodel", "kind": "page", "bundle": mustBundleMap(t, raw)},
	}
	p.SetRow(row)
	if !p.page.Base().IsVisible() {
		t.Fatal("page view not shown for a page design with a bundle")
	}
	if p.base.Base().IsVisible() {
		t.Fatal("base view shown beside the page view")
	}
	if got := p.page.Picked(); got != "alt1" {
		t.Fatalf("picked = %q, want alt1", got)
	}
}

// A widget design keeps the base view — no regression.
func TestDesignTicketPanel_WidgetDesignKeepsBaseView(t *testing.T) {
	p := NewDesignTicketPanel()
	row := map[string]any{
		"id":          "w-1",
		"kind":        "designs",
		"title":       "Confirm dialog",
		"description": "a small confirm dialog",
		"data":        map[string]any{"engine": "pagemodel", "kind": "widget"},
	}
	p.SetRow(row)
	if p.page.Base().IsVisible() {
		t.Fatal("page view shown for a widget design")
	}
	if !p.base.Base().IsVisible() {
		t.Fatal("base view not shown for a widget design")
	}
	if got := p.base.BodyText(); !containsSub(got, "a small confirm dialog") {
		t.Fatalf("base body = %q, want the description", got)
	}
}

// A card design with no bundle keeps the base view too.
func TestDesignTicketPanel_CardDesignKeepsBaseView(t *testing.T) {
	p := NewDesignTicketPanel()
	row := map[string]any{
		"id":          "c-1",
		"kind":        "designs",
		"title":       "Board panel",
		"description": "the board bind panel",
		"data":        map[string]any{"kind": "card"},
	}
	p.SetRow(row)
	if p.page.Base().IsVisible() {
		t.Fatal("page view shown for a card design")
	}
	if !p.base.Base().IsVisible() {
		t.Fatal("base view not shown for a card design")
	}
}

// The kind registers under designs.
func TestDesignTicketPanel_RegisteredForDesigns(t *testing.T) {
	spec, ok := tickets.Lookup("designs")
	if !ok {
		t.Fatal("no spec registered for kind designs")
	}
	if spec.New == nil {
		t.Fatal("designs spec has no constructor")
	}
}

// Clearing shows nothing stale.
func TestDesignTicketPanel_Clear(t *testing.T) {
	p := NewDesignTicketPanel()
	raw, _ := json.Marshal(fixtureBundle())
	p.SetRow(map[string]any{
		"id": "d-1", "kind": "designs",
		"data": map[string]any{"engine": "pagemodel", "kind": "page", "bundle": mustBundleMap(t, raw)},
	})
	p.SetRow(nil)
	if p.page.Base().IsVisible() {
		t.Fatal("page view keeps a stale ticket after clear")
	}
}

func mustBundleMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func containsSub(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// A typed designs row has kind "designs"; the design's kind is designKind.
// A page-model design is a page-kind one made by the page model: kind alone
// no longer routes to the page view.
func TestDesignTicketPanel_IsPageModelRowReadsHowItIsMade(t *testing.T) {
	pm := map[string]any{"id": "p-1", "kind": "designs", "designKind": "page", "executor": "pagemodel"}
	if !IsPageModelRow(pm) {
		t.Fatal("designKind page with executor pagemodel not seen as a page-model design")
	}
	if !IsPageModelRow(map[string]any{"id": "p-2", "designKind": "page", "data": map[string]any{"engine": "pagemodel"}}) {
		t.Fatal("data.engine pagemodel not seen as a page-model design")
	}
	if !IsPageModelRow(map[string]any{"id": "p-3", "designKind": "page", "data": map[string]any{"rounds": []any{}}}) {
		t.Fatal("page-model rounds in data not seen as a page-model design")
	}
	if IsPageModelRow(map[string]any{"id": "p-4", "kind": "designs", "designKind": "page", "executor": ""}) {
		t.Fatal("a page-kind Claude Design row seen as a page-model design")
	}
	if !RouteUndecided(map[string]any{"id": "u-1", "designKind": "page"}) {
		t.Fatal("a page-kind list row with no executor is not undecided")
	}
	if RouteUndecided(map[string]any{"id": "u-2", "designKind": "page", "executor": ""}) || RouteUndecided(pm) ||
		RouteUndecided(map[string]any{"id": "u-3", "designKind": "widget"}) {
		t.Fatal("a decided or non-page row is undecided")
	}
	for _, k := range []string{"widget", "card"} {
		if IsPageModelRow(map[string]any{"id": "x", "kind": "designs", "designKind": k, "executor": "pagemodel"}) {
			t.Fatalf("designKind %s seen as a page design", k)
		}
	}
	if IsPageModelRow(map[string]any{"id": "x", "kind": "page", "designKind": "widget"}) {
		t.Fatal("kind (the ticket kind) must not name the design kind")
	}
}

// Routing by how a design is made: a page-kind row with no executor opens
// the board view with its boards; one run by the page model opens the page
// view and never asks mci.design.bundle; a widget row opens the board view.
func TestDesignTicketPanel_RoutesByHowTheDesignIsMade(t *testing.T) {
	wb := widgetBundle()
	newPanel := func() (*DesignTicketPanel, *atomic.Int32) {
		var asked atomic.Int32
		p := NewDesignTicketPanel()
		p.SetDesignBundleFor(func(context.Context, string) (designs.Bundle, bool) { asked.Add(1); return wb, true })
		return p, &asked
	}
	boardsShown := func(t *testing.T, p *DesignTicketPanel, id string) {
		t.Helper()
		waitPump(t, p.update, func() bool { return p.board.TicketID() == id && p.board.Base().IsVisible() })
		if p.page.Base().IsVisible() || p.base.Base().IsVisible() {
			t.Fatal("the board view shares the panel with another view")
		}
		if !p.board.bundle.HasBoards() {
			t.Fatal("the board view has no boards")
		}
	}

	t.Run("page kind, Claude Design", func(t *testing.T) {
		p, asked := newPanel()
		p.SetRow(map[string]any{"id": "cd-1", "kind": "designs", "designKind": "page", "executor": "",
			"data": map[string]any{"canvas_url": "https://claude.ai/artifact/X", "adopted": true}})
		boardsShown(t, p, "cd-1")
		if asked.Load() == 0 {
			t.Fatal("mci.design.bundle was not asked")
		}
	})
	t.Run("page kind, page model", func(t *testing.T) {
		p, asked := newPanel()
		raw, _ := json.Marshal(fixtureBundle())
		p.SetRow(map[string]any{"id": "pm-1", "kind": "designs", "designKind": "page", "executor": "pagemodel",
			"data": map[string]any{"bundle": mustBundleMap(t, raw)}})
		if !p.page.Base().IsVisible() || p.board.Base().IsVisible() {
			t.Fatal("a page-model design does not open the page view")
		}
		testwait.StaysDo(t, 40*time.Millisecond, "mci.design.bundle not to be asked for a page-model design", p.update, func() bool {
			return asked.Load() == 0
		})
		if asked.Load() != 0 {
			t.Fatal("mci.design.bundle was asked for a page-model design")
		}
	})
	t.Run("widget", func(t *testing.T) {
		p, _ := newPanel()
		p.SetRow(map[string]any{"id": "w-1", "kind": "designs", "designKind": "widget"})
		boardsShown(t, p, "w-1")
	})
}

// The fetch goroutines only load; every widget change lands on the UI
// thread. The test goroutine acts as the UI thread, pumping update and
// reading the state the goroutines used to write — `go test -race` fails if
// a goroutine still touches it.
func TestDesignTicketPanel_FetchResultsLandOnUIThread(t *testing.T) {
	p := NewDesignTicketPanel()
	wb := widgetBundle()
	p.SetDesignBundleFor(func(context.Context, string) (designs.Bundle, bool) { return wb, true })
	p.SetBundleForID(func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		if id == "w-1" {
			return pagedesign.Bundle{}, false
		}
		return fixtureBundle(), true
	})
	for _, id := range []string{"w-1", "d-1"} {
		p.SetRecordID(id)
		waitPump(t, p.update, func() bool {
			_ = p.board.Ticket()
			_ = p.board.Running()
			_ = p.page.Base().IsVisible()
			_ = p.board.Base().IsVisible()
			return p.board.TicketID() == id || p.page.TicketID() == id
		})
	}
	if !p.page.Base().IsVisible() || p.board.Base().IsVisible() {
		t.Fatal("the last selection, a page design, shows the page view only")
	}
	p.SetRecordID("w-1")
	waitPump(t, p.update, func() bool { return p.board.TicketID() == "w-1" && p.board.Base().IsVisible() })
}

// Opening page design A and then B shows B, and a late result for A that
// arrives after B is selected is dropped.
func TestDesignTicketPanel_SecondPageDesignOpens(t *testing.T) {
	p := NewDesignTicketPanel()
	p.SetBundleForID(func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		return fixtureBundle(), true
	})
	p.SetRecordID("a-1")
	waitPump(t, p.update, func() bool { return p.page.TicketID() == "a-1" })
	p.SetRecordID("b-1")
	waitPump(t, p.update, func() bool { return p.page.TicketID() == "b-1" })

	release := make(chan struct{})
	loaded := make(chan struct{})
	p.SetBundleForID(func(_ context.Context, id string) (pagedesign.Bundle, bool) {
		if id == "a-2" {
			<-release
			close(loaded)
		}
		return fixtureBundle(), true
	})
	p.SetRecordID("a-2")
	p.SetRecordID("b-2")
	waitPump(t, p.update, func() bool { return p.page.TicketID() == "b-2" })
	close(release)
	<-loaded
	// The late a-2 result is posted at some point after the load returns;
	// pump long enough that it would have landed.
	testwait.StaysDo(t, 100*time.Millisecond, "a late result for a-2 not to replace b-2", p.update, func() bool {
		return p.page.TicketID() == "b-2"
	})
	if got := p.page.TicketID(); got != "b-2" {
		t.Fatalf("page view shows %q after a late result for a-2, want b-2", got)
	}
}

// A result that lands after the panel was cleared is dropped: the panel
// stays on its empty base view instead of showing the ticket the user left.
func TestDesignTicketPanel_LateResultAfterClearIsDropped(t *testing.T) {
	p := NewDesignTicketPanel()
	release := make(chan struct{})
	loaded := make(chan struct{})
	p.SetBundleForID(func(context.Context, string) (pagedesign.Bundle, bool) {
		<-release
		close(loaded)
		return fixtureBundle(), true
	})
	p.SetRecordID("a-1")
	p.SetRecordID("")
	close(release)
	<-loaded
	testwait.StaysDo(t, 100*time.Millisecond, "a late result for the cleared ticket not to show", p.update, func() bool {
		return p.page.TicketID() == "" && !p.page.Base().IsVisible() && p.base.Base().IsVisible()
	})
	if p.page.TicketID() != "" || p.page.Base().IsVisible() || !p.base.Base().IsVisible() {
		t.Fatalf("cleared panel shows %q (page visible %v)", p.page.TicketID(), p.page.Base().IsVisible())
	}
}

// The static tree is declared in design_ticket_panel.glimmer.go: the page,
// board and base views resolve by id and stay mounted while rows route
// between them (page bundle, widget row, cleared).
func TestDesignTicketPanel_ChildIDs(t *testing.T) {
	p := NewDesignTicketPanel()
	for _, id := range []string{"page-design", "design-board", "ticket-details"} {
		if core.FindByID(p, id) == nil {
			t.Fatalf("FindByID(%q) = nil, want the declared child", id)
		}
	}
	if p.page == nil || p.board == nil || p.base == nil {
		t.Fatal("wired fields are nil — Build ids did not rebind")
	}

	raw, _ := json.Marshal(fixtureBundle())
	p.SetRow(map[string]any{
		"id": "d-1", "kind": "designs",
		"data": map[string]any{"engine": "pagemodel", "kind": "page", "bundle": mustBundleMap(t, raw)},
	})
	if core.FindByID(p, "page-design") == nil || core.FindByID(p, "design-board") == nil || core.FindByID(p, "ticket-details") == nil {
		t.Fatal("page route lost a declared child")
	}
	p.SetRow(map[string]any{
		"id": "w-1", "kind": "designs",
		"data": map[string]any{"engine": "pagemodel", "kind": "widget"},
	})
	p.SetRow(nil)
	for _, id := range []string{"page-design", "design-board", "ticket-details"} {
		if core.FindByID(p, id) == nil {
			t.Errorf("after routes and clear, FindByID(%q) = nil", id)
		}
	}
	// Neither design view has an Annotations section.
	for id := range collectChildIDs(p) {
		if strings.HasPrefix(id, "db-annotate") || strings.HasPrefix(id, "pd-annotate") {
			t.Errorf("annotations panel id %q survives in the panel", id)
		}
	}
}
