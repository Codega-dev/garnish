package pagetemplates

import (
	"strings"
	"testing"

	"example.com/garnish/app/pagegen"
)

// The rename that stops a placeholder shadowing a real entity has to hold up
// when the obvious replacement name is taken too.
func TestPlaceholderRenameCascades(t *testing.T) {
	tmpl, ok := Get("data-table")
	if !ok {
		t.Skip("data-table not registered")
	}
	placeholder := tmpl.Slots[0].Placeholder.Name // "Items"

	// Declare the placeholder's name AND the name the rename would reach for.
	available := []pagegen.EntitySpec{
		namedEntity(placeholder, "a"),
		namedEntity(placeholder+"Sample", "b"),
		namedEntity(placeholder+"Sample2", "c"),
	}
	_, _, placeholders, _ := expandWith(tmpl, nil, available, "page X")
	if len(placeholders) != 1 {
		t.Fatalf("got %d placeholders", len(placeholders))
	}
	for _, e := range available {
		if foldKey(placeholders[0].Name) == foldKey(e.Name) {
			t.Fatalf("renamed placeholder %q still collides with declared entity %q",
				placeholders[0].Name, e.Name)
		}
	}
}

// A placeholder must not collide with an entity another slot was bound to,
// even when that entity is not one the spec declared — the two slots would
// otherwise collapse onto one entity and the bound one would silently show
// sample data.
func TestPlaceholderDoesNotCollideWithABoundEntity(t *testing.T) {
	tmpl, ok := Get("tabbed")
	if !ok {
		t.Skip("tabbed not registered")
	}
	// The name the FIRST slot's placeholder would take, bound to the second
	// slot. With no declared entities there is nothing to seed the taken set
	// from except the bindings themselves.
	first := tmpl.Slots[0].Placeholder.Name

	_, bySlot, placeholders, _ := expandWith(tmpl,
		map[string]string{tmpl.Slots[1].Name: first}, nil, "page X")

	if bySlot[tmpl.Slots[0].Name] == bySlot[tmpl.Slots[1].Name] {
		t.Errorf("both slots resolved to entity %q; the bound slot will render the "+
			"placeholder's sample data and the binder will skip it",
			bySlot[tmpl.Slots[0].Name])
	}
	for _, p := range placeholders {
		if foldKey(p.Name) == foldKey(first) {
			t.Errorf("placeholder %q took the name the other slot is bound to", p.Name)
		}
	}
}

// Two templated pages in one spec must not interfere: each page's placeholders
// are its own.
func TestTwoTemplatedPagesKeepSeparatePlaceholders(t *testing.T) {
	res, _, err := generateGate(pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{namedEntity("Invoice", "invoice_column")},
		Pages: []pagegen.PageLayout{
			{Name: "One", Template: "data-table", Bind: map[string]string{"items": "Invoice"}},
			{Name: "Two", Template: "data-table"}, // unbound -> placeholder
		},
	}, pagegen.Options{Templates: Library{}})
	if err != nil {
		t.Fatal(err)
	}
	// Page one shows the real entity...
	if !strings.Contains(string(res.Pages[0].Source), "Invoice column") {
		t.Errorf("page one lost its bound entity:\n%s", res.Pages[0].Source)
	}
	// ...and page two's placeholder must not have leaked into it.
	for _, b := range res.Pages[0].Page.Bindables {
		if b.Placeholder {
			t.Errorf("page one has a placeholder bindable: %+v", b)
		}
	}
	// Page two auto-binds the single declared entity, since one slot and one
	// entity is unambiguous.
	for _, b := range res.Pages[1].Page.Bindables {
		if b.Entity != "Invoice" {
			t.Errorf("page two read %q, expected the only declared entity", b.Entity)
		}
	}
}

// The auto-bind must not fire when it would be a guess.
func TestAutoBindOnlyFiresWhenUnambiguous(t *testing.T) {
	cases := []struct {
		name     string
		entities []pagegen.EntitySpec
		template string
		wantAuto bool
	}{
		{"one slot one entity", []pagegen.EntitySpec{namedEntity("A", "x")}, "data-table", true},
		{"one slot two entities", []pagegen.EntitySpec{namedEntity("A", "x"), namedEntity("B", "y")}, "data-table", false},
		{"two slots one entity", []pagegen.EntitySpec{namedEntity("A", "x")}, "tabbed", false},
		{"one slot no entities", nil, "data-table", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tmpl, ok := Get(c.template)
			if !ok {
				t.Skip()
			}
			_, bySlot, placeholders, _ := expandWith(tmpl, nil, c.entities, "page X")
			autoBound := len(placeholders) < len(tmpl.Slots)
			if autoBound != c.wantAuto {
				t.Errorf("auto-bound=%v, want %v (bySlot=%v)", autoBound, c.wantAuto, bySlot)
			}
			if c.wantAuto && bySlot[tmpl.Slots[0].Name] != c.entities[0].Name {
				t.Errorf("auto-bound to %q, want %q", bySlot[tmpl.Slots[0].Name], c.entities[0].Name)
			}
		})
	}
}

// Slot resolution must be total: every slot gets exactly one entity, and no two
// slots share one unless the template's own layout says so.
func TestEverySlotGetsItsOwnEntity(t *testing.T) {
	for _, tmpl := range All() {
		if len(tmpl.Slots) < 2 {
			continue
		}
		t.Run(tmpl.ID, func(t *testing.T) {
			for _, available := range [][]pagegen.EntitySpec{
				nil,
				{namedEntity("A", "x")},
				{namedEntity("A", "x"), namedEntity("B", "y")},
				{namedEntity(tmpl.Slots[0].Placeholder.Name, "x")},
			} {
				_, bySlot, _, _ := expandWith(tmpl, nil, available, "page X")
				seen := map[string]string{}
				for slot, entity := range bySlot {
					if prior, dup := seen[foldKey(entity)]; dup {
						t.Errorf("slots %q and %q both resolved to %q", prior, slot, entity)
					}
					seen[foldKey(entity)] = slot
				}
			}
		})
	}
}
