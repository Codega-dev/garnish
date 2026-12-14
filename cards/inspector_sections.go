package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// InspectorSections is the per-selection inspector body a host hands the
// composite: one built widget per declared section slot, the rows of the
// synthetic-property grid, and that grid's edit handler. The sections are
// declared in inspector.glimmer.go (each a plain Container carrying an
// EmptyState placeholder); the host fills the slots that apply to the
// selection and leaves the rest empty — an empty section collapses, so a
// selection never reads as a column of placeholders.
//
// Synthetic carries the per-widget properties that have no exported struct
// field (a stepper's active page, an explorer's root, a container's scroll
// axes, a splitter's split and handle) as grid rows; SyntheticEdit applies
// one of their edits to the bound node. Both may be empty.
type InspectorSections struct {
	// TabHeader fills ip-sec-tabhdr: the selected tab's label / icon / badge.
	TabHeader core.Widget
	// StepHeader fills ip-sec-stephdr: the selected step's label.
	StepHeader core.Widget
	// Print fills ip-sec-print: the sheet-break hints (every selection).
	Print core.Widget
	// OnClick fills ip-sec-onclick: a Button's click functions.
	OnClick core.Widget
	// Content fills ip-sec-content: an editor's document content.
	Content core.Widget
	// Data fills ip-sec-data: the data source picker.
	Data core.Widget
	// Record fills ip-sec-record: the record-scope binding.
	Record core.Widget
	// FieldBind fills ip-sec-fieldbind: the field → column binding.
	FieldBind core.Widget
	// Special fills ip-sec-special: the standalone tab-rail-entry body.
	Special core.Widget
	// Synthetic are the ip-synthetic grid's rows for the selection.
	Synthetic []inputs.PropertyRow
	// SyntheticEdit applies one ip-synthetic edit (a row's Key and the
	// editor's decoded Value) to the bound node.
	SyntheticEdit func(inputs.PropertyEdited)
}

// inspectorSectionIDs are the inspector's declared per-selection sections in
// display order, ip-synthetic (the PropertyGrid) included: the slot custom-fields
// shows or collapses as a unit.
var inspectorSectionIDs = []string{
	"ip-sec-tabhdr",
	"ip-sec-stephdr",
	"ip-sec-print",
	"ip-sec-onclick",
	"ip-synthetic",
	"ip-sec-content",
	"ip-sec-data",
	"ip-sec-record",
	"ip-sec-fieldbind",
	"ip-sec-special",
}

// SetSections fills the declared sections for one selection: each slot hands
// its section container the built body (nil empties and collapses the
// section), Synthetic and SyntheticEdit serve the ip-synthetic grid. The
// custom-fields slot then shows only while a section remains visible.
//
// **invariant:** a section's child is exactly its body or nothing — the
// declared EmptyState placeholder is replaced on the first fill and dropped
// on the next emptying; hidden sections hold no live subscriptions.
func (in *Inspector) SetSections(s InspectorSections) {
	in.setSectionContent("ip-sec-tabhdr", s.TabHeader)
	in.setSectionContent("ip-sec-stephdr", s.StepHeader)
	in.setSectionContent("ip-sec-print", s.Print)
	in.setSectionContent("ip-sec-onclick", s.OnClick)
	in.setSectionContent("ip-sec-content", s.Content)
	in.setSectionContent("ip-sec-data", s.Data)
	in.setSectionContent("ip-sec-record", s.Record)
	in.setSectionContent("ip-sec-fieldbind", s.FieldBind)
	in.setSectionContent("ip-sec-special", s.Special)
	in.SetSyntheticProps(s.Synthetic, s.SyntheticEdit)
	in.syncCustomFields()
}

// ShowSpecialSection fills the special section (ip-sec-special) with body and
// empties every other section: a tab-rail-entry body stands alone — the
// per-widget sections and the scaffold chrome do not apply to a rail entry.
func (in *Inspector) ShowSpecialSection(body core.Widget) {
	in.SetSections(InspectorSections{Special: body})
}

// ClearSections empties and collapses every section and the synthetic grid:
// the no-selection state, where custom-fields collapses to nothing and the
// panel shows only its own empty-state hint.
func (in *Inspector) ClearSections() {
	in.SetSections(InspectorSections{})
}

// SetSyntheticProps serves the ip-synthetic grid: rows are the selection's
// synthetic-property rows (empty hides the grid), edit applies one of their
// edits. The grid re-pages on the reload; an edit itself never reloads, so
// the editor under the caret keeps focus.
func (in *Inspector) SetSyntheticProps(rows []inputs.PropertyRow, edit func(inputs.PropertyEdited)) {
	in.synthRows = rows
	in.synthEdit = edit
	if g, ok := core.FindByID(in, "ip-synthetic").(*inputs.PropertyGrid); ok {
		g.Base().SetVisible(len(rows) > 0)
	}
	if in.synthSrc != nil {
		in.synthSrc.Reload()
	}
	in.syncCustomFields()
}

// SyntheticSource is the property source for the synthetic grid
// (ip-synthetic): one row per per-widget property that has no exported
// struct field. Discovered by projectmethods.ScanPropertySources.
func (in *Inspector) SyntheticSource() inputs.PropertySource { return in.synthSrc }

// OnSyntheticEdited routes one ip-synthetic edit to the host handler the last
// SetSyntheticProps installed. Without a handler the edit is dropped — the
// grid publishes it, the node is untouched.
func (in *Inspector) OnSyntheticEdited(v inputs.PropertyEdited) {
	if in.synthEdit != nil {
		in.synthEdit(v)
	}
}

// setSectionContent places body in the section container id: a nil body
// empties the section and collapses it, a body replaces the section's child
// (dropping the previous one, placeholder included) and shows the section.
func (in *Inspector) setSectionContent(id string, body core.Widget) {
	c, _ := core.FindByID(in, id).(*inputs.Container)
	if c == nil {
		return
	}
	if body == nil {
		c.SetContent(nil)
		c.SetVisible(false)
		return
	}
	c.SetContent(body)
	c.SetVisible(true)
}

// syncCustomFields shows the custom-fields slot only while one of its
// sections (ip-synthetic included) is visible: an empty slot is wasted space
// and reads as a stray box.
func (in *Inspector) syncCustomFields() {
	cf, _ := core.FindByID(in, "custom-fields").(*inputs.Container)
	if cf == nil {
		return
	}
	for _, id := range inspectorSectionIDs {
		if w := core.FindByID(in, id); w != nil && w.Base().IsVisible() {
			cf.SetVisible(true)
			return
		}
	}
	cf.SetVisible(false)
}
