package pages

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// derivedCategories are the server's workflowStates category values in
// display order, the same list as the checkbox options in
// configure_data_derived_row.glimmer.go.
var derivedCategories = []string{"open", "in_progress", "done", "dropped"}

// isEditableDerivedCategory reports whether ref is the one editable shape:
// an ungated category = value clause under _in with no Source or Field
// operand, at least one predicate, every predicate gating nothing and
// matching category to a known category value, and no repeated value.
func isEditableDerivedCategory(ref models.Ref) bool {
	if ref.Kind != models.RefKindDerived {
		return false
	}
	if ref.Op != models.OpIn {
		return false
	}
	if ref.Source != "" || ref.Field != "" {
		return false
	}
	if len(ref.Derived) < 1 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range ref.Derived {
		if p.Gate != "" || p.Field != "category" {
			return false
		}
		known := false
		for _, c := range derivedCategories {
			if p.Value == c {
				known = true
				break
			}
		}
		if !known {
			return false
		}
		if seen[p.Value] {
			return false
		}
		seen[p.Value] = true
	}
	return true
}

// derivedRemovedNote is shown when the person unchecked every box of an
// existing clause.
const derivedRemovedNote = "No state filter: this clause is removed, so every state lists"

// derivedEmptyNote is shown on the restore row when the dataset has no clause.
const derivedEmptyNote = "No state filter: every state lists"

// configureDataDerivedRow is one editable Derived category clause: a caption
// plus a horizontal category checkbox plus a note shown while nothing is
// checked. The row edits exactly one shape (see isEditableDerivedCategory);
// anything else stays read-only.
//
// **invariant:** the checked boxes and the predicates last sent to onChange
// always agree, one category predicate per checked box in derivedCategories
// order.
type configureDataDerivedRow struct {
	*core.BaseWidget
	key       string
	base      models.Ref
	emptyNote string
	label     *inputs.Label
	cb        *inputs.Checkbox
	note      *inputs.Label
	onChange  func(key string, ref models.Ref, keep bool)
}

// buildDerivedRow declares the row card for prefix+"-dc-"+key, resolving its
// declared children and seeding the caption, the checked boxes and the note.
func buildDerivedRow(prefix, key string, base models.Ref, checked []string, emptyNote string, onChange func(string, models.Ref, bool)) *configureDataDerivedRow {
	r := &configureDataDerivedRow{BaseWidget: core.NewBaseWidget(prefix + "-dc-" + key), key: key, base: base, emptyNote: emptyNote}
	r.Build()
	r.label = core.FindByID(r, r.ID()+"-label").(*inputs.Label)
	r.cb = core.FindByID(r, r.ID()+"-cats").(*inputs.Checkbox)
	r.note = core.FindByID(r, r.ID()+"-note").(*inputs.Label)
	r.label.SetText(readOnlyFilterTitle(key) + " is in category")
	r.cb.Selected = map[int]bool{}
	for i, c := range derivedCategories {
		for _, v := range checked {
			if v == c {
				r.cb.Selected[i] = true
				break
			}
		}
	}
	r.note.SetText(emptyNote)
	r.note.SetVisible(len(r.checked()) == 0)
	r.onChange = onChange
	return r
}

// newDerivedCategoryRow builds the editor for an existing Derived clause,
// seeded from the clause's predicate values; the empty note explains that
// unchecking everything removes the clause.
func newDerivedCategoryRow(prefix, key string, ref models.Ref, onChange func(string, models.Ref, bool)) *configureDataDerivedRow {
	checked := make([]string, 0, len(ref.Derived))
	for _, p := range ref.Derived {
		checked = append(checked, p.Value)
	}
	return buildDerivedRow(prefix, key, ref, checked, derivedRemovedNote, onChange)
}

// newEmptyDerivedCategoryRow builds the restore row offered when the dataset
// has no clause: nothing checked, the empty note visible, and a fresh _in
// clause dropped on empty as its base.
func newEmptyDerivedCategoryRow(prefix, key string, onChange func(string, models.Ref, bool)) *configureDataDerivedRow {
	base := models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, OnEmpty: models.EmptyDropClause}
	return buildDerivedRow(prefix, key, base, nil, derivedEmptyNote, onChange)
}

// checked returns the checked categories in derivedCategories order.
func (r *configureDataDerivedRow) checked() []string {
	out := []string{}
	for i, c := range derivedCategories {
		if r.cb.Selected[i] {
			out = append(out, c)
		}
	}
	return out
}

// toggle is the programmatic twin of a click. It flips the box at idx and
// forwards through the normal change path.
func (r *configureDataDerivedRow) toggle(idx int) {
	if idx < 0 || idx >= len(derivedCategories) {
		return
	}
	if r.cb.Selected[idx] {
		delete(r.cb.Selected, idx)
	} else {
		r.cb.Selected[idx] = true
	}
	r.cb.Repaint()
	r.apply()
}

// apply rebuilds the clause from the checked boxes, updates the note, and
// reports the result to onChange.
func (r *configureDataDerivedRow) apply() {
	preds := []models.StatePredicate{}
	for _, c := range r.checked() {
		preds = append(preds, models.StatePredicate{Field: "category", Value: c})
	}
	ref := r.base
	ref.Derived = preds
	r.note.SetText(r.emptyNote)
	r.note.SetVisible(len(preds) == 0)
	if r.onChange != nil {
		r.onChange(r.key, ref, len(preds) > 0)
	}
}
