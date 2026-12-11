package pagegen

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func bindingCatalog() []BindingSource {
	return []BindingSource{{
		Name: "datasets",
		Kind: "table",
		Fields: []FieldSpec{
			{Name: "name", SQLType: "text"},
			{Name: "train_n", SQLType: "integer"},
			{Name: "family", SQLType: "text"},
			{Name: "subset", SQLType: "enum(training,holdout,misfits)"},
		},
	}}
}

func bindingSpec() PageSpec {
	return PageSpec{
		Name: "Console",
		Entities: []EntitySpec{{
			Kind: EntityTable, Name: "misfits",
			Fields: []FieldSpec{
				{Name: "stratum", SQLType: "text"},
				{Name: "confidence", SQLType: "number"},
			},
		}},
		Pages: []PageLayout{{
			Name: "Console",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Table", Entity: "misfits", Fields: []string{"stratum", "confidence", "bogus"}},
				{Primitive: "Table", Entity: "absent", Fields: []string{"x"}},
				{Primitive: "Tree", Fields: []string{"Dataset", "Train N", "Nope"}},
				{Primitive: "ComboBox", Props: map[string]any{"options": []any{"training", "holdout", "misfits"}}},
				{Primitive: "ComboBox", Props: map[string]any{"options": []any{"a", "b"}}},
			}},
		}},
	}
}

// Bound cites resolve to proposals; the bogus field asks with the
// entity's fields as the closed set; the unknown entity asks with the
// source names.
func TestProposeBindings_Bound(t *testing.T) {
	bindings, gaps := ProposeBindings(bindingSpec(), bindingCatalog())
	byField := map[string]string{}
	for _, b := range bindings {
		byField[b.Field] = b.Source
	}
	if byField["stratum"] != "misfits.stratum" || byField["confidence"] != "misfits.confidence" {
		t.Errorf("bound proposals = %v", byField)
	}
	var fieldQ, entityQ *Gap
	for i := range gaps {
		if gaps[i].Kind != GapBindingQuestion {
			continue
		}
		for _, c := range gaps[i].Candidates {
			if c == "stratum" {
				fieldQ = &gaps[i]
			}
			if c == "misfits" || c == "datasets" {
				entityQ = &gaps[i]
			}
		}
	}
	if fieldQ == nil || len(fieldQ.Candidates) != 2 {
		t.Errorf("field question = %+v", fieldQ)
	}
	if entityQ == nil {
		t.Fatal("no entity question")
	}
}

// Static columns match across the whole catalog ("Train N" finds train_n
// in the extra source); unmatched columns ask without candidates.
func TestProposeBindings_Columns(t *testing.T) {
	bindings, gaps := ProposeBindings(bindingSpec(), bindingCatalog())
	byField := map[string]string{}
	for _, b := range bindings {
		byField[b.Field] = b.Source
	}
	if byField["Train N"] != "datasets.train_n" {
		t.Errorf("Train N proposal = %q, want datasets.train_n", byField["Train N"])
	}
	asked := map[string]bool{}
	for _, g := range gaps {
		if g.Kind != GapBindingQuestion || len(g.Candidates) != 0 {
			continue
		}
		asked[g.Context] = true
	}
	if len(asked) != 2 {
		t.Errorf("candidateless questions = %v, want Dataset + Nope", asked)
	}
}

// An option list that is exactly an enum's values proposes the binding;
// any other list is silence, not a question.
func TestProposeBindings_Options(t *testing.T) {
	bindings, gaps := ProposeBindings(bindingSpec(), bindingCatalog())
	var opt *Binding
	for i := range bindings {
		if bindings[i].Field == "options" {
			opt = &bindings[i]
		}
	}
	if opt == nil || opt.Source != "datasets.subset" {
		t.Errorf("options proposal = %+v", opt)
	}
	for _, g := range gaps {
		if g.Kind == GapBindingQuestion {
			for _, c := range g.Candidates {
				if c == "a" || c == "b" {
					t.Errorf("fixed list became a question: %+v", g)
				}
			}
		}
	}
}

// A bound block with no listed fields (the translator nils them — the
// entity's fields drive) proposes at entity level.
func TestProposeBindings_BoundEntityLevel(t *testing.T) {
	spec := PageSpec{
		Entities: []EntitySpec{{Kind: EntityTable, Name: "runs",
			Fields: []FieldSpec{{Name: "dataset", SQLType: "text"}}}},
		Pages: []PageLayout{{Name: "R", Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Tree", Entity: "runs"},
		}}}},
	}
	bindings, gaps := ProposeBindings(spec, nil)
	if len(bindings) != 1 || bindings[0].Source != "runs" || bindings[0].Field != "rows" {
		t.Errorf("bindings = %+v", bindings)
	}
	if len(gaps) != 0 {
		t.Errorf("gaps = %+v", gaps)
	}
}

