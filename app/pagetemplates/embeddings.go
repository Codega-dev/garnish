package pagetemplates

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
)

//go:generate go run ../../cmd/gentemplateembeds -out embeddings_gen.go

// Embedder turns text into vectors. pagetemplates defines the interface rather
// than importing a client so the same corpus can be searched from the designer
// (through omni), from a build tool, or from a test with a fake.
type Embedder interface {
	// Embed returns one vector per text, in order.
	Embed(texts []string) ([][]float32, error)
	// Model names the weights that produced them. It is what makes a
	// precomputed corpus comparable — two vectors from different models are
	// not in the same space, and ranking across them produces results that
	// look plausible and mean nothing.
	Model() string
}

// EmbedEntry is one template's precomputed vector.
//
// TextHash is what makes staleness detectable without re-embedding: it digests
// the exact SearchText the vector was built from, so an edited description is
// caught in CI, where no embedding model is available.
type EmbedEntry struct {
	ID       string
	TextHash string
	Vec      []float32
}

// CanonicalModel reduces a model reference to the weights it names, dropping
// the registry namespace and the tag.
//
// It mirrors the same function in omni's search plugin, and the two must agree:
// the same weights are published under several names (an Ollama repo path, a
// bare id, a local ONNX directory), and comparing raw references would make
// identical vector spaces look incomparable and drop the picker to lexical
// search for no reason.
func CanonicalModel(ref string) string {
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		ref = ref[i+1:]
	}
	if i := strings.IndexByte(ref, ':'); i >= 0 {
		ref = ref[:i]
	}
	return strings.ToLower(strings.TrimSpace(ref))
}

// TextHash digests a template's retrieval text.
func TextHash(t Template) string {
	sum := sha256.Sum256([]byte(t.SearchText()))
	return hex.EncodeToString(sum[:])
}

// EmbedModel returns the model the built-in corpus was generated with, empty
// when no corpus is compiled in.
func EmbedModel() string { return builtinEmbedModel }

// Embeddings returns the compiled-in corpus.
func Embeddings() []EmbedEntry { return builtinEmbeddings }

// corpusFor returns the vector for every registered template, and whether the
// corpus is usable at all.
//
// Usable means complete and current: every registered template has an entry
// whose hash still matches its text. A partial corpus is deliberately refused
// rather than mixed with lexical scores, because the two score scales are not
// comparable and blending them would silently reorder results.
func corpusFor(templates []Template) (map[string][]float32, bool) {
	if len(builtinEmbeddings) == 0 || builtinEmbedModel == "" {
		return nil, false
	}
	byID := make(map[string]EmbedEntry, len(builtinEmbeddings))
	for _, e := range builtinEmbeddings {
		byID[e.ID] = e
	}
	out := make(map[string][]float32, len(templates))
	for _, t := range templates {
		e, ok := byID[t.ID]
		if !ok || e.TextHash != TextHash(t) || len(e.Vec) == 0 {
			return nil, false
		}
		out[t.ID] = e.Vec
	}
	return out, true
}

// cosine is the similarity of two vectors, 0 when either is degenerate.
func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	s := dot / (math.Sqrt(na) * math.Sqrt(nb))
	// A corrupt vector — a NaN or an infinity that survived decoding — must
	// score as "no match", not propagate. NaN fails every comparison, so it
	// would slip past a floor check and then sort arbitrarily against real
	// scores, which is far worse than being excluded.
	if math.IsNaN(s) || math.IsInf(s, 0) {
		return 0
	}
	return s
}
