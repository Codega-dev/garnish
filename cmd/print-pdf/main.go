// Command print-pdf paginates a garnish .glimmer.go page file through the
// glimmer/print pipeline using only the pure-Go CPU backend — no ebiten,
// no cgo, no window. It builds and runs with `CGO_ENABLED=0 GOOS=linux`,
// like page-render, so pages can be proofed on headless Linux:
//
//	go run ./cmd/print-pdf -o out/report.pdf [-w N] [-dark] [-footer "Page %d of %d"] path/to/page.glimmer.go
//
// The output format follows -o: a `.pdf` path writes one raster PDF (one
// full-sheet JPEG per page via print.WritePDF); any other extension writes
// one PNG per page (page 1 lands at out-001.png, and so on). Each page is
// an A4 sheet at 96dpi with half-inch margins (see glimmer/print.A4); -w
// overrides the content width in px, which re-flows the pagination.
//
// Like page-render, the tool reimplements the preview recursion
// (pages.Materialize) rather than importing it, for the same cgo reason.
// Rendering itself is one call — print.RenderDocument — covering ForPrint
// (a page's BuildPrint override wins), ApplyPrintVariants (registered
// "Print" variants), ExpandForPrint (scrolled content in full),
// pagination, and per-sheet chrome.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/print"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func main() {
	log.SetFlags(0)
	stderr := os.Stderr
	if err := run(os.Args[1:], os.Args[0], stderr); err != nil {
		// The FlagSet has already printed the error and the usage: exit 2 for
		// a bad flag and 0 for -h (flag.ErrHelp) without printing anything more.
		switch {
		case errors.Is(err, flag.ErrHelp):
			os.Exit(0)
		case errors.Is(err, errFlagParse):
			os.Exit(2)
		}
		log.Fatal(err)
	}
}

// errFlagParse marks an error a FlagSet already printed: main exits without a
// second line. It never escapes run for real errors — run wraps only flag
// parse failures in it.
var errFlagParse = errors.New("flag parse")

func run(args []string, argv0 string, stderr io.Writer) error {
	fs := flag.NewFlagSet(argv0, flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "page.png", "output path: .pdf writes one PDF, anything else a <base>-001.png sequence")
	w := fs.Int("w", 0, "content width in px (default: A4 content width)")
	dark := fs.Bool("dark", false, "render on the dark theme (default light)")
	footer := fs.String("footer", "", "optional footer format with page/total verbs, e.g. \"Page %d of %d\"")
	vector := fs.Bool("vector", false, "emit selectable-text vector PDF instead of raster (only with -o X.pdf)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", errFlagParse, err)
	}

	if fs.NArg() != 1 {
		return fmt.Errorf("usage: print-pdf [-o out.pdf] [-w N] [-dark] [-footer \"Page %%d of %%d\"] [-vector] page.glimmer.go")
	}
	src := fs.Arg(0)

	if *dark {
		theme.SetTheme(themes.Dark())
	} else {
		theme.SetTheme(themes.Light())
	}

	reg := catalog.New()
	doc, err := goread.Parse(src, reg)
	if err != nil {
		return fmt.Errorf("parse %s: %v", src, err)
	}

	root := materialize(reg, &doc.Root)
	if root == nil {
		return fmt.Errorf("materialize %s: no widget for root type %q", src, doc.Root.Type)
	}

	// PreviewTree fills data-driven widgets with sample rows so the pages
	// read like the live designer preview rather than an empty frame.
	core.PreviewTree(root)

	// The print pipeline in one call: ForPrint (a BuildPrint override
	// wins), ApplyPrintVariants, ExpandForPrint, pagination, per-sheet
	// chrome. A -w override narrows the content width, which re-flows
	// pagination; RenderDocument takes the full spec, so rebuild it around
	// the override.
	spec := print.A4()
	if *w > 0 {
		spec = print.PageSpec{
			PageW:  *w + spec.Margin.Left + spec.Margin.Right,
			PageH:  spec.PageH,
			Margin: spec.Margin,
			DPI:    spec.DPI,
		}
	}
	opts := print.Options{}
	if *footer != "" {
		format := *footer
		opts.Footer = func(ctx print.PageContext) core.Widget {
			l := inputs.NewLabel(fmt.Sprintf("print-footer-%d", ctx.Page), fmt.Sprintf(format, ctx.Page, ctx.Total))
			l.Typography = theme.UITextStyleCaption
			return l
		}
	}
	res := print.RenderDocument(root, spec, opts)
	if len(res.Images) == 0 {
		return fmt.Errorf("render %s: no printable blocks", src)
	}

	if strings.EqualFold(splitExtOnly(*out), ".pdf") {
		if *vector {
			doc, err := print.RenderVectorDocument(root, spec, opts)
			if err != nil {
				return fmt.Errorf("render %s: %v", src, err)
			}
			f, err := os.Create(*out)
			if err != nil {
				return err
			}
			if err := print.WriteVectorPDF(f, doc); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			log.Printf("wrote %s (vector, selectable text) — no cgo, no ebiten", *out)
			return nil
		}
		f, err := os.Create(*out)
		if err != nil {
			return err
		}
		if err := print.WritePDF(f, res, spec); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		log.Printf("wrote %s (%d pages, A4) — no cgo, no ebiten", *out, len(res.Images))
	} else {
		base, ext := splitExt(*out)
		for i, img := range res.Images {
			path := fmt.Sprintf("%s-%03d%s", base, i+1, ext)
			if err := writePNG(path, img); err != nil {
				return err
			}
		}
		log.Printf("wrote %d pages (%dx%d) — no cgo, no ebiten", len(res.Images), spec.PageW, spec.PageH)
	}
	for _, o := range res.Overflow {
		log.Printf("page %d: block %q overflows the content height (%dpx) — placed alone, not clipped",
			o.Page, o.ID, o.Height)
	}
	if len(res.Overflow) > 0 {
		log.Printf("%d block(s) overflow one page: split the content or register a Splitter", len(res.Overflow))
	}
	return nil
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// splitExtOnly returns the file extension including the dot, or "".
func splitExtOnly(p string) string {
	if i := strings.LastIndex(p, "."); i >= 0 {
		return p[i:]
	}
	return ""
}

// splitExt splits "out/page.png" into ("out/page", ".png") so the page
// number slots between them. No extension yields ".png".
func splitExt(p string) (base, ext string) {
	if i := strings.LastIndex(p, "."); i >= 0 {
		return p[:i], p[i:]
	}
	return p, ".png"
}

// materialize converts a parsed node tree into a live widget tree — a faithful
// copy of pages.materializeForPreview, minus the ebiten-linked package it lives
// in. Standard glimmer widgets resolve through the catalog's glimcat fallback,
// populated by sourcetrip's widget-package imports.
func materialize(reg *catalog.Registry, node *models.NodeJSON) core.Widget {
	entry := reg.Get(node.Type)
	if entry == nil {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), node.ID, node.Props)
	if w == nil {
		return nil
	}
	for i := range node.Children {
		child := materialize(reg, &node.Children[i])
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
