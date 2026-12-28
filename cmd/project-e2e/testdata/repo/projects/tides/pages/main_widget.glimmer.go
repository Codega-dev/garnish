package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays the page out.
func (mainWidget *MainWidget) Build() {
	mainWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	title := inputs.NewLabel("title", "Tides today")
	mainWidget.AddChild(title)
	note := inputs.NewLabel("note", "High water at noon")
	mainWidget.AddChild(note)
	open_button := inputs.NewButton("open-button", "Show the week")
	mainWidget.AddChild(open_button)
}
