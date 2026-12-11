// garnish-preview renders a single .glimmer.go file in its own window.
// Used by garnish's "Run" command (and by hand from the shell) so a page
// can be eyeballed without launching the full designer.
//
// Usage:
//
//	garnish-preview path/to/page.glimmer.go
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/garnishemit"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/pages"
	gocb "github.com/atotto/clipboard"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

type osClipboard struct{}

func (osClipboard) Get() (string, error) { return gocb.ReadAll() }
func (osClipboard) Set(s string) error   { return gocb.WriteAll(s) }

type game struct {
	mw *mainwindow.MainWindow
}

func (g *game) Update() error        { g.mw.UpdateRoot(); return nil }
func (g *game) Draw(s *ebiten.Image) { g.mw.DrawRoot(s) }
func (g *game) Layout(w, h int) (int, int) {
	g.mw.MeasureAndLayout(w, h)
	return w, h
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: garnish-preview <path-to-glimmer-go-file>")
		os.Exit(2)
	}
	path := os.Args[1]

	clipboard.SetClipboardAPI(osClipboard{})
	theme.SetTheme(themes.Light())
	reg := catalog.New()

	doc, err := loadDoc(path, reg)
	if err != nil {
		log.Fatalf("garnish-preview: %v", err)
	}
	root := pages.Materialize(reg, doc)
	if root == nil {
		log.Fatalf("garnish-preview: %s: empty document", path)
	}

	mw := mainwindow.NewMainWindow(root)
	w, h := 1100, 720
	mw.MeasureAndLayout(w, h)
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowTitle("Garnish preview — " + filepath.Base(path))
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(&game{mw: mw}); err != nil {
		log.Fatal(err)
	}
}

// loadDoc dispatches on extension: .glimmer.go through goread,
// .garnish.go through garnishemit, anything else is rejected. The
// designer's pages.openDoc does the same routing — kept in sync by hand
// rather than exported because the preview path doesn't need the
// designer's models/ side-loading.
func loadDoc(path string, reg *catalog.Registry) (*models.Document, error) {
	if strings.HasSuffix(path, ".glimmer.go") {
		return goread.Parse(path, reg)
	}
	if strings.HasSuffix(path, ".garnish.go") {
		return garnishemit.LoadFile(path)
	}
	return nil, fmt.Errorf("unsupported file extension for %s", path)
}
