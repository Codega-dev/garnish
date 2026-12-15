package pages

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (onClickSection *OnClickSection) Build() {
	onClickSection.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_onclick_hdr := inputs.NewLabel("ip_onclick_hdr", "On click")
	onClickSection.AddChild(ip_onclick_hdr)
	ed_fld_onClick := inputs.NewComboBox("ed_fld_onClick", []string{})
	ed_fld_onClick.SetComboVariant(inputs.ComboFreeSolo)
	onClickSection.AddChild(ed_fld_onClick)
	ip_onclick_rows := inputs.NewContainer("ip_onclick_rows")
	ip_onclick_rows.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_onclick_row := inputs.NewContainer("ip_onclick_row")
	ip_onclick_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_onclick_v := inputs.NewLabel("ip_onclick_v", "")
	ip_onclick_v.SetStretch(1, 0)
	ip_onclick_row.AddChild(ip_onclick_v)
	ip_onclick_del := inputs.NewButton("ip_onclick_del", "")
	catalog.ApplyVariant(ip_onclick_del, "Button", "Icon")
	ip_onclick_del.SetIconName("delete")
	ip_onclick_del.SetTooltip("Remove")
	ip_onclick_row.AddChild(ip_onclick_del)
	ip_onclick_rows.AddChild(ip_onclick_row)
	onClickSection.AddChild(ip_onclick_rows)

	// Wires
	ed_fld_onClick.SubscribeChanged(func(v inputs.ComboChangeEvent) { onClickSection.OnPicked(v) })

	// Data
	onClickSection.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var OnClickSectionRowsDataset = models.Dataset{
	Name:       "onclick_rows",
	Target:     "ip_onclick_rows",
	SourceFunc: &models.FuncSource{Recv: "OnClickSection", Name: "ChosenSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "ip_onclick_v", Column: "value", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "ip_onclick_del", Signal: "Clicked", Method: "RemoveChosen", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (onClickSection *OnClickSection) bindData() {
	ip_onclick_rows, _ := core.FindByID(onClickSection, "ip_onclick_rows").(*inputs.Container)

	// ip_onclick_rows ← OnClickSectionRowsDataset
	ip_onclick_rows.SetSource(onClickSection.ChosenSource(), func() (core.Widget, func(data.Row)) {
		ip_onclick_row := inputs.NewContainer("ip_onclick_row")
		ip_onclick_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		ip_onclick_v := inputs.NewLabel("ip_onclick_v", "")
		ip_onclick_v.SetStretch(1, 0)
		ip_onclick_row.AddChild(ip_onclick_v)
		ip_onclick_del := inputs.NewButton("ip_onclick_del", "")
		catalog.ApplyVariant(ip_onclick_del, "Button", "Icon")
		ip_onclick_del.SetIconName("delete")
		ip_onclick_del.SetTooltip("Remove")
		ip_onclick_row.AddChild(ip_onclick_del)
		var rowData data.Row
		ip_onclick_del.SubscribeClicked(func() { onClickSection.RemoveChosen(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(ip_onclick_v, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
		return ip_onclick_row, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
