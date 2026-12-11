package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// BindRowProvenance names who chose the row's field: a person (solid dot,
// re-seeding never overwrites it), the dialog's guess (hollow dot,
// re-seeding may refill it), or nothing yet.
type BindRowProvenance int

const (
	// BindProvNone shows no dot — no field is picked.
	BindProvNone BindRowProvenance = iota
	// BindProvExplicit shows a solid dot — a person chose this field.
	BindProvExplicit
	// BindProvSeeded shows a hollow dot — the dialog guessed it.
	BindProvSeeded
)

// BindRowVariant selects the row's container: Outlined (SurfaceHighest with
// an Outline border), Bare (transparent, for rows inside an already-outlined
// card), or Filled (the none-entry, whose element hides downstream).
// Outlined and Bare lay out to the same height — the row box carries one
// fixed inner padding whatever the variant — and differ only in the ring.
type BindRowVariant int

const (
	// BindRowOutlined is the default freestanding row.
	BindRowOutlined BindRowVariant = iota
	// BindRowBare is for rows nested in an outlined card — no second ring.
	BindRowBare
	// BindRowFilled is the none-entry row.
	BindRowFilled
)

// BindOption is one field the row's menu offers. An empty Value is the
// none-entry: picking it hides the element downstream rather than clearing
// a string. Unresolvable marks a kept binding whose field no longer
// resolves in the source — it renders under a "not in source" group,
// never cleared behind the author's back.
type BindOption struct {
	Value        string
	Label        string
	TypeChip     string
	Unresolvable bool
}

// BindRow binds one role to one field: a role-label gutter, the picked
// value, a type chip, a provenance dot, and the field menu the row owns.
// It is a thin composite over stock widgets (Container + Labels + a Text
// Button opening an inputs.Menu), so it carries behaviour none of them has
// alone: seeded-vs-explicit provenance, required rows without a none-entry,
// and kept-but-marked unresolvable picks.
//
// **invariant:** SetOptions/SetSelected never publish — seeding the row
// while a wizard rebuilds must not read as an author edit. Only a menu
// pick publishes.
type BindRow struct {
	*core.BaseWidget

	box      *inputs.Container
	role     *inputs.Label
	value    *inputs.Label
	chip     *inputs.Label
	prov     *inputs.Label
	menuBtn  *inputs.Button
	variant  BindRowVariant
	required bool
	mismatch bool

	options  []BindOption
	selected string
	seedProv BindRowProvenance

	changed core.Publisher[string]
}

// NewBindRow builds the row. Nullary-plus-id so hosts can embed it like
// any designer-authored control; the host drives it via the setters.
func NewBindRow(id string) *BindRow {
	b := &BindRow{BaseWidget: core.NewBaseWidget(id)}
	b.Build()
	b.wire()
	return b
}

// SubscribeChanged registers fn for author menu picks; returns unsubscribe.
func (b *BindRow) SubscribeChanged(fn func(string)) func() {
	return b.changed.Subscribe(fn)
}

func (b *BindRow) wire() {
	b.box, _ = core.FindByID(b, "bind-box").(*inputs.Container)
	b.role, _ = core.FindByID(b, "bind-role").(*inputs.Label)
	b.value, _ = core.FindByID(b, "bind-value").(*inputs.Label)
	b.chip, _ = core.FindByID(b, "bind-chip").(*inputs.Label)
	b.prov, _ = core.FindByID(b, "bind-prov").(*inputs.Label)
	b.menuBtn, _ = core.FindByID(b, "bind-menu").(*inputs.Button)
	if b.menuBtn != nil {
		b.menuBtn.SubscribeClicked(b.openMenu)
	}
	b.refresh()
}

// SetVariant switches the row's container: Outlined, Plain (Bare), Filled.
func (b *BindRow) SetVariant(v BindRowVariant) {
	b.variant = v
	if b.box == nil {
		return
	}
	switch v {
	case BindRowBare:
		catalog.ApplyVariant(b.box, "Container", "Plain")
	case BindRowFilled:
		catalog.ApplyVariant(b.box, "Container", "Filled")
	default:
		catalog.ApplyVariant(b.box, "Container", "Outlined")
	}
	b.box.Repaint()
}

// SetRole sets the gutter label ("Heading", "Lane", "arg id").
func (b *BindRow) SetRole(role string) {
	if b.role != nil {
		b.role.SetText(role)
	}
}

