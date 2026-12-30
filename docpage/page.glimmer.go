// Edit this file visually:
//
//	GARNISH_OPEN=docpage/page.glimmer.go go run ./cmd/garnish
package docpage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (page *Page) Build() {
	page.SetLayout(layout.NewVerticalLayout(0))
	page.SetStretch(1, 1)
	files_page_outer := inputs.NewSplitter("files-page-outer", inputs.SplitterVertical)
	files_page_outer.Ratio = 0.25
	files_page_outer.SetStretch(1, 1)
	files_explorer_slot := core.NewBaseWidget("files-explorer-slot")
	files_explorer_slot.SetLayout(layout.NewVerticalLayout(0))
	files_explorer_slot.SetStretch(0, 1)
	files_explorer_bar := inputs.NewContainer("files-explorer-bar")
	catalog.ApplyVariant(files_explorer_bar, "Container", "Plain")
	files_explorer_bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	files_explorer_bar.SetLayoutCrossAlign(core.AlignCenter)
	files_explorer_bar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.GapUnitTight), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	files_explorer_title := inputs.NewLabel("files-explorer-title", "Files")
	files_explorer_title.SetStretch(1, 0)
	files_explorer_bar.AddChild(files_explorer_title)
	files_explorer_new_file := inputs.NewButton("files-explorer-new-file", "")
	catalog.ApplyVariant(files_explorer_new_file, "Button", "Icon")
	files_explorer_new_file.SetVisible(false)
	files_explorer_new_file.SetIconName("add")
	files_explorer_new_file.SetSize(theme.ButtonSizeSmall)
	files_explorer_new_file.SetTooltip("New file")
	files_explorer_new_file.SetFixedSize(theme.Active().Tokens.Space(6), theme.Active().Tokens.Space(6))
	files_explorer_bar.AddChild(files_explorer_new_file)
	files_explorer_new_slides := inputs.NewButton("files-explorer-new-slides", "")
	catalog.ApplyVariant(files_explorer_new_slides, "Button", "Icon")
	files_explorer_new_slides.SetVisible(false)
	files_explorer_new_slides.SetIconName("slideshow")
	files_explorer_new_slides.SetSize(theme.ButtonSizeSmall)
	files_explorer_new_slides.SetTooltip("New presentation")
	files_explorer_new_slides.SetFixedSize(theme.Active().Tokens.Space(6), theme.Active().Tokens.Space(6))
	files_explorer_bar.AddChild(files_explorer_new_slides)
	files_explorer_new_folder := inputs.NewButton("files-explorer-new-folder", "")
	catalog.ApplyVariant(files_explorer_new_folder, "Button", "Icon")
	files_explorer_new_folder.SetVisible(false)
	files_explorer_new_folder.SetIconName("create_new_folder")
	files_explorer_new_folder.SetSize(theme.ButtonSizeSmall)
	files_explorer_new_folder.SetTooltip("New folder")
	files_explorer_new_folder.SetFixedSize(theme.Active().Tokens.Space(6), theme.Active().Tokens.Space(6))
	files_explorer_bar.AddChild(files_explorer_new_folder)
	files_explorer_close := inputs.NewButton("files-explorer-close", "")
	catalog.ApplyVariant(files_explorer_close, "Button", "Icon")
	files_explorer_close.SetVisible(false)
	files_explorer_close.SetIconName("close")
	files_explorer_close.SetTooltip("Close the list")
	files_explorer_bar.AddChild(files_explorer_close)
	files_explorer_slot.AddChild(files_explorer_bar)
	files_explorer_header := inputs.NewContainer("files-explorer-header")
	catalog.ApplyVariant(files_explorer_header, "Container", "Plain")
	files_explorer_header.SetLayout(layout.NewVerticalLayout(0))
	files_explorer_header.SetVisible(false)
	files_explorer_slot.AddChild(files_explorer_header)
	files_page_explorer := files.NewFileExplorer("files-page-explorer")
	files_page_explorer.Resizable = false
	files_page_explorer.HideToolbar = true
	files_page_explorer.SetStretch(1, 1)
	files_explorer_slot.AddChild(files_page_explorer)
	files_page_outer.AddChild(files_explorer_slot)
	files_editors_slot := core.NewBaseWidget("files-editors-slot")
	files_editors_slot.SetLayout(layout.NewVerticalLayout(0))
	files_editors_slot.SetStretch(4, 0)
	docpage_header := inputs.NewContainer("docpage-header")
	catalog.ApplyVariant(docpage_header, "Container", "Plain")
	docpage_header.SetLayout(layout.NewVerticalLayout(0))
	docpage_header.SetVisible(false)
	files_editors_slot.AddChild(docpage_header)
	files_editors_title := inputs.NewLabel("files-editors-title", "Double-click a file in the explorer to open it")
	files_editors_title.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	files_editors_slot.AddChild(files_editors_title)
	file_browser_alert := inputs.NewNotificationList("file-browser-alert")
	catalog.ApplyVariant(file_browser_alert, "NotificationList", "Stack")
	file_browser_alert.MaxVisible = 1
	files_editors_slot.AddChild(file_browser_alert)
	files_editors_tabs := inputs.NewTabView("files-editors-tabs")
	files_editors_tabs.Closable = true
	files_editors_slot.AddChild(files_editors_tabs)
	files_page_outer.AddChild(files_editors_slot)
	page.AddChild(files_page_outer)
	editor_close_confirm := dialogs.NewDialog("editor-close-confirm")
	editor_close_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_close_confirm.Title = "Close without saving?"
	editor_close_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	editor_close_confirm_body := inputs.NewLabel("editor-close-confirm-body", "")
	editor_close_confirm_body.Wrap = true
	editor_close_confirm.AddChild(editor_close_confirm_body)
	editor_close_actions := inputs.NewContainer("editor-close-actions")
	editor_close_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_close_actions.SetLayoutCrossAlign(core.AlignEnd)
	editor_close_spacer := inputs.NewSpacer("editor-close-spacer")
	editor_close_actions.AddChild(editor_close_spacer)
	editor_close_cancel := inputs.NewButton("editor-close-cancel", "Cancel")
	catalog.ApplyVariant(editor_close_cancel, "Button", "Text")
	editor_close_actions.AddChild(editor_close_cancel)
	editor_close_discard := inputs.NewButton("editor-close-discard", "Discard")
	catalog.ApplyVariant(editor_close_discard, "Button", "Text")
	editor_close_actions.AddChild(editor_close_discard)
	editor_close_save := inputs.NewButton("editor-close-save", "Save")
	catalog.ApplyVariant(editor_close_save, "Button", "Filled")
	editor_close_actions.AddChild(editor_close_save)
	editor_close_confirm.AddChild(editor_close_actions)
	page.AddChild(editor_close_confirm)

	// Wires
	files_explorer_new_file.SubscribeClicked(func() { page.promptNewFile() })
	files_explorer_new_slides.SubscribeClicked(func() { page.newSlides() })
	files_explorer_new_folder.SubscribeClicked(func() { page.promptNewFolder() })
	files_explorer_close.SubscribeClicked(func() { page.showDocument() })
	files_editors_tabs.SubscribeTabChanged(func(_ int) { page.tabChanged() })
	editor_close_cancel.SubscribeClicked(func() { page.editorCloseCancel() })
	editor_close_discard.SubscribeClicked(func() { page.editorCloseDiscard() })
	editor_close_save.SubscribeClicked(func() { page.editorCloseSave() })
}
