package pagetemplates

import (
	"flag"
	"strings"
	"testing"
	"unicode/utf8"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/pagegen"
)

// The picker's search box takes whatever a person types, and Describe takes
// whatever a model writes. Neither is validated anywhere upstream, so the
// invariants worth fuzzing are the ones a caller relies on without checking:
// no panic, k respected, scores ordered and finite.
func FuzzSearch(f *testing.F) {
	for _, s := range []string{
		"", " ", "table", "a form to edit one customer", "filtered-list",
		"🙂", "\x00", strings.Repeat("x", 1000), "the a of", "-", "--", "a-b-c",
		"SELECT * FROM", "%s %d %v", "\\", "\"", "'", "\n\n\n",
	} {
		f.Add(s, 3)
	}
	f.Fuzz(func(t *testing.T, desc string, k int) {
		// Keep k in a sane band; the contract is about behaviour, not about
		// surviving an allocation of two billion.
		if k > 100 {
			k = 100
		}
		got := Search(desc, k)

		if k > 0 && len(got) > k {
			t.Fatalf("Search(%q, %d) returned %d matches", desc, k, len(got))
		}
		seen := map[string]bool{}
		var prev float64 = 1e18
		for i, m := range got {
			if m.Template.ID == "" {
				t.Fatalf("match %d has an empty template", i)
			}
			if _, registered := Get(m.Template.ID); !registered {
				t.Fatalf("match %d names unregistered template %q", i, m.Template.ID)
			}
			if seen[m.Template.ID] {
				t.Fatalf("template %q returned twice for %q", m.Template.ID, desc)
			}
			seen[m.Template.ID] = true
			if m.Score != m.Score { // NaN
				t.Fatalf("match %d has a NaN score", i)
			}
			if m.Score > prev {
				t.Fatalf("results are not sorted by descending score: %v after %v", m.Score, prev)
			}
			prev = m.Score
		}
	})
}

// Bind arrives from JSON written by a model. Every shape it can take has to end
// in a page, because the alternative — a slot reference reaching the resolver —
// is a widget with no columns that looks like a layout bug.
func FuzzExpandBind(f *testing.F) {
	f.Add("items", "Invoice", 0)
	f.Add("", "", 1)
	f.Add("$items", "  ", 2)
	f.Add("ITEMS", "invoice", 3)
	f.Add("primary", "Items", 4)
	f.Fuzz(func(t *testing.T, key, value string, which int) {
		all := All()
		if len(all) == 0 {
			t.Skip()
		}
		tmpl := all[((which%len(all))+len(all))%len(all)]

		available := []pagegen.EntitySpec{namedEntity("Invoice", "col")}
		root, bySlot, placeholders, _ := expandWith(tmpl,
			map[string]string{key: value}, available, "page X")

		// No slot reference may survive.
		walkBlocks(root, func(b pagegen.Block) {
			if name, isSlot := slotName(b.Entity); isSlot {
				t.Fatalf("template %q left slot %q unsubstituted for bind %q=%q",
					tmpl.ID, name, key, value)
			}
		})

		// Every slot must have been decided.
		if len(bySlot) != len(tmpl.Slots) {
			t.Fatalf("template %q resolved %d of %d slots", tmpl.ID, len(bySlot), len(tmpl.Slots))
		}
		for _, s := range tmpl.Slots {
			entity, ok := bySlot[s.Name]
			if !ok {
				t.Fatalf("slot %q was not resolved", s.Name)
			}
			if strings.TrimSpace(entity) == "" {
				t.Fatalf("slot %q resolved to an empty entity name", s.Name)
			}
		}

		// A placeholder must never take a name the caller already declared, or
		// it shadows the real entity in the resolver's map.
		for _, p := range placeholders {
			for _, e := range available {
				if foldKey(p.Name) == foldKey(e.Name) {
					t.Fatalf("placeholder %q collides with declared entity %q", p.Name, e.Name)
				}
			}
		}
	})
}

