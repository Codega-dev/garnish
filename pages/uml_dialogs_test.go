package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestUmlDialogDeclaredBeforeOpen finds the shared uml-dialog under a
// freshly built Uml, before any of its three functions has opened it.
func TestUmlDialogDeclaredBeforeOpen(t *testing.T) {
	u := NewUml()
	if core.FindByID(u, "uml-dialog") == nil {
		t.Fatal("uml-dialog not found before any dialog is opened")
	}
	if _, ok := core.FindByID(u, "uml-dialog").(*dialogs.Dialog); !ok {
		t.Error("uml-dialog is not a *dialogs.Dialog")
	}
	for _, id := range []string{"uml-dialog-msg", "uml-dialog-cancel", "uml-dialog-ok", "uml-dialog-close"} {
		if core.FindByID(u, id) == nil {
			t.Errorf("%s not found under Uml", id)
		}
	}
}

// TestUmlDialogButtonVisibility pins which of the three uml-dialog buttons
// each function shows: confirmDialog shows Cancel and the ok button,
// infoDialog shows only Close, messageDialog shows only Close.
func TestUmlDialogButtonVisibility(t *testing.T) {
	u := NewUml()
	visible := func(id string) bool {
		w := core.FindByID(u, id)
		if w == nil {
			t.Fatalf("%s not found", id)
		}
		return w.Base().IsVisible()
	}
	check := func(name string, cancel, ok, close bool) {
		t.Helper()
		if got := visible("uml-dialog-cancel"); got != cancel {
			t.Errorf("%s: uml-dialog-cancel visible = %v, want %v", name, got, cancel)
		}
		if got := visible("uml-dialog-ok"); got != ok {
			t.Errorf("%s: uml-dialog-ok visible = %v, want %v", name, got, ok)
		}
		if got := visible("uml-dialog-close"); got != close {
			t.Errorf("%s: uml-dialog-close visible = %v, want %v", name, got, close)
		}
	}
	u.messageDialog("Title", "Body")
	check("messageDialog", false, false, true)
	u.confirmDialog("Title", "Body", "Apply anyway", func() {})
	check("confirmDialog", true, true, false)
	u.infoDialog("Title", "Body")
	check("infoDialog", false, false, true)
}

// TestModelsRestartDialogDeclaredBeforeOpen finds the restart dialog under a
// freshly built Models, before restartDialog has opened it.
func TestModelsRestartDialogDeclaredBeforeOpen(t *testing.T) {
	r := NewModels()
	if core.FindByID(r, "review-restart-confirm") == nil {
		t.Fatal("review-restart-confirm not found before any dialog is opened")
	}
	if _, ok := core.FindByID(r, "review-restart-confirm").(*dialogs.Dialog); !ok {
		t.Error("review-restart-confirm is not a *dialogs.Dialog")
	}
	for _, id := range []string{"review-restart-status", "review-restart-later", "review-restart-now"} {
		if core.FindByID(r, id) == nil {
			t.Errorf("%s not found under Models", id)
		}
	}
	if _, ok := core.FindByID(r, "review-restart-now").(*inputs.Button); !ok {
		t.Error("review-restart-now is not an *inputs.Button")
	}
}
