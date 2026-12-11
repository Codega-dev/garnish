// Edit this file visually:
//
//	GARNISH_OPEN=cards/domain_nodes_file.glimmer.go go run ./cmd/garnish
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
// title, delete), then the single fields section whose body is the
// stamped rows host. Files carry no functions or subscribers, so no
// second section is ever declared. The header icon and the editable
// title arrive through same-package helpers (opaque nodes the designer
// keeps verbatim): they are not palette widgets, so Build cannot name
// their constructors directly. Header and title tones are applied in
// wireFile, beside the behaviour that owns them.
func (domainNodesFile *DomainNodesFile) Build() {
	domainNodesFile.SetLayout(layout.NewVerticalLayout(0))
	domainNodesFile.SetStretch(1, 0)
	domainNodesFile.SetMinSize(140, 0)
	hdr := inputs.NewContainer(domainNodesFile.ID() + "_hdr")
	hdr.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	file_hdr_icon := domainHeaderIcon(domainNodesFile.ID()+"_hdr_icon", theme.IconFile)
	hdr.AddChild(file_hdr_icon)
	file_hdr_text := newDomainEditableLabel(domainNodesFile.ID()+"_hdr_text", "", false)
	file_hdr_text.SetStretch(1, 0)
	hdr.AddChild(file_hdr_text)
	hdr_del := inputs.NewButton(domainNodesFile.ID()+"_hdr_del", "")
	catalog.ApplyVariant(hdr_del, "Button", "Icon")
	hdr_del.SetIconName("close")
	hdr_del.SetIconSize(16)
	hdr_del.SetTooltip("Delete")
	hdr.AddChild(hdr_del)
	domainNodesFile.AddChild(hdr)
	sep0 := inputs.NewSeparator(domainNodesFile.ID() + "_sep0")
	domainNodesFile.AddChild(sep0)
	title0 := inputs.NewLabel(domainNodesFile.ID()+"_title0", "fields")
	domainNodesFile.AddChild(title0)
	body0 := inputs.NewContainer(domainNodesFile.ID() + "_body0")
	catalog.ApplyVariant(body0, "Container", "Plain")
	body0.SetLayout(layout.NewVerticalLayout(0))
	add_field := inputs.NewButton(domainNodesFile.ID()+"-add-field", "+ field")
	catalog.ApplyVariant(add_field, "Button", "Text")
	add_field.SetSize(theme.ButtonSizeSmall)
	body0.AddChild(add_field)
	domainNodesFile.AddChild(body0)
}
