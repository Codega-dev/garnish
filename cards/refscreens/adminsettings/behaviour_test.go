package adminsettings

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func statusOf(m *Members, id string) string {
	for _, r := range m.rows {
		if r.ID == id {
			return r.Status
		}
	}
	return ""
}

// TestSuspendAndRemoveChangeTheDirectory: Suspend and Remove change the rows
// the table shows, not only the toast.
func TestSuspendAndRemoveChangeTheDirectory(t *testing.T) {
	theme.SetTheme(themes.Light())
	m := NewMembers()
	draw(m, pageW, pageH, nil)
	total := len(m.rows)
	m.suspend([]string{"u03"})
	if got := statusOf(m, "u03"); got != "Suspended" {
		t.Errorf("Suspend left status %q", got)
	}
	m.remove([]string{"u03"})
	if len(m.rows) != total-1 || statusOf(m, "u03") != "" {
		t.Errorf("Remove left %d rows (want %d), u03 status %q", len(m.rows), total-1, statusOf(m, "u03"))
	}
}

// TestBulkBarActsOnTheSelection: with rows checked, Suspend and Remove in the
// bulk bar apply to exactly those rows and the bar goes away.
func TestBulkBarActsOnTheSelection(t *testing.T) {
	theme.SetTheme(themes.Light())
	m := NewMembers()
	draw(m, pageW, pageH, nil)
	tr := m.tree()
	nodes := tr.VisibleNodes()
	tr.SetSelected(nodes[0], true)
	tr.SetSelected(nodes[1], true)
	m.onSelectionCount(tr.SelectionCount())
	if !core.FindByID(m, "members-bulk").Base().IsVisible() {
		t.Fatal("bulk bar hidden with two rows selected")
	}
	m.suspendSelected()
	if statusOf(m, "u01") != "Suspended" || statusOf(m, "u02") != "Suspended" || statusOf(m, "u03") != "Active" {
		t.Errorf("bulk Suspend hit the wrong rows: u01=%q u02=%q u03=%q", statusOf(m, "u01"), statusOf(m, "u02"), statusOf(m, "u03"))
	}
	if core.FindByID(m, "members-bulk").Base().IsVisible() {
		t.Errorf("bulk bar still showing after the action")
	}
	before := len(m.rows)
	draw(m, pageW, pageH, nil)
	tr = m.tree()
	tr.SetSelected(tr.VisibleNodes()[0], true)
	m.removeSelected()
	if len(m.rows) != before-1 {
		t.Errorf("bulk Remove left %d rows, want %d", len(m.rows), before-1)
	}
}

// TestInviteAddsInvitedMembers: sending an invitation adds one Invited row per
// address, in the chosen role.
func TestInviteAddsInvitedMembers(t *testing.T) {
	theme.SetTheme(themes.Light())
	withDispatcher(t)
	m := NewMembers()
	draw(m, pageW, pageH, nil)
	before := len(m.rows)
	ci := core.FindByID(m, "members-invite-emails").(*inputs.ChipInput)
	ci.SetValues([]string{"ana.reyes@northwind.test", "kofi.mensah@northwind.test"})
	m.sendInvite()
	if len(m.rows) != before+2 {
		t.Fatalf("invite left %d rows, want %d", len(m.rows), before+2)
	}
	last := m.rows[len(m.rows)-1]
	if last.Name != "Kofi Mensah" || last.Status != "Invited" || last.Role != "Member" {
		t.Errorf("invited row = %+v", last)
	}
}

