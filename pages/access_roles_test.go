package pages

import (
	"fmt"
	"testing"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func rolesFixture() *AccessRoles {
	p := NewAccessRoles()
	p.groupID = "g1"
	p.setData([]access.RoleSummary{
		{ID: "r1", GroupID: "g1", Name: "editor", Template: "mci/editor", MemberCount: 3},
		{ID: "r2", GroupID: "g1", Name: "viewer", MemberCount: 0},
		{ID: "r3", GroupID: "g1", Name: "exception-one", Origin: "ticket-1", MemberCount: 1},
		{ID: "r4", GroupID: "g2", Name: "other-group", MemberCount: 0},
		{ID: "r5", GroupID: "g1", Name: "plugin:mci", MemberCount: 0},
	})
	return p
}

func TestAccessRolesSections(t *testing.T) {
	p := rolesFixture()
	p.ShowGroup("g1")
	var labels []string
	for _, n := range p.tree.VisibleNodes() {
		labels = append(labels, n.Label)
	}
	if len(labels) < 2 || labels[0] != "Roles" {
		t.Fatalf("labels = %v, want Roles first", labels)
	}
	foundExc := false
	for _, l := range labels {
		if l == "Exceptions" {
			foundExc = true
		}
		if l == "other-group" {
			t.Fatalf("role from another group leaked: %v", labels)
		}
	}
	if !foundExc {
		t.Fatalf("labels = %v, want Exceptions section", labels)
	}
	// exception appears after the Exceptions header
	excIdx, roleIdx := -1, -1
	for i, l := range labels {
		if l == "Exceptions" {
			excIdx = i
		}
		if l == "exception-one" {
			roleIdx = i
		}
	}
	if roleIdx < excIdx {
		t.Fatalf("exception role at %d before header at %d", roleIdx, excIdx)
	}
}

func TestAccessRolesDeleteOnlyUnmanagedEmpty(t *testing.T) {
	p := rolesFixture()
	p.ShowGroup("g1")
	check := func(id, want string) {
		// Find node by record id.
		var node *inputs.TreeNode
		for _, n := range p.tree.VisibleNodes() {
			if r, ok := n.Record["role"].(access.RoleSummary); ok && r.ID == id {
				node = n
			}
		}
		if node == nil {
			t.Fatalf("node %s not found", id)
		}
		cell := p.cellFor(node, 4)
		if cell == nil {
			t.Fatalf("col 4 cell for %s is nil", id)
		}
		// cellBox children expose buttons; a plain Button is the Open-only case.
		if _, isBox := cell.(*cellBox); isBox {
			if want == "open-only" {
				t.Errorf("%s: want Open only, got action box", id)
			}
		} else if want != "open-only" {
			t.Errorf("%s: want Delete offered", id)
		}
	}
	check("r2", "delete")
	check("r1", "open-only") // held by 3
	check("r5", "open-only") // omni-managed
}

func TestAccessRolesReloadsRows(t *testing.T) {
	p := NewAccessRoles()
	p.groupID = "g1"
	wantLabels := func(want []string) {
		var labels []string
		for _, n := range p.tree.VisibleNodes() {
			labels = append(labels, n.Label)
		}
		if len(labels) != len(want) {
			t.Fatalf("labels = %v, want %v", labels, want)
		}
		for i, w := range want {
			if labels[i] != w {
				t.Fatalf("labels = %v, want %v", labels, want)
			}
		}
	}

	p.setData([]access.RoleSummary{
		{ID: "r1", GroupID: "g1", Name: "editor", Template: "mci/editor", MemberCount: 3},
		{ID: "r2", GroupID: "g1", Name: "viewer", MemberCount: 0},
		{ID: "r3", GroupID: "g1", Name: "exception-one", Origin: "ticket-1", MemberCount: 1},
	})
	p.ShowGroup("g1")
	wantLabels([]string{"Roles", "editor", "viewer", "Exceptions", "exception-one"})

	p.setData([]access.RoleSummary{
		{ID: "r2", GroupID: "g1", Name: "viewer", MemberCount: 0},
	})
	p.ShowGroup("g1")
	wantLabels([]string{"Roles", "viewer"})

	p.setData(nil)
	p.ShowGroup("g1")
	wantLabels([]string{"Roles"})
}

func TestAccessRolesListScrolls(t *testing.T) {
	roles := make([]access.RoleSummary, 0, 40)
	for i := 0; i < 40; i++ {
		roles = append(roles, access.RoleSummary{
			ID: fmt.Sprintf("r%d", i), GroupID: "g1",
			Name: fmt.Sprintf("role-%d", i),
		})
	}
	p := NewAccessRoles()
	p.setData(roles)
	p.ShowGroup("g1")
	p.Measure(render.Constraints{MaxW: 900, MaxH: 400})
	p.Layout(render.Rect{X: 0, Y: 0, W: 900, H: 400})
	if !p.tree.ScrollsY() {
		t.Fatal("roles-tree does not scroll vertically")
	}
	if p.tree.TotalRowsHeight() <= p.tree.Bounds().H {
		t.Fatalf("rows (%dpx) do not overflow the tree (%dpx)", p.tree.TotalRowsHeight(), p.tree.Bounds().H)
	}
	b := p.tree.Bounds()
	if !p.tree.CanScroll(render.Point{X: b.X + 10, Y: b.Y + 10}, 0, 1) {
		t.Fatal("roles-tree reports it cannot scroll down")
	}
	p.tree.ScrollBy(0, 1<<30)
	if _, y := p.tree.ScrollOffset(); y <= 0 {
		t.Fatalf("scroll offset y = %d, want > 0 after scrolling to the end", y)
	}
}
