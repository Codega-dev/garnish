package pages

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/ratelimited"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// A page whose requests are refused says so; on 01-01 it showed empty lists.
func TestARefusedRequestShowsANotice(t *testing.T) {
	theme.SetTheme(themes.Light())
	ratelimited.Reset()
	t.Cleanup(ratelimited.Reset)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "360")
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL, APIKey: "user-key"})
	s := newServerNoticesShell(t)
	pumpServerNotices(t, s, 1, 5*time.Second)
	n := mainToasts(t, s)[0]
	if n.Severity != inputs.NoticeError || !strings.Contains(n.Body, "Rate limit exceeded") || !strings.Contains(n.Body, "about 6 minutes") {
		t.Fatalf("notice = %v %q, want an error that names the limit and the wait", n.Severity, n.Body)
	}
	ratelimited.Reset()
	s.Update()
	if left := mainToasts(t, s); len(left) != 0 {
		t.Fatalf("%d notices left after the refusal ended", len(left))
	}
}
