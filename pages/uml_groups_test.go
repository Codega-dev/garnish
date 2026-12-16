package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

// TestParseFragments_AttributesBlocksToMarkers: markers delimit fragments;
// blocks travel with the marker above them.
func TestParseFragments_AttributesBlocksToMarkers(t *testing.T) {
	dsl := "# Code generated\n\n# --- core-auth.dsl ---\n\ntable Users {\n}\n\n# --- mci.dsl ---\n\nticket Bugs {\n}\n"
	got := parseFragments(dsl)
	if len(got["core-auth"]) != 1 || got["core-auth"][0] != "Users" {
		t.Errorf("core-auth = %v, want [Users]", got["core-auth"])
	}
	if len(got["mci"]) != 1 || got["mci"][0] != "Bugs" {
		t.Errorf("mci = %v, want [Bugs]", got["mci"])
	}
}

// TestParseFragments_NoMarkersReturnsNil: marker-less text (pre-fragment
// deployments) must read as "no fragment signal", not one empty group.
func TestParseFragments_NoMarkersReturnsNil(t *testing.T) {
	if got := parseFragments("table A {\n}\ntable B {\n}\n"); got != nil {
		t.Errorf("marker-less DSL parsed as %v, want nil", got)
	}
}

// groupFixture builds a diamond: HubA ← Mid → HubB, plus an isolated Leaf.
// Fan-in is faked through refs; names double as NodeIDs.
func groupFixture() ([]models.Table, []models.Reference) {
	names := []string{"HubA", "HubB", "Mid", "Leaf"}
	var tables []models.Table
	for _, n := range names {
		tables = append(tables, models.Table{NodeID: n, Name: n})
	}
	refs := []models.Reference{
		{FromNodeID: "Mid", ToNodeID: "HubA"},
		{FromNodeID: "Leaf", ToNodeID: "HubA"},
		{FromNodeID: "Mid", ToNodeID: "HubB"},
		{FromNodeID: "HubA", ToNodeID: "HubB"},
		{FromNodeID: "HubB", ToNodeID: "HubB"},
	}
	return tables, refs
}

// TestDeriveGroupsFragmentsAndOtherOnly: no hub group is ever produced,
// however dense the FK graph; every table lands in a fragment group or
// "other".
func TestDeriveGroupsFragmentsAndOtherOnly(t *testing.T) {
	tables, refs := groupFixture()
	// Pile extra fan-in onto HubB: under the old hub-group rules it would
	// have anchored a group claiming itself and its neighbours.
	for i := 0; i < 5; i++ {
		leaf := "Extra" + string(rune('A'+i))
		tables = append(tables, models.Table{NodeID: leaf, Name: leaf})
		refs = append(refs, models.Reference{FromNodeID: leaf, ToNodeID: "HubB"})
	}
	fragments := map[string][]string{"mci": {"Mid"}, "core-auth": {"HubA"}}
	groups := deriveGroups(tables, refs, fragments)
	seen := map[string]bool{}
	for _, g := range groups {
		if len(g.id) >= 7 && g.id[:7] == "anchor:" {
			t.Errorf("deriveGroups produced hub group %q", g.id)
		}
		if g.id != "other" && (len(g.id) < 5 || g.id[:5] != "frag:") {
			t.Errorf("unexpected group id %q, want frag:<name> or other", g.id)
		}
		for id := range g.members {
			seen[id] = true
		}
	}
	for _, tbl := range tables {
		if !seen[tbl.NodeID] {
			t.Errorf("table %s landed in no group", tbl.NodeID)
		}
	}
	other := map[string]bool{}
	for _, g := range groups {
		if g.id == "other" {
			other = g.members
		}
	}
	for _, want := range []string{"HubB", "Leaf"} {
		if !other[want] {
			t.Errorf("other missing unclaimed %s: %v", want, other)
		}
	}
	if other["Mid"] || other["HubA"] {
		t.Errorf("other claimed fragment tables Mid/HubA: %v", other)
	}
}

// TestDeriveGroups_FragmentsIsolatePluginTables: fragment members form their
// own group and never leak into anchor expansion (tested via exclusion when
// the fixture gains fragment coverage below).
func TestDeriveGroups_FragmentGroupAndCatchAll(t *testing.T) {
	tables, refs := groupFixture()
	fragments := map[string][]string{"mci": {"Mid"}}
	groups := deriveGroups(tables, refs, fragments)
	byID := map[string]tableGroup{}
	for _, g := range groups {
		byID[g.id] = g
	}
	mci, ok := byID["frag:mci"]
	if !ok {
		t.Fatal("fragment mci produced no group")
	}
	if len(mci.members) != 1 || !mci.members["Mid"] {
		t.Errorf("frag:mci = %v, want exactly [Mid]", mci.members)
	}
	if mci.label != "mci" {
		t.Errorf("fragment label = %q, want mci", mci.label)
	}
	other, ok := byID["other"]
	if !ok {
		t.Fatal("unclaimed tables produced no catch-all group")
	}
	if !other.members["Leaf"] {
		t.Errorf("catch-all missing isolated Leaf: %v", other.members)
	}
	if other.members["Mid"] {
		t.Errorf("catch-all claimed Mid, which a fragment owns: %v", other.members)
	}
}

// TestVisibleNodes_UnionSemantics: a table draws iff a shown group claims
// it or it is individually shown — shown tables draw whatever their groups.
func TestVisibleNodes_UnionSemantics(t *testing.T) {
	groups := []tableGroup{
		{id: "a", members: map[string]bool{"X": true, "Y": true}},
		{id: "b", members: map[string]bool{"Y": true, "Z": true}},
	}
	vis := visibleNodes(groups, map[string]bool{"a": true}, nil)
	if !vis["X"] || !vis["Y"] || vis["Z"] {
		t.Errorf("show-a visible = %v, want X,Y", visibleKeys(vis))
	}
	if vis := visibleNodes(groups, nil, nil); len(vis) != 0 {
		t.Errorf("show-none visible = %v, want empty", visibleKeys(vis))
	}
	if vis := visibleNodes(groups, nil, map[string]bool{"Z": true}); len(vis) != 1 || !vis["Z"] {
		t.Errorf("shown-table visible = %v, want only Z", visibleKeys(vis))
	}
	if vis := visibleNodes(groups, map[string]bool{"a": true, "b": true}, nil); !(vis["X"] && vis["Y"] && vis["Z"]) {
		t.Errorf("show-all visible = %v, want X,Y,Z", visibleKeys(vis))
	}
}

func visibleKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestFragmentLabel_StripsCorePrefix: file organisation is not meaning.
func TestFragmentLabel_StripsCorePrefix(t *testing.T) {
	if got := fragmentLabel("core-auth"); got != "auth" {
		t.Errorf("label = %q, want auth", got)
	}
	if got := fragmentLabel("mci"); got != "mci" {
		t.Errorf("label = %q, want mci", got)
	}
}
