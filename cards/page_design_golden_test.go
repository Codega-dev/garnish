package cards

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// One golden has to pass on two builds: the Windows desk build it is
// usually regenerated on, and the Linux build the plan gates run. They
// differ in two ways. The rasteriser differs by a handful of pixels of at
// most 3/255, which goldenChannelTolerance covers. And the charts place
// three axis tick labels one pixel apart on the two builds, which moves
// 122 pixels in the light render and 123 in the dark one (measured
// 2026-11-23, by up to 172/255, since a glyph edge moved). So a golden
// matches when at most goldenMaxDiffPixels pixels differ by more than
// goldenChannelTolerance per channel, and that bound sits just above the
// label shift. With the old bound of 32, a golden written on one build
// failed on the other, and regenerating it only moved the failure. A layout
// change moves thousands of pixels, so it still fails; a change smaller
// than one label does not.
const (
	goldenMaxDiffPixels    = 160
	goldenChannelTolerance = 4
)

// imageDiffPixels counts the pixels of got that differ from the decoded
// golden png want by more than goldenChannelTolerance in any channel;
// differing sizes are an error. got is compared as rendered: it is never
// PNG-encoded and decoded again.
func imageDiffPixels(got image.Image, want []byte) (int, error) {
	b, err := png.Decode(bytes.NewReader(want))
	if err != nil {
		return 0, err
	}
	if got.Bounds() != b.Bounds() {
		return 0, fmt.Errorf("size %v, golden %v — re-run with -update after reviewing the diff", got.Bounds(), b.Bounds())
	}
	abs := func(x, y uint32) uint32 {
		if x > y {
			return x - y
		}
		return y - x
	}
	// RGBA is 16-bit: 257 per 8-bit step.
	tol := uint32(goldenChannelTolerance) * 257
	n := 0
	bd := got.Bounds()
	// Same concrete type: walk the pixel rows without the per-pixel
	// interface calls. Both are 8-bit and the tolerance is in 8-bit steps.
	if x, ok := got.(*image.RGBA); ok {
		if y, ok := b.(*image.RGBA); ok {
			t8 := uint8(goldenChannelTolerance)
			for row := 0; row < bd.Dy(); row++ {
				ra := x.Pix[row*x.Stride : row*x.Stride+4*bd.Dx()]
				rb := y.Pix[row*y.Stride : row*y.Stride+4*bd.Dx()]
				for i := 0; i < len(ra); i += 4 {
					if d8(ra[i], rb[i]) > t8 || d8(ra[i+1], rb[i+1]) > t8 || d8(ra[i+2], rb[i+2]) > t8 || d8(ra[i+3], rb[i+3]) > t8 {
						n++
					}
				}
			}
			return n, nil
		}
	}
	for y := bd.Min.Y; y < bd.Max.Y; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			r1, g1, b1, a1 := got.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			if abs(r1, r2) > tol || abs(g1, g2) > tol || abs(b1, b2) > tol || abs(a1, a2) > tol {
				n++
			}
		}
	}
	return n, nil
}

// d8 is the absolute difference of two 8-bit channel values.
func d8(x, y uint8) uint8 {
	if x > y {
		return x - y
	}
	return y - x
}

var updateGoldens = flag.Bool("update", false, "rewrite the page-design golden PNGs")

// The page design view renders headless on the CPU rasteriser in both
// themes: the alternatives strip, the picked live tree, the brief card,
// one pin and one question, for the committed real generation of the
// dashboard brief (three alternatives, brief v3) in review.
func TestPageDesignView_Goldens(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "pagedesign_light.png"
		if dark {
			name = "pagedesign_dark.png"
		}
		got := renderPageDesignGolden(t, dark)
		if got.Bounds().Empty() {
			t.Fatalf("golden render is empty (bounds %v)", got.Bounds())
		}
		path := filepath.Join("testdata", name)
		if *updateGoldens {
			// Encoding is only for writing the golden: the comparison
			// below works on the rendered image.
			var buf bytes.Buffer
			if err := png.Encode(&buf, got); err != nil {
				t.Fatal(err)
			}
			if buf.Len() < 1024 {
				t.Fatalf("golden render suspiciously small (%d bytes)", buf.Len())
			}
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s missing — re-run with -update to write it", path)
		}
		if n, err := imageDiffPixels(got, want); err != nil {
			t.Fatalf("%s: %v", path, err)
		} else if n > goldenMaxDiffPixels {
			t.Fatalf("%s changed: %d pixels differ by more than %d/255 (allowed %d) — re-run with -update after reviewing the diff",
				path, n, goldenChannelTolerance, goldenMaxDiffPixels)
		}
	}
}

func renderPageDesignGolden(t *testing.T, dark bool) image.Image {
	t.Helper()
	// The view prints times in the machine's own zone, so the zone is part
	// of the picture: fix it to the one the goldens were written in.
	prevZone := time.Local
	time.Local = time.FixedZone("golden", -4*3600)
	t.Cleanup(func() { time.Local = prevZone })
	prev := theme.Active()
	if dark {
		theme.SetTheme(themes.Dark())
	} else {
		useLightTheme()
	}
	t.Cleanup(func() { restoreTheme(prev) })

	b := realBundle(t)
	b.Questions = fixtureBundle().Questions
	// Two open and one resolved annotation on the picked alternative:
	// the overlay restores their strokes and the panel lists them.
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "The save button sits too close to the edge.", PreviewScope("alt1"), 1,
			inputs.ToolPen, []inputs.Point{{X: 0.2, Y: 0.5}, {X: 0.35, Y: 0.6}}, nil, false),
		annComment("c-2", "bo", "This heading names the wrong section.", AnnotationScope{Kind: "widget", Alt: "alt1", Target: "page-1"}, 2,
			inputs.ToolArrow, []inputs.Point{{X: 0.3, Y: 0.2}, {X: 0.4, Y: 0.25}}, []string{"page-1"}, false),
		annComment("c-3", "cy", "Checked — the placeholder stays.", PreviewScope("alt1"), 3,
			inputs.ToolBox, []inputs.Point{{X: 0.1, Y: 0.7}, {X: 0.5, Y: 0.85}}, nil, true),
	}
	v := NewPageDesignView()
	t.Cleanup(func() { core.FireUnmount(v) })
	v.SetTicket("d-1", "review", b)
	v.SelectPin("page-1")
	v.AddPin("keep", "")
	v.SetAnswer("nav", "drawer")

	// Lay out at the view's natural height so the overlay keeps a real
	// content rect: the strokes must paint, not squeeze to nothing.
	const w = 1200
	sz := v.Measure(render.Constraints{MaxW: w})
	v.Layout(render.Rect{X: 0, Y: 0, W: w, H: sz.H})
	sz = v.Measure(render.Constraints{MaxW: w})
	h := sz.H
	if h < 860 {
		h = 860
	}
	if h > 8000 {
		h = 8000
	}
	v.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	surf := canvas.NewCPUSurface(w, h)
	tok := theme.Active().Tokens
	surf.FillRect(image.Rect(0, 0, w, h), tok.SurfaceDim)
	v.Draw(surf)

	return surf.Image()
}
