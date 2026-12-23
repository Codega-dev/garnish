package pages

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestFailedShortcutShowsMessage: a bound chord whose handler returns an error
// produces exactly one error toast naming the action's label and the error;
// a successful chord adds none, and unmounting stops the subscription.
func TestFailedShortcutShowsMessage(t *testing.T) {
	s := newTestShell(t)
	if err := s.commands.Declare(action.Action{ID: "test.explode", Label: "Explode"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.commands.Handle(nil, "test.explode", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		return action.Result{}, errors.New("boom")
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.commands.Bind(action.Chord{Key: core.KeyF9}, "test.explode"); err != nil {
		t.Fatal(err)
	}
	if !s.commands.HandleKey(&core.KeyEvent{Key: core.KeyF9}, core.Widget(s)) {
		t.Fatal("bound chord did not report handled")
	}
	toasts := mainToasts(t, s)
	if len(toasts) != 1 {
		t.Fatalf("toasts after failed shortcut = %d, want 1", len(toasts))
	}
	if !strings.Contains(toasts[0].Body, "Explode") || !strings.Contains(toasts[0].Body, "boom") {
		t.Fatalf("toast body = %q, want action label and error text", toasts[0].Body)
	}
	if toasts[0].Severity != inputs.NoticeError {
		t.Errorf("toast severity = %v, want Error", toasts[0].Severity)
	}

	// A successful action produces no message.
	if err := s.commands.Declare(action.Action{ID: "test.calm", Label: "Calm"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.commands.Handle(nil, "test.calm", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		return action.Result{Message: "fine"}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.commands.Bind(action.Chord{Key: core.KeyF10}, "test.calm"); err != nil {
		t.Fatal(err)
	}
	if !s.commands.HandleKey(&core.KeyEvent{Key: core.KeyF10}, core.Widget(s)) {
		t.Fatal("calm chord did not report handled")
	}
	if got := mainToasts(t, s); len(got) != 1 {
		t.Fatalf("toasts after successful shortcut = %d, want still 1", len(got))
	}

	// Unmounting unsubscribes: a later failure is not shown.
	if err := s.commands.Declare(action.Action{ID: "test.after", Label: "After"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.commands.Handle(nil, "test.after", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		return action.Result{}, errors.New("late")
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.commands.Bind(action.Chord{Key: core.KeyF11}, "test.after"); err != nil {
		t.Fatal(err)
	}
	core.FireUnmount(s)
	if !s.commands.HandleKey(&core.KeyEvent{Key: core.KeyF11}, core.Widget(s)) {
		t.Fatal("late chord did not report handled")
	}
	if got := mainToasts(t, s); len(got) != 1 {
		t.Fatalf("toasts after unmounted failure = %d, want still 1", len(got))
	}
}
