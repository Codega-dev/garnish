package chatpanel

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tabbed *Tabbed) Build() {
	tabbed.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tabbed.SetStretch(1, 1)
	tabbed.SetMinSize(theme.Active().Tokens.Space(60), theme.Active().Tokens.Space(60))
	_tabs := inputs.NewChatTabs(tabbed.ID() + ".tabs")
	_tabs.SetStretch(1, 1)
	tabbed.AddChild(_tabs)
	_rename := dialogs.NewDialog(tabbed.ID() + ".rename")
	_rename.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	_rename.Title = "Rename chat"
	_rename.MaxWidthVariant = dialogs.DialogMaxWidthSM
	_rename_input := inputs.NewTextInput(tabbed.ID() + ".rename.input")
	_rename.AddChild(_rename_input)
	_rename_actions := inputs.NewContainer(tabbed.ID() + ".rename.actions")
	_rename_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	_rename_actions.SetLayoutCrossAlign(core.AlignEnd)
	_rename_spacer := inputs.NewSpacer(tabbed.ID() + ".rename.spacer")
	_rename_actions.AddChild(_rename_spacer)
	_rename_cancel := inputs.NewButton(tabbed.ID()+".rename.cancel", "Cancel")
	catalog.ApplyVariant(_rename_cancel, "Button", "Text")
	_rename_actions.AddChild(_rename_cancel)
	_rename_rename := inputs.NewButton(tabbed.ID()+".rename.rename", "Rename")
	catalog.ApplyVariant(_rename_rename, "Button", "Filled")
	_rename_actions.AddChild(_rename_rename)
	_rename.AddChild(_rename_actions)
	tabbed.AddChild(_rename)
	_archive := dialogs.NewDialog(tabbed.ID() + ".archive")
	_archive.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	_archive.Title = "Archive this chat?"
	_archive.MaxWidthVariant = dialogs.DialogMaxWidthSM
	_archive_body := inputs.NewLabel(tabbed.ID()+".archive.body", "It leaves your list. Its messages are kept.")
	_archive_body.Wrap = true
	_archive.AddChild(_archive_body)
	_archive_actions := inputs.NewContainer(tabbed.ID() + ".archive.actions")
	_archive_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	_archive_actions.SetLayoutCrossAlign(core.AlignEnd)
	_archive_spacer := inputs.NewSpacer(tabbed.ID() + ".archive.spacer")
	_archive_actions.AddChild(_archive_spacer)
	_archive_cancel := inputs.NewButton(tabbed.ID()+".archive.cancel", "Cancel")
	catalog.ApplyVariant(_archive_cancel, "Button", "Text")
	_archive_actions.AddChild(_archive_cancel)
	_archive_archive := inputs.NewButton(tabbed.ID()+".archive.archive", "Archive")
	catalog.ApplyVariant(_archive_archive, "Button", "Filled")
	_archive_actions.AddChild(_archive_archive)
	_archive.AddChild(_archive_actions)
	tabbed.AddChild(_archive)

	// Wires
	_tabs.SubscribeNewSession(func(v *inputs.Chat) { tabbed.onNewSession(v) })
	_tabs.SubscribeSessionClosed(func(v inputs.ChatTabsClosed) { tabbed.onSessionClosed(v) })
	_tabs.SubscribeActiveChanged(func(v *inputs.Chat) { tabbed.onActiveChanged(v) })
	_tabs.SubscribeRenameRequested(func(v *inputs.Chat) { tabbed.AskTitle(v) })
	_rename_cancel.SubscribeClicked(func() { tabbed.renameCancel() })
	_rename_rename.SubscribeClicked(func() { tabbed.renameSubmit() })
	_rename_input.SubscribeSubmitted(func() { tabbed.renameSubmit() })
	_archive_cancel.SubscribeClicked(func() { tabbed.archiveCancel() })
	_archive_archive.SubscribeClicked(func() { tabbed.archiveConfirm() })
}
