package pagetemplates

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/pagegen"
)

// This file is deliberately adversarial: it goes after the seams where the two
// heads, the registry, and the expansion meet, on the assumption that the
// interesting bugs live in the collisions rather than in the happy path.

// ---------------------------------------------------------------- collisions

// namedEntity is a real spec entity with a chosen name and distinctive columns,
// so a test can tell whose fields reached the page.
func namedEntity(name string, fields ...string) pagegen.EntitySpec {
	e := pagegen.EntitySpec{Kind: pagegen.EntityTable, Name: name, Doc: "real " + name}
	e.Fields = append(e.Fields, pagegen.FieldSpec{Name: "id", SQLType: "uuid", PK: true})
	for _, f := range fields {
		e.Fields = append(e.Fields, pagegen.FieldSpec{Name: f, SQLType: "text"})
	}
	return e
}

// placeholderNames is every entity name the built-in templates use as sample
// data. These are ordinary words — "Items", "Results", "Record" — so a real
// application colliding with one is not a stretch, it is the expected case.
func placeholderNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range All() {
		for _, s := range t.Slots {
			if !seen[s.Placeholder.Name] {
				seen[s.Placeholder.Name] = true
				out = append(out, s.Placeholder.Name)
			}
		}
	}
	return out
}

// TestRealEntityNamedLikeAPlaceholderIsNotShadowed is the collision that worries
// me most.
//
// A spec that declares its own "Items" table and a template whose unbound slot
// falls back to a placeholder ALSO called "Items" put two entities with one name
// in front of the resolver. Whichever loses is invisible: the page still renders,
// still emits, still passes every structural check — it is simply showing the
// wrong columns, or bound to nothing.
func TestRealEntityNamedLikeAPlaceholderIsNotShadowed(t *testing.T) {
	for _, name := range placeholderNames() {
		t.Run(name, func(t *testing.T) {
			// Two slots so one can be bound and one left to fall back — that is
			// what puts a placeholder and a real entity in the same resolver.
			tmpl, ok := Get("tabbed")
			if !ok {
				t.Skip("tabbed not registered")
			}
			real := namedEntity(name, "distinctive_column")

			res, gaps, err := generateGate(pagegen.PageSpec{
				Entities: []pagegen.EntitySpec{real, namedEntity("Other", "other_column")},
				Pages: []pagegen.PageLayout{{
					Name:     "Collide",
					Template: tmpl.ID,
					Bind:     map[string]string{"primary": name},
				}},
			}, pagegen.Options{Templates: Library{}})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}

			src := string(res.Pages[0].Source)
			if !strings.Contains(src, "Distinctive column") {
				t.Errorf("the real %q entity's column is missing — a placeholder of the same "+
					"name shadowed it\ngaps=%v\n%s", name, gaps, src)
			}

			// And the node reading the real entity must still be bindable: a
			// placeholder mark on it would make the binder skip the user's own
			// table, so the page would never get a query.
			var realBindables int
			for _, b := range res.Pages[0].Page.Bindables {
				if strings.EqualFold(b.Entity, name) && !b.Placeholder {
					realBindables++
				}
			}
			if realBindables == 0 {
				t.Errorf("no non-placeholder bindable reads the real %q; the binder will skip it. "+
					"bindables=%+v", name, res.Pages[0].Page.Bindables)
			}
		})
	}
}

// The same collision, one slot: the spec's entity is bound explicitly, so no
// placeholder should be introduced at all.
func TestBoundSlotIntroducesNoPlaceholder(t *testing.T) {
	real := namedEntity("Items", "distinctive_column")
	res, _, err := generateGate(pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{real},
		Pages: []pagegen.PageLayout{{
			Name: "Bound", Template: "data-table",
			Bind: map[string]string{"items": "Items"},
		}},
	}, pagegen.Options{Templates: Library{}})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	src := string(res.Pages[0].Source)
	if !strings.Contains(src, "Distinctive column") {
		t.Errorf("bound entity's columns missing\n%s", src)
	}
	for _, b := range res.Pages[0].Page.Bindables {
		if b.Placeholder {
			t.Errorf("a fully bound page produced a placeholder bindable: %+v", b)
		}
	}
}

// ------------------------------------------------------------ registry hygiene

// A template whose layout draws nothing passes Validate today. It would ship as
// a card in the picker offering a blank page.
func TestValidateRejectsAnEmptyLayout(t *testing.T) {
	empty := Template{
		ID: "empty-one", Name: "Empty", Desc: "Draws nothing at all.",
	}
	if err := empty.Validate(); err == nil {
		t.Error("a template with no slots and no layout validated; it would ship as a card " +
			"that creates a blank page")
	}
}

