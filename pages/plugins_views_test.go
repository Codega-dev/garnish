package pages

import (
	"context"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func mciStatusDoc() *views.Doc {
	return &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "status", Children: []models.NodeJSON{
			{Type: "Label", ID: "msg"},
			{Type: "Button", ID: "reload"},
		}},
		Records: []views.DocRecord{{
			Target: "status",
			Fields: []views.DocField{{Target: "msg", Column: "statusMessage"}},
		}},
		Wires: []views.DocWire{
			{SenderID: "reload", Signal: "Clicked", Command: "refresh"},
		},
	}
}

// With no doc source the About tab hides its view — the page reads exactly
// as before for instances whose plugins serve no docs.
func TestPluginViews_EmptyWithNoSource(t *testing.T) {
	prev := PluginViewDocs
	PluginViewDocs = nil
	t.Cleanup(func() { PluginViewDocs = prev })

	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true, "status": "ready",
	})
	if p.aboutView.Base().IsVisible() {
		t.Fatal("no doc source, yet a served view shows")
	}
}

// A served doc renders inside its About view through the shared renderer with ids
// prefixed per plugin, and its push-only scope shows the pushed row.
func TestPluginViews_RendersServedDoc(t *testing.T) {
	prev := PluginViewDocs
	PluginViewDocs = func() map[string]*views.Doc {
		return map[string]*views.Doc{"mci": mciStatusDoc()}
	}
	t.Cleanup(func() { PluginViewDocs = prev })

	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true, "status": "ready",
	})
	if !p.aboutView.Base().IsVisible() {
		t.Fatal("served doc left the About view hidden")
	}
	p.aboutView.SetRow(map[string]any{"statusMessage": "all green"})
	lbl, _ := core.FindByID(p.aboutView, "view-mci/msg").(*inputs.Label)
	if lbl == nil {
		t.Fatal("rendered doc lost its label")
	}
	if lbl.Text != "all green" {
		t.Errorf("label = %q, want the pushed row", lbl.Text)
	}
	btn, _ := core.FindByID(p.aboutView, "view-mci/reload").(*inputs.Button)
	if btn == nil {
		t.Fatal("rendered doc lost its button")
	}
	// The host refresh command must resolve — firing it remounts the doc
	// instead of panicking on an unknown command.
	btn.TriggerClick()
	if !p.aboutView.Base().IsVisible() {
		t.Fatal("refresh dropped the About view")
	}
}

// A button wired to a plugin-prefixed command proxies through the
// reverse-RPC transport and reports the reply on the About tab's status line.
func TestPluginViews_ProxyReportsOnCard(t *testing.T) {
	prevDocs := PluginViewDocs
	PluginViewDocs = func() map[string]*views.Doc {
		return map[string]*views.Doc{"mci": {
			Root: models.NodeJSON{Type: "Container", ID: "status", Children: []models.NodeJSON{
				{Type: "Button", ID: "retry"},
			}},
			Wires: []views.DocWire{
				{SenderID: "retry", Signal: "Clicked", Command: "mci.retry"},
			},
		}}
	}
	t.Cleanup(func() { PluginViewDocs = prevDocs })
	prevCall := PluginViewCall
	PluginViewCall = func(_ context.Context, handler string, _ []any) (string, error) {
		if handler != "mci.retry" {
			t.Errorf("proxy handler = %q, want mci.retry", handler)
		}
		return "queued", nil
	}
	t.Cleanup(func() { PluginViewCall = prevCall })

	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true, "status": "ready",
	})

	btn, _ := core.FindByID(p.aboutView, "view-mci/retry").(*inputs.Button)
	if btn == nil {
		t.Fatal("rendered doc lost its button")
	}
	btn.TriggerClick()

	deadline := time.Now().Add(3 * time.Second)
	for {
		p.drain()
		if p.aboutMsg.Text == "queued" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("proxied command never reported on the About tab")
		}
	}
}

// A button wired to a plugin-prefixed command forwards its arguments in
// order to the reverse-RPC transport.
func TestPluginViews_ProxyReceivesArgsInOrder(t *testing.T) {
	prevDocs := PluginViewDocs
	PluginViewDocs = func() map[string]*views.Doc {
		return map[string]*views.Doc{"mci": {
			Root: models.NodeJSON{Type: "Container", ID: "status", Children: []models.NodeJSON{
				{Type: "Button", ID: "retry"},
			}},
			Wires: []views.DocWire{
				{SenderID: "retry", Signal: "Clicked", Command: "mci.retry", Args: []views.DocArg{{Value: "b-1"}, {Value: "ok"}}},
			},
		}}
	}
	t.Cleanup(func() { PluginViewDocs = prevDocs })
	// views.Proxy runs the call on its own goroutine, so the stub hands the
	// args over through a buffered channel instead of a shared variable the
	// test goroutine would read unsynchronised.
	argsCh := make(chan []any, 1)
	prevCall := PluginViewCall
	PluginViewCall = func(_ context.Context, handler string, args []any) (string, error) {
		argsCh <- append([]any(nil), args...)
		return "queued", nil
	}
	t.Cleanup(func() { PluginViewCall = prevCall })

	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true, "status": "ready",
	})

	btn, _ := core.FindByID(p.aboutView, "view-mci/retry").(*inputs.Button)
	if btn == nil {
		t.Fatal("rendered doc lost its button")
	}
	btn.TriggerClick()

	// Generous deadline: the wait is a select on the handoff channel and a
	// short tick, not a busy spin against a few seconds of wall clock, so a
	// loaded machine running the suite in parallel still lands.
	deadline := time.After(30 * time.Second)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	var gotArgs []any
	for gotArgs == nil {
		p.drain()
		select {
		case gotArgs = <-argsCh:
		case <-deadline:
			t.Fatal("proxied command never reached the transport")
		case <-tick.C:
		}
	}
	if len(gotArgs) != 2 || gotArgs[0] != "b-1" || gotArgs[1] != "ok" {
		t.Fatalf("proxy args = %v, want [b-1 ok] in order", gotArgs)
	}
}

