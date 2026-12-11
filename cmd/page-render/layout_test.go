package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

const layoutPage = `package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	chrome_bar := inputs.NewContainer("probe-chrome-bar")
	catalog.ApplyVariant(chrome_bar, "Container", "Filled")
	chrome_bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	back_button := inputs.NewButton("probe-back-button", "Back")
	chrome_bar.AddChild(back_button)
	doc_title := inputs.NewLabel("probe-doc-title", "Untitled document")
	chrome_bar.AddChild(doc_title)
	probe.AddChild(chrome_bar)
	format_toolbar := inputs.NewButtonGroup("probe-format-toolbar", 0)
	catalog.ApplyVariant(format_toolbar, "ButtonGroup", "Toolbar")
	probe.AddChild(format_toolbar)
	body := inputs.NewLabel("probe-body", "Hello")
	probe.AddChild(body)
}
`

// Every id-carrying construction of a page gets a rectangle inside the render
// area, in document order, and -layout's JSON round-trips the same records.
func TestRenderPageEmitsALayoutRectanglePerID(t *testing.T) {
	theme.SetTheme(themes.Light())
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.glimmer.go")
	if err := os.WriteFile(src, []byte(layoutPage), 0o644); err != nil {
		t.Fatal(err)
	}
	const w, h = 640, 400
	img, rects, err := renderPage(src, w, h)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("image is %v, want %dx%d", b, w, h)
	}

	byID := map[string]LayoutRect{}
	for _, r := range rects {
		byID[r.ID] = r
	}
	wantTypes := map[string]string{
		"probe-chrome-bar":     "Container",
		"probe-back-button":    "Button",
		"probe-doc-title":      "Label",
		"probe-format-toolbar": "Toolbar",
		"probe-body":           "Label",
	}
	for id, typ := range wantTypes {
		r, ok := byID[id]
		if !ok {
			t.Errorf("no rectangle for %s; got %+v", id, rects)
			continue
		}
		if r.Type != typ {
			t.Errorf("%s type = %q, want %q", id, r.Type, typ)
		}
		if r.W <= 0 || r.H <= 0 {
			t.Errorf("%s has an empty rectangle %+v", id, r)
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
			t.Errorf("%s rectangle %+v leaves the %dx%d render", id, r, w, h)
		}
	}
	bar, back := byID["probe-chrome-bar"], byID["probe-back-button"]
	if back.X < bar.X || back.Y < bar.Y || back.X+back.W > bar.X+bar.W || back.Y+back.H > bar.Y+bar.H {
		t.Errorf("child %+v is not inside its parent %+v", back, bar)
	}
	if byID["probe-format-toolbar"].Y < bar.Y+bar.H {
		t.Errorf("the toolbar %+v should sit below the chrome bar %+v", byID["probe-format-toolbar"], bar)
	}

	out := filepath.Join(dir, "layout.json")
	if err := writeLayout(out, rects); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var back2 []LayoutRect
	if err := json.Unmarshal(raw, &back2); err != nil {
		t.Fatalf("layout JSON does not parse: %v\n%s", err, raw)
	}
	if len(back2) != len(rects) {
		t.Fatalf("round-trip lost rectangles: %d vs %d", len(back2), len(rects))
	}
	for i := range rects {
		if back2[i] != rects[i] {
			t.Errorf("round-trip changed %+v into %+v", rects[i], back2[i])
		}
	}
}
