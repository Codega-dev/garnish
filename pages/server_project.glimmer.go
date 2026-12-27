// Edit this file visually:
//
//	GARNISH_OPEN=pages/server_project.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (serverProject *ServerProject) Build() {
	serverProject.SetLayout(layout.NewVerticalLayout(0))
	server_open_dialog := dialogs.NewDialog("server-open-dialog")
	server_open_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_open_dialog.Title = "Open project"
	server_open_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	server_open_dialog.FullWidth = true
	server_open_version := inputs.NewComboBox("server-open-version", []string{})
	server_open_version.SetLabel("Version")
	server_open_version.SortOptions = false
	server_open_version.SetStretch(1, 0)
	server_open_dialog.AddChild(server_open_version)
	server_open_list := inputs.NewTree("server-open-list")
	server_open_list.SuppressHierarchy = true
	server_open_list.SuppressHeader = true
	server_open_list.HideRoot = true
	server_open_list.OverflowY = inputs.OverflowAuto
	server_open_list.MinimalChrome = true
	server_open_list.SetStretch(1, 0)
	server_open_list.SetFixedSize(0, theme.Active().Tokens.Space(70))
	server_open_dialog.AddChild(server_open_list)
	server_open_note := inputs.NewLabel("server-open-note", "")
	server_open_note.Wrap = true
	server_open_dialog.AddChild(server_open_note)
	server_open_actions := inputs.NewContainer("server-open-actions")
	catalog.ApplyVariant(server_open_actions, "Container", "Plain")
	server_open_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_open_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	server_open_new := inputs.NewButton("server-open-new", "New project…")
	catalog.ApplyVariant(server_open_new, "Button", "Text")
	server_open_actions.AddChild(server_open_new)
	server_open_spacer := inputs.NewSpacer("server-open-spacer")
	server_open_actions.AddChild(server_open_spacer)
	server_open_cancel := inputs.NewButton("server-open-cancel", "Cancel")
	catalog.ApplyVariant(server_open_cancel, "Button", "Text")
	server_open_actions.AddChild(server_open_cancel)
	server_open_ok := inputs.NewButton("server-open-ok", "Open")
	catalog.ApplyVariant(server_open_ok, "Button", "Filled")
	server_open_actions.AddChild(server_open_ok)
	server_open_dialog.AddChild(server_open_actions)
	serverProject.AddChild(server_open_dialog)
	server_files_dialog := dialogs.NewDialog("server-files-dialog")
	server_files_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_files_dialog.Title = "Files"
	server_files_dialog.MaxWidthVariant = dialogs.DialogMaxWidthLG
	server_files_dialog.FullWidth = true
	server_files_row := inputs.NewContainer("server-files-row")
	catalog.ApplyVariant(server_files_row, "Container", "Plain")
	server_files_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	server_files_row.SetStretch(1, 0)
	server_files_list := inputs.NewTree("server-files-list")
	server_files_list.SuppressHierarchy = true
	server_files_list.SuppressHeader = true
	server_files_list.HideRoot = true
	server_files_list.OverflowY = inputs.OverflowAuto
	server_files_list.MinimalChrome = true
	server_files_list.CellTruncate = inputs.TruncateEllipsis
	server_files_list.SetFixedSize(theme.Active().Tokens.Space(80), theme.Active().Tokens.Space(110))
	server_files_row.AddChild(server_files_list)
	server_files_side := inputs.NewContainer("server-files-side")
	catalog.ApplyVariant(server_files_side, "Container", "Plain")
	server_files_side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_files_side.SetStretch(1, 0)
	server_files_note := inputs.NewLabel("server-files-note", "")
	server_files_note.Wrap = true
	server_files_side.AddChild(server_files_note)
	server_files_view := inputs.NewComboBox("server-files-view", []string{"What they changed", "What you changed", "Their version", "Your version"})
	server_files_view.SetVisible(false)
	server_files_view.SetLabel("Show")
	server_files_view.SetStretch(1, 0)
	server_files_side.AddChild(server_files_view)
	server_files_text := editors.NewEditor("server-files-text", nil)
	server_files_text.SetVisible(false)
	server_files_text.SetEditable(false)
	server_files_text.SetStretch(1, 0)
	server_files_text.SetFixedSize(0, theme.Active().Tokens.Space(75))
	server_files_side.AddChild(server_files_text)
	server_files_row.AddChild(server_files_side)
	server_files_dialog.AddChild(server_files_row)
	server_files_actions := inputs.NewContainer("server-files-actions")
	catalog.ApplyVariant(server_files_actions, "Container", "Plain")
	server_files_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_files_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	server_files_close := inputs.NewButton("server-files-close", "Close")
	catalog.ApplyVariant(server_files_close, "Button", "Text")
	server_files_actions.AddChild(server_files_close)
	server_files_spacer := inputs.NewSpacer("server-files-spacer")
	server_files_actions.AddChild(server_files_spacer)
	server_files_theirs := inputs.NewButton("server-files-theirs", "Use theirs")
	catalog.ApplyVariant(server_files_theirs, "Button", "Outlined")
	server_files_theirs.SetVisible(false)
	server_files_actions.AddChild(server_files_theirs)
	server_files_mine := inputs.NewButton("server-files-mine", "Keep mine")
	catalog.ApplyVariant(server_files_mine, "Button", "Outlined")
	server_files_mine.SetVisible(false)
	server_files_actions.AddChild(server_files_mine)
	server_files_dialog.AddChild(server_files_actions)
	serverProject.AddChild(server_files_dialog)
	server_ask_dialog := dialogs.NewDialog("server-ask-dialog")
	server_ask_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_ask_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	server_ask_dialog.FullWidth = true
	server_ask_body := inputs.NewLabel("server-ask-body", "")
	server_ask_body.Wrap = true
	server_ask_dialog.AddChild(server_ask_body)
	server_ask_text := inputs.NewTextInput("server-ask-text")
	server_ask_text.SetVisible(false)
	server_ask_text.SetStretch(1, 0)
	server_ask_dialog.AddChild(server_ask_text)
	server_ask_error := inputs.NewLabel("server-ask-error", "")
	server_ask_error.SetVisible(false)
	server_ask_error.TextColor = theme.ColorValue{Token: "Error"}
	server_ask_error.Wrap = true
	server_ask_dialog.AddChild(server_ask_error)
	server_ask_actions := inputs.NewContainer("server-ask-actions")
	catalog.ApplyVariant(server_ask_actions, "Container", "Plain")
	server_ask_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	server_ask_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	server_ask_spacer := inputs.NewSpacer("server-ask-spacer")
	server_ask_actions.AddChild(server_ask_spacer)
	server_ask_cancel := inputs.NewButton("server-ask-cancel", "Cancel")
	catalog.ApplyVariant(server_ask_cancel, "Button", "Text")
	server_ask_actions.AddChild(server_ask_cancel)
	server_ask_ok := inputs.NewButton("server-ask-ok", "OK")
	catalog.ApplyVariant(server_ask_ok, "Button", "Filled")
	server_ask_actions.AddChild(server_ask_ok)
	server_ask_dialog.AddChild(server_ask_actions)
	serverProject.AddChild(server_ask_dialog)

	// Wires
	server_open_version.SubscribeChanged(func(_ inputs.ComboChangeEvent) { serverProject.versionPicked() })
	server_open_list.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { serverProject.showOpen() })
	server_open_list.SubscribeActivated(func(_ inputs.RowActivated) { serverProject.openPicked() })
	server_open_new.SubscribeClicked(func() { serverProject.newProject() })
	server_open_dialog.SubscribeDismissed(func() { serverProject.stopWork() })
	server_open_cancel.SubscribeClicked(func() { serverProject.closeOpen() })
	server_open_ok.SubscribeClicked(func() { serverProject.openPicked() })
	server_files_list.SubscribeSelectionChanged(func(_ *inputs.TreeNode) { serverProject.filePicked() })
	server_files_view.SubscribeChanged(func(_ inputs.ComboChangeEvent) { serverProject.showVersions() })
	server_files_close.SubscribeClicked(func() { serverProject.closeFiles() })
	server_files_theirs.SubscribeClicked(func() { serverProject.settle(false) })
	server_files_mine.SubscribeClicked(func() { serverProject.settle(true) })
	server_ask_text.SubscribeSubmitted(func() { serverProject.answer() })
	server_ask_cancel.SubscribeClicked(func() { serverProject.closeAsk() })
	server_ask_ok.SubscribeClicked(func() { serverProject.answer() })
}
