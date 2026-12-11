package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// TestBindKindFor_ResolvesFromDeclaration checks the wizard routing contract:
// a widget's catalog DataShape decides its flow, with the legacy fallback for
// the selectors that predate theirs. This is the cross-boundary seam the glimmer
// declaration fix landed on — a reverted declaration must fail here, not in the
// inspector gear.
func TestBindKindFor_ResolvesFromDeclaration(t *testing.T) {
	inputs := []catalog.BindInput{{Field: "text", Type: "string", Setter: "SetText"}}
	cases := []struct {
		name string
		e    *catalog.Entry
		node string
		want bindKind
	}{
		{"combo declares options", &catalog.Entry{Type: "ComboBox", Qualifier: "inputs", DataShape: glimcat.DataShapeOptions}, "ComboBox", bindOptions},
		{"label declares value", &catalog.Entry{Type: "Label", Qualifier: "inputs", DataShape: glimcat.DataShapeValue, Inputs: inputs}, "Label", bindValue},
		{"badge declares value", &catalog.Entry{Type: "Badge", Qualifier: "inputs", DataShape: glimcat.DataShapeValue, Inputs: inputs}, "Badge", bindValue},
		{"radio falls back to options", &catalog.Entry{Type: "RadioButton", Qualifier: "inputs"}, "RadioButton", bindOptions},
		{"tree is rows", &catalog.Entry{Type: "Tree", Qualifier: "inputs", DataShape: glimcat.DataShapeRows}, "Tree", bindRows},
		{"inputs fallback is value", &catalog.Entry{Type: "Custom", Qualifier: "inputs", Inputs: inputs}, "Custom", bindValue},
		{"nil is rows", nil, "Tree", bindRows},
	}
	for _, c := range cases {
		if got := bindKindFor(c.e, c.node); got != c.want {
			t.Errorf("%s: bindKindFor = %v, want %v", c.name, got, c.want)
		}
	}
}
