package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// serverNoticesGQL is a tiny fake GraphQL server for the server-notice tests:
// it answers the notifications query from current() and records mutations.
type serverNoticesGQL struct {
	mu      sync.Mutex
	srv     *httptest.Server
	current func() []map[string]any
	fail    bool
	muts    int
}

func newServerNoticesGQL(t *testing.T, current func() []map[string]any) *serverNoticesGQL {
	g := &serverNoticesGQL{current: current}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := readAll(r)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		g.mu.Lock()
		fail := g.fail
		g.mu.Unlock()
		if strings.Contains(req.Query, "mutation") {
			g.mu.Lock()
			g.muts++
			g.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"updateNotifications":{"id":"ok"}}}`))
			return
		}
		if fail {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"errors":[{"message":"forbidden"}]}`))
			return
		}
		rows := []map[string]any{}
		if g.current != nil {
			rows = g.current()
		}
		b, _ := json.Marshal(rows)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":{"notifications":%s}}`, string(b))
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func readAll(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}

// pumpServerNotices drives the shell until at least want toasts show, then
// checks they stay for a few more frames.
func pumpServerNotices(t *testing.T, s *MainPage, want int, timeout time.Duration) {
	t.Helper()
	shown := func() bool { return len(mainToasts(t, s)) >= want }
	testwait.UntilDo(t, timeout, fmt.Sprintf("at least %d server notice toasts", want), s.Update, shown)
	testwait.StaysDo(t, 25*time.Millisecond, fmt.Sprintf("the %d server notice toasts to stay", want), s.Update, shown)
}

func (g *serverNoticesGQL) mutations() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.muts
}

func newServerNoticesShell(t *testing.T) *MainPage {
	t.Helper()
	s := bareShell(t)
	s.env = NewHostEnv(s.commands)
	s.env.Notify = notify.Func(s.showNote)
	if s.shell != nil {
		router := nav.New(s.shell)
		nav.SetDefault(router)
		router.HandleRoute("tickets", s.ticketsRoute)
	}
	if appsettings.Load().HasDataToken() {
		s.startServerNotices()
	}
	return s
}

func TestServerNotices_OpenOnesAtSignIn(t *testing.T) {
	theme.SetTheme(themes.Light())
	rows := []map[string]any{
		{"id": "i-open", "title": "Info open", "body": "info body", "severity": "info", "readAt": nil, "dismissedAt": nil},
		{"id": "i-dismissed", "title": "Info dismissed", "body": "", "severity": "info", "readAt": nil, "dismissedAt": "2024-01-01T00:00:00Z"},
		{"id": "i-read", "title": "Info read", "body": "", "severity": "info", "readAt": "2024-01-01T00:00:00Z", "dismissedAt": nil},
		{"id": "e-read", "title": "Error read", "body": "", "severity": "error", "readAt": "2024-01-01T00:00:00Z", "dismissedAt": nil},
		{"id": "e-open", "title": "Error open", "body": "", "severity": "error", "readAt": nil, "dismissedAt": nil},
	}
	g := newServerNoticesGQL(t, func() []map[string]any { return rows })
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerNotices(t, s, 3, 5*time.Second)

	toasts := mainToasts(t, s)
	if len(toasts) != 3 {
		t.Fatalf("toasts = %d, want 3", len(toasts))
	}
	sevs := map[string]inputs.NoticeSeverity{}
	for _, n := range toasts {
		sevs[n.Title] = n.Severity
	}
	if sevs["Info open"] != inputs.NoticeInfo {
		t.Errorf("Info open severity = %v, want info", sevs["Info open"])
	}
	if sevs["Error read"] != inputs.NoticeError {
		t.Errorf("Error read severity = %v, want error", sevs["Error read"])
	}
	if sevs["Error open"] != inputs.NoticeError {
		t.Errorf("Error open severity = %v, want error", sevs["Error open"])
	}
}

