package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/render"
)

// saveLoad runs the real persistence loop: emit the doc to a temp .glimmer.go,
// then parse it back — exactly Ctrl+S followed by reopening the file.
func saveLoad(t *testing.T, reg *catalog.Registry, doc *models.Document, name string) *models.Document {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), name)
	if err := gowrite.Save(tmp, doc, reg); err != nil {
		t.Fatalf("gowrite.Save: %v", err)
	}
	out, err := goread.Parse(tmp, reg)
	if err != nil {
		src, _ := os.ReadFile(tmp)
		t.Fatalf("goread.Parse: %v\n--- emitted ---\n%s", err, src)
	}
	return out
}

// TestConvertProjectRootWithCardToTabView mirrors the real settings-page flow:
// open the file (root is the page struct, e.g. "Settings", holding a card
// Container), convert the page to a TabView, then save/load. The card's content
// must end up on a tab and survive the round-trip — twice (idempotent).
func TestConvertProjectRootWithCardToTabView(t *testing.T) {
	reg := catalog.New()

	// Author a settings-like page, then save+load once so the root becomes the
	// page struct (the shape the user actually edits after opening the file).
	authored := models.New()
	authored.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "card", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
		Children: []models.NodeJSON{
			{Type: "TextInput", ID: "url"},
			{Type: "TextInput", ID: "token"},
			{Type: "Button", ID: "apply"},
		},
	}}
	doc := saveLoad(t, reg, authored, "settings.glimmer.go")
	rootType := doc.Root.Type // the page struct name, e.g. "Settings"
	t.Logf("opened page: root id=%q type=%q layout=%v", doc.Root.ID, rootType, doc.Root.Props["layout"])

	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if !c.ConvertNodeType(c.Doc().Root.ID, "TabView") {
		t.Fatal("ConvertNodeType(root, TabView) returned false")
	}

	assertTabbed := func(stage string, d *models.Document) {
		t.Helper()
		if d.Root.Type != rootType {
			t.Errorf("[%s] root type = %q, want %q (page struct must stay the root)", stage, d.Root.Type, rootType)
		}
		tv := findTabView(&d.Root)
		if tv == nil {
			ids := map[string]string{}
			collectIDs(&d.Root, ids)
			t.Fatalf("[%s] no TabView — page not tabbed. IDs: %v", stage, ids)
		}
		under := descendantIDs(tv)
		for _, id := range []string{"url", "token", "apply"} {
			if !under[id] {
				t.Errorf("[%s] content %q not under the TabView (tab lost): %v", stage, id, under)
			}
		}
	}

	assertTabbed("in-session", c.Doc())
	d1 := saveLoad(t, reg, c.Doc(), "settings.glimmer.go")
	assertTabbed("after save/load #1", d1)
	// Idempotency: a second save/load (e.g. open, no-op edit, save again) must
	// keep the same tabbed structure, not drift or drop the tab.
	d2 := saveLoad(t, reg, d1, "settings.glimmer.go")
	assertTabbed("after save/load #2", d2)
}

// TestConvertTabView_FillsPage checks the rendering gotcha: after converting the
// page to a TabView, the nested TabView must be laid out to fill the canvas (so
// its tab rail is actually visible), not collapse to a natural-size sliver.
func TestConvertTabView_FillsPage(t *testing.T) {
	reg := catalog.New()
	authored := models.New()
	authored.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "card", Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{{Type: "TextInput", ID: "url"}},
	}}
	doc := saveLoad(t, reg, authored, "settings.glimmer.go")

	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !c.ConvertNodeType(c.Doc().Root.ID, "TabView") {
		t.Fatal("convert returned false")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	tv := findTabView(&c.Doc().Root)
	if tv == nil {
		t.Fatal("no TabView after convert")
	}
	cn := c.FindCanvasNode(tv.ID)
	if cn == nil {
		t.Fatal("TabView CanvasNode missing")
	}
	b := cn.Bounds()
	if b.W < 400 || b.H < 300 {
		t.Errorf("TabView bounds %+v do not fill the 800x600 canvas — the tab rail won't be usable", b)
	}
}

// TestConvertTabView_FillsPage_NoneLayoutRoot covers the screenshot case: a
// page root with Layout "None" (no fill layout). The nested TabView must STILL
// fill the canvas after conversion, or the tab rail collapses and the page
// looks like it was never converted.
func TestConvertTabView_FillsPage_NoneLayoutRoot(t *testing.T) {
	reg := catalog.New()
	authored := models.New()
	authored.Root.Props["layout"] = "None"
	authored.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "card", Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{{Type: "TextInput", ID: "url"}},
	}}
	doc := saveLoad(t, reg, authored, "settings.glimmer.go")
	t.Logf("root layout after open: %v", doc.Root.Props["layout"])

	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	if !c.ConvertNodeType(c.Doc().Root.ID, "TabView") {
		t.Fatal("convert returned false")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	tv := findTabView(&c.Doc().Root)
	if tv == nil {
		t.Fatal("no TabView after convert")
	}
	b := c.FindCanvasNode(tv.ID).Bounds()
	if b.W < 400 || b.H < 300 {
		t.Errorf("TabView bounds %+v don't fill the 800x600 canvas (None-layout root) — tab rail collapses", b)
	}
}

