// Edit this file visually:
//
//	GARNISH_OPEN=pages/new_page_dialog.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (newPageDialog *NewPageDialog) Build() {
	newPageDialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	new_page_title := inputs.NewLabel("new-page-title", "New page")
	new_page_title.Typography = theme.UITextStyleTitle
	newPageDialog.AddChild(new_page_title)
	new_page_name := inputs.NewTextInput("new-page-name")
	new_page_name.SetLabel("File name")
	new_page_name.SetPlaceholder("untitled")
	newPageDialog.AddChild(new_page_name)
	new_page_chat := inputs.NewChat("new-page-chat")
	new_page_chat.SetPlaceholder("Describe what the page should do — ask me if anything's unclear…")
	newPageDialog.AddChild(new_page_chat)
	new_page_search := inputs.NewTextInput("new-page-search")
	new_page_search.SetLabel("Start from")
	new_page_search.SetPlaceholder("Describe the page you want…")
	newPageDialog.AddChild(new_page_search)
	new_page_grid := inputs.NewContainer("new-page-grid")
	catalog.ApplyVariant(new_page_grid, "Container", "Plain")
	new_page_grid.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitLoose), theme.Active().Tokens.Space(theme.GapUnitLoose)))
	new_page_grid.OverflowY = inputs.OverflowAuto
	new_page_grid.SetStretch(1, 1)
	newPageDialog.AddChild(new_page_grid)
	new_page_empty := inputs.NewLabel("new-page-empty", "Nothing matches that. Try different words, or clear the box to start from Blank.")
	new_page_empty.SetVisible(false)
	new_page_empty.Wrap = true
	newPageDialog.AddChild(new_page_empty)
	new_page_gen_row := inputs.NewContainer("new-page-gen-row")
	catalog.ApplyVariant(new_page_gen_row, "Container", "Plain")
	new_page_gen_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	new_page_scope := inputs.NewComboBox("new-page-scope", []string{"general", "page", "widget", "theme", "schema", "plugin"})
	new_page_gen_row.AddChild(new_page_scope)
	new_page_skill := inputs.NewComboBox("new-page-skill", []string{"build", "refine", "compose"})
	new_page_gen_row.AddChild(new_page_skill)
	newPageDialog.AddChild(new_page_gen_row)
	new_page_status := inputs.NewNotificationList("new-page-status")
	catalog.ApplyVariant(new_page_status, "NotificationList", "Stack")
	new_page_status.MaxVisible = 1
	newPageDialog.AddChild(new_page_status)
	new_page_actions := inputs.NewContainer("new-page-actions")
	catalog.ApplyVariant(new_page_actions, "Container", "Plain")
	new_page_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	new_page_cancel := inputs.NewButton("new-page-cancel", "Cancel")
	catalog.ApplyVariant(new_page_cancel, "Button", "Text")
	new_page_actions.AddChild(new_page_cancel)
	new_page_spacer := inputs.NewSpacer("new-page-spacer")
	new_page_actions.AddChild(new_page_spacer)
	new_page_use_thread := inputs.NewButton("new-page-use-thread", "Use thread as brief")
	catalog.ApplyVariant(new_page_use_thread, "Button", "Text")
	new_page_actions.AddChild(new_page_use_thread)
	new_page_generate := inputs.NewButton("new-page-generate", "Generate with AI")
	catalog.ApplyVariant(new_page_generate, "Button", "Text")
	new_page_actions.AddChild(new_page_generate)
	new_page_connect := inputs.NewButton("new-page-connect", "Create + connect data…")
	catalog.ApplyVariant(new_page_connect, "Button", "Outlined")
	new_page_connect.SetVisible(false)
	new_page_actions.AddChild(new_page_connect)
	new_page_create := inputs.NewButton("new-page-create", "Create")
	catalog.ApplyVariant(new_page_create, "Button", "Filled")
	new_page_actions.AddChild(new_page_create)
	newPageDialog.AddChild(new_page_actions)
}
