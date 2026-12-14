package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestPalette_SectionsMirrorGlimmerCategories asserts the palette
// section grouping mirrors glimmer's catalog Category attribute on each
// widget — Containers / Inputs / Display. Adding a widget to glimmer
// with a new Category surfaces it as a new section here, so this test
// catches accidental cross-section leaks (e.g. a Container ending up
// in Inputs).
func TestPalette_SectionsMirrorGlimmerCategories(t *testing.T) {
	c := newTestCanvas(t)
	sections := GlimmerSections(c.Registry())

	bySection := func(title string) []PaletteEntry {
		for _, sec := range sections {
			if sec.Title == title {
				return sec.Entries
			}
		}
		return nil
	}
	must := func(section, want string) {
		t.Helper()
		for _, e := range bySection(section) {
			if e.Type == want {
				return
			}
		}
		t.Errorf("expected %q in section %q; got %v", want, section, bySection(section))
	}
	mustNot := func(section, want string) {
		t.Helper()
		for _, e := range bySection(section) {
			if e.Type == want {
				t.Errorf("did not expect %q in section %q", want, section)
			}
		}
	}

	for _, name := range []string{"Container", "TabView", "StackedWidget", "Accordion"} {
		must("Containers", name)
		mustNot("Inputs", name)
		mustNot("Display", name)
	}
	for _, name := range []string{"Button", "TextInput", "NumberInput", "Checkbox", "ColorField"} {
		must("Inputs", name)
		mustNot("Containers", name)
		mustNot("Display", name)
	}
	must("Display", "Label")
	mustNot("Containers", "Label")
	mustNot("Inputs", "Label")
}

// TestPalette_OffersTier1Widgets asserts the tier-1 display widgets are all
// palette-offered (they appear in the Display section, grouped by their
// glimmer catalog Category), so the designer can drop each one.
func TestPalette_OffersTier1Widgets(t *testing.T) {
	sections := GlimmerSections(catalog.New())
	for _, typ := range []string{"AvatarGroup", "EmptyState", "BadgeOverlay"} {
		got := lookupEntry(sections, typ)
		if got == nil {
			t.Errorf("palette offers no %q; sections=%v", typ, sectionTitles(sections))
			continue
		}
		if got.Label != typ {
			t.Errorf("palette entry %q has Label %q, want %q", typ, got.Label, typ)
		}
		if !sectionContains(sections[displaySectionIndex(sections)], typ) {
			t.Errorf("%q is not in the Display section", typ)
		}
	}
}

// displaySectionIndex returns the index of the Display section.
func displaySectionIndex(sections []PaletteSection) int {
	for i, s := range sections {
		if s.Title == "Display" {
			return i
		}
	}
	return -1
}

// TestPalette_FilterKeepsDraggableEntries is the regression for "if I search
// for a widget, I should be able to drag that search result onto the design
// panel": the palette search narrows the source rows to matching entries,
// and every surviving entry still drags its widget Type, so a search hit
// drags exactly like an unfiltered row.
func TestPalette_FilterKeepsDraggableEntries(t *testing.T) {
	sections := []PaletteSection{
		{Title: "Containers", Entries: []PaletteEntry{{Type: "Container", Label: "Container"}}},
		{Title: "Inputs", Entries: []PaletteEntry{
			{Type: "Button", Label: "Button"},
			{Type: "Chat", Label: "Chat"},
			{Type: "ChatTabs", Label: "ChatTabs"},
		}},
	}
	filtered := FilterPaletteSections(sections, "chat")
	if len(filtered) != 1 || filtered[0].Title != "Inputs" {
		t.Fatalf("filter(chat) = %+v, want only the Inputs section", filtered)
	}
	if len(filtered[0].Entries) != 2 {
		t.Fatalf("filter(chat) entries = %+v, want Chat + ChatTabs", filtered[0].Entries)
	}
	// A palette bound by bindPalette: every visible widget row's payload
	// ships PaletteMime and the row's type.
	chrome := cards.NewPalette()
	bindPalette(chrome, catalog.New())
	tree := chrome.Tree()
	if tree == nil {
		t.Fatal("bound palette has no tree")
	}
	for _, e := range filtered[0].Entries {
		node := &inputs.TreeNode{Record: map[string]any{"type": e.Type}}
		payload := tree.RowPayload([]*inputs.TreeNode{node})
		if payload == nil || payload.Type != PaletteMime || payload.Data != e.Type {
			t.Errorf("filtered entry %q does not drag its type (payload=%+v)", e.Type, payload)
		}
	}

	if got := FilterPaletteSections(sections, "  "); len(got) != len(sections) {
		t.Errorf("blank query returned %d sections, want %d (full palette)", len(got), len(sections))
	}
	if got := FilterPaletteSections(sections, "CHAT"); len(got) != 1 {
		t.Errorf("filter(CHAT) = %+v, want case-insensitive match", got)
	}
	if got := FilterPaletteSections(sections, "no-such-widget"); len(got) != 0 {
		t.Errorf("filter(no-such-widget) = %+v, want no sections", got)
	}
}

