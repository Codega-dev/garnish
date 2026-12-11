package views

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
)

// testAppAction declares an application action on reg and reports its runs.
func testAppAction(t *testing.T, reg *action.Registry, id string) *int {
	t.Helper()
	if err := reg.Declare(action.Action{ID: id, Label: id}); err != nil {
		t.Fatalf("Declare %q: %v", id, err)
	}
	ran := 0
	if _, err := reg.Handle(nil, id, action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		ran++
		return action.Result{Message: "app"}, nil
	}}); err != nil {
		t.Fatalf("Handle %q: %v", id, err)
	}
	return &ran
}

// For a mounted plugin view: refresh runs the view's handler; a dotted id
// reaches the proxy with its arguments in order; an application action
// declared on the registry is NOT reachable from a wire inside the view.
func TestScope_PluginViewIsSealed(t *testing.T) {
	reg := action.New()
	ranApp := testAppAction(t, reg, "apptest")
	root, leaf := scopeChain()
	s := NewScope(reg, root)

	var refreshed [][]any
	s.Bind("refresh", func(args []any) { refreshed = append(refreshed, args) })

	var gotHandler string
	var gotArgs []any
	results := make(chan string, 4)
	s.Fallback(Proxy(DottedIDs,
		func(handler string, args []any) (string, error) {
			gotHandler, gotArgs = handler, args
			return "queued", nil
		},
		func(line string) { results <- line }))

	if _, err := s.Fire(leaf, "refresh", []any{"now"}); err != nil {
		t.Fatalf("Fire refresh: %v", err)
	}
	if len(refreshed) != 1 || len(refreshed[0]) != 1 || refreshed[0][0] != "now" {
		t.Fatalf("refresh calls = %v, want one refresh(now)", refreshed)
	}

	if _, err := s.Fire(leaf, "mci.decide", []any{"b-1", "ok"}); err != nil {
		t.Fatalf("Fire mci.decide: %v", err)
	}
	select {
	case r := <-results:
		if r != "queued" {
			t.Fatalf("proxy result = %q, want queued", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("proxy result never reported")
	}
	if gotHandler != "mci.decide" || len(gotArgs) != 2 || gotArgs[0] != "b-1" || gotArgs[1] != "ok" {
		t.Fatalf("transport got (%q, %v), want (mci.decide [b-1 ok])", gotHandler, gotArgs)
	}

	if _, err := s.Fire(leaf, "apptest", nil); err == nil {
		t.Fatal("application action resolved from inside the sealed view")
	}
	if *ranApp != 0 {
		t.Fatalf("application handler ran %d times from a view wire", *ranApp)
	}
}

// For a saved view: refresh runs; a dotted id is a no-op and makes no
// network call; an application action is not reachable. The saved shape
// installs no fallback at all.
func TestScope_SavedViewRunsRefreshOnly(t *testing.T) {
	reg := action.New()
	ranApp := testAppAction(t, reg, "apptest")
	root, leaf := scopeChain()
	s := NewScope(reg, root)

	refreshed := 0
	s.Bind("refresh", func([]any) { refreshed++ })

	if _, err := s.Fire(leaf, "refresh", nil); err != nil || refreshed != 1 {
		t.Fatalf("refresh ran=%d err=%v", refreshed, err)
	}
	// No fallback installed: a dotted id resolves nowhere and would make
	// no network call (there is no transport to call).
	if _, err := s.Fire(leaf, "mci.decide", []any{"b-1"}); err == nil {
		t.Fatal("dotted id resolved in a saved view with no fallback")
	}
	if _, err := s.Fire(leaf, "apptest", nil); err == nil {
		t.Fatal("application action resolved from inside the saved view")
	}
	if *ranApp != 0 {
		t.Fatalf("application handler ran %d times from a saved-view wire", *ranApp)
	}
}

// A sender outside the sealed root cannot reach the view's commands —
// containment is checked before resolution, so a misrouted wire cannot
// escape outward either.
func TestScope_SenderOutsideViewCannotReach(t *testing.T) {
	reg := action.New()
	root := core.NewBaseWidget("root")
	leaf := core.NewBaseWidget("leaf")
	root.AddChild(leaf)
	outside := core.NewBaseWidget("outside")
	s := NewScope(reg, root)
	ran := false
	s.Bind("refresh", func([]any) { ran = true })
	if _, err := s.Fire(outside, "refresh", nil); err == nil {
		t.Fatal("sender outside the view reached the view's command")
	}
	if ran {
		t.Fatal("view handler ran for an outside sender")
	}
}

// After unmount the scope's handlers are gone, the fallback is gone, and
// the seal is lifted: the application's action resolves again from the
// same widget.
func TestScope_CloseRemovesScope(t *testing.T) {
	reg := action.New()
	ranApp := testAppAction(t, reg, "apptest")
	root, leaf := scopeChain()
	s := NewScope(reg, root)

	ranView := false
	s.Bind("refresh", func([]any) { ranView = true })
	proxied := false
	s.Fallback(Proxy(DottedIDs,
		func(string, []any) (string, error) { proxied = true; return "", nil }, nil))

	if _, err := s.Fire(leaf, "apptest", nil); err == nil {
		t.Fatal("premise: application action must not resolve inside the sealed view")
	}
	s.Close()
	if _, ok := reg.Resolve(leaf, "refresh"); ok {
		t.Fatal("Close left the view handler resolving")
	}
	if _, ok := reg.Resolve(leaf, "mci.x"); ok {
		t.Fatal("Close left the fallback resolving")
	}
	if _, err := s.Fire(leaf, "refresh", nil); err == nil {
		t.Fatal("Fire after Close should report unresolved")
	}
	if _, err := reg.Run(context.Background(), leaf, "apptest", action.EmptyArgs()); err != nil {
		t.Fatalf("application action should resolve again after the seal lifts: %v", err)
	}
	if *ranApp != 1 {
		t.Fatalf("application handler ran %d times, want 1 after unmount", *ranApp)
	}
	if ranView || proxied {
		t.Fatal("view bindings ran after unmount")
	}
}

// An id that does not resolve inside the view logs once per id, not once
// per wire fire.
func TestScope_UnknownCommandLogsOnce(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	root, leaf := scopeChain()
	s := NewScope(action.New(), root)
	for i := 0; i < 3; i++ {
		if _, err := s.Fire(leaf, "nope", nil); err == nil {
			t.Fatal("unknown command should report unresolved")
		}
	}
	if n := strings.Count(buf.String(), `"nope"`); n != 1 {
		t.Fatalf("log mentions = %d, want 1: %q", n, buf.String())
	}
}
