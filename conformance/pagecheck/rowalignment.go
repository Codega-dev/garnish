package pagecheck

import (
	"fmt"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layoutcheck"
)

// CheckRowAlignment flags two single items in a horizontal row whose
// alignment-box centres differ by more than layoutcheck.Tolerance pixels.
// It is a thin page-check wrapper over glimmer's layoutcheck.MisalignedRows,
// which owns the alignment-box definition (a button's frame, a field's box
// less its AlignBoxer insets, a TextPainter's single painted line, any
// other widget's bounds) and the skips: multi-line or stacked text, items
// taller than 64px, invisible widgets, and diagram or graph canvases.
//
// A finding names the two items, the row that holds them, and how many
// pixels apart their centres are, so the fix is obvious: align the row.
// Blocking when the sweep is clean — a misaligned row is a visible defect,
// not composition taste.
func CheckRowAlignment(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	for _, f := range layoutcheck.MisalignedRows(root) {
		out = append(out, conformance.Finding{
			File:     name,
			Rule:     conformance.RuleRowAlignment,
			Severity: conformance.Blocking,
			Message:  fmt.Sprintf("widgets %s and %s are %dpx apart in row %s — single items in a row should share a vertical centre (within %dpx); align the row", f.First.ID(), f.Second.ID(), f.Distance, f.Parent.ID(), layoutcheck.Tolerance),
		})
	}
	return out
}
