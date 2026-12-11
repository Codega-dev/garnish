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
func (gpuRuleForm *GpuRuleForm) Build() {
	gpuRuleForm.SetLayout(layout.NewVerticalLayout(0))
	gpu_rule_form := inputs.NewContainer("gpu-rule-form")
	catalog.ApplyVariant(gpu_rule_form, "Container", "Outlined")
	gpu_rule_form.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	gpu_rule_title := inputs.NewLabel("gpu-rule-title", "New rule")
	gpu_rule_title.Typography = theme.UITextStyleSubtitle
	gpu_rule_form.AddChild(gpu_rule_title)
	gpu_rule_kind := inputs.NewComboBox("gpu-rule-kind", []string{"any kind", "training", "eval", "inference"})
	catalog.ApplyVariant(gpu_rule_kind, "ComboBox", "Outlined")
	gpu_rule_kind.SetLabel("Kind")
	gpu_rule_form.AddChild(gpu_rule_kind)
	gpu_rule_pattern := inputs.NewTextInput("gpu-rule-pattern")
	catalog.ApplyVariant(gpu_rule_pattern, "TextInput", "Outlined")
	gpu_rule_pattern.SetHelperText("glob, e.g. code-*")
	gpu_rule_pattern.SetLabel("Skill pattern")
	gpu_rule_form.AddChild(gpu_rule_pattern)
	gpu_rule_lane := inputs.NewComboBox("gpu-rule-lane", []string{"cpu", "gpu", "cloud", "small"})
	catalog.ApplyVariant(gpu_rule_lane, "ComboBox", "Outlined")
	gpu_rule_lane.SetLabel("Lane")
	gpu_rule_form.AddChild(gpu_rule_lane)
	gpu_rule_target := inputs.NewComboBox("gpu-rule-target", []string{"lane default"})
	catalog.ApplyVariant(gpu_rule_target, "ComboBox", "Outlined")
	gpu_rule_target.SetLabel("Target resource")
	gpu_rule_form.AddChild(gpu_rule_target)
	gpu_rule_tier := inputs.NewComboBox("gpu-rule-tier", []string{"no override", "bugs", "coverage", "conformance", "backburner"})
	catalog.ApplyVariant(gpu_rule_tier, "ComboBox", "Outlined")
	gpu_rule_tier.SetLabel("Tier")
	gpu_rule_form.AddChild(gpu_rule_tier)
	gpu_rule_vram := inputs.NewNumberInput("gpu-rule-vram")
	catalog.ApplyVariant(gpu_rule_vram, "NumberInput", "Outlined")
	gpu_rule_vram.SetLabel("VRAM estimate (MB)")
	gpu_rule_form.AddChild(gpu_rule_vram)
	gpu_rule_save := inputs.NewButton("gpu-rule-save", "Save")
	catalog.ApplyVariant(gpu_rule_save, "Button", "Filled")
	gpu_rule_form.AddChild(gpu_rule_save)
	gpu_rule_delete := inputs.NewButton("gpu-rule-delete", "Delete")
	catalog.ApplyVariant(gpu_rule_delete, "Button", "Text")
	gpu_rule_form.AddChild(gpu_rule_delete)
	gpuRuleForm.AddChild(gpu_rule_form)
}

// Binding ledger, in design_build's format. The target options are the
// machine's cards, which the host page lists through SetTargets from the
// gpu.queue reply — there is no omni table behind them.
//
//   - gpu-rule-target: bind "options" to gpuQueue.resources.name (listed by SetTargets; "lane default" always leads)