// The rung never modifies the spec: same anatomy, same output.
func TestProposeBindings_Deterministic(t *testing.T) {
	spec := bindingSpec()
	b1, g1 := ProposeBindings(spec, bindingCatalog())
	b2, g2 := ProposeBindings(spec, bindingCatalog())
	if len(b1) != len(b2) || len(g1) != len(g2) {
		t.Fatalf("lengths differ: %d/%d vs %d/%d", len(b1), len(g1), len(b2), len(g2))
	}
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("binding %d differs: %+v vs %+v", i, b1[i], b2[i])
		}
	}
}

// The verifier admits only resolving cites in the catalog's own
// spelling; everything else asks or is dropped — even a confident
// proposer cannot produce a false binding.
func TestVerifyProposals_Enforces(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{Name: "R",
		Root: Block{Primitive: "Page", Children: []Block{{Primitive: "Tree"}}}}}}
	where := "page R / Page / Tree"
	cat := []BindingSource{{Name: "runs", Fields: []FieldSpec{{Name: "dataset", SQLType: "text"}}}}
	raw := []RawProposal{
		{Where: where, Field: "a", Source: "runs.dataset", Reason: "exact"},
		{Where: where, Field: "b", Source: "RUNS.DATASET", Reason: "shouty but real"},
		{Where: where, Field: "c", Source: "runs.bogus", Reason: "invented field"},
		{Where: where, Field: "d", Source: "bogus.dataset", Reason: "invented source"},
		{Where: where, Field: "e", Source: "runs", Reason: "bare source for a field"},
		{Where: where, Field: "rows", Source: "runs", Reason: "entity-level claim"},
		{Where: "page R / Nowhere", Field: "x", Source: "runs.dataset"},
		{Where: where, Field: "f", Question: "which?", Candidates: []string{"runs.dataset", "nope", "dataset"}},
		{Where: where, Field: "g"},
	}
	bindings, gaps := VerifyProposals(spec, cat, raw)
	byField := map[string]string{}
	for _, b := range bindings {
		byField[b.Field] = b.Source
	}
	if len(bindings) != 3 || byField["a"] != "runs.dataset" || byField["b"] != "runs.dataset" || byField["rows"] != "runs" {
		t.Errorf("bindings = %+v", bindings)
	}
	if len(gaps) != 4 {
		t.Fatalf("gaps = %+v", gaps)
	}
	for _, g := range gaps {
		for _, c := range g.Candidates {
			if c == "nope" {
				t.Errorf("invented candidate survived: %+v", g)
			}
		}
	}
}

// A stub proposer behind ProposeBindingsWith: errors propagate (no silent
// downgrade to unspent output), valid raws verify.
func TestProposeBindingsWith_Stub(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{{Name: "R",
		Root: Block{Primitive: "Page", Children: []Block{{Primitive: "Tree"}}}}}}
	cat := []BindingSource{{Name: "runs", Fields: []FieldSpec{{Name: "dataset", SQLType: "text"}}}}
	stub := stubProposer{raw: []RawProposal{
		{Where: "page R / Page / Tree", Field: "rows", Source: "runs"},
	}}
	bindings, gaps, err := ProposeBindingsWith(context.Background(), spec, cat, stub)
	if err != nil || len(bindings) != 1 || len(gaps) != 0 {
		t.Errorf("bindings=%v gaps=%v err=%v", bindings, gaps, err)
	}
	failer := stubProposer{err: errors.New("boom")}
	if _, _, err := ProposeBindingsWith(context.Background(), spec, nil, failer); err == nil {
		t.Error("proposer error swallowed")
	}
}

type stubProposer struct {
	raw []RawProposal
	err error
}

func (s stubProposer) Propose(context.Context, PageSpec, []BindingSource) ([]RawProposal, error) {
	return s.raw, s.err
}

// Bindables enumerates what a proposer may cite, in spec order, with
// the exact Where strings the verifier checks.
func TestBindables(t *testing.T) {
	got := Bindables(bindingSpec())
	if len(got) != 5 {
		t.Fatalf("bindables = %+v", got)
	}
	if got[0].Kind != "bound" || got[0].Entity != "misfits" {
		t.Errorf("first = %+v", got[0])
	}
	if got[2].Kind != "table" || len(got[2].Fields) != 3 {
		t.Errorf("third = %+v", got[2])
	}
	if got[3].Kind != "options" || len(got[3].Options) != 3 {
		t.Errorf("fourth = %+v", got[3])
	}
}

