package issuetracker

import (
	"fmt"
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// IssueBoard is the reference sprint-board page: its child tree is declared in
// issue_board.glimmer.go, its cards come from CardsSource.
//
// **invariant:** NewIssueBoard always returns a fully built page — Build
// (which binds data) has run, so a caller never sees an empty board.
type IssueBoard struct {
	*core.BaseWidget
	cards   *inputs.SliceSource[card] // the one source CardsSource serves, kept so Create can append to it
	created int                       // cards added with Create this session
}

// NewIssueBoard builds the page. Nullary, so the designer canvas can
// construct it.
func NewIssueBoard() *IssueBoard {
	b := &IssueBoard{BaseWidget: core.NewBaseWidget("issue-board")}
	b.Build()
	return b
}

// card is one board issue.
type card struct {
	Key, Title, Priority, Status string
	Labels, Assignees            []string
}

var sampleCards = []card{
	{"ORB-142", "Promo code rejected at checkout", "High", "doing", []string{"checkout", "bug"}, []string{"DW"}},
	{"ORB-146", "Show rejection reason in banner", "Medium", "doing", []string{"checkout"}, []string{"DW"}},
	{"ORB-147", "Add cart/promo contract test", "Medium", "doing", []string{"testing"}, []string{"AC"}},
	{"ORB-150", "Saved cards vanish after reset", "High", "doing", []string{"payments"}, []string{"PS"}},
	{"ORB-148", "Backfill orders, notify support", "Low", "todo", []string{"support"}, []string{"ML"}},
	{"ORB-149", "Document eligibility rules", "Low", "todo", []string{"docs"}, nil},
	{"ORB-151", "Guest checkout skips validation", "High", "todo", []string{"checkout"}, []string{"PS"}},
	{"ORB-152", "Tax rounds down on multi-currency", "Medium", "todo", []string{"payments"}, []string{"ML"}},
	{"ORB-153", "Stale total in confirmation email", "Medium", "todo", []string{"email"}, nil},
	{"ORB-154", "Remove legacy coupon endpoint", "Low", "todo", []string{"cleanup"}, []string{"AC"}},
	{"ORB-155", "Apple Pay closes on 3DS challenge", "High", "review", []string{"payments", "ios"}, []string{"PS"}},
	{"ORB-156", "Cart badge off by one after merge", "Low", "review", []string{"checkout"}, []string{"DW"}},
	{"ORB-157", "Rate-limit promo lookup", "Medium", "review", []string{"security"}, []string{"ML"}},
	{"ORB-143", "Reproduce rejection in a fixture", "High", "done", []string{"testing"}, []string{"DW"}},
	{"ORB-144", "Audit promo eligibility rules", "High", "done", []string{"promo"}, []string{"ML"}},
	{"ORB-145", "Specific error code from promo", "Medium", "done", []string{"promo"}, []string{"PS"}},
	{"ORB-158", "Upgrade payment SDK to 4.2", "Low", "done", []string{"payments"}, []string{"AC"}},
	{"ORB-159", "Fix focus ring on the pay button", "Low", "done", []string{"a11y"}, []string{"DW"}},
}

// CardsSourceColumns is the design-time field menu for CardsSource.
func (b *IssueBoard) CardsSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Title", Field: "title"}, {Title: "Badge", Field: "badge"},
		{Title: "Labels", Field: "labels"}, {Title: "Assignees", Field: "assignees"},
		{Title: "Status", Field: "status"},
	}
}

// CardsSource serves the board's cards as rows; the Board mapping projects
// them onto lanes. It serves one source for the page's life, so a card added
// later reaches the board that is bound to it.
func (b *IssueBoard) CardsSource() inputs.DataSource {
	if b.cards == nil {
		b.cards = cardSource(slices.Clone(sampleCards))
	}
	return b.cards
}

func cardSource(items []card) *inputs.SliceSource[card] {
	return &inputs.SliceSource[card]{
		Items: items,
		Key:   func(c card) inputs.RowKey { return inputs.RowKey(c.Key) },
		Row: func(c card) inputs.Row {
			return inputs.Row{
				Key:   inputs.RowKey(c.Key),
				Label: c.Title,
				Record: map[string]any{
					"title": c.Title, "badge": c.Key + " " + c.Priority, "labels": c.Labels,
					"assignees": c.Assignees, "status": c.Status,
				},
			}
		},
	}
}

// NavSourceColumns is the design-time column menu for NavSource.
func (b *IssueBoard) NavSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{{Title: "Name", Field: "label"}}
}

// NavSource serves the sidebar navigation rows (the same list as the detail page).
func (b *IssueBoard) NavSource() inputs.DataSource {
	return navSource()
}

// selectCard narrates the selected card in the issue counter.
func (b *IssueBoard) selectCard(key string) {
	if l, ok := core.FindByID(b, "board-count").(*inputs.Label); ok {
		l.SetText(key + " opened")
	}
}

// createCard is the Create button's handler: it adds a To Do card to the
// board's source and updates the issue counter.
func (b *IssueBoard) createCard() {
	b.CardsSource()
	b.created++
	b.cards.Append(card{
		Key:      fmt.Sprintf("ORB-%d", 159+b.created),
		Title:    "New issue",
		Priority: "Medium",
		Status:   "todo",
		Labels:   []string{"new"},
	})
	if l, ok := core.FindByID(b, "board-count").(*inputs.Label); ok {
		l.SetText(fmt.Sprintf("%d issues", len(b.cards.Items)))
	}
}

// readNotifications is the bell's handler: it marks the notifications read.
func (b *IssueBoard) readNotifications() {
	if badge, ok := core.FindByID(b, "board-notify-count").(*inputs.Badge); ok {
		badge.SetCount(0)
		badge.SetVisible(false)
	}
}

// completeSprint is the Complete sprint button's handler: it marks the sprint
// chip completed and takes the button away.
func (b *IssueBoard) completeSprint() {
	if chip, ok := core.FindByID(b, "board-sprint").(*inputs.Chip); ok {
		chip.SetText("Sprint completed")
		chip.Icon = "check"
	}
	if btn, ok := core.FindByID(b, "board-complete").(*inputs.Button); ok {
		btn.SetVisible(false)
	}
}
