package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// enumMeta is a fieldMeta hook for a field with a known value set: the shape
// ConfigureData.fieldFilterMeta produces for an enum or a foreign key.
func enumMeta(opts map[string][]inputs.ComboOption) func(string) (inputs.FilterKind, []inputs.ComboOption) {
	return func(field string) (inputs.FilterKind, []inputs.ComboOption) {
		if o, ok := opts[field]; ok && len(o) > 0 {
			return inputs.FilterKindEnum, o
		}
		return inputs.FilterKindText, nil
	}
}

// textMeta is the fieldMeta hook for plain free-text fields.
func textMeta(string) (inputs.FilterKind, []inputs.ComboOption) {
	return inputs.FilterKindText, nil
}

// TestFilterClause_ValuePickerForFieldWithOptions: a Constant clause whose field
// has a constrained value set (a schema enum or a foreign-key relation) renders
// the shared editor's ComboBox value-picker seeded from the stored value, and
// toRef stores the MACHINE value (an id / enum string), not the label — the same
// value semantics the column funnel uses.
func TestFilterClause_ValuePickerForFieldWithOptions(t *testing.T) {
	opts := []inputs.ComboOption{{Value: "t-bug", Label: "Bug"}, {Value: "t-feat", Label: "Feature"}}
	meta := enumMeta(map[string][]inputs.ComboOption{"templateId": opts})
	ref := models.Ref{Kind: models.RefKindConstant, Source: "t-bug", Op: models.OpEq}
	row := newFilterClauseRow("c", "templateId", ref, []string{"templateId", "title"}, nil, meta,
		func() {}, func(*filterClauseRow) {})

	if row.valueEd == nil {
		t.Fatal("Constant clause should build the shared filter editor")
	}
	if !row.valueEd.HasValuePicker() {
		t.Error("field with options should pick its value, not take free text")
	}
	// Stored value is the machine id; the seed is reflected.
	if _, gotRef, ok := row.toRef(); !ok || gotRef.Source != "t-bug" {
		t.Errorf("toRef source = %q (ok=%v), want machine value t-bug", gotRef.Source, ok)
	}
	// Pick the other option → stores its id, not its "Feature" label.
	row.valueEd.SetValue("t-feat")
	if _, gotRef, _ := row.toRef(); gotRef.Source != "t-feat" {
		t.Errorf("after selecting Feature, source = %q, want t-feat", gotRef.Source)
	}
}

// TestFilterClause_FreeTextFallback: a field with no constrained value set keeps
// a plain text box (also the overflowed/errored-relation path, which resolves to
// nil options → free text).
func TestFilterClause_FreeTextFallback(t *testing.T) {
	ref := models.Ref{Kind: models.RefKindConstant, Source: "abc", Op: models.OpEq}
	row := newFilterClauseRow("c", "title", ref, []string{"title"}, nil, textMeta,
		func() {}, func(*filterClauseRow) {})

	if row.valueEd == nil {
		t.Fatal("Constant clause should build the shared filter editor")
	}
	if row.valueEd.HasValuePicker() {
		t.Error("free-text field should not render a value picker")
	}
	if _, gotRef, _ := row.toRef(); gotRef.Source != "abc" {
		t.Errorf("free-text value = %q, want abc", gotRef.Source)
	}
}

// TestFilterClause_SeedKeepsUnlistedValue: a stored value absent from the warmed
// options (an overflowed relation, or a hand-edited id) is preserved and
// selected rather than silently dropped.
func TestFilterClause_SeedKeepsUnlistedValue(t *testing.T) {
	meta := enumMeta(map[string][]inputs.ComboOption{
		"templateId": {{Value: "t-feat", Label: "Feature"}},
	})
	ref := models.Ref{Kind: models.RefKindConstant, Source: "t-bug", Op: models.OpEq} // absent from opts
	row := newFilterClauseRow("c", "templateId", ref, []string{"templateId"}, nil, meta,
		func() {}, func(*filterClauseRow) {})

	if row.valueEd == nil || !row.valueEd.HasValuePicker() {
		t.Fatal("should render a value picker")
	}
	if _, gotRef, _ := row.toRef(); gotRef.Source != "t-bug" {
		t.Errorf("unlisted seed dropped: source = %q, want t-bug preserved", gotRef.Source)
	}
}

// TestFilterClause_UpgradesToPickerWhenSchemaArrives is the regression for the
// "still a blank Value box" report: the schema loads asynchronously, so a clause
// built before it arrives shows a text box; once the panel re-resolves the
// operand (what drainValueOptions does on schema load), the field's value set is
// known and the operand upgrades to the value picker — preserving the value.
func TestFilterClause_UpgradesToPickerWhenSchemaArrives(t *testing.T) {
	loaded := false // flips when the async schema "arrives"
	meta := func(field string) (inputs.FilterKind, []inputs.ComboOption) {
		if loaded && field == "templateId" {
			return inputs.FilterKindEnum, []inputs.ComboOption{{Value: "t-bug", Label: "Bug"}}
		}
		return inputs.FilterKindText, nil
	}
	ref := models.Ref{Kind: models.RefKindConstant, Source: "t-bug", Op: models.OpEq}
	row := newFilterClauseRow("c", "templateId", ref, []string{"templateId"}, nil, meta,
		func() {}, func(*filterClauseRow) {})

	if row.valueEd.HasValuePicker() {
		t.Fatal("before schema load the clause should show a text box")
	}

	// Schema arrives; the panel re-resolves the operand.
	loaded = true
	row.rebuildOperand(row.constRef())

	if !row.valueEd.HasValuePicker() {
		t.Fatal("after schema load the clause should upgrade to a value picker")
	}
	if _, gotRef, _ := row.toRef(); gotRef.Source != "t-bug" {
		t.Errorf("value not preserved across the upgrade: %q, want t-bug", gotRef.Source)
	}
}

