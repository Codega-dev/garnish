package pages

import (
	"testing"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// poseAsBrowser swaps the browser gate to true, restoring it afterwards.
func poseAsBrowser(t *testing.T) {
	t.Helper()
	old := settingsInBrowser
	settingsInBrowser = func() bool { return true }
	t.Cleanup(func() { settingsInBrowser = old })
}

// TestSettings_BrowserHidesLocalControls: in browser mode the server URL and
// schema path controls are present but hidden and unbound; the credential
// and ask-first controls stay visible.
func TestSettings_BrowserHidesLocalControls(t *testing.T) {
	theme.SetTheme(themes.Light())
	seedTestSettings(t, appsettings.Settings{
		ServerURL: "http://localhost:8080/query",
	})
	poseAsBrowser(t)

	s := NewSettings()
	for _, id := range []string{"settings-url", "settings-schema-path"} {
		in, ok := core.FindByID(s, id).(*inputs.TextInput)
		if !ok || in == nil {
			t.Fatalf("%s: not present (design declares every child)", id)
		}
		if in.IsVisible() {
			t.Errorf("%s: visible in the browser, want hidden", id)
		}
	}
	for _, id := range []string{"settings-api-key"} {
		in, ok := core.FindByID(s, id).(*inputs.TextInput)
		if !ok || in == nil {
			t.Fatalf("%s: not a *inputs.TextInput", id)
		}
		if !in.IsVisible() {
			t.Errorf("%s: hidden in the browser, want visible", id)
		}
	}
	sw, ok := core.FindByID(s, "settings-expert-ask-first").(*inputs.ButtonGroup)
	if !ok || sw == nil {
		t.Fatal("settings-expert-ask-first: not a *inputs.ButtonGroup")
	}
	if !sw.IsVisible() {
		t.Error("settings-expert-ask-first: hidden in the browser, want visible")
	}
	// Editing the hidden URL field must not change the stored settings: it
	// is not bound in browser mode.
	before := appsettings.Load().ServerURL
	urlIn, ok := core.FindByID(s, "settings-url").(*inputs.TextInput)
	if !ok || urlIn == nil {
		t.Fatal("settings-url: not a *inputs.TextInput")
	}
	urlIn.SetText("https://evil.example/query")
	if got := appsettings.Load().ServerURL; got != before {
		t.Errorf("stored ServerURL after hidden-field edit = %q, want unchanged %q", got, before)
	}
}

// TestSettings_DesktopShowsEveryControl: on the desktop every control is
// visible (this guards the native build; it passes before the change too).
func TestSettings_DesktopShowsEveryControl(t *testing.T) {
	theme.SetTheme(themes.Light())
	seedTestSettings(t, appsettings.Settings{
		ServerURL: "http://localhost:8080/query",
	})

	s := NewSettings()
	for _, id := range []string{"settings-url", "settings-schema-path"} {
		in, ok := core.FindByID(s, id).(*inputs.TextInput)
		if !ok || in == nil {
			t.Fatalf("%s: not a *inputs.TextInput", id)
		}
		if !in.IsVisible() {
			t.Errorf("%s: hidden on the desktop, want visible", id)
		}
	}
}

// TestSettings_BrowserSignOutStillWorks: in browser mode with a stored API
// key, the sign-out button is visible and clears the key. Hermetic against
// the suite: the config dir redirect gives the test its own settings file,
// so no neighboring test's seed, cleanup, or redirect reaches it; the seed
// is verified on disk before the page reads it; and the gate is restored
// before the settings reset runs (cleanups are LIFO, so the redirect and
// seed are registered in that order). t.Setenv rules out t.Parallel.
func TestSettings_BrowserSignOutStillWorks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // windows
	t.Setenv("XDG_CONFIG_HOME", dir) // linux
	t.Setenv("HOME", dir)            // darwin

	theme.SetTheme(themes.Light())
	seedTestSettings(t, appsettings.Settings{
		ServerURL: "http://localhost:8080/query",
		APIKey:    "user-key",
	})
	if got := appsettings.Load().APIKey; got != "user-key" {
		t.Fatalf("seed did not land: APIKey = %q, want %q", got, "user-key")
	}
	poseAsBrowser(t)

	s := NewSettings()
	btn, ok := core.FindByID(s, "settings-sign-out").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("settings-sign-out: missing sign-out button")
	}
	if !btn.IsVisible() {
		t.Fatal("sign-out should be offered in the browser while a key is stored")
	}

	btn.TriggerClick()

	if got := appsettings.Load().APIKey; got != "" {
		t.Errorf("APIKey after sign-out = %q, want cleared", got)
	}
}
