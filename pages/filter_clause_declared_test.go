package pages

import (
	"reflect"
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// TestFilterClauseRowShowsOneDeclaredOperand: every operand editor and field
// control is declared once in Build; each state shows only the ones it needs,
// and toRef reads the shown ones.
func TestFilterClauseRowShowsOneDeclaredOperand(t *testing.T) {
	refable := []refableWidget{{ID: "w1", Fields: []string{"value"}}}
	row := newFilterClauseRow("c", "name", models.Ref{Kind: models.RefKindConstant, Source: "x"},
		[]string{"name", "age"}, refable, nil, nil, nil)

	check := func(row *filterClauseRow, host string, want ...string) {
		t.Helper()
		var got []string
		for _, c := range core.FindByID(row, host).Children() {
			if c.Base().IsVisible() {
				got = append(got, c.ID())
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("visible children of %s = %v, want %v", host, got, want)
		}
		counts := map[string]int{}
		var walk func(core.Widget)
		walk = func(w core.Widget) {
			counts[w.ID()]++
			for _, c := range w.Children() {
				walk(c)
			}
		}
		walk(row)
		for _, id := range []string{"c-wid", "c-emptycap", "c-empty", "c-const", "c-valedit", "c-field", "c-fieldhint"} {
			if counts[id] != 1 {
				t.Errorf("id %s appears %d times, want once", id, counts[id])
			}
		}
	}
	checkRef := func(want models.Ref) {
		t.Helper()
		key, got, ok := row.toRef()
		if !ok || key != "name" || !reflect.DeepEqual(got, want) {
			t.Errorf("toRef = %q %+v (ok=%v), want name %+v", key, got, ok, want)
		}
	}

	check(row, "c-operand", "c-valedit")
	check(row, "c-fieldhost", "c-field")
	checkRef(models.Ref{Kind: models.RefKindConstant, Source: "x", Op: models.OpEq})

	row.kindCombo.Selected = row.kindIndex(models.RefKindWidget)
	row.onSourceKindChanged()
	check(row, "c-operand", "c-wid", "c-emptycap", "c-empty")
	check(row, "c-fieldhost", "c-field")
	row.widgetCombo.Selected = 0
	checkRef(models.Ref{Kind: models.RefKindWidget, Source: "w1", Field: "value", Op: models.OpEq, OnEmpty: models.EmptyDropClause})

	row.kindCombo.Selected = row.kindIndex(models.RefKindContext)
	row.onSourceKindChanged()
	check(row, "c-operand", "c-const")
	check(row, "c-fieldhost", "c-field")
	row.constIn.SetText("user")
	checkRef(models.Ref{Kind: models.RefKindContext, Source: "user", Field: "value", Op: models.OpEq})

	empty := newFilterClauseRow("c", "", models.Ref{}, nil, nil, nil, nil, nil)
	check(empty, "c-fieldhost", "c-fieldhint")
}

// TestFilterClauseRowSeedingDoesNotFire: seeding a declared editor is not a
// user edit, so only a source switch and a later edit report.
func TestFilterClauseRowSeedingDoesNotFire(t *testing.T) {
	for _, kind := range []models.RefKind{models.RefKindConstant, models.RefKindContext} {
		fired := 0
		row := newFilterClauseRow("c", "name", models.Ref{Kind: kind, Source: "user"},
			[]string{"name"}, nil, nil, func() { fired++ }, nil)
		if fired != 0 {
			t.Fatalf("kind %d: construction fired onChange %d times, want 0", kind, fired)
		}
		row.kindCombo.Selected = row.kindIndex(models.RefKindWidget)
		row.onSourceKindChanged()
		row.kindCombo.Selected = row.kindIndex(kind)
		row.onSourceKindChanged()
		if fired != 2 {
			t.Errorf("kind %d: two source switches fired onChange %d times, want 2", kind, fired)
		}
		if kind == models.RefKindConstant {
			row.valueEd.SetValue("team")
		} else {
			row.constIn.SetText("team")
		}
		if fired != 3 {
			t.Errorf("kind %d: an edit brought the total to %d, want 3", kind, fired)
		}
	}
}
