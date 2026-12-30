// Edit this file visually:
//
//	GARNISH_OPEN=docpage/slides_tab_pane.glimmer.go go run ./cmd/garnish
package docpage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/slides"
	"github.com/ricochet2200/glimmer/slides/slideedit"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (slidesTabPane *SlidesTabPane) Build() {
	slidesTabPane.SetLayout(layout.NewVerticalLayout(0))
	slidesTabPane.SetStretch(1, 1)
	bar := inputs.NewContainer(slidesTabPane.ID() + "-bar")
	catalog.ApplyVariant(bar, "Container", "Plain")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	bar.SetLayoutCrossAlign(core.AlignCenter)
	bar.SetShape(render.Sharp)
	bar.Fill = theme.ColorValue{Token: "Surface"}
	bar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.GapUnitTight), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	present := inputs.NewButton(slidesTabPane.ID()+"-present", "Present")
	catalog.ApplyVariant(present, "Button", "Text")
	present.SetIconName("slideshow")
	present.SetSize(theme.ButtonSizeSmall)
	present.SetTooltip("Show the slides full screen")
	bar.AddChild(present)
	show_source := inputs.NewButton(slidesTabPane.ID()+"-show-source", "Source")
	catalog.ApplyVariant(show_source, "Button", "Text")
	show_source.SetIconName("code")
	show_source.SetSize(theme.ButtonSizeSmall)
	show_source.SetTooltip("Show or hide the text of the slides")
	bar.AddChild(show_source)
	toolbar := editors.NewUnboundEditorToolbar(slidesTabPane.ID() + "-toolbar")
	toolbar.SetStretch(1, 0)
	bar.AddChild(toolbar)
	bar_spacer := inputs.NewSpacer(slidesTabPane.ID() + "-bar-spacer")
	bar.AddChild(bar_spacer)
	count := inputs.NewLabel(slidesTabPane.ID()+"-count", "")
	count.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	count.Typography = theme.UITextStyleLabel
	bar.AddChild(count)
	slidesTabPane.AddChild(bar)
	bar_rule := inputs.NewSeparator(slidesTabPane.ID() + "-bar-rule")
	slidesTabPane.AddChild(bar_rule)
	row := core.NewBaseWidget(slidesTabPane.ID() + "-row")
	row.SetLayout(layout.NewHorizontalLayout(0))
	row.SetStretch(1, 1)
	canvas := inputs.NewContainer(slidesTabPane.ID() + "-canvas")
	catalog.ApplyVariant(canvas, "Container", "Plain")
	canvas.SetLayout(layout.NewVerticalLayout(0))
	canvas.SetLayoutCrossAlign(core.AlignCenter)
	canvas.SetShape(render.Sharp)
	canvas.Fill = theme.ColorValue{Token: "SurfaceDim"}
	canvas.OverflowY = inputs.OverflowAuto
	canvas.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	canvas.SetStretch(1, 1)
	deck := slides.NewDeck(slidesTabPane.ID() + "-deck")
	deck.SetStretch(1, 0)
	canvas.AddChild(deck)
	row.AddChild(canvas)
	stage := slideedit.NewDeckEditor(slidesTabPane.ID() + "-stage")
	stage.SetVisible(false)
	stage.SetStretch(1, 1)
	row.AddChild(stage)
	doc := editors.NewEditor(slidesTabPane.ID()+"-doc", nil)
	catalog.ApplyVariant(doc, "Editor", "Slides Source")
	doc.SetVisible(false)
	doc.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	doc.SetStretch(1, 1)
	row.AddChild(doc)
	slidesTabPane.AddChild(row)

	// Wires
	present.SubscribeClicked(func() { slidesTabPane.present() })
	show_source.SubscribeClicked(func() { slidesTabPane.toggleSource() })
	deck.SubscribeLinkFollowed(func(v string) { slidesTabPane.followLink(v) })
	stage.SubscribeEdited(func(v slideedit.Edited) { slidesTabPane.edited(v) })
	stage.SubscribePictureRequested(func(v slideedit.PictureSlot) { slidesTabPane.pickPicture(v) })
	stage.SubscribeLinkFollowed(func(v string) { slidesTabPane.followLink(v) })
	doc.SubscribeChanged(func(_ string) { slidesTabPane.typed() })
}
