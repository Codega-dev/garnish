package pages

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/authconn"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func oidcConn(name, display string) authconn.Connection {
	return authconn.Connection{Name: name, Type: "oidc", DisplayName: display, Login: "oidc"}
}

func newTestAuthPage(t *testing.T) *AuthPage {
	t.Helper()
	theme.SetTheme(themes.Light())
	return unmountAtEnd(t, NewAuthPage(func() {}))
}

// fakeAuthClock swaps authClock for a function returning a value the
// returned setter controls, restoring the original in t.Cleanup.
func fakeAuthClock(t *testing.T) func(time.Time) {
	t.Helper()
	now := time.Now()
	prev := authClock
	authClock = func() time.Time { return now }
	t.Cleanup(func() { authClock = prev })
	return func(t time.Time) { now = t }
}

// driveAuthFrames simulates d of frames from start in step increments: it
// sets the clock, calls p.Update, and, when that call started a fetch
// (p.connLoading is true), waits up to 5 seconds, polling every
// millisecond, for the fetch's result to be staged before the next frame.
// It returns the simulated instants at which the fake server's
// /auth/connections hit count increased. It fails the test at once if the
// hit count passes 200, so a per-frame fetch loop ends quickly.
func driveAuthFrames(t *testing.T, p *AuthPage, set func(time.Time), start time.Time, d, step time.Duration, f *fakeOmni) []time.Time {
	t.Helper()
	var instants []time.Time
	last := f.hits("/auth/connections")
	for now := start; !now.After(start.Add(d)); now = now.Add(step) {
		set(now)
		p.Update()
		p.mu.Lock()
		loading := p.connLoading
		p.mu.Unlock()
		if loading {
			deadline := time.Now().Add(5 * time.Second)
			for {
				p.mu.Lock()
				staged := p.connNext != nil
				p.mu.Unlock()
				if staged {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("fetch started at %v staged no result within 5s", now)
				}
				time.Sleep(time.Millisecond)
			}
		}
		if n := f.hits("/auth/connections"); n != last {
			last = n
			instants = append(instants, now)
		}
		if f.hits("/auth/connections") > 200 {
			t.Fatalf("hit count passed 200 — the page fetches every frame")
		}
	}
	return instants
}

// TestConnRetryDelay pins the connections retry schedule: 2s doubling to
// a 60s cap, 2s for counts below 1, and no overflow for huge counts.
func TestConnRetryDelay(t *testing.T) {
	t.Parallel() // pure arithmetic on constants; no shared state
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{1, 2 * time.Second},
		{2, 4 * time.Second},
		{3, 8 * time.Second},
		{4, 16 * time.Second},
		{5, 32 * time.Second},
		{6, 60 * time.Second},
		{7, 60 * time.Second},
		{1000, 60 * time.Second},
		{0, 2 * time.Second},
		{-3, 2 * time.Second},
	}
	for _, c := range cases {
		if got := connRetryDelay(c.failures); got != c.want {
			t.Errorf("connRetryDelay(%d) = %v, want %v", c.failures, got, c.want)
		}
	}
}

// TestAuthGate_SingleConnectionBehavesAsToday: exactly one OIDC connection
// keeps the single button, relabeled identically for "Google".
func TestAuthGate_SingleConnectionBehavesAsToday(t *testing.T) {
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{oidcConn("google", "Google")})

	btn, ok := core.FindByID(p, "auth-signin").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("auth-signin button missing")
	}
	if !btn.IsVisible() {
		t.Error("single connection: the sign-in button should be visible")
	}
	if got := btn.Label.Text; got != "Sign in with Google" {
		t.Errorf("button label = %q, want %q", got, "Sign in with Google")
	}
	sub, ok := core.FindByID(p, "auth-subtitle").(*inputs.Label)
	if !ok || sub == nil {
		t.Fatal("auth-subtitle missing")
	}
	if got := sub.Text; got != "Use your Google account to continue." {
		t.Errorf("subtitle = %q", got)
	}
	if p.defaultConnection() != "google" {
		t.Errorf("defaultConnection = %q", p.defaultConnection())
	}
}

// TestAuthGate_ZeroConnectionsShowsReasonNoButton: with zero connections
// the reason shows and no sign-in control is offered (no dead controls).
func TestAuthGate_ZeroConnectionsShowsReasonNoButton(t *testing.T) {
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{})

	btn, ok := core.FindByID(p, "auth-signin").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("auth-signin button missing")
	}
	if btn.IsVisible() {
		t.Error("zero connections: no sign-in button should be offered")
	}
	sub, ok := core.FindByID(p, "auth-subtitle").(*inputs.Label)
	if !ok || sub == nil {
		t.Fatal("auth-subtitle missing")
	}
	if !strings.Contains(sub.Text, "No sign-in methods") {
		t.Errorf("subtitle = %q, want the no-connections reason", sub.Text)
	}
}

