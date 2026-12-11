// Edit this file visually:
//
//	GARNISH_OPEN=cards/domain_nodes_series.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The chrome mirrors the uml.Card tree the builder it replaces
// produced, with the same widget ids: the header band (icon, editable
// title, delete), then one titled section per row kind whose body is the
// stamped rows host. The header icon and the editable title arrive
// through same-package helpers (opaque nodes the designer keeps
// verbatim): they are not palette widgets, so Build cannot name their
// constructors directly. Header and title tones are applied in
// wireSeries, beside the behaviour that owns them.
func (domainNodesSeries *DomainNodesSeries) Build() {
	domainNodesSeries.SetLayout(layout.NewVerticalLayout(0))
	domainNodesSeries.SetStretch(1, 0)
	domainNodesSeries.SetMinSize(140, 0)
	hdr := inputs.NewContainer(domainNodesSeries.ID() + "_hdr")
	hdr.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	series_hdr_icon := domainHeaderIcon(domainNodesSeries.ID()+"_hdr_icon", theme.IconTimeline)
	hdr.AddChild(series_hdr_icon)
	series_hdr_text := newDomainEditableLabel(domainNodesSeries.ID()+"_hdr_text", "", false)
	series_hdr_text.SetStretch(1, 0)
	hdr.AddChild(series_hdr_text)
	hdr_del := inputs.NewButton(domainNodesSeries.ID()+"_hdr_del", "")
	catalog.ApplyVariant(hdr_del, "Button", "Icon")
	hdr_del.SetIconName("close")
	hdr_del.SetIconSize(16)
	hdr_del.SetTooltip("Delete")
	hdr.AddChild(hdr_del)
	domainNodesSeries.AddChild(hdr)
	sep0 := inputs.NewSeparator(domainNodesSeries.ID() + "_sep0")
	domainNodesSeries.AddChild(sep0)
	title0 := inputs.NewLabel(domainNodesSeries.ID()+"_title0", "fields")
	domainNodesSeries.AddChild(title0)
	body0 := inputs.NewContainer(domainNodesSeries.ID() + "_body0")
	catalog.ApplyVariant(body0, "Container", "Plain")
	body0.SetLayout(layout.NewVerticalLayout(0))
	add_field := inputs.NewButton(domainNodesSeries.ID()+"-add-field", "+ field")
	catalog.ApplyVariant(add_field, "Button", "Text")
	add_field.SetSize(theme.ButtonSizeSmall)
	body0.AddChild(add_field)
	domainNodesSeries.AddChild(body0)
	sep1 := inputs.NewSeparator(domainNodesSeries.ID() + "_sep1")
	domainNodesSeries.AddChild(sep1)
	title1 := inputs.NewLabel(domainNodesSeries.ID()+"_title1", "functions")
	domainNodesSeries.AddChild(title1)
	body1 := inputs.NewContainer(domainNodesSeries.ID() + "_body1")
	catalog.ApplyVariant(body1, "Container", "Plain")
	body1.SetLayout(layout.NewVerticalLayout(0))
	add_function := inputs.NewButton(domainNodesSeries.ID()+"-add-function", "+ function")
	catalog.ApplyVariant(add_function, "Button", "Text")
	add_function.SetSize(theme.ButtonSizeSmall)
	body1.AddChild(add_function)
	domainNodesSeries.AddChild(body1)
	sep2 := inputs.NewSeparator(domainNodesSeries.ID() + "_sep2")
	domainNodesSeries.AddChild(sep2)
	title2 := inputs.NewLabel(domainNodesSeries.ID()+"_title2", "subscribers")
	domainNodesSeries.AddChild(title2)
	body2 := inputs.NewContainer(domainNodesSeries.ID() + "_body2")
	catalog.ApplyVariant(body2, "Container", "Plain")
	body2.SetLayout(layout.NewVerticalLayout(0))
	add_subscriber := inputs.NewButton(domainNodesSeries.ID()+"-add-subscriber", "+ subscriber")
	catalog.ApplyVariant(add_subscriber, "Button", "Text")
	add_subscriber.SetSize(theme.ButtonSizeSmall)
	body2.AddChild(add_subscriber)
	domainNodesSeries.AddChild(body2)
}
