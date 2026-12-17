package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ticketDetails *TicketDetails) Build() {
	ticketDetails.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketDetails.SetStretch(1, 1)
	td_head := inputs.NewContainer("td-head")
	td_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	td_title := inputs.NewLabel("td-title", "Activate a ticket in the table to read it here.")
	td_title.SetSelectable(true)
	td_title.Typography = theme.UITextStyleTitle
	td_title.Wrap = true
	td_title.SetStretch(1, 0)
	td_head.AddChild(td_title)
	td_template := inputs.NewLabel("td-template", "")
	td_template.SetVisible(false)
	td_template.Typography = theme.UITextStyleCaption
	td_head.AddChild(td_template)
	ticketDetails.AddChild(td_head)
	td_meta := inputs.NewPropertyGrid("td-meta")
	td_meta.SetVisible(false)
	ticketDetails.AddChild(td_meta)
	td_status := inputs.NewContainer("td-status")
	td_status.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	td_status.SetVisible(false)
	td_loading := inputs.NewSkeleton("td-loading")
	td_loading.SetVisible(false)
	td_status.AddChild(td_loading)
	td_error := inputs.NewContainer("td-error")
	td_error.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	td_error.SetVisible(false)
	td_error_text := inputs.NewLabel("td-error-text", "")
	td_error_text.SetSelectable(true)
	td_error_text.Wrap = true
	td_error_text.SetStretch(1, 0)
	td_error.AddChild(td_error_text)
	td_error_retry := inputs.NewButton("td-error-retry", "Retry")
	td_error.AddChild(td_error_retry)
	td_status.AddChild(td_error)
	ticketDetails.AddChild(td_status)
	td_fields := inputs.NewContainer("td-fields")
	catalog.ApplyVariant(td_fields, "Container", "Plain")
	td_fields.SetLayout(layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketDetails.AddChild(td_fields)
	td_long := inputs.NewContainer("td-long")
	td_long.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketDetails.AddChild(td_long)
	td_description := editors.NewEditor("td-description", nil)
	td_description.SetVisible(false)
	td_description.SetEditable(false)
	td_description.SetVariant(theme.EditorPage)
	ticketDetails.AddChild(td_description)
	td_empty := inputs.NewAccordion("td-empty", "0 empty fields")
	td_empty.SetVisible(false)
	td_empty.SetExpanded(false)
	td_empty_list := inputs.NewLabel("td-empty-list", "")
	td_empty_list.SetSelectable(true)
	td_empty_list.Wrap = true
	td_empty.AddChild(td_empty_list)
	ticketDetails.AddChild(td_empty)

	ticketDetails.bindData()
}

// bindData wires this card's datasets to their widgets.
func (ticketDetails *TicketDetails) bindData() {
	td_long, _ := core.FindByID(ticketDetails, "td-long").(*inputs.Container)
	ticketDetails.longSrc = &inputs.SliceSource[detailSection]{
		Key: func(s detailSection) inputs.RowKey { return inputs.RowKey(s.Label) },
		Row: func(s detailSection) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(s.Label), Record: map[string]any{"label": s.Label, "text": s.Text}}
		},
	}
	if td_long == nil {
		return
	}
	td_long.SetSource(ticketDetails.longSrc, func() (core.Widget, func(data.Row)) {
		td_section := inputs.NewContainer("td-section")
		td_section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		td_section_title := inputs.NewLabel("td-section-title", "")
		td_section_title.Typography = theme.UITextStyleLabel
		td_section.AddChild(td_section_title)
		td_section_text := inputs.NewLabel("td-section-text", "")
		td_section_text.SetSelectable(true)
		td_section_text.Wrap = true
		td_section.AddChild(td_section_text)
		return td_section, func(r data.Row) {
			td_section_title.SetText(detailRowText(r.Record, "label"))
			td_section_text.SetText(detailRowText(r.Record, "text"))
		}
	})
}
