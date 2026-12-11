package pages

import (
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/themestate"
	garnishcards "example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestThemePageOpensInDesigner is the guard for "the Theme page's .glimmer.go
// won't open": it must parse, materialize onto a canvas, and round-trip through
// gowrite — the same path the designer's Open uses.
func TestThemePageOpensInDesigner(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)

	doc, err := goread.Parse("theme_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread.Parse failed: %v", err)
	}
	if doc.Root.Type != "ThemePage" {
		t.Fatalf("root type: got %q want ThemePage", doc.Root.Type)
	}

	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Canvas.Reset panicked opening theme page: %v", r)
			}
		}()
		c := widgets.NewCanvas(reg, models.New(), func(string) {}, func() {})
		c.Reset(doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
		if c.NodeCount() < 2 {
			t.Fatalf("expected the page to materialize nodes, got %d", c.NodeCount())
		}
	}()

	// Round-trip through gowrite (the designer saves edits this way).
	tmp := filepath.Join(t.TempDir(), "theme_page.glimmer.go")
	data, _ := os.ReadFile("theme_page.glimmer.go")
	_ = os.WriteFile(tmp, data, 0o644)
	out, err := gowrite.Build(tmp, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build failed: %v", err)
	}
	_ = os.WriteFile(tmp, out, 0o644)
	if _, err := goread.Parse(tmp, reg); err != nil {
		t.Fatalf("re-parse after gowrite failed: %v", err)
	}
}

// TestThemePagePreviewSeedsTiles verifies the designer preview gives the
// materialized tiles their live color (and finds them by id) — so opening the
// page in the designer shows colored swatches, not blank ones.
func TestThemePagePreviewSeedsTiles(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("theme_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	c := widgets.NewCanvas(reg, models.New(), func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})

	PreviewThemePage(c)

	// Primary is a colour family: one ColorRamp whose editable Base stop carries
	// the seed colour.
	if ramp, ok := core.FindByID(c, "theme-ramp-Primary").(*widgets.ColorRamp); !ok {
		t.Fatal("Primary ramp not found on the canvas")
	} else if ramp.BaseColor() == (color.RGBA{}) {
		t.Error("preview did not seed the Primary base color")
	}

	// Utility (Outline, Outline Variant, Scrim) is a seedless ramp; the preview
	// seeds its stops.
	if util, ok := core.FindByID(c, "theme-ramp-Utility").(*widgets.ColorRamp); !ok {
		t.Fatal("Utility ramp not found on the canvas")
	} else if util.StopCount() == 0 {
		t.Error("preview did not seed the Utility ramp stops")
	}
}

// TestDesigner_ThemePageReseedsAfterMutation reproduces the bug where dragging a
// theme tile turned every swatch white and textless: a move calls Canvas.Reset,
// which re-materializes the tiles blank, and PreviewThemePage was only seeded
// when the tab first opened. The designer must re-seed on each structural
// mutation, not just on open.
func TestDesigner_ThemePageReseedsAfterMutation(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	d := newTestDesigner(t)
	d.OpenCanvasTab("theme_page.glimmer.go")
	c := d.canvas
	if c == nil || c.Doc().Root.Type != "ThemePage" {
		t.Fatalf("theme page not opened as the active canvas")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})

	if ramp, ok := core.FindByID(c, "theme-ramp-Primary").(*widgets.ColorRamp); !ok || ramp.BaseColor() == (color.RGBA{}) {
		t.Fatalf("precondition: opening the tab should seed the ramps")
	}

	// Reproduce a tile drag: moveNode calls Canvas.Reset (re-materializes blank
	// ramps) then FireMutate (→ onMutate).
	c.Reset(c.Doc())
	c.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
	if ramp, ok := core.FindByID(c, "theme-ramp-Primary").(*widgets.ColorRamp); !ok || ramp.BaseColor() != (color.RGBA{}) {
		t.Fatalf("precondition: Reset should re-materialize the ramp blank")
	}

	c.FireMutate()

	if ramp, ok := core.FindByID(c, "theme-ramp-Primary").(*widgets.ColorRamp); !ok || ramp.BaseColor() == (color.RGBA{}) {
		t.Error("a structural mutation should re-seed the theme ramps (got a blank swatch)")
	}
}