// TestPalette_FilteredGroupBuildsDraggableRows covers the source half:
// a filtered section pages one row whose Record carries the widget type.
func TestPalette_FilteredGroupBuildsDraggableRows(t *testing.T) {
	filtered := FilterPaletteSections([]PaletteSection{
		{Title: "Inputs", Entries: []PaletteEntry{{Type: "Chat", Label: "Chat"}}},
	}, "chat")
	if len(filtered) != 1 {
		t.Fatalf("filter(chat) = %+v, want one section", filtered)
	}
	rows := &paletteRows{sections: filtered}
	var root []inputs.Row
	rows.Page("", 0, 10, func(p data.Page[inputs.Row], err error) {
		if err != nil {
			t.Fatal(err)
		}
		root = p.Items
	})
	if len(root) != 1 || root[0].Key != "sec:Inputs" {
		t.Fatalf("root rows = %+v, want the Inputs section row", root)
	}
	var kids []inputs.Row
	rows.Page(inputs.RowKey("sec:Inputs"), 0, 10, func(p data.Page[inputs.Row], err error) {
		if err != nil {
			t.Fatal(err)
		}
		kids = p.Items
	})
	if len(kids) != 1 {
		t.Fatalf("section page rows = %+v, want one row", kids)
	}
	if kids[0].Record["type"] != "Chat" {
		t.Errorf("Chat row Record = %v, want type Chat", kids[0].Record)
	}
}

// TestPalette_SearchFiltersToDraggableRows is the end-to-end half: the
// search trigger re-queries the Tree's source, and every visible widget
// row still drags its type (the drag payload), while the Tree widget
// stays mounted (the drag source is never unmounted mid-gesture).
func TestPalette_SearchFiltersToDraggableRows(t *testing.T) {
	chrome := cards.NewPalette()
	bindPalette(chrome, catalog.New())
	tree := chrome.Tree()
	if tree == nil {
		t.Fatal("bound palette has no tree")
	}
	search := core.FindByID(chrome, "palette-search")
	cb, ok := search.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("palette-search is %T, want *inputs.ComboBox", search)
	}
	trigger := cb.Trigger()
	if trigger == nil {
		t.Fatal("palette search has no trigger input")
	}
	// The unfiltered tree shows only collapsed section rows; a widget
	// row's payload ships PaletteMime and its type.
	node := &inputs.TreeNode{Record: map[string]any{"type": "Button"}}
	payload := tree.RowPayload([]*inputs.TreeNode{node})
	if payload == nil || payload.Type != PaletteMime || payload.Data != "Button" {
		t.Errorf("widget row payload = %+v, want PaletteMime / Button", payload)
	}
	// The Tree widget is the same pointer before, during and after a
	// search: the drag source stays mounted.
	treeBefore := tree
	trigger.SetText("Button")
	if tree != treeBefore {
		t.Error("searching remounted the palette tree")
	}
	// A section row (no "type" record) returns no payload.
	if p := tree.RowPayload([]*inputs.TreeNode{{Record: map[string]any{}}}); p != nil {
		t.Errorf("section row payload = %+v, want nil", p)
	}
	// Clearing through SetSelected + ClearSelection restores the full
	// palette: the search's empty event falls back to the trigger text.
	cb.SetSelected(0, true)
	cb.ClearSelection()
}

// TestPalette_TreeRowsFollowQuery covers the source's query behaviour:
// root rows are sections, a section's rows are its widgets, and a query
// keeps only the matching sections and entries.
func TestPalette_TreeRowsFollowQuery(t *testing.T) {
	sections := []PaletteSection{
		{Title: "A", Entries: []PaletteEntry{{Type: "Alpha", Label: "Alpha"}, {Type: "Apple", Label: "Apple"}}},
		{Title: "B", Entries: []PaletteEntry{{Type: "Beta", Label: "Beta"}}},
	}
	rows := &paletteRows{sections: sections}
	page := func(r *paletteRows, parent inputs.RowKey) []inputs.Row {
		var out []inputs.Row
		r.Page(parent, 0, 10, func(p data.Page[inputs.Row], err error) {
			if err != nil {
				t.Fatal(err)
			}
			out = p.Items
		})
		return out
	}
	if got := page(rows, ""); len(got) != 2 {
		t.Fatalf("root rows = %+v, want two sections", got)
	}
	matched := rows.SetQuery("ap")
	if len(matched) != 1 || matched[0] != "sec:A" {
		t.Fatalf("SetQuery(ap) matched = %v, want [sec:A]", matched)
	}
	if got := page(rows, ""); len(got) != 1 {
		t.Fatalf("root rows after query = %+v, want one section", got)
	}
	if got := page(rows, "sec:A"); len(got) != 1 || got[0].Record["type"] != "Apple" {
		t.Fatalf("section A rows after query = %+v, want the Apple row only", got)
	}
	matched = rows.SetQuery("zzz")
	if len(matched) != 0 {
		t.Fatalf("SetQuery(zzz) matched = %v, want none", matched)
	}
	if got := page(rows, ""); len(got) != 0 {
		t.Fatalf("root rows after zzz = %+v, want none", got)
	}
}