// TestAuthGate_MultipleConnectionsOneButtonEach: two OIDC connections
// render two buttons, each carrying its display name.
func TestAuthGate_MultipleConnectionsOneButtonEach(t *testing.T) {
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault")})

	primary, ok := core.FindByID(p, "auth-signin").(*inputs.Button)
	if !ok || primary == nil {
		t.Fatal("auth-signin: button missing")
	}
	if !primary.IsVisible() {
		t.Error("auth-signin: button should be visible")
	}
	extraBox, ok := core.FindByID(p, "auth-extra-signin").(*inputs.Container)
	if !ok || extraBox == nil || len(extraBox.Children()) == 0 {
		t.Fatal("auth-extra-signin: button missing")
	}
	second := extraBox.Children()[0].(*inputs.Button)
	if !second.IsVisible() {
		t.Error("auth-extra-signin-button: button should be visible")
	}
	labels := []string{primary.Label.Text, second.Label.Text}
	if len(labels) != 2 || labels[0] != "Sign in with Google" || labels[1] != "Sign in with Vault" {
		t.Errorf("button labels = %q", labels)
	}
}

// TestAuthGate_EmailRendersNoteOnly: an email connection adds a note and
// no button of its own.
func TestAuthGate_EmailRendersNoteOnly(t *testing.T) {
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{
		oidcConn("google", "Google"),
		{Name: "email", Type: "email", DisplayName: "Email", Login: "email"},
	})

	note, ok := core.FindByID(p, "auth-email-note").(*inputs.Label)
	if !ok || note == nil || !note.IsVisible() {
		t.Error("email connection: a note should render")
	}
	if _, ok := core.FindByID(p, "auth-signin-email").(*inputs.Button); ok {
		t.Error("email connection: no sign-in button of its own")
	}
}

// TestAuthGate_ExtraSignInRowsFollowConnections: the stamped extra
// sign-in buttons follow the connection list — two extras for three
// connections, one for two, none for one — each stamped from the
// template button with its connection's label, and the container
// shows only while it has rows.
func TestAuthGate_ExtraSignInRowsFollowConnections(t *testing.T) {
	p := newTestAuthPage(t)

	check := func(stage string, wantLabels []string, wantVisible bool) {
		t.Helper()
		box, ok := core.FindByID(p, "auth-extra-signin").(*inputs.Container)
		if !ok || box == nil {
			t.Fatalf("%s: auth-extra-signin container missing", stage)
		}
		if box.IsVisible() != wantVisible {
			t.Errorf("%s: auth-extra-signin visible = %v, want %v", stage, box.IsVisible(), wantVisible)
		}
		children := box.Children()
		if len(children) != len(wantLabels) {
			t.Fatalf("%s: extra buttons = %d, want %d", stage, len(children), len(wantLabels))
		}
		for i, ch := range children {
			if got := ch.ID(); got != "auth-extra-signin-button" {
				t.Errorf("%s: extra button %d id = %q, want %q", stage, i, got, "auth-extra-signin-button")
			}
			b, ok := ch.(*inputs.Button)
			if !ok || b == nil {
				t.Fatalf("%s: extra child %d is not a *inputs.Button", stage, i)
			}
			if got := b.Label.Text; got != wantLabels[i] {
				t.Errorf("%s: extra button %d label = %q, want %q", stage, i, got, wantLabels[i])
			}
		}
		primary, ok := core.FindByID(p, "auth-signin").(*inputs.Button)
		if !ok || primary == nil {
			t.Fatal("auth-signin button missing")
		}
		if !primary.IsVisible() {
			t.Errorf("%s: auth-signin should stay visible", stage)
		}
	}

	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault"), oidcConn("okta", "Okta")})
	check("several connections", []string{"Sign in with Vault", "Sign in with Okta"}, true)

	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault")})
	check("fewer connections", []string{"Sign in with Vault"}, true)

	p.SetConnections([]authconn.Connection{oidcConn("google", "Google")})
	check("one connection", nil, false)
}

