package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (colorPair *ColorPair) Build() {
	onswatch := core.NewBaseWidget(colorPair.ID() + "-onswatch")
	colorPair.AddChild(onswatch)
	label := inputs.NewLabel(colorPair.ID()+"-label", "")
	colorPair.AddChild(label)
	baseTip := newColorPairBaseTip(colorPair.ID()+"_tooltip", colorPair)
	colorPair.AddChild(baseTip)
	onTip := newColorPairOnTip(onswatch.ID()+"_tooltip", onswatch)
	colorPair.AddChild(onTip)
}
