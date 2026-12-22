package fontstore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/canvas"
)

// cutServer stands in for Google Fonts: an upright and an italic TTF
// endpoint serving glimmer's own bundled variable faces (upright +
// slanted cuts), so shaping actually differs between them.
func cutServer(t *testing.T) *httptest.Server {
	t.Helper()
	// From app/fontstore: ../../../glimmer/render/fonts.
	fontDir := "/mnt/c/Users/ricoc/Documents/src/glimmer-plan-task-5b462f88-22a/render/fonts"
	up, err := os.ReadFile(filepath.Join(fontDir, "Geist-Variable.ttf"))
	if err != nil {
		t.Skipf("bundled upright font unavailable: %v", err)
	}
	it, err := os.ReadFile(filepath.Join(fontDir, "Geist-Italic-Variable.ttf"))
	if err != nil {
		t.Skipf("bundled italic font unavailable: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/up.ttf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/ttf")
		_, _ = w.Write(up)
	})
	mux.HandleFunc("/it.ttf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/ttf")
		_, _ = w.Write(it)
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// useTestFontServer lets downloadURL talk to a local TLS font server: the
// server's host is allowlisted and its trusted client is installed.
func useTestFontServer(t *testing.T, srv *httptest.Server) {
	t.Helper()
	oldClient := fontClient
	oldHosts := allowedFontHosts
	client := srv.Client()
	client.Timeout = 5 * time.Second
	fontClient = client
	hosts := make(map[string]struct{}, len(oldHosts)+1)
	for h := range oldHosts {
		hosts[h] = struct{}{}
	}
	hosts["127.0.0.1"] = struct{}{}
	allowedFontHosts = hosts
	t.Cleanup(func() {
		fontClient = oldClient
		allowedFontHosts = oldHosts
	})
}

// testCatalog builds a Catalog with one family whose upright and italic
// cuts point at the local server (Load itself always hits Google, so
// tests assemble entries directly).
func testCatalog(srv *httptest.Server) *Catalog {
	entries := []Entry{{
		Family:    "Test Family",
		Category:  "sans-serif",
		FileURL:   srv.URL + "/up.ttf",
		ItalicURL: srv.URL + "/it.ttf",
	}}
	return &Catalog{entries: entries, byName: map[string]*Entry{"test family": &entries[0]}}
}

// TestDownloadItalic_EndToEnd pins the slanted-run supply chain: the
// italic cut downloads under a non-colliding cache key, registers as
// the family's italic cut, and resolves to measurably slanted shapes.
func TestDownloadItalic_EndToEnd(t *testing.T) {
	srv := cutServer(t)
	useTestFontServer(t, srv)
	ctx := context.Background()
	cache, err := NewDiskCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewDiskCache: %v", err)
	}
	cat := testCatalog(srv)
	reg := NewFaceRegistry()

	up, err := cat.Download(ctx, "Test Family", cache)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if err := reg.Register("Test Family", up); err != nil {
		t.Fatalf("Register: %v", err)
	}
	it, err := cat.DownloadItalic(ctx, "Test Family", cache)
	if err != nil {
		t.Fatalf("DownloadItalic: %v", err)
	}
	// Separate cache keys: the italic bytes must not alias the upright file.
	if upCached, ok := cache.Get("Test Family"); !ok || string(upCached) != string(up) {
		t.Error("upright cut not cached under the family key")
	}
	if itCached, ok := cache.Get(italicCacheKey("Test Family")); !ok || string(itCached) != string(it) {
		t.Error("italic cut not cached under its own key")
	}
	if err := reg.RegisterItalic("Test Family", it); err != nil {
		t.Fatalf("RegisterItalic: %v", err)
	}
	if !reg.HasItalic("Test Family") {
		t.Error("HasItalic = false after RegisterItalic")
	}
	upright := reg.Face(canvas.FaceSpec{Family: "Test Family", SizePx: 16, Weight: 400})
	slanted := reg.Face(canvas.FaceSpec{Family: "Test Family", SizePx: 16, Weight: 400, Italic: true})
	if upright == nil || slanted == nil {
		t.Fatalf("faces: upright=%v slanted=%v", upright != nil, slanted != nil)
	}
	if upright == slanted {
		t.Error("italic resolved the upright face: slant bytes not selected")
	}
	probe := "fledge widget"
	if upright.Advance(probe) == slanted.Advance(probe) {
		t.Errorf("italic advances identically (%d): cut not shaping slanted", upright.Advance(probe))
	}
}

// TestDownloadItalic_NoCut pins the graceful path: families without an
// italic file in the catalog error instead of fetching the upright file
// under an italic key.
func TestDownloadItalic_NoCut(t *testing.T) {
	srv := cutServer(t)
	useTestFontServer(t, srv)
	ctx := context.Background()
	cache, err := NewDiskCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewDiskCache: %v", err)
	}
	cat := testCatalog(srv)
	cat.entries[0].ItalicURL = ""
	if _, err := cat.DownloadItalic(ctx, "Test Family", cache); err == nil {
		t.Error("DownloadItalic should fail when the catalog lists no italic cut")
	}
	if _, err := cat.DownloadItalic(ctx, "Unknown", cache); err == nil {
		t.Error("DownloadItalic should fail for an unknown family")
	}
}