// Registering the same ID twice must be refused, or the second silently wins and
// the picker shows a template nobody wrote.
func TestTryRegisterRefusesDuplicateID(t *testing.T) {
	tmpl, _ := Get("data-table")
	if err := TryRegister(tmpl); err == nil {
		t.Fatal("re-registering an existing ID succeeded")
	}
}

// All() hands out templates by value, but a Template holds slices. A caller that
// edits what it got back must not be able to reach into the registry.
func TestRegistryIsNotMutableThroughAll(t *testing.T) {
	before, _ := Get("list-detail")
	beforeTags := strings.Join(before.Tags, "|")

	for _, tm := range All() {
		if tm.ID != "list-detail" {
			continue
		}
		if len(tm.Tags) > 0 {
			tm.Tags[0] = "CLOBBERED"
		}
		if len(tm.Slots) > 0 {
			tm.Slots[0].Name = "CLOBBERED"
		}
		walkBlocks(tm.Layout.Root, func(b pagegen.Block) {
			if b.Props != nil {
				b.Props["CLOBBERED"] = true
			}
		})
	}

	after, _ := Get("list-detail")
	if got := strings.Join(after.Tags, "|"); got != beforeTags {
		t.Errorf("editing a Template from All() reached the registry: tags %q -> %q", beforeTags, got)
	}
	if after.Slots[0].Name == "CLOBBERED" {
		t.Error("editing a slot from All() reached the registry")
	}
	var clobbered bool
	walkBlocks(after.Layout.Root, func(b pagegen.Block) {
		if _, bad := b.Props["CLOBBERED"]; bad {
			clobbered = true
		}
	})
	if clobbered {
		t.Error("editing a block's Props from All() reached the registry")
	}
}

// Instantiation deep-copies the block tree. It must deep-copy the values inside
// Props too — a shared []string is a shared mutation path back into a template
// every other page also instantiates from.
func TestInstantiateDoesNotShareSliceValuesWithTheRegistry(t *testing.T) {
	tmpl, _ := Get("data-table")
	root, _, _, _ := expand(tmpl, nil, "page X")

	var mutated bool
	walkBlocks(root, func(b pagegen.Block) {
		for k, v := range b.Props {
			if list, ok := v.([]string); ok && len(list) > 0 {
				list[0] = "CLOBBERED"
				_ = k
				mutated = true
			}
		}
	})
	if !mutated {
		t.Skip("no []string props in this template to test with")
	}

	again, _ := Get("data-table")
	var leaked bool
	walkBlocks(again.Layout.Root, func(b pagegen.Block) {
		for _, v := range b.Props {
			if list, ok := v.([]string); ok {
				for _, s := range list {
					if s == "CLOBBERED" {
						leaked = true
					}
				}
			}
		}
	})
	if leaked {
		t.Error("mutating an expanded block's Props slice wrote through to the registered template")
	}
}

// ------------------------------------------------------------------ expansion

// Slot names should be reachable however a caller spells them: a layer-1 model
// has no reason to know whether the author wrote "items" or "Items", and the
// docs promise "$items" works too.
func TestBindKeySpellingsAllResolve(t *testing.T) {
	for _, key := range []string{"items", "Items", "ITEMS", "$items", " items "} {
		t.Run(fmt.Sprintf("%q", key), func(t *testing.T) {
			res, gaps, err := generateGate(pagegen.PageSpec{
				Entities: []pagegen.EntitySpec{namedEntity("Invoice", "distinctive_column")},
				Pages: []pagegen.PageLayout{{
					Name: "P", Template: "data-table",
					Bind: map[string]string{key: "Invoice"},
				}},
			}, pagegen.Options{Templates: Library{}})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if !strings.Contains(string(res.Pages[0].Source), "Distinctive column") {
				t.Errorf("bind key %q did not resolve to the slot; gaps=%v", key, gaps)
			}
		})
	}
}

// An entity name should match however it is cased, and the page must use the
// spec's own spelling — the resolver looks entities up case-insensitively, so a
// mismatch here surfaces as a widget with no columns.
func TestBindEntityNameIsCaseInsensitive(t *testing.T) {
	res, gaps, err := generateGate(pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{namedEntity("Invoice", "distinctive_column")},
		Pages: []pagegen.PageLayout{{
			Name: "P", Template: "data-table",
			Bind: map[string]string{"items": "INVOICE"},
		}},
	}, pagegen.Options{Templates: Library{}})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(string(res.Pages[0].Source), "Distinctive column") {
		t.Errorf("a differently-cased entity name did not bind; gaps=%v", gaps)
	}
	for _, g := range gaps {
		if g.Kind == pagegen.GapUnresolvedRef {
			t.Errorf("case difference reported as an unresolved reference: %v", g)
		}
	}
}

