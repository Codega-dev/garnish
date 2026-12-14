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
	ip_fields := inputs.NewPropertyGrid("ip-fields")
	inspector_body.AddChild(ip_fields)
	ip_layout := inputs.NewPropertyGrid("ip-layout")
	inspector_body.AddChild(ip_layout)
	ip_features := inputs.NewPropertyGrid("ip-features")
	inspector_body.AddChild(ip_features)
	ip_style := inputs.NewPropertyGrid("ip-style")
	inspector_body.AddChild(ip_style)
	ip_descendants := inputs.NewPropertyGrid("ip-descendants")
	inspector_body.AddChild(ip_descendants)
	Spacer1 := inputs.NewSpacer("Spacer1")
	inspector_body.AddChild(Spacer1)
	inspector.AddChild(inspector_body)

	// Wires
	ip_fields.SubscribeEdited(func(v inputs.PropertyEdited) { inspector.OnPropertyEdited(v) })
	ip_fields.SubscribeAction(func(v inputs.PropertyActionEvent) { inspector.OnPropertyAction(v) })
	ip_fields.SubscribeActivated(func(v inputs.PropertyActivated) { inspector.OnPropertyActivated(v) })
	ip_layout.SubscribeEdited(func(v inputs.PropertyEdited) { inspector.OnPropertyEdited(v) })
	ip_layout.SubscribeAction(func(v inputs.PropertyActionEvent) { inspector.OnPropertyAction(v) })
	ip_layout.SubscribeActivated(func(v inputs.PropertyActivated) { inspector.OnPropertyActivated(v) })
	ip_features.SubscribeEdited(func(v inputs.PropertyEdited) { inspector.OnPropertyEdited(v) })
	ip_features.SubscribeAction(func(v inputs.PropertyActionEvent) { inspector.OnPropertyAction(v) })
	ip_features.SubscribeActivated(func(v inputs.PropertyActivated) { inspector.OnPropertyActivated(v) })
	ip_style.SubscribeEdited(func(v inputs.PropertyEdited) { inspector.OnPropertyEdited(v) })
	ip_style.SubscribeAction(func(v inputs.PropertyActionEvent) { inspector.OnPropertyAction(v) })
	ip_style.SubscribeActivated(func(v inputs.PropertyActivated) { inspector.OnPropertyActivated(v) })
	ip_descendants.SubscribeEdited(func(v inputs.PropertyEdited) { inspector.OnPropertyEdited(v) })
	ip_descendants.SubscribeAction(func(v inputs.PropertyActionEvent) { inspector.OnPropertyAction(v) })
	ip_descendants.SubscribeActivated(func(v inputs.PropertyActivated) { inspector.OnPropertyActivated(v) })

	// Data
	inspector.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var InspectorIpFieldsDataset = models.Dataset{
	Name:       "ipFields",
	Target:     "ip-fields",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "FieldsSource"},
}

var InspectorIpLayoutDataset = models.Dataset{
	Name:       "ipLayout",
	Target:     "ip-layout",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "LayoutSource"},
}

var InspectorIpFeaturesDataset = models.Dataset{
	Name:       "ipFeatures",
	Target:     "ip-features",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "FeaturesSource"},
}

var InspectorIpStyleDataset = models.Dataset{
	Name:       "ipStyle",
	Target:     "ip-style",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "StyleSource"},
}

var InspectorIpDescendantsDataset = models.Dataset{
	Name:       "ipDescendants",
	Target:     "ip-descendants",
	SourceFunc: &models.FuncSource{Recv: "Inspector", Name: "DescendantsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (inspector *Inspector) bindData() {
	ip_fields, _ := core.FindByID(inspector, "ip-fields").(*inputs.PropertyGrid)
	ip_layout, _ := core.FindByID(inspector, "ip-layout").(*inputs.PropertyGrid)
	ip_features, _ := core.FindByID(inspector, "ip-features").(*inputs.PropertyGrid)
	ip_style, _ := core.FindByID(inspector, "ip-style").(*inputs.PropertyGrid)
	ip_descendants, _ := core.FindByID(inspector, "ip-descendants").(*inputs.PropertyGrid)

	// ip-fields ← InspectorIpFieldsDataset
	ip_fields.SetSource(inspector.FieldsSource())

	// ip-layout ← InspectorIpLayoutDataset
	ip_layout.SetSource(inspector.LayoutSource())

	// ip-features ← InspectorIpFeaturesDataset
	ip_features.SetSource(inspector.FeaturesSource())

	// ip-style ← InspectorIpStyleDataset
	ip_style.SetSource(inspector.StyleSource())

	// ip-descendants ← InspectorIpDescendantsDataset
	ip_descendants.SetSource(inspector.DescendantsSource())
}
