package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays the page out.
func (mainWidget *MainWidget) Build() {
	mainWidget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	title := inputs.NewLabel("title", "Free berths")
	mainWidget.AddChild(title)
	note := inputs.NewLabel("note", "Two at the pier")
	mainWidget.AddChild(note)
	open_button := inputs.NewButton("open-button", "Take one")
	mainWidget.AddChild(open_button)
}
