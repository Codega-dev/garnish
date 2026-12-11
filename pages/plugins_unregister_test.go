package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/data"
)

func TestRowUnregisterable(t *testing.T) {
	bound := strptr("52016faf-1d10-49bf-b3a4-6b8cc6eaa4e2")
	cases := []struct {
		why  string
		row  pluginConfigRow
		want bool
	}{
		{"approved", pluginConfigRow{Approved: strptr("approved")}, true},
		{"approved on a pre-gate server", pluginConfigRow{}, true},
		{"pending and bound", pluginConfigRow{Approved: strptr("pending"), Identity: bound}, true},
		{"pending, nobody bound", pluginConfigRow{Approved: strptr("pending")}, false},
		{"pending, empty binding", pluginConfigRow{Approved: strptr("pending"), Identity: strptr("")}, false},
		{"rejected", pluginConfigRow{Approved: strptr("rejected"), Identity: bound}, false},
	}
	for _, c := range cases {
		if got := rowUnregisterable(c.row); got != c.want {
			t.Errorf("%s: rowUnregisterable = %v, want %v", c.why, got, c.want)
		}
	}
}

// The designed header carries Unregister, the page wires it, and it
// shows only where a registration exists to withdraw.
func TestUnregisterButtonFollowsRow(t *testing.T) {
	p := NewPlugins()
	if p.btnUnregister == nil {
		t.Fatal("the plugins page does not resolve its Unregister button")
	}
	approved := verdictRowRecord("id-mci", "mci", "approved", 0)
	pendingBound := verdictRowRecord("id-git", "git", "pending", 0)
	pendingBound["identity"] = "52016faf-1d10-49bf-b3a4-6b8cc6eaa4e2"
	pendingNew := verdictRowRecord("id-new", "new", "pending", 0)
	p.applyRosterPage(data.Page[data.Row]{Items: pluginTestPage(
		data.Row{Record: approved},
		data.Row{Record: pendingBound},
		data.Row{Record: pendingNew},
	), Total: 3})
	for id, want := range map[string]bool{"id-mci": true, "id-git": true, "id-new": false} {
		p.selectPlugin(id)
		p.syncDetailActions()
		if got := p.btnUnregister.Base().IsVisible(); got != want {
			t.Errorf("%s: Unregister visible = %v, want %v", id, got, want)
		}
	}
}
