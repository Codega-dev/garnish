package pagetemplates

import (
	"sort"
	"strings"
	"unicode"
)

// Match is one search hit, ordered by Score descending.
type Match struct {
	Template Template
	Score    float64
	// Lexical says the score came from word matching rather than from the
	// embedding corpus — which is worth surfacing, because it means a
	// description phrased in words the templates do not use will have found
	// nothing.
	Lexical bool
}

// The two floors that decide what a semantic search returns.
//
// semanticFloor rejects a query nothing answers, and semanticRelativeFloor
// trims the tail of one that something does. Both are needed: an absolute floor
// alone either admits noise or excludes real matches, and a relative floor alone
// always returns something, because the best of ten bad hits is still the best.
//
// The numbers are calibrated against jina-embeddings-v2-base-code over this
// corpus rather than guessed, which the previous 0.55 absolute floor was:
// measured over ten descriptions phrased the way a person would write them,
// nonsense ("xylophone quarry mineral extraction") peaked at 0.13, while real
// descriptions found their template between 0.31 and 0.64. There is a wide gap
// between those bands and 0.22 sits in it. The old floor sat above almost every
// genuine match, so seven of ten real descriptions returned nothing at all.
//
// Absolute cosine is model-specific — a model trained on prose would spread
// these differently, and this one is trained on code — so if the corpus is ever
// rebuilt with different weights, re-measure with TestLiveRetrieval rather than
// assuming these carry over. The relative floor is what keeps that re-tuning
// small, since it adapts to whatever scale the model uses.
const (
	semanticFloor         = 0.22
	semanticRelativeFloor = 0.6
)

// Search ranks every registered template against a free-text description and
// returns the best k (all of them when k <= 0). Hits scoring nothing are left
// out — an empty result is a truthful "nothing here matches that", which the
// picker should say rather than showing an arbitrary template.
//
// This is lexical matching over the templates' own words. It is the offline
// floor: it needs no model and no server, and it is what semantic search falls
// back to when neither is reachable.
func Search(desc string, k int) []Match { return SearchWith(desc, k, nil) }

// SearchWith ranks templates against a description, using the compiled-in
// embedding corpus when emb can produce a comparable query vector and falling
// back to lexical matching otherwise.
//
// The fallback is not a degraded mode to apologise for: it is what makes the
// picker work with no server, no model, and no network. What semantic search
// adds is the ability to match a description phrased in the user's words
// rather than the template's — "somewhere to track my customers" finding the
// list-and-detail page.
func SearchWith(desc string, k int, emb Embedder) []Match {
	var out []Match
	lexical := true
	if emb != nil {
		if semantic, ok := searchSemantic(desc, k, emb); ok {
			out, lexical = semantic, false
		}
	}
	if lexical {
		out = searchLexical(desc, k)
	}
	return hoistExactHit(desc, out, k, lexical)
}

// hoistExactHit puts the template the query names outright at the front.
//
// Naming a template exactly is the most specific thing a caller can do, and
// before this it was not even reliably in the top three: "filtered-list" is
// called "Filters + results", so neither its own ID nor its own name retrieved
// it — every other template matched the word "list" more strongly. Retrieval
// ranks by similarity of prose, which is the right default and the wrong answer
// when someone has typed the identifier.
//
// It matters for the AI path too: pagetemplates.Get handles an exact ID, but a
// layer-1 model that puts one in Describe instead of Template lands here.
func hoistExactHit(desc string, out []Match, k int, lexical bool) []Match {
	hit, ok := exactHit(desc)
	if !ok {
		return out
	}
	// Carry the flag of the search that produced the list. Lexical means "this
	// score came from word matching, not the corpus", and a caller reads it to
	// tell whether semantic search actually ran — so hoisting must not make a
	// lexical result claim to be a semantic one.
	front := Match{Template: hit, Score: 1, Lexical: lexical}
	rest := out[:0:0]
	for _, m := range out {
		if m.Template.ID == hit.ID {
			front.Lexical = m.Lexical
			continue
		}
		rest = append(rest, m)
	}
	// Score 1: nothing outranks having been named outright.
	out = append([]Match{front}, rest...)
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	return out
}

// exactHit finds the template whose ID or name the query is, ignoring case and
// separators so "filtered-list", "filtered list", and "Filtered List" agree.
func exactHit(desc string) (Template, bool) {
	q := foldTight(desc)
	if q == "" {
		return Template{}, false
	}
	for _, t := range All() {
		if foldTight(t.ID) == q || foldTight(t.Name) == q {
			return t, true
		}
	}
	return Template{}, false
}

