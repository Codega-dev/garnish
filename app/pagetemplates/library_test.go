package pagetemplates

import (
	"strings"
	"testing"

	"example.com/garnish/app/pagegen"
)

// invoices is a real entity a layer-1 spec would carry, distinct in name and
// shape from every template placeholder so a test can tell which one reached
// the page.
func invoices() pagegen.EntitySpec {
	return pagegen.EntitySpec{
		Kind: pagegen.EntityTable,
		Name: "Invoices",
		Doc:  "issued invoices",
		Fields: []pagegen.FieldSpec{
			{Name: "id", SQLType: "uuid", PK: true},
			{Name: "number", SQLType: "varchar(40)"},
			{Name: "customer", SQLType: "varchar(120)"},
			{Name: "total", SQLType: "numeric(12,2)"},
		},
	}
}

func generate(t *testing.T, spec pagegen.PageSpec) (*pagegen.Result, []pagegen.Gap) {
	t.Helper()
	res, gaps, err := generateGate(spec, pagegen.Options{Templates: Library{}})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if res == nil || len(res.Pages) == 0 {
		t.Fatal("Generate produced no pages")
	}
	return res, gaps
}

func gapsOfKind(gaps []pagegen.Gap, kind pagegen.GapKind) []pagegen.Gap {
	var out []pagegen.Gap
	for _, g := range gaps {
		if g.Kind == kind {
			out = append(out, g)
		}
	}
	return out
}

// TestLayerOneCanNameATemplate is the whole point of the template field: a
// design model should be able to ask for an arrangement by name instead of
// re-deriving a block tree that the library already holds correctly.
func TestLayerOneCanNameATemplate(t *testing.T) {
	res, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices()},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "list-detail",
			Bind:     map[string]string{"items": "Invoices"},
		}},
	})

	src := string(res.Pages[0].Source)
	if !strings.Contains(src, "NewTree(") {
		t.Errorf("expanded list-detail has no Tree\n%s", src)
	}
	// The caller's entity reached the page, not the template's sample data.
	if !strings.Contains(src, "Customer") {
		t.Errorf("the bound entity's columns are missing\n%s", src)
	}
	if strings.Contains(src, "Updated") {
		t.Errorf("the template's placeholder columns leaked into a bound page\n%s", src)
	}

	for _, b := range res.Pages[0].Page.Bindables {
		if b.Placeholder {
			t.Errorf("a fully bound page still has a placeholder bindable: %+v", b)
		}
		if b.Entity != "Invoices" {
			t.Errorf("bindable reads %q, want Invoices", b.Entity)
		}
	}
	if got := gapsOfKind(gaps, pagegen.GapUnknownTemplate); len(got) > 0 {
		t.Errorf("naming a real template reported it as unknown: %v", got)
	}
	if got := gapsOfKind(gaps, pagegen.GapSynthesized); len(got) > 0 {
		t.Errorf("a fully bound template synthesized something: %v", got)
	}
}

// A slot nobody bound must still render. The alternative — refusing, or
// emitting an empty frame — makes the result impossible to judge, which is
// exactly what a repair ladder needs to be able to do.
func TestUnboundSlotKeepsThePlaceholderAndSaysSo(t *testing.T) {
	// Two entities, so which one the slot means is genuinely ambiguous and
	// nothing may guess.
	customers := invoices()
	customers.Name = "Customers"
	res, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices(), customers},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "list-detail",
			// No Bind at all.
		}},
	})

	synth := gapsOfKind(gaps, pagegen.GapSynthesized)
	if len(synth) == 0 {
		t.Fatalf("an unbound slot was substituted silently; gaps = %v", gaps)
	}
	if !strings.Contains(synth[0].Context, "items") {
		t.Errorf("the gap does not name the slot it substituted: %q", synth[0].Context)
	}

	var placeholders int
	for _, b := range res.Pages[0].Page.Bindables {
		if b.Placeholder {
			placeholders++
		}
	}
	if placeholders == 0 {
		t.Error("no bindable was marked as a placeholder, so nothing downstream can tell data is missing")
	}

	// The placeholder must not have become a table. It is sample data for
	// rendering, and creating a schema object for it would be a real side
	// effect of a page nobody finished describing.
	if strings.Contains(res.Schema.DSL, "Items") {
		t.Errorf("a template placeholder reached the schema:\n%s", res.Schema.DSL)
	}

	// And the binder must not have gone looking for it: every column of a
	// placeholder reported as unmatched would bury the one gap that matters.
	for _, g := range gapsOfKind(gaps, pagegen.GapUnboundField) {
		if strings.Contains(g.Where, "Items") {
			t.Errorf("the binder tried to bind a placeholder: %v", g)
		}
	}
}

