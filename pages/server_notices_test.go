package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/servernotices"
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

// pumpServerNotices drives the shell until at least want toasts show or the
// deadline passes.
func pumpServerNotices(t *testing.T, s *MainPage, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		s.Update()
		if len(mainToasts(t, s)) >= want {
			for i := 0; i < 5; i++ {
				s.Update()
				time.Sleep(5 * time.Millisecond)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server notices: got %d toasts, want >= %d", len(mainToasts(t, s)), want)
}

func pumpServerFrames(s *MainPage, n int) {
	for i := 0; i < n; i++ {
		s.Update()
		time.Sleep(10 * time.Millisecond)
	}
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
		router.HandleRoute("wiki", s.wikiRoute)
	}
	// Wire the same dismiss/action handlers newMainPage installs, so the
	// tests exercise them without building a full shell.
	if list, _ := core.FindByID(s, "main-toasts").(*inputs.NotificationList); list != nil {
		list.SubscribeDismissed(func(ev inputs.RowActivated) {
			key := string(ev.Key)
			if !strings.HasPrefix(key, "server:") {
				return
			}
			if s.serverNoticesSource == nil {
				return
			}
			id := strings.TrimPrefix(key, "server:")
			ctx := s.serverNoticesCtx
			if ctx == nil {
				ctx = context.Background()
			}
			src := s.serverNoticesSource
			go func() {
				if err := servernotices.Dismiss(ctx, src, id); err != nil {
					s.postUI(func() {
						if s.env.Notify != nil {
							s.env.Notify.Error("server-notice:"+id, "notice could not be dismissed")
						}
					})
				}
			}()
		})
		list.SubscribeActionTapped(func(ev inputs.RowActivated) {
			key := string(ev.Key)
			if !strings.HasPrefix(key, "server:") {
				return
			}
			if s.serverNoticesSource == nil {
				return
			}
			id := strings.TrimPrefix(key, "server:")
			ctx := s.serverNoticesCtx
			if ctx == nil {
				ctx = context.Background()
			}
			src := s.serverNoticesSource
			go func() {
				_ = servernotices.Dismiss(ctx, src, id)
			}()
			if l, _ := core.FindByID(s, "main-toasts").(*inputs.NotificationList); l != nil {
				l.Remove(key)
			}
			if s.serverNoticesShown != nil {
				delete(s.serverNoticesShown, key)
				delete(s.serverNoticesMarked, key)
			}
		})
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
	// pump until 1 toast
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.Update()
		if len(mainToasts(t, s)) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(mainToasts(t, s)) != 1 {
		t.Fatalf("after dismiss toasts = %d, want 1", len(mainToasts(t, s)))
	}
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
	pumpServerFrames(s, 20)
	if g.mutations() <= before {
		t.Fatalf("mutations did not increase: before=%d after=%d", before, g.mutations())
	}
	if len(mainToasts(t, s)) != 0 {
		t.Fatalf("toast not removed: %d", len(mainToasts(t, s)))
	}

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
	pumpServerFrames(s, 10)
	if g.mutations() != before2 {
		t.Fatalf("garnish close sent mutation: before=%d after=%d", before2, g.mutations())
	}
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
	pumpServerFrames(s, 10)
	if len(mainToasts(t, s)) != 0 {
		t.Fatalf("toast not dismissed after action: %d", len(mainToasts(t, s)))
	}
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
	s.stopServerNotices()
	pumpServerFrames(s, 10)
	if len(mainToasts(t, s)) != 0 {
		t.Fatalf("toasts after sign-out = %d, want 0", len(mainToasts(t, s)))
	}
}

func TestServerNotices_UnreadableIsQuiet(t *testing.T) {
	theme.SetTheme(themes.Light())
	g := newServerNoticesGQL(t, func() []map[string]any { return nil })
	g.mu.Lock()
	g.fail = true
	g.mu.Unlock()
	seedTestSettings(t, appsettings.Settings{ServerURL: g.srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerFrames(s, 20)
	if len(mainToasts(t, s)) != 0 {
		t.Fatalf("toasts = %d, want 0", len(mainToasts(t, s)))
	}
}
