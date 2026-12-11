package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (boardMovesPanel *BoardMovesPanel) Build() {
	boardMovesPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	MovesPrompt := inputs.NewLabel("MovesPrompt", "What does a drop do?")
	MovesPrompt.Typography = theme.UITextStyleTitle
	boardMovesPanel.AddChild(MovesPrompt)
	BoardMoves := inputs.NewComboBox("BoardMoves", []string{"Local only", "Save to table", "Call page method", "No moves"})
	BoardMoves.SetLabel("Move persistence")
	boardMovesPanel.AddChild(BoardMoves)
	BoardMoveMethod := inputs.NewComboBox("BoardMoveMethod", []string{})
	BoardMoveMethod.SetVisible(false)
	BoardMoveMethod.SetLabel("Page method")
	BoardMoveMethod.SetPlaceholder("Select a method")
	boardMovesPanel.AddChild(BoardMoveMethod)
	MovesNote := inputs.NewLabel("MovesNote", "")
	MovesNote.Typography = theme.UITextStyleCaption
	MovesNote.Wrap = true
	boardMovesPanel.AddChild(MovesNote)
}
