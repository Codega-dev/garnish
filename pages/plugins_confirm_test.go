package pages

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestPluginsConfirmDialogsDeclared(t *testing.T) {
	p := NewPlugins()
	ids := []string{
		"plugin-stop-confirm", "plugin-approve-confirm", "plugin-reject-confirm",
		"plugin-unregister-confirm", "plugin-schema-review",
		"plugin-restart-confirm", "plugin-start-confirm",
	}
	for _, id := range ids {
		if _, ok := core.FindByID(p, id).(*dialogs.Dialog); !ok {
			t.Errorf("dialog %q not found before any open", id)
		}
	}
	p.rows["id-alpha"] = &rosterRow{row: pluginConfigRow{ID: "id-alpha", Name: "alpha"}}
	p.rows["id-beta"] = &rosterRow{row: pluginConfigRow{ID: "id-beta", Name: "beta"}}

	p.confirmStop("id-alpha")
	status, _ := core.FindByID(p, "plugin-stop-status").(*inputs.Label)
	if status == nil {
		t.Fatal("no plugin-stop-status")
	}
	if !strings.Contains(status.Text, "alpha") {
		t.Fatalf("first stop status = %q, want alpha", status.Text)
	}
	p.confirmStop("id-beta")
	if !strings.Contains(status.Text, "beta") {
		t.Fatalf("second stop status = %q, want beta", status.Text)
	}
	if p.confirmID != "id-beta" {
		t.Fatalf("held confirm id = %q, want id-beta", p.confirmID)
	}
	var actedOn []string
	p.setEnabledHook = func(id string, on bool) {
		if !on {
			actedOn = append(actedOn, id)
		}
	}
	btn, _ := core.FindByID(p, "plugin-stop-confirm-btn").(*inputs.Button)
	if btn == nil {
		t.Fatal("no plugin-stop-confirm-btn")
	}
	btn.TriggerClick()
	dlg, _ := core.FindByID(p, "plugin-stop-confirm").(*dialogs.Dialog)
	if dlg == nil {
		t.Fatal("no plugin-stop-confirm dialog")
	}
	if dlg.IsOpen() {
		t.Error("stop dialog still open after confirming")
	}
	if len(actedOn) != 1 || actedOn[0] != "id-beta" {
		t.Errorf("setEnabledPlugin acted on %v, want [id-beta]", actedOn)
	}
}
