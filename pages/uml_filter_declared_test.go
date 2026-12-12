package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestUmlGroupChipsStamp pins the declared chip row's contract: Build
// declares uml-groups hidden as the page's second child, an import stamps
// one chip per group through the row's SetSource, a filter toggle restamps
// the variants, and a document switch empties and hides the row.
func TestUmlGroupChipsStamp(t *testing.T) {
	doc := models.New()
	u := newUmlForImportTest(doc)
	u.pendingUI = make(chan func(), 16) // as NewUml builds it; post() blocks on nil
	u.Build()

	row, ok := core.FindByID(u, "uml-groups").(*inputs.Container)
	if !ok {
		t.Fatal("Build declared no uml-groups container")
	}
	kids := u.Children()
	if len(kids) < 2 {
		t.Fatalf("page has %d children; the chip row must be the second", len(kids))
	}
	if kids[1] != core.Widget(row) || kids[1].ID() != "uml-groups" {
		t.Error("uml-groups is not the page's second child")
	}
	if row.IsVisible() {
		t.Error("the declared chip row starts visible; it must stay hidden until groups exist")
	}

	u = filterFixture(t, doc)
	row, ok = core.FindByID(u, "uml-groups").(*inputs.Container)
	if !ok {
		t.Fatal("import lost the declared chip row")
	}
	if !row.IsVisible() {
		t.Error("the chip row is hidden while groups exist")
	}
	if row.Source() == nil {
		t.Error("the chip row has no source bound")
	}
	chips := row.Children()
	if len(chips) != len(u.groups) {
		t.Fatalf("row holds %d children for %d groups", len(chips), len(u.groups))
	}
	for i, g := range u.groups {
		chip, ok := chips[i].(*inputs.Chip)
		if !ok {
			t.Fatalf("child %d is %T, want *inputs.Chip", i, chips[i])
		}
		if want := "uml-group-" + g.id; chip.ID() != want {
			t.Errorf("child %d has id %q, want %q", i, chip.ID(), want)
		}
		if want := chipLabel(g); chip.Text != want {
			t.Errorf("chip %q has label %q, want %q", chip.ID(), chip.Text, want)
		}
	}

	u.setGroupHidden("frag:g1", true)
	if n := len(row.Children()); n != len(u.groups) {
		t.Fatalf("toggling a group left %d chips, want %d (the count is unchanged)", n, len(u.groups))
	}
	for _, chip := range row.Children() {
		c, ok := chip.(*inputs.Chip)
		if !ok {
			t.Fatalf("rebuilt row holds %T, want *inputs.Chip", chip)
		}
		want := inputs.ChipFilled
		if c.ID() == "uml-group-frag:g1" {
			want = inputs.ChipOutlined
		}
		if c.ChipVariant != want {
			t.Errorf("chip %q reads %v, want %v", c.ID(), c.ChipVariant, want)
		}
	}

	u.SetDocument(models.New())
	if n := len(row.Children()); n != 0 {
		t.Errorf("switching documents left %d chips in the row", n)
	}
	if row.IsVisible() {
		t.Error("the empty chip row is visible after the document switch")
	}
}

// TestUmlFilterPanelIsDeclared pins the filter panel's contract: the card
// declares its title and checkbox, an import fills the options from the
// groups, and a change fired through the card hides the unchecked groups'
// members.
func TestUmlFilterPanelIsDeclared(t *testing.T) {
	alone := NewUmlFilterPanel()
	if alone.ID() != "uml-filter-panel" {
		t.Errorf("card id = %q, want %q", alone.ID(), "uml-filter-panel")
	}
	title, ok := core.FindByID(alone, "uml-filter-title").(*inputs.Label)
	if !ok {
		t.Fatal("the card declares no uml-filter-title label")
	}
	if title.Text != "Groups" {
		t.Errorf("title reads %q, want %q", title.Text, "Groups")
	}
	checks, ok := core.FindByID(alone, "uml-filter-checks").(*inputs.Checkbox)
	if !ok {
		t.Fatal("the card declares no uml-filter-checks checkbox")
	}

	// The fill method mirrors its arguments: one option per label, checked
	// exactly for the set's true entries.
	alone.SetGroups([]string{"alpha", "beta", "gamma"}, map[int]bool{0: true, 2: true})
	if len(checks.Options) != 3 || checks.Options[0] != "alpha" || checks.Options[1] != "beta" || checks.Options[2] != "gamma" {
		t.Errorf("SetGroups left options %q, want [alpha beta gamma]", checks.Options)
	}
	if len(checks.Selected) != 2 || !checks.Selected[0] || checks.Selected[1] || !checks.Selected[2] {
		t.Errorf("SetGroups left selection %v, want {0:true 2:true}", checks.Selected)
	}

	// The Build wire routes the checkbox's Changed signal to the page
	// callback: press option 1 and the callback receives the same indices
	// the list reports.
	var got []int
	alone.OnSelection = func(s []int) { got = s }
	alone.Layout(render.Rect{X: 0, Y: 0, W: 240, H: 240})
	r, ok := checks.OptionRect(1)
	if !ok {
		t.Fatal("option 1 has no rect after layout")
	}
	checks.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}})
	want := checks.SelectedIndexes()
	if len(got) != len(want) {
		t.Fatalf("the Changed callback received %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the Changed callback received %v, want %v", got, want)
		}
	}

	doc := models.New()
	u := filterFixture(t, doc)
	panel, ok := u.binder.diagram.Panel().(*UmlFilterPanel)
	if !ok {
		t.Fatalf("panel is %T, want *UmlFilterPanel", u.binder.diagram.Panel())
	}
	checks, ok = core.FindByID(panel, "uml-filter-checks").(*inputs.Checkbox)
	if !ok {
		t.Fatal("panel has no checkbox list")
	}
	if len(checks.Options) != len(u.groups) {
		t.Fatalf("panel has %d options for %d groups", len(checks.Options), len(u.groups))
	}
	for i, g := range u.groups {
		if want := chipLabel(g); checks.Options[i] != want {
			t.Errorf("option %d reads %q, want %q", i, checks.Options[i], want)
		}
	}

	// filterFixture: frag:g1=[A], frag:g2=[B,C] — selection []int{1} keeps
	// only group 1, hiding group 0's members.
	panel.selectionChanged([]int{1})
	if !nodeHidden(t, u, "A") {
		t.Error("firing selection []int{1} left A visible")
	}
	if nodeHidden(t, u, "B") || nodeHidden(t, u, "C") {
		t.Error("firing selection []int{1} hid tables outside the unchecked group")
	}
}
