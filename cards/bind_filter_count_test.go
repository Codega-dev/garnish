package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
)

// stubStates is a programmable StateIDLookup: the ids it answers per
// field=value pair, whether its fetch has landed, and whether a fetch
// completed since the last Drain.
type stubStates struct {
	loaded bool
	ids    map[string][]string
	ready  bool
}

func (s *stubStates) Matching(field, value string) []string {
	return s.ids[field+"="+value]
}

func (s *stubStates) States() []gqlsource.WorkflowState {
	if !s.loaded {
		return nil
	}
	return []gqlsource.WorkflowState{}
}

func (s *stubStates) Drain() bool {
	r := s.ready
	s.ready = false
	return r
}

// stateIdClause is the Derived stateId clause shape the tickets page's
// queue authors: an open-category inclusion with the given empty policy.
func stateIdClause(policy models.EmptyPolicy) models.Ref {
	return models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, OnEmpty: policy, Derived: []models.StatePredicate{{Field: "category", Value: "open"}}}
}

// The count filter resolves a Derived stateId clause against a loaded
// lookup to the deduplicated state-id union under the clause's operator.
func TestDerivedCountFilter_ResolvesOpenCategory(t *testing.T) {
	states := &stubStates{loaded: true, ids: map[string][]string{"category=open": {"s1", "s2"}}}
	filter := map[string]models.Ref{"stateId": stateIdClause(models.EmptyDropClause)}
	lit, excluded, skip := DerivedCountFilter(filter, states)
	want := map[string]any{"stateId": map[string]any{"_in": []string{"s1", "s2"}}}
	if !reflect.DeepEqual(lit, want) {
		t.Fatalf("lit = %#v, want %#v", lit, want)
	}
	if excluded != 0 || skip {
		t.Fatalf("excluded = %d, skip = %v, want 0 and false", excluded, skip)
	}
}

// Every clause the count cannot resolve — an unloaded or missing lookup,
// a gate, a non-stateId key, a partially matching union, an empty union
// under DropClause, or a record-scope operand — counts in excluded and
// resolves nothing.
func TestDerivedCountFilter_Unresolved(t *testing.T) {
	loaded := &stubStates{loaded: true, ids: map[string][]string{"category=open": {"s1"}}}
	cases := []struct {
		name   string
		key    string
		ref    models.Ref
		states StateIDLookup
	}{
		{"stub not loaded", "stateId", stateIdClause(models.EmptyDropClause), &stubStates{}},
		{"nil lookup", "stateId", stateIdClause(models.EmptyDropClause), nil},
		{"gated predicate", "stateId", models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, OnEmpty: models.EmptyDropClause, Derived: []models.StatePredicate{{Gate: "sw", Field: "category", Value: "open"}}}, loaded},
		{"other field", "assigneeId", stateIdClause(models.EmptyDropClause), loaded},
		{"partial union", "stateId", models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, OnEmpty: models.EmptyDropClause, Derived: []models.StatePredicate{{Field: "category", Value: "open"}, {Field: "turn", Value: "blocked"}}}, loaded},
		{"empty union drops", "stateId", stateIdClause(models.EmptyDropClause), &stubStates{loaded: true}},
		{"record scope", "ownerUserId", models.Ref{Kind: models.RefKindRecord, Source: "record"}, loaded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lit, excluded, skip := DerivedCountFilter(map[string]models.Ref{c.key: c.ref}, c.states)
			if lit != nil || excluded != 1 || skip {
				t.Fatalf("got lit=%#v excluded=%d skip=%v, want nil, 1, false", lit, excluded, skip)
			}
		})
	}
}

