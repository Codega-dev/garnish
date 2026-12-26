// Command page-render draws a garnish .glimmer.go page file to a PNG using only
// the pure-Go CPU backend — no ebiten, no cgo, no window. It builds and runs
// with `CGO_ENABLED=0 GOOS=linux`, so a page can be rendered on headless Linux:
// pagecheck-on-server, img2glimmer training images, and CI goldens.
//
//	CGO_ENABLED=0 GOOS=linux go build ./cmd/page-render
//	go run ./cmd/page-render -o out.png path/to/page.glimmer.go
//	go run ./cmd/page-render -o out.png -layout out.json page.glimmer.go
//
// -layout writes [{id, x, y, w, h, type}] for every widget with an id after
// layout, at the render size: the join between a design's anatomy rows
// (whose ids the builder carries into construction ids) and regions of the
// PNG, for per-region fidelity scoring.
//
// The tool deliberately reimplements the ~30-line preview recursion
// (pages.Materialize) instead of importing it: pages and widgets both link
// ebiten via sibling files, so importing either would drag cgo back in even
// though the materialize logic itself is clean. It resolves standard glimmer
// widgets through the catalog (populated by sourcetrip's widget-package
// imports) and garnish's own widgets and cards through
// projectwidgets.RegisterAll — measured ebiten-free (go list -deps ./cards
// and ./app/projectwidgets show no ebiten), so the tool stays cgo-free while
// rendering pages that compose garnish cards such as cards.NewTrainingSpec.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"strconv"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func main() {
	log.SetFlags(0)
	out := flag.String("o", "page.png", "output PNG path")
	w := flag.Int("w", 1000, "page width in px")
	h := flag.Int("h", 700, "page height in px")
	dark := flag.Bool("dark", false, "render on the dark theme (default light)")
	layoutOut := flag.String("layout", "", "also write the layout map (JSON [{id,x,y,w,h,type}]) to this path")
	samples := flag.String("samples", "", "JSON file of sample rows keyed by widget id; each value an array of rows, each row an array of strings in column order")
	flag.Parse()

	if flag.NArg() != 1 {
		log.Fatalf("usage: page-render [-o out.png] [-w N] [-h N] [-dark] [-layout out.json] [-samples samples.json] page.glimmer.go")
	}
	src := flag.Arg(0)

	if *dark {
		theme.SetTheme(themes.Dark())
	} else {
		theme.SetTheme(themes.Light())
	}

	img, rects, err := renderPageWithSamples(src, *w, *h, *samples)
	if err != nil {
		log.Fatal(err)
	}

	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s (%dx%d) — no cgo, no ebiten", *out, *w, *h)
	if *layoutOut != "" {
		if err := writeLayout(*layoutOut, rects); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s (%d rectangles)", *layoutOut, len(rects))
	}
}

// renderPage parses, materializes, lays out and draws one page at w×h on the
// active theme, returning the picture and the layout map of every widget
// with an id.
func renderPage(src string, w, h int) (image.Image, []LayoutRect, error) {
	return renderPageWithSamples(src, w, h, "")
}

// renderPageWithSamples is renderPage with an optional -samples file: when
// samplesPath is non-empty, the named Trees are filled with the given rows
// before PreviewTree runs, so Preview leaves them alone and the picture
// shows the caller's data instead of placeholders.
func renderPageWithSamples(src string, w, h int, samplesPath string) (image.Image, []LayoutRect, error) {
	reg := catalog.New()
	// Garnish's own widgets and cards (cards.NewTrainingSpec, …) resolve
	// through this registration; without it only glimmer catalog widgets
	// parse. RegisterAll is cgo-free (no ebiten in its transitive deps).
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(src, reg)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", src, err)
	}

	var ws []placed
	root := materialize(reg, &doc.Root, &ws)
	if root == nil {
		return nil, nil, fmt.Errorf("materialize %s: no widget for root type %q", src, doc.Root.Type)
	}

	if samplesPath != "" {
		if err := applySamples(root, samplesPath); err != nil {
			return nil, nil, err
		}
	}

	// PreviewTree fills data-driven widgets with sample rows so the page reads
	// like the live designer preview rather than an empty frame.
	core.PreviewTree(root)

	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})

	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.SurfaceDim)
	root.Draw(surf)
	return surf.Image(), layoutMap(ws), nil
}

// materialize converts a parsed node tree into a live widget tree — a faithful
// copy of pages.materializeForPreview, minus the ebiten-linked package it lives
// in. Standard glimmer widgets resolve through the catalog's glimcat fallback,
// populated by sourcetrip's widget-package imports; garnish widgets and cards
// resolve through the projectwidgets registration renderPage installs above
// (opaque atoms whose Build installs their designed subtree, including their
// own dataset-bound Trees, which PreviewTree below fills with the same
// placeholders as page-level bound widgets).
//
// Every widget it builds is appended to ws with its node type, in document
// order, so the layout map can be read once the tree is laid out.
func materialize(reg *catalog.Registry, node *models.NodeJSON, ws *[]placed) core.Widget {
	entry := reg.Get(node.Type)
	if entry == nil {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), node.ID, node.Props)
	if w == nil {
		return nil
	}
	*ws = append(*ws, placed{w: w, typ: node.Type})
	for i := range node.Children {
		child := materialize(reg, &node.Children[i], ws)
		if child == nil {
			continue
		}
		// TabView / SidebarTabs take children through AddTab with a label drawn
		// from the parent's tabLabels prop, so the preview matches Build().
		if tc, ok := w.(tabContainer); ok {
			labels := tabLabels(node)
			label := ""
			if i < len(labels) {
				label = labels[i]
			}
			if label == "" {
				label = "Tab " + strconv.Itoa(i+1)
			}
			tc.AddTab(label, child)
			continue
		}
		w.AddChild(child)
	}
	return w
}

// tabContainer is the minimal structural view of a tab host (TabView,
// SidebarTabs) — just enough to route children through AddTab. Kept local so
// the tool never imports garnish's ebiten-linked widgets package.
type tabContainer interface {
	AddTab(label string, content core.Widget)
}

// tabLabels reads the authored per-tab labels off a node's Props, tolerating
// the []interface{} shape a JSON round-trip produces. Mirrors
// nodeops.GetTabLabels.
func tabLabels(node *models.NodeJSON) []string {
	if raw, ok := node.Props["tabLabels"].([]string); ok {
		return raw
	}
	if iface, ok := node.Props["tabLabels"].([]interface{}); ok {
		out := make([]string, 0, len(iface))
		for _, v := range iface {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
