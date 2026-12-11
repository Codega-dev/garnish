package widgetschema

import (
	"fmt"
	"sort"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// parityEntry is one widget's names on the two sides of the save boundary:
// the catalog names the inspector lists against the schema names the reader
// and writer persist.
type parityEntry struct {
	widget  string
	catalog []string
	schema  []string
}

// catalogParityProblems compares each entry's catalog field names against
// its schema field names. A catalog name with no same-named schema name is a
// field a designer can edit and a save drops — reported as a problem unless
// the backlog owns it. A backlog key that matches nothing is reported stale,
// so fixing a widget (persisting or dropping the field) deletes its line.
// Both lists are sorted for stable failures.
func catalogParityProblems(entries []parityEntry, backlog map[string]string) (problems, stale []string) {
	mismatch := map[string]bool{}
	for _, e := range entries {
		inSchema := map[string]bool{}
		for _, s := range e.schema {
			inSchema[s] = true
		}
		for _, c := range e.catalog {
			if inSchema[c] {
				continue
			}
			key := e.widget + "." + c
			mismatch[key] = true
			if _, ok := backlog[key]; !ok {
				problems = append(problems, key)
			}
		}
	}
	sort.Strings(problems)
	for key := range backlog {
		if !mismatch[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	return problems, stale
}

// catalogParityBacklog holds the catalog fields with no same-named schema
// field that the designer still lists: each is a field a designer can edit
// and a save drops (or a state-only field that should not be in the
// catalog — deciding which is which is not this gate's job). The backlog is
// shrink-only: TestCatalogParityBacklogIsLive fails for a key that no longer
// mismatches, so a fix deletes its line.
var catalogParityBacklog = map[string]string{
	"ButtonGroup.Checked":       "no schema field; decide whether to persist or drop",
	"Card.Selectable":           "no schema field; decide whether to persist or drop",
	"Chart.BandMinMult":         "no schema field; decide whether to persist or drop",
	"Chart.Branches":            "no schema field; decide whether to persist or drop",
	"Chart.DwellStat":           "no schema field; decide whether to persist or drop",
	"Chart.InsideLabelOver":     "no schema field; decide whether to persist or drop",
	"Chart.NodeGapMult":         "no schema field; decide whether to persist or drop",
	"Chart.NodeWidthFrac":       "no schema field; decide whether to persist or drop",
	"Chart.NodeWidthMult":       "no schema field; decide whether to persist or drop",
	"Chart.ShowColumnLines":     "no schema field; decide whether to persist or drop",
	"Chart.ShowDwell":           "no schema field; decide whether to persist or drop",
	"Chart.SquareNodes":         "no schema field; decide whether to persist or drop",
	"Chart.Variant":             "no schema field; decide whether to persist or drop",
	"Chip.Label":                "no schema field; decide whether to persist or drop",
	"CommandPalette.Filter":     "no schema field; decide whether to persist or drop",
	"Diagram.EdgeLabelsOnHover": "no schema field; decide whether to persist or drop",
	"Diagram.GridSpacing":       "no schema field; decide whether to persist or drop",
	"DigitalClock.StepMinutes":  "no schema field; decide whether to persist or drop",
	"Discussion.Target":         "no schema field; decide whether to persist or drop",
	"Editor.Author":             "no schema field; decide whether to persist or drop",
	"Editor.FlavorKind":         "no schema field; decide whether to persist or drop",
	"Editor.Source":             "no schema field; decide whether to persist or drop",
	"FAB.Label":                 "no schema field; decide whether to persist or drop",
	"FontPicker.FreeSolo":       "no schema field; decide whether to persist or drop",
	"FontPicker.Label":          "no schema field; decide whether to persist or drop",
	"FontPicker.Placeholder":    "no schema field; decide whether to persist or drop",
	"IconDropdown.Selected":     "no schema field; decide whether to persist or drop",
	"NotificationList.Layout":   "no schema field; decide whether to persist or drop",
	"RuleEditor.Density":        "no schema field; decide whether to persist or drop",
	"Slider.ValueLabel":         "no schema field; decide whether to persist or drop",
	"TabView.NonLinear":         "no schema field; decide whether to persist or drop",
}

// liveParityEntries probes the live catalog against the generated schema:
// instantiate each entry with New, look the %T up in the registry, and
// compare AllFields() names with ConfigFields plus BaseWidgetSchema
// ConfigFields names. Entries with no schema are skipped.
func liveParityEntries(t *testing.T) []parityEntry {
	t.Helper()
	var entries []parityEntry
	for _, w := range glimcat.All() {
		if w.New == nil {
			continue
		}
		probe := w.New("p")
		if probe == nil {
			continue
		}
		schema, ok := WidgetRegistry[fmt.Sprintf("%T", probe)]
		if !ok {
			continue
		}
		var cat, sch []string
		for _, f := range w.AllFields() {
			cat = append(cat, f.Name)
		}
		for _, f := range schema.ConfigFields {
			sch = append(sch, f.Name)
		}
		for _, f := range BaseWidgetSchema.ConfigFields {
			sch = append(sch, f.Name)
		}
		entries = append(entries, parityEntry{widget: w.Name, catalog: cat, schema: sch})
	}
	return entries
}

// TestCatalogFieldsAreSchemaFields is the gate that stops catalog fields the
// designer cannot save: every catalog field name must have a same-named
// schema field unless the shrink-only backlog owns it.
//
// Skipped in -short (the probe instantiates every widget); the rule itself is
// pinned under -short by TestCatalogParityProblemsFires on synthetic entries.
func TestCatalogFieldsAreSchemaFields(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short; TestCatalogParityProblemsFires pins the rule on synthetic entries")
	}
	problems, _ := catalogParityProblems(liveParityEntries(t), catalogParityBacklog)
	for _, p := range problems {
		t.Errorf("catalog field %s has no same-named schema field: "+
			"add an exported field or accessor pair to the widget, or rename the catalog entry", p)
	}
}

// TestCatalogParityBacklogIsLive keeps the backlog shrink-only: a backlog key
// that no longer mismatches means the field was persisted or dropped, so its
// line must be deleted.
func TestCatalogParityBacklogIsLive(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short; the live probe instantiates every widget")
	}
	_, stale := catalogParityProblems(liveParityEntries(t), catalogParityBacklog)
	for _, s := range stale {
		t.Errorf("backlog key %s no longer mismatches: delete its line", s)
	}
}

// TestCatalogParityProblemsFires proves the rule fires on a synthetic entry:
// a catalog field with no same-named schema field is reported, the same
// entry with the name in the backlog is silent, and a backlog key that
// matches nothing is reported stale.
func TestCatalogParityProblemsFires(t *testing.T) {
	entries := []parityEntry{{widget: "Widget", catalog: []string{"HasError"}, schema: []string{"Error"}}}

	problems, stale := catalogParityProblems(entries, map[string]string{})
	if len(problems) != 1 || problems[0] != "Widget.HasError" {
		t.Errorf("problems = %v, want [Widget.HasError]", problems)
	}
	if len(stale) != 0 {
		t.Errorf("stale = %v, want none", stale)
	}

	problems, stale = catalogParityProblems(entries, map[string]string{"Widget.HasError": "known"})
	if len(problems) != 0 {
		t.Errorf("backlogged problems = %v, want none", problems)
	}
	if len(stale) != 0 {
		t.Errorf("stale = %v, want none", stale)
	}

	problems, stale = catalogParityProblems(entries, map[string]string{"Widget.Nope": "gone"})
	if len(problems) != 1 || problems[0] != "Widget.HasError" {
		t.Errorf("problems = %v, want [Widget.HasError]", problems)
	}
	if len(stale) != 1 || stale[0] != "Widget.Nope" {
		t.Errorf("stale = %v, want [Widget.Nope]", stale)
	}
}
