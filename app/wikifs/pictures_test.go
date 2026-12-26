package wikifs

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
)

func linked(t *testing.T, set func(*wikifake.Server)) (*wikifake.Server, *WikiFS) {
	t.Helper()
	srv := wikifake.New(map[string]string{"guides/setup.md": doc("Setup", "x")})
	t.Cleanup(srv.Close)
	srv.Images["guides/images/x.png"] = []byte("X")
	if set != nil {
		set(srv)
	}
	return srv, New(srv.Endpoint(), wikifake.Token)
}

func readX(t *testing.T, w *WikiFS) string {
	t.Helper()
	got := make(chan map[string][]byte, 2)
	w.At("d1").FetchDocRelativeAsync(t.Context(), "/guides/setup.md", []string{"images/x.png"}, func(m map[string][]byte) { got <- m })
	return string((<-got)["images/x.png"])
}

// An image is read from the link the plugin answers, with nobody's credential. A
// link that is over is asked for again, once.
func TestAnImageByLink(t *testing.T) {
	srv, w := linked(t, nil)
	if got := readX(t, w); got != "X" {
		t.Fatalf("read %q", got)
	}
	if len(srv.Requests("query")) != 0 || len(srv.Requests("link.get")) != 1 {
		t.Errorf("%d calls to Files, %d uses of a link", len(srv.Requests("query")), len(srv.Requests("link.get")))
	}
	srv.With(func() { srv.DeadLinks = 1 })
	if got := readX(t, w); got != "X" || len(srv.Requests("image.read")) != 3 {
		t.Errorf("after a refused link: %q, %d links asked for in all, want 3", got, len(srv.Requests("image.read")))
	}
	srv.With(func() { srv.DeadLinks = 99 })
	if got := readX(t, w); got != "" || len(srv.Requests("image.read")) != 5 {
		t.Errorf("with every link refused: %q, %d links asked for in all, want 5", got, len(srv.Requests("image.read")))
	}
	for _, r := range srv.Requests("link.get") {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("a link went with %v", r.Header)
		}
	}
	// By this computer's clock every link is over already: it is used all the same.
	srv.With(func() {
		srv.DeadLinks = 0
		srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"path": "p", "url": srv.URL + "/_local/files/guides%2Fimages%2Fx.png?op=get&sig=s",
				"expires_at": time.Now().Add(-time.Hour).Format(time.RFC3339)}, op == "image.read"
		}
	})
	if got := readX(t, w); got != "X" {
		t.Errorf("with a clock that is ahead: %q", got)
	}
}

func TestAnImageOnAnOlderPlugin(t *testing.T) {
	srv, w := linked(t, func(s *wikifake.Server) { s.OldImages = true })
	if got := readX(t, w); got != "X" || len(srv.Requests("link.get")) != 0 {
		t.Errorf("read %q", got)
	}
	if _, err := addX(t, w, "/guides/setup.md"); !errors.Is(err, ErrNoImageLinks) {
		t.Errorf("adding: %v, want ErrNoImageLinks", err)
	}
}

// A PDF comes by link too: no group is asked for or named, and nothing is read from
// Files.
func TestAPDFByLink(t *testing.T) {
	srv, w := linked(t, func(s *wikifake.Server) { s.PDFBytes = []byte("%PDF") })
	read := func() (string, error) {
		t.Helper()
		var r result[string]
		w.At("d1").PDF("/guides/setup.md", func(name string, data []byte, err error) { r.set(name+" "+string(data), err) })
		pump(t, w, "the PDF", func() bool { return r.n > 0 })
		return r.v, r.err
	}
	if got, err := read(); got != "Page.pdf %PDF" || err != nil {
		t.Fatalf("read %q, %v", got, err)
	}
	asked := srv.Requests("pdf")
	if len(asked) != 1 || asked[0].Body["group_id"] != nil || len(srv.Requests("query")) != 0 {
		t.Errorf("asked %v, and %d queries", asked, len(srv.Requests("query")))
	}
	srv.With(func() { srv.DeadLinks = 1 })
	if got, err := read(); got != "Page.pdf %PDF" || err != nil || len(srv.Requests("pdf")) != 3 {
		t.Errorf("after a refused link: %q, %v, asked %d times in all, want 3", got, err, len(srv.Requests("pdf")))
	}
	srv.With(func() { srv.DeadLinks = 99 })
	if _, err := read(); err == nil || strings.Contains(err.Error(), "sig=") {
		t.Errorf("with every link refused: %v", err)
	}
	for _, r := range srv.Requests("link.get") {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("a link went with %v", r.Header)
		}
	}
	// A plugin from before the links answers only the id in Files.
	srv.With(func() {
		srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"file_id": "the.pdf", "name": "Page.pdf"}, op == "pdf"
		}
	})
	if _, err := read(); err == nil {
		t.Error("no link, and no error")
	}
}

func addX(t *testing.T, w *WikiFS, page string) (string, error) {
	t.Helper()
	var r result[string]
	w.At("d1").AddImage(page, "images/new.png", "image/png", []byte("new"), r.set)
	pump(t, w, "the image", func() bool { return r.n > 0 })
	return r.v, r.err
}

func TestAddingAnImage(t *testing.T) {
	srv, w := linked(t, nil)
	if ref, err := addX(t, w, "/guides/setup.md"); err != nil || ref != "images/new.png" || string(srv.Images["guides/images/new.png"]) != "new" {
		t.Fatalf("%q, %v", ref, err)
	}
	var refused *PluginError
	if _, err := addX(t, w, "/guides/none.md"); !errors.As(err, &refused) || refused.Code != "NOT_FOUND" {
		t.Errorf("on a page that is not there: %v", err)
	}
	// Neither a refused link nor one that leads nowhere is told in the error.
	srv.With(func() { srv.DeadLinks = 2 })
	_, err := addX(t, w, "/guides/setup.md")
	// A loopback server that drops each connection without replying: the
	// link leads nowhere, yet the request fails at once. A closed port
	// can hang instead of being refused in a sandbox, so no 127.0.0.1:1.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
	}))
	t.Cleanup(dead.Close)
	srv.With(func() {
		srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return 200, map[string]any{"upload": "u", "url": dead.URL + "/_local/files/x?sig=secret", "method": http.MethodPut}, op == "image.upload"
		}
	})
	_, nowhere := addX(t, w, "/guides/setup.md")
	for _, err := range []error{err, nowhere} {
		if err == nil || slices.ContainsFunc([]string{"sig=", "_local", srv.URL}, func(s string) bool { return strings.Contains(err.Error(), s) }) {
			t.Errorf("err = %v", err)
		}
	}
	srv.With(func() { srv.Answer = nil })
	var r result[string]
	w.At("").AddImage("/guides/setup.md", "images/new.png", "image/png", []byte("new"), r.set)
	if pump(t, w, "the refusal", func() bool { return r.n > 0 }); !errors.Is(r.err, ErrNoDraft) {
		t.Errorf("on the published pages: %v", r.err)
	}
}
