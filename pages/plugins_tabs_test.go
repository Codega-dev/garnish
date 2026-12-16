package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Picking a plugin without settings and then one with them used to move the
// Access tab into Configure's place and put Configure's label on it.
func TestPluginTabsKeepTheirPlaces(t *testing.T) {
	p := NewPlugins()
	p.syncConfigTab(0)
	p.syncConfigTab(18)
	for id, want := range map[string]string{
		"pluginTabs_tab_Configure": "Configure 18",
		"pluginTabs_tab_Activity":  "Activity",
		"pluginTabs_tab_Access":    "Access",
	} {
		btn, _ := core.FindByID(p, id).(*inputs.Button)
		if btn == nil {
			t.Errorf("no tab button %s", id)
			continue
		}
		if got := btn.Label.Text; got != want {
			t.Errorf("%s reads %q, want %q", id, got, want)
		}
	}
}
