package pages

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/openurl"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/authconn"
	"example.com/garnish/app/signin"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// AuthPage is garnish's startup sign-in gate. When no per-user credential is
// stored, cmd/garnish shows this full-screen page; each OIDC connection gets
// its own "Sign in with …" button running the omni SSO loopback flow (native
// only — see package signin), storing the minted per-user API key in appsettings,
// and calling onAuthed so the shell can take over. Email-OTP connections
// render as a note only — the code form is not this client.
//
// **invariant:** the loopback flow's result reaches the UI only through Update
// (the per-frame tick); the callback goroutine never touches widgets directly.
//
// **invariant:** the connections list is fetched at most once successfully,
// and after a failure the next fetch waits connRetryDelay of the failure
// count measured from that failed fetch.
type AuthPage struct {
	*core.BaseWidget
	card      *inputs.Container
	signInBtn *inputs.Button
	subtitle  *inputs.Label
	status    *inputs.NotificationList
	onAuthed  func()

	mu       sync.Mutex
	pending  *authResult // staged by the loopback goroutine, drained in Update
	connNext *connResult // staged by the connections fetch, drained in Update
	inFlight bool

	connections []authconn.Connection // last applied /auth/connections list
	connLoading bool                  // a fetch is in flight
	connLoaded  bool                  // a fetch has succeeded
	// connFailures counts consecutive failed fetches and connFailedAt is the
	// instant of the most recent failed fetch; both are touched only by Update
	// on the UI goroutine, so they need no lock.
	connFailures int
	connFailedAt time.Time
	primaryConn  string                                   // oidc[0].Name from the last SetConnections; "" while unknown
	extraSrc     *inputs.SliceSource[authconn.Connection] // one row per OIDC connection beyond the first
	extraBox     *inputs.Container                        // auth-extra-signin, shown while it has rows
	emailNote    *inputs.Label                            // static note, visible while an email connection exists
	left         bool                                     // the browser is loading the page anew
}

type authResult struct {
	key string
	err error
}

// DesktopAuthSupported reports whether the sign-in flow exists in this
// build. It does in both: natively as a loopback listener, in the browser as a
// same-tab redirect (package signin).
func DesktopAuthSupported() bool { return true }

// beginLogin starts the platform sign-in flow: signin.Start, which natively
// binds the loopback listener and opens the system browser at omni's
// /auth/<connection>/login. It is a variable only so the package's tests can
// replace it — a test that clicks a sign-in button must never open a real
// browser at a live server (each stray tab is a login that fails with a stale
// state cookie, or, if completed, mints an orphan 90-day API key).
var beginLogin = func(origin, connection string, onToken func(key string, err error)) {
	signin.Start(signin.Request{App: "garnish", Origin: origin, Connection: connection}, onToken)
}

// authClock is the clock the connections retry waits against. A variable
// only so tests can set the time, as clock in gqlsource is.
var authClock = time.Now

// connRetryBase is the wait after the first failed connections fetch; a
// short start so a server restarting as the app opens recovers quickly.
const connRetryBase = 2 * time.Second

// connRetryMax caps the doubling retry wait, matching maxRateLimitBackoff
// in gqlsource so a hidden signed-in gate costs about one request a minute.
const connRetryMax = time.Minute

// connRetryDelay is the wait after failures consecutive failed connections
// fetches (1 or more): connRetryBase doubled per further failure, capped at
// connRetryMax. It loops and stops doubling at the cap so a very large
// count cannot overflow into a negative duration. A count below 1 returns
// connRetryBase.
func connRetryDelay(failures int) time.Duration {
	if failures < 1 {
		return connRetryBase
	}
	d := connRetryBase
	for i := 1; i < failures; i++ {
		if d >= connRetryMax/2 {
			return connRetryMax
		}
		d *= 2
	}
	return d
}

// reloadPage is appsettings.ReloadPage, for tests to replace.
var reloadPage = appsettings.ReloadPage

// NewAuthPage builds the sign-in gate. onAuthed is invoked on the UI goroutine
// after a credential has been stored.
func NewAuthPage(onAuthed func()) *AuthPage {
	p := &AuthPage{BaseWidget: core.NewBaseWidget("auth"), onAuthed: onAuthed}
	p.extraSrc = &inputs.SliceSource[authconn.Connection]{Key: func(c authconn.Connection) inputs.RowKey { return inputs.RowKey(c.Name) }, Row: func(c authconn.Connection) inputs.Row {
		return inputs.Row{Key: inputs.RowKey(c.Name), Record: map[string]any{"label": "Sign in with " + c.Display()}}
	}}
	p.Build()
	p.build()
	if said := appsettings.Goodbye(); said != "" { // the page before signed somebody out
		p.setStatus(said, inputs.NoticeWarning)
	}
	return p
}

