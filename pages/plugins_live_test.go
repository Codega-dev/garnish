package pages

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestPluginsLiveCards stamps real roster rows against a live server: the
// roster query (projection + order) must succeed and each row must land in
// the page model exactly once. Env-gated — it needs the user's server
// and token — so it is a tool, not a suite member:
//
//	PLUGIN_LIVE=1 go test ./pages -run TestPluginsLiveCards -v
func TestPluginsLiveCards(t *testing.T) {
	if os.Getenv("PLUGIN_LIVE") == "" {
		t.Skip("needs a live server: PLUGIN_LIVE=1 go test ./pages -run TestPluginsLiveCards")
	}
	p := NewPlugins()
	// The roster container is designer-owned now; bind the live source
	// into a scratch host and pump it headlessly instead.
	scratch := inputs.NewContainer("live-scratch")
	p.bindRosterSource(scratch, serverHasPluginConfigColumns(), serverHasPluginApprovalColumns())
	p.rosterSrc.Activate()
	deadline := time.Now().Add(25 * time.Second)
	for {
		p.drain()
		scratch.Update()
		if len(p.rows) > 0 {
			var titles []string
			for name := range p.rows {
				titles = append(titles, name)
			}
			t.Logf("stamped %d rows: %v", len(titles), titles)
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no rows stamped in 25s — the registrations query still fails or stamps nothing")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestPluginsLiveShot renders the stamped page to a PNG for eyeballing.
// Same gate as above; writes alongside the test output dir when PLUGIN_SHOT
// names one, else the OS temp dir:
//
//	PLUGIN_LIVE=1 PLUGIN_SHOT=C:\tmp\shots go test ./pages -run TestPluginsLiveShot
func TestPluginsLiveShot(t *testing.T) {
	if os.Getenv("PLUGIN_LIVE") == "" {
		t.Skip("needs a live server: PLUGIN_LIVE=1 go test ./pages -run TestPluginsLiveShot")
	}
	theme.SetTheme(themes.Light())
	p := NewPlugins()
	mw := newTestWindow(t, p)
	const w, h = 1400, 900
	mw.MeasureAndLayout(w, h)
	scratch := inputs.NewContainer("live-shot-scratch")
	p.bindRosterSource(scratch, serverHasPluginConfigColumns(), serverHasPluginApprovalColumns())
	p.rosterSrc.Activate()
	deadline := time.Now().Add(25 * time.Second)
	for {
		p.drain()
		mw.MeasureAndLayout(w, h)
		mw.UpdateRoot()
		scratch.Update()
		if len(p.rows) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no rows stamped in 25s")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Let live describes land (selection-time loads are async reverse-RPC),
	// so the shot shows forms, not just the roster.
	for i := 0; i < 30; i++ {
		p.drain()
		mw.MeasureAndLayout(w, h)
		mw.UpdateRoot()
		time.Sleep(100 * time.Millisecond)
	}
	mw.MeasureAndLayout(w, h)
	mw.UpdateRoot()
	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
	mw.DrawSurface(surf)
	dir := os.Getenv("PLUGIN_SHOT")
	if dir == "" {
		dir = os.TempDir()
	}
	out := filepath.Join(dir, "plugins-live.png")
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create shot: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatalf("encode shot: %v", err)
	}
	t.Logf("shot: %s", out)
}
