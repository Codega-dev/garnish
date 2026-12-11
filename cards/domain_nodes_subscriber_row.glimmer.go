// Edit this file visually:
//
//	GARNISH_OPEN=cards/domain_nodes_subscriber_row.glimmer.go go run ./cmd/garnish
package cards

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
//
// The row shows one subscriber: the drag handle, the center column (name
// over the event descriptor), the click-to-cycle event chip, and the
// delete button. The drag handle and the editable name label arrive
// through same-package helpers (opaque nodes the designer keeps
// verbatim): they are not palette widgets, so Build cannot name their
// constructors directly. The descriptor's muted tone is applied in
// BindSubscriber, beside the behaviour that repaints it.
func (domainNodesSubscriberRow *DomainNodesSubscriberRow) Build() {
	domainNodesSubscriberRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	domainNodesSubscriberRow.SetMinSize(0, theme.Active().Tokens.Space(theme.RowUnitDefault))
	subrow_drag := newDomainDragHandle(domainNodesSubscriberRow.ID() + "_drag")
	domainNodesSubscriberRow.AddChild(subrow_drag)
	center := core.NewBaseWidget(domainNodesSubscriberRow.ID() + "_center")
	center.SetLayout(layout.NewVerticalLayout(0))
	center.SetStretch(1, 0)
	subrow_name := newDomainEditableLabel(domainNodesSubscriberRow.ID()+"_name", "", false)
	center.AddChild(subrow_name)
	desc := inputs.NewLabel(domainNodesSubscriberRow.ID()+"_desc", "")
	center.AddChild(desc)
	domainNodesSubscriberRow.AddChild(center)
	event := inputs.NewButton(domainNodesSubscriberRow.ID()+"_event", "")
	catalog.ApplyVariant(event, "Button", "Text")
	event.SetSize(theme.ButtonSizeSmall)
	domainNodesSubscriberRow.AddChild(event)
	del := inputs.NewButton(domainNodesSubscriberRow.ID()+"_del", "")
	catalog.ApplyVariant(del, "Button", "Icon")
	del.SetIconName("close")
	del.SetIconSize(16)
	del.SetTooltip("Delete")
	domainNodesSubscriberRow.AddChild(del)
}
