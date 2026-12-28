package docpage

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestEditorCloseDialogDeclaredBeforeOpen finds the editor-close dialog
// under a freshly built Page, before confirmCloseEditorTab has opened it.
func TestEditorCloseDialogDeclaredBeforeOpen(t *testing.T) {
	p := New()
	if core.FindByID(p, "editor-close-confirm") == nil {
		t.Fatal("editor-close-confirm not found before any dialog is opened")
	}
	if _, ok := core.FindByID(p, "editor-close-confirm").(*dialogs.Dialog); !ok {
		t.Error("editor-close-confirm is not a *dialogs.Dialog")
	}
	for _, id := range []string{"editor-close-confirm-body", "editor-close-cancel", "editor-close-discard", "editor-close-save"} {
		if core.FindByID(p, id) == nil {
			t.Errorf("%s not found under Page", id)
		}
	}
	if _, ok := core.FindByID(p, "editor-close-save").(*inputs.Button); !ok {
		t.Error("editor-close-save is not an *inputs.Button")
	}
}
