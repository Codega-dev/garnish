// Edit this file visually:
//
//	GARNISH_OPEN=cards/file_browser.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (fileBrowser *FileBrowser) Build() {
	fileBrowser.SetLayout(layout.NewVerticalLayout(0))
	fileBrowser.SetStretch(1, 1)
	file_explorer_alert := inputs.NewNotificationList("file-explorer-alert")
	catalog.ApplyVariant(file_explorer_alert, "NotificationList", "Stack")
	file_explorer_alert.MaxVisible = 1
	fileBrowser.AddChild(file_explorer_alert)
	fileBrowser_split := inputs.NewSplitter("fileBrowser-split", inputs.SplitterVertical)
	fileBrowser_split.Ratio = 0.25
	fileBrowser_split.SetStretch(1, 1)
	fileBrowser_explorer := files.NewFileExplorer("fileBrowser-explorer")
	fileBrowser_explorer.Resizable = false
	fileBrowser_explorer.SetFixedSize(150, 0)
	fileBrowser_explorer.SetStretch(0, 1)
	fileBrowser_split.AddChild(fileBrowser_explorer)
	fileBrowser_tabs := inputs.NewTabView("fileBrowser-tabs")
	fileBrowser_tabs.Closable = true
	fileBrowser_split.AddChild(fileBrowser_tabs)
	fileBrowser.AddChild(fileBrowser_split)
}