// TestThemePageColorRowsMatchRoles guards against drift between the colour
// tiles declared in Build and the tables that wire them: every colour row is
// one "theme-cp-<key>" ColorPair tile — paired roles set both base and On,
// single roles set only the base — and every tile must trace back to a
// role/pair (else it's never wired).
func TestThemePageColorRowsMatchRoles(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("theme_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread.Parse failed: %v", err)
	}

	tiles := map[string]bool{} // every theme-cp-<key> ColorPair tile, keyed by role
	ramps := map[string]bool{} // every theme-ramp-<key> ColorRamp, keyed by family
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		if n.Type == "ColorPair" && strings.HasPrefix(n.ID, "theme-cp-") {
			tiles[strings.TrimPrefix(n.ID, "theme-cp-")] = true
		}
		if n.Type == "ColorRamp" && strings.HasPrefix(n.ID, "theme-ramp-") {
			ramps[strings.TrimPrefix(n.ID, "theme-ramp-")] = true
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)

	want := map[string]bool{}
	for _, r := range colorRoles() {
		want[r.key] = true // single role → one tile
	}
	for _, p := range colorPairs() {
		want[p.key] = true // paired role → one tile (carries base + On)
	}
	for k := range want {
		if !tiles[k] {
			t.Errorf("a role/pair expects ColorPair %q but Build has none", "theme-cp-"+k)
		}
	}
	for k := range tiles {
		if !want[k] {
			t.Errorf("Build declares ColorPair %q but no role/pair produces it", "theme-cp-"+k)
		}
	}

	wantRamps := map[string]bool{}
	for _, f := range colorFamilies() {
		wantRamps[f.key] = true
	}
	for k := range wantRamps {
		if !ramps[k] {
			t.Errorf("a colour family expects ColorRamp %q but Build has none", "theme-ramp-"+k)
		}
	}
	for k := range ramps {
		if !wantRamps[k] {
			t.Errorf("Build declares ColorRamp %q but no family produces it", "theme-ramp-"+k)
		}
	}
}

// TestThemePageAdvancedControlsMatchFields guards against drift between the
// advanced token controls declared in Build and the field tables that seed/wire
// them by id: every advanced int field, the base font, and every text style
// variant must have its matching NumberInput / ComboBox in Build, and every
// "theme-dim-*" NumberInput must trace back to a field (else it's never wired).
func TestThemePageAdvancedControlsMatchFields(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("theme_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread.Parse failed: %v", err)
	}

	ids := map[string]bool{} // every node id, keyed for membership tests
	var walk func(n *models.NodeJSON)
	walk = func(n *models.NodeJSON) {
		ids[n.ID] = true
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(&doc.Root)

	// Every field/variant the runtime wires must exist in Build.
	for _, f := range advancedIntFields() {
		if id := "theme-dim-" + f.name + "-in"; !ids[id] {
			t.Errorf("advancedIntFields() has %q but Build has no NumberInput %q", f.name, id)
		}
	}
	if !ids["theme-base-font-in"] {
		t.Error("Build has no NumberInput \"theme-base-font-in\" for the base size")
	}
	for _, v := range uiTextStyleCatalog() {
		s := strings.ReplaceAll(v.name, " ", "")
		for _, id := range []string{"theme-typo-" + s + "-fam", "theme-typo-" + s + "-rem", "theme-typo-" + s + "-weight"} {
			if !ids[id] {
				t.Errorf("uiTextStyleCatalog() has %q but Build has no control %q", v.name, id)
			}
		}
	}
	for _, v := range editorTextStyleCatalog() {
		s := strings.ReplaceAll(v.name, " ", "")
		for _, id := range []string{"theme-editor-typo-" + s + "-fam", "theme-editor-typo-" + s + "-rem", "theme-editor-typo-" + s + "-weight"} {
			if !ids[id] {
				t.Errorf("editorTextStyleCatalog() has %q but Build has no control %q", v.name, id)
			}
		}
	}

	// Reverse: every dim input in Build must correspond to a field.
	fieldIDs := map[string]bool{"theme-base-font-in": true}
	for _, f := range advancedIntFields() {
		fieldIDs["theme-dim-"+f.name+"-in"] = true
	}
	for id := range ids {
		if strings.HasPrefix(id, "theme-dim-") && strings.HasSuffix(id, "-in") && !fieldIDs[id] {
			t.Errorf("Build declares NumberInput %q but no advancedIntFields() entry matches", id)
		}
	}
}

