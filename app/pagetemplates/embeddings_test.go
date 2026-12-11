package pagetemplates

import (
	"fmt"
	"math"
	"testing"
)

const regenEmbedsCmd = "go generate ./app/pagetemplates/"

// TestEmbeddingCorpusIsFreshOrAbsent is the corpus drift gate.
//
// It compares text hashes rather than re-embedding, because CI has no
// embedding model: an edited description changes the hash, and the stale
// vector is caught without anyone needing to run one. An absent corpus is
// fine — search falls back to lexical — but a corpus that disagrees with the
// templates it claims to describe is not, because it would rank confidently
// against text nobody wrote.
func TestEmbeddingCorpusIsFreshOrAbsent(t *testing.T) {
	if len(Embeddings()) == 0 {
		if EmbedModel() != "" {
			t.Errorf("a model is stamped (%q) but no vectors are compiled in; run: %s",
				EmbedModel(), regenEmbedsCmd)
		}
		t.Skip("no embedding corpus compiled in; search runs lexical")
	}
	if EmbedModel() == "" {
		t.Fatalf("vectors are compiled in with no model stamp, so nothing can tell whether "+
			"a query is comparable with them; run: %s", regenEmbedsCmd)
	}

	byID := map[string]EmbedEntry{}
	dims := -1
	for _, e := range Embeddings() {
		byID[e.ID] = e
		if dims == -1 {
			dims = len(e.Vec)
		} else if len(e.Vec) != dims {
			t.Errorf("entry %q has %d dims, others have %d — the corpus mixes vector spaces; run: %s",
				e.ID, len(e.Vec), dims, regenEmbedsCmd)
		}
		if _, ok := Get(e.ID); !ok {
			t.Errorf("corpus entry %q belongs to no registered template; run: %s", e.ID, regenEmbedsCmd)
		}
	}
	for _, tmpl := range All() {
		e, ok := byID[tmpl.ID]
		if !ok {
			t.Errorf("template %q has no vector; run: %s", tmpl.ID, regenEmbedsCmd)
			continue
		}
		if e.TextHash != TextHash(tmpl) {
			t.Errorf("template %q was re-described since its vector was built; run: %s",
				tmpl.ID, regenEmbedsCmd)
		}
	}

	// A complete, current corpus is what lets semantic search run at all.
	if _, ok := corpusFor(All()); !ok {
		t.Errorf("corpus is present but not usable; run: %s", regenEmbedsCmd)
	}
}

// fakeEmbedder returns a fixed vector per text, so the search plumbing can be
// tested without a model.
type fakeEmbedder struct {
	model string
	vecs  map[string][]float32
}

func (f fakeEmbedder) Model() string { return f.model }

func (f fakeEmbedder) Embed(texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, s := range texts {
		v, ok := f.vecs[s]
		if !ok {
			v = []float32{0, 0, 1}
		}
		out[i] = v
	}
	return out, nil
}

func TestSearchWithFallsBackWhenNotComparable(t *testing.T) {
	// A model that is not the corpus's must never rank: two embedding spaces
	// produce plausible-looking nonsense.
	emb := fakeEmbedder{model: "some-other-model"}
	got := SearchWith("a form to edit one customer", 3, emb)
	if len(got) == 0 {
		t.Fatal("mismatched model returned nothing; it should have fallen back to lexical")
	}
	if !got[0].Lexical {
		t.Error("mismatched model produced a semantic ranking")
	}

	// A nil embedder is the ordinary offline case.
	if got := SearchWith("a form to edit one customer", 3, nil); len(got) == 0 || !got[0].Lexical {
		t.Error("nil embedder should rank lexically")
	}
}

// installCorpus swaps in a fake corpus for the duration of a test, so the
// semantic path can be exercised without an embedding model — which is the
// only way to test it deterministically anyway.
func installCorpus(t *testing.T, model string, vecs map[string][]float32) {
	t.Helper()
	oldEntries, oldModel := builtinEmbeddings, builtinEmbedModel
	t.Cleanup(func() { builtinEmbeddings, builtinEmbedModel = oldEntries, oldModel })

	builtinEmbedModel = model
	builtinEmbeddings = nil
	for _, tmpl := range All() {
		v, ok := vecs[tmpl.ID]
		if !ok {
			t.Fatalf("fake corpus is missing %q", tmpl.ID)
		}
		builtinEmbeddings = append(builtinEmbeddings, EmbedEntry{
			ID: tmpl.ID, TextHash: TextHash(tmpl), Vec: v,
		})
	}
}

