package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ticketDetails *TicketDetails) Build() {
	ticketDetails.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketDetails.SetStretch(1, 1)
	td_head := inputs.NewContainer("td-head")
	catalog.ApplyVariant(td_head, "Container", "Plain")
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
	td_meta := inputs.NewContainer("td-meta")
	catalog.ApplyVariant(td_meta, "Container", "Plain")
	td_meta.SetLayout(layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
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
	catalog.ApplyVariant(td_long, "Container", "Plain")
	td_long.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	td_long.SetVisible(false)
	ticketDetails.AddChild(td_long)
	td_description_heading := inputs.NewLabel("td-description-heading", "Description")
	td_description_heading.SetVisible(false)
	td_description_heading.Typography = theme.UITextStyleSubtitle
	ticketDetails.AddChild(td_description_heading)
	td_description := editors.NewEditor("td-description", nil)
	td_description.SetVisible(false)
	td_description.SetEditable(false)
	td_description.SetVariant(theme.EditorPage)
	td_description.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(1), Right: 0, Bottom: theme.Active().Tokens.Space(1)}})
	ticketDetails.AddChild(td_description)
	td_empty := inputs.NewAccordion("td-empty", "0 empty fields")
	td_empty.SetVisible(false)
	td_empty.SetExpanded(false)
	td_empty_list := inputs.NewLabel("td-empty-list", "")
	td_empty_list.SetSelectable(true)
	td_empty_list.Wrap = true
	td_empty.AddChild(td_empty_list)
	ticketDetails.AddChild(td_empty)

	// Wires
	td_error_retry.SubscribeClicked(func() { ticketDetails.retryFetch() })

	ticketDetails.bindData()
}

// bindData wires this card's datasets to their widgets.
func (ticketDetails *TicketDetails) bindData() {
	td_meta, _ := core.FindByID(ticketDetails, "td-meta").(*inputs.Container)
	ticketDetails.metaSrc = &inputs.SliceSource[detailRow]{
		Key: func(r detailRow) inputs.RowKey { return inputs.RowKey(r.Label) },
		Row: func(r detailRow) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(r.Label), Record: map[string]any{"label": r.Label, "value": r.Value}}
		},
	}
	if td_meta != nil {
		td_meta.SetSource(ticketDetails.metaSrc, func() (core.Widget, func(data.Row)) {
			td_meta_cell := inputs.NewContainer("td-meta-cell")
			catalog.ApplyVariant(td_meta_cell, "Container", "Plain")
			td_meta_cell.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
			td_meta_label := inputs.NewLabel("td-meta-label", "")
			td_meta_label.Typography = theme.UITextStyleLabel
			td_meta_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
			td_meta_cell.AddChild(td_meta_label)
			td_meta_value := inputs.NewLabel("td-meta-value", "")
			td_meta_value.SetSelectable(true)
			td_meta_value.Wrap = true
			td_meta_value.SetStretch(1, 0)
			td_meta_cell.AddChild(td_meta_value)
			return td_meta_cell, func(r data.Row) {
				td_meta_label.SetText(detailRowText(r.Record, "label"))
				td_meta_value.SetText(detailRowText(r.Record, "value"))
			}
		})
	}

	td_fields, _ := core.FindByID(ticketDetails, "td-fields").(*inputs.Container)
	ticketDetails.fieldSrc = &inputs.SliceSource[detailRow]{
		Key: func(r detailRow) inputs.RowKey { return inputs.RowKey(r.Label) },
		Row: func(r detailRow) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(r.Label), Record: map[string]any{"label": r.Label, "value": r.Value}}
		},
	}
	if td_fields != nil {
		td_fields.SetSource(ticketDetails.fieldSrc, func() (core.Widget, func(data.Row)) {
			td_field := inputs.NewContainer("td-field")
			catalog.ApplyVariant(td_field, "Container", "Plain")
			td_field.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
			td_field_label := inputs.NewLabel("td-field-label", "")
			td_field_label.Typography = theme.UITextStyleLabel
			td_field_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
			td_field.AddChild(td_field_label)
			td_field_value := inputs.NewLabel("td-field-value", "")
			td_field_value.SetSelectable(true)
			td_field_value.Wrap = true
			td_field_value.SetStretch(1, 0)
			td_field.AddChild(td_field_value)
			return td_field, func(r data.Row) {
				td_field_label.SetText(detailRowText(r.Record, "label"))
				td_field_value.SetText(detailRowText(r.Record, "value"))
			}
		})
	}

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
		catalog.ApplyVariant(td_section, "Container", "Plain")
		td_section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		td_section_title := inputs.NewLabel("td-section-title", "")
		td_section_title.Typography = theme.UITextStyleSubtitle
		td_section.AddChild(td_section_title)
		td_section_text := editors.NewEditor("td-section-text", editors.MarkdownFlavor{})
		td_section_text.SetEditable(false)
		td_section_text.SetVariant(theme.EditorPage)
		td_section_text.SetStyle(&render.Style{Padding: render.Box{Left: 0, Top: theme.Active().Tokens.Space(1), Right: 0, Bottom: theme.Active().Tokens.Space(1)}})
		td_section.AddChild(td_section_text)
		return td_section, func(r data.Row) {
			td_section_title.SetText(detailRowText(r.Record, "label"))
			td_section_text.SetSource(detailRowText(r.Record, "text"))
		}
	})
}
