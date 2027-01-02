// Edit this file visually:
//
//	GARNISH_OPEN=pages/designer.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"

	"example.com/garnish/cards"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (designer *Designer) Build() {
	designer.SetLayout(layout.NewVerticalLayout(0))
	designer.SetStretch(1, 1)
	Alert2 := inputs.NewNotificationList("Alert2")
	catalog.ApplyVariant(Alert2, "NotificationList", "Stack")
	Alert2.MaxVisible = 1
	designer.AddChild(Alert2)
	Alert1 := inputs.NewNotificationList("Alert1")
	catalog.ApplyVariant(Alert1, "NotificationList", "Stack")
	Alert1.MaxVisible = 1
	designer.AddChild(Alert1)
	canvas_page_outer := inputs.NewSplitter("canvas-page-outer", inputs.SplitterVertical)
	canvas_page_outer.Ratio = 0.18
	canvas_page_outer.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(1), Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(1), Bottom: theme.Active().Tokens.Space(1)}})
	canvas_page_outer.SetStretch(1, 1)
	explorer_slot := core.NewBaseWidget("explorer-slot")
	explorer_slot.SetLayout(layout.NewVerticalLayout(0))
	explorer_slot.SetStretch(0, 1)
	designer_left_tabs := inputs.NewTabView("designer-left-tabs")
	designer_left_files := core.NewBaseWidget("designer-left-files")
	designer_left_files.SetLayout(layout.NewVerticalLayout(0))
	designer_left_files.SetStretch(1, 1)
	file_explorer := files.NewFileExplorer("file-explorer")
	file_explorer.Resizable = false
	file_explorer.SetStretch(1, 1)
	designer_left_files.AddChild(file_explorer)
	designer_left_tabs.AddTab("Files", designer_left_files)
	designer_left_designs := core.NewBaseWidget("designer-left-designs")
	designer_left_designs.SetLayout(layout.NewVerticalLayout(0))
	designer_left_designs.SetStretch(1, 1)
	// Wires: a design row activation opens its design tab; a New design
	// request shows the strip's New design tab.
	designs_list := cards.NewDesignsList()
	designer_left_designs.AddChild(designs_list)
	designer_left_tabs.AddTab("Designs", designer_left_designs)
	explorer_slot.AddChild(designer_left_tabs)
	canvas_page_outer.AddChild(explorer_slot)
	canvas_page_center := inputs.NewSplitter("canvas-page-center", inputs.SplitterVertical)
	canvas_page_center.Ratio = 0.6
	canvas_page_center.SetStretch(1, 1)
	canvas_slot := core.NewBaseWidget("canvas-slot")
	canvas_slot.SetLayout(layout.NewVerticalLayout(0))
	designer_canvas_tabs := inputs.NewTabView("designer-canvas-tabs")
	designer_canvas_tabs.Closable = true
	canvas_slot.AddChild(designer_canvas_tabs)
	designer_placeholder := inputs.NewLabel("designer-placeholder", "Open a .glimmer.go file to start editing")
	designer_placeholder.SetVisible(false)
	canvas_slot.AddChild(designer_placeholder)
	designer_send := inputs.NewContainer("designer-send")
	designer_send.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	designer_send.SetVisible(false)
	designer_tools := inputs.NewButtonGroup("designer-tools", theme.ButtonOutlined)
	catalog.ApplyVariant(designer_tools, "ButtonGroup", "Segmented")
	designer_tools.AllowNone = true
	designer_tools_btn_0 := inputs.NewButton("designer_tools_btn_0", "")
	designer_tools_btn_0.SetIconName("draw")
	designer_tools_btn_0.SetTooltip("Pen")
	designer_tools.AddChild(designer_tools_btn_0)
	designer_tools_btn_1 := inputs.NewButton("designer_tools_btn_1", "")
	designer_tools_btn_1.SetIconName("arrow_outward")
	designer_tools_btn_1.SetTooltip("Arrow")
	designer_tools.AddChild(designer_tools_btn_1)
	designer_tools_btn_2 := inputs.NewButton("designer_tools_btn_2", "")
	designer_tools_btn_2.SetIconName("check_box_outline_blank")
	designer_tools_btn_2.SetTooltip("Box")
	designer_tools.AddChild(designer_tools_btn_2)
	designer_tools_btn_3 := inputs.NewButton("designer_tools_btn_3", "")
	designer_tools_btn_3.SetIconName("backspace")
	designer_tools_btn_3.SetTooltip("Erase")
	designer_tools.AddChild(designer_tools_btn_3)
	designer_send.AddChild(designer_tools)
	designer_send_text := inputs.NewTextInput("designer-send-text")
	designer_send_text.SetPlaceholder("What should change?")
	designer_send_text.SetStretch(1, 0)
	designer_send.AddChild(designer_send_text)
	designer_send_btn := inputs.NewButton("designer-send-btn", "Send for a round")
	catalog.ApplyVariant(designer_send_btn, "Button", "Filled")
	designer_send.AddChild(designer_send_btn)
	canvas_slot.AddChild(designer_send)
	designer_link := inputs.NewContainer("designer-link")
	designer_link.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	designer_link.SetVisible(false)
	designer_parts_choice := inputs.NewComboBox("designer-parts-choice", []string{})
	designer_parts_choice.SetVisible(false)
	designer_link.AddChild(designer_parts_choice)
	designer_link_text := inputs.NewLabel("designer-link-text", "")
	designer_link_text.Truncate = inputs.TruncateEllipsis
	designer_link_text.SetStretch(1, 0)
	designer_link.AddChild(designer_link_text)
	designer_link_undo := inputs.NewButton("designer-link-undo", "Undo round")
	designer_link_undo.SetVisible(false)
	designer_link.AddChild(designer_link_undo)
	designer_link_reopen := inputs.NewButton("designer-link-reopen", "Edit again")
	designer_link_reopen.SetVisible(false)
	designer_link.AddChild(designer_link_reopen)
	designer_link_action := inputs.NewButton("designer-link-action", "")
	designer_link.AddChild(designer_link_action)
	canvas_slot.AddChild(designer_link)
	canvas_page_center.AddChild(canvas_slot)
	canvas_page_side_tabs := inputs.NewTabView("canvas-page-side-tabs")
	inspector_slot := core.NewBaseWidget("inspector-slot")
	inspector_slot.SetLayout(layout.NewVerticalLayout(0))
	inspector := cards.NewInspector()
	inspector_slot.AddChild(inspector)
	canvas_page_side_tabs.AddTab("Inspector", inspector_slot)
	palette_slot := core.NewBaseWidget("palette-slot")
	palette_slot.SetLayout(layout.NewVerticalLayout(0))
	palette := cards.NewPalette()
	palette_slot.AddChild(palette)
	canvas_page_side_tabs.AddTab("Widgets", palette_slot)
	connector_slot := core.NewBaseWidget("connector-slot")
	connector_slot.SetLayout(layout.NewVerticalLayout(0))
	signal_connector := cards.NewSignalConnector("signal-connector", nil, nil)
	connector_slot.AddChild(signal_connector)
	canvas_page_side_tabs.AddTab("Connect", connector_slot)
	variants_slot := core.NewBaseWidget("variants-slot")
	variants_slot.SetLayout(layout.NewVerticalLayout(0))
	variants := cards.NewVariants()
	variants_slot.AddChild(variants)
	canvas_page_side_tabs.AddTab("Variants", variants_slot)
	notes_slot := core.NewBaseWidget("notes-slot")
	notes_slot.SetLayout(layout.NewVerticalLayout(0))
	design_notes := cards.NewNotesList()
	notes_slot.AddChild(design_notes)
	canvas_page_side_tabs.AddTab("Notes", notes_slot)
	Container1 := inputs.NewContainer("Container1")
	Container1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Chat1 := cards.NewChatTabsPanel("Chat1")
	catalog.ApplyVariant(Chat1, "ChatTabsPanel", "Planning")
	Container1.AddChild(Chat1)
	canvas_page_side_tabs.AddTab("Chat", Container1)
	designs_chat_container := inputs.NewContainer("designs-chat-container")
	designs_chat_container.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	designs_chat := cards.NewChatTabsPanel("designs-chat")
	catalog.ApplyVariant(designs_chat, "ChatTabsPanel", "DesignIntake")
	designs_chat_container.AddChild(designs_chat)
	canvas_page_side_tabs.AddTab("New design", designs_chat_container)
	canvas_page_center.AddChild(canvas_page_side_tabs)
	canvas_page_outer.AddChild(canvas_page_center)
	designer.AddChild(canvas_page_outer)
	start_design_dialog := dialogs.NewDialog("start-design-dialog")
	start_design_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	start_design_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	start_design_name := inputs.NewTextInput("start-design-name")
	start_design_name.SetLabel("Name")
	start_design_dialog.AddChild(start_design_name)
	start_design_brief := inputs.NewTextInput("start-design-brief")
	start_design_brief.Multiline = true
	start_design_brief.MinRows = 3
	start_design_brief.SetLabel("Brief")
	start_design_brief.SetPlaceholder("What is this design for?")
	start_design_dialog.AddChild(start_design_brief)
	start_design_error := inputs.NewLabel("start-design-error", "")
	start_design_error.Wrap = true
	start_design_dialog.AddChild(start_design_error)
	start_design_actions := inputs.NewContainer("start-design-actions")
	start_design_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	start_design_actions.SetLayoutCrossAlign(core.AlignEnd)
	start_design_spacer := inputs.NewSpacer("start-design-spacer")
	start_design_actions.AddChild(start_design_spacer)
	start_design_cancel := inputs.NewButton("start-design-cancel", "Cancel")
	catalog.ApplyVariant(start_design_cancel, "Button", "Text")
	start_design_actions.AddChild(start_design_cancel)
	start_design_start := inputs.NewButton("start-design-start", "Start")
	catalog.ApplyVariant(start_design_start, "Button", "Filled")
	start_design_actions.AddChild(start_design_start)
	start_design_dialog.AddChild(start_design_actions)
	designer.AddChild(start_design_dialog)
	canvas_close_confirm := dialogs.NewDialog("canvas-close-confirm")
	canvas_close_confirm.Title = "Close without saving?"
	canvas_close_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	canvas_close_confirm_body := inputs.NewLabel("canvas-close-confirm-body", "")
	canvas_close_confirm_body.Wrap = true
	canvas_close_confirm.AddChild(canvas_close_confirm_body)
	canvas_close_actions := inputs.NewContainer("canvas-close-actions")
	canvas_close_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	canvas_close_actions.SetLayoutCrossAlign(core.AlignEnd)
	canvas_close_spacer := inputs.NewSpacer("canvas-close-spacer")
	canvas_close_actions.AddChild(canvas_close_spacer)
	canvas_close_cancel := inputs.NewButton("canvas-close-cancel", "Cancel")
	catalog.ApplyVariant(canvas_close_cancel, "Button", "Text")
	canvas_close_actions.AddChild(canvas_close_cancel)
	canvas_close_discard := inputs.NewButton("canvas-close-discard", "Discard")
	catalog.ApplyVariant(canvas_close_discard, "Button", "Text")
	canvas_close_actions.AddChild(canvas_close_discard)
	canvas_close_save := inputs.NewButton("canvas-close-save", "Save")
	catalog.ApplyVariant(canvas_close_save, "Button", "Filled")
	canvas_close_actions.AddChild(canvas_close_save)
	canvas_close_confirm.AddChild(canvas_close_actions)
	designer.AddChild(canvas_close_confirm)
	project_switch_confirm := dialogs.NewDialog("project-switch-confirm")
	project_switch_confirm.Title = "Switch project without saving?"
	project_switch_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	project_switch_confirm_body := inputs.NewLabel("project-switch-confirm-body", "")
	project_switch_confirm_body.Wrap = true
	project_switch_confirm.AddChild(project_switch_confirm_body)
	project_switch_actions := inputs.NewContainer("project-switch-actions")
	project_switch_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	project_switch_actions.SetLayoutCrossAlign(core.AlignEnd)
	project_switch_spacer := inputs.NewSpacer("project-switch-spacer")
	project_switch_actions.AddChild(project_switch_spacer)
	project_switch_cancel := inputs.NewButton("project-switch-cancel", "Cancel")
	catalog.ApplyVariant(project_switch_cancel, "Button", "Text")
	project_switch_actions.AddChild(project_switch_cancel)
	project_switch_discard := inputs.NewButton("project-switch-discard", "Discard & switch")
	catalog.ApplyVariant(project_switch_discard, "Button", "Text")
	project_switch_actions.AddChild(project_switch_discard)
	project_switch_save := inputs.NewButton("project-switch-save", "Save all & switch")
	catalog.ApplyVariant(project_switch_save, "Button", "Filled")
	project_switch_actions.AddChild(project_switch_save)
	project_switch_confirm.AddChild(project_switch_actions)
	designer.AddChild(project_switch_confirm)
	schema_confirm := dialogs.NewDialog("schema-confirm")
	schema_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	schema_confirm_msg := inputs.NewLabel("schema-confirm-msg", "")
	schema_confirm_msg.SetSelectable(true)
	schema_confirm_msg.Wrap = true
	schema_confirm_msg.SetMinSize(360, 0)
	schema_confirm.AddChild(schema_confirm_msg)
	schema_confirm_actions := inputs.NewContainer("schema-confirm-actions")
	schema_confirm_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	schema_confirm_actions.SetLayoutCrossAlign(core.AlignEnd)
	schema_confirm_spacer := inputs.NewSpacer("schema-confirm-spacer")
	schema_confirm_actions.AddChild(schema_confirm_spacer)
	schema_confirm_cancel := inputs.NewButton("schema-confirm-cancel", "Cancel")
	catalog.ApplyVariant(schema_confirm_cancel, "Button", "Text")
	schema_confirm_actions.AddChild(schema_confirm_cancel)
	schema_confirm_ok := inputs.NewButton("schema-confirm-ok", "")
	catalog.ApplyVariant(schema_confirm_ok, "Button", "Text")
	schema_confirm_ok.NormalStyle = &render.Style{TextColorToken: "token:Theme/Error"}
	schema_confirm_actions.AddChild(schema_confirm_ok)
	schema_confirm.AddChild(schema_confirm_actions)
	designer.AddChild(schema_confirm)

	// Wires
	canvas_close_cancel.SubscribeClicked(func() { designer.canvasCloseCancel() })
	canvas_close_discard.SubscribeClicked(func() { designer.canvasCloseDiscard() })
	canvas_close_save.SubscribeClicked(func() { designer.canvasCloseSave() })
	project_switch_cancel.SubscribeClicked(func() { designer.projectSwitchCancel() })
	project_switch_discard.SubscribeClicked(func() { designer.projectSwitchDiscard() })
	project_switch_save.SubscribeClicked(func() { designer.projectSwitchSave() })
	schema_confirm_cancel.SubscribeClicked(func() { designer.schemaConfirmCancel() })
	schema_confirm_ok.SubscribeClicked(func() { designer.schemaConfirmOK() })
	designer_tools.SubscribeChanged(func(v int) { designer.sendToolChanged(v) })
	designer_send_btn.SubscribeClicked(func() { designer.sendForRound() })
	designer_link_action.SubscribeClicked(func() { designer.linkActionFn() })
	designer_link_undo.SubscribeClicked(func() { designer.undoRound() })
	designer_link_reopen.SubscribeClicked(func() { designer.reopenDraft() })
	designer_parts_choice.SubscribeChanged(func(v inputs.ComboChangeEvent) { designer.partPicked(v.Index) })
	start_design_cancel.SubscribeClicked(func() { designer.cancelStartDesign() })
	start_design_start.SubscribeClicked(func() { designer.confirmStartDesign() })
}

