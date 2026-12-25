package pages

import (
	"testing"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

func accessPeopleFixture() *AccessPeople {
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system", Kind: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme", Kind: "user"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"},
		{ID: "support", Name: "Support", Path: "system.acme.support", Kind: "user"},
	}
	members := []access.Member{
		{MembershipID: "here-hand", UserID: "u1", Name: "Alice", Email: "alice@acme.test", Kind: "human", GroupID: "sales", GroupName: "Sales", RoleName: "editor"},
		{MembershipID: "here-managed", UserID: "u2", Name: "Rob", Email: "rob@acme.test", Kind: "human", GroupID: "sales", GroupName: "Sales", RoleID: "r2", RoleName: "admin", RoleException: true, RoleDenies: true, Origin: "connection:entra"},
		{MembershipID: "above", UserID: "u3", Name: "Cara", Email: "cara@acme.test", Kind: "human", GroupID: "acme", GroupName: "Acme", RoleName: "owner"},
		{MembershipID: "sibling", UserID: "u4", Name: "Sam", Email: "sam@acme.test", Kind: "human", GroupID: "support", GroupName: "Support", RoleName: "viewer"},
	}
	p := NewAccessPeople()
	p.setData(groups, members)
	return p
}

func treeChildLabels(p *AccessPeople) []string {
	root := p.tree.Root()
	if root == nil {
		return nil
	}
	out := make([]string, 0, len(root.Children))
	for _, n := range root.Children {
		out = append(out, n.Label)
	}
	return out
}

func rowNode(p *AccessPeople, label string) *inputs.TreeNode {
	root := p.tree.Root()
	if root == nil {
		return nil
	}
	for _, n := range root.Children {
		if n.Label == label {
			return n
		}
	}
	return nil
}

func TestAccessPeopleTwoSectionsAndEmptyGroup(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")
	labels := treeChildLabels(p)
	has := func(want string) bool {
		for _, got := range labels {
			if got == want {
				return true
			}
		}
		return false
	}
	if !has("Members here (2)") {
		t.Errorf("labels = %v, want section \"Members here (2)\"", labels)
	}
	if !has("Reach this group from above (1)") {
		t.Errorf("labels = %v, want section \"Reach this group from above (1)\"", labels)
	}
	if has("Sam") {
		t.Errorf("labels = %v, sibling-group member leaked in", labels)
	}

	p.ShowGroup("sys")
	labels = treeChildLabels(p)
	if len(labels) != 2 || labels[0] != "Members here (0)" || labels[1] != "Nobody holds a role here yet." {
		t.Fatalf("empty group labels = %v, want section title and empty message", labels)
	}
	for _, got := range labels {
		if got == "Reach this group from above (0)" {
			t.Fatalf("empty group rendered an above section: %v", labels)
		}
	}
}

func TestAccessPeopleManagedAndAboveOfferNoRemove(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")

	alice := rowNode(p, "Alice")
	if alice == nil {
		t.Fatal("Alice row missing")
	}
	aliceActions := findButtons(p.cellFor(alice, 3))
	if !hasButtonText(aliceActions, "Open") || !hasButtonText(aliceActions, "Remove") {
		t.Fatalf("hand-added member actions = %v, want Open and Remove", aliceActions)
	}

	rob := rowNode(p, "Rob")
	if rob == nil {
		t.Fatal("Rob row missing")
	}
	if got := findButtons(p.cellFor(rob, 3)); len(got) != 1 || got[0].Text != "Open" {
		t.Errorf("managed member actions = %v, want Open only", got)
	}
	box, ok := p.cellFor(rob, 2).(*cellBox)
	if !ok {
		t.Fatalf("managed source cell = %#v, want composed source with lock", p.cellFor(rob, 2))
	}
	var lock *inputs.Button
	for _, k := range box.Children() {
		if b, ok := k.(*inputs.Button); ok {
			lock = b
		}
	}
	if lock == nil || lock.Tooltip != "Managed by the entra sync. Remove it in the identity provider." {
		t.Errorf("managed lock = %#v, want tooltip naming the entra sync", lock)
	}

	cara := rowNode(p, "Cara")
	if cara == nil {
		t.Fatal("Cara row missing")
	}
	if got := findButtons(p.cellFor(cara, 3)); len(got) != 1 || got[0].Text != "Open" {
		t.Errorf("above member actions = %v, want Open only", got)
	}
}

func findButtons(w core.Widget) []*inputs.Button {
	if b, ok := w.(*inputs.Button); ok {
		return []*inputs.Button{b}
	}
	if box, ok := w.(*cellBox); ok {
		var out []*inputs.Button
		for _, k := range box.Children() {
			if b, ok := k.(*inputs.Button); ok {
				out = append(out, b)
			}
		}
		return out
	}
	return nil
}

func hasButtonText(bs []*inputs.Button, text string) bool {
	for _, b := range bs {
		if b.Text == text {
			return true
		}
	}
	return false
}

func TestAccessPeoplePreAttachedRowsCarryNoCellWidgets(t *testing.T) {
	// The row nodes are data only: cells come from the declared CellFor
	// renderer, not from node.Cells assigned in Go.
	p := accessPeopleFixture()
	p.ShowGroup("sales")
	for _, n := range p.tree.Root().Children {
		if len(n.Cells) != 0 {
			t.Fatalf("row %q carries hand-built Cells: %v", n.Label, n.Cells)
		}
	}
}

func TestAccessPeopleAddPeopleButtonAndEmptyConfirmWritesNothing(t *testing.T) {
	p := accessPeopleFixture()
	p.ShowGroup("sales")

	// The page itself carries exactly one button labelled "Add people", and
	// it is the primary (Filled) action.
	var addButtons []*inputs.Button
	for _, w := range p.Children() {
		if b, ok := w.(*inputs.Button); ok && b.Text == "Add people" {
			addButtons = append(addButtons, b)
		}
	}
	if len(addButtons) != 1 {
		t.Fatalf("page Add people buttons = %d, want exactly 1", len(addButtons))
	}
	if addButtons[0].Variant != theme.ButtonFilled {
		t.Errorf("Add people button variant = %v, want Filled (the page's single primary button)", addButtons[0].Variant)
	}

	p.openAdd()
	if p.addDialog.Title != "Add people to Acme / Sales" {
		t.Errorf("dialog title = %q, want %q", p.addDialog.Title, "Add people to Acme / Sales")
	}
	if !p.addDialog.IsOpen() {
		t.Fatal("Add people dialog did not open")
	}

	before := append([]access.Member(nil), p.fixedMem...)
	p.confirmAdd()
	if p.addBody.status.Text == "" {
		t.Error("confirming with no entry left the status empty, want a reason")
	}
	if !p.addDialog.IsOpen() {
		t.Error("dialog closed on a refused confirm")
	}
	if len(p.fixedMem) != len(before) {
		t.Errorf("members changed = %d, want unchanged %d", len(p.fixedMem), len(before))
	}
	p.cancelAdd()
	if p.addDialog.IsOpen() {
		t.Error("cancel did not close the dialog")
	}
}
