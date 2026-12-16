package pages

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"

	"example.com/garnish/cards"
)

// paletteRows is the palette Tree's source. Root rows are sections (key
// sec:<title>, HasKids); a section's rows are its widgets (key w:<type>).
// A non-empty query keeps only matching widgets and their sections (through
// FilterPaletteSections, the single matching rule) and adds the Custom
// section when it matches; an empty query shows every catalog section and
// never the Custom one.
type paletteRows struct {
	sections  []PaletteSection
	custom    PaletteSection
	hasCustom bool
	query     string
	changes   core.Publisher[data.Change[inputs.Row]]
}

// Columns advertises the row layout to a Tree; one untitled column.
func (r *paletteRows) Columns() []inputs.TreeColumn { return []inputs.TreeColumn{{}} }

// Changes implements data.Source: the reload broadcasts the Tree to re-page.
func (r *paletteRows) Changes() *core.Publisher[data.Change[inputs.Row]] { return &r.changes }

// Page serves one hierarchy level synchronously: parent "" pages the
// visible sections; parent sec:<title> pages that section's visible
// entries. An entry's Label is the entry label and its Record carries
// the widget type.
func (r *paletteRows) Page(parent inputs.RowKey, offset, limit int, done func(data.Page[inputs.Row], error)) {
	var items []inputs.Row
	if parent == "" || parent == inputs.RowKey("") {
		for _, sec := range r.visibleSections() {
			items = append(items, inputs.Row{
				Key:     inputs.RowKey("sec:" + sec.Title),
				Label:   sec.Title,
				HasKids: true,
			})
		}
	} else {
		sec, ok := r.sectionByKey(inputs.RowKey(parent))
		if !ok {
			done(data.Page[inputs.Row]{Items: nil, Total: 0}, nil)
			return
		}
		for _, e := range sec.Entries {
			items = append(items, inputs.Row{
				Key:   inputs.RowKey("w:" + e.Type),
				Label: e.Label,
				Record: map[string]any{
					"type": e.Type,
				},
			})
		}
	}
	if offset < 0 {
		offset = 0
	}
	total := len(items)
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[inputs.Row]{Items: items[offset:end], Total: total}, nil)
}

// visibleSections returns the sections the current query keeps: every
// catalog section when the query is blank (never the Custom one), else
// the FilterPaletteSections survivors over the catalog sections plus the
// Custom section when it matches.
func (r *paletteRows) visibleSections() []PaletteSection {
	if r.query == "" {
		return r.sections
	}
	secs := append([]PaletteSection(nil), r.sections...)
	if r.hasCustom {
		secs = append(secs, r.custom)
	}
	return FilterPaletteSections(secs, r.query)
}

// sectionByKey finds a visible section by its sec:<title> key.
func (r *paletteRows) sectionByKey(key inputs.RowKey) (PaletteSection, bool) {
	for _, sec := range r.visibleSections() {
		if inputs.RowKey("sec:"+sec.Title) == key {
			return sec, true
		}
	}
	return PaletteSection{}, false
}

// SetQuery stores the trimmed query and publishes a reload so the bound
// Tree re-pages. It returns the section keys that have matches; none for
// a blank query.
func (r *paletteRows) SetQuery(q string) []inputs.RowKey {
	r.query = strings.TrimSpace(q)
	r.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
	if r.query == "" {
		return nil
	}
	var matched []inputs.RowKey
	for _, sec := range r.visibleSections() {
		matched = append(matched, inputs.RowKey("sec:"+sec.Title))
	}
	return matched
}

// FillPaletteForShot binds a palette to fixed sections for a widget shot:
// no drag payload; the named sections expanded.
func FillPaletteForShot(p *cards.Palette, sections []PaletteSection, expand []string) {
	rows := &paletteRows{sections: sections}
	tree := p.Tree()
	if tree == nil {
		return
	}
	tree.SetSource(rows)
	for _, title := range expand {
		tree.ExpandKey(inputs.RowKey("sec:" + title))
	}
}
