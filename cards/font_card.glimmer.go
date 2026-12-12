package cards

import (
	"image/color"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (fontCard *FontCard) Build() {
	fontCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	fontCard.SetFixedSize(200, 400)
	fc_head := inputs.NewContainer("fc-head")
	catalog.ApplyVariant(fc_head, "Container", "Plain")
	fc_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	role_name := inputs.NewLabel("role-name", "Role")
	fc_head.AddChild(role_name)
	fc_arch := inputs.NewLabel("fc-arch", "Text")
	fc_arch.Typography = theme.UITextStyleCaption
	fc_head.AddChild(fc_arch)
	fc_size_badge := inputs.NewLabel("fc-size-badge", "")
	fc_size_badge.Typography = theme.UITextStyleCaption
	fc_head.AddChild(fc_size_badge)
	fontCard.AddChild(fc_head)
	Label1 := inputs.NewLabel("Label1", "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Maecenas facilisis massa vehicula justo mattis...")
	Label1.SetSelectable(true)
	Label1.Typography = theme.UITextStyleLabel
	Label1.Wrap = true
	fontCard.AddChild(Label1)
	fc_stage := inputs.NewContainer("fc-stage")
	catalog.ApplyVariant(fc_stage, "Container", "Plain")
	fc_stage.SetLayout(layout.NewVerticalLayout(0))
	style_preview := inputs.NewLabel("style-preview", "Body text carries the main content of a panel, sized to stay comfortable at reading distance.")
	style_preview.SetSelectable(true)
	style_preview.Wrap = true
	fc_stage.AddChild(style_preview)
	fc_preview_btn := inputs.NewButton("fc-preview-btn", "Get started")
	catalog.ApplyVariant(fc_preview_btn, "Button", "Filled")
	fc_preview_btn.SetVisible(false)
	fc_stage.AddChild(fc_preview_btn)
	fc_preview_tip := inputs.NewContainer("fc-preview-tip")
	catalog.ApplyVariant(fc_preview_tip, "Container", "Plain")
	fc_preview_tip.SetLayout(layout.NewVerticalLayout(0))
	fc_preview_tip.SetVisible(false)
	fc_preview_tip_text := inputs.NewLabel("fc-preview-tip-text", "Edited 3 min ago")
	fc_preview_tip_text.TextColor = theme.ColorValue{Token: "InverseOnSurface"}
	fc_preview_tip.AddChild(fc_preview_tip_text)
	fc_stage.AddChild(fc_preview_tip)
	fc_preview_overline := inputs.NewLabel("fc-preview-overline", "SECTION LABEL")
	fc_preview_overline.SetVisible(false)
	fc_preview_overline.Typography = theme.UITextStyleOverline
	fc_stage.AddChild(fc_preview_overline)
	fc_preview_input := inputs.NewContainer("fc-preview-input")
	catalog.ApplyVariant(fc_preview_input, "Container", "Plain")
	fc_preview_input.SetLayout(layout.NewVerticalLayout(0))
	fc_preview_input.SetVisible(false)
	fc_preview_input_text := inputs.NewLabel("fc-preview-input-text", "Search components…")
	fc_preview_input_text.TextColor = theme.ColorValue{Token: "Outline"}
	fc_preview_input.AddChild(fc_preview_input_text)
	fc_stage.AddChild(fc_preview_input)
	fc_preview_code := editors.NewEditor("fc-preview-code", nil)
	fc_preview_code.SetVisible(false)
	fc_preview_code.SetEditable(false)
	fc_preview_code.SetVariant(theme.EditorPage)
	fc_stage.AddChild(fc_preview_code)
	fc_custom_host := inputs.NewContainer("fc-custom-host")
	catalog.ApplyVariant(fc_custom_host, "Container", "Plain")
	fc_custom_host.SetLayout(layout.NewVerticalLayout(0))
	fc_custom_host.SetVisible(false)
	fc_stage.AddChild(fc_custom_host)
	fontCard.AddChild(fc_stage)
	Container5 := inputs.NewContainer("Container5")
	catalog.ApplyVariant(Container5, "Container", "Plain")
	Container5.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(theme.GapUnitDefault), theme.Active().Tokens.Space(theme.GapUnitDefault)))
	NumberInput7 := inputs.NewNumberInput("NumberInput7")
	NumberInput7.Min = 0.1
	NumberInput7.Max = 10
	NumberInput7.Step = 0.25
	NumberInput7.Decimals = 2
	NumberInput7.SetLabel("Size")
	Container5.AddChild(NumberInput7)
	font_weight := inputs.NewNumberInput("font-weight")
	font_weight.Min = 100
	font_weight.Max = 900
	font_weight.Step = 100
	font_weight.SetLabel("Weight")
	Container5.AddChild(font_weight)
	NumberInput8 := inputs.NewNumberInput("NumberInput8")
	NumberInput8.Max = 100
	NumberInput8.Step = 4
	NumberInput8.Digits = 2
	NumberInput8.SetLabel("Top")
	Container5.AddChild(NumberInput8)
	NumberInput10 := inputs.NewNumberInput("NumberInput10")
	NumberInput10.Max = 100
	NumberInput10.Step = 4
	NumberInput10.Digits = 2
	NumberInput10.SetLabel("Bottom")
	Container5.AddChild(NumberInput10)
	line_spacing := inputs.NewNumberInput("line-spacing")
	line_spacing.SetVisible(false)
	line_spacing.Min = 0.8
	line_spacing.Max = 3
	line_spacing.Step = 0.05
	line_spacing.Decimals = 2
	line_spacing.SetLabel("Line Spacing")
	Container5.AddChild(line_spacing)
	fontCard.AddChild(Container5)
	Container6 := inputs.NewContainer("Container6")
	catalog.ApplyVariant(Container6, "Container", "Plain")
	Container6.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	FontPicker11 := inputs.NewFontPicker("FontPicker11")
	FontPicker11.SetOptions([]string{"Geist", "Roboto Serif", "Geist Mono", "Roboto Flex", "Montserrat", "Roboto Slab", "Roboto Mono", "Oswald", "Playfair Display", "Crimson Pro", "Dancing Script", "Caveat"})
	Container6.AddChild(FontPicker11)
	fontCard.AddChild(Container6)
	ColorField12 := inputs.NewColorField("ColorField12")
	fontCard.AddChild(ColorField12)

	// Wires
	NumberInput7.SubscribeChanged(func(v float64) { style_preview.SetFontSizeRem(v) })
	font_weight.SubscribeChanged(func(v float64) { style_preview.SetFontWeight(v) })
	FontPicker11.SubscribeChanged(func(v string) { style_preview.SetFontFamily(v) })
	ColorField12.SubscribeChanged(func(v color.RGBA) { style_preview.SetTextColor(v) })
	NumberInput10.SubscribeChanged(func(v float64) { style_preview.SetPaddingBottom(v) })
	NumberInput8.SubscribeChanged(func(v float64) { style_preview.SetPaddingTop(v) })
	FontPicker11.SubscribeChanged(func(_ string) { fontCard.markCodeStale() })
	font_weight.SubscribeChanged(func(_ float64) { fontCard.markCodeStale() })
	ColorField12.SubscribeChanged(func(_ color.RGBA) { fontCard.markCodeStale() })
	NumberInput7.SubscribeChanged(func(_ float64) { fontCard.markCodeStale() })
}