// watchDesignsList connects the Designs tab's list card to the page: a row
// activation opens the design's tab and New design shows the strip's New
// design tab. It lives in this designer-owned file with the page's other
// wires, outside Build, so a designer save of the declared tree never has to
// re-read the card's signals.
func (designer *Designer) watchDesignsList() {
	list, _ := core.FindByID(designer, "designs-list").(*cards.DesignsList)
	if list == nil {
		return
	}
	list.SubscribeDesignActivated(func(v cards.DesignRow) { designer.designActivated(v) })
	list.SubscribeNewDesignRequested(func() { designer.showNewDesignTab() })
}

// watchNotesActivated connects the Notes tab's row activation to the active
// design's note jump. It lives in this designer-owned file with the page's
// other wires.
func (designer *Designer) watchNotesActivated() func() {
	list, _ := core.FindByID(designer, "design-notes").(*cards.NotesList)
	if list == nil {
		return func() {}
	}
	return list.SubscribeNoteActivated(func(v cards.NoteRow) { designer.noteActivated(v) })
}

// watchDesignNotes subscribes fn to panel's notes-changed signal. It lives
// in this designer-owned file with the page's other wires.
func (designer *Designer) watchDesignNotes(panel *cards.DesignTicketPanel, fn func()) func() {
	if panel == nil || fn == nil {
		return func() {}
	}
	return panel.SubscribeNotesChanged(fn)
}