// installedEditorCards builds the editor section through the real install path
// and returns its FontCards in order.
func installedEditorCards(t *testing.T) []*garnishcards.FontCard {
	t.Helper()
	t.Cleanup(func() { render.SetUIScale(1.0); themestate.Init() })
	render.SetUIScale(1.0)
	themestate.Init()
	root := core.NewBaseWidget("root")
	section := core.NewBaseWidget("theme-section-editor-textstyle")
	root.AddChild(section)
	installEditorTypoCards(root)
	var cards []*garnishcards.FontCard
	for _, c := range section.Children() {
		if fc, ok := c.(*garnishcards.FontCard); ok {
			cards = append(cards, fc)
		}
	}
	return cards
}

// The Theme page shows exactly the editor's type roles — H1 to H6, Paragraph and
// Code — as font cards; marks and block chrome are not roles.
func TestThemePageEditorFontCards(t *testing.T) {
	cards := installedEditorCards(t)
	want := []string{"H1", "H2", "H3", "H4", "H5", "H6", "Paragraph", "Code"}
	var got []string
	for _, c := range cards {
		got = append(got, c.TitleLabel().Text)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("editor font cards = %v, want %v", got, want)
	}
	if cards[7].CodePreview() == nil {
		t.Error("the Code card has no editor preview (FontArchetypeCode not applied)")
	}
	for _, c := range cards[:7] {
		if c.CodePreview() != nil {
			t.Errorf("card %q previews through an editor; only Code does", c.TitleLabel().Text)
		}
	}
}

// Editing the Code card's colour reaches the editor preview's rendered inline
// chip (and block): the preview reads the Code role, so it follows the control.
func TestCodeCardColourReachesPreviewChip(t *testing.T) {
	cards := installedEditorCards(t)
	code := cards[7]
	ed := code.CodePreview()
	cf := code.ColorField()
	if ed == nil || cf == nil {
		t.Fatal("Code card lacks its preview editor or colour field")
	}
	magenta := func(c color.RGBA) bool { return c.A > 200 && c.R > 200 && c.G < 80 && c.B > 200 }
	count := func() int {
		code.Layout(render.Rect{W: 225, H: 700})
		ed.Layout(ed.Bounds())
		s := canvas.NewCPUSurface(400, 300)
		ed.Draw(s)
		img := s.Image()
		n := 0
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if magenta(img.RGBAAt(x, y)) {
					n++
				}
			}
		}
		return n
	}
	ed.Layout(render.Rect{W: 400, H: 300})
	if n := count(); n != 0 {
		t.Fatalf("before the edit the preview already paints %d magenta pixels", n)
	}
	cf.SetColor(color.RGBA{R: 255, B: 255, A: 255})
	if n := count(); n == 0 {
		t.Fatal("after editing the Code card's colour the preview paints no magenta glyph pixels")
	}
}