// SetRequired removes the none-entry: a required role always binds a field.
func (b *BindRow) SetRequired(required bool) { b.required = required }

// Required reports whether the row has no none-entry.
func (b *BindRow) Required() bool { return b.required }

// SetOptions replaces the menu's field list without publishing.
func (b *BindRow) SetOptions(options []BindOption) {
	b.options = options
	b.refresh()
}

// SetSelected picks value without publishing; unknown values are kept and
// marked (mismatch) rather than cleared.
func (b *BindRow) SetSelected(value string) {
	b.selected = value
	b.refresh()
}

// Selected returns the picked field value ("", none-entry, when unset).
func (b *BindRow) Selected() string { return b.selected }

// SetProvenance sets the seed dot for the current pick.
func (b *BindRow) SetProvenance(p BindRowProvenance) {
	b.seedProv = p
	b.refresh()
}

// Provenance returns the current seed dot.
func (b *BindRow) Provenance() BindRowProvenance { return b.seedProv }

// SetMismatch marks the pick as type-mismatched but kept: the target
// ignores it while the row keeps showing it.
func (b *BindRow) SetMismatch(mismatch bool) {
	b.mismatch = mismatch
	b.refresh()
}

// SetEnabled forwards to the menu button — a disabled row is inert and
// drops any mismatch tone (no-dead-controls: it must not shout about what
// it will not let anyone fix).
func (b *BindRow) SetEnabled(enabled bool) {
	if b.menuBtn != nil {
		b.menuBtn.SetEnabled(enabled)
	}
}

func (b *BindRow) labelFor(value string) (string, string, bool) {
	for _, o := range b.options {
		if o.Value == value {
			return o.Label, o.TypeChip, o.Unresolvable
		}
	}
	return "", "", true
}

func (b *BindRow) refresh() {
	if b.value == nil {
		return
	}
	if b.selected == "" {
		b.value.SetText("— none —")
	} else if label, _, unknown := b.labelFor(b.selected); unknown {
		b.value.SetText(b.selected)
	} else if label != "" {
		b.value.SetText(label)
	} else {
		b.value.SetText(b.selected)
	}
	if b.chip != nil {
		switch {
		case b.selected == "":
			b.chip.SetText("")
		case b.mismatch:
			b.chip.SetText("mismatch")
		default:
			_, chip, unknown := b.labelFor(b.selected)
			if unknown {
				b.chip.SetText("not in source")
			} else {
				b.chip.SetText(chip)
			}
		}
	}
	if b.prov != nil {
		switch b.seedProv {
		case BindProvExplicit:
			b.prov.SetText("●")
		case BindProvSeeded:
			b.prov.SetText("○")
		default:
			b.prov.SetText("")
		}
	}
}

func (b *BindRow) openMenu() {
	items := make([]menus.MenuItem, 0, len(b.options)+1)
	if !b.required {
		items = append(items, menus.MenuItem{
			Label:   "— none —",
			OnClick: func() { b.pick("") },
		})
		items = append(items, menus.MenuItem{})
	}
	for _, o := range b.options {
		if o.Unresolvable {
			continue
		}
		opt := o
		label := opt.Label
		if label == "" {
			label = opt.Value
		}
		items = append(items, menus.MenuItem{
			Label:   label,
			OnClick: func() { b.pick(opt.Value) },
		})
	}
	kept := false
	for _, o := range b.options {
		if !o.Unresolvable {
			continue
		}
		if !kept {
			items = append(items, menus.MenuItem{})
			kept = true
		}
		opt := o
		label := opt.Label
		if label == "" {
			label = opt.Value
		}
		items = append(items, menus.MenuItem{
			Label:   label + " (not in source)",
			OnClick: func() { b.pick(opt.Value) },
		})
	}
	if sel := b.selected; sel != "" {
		if _, _, unknown := b.labelFor(sel); unknown {
			items = append(items, menus.MenuItem{})
			items = append(items, menus.MenuItem{
				Label:   sel + " (not in source)",
				OnClick: func() { b.pick(sel) },
			})
		}
	}
	m := inputs.NewMenu(b.ID()+"-menu", items)
	if b.menuBtn != nil {
		m.ShowAnchored(b.menuBtn)
		return
	}
	m.ShowAnchored(b)
}

func (b *BindRow) pick(value string) {
	b.selected = value
	b.seedProv = BindProvExplicit
	b.mismatch = false
	b.refresh()
	b.changed.Publish(value)
}
