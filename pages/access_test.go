package pages

import (
	"fmt"
	"testing"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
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
	if p.tree.Source() == nil {
		t.Fatal("empty server left the tree with no source")
	}
	if len(p.tree.VisibleNodes()) != 0 {
		t.Fatalf("empty server tree visible nodes = %d, want 0", len(p.tree.VisibleNodes()))
	}
	if p.detail.IsVisible() {
		t.Fatal("empty server left the people area visible")
	}
	if p.selectedID != "" {
		t.Fatalf("empty server selectedID = %q, want empty", p.selectedID)
	}
}

func TestAccessGroupTreeFromSource(t *testing.T) {
	p := NewAccess()
	p.showGroups([]access.Group{
		{ID: "sales", Name: "Sales", Path: "system.acme.sales"},
		{ID: "acme", Name: "Acme", Path: "system.acme"},
		{ID: "personal", Name: "Personal", Path: "system.personal", Kind: "personal"},
		{ID: "system", Name: "System", Path: "system"},
		{ID: "toporg", Name: "Top Org", Path: "toporg"},
	})
	if p.tree.Source() == nil {
		t.Fatal("group tree has no source")
	}
	var labels []string
	for _, node := range p.tree.VisibleNodes() {
		labels = append(labels, node.Label)
	}
	want := []string{"System", "Acme", "Sales", "Top Org"}
	if len(labels) != len(want) {
		t.Fatalf("visible labels = %v, want %v", labels, want)
	}
	for i, w := range want {
		if labels[i] != w {
			t.Fatalf("visible labels = %v, want %v", labels, want)
		}
	}
	if p.selectedID != "system" {
		t.Fatalf("selectedID = %q, want %q", p.selectedID, "system")
	}
	sel := p.tree.SelectedNode()
	if sel == nil {
		t.Fatal("tree has no selected node")
	}
	if sel.Record["id"] != "system" {
		t.Fatalf("selected node record id = %v, want %q", sel.Record["id"], "system")
	}
}

func TestAccessTabs(t *testing.T) {
	p := NewAccess()
	if p.tabs == nil {
		t.Fatal("Access has no TabView")
	}
	// The tab strip's buttons carry the tab labels.
	var labels []string
	for _, w := range p.tabs.Children() {
		if b, ok := w.(*inputs.Button); ok {
			labels = append(labels, b.Label.Text)
		}
	}
	if len(labels) != 2 || labels[0] != "People" || labels[1] != "Roles" {
		t.Fatalf("tab labels = %v, want [People Roles]", labels)
	}
	if p.people == nil || p.roles == nil || p.editor == nil {
		t.Fatal("Access missing people/roles/editor composites")
	}
	_ = core.FindByID
}

func TestAccessFailedLoadShowsAlert(t *testing.T) {
	p := NewAccess()
	p.showFailure("server refused the group list")
	if !p.alert.Open || p.alert.BodyText() != "server refused the group list" {
		t.Fatalf("alert Open=%v body=%q, want open with reason", p.alert.Open, p.alert.BodyText())
	}
}

func TestAccessGroupTreeScrolls(t *testing.T) {
	groups := []access.Group{{ID: "root", Name: "Root", Path: "root"}}
	for i := 0; i < 60; i++ {
		groups = append(groups, access.Group{
			ID: fmt.Sprintf("g%d", i), Name: fmt.Sprintf("Group %d", i),
			Path: fmt.Sprintf("root.g%d", i),
		})
	}
	p := NewAccess()
	p.showGroups(groups)
	p.Measure(render.Constraints{MaxW: 900, MaxH: 400})
	p.Layout(render.Rect{X: 0, Y: 0, W: 900, H: 400})
	if !p.tree.ScrollsY() {
		t.Fatal("access-tree does not scroll vertically")
	}
	if p.tree.TotalRowsHeight() <= p.tree.Bounds().H {
		t.Fatalf("rows (%dpx) do not overflow the tree (%dpx)", p.tree.TotalRowsHeight(), p.tree.Bounds().H)
	}
	b := p.tree.Bounds()
	if !p.tree.CanScroll(render.Point{X: b.X + 10, Y: b.Y + 10}, 0, 1) {
		t.Fatal("access-tree reports it cannot scroll down")
	}
	p.tree.ScrollBy(0, 1<<30)
	if _, y := p.tree.ScrollOffset(); y <= 0 {
		t.Fatalf("scroll offset y = %d, want > 0 after scrolling to the end", y)
	}
}
