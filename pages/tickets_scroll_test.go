package pages

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// The detail column is one scrolling page: Container1 scrolls, and the
// body, the thread and the Discussion inside it take their content height.

const ticketsTabW, ticketsTabH = 1400, 700

// mountInTabHost lays page out as main_page.glimmer.go's tab host does: a
// vertical column handing the page the viewport. relayout repeats the pass.
func mountInTabHost(page *Tickets) (relayout func()) {
	host := inputs.NewContainer("tab-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.AddChild(page)
	page.SetStretch(1, 1)
	relayout = func() { host.Layout(render.Rect{X: 0, Y: 0, W: ticketsTabW, H: ticketsTabH}) }
	relayout()
	return relayout
}

// addLongBody puts a 300-line label in ticket-detail-body.
func addLongBody(t *testing.T, page *Tickets) {
	t.Helper()
	body := page.detailHost()
	if body == nil {
		t.Fatal("tickets page has no ticket-detail-body")
	}
	var lines []string
	for i := 0; i < 300; i++ {
		lines = append(lines, fmt.Sprintf("plan line %d", i))
	}
	long := inputs.NewLabel("long-plan-body", strings.Join(lines, "\n"))
	long.Wrap = true
	body.AddChild(long)
}

var longCommentBody = strings.Repeat("The renewal clause still reads as auto-renewing every year, which is not what we agreed on the call last week. ", 4)

func longComment(id string) inputs.Comment {
	c := inputs.Comment{ID: id, Body: longCommentBody, At: time.Now().Add(-time.Hour)}
	c.Author.Name, c.Author.Initials = "MCI Plugin", "MP"
	return c
}

// setLongComments gives the card's Discussion twelve long comments c0..c11.
func setLongComments(page *Tickets) *inputs.CommentSliceSource {
	var cs []inputs.Comment
	for i := 0; i < 12; i++ {
		cs = append(cs, longComment(fmt.Sprintf("c%d", i)))
	}
	src := &inputs.CommentSliceSource{Items: cs}
	page.ticketChat.Discussion().SetSource(src)
	return src
}

func detailColumn(t *testing.T, page *Tickets) *inputs.Container {
	t.Helper()
	c, _ := core.FindByID(page, "Container1").(*inputs.Container)
	if c == nil {
		t.Fatal("tickets page has no Container1")
	}
	return c
}

func composerOf(t *testing.T, page *Tickets) core.Widget {
	t.Helper()
	disc := page.ticketChat.Discussion()
	w := core.FindByID(disc, disc.ID()+".comment-composer")
	if w == nil {
		t.Fatal("the Discussion has no comment-composer")
	}
	return w
}

func timelineOf(t *testing.T, page *Tickets) *inputs.Container {
	t.Helper()
	disc := page.ticketChat.Discussion()
	tl, _ := core.FindByID(disc, disc.ID()+".timeline").(*inputs.Container)
	if tl == nil {
		t.Fatal("the Discussion has no timeline")
	}
	return tl
}

// within reports whether b lies wholly inside outer, vertically.
func within(b, outer render.Rect) bool { return b.Y >= outer.Y && b.Bottom() <= outer.Bottom() }

// scrollToEnd scrolls c as far down as it goes and returns the offset.
func scrollToEnd(c *inputs.Container) int {
	c.ScrollTo(0, 1<<30)
	_, y := c.ScrollOffset()
	return y
}

// squeezedUnder names the first visible widget under (and including) root
// laid out shorter than its own Measure at the width it was given.
func squeezedUnder(root core.Widget) string {
	var bad string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if bad != "" || !w.Base().IsVisible() {
			return
		}
		b := w.Bounds()
		if need := w.Measure(render.Constraints{MaxW: b.W}).H; b.H < need {
			bad = fmt.Sprintf("%s laid out %d tall, measures %d at width %d", w.ID(), b.H, need, b.W)
			return
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(root)
	return bad
}

// twoTickets lists b-1 and b-2 in the queue.
func twoTickets(page *Tickets) {
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
		{Label: "b", Record: map[string]any{"id": "b-2", "kind": "bugs", "title": "B2"}},
	}})
}