func TestServerNotices_ArriveLive(t *testing.T) {
	theme.SetTheme(themes.Light())
	var mu sync.Mutex
	rows := []map[string]any{
		{"id": "a", "title": "Notice A", "body": "", "severity": "info", "readAt": nil, "dismissedAt": nil},
	}
	g := newServerNoticesGQL(t, func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		out := make([]map[string]any, len(rows))
		copy(out, rows)
		return out
	})
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerNotices(t, s, 1, 5*time.Second)

	// inserted event
	mu.Lock()
	rows = append(rows, map[string]any{"id": "b", "title": "Notice B", "body": "", "severity": "warning", "readAt": nil, "dismissedAt": nil})
	mu.Unlock()
	if s.serverNoticesSource != nil {
		s.serverNoticesSource.Reload()
	}
	pumpServerNotices(t, s, 2, 5*time.Second)
	if len(mainToasts(t, s)) != 2 {
		t.Fatalf("after insert toasts = %d, want 2", len(mainToasts(t, s)))
	}

	// updated event: a dismissed
	mu.Lock()
	for i := range rows {
		if rows[i]["id"] == "a" {
			rows[i]["dismissedAt"] = "2024-01-01T00:00:00Z"
		}
	}
	mu.Unlock()
	if s.serverNoticesSource != nil {
		s.serverNoticesSource.Reload()
	}
	testwait.UntilDo(t, 5*time.Second, "the dismissed notice's toast to go", s.Update,
		func() bool { return len(mainToasts(t, s)) == 1 })
}

func TestServerNotices_CloseDismissesOnServer(t *testing.T) {
	theme.SetTheme(themes.Light())
	rows := []map[string]any{
		{"id": "c1", "title": "Notice C", "body": "", "severity": "info", "readAt": nil, "dismissedAt": nil},
	}
	g := newServerNoticesGQL(t, func() []map[string]any { return rows })
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerNotices(t, s, 1, 5*time.Second)

	before := g.mutations()
	toasts := mainToasts(t, s)
	if len(toasts) == 0 {
		t.Fatal("no toast to close")
	}
	n := toasts[0]
	n.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 80})
	btn, _ := core.FindByID(n, n.ID()+".close").(*inputs.Button)
	if btn == nil {
		t.Fatal("close button not found")
	}
	btn.TriggerClick()
	testwait.UntilDo(t, 5*time.Second, "the close to reach the server and remove the toast", s.Update,
		func() bool { return g.mutations() > before && len(mainToasts(t, s)) == 0 })

	// garnish toast close sends nothing
	s.showNote(notifyNoteError())
	before2 := g.mutations()
	gt := mainToasts(t, s)
	// find garnish toast (title "boom")
	var garnish *inputs.Notice
	for _, nt := range gt {
		if nt.Body == "boom" {
			garnish = nt
		}
	}
	if garnish != nil {
		garnish.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 80})
		if b, _ := core.FindByID(garnish, garnish.ID()+".close").(*inputs.Button); b != nil {
			b.TriggerClick()
		}
	}
	testwait.StaysDo(t, 100*time.Millisecond, "a garnish toast's close to send no mutation", s.Update,
		func() bool { return g.mutations() == before2 })
}

func notifyNoteError() notify.Note {
	return notify.Note{Topic: "garnish", Kind: notify.Error, Text: "boom"}
}

func TestServerNotices_ActionOpensTheURL(t *testing.T) {
	theme.SetTheme(themes.Light())
	rows := []map[string]any{
		{"id": "a1", "title": "Mention", "body": "", "severity": "info", "actionLabel": "View", "actionUrl": "#/tickets/abc/comments/xyz", "readAt": nil, "dismissedAt": nil},
	}
	g := newServerNoticesGQL(t, func() []map[string]any { return rows })
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerNotices(t, s, 1, 5*time.Second)

	toasts := mainToasts(t, s)
	if len(toasts) == 0 {
		t.Fatal("no toast")
	}
	n := toasts[0]
	n.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 80})
	btn, _ := core.FindByID(n, n.ID()+".action").(*inputs.Button)
	if btn == nil {
		t.Fatal("action button not found")
	}
	btn.TriggerClick()
	// routing should have happened
	page := s.shell.PageAt(s.shell.Active())
	if core.FindByID(page, "tickets") == nil {
		t.Fatalf("active page does not hold tickets widget")
	}
	testwait.UntilDo(t, 5*time.Second, "the action to dismiss its toast", s.Update,
		func() bool { return len(mainToasts(t, s)) == 0 })
}