// Every editor-colour and code-block control writes through themestate, so its
// edit lands in the active theme and the persisted chrome.
func TestEditorChromeControlsWrite(t *testing.T) {
	t.Cleanup(func() { render.SetUIScale(1.0); themestate.Init() })
	render.SetUIScale(1.0)
	themestate.Init()
	root := core.NewBaseWidget("root")
	root.AddChild(core.NewBaseWidget("theme-section-editor-textstyle"))
	installEditorChrome(root)

	c := color.RGBA{R: 11, G: 22, B: 33, A: 255}
	for id, read := range map[string]func() color.RGBA{
		"theme-editor-colour-link":       func() color.RGBA { return themestate.Logical().LinkText },
		"theme-editor-colour-strike":     func() color.RGBA { return themestate.LogicalEditorChrome().StrikethroughText },
		"theme-editor-colour-codebg":     func() color.RGBA { return themestate.LogicalEditorChrome().CodeBackground },
		"theme-editor-colour-codeborder": func() color.RGBA { return themestate.LogicalEditorChrome().CodeBorder },
		"theme-editor-colour-quotebar":   func() color.RGBA { return themestate.LogicalEditorChrome().BlockquoteBar },
	} {
		cf, ok := core.FindByID(root, id).(*inputs.ColorField)
		if !ok {
			t.Fatalf("%s: control missing", id)
		}
		cf.SetColor(c)
		if got := read(); got != c {
			t.Errorf("%s: stored %v, want %v", id, got, c)
		}
	}
	for id, read := range map[string]func() int{
		"theme-editor-code-padding": func() int { return themestate.LogicalEditorChrome().CodeBlockPadding },
		"theme-editor-code-radius":  func() int { return themestate.LogicalEditorChrome().CodeBlockRadius },
	} {
		in, ok := core.FindByID(root, id).(*inputs.NumberInput)
		if !ok {
			t.Fatalf("%s: control missing", id)
		}
		in.SetValue(7)
		if got := read(); got != 7 {
			t.Errorf("%s: stored %d, want 7", id, got)
		}
	}
	if theme.Active().Editor.StrikethroughText != c {
		t.Error("strikethrough edit did not reach the active theme")
	}
}

// TestThemePageHasCategoricalRamp: the built Theme page carries the
// Categorical palette ramp, in the peers column after the Status ramp, seeded
// with each slot and its Soft child, and one reset button per slot.
func TestThemePageHasCategoricalRamp(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	p := unmountAtEnd(t, NewThemePage())
	var order []string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		order = append(order, w.ID())
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(p)
	at := func(id string) int {
		for i, v := range order {
			if v == id {
				return i
			}
		}
		return -1
	}
	status, cat := at("theme-ramp-Status"), at("theme-ramp-Categorical")
	if status < 0 || cat < 0 {
		t.Fatalf("theme-ramp-Status at %d, theme-ramp-Categorical at %d; want both present", status, cat)
	}
	if cat <= status {
		t.Errorf("theme-ramp-Categorical (%d) comes before theme-ramp-Status (%d)", cat, status)
	}
	ramp, ok := core.FindByID(p, "theme-ramp-Categorical").(*widgets.ColorRamp)
	if !ok {
		t.Fatal("theme-ramp-Categorical is not a ColorRamp")
	}
	if got, want := ramp.StopCount(), 2*theme.CategoricalCount; got != want {
		t.Errorf("Categorical ramp has %d stops, want %d (a slot and its Soft each)", got, want)
	}
	for i := 1; i <= theme.CategoricalCount; i++ {
		id := "theme-cat-reset-" + strconv.Itoa(i)
		if _, ok := core.FindByID(p, id).(*inputs.Button); !ok {
			t.Errorf("no reset button %q", id)
		}
	}
	// The reset buttons' wire restores the slot's default hue.
	def := themestate.Logical().Categorical[2]
	themestate.EditTokens(func(tk *theme.Tokens) { tk.Categorical[2] = color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xff} })
	p.resetCategoricalSlot(2)
	if got := themestate.Logical().Categorical[2]; got != def {
		t.Errorf("after resetCategoricalSlot(2) slot 2 = %v, want the default %v", got, def)
	}
}
