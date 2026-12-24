package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

func TestDescribeNonEditableRef(t *testing.T) {
	cases := []struct {
		name  string
		field string
		ref   models.Ref
		want  string
	}{
		{
			name:  "derived in with one predicate",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				OnEmpty: models.EmptyDropClause,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: "State is in: category = open (set by the page)",
		},
		{
			name:  "derived nin with gated predicate",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpNin,
				Derived: []models.StatePredicate{{Gate: "hide-done", Field: "category", Value: "done"}},
			},
			want: "State is not in: category = done when hide-done (set by the page)",
		},
		{
			name:  "empty op defaults to nin and predicates join",
			field: "stateId",
			ref: models.Ref{
				Kind: models.RefKindDerived,
				Derived: []models.StatePredicate{
					{Field: "category", Value: "done"},
					{Field: "turn", Value: "computer"},
				},
			},
			want: "State is not in: category = done, turn = computer (set by the page)",
		},
		{
			name:  "derived eq",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpEq,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: "State is: category = open (set by the page)",
		},
		{
			name:  "derived neq",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpNeq,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: "State is not: category = open (set by the page)",
		},
		{
			name:  "unknown op shows raw string",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpGt,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: "State _gt: category = open (set by the page)",
		},
		{
			name:  "derived with no predicates drops the clause when empty",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				OnEmpty: models.EmptyDropClause,
			},
			want: "State is in (set by the page) (no filter while empty)",
		},
		{
			name:  "derived with no predicates skips the query when empty",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				OnEmpty: models.EmptySkipQuery,
			},
			want: "State is in (set by the page) (no rows while empty)",
		},
		{
			name:  "derived with no predicates and empty source uses the value form",
			field: "stateId",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				OnEmpty: models.EmptyUseValue,
			},
			want: "State = (set by the page)",
		},
		{
			name:  "record scope reads its fixed sentence",
			field: "parentId",
			ref: models.Ref{
				Kind: models.RefKindRecord,
			},
			want: "Record scope: the open record's id (known at runtime)",
		},
		{
			name:  "id field keeps its raw title",
			field: "id",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: "id is in: category = open (set by the page)",
		},
		{
			name:  "empty field reads page-set clause",
			field: "",
			ref: models.Ref{
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
			},
			want: "Page-set clause is in: category = open (set by the page)",
		},
		{
			name:  "widget ref falls back to the title",
			field: "ownerUserID",
			ref: models.Ref{
				Kind:   models.RefKindWidget,
				Source: "OwnerUserSelect",
				Field:  "value",
			},
			want: "Owner User (set by the page)",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DescribeNonEditableRef(c.field, c.ref); got != c.want {
				t.Errorf("DescribeNonEditableRef(%q, %+v) = %q, want %q", c.field, c.ref, got, c.want)
			}
		})
	}
}
