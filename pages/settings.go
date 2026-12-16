package pages

import (
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Settings is the root of pages/settings.glimmer.go — garnish's app settings
// form, persisted through the appsettings store. It holds connection config
// only (server URL, the per-user API key, the codegen schema path the
// Designer emits to);
// schema preview/apply lives on the UML page, next to the diagram it pushes.
//
// **invariant:** after Wire, an edit to any shown field is written
// through appsettings.Save immediately (to the settings file natively,
// to localStorage in the browser), so cfg and the stored copy agree.
type Settings struct {
	*core.BaseWidget
	cfg appsettings.Settings
	// signOutWired guards the sign-out subscription across repeated Wire
	// calls (Wire must stay idempotent — see TestSettingsChatFields).
	signOutWired bool
	// chatFieldsWired guards the ask-first subscription across repeated
	// Wire calls.
	chatFieldsWired bool
	// save persists cfg; tests replace it to observe save errors.
	save func(appsettings.Settings) error
	// lastSaveErr records the most recent save error for tests/diagnostics.
	lastSaveErr error
}

// NewSettings builds the Settings page and binds its fields to the
// appsettings store. In the browser the data server URL and the codegen
// schema path are hidden, because the server is the page's own origin
// and the schema path is a local file path.
func NewSettings() *Settings {
	s := &Settings{BaseWidget: core.NewBaseWidget("settings")}
	s.save = func(cfg appsettings.Settings) error {
		err := appsettings.Save(cfg)
		s.lastSaveErr = err
		return err
	}
	s.Build()
	s.Wire()
	return s
}

// settingsInBrowser poses as the browser build in tests. It is a variable
// only so tests can pose as the browser (the same reason beginLogin is one).
var settingsInBrowser = appsettings.InBrowser

// Wire seeds each field from the saved settings and persists every edit.
// Every control, the ask-first switch included, is declared in Build; Wire
// only seeds and binds them, once.
func (s *Settings) Wire() {
	s.cfg = appsettings.Load()
	if settingsInBrowser() {
		s.hideField("settings-url")
		s.hideField("settings-schema-path")
	} else {
		s.bindField("settings-url", s.cfg.ServerURL, func(v string) { s.cfg.ServerURL = v })
		s.bindField("settings-schema-path", s.cfg.SchemaPath, func(v string) { s.cfg.SchemaPath = v })
	}
	s.bindSecretField("settings-api-key", s.cfg.APIKey != "", func(v string) {
		s.cfg.APIKey = v
		s.refreshSignInState()
	})
	s.wireSignOut()
	s.refreshSignInState()
	s.addChatFields()
}

// wireSignOut binds the sign-out action once: it clears the stored per-user
// API key.
func (s *Settings) wireSignOut() {
	if s.signOutWired {
		return
	}
	s.signOutWired = true
	btn, ok := core.FindByID(s, "settings-sign-out").(*inputs.Button)
	if !ok || btn == nil {
		return
	}
	btn.SubscribeClicked(s.signOut)
}

// signOut clears the per-user API key (the SSO credential) from memory,
// disk, and the field, then refreshes the sign-in state. The main page's
// per-frame poll picks the change up and raises the sign-in gate.
func (s *Settings) signOut() {
	s.cfg.APIKey = ""
	_ = s.save(s.cfg)
	if in, ok := core.FindByID(s, "settings-api-key").(*inputs.TextInput); ok && in != nil {
		in.SetText("")
		in.SetPlaceholder("not set")
	}
	s.refreshSignInState()
}

// refreshSignInState renders the SSO state: a "signed in" line while a
// per-user key is stored, a "not signed in" line otherwise, with the sign
// out action offered only when there is a key to clear (no dead controls).
// No key material is ever shown — state only, like the secret placeholders.
func (s *Settings) refreshSignInState() {
	signedIn := s.cfg.APIKey != ""
	if lbl, ok := core.FindByID(s, "settings-signin-state").(*inputs.Label); ok && lbl != nil {
		if signedIn {
			lbl.SetText("Signed in — server data loads as your user.")
		} else {
			lbl.SetText("Not signed in — sign in to load server data.")
		}
	}
	if btn, ok := core.FindByID(s, "settings-sign-out").(*inputs.Button); ok && btn != nil {
		btn.SetVisible(signedIn)
	}
}

// addChatFields seeds and binds the ask-first switch that Build declares in
// the General tab. Every model call is server-side, so this page offers no
// model controls; what remains is the expert clarify toggle, which belongs
// to the new-page dialog, not chat. The seed runs on every Wire; the
// subscription is made once.
func (s *Settings) addChatFields() {
	sw, ok := core.FindByID(s, "settings-expert-ask-first").(*inputs.ButtonGroup)
	if !ok || sw == nil {
		return
	}
	sw.SetSwitchOn(s.cfg.ExpertAskFirst)
	if s.chatFieldsWired {
		return
	}
	s.chatFieldsWired = true
	sw.SubscribeChanged(func(idx int) {
		s.cfg.ExpertAskFirst = idx == 1
		_ = s.save(s.cfg)
	})
}

// hideField hides a designer-declared control without binding it, for the
// browser build where the control has nothing to do. The widget stays
// present so the designed tree is unchanged; it is only not visible.
func (s *Settings) hideField(id string) {
	in, ok := core.FindByID(s, id).(*inputs.TextInput)
	if !ok || in == nil {
		return
	}
	in.SetVisible(false)
}

// bindField seeds the named TextInput with initial and saves the whole
// settings file on every edit.
func (s *Settings) bindField(id, initial string, set func(string)) {
	in, ok := core.FindByID(s, id).(*inputs.TextInput)
	if !ok || in == nil {
		return
	}
	in.SetText(initial)
	in.SubscribeChanged(func(v string) {
		set(v)
		_ = s.save(s.cfg)
	})
}

// bindSecretField binds a credential field without ever seeding it: the
// value would echo. The placeholder names the state (configured or not);
// typing replaces wholesale and select-all delete clears, saved per
// keystroke like every field on this page.
func (s *Settings) bindSecretField(id string, isSet bool, set func(string)) {
	in, ok := core.FindByID(s, id).(*inputs.TextInput)
	if !ok || in == nil {
		return
	}
	_ = catalog.ApplyVariant(in, "TextInput", "Password")
	if isSet {
		in.SetPlaceholder("configured — type to replace or clear")
	} else {
		in.SetPlaceholder("not set")
	}
	in.SubscribeChanged(func(v string) {
		set(v)
		_ = s.save(s.cfg)
	})
}
