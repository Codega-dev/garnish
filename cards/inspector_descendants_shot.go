//go:build shots

package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// InspectorDescendantsShot is the inspector over a Tree pinned to the
// Strata variant: the Descendants table lists the variant's three cell
// fields (border, ink, gap) with live editors, below the empty
// Fields/Features/Style tables. It proves the virtual-child path
// end to end in one frame — variant Descendants enumerated, values
// read, editors built.
func InspectorDescendantsShot() core.Widget {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Tree", ID: "grid", Props: map[string]interface{}{"VariantName": "Strata"}})
	return in
}
