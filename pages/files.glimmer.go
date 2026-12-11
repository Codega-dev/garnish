// Edit this file visually:
//
//	GARNISH_OPEN=pages/files.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (files_ *Files) Build() {
	files_.SetLayout(layout.NewVerticalLayout(0))
	files_.SetStretch(1, 1)
	files_page_outer := inputs.NewSplitter("files-page-outer", inputs.SplitterVertical)
	files_page_outer.Ratio = 0.25
	files_page_outer.SetStretch(1, 1)
	files_explorer_slot := core.NewBaseWidget("files-explorer-slot")
	files_explorer_slot.SetLayout(layout.NewVerticalLayout(0))
	files_explorer_slot.SetStretch(0, 1)
	files_explorer_title := inputs.NewLabel("files-explorer-title", "Files")
	files_explorer_slot.AddChild(files_explorer_title)
	files_page_explorer := files.NewFileExplorer("files-page-explorer")
	files_page_explorer.Resizable = false
	files_page_explorer.SetStretch(1, 1)
	files_explorer_slot.AddChild(files_page_explorer)
	files_page_outer.AddChild(files_explorer_slot)
	files_editors_slot := core.NewBaseWidget("files-editors-slot")
	files_editors_slot.SetLayout(layout.NewVerticalLayout(0))
	files_editors_slot.SetStretch(4, 0)
	files_editors_title := inputs.NewLabel("files-editors-title", "Double-click a file in the explorer to open it")
	files_editors_slot.AddChild(files_editors_title)
	file_browser_alert := inputs.NewNotificationList("file-browser-alert")
	catalog.ApplyVariant(file_browser_alert, "NotificationList", "Stack")
	file_browser_alert.MaxVisible = 1
	files_editors_slot.AddChild(file_browser_alert)
	files_editors_tabs := inputs.NewTabView("files-editors-tabs")
	files_editors_tabs.Closable = true
	files_editors_slot.AddChild(files_editors_tabs)
	files_page_outer.AddChild(files_editors_slot)
	files_.AddChild(files_page_outer)
}
