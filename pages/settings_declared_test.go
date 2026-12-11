package pages

import (
	"slices"
	"testing"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func settingsChildIDs(t *testing.T, s *Settings) []string {
	t.Helper()
	c, ok := core.FindByID(s, "Container1").(*inputs.Container)
	if !ok || c == nil {
		t.Fatal("Container1 missing")
	}
	var ids []string
	for _, ch := range c.Children() {
		ids = append(ids, ch.ID())
	}
	return ids
}

// TestSettingsDeclaresChatSwitch pins that Build declares the ask-first
// switch, Wire never duplicates it, and one click saves exactly once.
func TestSettingsDeclaresChatSwitch(t *testing.T) {
	pointSettingsAt(t, "http://example.invalid")
	s := NewSettings()
	ids := settingsChildIDs(t, s)
	want := []string{"settings-expert-ask-first-label", "settings-expert-ask-first-helper", "settings-expert-ask-first"}
	if len(ids) < 3 || !slices.Equal(ids[len(ids)-3:], want) {
		t.Fatalf("last three children = %v, want %v", ids, want)
	}
	s.Wire()
	if got := settingsChildIDs(t, s); !slices.Equal(got, ids) {
		t.Fatalf("children after second Wire = %v, want %v", got, ids)
	}
	sw, ok := core.FindByID(s, "settings-expert-ask-first").(*inputs.ButtonGroup)
	if !ok || sw == nil {
		t.Fatal("switch group missing")
	}
	saves := 0
	sw.SubscribeChanged(func(int) {
		saves++
	})
	on, ok := core.FindByID(s, "settings_expert_ask_first_btn_1").(*inputs.Button)
	if !ok || on == nil {
		t.Fatal("On button missing")
	}
	on.TriggerClick()
	if saves != 1 {
		t.Fatalf("changed fired %d times, want 1", saves)
	}
	if !appsettings.Load().ExpertAskFirst {
		t.Fatal("ExpertAskFirst not saved true")
	}
}
