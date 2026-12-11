package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
)

// TestInspector_OpaqueNodeShowsReadOnlyCallee pins that an opaque node
// (a same-package constructor the catalog does not know) offers the callee and
// call text as its only rows and no fields to edit.
func TestInspector_OpaqueNodeShowsReadOnlyCallee(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: sourcetrip.OpaqueType, ID: "strip", Props: map[string]interface{}{
		sourcetrip.OpaqueCalleeKey: "newAttachmentStrip",
		sourcetrip.OpaqueCallKey:   `newAttachmentStrip("strip", 4)`,
	}})
	rows := in.fieldsRows()
	if len(rows) != 2 || rows[0].Label != "Callee" || rows[1].Label != "Call" {
		t.Fatalf("fieldsRows = %+v, want Callee and Call rows", rows)
	}
	if n := len(in.featuresRows()) + len(in.styleRows()) + len(in.descendantsRows()); n != 0 {
		t.Errorf("opaque node offers %d feature/style/descendant rows, want none", n)
	}
}