func TestServerNotices_SignOutClearsThem(t *testing.T) {
	theme.SetTheme(themes.Light())
	rows := []map[string]any{
		{"id": "s1", "title": "Notice S", "body": "", "severity": "warning", "readAt": nil, "dismissedAt": nil},
	}
	g := newServerNoticesGQL(t, func() []map[string]any { return rows })
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerNotices(t, s, 1, 5*time.Second)
	if len(mainToasts(t, s)) == 0 {
		t.Fatal("no toast before sign-out")
	}

	cfg := appsettings.Load()
	cfg.APIKey = ""
	_ = appsettings.Save(cfg)
	s.refreshAuthGate()
	none := func() bool { return len(mainToasts(t, s)) == 0 }
	testwait.UntilDo(t, 5*time.Second, "sign-out to clear the toasts", s.Update, none)
	testwait.StaysDo(t, 100*time.Millisecond, "the toasts to stay cleared after sign-out", s.Update, none)
}

// On the desktop the shell stays when somebody else signs in, also with no frame in between
// in which nobody was signed in. From then on nothing is asked for the person before, and
// their name goes at once.
func TestAnotherSignIn_NothingGoesOnForThePersonBefore(t *testing.T) {
	theme.SetTheme(themes.Light())
	g := newServerNoticesGQL(t, func() []map[string]any { return nil })
	var mu sync.Mutex
	asked := map[string]int{}
	next := g.srv.Config.Handler
	g.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked[r.Header.Get("Authorization")]++
		mu.Unlock()
		next.ServeHTTP(w, r)
	})
	count := func(who string) int {
		mu.Lock()
		defer mu.Unlock()
		return asked["Bearer "+who]
	}
	settings := appsettings.Settings{ServerURL: g.srv.URL, APIKey: "ann"}
	seedTestSettings(t, settings)
	s := newServerNoticesShell(t)
	s.filesPage = core.FindByID(s, "files").(*Files)
	s.filesPage.Wire(notify.Func(s.showNote))
	s.voiceReqs, s.voiceStopped = make(chan func()), make(chan struct{}) // as in the app
	t.Cleanup(func() { close(s.voiceStopped) })
	names := map[string]chan string{"ann": make(chan string, 1), "bea": make(chan string, 1)}
	s.barIdentityProbe = func(token string) string { return <-names[token] }
	names["ann"] <- "Ann"
	btn := avatarButtonOf(t, s)
	testwait.UntilDo(t, 5*time.Second, "ann's name", s.Update, func() bool { return btn.Tooltip == "Signed in as Ann" })

	settings.APIKey = "bea"
	if err := appsettings.Save(settings); err != nil {
		t.Fatal(err)
	}
	s.Update()
	if btn.IsVisible() {
		t.Errorf("the avatar says %q", btn.Tooltip)
	}
	was := count("ann")
	s.serverNoticesSource.Reload()
	testwait.UntilDo(t, 5*time.Second, "requests of bea", s.Update, func() bool { return count("bea") > 1 })
	names["ann"] <- "Ann"
	late := make(chan struct{})
	go func() {
		s.resolveBarIdentityAsync("ann") // an answer that comes late
		close(late)
	}()
	testwait.UntilDo(t, 5*time.Second, "the late answer", s.Update, func() bool {
		select {
		case <-late:
			return true
		default:
			return false
		}
	})
	if btn.IsVisible() {
		t.Errorf("the avatar says %q", btn.Tooltip)
	}
	names["bea"] <- "Bea"
	testwait.UntilDo(t, 5*time.Second, "bea's name", s.Update, func() bool { return btn.Tooltip == "Signed in as Bea" })
	if n := count("ann"); n != was {
		t.Errorf("%d requests in the name of ann", n-was)
	}
	if got := s.filesPage.token; got != "bea" {
		t.Errorf("the Files page reads as %q", got)
	}
}

func TestServerNotices_UnreadableIsQuiet(t *testing.T) {
	theme.SetTheme(themes.Light())
	g := newServerNoticesGQL(t, func() []map[string]any { return nil })
	g.mu.Lock()
	g.fail = true
	g.mu.Unlock()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	testwait.StaysDo(t, 200*time.Millisecond, "an unreadable notifications table to show no toast", s.Update,
		func() bool { return len(mainToasts(t, s)) == 0 })
	n := 0
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, "server notifications unavailable") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("log lines = %d, want 1; got %q", n, buf.String())
	}
}
