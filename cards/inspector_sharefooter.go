package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// InspectorShareFooter is the popover footer for the current selection: the
// "Share this list…" (→ static shared list) and "Bind to data…" (→ query
// wizard) actions for an un-shared promotable list. The empty-schema hint
// and the already-shared caption stay plain labels in inspector.go — they
// carry no composition — so this card owns only the two-button row.
//
// The row skeleton (both buttons) is declared in
// inspector_sharefooter.glimmer.go; this keeps only behaviour. A hook the
// host did not wire hides its button (no dead controls); with neither hook
// the caller keeps nil instead of stamping an empty footer.
type InspectorShareFooter struct {
	*inputs.Container

	share *inputs.Button
	bind  *inputs.Button

	onShare func()
	onBind  func()
}

// NewInspectorShareFooter builds the footer row over the fixed
// ip-list-actions id: both buttons declared, each hidden until its setter
// offers it. The host drives the content via SetShareVisible/SetBindVisible
// and SetOnShare/SetOnBind.
func NewInspectorShareFooter() *InspectorShareFooter {
	f := &InspectorShareFooter{Container: inputs.NewContainer("ip-list-actions")}
	f.Build()
	f.share, _ = core.FindByID(f, "ip-share-list").(*inputs.Button)
	f.bind, _ = core.FindByID(f, "ip-bind-data").(*inputs.Button)
	f.share.SubscribeClicked(func() {
		if f.onShare != nil {
			f.onShare()
		}
	})
	f.bind.SubscribeClicked(func() {
		if f.onBind != nil {
			f.onBind()
		}
	})
	f.SetShareVisible(false)
	f.SetBindVisible(false)
	return f
}

// SetShareVisible toggles the "Share this list…" button.
func (f *InspectorShareFooter) SetShareVisible(show bool) {
	if f.share != nil {
		f.share.SetVisible(show)
	}
}

// SetBindVisible toggles the "Bind to data…" button.
func (f *InspectorShareFooter) SetBindVisible(show bool) {
	if f.bind != nil {
		f.bind.SetVisible(show)
	}
}

// SetOnShare registers the promotion hook the share button fires.
func (f *InspectorShareFooter) SetOnShare(fn func()) { f.onShare = fn }

// SetOnBind registers the wizard hook the bind button fires.
func (f *InspectorShareFooter) SetOnBind(fn func()) { f.onBind = fn }