// unitVecs gives each registered template its own axis, so a query aimed at
// one of them is unambiguous.
func unitVecs(t *testing.T) map[string][]float32 {
	t.Helper()
	all := All()
	out := make(map[string][]float32, len(all))
	for i, tmpl := range all {
		v := make([]float32, len(all))
		v[i] = 1
		out[tmpl.ID] = v
	}
	return out
}

func TestSearchSemanticRanksAndFloors(t *testing.T) {
	vecs := unitVecs(t)
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", vecs)

	target := "record-form"
	emb := fakeEmbedder{
		// A different spelling of the same weights must still be comparable.
		model: "jina-embeddings-v2-base-code:latest",
		vecs:  map[string][]float32{"anything": vecs[target]},
	}

	got := SearchWith("anything", 5, emb)
	if len(got) == 0 {
		t.Fatal("semantic search returned nothing for an exact-match query")
	}
	if got[0].Template.ID != target {
		t.Errorf("top hit = %q, want %q", got[0].Template.ID, target)
	}
	if got[0].Lexical {
		t.Error("hit is marked lexical; the semantic path did not run")
	}
	// The other templates sit on orthogonal axes, so the floor should have
	// excluded every one of them.
	if len(got) != 1 {
		t.Errorf("got %d hits, want only the matching one — the floor is not excluding orthogonal templates", len(got))
	}
}

func TestSearchSemanticFallsBackWhenCorpusIsStale(t *testing.T) {
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", unitVecs(t))
	// Simulate a description edited after the vectors were built.
	builtinEmbeddings[0].TextHash = "stale"

	emb := fakeEmbedder{model: "jina-embeddings-v2-base-code"}
	got := SearchWith("a form to edit one customer", 3, emb)
	if len(got) == 0 {
		t.Fatal("a stale corpus returned nothing; it should have fallen back to lexical")
	}
	if !got[0].Lexical {
		t.Error("ranked semantically against a stale corpus")
	}
}

// failingEmbedder stands in for an unreachable server.
type failingEmbedder struct{}

func (failingEmbedder) Model() string { return "unclemusclez/jina-embeddings-v2-base-code" }
func (failingEmbedder) Embed([]string) ([][]float32, error) {
	return nil, errUnreachable
}

var errUnreachable = fmt.Errorf("connection refused")

func TestSearchSemanticFallsBackWhenEmbedderFails(t *testing.T) {
	installCorpus(t, "unclemusclez/jina-embeddings-v2-base-code", unitVecs(t))
	got := SearchWith("a form to edit one customer", 3, failingEmbedder{})
	if len(got) == 0 {
		t.Fatal("an unreachable embedder returned nothing; the picker must still work offline")
	}
	if !got[0].Lexical {
		t.Error("an unreachable embedder produced a semantic ranking")
	}
}

func TestCanonicalModel(t *testing.T) {
	cases := map[string]string{
		"unclemusclez/jina-embeddings-v2-base-code:latest": "jina-embeddings-v2-base-code",
		"jina/jina-embeddings-v2-base-code":                "jina-embeddings-v2-base-code",
		"jina-embeddings-v2-base-code":                     "jina-embeddings-v2-base-code",
		"  All-MiniLM:v2  ":                                "all-minilm",
		"":                                                 "",
	}
	for in, want := range cases {
		if got := CanonicalModel(in); got != want {
			t.Errorf("CanonicalModel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCosine(t *testing.T) {
	a := []float32{1, 0, 0}
	if got := cosine(a, []float32{1, 0, 0}); math.Abs(got-1) > 1e-6 {
		t.Errorf("identical vectors scored %v, want 1", got)
	}
	if got := cosine(a, []float32{0, 1, 0}); math.Abs(got) > 1e-6 {
		t.Errorf("orthogonal vectors scored %v, want 0", got)
	}
	if got := cosine(a, []float32{0, 0}); got != 0 {
		t.Errorf("mismatched lengths scored %v, want 0", got)
	}
	if got := cosine(nil, nil); got != 0 {
		t.Errorf("empty vectors scored %v, want 0", got)
	}
}
