package sourcetrip_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func autoGridFixture(t *testing.T) (string, []byte, *models.Document, string) {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	path := filepath.Join("testdata", "autogrid.glimmer.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, drops, err := goread.ParseSourceWithDrops(path, src, reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	return path, src, doc, string(out)
}

func findNode(n *models.NodeJSON, id string) *models.NodeJSON {
	if n.ID == id {
		return n
	}
	for i := range n.Children {
		if f := findNode(&n.Children[i], id); f != nil {
			return f
		}
	}
	return nil
}

func spanOf(n *models.NodeJSON) interface{} {
	h, _ := n.Props["hints"].(map[string]interface{})
	return h["span"]
}

func TestAutoGridRoundTrip(t *testing.T) {
	_, src, doc, out := autoGridFixture(t)
	g := findNode(&doc.Root, "kpi_grid")
	if g == nil {
		t.Fatal("no kpi_grid")
	}
	if g.Props["layout"] != "Grid" || g.Props["minCol"] != "space:55" || g.Props["spacing"] != "space:4" {
		t.Errorf("kpi_grid props = %v", g.Props)
	}
	if _, ok := g.Props["cols"]; ok {
		t.Errorf("auto-fit grid carries cols: %v", g.Props)
	}
	for id, want := range map[string]int{"chart": -1, "table": -1, "kpi_2": 2} {
		if got := spanOf(findNode(g, id)); got != want {
			t.Errorf("%s span = %v, want %d", id, got, want)
		}
	}
	if out != string(src) {
		t.Errorf("a no-op save changed the fixture.\ngot:\n%s", out)
	}
}

func TestAutoGridApplyBuildsAutoFit(t *testing.T) {
	_, _, doc, _ := autoGridFixture(t)
	g := findNode(&doc.Root, "kpi_grid")
	w := sourcetrip.Construct("*inputs.Container", "kpi_grid", g.Props)
	sourcetrip.ApplyProps(w, g.Props)
	gl, ok := w.Base().LayoutEngine().(*layout.GridLayout)
	if !ok {
		t.Fatalf("layout = %T, want *layout.GridLayout", w.Base().LayoutEngine())
	}
	if gl.MinColumn != theme.Active().Tokens.Space(55) {
		t.Errorf("MinColumn = %d, want Space(55)", gl.MinColumn)
	}
	chart := findNode(g, "chart")
	cw := sourcetrip.Construct("*inputs.Card", "chart", chart.Props)
	sourcetrip.ApplyHints(cw, chart.Props)
	if cw.Base().Hints.Span != -1 {
		t.Errorf("chart Hints.Span = %d, want -1", cw.Base().Hints.Span)
	}
}

func TestFixedGridUnchanged(t *testing.T) {
	_, _, doc, out := autoGridFixture(t)
	f := findNode(&doc.Root, "fixed_grid")
	if f.Props["cols"] != 2 || f.Props["spacing"] != "space:2" {
		t.Errorf("fixed_grid props = %v", f.Props)
	}
	if _, ok := f.Props["minCol"]; ok {
		t.Errorf("fixed grid gained minCol")
	}
	if !strings.Contains(out, "layout.NewGridLayout(2, theme.Active().Tokens.Space(2), theme.Active().Tokens.Space(2))") {
		t.Errorf("fixed grid emit changed:\n%s", out)
	}
	w := sourcetrip.Construct("*inputs.Container", "g", map[string]interface{}{"layout": "Grid"})
	sourcetrip.ApplyProps(w, map[string]interface{}{"layout": "Grid"})
	gl, ok := w.Base().LayoutEngine().(*layout.GridLayout)
	if !ok || gl.Cols != 2 || gl.MinColumn != 0 {
		t.Errorf("neither key: layout = %#v, want 2-column fixed grid", w.Base().LayoutEngine())
	}
}

func TestAutoGridUnreadableArgsStayADrop(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	for name, call := range map[string]string{
		"local":   "layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), spacing(), spacing())",
		"unequal": "layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), theme.Active().Tokens.Space(4), theme.Active().Tokens.Space(2))",
	} {
		src := "package testdata\n\nimport (\n\t\"github.com/ricochet2200/glimmer/core\"\n\t\"github.com/ricochet2200/glimmer/inputs\"\n\t\"github.com/ricochet2200/glimmer/layout\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\n\ntype P struct {\n\t*core.BaseWidget\n}\n\nfunc (p *P) Build() {\n\tg := inputs.NewContainer(\"g\")\n\tg.SetLayout(" + call + ")\n\tp.AddChild(g)\n}\n\nfunc spacing() int { return 4 }\n"
		path := filepath.Join(t.TempDir(), "p.glimmer.go")
		doc, _, err := goread.ParseSourceWithDrops(path, []byte(src), reg)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		g := findNode(&doc.Root, "g")
		if g != nil {
			if _, ok := g.Props["minCol"]; ok {
				t.Errorf("%s: read as minCol", name)
			}
		}
		out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(string(out), call) {
			t.Errorf("%s: call not carried verbatim:\n%s", name, out)
		}
	}
}

func TestSpanFullEmitsCoreConstant(t *testing.T) {
	_, _, _, out := autoGridFixture(t)
	if !strings.Contains(out, "SetGridSpan(core.SpanFull)") {
		t.Error("missing SetGridSpan(core.SpanFull)")
	}
	if !strings.Contains(out, `"github.com/ricochet2200/glimmer/core"`) {
		t.Error("emitted file does not import core")
	}
	if !strings.Contains(out, "SetGridSpan(2)") {
		t.Error("missing SetGridSpan(2)")
	}
}