func TestParseBindingCatalog(t *testing.T) {
	cat, err := ParseBindingCatalog([]byte(`[
		{"name":"sftTrainings","kind":"ticket","fields":[
			{"name":"dataset","type":"text"},
			{"name":"tuned_score","type":"number"}]},
		{"name":"labels","fields":[{"name":"stratum","type":"text"}]}
	]`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(cat) != 2 || cat[0].Kind != "ticket" || cat[1].Kind != "table" {
		t.Fatalf("catalog = %+v", cat)
	}
	if len(cat[0].Fields) != 2 || cat[0].Fields[1].SQLType != "number" {
		t.Errorf("fields = %+v", cat[0].Fields)
	}
	for _, bad := range []string{
		`{"name":"x"}`,
		`[{"fields":[]}]`,
		`[{"name":"x","fields":[{"type":"text"}]}]`,
	} {
		if _, err := ParseBindingCatalog([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// The ledger is a trailing comment block scoped to one page: proposals
// as binds, questions as TODO(binding), other pages and other gap kinds
// excluded, empty when there is nothing to say.
func TestFormatBindingLedger(t *testing.T) {
	bindings := []Binding{
		{Where: "page Runs / Tree", Field: "rows", Source: "runs", Reason: "cite resolves"},
		{Where: "page Other / Tree", Field: "rows", Source: "runs"},
	}
	gaps := []Gap{
		{Where: "page Runs / Tree", Kind: GapBindingQuestion, Candidates: []string{"a", "b"}, Context: "kept static"},
		{Where: "page Runs / Tree", Kind: GapPageCheck, Context: "clips"},
	}
	got := FormatBindingLedger("Runs", bindings, gaps)
	for _, want := range []string{
		"// bindings: proposed by design_build",
		`bind "rows" to runs (cite resolves)`,
		"TODO(binding): kept static (candidates: a, b)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ledger missing %q:\n%s", want, got)
		}
	}
	for _, banned := range []string{"page Other", "clips"} {
		if strings.Contains(got, banned) {
			t.Errorf("ledger leaks %q:\n%s", banned, got)
		}
	}
	if out := FormatBindingLedger("Runs", nil, nil); out != "" {
		t.Errorf("empty ledger = %q", out)
	}
}

func pushSpec() PageSpec {
	return PageSpec{
		Name: "Q",
		Entities: []EntitySpec{{Kind: EntityRPC, Name: "queue", Fields: []FieldSpec{
			{Name: "label", SQLType: "text"}, {Name: "count", SQLType: "integer"}}}},
		Pages: []PageLayout{{Name: "Q", Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Chip", Entity: "queue", Source: "queue.count", Cardinality: "one"},
			{Primitive: "Tree", Entity: "queue", Source: "queue.items.label", Cardinality: "list"},
			{Primitive: "ComboBox", Entity: "queue", Source: "queue.names", Cardinality: "list"},
			{Primitive: "Label", Entity: "queue"},
		}}}},
	}
}

// A region bound to a push source cites the design's own path, against the
// property the region takes — and the ledger spells the source so no one
// mistakes it for a table.
func TestProposeBindings_PushSource(t *testing.T) {
	bindings, gaps := ProposeBindings(pushSpec(), nil)
	// The last block names the source but cites no path in it: a whole source
	// is never one property's cite, so that one asks.
	if len(gaps) != 1 || gaps[0].Kind != GapBindingQuestion || !strings.HasPrefix(gaps[0].Where, "page Q / Page / Label") {
		t.Errorf("gaps = %+v, want the one question for the uncited label", gaps)
	}
	var got []string
	for _, b := range bindings {
		got = append(got, b.Field+" "+b.Source)
	}
	want := []string{
		"text rpc queue.count",
		"rows rpc queue.items.label",
		"options rpc queue.names",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("bindings = %q, want %q", got, want)
	}
	ledger := FormatBindingLedger("Q", bindings, nil)
	if !strings.Contains(ledger, `bind "rows" to rpc queue.items.label`) {
		t.Errorf("ledger = %s", ledger)
	}
}

// A model rung that echoes the ledger's own spelling is understood, and one
// that invents a source is not: the verifier is the same one.
func TestVerifyProposals_PushCites(t *testing.T) {
	spec := pushSpec()
	cat := []BindingSource{{Name: "queue", Kind: "rpc", Fields: []FieldSpec{{Name: "label", SQLType: "text"}}}}
	where := "page Q / Page / Chip"
	bindings, gaps := VerifyProposals(spec, cat, []RawProposal{
		{Where: where, Field: "text", Source: "rpc queue.count"},
		{Where: where, Field: "text", Source: "queue.anything.deep"},
		{Where: where, Field: "text", Source: "ghost.count"},
	})
	if len(bindings) != 2 || bindings[0].Source != "rpc queue.count" || bindings[1].Source != "rpc queue.anything.deep" {
		t.Errorf("bindings = %+v", bindings)
	}
	if len(gaps) != 1 || gaps[0].Kind != GapBindingQuestion {
		t.Errorf("gaps = %+v, want the invented source asked about", gaps)
	}
}

// The caller's entry wins a name clash: its kind and types replace the
// anatomy's, the anatomy's other fields are appended, and the disagreement
// is reported once.
func TestMergeCatalogCallerWins(t *testing.T) {
	entities := []EntitySpec{{Kind: EntityTable, Name: "queue", Fields: []FieldSpec{
		{Name: "label", SQLType: "text"}, {Name: "count", SQLType: "integer"}}}}
	extra := []BindingSource{
		{Name: "Queue", Kind: "rpc", Fields: []FieldSpec{{Name: "count", SQLType: "text"}, {Name: "extra", SQLType: "text"}}},
		{Name: "other", Kind: "ticket"},
	}
	cat, gaps := mergeCatalog(entities, extra)
	if len(cat) != 2 || cat[0].Name != "Queue" || cat[0].Kind != "rpc" || cat[1].Name != "other" {
		t.Fatalf("catalog = %+v", cat)
	}
	var fields []string
	for _, f := range cat[0].Fields {
		fields = append(fields, f.Name+":"+f.SQLType)
	}
	if strings.Join(fields, " ") != "count:text extra:text label:text" {
		t.Errorf("fields = %v: the caller's types lead, the anatomy's remaining fields follow", fields)
	}
	if len(gaps) != 1 || gaps[0].Kind != GapAmbiguous || gaps[0].Where != "catalog Queue" ||
		!strings.Contains(gaps[0].Context, "kind table vs rpc") || !strings.Contains(gaps[0].Context, "field count: type integer vs text") {
		t.Errorf("gaps = %+v", gaps)
	}

	// ProposeBindings reports the same disagreement, so a caller that skips
	// ApplyCatalog still hears it.
	spec := PageSpec{Entities: entities}
	if _, gaps := ProposeBindings(spec, extra); len(gaps) != 1 || gaps[0].Where != "catalog Queue" {
		t.Errorf("ProposeBindings gaps = %+v", gaps)
	}
}

// Two spellings of one type are not a disagreement.
func TestMergeCatalogSameTypeSpelledTwoWays(t *testing.T) {
	entities := []EntitySpec{{Kind: EntityTable, Name: "m", Fields: []FieldSpec{
		{Name: "score", SQLType: "numeric"}, {Name: "kind", SQLType: "enum(a,b)"}, {Name: "n", SQLType: "integer"}}}}
	extra := []BindingSource{{Name: "m", Fields: []FieldSpec{
		{Name: "score", SQLType: "number"}, {Name: "kind", SQLType: "enum(a, b)"}, {Name: "n", SQLType: "bigint"}}}}
	if _, gaps := mergeCatalog(entities, extra); len(gaps) != 0 {
		t.Errorf("agreement reported: %+v", gaps)
	}
	extra[0].Fields[1].SQLType = "enum(a,c)"
	if _, gaps := mergeCatalog(entities, extra); len(gaps) != 1 {
		t.Errorf("a different enum went unreported: %+v", gaps)
	}
}

func TestPushField(t *testing.T) {
	for _, tc := range []struct {
		prim, card, want string
	}{
		{"Chip", "one", "text"}, {"Chip", "", "text"}, {"Tree", "list", "rows"}, {"inputs.Chart", "LIST", "rows"},
		{"ComboBox", "list", "options"}, {"inputs.ButtonGroup", "list", "options"}, {"Label", "list", "rows"},
	} {
		if got := pushField(Block{Primitive: tc.prim, Cardinality: tc.card}); got != tc.want {
			t.Errorf("pushField(%s, %s) = %s, want %s", tc.prim, tc.card, got, tc.want)
		}
	}
}