// captureLogin replaces beginLogin for one test with a recorder that also
// keeps the flow's callback, and restores the original in t.Cleanup. It never
// opens a browser: deliver hands the result to the flow that started, as the
// real loopback flow would.
func captureLogin(t *testing.T) (calls func() []loginCall, deliver func(string, error)) {
	t.Helper()
	var mu sync.Mutex
	var seen []loginCall
	var cb func(string, error)
	prev := beginLogin
	beginLogin = func(origin, connection string, callback func(string, error)) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, loginCall{origin, connection})
		cb = callback
	}
	t.Cleanup(func() { beginLogin = prev })
	calls = func() []loginCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]loginCall(nil), seen...)
	}
	deliver = func(key string, err error) {
		mu.Lock()
		f := cb
		mu.Unlock()
		if f == nil {
			t.Fatal("no sign-in flow has started, nothing to deliver to")
		}
		f(key, err)
	}
	return calls, deliver
}

// authButton finds the button with id under p, failing the test if missing.
func authButton(t *testing.T, p *AuthPage, id string) *inputs.Button {
	t.Helper()
	b, ok := core.FindByID(p, id).(*inputs.Button)
	if !ok || b == nil {
		t.Fatalf("%s: button missing", id)
	}
	return b
}

// extraSignInButtons returns the stamped buttons inside auth-extra-signin.
func extraSignInButtons(t *testing.T, p *AuthPage) []*inputs.Button {
	t.Helper()
	box, ok := core.FindByID(p, "auth-extra-signin").(*inputs.Container)
	if !ok || box == nil {
		t.Fatal("auth-extra-signin container missing")
	}
	var out []*inputs.Button
	for i, ch := range box.Children() {
		b, ok := ch.(*inputs.Button)
		if !ok || b == nil {
			t.Fatalf("auth-extra-signin child %d is not a *inputs.Button", i)
		}
		out = append(out, b)
	}
	return out
}

// TestAuthGate_ExtraSignInDisabledWhileInFlight: a click on the primary
// sign-in button disables it and every stamped extra sign-in button, while
// "Use offline" stays enabled (useOffline is deliberately not gated on
// inFlight).
func TestAuthGate_ExtraSignInDisabledWhileInFlight(t *testing.T) {
	seedTestSettings(t, appsettings.Settings{ServerURL: "http://localhost:8080/query"})
	recordLogins(t)
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault"), oidcConn("okta", "Okta")})

	authButton(t, p, "auth-signin").TriggerClick()

	if !p.inFlight {
		t.Fatal("click on auth-signin should start the sign-in flow")
	}
	if b := authButton(t, p, "auth-signin"); b.Enabled {
		t.Error("auth-signin: Enabled = true while a sign-in runs, want false")
	}
	extras := extraSignInButtons(t, p)
	if len(extras) != 2 {
		t.Fatalf("extra sign-in buttons = %d, want 2", len(extras))
	}
	for i, b := range extras {
		if b.Enabled {
			t.Errorf("extra button %d: Enabled = true while a sign-in runs, want false", i)
		}
	}
	if b := authButton(t, p, "auth-offline"); !b.Enabled {
		t.Error("auth-offline: Enabled = false during a sign-in, want true — offline stays reachable")
	}
}

// TestAuthGate_ExtraSignInReenabledAfterError: an error result delivered
// through the flow's callback re-enables the primary and every extra button
// once Update drains it.
func TestAuthGate_ExtraSignInReenabledAfterError(t *testing.T) {
	seedTestSettings(t, appsettings.Settings{ServerURL: "http://localhost:8080/query"})
	_, deliver := captureLogin(t)
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault"), oidcConn("okta", "Okta")})
	authButton(t, p, "auth-signin").TriggerClick()
	if !p.inFlight {
		t.Fatal("click on auth-signin should start the sign-in flow")
	}

	deliver("", errors.New("no account for this identity"))
	p.mu.Lock()
	p.connLoaded = true // keep Update from starting a real /auth/connections fetch
	p.mu.Unlock()
	p.Update()

	if p.inFlight {
		t.Error("inFlight = true after the flow's error result, want false")
	}
	if b := authButton(t, p, "auth-signin"); !b.Enabled {
		t.Error("auth-signin: Enabled = false after the error, want true")
	}
	extras := extraSignInButtons(t, p)
	if len(extras) != 2 {
		t.Fatalf("extra sign-in buttons = %d, want 2", len(extras))
	}
	for i, b := range extras {
		if !b.Enabled {
			t.Errorf("extra button %d: Enabled = false after the error, want true", i)
		}
	}
}

