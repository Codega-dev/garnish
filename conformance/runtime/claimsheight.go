package runtime

import (
	"fmt"

	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// CheckClaimsOfferedHeight constructs each registered widget and measures it
// under two heights. A widget whose Measure reports the height it is offered
// claims all the room in a vertical stack before stretch weights are
// considered, pushing its siblings out — the host that wants it to fill gives
// it a vertical stretch weight instead, so Measure must state the widget's own
// height. Exemptions are keyed by widget Name (e.g. "Backdrop", "Drawer").
//
// Requires the catalog to be populated (CI blank-imports the glimmer widget
// packages). Construction/measure panics are recovered and skipped — widget
// soundness is covered by glimmer's draw-idempotency test.
func CheckClaimsOfferedHeight(cfg conformance.Config) []conformance.Finding {
	return checkClaimsOfferedHeight(cfg, glimcat.All(), conformance.ConstructorLocations(cfg))
}

func checkClaimsOfferedHeight(cfg conformance.Config, widgets []glimcat.Widget, loc map[string]conformance.SrcLoc) []conformance.Finding {
	var out []conformance.Finding
	for _, w := range widgets {
		if w.New == nil || w.Overlay || cfg.Exempt(conformance.RuleClaimsHeight, w.Name) {
			continue
		}
		h1, h2, ok, starterErr := measureOffered(w)
		if starterErr != nil {
			out = append(out, starterFinding(conformance.RuleClaimsHeight, conformance.Blocking, w, starterErr, loc)...)
			continue
		}
		if !ok {
			continue
		}
		if h2 <= h1 {
			continue
		}
		file, line := "catalog:"+w.Name, 0
		if l, ok := loc[w.Constructor]; ok {
			file, line = l.File, l.Line
		}
		out = append(out, conformance.Finding{
			File: file, Line: line, Rule: conformance.RuleClaimsHeight, Severity: conformance.Blocking,
			Message: fmt.Sprintf("widget %s (%s) reports %d when offered 1200 and %d when offered 2400 — Measure must state the widget's own height; a host that wants it to fill gives it a vertical stretch weight",
				w.Name, w.Constructor, h1, h2),
		})
	}
	return out
}

// CheckClaimsHeight drives one constructed widget at the two offered heights
// and reports it when it reports a larger height when offered more.
func CheckClaimsHeight(w core.Widget, name string) []conformance.Finding {
	h1, h2, ok := measureHeights(w)
	if !ok || h2 <= h1 {
		return nil
	}
	return []conformance.Finding{{
		Rule: conformance.RuleClaimsHeight, Severity: conformance.Blocking,
		Message: fmt.Sprintf("widget %s reports %d when offered 1200 and %d when offered 2400 — Measure must state the widget's own height; a host that wants it to fill gives it a vertical stretch weight",
			name, h1, h2),
	}}
}

// measureOffered constructs the widget (Starter applied, via
// constructWithStarter) and measures it with MaxH 1200 and MaxH 2400.
// ok=false if construction or measurement panics; starterErr reports a
// Starter failure so the caller reports it as a finding.
func measureOffered(w glimcat.Widget) (h1, h2 int, ok bool, starterErr error) {
	defer func() {
		if r := recover(); r != nil {
			h1, h2, ok, starterErr = 0, 0, false, nil
		}
	}()
	widget, err := constructWithStarter(w, "claims-height-"+w.Name)
	if err != nil {
		return 0, 0, false, starterError(err)
	}
	h1, h2, ok = measureHeights(widget)
	return h1, h2, ok, nil
}

// measureHeights measures an already-constructed widget at the two offered
// heights. ok=false if measurement panics.
func measureHeights(widget core.Widget) (h1, h2 int, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			h1, h2, ok = 0, 0, false
		}
	}()
	sz1 := widget.Measure(render.Constraints{MaxW: 600, MaxH: 1200})
	sz2 := widget.Measure(render.Constraints{MaxW: 600, MaxH: 2400})
	return sz1.H, sz2.H, true
}
