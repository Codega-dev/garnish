package cards

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ConditionFieldsPanel is a Condition's Fields step ("Fields") in the
// binding dialog: which of the bound table's columns the condition offers,
// with kinds, plus a live preview over exactly that schema.
//
// Carved out of the condition wizard's Fields step; the wizard's Source is
// the shared panel now (tables only — a function source declares no column
// types).
//
// Each picked column is stored with the kind and enum values the schema
// reports at the moment of picking, so the generated page needs no schema at
// runtime.
//
// **invariant:** seeding gives a freshly bound table every offered column
// and never touches an authored list.
// **invariant:** mirroring the dataset onto the checkbox publishes nothing.
type ConditionFieldsPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	fields  *inputs.Checkbox
	hint    *inputs.Label
	preview *inputs.Condition

	// columns is the current offer, index-aligned with the checkbox
	// options, so a selection resolves to the column it shows.
	columns []BindColumn

	seeding bool
	changed core.Publisher[BindChange]
}

// NewConditionFieldsPanel builds the panel over env. Not nullary: a panel
// needs the host's services, so it is mounted by the binding dialog rather
// than dropped from the palette.
func NewConditionFieldsPanel(env BindEnv) *ConditionFieldsPanel {
	p := &ConditionFieldsPanel{BaseWidget: core.NewBaseWidget("condition-fields-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.fields, _ = core.FindByID(p, "ConditionFields").(*inputs.Checkbox)
	p.hint, _ = core.FindByID(p, "FieldsHint").(*inputs.Label)
	p.preview, _ = core.FindByID(p, "ConditionPreview").(*inputs.Condition)
	if p.fields != nil {
		p.fields.SubscribeChanged(func(sel []int) {
			if p.seeding {
				return
			}
			p.applyFields(sel)
		})
	}
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *ConditionFieldsPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *ConditionFieldsPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// table reports the bound query table, or "".
func (p *ConditionFieldsPanel) table() string { return p.env.table() }

// offeredColumns lists the table's columns the step offers, typed from the
// host schema; offline, the bare names stand in as text. Foreign keys and
// the row id are left out: comparing a row id means nothing to the person
// building the condition.
func (p *ConditionFieldsPanel) offeredColumns() []BindColumn {
	table := p.table()
	if table == "" {
		return nil
	}
	cols := p.env.schema(table)
	if len(cols) == 0 {
		for _, name := range p.env.columns(table) {
			cols = append(cols, BindColumn{Name: name})
		}
	}
	var out []BindColumn
	for _, c := range cols {
		if c.IsFK || c.Name == "id" {
			continue
		}
		out = append(out, c)
	}
	return out
}

// conditionKindOf maps a column to the kind a condition compares it as —
// the same classification the filter clause operators use, with an enum as
// a choice.
func conditionKindOf(c BindColumn) string {
	if c.Base == "enum" || len(c.EnumValues) > 0 {
		return models.SchemaKindChoice
	}
	switch conditionBaseGoType(c.Base) {
	case "int", "float64":
		return models.SchemaKindNumber
	case "bool":
		return models.SchemaKindFlag
	case "time.Time":
		return models.SchemaKindDate
	}
	return models.SchemaKindText
}

// conditionBaseGoType maps a DSL base to its Go scalar (mirrors the pages'
// dslBaseToGoType, which a card cannot import).
func conditionBaseGoType(base string) string {
	switch base {
	case "int":
		return "int"
	case "decimal":
		return "float64"
	case "bool":
		return "bool"
	case "date", "time", "timestamptz":
		return "time.Time"
	default:
		return "string"
	}
}

// conditionHumanize renders a field name as a label.
func conditionHumanize(field string) string {
	if field == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range field {
		if i == 0 && r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		} else if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// conditionFieldFor captures one column as a stored field.
func conditionFieldFor(c BindColumn) models.SchemaField {
	f := models.SchemaField{Field: c.Name, Label: conditionHumanize(c.Name), Kind: conditionKindOf(c)}
	if f.Kind == models.SchemaKindChoice {
		f.Options = append([]string(nil), c.EnumValues...)
	}
	return f
}

// SetDataset rebuilds the field list and the preview from ds.
func (p *ConditionFieldsPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	p.rebuildFields(ds)
	p.rebuildPreview(ds)
}

func (p *ConditionFieldsPanel) rebuildFields(ds *models.Dataset) {
	if p.fields == nil {
		return
	}
	p.columns = p.offeredColumns()
	labels := make([]string, len(p.columns))
	picked := map[string]bool{}
	if ds != nil && ds.Schema != nil {
		for _, f := range ds.Schema.Fields {
			picked[f.Field] = true
		}
	}
	sel := map[int]bool{}
	for i, c := range p.columns {
		labels[i] = fmt.Sprintf("%s — %s", conditionHumanize(c.Name), conditionKindOf(c))
		if picked[c.Name] {
			sel[i] = true
		}
	}
	p.seeding = true
	p.fields.Options = labels
	p.fields.Selected = sel
	p.fields.Repaint()
	p.seeding = false
	if p.fields != nil {
		p.fields.SetVisible(len(p.columns) > 0)
	}
	if p.hint == nil {
		return
	}
	switch {
	case ds == nil:
		p.hint.SetText("No table is bound — the condition's fields come from code (SetSchema). Pick a table in Source to choose them here.")
	case len(p.columns) == 0:
		p.hint.SetText("This table has no columns to compare (foreign keys and the row id are left out).")
	case len(p.env.schema(p.table())) == 0:
		p.hint.SetText("The server schema is unreachable, so every field is offered as text. Reopen this step once the server is up to capture numbers, dates and choices.")
	default:
		p.hint.SetText("Each field's kind decides the operators and the value editor the condition offers. A choice field's values are its enum's.")
	}
}

// Seed gives a freshly bound table every offered column, so the condition
// is usable before the author narrows it. Idempotent.
func (p *ConditionFieldsPanel) Seed(ds *models.Dataset) {
	if ds == nil || ds.Schema != nil {
		return
	}
	cols := p.offeredColumns()
	if len(cols) == 0 {
		return
	}
	spec := &models.SchemaSpec{}
	for _, c := range cols {
		spec.Fields = append(spec.Fields, conditionFieldFor(c))
	}
	ds.Schema = spec
}

// applyFields stores the checked columns, in table order, as the field list.
func (p *ConditionFieldsPanel) applyFields(sel []int) {
	ds := p.env.dataset(p.ds)
	if ds == nil {
		return
	}
	order := append([]int(nil), sel...)
	sort.Ints(order)
	spec := &models.SchemaSpec{}
	for _, i := range order {
		if i >= 0 && i < len(p.columns) {
			spec.Fields = append(spec.Fields, conditionFieldFor(p.columns[i]))
		}
	}
	ds.Schema = spec
	p.structural()
}

func (p *ConditionFieldsPanel) rebuildPreview(ds *models.Dataset) {
	if p.preview == nil {
		return
	}
	if ds == nil || ds.Schema == nil {
		p.preview.SetSchema(nil)
		return
	}
	p.preview.SetSchema(ds.Schema.Predicate())
}
