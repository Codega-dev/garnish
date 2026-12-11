package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
)

// A projection wire threads one scalar out of a struct payload instead of the
// whole value, so the handler stays source-agnostic (SetText(string), not
// SetText(RowActivated)). The emit must apply the catalog-declared cast (Key
// is a data.Key, reaching string through string(...)), and the projected
// shape must parse back into the same Arg or the projection silently widens
// to the whole payload on the next open.
func TestRoundTrip_FieldProjectionWire(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "lbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "Activated",
		SignalParamType: "RowActivated",
		ReceiverID:      "lbl", ReceiverType: "Label", Method: "SetText",
		Args: []models.Arg{{Type: "string", FromSignal: true, FromSignalField: "Key"}},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "tbl.SubscribeActivated(func(v inputs.RowActivated) { lbl.SetText(string(v.Key)) })") {
		t.Errorf("field projection emit wrong:\n%s", got)
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("want 1 wire after round-trip, got %d", len(parsed.Wires))
	}
	a := parsed.Wires[0].Args
	if len(a) != 1 || !a[0].FromSignal || a[0].FromSignalField != "Key" {
		t.Errorf("args = %+v, want one FromSignalField=Key slot", a)
	}
}

// A field declared without a cast (Label is already a string) must emit the
// bare selector and still round-trip.
func TestRoundTrip_FieldProjectionWithoutCast(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "lbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "RowClicked",
		SignalParamType: "RowActivated",
		ReceiverID:      "lbl", ReceiverType: "Label", Method: "SetText",
		Args: []models.Arg{{Type: "string", FromSignal: true, FromSignalField: "Label"}},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "lbl.SetText(v.Label)") {
		t.Errorf("uncast field projection emit wrong:\n%s", got)
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 || len(parsed.Wires[0].Args) != 1 {
		t.Fatalf("wires = %+v, want 1 wire with 1 arg", parsed.Wires)
	}
	if a := parsed.Wires[0].Args[0]; !a.FromSignal || a.FromSignalField != "Label" {
		t.Errorf("arg = %+v, want FromSignalField=Label", a)
	}
}

// A column projection reads one bound column out of the payload's row record,
// through the record path the catalog declares (Node.Record for a Tree) and
// asserted to the slot's type. Both the path and the assert must survive the
// round trip via the stored column name + Type — neither is in the wire.
func TestRoundTrip_ColumnProjectionWire(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "lbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "Activated",
		SignalParamType: "RowActivated",
		ReceiverID:      "lbl", ReceiverType: "Label", Method: "SetText",
		Args: []models.Arg{{Type: "string", FromSignal: true, FromSignalColumn: "component"}},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, `lbl.SetText(v.Node.Record["component"].(string))`) {
		t.Errorf("column projection emit wrong:\n%s", got)
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 || len(parsed.Wires[0].Args) != 1 {
		t.Fatalf("wires = %+v, want 1 wire with 1 arg", parsed.Wires)
	}
	a := parsed.Wires[0].Args[0]
	if !a.FromSignal || a.FromSignalColumn != "component" || a.Type != "string" {
		t.Errorf("arg = %+v, want FromSignalColumn=component Type=string", a)
	}
}

// A nullary page method wired to a slice-payload signal (a Checkbox's
// Changed carrying []int) must emit a compilable closure — `func(_ []int)`
// — and parse back. The qualifier used to treat the composite type as a
// bare name and prefix it (`inputs.[]int`), which broke every designer
// save on pages with a wired multi-select.
func TestRoundTrip_SlicePayloadNullaryWire(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Checkbox", ID: "box1"})
	doc.Wires = []models.Wire{{
		SenderID: "box1", SenderType: "Checkbox", SignalName: "Changed",
		SignalParamType: "[]int",
		ReceiverID:      "page", ReceiverType: "Page", Method: "OnToggle",
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "box1.SubscribeChanged(func(_ []int) { page.OnToggle() })") {
		t.Errorf("slice-payload emit wrong:\n%s", got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("want 1 wire after round-trip, got %d", len(parsed.Wires))
	}
	w := parsed.Wires[0]
	if w.SenderID != "box1" || w.SignalName != "Changed" || w.Method != "OnToggle" {
		t.Errorf("wire identity wrong: %+v", w)
	}
}

// The qualifier sees through slice and pointer structure: only the
// element name decides, so primitives stay bare and named elements
// qualify in place.
func TestQualifyGoType_SeesThroughComposites(t *testing.T) {
	for _, tc := range []struct {
		in, qualif, want string
		wantNeed         bool
	}{
		{"int", "", "", false},
		{"[]int", "", "", false},
		{"inputs.RowActivated", "", "", false},
		{"[]inputs.Row", "", "", false},
		{"TreeNode", "inputs", "inputs.TreeNode", true},
		{"[]TreeNode", "inputs", "[]inputs.TreeNode", true},
		{"*TreeNode", "inputs", "*inputs.TreeNode", true},
	} {
		if got := signalTypeNeedsQualifier(tc.in); got != tc.wantNeed {
			t.Errorf("signalTypeNeedsQualifier(%q) = %v, want %v", tc.in, got, tc.wantNeed)
		}
		if tc.wantNeed {
			if got := qualifyGoType(tc.in, tc.qualif); got != tc.want {
				t.Errorf("qualifyGoType(%q) = %q, want %q", tc.in, got, tc.want)
			}
		}
	}
}
