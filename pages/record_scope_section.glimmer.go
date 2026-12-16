package pages

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (recordScopeSection *RecordScopeSection) Build() {
	recordScopeSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1.5)))
	ed_recordSource := inputs.NewComboBox("ed_recordSource", []string{"(none)"})
	ed_recordSource.SetComboVariant(inputs.ComboAutocomplete)
	ed_recordSource.SetLabel("Record")
	ed_recordSource.SetSize(theme.TextInputSizeSmall)
	recordScopeSection.AddChild(ed_recordSource)
	ed_recordFrom := inputs.NewComboBox("ed_recordFrom", []string{})
	ed_recordFrom.SetVisible(false)
	ed_recordFrom.SetLabel("Record from")
	ed_recordFrom.SetSize(theme.TextInputSizeSmall)
	recordScopeSection.AddChild(ed_recordFrom)
	ed_recordTrigger := inputs.NewComboBox("ed_recordTrigger", []string{"Selection", "Double-click"})
	ed_recordTrigger.SetVisible(false)
	ed_recordTrigger.SetLabel("On")
	ed_recordTrigger.SetSize(theme.TextInputSizeSmall)
	recordScopeSection.AddChild(ed_recordTrigger)
	ed_recordSeed := inputs.NewContainer("ed_recordSeed")
	ed_recordSeed.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0.5)))
	ed_recordSeed.SetVisible(false)
	ed_recordSeedBtn := inputs.NewButton("ed_recordSeedBtn", "Bind fields by name")
	catalog.ApplyVariant(ed_recordSeedBtn, "Button", "Text")
	ed_recordSeedBtn.SetVisible(false)
	ed_recordSeed.AddChild(ed_recordSeedBtn)
	ed_recordSeedNotes := inputs.NewContainer("ed_recordSeedNotes")
	ed_recordSeedNotes.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0.5)))
	ed_recordSeedNotes.SetVisible(false)
	ed_recordSeedNote := inputs.NewLabel("ed_recordSeedNote", "")
	ed_recordSeedNote.Wrap = true
	ed_recordSeedNotes.AddChild(ed_recordSeedNote)
	ed_recordSeed.AddChild(ed_recordSeedNotes)
	recordScopeSection.AddChild(ed_recordSeed)

	// Data
	recordScopeSection.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var RecordScopeSectionNotesDataset = models.Dataset{
	Name:       "seed_notes",
	Target:     "ed_recordSeedNotes",
	SourceFunc: &models.FuncSource{Recv: "RecordScopeSection", Name: "NotesSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "ed_recordSeedNote", Column: "value", Field: "Text"},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (recordScopeSection *RecordScopeSection) bindData() {
	ed_recordSeedNotes, _ := core.FindByID(recordScopeSection, "ed_recordSeedNotes").(*inputs.Container)

	// ed_recordSeedNotes ← RecordScopeSectionNotesDataset
	ed_recordSeedNotes.SetSource(recordScopeSection.NotesSource(), func() (core.Widget, func(data.Row)) {
		ed_recordSeedNote := inputs.NewLabel("ed_recordSeedNote", "")
		ed_recordSeedNote.Wrap = true
		return ed_recordSeedNote, func(r data.Row) {
			databinding.SetWidgetField(ed_recordSeedNote, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
	})
}
