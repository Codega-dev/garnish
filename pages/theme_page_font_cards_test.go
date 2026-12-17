package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/themestate"
	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// declaredThemeRoot returns a ThemePage whose Build() has run and nothing else:
// the designer-declared tree, unseeded and unwired. Tests that used to build a
// bare section and expect the install passes to compose it use this instead —
// the cards, their sections and their order are owned by Build; the install
// passes only seed and wire what is already declared.
func declaredThemeRoot() *ThemePage {
	p := &ThemePage{BaseWidget: core.NewBaseWidget("theme-page")}
	p.Build()
	return p
}

// TestThemePageFontCardsAreDeclared pins the whole declared-card contract:
// Build declares exactly one FontCard per role — the UI type scale under
// theme-section-textstyle and the editor scale under theme-section-editor-textstyle
// (followed by the two editor chrome groups) — in catalog order, each with its
// own id, never the constructor's old hard-coded "fontCard". installFontCards
// resolves the cards by id, so a card missing from Build would silently drop
// that role's controls. The page is built with NewThemePage (Build + populate)
// so the seeded state — role names, line-spacing visibility, archetypes — is
// the one the runtime sees.
func TestThemePageFontCardsAreDeclared(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	root := unmountAtEnd(t, NewThemePage())

	// Walk the whole tree once: every id's occurrence count, and the role name
	// each declared card must carry.
	ids := map[string]int{}
	names := map[string]string{} // card id -> role name
	uiWant := make([]string, 0, len(uiTextStyleCatalog()))
	for _, v := range uiTextStyleCatalog() {
		id := "theme-font-" + v.id
		uiWant = append(uiWant, id)
		names[id] = v.name
	}
	edWant := make([]string, 0, len(editorTextStyleCatalog()))
	for _, v := range editorTextStyleCatalog() {
		id := "theme-font-editor-" + v.name
		edWant = append(edWant, id)
		names[id] = v.name
	}
	// The editor section leads with its header label and ends with the two
	// chrome groups Build declares after the Code card.
	edWant = append([]string{"theme-section-editor-textstyle-hdr"}, edWant...)
	edWant = append(edWant, "theme-editor-colours", "theme-editor-blockspacing")

	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		ids[w.ID()]++
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)

	// No widget keeps the id the constructor used to hard-code: every card has
	// its own now, so the page never holds 19 widgets under one id.
	if n := ids["fontCard"]; n != 0 {
		t.Errorf("%d widgets carry the hard-coded id %q, want 0", n, "fontCard")
	}

	// The two sections' child ids, exactly and in catalog order.
	cases := []struct {
		sectionID string
		want      []string
	}{
		{"theme-section-textstyle", uiWant},
		{"theme-section-editor-textstyle", edWant},
	}
	for _, tc := range cases {
		section, ok := core.FindByID(root, tc.sectionID).(*core.BaseWidget)
		if !ok {
			t.Fatalf("Build declares no %q", tc.sectionID)
		}
		var got []string
		for _, c := range section.Children() {
			got = append(got, c.ID())
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s children = %v, want %v", tc.sectionID, got, tc.want)
		}
	}

	// Each card id occurs exactly once, is a FontCard, and its title label
	// carries the role name.
	for id, wantName := range names {
		if n := ids[id]; n != 1 {
			t.Errorf("id %q occurs %d times, want 1", id, n)
		}
		card, ok := core.FindByID(root, id).(*garnishcards.FontCard)
		if !ok {
			t.Errorf("%s is a %T, want *garnishcards.FontCard", id, core.FindByID(root, id))
			continue
		}
		if card.TitleLabel() == nil {
			t.Errorf("%s has no title label", id)
			continue
		}
		if got := card.TitleLabel().Text; got != wantName {
			t.Errorf("%s title = %q, want %q", id, got, wantName)
		}
	}

	// The line-spacing input is shown for the UI Text cards (Display,
	// Headline, Title, Subtitle, Body, Strong, Label) and the editor wrapping
	// roles (H1-H6, Paragraph); every other card keeps it hidden.
	lineSpacing := map[string]bool{
		"theme-font-DisplayLarge":     true,
		"theme-font-DisplayMedium":    true,
		"theme-font-DisplaySmall":     true,
		"theme-font-Headline":         true,
		"theme-font-Title":            true,
		"theme-font-Subtitle":         true,
		"theme-font-Body":             true,
		"theme-font-Strong":           true,
		"theme-font-Label":            true,
		"theme-font-editor-H1":        true,
		"theme-font-editor-H2":        true,
		"theme-font-editor-H3":        true,
		"theme-font-editor-H4":        true,
		"theme-font-editor-H5":        true,
		"theme-font-editor-H6":        true,
		"theme-font-editor-Paragraph": true,
	}
	for id := range names {
		card, ok := core.FindByID(root, id).(*garnishcards.FontCard)
		if !ok {
			continue
		}
		in, ok := core.FindByID(card, "line-spacing").(*inputs.NumberInput)
		if !ok {
			t.Errorf("%s declares no line-spacing input", id)
			continue
		}
		if got, want := in.IsVisible(), lineSpacing[id]; got != want {
			t.Errorf("%s line-spacing visible = %v, want %v", id, got, want)
		}
	}

	// The archetypes Build applies as catalog variants (and populate keeps in
	// step): the four non-Text UI roles, the editor Code role, and Body as the
	// plain Text default.
	archWant := map[string]garnishcards.FontArchetype{
		"theme-font-Caption":     garnishcards.FontArchetypeTooltip,
		"theme-font-Button":      garnishcards.FontArchetypeButton,
		"theme-font-Overline":    garnishcards.FontArchetypeOverline,
		"theme-font-Placeholder": garnishcards.FontArchetypePlaceholder,
		"theme-font-editor-Code": garnishcards.FontArchetypeCode,
		"theme-font-Body":        garnishcards.FontArchetypeText,
	}
	for id, want := range archWant {
		card, ok := core.FindByID(root, id).(*garnishcards.FontCard)
		if !ok {
			t.Errorf("%s is a %T, want *garnishcards.FontCard", id, core.FindByID(root, id))
			continue
		}
		if got := card.Archetype(); got != want {
			t.Errorf("%s archetype = %v, want %v", id, got, want)
		}
	}

	assertSectionHelpTooltips(t, root)
}

