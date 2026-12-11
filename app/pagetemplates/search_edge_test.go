package pagetemplates

import (
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/pagegen"
)

// Naming a template outright is the most specific thing a caller can do, and it
// must win on both retrieval paths — including the semantic one, where prose
// similarity would otherwise decide.
func TestExactNameWinsOnTheSemanticPathToo(t *testing.T) {
	vecs := unitVecs(t)
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", vecs)

	// An embedder that points every query at "dashboard", so retrieval and the
	// exact hit disagree as sharply as possible.
	emb := fakeEmbedder{
		model: "jina-embeddings-v2-base-code",
		vecs:  map[string][]float32{"filtered-list": vecs["dashboard"]},
	}
	got := SearchWith("filtered-list", 3, emb)
	if len(got) == 0 {
		t.Fatal("naming a template returned nothing")
	}
	if got[0].Template.ID != "filtered-list" {
		t.Errorf("top hit = %q, want filtered-list — retrieval outranked an exact name",
			got[0].Template.ID)
	}
}

// The hoisted match must not claim to be something it is not: Lexical means
// "this came from word matching", and a caller reads it to decide whether the
// semantic path ran at all.
func TestHoistedExactHitReportsTheRightProvenance(t *testing.T) {
	// No embedder: everything is lexical, including the hoisted hit.
	for _, m := range SearchWith("Data table", 3, nil) {
		if !m.Lexical {
			t.Errorf("offline search produced a match claiming to be semantic: %+v", m)
		}
	}

	// Semantic path: the hoisted hit must not claim to be lexical.
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", unitVecs(t))
	emb := fakeEmbedder{model: "jina-embeddings-v2-base-code"}
	for _, m := range SearchWith("data-table", 3, emb) {
		if m.Lexical {
			t.Errorf("semantic search produced a match claiming to be lexical: %+v", m)
		}
	}
}

// k must be honoured on every path, including after a hoist prepends one.
func TestSearchRespectsKAfterHoisting(t *testing.T) {
	for _, q := range []string{"data-table", "Data table", "table"} {
		for k := 1; k <= 3; k++ {
			if got := SearchWith(q, k, nil); len(got) > k {
				t.Errorf("Search(%q, %d) returned %d", q, k, len(got))
			}
		}
	}
}

// A hoist must not duplicate a template that retrieval already returned.
func TestHoistDoesNotDuplicate(t *testing.T) {
	for _, q := range []string{"Data table", "data-table", "Dashboard", "Settings"} {
		seen := map[string]int{}
		for _, m := range SearchWith(q, 0, nil) {
			seen[m.Template.ID]++
		}
		for id, n := range seen {
			if n > 1 {
				t.Errorf("query %q returned %s %d times", q, id, n)
			}
		}
	}
}

// The absolute floor exists to reject a query nothing answers. If it stops
// doing that, the picker offers ten confident suggestions for gibberish.
func TestSemanticFloorStillRejectsAnUnrelatedQuery(t *testing.T) {
	vecs := unitVecs(t)
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", vecs)

	// A query vector orthogonal to every template.
	orthogonal := make([]float32, len(All()))
	emb := fakeEmbedder{
		model: "jina-embeddings-v2-base-code",
		vecs:  map[string][]float32{"xylophone quarry": append(orthogonal[:0:0], orthogonal...)},
	}
	// All zeros scores 0 against everything, which the floor must reject.
	if got := SearchWith("xylophone quarry", 5, emb); len(got) != 0 {
		t.Errorf("a query matching nothing returned %d results: %+v", len(got), got)
	}
}

// The relative floor should trim a long tail without discarding genuine
// alternatives.
func TestRelativeFloorKeepsCloseRunnersUp(t *testing.T) {
	all := All()
	if len(all) < 3 {
		t.Skip("need at least three templates")
	}
	// Hand-built corpus: two templates near the query, the rest far.
	vecs := map[string][]float32{}
	for i, tmpl := range all {
		switch i {
		case 0:
			vecs[tmpl.ID] = []float32{1, 0}
		case 1:
			vecs[tmpl.ID] = []float32{0.9, 0.436} // ~0.9 cosine with the query
		default:
			vecs[tmpl.ID] = []float32{0.25, 0.968} // ~0.25 cosine
		}
	}
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", vecs)
	emb := fakeEmbedder{
		model: "jina-embeddings-v2-base-code",
		vecs:  map[string][]float32{"query text": {1, 0}},
	}
	got := SearchWith("query text", 0, emb)
	if len(got) != 2 {
		t.Errorf("want the two close templates, got %d: %+v", len(got), ids(got))
	}
}

func ids(ms []Match) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Template.ID)
	}
	return out
}

// A corpus entry for a template that is not registered must not make the whole
// corpus unusable — templates come and go, and a stale extra entry is harmless
// where a missing one is not.
func TestCorpusToleratesAnExtraEntryButNotAMissingOne(t *testing.T) {
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", unitVecs(t))
	builtinEmbeddings = append(builtinEmbeddings, EmbedEntry{
		ID: "a-template-that-was-deleted", TextHash: "whatever", Vec: []float32{1},
	})
	if _, ok := corpusFor(All()); !ok {
		t.Error("an extra corpus entry made the corpus unusable")
	}

	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", unitVecs(t))
	builtinEmbeddings = builtinEmbeddings[1:]
	if _, ok := corpusFor(All()); ok {
		t.Error("a corpus missing a template was accepted; that template could never rank")
	}
}

// A zero-length vector is corruption, not a low score.
func TestCorpusRejectsEmptyVectors(t *testing.T) {
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", unitVecs(t))
	builtinEmbeddings[0].Vec = nil
	if _, ok := corpusFor(All()); ok {
		t.Error("a corpus containing an empty vector was accepted")
	}
}

