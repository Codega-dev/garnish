package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/authconn"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// seedTestSettings stores cfg as the test-run settings file and restores an
// empty one afterwards, so the developer's real settings are never touched
// (under go test appsettings.Path() is already a per-process temp file).
func seedTestSettings(t *testing.T, cfg appsettings.Settings) {
	t.Helper()
	if err := appsettings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appsettings.Save(appsettings.Settings{}) })
}

func authGateOf(t *testing.T, s *MainPage) *inputs.Container {
	t.Helper()
	slot, ok := core.FindByID(s, "auth-gate").(*inputs.Container)
	if !ok || slot == nil {
		t.Fatal("auth-gate slot not found in MainPage Build")
	}
	gate, ok := core.FindByID(s, "auth").(*AuthPage)
	if !ok || gate == nil {
		t.Fatal("embedded AuthPage sign-in control not found in the gate slot")
	}
	return slot
}

func mainRailVisibilityOf(t *testing.T, s *MainPage) *inputs.TabView {
	t.Helper()
	rail, ok := core.FindByID(s, "main-rail").(*inputs.TabView)
	if !ok || rail == nil {
		t.Fatal("main-rail not found in shell")
	}
	return rail
}

// TestAuthGate_NoKeyShowsSignInHidesRail: with no key stored, the main
// page shows the sign-in control and hides the data-bearing rail, and no
// bearer is sent.
func TestAuthGate_NoKeyShowsSignInHidesRail(t *testing.T) {
	theme.SetTheme(themes.Light())
	f := newFakeOmni(t, "")
	seedTestSettings(t, appsettings.Settings{
		ServerURL: f.URL + "/query",
	})

	if got := appsettings.Load().DataToken(); got != "" {
		t.Fatalf("DataToken with no key = %q, want empty", got)
	}

	s := newTestShell(t)
	if gate := authGateOf(t, s); !gate.IsVisible() {
		t.Error("signed out: auth gate should be visible")
	}
	if rail := mainRailVisibilityOf(t, s); rail.IsVisible() {
		t.Error("signed out: main-rail data panels should be hidden")
	}
}

// TestAuthGate_SavedKeyFlipsBoth: saving the SSO-minted API key hides the
// gate and shows the panels; clearing it (sign-out) flips back via Update.
// ServerURL points at a fake omni that accepts the key, so the shell's
// background watches don't 401 the key away mid-test (a live server would
// reject the dummy key and authstate.Fail would clear it — correctly).
func TestAuthGate_SavedKeyFlipsBoth(t *testing.T) {
	theme.SetTheme(themes.Light())
	f := newFakeOmni(t, "")
	seedTestSettings(t, appsettings.Settings{
		ServerURL: f.URL + "/query",
		APIKey:    "user-key",
	})

	s := newTestShell(t)
	if gate := authGateOf(t, s); gate.IsVisible() {
		t.Error("signed in: auth gate should be hidden")
	}
	if rail := mainRailVisibilityOf(t, s); !rail.IsVisible() {
		t.Error("signed in: main-rail data panels should be visible")
	}

	cfg := appsettings.Load()
	cfg.APIKey = ""
	if err := appsettings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	s.Update()
	if gate := authGateOf(t, s); !gate.IsVisible() {
		t.Error("after key cleared: auth gate should be visible again")
	}
	if rail := mainRailVisibilityOf(t, s); rail.IsVisible() {
		t.Error("after key cleared: main-rail data panels should hide again")
	}
}

