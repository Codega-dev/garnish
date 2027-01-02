//go:build ignore

// Package views holds a page as a plugin serves it.
package views

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Tasks lists tasks.
type Tasks struct{}

// Build lays out this widget's initial child tree.
func (tasks *Tasks) Build() {
	tasks.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tasks_note := inputs.NewLabel("tasks-note", "Reading…")
	tasks_note.Typography = theme.UITextStyleCaption
	tasks_note.Wrap = true
	tasks.AddChild(tasks_note)
	tasks_bar := inputs.NewContainer("tasks-bar")
	catalog.ApplyVariant(tasks_bar, "Container", "Plain")
	tasks_bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	tasks_bar.SetLayoutCrossAlign(core.AlignCenter)
	tasks_bar.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	tasks_done := inputs.NewCheckbox("tasks-done", []string{"Finished ones too"})
	tasks_bar.AddChild(tasks_done)
	tasks_find := inputs.NewTextInput("tasks-find")
	tasks_find.SetPlaceholder("Find")
	tasks_bar.AddChild(tasks_find)
	tasks_new := inputs.NewButton("tasks-new", "New task")
	catalog.ApplyVariant(tasks_new, "Button", "Text")
	tasks_new.SetVisible(false)
	tasks_new.SetIconName("add")
	tasks_bar.AddChild(tasks_new)
	tasks.AddChild(tasks_bar)
	tasks_list := inputs.NewTree("tasks-list")
	tasks_list.SuppressHeader = true
	tasks_list.HideRoot = true
	tasks_list.OverflowY = inputs.OverflowAuto
	tasks_list.SetStretch(1, 0)
	tasks_list.SetFixedSize(0, theme.Active().Tokens.Space(60))
	tasks.AddChild(tasks_list)

	// Wires
	tasks_done.SubscribeChanged(func(_ []int) { tasks.refresh() })
	tasks_find.SubscribeSubmitted(func() { tasks.refresh() })
	tasks_new.SubscribeClicked(func() { tasks.add() })
	tasks_list.SubscribeRowClicked(func(v inputs.RowActivated) { tasks.open(v) })
}

func (tasks *Tasks) refresh()                   {}
func (tasks *Tasks) add()                       {}
func (tasks *Tasks) open(_ inputs.RowActivated) {}

// TasksBindings is the data half.
const TasksBindings = `{
  "Title": "Tasks",
  "Lists": [
    {"Target": "tasks-list", "Handler": "tasks.list", "Args": [
      {"Name": "done", "Widget": "tasks-done", "Output": "checked"},
      {"Name": "find", "Widget": "tasks-find", "Output": "value"},
      {"Name": "project", "Param": "project"},
      {"Name": "form", "Value": "rows"}
    ]}
  ],
  "Records": [
    {"Target": "tasks-note", "List": "tasks-list", "Fields": [
      {"Target": "tasks-note", "Column": "note"}
    ]},
    {"Target": "tasks-bar", "List": "tasks-list", "Fields": [
      {"Target": "tasks-new", "Column": "may_add", "Property": "Visible"}
    ]}
  ],
  "Wires": [
    {"SenderID": "tasks-done", "Signal": "Changed", "Command": "refresh"},
    {"SenderID": "tasks-find", "Signal": "Submitted", "Command": "refresh"},
    {"SenderID": "tasks-new", "Signal": "Clicked", "Command": "tasks.add", "Args": [{"Name": "title", "Value": "Untitled"}]},
    {"SenderID": "tasks-list", "Signal": "RowClicked", "Command": "open", "Args": [{"Name": "href", "Column": "href"}, {"Name": "key", "FromKey": true}]}
  ]
}`