// Expansion must never leave a "$slot" behind. The resolver would read it as an
// entity name, find nothing, and emit a widget with no columns — a data bug
// wearing a layout bug's clothes.
func TestNoSlotReferenceSurvivesAnyBinding(t *testing.T) {
	binds := []map[string]string{
		nil,
		{},
		{"items": ""},
		{"": ""},
		{"nonexistent": "Invoice"},
		{"items": "Invoice", "primary": "Invoice", "secondary": "Invoice", "record": "Invoice",
			"results": "Invoice", "series": "Invoice", "settings": "Invoice"},
	}
	for _, tmpl := range All() {
		for i, bind := range binds {
			root, _, _, _ := expandWith(tmpl, bind, []pagegen.EntitySpec{namedEntity("Invoice", "col")},
				"page X")
			var dangling []string
			walkBlocks(root, func(b pagegen.Block) {
				if name, ok := slotName(b.Entity); ok {
					dangling = append(dangling, name)
				}
			})
			if len(dangling) > 0 {
				t.Errorf("%s bind#%d left slot references %v", tmpl.ID, i, dangling)
			}
		}
	}
}

// Every placeholder returned by an expansion must actually be referenced by the
// tree it came with. A stray one is added to the resolver's entity set for
// nothing, where it can shadow a real entity of the same name.
func TestExpansionReturnsOnlyPlaceholdersItUsed(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			root, _, placeholders, _ := expandWith(tmpl, nil, nil, "page X")

			used := map[string]bool{}
			walkBlocks(root, func(b pagegen.Block) {
				if b.Entity != "" {
					used[foldKey(b.Entity)] = true
				}
			})
			for _, p := range placeholders {
				if !used[foldKey(p.Name)] {
					t.Errorf("placeholder %q is returned but no block reads it", p.Name)
				}
			}
			// And no two placeholders may share a name, or one silently
			// replaces the other in the resolver's map.
			seen := map[string]bool{}
			for _, p := range placeholders {
				if seen[foldKey(p.Name)] {
					t.Errorf("placeholder name %q returned twice", p.Name)
				}
				seen[foldKey(p.Name)] = true
			}
		})
	}
}

// ----------------------------------------------------------------- determinism

// Two instantiations of one template must produce byte-identical source. Node
// IDs are derived while walking, and anything order-dependent in that walk shows
// up as a page that changes shape between runs — which would also churn the
// generated thumbnails and their drift hashes.
//
// The walk-order property is proved by twelve rounds of instantiate and
// gowrite.EmitFile, with no render, so a map-order dependency gets twelve
// chances to show. The full emit gate also adds project imports after its
// proofs, so round 0 repeats it once and compares it with the shared fixture's
// independent emission. The render repeats only that round: it adds nothing to
// the byte comparison after that, and it is the slow part. The full tier runs
// the other ten rounds through the gate as well.
func TestInstantiationIsDeterministic(t *testing.T) {
	const rounds = 12
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			instantiate := func() (*catalog.Registry, *Instance) {
				reg := catalog.New()
				inst, _, err := Instantiate(reg, tmpl, fixturePageName)
				if err != nil {
					t.Fatalf("instantiate: %v", err)
				}
				return reg, inst
			}
			var first string
			for i := 0; i < rounds; i++ {
				reg, inst := instantiate()
				src, err := gowrite.EmitFile(reg, inst.Page.Document, "pages", inst.Page.TypeName)
				if err != nil {
					t.Fatalf("emit: %v", err)
				}
				if i == 0 {
					first = string(src)
					continue
				}
				if string(src) != first {
					t.Fatalf("run %d differs from run 0", i)
				}
			}

			fix := gateFixture(t, tmpl.ID)
			if fix.err != nil {
				t.Fatal(fix.err)
			}
			requireGate := func(i int) {
				reg, inst := instantiate()
				src, _, err := emitGate(reg, inst.Page, "pages")
				if err != nil {
					t.Fatalf("emit: %v", err)
				}
				if string(src) != string(fix.src) {
					t.Fatalf("gated run %d differs from the fixture's", i)
				}
			}
			requireGate(0)
			if !testing.Short() {
				for i := 2; i < rounds; i++ {
					requireGate(i)
				}
			}
		})
	}
}

