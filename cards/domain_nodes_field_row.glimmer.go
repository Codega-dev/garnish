// Edit this file visually:
//
//	GARNISH_OPEN=cards/domain_nodes_field_row.glimmer.go go run ./cmd/garnish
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
// The row edits one TableField: the drag handle, the center column (name
// over type over the optional attribute rows), the validators cell and
// the delete button. Leaf widgets arrive through same-package helpers
// (opaque nodes the designer keeps verbatim): the drag handle and the
// editable labels are not palette widgets, so Build cannot name their
// constructors directly. The enum attribute row is the only conditional
// structure; behaviour toggles it with SetVisible.
func (domainNodesFieldRow *DomainNodesFieldRow) Build() {
	domainNodesFieldRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	domainNodesFieldRow.SetMinSize(0, theme.Active().Tokens.Space(theme.RowUnitDefault))
	fieldrow_drag := newDomainDragHandle(domainNodesFieldRow.ID() + "_drag")
	domainNodesFieldRow.AddChild(fieldrow_drag)
	center := core.NewBaseWidget(domainNodesFieldRow.ID() + "_center")
	center.SetLayout(layout.NewVerticalLayout(0))
	center.SetStretch(1, 0)
	fieldrow_name := newDomainEditableLabel(domainNodesFieldRow.ID()+"_name", "", false)
	center.AddChild(fieldrow_name)
	fieldrow_type := newDomainEditableLabel(domainNodesFieldRow.ID()+"_type", "", true)
	center.AddChild(fieldrow_type)
	fieldrow_enum := newDomainEditableLabel(domainNodesFieldRow.ID()+"_enum", "", true)
	center.AddChild(fieldrow_enum)
	fieldrow_check := newDomainEditableLabel(domainNodesFieldRow.ID()+"_check", "", true)
	center.AddChild(fieldrow_check)
	fieldrow_desc := newDomainEditableLabel(domainNodesFieldRow.ID()+"_desc", "", true)
	center.AddChild(fieldrow_desc)
	domainNodesFieldRow.AddChild(center)
	fieldrow_val := newDomainEditableLabel(domainNodesFieldRow.ID()+"_val", "", true)
	fieldrow_val.SetMinSize(80, 0)
	domainNodesFieldRow.AddChild(fieldrow_val)
	del := inputs.NewButton(domainNodesFieldRow.ID()+"_del", "")
	catalog.ApplyVariant(del, "Button", "Icon")
	del.SetIconName("close")
	del.SetIconSize(16)
	del.SetTooltip("Delete")
	domainNodesFieldRow.AddChild(del)
}
