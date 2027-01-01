package pages

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestHeaderButtonsActOnTheSelectedPlugin presses Start, Stop and Restart the
// way a person does. Each opens its dialog naming the selected plugin and
// keeps that plugin's id for the confirm. A second wire once passed the
// question text (and "" for Stop) as the id: Start and Restart then failed
// with "switch read failed" and Stop did nothing.
func TestHeaderButtonsActOnTheSelectedPlugin(t *testing.T) {
	for i, verb := range []string{"Start", "Stop", "Restart"} {
		t.Run(verb, func(t *testing.T) {
			p := newPluginsForLayout(t)
			deliverRow(p, pluginRowRecord("id-git", "git", true))
			p.selectPlugin("id-git")

			rail, _ := core.FindByID(p, "ButtonGroup1").(*inputs.ButtonGroup)
			if rail == nil {
				t.Fatal("no ButtonGroup1")
			}
			rail.Button(i).TriggerClick()

			key := "plugin-" + strings.ToLower(verb)
			if dlg, _ := core.FindByID(p, key+"-confirm").(*dialogs.Dialog); dlg == nil || !dlg.IsOpen() {
				t.Fatalf("%s opened no dialog", verb)
			}
			got := p.bounceID
			if verb == "Stop" {
				got = p.confirmID
			}
			if got != "id-git" {
				t.Errorf("%s acts on id %q, want the selected plugin's id-git", verb, got)
			}
			status, _ := core.FindByID(p, key+"-status").(*inputs.Label)
			if status == nil || !strings.Contains(status.Text, `"git"`) {
				t.Errorf("%s dialog text = %v, want it to name git", verb, status)
			}
		})
	}
}