// TestAuthGate_SetConnectionsDuringSignInKeepsExtrasDisabled: rows stamped by
// SetConnections while a sign-in runs come out disabled too, and the offline
// button stays enabled.
func TestAuthGate_SetConnectionsDuringSignInKeepsExtrasDisabled(t *testing.T) {
	seedTestSettings(t, appsettings.Settings{ServerURL: "http://localhost:8080/query"})
	recordLogins(t)
	p := newTestAuthPage(t)
	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault"), oidcConn("okta", "Okta")})
	authButton(t, p, "auth-signin").TriggerClick()
	if !p.inFlight {
		t.Fatal("click on auth-signin should start the sign-in flow")
	}

	p.SetConnections([]authconn.Connection{oidcConn("google", "Google"), oidcConn("vault", "Vault"), oidcConn("okta", "Okta"), oidcConn("azure", "Azure")})

	extras := extraSignInButtons(t, p)
	if len(extras) < 2 {
		t.Fatalf("extra sign-in buttons after the new list = %d, want at least 2", len(extras))
	}
	for i, b := range extras {
		if b.Enabled {
			t.Errorf("extra button %d: Enabled = true after SetConnections during a sign-in, want false", i)
		}
	}
	if b := authButton(t, p, "auth-signin"); b.Enabled {
		t.Error("auth-signin: Enabled = true while a sign-in runs, want false")
	}
	if b := authButton(t, p, "auth-offline"); !b.Enabled {
		t.Error("auth-offline: Enabled = false during a sign-in, want true")
	}
}

// lockedWriter serializes log output into buf, so a test can read the log
// afterwards even while other goroutines may log too.
type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

// captureGateLog redirects the standard logger into a buffer for one test,
// returning the buffer and its guard. Only lines containing
// "sign-in options unavailable" belong to the gate; other goroutines may
// log too, so callers count those lines.
func captureGateLog(t *testing.T) (*sync.Mutex, *bytes.Buffer) {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&lockedWriter{mu: &mu, buf: &buf})
	t.Cleanup(func() { log.SetOutput(prev) })
	return &mu, &buf
}

// gateLogLines returns the logged lines containing the gate's retry phrase.
func gateLogLines(mu *sync.Mutex, buf *bytes.Buffer) []string {
	mu.Lock()
	text := buf.String()
	mu.Unlock()
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "sign-in options unavailable") {
			out = append(out, line)
		}
	}
	return out
}

// TestAuthGate_FailedFetchBacksOff: against a 503 server the page fetches
// once, then waits 2s, 4s, 8s, ... capped at 60s — about 14 requests in 10
// simulated minutes, never one per frame.
func TestAuthGate_FailedFetchBacksOff(t *testing.T) {
	f := newFakeOmni(t, "")
	f.setConnectionsStatus(http.StatusServiceUnavailable)
	useFakeOmni(t, f)
	p := newTestAuthPage(t)
	set := fakeAuthClock(t)
	start := time.Now()
	const step = 100 * time.Millisecond

	driveAuthFrames(t, p, set, start, 1900*time.Millisecond, step, f)
	if n := f.hits("/auth/connections"); n != 1 {
		t.Fatalf("hits after 1.9s = %d, want exactly 1", n)
	}
	rest := driveAuthFrames(t, p, set, start.Add(2*time.Second), 10*time.Minute-2*time.Second, step, f)
	instants := append([]time.Time{start}, rest...)
	if len(instants) < 12 || len(instants) > 15 {
		t.Fatalf("hits in 10 simulated minutes = %d, want between 12 and 15", len(instants))
	}
	prev := time.Duration(0)
	for i := 1; i < len(instants); i++ {
		gap := instants[i].Sub(instants[i-1])
		if gap < prev {
			t.Errorf("gap %d = %v shrank after %v", i, gap, prev)
		}
		if gap > 61*time.Second {
			t.Errorf("gap %d = %v, want at most 61s", i, gap)
		}
		prev = gap
	}
	if last := instants[len(instants)-1].Sub(instants[len(instants)-2]); last < 59*time.Second {
		t.Errorf("last gap = %v, want at least 59s", last)
	}
}

// TestAuthGate_FailureIsLoggedOncePerStreak: the first failure of a streak
// logs once with the error; later failures of the same streak log nothing.
func TestAuthGate_FailureIsLoggedOncePerStreak(t *testing.T) {
	f := newFakeOmni(t, "")
	f.setConnectionsStatus(http.StatusServiceUnavailable)
	useFakeOmni(t, f)
	p := newTestAuthPage(t)
	set := fakeAuthClock(t)
	mu, buf := captureGateLog(t)

	start := time.Now()
	driveAuthFrames(t, p, set, start, 70*time.Second, 100*time.Millisecond, f)
	if p.connFailures < 5 {
		t.Fatalf("failures after 70s = %d, want at least 5", p.connFailures)
	}
	lines := gateLogLines(mu, buf)
	if len(lines) != 1 {
		t.Fatalf("logged gate lines = %d, want exactly 1", len(lines))
	}
	if !strings.Contains(lines[0], "503") {
		t.Errorf("log line = %q, want it to contain 503", lines[0])
	}
}

