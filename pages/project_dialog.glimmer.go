// Edit this file visually:
//
//	GARNISH_OPEN=pages/project_dialog.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (projectDialog *ProjectDialog) Build() {
	projectDialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	project_dialog_title := inputs.NewLabel("project-dialog-title", "Create a New Project")
	projectDialog.AddChild(project_dialog_title)
	project_dialog_stepper := inputs.NewStepper("project-dialog-stepper")
	ProjectStep := inputs.NewContainer("ProjectStep")
	ProjectStep.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	project_dialog_subtitle := inputs.NewLabel("project-dialog-subtitle", "What are you building?")
	ProjectStep.AddChild(project_dialog_subtitle)
	project_dialog_kind := inputs.NewRadioButton("project-dialog-kind", []string{"GUI only", "New GUI and server", "New GUI on existing server"})
	ProjectStep.AddChild(project_dialog_kind)
	project_dialog_desc := inputs.NewLabel("project-dialog-desc", "A standalone desktop app with no backend. Nothing is generated to talk to — design UI that drives its own in-memory state. Best for prototypes, tools, and front-ends that don't own data.")
	project_dialog_desc.Wrap = true
	ProjectStep.AddChild(project_dialog_desc)
	project_dialog_server_url := inputs.NewTextInput("project-dialog-server-url")
	project_dialog_server_url.SetVisible(false)
	project_dialog_server_url.SetLabel("Server URL")
	project_dialog_server_url.SetPlaceholder("https://example.com/query")
	ProjectStep.AddChild(project_dialog_server_url)
	project_dialog_path_row := core.NewBaseWidget("project-dialog-path-row")
	project_dialog_path_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	project_dialog_path := inputs.NewTextInput("project-dialog-path")
	project_dialog_path.SetLabel("Project directory")
	project_dialog_path.SetPlaceholder("/path/to/my-project")
	project_dialog_path.SetStretch(1, 0)
	project_dialog_path_row.AddChild(project_dialog_path)
	project_dialog_browse := inputs.NewButton("project-dialog-browse", "Browse…")
	catalog.ApplyVariant(project_dialog_browse, "Button", "Text")
	project_dialog_path_row.AddChild(project_dialog_browse)
	ProjectStep.AddChild(project_dialog_path_row)
	project_dialog_stepper.AddStep("Project", ProjectStep)
	LayoutStep := inputs.NewContainer("LayoutStep")
	LayoutStep.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	project_dialog_shell_title := inputs.NewLabel("project-dialog-shell-title", "Choose your app layout")
	LayoutStep.AddChild(project_dialog_shell_title)
	project_dialog_shell := inputs.NewRadioButton("project-dialog-shell", []string{"Side rail", "Top tabs", "Hamburger drawer", "Sidebar", "Search header", "Top bar"})
	LayoutStep.AddChild(project_dialog_shell)
	project_dialog_stepper.AddStep("Layout", LayoutStep)
	ThemeStep := inputs.NewContainer("ThemeStep")
	ThemeStep.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	theme_page := NewThemePage()
	ThemeStep.AddChild(theme_page)
	project_dialog_stepper.AddStep("Theme", ThemeStep)
	PluginsStep := inputs.NewContainer("PluginsStep")
	PluginsStep.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	project_dialog_plugins_title := inputs.NewLabel("project-dialog-plugins-title", "Add omni plugins")
	PluginsStep.AddChild(project_dialog_plugins_title)
	project_dialog_plugins_desc := inputs.NewLabel("project-dialog-plugins-desc", "Core plugins from omni/plugins. Each selected plugin gets a page and client wiring in the new project.")
	project_dialog_plugins_desc.Wrap = true
	PluginsStep.AddChild(project_dialog_plugins_desc)
	project_dialog_plugins := inputs.NewCheckbox("project-dialog-plugins", []string{"accounting", "chat", "ci-runner", "ears", "git", "hello-world", "notify", "relay", "search", "wiki"})
	PluginsStep.AddChild(project_dialog_plugins)
	project_dialog_stepper.AddStep("Plugins", PluginsStep)
	projectDialog.AddChild(project_dialog_stepper)
	project_dialog_status := inputs.NewNotificationList("project-dialog-status")
	catalog.ApplyVariant(project_dialog_status, "NotificationList", "Stack")
	project_dialog_status.MaxVisible = 1
	projectDialog.AddChild(project_dialog_status)
	project_dialog_actions := core.NewBaseWidget("project-dialog-actions")
	project_dialog_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	project_dialog_back := inputs.NewButton("project-dialog-back", "")
	catalog.ApplyVariant(project_dialog_back, "Button", "Icon")
	project_dialog_back.SetIconName("arrow_back")
	project_dialog_back.SetTooltip("Back")
	project_dialog_actions.AddChild(project_dialog_back)
	project_dialog_next := inputs.NewButton("project-dialog-next", "Next")
	catalog.ApplyVariant(project_dialog_next, "Button", "Outlined")
	project_dialog_actions.AddChild(project_dialog_next)
	project_dialog_cancel := inputs.NewButton("project-dialog-cancel", "Cancel")
	catalog.ApplyVariant(project_dialog_cancel, "Button", "Text")
	project_dialog_actions.AddChild(project_dialog_cancel)
	project_dialog_create := inputs.NewButton("project-dialog-create", "Create")
	catalog.ApplyVariant(project_dialog_create, "Button", "Filled")
	project_dialog_actions.AddChild(project_dialog_create)
	projectDialog.AddChild(project_dialog_actions)
}
