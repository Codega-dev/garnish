package pages

import (
	"fmt"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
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
	// leave runs its argument, the sign-out, once the project in the browser is put away.
	// Nil means there is none to put away.
	leave func(signOut func())
	// save persists cfg; tests replace it to observe save errors.
	save func(appsettings.Settings) error
	// notify is the sink save failures are reported through. Nil means the
	// shell's toast list, found through the parent chain; a page that is not
	// mounted has no list and the report is dropped.
	notify notify.Func
	// saveFailed is true while a save failure's toast is up, so the next
	// successful save can clear it.
	saveFailed bool
	// reverting guards the controls this page resets to the persisted value,
	// so resetting one does not save again.
	reverting bool
}

// settingsSaveTopic is the notify topic of a save failure: a later failure replaces
// the earlier toast instead of stacking.
const settingsSaveTopic = "settings: save"

// NewSettings builds the Settings page and binds its fields to the
// appsettings store. In the browser the data server URL and the codegen
// schema path are hidden, because the server is the page's own origin
// and the schema path is a local file path.
func NewSettings() *Settings {
	s := &Settings{BaseWidget: core.NewBaseWidget("settings")}
	s.save = appsettings.Save
	s.Build()
	s.Wire()
	return s
}

// inBrowser says that this is the browser build. It is a variable
// only so tests can pose as the browser (the same reason beginLogin is one).
var inBrowser = appsettings.InBrowser

// Wire seeds each field from the saved settings and persists every edit.
// Every control, the ask-first switch included, is declared in Build; Wire
// only seeds and binds them, once.
func (s *Settings) Wire() {
	s.cfg = appsettings.Load()
	if inBrowser() {
		s.hideField("settings-url")
		s.hideField("settings-schema-path")
	} else {
		s.bindField("settings-url", "the server URL", s.cfg.ServerURL, func(v string) { s.cfg.ServerURL = v })
		s.bindField("settings-schema-path", "the schema path", s.cfg.SchemaPath, func(v string) { s.cfg.SchemaPath = v })
	}
	s.bindSecretField("settings-api-key", s.cfg.APIKey != "", func(v string) { s.cfg.APIKey = v })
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
	btn.SubscribeClicked(func() {
		if s.leave != nil {
			s.leave(s.signOut)
			return
		}
		s.signOut()
	})
}

// persist writes cfg. On failure it tells the user which setting could not
// be saved and why (the error never carries a key: appsettings errors name
// the file and the OS reason) and reports false; on success it clears an
// earlier failure toast and reports true.
func (s *Settings) persist(what string) bool {
	if err := s.save(s.cfg); err != nil {
		s.saveFailed = true
		s.report(notify.Note{
			Topic: settingsSaveTopic,
			Kind:  notify.Error,
			Text:  fmt.Sprintf("Could not save %s: %v", what, err),
		})
		return false
	}
	if s.saveFailed {
		s.saveFailed = false
		s.report(notify.Note{Topic: settingsSaveTopic})
	}
	return true
}

// report sends n through the injected sink, or to the shell's toast list.
func (s *Settings) report(n notify.Note) {
	if s.notify != nil {
		s.notify(n)
		return
	}
	for w := core.Widget(s); w != nil; w = w.Parent() {
		if mp, ok := w.(*MainPage); ok {
			mp.showNote(n)
			return
		}
	}
}

// signOut clears the per-user API key (the SSO credential) from memory,
// disk, and the field, then refreshes the sign-in state. The main page's
// per-frame poll picks the change up and raises the sign-in gate. When the
// key cannot be removed from disk it stays everywhere: the configuration,
// the field and the signed-in line keep matching the file, and the failure
// is reported instead.
func (s *Settings) signOut() {
	prev := s.cfg
	s.cfg.APIKey = ""
	if !s.persist("sign-out") {
		s.cfg = prev
		s.refreshSignInState()
		return
	}
	if in, ok := core.FindByID(s, "settings-api-key").(*inputs.TextInput); ok && in != nil {
		in.SetText("")
		in.SetPlaceholder("not set")
	}
	s.refreshSignInState()
}

// signInChanged takes over the sign-in as it is stored now: another tab of the browser, or
// a server that no longer takes it, may have changed it.
func (s *Settings) signInChanged() {
	s.cfg.APIKey = appsettings.Load().APIKey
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
		if s.reverting {
			return
		}
		prev := s.cfg
		s.cfg.ExpertAskFirst = idx == 1
		if !s.persist("the ask-first setting") {
			s.cfg = prev
			s.reverting = true
			sw.SetSwitchOn(prev.ExpertAskFirst)
			s.reverting = false
		}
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
func (s *Settings) bindField(id, label, initial string, set func(string)) {
	in, ok := core.FindByID(s, id).(*inputs.TextInput)
	if !ok || in == nil {
		return
	}
	in.SetText(initial)
	in.SubscribeChanged(func(v string) {
		set(v)
		s.persist(label)
	})
}

// bindSecretField binds a credential field without ever seeding it: the
// value would echo. The placeholder names the state (configured or not);
// typing replaces wholesale and select-all delete clears, saved per
// keystroke like every field on this page. Like the other text fields it
// keeps what was typed when the save fails, so the field and the
// configuration agree and the next successful save writes it.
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
		s.persist("the API key")
		s.refreshSignInState()
	})
}
