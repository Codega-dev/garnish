package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
)

func TestIsEditableDerivedCategory(t *testing.T) {
	cases := []struct {
		name string
		ref  models.Ref
		want bool
	}{
		{
			name: "in single category",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: true,
		},
		{
			name: "in two categories",
			ref: models.Ref{
				Kind: models.RefKindDerived,
				Op:   models.OpIn,
				Derived: []models.StatePredicate{
					{Field: "category", Value: "open"},
					{Field: "category", Value: "done"},
				},
			},
			want: true,
		},
		{
			name: "nin is read-only",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpNin,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: false,
		},
		{
			name: "kind field is read-only",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Derived: []models.StatePredicate{{Field: "kind", Value: "human"}},
			},
			want: false,
		},
		{
			name: "gated predicate is read-only",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Derived: []models.StatePredicate{{Gate: "sw", Field: "category", Value: "open"}},
			},
			want: false,
		},
		{
			name: "source is read-only",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Source:  "x",
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: false,
		},
		{
			name: "field is read-only",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Field:   "y",
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: false,
		},
		{
			name: "repeated value is read-only",
			ref: models.Ref{
				Kind: models.RefKindDerived,
				Op:   models.OpIn,
				Derived: []models.StatePredicate{
					{Field: "category", Value: "open"},
					{Field: "category", Value: "open"},
				},
			},
			want: false,
		},
		{
			name: "unknown value is read-only",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Derived: []models.StatePredicate{{Field: "category", Value: "waiting"}},
			},
			want: false,
		},
		{
			name: "empty derived is read-only",
			ref: models.Ref{
				Kind: models.RefKindDerived,
				Op:   models.OpIn,
			},
			want: false,
		},
		{
			name: "record kind is read-only",
			ref: models.Ref{
				Kind:   models.RefKindRecord,
				Source: "scope",
			},
			want: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isEditableDerivedCategory(c.ref); got != c.want {
				t.Errorf("isEditableDerivedCategory(%+v) = %v, want %v", c.ref, got, c.want)
			}
		})
	}
}

func TestDerivedCategoryRow_ChecksPresentCategories(t *testing.T) {
	ref := models.Ref{
		Kind: models.RefKindDerived,
		Op:   models.OpIn,
		Derived: []models.StatePredicate{
			{Field: "category", Value: "open"},
			{Field: "category", Value: "done"},
		},
	}
	r := newDerivedCategoryRow("fl", "stateId", ref, nil)
	if got := r.ID(); got != "fl-dc-stateId" {
		t.Errorf("ID() = %q, want %q", got, "fl-dc-stateId")
	}
	if got, want := r.checked(), []string{"open", "done"}; !reflect.DeepEqual(got, want) {
		t.Errorf("checked() = %v, want %v", got, want)
	}
	if got, want := r.label.Text, "State is in category"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
	if r.note.IsVisible() {
		t.Errorf("note should not be visible when something is checked")
	}
	if got := r.cb.Options; !reflect.DeepEqual(got, derivedCategories) {
		t.Errorf("cb.Options = %v, want %v", got, derivedCategories)
	}
}

func TestDerivedCategoryRow_ToggleEmits(t *testing.T) {
	base := models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
	}
	var gotKey string
	var gotRef models.Ref
	var gotKeep bool
	var calls int
	r := newDerivedCategoryRow("fl", "stateId", base, func(key string, ref models.Ref, keep bool) {
		gotKey = key
		gotRef = ref
		gotKeep = keep
		calls++
	})
	r.toggle(1)
	if calls != 1 {
		t.Fatalf("toggle(1) recorded %d calls, want 1", calls)
	}
	if gotKey != "stateId" {
		t.Errorf("key = %q, want %q", gotKey, "stateId")
	}
	if !gotKeep {
		t.Errorf("keep = false, want true")
	}
	wantDerived := []models.StatePredicate{
		{Field: "category", Value: "open"},
		{Field: "category", Value: "in_progress"},
	}
	if !reflect.DeepEqual(gotRef.Derived, wantDerived) {
		t.Errorf("Derived = %+v, want %+v", gotRef.Derived, wantDerived)
	}
	if gotRef.Op != base.Op {
		t.Errorf("Op = %q, want %q", gotRef.Op, base.Op)
	}
	if gotRef.OnEmpty != base.OnEmpty {
		t.Errorf("OnEmpty = %v, want %v", gotRef.OnEmpty, base.OnEmpty)
	}
}

func TestDerivedCategoryRow_UncheckAllRemoves(t *testing.T) {
	base := models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
	}
	var gotKeep bool
	var calls int
	r := newDerivedCategoryRow("fl", "stateId", base, func(_ string, _ models.Ref, keep bool) {
		gotKeep = keep
		calls++
	})
	r.toggle(0)
	if calls != 1 {
		t.Fatalf("toggle(0) recorded %d calls, want 1", calls)
	}
	if gotKeep {
		t.Errorf("keep = true, want false")
	}
	if !r.note.IsVisible() {
		t.Errorf("note should be visible after unchecking everything")
	}
	if got := r.note.Text; got != derivedRemovedNote {
		t.Errorf("note = %q, want %q", got, derivedRemovedNote)
	}
}

func TestDerivedCategoryRow_EmptyRowAddsClause(t *testing.T) {
	var gotRef models.Ref
	var gotKeep bool
	var calls int
	r := newEmptyDerivedCategoryRow("fl", "stateId", func(_ string, ref models.Ref, keep bool) {
		gotRef = ref
		gotKeep = keep
		calls++
	})
	if got := r.checked(); len(got) != 0 {
		t.Errorf("checked() = %v, want empty", got)
	}
	if !r.note.IsVisible() {
		t.Errorf("note should be visible on the empty row")
	}
	if got := r.note.Text; got != derivedEmptyNote {
		t.Errorf("note = %q, want %q", got, derivedEmptyNote)
	}
	r.toggle(0)
	if calls != 1 {
		t.Fatalf("toggle(0) recorded %d calls, want 1", calls)
	}
	if !gotKeep {
		t.Errorf("keep = false, want true")
	}
	want := models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
	}
	if !reflect.DeepEqual(gotRef, want) {
		t.Errorf("ref = %+v, want %+v", gotRef, want)
	}
	calls = 0
	r.toggle(9)
	if calls != 0 {
		t.Errorf("toggle(9) recorded %d calls, want 0", calls)
	}
}