// An application action declared on the registry cannot be reached from a
// wire inside a mounted plugin view: refresh still runs the view's
// handler, the bare application id is a no-op.
func TestPluginViews_SealedScopeBlocksApplicationActions(t *testing.T) {
	prevDocs := PluginViewDocs
	PluginViewDocs = func() map[string]*views.Doc {
		return map[string]*views.Doc{"mci": {
			Root: models.NodeJSON{Type: "Container", ID: "status", Children: []models.NodeJSON{
				{Type: "Button", ID: "reload"},
				{Type: "Button", ID: "sneaky"},
			}},
			Wires: []views.DocWire{
				{SenderID: "reload", Signal: "Clicked", Command: "refresh"},
				{SenderID: "sneaky", Signal: "Clicked", Command: "apptest"},
			},
		}}
	}
	t.Cleanup(func() { PluginViewDocs = prevDocs })

	reg := action.New()
	ranApp := 0
	if err := reg.Declare(action.Action{ID: "apptest", Label: "apptest"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Handle(nil, "apptest", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		ranApp++
		return action.Result{}, nil
	}}); err != nil {
		t.Fatal(err)
	}

	p := NewPlugins()
	p.commands = reg
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true, "status": "ready",
	})

	sneaky, _ := core.FindByID(p.aboutView, "view-mci/sneaky").(*inputs.Button)
	if sneaky == nil {
		t.Fatal("rendered doc lost its button")
	}
	sneaky.TriggerClick()
	if ranApp != 0 {
		t.Fatal("application action ran from a wire inside the plugin view")
	}
	if _, ok := reg.Resolve(p.aboutView, "refresh"); !ok {
		t.Fatal("view's own refresh command does not resolve inside the view")
	}
	reload, _ := core.FindByID(p.aboutView, "view-mci/reload").(*inputs.Button)
	if reload == nil {
		t.Fatal("rendered doc lost its reload button")
	}
	reload.TriggerClick()
	if !p.aboutView.Base().IsVisible() {
		t.Fatal("refresh dropped the About view")
	}
}

// Remounting the detail view closes the old scope: a forced remount does
// not stack proxy fallbacks, so one click reports exactly once.
func TestPluginViews_RemountClosesOldScope(t *testing.T) {
	prevDocs := PluginViewDocs
	doc := &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "status", Children: []models.NodeJSON{
			{Type: "Button", ID: "retry"},
		}},
		Wires: []views.DocWire{
			{SenderID: "retry", Signal: "Clicked", Command: "mci.retry"},
		},
	}
	PluginViewDocs = func() map[string]*views.Doc { return map[string]*views.Doc{"mci": doc} }
	t.Cleanup(func() { PluginViewDocs = prevDocs })
	// Same handoff as the args test: views.Proxy calls the transport off
	// goroutine, so an unsynchronised `calls++` in the stub races the
	// test goroutine's read. A buffered channel keeps the count and the
	// order of the calls, which is what the assert checks.
	callsCh := make(chan struct{}, 8)
	prevCall := PluginViewCall
	PluginViewCall = func(_ context.Context, _ string, _ []any) (string, error) {
		callsCh <- struct{}{}
		return "queued", nil
	}
	t.Cleanup(func() { PluginViewCall = prevCall })

	p := NewPlugins()
	deliverRow(p, map[string]any{
		"name": "mci", "version": "0.1.0", "connected": true, "status": "ready",
	})
	clickRetry := func() {
		t.Helper()
		btn, _ := core.FindByID(p.aboutView, "view-mci/retry").(*inputs.Button)
		if btn == nil {
			t.Fatal("rendered doc lost its button")
		}
		btn.TriggerClick()
	}
	clickRetry()
	p.mountDetailView(doc, true)
	first := p.viewScope
	if first == nil {
		t.Fatal("remount left no scope")
	}
	clickRetry()

	deadline := time.After(30 * time.Second)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	calls := 0
	for calls < 2 {
		p.drain()
		select {
		case <-callsCh:
			calls++
		case <-deadline:
			t.Fatalf("proxied calls = %d, want exactly 2 (old fallback must be gone)", calls)
		case <-tick.C:
		}
	}
	if len(callsCh) != 0 {
		t.Fatalf("proxied calls = %d, want exactly 2 (old fallback must be gone)", calls+len(callsCh))
	}
}
