package pages

import (
	"testing"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The Settings page no longer offers chat fields in code or designer:
// Plans 6 and 19 moved the model choice to the per-session chat toolbar
// and the bearer derivation into the new-page dialog, so the desktop
// holds no chat endpoint here — pin their absence, the connection fields'
// presence, and the expert-field removal. The expert backend fields are
// gone: nomination routes server-side (mci.nominate, then MCP).
func TestSettingsChatFields(t *testing.T) {
	theme.SetTheme(themes.Light())

	s := NewSettings()
	for _, id := range []string{"settings-chat-endpoint", "settings-chat-model", "settings-chat-key"} {
		if _, ok := core.FindByID(s, id).(*inputs.TextInput); ok {
			t.Errorf("%s: chat field still wired (Plans 6/19 moved chat off Settings)", id)
		}
	}
	for _, id := range []string{"settings-expert-endpoint", "settings-expert-model", "settings-expert-key"} {
		if _, ok := core.FindByID(s, id).(*inputs.TextInput); ok {
			t.Errorf("%s: expert field still wired (nomination is server-side now)", id)
		}
	}
	// Idempotent under a second Wire (defensive: Wire runs once per
	// constructor, but a double-wire must not duplicate the fields).
	kids := func() int {
		c, ok := core.FindByID(s, "Container1").(*inputs.Container)
		if !ok || c == nil {
			t.Fatal("Container1 is not a *inputs.Container")
		}
		return len(c.Children())
	}
	before := kids()
	s.Wire()
	if after := kids(); before != after {
		t.Errorf("second Wire added fields: children %d -> %d", before, after)
	}
}

// The spend gate rides the same code-built pattern: presence, label, and
// toggle state — but never persistence (saving would overwrite the
// developer's real settings file).
func TestSettingsExpertAskFirstSwitch(t *testing.T) {
	theme.SetTheme(themes.Light())

	s := NewSettings()
	sw, ok := core.FindByID(s, "settings-expert-ask-first").(*inputs.ButtonGroup)
	if !ok || sw == nil {
		t.Fatal("settings-expert-ask-first: not a *inputs.ButtonGroup")
	}
	if lbl, ok := core.FindByID(s, "settings-expert-ask-first-label").(*inputs.Label); !ok || lbl == nil {
		t.Fatal("settings-expert-ask-first-label: missing title label")
	} else if lbl.Text != "Ask before fetching feature suggestions" {
		t.Errorf("label = %q", lbl.Text)
	}
	sw.SetSwitchOn(true)
	if !sw.SwitchOn() {
		t.Error("SetSwitchOn(true) did not stick")
	}
	sw.SetSwitchOn(false)
	if sw.SwitchOn() {
		t.Error("SetSwitchOn(false) did not stick")
	}
}

// TestSettingsSecretsNeverSeeded: credential fields must never echo a
// stored value — no seed text, state in the placeholder only. Staged
// through a temp settings file like pointSettingsAt (Wire always loads
// from disk). Plans 6/19 removed the chat key from Settings, so only the
// connection secrets are pinned here and the chat key must stay absent.
func TestSettingsSecretsNeverSeeded(t *testing.T) {
	theme.SetTheme(themes.Light())

	// Under go test appsettings.Path() is a per-process temp file, so Save
	// seeds exactly what this test reads and the developer's real settings
	// are never consulted or overwritten.
	if err := appsettings.Save(appsettings.Settings{
		ServerURL: "http://localhost:8080/query", APIKey: "user-secret",
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
	s := NewSettings()
	if _, ok := core.FindByID(s, "settings-chat-key").(*inputs.TextInput); ok {
		t.Errorf("settings-chat-key: chat field still wired (Plans 6/19 moved chat off Settings)")
	}
	for id := range map[string]string{
		"settings-api-key": "API key",
	} {
		in, ok := core.FindByID(s, id).(*inputs.TextInput)
		if !ok || in == nil {
			t.Errorf("%s: not a *inputs.TextInput", id)
			continue
		}
		if in.Text() != "" {
			t.Errorf("%s: seeded %q — secrets must never echo", id, in.Text())
		}
		if in.Type != theme.TextInputTypePassword || !in.RevealToggle {
			t.Errorf("%s: want the Password variant (masked, eye toggle); Type=%v RevealToggle=%v", id, in.Type, in.RevealToggle)
		}
		if in.Placeholder() != "configured — type to replace or clear" {
			t.Errorf("%s: placeholder = %q, want the configured state", id, in.Placeholder())
		}
	}
}