// ExtraSignInSource serves the sign-in buttons after the primary one: one row per OIDC connection beyond the first, keyed by connection name, labelled "Sign in with <display>".
func (p *AuthPage) ExtraSignInSource() *inputs.SliceSource[authconn.Connection] { return p.extraSrc }

// NewAuthGate builds the sign-in gate with no completion hook: the form a
// host's Build() declares (main_page.glimmer.go's auth-gate). The host's
// wiring sets onAuthed after Build, so the declared gate and the one
// NewAuthPage builds behave the same once wired.
func NewAuthGate() *AuthPage { return NewAuthPage(nil) }

// init registers the gate under the name AuthGate in glimmer's catalog and
// the project-widget builders, as designs.go does for Designs, so a page's
// Build() that declares NewAuthGate() parses, round-trips and previews.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "AuthGate",
		Summary:     "Sign-in gate: Google sign-in, offline entry and the connection status line.",
		Category:    "",
		Constructor: "NewAuthGate",
		Qualifier:   "pages",
		ImportPath:  "example.com/garnish/pages",
		New:         func(string) core.Widget { return NewAuthGate() },
	})
	projectwidgets.Builders["AuthGate"] = func() core.Widget { return NewAuthGate() }
	projectwidgets.BuilderQualifiers["AuthGate"] = "pages"
	projectwidgets.BuilderSourcePaths["AuthGate"] = "pages/auth_page.glimmer.go"
}

func (p *AuthPage) build() {
	p.card = core.FindByID(p, "auth-card").(*inputs.Container)
	p.signInBtn = core.FindByID(p, "auth-signin").(*inputs.Button)
	p.status = core.FindByID(p, "auth-status").(*inputs.NotificationList)
	p.subtitle = core.FindByID(p, "auth-subtitle").(*inputs.Label)
	p.emailNote = core.FindByID(p, "auth-email-note").(*inputs.Label)
	p.extraBox = core.FindByID(p, "auth-extra-signin").(*inputs.Container)
	// The card centers its column. Build installs a vertical layout without
	// keeping the handle, so reach it through the layout engine.
	if vl, ok := p.card.LayoutEngine().(*layout.VerticalLayout); ok {
		vl.CrossAlign = core.AlignCenter
	}
	// The title's Headline role is declared in Build (auth_page.glimmer.go).
	p.subtitle.Typography = theme.UITextStyleLabel
	// Clicks are wired in Build (the // Wires section): the primary button to
	// onPrimarySignIn, the offline button to useOffline. Nothing subscribes
	// here, so the Connect tab sees every connection on this page.
	p.status.Hide()
}

// useOffline skips authentication and enters the app with no credential. Server
// data can't load (queries 401 → empty pages), but local work — the designer,
// theme editor, file editing — is unaffected. No credential is stored, so the
// next launch offers sign-in again (there's no in-app sign-in yet, so we must
// not strand the user in a persistent offline state).
//
// Deliberately not gated on inFlight: a sign-in that errored in the browser
// (e.g. "no account for this identity") never hits the loopback callback, so
// inFlight would stay true until the 5-minute timeout — and that must not block
// the user's explicit choice to continue offline. Entering the shell discards
// this page, so any late loopback result is simply ignored.
func (p *AuthPage) useOffline() {
	if p.onAuthed != nil {
		p.onAuthed()
	}
}

// Measure floors the gate at its card's content size. Layout centers the card
// at that size, so a smaller rect would paint the card outside the page.
func (p *AuthPage) Measure(c render.Constraints) render.Size {
	p.Hints.Min = p.card.Measure(render.Constraints{})
	return core.ClampSize(render.Size{}, p.Hints, c)
}

// Layout centers the content-sized card in the page. Overriding Layout (not
// Children/Draw) keeps the embedded BaseWidget.Draw painting the card.
func (p *AuthPage) Layout(r render.Rect) {
	p.SetBounds(r)
	sz := p.card.Measure(render.Constraints{MaxW: r.W, MaxH: r.H})
	x := r.X + (r.W-sz.W)/2
	y := r.Y + (r.H-sz.H)/2
	if x < r.X {
		x = r.X
	}
	if y < r.Y {
		y = r.Y
	}
	p.card.Layout(render.Rect{X: x, Y: y, W: sz.W, H: sz.H})
}

