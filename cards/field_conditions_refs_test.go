package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// refsTestFC returns a fieldConditions over an empty in-memory store whose
// schema resolves to schema for every field (nil schema func when schema is
// the nil interface and wantNilFunc).
func refsTestFC(schema predicate.Schema, nilFunc bool) *fieldConditions {
	fc := &fieldConditions{
		prefix: "t",
		get:    func(string) []catalog.Conditional { return nil },
		set:    func(string, []catalog.Conditional) {},
	}
	if !nilFunc {
		fc.schema = func(string) predicate.Schema { return schema }
	}
	return fc
}

// TestFieldConditionsAddHiddenWithoutRefs pins the no-dead-controls rule for
// condition pickers: a field whose schema offers no refs shows no ⊕, because
// the editor's field picker could never populate. A schema with refs offers
// it, and a nil schema still offers it — the Condition free-types the ref.
func TestFieldConditionsAddHiddenWithoutRefs(t *testing.T) {
	useLightTheme()

	if got := refsTestFC(predicate.SliceSchema(nil), false).addButton("t-add", "Icon", data.Key("k"), ""); got != nil {
		t.Error("an empty schema must hide the add button")
	}
	withRefs := refsTestFC(predicate.SliceSchema([]predicate.Field{{Ref: "ram.value", Kind: predicate.KindNumber}}), false)
	if got := withRefs.addButton("t-add", "Icon", data.Key("k"), ""); got == nil {
		t.Error("a schema with refs must offer the add button")
	}
	if got := refsTestFC(nil, true).addButton("t-add", "Icon", data.Key("k"), ""); got == nil {
		t.Error("a nil schema free-types the ref, so the add button stays")
	}
}

// TestFieldConditionsEmptySchemaHint pins the editor's empty-schema body: a
// label saying what is missing, not an unfillable Condition.
func TestFieldConditionsEmptySchemaHint(t *testing.T) {
	useLightTheme()

	l, ok := noRefsHint("t-hint").(*inputs.Label)
	if !ok {
		t.Fatal("the empty-schema hint must be a label")
	}
	if l.Text == "" {
		t.Error("the empty-schema hint must read")
	}
}
