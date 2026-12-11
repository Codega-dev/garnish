package cards

import (
	"image/color"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// colorPairDefaultSize is the tile's default edge length before SetSize.
const colorPairDefaultSize = 56

// ColorPair is a garnish-only tile for an M3 colour role. The tile is filled
// with the base role colour and its caption is drawn over the fill; clicking
// the body opens the [inputs.ColorPickerDialog] for the base colour.
//
// A *paired* role (Primary + On Primary) also gets an On colour via SetOn: a
// small leading swatch samples it, the caption is tinted with it, and clicking
// the swatch opens the picker for the On colour — so the contrast pairing reads
// at a glance. A *single* role (Outline, Scrim, …) sets only the base plus a
// legible caption colour via SetLabelColor; the On swatch stays hidden.
//
// It lives in garnish, not glimmer: an M3 colour role (and its on-colour) is a
// theme-authoring concept, not a framework primitive. glimmer owns the generic
// ColorField / ColorPickerDialog; garnish composes them into this editor — the tile,
// swatch, and label are all token-styled glimmer widgets, so there is no
// bespoke colour painting here.
//
// **invariant:** the leading swatch is a child widget shown only for a paired
// role, so a click over it targets the On colour; anywhere else targets the base.
// **invariant:** SubscribeBaseChanged / SubscribeOnChanged each fire once per
// committed pick (picker OK) or per Set* that changes the value.
type ColorPair struct {
	*core.BaseWidget

	base     color.RGBA
	on       color.RGBA
	labelCol color.RGBA // colour the caption is drawn in: the On colour, or a single role's fg
	text     string
	w, h     int

	swatch *core.BaseWidget // leading sample of the On colour (hidden for a single role)
	label  *inputs.Label    // role name, painted in the On colour (or fg) over the fill

	basePicker *inputs.ColorPickerDialog
	onPicker   *inputs.ColorPickerDialog
	baseTip    *inputs.ToolTip
	onTip      *inputs.ToolTip

	baseChanged core.Publisher[color.RGBA]
	onChanged   core.Publisher[color.RGBA]
}

// newColorPairBaseTip is the designer-visible constructor for the tile-body
// tooltip (the base colour's role). inputs.AttachToolTip wires the hover and
// focus callbacks on the tile, so Build owns the child while behaviour only
// sets its text. The id argument names the tooltip's id for the designer
// (parent.ID()+"_tooltip"); AttachToolTip derives the same id, so the two
// agree by construction.
func newColorPairBaseTip(id string, parent *ColorPair) *inputs.ToolTip {
	_ = id
	return inputs.AttachToolTip(parent, "")
}

// newColorPairOnTip is the designer-visible constructor for the leading-swatch
// tooltip (the On colour's role). Same contract as newColorPairBaseTip, wired
// on the swatch instead of the tile.
func newColorPairOnTip(id string, parent core.Widget) *inputs.ToolTip {
	_ = id
	return inputs.AttachToolTip(parent, "")
}

// NewColorPair creates an empty tile; set its colours via SetBase / SetOn and
// its caption via SetLabel. The constructor takes only the id (no struct args)
// so it round-trips cleanly through the designer's code generator.
func NewColorPair(id string) *ColorPair {
	// glimmerize: composition removed; control flow preserved — review (e.g. hide, don't skip, when a feature is unavailable).
	c := &ColorPair{
		BaseWidget: core.NewBaseWidget(id),
		w:          colorPairDefaultSize,
		h:          colorPairDefaultSize,
	}
	c.SetSelf(c)
	c.Build()
	c.swatch = core.FindByID(c, c.ID()+"-onswatch").(*core.BaseWidget)
	c.label = core.FindByID(c, c.ID()+"-label").(*inputs.Label)
	c.baseTip = core.FindByID(c, c.ID()+"_tooltip").(*inputs.ToolTip)
	c.onTip = core.FindByID(c, c.ID()+"-onswatch_tooltip").(*inputs.ToolTip)
	c.SetMinSize(c.w, c.h)
	c.swatch.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			return
		}
		c.openOnPicker()
		ev.Handled = true
	}
	c.swatch.SetVisible(false)
	c.label.Inert = true
	c.OnMouseDown = func(ev *core.MouseEvent) {
		if ev.Button != core.MouseButtonLeft {
			return
		}
		c.openBasePicker()
		ev.Handled = true
	}
	c.applyStyles()
	return c
}

// applyStyles repaints the tile, swatch, and label from the current base / On
// colours using only theme tokens for the chrome.
func (c *ColorPair) applyStyles() {
	tk := theme.Active().Tokens
	radius := cardRadiusXS
	outline := tk.OutlineVariant

	base := c.base
	c.SetStyle(&render.Style{BackgroundColor: &base, BorderColor: &outline, BorderWidth: 1, BorderRadius: radius})

	on := c.on
	c.swatch.SetStyle(&render.Style{BackgroundColor: &on, BorderColor: &outline, BorderWidth: 1, BorderRadius: radius})

	lc := c.labelCol
	c.label.SetStyle(&render.Style{TextColor: &lc})
}

// BaseColor returns the base role colour (the tile fill). It is not named
// Base() because core.Widget already reserves Base() for the embedded widget.
func (c *ColorPair) BaseColor() color.RGBA { return c.base }

