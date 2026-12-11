package gowrite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
)

// A Container's scrolling is a property of the saved page, and a no-op save must
// not drop it. This is not hypothetical: main_page.glimmer.go scrolls its Bugs
// container, and a parse → write round-trip silently removed the line — so the
// first time anyone saved that page in the designer, the tab stopped scrolling
// with nothing to say why.
func TestGowrite_ContainerOverflowSurvivesRoundTrip(t *testing.T) {
	const src = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Scroller struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (scroller *Scroller) Build() {
	Container1 := inputs.NewContainer("Container1")
	Container1.OverflowY = inputs.OverflowAuto
	Container1.OverflowX = inputs.OverflowHidden
	scroller.AddChild(Container1)
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "scroller.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	// Parse side: the property must reach the model at all.
	var found *map[string]any
	for i := range doc.Root.Children {
		if doc.Root.Children[i].ID == "Container1" {
			p := doc.Root.Children[i].Props
			found = &p
		}
	}
	if found == nil {
		t.Fatal("Container1 missing from the parsed document")
	}
	for _, key := range []string{"overflowY", "OverflowY"} {
		if v, ok := (*found)[key]; ok {
			t.Logf("parsed %s = %v", key, v)
		}
	}

	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	got := string(out)
	for _, want := range []string{
		"Container1.OverflowY = inputs.OverflowAuto",
		"Container1.OverflowX = inputs.OverflowHidden",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("a no-op save dropped %q:\n%s", want, got)
		}
	}
}

// The same property, on a Container that is a TabView's tab page rather than a
// plain child. This is the shape main_page.glimmer.go uses for its scrolling
// Bugs tab, and the one that actually lost the setting.
func TestGowrite_TabPagePropsSurviveRoundTrip(t *testing.T) {
	const src = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Railed struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (railed *Railed) Build() {
	rail := inputs.NewTabView("rail")
	Container1 := inputs.NewContainer("Container1")
	Container1.OverflowY = inputs.OverflowAuto
	Bugs2 := core.NewBaseWidget("Bugs2")
	Bugs2.SetStretch(1, 1)
	Container1.AddChild(Bugs2)
	rail.AddTab("Bugs", Container1)
	railed.AddChild(rail)
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "railed.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if got := string(out); !strings.Contains(got, "Container1.OverflowY = inputs.OverflowAuto") {
		t.Errorf("a no-op save dropped the tab page's scrolling:\n%s", got)
	}
}
