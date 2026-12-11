package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// TestRoundTrip_SharedStaticList is the slice-1 gate: two RadioButtons that
// display ONE shared static label list survive a save→reload. The list is a
// static Dataset (StaticItems, no query Op) whose Targets name both radios; the
// emitted bindData builds one data.NewStrings and SetSources both — and the
// dataset var (items + targets) round-trips.
func TestRoundTrip_SharedStaticList(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "RadioButton", ID: "kind-a"})
	doc.AddChild("root", models.NodeJSON{Type: "RadioButton", ID: "kind-b"})
	doc.Datasets = []models.Dataset{{
		Name:        "ticketKinds",
		StaticItems: []string{"Bugs", "Features", "Chores"},
		Targets:     []string{"kind-a", "kind-b"},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var BoardTicketKindsDataset = models.Dataset{",
		// gofmt aligns the struct keys, so match the value literals (and the keys
		// separately) rather than a fixed key-to-value gap.
		"StaticItems:",
		`[]string{"Bugs", "Features", "Chores"}`,
		"Targets:",
		`[]string{"kind-a", "kind-b"}`,
		"ticketKindsStrings := data.NewStrings(BoardTicketKindsDataset.StaticItems...)",
		"kind_a.SetSource(ticketKindsStrings)",
		"kind_b.SetSource(ticketKindsStrings)",
		`"github.com/ricochet2200/glimmer/data"`, // import auto-added
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}
	// A shared static list needs no server plumbing.
	if strings.Contains(got, "gqlsource.") {
		t.Errorf("static list must not emit a server source:\n%s", got)
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("expected 1 dataset after round-trip, got %d", len(parsed.Datasets))
	}
	ds := parsed.Datasets[0]
	if !ds.IsStatic() {
		t.Errorf("dataset lost its static shape: %+v", ds)
	}
	assertStrSlice(t, "StaticItems", ds.StaticItems, []string{"Bugs", "Features", "Chores"})
	assertStrSlice(t, "Targets", ds.Targets, []string{"kind-a", "kind-b"})
	// The widget tree is untouched — bindData is regenerated, not parsed.
	if len(parsed.Root.Children) != 2 {
		t.Errorf("widget tree should still have 2 radios, got %d", len(parsed.Root.Children))
	}
}

// TestRoundTrip_SharedStaticList_DropsDeadTarget confirms a target that no
// longer resolves to a string-source widget is pruned, so the emitted SetSource
// never references a missing widget var.
func TestRoundTrip_SharedStaticList_DropsDeadTarget(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "RadioButton", ID: "live"})
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "not-a-list"}) // no SetSource(string)
	doc.Datasets = []models.Dataset{{
		Name:        "kinds",
		StaticItems: []string{"A", "B"},
		Targets:     []string{"live", "not-a-list", "ghost"},
	}}
	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "live.SetSource(") {
		t.Errorf("live radio should be bound:\n%s", got)
	}
	for _, bad := range []string{"not_a_list.SetSource", "ghost.SetSource"} {
		if strings.Contains(got, bad) {
			t.Errorf("dead target should be pruned, found %q:\n%s", bad, got)
		}
	}
}

func assertStrSlice(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v (index %d)", name, got, want, i)
		}
	}
}
