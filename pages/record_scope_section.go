package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// RecordScopeSection is the inspector's "Record" section for a container: the
// table it binds to, the master whose selection supplies the row, the trigger
// that reads it, and the naming convention's seed action and standing notes.
// Every control is declared once in Build(); buildRecordSection fills the
// ones the document calls for and shows them. The seed notes stamp through
// ed_recordSeedNotes, one row per note text.
type RecordScopeSection struct {
	*core.BaseWidget
	notes    *data.Strings
	noteRows *data.StringsRows
}

// NewRecordScopeSection builds the section with every alternative declared;
// the conditional controls start hidden.
func NewRecordScopeSection() *RecordScopeSection {
	s := &RecordScopeSection{BaseWidget: core.NewBaseWidget("ed_recordSection")}
	s.notes = data.NewStrings()
	s.noteRows = data.NewStringsRows(s.notes)
	s.Build()
	return s
}

// NotesSource serves the seed notes: one row per note text, under "value".
func (s *RecordScopeSection) NotesSource() data.PagedSource[data.Row] {
	return s.noteRows
}
