package pages

import (
	"reflect"
	"testing"
	"time"

	"example.com/garnish/app/models"
)

// TestTogglePin_PersistsSortedToDoc: pin toggles write the pin set to the
// document synchronously (sorted, so the project file stays deterministic),
// and unpinning drops just that ID.
func TestTogglePin_PersistsSortedToDoc(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)

	u.togglePin("C")
	u.togglePin("A")
	if u.saveTimer != nil {
		u.saveTimer.Stop()
	}
	if !reflect.DeepEqual(doc.Pinned, []string{"A", "C"}) {
		t.Fatalf("doc.Pinned = %v, want sorted [A C]", doc.Pinned)
	}

	u.togglePin("A")
	if u.saveTimer != nil {
		u.saveTimer.Stop()
	}
	if !reflect.DeepEqual(doc.Pinned, []string{"C"}) {
		t.Fatalf("after unpin doc.Pinned = %v, want [C]", doc.Pinned)
	}
	if got := umlStatus(u); got != "Unpinned A." {
		t.Errorf("status = %q, want the unpin confirmation", got)
	}
}

// TestTogglePin_DebouncesSave: the project save waits for a quiet spell —
// pin toggles persist to the document synchronously, but the disk write
// coalesces exactly like the group-filter save.
func TestTogglePin_DebouncesSave(t *testing.T) {
	oldSave := filterSaveDebounce
	filterSaveDebounce = 20 * time.Millisecond
	defer func() { filterSaveDebounce = oldSave }()

	doc := models.New()
	u := filterFixture(t, doc)
	saves := 0
	u.onSave = func() { saves++ }

	u.togglePin("A")
	u.togglePin("B")
	if saves != 0 {
		t.Fatalf("toggles saved synchronously %d times; the write must wait", saves)
	}
	if len(doc.Pinned) != 2 {
		t.Fatalf("doc.Pinned = %v, want both toggles persisted in memory", doc.Pinned)
	}
	time.Sleep(150 * time.Millisecond)
	u.Update()
	if saves != 1 {
		t.Errorf("burst saved %d times, want exactly 1 coalesced write", saves)
	}
}

// TestPinnedNode_SurvivesAutoArrange: a pinned card keeps its position
// through an explicit Auto arrange while the free cards still lay out.
func TestPinnedNode_SurvivesAutoArrange(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	g := u.binder.diagram.Graph()

	// Park B far away, syncing the document exactly as a real drag does.
	g.SetNodePosition("B", 10000, 20000)
	for j := range u.doc.Tables {
		if u.doc.Tables[j].NodeID == "B" {
			u.doc.Tables[j].X, u.doc.Tables[j].Y = 10000, 20000
		}
	}
	u.togglePin("B")
	if u.saveTimer != nil {
		u.saveTimer.Stop()
	}

	u.autoArrange()

	if n := g.Node("B"); n == nil || n.X != 10000 || n.Y != 20000 {
		t.Fatalf("pinned B moved by auto-arrange: got %v, want (10000,20000)", n)
	}
	for j := range u.doc.Tables {
		if u.doc.Tables[j].NodeID == "B" && (u.doc.Tables[j].X != 10000 || u.doc.Tables[j].Y != 20000) {
			t.Fatalf("pinned B's document position moved: %+v", u.doc.Tables[j])
		}
	}
	if a, c := g.Node("A"), g.Node("C"); a == nil || c == nil {
		t.Fatal("free nodes missing after auto-arrange")
	} else if a.X == 0 && a.Y == 0 && c.X == 0 && c.Y == 0 {
		t.Error("free nodes were not arranged (both still at origin)")
	}
}

// TestPinnedSet_IgnoresStaleIDs: persisted pins whose node is gone (a
// renamed table) never reach the layered options — they linger harmlessly
// in the file instead of erroring the arrange.
func TestPinnedSet_IgnoresStaleIDs(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	doc.Pinned = []string{"A", "ghost-table"}

	set := u.pinnedSet()
	if len(set) != 1 || !set["A"] {
		t.Fatalf("pinnedSet() = %v, want only the live node A", set)
	}
}
