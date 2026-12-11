// Fixture: the Tier-2 variants (Split and SplitOutlined ButtonGroups, a Feed
// Timeline, a Toolbar DateRangePicker) round-trip byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tier2Widgets *Tier2Widgets) Build() {
	tier2Widgets.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	Save := inputs.NewButtonGroup("Save", 0)
	catalog.ApplyVariant(Save, "ButtonGroup", "Split")
	Save.AddButton("Save_btn_0", "Save")
	Save_b1 := Save.AddButton("Save_btn_1", "Save and close")
	Save_b1.SetStartIcon("check")
	Save_b2 := Save.AddButton("Save_btn_2", "Save as draft")
	Save_b2.SetStartIcon("draft")
	tier2Widgets.AddChild(Save)
	Export := inputs.NewButtonGroup("Export", 0)
	catalog.ApplyVariant(Export, "ButtonGroup", "SplitOutlined")
	Export.AddButton("Export_btn_0", "Export")
	Export_b1 := Export.AddButton("Export_btn_1", "Export CSV")
	Export_b1.SubscribeClicked(exportCSV)
	tier2Widgets.AddChild(Export)
	Feed := inputs.NewTimeline("Feed")
	catalog.ApplyVariant(Feed, "Timeline", "Feed")
	tier2Widgets.AddChild(Feed)
	Range := datetime.NewDateRangePicker("Range")
	catalog.ApplyVariant(Range, "DateRangePicker", "Toolbar")
	tier2Widgets.AddChild(Range)
}
