package pages

import (
	"encoding/json"
	"os"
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
	// authstate.Fail() clears a stored API key and rewrites the settings
	// file when any async data source gets a 401. Seed no API key so a
	// late 401 from another test/page cannot overwrite this file.
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://example.invalid/query"}); err != nil {
		t.Fatal(err)
	}
	s := NewSettings()
	var saveErr error
	var savedAt string
	s.save = func(cfg appsettings.Settings) error {
		saveErr = appsettings.Save(cfg)
		if saveErr == nil {
			savedAt = appsettings.Path()
		}
		return saveErr
	}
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
	if saveErr != nil {
		t.Fatalf("save failed: %v", saveErr)
	}
	if savedAt != appsettings.Path() {
		t.Fatalf("save wrote %q but current settings path is %q", savedAt, appsettings.Path())
	}
	data, err := os.ReadFile(appsettings.Path())
	if err != nil {
		t.Fatalf("read saved settings: %v", err)
	}
	var persisted appsettings.Settings
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("parse saved settings %s: %v", appsettings.Path(), err)
	}
	if !persisted.ExpertAskFirst {
		t.Fatalf("ExpertAskFirst not saved true in %s: %s", appsettings.Path(), string(data))
	}
	got := appsettings.Load()
	if !got.ExpertAskFirst {
		t.Fatalf("ExpertAskFirst not saved true (settings file %s)", appsettings.Path())
	}
}
