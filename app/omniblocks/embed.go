package omniblocks

import (
	"fmt"
	"sync/atomic"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/server/gql"
	"example.com/omnitable"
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
// **invariant:** content is non-nil and parented to this widget for the
// embed's lifetime; gear (when installed) is only visible while the host
// editor is editable.
type embedWidget struct {
	*core.BaseWidget
	content core.Widget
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
	w := &embedWidget{BaseWidget: core.NewBaseWidget(id), content: content}
	w.SetSelf(w)
	w.AddChild(content)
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
	w.content.Layout(r)
	if w.gear != nil && w.gear.Base().IsVisible() {
		sz := w.gear.Measure(render.Constraints{})
		inset := theme.Active().Tokens.Space(theme.InsetUnitSm) / 2
		w.gear.Layout(render.Rect{X: r.X + r.W - sz.W - inset, Y: r.Y + inset, W: sz.W, H: sz.H})
	}
}

// swapContent replaces the hosted content widget in place (the embed's
// Widget() identity — this container — never changes, per the
// InteractiveEmbed contract). The gear is re-appended so it keeps drawing
// above the new content.
func (w *embedWidget) swapContent(c core.Widget) {
	if w.content != nil {
		w.RemoveChild(w.content)
	}
	w.content = c
	w.AddChild(c)
	if w.gear != nil {
		w.RemoveChild(w.gear)
		w.AddChild(w.gear)
	}
	w.Layout(w.Bounds())
}

// installGear adds the settings affordance (hidden until the host editor is
// editable — no dead controls) that opens the embed's binding config.
func (w *embedWidget) installGear(onClick func()) {
	g := inputs.NewButton(w.ID()+"-cfg", "")
	g.SetVariant(theme.ButtonIcon)
	g.SetFlat(true)
	g.SetIconName(theme.IconSettings)
	g.SetTooltip("Settings")
	g.SetVisible(false)
	g.SubscribeClicked(onClick)
	w.gear = g
	w.AddChild(g)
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
