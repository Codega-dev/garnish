package pages

import (
	"testing"

	"example.com/garnish/app/access"
)

func TestAccessTitle(t *testing.T) {
	groups := []access.Group{
		{ID: "sys", Name: "System", Path: "system"},
		{ID: "acme", Name: "Acme", Path: "system.acme"},
		{ID: "sales", Name: "Sales", Path: "system.acme.sales"},
		{ID: "top", Name: "Top Org", Path: "toporg"},
		{ID: "topsales", Name: "Top Sales", Path: "toporg.sales"},
	}
	tests := []struct {
		name string
		id   string
		want string
	}{
		{name: "system shown when selected", id: "sys", want: "System"},
		{name: "system omitted below root", id: "sales", want: "Acme / Sales"},
		{name: "top-level tree", id: "topsales", want: "Top Org / Top Sales"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := accessTitle(groups, tc.id); got != tc.want {
				t.Fatalf("accessTitle(%s) = %q, want %q", tc.id, got, tc.want)
			}
		})
	}
}

func TestAccessEmptyServerHidesPeople(t *testing.T) {
	p := NewAccess()
	p.showGroups(nil)
	if root := p.tree.Root(); root == nil || len(root.Children) != 0 {
		t.Fatalf("empty server tree root = %+v, want an empty tree", root)
	}
	if p.detail.IsVisible() {
		t.Fatal("empty server left the people area visible")
	}
}

func TestAccessFailedLoadShowsAlert(t *testing.T) {
	p := NewAccess()
	p.showFailure("server refused the group list")
	if !p.alert.Open || p.alert.BodyText() != "server refused the group list" {
		t.Fatalf("alert Open=%v body=%q, want open with reason", p.alert.Open, p.alert.BodyText())
	}
}
