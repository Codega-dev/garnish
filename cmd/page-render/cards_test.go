package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// cardPage composes a garnish card the way pages/training.glimmer.go does.
// Before projectwidgets.RegisterAll, parsing it failed with "no catalog
// entry registered for constructor \"NewTrainingSpec\"".
const cardPage = `package pages

import (
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	training_spec := cards.NewTrainingSpec()
	probe.AddChild(training_spec)
}
`

func writeTempPage(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, name)
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return src
}

// A page composing a garnish card renders instead of failing on the card's
// constructor.
func TestRenderPageResolvesGarnishCards(t *testing.T) {
	theme.SetTheme(themes.Light())
	src := writeTempPage(t, "probe.glimmer.go", cardPage)
	const w, h = 800, 600
	img, _, err := renderPage(src, w, h)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("image is %v, want %dx%d", b, w, h)
	}
}

// The acceptance pages render headless: training (composed of garnish
// cards) and gpu_queue (glimmer widgets only).
func TestRenderPageRendersTrainingAndGpuQueue(t *testing.T) {
	theme.SetTheme(themes.Light())
	for _, page := range []string{"../../pages/training.glimmer.go", "../../pages/gpu_queue.glimmer.go"} {
		img, _, err := renderPage(page, 1440, 1000)
		if err != nil {
			t.Errorf("renderPage(%s): %v", page, err)
			continue
		}
		if b := img.Bounds(); b.Dx() != 1440 || b.Dy() != 1000 {
			t.Errorf("renderPage(%s) image is %v, want 1440x1000", page, b)
		}
	}
}

// A constructor the registry still lacks keeps failing with the message
// naming it — no placeholder box.
func TestRenderPageUnknownConstructorStaysLoud(t *testing.T) {
	theme.SetTheme(themes.Light())
	const badPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	w := inputs.NewWidgetThatDoesNotExist("w")
	probe.AddChild(w)
}
`
	src := writeTempPage(t, "probe.glimmer.go", badPage)
	_, _, err := renderPage(src, 640, 400)
	if err == nil {
		t.Fatal("renderPage succeeded for an unknown constructor, want failure")
	}
	if !strings.Contains(err.Error(), `"NewWidgetThatDoesNotExist"`) {
		t.Fatalf("error %q does not name the unknown constructor", err)
	}
}

// A card's own dataset-bound Trees get the same PreviewTree placeholders
// as page-level bound widgets instead of failing: the spec grid is
// columned and sourceless in a headless render, so Preview fills it.
func TestCardBoundTreesGetPlaceholders(t *testing.T) {
	theme.SetTheme(themes.Light())
	src := writeTempPage(t, "probe.glimmer.go", cardPage)
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(src, reg)
	if err != nil {
		t.Fatal(err)
	}
	var ws []placed
	root := materialize(reg, &doc.Root, &ws)
	if root == nil {
		t.Fatal("materialize returned nil for the card page root")
	}
	core.PreviewTree(root)
	grid, ok := core.FindByID(root, "spec-grid").(*inputs.Tree)
	if !ok {
		t.Fatal("no spec-grid Tree inside the materialized TrainingSpec card")
	}
	if len(grid.VisibleNodes()) == 0 {
		t.Fatal("spec-grid has no placeholder rows after PreviewTree")
	}
}
