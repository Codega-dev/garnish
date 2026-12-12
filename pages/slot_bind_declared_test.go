package pages

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
)

// countByID walks w's subtree and counts the widgets carrying id.
func countByID(w core.Widget, id string) int {
	n := 0
	if w.ID() == id {
		n++
	}
	for _, ch := range w.Children() {
		n += countByID(ch, id)
	}
	return n
}

// bindMenuEntries opens the declared row's field menu and counts its entries:
// the menu floats on the popup layer, so the newest popover wins.
func bindMenuEntries(t *testing.T, panel core.Widget, rowID string) int {
	t.Helper()
	row, _ := core.FindByID(panel, rowID).(*cards.BindRow)
	if row == nil {
		t.Fatalf("%s: the panel declares no row", rowID)
	}
	btn, _ := core.FindByID(row, "bind-menu").(*inputs.Button)
	if btn == nil {
		t.Fatalf("%s: the row has no menu button", rowID)
	}
	btn.TriggerClick()
	widgets := popup.Widgets()
	for i := len(widgets) - 1; i >= 0; i-- {
		if list, ok := core.FindByID(widgets[i], rowID+"-menu_content_list").(*inputs.Tree); ok {
			return len(list.VisibleNodes())
		}
	}
	t.Fatalf("the %s menu never opened", rowID)
	return 0
}

// TestSlotBinderShowsDeclaredRowsInPanels pins the wire-time contract over a
// real panel: every slot combo hides behind its declared BindRow, the binder
// adds and removes nothing from the panel's child list, and a slot Rebuild
// still drives the row's menu.
func TestSlotBinderShowsDeclaredRowsInPanels(t *testing.T) {
	withComboLayers(t)
	pickers := map[string]cards.SlotPicker{}
	env := cards.BindEnv{
		Dataset: func() *models.Dataset { return nil },
		Table:   func() string { return "" },
		Columns: func(string) []string { return []string{"a", "b"} },
		Slot: func(host core.Widget, comboID, role string, required bool) cards.SlotPicker {
			s := bindRowSlotFactory(host, comboID, role, required)
			if s != nil {
				pickers[comboID] = s
			}
			return s
		},
	}
	panel := cards.NewBoardBindPanel(env)
	plain := cards.NewBoardBindPanel(cards.BindEnv{})
	combos := []string{"BoardTitle", "BoardBadge", "BoardLabels", "BoardAssignees", "BoardColumn"}
	for _, id := range combos {
		if combo, ok := core.FindByID(panel, id).(*inputs.ComboBox); !ok || combo.IsVisible() {
			t.Errorf("%s: the combo should stay and hide once its row shows", id)
		}
		row, ok := core.FindByID(panel, id+"Row").(*cards.BindRow)
		if !ok {
			t.Fatalf("%sRow: the panel declares no row", id)
		}
		if !row.IsVisible() {
			t.Errorf("%sRow: hidden, want visible", id)
		}
		if n := countByID(panel, id+"Row"); n != 1 {
			t.Errorf("%sRow: %d widgets carry that id, want 1", id, n)
		}
	}
	if got, want := childIDs(panel), childIDs(plain); !slices.Equal(got, want) {
		t.Errorf("wired child ids = %v, want the panel's own %v", got, want)
	}
	// BoardTitle is required, so its menu carries exactly the offered fields.
	title := pickers["BoardTitle"]
	if title == nil {
		t.Fatal("the BoardTitle slot was not built")
	}
	for _, tc := range []struct {
		fields []string
		want   int
	}{
		{[]string{"a", "b"}, 2},
		{[]string{"a"}, 1},
		{nil, 0},
	} {
		title.Rebuild("", tc.fields, nil)
		if got := bindMenuEntries(t, panel, "BoardTitleRow"); got != tc.want {
			t.Errorf("Rebuild(%q): menu entries = %d, want %d", tc.fields, got, tc.want)
		}
		if got, want := childIDs(panel), childIDs(plain); !slices.Equal(got, want) {
			t.Fatalf("Rebuild(%q) changed the child ids: %v", tc.fields, got)
		}
	}
}
