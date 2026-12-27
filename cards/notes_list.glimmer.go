// Edit this file visually:
//
//	GARNISH_OPEN=cards/notes_list.glimmer.go go run ./cmd/garnish
package cards

import (
	"strconv"
	"strings"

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
func (notesList *NotesList) Build() {
	notesList.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	notesList.SetStretch(1, 1)
	notesList.SetMinSize(theme.Active().Tokens.Space(12), theme.Active().Tokens.Space(12))
	design_notes_caption := inputs.NewLabel("design-notes-caption", "")
	design_notes_caption.SetVisible(false)
	design_notes_caption.Typography = theme.UITextStyleCaption
	notesList.AddChild(design_notes_caption)
	design_notes_rows := inputs.NewContainer("design-notes-rows")
	catalog.ApplyVariant(design_notes_rows, "Container", "Plain")
	design_notes_rows.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	design_notes_rows.SetVisible(false)
	design_notes_rows.SetStretch(1, 1)
	design_notes_row := inputs.NewCard("design-notes-row")
	catalog.ApplyVariant(design_notes_row, "Card", "Outlined")
	design_notes_row.Selectable = true
	design_notes_row_mark := inputs.NewLabel("design-notes-row-mark", "")
	design_notes_row_mark.Typography = theme.UITextStyleCaption
	design_notes_row.AddChild(design_notes_row_mark)
	design_notes_row_text := inputs.NewLabel("design-notes-row-text", "No text yet")
	design_notes_row_text.Wrap = true
	design_notes_row.AddChild(design_notes_row_text)
	design_notes_row_where := inputs.NewLabel("design-notes-row-where", "")
	design_notes_row_where.Typography = theme.UITextStyleCaption
	design_notes_row.AddChild(design_notes_row_where)
	design_notes_rows.AddChild(design_notes_row)
	notesList.AddChild(design_notes_rows)
	design_notes_empty := inputs.NewLabel("design-notes-empty", "No open notes. Draw on a board to add one.")
	design_notes_empty.Wrap = true
	notesList.AddChild(design_notes_empty)

	notesList.bindData()
}

// bindData wires the rows host to the note source. The row template builds
// one clickable card per note: the mark number, the note's text (or "No
// text yet" in the caption style) and Where beneath it; activating the row
// publishes the note.
func (notesList *NotesList) bindData() {
	design_notes_rows, _ := core.FindByID(notesList, "design-notes-rows").(*inputs.Container)
	if design_notes_rows == nil {
		return
	}
	design_notes_rows.SetSource(notesList.rowsSource(), func() (core.Widget, func(data.Row)) {
		design_notes_row := inputs.NewCard("design-notes-row")
		catalog.ApplyVariant(design_notes_row, "Card", "Outlined")
		design_notes_row.Selectable = true
		design_notes_row_mark := inputs.NewLabel("design-notes-row-mark", "")
		design_notes_row_mark.Typography = theme.UITextStyleCaption
		design_notes_row.AddChild(design_notes_row_mark)
		design_notes_row_text := inputs.NewLabel("design-notes-row-text", "")
		design_notes_row_text.Wrap = true
		design_notes_row.AddChild(design_notes_row_text)
		design_notes_row_where := inputs.NewLabel("design-notes-row-where", "")
		design_notes_row_where.Typography = theme.UITextStyleCaption
		design_notes_row.AddChild(design_notes_row_where)
		var note NoteRow
		design_notes_row.SubscribeClicked(func() { notesList.activated.Publish(note) })
		return design_notes_row, func(r data.Row) {
			note = noteFromRecord(r)
			design_notes_row_mark.SetText(strconv.Itoa(note.Mark))
			if noteIsEmptyText(note.Text) {
				design_notes_row_text.SetText("No text yet")
				design_notes_row_text.Typography = theme.UITextStyleCaption
			} else {
				design_notes_row_text.SetText(note.Text)
				design_notes_row_text.Typography = theme.UITextStyleInherit
			}
			where := strings.TrimSpace(note.Where)
			design_notes_row_where.SetText(where)
			design_notes_row_where.Base().SetVisible(where != "")
		}
	})
}
