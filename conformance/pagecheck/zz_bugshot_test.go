package pagecheck

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func stroke(img *image.RGBA, r render.Rect, c color.RGBA, weight int) {
	for t := 0; t < weight; t++ {
		x0, y0 := r.X+t, r.Y+t
		x1, y1 := r.X+r.W-1-t, r.Y+r.H-1-t
		for x := x0; x <= x1; x++ {
			img.SetRGBA(x, y0, c)
			img.SetRGBA(x, y1, c)
		}
		for y := y0; y <= y1; y++ {
			img.SetRGBA(x0, y, c)
			img.SetRGBA(x1, y, c)
		}
	}
}

// wash tints a region so the escaping strip reads at a glance.
func wash(img *image.RGBA, r render.Rect, c color.RGBA) {
	b := img.Bounds()
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if !(image.Pt(x, y).In(b)) {
				continue
			}
			o := img.RGBAAt(x, y)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((int(o.R) + int(c.R)) / 2),
				G: uint8((int(o.G) + int(c.G)) / 2),
				B: uint8((int(o.B) + int(c.B)) / 2),
				A: 255,
			})
		}
	}
}

// TestZZBugShot renders a page at the same size the clipping check uses and
// marks the containment violation on the image — the "picture is a thousand
// words" half of a page-level bug report. Env-gated; not part of the suite.
//
//	BUGSHOT_PAGE=<abs .glimmer.go> BUGSHOT_OUT=<abs .png> go test ./conformance/pagecheck -run TestZZBugShot
func TestZZBugShot(t *testing.T) {
	page, out := os.Getenv("BUGSHOT_PAGE"), os.Getenv("BUGSHOT_OUT")
	if page == "" || out == "" {
		t.Skip("set BUGSHOT_PAGE and BUGSHOT_OUT")
	}
	// Without a theme every token is the zero value and the render is a blank
	// image with no error.
	theme.SetTheme(themes.Light())

	const w, h = 1000, 700
	reg := catalog.New()
	doc, err := goread.Parse(page, reg)
	if err != nil {
		t.Fatalf("parse %s: %v", page, err)
	}

	var root core.Widget
	if !guard(func() { root = cards.Materialize(reg, doc) }) || root == nil {
		t.Fatalf("materialize %q failed", doc.Root.Type)
	}
	guard(func() { core.PreviewTree(root) })

	// Lay out at the size the check uses — that is what reproduces the bug —
	// then measure how far the escaping content actually reaches.
	if !guard(func() {
		layoutRoot(root, w, h)
	}) {
		t.Fatal("headless layout panicked")
	}

	esc := Escapes(root)
	t.Logf("escapes found: %d", len(esc))

	// The whole point of a clipping bug is that content sits OUTSIDE the
	// viewport, so a canvas the size of the viewport crops away the evidence.
	// Paint onto a surface big enough to hold the overflow and mark where the
	// page actually ends.
	cw, ch := w, h
	for _, e := range esc {
		if r := e.Child.X + e.Child.W; r > cw {
			cw = r
		}
		if b := e.Child.Y + e.Child.H; b > ch {
			ch = b
		}
	}
	cw, ch = cw+24, ch+24 // breathing room so an edge stroke is not flush

	var surf *canvas.CPUSurface
	if !guard(func() {
		surf = canvas.NewCPUSurface(cw, ch)
		surf.FillRect(image.Rect(0, 0, cw, ch), theme.Active().Tokens.SurfaceDim)
		root.Draw(surf)
	}) || surf == nil {
		t.Fatal("headless render panicked")
	}
	img := surf.Image()
	t.Logf("viewport %dx%d, canvas grown to %dx%d to show the overflow", w, h, cw, ch)

	// Everything past the viewport is what a user would never see.
	if ch > h {
		wash(img, render.Rect{X: 0, Y: h, W: cw, H: ch - h}, color.RGBA{R: 250, G: 220, B: 220, A: 255})
	}

	var (
		red  = color.RGBA{R: 179, G: 38, B: 30, A: 255}
		blue = color.RGBA{R: 0, G: 90, B: 200, A: 255}
	)
	for i, e := range esc {
		t.Logf("  %s (%d,%d %dx%d) escapes %s (%d,%d %dx%d)",
			e.ChildID, e.Child.X, e.Child.Y, e.Child.W, e.Child.H,
			e.ParentID, e.Parent.X, e.Parent.Y, e.Parent.W, e.Parent.H)
		_ = i
		stroke(img, e.Parent, blue, 2)
		stroke(img, e.Child, red, 3)
	}
	// The viewport edge: the line content was supposed to stay above.
	stroke(img, render.Rect{X: 0, Y: 0, W: w, H: h}, color.RGBA{R: 20, G: 20, B: 20, A: 255}, 2)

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
	for y := 0; y < ch; y += 3 {
		for x := 0; x < cw; x += 3 {
			seen[img.RGBAAt(x, y)]++
		}
	}
	if len(seen) < 3 {
		t.Fatalf("image has only %d distinct colours — render produced no content", len(seen))
	}
	fmt.Printf("WROTE %s (%d escapes, %d distinct colours)\n", out, len(esc), len(seen))
}
