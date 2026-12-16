package omniblocks

import (
	"github.com/ricochet2200/glimmer/inputs"

	"github.com/ricochet2200/glimmer/catalog"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (embedWidget *embedWidget) Build() {
	_content := inputs.NewContainer(embedWidget.ID() + ".content")
	catalog.ApplyVariant(_content, "Container", "Plain")
	_empty := inputs.NewEmptyState(embedWidget.ID() + ".empty")
	_empty.SetTitle("No table")
	_empty.SetHint("This embed is empty until its fence body names a query.")
	_content.AddChild(_empty)
	embedWidget.AddChild(_content)
	cfg := inputs.NewButton(embedWidget.ID()+"-cfg", "")
	catalog.ApplyVariant(cfg, "Button", "Icon")
	cfg.SetVisible(false)
	cfg.SetIconName("settings")
	cfg.SetFlat(true)
	cfg.SetTooltip("Settings")
	embedWidget.AddChild(cfg)
}
