package pagecheck

import (
	"fmt"
	"image"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
)

// RenderDocument materializes doc, previews it, lays it out at w×h, and draws it
// onto a pure-Go CPU surface — the same materialize+preview+layout path
// CheckDocument uses, carried one step further to an actual *image.RGBA. It is
// the render half of the visual conformance sweep: the fresh screenshot the
// sweep diffs against a golden and hands an AI judge. Cgo-free (no ebiten, no
// window), so it runs headless wherever the sweep runs.
//
// Returns an error (rather than nil, as CheckDocument does) when the root has no
// catalog entry or headless render panics — a caller comparing to a golden wants
// to know the render failed, not silently see "no diff".
func RenderDocument(reg *catalog.Registry, doc *models.Document, w, h int) (*image.RGBA, error) {
	var root core.Widget
	if !guard(func() { root = cards.Materialize(reg, doc) }) || root == nil {
		return nil, fmt.Errorf("pagecheck: root %q has no catalog entry or failed to materialize", doc.Root.Type)
	}
	// The tree is this function's alone — no caller ever sees root — so it is
	// unmounted here. Without it every widget's theme subscription keeps the
	// whole tree and its cache layers reachable for the life of the process.
	defer unmount(root)
	guard(func() { core.PreviewTree(root) })

	var surf *canvas.CPUSurface
	if !guard(func() {
		layoutRoot(root, w, h)
		surf = canvas.NewCPUSurface(w, h)
		surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.SurfaceDim)
		root.Draw(surf)
	}) || surf == nil {
		return nil, fmt.Errorf("pagecheck: rendering %q panicked headless", doc.Root.Type)
	}
	return surf.Image(), nil
}

// RenderGlimmerFile parses a .glimmer.go file and renders the document it
// declares to a PNG-ready *image.RGBA. Mirrors CheckGlimmerFile: a fresh
// registry per file so goread can register the file's own receiver root type,
// with project widgets resolved the way the live app resolves them.
func RenderGlimmerFile(path string, w, h int) (*image.RGBA, error) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(path, reg)
	if err != nil {
		return nil, err
	}
	return RenderDocument(reg, doc, w, h)
}