// TestSettings_SignOutClearsKey: while a per-user key is stored the page
// shows the signed-in state with a sign-out action; activating it clears
// the key from memory, disk, and the field.
func TestSettings_SignOutClearsKey(t *testing.T) {
	theme.SetTheme(themes.Light())
	seedTestSettings(t, appsettings.Settings{
		ServerURL: "http://localhost:8080/query",
		APIKey:    "user-key",
	})

	s := NewSettings()
	state, ok := core.FindByID(s, "settings-signin-state").(*inputs.Label)
	if !ok || state == nil {
		t.Fatal("settings-signin-state: missing sign-in state label")
	}
	if !strings.Contains(state.Text, "Signed in") {
		t.Errorf("state with key = %q, want the signed-in line", state.Text)
	}
	btn, ok := core.FindByID(s, "settings-sign-out").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("settings-sign-out: missing sign-out button")
	}
	if !btn.IsVisible() {
		t.Error("sign-out should be offered while a key is stored")
	}

	btn.TriggerClick()

	if got := appsettings.Load().APIKey; got != "" {
		t.Errorf("APIKey on disk after sign-out = %q, want cleared", got)
	}
	if in, ok := core.FindByID(s, "settings-api-key").(*inputs.TextInput); !ok || in == nil {
		t.Fatal("settings-api-key: not a *inputs.TextInput")
	} else if in.Text() != "" {
		t.Errorf("api-key field after sign-out = %q, want cleared", in.Text())
	}
	if !strings.Contains(state.Text, "Not signed in") {
		t.Errorf("state after sign-out = %q, want the signed-out line", state.Text)
	}
	if btn.IsVisible() {
		t.Error("sign-out should hide once there is no key to clear")
	}
}

// TestAuthGate_SignInClicksReachHandlers: every sign-in button delivers its
// click through a wire — the primary and offline buttons through the Build
// wires, the extra per-connection buttons through the runtime wires beside
// them. A click reaches startSignInFor (the flow starts: inFlight set, the
// "opening your browser" status shows); the offline click reaches useOffline
// and fires onAuthed. Each button gets a fresh page so the inFlight guard
// cannot mask a broken wire. The flow itself is the recorder from
// recordLogins, so the click opens no browser; the test checks the flow
// started for the server's origin and the button's own connection.
func TestAuthGate_SignInClicksReachHandlers(t *testing.T) {
	theme.SetTheme(themes.Light())
	seedTestSettings(t, appsettings.Settings{ServerURL: "http://localhost:8080/query"})
	logins := recordLogins(t)

	clickStartsFlow := func(conns []authconn.Connection, find func(p *AuthPage) *inputs.Button, wantConn string) {
		t.Helper()
		before := len(logins())
		p := unmountAtEnd(t, NewAuthPage(func() {}))
		p.SetConnections(conns)
		btn := find(p)
		if btn == nil {
			t.Fatalf("%s: button missing", wantConn)
		}
		btn.TriggerClick()
		if !p.inFlight {
			t.Errorf("%s: click should start the sign-in flow", wantConn)
		}
		if got := p.status.BodyText(); !strings.Contains(got, "Opening your browser") {
			t.Errorf("%s: status body = %q, want the flow-started hint", wantConn, got)
		}
		calls := logins()[before:]
		want := loginCall{origin: "http://localhost:8080", connection: wantConn}
		if len(calls) != 1 || calls[0] != want {
			t.Errorf("%s: sign-in flows started = %+v, want exactly %+v", wantConn, calls, want)
		}
	}
	clickStartsFlow([]authconn.Connection{oidcConn("google", "Google")}, func(p *AuthPage) *inputs.Button {
		b, _ := core.FindByID(p, "auth-signin").(*inputs.Button)
		return b
	}, "google")
	clickStartsFlow([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault")}, func(p *AuthPage) *inputs.Button {
		box, _ := core.FindByID(p, "auth-extra-signin").(*inputs.Container)
		if box == nil || len(box.Children()) == 0 {
			return nil
		}
		b, _ := box.Children()[0].(*inputs.Button)
		return b
	}, "vault")

	authed := false
	p := unmountAtEnd(t, NewAuthPage(func() { authed = true }))
	off, ok := core.FindByID(p, "auth-offline").(*inputs.Button)
	if !ok || off == nil {
		t.Fatal("auth-offline button missing")
	}
	off.TriggerClick()
	if !authed {
		t.Error("offline click should fire onAuthed through the Build wire")
	}
}
