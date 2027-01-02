package review

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/catalogsnapshot"

	// Every package that registers widgets, because the catalog is populated by
	// init() and a test binary only has what it links. The app links all of
	// these; a test that linked fewer would report a drift that isn't real.
	_ "github.com/ricochet2200/glimmer/charts"
	_ "github.com/ricochet2200/glimmer/datetime"
	_ "github.com/ricochet2200/glimmer/dialogs"
	_ "github.com/ricochet2200/glimmer/dock"
	_ "github.com/ricochet2200/glimmer/editors"
	_ "github.com/ricochet2200/glimmer/files"
	_ "github.com/ricochet2200/glimmer/graphs"
	_ "github.com/ricochet2200/glimmer/inputs"
	_ "github.com/ricochet2200/glimmer/slides"
	_ "github.com/ricochet2200/glimmer/slides/slideedit"
	_ "github.com/ricochet2200/glimmer/uml"
)

// The integration point the whole loop rests on, and the one that fails
// silently: a ticket carries a component path, and if garnish can't turn that
// back into a widget the bug simply never appears. No error, no badge, nothing.
//
// mci builds the path from its BAKED-IN catalogsnapshot
// (grounding.WidgetComponent → "glimmer/<category>/<lowercased name>"); garnish
// resolves it against glimmer's LIVE catalog. Two sources for one fact, so they
// can drift — and a drift shows up as bugs that mysteriously don't show up.
func TestComponentPath_EveryWidgetMCICanNameResolvesBack(t *testing.T) {
	var unresolved []string
	checked := 0
	for _, e := range catalogsnapshot.Entries {
		if e.Category == "" {
			continue // structural entries mci also skips (BaseWidget, …)
		}
		// Exactly what grounding.WidgetComponent emits.
		component := "glimmer/" + e.Category + "/" + strings.ToLower(e.Name)
		checked++

		got, ok := ComponentWidget(component)
		if !ok {
			unresolved = append(unresolved, component+" (no live catalog widget)")
			continue
		}
		if got != e.Name {
			unresolved = append(unresolved, component+" → "+got+", want "+e.Name)
		}
	}
	if checked == 0 {
		t.Fatal("the snapshot is empty — this test is asserting nothing")
	}
	t.Logf("checked %d component paths mci can emit", checked)
	if len(unresolved) > 0 {
		t.Errorf("%d component path(s) mci can put on a ticket do not resolve here, "+
			"so those bugs would never show a badge:\n  %s",
			len(unresolved), strings.Join(unresolved, "\n  "))
	}
}

// The live catalog may legitimately hold widgets mci's snapshot predates — a new
// widget is only a problem in the other direction. This reports the gap rather
// than failing, because it means mci needs a snapshot regen, not that garnish is
// broken.
func TestComponentPath_ReportsWidgetsMCICannotYetName(t *testing.T) {
	known := map[string]bool{}
	for _, e := range catalogsnapshot.Entries {
		known[strings.ToLower(e.Name)] = true
	}
	var missing []string
	for _, w := range catalog.All() {
		if !known[strings.ToLower(w.Name)] {
			missing = append(missing, w.Name)
		}
	}
	if len(missing) > 0 {
		t.Logf("%d widget(s) exist here but not in mci's snapshot, so no ticket can name them "+
			"until glimmer's catalogsnapshot is regenerated: %s",
			len(missing), strings.Join(missing, ", "))
	}
}

// mci falls back to the PACKAGE path for a finding it can't tie to a widget
// ("glimmer/inputs", whose leaf names nothing). Those tickets are real and will
// arrive; they must be reported as unplaceable rather than silently dropped.
func TestComponentWidget_RefusesAPackagePathFallback(t *testing.T) {
	for _, component := range []string{"glimmer/inputs", "glimmer/render", "garnish/pages/theme", ""} {
		if got, ok := ComponentWidget(component); ok {
			t.Errorf("%q resolved to %q — it names no widget and must not badge one", component, got)
		}
	}
}