// connResult stages a connections fetch for Update to apply.
type connResult struct {
	conns []authconn.Connection
	err   error // non-nil when the fetch failed; conns is then empty
}

// Update drains the loopback flow's result on the UI goroutine: it stores the
// minted key and hands off to the shell, or shows the error. It also kicks
// off the connections fetch (first frame with a server origin) and applies
// it when it lands: a failed fetch is retried after a doubling wait, a
// successful one is never repeated.
//
// In the browser another tab may have signed in. The page is then loaded anew, for
// that sign-in, as this one has none (appsettings.PinKey).
func (p *AuthPage) Update() {
	if !p.left && appsettings.KeyReplaced() && !appsettings.Load().HasDataToken() {
		p.left = true
		reloadPage("")
	}
	p.mu.Lock()
	res := p.pending
	p.pending = nil
	conn := p.connNext
	p.connNext = nil
	loading, loaded := p.connLoading, p.connLoaded
	p.mu.Unlock()
	if conn != nil && conn.err != nil {
		p.mu.Lock()
		p.connLoading = false
		loading = false
		p.mu.Unlock()
		p.connFailures++
		p.connFailedAt = authClock()
		if p.connFailures == 1 {
			log.Printf("garnish: sign-in options unavailable (%v); retrying, the wait doubles up to %s", conn.err, connRetryMax)
		}
		conn = nil
	} else if conn != nil {
		p.mu.Lock()
		p.connLoaded = true
		p.connLoading = false
		loaded, loading = true, false
		p.mu.Unlock()
		p.connFailures = 0
		p.SetConnections(conn.conns)
		conn = nil
	}
	if !loaded && !loading && (p.connFailures == 0 || authClock().Sub(p.connFailedAt) >= connRetryDelay(p.connFailures)) {
		p.loadConnections()
	}
	if res == nil {
		return
	}

	p.inFlight = false
	p.setSignInEnabled()
	if res.err != nil {
		p.setStatus(signInFailure(res.err), inputs.NoticeError)
		return
	}
	cfg := appsettings.Load()
	cfg.APIKey = res.key
	if err := appsettings.Save(cfg); err != nil {
		p.setStatus("Couldn't save your credential: "+err.Error(), inputs.NoticeError)
		return
	}
	p.setStatus("Signed in — loading…", inputs.NoticeSuccess)
	if p.onAuthed != nil {
		p.onAuthed()
	}
}

// signInFailure is the status line for a failed sign-in. A server address
// that is not a web address gets its own message, naming the Settings field
// to fix; the error is not echoed, as the address can carry a token.
func signInFailure(err error) string {
	if errors.Is(err, openurl.ErrNotWebURL) {
		return "Sign-in failed: the server address in Settings is not a web address. Use one starting with http:// or https://."
	}
	return "Sign-in failed: " + err.Error()
}

// onPrimarySignIn kicks off the loopback flow for the page's primary
// connection. It is the Build wire's handler for the primary button, so it
// is connected once and never re-subscribed: the connection it uses is the
// first OIDC connection from the last SetConnections (captured in
// primaryConn), falling back to defaultConnection while the list is still
// loading — the same connection the old per-apply re-subscription captured.
// The result returns asynchronously via the callback, which only stages it
// for Update to apply on the UI goroutine.
func (p *AuthPage) onPrimarySignIn() {
	name := p.primaryConn
	if name == "" {
		name = p.defaultConnection()
	}
	p.startSignInFor(name)
}

// defaultConnection is the connection onPrimarySignIn uses while the list
// is still loading: the sole OIDC connection when exactly one is known,
// else "google" (the historical single-provider path — kept while the
// list is still loading or the server predates /auth/connections).
func (p *AuthPage) defaultConnection() string {
	var oidc []authconn.Connection
	for _, c := range p.connections {
		if c.IsOIDC() {
			oidc = append(oidc, c)
		}
	}
	if len(oidc) == 1 {
		return oidc[0].Name
	}
	return "google"
}