// collectIDs gathers every node ID in the tree, for asserting content survival.
func collectIDs(n *models.NodeJSON, out map[string]string) {
	out[n.ID] = n.Type
	for i := range n.Children {
		collectIDs(&n.Children[i], out)
	}
}

// findTabView returns the first TabView node in the tree, or nil.
func findTabView(n *models.NodeJSON) *models.NodeJSON {
	if n.Type == "TabView" {
		return n
	}
	for i := range n.Children {
		if tv := findTabView(&n.Children[i]); tv != nil {
			return tv
		}
	}
	return nil
}

// descendantIDs returns the set of every descendant ID under n (excluding n).
func descendantIDs(n *models.NodeJSON) map[string]bool {
	out := map[string]bool{}
	var walk func(m *models.NodeJSON)
	walk = func(m *models.NodeJSON) {
		for i := range m.Children {
			out[m.Children[i].ID] = true
			walk(&m.Children[i])
		}
	}
	walk(n)
	return out
}

// TestConvertRootToTabView_RoundTrips reproduces "converted the page to a tab
// view, saved, and it deleted the first tab." Converting the page root to a
// TabView must survive gowrite.Save → goread.Parse with its tab (and the
// content on it) intact.
func TestConvertRootToTabView_RoundTrips(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{
		{Type: "TextInput", ID: "f1"},
		{Type: "Button", ID: "b1"},
	}
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 600})

	if !c.ConvertNodeType(c.Doc().Root.ID, "TabView") {
		t.Fatal("ConvertNodeType(root, TabView) returned false")
	}

	// In-session: a TabView must exist with f1/b1 nested under it.
	if tv := findTabView(&c.Doc().Root); tv == nil {
		t.Fatal("after conversion the doc has no TabView")
	} else {
		under := descendantIDs(tv)
		if !under["f1"] || !under["b1"] {
			t.Fatalf("content not nested under the TabView after conversion: %v", under)
		}
	}

	tmp := filepath.Join(t.TempDir(), "settings.glimmer.go")
	if err := gowrite.Save(tmp, c.Doc(), reg); err != nil {
		t.Fatalf("gowrite.Save: %v", err)
	}
	src, _ := os.ReadFile(tmp)

	doc2, err := goread.Parse(tmp, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v\n--- emitted ---\n%s", err, src)
	}

	ids := map[string]string{}
	collectIDs(&doc2.Root, ids)
	for _, id := range []string{"f1", "b1"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("content %q lost across save/load (the tab was deleted)\nIDs: %v\n--- emitted ---\n%s", id, ids, src)
		}
	}
	// The tab structure must survive — and the content must still be nested
	// under it, not re-homed as plain page children.
	tv := findTabView(&doc2.Root)
	if tv == nil {
		t.Fatalf("TabView lost across save/load — the page is no longer tabbed\nIDs: %v\n--- emitted ---\n%s", ids, src)
	}
	under := descendantIDs(tv)
	if !under["f1"] || !under["b1"] {
		t.Errorf("content not under the TabView after round-trip (tab deleted): under=%v\n--- emitted ---\n%s", under, src)
	}
}

// TestConvertNestedContainerToTabView_RoundTrips guards the non-root case (a
// child Container converted to a TabView in place), which already worked — so
// the root fix doesn't regress it.
func TestConvertNestedContainerToTabView_RoundTrips(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "panel", Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{
			{Type: "TextInput", ID: "f1"},
			{Type: "Button", ID: "b1"},
		},
	}}
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 600})

	if !c.ConvertNodeType("panel", "TabView") {
		t.Fatal("ConvertNodeType(panel, TabView) returned false")
	}

	tmp := filepath.Join(t.TempDir(), "settings.glimmer.go")
	if err := gowrite.Save(tmp, c.Doc(), reg); err != nil {
		t.Fatalf("gowrite.Save: %v", err)
	}
	src, _ := os.ReadFile(tmp)
	doc2, err := goread.Parse(tmp, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v\n%s", err, src)
	}
	tv := findTabView(&doc2.Root)
	if tv == nil {
		t.Fatalf("nested TabView lost across save/load\n--- emitted ---\n%s", src)
	}
	under := descendantIDs(tv)
	if !under["f1"] || !under["b1"] {
		t.Errorf("content not under the nested TabView after round-trip: %v\n--- emitted ---\n%s", under, src)
	}
}
