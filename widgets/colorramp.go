package widgets

import (
	"image/color"
	"strconv"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

const (
	// colorRampW is wide enough for the longest role name a family generates
	// ("Inverse Primary Disabled") at the Button type scale, plus the trailing
	// edit affordance. Narrower than this and the captions ellipsize, which is
	// what makes a ramp read as a stack of anonymous colour blocks.
	colorRampW = 280
	// colorRampRowH is the height of every swatch — the same for the Base, a
	// derived tone, and an independent tone. A ramp is a specimen, so its rows
	// read one uniform size wherever it is hosted; the tier is conveyed by border
	// weight and the "Base" badge, not by a taller row. Rows never stretch to fill
	// a tall host: a family with few tones stays compact rather than ballooning.
	colorRampRowH = 30
)

// ColorRampStop is one swatch in a ColorRamp. Every stop is the same size and
// sits in one flat column — no group container, no divider caption — so its role
// is read from its own affordance, not from where it is boxed:
//
//   - Seed (Seed=true, Editable): the family's authored base — a 2px accent
//     border, a trailing edit pencil, and a "Base" badge.
//   - Independent (Editable, not Seed): an editable tone that changes only itself
//     (no cascade) — a 1px outline and a trailing edit pencil.
//   - Derived (neither): computed, read-only — a hairline border, no pencil.
//
// Every stop draws its name over the fill (in On) and carries Usage as a tooltip.
// Stops render in the order given; a Child stop is indented under the tone above
// it.
type ColorRampStop struct {
	Color    color.RGBA
	Label    string     // caption drawn over the fill in On
	Usage    string     // hover tooltip: where this tone is consumed / how derived
	On       color.RGBA // caption colour, drawn over the fill
	HasOn    bool       // whether On is meaningful
	Editable bool       // clicking opens the picker (seed and independent stops)
	Seed     bool       // the family seed: drives the ramp; strongest affordance
	Key      string     // identity for an independent edit (Seed edits use the base signal)
	// State marks an interaction-state sliver (Hover / Pressed / Disabled) of
	// the tone above it. States render indented and shorter than a resting
	// fill, so a family reads as tones-with-states rather than a flat list.
	// Deprecated: interaction states are no longer separate slivers — a Reactive
	// swatch shows them live instead. Retained only so the layout code that reads
	// it stays valid; no caller sets it.
	State bool
	// Reactive marks a swatch that is a real interactive fill: instead of the old
	// Hover / Pressed / Disabled sliver cards, the swatch itself reacts — it shows
	// the hover tint on hover, the pressed tint while held, and (once clicked) the
	// active tint, and follows the ramp's disabled-preview toggle. Set on the same
	// tones that used to generate state slivers (the seed and each genuine fill).
	Reactive bool
	// Child marks a nested sub-row belonging to the tone immediately above it —
	// e.g. the paired On colour of a status role. Like a State sliver it renders
	// indented and shares its parent's tier grouping, but it is a full-height
	// resting tone and may be Editable with its own pencil (a State never is).
	Child bool
	// BadgeBg / BadgeFg colour the seed's "Base" chip (fill / text). Set only on
	// the Seed stop.
	BadgeBg color.RGBA
	BadgeFg color.RGBA
}

// StopEdit reports an independent stop's committed colour, keyed by its Key so
// the host can route the edit to the matching token without a cascade.
type StopEdit struct {
	Key   string
	Color color.RGBA
}

// ColorRamp is a garnish-only vertical column of swatches for one M3 colour
// family — the authored Base and its derived role tones — in one flat, uniform
// stack, each captioned with its role name in the fill's on-colour (Primary,
// Surface, Low, High, …) so the ramp documents how every tone is used. There are
// no group containers or divider captions: a stop's role reads from its own
// border (2px accent seed / 1px outline editable / hairline derived) and pencil.
//
// Interaction states are not separate swatches: a Reactive fill shows them live —
// its hover tint on hover, its pressed tint while held, its active tint once
// clicked — and a per-ramp Switch previews the disabled fill of every reacting
// swatch.
//
// The pencil on the Seed and any independent stop opens the
// [inputs.ColorPickerDialog]; a click on a Reactive swatch body instead makes it
// the active tone. Derived stops are read-only (recomputed from the Base), so a
// viewer can audit every shade a family produces.
//
// Like ColorPair it lives in garnish, not glimmer: a colour *family* (a seed
// and the tones derived from it) is a theme-authoring concept, not a framework
// primitive. The swatches and caption are token-styled glimmer widgets — there
// is no bespoke colour painting here.
//
// The child tree is declared in colorramp.glimmer.go: the frame, the family
// header and the disabled-preview switch, plus a stops host the ramp feeds
// through SetSource. Each stop stamps as a ColorRampSwatch card
// (colorramp_swatch.glimmer.go) bound by SetStops; the ramp keeps only its
// hand-written Layout (swatch placement is the widget's own geometry).
//
// **invariant:** at most one stop is the Seed; only it publishes via
// SubscribeBaseChanged and only its edit cascades to the derived tones.
// **invariant:** every Editable stop opens the picker on click; a Seed edit
// publishes via SubscribeBaseChanged, an independent edit via
// SubscribeIndependentEdited (keyed), each once per committed pick.
type ColorRamp struct {
	*core.BaseWidget

	stops      []ColorRampStop
	stopBoxes  []*core.BaseWidget
	stopLabels []*inputs.Label  // per-stop caption (nil where unlabeled)
	editBtns   []*inputs.Button // per-stop edit icon button (nil on read-only stops)
	editableAt int              // index of the Seed stop, or -1
	w, h       int

	seedBadge *inputs.Label

	// Family header: the name of the colour family and a pill naming its kind.
	// Without it a seedless family (Status, Utility) is an anonymous stack of
	// swatches — nothing on screen says what it is.
	familyLabel  string
	familySeeded bool
	familyName   *inputs.Label
	familyKind   *inputs.Label

	picker            *inputs.ColorPickerDialog
	baseChanged       core.Publisher[color.RGBA]
	independentEdited core.Publisher[StopEdit]

	// Reacting state. A Reactive swatch shows its hover tint on hover, its pressed
	// tint while held, and — once clicked — its active tint (activeIdx tracks the
	// last-clicked one). The disabled-preview switch flips every Reactive
	// swatch to its disabled fill so the inert look is inspectable without a
	// per-state card.
	activeIdx       int // index of the last-clicked reactive stop, or -1
	disabledPreview bool
	// disabledSwitch aliases previewSwitch while a reacting stop shows it
	// (nil otherwise, as hosts/tests expect); previewSwitch is the switch
	// Build declares, resolved once by the constructor.
	disabledSwitch *inputs.ButtonGroup
	previewSwitch  *inputs.ButtonGroup

	// stopsHost is the declared container swatches stamp into through
	// SetSource; swatchSeq counts stamps within one SetStops pass (reset
	// there) so ids read <ramp id>-stop-<i> in stamp order.
	stopsHost *inputs.Container
	swatchSeq int

	// frame is the card behind the stops: a plain glimmer Container so the
	// elevated, outlined surface is composed, not hand-painted (garnish
	// must not draw). Declared first in colorramp.glimmer.go, so it paints
	// behind every swatch. Synced from live tokens in Layout, so a theme
	// edit cascades without a re-seed. Its id is <ramp id>.frame, the
	// glimmer own-part form, so page rules read it as the ramp's chrome,
	// not as an empty container on the page.
	frame *inputs.Container
}

// NewColorRamp creates an empty ramp; populate it with SetStops. The
// constructor takes only the id so it round-trips through the designer's code
// generator as an opaque atom (the host page seeds it at runtime).
func NewColorRamp(id string) *ColorRamp {
	r := &ColorRamp{
		BaseWidget: core.NewBaseWidget(id),
		editableAt: -1,
		activeIdx:  -1,
		w:          colorRampW,
		h:          colorRampRowH,
	}
	r.SetSelf(r)
	r.SetMinSize(r.w, r.h)
	r.Build()
	r.frame = core.FindByID(r, r.ID()+".frame").(*inputs.Container)
	r.frame.SetVisible(true) // declared hidden in Build (empty chrome container)
	r.familyName = core.FindByID(r, r.ID()+"-family").(*inputs.Label)
	r.familyKind = core.FindByID(r, r.ID()+"-familykind").(*inputs.Label)
	r.previewSwitch = core.FindByID(r, r.ID()+"-dispreview").(*inputs.ButtonGroup)
	// The reader cannot model AddButton on a receiver-derived group id, so
	// the Off/On options are added here (the shell nav groups do the same);
	// the group itself is declared in Build.
	r.previewSwitch.AddButton(r.ID()+"-dispreview_btn_0", "Off")
	r.previewSwitch.AddButton(r.ID()+"-dispreview_btn_1", "On")
	r.previewSwitch.SetActive(0)
	core.FindByID(r, r.ID()+"-dispreview-tip").(*inputs.ToolTip).AttachTo(r.previewSwitch)
	r.previewSwitch.SubscribeChanged(func(idx int) {
		r.disabledPreview = idx == 1
		r.repaintReactive()
	})
	r.stopsHost = core.FindByID(r, r.ID()+"-stops").(*inputs.Container)
	// A press that lands on the ramp's own ground (the card, not a swatch) clears
	// the active selection. A swatch's own down handler marks the event Handled, so
	// this fires only for clicks outside every swatch — "click elsewhere to rest".
	r.OnMouseDown = func(*core.MouseEvent) { r.clearActive() }
	return r
}

// SetFamily names the colour family this ramp shows and whether it is seeded
// (a Base drives derived tones) or a flat set of peers. It drives the header;
// call it before SetStops. With no family set the ramp renders headerless, so
// existing hosts keep their current look.
func (r *ColorRamp) SetFamily(label string, seeded bool) {
	r.familyLabel, r.familySeeded = label, seeded
	if label == "" {
		r.familyName.SetVisible(false)
		r.familyKind.SetVisible(false)
	} else {
		kind := "PEERS"
		if seeded {
			kind = "SEEDED"
		}
		r.familyName.Text = label
		r.familyKind.Text = kind
		r.familyName.SetVisible(true)
		r.familyKind.SetVisible(true)
	}
	if len(r.stops) > 0 {
		// The header chrome changed height; keep the size budget current
		// without rebuilding the (declared) children.
		r.h = r.intrinsicHeight()
		r.SetMinSize(r.w, r.h)
	}
}

// SetStops replaces the ramp's swatches, restamping them through the stops
// host, so SetStops is safe to call repeatedly (the designer re-seeds on each
// structural mutation). Stops render in the order given. The Base (Editable)
// stop gets a click-to-edit picker and its label caption; every stop with a
// Usage note gets a hover tooltip.
func (r *ColorRamp) SetStops(stops []ColorRampStop) {
	r.stops = append([]ColorRampStop(nil), stops...)

	r.stopBoxes = make([]*core.BaseWidget, len(r.stops))
	r.stopLabels = make([]*inputs.Label, len(r.stops))
	r.editBtns = make([]*inputs.Button, len(r.stops))
	r.editableAt = -1
	r.activeIdx = -1
	r.disabledPreview = false
	r.disabledSwitch = nil
	r.seedBadge = nil

	// Whether any swatch reacts — drives the disabled-preview Switch.
	hasReactive := false
	for _, s := range r.stops {
		if s.Reactive {
			hasReactive = true
		}
	}
	// Disabled-preview switch: flips every reacting swatch to its disabled
	// fill so the inert look is inspectable without a per-state card. Only
	// shown when the ramp has a reacting fill; laid out in the header.
	if hasReactive {
		r.previewSwitch.SetVisible(true)
		r.previewSwitch.SetActive(0) // reset to Off
		r.disabledSwitch = r.previewSwitch
	} else {
		r.previewSwitch.SetVisible(false)
	}

	// Stamp one swatch per stop, in order, through the declared host
	// (declared hidden in Build until stops exist to show).
	r.stopsHost.SetVisible(true)
	rows := make([]string, len(r.stops))
	for i := range r.stops {
		rows[i] = strconv.Itoa(i)
	}
	r.swatchSeq = 0
	r.stopsHost.SetSource(data.NewStringsRows(data.NewStrings(rows...)), r.swatchTemplate)

	r.w = colorRampW
	r.h = r.intrinsicHeight()
	r.SetMinSize(r.w, r.h)
	r.applyStyles()
	r.Repaint()
}

// swatchTemplate stamps the next stop's swatch: ids are assigned in stamp
// order from a counter SetStops resets, and the bind func applies stop i
// when the source row lands.
func (r *ColorRamp) swatchTemplate() (core.Widget, func(data.Row)) {
	if r.swatchSeq >= len(r.stops) {
		return nil, nil
	}
	i := r.swatchSeq
	r.swatchSeq++
	sw := NewColorRampSwatch(r.ID() + "-stop-" + strconv.Itoa(i))
	done := false
	return sw, func(data.Row) {
		if done {
			return
		}
		done = true
		r.bindSwatch(sw, i)
	}
}

// bindSwatch applies stop i to its stamped swatch: caption, edit button,
// seed badge, usage tooltip and the reactive handlers.
func (r *ColorRamp) bindSwatch(sw *ColorRampSwatch, i int) {
	s := r.stops[i]
	if s.Editable && s.Seed {
		r.editableAt = i
	}
	// No stop is Inert: an Inert box is hit-transparent and would never
	// receive OnHover, so its usage tooltip could never fire. Editing
	// happens through the icon button, not a click on the swatch body.
	r.stopBoxes[i] = sw.BaseWidget

	// A real interactive fill reacts through the full press cycle: hover
	// shows the hover tint, holding shows the pressed tint, releasing makes
	// it the active (selected) tone, and clicking a different swatch (or
	// the ramp's own ground) returns it to rest. The tooltip attached at
	// construction chains OnHover, so the previous handler runs first. The
	// down handler marks the event Handled so it does not bubble to the
	// ramp-level clear that resets the active swatch.
	if s.Reactive {
		prevHover := sw.OnHover
		sw.OnHover = func(ev *core.HoverEvent) {
			if prevHover != nil {
				prevHover(ev)
			}
			if r.disabledPreview || i == r.activeIdx {
				return
			}
			if ev.Entered {
				r.setBoxFill(i, render.HoverColor(r.stops[i].Color))
			} else {
				r.setBoxFill(i, r.reactiveFill(i))
			}
		}
		sw.OnMouseDown = func(ev *core.MouseEvent) {
			ev.Handled = true // don't bubble to the ramp's clear-on-click
			if r.disabledPreview {
				return
			}
			r.setBoxFill(i, render.PressedColor(r.stops[i].Color))
		}
		sw.OnMouseUp = func(*core.MouseEvent) {
			if r.disabledPreview {
				return
			}
			r.setActive(i)
		}
	}

	// The role name, drawn over the fill in its own on-colour, in the Button
	// type-scale style (declared in the swatch's Build).
	caption := sw.Caption()
	if s.Label != "" {
		caption.Text = s.Label
		caption.SetVisible(true)
		r.stopLabels[i] = caption
	} else {
		caption.SetVisible(false)
	}

	// Editable stops get a real M3 icon button (ButtonIcon variant): it
	// carries the token state layer + ripple on hover/press, plumbed to the
	// live theme. The pencil is drawn in the stop's on-colour — the same
	// tone as the caption font — so the edit affordance always matches the
	// label it sits beside. The glyph matches the caption's (button) font
	// size rather than the 24dp icon default.
	if s.Editable {
		iconPx := theme.Active().Tokens.UITextStyles[theme.UITextStyleButton].FontSize
		if iconPx <= 0 {
			iconPx = 14
		}
		btn := sw.Edit()
		btn.SetVisible(true)
		on := s.On
		btn.NormalStyle = &render.Style{TextColor: &on}
		btn.HoverStyle = &render.Style{TextColor: &on}
		btn.PressStyle = &render.Style{TextColor: &on}
		btn.SetIconName(theme.IconEdit)
		btn.SetIconSize(iconPx)
		btn.SubscribeClicked(func() { r.openPickerFor(i) })
		r.editBtns[i] = btn
	}

	// The seed also carries a right-aligned "Base" badge so the tier reads
	// at a glance, not just from the border weight.
	if s.Seed {
		badge := sw.Badge()
		badge.SetVisible(true)
		r.seedBadge = badge
	}

	text := ""
	if s.Usage != "" {
		text = s.Usage
		if s.Label != "" {
			text = s.Label + " — " + s.Usage
		}
	}
	sw.Tip().Text = text
}

// sub reports whether stop i is a nested sub-row — a paired-colour child (e.g.
// an On <status> tone) that belongs to the tone above it. It renders indented so
// it reads as hanging off its parent rather than as a peer.
func (r *ColorRamp) sub(i int) bool {
	return r.stops[i].State || r.stops[i].Child
}

// headerGap separates the family header from the first swatch. It is the
// standard 1× spacing unit, matching the frame pad and inter-row gap so the
// title's margins read uniform on every side.
func (r *ColorRamp) headerGap() int {
	if g := theme.Active().Tokens.Space(1); g > 0 {
		return g
	}
	return 4
}

// headerRowH is the height of the family-header row — the title's line, grown to
// the disabled-preview Switch's height when one is present so the toggle sits on
// the header without overlapping the first swatch.
func (r *ColorRamp) headerRowH() int {
	if r.familyLabel == "" {
		return 0
	}
	h := r.captionH(r.familyName)
	if r.disabledSwitch != nil {
		if sh := r.disabledSwitch.Measure(render.Constraints{MaxW: colorRampW, MaxH: colorRampRowH}).H; sh > h {
			h = sh
		}
	}
	return h
}

// captionH measures a caption's natural height (0 when absent) — used for the
// family-header title line.
func (r *ColorRamp) captionH(l *inputs.Label) int {
	if l == nil {
		return 0
	}
	return l.Measure(render.Constraints{MaxW: colorRampW, MaxH: colorRampRowH}).H
}

// rowGap separates consecutive swatches, so a ramp reads as a stack of distinct
// tones rather than one continuous band of colour.
func (r *ColorRamp) rowGap() int {
	if g := theme.Active().Tokens.Space(1); g > 0 {
		return g
	}
	return 4
}

// rowGaps counts the gaps between adjacent stops — one for every pair in the flat
// column.
func (r *ColorRamp) rowGaps() int {
	if len(r.stops) < 2 {
		return 0
	}
	return len(r.stops) - 1
}

// stopRadius resolves the swatch corner from the ramp's nominal row size via
// the Soft shape role, rather than pinning a radius literal.
func (r *ColorRamp) stopRadius() int {
	return theme.ShapeRadius(r.Shape(), colorRampW, colorRampRowH)
}

// groupBreaks counts the extra separations drawn: a resting tone following a
// child sub-row starts a new tone group and gets a wider gap than the one
// between siblings (e.g. the next status colour after an On <status> child).
// Mirrors exactly the extra gap Layout inserts, so the height budget stays exact.
func (r *ColorRamp) groupBreaks() int {
	n := 0
	for i := 1; i < len(r.stops); i++ {
		if !r.sub(i) && r.sub(i-1) {
			n++
		}
	}
	return n
}

// chromeH is the vertical space the header and the inter-row gaps consume —
// everything that is not a stop row.
func (r *ColorRamp) chromeH() int {
	h := (r.rowGaps() + r.groupBreaks()) * r.rowGap()
	if r.familyLabel != "" {
		h += r.headerRowH() + r.headerGap()
	}
	return h
}

// stopHeight is every stop's row height — one uniform value. Rows do not stretch
// to fill a tall host, so a family reads as a stack of equal specimens.
func (r *ColorRamp) stopHeight(int) int { return colorRampRowH }

// intrinsicHeight is the sum of the fixed row heights, plus the group chrome,
// the frame pad and the shadow room on each side.
func (r *ColorRamp) intrinsicHeight() int {
	inset := 2 * (r.pad() + r.shadowRoom())
	if len(r.stops) == 0 {
		return colorRampRowH + inset
	}
	h := 0
	for i := range r.stops {
		h += r.stopHeight(i)
	}
	return h + r.chromeH() + inset
}

// reactiveFill is the resting fill a reacting swatch shows for the current
// active / disabled state: its disabled fill under the preview toggle, its active
// (selected) tone if it is the last-clicked swatch, else its base colour.
// Momentary hover / press tints are applied directly by the event handlers.
func (r *ColorRamp) reactiveFill(i int) color.RGBA {
	base := r.stops[i].Color
	switch {
	case r.disabledPreview:
		return render.DisabledFill(base)
	case i == r.activeIdx:
		return render.SelectedColor(base)
	default:
		return base
	}
}

// setActive marks stop i as the active (last-clicked) swatch — the persistent
// selected state a Reactive fill shows after release — and repaints every
// reacting swatch so the previously active one returns to rest and the newly
// active one drops its transient pressed tint for the selected tone. Repaints
// unconditionally: releasing on the already-active swatch must still restore its
// selected fill over the pressed tint left by the press.
func (r *ColorRamp) setActive(i int) {
	r.activeIdx = i
	r.repaintReactive()
}

// clearActive drops the active selection so every reacting swatch returns to its
// resting fill. Wired to a click on the ramp's own ground (outside any swatch):
// clicking elsewhere deselects, matching the press → active → clear cycle.
func (r *ColorRamp) clearActive() { r.setActive(-1) }

// setBoxFill overrides stop i's swatch fill in place (the border/radius from
// applyStyles are kept) and repaints.
func (r *ColorRamp) setBoxFill(i int, c color.RGBA) {
	if i < 0 || i >= len(r.stopBoxes) || r.stopBoxes[i] == nil {
		return
	}
	st := r.stopBoxes[i].Style()
	if st == nil {
		return
	}
	cc := c
	st.BackgroundColor = &cc
	r.stopBoxes[i].Repaint()
}

// repaintReactive re-applies every reacting swatch's resting fill for the current
// active / disabled state and dims disabled captions. Called on a click, on the
// disabled toggle, and after applyStyles so the state survives a restyle.
func (r *ColorRamp) repaintReactive() {
	for i, s := range r.stops {
		if !s.Reactive {
			continue
		}
		r.setBoxFill(i, r.reactiveFill(i))
		if lbl := r.stopLabels[i]; lbl != nil && s.HasOn {
			lc := s.On
			if r.disabledPreview {
				lc = inputs.WithOpacity(s.On, inputs.DisabledContentOpacity)
			}
			lbl.SetStyle(&render.Style{TextColor: &lc})
		}
	}
	r.Repaint()
}

// applyStyles repaints every stop from the current colours using only theme
// tokens for the chrome. The border weight encodes the role: a 2px accent border
// for the seed, a 1px outline for an independent (editable) stop, and a hairline
// OutlineVariant for a read-only derived tone. Every stop is bordered: the light
// Surface tones are near-identical to the card behind them, so an unbordered
// swatch would vanish into it.
func (r *ColorRamp) applyStyles() {
	tk := theme.Active().Tokens
	radius := r.stopRadius()
	for i, box := range r.stopBoxes {
		s := r.stops[i]
		fill := s.Color
		// The 1-unit side padding the swatch's layout insets its caption /
		// badge / button by (re-asserted here: SetStyle replaces the style
		// Build set).
		st := &render.Style{BackgroundColor: &fill, BorderRadius: radius, Padding: render.Box{Left: r.pad(), Right: r.pad()}}
		switch {
		case s.Seed:
			acc := tk.Primary
			st.BorderColor = &acc
			st.BorderWidth = 2
		case s.Editable: // independent
			out := tk.Outline
			st.BorderColor = &out
			st.BorderWidth = 1
		default: // read-only derived / state — hairline so light tones separate
			out := tk.OutlineVariant
			st.BorderColor = &out
			st.BorderWidth = 1
		}
		box.SetStyle(st)
		if lbl := r.stopLabels[i]; lbl != nil && s.HasOn {
			lc := s.On
			lbl.SetStyle(&render.Style{TextColor: &lc})
		}
	}
	if r.seedBadge != nil && r.editableAt >= 0 {
		// A filled chip: its background is the family's own inverse tone (so it
		// stays legible on the seed swatch) with contrasting text — both supplied
		// per-ramp by the seed stop.
		s := r.stops[r.editableAt]
		bg, fg := s.BadgeBg, s.BadgeFg
		r.seedBadge.SetStyle(&render.Style{
			BackgroundColor: &bg,
			TextColor:       &fg,
			BorderRadius:    radiusXS,
			Padding:         render.Box{Left: tk.Space(1), Right: tk.Space(1)},
		})
	}

	// The family header: the name in full contrast, the kind pill quieter.
	if r.familyName != nil {
		fg := tk.OnSurface
		r.familyName.SetStyle(&render.Style{TextColor: &fg})
	}
	if r.familyKind != nil {
		// An outlined pill, not a filled chip: it labels the family's kind, and
		// a solid fill here competes with the tones below it.
		fg, edge := tk.OnSurfaceVariant, tk.OutlineVariant
		r.familyKind.SetStyle(&render.Style{
			TextColor:    &fg,
			BorderColor:  &edge,
			BorderWidth:  1,
			BorderRadius: theme.ShapeRadius(render.Pill, colorRampW, colorRampRowH),
			// Even padding around the label — 1× sides, ½× top/bottom — so the pill
			// wraps the text symmetrically instead of hugging it flat top and bottom.
			Padding: render.Box{Left: tk.Space(1), Right: tk.Space(1), Top: tk.Space(0.5), Bottom: tk.Space(0.5)},
		})
	}

	// Re-assert the reacting state: applyStyles just reset every swatch to its base
	// fill, so a live active selection / disabled preview would otherwise be lost.
	r.repaintReactive()
}

// pad is the inset between the ramp's outlined frame and its stops (so the
// rounded Surface band + OutlineVariant edge read around the swatches).
func (r *ColorRamp) pad() int {
	if p := theme.Active().Tokens.Space(1); p > 0 {
		return p
	}
	return 4
}

// shadowRoom is the margin reserved *inside* the ramp's bounds for the drop
// shadow. The shadow must paint within bounds: an ancestor clips this widget's
// drawing to its own (tight) bounds, so a shadow drawn around the bounds would
// be clipped away. Reserving the room here keeps it self-contained.
func (r *ColorRamp) shadowRoom() int {
	if p := theme.Active().Tokens.Space(2); p > 0 {
		return p
	}
	return 8
}

// frameRect is the ramp's card rect — bounds inset by shadowRoom so the shadow
// has room to paint inside the (clipped) bounds.
func (r *ColorRamp) frameRect(b render.Rect) render.Rect {
	m := r.shadowRoom()
	return render.Rect{X: b.X + m, Y: b.Y + m, W: b.W - 2*m, H: b.H - 2*m}
}

// syncFrame pins the composed frame's slots to live tokens: the low surface
// fill, the hairline outline-variant edge, and a resting elevation of one.
// Token references, not snapshots, so a theme edit repaints without a re-seed.
func (r *ColorRamp) syncFrame() {
	if r.frame == nil {
		return
	}
	r.frame.Fill = theme.TokenColor(theme.ColorSurfaceLow)
	r.frame.BorderColor = theme.TokenColor(theme.ColorOutlineVariant)
	r.frame.BorderWidth = theme.DimValue{Literal: 1}
	r.frame.Elevation = theme.DimValue{Literal: 1}
}

// Draw paints the stops over the composed frame, clipped to bounds. The
// frame itself is a child Container (see syncFrame) — this override only
// keeps children inside the ramp.
func (r *ColorRamp) Draw(screen canvas.Surface) {
	b := r.Bounds()
	if b.W <= 0 || b.H <= 0 {
		return
	}
	core.DrawChildrenClipped(screen, b, r.Children())
}

// StopCount returns the number of stops currently set (after SetStops) — used by
// hosts/tests to confirm a seedless ramp (Status, Utility) was populated.
func (r *ColorRamp) StopCount() int { return len(r.stops) }

// BaseColor returns the editable Base stop's colour (zero if there is none).
func (r *ColorRamp) BaseColor() color.RGBA {
	if r.editableAt < 0 || r.editableAt >= len(r.stops) {
		return color.RGBA{}
	}
	return r.stops[r.editableAt].Color
}

// SubscribeBaseChanged registers fn for Seed-colour notifications (the cascade).
func (r *ColorRamp) SubscribeBaseChanged(fn func(color.RGBA)) func() {
	return r.baseChanged.Subscribe(fn)
}

// SubscribeIndependentEdited registers fn for independent-stop edits — a tone
// the host applies to a single token (keyed by StopEdit.Key) without cascading.
func (r *ColorRamp) SubscribeIndependentEdited(fn func(StopEdit)) func() {
	return r.independentEdited.Subscribe(fn)
}

// DesignActivate opens the Base picker so the designer canvas can trigger
// editing on double-click while the stops are otherwise inert.
func (r *ColorRamp) DesignActivate() { r.openPicker() }

// DialogOpen reports whether the Base picker is open — the signal a host that
// rebuilds its tree uses to avoid orphaning the ramp mid-pick.
func (r *ColorRamp) DialogOpen() bool { return r.picker != nil && r.picker.IsOpen() }

// openPicker opens the Seed picker (used by DesignActivate).
func (r *ColorRamp) openPicker() { r.openPickerFor(r.editableAt) }

// openPickerFor opens the colour picker for any editable stop i (seed or
// independent), committing through applyStop.
func (r *ColorRamp) openPickerFor(i int) {
	if i < 0 || i >= len(r.stops) || !r.stops[i].Editable {
		return
	}
	if r.picker == nil {
		r.picker = inputs.NewColorPickerDialog(r.ID() + "_pick")
		// Alpha is on: some role colours are legitimately translucent (Scrim, the
		// overlay tints), and even an opaque role reads better when the user can
		// see and set its alpha channel explicitly.
		r.picker.ShowAlpha = true
		// No Themes tab: the ramp *defines* the palette, so a tab that lets you
		// point a token at another token would be circular. Only literals apply.
		r.picker.AllowLink = false
	}
	r.picker.Open(r, r.stops[i].Color, func(c color.RGBA) { r.applyStop(i, c) })
}

// applyStop commits a new colour for stop i: it updates the stop and publishes,
// but only when the colour actually changed. A Seed edit publishes the cascade
// signal; an independent edit publishes a keyed StopEdit.
func (r *ColorRamp) applyStop(i int, c color.RGBA) {
	if i < 0 || i >= len(r.stops) || c == r.stops[i].Color {
		return
	}
	r.stops[i].Color = c
	r.applyStyles()
	if r.stops[i].Seed {
		r.baseChanged.Publish(c)
	} else {
		r.independentEdited.Publish(StopEdit{Key: r.stops[i].Key, Color: c})
	}
}

// applyBase commits a new Seed colour (kept for callers/tests that drive the
// seed directly).
func (r *ColorRamp) applyBase(c color.RGBA) { r.applyStop(r.editableAt, c) }

func (r *ColorRamp) Measure(con render.Constraints) render.Size {
	return r.ClampToHints(render.Size{W: r.w, H: r.h}, con)
}

func (r *ColorRamp) Layout(rect render.Rect) {
	r.SetBounds(rect)
	r.syncFrame()
	if r.frame != nil {
		r.frame.Layout(r.frameRect(rect))
	}
	n := len(r.stopBoxes)
	if n == 0 {
		return
	}
	// Stack stops top→bottom in one flat column, inset by pad() so the framed
	// surface + outline (drawn in Draw) read as a card behind them. Each
	// stamped swatch lays out its own caption / badge / button inside its
	// rect. A child sub-row is indented under the tone above it.
	tk := theme.Active().Tokens
	pad := r.pad()                // 1× — the standard gap/padding unit
	indent := tk.Space(2)         // 2× — one level of nesting (a child sub-row)
	inset := pad + r.shadowRoom() // frame pad + shadow margin, both inside bounds
	inX, inW := rect.X+inset, rect.W-2*inset

	// Every row is a fixed, uniform height — no surplus distribution. A ramp with
	// few tones stays compact rather than stretching its swatches to fill a tall
	// host, so a colour reads the same size in every family.
	gap := r.rowGap()
	heights := make([]int, n)
	for i := range r.stops {
		heights[i] = r.stopHeight(i)
	}

	y := rect.Y + inset

	// Family header: name on the leading edge; the disabled-preview switch and the
	// kind pill trail, laid out right-to-left. Each trailing item is centred on the
	// header row rather than stretched to it.
	if r.familyLabel != "" {
		hh := r.headerRowH()
		rightX := inX + inW
		if r.disabledSwitch != nil {
			ss := r.disabledSwitch.Measure(render.Constraints{MaxW: inW, MaxH: hh})
			r.disabledSwitch.Layout(render.Rect{X: rightX - ss.W, Y: y + (hh-ss.H)/2, W: ss.W, H: ss.H})
			rightX -= ss.W + pad
		}
		if r.familyKind != nil {
			ks := r.familyKind.Measure(render.Constraints{MaxW: inW, MaxH: hh})
			r.familyKind.Layout(render.Rect{X: rightX - ks.W, Y: y + (hh-ks.H)/2, W: ks.W, H: ks.H})
			rightX -= ks.W + pad
		}
		nh := r.captionH(r.familyName)
		r.familyName.Layout(render.Rect{X: inX, Y: y + (hh-nh)/2, W: rightX - inX, H: nh})
		y += hh + r.headerGap()
	}

	// The stops host spans the inner column below the header; each stamped
	// swatch is then placed at its row rect (the host has no layout of its
	// own — the ramp owns this geometry). The host only takes its bounds:
	// laying it out would let its stacked fallback place every swatch at its
	// natural width before the loop below places it at the row width, and that
	// per-frame flip re-derives each edit button's sized style, so the page
	// never goes idle.
	if r.stopsHost != nil {
		innerBottom := rect.Y + rect.H - inset
		r.stopsHost.SetBounds(render.Rect{X: inX, Y: y, W: inW, H: innerBottom - y})
	}

	for i, box := range r.stopBoxes {
		if i > 0 {
			y += gap
			// A resting tone after a child sub-row opens a new tone group, so give
			// it a wider break (e.g. the next status colour after an On child).
			if !r.sub(i) && r.sub(i-1) {
				y += gap
			}
		}

		// A child sub-row indents under the tone above it; every other stop is flush.
		rowX, rowW := inX, inW
		if r.sub(i) {
			rowX += indent
			rowW -= indent
		}
		h := heights[i]
		box.Layout(render.Rect{X: rowX, Y: y, W: rowW, H: h})
		y += h
	}
}

var _ core.Widget = (*ColorRamp)(nil)
