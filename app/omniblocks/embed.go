package omniblocks

import (
	"fmt"
	"sync/atomic"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnitable"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Register installs the "omni-table" fence-embed builder. Call once at app
// startup, before any document parses (pages.NewMainPage does).
func Register() {
	editors.RegisterFenceEmbed(omnitable.Fence, func(info, body string, host editors.FenceEmbedHost) editors.FenceEmbed {
		return build(body, host, liveDeps())
	})
}

// build dispatches a fence body to the renderer for its query kind. Parse
// errors and unknown kinds yield a visible (subdued) error label rather than
// a silently dropped block.
func build(body string, host editors.FenceEmbedHost, d deps) editors.FenceEmbed {
	blk, err := omnitable.Parse(body)
	if err != nil {
		return newErrorEmbed(body, "omni-table: "+err.Error())
	}
	switch blk.Query {
	case "table":
		return newTableEmbed(blk, body, host, d)
	default:
		return newErrorEmbed(body, fmt.Sprintf("omni-table: unknown query kind %q", blk.Query))
	}
}

// deps carries the server plumbing an embed talks through. Tests substitute
// a fake HTTP server and a canned executor.
type deps struct {
	rpc      *pluginClient // the UI-thread queue that marshals async results onto Update
	exec     gqlExecutor   // canPerform probe
	plugin   pluginCaller  // plugin reverse-RPC (mci requirement edits)
	endpoint string        // GraphQL endpoint base for gqlsource
	apiKeyFn func() string
	authFail func()
}

// liveDeps builds the production wiring from the current app settings. Called
// per embed (at document parse) so a settings change picks up on next load.
func liveDeps() deps {
	cfg := appsettings.Load()
	client := gql.ClientFromAppSettings()
	return deps{
		rpc:      newPluginClient(),
		exec:     client,
		plugin:   client,
		endpoint: cfg.ServerURL,
		apiKeyFn: func() string { return appsettings.Load().DataToken() },
		authFail: authstate.Fail,
	}
}

// idc numbers widget IDs so multiple embeds on one page never collide.
var idc atomic.Int64

func nextID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, idc.Add(1))
}

// --- error embed ---------------------------------------------------------

// errorEmbed is the static renderer for a block that cannot function (parse
// error, unknown kind, missing required config). It hosts a subdued Label so
// the reader sees that content belongs there.
type errorEmbed struct {
	body string
	lbl  *inputs.Label
}

func newErrorEmbed(body, msg string) *errorEmbed {
	lbl := inputs.NewLabel(nextID("omniblock-err"), msg)
	lbl.SetTextColor(theme.Active().Tokens.OnSurfaceVariant)
	return &errorEmbed{body: body, lbl: lbl}
}

func (e *errorEmbed) Kind() string                       { return omnitable.Fence }
func (e *errorEmbed) Body() string                       { return e.body }
func (e *errorEmbed) Widget() core.Widget                { return e.lbl }
func (e *errorEmbed) Paint(canvas.Surface, render.Point) {}
func (e *errorEmbed) Measure() render.Size {
	return e.lbl.Measure(render.Constraints{})
}

// --- embed container -----------------------------------------------------

// embedWidget is the widget an interactive omni-table embed exposes to the
// editor: the content (a tree) filling the bounds, plus an optional settings
// affordance overlaid top-right when the surrounding editor is editable.
//
// The editor only SetBounds()es fence-embed widgets (Layout is reserved for
// FocusableEmbed renderers), so Update re-lays the children out whenever the
// bounds changed since the last frame.
//
// **invariant:** content is non-nil and is the declared content Container's
// (host) only child for the embed's lifetime; the gear is declared hidden in
// Build and shown only while installed and the host editor is editable.
type embedWidget struct {
	*core.BaseWidget
	content core.Widget
	host    *inputs.Container
	gear    *inputs.Button
	onFrame func()
	// frameHooks are extra per-frame pumps registered while a binding dialog
	// is open (its async fetches need a frame driver — a shown dialog is
	// detached from the per-frame tree). See addFrameHook.
	frameHooks []*func()
	last       render.Rect
}

