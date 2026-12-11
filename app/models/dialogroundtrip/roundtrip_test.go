// Package dialogroundtrip holds the dialog-root save/reopen round-trip test in
// its own directory so it links only the codegen packages (catalog, models,
// goread, gowrite) — not the project-widget/canvas graph that gowrite's own
// test package pulls in. That keeps this test runnable even while unrelated
// widget packages are mid-refactor.
package dialogroundtrip_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
)

// TestDialogRootRoundTrip exercises save → reopen → re-save for a dialog-
// authoring page (a document whose root is a Dialog). It verifies:
//   - the scaffolded sibling .go embeds *dialogs.Dialog (not *core.BaseWidget)
//     and constructs via dialogs.NewDialog;
//   - reopening detects the Dialog base (the stand-in carries it) and parses
//     the root's own props (Title) against the Dialog slot;
//   - a second save is byte-stable (emit→parse→emit converges).
func TestDialogRootRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "edit_dialog.glimmer.go")

	reg := catalog.New()
	doc := models.NewDialog()
	if doc.Root.Type != "Dialog" {
		t.Fatalf("NewDialog root type = %q, want Dialog", doc.Root.Type)
	}

	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("save: %v", err)
	}

	// The receiver struct must embed the Dialog base so the page IS a dialog.
	sibling, err := os.ReadFile(strings.TrimSuffix(path, ".glimmer.go") + ".go")
	if err != nil {
		t.Fatalf("read sibling: %v", err)
	}
	sib := string(sibling)
	if !strings.Contains(sib, "*dialogs.Dialog") {
		t.Errorf("sibling struct must embed *dialogs.Dialog, got:\n%s", sib)
	}
	if !strings.Contains(sib, "dialogs.NewDialog(") {
		t.Errorf("sibling constructor must call dialogs.NewDialog, got:\n%s", sib)
	}

	// Reopen: the Dialog base is detected from the sibling and the root's
	// Title round-trips through the Dialog slot.
	parsed, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := catalog.RootBaseKey(reg.Get(parsed.Root.Type)); got != "*dialogs.Dialog" {
		t.Errorf("reopened root base = %q, want *dialogs.Dialog", got)
	}
	if got, _ := parsed.Root.Props["Title"].(string); got != "Dialog" {
		t.Errorf("reopened root Title = %q, want %q", got, "Dialog")
	}

	// Re-save and confirm the emitted .glimmer.go is byte-stable.
	src1, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read first emit: %v", err)
	}
	if err := gowrite.Save(path, parsed, reg); err != nil {
		t.Fatalf("re-save: %v", err)
	}
	src2, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read second emit: %v", err)
	}
	if string(src1) != string(src2) {
		t.Errorf("emit not stable across round-trip:\n--- first ---\n%s\n--- second ---\n%s", src1, src2)
	}
}
