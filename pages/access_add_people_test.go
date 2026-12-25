package pages

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"

	"example.com/garnish/app/access"
	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func addPeopleFixture(b *AccessAddPeople) {
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
	}
	group := groups[2]
	roles := []accessrequests.Role{
		{ID: "r-view", GroupID: "sales", Name: "viewer"},
		{ID: "r-ed", GroupID: "sales", Name: "editor", HasDeny: true, Denies: []string{"delete ticket"}},
		{ID: "r-exc", GroupID: "sales", Name: "exception role", Origin: "ticket-1"},
	}
	b.openFixed(group, groups, roles)
}

func splitted(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestAccessAddPeoplePreviewLinesFromServerSteps(t *testing.T) {
	b := NewAccessAddPeople()
	addPeopleFixture(b)
	b.addFn = func(ctx context.Context, groupID, roleID string, entries []string, dryRun bool) (access.AddPeopleResult, error) {
		if !dryRun {
			t.Error("preview used a real call")
		}
		return access.AddPeopleResult{Steps: []access.ServerStep{
			{Entry: "lee@acme.example", Kind: "membership"},
			{Entry: "bea@acme.example", Kind: "invite"},
		}}, nil
	}
	b.entries.SetValues([]string{"lee@acme.example", "bea@acme.example"})
	b.onEntriesChanged()
	b.roles.SetValue("editor")
	b.onRoleChanged(inputs.RadioChangeEvent{Index: 1, Value: "editor"})
	// Wait for the debounced dry run.
	testwait.Until(t, 5*time.Second, "preview lines", func() bool {
		return strings.Contains(b.what.Text, "lee@acme.example has an account")
	})
	lines := splitted(b.what.Text)
	want := []string{
		"lee@acme.example has an account and gets editor now. Their open sessions end and they sign in again.",
		"bea@acme.example has not signed in yet and gets editor at first sign-in.",
		access.ReachSentence([]access.Group{
			{ID: "sys", Name: "System", Path: "system", Kind: "system"},
			{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
			{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
		}, "sales"),
		"editor has deny rules. They override every other role these people hold.",
	}
	if len(lines) != len(want) {
		t.Fatalf("what lines = %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}

	// Another role without deny rules drops the deny-rules sentence.
	b.roles.SetValue("viewer")
	b.onRoleChanged(inputs.RadioChangeEvent{Index: 0, Value: "viewer"})
	testwait.Until(t, 5*time.Second, "deny sentence dropped", func() bool {
		return !strings.Contains(b.what.Text, "has deny rules")
	})
	if strings.Contains(b.what.Text, "has deny rules") {
		t.Errorf("viewer preview shows deny sentence: %q", b.what.Text)
	}
}

func TestAccessAddPeopleRoleListLeavesOutExceptionsAndMarksDeny(t *testing.T) {
	b := NewAccessAddPeople()
	addPeopleFixture(b)

	if got := b.roles.Options; len(got) != 2 || got[0] != "viewer" || got[1] != "editor" {
		t.Fatalf("role options = %v, want viewer and editor only (exception role left out)", got)
	}
	if !b.roles.Base().IsVisible() {
		t.Error("role list is hidden with roles defined")
	}
	if b.noRoles.Base().IsVisible() {
		t.Error("no-roles line is visible with roles defined")
	}

	viewI := -1
	for i, o := range b.roles.Options {
		if o == "viewer" {
			viewI = i
		}
	}
	if viewI < 0 || (viewI < len(b.roles.OptionWidgets) && b.roles.OptionWidgets[viewI] != nil) {
		t.Errorf("viewer card has unexpected background widget: %v", b.roles.OptionWidgets)
	}
	var denyChip *inputs.Chip
	for i, o := range b.roles.Options {
		if o != "editor" {
			continue
		}
		if i >= len(b.roles.OptionWidgets) || b.roles.OptionWidgets[i] == nil {
			t.Fatalf("editor card missing deny warning chip")
		}
		chip, ok := core.FindByID(b.roles.OptionWidgets[i], "access-add-people-role-r-ed-deny").(*inputs.Chip)
		if !ok || chip == nil {
			t.Fatalf("editor card has no deny chip: %#v", b.roles.OptionWidgets[i])
		}
		denyChip = chip
	}
	if denyChip == nil || denyChip.Text != "Has deny rules" {
		t.Fatalf("deny chip = %#v, want text %q", denyChip, "Has deny rules")
	}
}

func TestAccessAddPeopleNoRolesMessage(t *testing.T) {
	b := NewAccessAddPeople()
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "sales", Name: "Sales", Path: "system.sales", Kind: "user"},
	}
	b.openFixed(groups[1], groups, nil)
	if b.noRoles.Text != "This group has no roles yet." {
		t.Errorf("no roles label = %q, want the no-roles message", b.noRoles.Text)
	}
	if !b.noRoles.Base().IsVisible() {
		t.Error("no-roles message hidden when the group has no roles")
	}
	if b.roles.Base().IsVisible() {
		t.Error("role list visible when the group has no roles")
	}
}

func TestAccessAddPeoplePrepareReasons(t *testing.T) {
	b := NewAccessAddPeople()
	addPeopleFixture(b)

	if _, _, _, reason := b.prepareAdd(); reason == "" {
		t.Error("prepareAdd with no entry returned no reason")
	}
	b.entries.SetValues([]string{"bea@acme.example"})
	b.onEntriesChanged()
	if _, _, _, reason := b.prepareAdd(); reason == "" {
		t.Error("prepareAdd with no role returned no reason")
	}
	b.entries.SetValues([]string{"lee"})
	b.onEntriesChanged()
	if _, _, _, reason := b.prepareAdd(); !strings.Contains(reason, "email address") {
		t.Errorf("prepareAdd with an invalid entry = %q, want the accepted-entry reason", reason)
	}
	// Valid input returns group, role and entries.
	b.entries.SetValues([]string{"bea@acme.example"})
	b.onEntriesChanged()
	b.roles.SetValue("viewer")
	b.onRoleChanged(inputs.RadioChangeEvent{Index: 0, Value: "viewer"})
	gid, rid, entries, reason := b.prepareAdd()
	if reason != "" || gid != "sales" || rid != "r-view" || len(entries) != 1 || entries[0] != "bea@acme.example" {
		t.Errorf("prepareAdd = %q %q %v %q, want sales r-view [bea@acme.example] \"\"", gid, rid, entries, reason)
	}
}