// Node IDs must be unique across the whole document: gowrite names a variable
// per node, and a duplicate is either a compile error or, worse, one widget
// silently overwriting another.
func TestInstantiatedNodeIDsAreUnique(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			inst, _, err := Instantiate(catalog.New(), tmpl, "id_check")
			if err != nil {
				t.Fatalf("instantiate: %v", err)
			}
			seen := map[string]bool{}
			var visit func(n models.NodeJSON)
			visit = func(n models.NodeJSON) {
				if n.ID != "" {
					if seen[n.ID] {
						t.Errorf("duplicate node ID %q", n.ID)
					}
					seen[n.ID] = true
				}
				for _, k := range n.Children {
					visit(k)
				}
			}
			visit(inst.Page.Document.Root)
		})
	}
}

// ------------------------------------------------------------------ retrieval

func TestSearchHandlesDegenerateQueries(t *testing.T) {
	queries := []string{
		"", " ", "\t\n", "the a of and to in on is are", // all stop words
		"!!!", "🙂🙂🙂", strings.Repeat("table ", 5000),
		"\x00\x01\x02", strings.Repeat("é", 300),
	}
	for _, q := range queries {
		for _, k := range []int{-1, 0, 1, 3, 1000} {
			got := Search(q, k)
			if k > 0 && len(got) > k {
				t.Errorf("Search(%.20q, %d) returned %d results", q, k, len(got))
			}
			for _, m := range got {
				if m.Template.ID == "" {
					t.Errorf("Search(%.20q, %d) returned a zero template", q, k)
				}
				if m.Score <= 0 {
					t.Errorf("Search(%.20q, %d) returned a non-positive score %v", q, k, m.Score)
				}
			}
		}
	}
}

// Ranking must be a total order that does not depend on map iteration: equal
// scores break on ID, so repeated identical queries must return identical lists.
func TestSearchIsStableAcrossRuns(t *testing.T) {
	for _, q := range []string{"table", "form", "a collection of records", "chart"} {
		var first []string
		for i := 0; i < 20; i++ {
			var ids []string
			for _, m := range Search(q, 0) {
				ids = append(ids, m.Template.ID)
			}
			if i == 0 {
				first = ids
				continue
			}
			if strings.Join(ids, ",") != strings.Join(first, ",") {
				t.Fatalf("Search(%q) run %d = %v, run 0 = %v", q, i, ids, first)
			}
		}
	}
}

// Every template must be findable by its own name and by its own ID, or a user
// who knows exactly what they want cannot type it in.
func TestEveryTemplateIsFoundByItsOwnNameAndID(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			for _, q := range []string{tmpl.Name, tmpl.ID, strings.ReplaceAll(tmpl.ID, "-", " ")} {
				found := false
				for _, m := range Search(q, 3) {
					if m.Template.ID == tmpl.ID {
						found = true
					}
				}
				if !found {
					t.Errorf("searching %q does not find %s in the top 3", q, tmpl.ID)
				}
			}
		})
	}
}

func TestCosineRejectsNonFiniteVectors(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	cases := [][2][]float32{
		{{nan, 0, 0}, {1, 0, 0}},
		{{1, 0, 0}, {nan, 0, 0}},
		{{inf, 0, 0}, {1, 0, 0}},
		{{0, 0, 0}, {0, 0, 0}},
	}
	for i, c := range cases {
		got := cosine(c[0], c[1])
		if got != got { // NaN
			t.Errorf("case %d produced NaN; it will sort unpredictably against real scores", i)
		}
		if got > 1.0000001 || got < -1.0000001 {
			t.Errorf("case %d produced %v, outside [-1,1]", i, got)
		}
	}
}

func TestCanonicalModelEdgeCases(t *testing.T) {
	cases := map[string]string{
		"":                      "",
		"   ":                   "",
		"/":                     "",
		"a/":                    "",
		":":                     "",
		"ns/model:tag:extra":    "model",
		"NS/MODEL":              "model",
		"deep/nested/path/name": "name",
		"model:":                "model",
		":tag":                  "",
	}
	for in, want := range cases {
		if got := CanonicalModel(in); got != want {
			t.Errorf("CanonicalModel(%q) = %q, want %q", in, got, want)
		}
	}
	// Idempotence: canonicalising twice must not change the answer, or two
	// callers at different points in a pipeline can disagree.
	for _, in := range []string{"a/b:c", "Plain", "  Spaced  ", "x/y/z:1"} {
		once := CanonicalModel(in)
		if twice := CanonicalModel(once); twice != once {
			t.Errorf("CanonicalModel is not idempotent: %q -> %q -> %q", in, once, twice)
		}
	}
}

// ---------------------------------------------------------------- wire format