// TestUILineSpacingEditsTheRole confirms the Body card's Line Spacing input
// is visible and writes through to the UI text style's LineSpacing.
func TestUILineSpacingEditsTheRole(t *testing.T) {
	render.SetUIScale(1.0)
	themestate.Init()
	t.Cleanup(func() { themestate.Init() })

	root := unmountAtEnd(t, NewThemePage())
	card, ok := core.FindByID(root, "theme-font-Body").(*garnishcards.FontCard)
	if !ok {
		t.Fatal("Body font card not found")
	}
	in, ok := core.FindByID(card, "line-spacing").(*inputs.NumberInput)
	if !ok {
		t.Fatal("Body card declares no line-spacing input")
	}
	if !in.IsVisible() {
		t.Fatal("Body line-spacing input not visible")
	}
	in.SetValue(1.5)
	if got := themestate.Logical().UITextStyles[theme.UITextStyleBody].LineSpacing; got != 1.5 {
		t.Errorf("UITextStyles[Body].LineSpacing = %v, want 1.5", got)
	}
}

// assertSectionHelpTooltips checks each section header's help tooltip: declared
// in Build beside the header, carried with a help end icon, and attached to the
// header label with ToolTip.AttachTo — observably, by the wired hover/focus
// handlers, the tip's anchor parent, and a hover that shows the tip. A second
// seed must not chain the attachment again: the wired handler stays in place
// (AttachTo is a no-op on the same anchor), so replacing it with a sentinel and
// re-seeding leaves the sentinel wired and the hover below it inert.
func assertSectionHelpTooltips(t *testing.T, root core.Widget) {
	t.Helper()
	for _, hdrID := range []string{
		"theme-section-accent-hdr",
		"theme-section-shape-hdr",
		"theme-section-motion-hdr",
	} {
		lbl, ok := core.FindByID(root, hdrID).(*inputs.Label)
		if !ok {
			t.Errorf("no header label at %q", hdrID)
			continue
		}
		tip, ok := core.FindByID(root, hdrID+"-tip").(*inputs.ToolTip)
		if !ok {
			t.Errorf("no ToolTip declared at %q", hdrID+"-tip")
			continue
		}
		if lbl.EndIconName != "help" {
			t.Errorf("%s EndIconName = %q, want %q", hdrID, lbl.EndIconName, "help")
		}
		if lbl.OnHover == nil || lbl.OnFocus == nil {
			t.Errorf("%s: AttachTo did not wire hover/focus (OnHover=%v OnFocus=%v)", hdrID, lbl.OnHover != nil, lbl.OnFocus != nil)
			continue
		}

		// Hovering the header shows the tip after its hover delay; leaving
		// hides it again.
		lbl.OnHover(&core.HoverEvent{Entered: true})
		for i := 0; i < tip.HoverDelay+1; i++ {
			tip.Update()
		}
		if !tip.Visible() {
			t.Errorf("%s: hovering the header did not show the tip", hdrID)
		}
		lbl.OnHover(&core.HoverEvent{Entered: false})
		if tip.Visible() {
			t.Errorf("%s: leaving the header did not hide the tip", hdrID)
		}

		// A second seed re-attaches nothing: the wired handler stays, so the
		// sentinel below survives the re-seed and the hover never reaches the
		// tip's wiring (a chained re-attach would wrap the sentinel and show
		// the tip anyway).
		seedThemePageVisuals(root)
		if lbl.OnHover == nil {
			t.Errorf("%s: second seed dropped the hover handler", hdrID)
			continue
		}
		reached := false
		lbl.OnHover = func(ev *core.HoverEvent) {
			reached = true
			if !ev.Entered {
				return
			}
		}
		seedThemePageVisuals(root)
		lbl.OnHover(&core.HoverEvent{Entered: true})
		for i := 0; i < tip.HoverDelay+1; i++ {
			tip.Update()
		}
		if !reached {
			t.Errorf("%s: second seed replaced the wired hover handler", hdrID)
		}
		if tip.Visible() {
			t.Errorf("%s: a chained re-attach shows the tip on hover after a second seed", hdrID)
		}
	}
}
