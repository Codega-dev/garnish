package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// InspectorSections is the per-selection sections a host hands the
// inspector; a nil field hides its container. Each field fills the declared
// section Container of the same position in inspectorSectionIDs
// (inspector.glimmer.go declares each with an EmptyState until filled).
type InspectorSections struct {
	TabHeader, StepHeader, Print, OnClick, Content, Data, Record, FieldBind core.Widget
}

// inspectorSectionIDs are the declared section Containers, in the order of
// InspectorSections' fields.
var inspectorSectionIDs = []string{"ip-sec-tabhdr", "ip-sec-stephdr", "ip-sec-print", "ip-sec-onclick", "ip-sec-content", "ip-sec-data", "ip-sec-record", "ip-sec-fieldbind"}

// inspectorSpecialSectionID is the Container the tab-rail-entry body fills;
// it stands alone (ShowSpecialSection).
const inspectorSpecialSectionID = "ip-sec-special"

// SetSections fills the declared section Containers for one selection: each
// gets its widget with SetContent and shows, or is emptied and hidden when
// the field is nil. The special section is emptied and hidden; the header
// chrome's visibility is untouched.
//
// **invariant:** a section container is visible iff it holds host content; custom-fields is visible iff one of its children is.
func (in *Inspector) SetSections(s InspectorSections) {
	ws := []core.Widget{s.TabHeader, s.StepHeader, s.Print, s.OnClick, s.Content, s.Data, s.Record, s.FieldBind}
	for i, id := range inspectorSectionIDs {
		in.setSectionContent(id, ws[i])
	}
	in.setSectionContent(inspectorSpecialSectionID, nil)
	in.syncCustomFields()
}

// ShowSpecialSection empties and hides every section and the synthetic rows,
// and fills ip-sec-special with body: a tab-rail-entry body stands alone.
func (in *Inspector) ShowSpecialSection(body core.Widget) {
	for _, id := range inspectorSectionIDs {
		in.setSectionContent(id, nil)
	}
	in.clearSynthetic()
	in.setSectionContent(inspectorSpecialSectionID, body)
	in.syncCustomFields()
}

// ClearSections empties and hides every section (the special one included)
// and the synthetic rows: the no-selection state.
func (in *Inspector) ClearSections() {
	for _, id := range inspectorSectionIDs {
		in.setSectionContent(id, nil)
	}
	in.setSectionContent(inspectorSpecialSectionID, nil)
	in.clearSynthetic()
	in.syncCustomFields()
}

// SetSyntheticProps serves the ip-synthetic grid: rows (copied) are the
// selection's synthetic-property rows, edit applies one of their edits. The
// grid is visible iff there is a row.
func (in *Inspector) SetSyntheticProps(rows []inputs.PropertyRow, edit func(inputs.PropertyEdited)) {
	in.synthRows = append([]inputs.PropertyRow(nil), rows...)
	in.synthEdit = edit
	if in.synthSrc != nil {
		in.synthSrc.Reload()
	}
	if g := core.FindByID(in, "ip-synthetic"); g != nil {
		g.Base().SetVisible(len(rows) > 0)
	}
	in.syncCustomFields()
}

// clearSynthetic drops the synthetic rows and hides the grid.
func (in *Inspector) clearSynthetic() {
	in.synthRows = nil
	in.synthEdit = nil
	if in.synthSrc != nil {
		in.synthSrc.Reload()
	}
	if g := core.FindByID(in, "ip-synthetic"); g != nil {
		g.Base().SetVisible(false)
	}
}

// SyntheticSource is the property source for the synthetic grid
// (ip-synthetic): one row per per-widget property that has no exported
// struct field. Discovered by projectmethods.ScanPropertySources.
func (in *Inspector) SyntheticSource() inputs.PropertySource { return in.synthSrc }

// OnSyntheticEdited routes one ip-synthetic edit to the host handler the last
// SetSyntheticProps installed; without one the edit is dropped.
func (in *Inspector) OnSyntheticEdited(ev inputs.PropertyEdited) {
	if in.synthEdit != nil {
		in.synthEdit(ev)
	}
}

// setSectionContent makes w the section Container id's only child and shows
// it, or (nil w) leaves it with no children and hides it.
func (in *Inspector) setSectionContent(id string, w core.Widget) {
	c, _ := core.FindByID(in, id).(*inputs.Container)
	if c == nil {
		return
	}
	c.SetContent(w)
	c.SetVisible(w != nil)
}

// syncCustomFields shows custom-fields iff a section Container or
// ip-synthetic is visible.
func (in *Inspector) syncCustomFields() {
	cf := core.FindByID(in, "custom-fields")
	if cf == nil {
		return
	}
	ids := append(append([]string{}, inspectorSectionIDs...), inspectorSpecialSectionID, "ip-synthetic")
	for _, id := range ids {
		if w := core.FindByID(in, id); w != nil && w.Base().IsVisible() {
			cf.Base().SetVisible(true)
			return
		}
	}
	cf.Base().SetVisible(false)
}
