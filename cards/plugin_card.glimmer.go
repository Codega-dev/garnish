package cards

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/conditions"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (pluginCard *PluginCard) Build() {
	pluginCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Container3 := inputs.NewContainer("Container3")
	catalog.ApplyVariant(Container3, "Container", "Plain")
	Container3.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	Badge1 := inputs.NewBadge("Badge1")
	Container3.AddChild(Badge1)
	name := inputs.NewLabel("name", "<Plugin Name>")
	name.SetSelectable(true)
	Container3.AddChild(name)
	Spacer5 := inputs.NewSpacer("Spacer5")
	Container3.AddChild(Spacer5)
	version := inputs.NewLabel("version", "<version>")
	version.SetSelectable(true)
	Container3.AddChild(version)
	pluginCard.AddChild(Container3)
	accessBox := inputs.NewContainer("accessBox")
	accessBox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	accessBox.SetVisible(false)
	accessStatus := inputs.NewLabel("accessStatus", "")
	accessStatus.SetVisible(false)
	accessStatus.Typography = theme.UITextStyleCaption
	accessBox.AddChild(accessStatus)
	accessManifest := inputs.NewLabel("accessManifest", "")
	accessManifest.SetVisible(false)
	accessManifest.Typography = theme.UITextStyleCaption
	accessManifest.Wrap = true
	accessBox.AddChild(accessManifest)
	accessTemplates := inputs.NewLabel("accessTemplates", "")
	accessTemplates.SetVisible(false)
	accessTemplates.Typography = theme.UITextStyleCaption
	accessTemplates.Wrap = true
	accessBox.AddChild(accessTemplates)
	accessActions := inputs.NewContainer("accessActions")
	accessActions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessActions.SetVisible(false)
	btnEnableGroup := inputs.NewButton("btnEnableGroup", "Enable for group…")
	catalog.ApplyVariant(btnEnableGroup, "Button", "Outlined")
	btnEnableGroup.SetVisible(false)
	accessActions.AddChild(btnEnableGroup)
	btnOpenRequest := inputs.NewButton("btnOpenRequest", "View request")
	catalog.ApplyVariant(btnOpenRequest, "Button", "Text")
	btnOpenRequest.SetVisible(false)
	accessActions.AddChild(btnOpenRequest)
	accessBox.AddChild(accessActions)
	accessSync := inputs.NewLabel("accessSync", "")
	accessSync.SetVisible(false)
	accessSync.Typography = theme.UITextStyleCaption
	accessSync.Wrap = true
	accessBox.AddChild(accessSync)
	pluginCard.AddChild(accessBox)
	Chart1 := charts.NewChart("Chart1")
	catalog.ApplyVariant(Chart1, "Chart", "StepLine")
	Chart1.SetFixedSize(0, theme.Active().Tokens.Space(30))
	pluginCard.AddChild(Chart1)

	// Wires
	btnEnableGroup.SubscribeClicked(func() { pluginCard.requestEnable() })
	btnOpenRequest.SubscribeClicked(func() { pluginCard.openRequest() })

	// Data
	pluginCard.bindRecords()
	pluginCard.bindConditions()
}

// Record bindings — authored in the designer's Configure data wizard. Each binds a
// container (its Target) to one row; bindRecords wires its fields.
var PluginCardRecord = models.RecordBinding{
	Target: "pluginCard",
	Op:     ops.TableQuery{Field: "plugins"},
	Fields: []models.RecordFieldBinding{
		{Target: "name", Column: "name", Field: "Text"},
		{Target: "version", Column: "version", Field: "Text"},
	},
}

var Container3Record = models.RecordBinding{
	Target: "Container3",
	Op:     ops.TableQuery{Field: "plugins"},
	Fields: []models.RecordFieldBinding{
		{Target: "version", Column: "version"},
		{Target: "name", Column: "name"},
	},
}

// bindRecords wires this page's record-scope containers to their rows —
// generated from the Configure data wizard; re-generated on every save.
func (pluginCard *PluginCard) bindRecords() {
	// record binding skipped: record field "version": type Label has bindable properties — address one with Field (e.g. Field: "Text")
}

// garnish:generated record-setter
// SetRecordID points the "pluginCard" record scope at one row id — the seam a host uses
// when the id comes from outside this page (a list selection, a route, a
// caller). Empty clears the scope. Safe before the data section is wired.
func (pluginCard *PluginCard) SetRecordID(id string) {
	databinding.SetRecordID(pluginCard, id)
}

// garnish:generated record-setter
// SetRecord drives the "pluginCard" record scope from a row the caller already has,
// with no query of its own — what a bound container calls on each item it
// stamps. A nil row blanks the fields. Safe before the data section is wired.
func (pluginCard *PluginCard) SetRecord(row map[string]any) {
	databinding.SetRecordRow(pluginCard, row)
}

// garnish:generated record-setter
// SetContainer3RecordID points the "Container3" record scope at one row id — the seam a host uses
// when the id comes from outside this page (a list selection, a route, a
// caller). Empty clears the scope. Safe before the data section is wired.
func (pluginCard *PluginCard) SetContainer3RecordID(id string) {
	databinding.SetRecordID(core.FindByID(pluginCard, "Container3"), id)
}

// garnish:generated record-setter
// SetContainer3Record drives the "Container3" record scope from a row the caller already has,
// with no query of its own — what a bound container calls on each item it
// stamps. A nil row blanks the fields. Safe before the data section is wired.
func (pluginCard *PluginCard) SetContainer3Record(row map[string]any) {
	databinding.SetRecordRow(core.FindByID(pluginCard, "Container3"), row)
}

// Field conditions — authored in the designer's inspector. Each lists one
// field's condition → value rows (first match wins; the field's own value is
// the otherwise); bindConditions evaluates them.
var PluginCardBadge1IconConditions = models.FieldConditions{
	Target: "Badge1",
	Field:  "Icon",
	Rows: []catalog.Conditional{
		{When: `v2:{"op":"eq","ref":"record.status","val":"true"}`, Value: "check_circle"},
	},
}

// bindConditions evaluates this page's field conditions — generated from the
// inspector; re-generated on every save.
func (pluginCard *PluginCard) bindConditions() {
	wBadge1, _ := core.FindByID(pluginCard, "Badge1").(*inputs.Badge)
	wContainer3, _ := core.FindByID(pluginCard, "Container3").(*inputs.Container)
	condResolve0 := func(ref string) any {
		switch ref {
		case "record.status":
			return databinding.RecordValueFor(wContainer3, "status")
		}
		return nil
	}
	var condSet0 conditions.Set
	if wBadge1 != nil {
		if f, _ := conditions.Bind(wBadge1, "Badge", "Icon", PluginCardBadge1IconConditions.Rows); f != nil {
			condSet0 = append(condSet0, f)
		}
	}
	notify := func() {
		condSet0.Eval(condResolve0)
	}
	databinding.SubscribeRecordChanged(wContainer3, notify)
	notify()
}
