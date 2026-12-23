package pages

import (
	"errors"
	"strings"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// settingsWithSink builds a Settings whose saves fail with saveErr (nil
// succeeds, writing the test settings file) and whose notifications are
// collected.
func settingsWithSink(t *testing.T, saveErr *error) (*Settings, *[]notify.Note) {
	t.Helper()
	theme.SetTheme(themes.Light())
	seedTestSettings(t, appsettings.Settings{
		ServerURL: "http://localhost:8080/query",
		APIKey:    "secret-user-key",
	})
	s := NewSettings()
	var notes []notify.Note
	s.notify = func(n notify.Note) { notes = append(notes, n) }
	s.save = func(cfg appsettings.Settings) error {
		if *saveErr != nil {
			return *saveErr
		}
		return appsettings.Save(cfg)
	}
	return s, &notes
}

// TestSettingsSaveErrorIsShown: a save that fails is reported once, as an
// error naming what could not be saved and why, and never printing the key.
func TestSettingsSaveErrorIsShown(t *testing.T) {
	saveErr := errors.New("open settings.json: read-only file system")
	s, notes := settingsWithSink(t, &saveErr)

	in, ok := core.FindByID(s, "settings-url").(*inputs.TextInput)
	if !ok || in == nil {
		t.Fatal("settings-url: not a *inputs.TextInput")
	}
	in.SetText("http://example.test/query")

	if len(*notes) != 1 {
		t.Fatalf("got %d notifications, want 1: %+v", len(*notes), *notes)
	}
	n := (*notes)[0]
	if n.Kind != notify.Error {
		t.Errorf("kind = %v, want notify.Error", n.Kind)
	}
	for _, want := range []string{"server URL", "read-only file system"} {
		if !strings.Contains(n.Text, want) {
			t.Errorf("text %q does not mention %q", n.Text, want)
		}
	}
	if strings.Contains(n.Text, "secret-user-key") {
		t.Errorf("text %q prints the key", n.Text)
	}

	// The switch shows what is persisted: a failed save puts it back.
	sw, ok := core.FindByID(s, "settings-expert-ask-first").(*inputs.ButtonGroup)
	if !ok || sw == nil {
		t.Fatal("settings-expert-ask-first: not a *inputs.ButtonGroup")
	}
	sw.SetSwitchOn(true)
	if s.cfg.ExpertAskFirst {
		t.Error("cfg keeps ask-first on after its save failed")
	}
	if len(*notes) != 2 {
		t.Errorf("got %d notifications after the switch, want 2", len(*notes))
	}

	// A save that works clears the failure.
	saveErr = nil
	in.SetText("http://example.test/other")
	if last := (*notes)[len(*notes)-1]; last.Topic != settingsSaveTopic || last.Text != "" {
		t.Errorf("last note after a good save = %+v, want the failure cleared", last)
	}
}

// TestSignOutKeepsKeyVisibleWhenSaveFails: a sign-out whose write fails keeps
// the key in the configuration and shows the signed-in state; one that
// succeeds removes the key.
func TestSignOutKeepsKeyVisibleWhenSaveFails(t *testing.T) {
	saveErr := errors.New("disk full")
	s, notes := settingsWithSink(t, &saveErr)
	state, _ := core.FindByID(s, "settings-signin-state").(*inputs.Label)
	btn, _ := core.FindByID(s, "settings-sign-out").(*inputs.Button)
	if state == nil || btn == nil {
		t.Fatal("sign-in state label or sign-out button missing")
	}

	btn.TriggerClick()

	if s.cfg.APIKey != "secret-user-key" {
		t.Errorf("cfg.APIKey after failed sign-out = %q, want the key kept", s.cfg.APIKey)
	}
	if got := appsettings.Load().APIKey; got != "secret-user-key" {
		t.Errorf("key on disk = %q, want it untouched", got)
	}
	if !strings.Contains(state.Text, "Signed in") || strings.Contains(state.Text, "Not signed in") {
		t.Errorf("state after failed sign-out = %q, want signed in", state.Text)
	}
	if !btn.IsVisible() {
		t.Error("sign-out should stay offered while the key is still stored")
	}
	if len(*notes) != 1 || (*notes)[0].Kind != notify.Error || !strings.Contains((*notes)[0].Text, "disk full") {
		t.Errorf("notifications = %+v, want one error naming the reason", *notes)
	}

	saveErr = nil
	btn.TriggerClick()

	if s.cfg.APIKey != "" || appsettings.Load().APIKey != "" {
		t.Error("key still present after a successful sign-out")
	}
	if !strings.Contains(state.Text, "Not signed in") {
		t.Errorf("state after sign-out = %q, want the signed-out line", state.Text)
	}
}