// TestFiltersNarrowTheRows: search and the role filter reduce the table.
func TestFiltersNarrowTheRows(t *testing.T) {
	theme.SetTheme(themes.Light())
	m := NewMembers()
	m.onSearch("garcia-no-such-person")
	if n := len(m.filtered()); n != 0 {
		t.Errorf("search left %d rows", n)
	}
	m.clearFilters()
	m.onRoleFilter(inputs.ComboChangeEvent{Value: "Owner"})
	if n := len(m.filtered()); n != 1 {
		t.Errorf("role filter Owner left %d rows, want 1", n)
	}
	m.onRoleFilter(inputs.ComboChangeEvent{Value: "All roles"})
	m.onStatusFilter(inputs.ComboChangeEvent{Value: "All statuses"})
	if n := len(m.filtered()); n != len(m.rows) {
		t.Errorf("choosing the All options left %d of %d rows", n, len(m.rows))
	}
}

// TestDiscardRestoresTheProfile: Discard puts the saved profile back and turns
// Save off again.
func TestDiscardRestoresTheProfile(t *testing.T) {
	theme.SetTheme(themes.Light())
	s := NewOrgSettings()
	save := s.saveButton()
	if save.Enabled {
		t.Fatal("Save starts enabled")
	}
	name := core.FindByID(s, "settings-name").(*inputs.TextInput)
	name.SetText("Northwind Traders")
	if !save.Enabled {
		t.Fatal("editing the name did not enable Save")
	}
	s.discard()
	if name.Text() != "Northwind" || save.Enabled {
		t.Errorf("after Discard name=%q Save enabled=%v", name.Text(), save.Enabled)
	}
}

// TestSavedProfileMatchesBuild: Discard's saved values are what Build declares,
// so the page shows no edit before anyone types.
func TestSavedProfileMatchesBuild(t *testing.T) {
	theme.SetTheme(themes.Light())
	s := NewOrgSettings()
	for id, want := range savedProfile {
		if got := core.FindByID(s, id).(*inputs.TextInput).Text(); got != want {
			t.Errorf("%s: Build declares %q, saved profile says %q", id, got, want)
		}
	}
	if s.dirty {
		t.Error("a fresh page is dirty")
	}
}

// TestArchiveTogglesTheBanner: Archive shows the banner and offers Unarchive.
func TestArchiveTogglesTheBanner(t *testing.T) {
	theme.SetTheme(themes.Light())
	s := NewOrgSettings()
	banner := core.FindByID(s, "settings-archived")
	btn := core.FindByID(s, "settings-danger-archive-btn").(*inputs.Button)
	if banner.Base().IsVisible() || btn.Text != "Archive" {
		t.Fatalf("fresh page: banner visible=%v button %q", banner.Base().IsVisible(), btn.Text)
	}
	s.toggleArchive()
	if !banner.Base().IsVisible() || btn.Text != "Unarchive" {
		t.Errorf("archived: banner visible=%v button %q", banner.Base().IsVisible(), btn.Text)
	}
	s.toggleArchive()
	if banner.Base().IsVisible() || btn.Text != "Archive" {
		t.Errorf("restored: banner visible=%v button %q", banner.Base().IsVisible(), btn.Text)
	}
}

// TestPushOptionsFollowTheirParent: the push options enable with the Push box.
func TestPushOptionsFollowTheirParent(t *testing.T) {
	theme.SetTheme(themes.Light())
	s := NewOrgSettings()
	kids := core.FindByID(s, "settings-push-children").(*inputs.Checkbox)
	if kids.Enabled {
		t.Fatal("push options start enabled")
	}
	s.onPushChanged([]int{0})
	if !kids.Enabled {
		t.Error("checking Push did not enable its options")
	}
	s.onPushChanged(nil)
	if kids.Enabled {
		t.Error("unchecking Push left its options enabled")
	}
}

// TestNavStartsOnGeneral: the settings navigation opens with General selected.
func TestNavStartsOnGeneral(t *testing.T) {
	theme.SetTheme(themes.Light())
	s := NewOrgSettings()
	draw(s, pageW, pageH, nil)
	nav := core.FindByID(s, "settings-nav-list").(*inputs.Tree)
	sel := nav.SelectedNodes()
	if len(sel) != 1 || sel[0].Record["key"] != "general" {
		t.Errorf("selected nav rows = %v", sel)
	}
}
