package issuetracker

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func layOut(t *testing.T, root core.Widget) {
	t.Helper()
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { core.FireUnmount(root) })
	root.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
}

func label(root core.Widget, id string) string {
	return core.FindByID(root, id).(*inputs.Label).Text
}

// TestCreateAddsAChildIssue: Create and Add child issue both append a row and
// the "n of m done" summary follows the rows.
func TestCreateAddsAChildIssue(t *testing.T) {
	d := NewIssueDetail()
	layOut(t, d)
	table := core.FindByID(d, "issue-children-table").(*inputs.Tree)
	before := len(table.VisibleNodes())
	core.FindByID(d, "issue-create").(*inputs.Button).TriggerClick()
	core.FindByID(d, "issue-add-child").(*inputs.Button).TriggerClick()
	if got := len(table.VisibleNodes()); got != before+2 {
		t.Fatalf("rows = %d, want %d", got, before+2)
	}
	if got := label(d, "issue-children-done"); got != "3 of 9 done" {
		t.Errorf("summary = %q, want %q", got, "3 of 9 done")
	}
	if got := label(d, "issue-f-updated-val"); got != "just now" {
		t.Errorf("Updated = %q, want just now", got)
	}
}

// TestActivatingAChildAdvancesItsStatus: To Do -> In Progress -> Done, and the
// done count follows.
func TestActivatingAChildAdvancesItsStatus(t *testing.T) {
	d := NewIssueDetail()
	layOut(t, d)
	table := core.FindByID(d, "issue-children-table").(*inputs.Tree)
	src := table.Source().(*inputs.SliceSource[child])
	key := inputs.RowKey("ORB-148") // To Do
	for i := 0; i < 2; i++ {
		d.advanceChild(inputs.RowActivated{Key: key})
	}
	var status string
	for _, c := range src.Items {
		if inputs.RowKey(c.Key) == key {
			status = c.Status
		}
	}
	if status != "Done" {
		t.Fatalf("status after two activations = %q, want Done", status)
	}
	if got := label(d, "issue-children-done"); got != "4 of 7 done" {
		t.Errorf("summary = %q, want %q", got, "4 of 7 done")
	}
}

// TestMoreMenuRowsRun: every row of the "more" menu has a handler, and each
// one changes something on the page.
func TestMoreMenuRowsRun(t *testing.T) {
	d := NewIssueDetail()
	layOut(t, d)
	more := core.FindByID(d, "issue-more").(*inputs.Button)
	if len(more.Menu) == 0 {
		t.Fatal("the more menu has no rows")
	}
	for _, item := range more.Menu {
		if item.OnClick == nil {
			t.Errorf("menu row %q has no handler", item.Label)
		}
	}
	chip := core.FindByID(d, "issue-watching").(*inputs.Chip)
	if chip.IsVisible() {
		t.Fatal("Watching chip should start hidden")
	}
	more.Menu[0].OnClick()
	if !chip.IsVisible() {
		t.Error("Watch did not show the Watching chip")
	}
	more.Menu[1].OnClick()
	if got := core.FindByID(d, "issue-status").(*inputs.ComboBox).Value(); got != "Done" {
		t.Errorf("status after Mark as done = %q, want Done", got)
	}
}

// TestBellMarksNotificationsRead hides the count badge on both pages.
func TestBellMarksNotificationsRead(t *testing.T) {
	d := NewIssueDetail()
	layOut(t, d)
	core.FindByID(d, "issue-notify").(*inputs.Button).TriggerClick()
	if core.FindByID(d, "issue-notify-count").(*inputs.Badge).IsVisible() {
		t.Error("detail: badge still visible after reading notifications")
	}
	b := NewIssueBoard()
	layOut(t, b)
	core.FindByID(b, "board-notify").(*inputs.Button).TriggerClick()
	if core.FindByID(b, "board-notify-count").(*inputs.Badge).IsVisible() {
		t.Error("board: badge still visible after reading notifications")
	}
}

// TestBoardCreateAndCompleteSprint: Create puts a card in the To Do lane and
// Complete sprint marks the sprint chip.
func TestBoardCreateAndCompleteSprint(t *testing.T) {
	b := NewIssueBoard()
	layOut(t, b)
	kb := core.FindByID(b, "board-kanban").(*inputs.Kanban)
	kb.Update()
	before := len(kb.Cards())
	core.FindByID(b, "board-create").(*inputs.Button).TriggerClick()
	kb.Update()
	if got := len(kb.Cards()); got != before+1 {
		t.Fatalf("board cards = %d, want %d", got, before+1)
	}
	if got := label(b, "board-count"); got != "19 issues" {
		t.Errorf("count = %q, want 19 issues", got)
	}
	core.FindByID(b, "board-complete").(*inputs.Button).TriggerClick()
	if core.FindByID(b, "board-complete").(*inputs.Button).IsVisible() {
		t.Error("Complete sprint stays visible after completing")
	}
}

// TestDetailEveryTab draws the detail page 1440x1500 with each activity tab
// selected (light and dark); written only when REFSCREEN_OUT names a directory.
func TestDetailEveryTab(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	const h = 1500
	for _, mode := range []struct {
		name string
		th   *theme.Theme
	}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
		theme.SetTheme(mode.th)
		d := NewIssueDetail()
		tabs := core.FindByID(d, "issue-activity-tabs").(*inputs.TabView)
		for i := 0; i < tabs.RailLen(); i++ {
			tabs.Select(i)
			d.Measure(render.Constraints{MaxW: pageW, MaxH: h})
			d.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: h})
			surf := canvas.NewCPUSurface(pageW, h)
			surf.FillRect(image.Rect(0, 0, pageW, h), theme.Active().Tokens.Surface)
			d.Draw(surf)
			f, err := os.Create(filepath.Join(out, fmt.Sprintf("issuedetail-tab%d-%s.png", i, mode.name)))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, surf.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
		core.FireUnmount(d)
	}
}
