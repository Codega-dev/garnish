// Package widgetembed bridges glimmer's editor embed framework to
// garnish's catalog-driven widget materialisation. A WidgetEmbed is
// the generic "any glimmer widget can be embedded in a markdown doc"
// renderer — it reads typeName + props from EmbedNode.Attrs, calls
// sourcetrip.Construct, and surfaces the resulting widget to the
// editor for dispatcher routing.
//
// Lives in garnish (not glimmer) because it imports sourcetrip — per
// the no-leaky-abstractions rule glimmer cannot depend on garnish-side
// catalog machinery.
//
// **invariant:** Widget() returns the same *core.Widget pointer for
// the lifetime of a WidgetEmbed — glimmer's editor relies on widget
// identity for focus and hit-test tracking. Reconstructing on every
// call would break that contract.
package widgetembed

import (
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/render"
)

// MeasureMaxW is the maximum width used when measuring an embedded
// widget. Matches the ghost-measure width Canvas uses (canvas.go:772)
// so embed sizing is consistent with what the user sees on the design
// surface. EmbedRenderer.Measure has no constraints plumbing in v1.
const MeasureMaxW = 800

// AttrTypeName / AttrProps are the durable attrs WidgetEmbed expects
// on the EmbedNode. Hosts seed these via GlimmerDocFlavor.SeedEmbedAttrs
// before Parse so the factory can build the right widget.
const (
	AttrTypeName = "typeName"
	AttrProps    = "props"
)

// WidgetEmbed is an EmbedRenderer that materialises any catalog widget
// from attrs. Implements editors.InteractiveEmbed so the editor
// exposes the live widget to the dispatcher in present mode.
type WidgetEmbed struct {
	id       string
	typeName string
	props    map[string]interface{}
	widget   core.Widget // materialised eagerly in New; identity-stable
}

// New constructs a WidgetEmbed for id with the supplied attrs. Reads
// AttrTypeName (string) and AttrProps (map[string]any). Materialises
// the widget eagerly via sourcetrip.Construct so Widget() can return
// a stable pointer. A nil/missing typeName or a failed Construct
// leaves widget == nil; Measure/Paint then degrade to a zero-size
// no-op rather than panicking.
func New(id string, attrs map[string]any) *WidgetEmbed {
	we := &WidgetEmbed{id: id}
	if attrs == nil {
		return we
	}
	if s, ok := attrs[AttrTypeName].(string); ok {
		we.typeName = s
	}
	if p, ok := attrs[AttrProps].(map[string]interface{}); ok {
		we.props = p
	} else if p, ok := attrs[AttrProps].(map[string]any); ok {
		we.props = p
	}
	if we.typeName != "" {
		we.widget = sourcetrip.Construct(we.typeName, id, we.props)
	}
	return we
}

// Kind reports the embed kind ("widget") for serialization. The
// concrete widget type lives in attrs[AttrTypeName].
func (we *WidgetEmbed) Kind() string { return "widget" }

// Measure delegates to the embedded widget. Uses MeasureMaxW as the
// horizontal cap since EmbedRenderer.Measure has no constraint
// context. A nil widget reports zero size.
func (we *WidgetEmbed) Measure() render.Size {
	if we.widget == nil {
		return render.Size{}
	}
	return we.widget.Measure(render.Constraints{MaxW: MeasureMaxW})
}

// Paint lays the widget out at origin (which is bounds-local to the
// editor's paint layer) and draws it. The editor's OnPaintEmbed hook
// captures the final rect for dispatcher routing.
func (we *WidgetEmbed) Paint(layer canvas.Surface, origin render.Point) {
	if we.widget == nil {
		return
	}
	sz := we.Measure()
	we.widget.Layout(render.Rect{X: origin.X, Y: origin.Y, W: sz.W, H: sz.H})
	we.widget.Draw(layer)
}

// Widget implements editors.InteractiveEmbed — the editor calls this
// in present mode to expose the live widget to the dispatcher. Returns
// nil when materialisation failed; the editor skips nil widgets, so a
// broken embed is silently inert rather than crashing.
func (we *WidgetEmbed) Widget() core.Widget { return we.widget }

// TypeName is the registry key the widget was materialised from.
// Hosts (e.g. the inspector bridge) read this to know which schema
// entry drives prop editing.
func (we *WidgetEmbed) TypeName() string { return we.typeName }

// Props returns the prop map the widget was constructed with. Shared
// reference — callers must not mutate. Hosts that need to edit props
// should rebuild the WidgetEmbed with a fresh attrs map.
func (we *WidgetEmbed) Props() map[string]interface{} { return we.props }

// Compile-time assertion that WidgetEmbed satisfies the editor's
// EmbedRenderer + InteractiveEmbed contracts.
var (
	_ editors.EmbedRenderer    = (*WidgetEmbed)(nil)
	_ editors.InteractiveEmbed = (*WidgetEmbed)(nil)
)
