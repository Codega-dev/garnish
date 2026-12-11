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

// TestRoundTrip_OpenDialogWire covers the "open dialog" action wire end to end:
// a Tree's Activated signal wired to open a dialog page must emit as
// `<sender>.SubscribeActivated(func(_ inputs.RowActivated) { NewX().OpenIn(root) })`
// and parse back into a Wire with OpenDialog set (and no receiver/method).
func TestRoundTrip_OpenDialogWire(t *testing.T) {
	// Register the dialog page as a project widget so the emitter can resolve
	// its constructor expression. Same-package (pages) drops the qualifier.
	sourcetrip.RegisterProjectWidget("TicketDialog", sourcetrip.ProjectWidget{
		Build: func(id string) core.Widget { return core.NewBaseWidget(id) },
		EmitGoCall: func(varName, id, targetPkg string) string {
			if targetPkg == "pages" {
				return varName + " := NewTicketDialog()"
			}
			return varName + " := pages.NewTicketDialog()"
		},
	})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.Wires = []models.Wire{{
		SenderID: "tbl", SenderType: "Tree", SignalName: "Activated",
		OpenDialog: "TicketDialog",
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	// gofmt-stable substrings (avoid asserting exact interior spacing).
	for _, want := range []string{
		"tbl.SubscribeActivated(func(_ inputs.RowActivated)",
		"NewTicketDialog().OpenIn(board)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted open-dialog wire missing %q:\n%s", want, got)
		}
	}
	// The unqualified same-package form must not carry a stray package prefix.
	if strings.Contains(got, "pages.NewTicketDialog()") {
		t.Errorf("same-package dialog ctor should be unqualified:\n%s", got)
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("want 1 wire after round-trip, got %d", len(parsed.Wires))
	}
	w := parsed.Wires[0]
	if w.OpenDialog != "TicketDialog" {
		t.Errorf("OpenDialog = %q, want %q", w.OpenDialog, "TicketDialog")
	}
	if w.SenderID != "tbl" || w.SignalName != "Activated" {
		t.Errorf("sender/signal = %s.%s, want tbl.Activated", w.SenderID, w.SignalName)
	}
	if w.ReceiverID != "" || w.Method != "" {
		t.Errorf("open-dialog wire should carry no receiver/method, got recv=%q method=%q", w.ReceiverID, w.Method)
	}
	if !w.IsOpenDialog() {
		t.Errorf("IsOpenDialog() should be true for a parsed open-dialog wire")
	}
}