// The spec is the layer-1 wire format; every field a model can set has to
// survive a JSON round-trip or the shepherd loses it between the model and
// pagegen.
func TestPageSpecTemplateFieldsRoundTripThroughJSON(t *testing.T) {
	original := pagegen.PageSpec{
		Name:     "App",
		Entities: []pagegen.EntitySpec{namedEntity("Invoice", "total")},
		Pages: []pagegen.PageLayout{
			{Name: "A", Template: "list-detail", Bind: map[string]string{"items": "Invoice"}},
			{Name: "B", Describe: "a chart of revenue over time"},
			{Name: "C", Root: pagegen.Block{Primitive: "page", Children: []pagegen.Block{
				{Primitive: "table", Entity: "Invoice"},
			}}},
		},
	}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var back pagegen.PageSpec
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}

	if back.Pages[0].Template != "list-detail" {
		t.Errorf("template lost: %+v", back.Pages[0])
	}
	if back.Pages[0].Bind["items"] != "Invoice" {
		t.Errorf("bind lost: %+v", back.Pages[0].Bind)
	}
	if back.Pages[1].Describe == "" {
		t.Errorf("describe lost: %+v", back.Pages[1])
	}
	if !back.Pages[0].UsesTemplate() || !back.Pages[1].UsesTemplate() || back.Pages[2].UsesTemplate() {
		t.Errorf("UsesTemplate disagrees after a round trip: %v %v %v",
			back.Pages[0].UsesTemplate(), back.Pages[1].UsesTemplate(), back.Pages[2].UsesTemplate())
	}

	// And a spec decoded from JSON must generate the same page as the Go value,
	// because props arrive as []any rather than []string on that path.
	lhs, _, err := generateGate(original, pagegen.Options{Templates: Library{}})
	if err != nil {
		t.Fatalf("Generate(original): %v", err)
	}
	rhs, _, err := generateGate(back, pagegen.Options{Templates: Library{}})
	if err != nil {
		t.Fatalf("Generate(round-tripped): %v", err)
	}
	for i := range lhs.Pages {
		if string(lhs.Pages[i].Source) != string(rhs.Pages[i].Source) {
			t.Errorf("page %d differs after a JSON round trip\n--- go ---\n%s\n--- json ---\n%s",
				i, lhs.Pages[i].Source, rhs.Pages[i].Source)
		}
	}
}

// ------------------------------------------------------------------- hashing

// SpecHash must move when the rendered shape moves and stay put when only prose
// moves — the thumbnail gate is built on exactly that distinction.
func TestSpecHashTracksShapeNotProse(t *testing.T) {
	base, _ := Get("data-table")

	prose := base
	prose.Name = "Something Else Entirely"
	prose.Desc = "A completely different description."
	prose.Tags = []string{"nothing", "like", "before"}
	if SpecHash(prose) != SpecHash(base) {
		t.Error("editing name/desc/tags changed SpecHash; every thumbnail would be invalidated by a typo fix")
	}

	shape := base
	shape.Layout.Root = substitute(base.Layout.Root, nil)
	shape.Layout.Root.Children = append([]pagegen.Block(nil), shape.Layout.Root.Children...)
	shape.Layout.Root.Children = shape.Layout.Root.Children[:1]
	if SpecHash(shape) == SpecHash(base) {
		t.Error("removing half the layout did not change SpecHash; a stale thumbnail would pass the gate")
	}

	slots := base
	slots.Slots = append([]Slot(nil), base.Slots...)
	slots.Slots[0].Placeholder = namedEntity("Different", "wildly_different_column")
	if SpecHash(slots) == SpecHash(base) {
		t.Error("changing the placeholder entity did not change SpecHash; the thumbnail shows other columns")
	}
}

// TextHash drives the embedding freshness gate, and must react to exactly the
// text that is embedded — SearchText.
func TestTextHashTracksSearchText(t *testing.T) {
	base, _ := Get("data-table")
	for _, mut := range []struct {
		name string
		fn   func(*Template)
	}{
		{"name", func(tm *Template) { tm.Name += " X" }},
		{"desc", func(tm *Template) { tm.Desc += " X" }},
		{"tags", func(tm *Template) { tm.Tags = append(append([]string(nil), tm.Tags...), "newtag") }},
		{"slot doc", func(tm *Template) {
			tm.Slots = append([]Slot(nil), tm.Slots...)
			tm.Slots[0].Doc += " X"
		}},
	} {
		t.Run(mut.name, func(t *testing.T) {
			edited := base
			mut.fn(&edited)
			if TextHash(edited) == TextHash(base) {
				t.Errorf("editing %s did not change TextHash; a stale vector would pass the freshness gate", mut.name)
			}
		})
	}
}
