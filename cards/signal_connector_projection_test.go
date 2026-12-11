package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

var rowSig = catalog.SignalEntry{
	Name: "Activated", ParamType: "RowActivated",
	Fields: []catalog.SignalField{
		{Name: "Key", Type: "string", Cast: "string"},
		{Name: "Label", Type: "string"},
	},
	Record: "Node.Record",
}

// A scalar-taking handler is wireable to a struct-payload signal when the
// payload declares a projectable field of that type — that's what keeps
// handler signatures source-agnostic (ShowBug(id string), never
// ShowBug(RowActivated)). And any literal-params handler is wireable to
// any signal at all: unbound slots hardcode constants, so the payload is
// simply discarded.
func TestSigMethodMatch_FieldProjection(t *testing.T) {
	show := catalog.MethodEntry{Name: "ShowBug", ParamTypes: []string{"string"}}
	if !sigMethodMatch(rowSig, show) {
		t.Error("string handler should match a row signal via the declared Key/Label fields")
	}
	bare := catalog.SignalEntry{Name: "Activated", ParamType: "RowActivated"}
	if !sigMethodMatch(bare, show) {
		t.Error("string handler should match even a field-less struct signal — the slot hardcodes a constant")
	}
	ints := catalog.MethodEntry{Name: "Select", ParamTypes: []string{"int"}}
	if !sigMethodMatch(rowSig, ints) {
		t.Error("int handler should match — the slot hardcodes a constant")
	}
	mixed := catalog.MethodEntry{Name: "Mixed", ParamTypes: []string{"string", "OtherStruct"}}
	if sigMethodMatch(rowSig, mixed) {
		t.Error("struct slot must NOT match — no payload fills it and no editor can hardcode it")
	}
}

// A freshly-picked candidate whose slot no payload fills starts bound to the
// first declared field of its type, so the wire works before the user ever
// opens the arg select.
func TestBuildWireForCandidate_DefaultsToFieldProjection(t *testing.T) {
	sc := NewSignalConnector("c", catalog.New(), models.New())
	cand := targetCandidate{
		recvID: "lbl", recvType: "Label",
		method: catalog.MethodEntry{Name: "SetText", ParamTypes: []string{"string"}},
	}
	w := sc.buildWireForCandidate(rowSig, cand, "tbl", "Tree")
	if w.PassSignalParam {
		t.Fatal("a projected slot is not the legacy whole-payload pass-through")
	}
	if len(w.Args) != 1 {
		t.Fatalf("args = %+v, want one slot", w.Args)
	}
	a := w.Args[0]
	if !a.FromSignal || a.FromSignalField != "Key" || a.Type != "string" {
		t.Errorf("arg = %+v, want FromSignalField=Key Type=string", a)
	}
}

// The arg select's source list: payload fields of the slot's type, then the
// sender dataset's bound columns (string slots only; action columns have no
// field and are skipped). No Record path on the signal — no column sources.
func TestArgSourcesFor_FieldsThenColumns(t *testing.T) {
	doc := models.New()
	doc.Datasets = []models.Dataset{{
		Target: "tbl",
		Columns: []models.ColumnBinding{
			{Field: "component"},
			{Field: ""}, // action column — not a record key
			{Field: "title"},
		},
	}}
	sc := NewSignalConnector("c", catalog.New(), doc)

	var labels []string
	for _, s := range sc.argSourcesFor(rowSig, "tbl", "string") {
		labels = append(labels, s.label)
	}
	want := []string{".Key", ".Label", "[component]", "[title]"}
	if len(labels) != len(want) {
		t.Fatalf("sources = %v, want %v", labels, want)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Fatalf("sources = %v, want %v", labels, want)
		}
	}

	if got := sc.argSourcesFor(rowSig, "tbl", "int"); len(got) != 0 {
		t.Errorf("int slot sources = %v, want none", got)
	}

	noRecord := rowSig
	noRecord.Record = ""
	for _, s := range sc.argSourcesFor(noRecord, "tbl", "string") {
		if s.arg.FromSignalColumn != "" {
			t.Errorf("column source %q offered without a Record path", s.label)
		}
	}
}
