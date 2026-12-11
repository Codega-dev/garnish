// Edit this file visually:
//
//	GARNISH_OPEN=cards/inspector.glimmer.go go run ./cmd/garnish
package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (inspector *Inspector) Build() {
	inspector.SetLayout(layout.NewVerticalLayout(0))
	inspector.SetStretch(1, 1)
	inspector_body := inputs.NewContainer("inspector-body")
	inspector_body.SetLayout(layout.NewVerticalLayout(0))
	selectAWidget := inputs.NewNotificationList("selectAWidget")
	catalog.ApplyVariant(selectAWidget, "NotificationList", "Stack")
	selectAWidget.MaxVisible = 1
	selectAWidget_notice := inputs.NewNotice("selectAWidget-notice", "")
	selectAWidget_notice.SetTitle("Select a widget to edit its fields")
	selectAWidget.AddNotice(selectAWidget_notice)
	inspector_body.AddChild(selectAWidget)
	Container3 := inputs.NewContainer("Container3")
	catalog.ApplyVariant(Container3, "Container", "Plain")
	Container3.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ip_header := inputs.NewLabel("ip-header", "Button")
	ip_header.SetSelectable(true)
	ip_header.Typography = theme.UITextStyleTitle
	Container3.AddChild(ip_header)
	Spacer4 := inputs.NewSpacer("Spacer4")
	Container3.AddChild(Spacer4)
	Button2 := inputs.NewButton("Button2", "Button")
	catalog.ApplyVariant(Button2, "Button", "Icon")
	Button2.SetVisible(false)
	Button2.SetTooltip("Settings")
	Container3.AddChild(Button2)
	inspector_body.AddChild(Container3)
	custom_fields := inputs.NewContainer("custom-fields")
	catalog.ApplyVariant(custom_fields, "Container", "Plain")
	custom_fields.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	custom_fields.SetVisible(false)
	inspector_body.AddChild(custom_fields)
	ip_header_convert := inputs.NewComboBox("ip-header-convert", []string{})
	ip_header_convert.SetVisible(false)
	ip_header_convert.SetLabel("Container Type")
	inspector_body.AddChild(ip_header_convert)
	ip_id_input := inputs.NewTextInput("ip-id-input")
	ip_id_input.SetLabel("Widget ID")
	inspector_body.AddChild(ip_id_input)
	ed_fld_Variant := inputs.NewComboBox("ed_fld_Variant", []string{})
	ed_fld_Variant.SetLabel("Variant")
	inspector_body.AddChild(ed_fld_Variant)
	Tree1 := inputs.NewTree("Tree1")
	Tree1.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Field", Field: "Field"}, inputs.TreeColumn{Title: "Value", Field: "Value"}})
	inspector_body.AddChild(Tree1)
	Tree8 := inputs.NewTree("Tree8")
	Tree8.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Feature", Field: "Field"}, inputs.TreeColumn{Title: "Value", Field: "Value"}})
	inspector_body.AddChild(Tree8)
	Tree7 := inputs.NewTree("Tree7")
	Tree7.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Style", Field: "Field"}, inputs.TreeColumn{Title: "Value", Field: "Value"}})
	inspector_body.AddChild(Tree7)
	Tree9 := inputs.NewTree("Tree9")
	Tree9.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Descendant", Field: "Descendant"}, inputs.TreeColumn{Title: "Value", Field: "Value"}})
	inspector_body.AddChild(Tree9)
	Spacer1 := inputs.NewSpacer("Spacer1")
	inspector_body.AddChild(Spacer1)
	inspector.AddChild(inspector_body)

	// Data
	inspector.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var InspectorTree1Dataset = models.Dataset{
	Name:       "tree1",
	Target:     "Tree1",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "FieldsSource"},
}

var InspectorTree7Dataset = models.Dataset{
	Name:       "tree7",
	Target:     "Tree7",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "StyleSource"},
}

var InspectorTree8Dataset = models.Dataset{
	Name:       "tree8",
	Target:     "Tree8",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "FeaturesSource"},
}

var InspectorTree9Dataset = models.Dataset{
	Name:       "tree9",
	Target:     "Tree9",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "DescendantsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (inspector *Inspector) bindData() {
	Tree1, _ := core.FindByID(inspector, "Tree1").(*inputs.Tree)
	Tree7, _ := core.FindByID(inspector, "Tree7").(*inputs.Tree)
	Tree8, _ := core.FindByID(inspector, "Tree8").(*inputs.Tree)
	Tree9, _ := core.FindByID(inspector, "Tree9").(*inputs.Tree)

	// Tree1 ← InspectorTree1Dataset
	Tree1.SetSource(inspector.FieldsSource())

	// Tree7 ← InspectorTree7Dataset
	Tree7.SetSource(inspector.StyleSource())

	// Tree8 ← InspectorTree8Dataset
	Tree8.SetSource(inspector.FeaturesSource())

	// Tree9 ← InspectorTree9Dataset
	Tree9.SetSource(inspector.DescendantsSource())
}