// One slot, one entity, no binding: there is only one thing the page could be
// about. Leaving a placeholder there would hand back a page showing sample rows
// when the caller's data was unambiguous — which matters most for a described
// page, where the model cannot know the slot names to bind by.
func TestSingleSlotBindsTheOnlyEntity(t *testing.T) {
	res, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices()},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "data-table",
		}},
	})

	for _, b := range res.Pages[0].Page.Bindables {
		if b.Placeholder {
			t.Errorf("an unambiguous slot was left on sample data: %+v", b)
		}
		if b.Entity != "Invoices" {
			t.Errorf("bindable reads %q, want Invoices", b.Entity)
		}
	}
	// Inferred, not silent.
	var said bool
	for _, g := range gapsOfKind(gaps, pagegen.GapSynthesized) {
		if strings.Contains(g.Context, "exactly one entity") {
			said = true
		}
	}
	if !said {
		t.Errorf("the inference was not reported; gaps = %v", gaps)
	}
}

// A binding that names a table the spec never declared must not be substituted
// through: the widget would resolve against nothing and emit no columns, which
// looks like a layout bug rather than a binding mistake.
func TestBindingAnUndeclaredEntityFallsBack(t *testing.T) {
	customers := invoices()
	customers.Name = "Customers"
	_, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices(), customers},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "data-table",
			Bind:     map[string]string{"items": "Vendors"},
		}},
	})
	var found bool
	for _, g := range gapsOfKind(gaps, pagegen.GapUnresolvedRef) {
		if strings.Contains(g.Context, "Vendors") {
			found = true
			if len(g.Candidates) == 0 {
				t.Error("no candidate entities offered")
			}
		}
	}
	if !found {
		t.Errorf("a binding to an undeclared entity passed through; gaps = %v", gaps)
	}
}

// A description is what a layer-1 model produces most naturally, and the user
// asked for it to be a valid input. It resolves through the same retrieval the
// designer's search box uses — lexically here, since no embedder is configured,
// which is the offline case CI runs in.
func TestLayerOneCanDescribeAPageInsteadOfNamingOne(t *testing.T) {
	res, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices()},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Describe: "a form to edit one invoice with save and cancel",
			Bind:     map[string]string{"record": "Invoices"},
		}},
	})

	src := string(res.Pages[0].Source)
	if !strings.Contains(src, "NewTextInput(") {
		t.Errorf("a described form produced no inputs\n%s", src)
	}

	// Retrieval's choice is always reported: a caller reviewing the result
	// should not have to diff the block tree to find out what it got.
	amb := gapsOfKind(gaps, pagegen.GapAmbiguous)
	var reported bool
	for _, g := range amb {
		if strings.Contains(g.Context, "retrieval") {
			reported = true
			if len(g.Candidates) == 0 {
				t.Error("retrieval reported no candidates, so a repair rung has nothing to choose from")
			}
		}
	}
	if !reported {
		t.Errorf("a description was resolved without saying which template answered; gaps = %v", gaps)
	}
}

func TestUnknownTemplateIsAGapWithRealCandidates(t *testing.T) {
	_, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices()},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "zzz-not-a-template-at-all",
			Root:     pagegen.Block{Primitive: "page"},
		}},
	})

	unknown := gapsOfKind(gaps, pagegen.GapUnknownTemplate)
	if len(unknown) == 0 {
		t.Fatalf("an unknown template was accepted silently; gaps = %v", gaps)
	}
	// Candidates must be IDs that actually exist, or the next rung invents
	// another name and the loop never closes.
	if len(unknown[0].Candidates) == 0 {
		t.Fatal("no candidates offered")
	}
	for _, c := range unknown[0].Candidates {
		if _, ok := Get(c); !ok {
			t.Errorf("candidate %q is not a registered template", c)
		}
	}
}

// A near-miss on an ID is repaired rather than refused: a model that writes
// "list_detail" means the template it was shown.
func TestNearMissTemplateIDIsRepaired(t *testing.T) {
	res, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices()},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "list_detail",
			Bind:     map[string]string{"items": "Invoices"},
		}},
	})
	if !strings.Contains(string(res.Pages[0].Source), "NewTree(") {
		t.Error("a near-miss template ID did not expand")
	}
	if len(gapsOfKind(gaps, pagegen.GapUnknownTemplate)) == 0 {
		t.Errorf("the repair was not reported; gaps = %v", gaps)
	}
}

