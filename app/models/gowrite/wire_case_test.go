package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
)

// A cased wire scopes a handler to one case of a multiplexed signal — here a
// Tree's RowAction, which fires for every action-column button with Col saying
// which. The emit must guard on the discriminant and hand the handler the
// case payload (v.Row), so a per-column button handler shares the RowActivated
// signature with the other row-level signals; and the guarded shape must parse
// back into the same Wire, or the column scoping silently vanishes on the
// next open.
func TestRoundTrip_CasedMethodWire(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "RowAction",
		ReceiverID: "tbl", ReceiverType: "Tree", Method: "DeleteRow",
		Args: []models.Arg{{FromSignal: true}},
		Case: "3",
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"tbl.SubscribeRowAction(func(v inputs.RowActionEvent)",
		"if v.Col != 3",
		"tbl.DeleteRow(v.Row)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted cased wire missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("want 1 wire after round-trip, got %d", len(parsed.Wires))
	}
	w := parsed.Wires[0]
	if w.Case != "3" {
		t.Errorf("Case = %q after round-trip, want %q", w.Case, "3")
	}
	if w.SignalName != "RowAction" || w.Method != "DeleteRow" || w.ReceiverID != "tbl" {
		t.Errorf("wire = %+v, want tbl.RowAction -> tbl.DeleteRow", w)
	}
	if len(w.Args) != 1 || !w.Args[0].FromSignal {
		t.Errorf("args = %+v, want one FromSignal slot (the v.Row projection)", w.Args)
	}
}

// A cased open-dialog wire needs the payload named (the guard reads it) even
// though the dialog call discards it — `func(_ ...)` would not compile.
func TestRoundTrip_CasedOpenDialogWire(t *testing.T) {
	sourcetrip.RegisterProjectWidget("AssignDialog", sourcetrip.ProjectWidget{
		Build: func(id string) core.Widget { return core.NewBaseWidget(id) },
		EmitGoCall: func(varName, id, targetPkg string) string {
			if targetPkg == "pages" {
				return varName + " := NewAssignDialog()"
			}
			return varName + " := pages.NewAssignDialog()"
		},
	})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "RowAction",
		OpenDialog: "AssignDialog", Case: "2",
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"tbl.SubscribeRowAction(func(v inputs.RowActionEvent)",
		"if v.Col != 2",
		"NewAssignDialog().OpenIn(board)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted cased dialog wire missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("want 1 wire after round-trip, got %d", len(parsed.Wires))
	}
	w := parsed.Wires[0]
	if w.Case != "2" || w.OpenDialog != "AssignDialog" {
		t.Errorf("wire = %+v, want Case=2 OpenDialog=AssignDialog", w)
	}
}

// A Case on a signal whose catalog entry declares no SignalCase must emit no
// guard — the guard would read a payload field the catalog never promised.
// RowClicked is such a signal: single-payload, no multiplexing.
func TestEmit_CaseOnUncasedSignalIsIgnored(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "RowClicked",
		ReceiverID: "tbl", ReceiverType: "Tree", Method: "DeleteRow",
		Args: []models.Arg{{FromSignal: true}},
		Case: "3", // bogus — RowClicked declares no case
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if strings.Contains(got, "if v.") {
		t.Errorf("uncased signal emitted a guard:\n%s", got)
	}
	if !strings.Contains(got, "tbl.SubscribeRowClicked(func(v inputs.RowActivated) { tbl.DeleteRow(v) })") {
		t.Errorf("uncased wire lost its plain shape:\n%s", got)
	}
}