// TestAuthGate_RecoversAndStopsFetching: after three 503s the server starts
// answering 200; the next retry applies the list and no further request is
// made over 10 more simulated minutes, with no further log line.
func TestAuthGate_RecoversAndStopsFetching(t *testing.T) {
	f := newFakeOmni(t, "")
	f.setConnectionsStatus(http.StatusServiceUnavailable)
	useFakeOmni(t, f)
	p := newTestAuthPage(t)
	set := fakeAuthClock(t)
	mu, buf := captureGateLog(t)

	start := time.Now()
	const step = 100 * time.Millisecond
	driveAuthFrames(t, p, set, start, 10*time.Second, step, f)
	if n := f.hits("/auth/connections"); n != 3 {
		t.Fatalf("hits after 10s = %d, want 3 before recovery", n)
	}
	f.setConnectionsStatus(0)
	driveAuthFrames(t, p, set, start.Add(10*time.Second), 10*time.Minute, step, f)
	if len(p.connections) != 1 || p.connections[0].Name != "google" {
		t.Errorf("connections = %+v, want one entry named google", p.connections)
	}
	p.mu.Lock()
	loaded := p.connLoaded
	p.mu.Unlock()
	if !loaded {
		t.Error("connLoaded = false after a successful fetch, want true")
	}
	if n := f.hits("/auth/connections"); n != 4 {
		t.Errorf("hits after recovery = %d, want 4 (the recovery fetch, then silence)", n)
	}
	if lines := gateLogLines(mu, buf); len(lines) != 1 {
		t.Errorf("logged gate lines = %d, want exactly 1 (no log on recovery)", len(lines))
	}
}

// TestAuthGate_LoadedListIsNotRefetched: with the server answering 200 from
// the start, exactly one fetch happens in 10 simulated minutes.
func TestAuthGate_LoadedListIsNotRefetched(t *testing.T) {
	f := newFakeOmni(t, "")
	useFakeOmni(t, f)
	p := newTestAuthPage(t)
	set := fakeAuthClock(t)
	start := time.Now()
	driveAuthFrames(t, p, set, start, 10*time.Minute, 100*time.Millisecond, f)
	if n := f.hits("/auth/connections"); n != 1 {
		t.Errorf("hits in 10 simulated minutes = %d, want exactly 1", n)
	}
}

// TestAuthGate_HiddenGateStillBacksOff: the shell embeds an AuthPage gate
// that stays in the tree while hidden (signed in), and glimmer keeps
// updating hidden widgets — so against a failing server the hidden gate
// must back off too, not fetch per frame.
func TestAuthGate_HiddenGateStillBacksOff(t *testing.T) {
	theme.SetTheme(themes.Light())
	omni := newFakeOmni(t, "")
	omni.setConnectionsStatus(http.StatusServiceUnavailable)
	signedInSettings(t, omni)
	s := newTestShell(t)
	if gate := authGateOf(t, s); gate.IsVisible() {
		t.Fatal("signed in: auth gate should be hidden")
	}
	gatePage, ok := core.FindByID(s, "auth").(*AuthPage)
	if !ok || gatePage == nil {
		t.Fatal("embedded AuthPage sign-in control not found in the gate slot")
	}
	set := fakeAuthClock(t)
	start := time.Now()
	const step = 100 * time.Millisecond
	for i := 0; i < 600; i++ {
		set(start.Add(time.Duration(i) * step))
		s.Update()
		gatePage.mu.Lock()
		loading := gatePage.connLoading
		gatePage.mu.Unlock()
		if loading {
			deadline := time.Now().Add(5 * time.Second)
			for {
				gatePage.mu.Lock()
				staged := gatePage.connNext != nil
				gatePage.mu.Unlock()
				if staged {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("hidden-gate fetch started at frame %d staged no result within 5s", i)
				}
				time.Sleep(time.Millisecond)
			}
		}
		// No per-frame sleep: the only asynchronous work is the fetch, and the
		// loop above already waits for its result to be staged.
	}
	if n := omni.hits("/auth/connections"); n >= 8 {
		t.Errorf("hidden-gate hits in 60 simulated seconds = %d, want fewer than 8", n)
	}
}
