package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/dispatch"
)

// TestOpenBindingWizard_RoutesEveryWidgetToTheShell: the gear on a Toolbar,
// ButtonGroup, ComboBox, Stepper, Container or Condition opens the one
// binding dialog with the widget's target and that target's rail — there is
// no per-widget wizard left to open instead.
func TestOpenBindingWizard_RoutesEveryWidgetToTheShell(t *testing.T) {
	cases := []struct {
		widget string
		target BindTarget
	}{
		{"Toolbar", TargetToolbar},
		{"ButtonGroup", TargetButtonGroup},
		{"ComboBox", TargetOptions},
		{"Stepper", TargetStepper},
		{"Container", TargetContainer},
		{"Condition", TargetCondition},
	}
	for _, c := range cases {
		t.Run(c.widget, func(t *testing.T) {
			d := newTestDesigner(t)
			newGestureHarness(t, d, 1400, 900)
			doc := models.New()
			doc.AddChild("root", models.NodeJSON{Type: c.widget, ID: "w1"})
			d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

			d.openBindingWizard("w1")
			modal := dispatch.Captured()
			if modal == nil {
				t.Fatal("openBindingWizard did not show a capturing modal")
			}
			ct := findConfigureDataIn(modal)
			if ct == nil {
				t.Fatal("the modal does not host the binding dialog")
			}
			if ct.Target() != c.target {
				t.Fatalf("target = %d, want %d", ct.Target(), c.target)
			}
			var want []string
			for _, s := range BindSteps(c.target) {
				want = append(want, s.Name)
			}
			got := stepLabels(ct)
			if len(got) == 0 {
				t.Fatal("the dialog opened with an empty rail")
			}
			// Steps that need a bound dataset appear as the author binds one, so
			// the opening
			for _, g := range got {
				found := false
				for _, w := range want {
					found = found || g == w
				}
				if !found {
					t.Errorf("rail %v carries %q, which is not in the target's row %v", got, g, want)
				}
			}
		})
	}
}
