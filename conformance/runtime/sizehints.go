package runtime

import (
	"fmt"

	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/render"
)

// minSizeFloor is the smallest sensible intrinsic min on either axis. A widget
// that measures below this under tight constraints has no usable Hints.Min, so
// a shrinking parent can crush it below a legible/clickable size.
const minSizeFloor = 8

// CheckMinSizeFloor constructs each registered widget and measures it under
// tight constraints. Because ClampSize re-applies Hints.Min after the
// max-constraint clamp, the measured size equals the widget's intrinsic min —
// if that is below the floor on an axis, the widget owns no usable size hint.
// Sample content is seeded first, as the clipping check does, so a
// content-sized widget is measured as it looks with content.
// Exemptions are keyed by widget Name (e.g. "Divider", "Spacer").
//
// Overlay widgets (dialogs, menus, tooltips) are skipped, like clipping and
// claims-offered-height: the system positions them in the overlay pass and no
// parent can shrink them, so a min-size floor is not meaningful for them.
//
// Requires the catalog to be populated (CI blank-imports the glimmer widget
// packages). Construction/measure panics are recovered and skipped — widget
// soundness is covered by glimmer's draw-idempotency test.
func CheckMinSizeFloor(cfg conformance.Config) []conformance.Finding {
	return checkMinSizeFloor(cfg, glimcat.All(), conformance.ConstructorLocations(cfg))
}

func checkMinSizeFloor(cfg conformance.Config, widgets []glimcat.Widget, loc map[string]conformance.SrcLoc) []conformance.Finding {
	var out []conformance.Finding
	for _, w := range widgets {
		if w.New == nil || w.Overlay || cfg.Exempt(conformance.RuleMinSize, w.Name) {
			continue
		}
		sz, ok, starterErr := measureTiny(w)
		if starterErr != nil {
			out = append(out, starterFinding(conformance.RuleMinSize, conformance.Advisory, w, starterErr, loc)...)
			continue
		}
		if !ok {
			continue
		}
		if sz.W >= minSizeFloor && sz.H >= minSizeFloor {
			continue
		}
		file, line := "catalog:"+w.Name, 0
		if l, ok := loc[w.Constructor]; ok {
			file, line = l.File, l.Line
		}
		out = append(out, conformance.Finding{
			File: file, Line: line, Rule: conformance.RuleMinSize, Severity: conformance.Advisory,
			Message: fmt.Sprintf("widget %s (%s) collapses to %dx%d under tight constraints — set Hints.Min via SetMinSize so a shrinking parent can't crush it below a legible size",
				w.Name, w.Constructor, sz.W, sz.H),
		})
	}
	return out
}

// measureTiny constructs the widget (Starter applied, via
// constructWithStarter) and measures it with a 1x1 max constraint.
// ok=false if construction or measurement panics; starterErr reports a
// Starter failure so the caller reports it as a finding.
func measureTiny(w glimcat.Widget) (sz render.Size, ok bool, starterErr error) {
	defer func() {
		if r := recover(); r != nil {
			sz, ok, starterErr = render.Size{}, false, nil
		}
	}()
	widget, err := constructWithStarter(w, "min-size-"+w.Name)
	if err != nil {
		return render.Size{}, false, starterError(err)
	}
	sz = widget.Measure(render.Constraints{MinW: 0, MinH: 0, MaxW: 1, MaxH: 1})
	return sz, true, nil
}
