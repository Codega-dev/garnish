package access

import (
	"reflect"
	"testing"
)

func testCatalog() Catalog {
	return BuildCatalog(CatalogInput{
		Tables: []SchemaTable{
			{Name: "Invoices", Fragment: "core"},
			{Name: "AccessRequests", IsTicket: true, Fragment: "core"},
			{Name: "acme_Notes", Fragment: "acme"},
		},
		Plugins:  []PluginHandlers{{Plugin: "mci", Handlers: []string{"Run", "Plan"}}},
		Channels: []ChannelDecl{{Name: "chat.*", Open: false}, {Name: "doc.*", Open: true}},
	})
}

func section(cat Catalog, name string) Section {
	for _, s := range cat.Sections {
		if s.Name == name {
			return s
		}
	}
	return Section{}
}

func TestBuildCatalog(t *testing.T) {
	cat := testCatalog()
	var names []string
	for _, s := range cat.Sections {
		names = append(names, s.Name)
	}
	if want := []string{"Data", "Handlers", "Channels", "Special"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("sections = %v, want %v", names, want)
	}
	data := section(cat, "Data")
	if len(data.Rows) != 3 {
		t.Fatalf("Data rows = %d, want 3 (a table with no rule anywhere still appears)", len(data.Rows))
	}
	byResource := map[string]Row{}
	for _, r := range data.Rows {
		byResource[r.Resource] = r
	}
	if got := byResource["invoices"].Actions; !reflect.DeepEqual(got, []string{"read", "write", "delete", "subscribe"}) {
		t.Fatalf("plain table actions = %v", got)
	}
	if got := len(byResource["accessrequests"].Actions); got != 7 {
		t.Fatalf("ticket kind actions = %d, want 7: %v", got, byResource["accessrequests"].Actions)
	}
	h := section(cat, "Handlers")
	if len(h.Rows) != 2 || !reflect.DeepEqual(h.Rows[0].Actions, []string{"invoke"}) || h.Rows[0].Resource != "handler:run" {
		t.Fatalf("Handlers = %+v", h.Rows)
	}
	ch := section(cat, "Channels")
	if len(ch.Rows) != 1 || !reflect.DeepEqual(ch.Rows[0].Actions, []string{"write", "subscribe"}) || ch.Rows[0].Resource != "channel:chat.*" {
		t.Fatalf("Channels = %+v (open channel must be excluded)", ch.Rows)
	}
	sp := section(cat, "Special")
	if len(sp.Rows) != 2 || sp.Rows[0].Resource != "schema" || sp.Rows[1].Resource != "sharedfilters" {
		t.Fatalf("Special = %+v", sp.Rows)
	}
	if sp.Rows[0].Label != "Schema changes" || sp.Rows[1].Label != "Shared filters" {
		t.Fatalf("Special labels = %q, %q, want Schema changes, Shared filters", sp.Rows[0].Label, sp.Rows[1].Label)
	}
	for _, r := range sp.Rows {
		if !reflect.DeepEqual(r.Actions, []string{"write"}) {
			t.Fatalf("Special %s actions = %v", r.Resource, r.Actions)
		}
	}
}

func TestGridFromRules(t *testing.T) {
	cat := testCatalog()
	g := GridFromRules(cat, []Rule{
		{ID: "1", Resource: "invoices", Action: "read", Effect: "allow"},
		{ID: "2", Resource: "invoices", Action: "read", Effect: "deny"},
		{ID: "3", Resource: "invoices", Action: "write", Effect: "allow", Conditional: true},
		{ID: "4", Resource: "unknown_thing", Action: "read", Effect: "allow"},
	})
	c, ok := g.CellFor("invoices", "read")
	if !ok || c.State != CellDeny {
		t.Fatalf("allow+deny cell = %+v ok=%v, want deny", c, ok)
	}
	c, _ = g.CellFor("invoices", "write")
	if !c.Conditional || c.State != CellAllow {
		t.Fatalf("conditional cell = %+v, want allow+conditional", c)
	}
	if len(g.Other) != 1 || g.Other[0].Resource != "unknown_thing" {
		t.Fatalf("Other = %+v, want the unknown-resource rule", g.Other)
	}
}

func edited(g Grid, resource, action string, state CellState) Grid {
	cells := make(map[CellKey]Cell, len(g.Resolved))
	for k, v := range g.Resolved {
		cells[k] = v
	}
	g.Resolved = cells
	g.Resolved[CellKeyFor(resource, action)] = Cell{State: state}
	return g
}

func TestDiffRules(t *testing.T) {
	cat := testCatalog()
	before := GridFromRules(cat, []Rule{
		{ID: "1", Resource: "invoices", Action: "read", Effect: "allow"},
		{ID: "2", Resource: "invoices", Action: "write", Effect: "allow"},
		{ID: "3", Resource: "invoices", Action: "delete", Effect: "allow"},
		{ID: "4", Resource: "invoices", Action: "delete", Effect: "allow"},
		{ID: "5", Resource: "invoices", Action: "subscribe", Effect: "allow", Conditional: true},
	})
	if got := DiffRules(before, before); len(got) != 0 {
		t.Fatalf("untouched grid produced %v", got)
	}
	if got := DiffRules(before, edited(before, "invoices", "read", CellDeny)); !reflect.DeepEqual(got, []Change{{Kind: ChangeUpdate, RuleID: "1", Resource: "invoices", Action: "read", Effect: "deny"}}) {
		t.Fatalf("allow->deny = %v", got)
	}
	if got := DiffRules(before, edited(before, "handler:run", "invoke", CellAllow)); !reflect.DeepEqual(got, []Change{{Kind: ChangeCreate, Resource: "handler:run", Action: "invoke", Effect: "allow"}}) {
		t.Fatalf("none->allow = %v", got)
	}
	if got := DiffRules(before, edited(before, "invoices", "write", CellNone)); !reflect.DeepEqual(got, []Change{{Kind: ChangeDelete, RuleID: "2", Resource: "invoices", Action: "write"}}) {
		t.Fatalf("allow->none = %v", got)
	}
	got := DiffRules(before, edited(before, "invoices", "delete", CellDeny))
	if len(got) != 3 || got[0].Kind != ChangeDelete || got[1].Kind != ChangeDelete || got[2].Kind != ChangeCreate || got[2].Effect != "deny" {
		t.Fatalf("two unconditional rules replaced = %v, want delete+delete+create(deny)", got)
	}
	if got := DiffRules(before, edited(before, "invoices", "subscribe", CellDeny)); len(got) != 0 {
		t.Fatalf("Conditional cell produced %v", got)
	}
}

func TestSummary(t *testing.T) {
	cat := testCatalog()
	empty := GridFromRules(cat, nil)
	if got := Summary(empty); !reflect.DeepEqual(got, []string{"This role allows nothing."}) {
		t.Fatalf("empty = %v", got)
	}
	g := GridFromRules(cat, []Rule{
		{ID: "1", Resource: "invoices", Action: "read", Effect: "allow"},
		{ID: "2", Resource: "accessrequests", Action: "read", Effect: "allow"},
		{ID: "3", Resource: "handler:run", Action: "invoke", Effect: "allow", Conditional: true},
		{ID: "4", Resource: "invoices", Action: "delete", Effect: "deny"},
	})
	got := Summary(g)
	want := []string{
		"Can view invoices, accessrequests.",
		"Can run run (with a condition).",
		"Can never delete invoices, whatever other roles say.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Summary = %v, want %v", got, want)
	}
}