// addFrameHook registers fn to run on every Update until the returned
// remover is called.
func (w *embedWidget) addFrameHook(fn func()) func() {
	node := &fn
	w.frameHooks = append(w.frameHooks, node)
	return func() {
		for i, h := range w.frameHooks {
			if h == node {
				w.frameHooks = append(w.frameHooks[:i], w.frameHooks[i+1:]...)
				return
			}
		}
	}
}

func newEmbedWidget(id string, content core.Widget) *embedWidget {
	w := &embedWidget{BaseWidget: core.NewBaseWidget(id)}
	w.SetSelf(w)
	w.Build()
	w.host, _ = core.FindByID(w, id+".content").(*inputs.Container)
	w.host.SetLayout(&embedFillLayout{})
	w.content = content
	w.host.SetContent(content)
	return w
}

func (w *embedWidget) Update() {
	if w.onFrame != nil {
		w.onFrame()
	}
	for _, h := range w.frameHooks {
		(*h)()
	}
	w.syncGear()
	if b := w.Bounds(); b != w.last {
		w.Layout(b)
	}
}

func (w *embedWidget) Layout(r render.Rect) {
	w.SetBounds(r)
	w.last = r
	w.host.Layout(r)
	if w.gear != nil && w.gear.Base().IsVisible() {
		sz := w.gear.Measure(render.Constraints{})
		inset := theme.Active().Tokens.Space(theme.InsetUnitSm) / 2
		w.gear.Layout(render.Rect{X: r.X + r.W - sz.W - inset, Y: r.Y + inset, W: sz.W, H: sz.H})
	}
}

// swapContent replaces the hosted content widget in place (the embed's
// Widget() identity — this container — never changes, per the
// InteractiveEmbed contract). The gear is declared after the content
// Container in Build, so it always draws above the new content: no
// re-append.
func (w *embedWidget) swapContent(c core.Widget) {
	w.content = c
	w.host.SetContent(c)
	w.Layout(w.Bounds())
}

// installGear arms the settings affordance Build declared (hidden until the
// host editor is editable — no dead controls) and wires its click to open
// the embed's binding config.
func (w *embedWidget) installGear(onClick func()) {
	g, _ := core.FindByID(w, w.ID()+"-cfg").(*inputs.Button)
	if g == nil {
		return
	}
	g.SubscribeClicked(onClick)
	w.gear = g
}

// hostEditor walks the parent chain for the editor hosting this embed (the
// editor parents fence-embed widgets to itself when exposing them).
func (w *embedWidget) hostEditor() *editors.Editor {
	for p := w.Parent(); p != nil; p = p.Parent() {
		if e, ok := p.(*editors.Editor); ok {
			return e
		}
	}
	return nil
}

// syncGear shows the settings affordance only while the surrounding editor
// is editable: binding edits are document edits, so a present-mode viewer
// gets no config control (the tree's own data edits are gated separately by
// canPerform).
func (w *embedWidget) syncGear() {
	if w.gear == nil {
		return
	}
	ed := w.hostEditor()
	want := ed != nil && ed.Editable()
	if want != w.gear.Base().IsVisible() {
		w.gear.SetVisible(want)
		w.Layout(w.Bounds())
	}
}

// embedFillLayout gives every visible child the full layout area, so the
// content the embed swaps through Container.SetContent fills the embed's
// bounds exactly as a direct Layout(r) gave it: no padding, no inset, no
// natural-size shrink.
type embedFillLayout struct{ core.BaseLayout }

func (embedFillLayout) Measure(children []core.Widget, c render.Constraints) render.Size {
	w, h := 0, 0
	for _, ch := range core.VisibleChildren(children) {
		sz := ch.Measure(c)
		if sz.W > w {
			w = sz.W
		}
		if sz.H > h {
			h = sz.H
		}
	}
	return render.Size{W: w, H: h}
}

func (embedFillLayout) MinSize(children []core.Widget) render.Size {
	w, h := 0, 0
	for _, ch := range core.VisibleChildren(children) {
		mn := ch.Base().Hints.Min
		if mn.W > w {
			w = mn.W
		}
		if mn.H > h {
			h = mn.H
		}
	}
	return render.Size{W: w, H: h}
}

func (embedFillLayout) Arrange(children []core.Widget, area render.Rect) {
	for _, ch := range core.VisibleChildren(children) {
		ch.Layout(area)
	}
}
