package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// The five confirm dialogs are declared in Build() and found by id before
// any is opened; closed they draw nothing and take no layout room.
func TestConfirmDialogsDeclaredBeforeOpen(t *testing.T) {
	s := newTestShell(t)
	d := designerOf(t, s)
	for _, id := range []string{"unsaved-close-confirm", "project-switch-editors-confirm"} {
		if dlg, ok := core.FindByID(s, id).(*dialogs.Dialog); !ok || dlg == nil || dlg.IsOpen() {
			t.Fatalf("%s not a closed declared dialog under MainPage", id)
		}
	}
	for _, id := range []string{"canvas-close-confirm", "project-switch-confirm", "schema-confirm"} {
		if dlg, ok := core.FindByID(d, id).(*dialogs.Dialog); !ok || dlg == nil || dlg.IsOpen() {
			t.Fatalf("%s not a closed declared dialog under Designer", id)
		}
	}
}

// confirmSchemaDialog reuses the one declared dialog: the second call
// replaces the title and callbacks, and confirming runs only the second.
func TestConfirmSchemaDialogSecondCallWins(t *testing.T) {
	d := newTestDesigner(t)
	ran := []string{}
	d.confirmSchemaDialog("First title", "first message", "First", func() { ran = append(ran, "first-confirm") }, func() { ran = append(ran, "first-cancel") })
	d.confirmSchemaDialog("Second title", "second message", "Second", func() { ran = append(ran, "second-confirm") }, func() { ran = append(ran, "second-cancel") })
	dlg, ok := core.FindByID(d, "schema-confirm").(*dialogs.Dialog)
	if !ok || dlg == nil {
		t.Fatal("schema-confirm dialog not found")
	}
	if dlg.Title != "Second title" {
		t.Fatalf("title = %q, want %q", dlg.Title, "Second title")
	}
	if !dlg.IsOpen() {
		t.Fatal("schema-confirm dialog is not open after the second call")
	}
	okBtn, _ := core.FindByID(d, "schema-confirm-ok").(*inputs.Button)
	if okBtn == nil {
		t.Fatal("schema-confirm-ok button not found")
	}
	if okBtn.Text != "Second" {
		t.Fatalf("confirm label = %q, want %q", okBtn.Text, "Second")
	}
	okBtn.TriggerClick()
	if len(ran) != 1 || ran[0] != "second-confirm" {
		t.Fatalf("callbacks run = %v, want only second-confirm", ran)
	}
	if dlg.IsOpen() {
		t.Fatal("schema-confirm dialog still open after confirm")
	}
}

// The declared schema-confirm Cancel runs only the pending cancel callback.
func TestConfirmSchemaDialogCancelRunsPendingCancel(t *testing.T) {
	d := newTestDesigner(t)
	ran := []string{}
	d.confirmSchemaDialog("Title", "message", "OK", func() { ran = append(ran, "confirm") }, func() { ran = append(ran, "cancel") })
	cancel, _ := core.FindByID(d, "schema-confirm-cancel").(*inputs.Button)
	if cancel == nil {
		t.Fatal("schema-confirm-cancel button not found")
	}
	cancel.TriggerClick()
	if len(ran) != 1 || ran[0] != "cancel" {
		t.Fatalf("callbacks run = %v, want only cancel", ran)
	}
}
