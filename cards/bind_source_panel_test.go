package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// slotIDs reports the picker slot's child ids in order.
func slotIDs(p *BindSourcePanel) []string {
	if p.pickerHost == nil {
		return nil
	}
	var out []string
	for _, ch := range p.pickerHost.Children() {
		out = append(out, ch.ID())
	}
	return out
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The picker slot stamps the host's picker ahead of the trailing "New server
// table" action: mounting replaces the row, clearing empties it, and the
// action stays last throughout.
func TestBindSourcePanel_PickerSlotChildIDs(t *testing.T) {
	p := NewBindSourcePanel(BindEnv{})
	if p.pickerHost == nil {
		t.Fatal("SourcePickerHost missing")
	}
	if got := slotIDs(p); !equalIDs(got, []string{"NewServerTable"}) {
		t.Fatalf("empty slot = %v, want [NewServerTable]", got)
	}

	a := inputs.NewLabel("stand-in-a", "a")
	p.SetPicker(a)
	if got := slotIDs(p); !equalIDs(got, []string{"stand-in-a", "NewServerTable"}) {
		t.Fatalf("mounted slot = %v, want [stand-in-a NewServerTable]", got)
	}
	if core.FindByID(p, "stand-in-a") == nil {
		t.Error("SetPicker did not mount the host's picker")
	}

	b := inputs.NewLabel("stand-in-b", "b")
	p.SetPicker(b)
	if got := slotIDs(p); !equalIDs(got, []string{"stand-in-b", "NewServerTable"}) {
		t.Fatalf("replaced slot = %v, want [stand-in-b NewServerTable]", got)
	}
	if core.FindByID(p, "stand-in-a") != nil {
		t.Error("replacing the picker must drop the previous one")
	}

	p.SetPicker(nil)
	if got := slotIDs(p); !equalIDs(got, []string{"NewServerTable"}) {
		t.Fatalf("cleared slot = %v, want [NewServerTable]", got)
	}

	p.SetPicker(a)
	p.SetNewTableVisible(true)
	btn, _ := core.FindByID(p, "NewServerTable").(*inputs.Button)
	if btn == nil || !btn.IsVisible() {
		t.Fatal("NewServerTable must resolve and show after SetNewTableVisible(true)")
	}
	if got := slotIDs(p); !equalIDs(got, []string{"stand-in-a", "NewServerTable"}) {
		t.Fatalf("visible-action slot = %v, want [stand-in-a NewServerTable]", got)
	}
	p.SetNewTableVisible(false)
	if btn.IsVisible() {
		t.Error("NewServerTable must hide after SetNewTableVisible(false)")
	}
	if got := slotIDs(p); !equalIDs(got, []string{"stand-in-a", "NewServerTable"}) {
		t.Fatalf("hidden-action slot = %v, want the action pinned last", got)
	}
}
