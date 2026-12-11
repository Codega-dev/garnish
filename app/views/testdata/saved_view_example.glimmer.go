//go:build ignore

package views

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Notes lists the acme_Notes table with a heading and a refresh button.
type Notes struct{}

func (notes *Notes) Build() {
	notes.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	heading := inputs.NewLabel("heading", "Recent notes")
	notes.AddChild(heading)
	list := inputs.NewTree("list")
	notes.AddChild(list)
	reload := inputs.NewButton("reload", "Refresh")
	notes.AddChild(reload)

	// Wires
	reload.SubscribeClicked(func() { notes.refresh() })
}

func (notes *Notes) refresh() {}

const NotesBindings = `{
  "Datasets": [
    {"Name": "notes", "Target": "list", "Table": "acme_Notes", "Columns": ["title", "status"]}
  ],
  "Wires": [
    {"SenderID": "reload", "Signal": "Clicked", "Command": "refresh"}
  ]
}`
