package nodeops

import (
	"strconv"
	"testing"

	"example.com/garnish/app/models"
)

// TestAsInterfaceSlice_HandlesStringSlice is the consumer half of the
// "radio group options vanish from the inspector" regression: a []string prop
// (what a live SelectableList's Options is) must normalise to its elements,
// not silently to an empty slice — otherwise the slice editor reads no options
// and overwrites them on the next add.
func TestAsInterfaceSlice_HandlesStringSlice(t *testing.T) {
	got := AsInterfaceSlice([]string{"Option 1", "Option 2"})
	if len(got) != 2 || got[0] != "Option 1" || got[1] != "Option 2" {
		t.Errorf("AsInterfaceSlice([]string) = %#v, want the two elements", got)
	}
}

// TabPageRails owns page content only: Tab-kind rails (plus trailing
// rails past the recorded kinds). Spacers own no child and action menu
// hosts are chrome — both skipped, so a transplant carries pages without
// duplicating chrome or misaligning labels past a spacer.
func TestTabPageRails_SkipsSpacerAndAction(t *testing.T) {
	n := &models.NodeJSON{Type: "TabView", ID: "tv", Props: map[string]interface{}{
		"tabKinds":  []interface{}{"tab", "tab", "spacer", "action"},
		"tabLabels": []interface{}{"A", "B", "", "Menu"},
	}, Children: []models.NodeJSON{
		{Type: "Container", ID: "a"},
		{Type: "Container", ID: "b"},
		{Type: "Container", ID: "menu-host"},
	}}
	rails := TabPageRails(n)
	assertSeq(t, "page rails", intSliceToStrings(rails), []string{"0", "1"})
	if got := TabChildPosAt(n, 0); got != 0 {
		t.Errorf("child at rail 0 = %d, want 0", got)
	}
	if got := TabChildPosAt(n, 1); got != 1 {
		t.Errorf("child at rail 1 = %d, want 1", got)
	}
	// The action rail owns the menu host at child 2, but it is chrome:
	// TabPageRails must not list rail 3.
	if got := TabChildPosAt(n, 3); got != 2 {
		t.Errorf("child at rail 3 = %d, want 2 (menu host, not a page)", got)
	}
}

// TestTabPageRails_PlainRailListsAll pins that a plain rail with no recorded
// kinds treats every rail as a page.
func TestTabPageRails_PlainRailListsAll(t *testing.T) {
	n := &models.NodeJSON{Type: "TabView", ID: "tv", Children: []models.NodeJSON{
		{Type: "Container", ID: "a"},
		{Type: "Container", ID: "b"},
	}}
	rails := TabPageRails(n)
	assertSeq(t, "page rails", intSliceToStrings(rails), []string{"0", "1"})
}

func intSliceToStrings(in []int) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = strconv.Itoa(v)
	}
	return out
}

func assertSeq(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %q, want %q", name, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s[%d] = %q, want %q (full: %q vs %q)", name, i, got[i], want[i], got, want)
		}
	}
}
