package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func newTicketsForLayout(t *testing.T) *Tickets {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	// The panel survey hits the network; tests register descriptors
	// in-process instead.
	prevSurvey := TicketViewSource
	TicketViewSource = nil
	t.Cleanup(func() { TicketViewSource = prevSurvey })
	// Chat repointing connects on selection; keep routing tests offline
	// (selection only presets the ticket id).
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })
	return unmountAtEnd(t, NewTickets())
}

// The tickets tab is a fixed viewport, not a scrolling document: the Tree keeps the
// height it is granted and scrolls its own rows, so a hundred long findings can
// no longer stretch the page (and with it the details column, whose editors then
// grew past their MaxRows cap).
func TestTickets_TreeAbsorbsItsHeightInsteadOfStretchingThePage(t *testing.T) {
	const viewportH = 700
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	// Detach the GraphQL source so the rows below survive: a source-backed tree
	// re-pages from the (offline) server on Refresh.
	tree.SetSource(nil)
	root := &inputs.TreeNode{Expanded: true}
	for i := 0; i < 100; i++ {
		root.Children = append(root.Children, &inputs.TreeNode{Label: "finding"})
	}
	tree.SetRoot(root)
	tree.Refresh()

	// The tab host in main_page.glimmer.go: a vertical column that hands the
	// page the viewport height.
	host := inputs.NewContainer("tab-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.AddChild(page)
	page.SetStretch(1, 1)
	host.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: viewportH})

	if got := tree.Bounds().H; got > viewportH {
		t.Errorf("Tree laid out %dpx tall in a %dpx viewport — it is still stretching the page instead of scrolling", got, viewportH)
	}
	if tree.TotalRowsHeight() <= tree.Bounds().H {
		t.Fatalf("premise: 100 rows (%dpx of rows) should overflow the %dpx tree body", tree.TotalRowsHeight(), tree.Bounds().H)
	}
	if tree.OverflowY != inputs.OverflowAuto {
		t.Errorf("Tree1.OverflowY = %v, want Auto so the rows scroll", tree.OverflowY)
	}
}

// The details column matches the same viewport and scrolls its own overflow, so
// the detail panel sits at its natural height rather than being stretched
// to whatever the Tree demanded.
func TestTickets_DetailsColumnScrollsInsteadOfGrowing(t *testing.T) {
	const viewportH = 700
	page := newTicketsForLayout(t)
	details, ok := core.FindByID(page, "Container1").(*inputs.Container)
	if !ok {
		t.Fatal("tickets page has no details Container1")
	}
	if details.OverflowY != inputs.OverflowAuto {
		t.Errorf("details column OverflowY = %v, want Auto", details.OverflowY)
	}

	host := inputs.NewContainer("tab-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.AddChild(page)
	page.SetStretch(1, 1)
	host.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: viewportH})

	if got := details.Bounds().H; got > viewportH {
		t.Errorf("details column laid out %dpx tall in a %dpx viewport", got, viewportH)
	}
}

// Nothing between the viewport and the Bugs page may scroll vertically. A
// scrolling ancestor lays its content out at natural height, which leaves the
// page no bounded height to absorb into: the Tree's stretch weight has nothing
// to distribute and it measures to its full content again (4488px in a 700px
// viewport, dragging the details column and its editors up with it). The tab
// host owns this — the two panes inside do their own scrolling.
func TestTicketsTab_HostMustNotScroll(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("main_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread main_page.glimmer.go: %v", err)
	}

	var findPath func(n models.NodeJSON, trail []models.NodeJSON) []models.NodeJSON
	findPath = func(n models.NodeJSON, trail []models.NodeJSON) []models.NodeJSON {
		trail = append(trail, n)
		if n.Type == "Tickets" {
			return trail
		}
		for _, c := range n.Children {
			if hit := findPath(c, trail); hit != nil {
				return hit
			}
		}
		return nil
	}
	path := findPath(doc.Root, nil)
	if path == nil {
		t.Fatal("no Tickets page node in main_page.glimmer.go")
	}
	for _, n := range path[:len(path)-1] {
		if ov, _ := n.Props["OverflowY"].(string); ov == "OverflowAuto" || ov == "OverflowScroll" {
			t.Errorf("%s (%s) scrolls vertically; the Tickets page then has no bounded height and its Tree stops scrolling", n.ID, n.Type)
		}
	}
}