// setSignInEnabled applies the in-flight state to every sign-in button: the
// primary one and each stamped extra row are disabled while a sign-in runs
// and enabled again when it ends, so no click lands on a dead control. The
// offline button is deliberately untouched: useOffline stays reachable even
// while inFlight is set (see its comment).
func (p *AuthPage) setSignInEnabled() {
	p.signInBtn.SetEnabled(!p.inFlight)
	for _, ch := range p.extraBox.Children() {
		if b, ok := ch.(*inputs.Button); ok {
			b.SetEnabled(!p.inFlight)
		}
	}
}

// startSignInFor kicks off the loopback flow for connection. The result
// returns asynchronously via the callback, which only stages it for
// Update to apply on the UI goroutine.
func (p *AuthPage) startSignInFor(connection string) {
	if p.inFlight {
		return
	}
	origin := appsettings.Load().Origin()
	if origin == "" {
		p.setStatus("Set the data server URL in Settings first.", inputs.NoticeError)
		return
	}
	p.inFlight = true
	p.setSignInEnabled()
	p.setStatus("Opening your browser to finish signing in…", inputs.NoticeInfo)
	beginLogin(origin, connection, func(key string, err error) {
		p.mu.Lock()
		p.pending = &authResult{key: key, err: err}
		p.mu.Unlock()
	})
}

// setStatus updates the alert banner, hiding it when msg is empty.
func (p *AuthPage) setStatus(msg string, tone inputs.NoticeSeverity) {
	if p.status == nil {
		return
	}
	if msg == "" {
		p.status.Hide()
		return
	}
	p.status.SetSeverity(tone)
	p.status.SetBody(msg)
	p.status.Show()
}

// loadConnections starts one /auth/connections fetch in the background,
// staging the result for Update to apply on the UI goroutine. A fetch
// failure is staged as an error and retried after a doubling wait; a
// successful fetch is never repeated. While the list is still loading the
// page keeps its default single-button layout, which is the pre-connections
// behavior against an old or unreachable server.
func (p *AuthPage) loadConnections() {
	p.mu.Lock()
	if p.connLoading || p.connLoaded {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	origin := appsettings.Load().Origin()
	if origin == "" {
		return
	}
	p.mu.Lock()
	if p.connLoading || p.connLoaded {
		p.mu.Unlock()
		return
	}
	p.connLoading = true
	p.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client, err := authconn.New(origin)
		if err != nil {
			p.mu.Lock()
			p.connNext = &connResult{err: err}
			p.mu.Unlock()
			return
		}
		conns, err := client.List(ctx)
		if err != nil {
			p.mu.Lock()
			p.connNext = &connResult{err: err}
			p.mu.Unlock()
			return
		}
		p.mu.Lock()
		p.connNext = &connResult{conns: conns}
		p.mu.Unlock()
	}()
}

// SetConnections applies the /auth/connections list to the gate: one button
// per OIDC connection using its display name (with exactly one the page
// behaves as today — the same button, relabeled identically for "Google");
// with zero the reason shows and no button is offered (no dead controls).
// Email-OTP connections render as a note only — the code form is not this
// plan. Synchronous and UI-goroutine-only, so tests drive it directly.
//
// The primary button and the offline button are wired in Build; the extra
// buttons are stamped from ExtraSignInSource, and the email note is a
// static Build child toggled here — so this method adds, removes, and
// subscribes nothing.
func (p *AuthPage) SetConnections(conns []authconn.Connection) {
	p.connections = append([]authconn.Connection(nil), conns...)

	var oidc []authconn.Connection
	var email []authconn.Connection
	for _, c := range conns {
		switch {
		case c.IsOIDC():
			oidc = append(oidc, c)
		case c.IsEmail():
			email = append(email, c)
		}
	}

	if len(oidc) == 0 {
		p.primaryConn = ""
		p.signInBtn.SetVisible(false)
		p.subtitle.SetText("No sign-in methods are configured on this server — ask your operator to enable one.")
	} else {
		p.primaryConn = oidc[0].Name
		p.signInBtn.SetVisible(true)
		p.signInBtn.Label.SetText("Sign in with " + oidc[0].Display())
		p.subtitle.SetText("Use your " + oidc[0].Display() + " account to continue.")
	}

	var extra []authconn.Connection
	if len(oidc) > 1 {
		extra = oidc[1:]
	}
	p.extraSrc.Items = extra
	p.extraSrc.Reload()
	p.extraBox.SetVisible(len(extra) > 0)
	p.emailNote.SetVisible(len(email) > 0)
	// Last, after Reload stamped the rows, so new rows follow inFlight too.
	p.setSignInEnabled()
	p.card.Repaint()
}
