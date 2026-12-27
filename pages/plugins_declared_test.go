package pages

import (
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestPluginsDeclaresAboutViewAndConfigForm pins that the About view and
// the config form are declared in Build and only resolved in Go: the last
// child of pluginTabAbout is the hidden pluginAboutView behind p.aboutView,
// and the only child of pluginConfigFormHost is p.detForm.
func TestPluginsDeclaresAboutViewAndConfigForm(t *testing.T) {
	p := NewPlugins()
	tab, ok := core.FindByID(p, "pluginTabAbout").(*inputs.Container)
	if !ok || tab == nil {
		t.Fatal("the plugins page has no pluginTabAbout")
	}
	kids := tab.Children()
	if len(kids) == 0 {
		t.Fatal("pluginTabAbout has no children")
	}
	// The message and the served view, nothing else: anything more is sample
	// content showing under every plugin.
	if len(kids) != 2 {
		t.Errorf("pluginTabAbout has %d children, want the message and the about view", len(kids))
	}
	av, ok := kids[len(kids)-1].(*cards.GlimmerView)
	if !ok {
		t.Fatalf("last child of pluginTabAbout is %T, want *cards.GlimmerView", kids[len(kids)-1])
	}
	if av.ID() != "pluginAboutView" {
		t.Errorf("about view id = %q, want pluginAboutView", av.ID())
	}
	if p.aboutView != av {
		t.Error("p.aboutView is not the declared pluginAboutView")
	}
	if av.Base().IsVisible() {
		t.Error("the about view should start hidden until a served doc arrives")
	}
	host, ok := core.FindByID(p, "pluginConfigFormHost").(*inputs.Container)
	if !ok || host == nil {
		t.Fatal("the plugins page has no pluginConfigFormHost")
	}
	hkids := host.Children()
	if len(hkids) != 1 {
		t.Fatalf("pluginConfigFormHost has %d children, want exactly the declared form", len(hkids))
	}
	form, ok := hkids[0].(*cards.PluginConfig)
	if !ok {
		t.Fatalf("child of pluginConfigFormHost is %T, want *cards.PluginConfig", hkids[0])
	}
	if form.ID() != "pluginConfigForm" {
		t.Errorf("config form id = %q, want pluginConfigForm", form.ID())
	}
	if p.detForm != form {
		t.Error("p.detForm is not the declared pluginConfigForm")
	}
}

// TestPluginRosterRowIsACard pins the roster row card's shape: two stamped
// rows take sequential ids, each root holding the line plus the sub line,
// and each line holding dot, pick, spacer and mem in order.
func TestPluginRosterRowIsACard(t *testing.T) {
	p := NewPlugins()
	r1 := p.newRosterRow()
	r2 := p.newRosterRow()
	if r1.root.ID() != "plugin-row-1" {
		t.Errorf("first row id = %q, want plugin-row-1", r1.root.ID())
	}
	if r2.root.ID() != "plugin-row-2" {
		t.Errorf("second row id = %q, want plugin-row-2", r2.root.ID())
	}
	for _, rr := range []*rosterRow{r1, r2} {
		id := rr.root.ID()
		assertChildIDs(t, rr.root.Children(), []string{id + "-line", id + "-sub"})
		line, ok := core.FindByID(rr.root, id+"-line").(*inputs.Container)
		if !ok || line == nil {
			t.Fatalf("row %s has no line container", id)
		}
		assertChildIDs(t, line.Children(), []string{id + "-dot", id + "-pick", id + "-spacer", id + "-mem"})
	}
}

func assertChildIDs(t *testing.T, kids []core.Widget, want []string) {
	t.Helper()
	if len(kids) != len(want) {
		t.Fatalf("children = %d, want %d (%v)", len(kids), len(want), want)
	}
	for i, w := range want {
		if kids[i].ID() != w {
			t.Fatalf("child %d id = %q, want %q", i, kids[i].ID(), w)
		}
	}
}

// rosterDeclaredSource is a synchronous in-memory PagedSource[data.Row] for
// stamping the roster container without the server round-trip.
type rosterDeclaredSource struct {
	rows    []data.Row
	changes core.Publisher[data.Change[data.Row]]
}

func (s *rosterDeclaredSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

func (s *rosterDeclaredSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	total := len(s.rows)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: append([]data.Row{}, s.rows[offset:end]...), Total: total}, nil)
}

func (s *rosterDeclaredSource) setRows(rows []data.Row) {
	s.rows = rows
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

func rosterDeclaredRow(name, approved string) data.Row {
	record := map[string]any{"name": name, "version": "0.1.0", "status": "ready"}
	if approved != "" {
		record["approved"] = approved
	}
	return data.Row{Key: data.Key(name), Label: name, Record: record}
}

// TestPluginRosterViewHidesFilteredRows pins that the container places rows
// in source order while applyRosterView only filters: the rejected row
// stamps but hides, lifting the filter shows it, and reloading the source
// with two records (then none) leaves two rows (then zero).
func TestPluginRosterViewHidesFilteredRows(t *testing.T) {
	p := NewPlugins()
	scratch := inputs.NewContainer("scratch")
	p.roster = scratch
	src := &rosterDeclaredSource{rows: []data.Row{
		rosterDeclaredRow("alpha", ""),
		rosterDeclaredRow("beta", "rejected"),
		rosterDeclaredRow("gamma", ""),
	}}
	scratch.SetSource(src, func() (core.Widget, func(data.Row)) {
		rr := p.newRosterRow()
		return rr.root, func(r data.Row) { p.applyRosterRow(rr, r) }
	})
	scratch.Update()
	p.applyRosterView()

	kids := scratch.Children()
	if len(kids) != 3 {
		t.Fatalf("container children = %d, want 3 rows in source order", len(kids))
	}
	if len(p.order) != 2 || p.order[0] != "alpha" || p.order[1] != "gamma" {
		t.Fatalf("order = %v, want [alpha gamma] with rejected filtered", p.order)
	}
	for i, name := range []string{"alpha", "beta", "gamma"} {
		if kids[i] != p.rows[name].root {
			t.Fatalf("child %d is not the %s row: source order drifted", i, name)
		}
	}
	if p.rows["beta"].root.Base().IsVisible() {
		t.Error("the rejected row should hide until showRejected")
	}
	if !p.rows["alpha"].root.Base().IsVisible() || !p.rows["gamma"].root.Base().IsVisible() {
		t.Error("approved rows should stay visible")
	}

	p.SetShowRejected(true)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		if !p.rows[name].root.Base().IsVisible() {
			t.Errorf("row %s should show with the rejected filter lifted", name)
		}
	}
	if len(p.order) != 3 {
		t.Fatalf("order = %v after lifting, want all three", p.order)
	}

	src.setRows([]data.Row{rosterDeclaredRow("alpha", ""), rosterDeclaredRow("gamma", "")})
	scratch.Update()
	p.applyRosterView()
	if len(scratch.Children()) != 2 {
		t.Fatalf("container children = %d after reload, want 2", len(scratch.Children()))
	}
	if len(p.rows) != 2 || len(p.order) != 2 {
		t.Fatalf("rows = %d order = %v after reload, want the two survivors", len(p.rows), p.order)
	}

	src.setRows(nil)
	scratch.Update()
	p.applyRosterView()
	if len(scratch.Children()) != 0 {
		t.Fatalf("container children = %d after empty reload, want 0", len(scratch.Children()))
	}
	if len(p.rows) != 0 || len(p.order) != 0 {
		t.Fatalf("rows = %d order = %v after empty reload, want none", len(p.rows), p.order)
	}
}