// A page name comes from a text field the user types into. It ends up as a Go
// identifier, a file name, and the prefix of every node ID in the document, so
// the ways it can be malformed are all ways to produce a file that will not
// compile.
func FuzzInstantiatePageName(f *testing.F) {
	for _, s := range []string{
		"", " ", "page", "My Page", "123", "123abc", "func", "type", "range",
		"a-b", "a.b", "a/b", "..", "-", "_", "é", "🙂", "CON", "NUL",
		strings.Repeat("x", 300), "\x00", "select", "package",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if !utf8.ValidString(name) {
			t.Skip()
		}
		tmpl, ok := Get("data-table")
		if !ok {
			t.Skip()
		}
		reg := catalog.New()
		inst, _, err := Instantiate(reg, tmpl, name)
		if err != nil {
			// Refusing is fine; crashing or emitting something broken is not.
			return
		}
		if inst.Page.TypeName == "" {
			t.Fatalf("page name %q produced an empty TypeName", name)
		}
		if !strings.HasSuffix(inst.Page.FileName, ".glimmer.go") {
			t.Fatalf("page name %q produced file name %q", name, inst.Page.FileName)
		}
		// The receiver type must be a legal Go identifier, or the emitted file
		// does not compile and the designer cannot open the page it just made.
		if !isGoIdent(inst.Page.TypeName) {
			t.Fatalf("page name %q produced TypeName %q, which is not a Go identifier",
				name, inst.Page.TypeName)
		}
		// goread finds Build() by deriving the receiver from the file name, so
		// the two have to agree. Under -short the seeds take emitReadsBack, the
		// three name-dependent proofs of the emit gate; its fourth, the render
		// of data-table, does not vary with the page name and stays covered by
		// TestCorpusInstantiates. Fuzzing and the full tier run the whole gate.
		var emitErr error
		if !testing.Short() || fuzzing() {
			_, _, emitErr = emitGate(reg, inst.Page, "pages")
		} else {
			emitErr = emitReadsBack(reg, inst.Page)
		}
		if emitErr != nil {
			t.Fatalf("page name %q emitted a file that will not read back: %v", name, emitErr)
		}
	})
}

// fuzzing reports whether this run was started with -fuzz.
func fuzzing() bool {
	f := flag.Lookup("test.fuzz")
	return f != nil && f.Value.String() != ""
}

func isGoIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// CanonicalModel decides whether a precomputed corpus is usable. It runs on
// both sides of a network boundary over strings neither side controls.
func FuzzCanonicalModel(f *testing.F) {
	for _, s := range []string{
		"", "a", "a/b", "a:b", "a/b:c", "///", ":::", "  x  ", "🙂/🙂:🙂",
		"unclemusclez/jina-embeddings-v2-base-code:latest",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, ref string) {
		got := CanonicalModel(ref)
		if twice := CanonicalModel(got); twice != got {
			t.Fatalf("not idempotent: %q -> %q -> %q", ref, got, twice)
		}
		if strings.ContainsAny(got, "/:") {
			t.Fatalf("CanonicalModel(%q) = %q still carries a separator", ref, got)
		}
		if got != strings.TrimSpace(got) {
			t.Fatalf("CanonicalModel(%q) = %q is not trimmed", ref, got)
		}
		if got != strings.ToLower(got) {
			t.Fatalf("CanonicalModel(%q) = %q is not lower-cased", ref, got)
		}
	})
}

// Describe is free text from a model. Whatever it says, expansion must produce
// a page or a gap — never a panic, and never a page with a dangling slot.
func FuzzDescribeResolves(f *testing.F) {
	for _, s := range []string{
		"", "a table", "something with tabs", "🙂", strings.Repeat("z", 500),
		"a form", "list-detail", "nonsense words here", "\x00\x01",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, desc string) {
		spec := pagegen.PageSpec{
			Entities: []pagegen.EntitySpec{namedEntity("Invoice", "col")},
			Pages: []pagegen.PageLayout{{
				Name:     "P",
				Describe: desc,
				Root:     pagegen.Block{Primitive: "page", Children: []pagegen.Block{{Primitive: "table", Entity: "Invoice"}}},
			}},
		}
		res, _, err := generateGate(spec, pagegen.Options{Templates: Library{}})
		if err != nil {
			t.Fatalf("Generate failed for describe %q: %v", desc, err)
		}
		if res == nil || len(res.Pages) != 1 {
			t.Fatalf("describe %q produced %v pages", desc, res)
		}
		if len(res.Pages[0].Source) == 0 {
			t.Fatalf("describe %q produced an empty file", desc)
		}
		for _, b := range res.Pages[0].Page.Bindables {
			if strings.HasPrefix(b.Entity, "$") {
				t.Fatalf("describe %q left a slot reference in a bindable: %+v", desc, b)
			}
		}
	})
}