// OnColor returns the paired "on" colour (the swatch + label tint).
func (c *ColorPair) OnColor() color.RGBA { return c.on }

// SetBase replaces the base role colour and fires its change when it differs.
func (c *ColorPair) SetBase(col color.RGBA) {
	if col == c.base {
		return
	}
	c.base = col
	c.applyStyles()
	c.baseChanged.Publish(col)
}

// SetOn replaces the paired "on" colour and fires its change when it differs.
// Setting an On colour makes this a paired tile: it reveals the leading swatch
// and tints the caption with the On colour.
func (c *ColorPair) SetOn(col color.RGBA) {
	if col == c.on {
		return
	}
	c.on = col
	c.labelCol = col
	c.swatch.SetVisible(true)
	c.applyStyles()
	c.onChanged.Publish(col)
}

// SetLabelColor tints the caption without revealing an On swatch — for a single
// (unpaired) role tile, where the role's contrasting "on" colour keeps the label
// legible on the fill but there is no second colour to edit. It does not publish.
func (c *ColorPair) SetLabelColor(col color.RGBA) {
	c.labelCol = col
	c.applyStyles()
}

// SetLabel sets the caption drawn over the fill in the On colour.
func (c *ColorPair) SetLabel(s string) {
	c.text = s
	c.label.SetText(s)
}

// Label returns the caption text.
func (c *ColorPair) Label() string { return c.text }

// SetSize sets the tile's intrinsic width/height in pixels (0 → default). Pair
// with SetStretch for a stretchy tile that keeps this as its floor.
func (c *ColorPair) SetSize(w, h int) {
	if w <= 0 {
		w = colorPairDefaultSize
	}
	if h <= 0 {
		h = colorPairDefaultSize
	}
	c.w, c.h = w, h
	c.SetMinSize(w, h)
	c.Repaint()
}

// SetBaseTooltip sets the hover tooltip for the tile body (the base colour's
// role). The tooltip is declared in Build; this only sets its text.
// Idempotent: updates the text if already attached.
func (c *ColorPair) SetBaseTooltip(s string) {
	if s == "" {
		return
	}
	if c.baseTip == nil {
		return
	}
	c.baseTip.Text = s
}

// SetOnTooltip sets the hover tooltip for the leading swatch (the On colour's
// role). The tooltip is declared in Build; this only sets its text.
// Idempotent: updates the text if already attached.
func (c *ColorPair) SetOnTooltip(s string) {
	if s == "" {
		return
	}
	if c.onTip == nil {
		return
	}
	c.onTip.Text = s
}

// SubscribeBaseChanged registers fn for base-colour notifications.
func (c *ColorPair) SubscribeBaseChanged(fn func(color.RGBA)) func() {
	return c.baseChanged.Subscribe(fn)
}

// SubscribeOnChanged registers fn for On-colour notifications.
func (c *ColorPair) SubscribeOnChanged(fn func(color.RGBA)) func() {
	return c.onChanged.Subscribe(fn)
}

// DesignActivate opens the base-colour picker — the primary action — so the
// garnish canvas can trigger editing on double-click while the tile is Inert.
// On-colour editing stays on the live swatch click.
func (c *ColorPair) DesignActivate() { c.openBasePicker() }

// DialogOpen reports whether either of the tile's colour pickers is open — the
// signal a host that rebuilds its tree uses to avoid orphaning a tile mid-pick.
func (c *ColorPair) DialogOpen() bool {
	return (c.basePicker != nil && c.basePicker.IsOpen()) ||
		(c.onPicker != nil && c.onPicker.IsOpen())
}

func (c *ColorPair) openBasePicker() {
	if c.basePicker == nil {
		c.basePicker = inputs.NewColorPickerDialog(c.ID() + "_base")
		c.basePicker.ShowAlpha = false // M3 role colours are opaque
		c.basePicker.AllowLink = false // this editor sets the token's value, not a binding
	}
	c.basePicker.Open(c, c.base, c.SetBase)
}

func (c *ColorPair) openOnPicker() {
	if c.onPicker == nil {
		c.onPicker = inputs.NewColorPickerDialog(c.ID() + "_on")
		c.onPicker.ShowAlpha = false
		c.onPicker.AllowLink = false
	}
	c.onPicker.Open(c, c.on, c.SetOn)
}

func (c *ColorPair) Measure(con render.Constraints) render.Size {
	return c.ClampToHints(render.Size{W: c.w, H: c.h}, con)
}

func (c *ColorPair) Layout(r render.Rect) {
	c.SetBounds(r)
	tk := theme.Active().Tokens
	pad := tk.Space(2)
	lx := r.X + pad
	if c.swatch.IsVisible() {
		sw := tk.Space(theme.IconUnitMd)
		if sw <= 0 {
			sw = 24
		}
		c.swatch.Layout(render.Rect{X: r.X + pad, Y: r.Y + pad, W: sw, H: sw})
		lx = r.X + pad + sw + pad
	}
	c.label.Layout(render.Rect{X: lx, Y: r.Y, W: r.W - (lx - r.X) - pad, H: r.H})
	// No blanket repaint: SetBounds dirties on a geometry change (hosts
	// re-run Layout every frame).
}

// Draw is inherited from BaseWidget: it paints the tile fill (from our style)
// and then the children — the On swatch and the tinted label.

var _ core.Widget = (*ColorPair)(nil)
