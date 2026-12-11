package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// ContainerBindPanel is a Container's Bind step ("Template") in the binding
// dialog: which project widget stamps each row (the host's template picker,
// attached like the graph panel's) and which source field fills it — the
// first field mapping the inspector then refines per widget.
//
// Carved out of the container wizard's Widget step; the wizard's Source and
// Filter are the shared panels now, and its Actions step is the shell's
// shared row-behaviour body.
//
// **invariant:** seeding proposes the first source field for the template and
// never touches an authored mapping.
// **invariant:** mirroring the dataset onto the combos publishes nothing.
type ContainerBindPanel struct {
	*core.BaseWidget

	env BindEnv
	ds  *models.Dataset

	widgetCombo *inputs.ComboBox
	widgetOpts  *data.Strings
	widgetHelp  *inputs.Label
	fieldSlot   SlotPicker
	fieldHelp   *inputs.Label
	hint        *inputs.Label

	template TemplatePicker

	seeding bool
	changed core.Publisher[BindChange]
}

// NewContainerBindPanel builds the panel over env. Not nullary: a panel needs
// the host's services, so it is mounted by the binding dialog rather than
// dropped from the palette.
func NewContainerBindPanel(env BindEnv) *ContainerBindPanel {
	p := &ContainerBindPanel{BaseWidget: core.NewBaseWidget("container-bind-panel"), env: env}
	p.Build()
	p.SetStretch(1, 1)
	p.widgetCombo, _ = core.FindByID(p, "ContainerWidgetCombo").(*inputs.ComboBox)
	p.widgetOpts = data.NewStrings()
	if p.widgetCombo != nil {
		p.widgetCombo.SetSource(p.widgetOpts)
	}
	p.widgetHelp, _ = core.FindByID(p, "ContainerWidgetHelp").(*inputs.Label)
	p.fieldSlot = env.slotFor(p, "ContainerField", "Field", true)
	p.fieldHelp, _ = core.FindByID(p, "ContainerFieldHelp").(*inputs.Label)
	p.hint, _ = core.FindByID(p, "ContainerHint").(*inputs.Label)
	onSlotPick(p.fieldSlot, func(v string) { p.applyField(v) })
	return p
}

// SubscribeChanged registers fn for every edit; returns an unsubscribe.
func (p *ContainerBindPanel) SubscribeChanged(fn func(BindChange)) func() {
	return p.changed.Subscribe(fn)
}

func (p *ContainerBindPanel) structural() { p.changed.Publish(BindChange{Structural: true}) }

// WidgetCombo and WidgetHelp are the row-widget picker's authored controls,
// for the host's TemplatePicker to attach to.
func (p *ContainerBindPanel) WidgetCombo() *inputs.ComboBox { return p.widgetCombo }

// WidgetOptions is the row-widget combo's option list; a host fills it,
// never the combo.
func (p *ContainerBindPanel) WidgetOptions() *data.Strings { return p.widgetOpts }

// WidgetHelp is the caption under the row-widget picker.
func (p *ContainerBindPanel) WidgetHelp() *inputs.Label { return p.widgetHelp }

// AttachTemplate embeds the host's template picker; SetDataset rebuilds it.
func (p *ContainerBindPanel) AttachTemplate(t TemplatePicker) { p.template = t }

// templateID is the row template's bind target: the first leaf under the
// container's first child — the same widget the shell's field toggle binds
// (bindable widgets are leaves; the template root rarely carries inputs).
func (p *ContainerBindPanel) templateID() string {
	n := p.env.node()
	if n == nil || len(n.Children) == 0 {
		return ""
	}
	c := &n.Children[0]
	for len(c.Children) > 0 {
		c = &c.Children[0]
	}
	return c.ID
}

// fields lists the bound source's fields.
func (p *ContainerBindPanel) fields() []string {
	if f := p.env.sourceFields(); len(f) > 0 {
		return f
	}
	return nil
}

// boundField reads the template's bound column, or "".
func (p *ContainerBindPanel) boundField(ds *models.Dataset) string {
	if ds == nil {
		return ""
	}
	tid := p.templateID()
	for _, b := range ds.ItemBindings {
		if b.Target == tid && b.Column != "" {
			return b.Column
		}
	}
	return ""
}

// SetDataset rebuilds the template picker, the field slot and the help from ds.
func (p *ContainerBindPanel) SetDataset(ds *models.Dataset) {
	p.ds = ds
	if p.template != nil {
		p.template.Rebuild(ds)
	}
	fields := p.fields()
	cur := p.boundField(ds)
	rebuildSlot(p.fieldSlot, cur, fields, p.env.chips(p.env.table()))
	setLabel(p.fieldHelp, p.fieldHelpText(ds, fields, cur))
	setLabel(p.hint, p.hintText(ds))
}

func (p *ContainerBindPanel) fieldHelpText(ds *models.Dataset, fields []string, cur string) string {
	switch {
	case ds == nil:
		return "Pick a data source first — its fields fill the template."
	case len(fields) == 0:
		return "This source declares no fields."
	case cur == "":
		return "Pick one field — the template's first widget shows it; the rest map in the inspector."
	default:
		return "The template's first widget shows this field; the rest map in the inspector."
	}
}

func (p *ContainerBindPanel) hintText(ds *models.Dataset) string {
	if ds == nil {
		return ""
	}
	if p.templateID() == "" {
		return "Pick the row widget first — it becomes the container's template."
	}
	return ""
}

// Snap records the pre-seed field so a fresh seed reads hollow.
func (p *ContainerBindPanel) Snap(ds *models.Dataset) {
	snapSlot(p.fieldSlot, p.boundField(ds))
}

// Seed proposes the first source field for the template; an authored mapping
// stays.
func (p *ContainerBindPanel) Seed(ds *models.Dataset) {
	if ds == nil {
		return
	}
	tid := p.templateID()
	if tid == "" {
		return
	}
	for _, b := range ds.ItemBindings {
		if b.Target == tid {
			return
		}
	}
	fields := p.fields()
	if len(fields) == 0 {
		return
	}
	ds.ItemBindings = append(ds.ItemBindings, models.RecordFieldBinding{Target: tid, Column: fields[0]})
}

// applyField records the picked field as the template's column.
func (p *ContainerBindPanel) applyField(field string) {
	if p.seeding {
		return
	}
	ds := p.env.dataset(p.ds)
	if ds == nil || field == "" {
		return
	}
	tid := p.templateID()
	if tid == "" {
		return
	}
	for i := range ds.ItemBindings {
		if ds.ItemBindings[i].Target == tid {
			if ds.ItemBindings[i].Column == field {
				return
			}
			ds.ItemBindings[i].Column = field
			ds.ItemBindings[i].Func = nil
			p.structural()
			return
		}
	}
	ds.ItemBindings = append(ds.ItemBindings, models.RecordFieldBinding{Target: tid, Column: field})
	p.structural()
}