// An empty union follows the clause's empty policy, an empty Op resolves
// under _nin, and overlapping predicates union in order without
// duplicates.
func TestDerivedCountFilter_EmptyPolicies(t *testing.T) {
	empty := &stubStates{loaded: true}
	lit, _, skip := DerivedCountFilter(map[string]models.Ref{"stateId": stateIdClause(models.EmptySkipQuery)}, empty)
	if !skip || lit != nil {
		t.Fatalf("skip = %v, lit = %#v, want true and nil", skip, lit)
	}
	lit, _, skip = DerivedCountFilter(map[string]models.Ref{"stateId": stateIdClause(models.EmptyUseValue)}, empty)
	if skip {
		t.Fatal("an empty union under UseValue must not skip the count")
	}
	want := map[string]any{"stateId": map[string]any{"_in": []string{}}}
	if !reflect.DeepEqual(lit, want) {
		t.Fatalf("lit = %#v, want %#v", lit, want)
	}
	done := &stubStates{loaded: true, ids: map[string][]string{"category=done": {"d1"}}}
	noOp := models.Ref{Kind: models.RefKindDerived, OnEmpty: models.EmptyDropClause, Derived: []models.StatePredicate{{Field: "category", Value: "done"}}}
	lit, _, _ = DerivedCountFilter(map[string]models.Ref{"stateId": noOp}, done)
	want = map[string]any{"stateId": map[string]any{"_nin": []string{"d1"}}}
	if !reflect.DeepEqual(lit, want) {
		t.Fatalf("lit = %#v, want %#v", lit, want)
	}
	overlap := &stubStates{loaded: true, ids: map[string][]string{"category=open": {"s1", "s2"}, "turn=blocked": {"s2", "s3"}}}
	twoPreds := models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, OnEmpty: models.EmptyDropClause, Derived: []models.StatePredicate{{Field: "category", Value: "open"}, {Field: "turn", Value: "blocked"}}}
	lit, excluded, _ := DerivedCountFilter(map[string]models.Ref{"stateId": twoPreds}, overlap)
	want = map[string]any{"stateId": map[string]any{"_in": []string{"s1", "s2", "s3"}}}
	if excluded != 0 || !reflect.DeepEqual(lit, want) {
		t.Fatalf("lit = %#v excluded = %d, want %#v and 0", lit, excluded, want)
	}
}

// Editable clauses — constant, widget and context — contribute nothing to
// the count filter, as they never did.
func TestDerivedCountFilter_IgnoresEditable(t *testing.T) {
	filter := map[string]models.Ref{
		"priority": models.RefConstant("high"),
		"title":    models.RefWidget("TitleField", "value"),
		"rowId":    models.Ref{Kind: models.RefKindContext, Source: "row"},
	}
	lit, excluded, skip := DerivedCountFilter(filter, nil)
	if lit != nil || excluded != 0 || skip {
		t.Fatalf("got lit=%#v excluded=%d skip=%v, want nil, 0, false", lit, excluded, skip)
	}
}

// The count caption notes the excluded page-set clauses, and the label
// still hides for a negative count or in slice mode.
func TestBindFilterPanel_CountNote(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindFilterPanel(panelEnv(&ds))
	p.SetDataset(ds)
	p.SetCountWithNote(7, 0)
	if l := p.CountLabel(); l == nil || !l.IsVisible() || l.Text != "7 rows match" {
		t.Fatalf("count label = %+v, want visible \"7 rows match\"", l)
	}
	p.SetCountWithNote(7, 1)
	if l := p.CountLabel(); l == nil || !l.IsVisible() || l.Text != "7 rows match — excludes 1 page-set clause that is not resolved or depends on the open record" {
		t.Fatalf("count label = %+v, want the one-clause note", l)
	}
	p.SetCountWithNote(7, 2)
	if l := p.CountLabel(); l == nil || !l.IsVisible() || l.Text != "7 rows match — excludes 2 page-set clauses that are not resolved or depend on the open record" {
		t.Fatalf("count label = %+v, want the two-clause note", l)
	}
	p.SetCountWithNote(-1, 1)
	if p.CountLabel().IsVisible() {
		t.Error("a negative count must hide the caption")
	}
	p.SetSlice(true)
	p.SetCountWithNote(7, 1)
	if p.CountLabel().IsVisible() {
		t.Error("slice mode must hide the caption")
	}
	p.SetSlice(false)
	p.SetCount(7)
	if l := p.CountLabel(); l == nil || !l.IsVisible() || l.Text != "7 rows match" {
		t.Fatalf("count label = %+v, want visible \"7 rows match\"", l)
	}
}

// A drained lookup refreshes the count, and with no server configured the
// label stays hidden.
func TestBindFilterPanel_PollRefreshesOnLookup(t *testing.T) {
	ds := panelDataset("tickets")
	p := NewBindFilterPanel(panelEnv(&ds))
	p.SetDataset(ds)
	st := &stubStates{ready: true}
	p.SetStateLookup(st)
	p.Poll()
	if st.ready {
		t.Error("Poll must drain the lookup's ready flag")
	}
	if l := p.CountLabel(); l != nil && l.IsVisible() {
		t.Error("with no server configured the count label must stay hidden")
	}
}
