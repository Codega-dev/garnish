package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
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
// panel": the palette search narrows the section list to matching entries,
// and every surviving entry still builds a PaletteItem (a DragSource shipping
// the widget Type), so a search hit drags exactly like an unfiltered row.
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
	for _, e := range filtered[0].Entries {
		item := NewPaletteItem(e.Type, e.Label, nil)
		payload := item.StartDrag(render.Point{})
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

// TestPalette_FilteredGroupBuildsDraggableRows covers the group-building half:
// a filtered section still materializes one PaletteItem per entry, so the
// search-narrowed palette the user sees is made of drag sources.
func TestPalette_FilteredGroupBuildsDraggableRows(t *testing.T) {
	filtered := FilterPaletteSections([]PaletteSection{
		{Title: "Inputs", Entries: []PaletteEntry{{Type: "Chat", Label: "Chat"}}},
	}, "chat")
	if len(filtered) != 1 {
		t.Fatalf("filter(chat) = %+v, want one section", filtered)
	}
	group := BuildPaletteGroup(filtered[0].Title, filtered[0].Entries, nil)
	acc, ok := group.(*inputs.Accordion)
	if !ok {
		t.Fatalf("BuildPaletteGroup returned %T, want *inputs.Accordion", group)
	}
	acc.SetExpanded(true)
	body := core.FindByID(acc, "palette-group-body-Inputs")
	if body == nil {
		t.Fatal("filtered group has no body container")
	}
	found := false
	for _, k := range body.Children() {
		if item, ok := k.(*PaletteItem); ok && item.Type == "Chat" {
			found = true
		}
	}
	if !found {
		t.Error("filtered Inputs group holds no draggable Chat PaletteItem")
	}
}

// TestPalette_SearchFiltersToDraggableRows is the end-to-end half: typing in
// the palette search narrows palette-body to matching draggable rows, so the
// "Chat" search hit the user drags is a PaletteItem shipping Chat, and
// clearing the search restores the full palette.
//
// Filtering toggles visibility on the mounted rows — it never rebuilds — so
// the test also pins the drag-source stability a rebuild would break: the
// Chat row is the same widget pointer before, during, and after the filter.
func TestPalette_SearchFiltersToDraggableRows(t *testing.T) {
	slot := core.NewBaseWidget("palette-slot-test")
	buildPaletteInto(slot, catalog.New())

	chrome := core.FindByID(slot, "palette-search")
	search, ok := chrome.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("palette-search is %T, want *inputs.ComboBox", chrome)
	}
	body := core.FindByID(slot, "palette-body")
	if body == nil {
		t.Fatal("palette has no palette-body")
	}
	visibleItems := func() []*PaletteItem {
		var out []*PaletteItem
		var walk func(w core.Widget)
		walk = func(w core.Widget) {
			if item, ok := w.(*PaletteItem); ok {
				if item.IsVisible() {
					out = append(out, item)
				}
				return
			}
			for _, k := range w.Children() {
				walk(k)
			}
		}
		walk(body)
		return out
	}
	visibleGroups := func() int {
		n := 0
		for _, k := range body.Children() {
			if b, ok := k.(interface{ IsVisible() bool }); ok && b.IsVisible() {
				n++
			}
		}
		return n
	}
	findItem := func(typ string) *PaletteItem {
		var found *PaletteItem
		var walk func(w core.Widget)
		walk = func(w core.Widget) {
			if found != nil {
				return
			}
			if item, ok := w.(*PaletteItem); ok && item.Type == typ {
				found = item
				return
			}
			for _, k := range w.Children() {
				walk(k)
			}
		}
		walk(body)
		return found
	}
	fullItems := len(visibleItems())
	fullGroups := visibleGroups()
	if fullItems == 0 || fullGroups == 0 {
		t.Fatal("unfiltered palette built no visible rows")
	}
	chatBefore := findItem("Chat")
	if chatBefore == nil {
		t.Fatal("unfiltered palette has no Chat row")
	}

	trigger := search.Trigger()
	if trigger == nil {
		t.Fatal("palette search has no trigger input")
	}
	trigger.SetText("Chat")

	matched := visibleItems()
	if len(matched) == 0 {
		t.Fatal("search(Chat) left no visible palette rows — the result is not draggable")
	}
	for _, item := range matched {
		if !strings.Contains(strings.ToLower(item.Type), "chat") {
			t.Errorf("filtered palette shows non-match %q for query Chat", item.Type)
		}
	}
	chatDuring := findItem("Chat")
	if chatDuring == nil || !chatDuring.IsVisible() {
		t.Fatal("search(Chat) hides the Chat row")
	}
	if chatDuring != chatBefore {
		t.Error("filtering remounted the Chat row — a pressed drag source must stay mounted")
	}
	if p := chatDuring.StartDrag(render.Point{}); p == nil || p.Type != PaletteMime || p.Data != "Chat" {
		t.Errorf("filtered Chat row does not drag its type (payload=%+v)", p)
	}
	if button := findItem("Button"); button != nil && button.IsVisible() {
		t.Error("search(Chat) leaves the Button row visible")
	}
	if acc, ok := core.FindByID(slot, "palette-group-Inputs").(*inputs.Accordion); ok && !acc.Expanded {
		t.Error("search(Chat) leaves the matched Inputs group collapsed")
	}

	// Clearing via the trailing × publishes Changed with an empty Value while
	// blanking the trigger silently — the empty event must restore the full
	// palette, not leave the stale filter up. ClearSelection is a no-op
	// without a selection, so route through a committed pick first, exactly
	// as the live × requires a selection to show.
	search.SetSelected(0, true)
	search.ClearSelection()
	if got := len(visibleItems()); got != fullItems {
		t.Errorf("clearing search restored %d visible rows, want %d (full palette)", got, fullItems)
	}
	if got := visibleGroups(); got != fullGroups {
		t.Errorf("clearing search restored %d visible groups, want %d (full palette)", got, fullGroups)
	}
	if chatAfter := findItem("Chat"); chatAfter != chatBefore {
		t.Error("clearing the search remounted the Chat row")
	}
}