func TestBindingAnUndeclaredSlotIsReported(t *testing.T) {
	_, gaps := generate(t, pagegen.PageSpec{
		Entities: []pagegen.EntitySpec{invoices()},
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "list-detail",
			Bind:     map[string]string{"items": "Invoices", "sidebar": "Invoices"},
		}},
	})
	var found bool
	for _, g := range gapsOfKind(gaps, pagegen.GapDropped) {
		if strings.Contains(g.Context, "sidebar") {
			found = true
		}
	}
	if !found {
		t.Errorf("a binding naming no slot was ignored silently; gaps = %v", gaps)
	}
}

// TestBothHeadsProduceTheSamePage is the load-bearing test of the dual-headed
// design.
//
// The designer's picker and a layer-1 spec are two entry points to one
// arrangement. If they can produce different documents from the same template,
// then every template is really two templates that happen to agree today, and
// a fix applied through one head silently does not reach the other. Comparing
// emitted source rather than the block tree is deliberate: the source is what
// both heads actually deliver, so it catches a divergence introduced anywhere
// between expansion and emit.
func TestBothHeadsProduceTheSamePage(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			// Head one: the designer's picker, from the shared gate fixture.
			fix := gateFixture(t, tmpl.ID)
			if fix.err != nil {
				t.Fatal(fix.err)
			}
			viaPicker := fix.src

			// Head two: a layer-1 spec naming the same template and binding
			// nothing, which is the state the picker hands over in.
			res, _, err := generateGate(pagegen.PageSpec{
				Pages: []pagegen.PageLayout{{Name: fixturePageName, Template: tmpl.ID}},
			}, pagegen.Options{Templates: Library{}})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			viaSpec := res.Pages[0].Source

			// Guard against the comparison passing vacuously: two empty
			// documents are equal and prove nothing.
			if !strings.Contains(string(viaPicker), "func (") {
				t.Fatalf("the picker emitted nothing substantial:\n%s", viaPicker)
			}
			if string(viaPicker) != string(viaSpec) {
				t.Errorf("the picker and a layer-1 spec built different pages from template %q\n"+
					"--- via picker ---\n%s\n--- via spec ---\n%s", tmpl.ID, viaPicker, viaSpec)
			}
		})
	}
}

// Every template must be reachable by naming its ID. A template the library
// holds but cannot expand is worse than one that does not exist: it shows up in
// the picker and in a model's candidate list, and fails only when chosen.
func TestEveryTemplateExpandsThroughTheLibrary(t *testing.T) {
	lib := Library{}
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			exp, ok := lib.Expand(pagegen.PageLayout{Name: "P", Template: tmpl.ID}, nil)
			if !ok {
				t.Fatalf("Expand refused: %v", exp.Gaps)
			}
			if exp.TemplateID != tmpl.ID {
				t.Errorf("expanded to %q, want %q", exp.TemplateID, tmpl.ID)
			}
			if len(exp.Placeholders) != len(tmpl.Slots) {
				t.Errorf("got %d placeholders for %d slots", len(exp.Placeholders), len(tmpl.Slots))
			}
			// No slot reference may survive expansion — the resolver would read
			// "$items" as an entity name and quietly emit a widget with no
			// columns.
			var dangling []string
			walkBlocks(exp.Root, func(b pagegen.Block) {
				if name, isSlot := slotName(b.Entity); isSlot {
					dangling = append(dangling, name)
				}
			})
			if len(dangling) > 0 {
				t.Errorf("unsubstituted slot references survived expansion: %v", dangling)
			}
		})
	}
}

// A layout that asks for a template when no library is configured must say so.
// Silently resolving whatever Root it happened to carry would turn a
// configuration mistake into a page that looks deliberate.
func TestTemplateWithoutALibraryIsReported(t *testing.T) {
	_, gaps, err := generateGate(pagegen.PageSpec{
		Pages: []pagegen.PageLayout{{
			Name:     "Invoices",
			Template: "list-detail",
			Root:     pagegen.Block{Primitive: "page"},
		}},
	}, pagegen.Options{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(gapsOfKind(gaps, pagegen.GapUnknownTemplate)) == 0 {
		t.Errorf("no library configured and no gap raised; gaps = %v", gaps)
	}
}
