//go:build shots

package pages

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"example.com/garnish/app/databinding"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestZZBugShotRenders drives the whole chain the bugs page uses — fence body →
// page parse → materialize → reproduce the failing layout → Stage with marks —
// and writes the composite to a PNG, so the picture can be checked by eye
// without launching the GUI. Env-gated; not part of the suite.
//
//	BUGSHOT_OUT=<abs .png> go test ./pages -run TestZZBugShotRenders -v
func TestZZBugShotRenders(t *testing.T) {
	out := os.Getenv("BUGSHOT_OUT")
	if out == "" {
		t.Skip("set BUGSHOT_OUT")
	}
	// Without a theme every token is the zero value and the render is a blank
	// image with no error.
	theme.SetTheme(themes.Light())

	page := os.Getenv("BUGSHOT_PAGE")
	if page == "" {
		page = "pages/configure_binding.glimmer.go"
	}
	// Build the fence the way the record binding does — AsFence over the row's
	// data column — so this exercises the whole chain rather than a hand-written
	// body: column value → fence → embed → picture.
	rule := os.Getenv("BUGSHOT_RULE")
	if rule == "" {
		rule = "clipping"
	}
	msg := os.Getenv("BUGSHOT_MESSAGE")
	if msg == "" {
		msg = "page clipping at 1000x700: child Stepper_step_2 (0,694 1000x24) escapes parent Stepper"
	}
	fence := databinding.AsFence(bugShotFence, map[string]any{
		"source": "pagecheck", "rule": rule, "repo": "garnish", "path": page,
		"component": "garnish/pages", "message": msg,
	})
	if fence == "" {
		t.Fatal("AsFence produced nothing for a populated finding")
	}
	// Strip the delimiters the editor's parse removes before handing the body
	// to the builder.
	body := strings.TrimSuffix(strings.TrimPrefix(fence, "```"+bugShotFence+"\n"), "```\n")
	embed := newBugShotEmbed(body)
	w := embed.Widget()

	const colW = 900
	sz := w.Measure(render.Constraints{MaxW: colW, MaxH: 4000})
	t.Logf("embed measures %dx%d in a %dpx column", sz.W, sz.H, colW)
	if sz.W <= 0 || sz.H <= 0 {
		t.Fatalf("embed measured empty (%dx%d) — nothing was staged", sz.W, sz.H)
	}
	w.Layout(render.Rect{X: 0, Y: 0, W: sz.W, H: sz.H})

	surf := canvas.NewCPUSurface(sz.W, sz.H)
	surf.FillRect(image.Rect(0, 0, sz.W, sz.H), theme.Active().Tokens.Surface)
	w.Draw(surf)
	img := surf.Image()

	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}

	// A themeless or failed render is a uniform field; assert real ink.
	seen := map[color.RGBA]int{}
	for y := 0; y < sz.H; y += 3 {
		for x := 0; x < sz.W; x += 3 {
			seen[img.RGBAAt(x, y)]++
		}
	}
	if len(seen) < 8 {
		t.Fatalf("image has only %d distinct colours — the stage drew nothing", len(seen))
	}
	fmt.Printf("WROTE %s (%dx%d, %d distinct colours)\n", out, sz.W, sz.H, len(seen))
}
