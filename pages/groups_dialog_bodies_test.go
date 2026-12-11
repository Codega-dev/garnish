package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestGroupsRequestBody_RoleTableFollowsRoles(t *testing.T) {
	roles := []accessrequests.Role{
		{ID: "r1", Name: "Role One", Template: "tmpl1"},
		{ID: "r2", Name: "Role Two", Template: "tmpl2", HasDeny: true, Denies: []string{"x y"}},
		{ID: "r3", Name: "Role Three", Template: "tmpl3"},
	}
	cases := []struct {
		roles []accessrequests.Role
		want  string
	}{
		{roles, "groups-request-roles groups-request-branch groups-request-resource groups-request-action groups-request-status"},
		{roles[:1], "groups-request-roles groups-request-branch groups-request-resource groups-request-action groups-request-status"},
		{nil, "groups-request-branch groups-request-resource groups-request-action groups-request-status"},
	}
	for _, c := range cases {
		b := NewGroupsRequestBody("groups-request-body", c.roles)
		if len(b.Children()) != 5 {
			t.Errorf("children = %d, want 5", len(b.Children()))
		}
		var ids []string
		for _, ch := range b.Children() {
			if ch.Base().IsVisible() {
				ids = append(ids, ch.ID())
			}
		}
		if got := strings.Join(ids, " "); got != c.want {
			t.Errorf("visible children = %q, want %q", got, c.want)
		}
		root := b.roles.Root()
		if root == nil {
			t.Fatalf("root nil")
		}
		if got := len(root.Children); got != len(c.roles) {
			t.Errorf("role count = %d, want %d", got, len(c.roles))
		}
	}
	one := []accessrequests.Role{{ID: "r2", Name: "Role Two", Template: "tmpl2"}}
	b := NewGroupsRequestBody("groups-request-body", one)
	b.pickRole(inputs.RowActivated{Node: b.roles.Root().Children[0]})
	if b.Picked() != "r2" {
		t.Errorf("Picked = %q, want r2", b.Picked())
	}
}

func TestGroupsFoldBody_OffersTargets(t *testing.T) {
	targets := []accessrequests.Role{
		{ID: "t1", Name: "Target 1"},
		{ID: "t2", Name: "Target 2"},
	}
	b := NewGroupsFoldBody("groups-fold-body", targets)
	var ids []string
	for _, c := range b.Children() {
		ids = append(ids, c.ID())
	}
	if got := strings.Join(ids, " "); got != "groups-fold-target groups-fold-blast groups-fold-status" {
		t.Errorf("children = %q", got)
	}
	b.Picker().SetValue("t2")
	r, ok := b.Target()
	if !ok || r.ID != "t2" {
		t.Errorf("Target = %+v, %v", r, ok)
	}
}
