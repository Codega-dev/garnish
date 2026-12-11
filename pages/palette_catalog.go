// palette_catalog.go projects glimmer's catalog into the designer palette.
// Sections come from the catalog's canonical Category and labels are the
// canonical widget Names — there is a single vocabulary, owned by the
// catalog. Glimmer's catalog (populated at init time by every
// glimmer/<pkg>/<name>_catalog.go, plus garnish's widgets/ and pages/
// registrations) is the source of truth for which widgets exist and how
// they group.
package pages

import (
	"sort"
	"strings"
	"unicode"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/projectwidgets"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

// PaletteSection is one collapsible group in the palette. Title is shown
// verbatim as the section header; Entries are the draggable rows inside.
type PaletteSection struct {
	Title   string
	Entries []PaletteEntry
}

// PaletteEntry is one draggable row. Type is the canonical widget name —
// the lookup key used by the drop receiver and by catalog.Registry; Label
// is the row text the user reads, always the same as Type.
type PaletteEntry struct {
	Type  string
	Label string
}

// PaletteWidgetTypeNames returns every palette-eligible widget Type in
// palette display order — the glimmer catalog widgets the active theme
// includes, plus project widgets, cards, and pages. Used by the TreeTable
// inspector's column-type picker so the list matches what the user can
// drag onto the canvas.
func PaletteWidgetTypeNames(reg *catalog.Registry, widgetSecs, cardSecs, pageSecs []projectwidgets.ProjectSection) []string {
	var out []string
	for _, sec := range GlimmerSections(reg) {
		for _, e := range sec.Entries {
			out = append(out, e.Type)
		}
	}
	if custom, ok := CustomPaletteSection(widgetSecs, cardSecs, pageSecs); ok {
		for _, e := range custom.Entries {
			out = append(out, e.Type)
		}
	}
	return out
}

// GlimmerSections projects glimmer's catalog into the palette layer. The
// reg parameter is kept for signature compat with existing callers
// (shell_test.go, dock_palette_test.go) but is not consulted —
// glimmer.catalog is the source of truth. Entries hidden by the active
// theme's WidgetSet (overlay/portal widgets like Menu and Dialog) are
// skipped; everything else groups under its canonical Category.
func GlimmerSections(reg *catalog.Registry) []PaletteSection {
	_ = reg

	set := theme.Active().WidgetSet
	byCat := map[string][]PaletteEntry{}

	for _, w := range glimcat.All() {
		if w.Category == "" {
			continue
		}
		if e, ok := set.Entries[w.Name]; ok && e.Hidden {
			continue
		}
		byCat[w.Category] = append(byCat[w.Category], PaletteEntry{Type: w.Name, Label: w.Name})
	}

	// Build the section list, ordered alphabetically by display title.
	titles := make([]string, 0, len(byCat))
	for cat := range byCat {
		titles = append(titles, cat)
	}
	sort.Slice(titles, func(i, j int) bool {
		return strings.ToLower(titles[i]) < strings.ToLower(titles[j])
	})

	out := make([]PaletteSection, 0, len(titles))
	for _, cat := range titles {
		entries := byCat[cat]
		if len(entries) == 0 {
			continue
		}
		sort.Slice(entries, func(i, j int) bool {
			return strings.ToLower(entries[i].Label) < strings.ToLower(entries[j].Label)
		})
		out = append(out, PaletteSection{Title: displayCategory(cat), Entries: entries})
	}
	return out
}

// FilterPaletteSections narrows sections to the entries matching query: a
// case-insensitive substring match against the entry Type or its display
// Label. Sections with no matches are dropped; entry order within a kept
// section is preserved. An empty (or whitespace-only) query returns sections
// unchanged, so clearing the search restores the full palette.
//
// The filtered entries are the same PaletteEntry values the unfiltered
// palette builds PaletteItems from, so a search hit stays a draggable
// palette row rather than becoming a dead autocomplete string.
func FilterPaletteSections(sections []PaletteSection, query string) []PaletteSection {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return sections
	}
	var out []PaletteSection
	for _, sec := range sections {
		var kept []PaletteEntry
		for _, e := range sec.Entries {
			if strings.Contains(strings.ToLower(e.Type), q) ||
				strings.Contains(strings.ToLower(e.Label), q) {
				kept = append(kept, e)
			}
		}
		if len(kept) > 0 {
			out = append(out, PaletteSection{Title: sec.Title, Entries: kept})
		}
	}
	return out
}

// displayCategory converts a canonical category string (the palette group
// carried on glimcat.Widget.Category) into the title-cased label shown in
// the palette.
func displayCategory(s string) string {
	switch s {
	case "":
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