// TestFilterClause_ContextStaysText: a Context clause's operand is a context key
// name, not a field value, so it keeps the text box even when the field has a
// value set.
func TestFilterClause_ContextStaysText(t *testing.T) {
	meta := enumMeta(map[string][]inputs.ComboOption{
		"templateId": {{Value: "t-bug", Label: "Bug"}},
	})
	ref := models.Ref{Kind: models.RefKindContext, Source: "currentTemplate", Field: "value"}
	row := newFilterClauseRow("c", "templateId", ref, []string{"templateId"}, nil, meta,
		func() {}, func(*filterClauseRow) {})

	if row.constIn == nil || row.valueEd != nil {
		t.Error("Context operand should be a text key box, not the value editor")
	}
}

// ─── the shared operator vocabulary ──────────────────────────────────────────

// A clause offers the operators the column's own funnel would offer for that
// kind — not a fixed five — so authoring a filter at design time and picking one
// at runtime can't disagree. A number compares, text searches, and neither is
// offered the other's operators.
func TestFilterClause_OperatorsFollowTheColumnKind(t *testing.T) {
	kinds := map[string]inputs.FilterKind{
		"amount":     inputs.FilterKindNumber,
		"title":      inputs.FilterKindText,
		"templateId": inputs.FilterKindEnum,
	}
	meta := func(field string) (inputs.FilterKind, []inputs.ComboOption) {
		if k, ok := kinds[field]; ok {
			if k == inputs.FilterKindEnum {
				return k, []inputs.ComboOption{{Value: "t-bug", Label: "Bug"}}
			}
			return k, nil
		}
		return inputs.FilterKindText, nil
	}
	for field, kind := range kinds {
		row := newFilterClauseRow("c", field, models.Ref{}, []string{field}, nil, meta,
			func() {}, func(*filterClauseRow) {})
		want := clauseOps(kind)
		if len(row.ops) != len(want) {
			t.Fatalf("%s: ops = %v, want %v", field, row.ops, want)
		}
		for i := range want {
			if row.ops[i] != want[i] {
				t.Errorf("%s: op[%d] = %d, want %d", field, i, row.ops[i], want[i])
			}
		}
	}
}

// Every operator a clause offers round-trips through the persisted model: the
// offered set is exactly the operators queryOp can express, so a user can never
// pick one that silently degrades to "equals" on save.
func TestClauseOps_EveryOfferedOperatorPersists(t *testing.T) {
	for _, kind := range []inputs.FilterKind{inputs.FilterKindText, inputs.FilterKindNumber, inputs.FilterKindEnum} {
		ops := clauseOps(kind)
		if len(ops) == 0 {
			t.Fatalf("kind %d offers no operators", kind)
		}
		for _, op := range ops {
			q, ok := queryOp(op)
			if !ok {
				t.Errorf("kind %d offers operator %d, which has no query form", kind, op)
				continue
			}
			if got := widgetOp(q); got != op {
				t.Errorf("operator %d round-tripped to %d via %q", op, got, q)
			}
		}
	}
}

// A stored not-equals clause survives the trip through the editor: it is offered
// on every column kind, so it reads back as "not equals" rather than degrading
// to "equals" the way an unmapped operator would.
func TestFilterClause_NotEqualsRoundTrips(t *testing.T) {
	ref := models.Ref{Kind: models.RefKindConstant, Source: "draft", Op: models.OpNeq}
	row := newFilterClauseRow("c", "state", ref, []string{"state"}, nil, textMeta,
		func() {}, func(*filterClauseRow) {})

	if got := row.valueEd.Filter().Op; got != inputs.FilterNotEquals {
		t.Errorf("editor op = %d, want not-equals", got)
	}
	_, gotRef, ok := row.toRef()
	if !ok || gotRef.Op != models.OpNeq || gotRef.Source != "draft" {
		t.Errorf("toRef = %+v (ok=%v), want _neq draft", gotRef, ok)
	}
}

// The operator lives with the operand for a Constant clause and in the row's own
// picker otherwise, so switching the value source has to carry it across — a
// clause built as "not equals a fixed value" stays "not equals" when it becomes
// "not equals a control's value".
func TestFilterClause_OperatorSurvivesASourceSwitch(t *testing.T) {
	ref := models.Ref{Kind: models.RefKindConstant, Source: "draft", Op: models.OpNeq}
	row := newFilterClauseRow("c", "state", ref, []string{"state"},
		[]refableWidget{{ID: "search", Fields: []string{"Text"}}}, textMeta,
		func() {}, func(*filterClauseRow) {})

	row.kindCombo.Selected = 1 // a control's value
	row.onSourceKindChanged()

	if row.valueEd != nil {
		t.Error("a Widget clause should not keep the Constant value editor")
	}
	if !row.opCombo.Base().IsVisible() {
		t.Error("a Widget clause should show the row's own operator picker")
	}
	if got := row.currentOp(); got != models.OpNeq {
		t.Errorf("operator after the switch = %q, want _neq", got)
	}
}