// foldTight normalises for identity comparison: lower-cased with every
// separator removed. It is deliberately stricter than foldKey, which only
// trims and lower-cases and so treats "filtered-list" and "filtered list" as
// different strings.
func foldTight(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// searchSemantic reports ok=false when the corpus and the embedder are not
// comparable, or the embedder fails — every one of which means the caller
// should fall back rather than show a ranking built on mismatched vectors.
func searchSemantic(desc string, k int, emb Embedder) ([]Match, bool) {
	if len(tokenize(desc)) == 0 {
		return nil, false
	}
	templates := All()
	vecs, ok := corpusFor(templates)
	if !ok {
		return nil, false
	}
	got, err := emb.Embed([]string{desc})
	if err != nil || len(got) == 0 || len(got[0]) == 0 {
		return nil, false
	}
	// The stamp is checked after embedding, not before: a client that reaches
	// a remote embedder learns which model answered from the answer itself, so
	// asking first would report "unknown" and never rank at all.
	if CanonicalModel(emb.Model()) != CanonicalModel(builtinEmbedModel) {
		return nil, false
	}
	query := got[0]

	var out []Match
	var best float64
	for _, t := range templates {
		s := cosine(query, vecs[t.ID])
		if s < semanticFloor {
			continue
		}
		if s > best {
			best = s
		}
		out = append(out, Match{Template: t, Score: s})
	}
	// Drop what the best hit outclasses. Without this a vague description
	// returns the whole library in confidence order, which reads as ten
	// suggestions rather than as the one or two that actually answer it.
	//
	// Guarded on best > 0 because scaling a negative best by a fraction moves
	// the cut ABOVE it, which would exclude every hit including the best one.
	// That cannot happen while semanticFloor is positive, and this is here so
	// that lowering the floor one day is not silently a way to return nothing.
	if best > 0 {
		cut := best * semanticRelativeFloor
		kept := out[:0]
		for _, m := range out {
			if m.Score >= cut {
				kept = append(kept, m)
			}
		}
		out = kept
	}

	sortMatches(out)
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	return out, true
}

func searchLexical(desc string, k int) []Match {
	q := tokenize(desc)
	if len(q) == 0 {
		return nil
	}
	var out []Match
	for _, t := range All() {
		if s := score(t, q); s > 0 {
			out = append(out, Match{Template: t, Score: s, Lexical: true})
		}
	}
	sortMatches(out)
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	return out
}

// sortMatches orders by score, breaking ties on ID so the grid does not
// reshuffle between identical queries.
func sortMatches(out []Match) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Template.ID < out[j].Template.ID
	})
}

// score is the share of the query's meaningful words this template accounts
// for, weighted by where they matched: its name is a stronger signal than its
// tags, and its tags stronger than its prose.
func score(t Template, q []string) float64 {
	// Deliberately not including the ID here. Folding a slug like "list-form"
	// into the strongest tier makes every template that shares a word with
	// another's ID tie with it — "a form to edit a customer" started ranking
	// list-form above record-form on exactly that. Naming a template outright
	// is handled by hoistExactHit, which is a sharper instrument than scoring.
	name := tokenSet(t.Name)
	tags := tokenSet(strings.Join(t.Tags, " "))
	body := tokenSet(t.SearchText())

	var sum float64
	for _, tok := range q {
		switch {
		case name[tok]:
			sum += 1
		case tags[tok]:
			sum += 0.8
		case body[tok]:
			sum += 0.5
		case prefixHit(body, tok):
			// "tabl" should still find "table"; a partial word is weak
			// evidence, not none.
			sum += 0.25
		}
	}
	return sum / float64(len(q))
}

// prefixHit reports whether tok is a prefix of any word in set, or any word of
// set is a prefix of tok. Three characters is the floor — below that almost
// everything matches something.
func prefixHit(set map[string]bool, tok string) bool {
	if len(tok) < 3 {
		return false
	}
	for w := range set {
		if len(w) >= 3 && (strings.HasPrefix(w, tok) || strings.HasPrefix(tok, w)) {
			return true
		}
	}
	return false
}

// stopWords are the words that carry no signal here. "page" and "screen" are
// on the list precisely because every template is one.
var stopWords = map[string]bool{
	"a": true, "an": true, "and": true, "the": true, "of": true, "for": true,
	"with": true, "that": true, "this": true, "it": true, "its": true,
	"i": true, "me": true, "my": true, "want": true, "need": true, "like": true,
	"show": true, "shows": true, "showing": true, "make": true, "create": true,
	"page": true, "pages": true, "screen": true, "screens": true, "view": true,
	"to": true, "in": true, "on": true, "is": true, "are": true, "some": true,
}

// tokenize lowercases, splits on anything that is not a letter or digit, and
// drops stop words.
func tokenize(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if len(f) > 1 && !stopWords[f] {
			out = append(out, f)
		}
	}
	return out
}

func tokenSet(s string) map[string]bool {
	set := map[string]bool{}
	for _, tok := range tokenize(s) {
		set[tok] = true
	}
	return set
}
