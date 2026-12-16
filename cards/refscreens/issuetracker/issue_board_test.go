package issuetracker

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestBoardRenders draws the COMPILED board page light and dark; it writes
// issueboard-{light,dark}.png when REFSCREEN_OUT names a directory.
func TestBoardRenders(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	for _, mode := range []struct {
		name string
		th   *theme.Theme
	}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
		t.Run(mode.name, func(t *testing.T) {
			theme.SetTheme(mode.th)
			var root core.Widget = NewIssueBoard()
			t.Cleanup(func() { core.FireUnmount(root) })
			root.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
			root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
			surf := canvas.NewCPUSurface(pageW, pageH)
			surf.FillRect(image.Rect(0, 0, pageW, pageH), theme.Active().Tokens.Surface)
			root.Draw(surf)
			if out == "" {
				return
			}
			f, err := os.Create(filepath.Join(out, "issueboard-"+mode.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, surf.Image()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestBoardPageCheck runs the page-level checks over the parsed board file.
func TestBoardPageCheck(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile("issue_board.glimmer.go", pageW, pageH)
	if err != nil {
		t.Fatalf("the designer's reader refuses issue_board.glimmer.go: %v", err)
	}
	for _, f := range findings {
		sev := "advisory"
		if f.Severity == conformance.Blocking {
			sev = "blocking"
		}
		t.Errorf("[%s %s] %s", sev, f.Rule, f.Message)
	}
}

// TestDetailTall draws the detail page 1440x2000 so the scrolled-off lower
// half (activity tabs) can be read; it writes issuedetail-tall.png when
// REFSCREEN_OUT names a directory.
func TestDetailTall(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	var root core.Widget = NewIssueDetail()
	t.Cleanup(func() { core.FireUnmount(root) })
	const h = 2000
	root.Measure(render.Constraints{MaxW: pageW, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: h})
	surf := canvas.NewCPUSurface(pageW, h)
	surf.FillRect(image.Rect(0, 0, pageW, h), theme.Active().Tokens.Surface)
	root.Draw(surf)
	f, err := os.Create(filepath.Join(out, "issuedetail-tall.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestDetailNarrow draws the compiled detail page at 800x900 (the page has no
// responsive swap, so this shows how it degrades); it writes
// issuedetail-narrow.png when REFSCREEN_OUT names a directory.
func TestDetailNarrow(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	var root core.Widget = NewIssueDetail()
	t.Cleanup(func() { core.FireUnmount(root) })
	const w, h = 800, 900
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
	root.Draw(surf)
	f, err := os.Create(filepath.Join(out, "issuedetail-narrow.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}
