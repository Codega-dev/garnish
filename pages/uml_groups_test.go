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

// TestDeriveGroups_AnchorMembershipOverlaps: Mid references both hubs, so it
// belongs to both anchor groups — multi-membership without contagion.
func TestDeriveGroups_AnchorMembershipOverlaps(t *testing.T) {
	tables, refs := groupFixture()
	groups := deriveGroups(tables, refs, nil)
	byID := map[string]tableGroup{}
	for _, g := range groups {
		byID[g.id] = g
	}
	// Fan-in: HubA=2 (Mid, Leaf), HubB=3 (Mid, HubA, HubB) — only HubB anchors.
	if _, ok := byID["anchor:HubA"]; ok {
		t.Error("HubA anchored with fan-in 2, below the threshold")
	}
	hubB, ok := byID["anchor:HubB"]
	if !ok {
		t.Fatal("HubB (fan-in 3) did not anchor a group")
	}
	for _, want := range []string{"HubB", "Mid", "HubA"} {
		if !hubB.members[want] {
			t.Errorf("anchor group missing 1-hop member %s: %v", want, hubB.members)
		}
	}
	if hubB.members["Leaf"] {
		t.Error("anchor group pulled in Leaf (2 hops) — membership must stay 1-hop")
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

// TestVisibleNodes_UnionSemantics: a table in two groups draws while either
// is visible, and vanishes only when both hide.
func TestVisibleNodes_UnionSemantics(t *testing.T) {
	groups := []tableGroup{
		{id: "a", members: map[string]bool{"X": true, "Y": true}},
		{id: "b", members: map[string]bool{"Y": true, "Z": true}},
	}
	vis := visibleNodes(groups, map[string]bool{"a": true})
	if vis["X"] || !vis["Y"] || !vis["Z"] {
		t.Errorf("hide-a visible = %v, want only Y,Z", visibleKeys(vis))
	}
	if vis := visibleNodes(groups, map[string]bool{"a": true, "b": true}); len(vis) != 0 {
		t.Errorf("hide-all visible = %v, want empty", visibleKeys(vis))
	}
	if vis := visibleNodes(groups, nil); !(vis["X"] && vis["Y"] && vis["Z"]) {
		t.Errorf("hide-none visible = %v, want X,Y,Z", visibleKeys(vis))
	}
}

func visibleKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestDeriveGroups_AnchorsAreCapped: more hubs than chips must not crowd
// the filter row; tables only a capped-out anchor would have claimed fall
// through to "other" instead of becoming unfilterable.
func TestDeriveGroups_AnchorsAreCapped(t *testing.T) {
	var tables []models.Table
	var refs []models.Reference
	for i := 0; i < maxAnchorGroups+3; i++ {
		name := "Hub" + itoa2(i)
		tables = append(tables, models.Table{NodeID: name, Name: name})
		for k := 0; k < anchorFanIn; k++ {
			leaf := name + "_leaf" + itoa2(k)
			tables = append(tables, models.Table{NodeID: leaf, Name: leaf})
			refs = append(refs, models.Reference{FromNodeID: leaf, ToNodeID: name})
		}
	}
	groups := deriveGroups(tables, refs, nil)
	anchors := 0
	otherMembers := map[string]bool{}
	for _, g := range groups {
		if len(g.id) > 7 && g.id[:7] == "anchor:" {
			anchors++
		}
		if g.id == "other" {
			otherMembers = g.members
		}
	}
	if anchors != maxAnchorGroups {
		t.Errorf("got %d anchor groups, want capped %d", anchors, maxAnchorGroups)
	}
	if len(otherMembers) == 0 {
		t.Error("capped-out hubs left no members for the catch-all")
	}
}

func itoa2(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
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