// The detail column is a real column: at a laptop viewport the list and the
// column sit side by side, not stacked.
func TestTickets_DetailColumnSitsBesideTheList(t *testing.T) {
	const viewportH = 700
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	column, _ := core.FindByID(page, "Container1").(*inputs.Container)
	if tree == nil || column == nil {
		t.Fatal("tickets page has no Tree1 or Container1")
	}
	host := inputs.NewContainer("tab-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.AddChild(page)
	page.SetStretch(1, 1)
	host.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: viewportH})

	if right := tree.Bounds().X + tree.Bounds().W; column.Bounds().X < right {
		t.Errorf("detail column starts at x=%d, left of the list's right edge x=%d: it is stacked, not beside the list", column.Bounds().X, right)
	}
	if column.Bounds().Y >= viewportH/2 {
		t.Errorf("detail column starts at y=%d, want it level with the list near the top", column.Bounds().Y)
	}
}

// The detail column is one scrolling page (the owner's decision of
// 2026-11-20): with a long body and a long thread Container1 is the only
// scroller; the body, the thread and the Discussion's timeline take their
// content height, top to bottom header, body, thread, and the composer is
// the last thing in the column, reachable at its end and never squeezed.
func TestTickets_DetailColumnIsOneScroll(t *testing.T) {
	page := newTicketsForLayout(t)
	twoTickets(page)
	addLongBody(t, page)
	page.selectTicket("b-1")
	setLongComments(page)
	mountInTabHost(page)

	column := detailColumn(t, page)
	header, _ := core.FindByID(page, "ticket-detail-header").(*inputs.Container)
	body := page.detailHost()
	thread := page.threadHost()
	timeline := timelineOf(t, page)
	composer := composerOf(t, page)
	if header == nil || body == nil || thread == nil {
		t.Fatal("tickets page has no header, body or thread")
	}

	for _, c := range []*inputs.Container{body, thread, timeline} {
		if c.ScrollsY() {
			t.Errorf("%s scrolls vertically; Container1 is the column's only scroller", c.ID())
		}
		b := c.Bounds()
		if need := c.Measure(render.Constraints{MaxW: b.W}).H; b.H != need {
			t.Errorf("%s laid out %dpx tall, its content measures %dpx", c.ID(), b.H, need)
		}
	}
	if h, b, th := header.Bounds(), body.Bounds(), thread.Bounds(); !(h.Bottom() <= b.Y && b.Bottom() <= th.Y) {
		t.Errorf("column order is not header, body, thread: header %v body %v thread %v", h, b, th)
	}
	// The composer's own ancestors enclose it and are not rivals.
	holds := map[string]bool{}
	for w := composer.Base().Parent(); w != nil; w = w.Base().Parent() {
		holds[w.ID()] = true
	}
	var lowest core.Widget
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		for _, ch := range core.VisibleChildren(w.Children()) {
			if !holds[ch.ID()] && (lowest == nil || ch.Bounds().Bottom() > lowest.Bounds().Bottom()) {
				lowest = ch
			}
			walk(ch)
		}
	}
	walk(column)
	if lowest == nil || lowest.Bounds().Bottom() > composer.Bounds().Bottom() {
		t.Errorf("the lowest widget in the column is %s (bottom %d), not the composer (bottom %d)", lowest.ID(), lowest.Bounds().Bottom(), composer.Bounds().Bottom())
	}

	if y := scrollToEnd(column); y <= 0 {
		t.Fatalf("Container1 has no vertical scroll range (offset %d at its end)", y)
	}
	if !within(composer.Bounds(), column.Bounds()) {
		t.Errorf("at Container1's end the composer %v is not inside Container1 %v", composer.Bounds(), column.Bounds())
	}
	if bad := squeezedUnder(composer); bad != "" {
		t.Errorf("composer squeezed: %s", bad)
	}
}