// Selecting a different ticket starts its column at the top; selecting the
// one already selected (a row click reaches selection twice) leaves the
// reader where they were.
func TestTickets_SelectionResetsTheColumnScroll(t *testing.T) {
	page := newTicketsForLayout(t)
	twoTickets(page)
	addLongBody(t, page)
	page.selectTicket("b-1")
	relayout := mountInTabHost(page)
	column := detailColumn(t, page)

	if y := scrollToEnd(column); y <= 0 {
		t.Fatalf("premise: Container1 has no scroll range (offset %d at its end)", y)
	}
	page.selectTicket("b-2")
	relayout()
	if _, y := column.ScrollOffset(); y != 0 {
		t.Errorf("selecting another ticket left Container1 at offset %d, want 0", y)
	}

	end := scrollToEnd(column)
	page.selectTicket("b-2")
	relayout()
	if _, y := column.ScrollOffset(); y != end {
		t.Errorf("re-selecting the selected ticket moved Container1 from %d to %d", end, y)
	}
	page.selectTicketRow(inputs.RowActivated{Key: "b-2", Node: &inputs.TreeNode{Record: map[string]any{"id": "b-2", "kind": "bugs", "title": "B2"}}})
	relayout()
	if _, y := column.ScrollOffset(); y != end {
		t.Errorf("a row click on the selected ticket moved Container1 from %d to %d", end, y)
	}
	page.selectTicketRow(inputs.RowActivated{Key: "b-1", Node: &inputs.TreeNode{Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}}})
	relayout()
	if _, y := column.ScrollOffset(); y != 0 {
		t.Errorf("a row click on another ticket left Container1 at offset %d, want 0", y)
	}
}

// The comment deep link selects the ticket (scroll reset) and the
// Discussion reveals the row through Container1.
func TestTickets_CommentDeepLinkRevealsTheRowInTheColumn(t *testing.T) {
	page := newTicketsForLayout(t)
	twoTickets(page)
	addLongBody(t, page)
	setLongComments(page)
	relayout := mountInTabHost(page)
	column := detailColumn(t, page)

	page.openTicketComment("b-1", "c8")
	relayout()
	relayout()

	disc := page.ticketChat.Discussion()
	row := core.FindByID(disc, disc.ID()+".c8.comment-row")
	if row == nil {
		t.Fatal("the Discussion holds no row c8")
	}
	if !within(row.Bounds(), column.Bounds()) {
		t.Errorf("deep-linked row %v lies outside Container1 %v", row.Bounds(), column.Bounds())
	}
}

// A comment arriving while the composer is in view keeps it in view; one
// arriving while the reader is at the top leaves the column alone.
func TestTickets_NewCommentKeepsTheComposerInView(t *testing.T) {
	page := newTicketsForLayout(t)
	twoTickets(page)
	addLongBody(t, page)
	page.selectTicket("b-1")
	src := setLongComments(page)
	relayout := mountInTabHost(page)
	column := detailColumn(t, page)
	composer := composerOf(t, page)

	if _, y := column.ScrollOffset(); y != 0 {
		t.Fatalf("premise: Container1 starts at offset %d", y)
	}
	src.Append(longComment("new-top"))
	relayout()
	if _, y := column.ScrollOffset(); y != 0 {
		t.Errorf("a comment arriving at the top moved Container1 to %d", y)
	}

	scrollToEnd(column)
	if !within(composer.Bounds(), column.Bounds()) {
		t.Fatalf("premise: composer %v is not inside Container1 %v at its end", composer.Bounds(), column.Bounds())
	}
	src.Append(longComment("new-end"))
	relayout()
	if !within(composer.Bounds(), column.Bounds()) {
		t.Errorf("after a comment arrived the composer %v left Container1 %v", composer.Bounds(), column.Bounds())
	}
}
