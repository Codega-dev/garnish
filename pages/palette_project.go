// palette_project.go bridges projectwidgets discovery into palette search
// and pickers. Project widgets (under widgets/), cards (under cards/),
// and pages (under pages/) flatten into a single "Custom" type list so
// search and the inspector's type pickers still resolve every composable
// artifact. The palette no longer renders this as a visible section —
// users drag the .glimmer.go files from the file explorer onto the canvas
// instead.
package pages

import (
	"sort"

	"example.com/garnish/app/projectwidgets"
)

// CustomSectionTitle is the palette section header that groups every
// project-local composable: widgets under widgets/, cards under cards/,
// and pages under pages/.
const CustomSectionTitle = "Custom"

// CustomPaletteSection flattens widget, card, and page sections into a
// single "Custom" palette section. Entries are sorted alphabetically by
// Type.
//
// On a name collision the smaller unit wins: widgets over cards over
// pages. The generator already dedupes Builders by name so the live
// constructor matches whichever entry survives here.
func CustomPaletteSection(widgetSecs, cardSecs, pageSecs []projectwidgets.ProjectSection) (PaletteSection, bool) {
	seen := map[string]bool{}
	var entries []PaletteEntry
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		entries = append(entries, PaletteEntry{Type: name, Label: name})
	}
	for _, s := range widgetSecs {
		collectNames(s, add)
	}
	for _, s := range cardSecs {
		collectNames(s, add)
	}
	for _, s := range pageSecs {
		collectNames(s, add)
	}
	if len(entries) == 0 {
		return PaletteSection{}, false
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Type < entries[j].Type })
	return PaletteSection{Title: CustomSectionTitle, Entries: entries}, true
}

// collectNames walks a ProjectSection tree and invokes add(name) for every
// widget it contains. Section titles are discarded — the Custom section is
// flat.
func collectNames(s projectwidgets.ProjectSection, add func(string)) {
	for _, w := range s.Widgets {
		add(w.Name)
	}
	for _, sub := range s.Subsections {
		collectNames(sub, add)
	}
}