// ------------------------------------------------------------- concurrency

// The registry is process-wide and read from every page creation. The designer
// can have several of those in flight, and the race detector is the only thing
// that will ever notice if they are not safe.
func TestRegistryIsSafeUnderConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = All()
				_ = Curated()
				if tmpl, ok := Get("data-table"); ok {
					// Write through the value we were handed. If the registry
					// hands out shared state, this races with every reader.
					tmpl.Tags = append(tmpl.Tags, "x")
					if len(tmpl.Slots) > 0 {
						tmpl.Slots[0].Doc = "x"
					}
				}
				_ = Search("a table of records", 3)
			}
		}(i)
	}
	wg.Wait()

	// And the registry must be unchanged by all that writing.
	after, _ := Get("data-table")
	for _, tag := range after.Tags {
		if tag == "x" {
			t.Error("a concurrent caller's write reached the registry")
		}
	}
}

// Instantiating from several goroutines is what the designer does when more
// than one page is created in a session.
func TestConcurrentInstantiation(t *testing.T) {
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, tmpl := range All() {
				if _, _, err := Instantiate(catalog.New(), tmpl, "concurrent_page"); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent instantiate: %v", err)
	}
}

// ------------------------------------------------------------ instantiate

func TestInstantiateRejectsNilRegistry(t *testing.T) {
	tmpl, _ := Get("data-table")
	if _, _, err := Instantiate(nil, tmpl, "x"); err == nil {
		t.Error("a nil registry was accepted")
	}
}

func TestInstantiateRejectsAnInvalidTemplate(t *testing.T) {
	for _, tmpl := range []Template{
		{},
		{ID: "x"},
		{ID: "x", Name: "X"},
		{ID: "x", Name: "X", Desc: "d"}, // empty layout
		{ID: "x", Name: "X", Desc: "d",
			Slots:  []Slot{{Name: "s", Kind: "nonsense", Placeholder: sampleItems("S", "")}},
			Layout: pagegen.PageLayout{Root: pagegen.Block{Primitive: "page", Children: []pagegen.Block{{Primitive: "table", Entity: "$s"}}}}},
	} {
		if _, _, err := Instantiate(catalog.New(), tmpl, "x"); err == nil {
			t.Errorf("invalid template %+v was instantiated", tmpl.ID)
		}
	}
}

// An empty page name is the common case when a user clicks Create without
// typing: it must fall back to the template's own name rather than producing a
// nameless file.
func TestInstantiateFallsBackToTheTemplateName(t *testing.T) {
	tmpl, _ := Get("data-table")
	inst, _, err := Instantiate(catalog.New(), tmpl, "")
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	if inst.Page.FileName == ".glimmer.go" || inst.Page.TypeName == "" {
		t.Errorf("empty page name produced (%q, %q)", inst.Page.FileName, inst.Page.TypeName)
	}
	if !strings.Contains(strings.ToLower(inst.Page.FileName), "data") {
		t.Errorf("empty page name did not fall back to the template name: %q", inst.Page.FileName)
	}
}

// Every slot a template declares must end up in Instance.Slots, or the binding
// wizard silently skips a step and the page keeps sample data forever.
func TestEverySlotReachesTheBindingUI(t *testing.T) {
	for _, tmpl := range All() {
		t.Run(tmpl.ID, func(t *testing.T) {
			inst, _, err := Instantiate(catalog.New(), tmpl, "slots_page")
			if err != nil {
				t.Fatalf("instantiate: %v", err)
			}
			got := map[string]bool{}
			for _, sb := range inst.Slots {
				got[sb.Slot.Name] = true
				if len(sb.Targets) == 0 {
					t.Errorf("slot %q has no targets", sb.Slot.Name)
				}
				for _, tgt := range sb.Targets {
					if tgt.NodeID == "" {
						t.Errorf("slot %q has a target with no node", sb.Slot.Name)
					}
					if len(tgt.Fields) == 0 {
						t.Errorf("slot %q target %q surfaces no fields", sb.Slot.Name, tgt.NodeID)
					}
					// A record scope drives individual widgets, so it must say
					// which node shows which field.
					if tgt.Scope == pagegen.BindRecord && len(tgt.FieldTargets) != len(tgt.Fields) {
						t.Errorf("slot %q record target %q has %d field targets for %d fields",
							sb.Slot.Name, tgt.NodeID, len(tgt.FieldTargets), len(tgt.Fields))
					}
				}
			}
			for _, s := range tmpl.Slots {
				if !got[s.Name] {
					t.Errorf("slot %q never reached the binding UI", s.Name)
				}
			}
		})
	}
}

// Slot order must follow the template's declaration order, so a wizard's steps
// do not shuffle between runs.
func TestSlotOrderFollowsDeclaration(t *testing.T) {
	tmpl, ok := Get("tabbed")
	if !ok {
		t.Skip("tabbed not registered")
	}
	for i := 0; i < 10; i++ {
		inst, _, err := Instantiate(catalog.New(), tmpl, "order_page")
		if err != nil {
			t.Fatalf("instantiate: %v", err)
		}
		if len(inst.Slots) != len(tmpl.Slots) {
			t.Fatalf("got %d slots, want %d", len(inst.Slots), len(tmpl.Slots))
		}
		for j, s := range tmpl.Slots {
			if inst.Slots[j].Slot.Name != s.Name {
				t.Fatalf("run %d: slot %d is %q, want %q", i, j, inst.Slots[j].Slot.Name, s.Name)
			}
		}
	}
}
