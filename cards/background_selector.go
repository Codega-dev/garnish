package cards

import (
	"image/color"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Skeleton IDs authored in background_selector.glimmer.go. Behaviour is wired
// by locating these after Build(), which declares the full tab layout
// including the per-tab editors.
const (
	bgSelTabViewID    = "TabView5"
	bgSelColorTabID   = "Container4"
	bgSelGradientID   = "GradientEditor7"
	bgSelImageTabID   = "Container8"
	bgSelImageID      = "Image9"
	bgSelColorFieldID = "backgroundSelector_color"
	bgSelPathID       = "backgroundSelector_imgpath"
	bgSelFitID        = "backgroundSelector_imgfit"
)

// Tab rail indices, in the order Build() adds them: Color, Gradient, Image.
const (
	bgTabColor = iota
	bgTabGradient
	bgTabImage
)

// bgFitOptions are the image-fit choices, indexed to match render.BackgroundFit
// (Cover=0, Contain=1, Stretch=2, Tile=3).
var bgFitOptions = []string{"Cover", "Contain", "Stretch", "Tile"}

// BackgroundSelector is the tabbed background chooser (Color / Gradient /
// Image) authored visually in background_selector.glimmer.go. It emits a
// render.Fill describing the chosen background for the currently-selected tab;
// the host (the inspector) subscribes and applies the fill to the selected
// widget's style. The Image tab carries a project-relative path + fit; the
// host resolves it onto the target via inputs.SetWidgetBackgroundImage.
//
// **invariant:** the emitted Fill's kind matches the active tab — Color tab →
// solid, Gradient tab → Gradient, Image tab → ImagePath/ImageFit. Switching
// tabs re-emits so the host always reflects the visible chooser.
type BackgroundSelector struct {
	*core.BaseWidget

	tabs      *inputs.TabView
	color     *inputs.ColorField
	gradient  *inputs.GradientEditor
	image     *inputs.Image
	pathInput *inputs.TextInput
	fitCombo  *inputs.ComboBox

	imagePath string
	fill      render.Fill
	changed   core.Publisher[render.Fill]
	suppress  bool // guards SetFill from re-publishing while it seeds controls
}

// NewBackgroundSelector constructs a BackgroundSelector: runs Build() to install
// the designer-defined tab layout, then wires behaviour.
func NewBackgroundSelector() *BackgroundSelector {
	bs := &BackgroundSelector{BaseWidget: core.NewBaseWidget("backgroundSelector")}
	bs.Build()
	bs.wire()
	return bs
}

// SubscribeChanged registers fn to be called whenever the chosen background
// changes (a sub-editor edit or a tab switch). Returns an unsubscribe handle.
func (bs *BackgroundSelector) SubscribeChanged(fn func(render.Fill)) func() {
	return bs.changed.Subscribe(fn)
}

// Fill returns the currently-chosen background fill. For a solid color this
// carries only the RESOLVED color; use ColorValue to recover a theme-token
// binding the user selected.
func (bs *BackgroundSelector) Fill() render.Fill { return bs.fill }

// ColorValue returns the Color tab's value as a theme.ColorValue — a token
// binding when the user picked a theme color, else a literal. render.Fill cannot
// carry a token (render sits below theme), so a host that wants to persist a
// token-bound background reads it here rather than from Fill.
func (bs *BackgroundSelector) ColorValue() theme.ColorValue {
	if bs.color != nil {
		return bs.color.ColorValue()
	}
	return theme.LiteralColor(color.RGBA{})
}

// SetColorValue seeds the Color tab from a theme.ColorValue (binding the token
// when it carries one) and selects that tab, without emitting. It is the
// token-aware counterpart to SetFill's solid case: SetFill can only seed a
// literal because render.Fill has no token.
func (bs *BackgroundSelector) SetColorValue(v theme.ColorValue) {
	bs.suppress = true
	defer func() { bs.suppress = false }()
	if bs.color != nil {
		bs.color.SetColorValue(v)
	}
	bs.selectTab(bgTabColor)
	bs.fill = render.Fill{Color: v.Resolve(theme.Active().Tokens)}
}

// SetFill seeds the chooser from an existing fill: it selects the matching tab
// and populates that tab's editor without emitting a change (so binding the
// selector to a selection doesn't echo back as an edit).
func (bs *BackgroundSelector) SetFill(f render.Fill) {
	bs.suppress = true
	defer func() { bs.suppress = false }()

	switch {
	case f.IsImage() || f.ImagePath != "":
		bs.imagePath = f.ImagePath
		if bs.pathInput != nil {
			bs.pathInput.SetText(f.ImagePath)
		}
		if bs.image != nil && f.ImagePath != "" {
			bs.image.SetPath(f.ImagePath)
		}
		if bs.fitCombo != nil {
			bs.fitCombo.Selected = int(f.ImageFit)
		}
		bs.selectTab(bgTabImage)
	case f.IsGradient():
		if bs.gradient != nil {
			bs.gradient.SetGradient(*f.Gradient)
		}
		bs.selectTab(bgTabGradient)
	default:
		if bs.color != nil {
			bs.color.SetColor(f.Color)
		}
		bs.selectTab(bgTabColor)
	}
	bs.fill = f
}

func (bs *BackgroundSelector) selectTab(idx int) {
	if bs.tabs != nil {
		bs.tabs.Select(idx)
	}
}

// wire locates the skeleton's pieces, all declared in Build(), and connects
// every change source to publish(). Each lookup is nil-guarded so a skeleton
// whose IDs drifted degrades to a no-op chooser rather than panicking.
func (bs *BackgroundSelector) wire() {
	if tv, ok := core.FindByID(bs, bgSelTabViewID).(*inputs.TabView); ok {
		bs.tabs = tv
		tv.SubscribeTabChanged(func(int) { bs.publish() })
	}
	if ge, ok := core.FindByID(bs, bgSelGradientID).(*inputs.GradientEditor); ok {
		bs.gradient = ge
		ge.SubscribeChanged(func(render.Gradient) { bs.publish() })
	}
	if img, ok := core.FindByID(bs, bgSelImageID).(*inputs.Image); ok {
		bs.image = img
	}

	// Color tab editor, declared in Build() inside the Color tab container.
	if cf, ok := core.FindByID(bs, bgSelColorFieldID).(*inputs.ColorField); ok {
		bs.color = cf
		cf.SetLabel("Color")
		cf.ShowAlpha = true
		cf.SetStretch(1, 0)
		cf.SubscribeChanged(func(color.RGBA) { bs.publish() })
	}

	// Image tab editors, declared in Build() above the preview image.
	if ti, ok := core.FindByID(bs, bgSelPathID).(*inputs.TextInput); ok {
		bs.pathInput = ti
		ti.SetLabel("Image path")
		ti.SetStretch(1, 0)
		ti.SubscribeChanged(func(p string) {
			bs.imagePath = p
			if bs.image != nil {
				bs.image.SetPath(p)
			}
			bs.publish()
		})
	}

	if fit, ok := core.FindByID(bs, bgSelFitID).(*inputs.ComboBox); ok {
		bs.fitCombo = fit
		fit.SetLabel("Fit")
		fit.Selected = int(render.BackgroundCover)
		fit.SetStretch(1, 0)
		fit.SubscribeChanged(func(inputs.ComboChangeEvent) { bs.publish() })
	}
}

// publish recomputes the fill from the active tab's editor and notifies
// subscribers. No-op while SetFill is seeding the controls.
func (bs *BackgroundSelector) publish() {
	if bs.suppress {
		return
	}
	bs.fill = bs.currentFill()
	bs.changed.Publish(bs.fill)
}

// currentFill reads the fill from whichever tab is active.
func (bs *BackgroundSelector) currentFill() render.Fill {
	tab := bgTabColor
	if bs.tabs != nil {
		tab = bs.tabs.Active()
	}
	switch tab {
	case bgTabGradient:
		if bs.gradient != nil {
			g := bs.gradient.Gradient()
			return render.Fill{Gradient: &g}
		}
	case bgTabImage:
		return render.Fill{ImagePath: bs.imagePath, ImageFit: bs.fitValue()}
	}
	if bs.color != nil {
		return render.Fill{Color: bs.color.Color()}
	}
	return render.Fill{}
}

// fitValue maps the fit combo's selection to a render.BackgroundFit.
func (bs *BackgroundSelector) fitValue() render.BackgroundFit {
	if bs.fitCombo == nil {
		return render.BackgroundCover
	}
	i := bs.fitCombo.Selected
	if i < 0 || i > int(render.BackgroundTile) {
		return render.BackgroundCover
	}
	return render.BackgroundFit(i)
}
