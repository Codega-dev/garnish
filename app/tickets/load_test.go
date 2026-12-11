package tickets

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/views"
)

func loadTestDoc() *views.Doc {
	return &views.Doc{
		Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
		}},
		Records: []views.DocRecord{{
			Target: "root",
			Fields: []views.DocField{{Target: "t", Column: "title"}},
		}},
	}
}

func TestRegisterDescriptors_RegistersValidRejectsInvalid(t *testing.T) {
	rejected := RegisterDescriptors([]KindDoc{
		{Kind: "loadkind", View: "", Doc: loadTestDoc()},
		{Kind: "badkind", View: "", Doc: &views.Doc{}},
		{Kind: "nodoc", View: ""},
	})
	if len(rejected) != 2 {
		t.Fatalf("rejected = %v, want badkind + nodoc", rejected)
	}
	spec, ok := Lookup("loadkind")
	if !ok || spec.Doc == nil {
		t.Fatal(`Lookup("loadkind") missed the registered descriptor`)
	}
	if _, ok := Lookup("badkind"); ok {
		t.Fatal("invalid doc registered — it must fall back to base")
	}
}

// Per-state variants register beside the default doc: valid states resolve,
// the default covers the rest, and malformed variants are rejected without
// taking the kind down with them.
func TestRegisterDescriptors_VariantsByState(t *testing.T) {
	proposed := loadTestDoc()
	accepted := loadTestDoc()
	rejected := RegisterDescriptors([]KindDoc{{
		Kind: "statekind", View: "", Doc: loadTestDoc(),
		States: []views.StateDoc{
			{State: "proposed", Doc: *proposed},
			{State: "accepted", Doc: *accepted},
			{State: "", Doc: *loadTestDoc()},
			{State: "Proposed", Doc: *loadTestDoc()},
			{State: "broken", Doc: views.Doc{}},
		},
	}})
	if len(rejected) != 3 {
		t.Fatalf("rejected = %v, want empty-state + duplicate + broken variants", rejected)
	}
	spec, ok := Lookup("statekind")
	if !ok || spec.Doc == nil {
		t.Fatal(`Lookup("statekind") missed — a bad variant must not sink the kind`)
	}
	if got := SpecDocFor(spec, "proposed"); got == nil {
		t.Error("no doc for the proposed state")
	} else if got == spec.Doc {
		t.Error("proposed resolves to the default doc instead of its variant")
	}
	if got := SpecDocFor(spec, "ACCEPTED"); got == nil {
		t.Error("no doc for ACCEPTED — matching must ignore case")
	}
	if got := SpecDocFor(spec, "rejected"); got != spec.Doc {
		t.Error("unmapped state should fall back to the default doc")
	}
}

func TestNormalizeState(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  map[string]any
		want string
	}{
		{"nil clears", nil, ""},
		{"missing state", map[string]any{"id": "x"}, ""},
		{"nested join", map[string]any{"state": map[string]any{"name": "proposed"}}, "proposed"},
		{"display case", map[string]any{"state": map[string]any{"name": "Proposed"}}, "proposed"},
		{"flat dotted key", map[string]any{"state.name": "accepted"}, "accepted"},
		{"trims", map[string]any{"state": map[string]any{"name": "  covered "}}, "covered"},
		{"non-string", map[string]any{"state": map[string]any{"name": 7}}, ""},
	} {
		if got := NormalizeState(tc.row); got != tc.want {
			t.Errorf("%s: NormalizeState = %q, want %q", tc.name, got, tc.want)
		}
	}
}
