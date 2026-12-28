package pages

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// fillPalette puts n runnable commands on s, so the palette has a list
// longer than its own height.
func fillPalette(t *testing.T, s *MainPage, n int) {
	t.Helper()
	s.commands = action.New()
	for i := range n {
		id := fmt.Sprintf("test.command%02d", i)
		if err := s.commands.Declare(action.Action{ID: id, Label: fmt.Sprintf("Test command %02d", i)}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.commands.Handle(nil, id, action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			return action.Result{}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
}

// paletteWindow opens the palette over a bare shell in a w x h window and
// returns the shell with the window's picture before and after.
func paletteWindow(t *testing.T, w, h int, filter string) (*MainPage, *image.RGBA, *image.RGBA) {
	t.Helper()
	s := bareShell(t)
	fillPalette(t, s, 24)
	mw := newTestWindow(t, s)
	paint := func() *image.RGBA {
		surf := canvas.NewCPUSurface(w, h)
		for range 3 {
			mw.MeasureAndLayout(w, h)
			mw.UpdateRoot()
			surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
			mw.DrawSurface(surf)
		}
		return any(surf).(interface{ Image() *image.RGBA }).Image()
	}
	before := paint()
	s.showPalette(filter)
	t.Cleanup(s.paletteDialog.Close)
	return s, before, paint()
}

// TestPaletteCenteredOverWholeWindow pins where the palette opens: centred
// in the window, with the backdrop dimming every corner of it, and with a
// content size of 560x420 that shrinks only when the window is too small for
// it and never changes with the filter.
func TestPaletteCenteredOverWholeWindow(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	margin := theme.Active().Tokens.Space(theme.ScreenMarginUnits)

	for _, c := range []struct {
		name         string
		th           *theme.Theme
		w, h         int
		filter       string
		wantW, wantH int // content size
	}{
		{"light", themes.Light(), 1400, 900, "", 560, 420},
		{"dark", themes.Dark(), 1400, 900, "", 560, 420},
		{"filtered to one row", themes.Light(), 1400, 900, "command 07", 560, 420},
		// 420x320 less the margins (32) and the dialog's own padding (48).
		{"small", themes.Light(), 420, 320, "", 340, 240},
	} {
		t.Run(c.name, func(t *testing.T) {
			theme.SetTheme(c.th)
			s, before, after := paletteWindow(t, c.w, c.h, c.filter)
			b := s.paletteDialog.Bounds()
			if dx, dy := 2*b.X+b.W-c.w, 2*b.Y+b.H-c.h; dx < -1 || dx > 1 || dy < -1 || dy > 1 {
				t.Errorf("palette at %v is not centred in %dx%d", b, c.w, c.h)
			}
			if b.X < margin || b.Y < margin {
				t.Errorf("palette at %v is closer than %d to the window's edge", b, margin)
			}
			if got := s.paletteDialog.Content.Bounds(); got.W != c.wantW || got.H != c.wantH {
				t.Errorf("palette content = %dx%d, want %dx%d", got.W, got.H, c.wantW, c.wantH)
			}
			for _, p := range []image.Point{{1, 1}, {c.w - 2, 1}, {1, c.h - 2}, {c.w - 2, c.h - 2}} {
				if was, is := before.RGBAAt(p.X, p.Y), after.RGBAAt(p.X, p.Y); is.R >= was.R {
					t.Errorf("window corner %v is not dimmed: %v before, %v with the palette open", p, was, is)
				}
			}
			// PALETTE_OUT=<dir> also writes the picture.
			if dir := os.Getenv("PALETTE_OUT"); dir != "" {
				writePalettePNG(t, filepath.Join(dir, c.name+".png"), after)
			}
		})
	}
}

// TestPaletteListScrolls pins that a list longer than the palette can still
// be reached: the wheel moves the list's last row into the content area.
func TestPaletteListScrolls(t *testing.T) {
	s, _, _ := paletteWindow(t, 1400, 900, "")
	view := s.paletteDialog.Content.Bounds()
	list := core.FindByID(s.paletteDialog, "palette.list")
	if list == nil {
		t.Fatal("palette list not found")
	}
	if b := list.Bounds(); b.Y+b.H <= view.Y+view.H {
		t.Fatalf("list %v fits in %v; the test needs a longer one", b, view)
	}
	sc, ok := s.paletteDialog.Content.(core.Scroller)
	if !ok {
		t.Fatalf("palette content %T does not scroll", s.paletteDialog.Content)
	}
	sc.ScrollBy(0, 1<<16)
	if b := list.Bounds(); b.Y+b.H > view.Y+view.H {
		t.Errorf("after scrolling to the end the list ends at %d, below the palette's %d", b.Y+b.H, view.Y+view.H)
	}
}

func writePalettePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
