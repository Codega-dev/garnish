package pagecheck

import (
	"testing"

	"example.com/garnish/conformance"
)

// TestFilesEditorDoesNotClipAtDefaultSize is the regression for bug 3c2cb131:
// the files-editor format toolbar squeezed its seventeen controls into a
// 1000 px row so a toolbar button escaped its parent. The toolbar row now
// scrolls horizontally, so no child may escape at the default 1000x700 size.
func TestFilesEditorDoesNotClipAtDefaultSize(t *testing.T) {
	findings, err := CheckGlimmerFile("../../pages/files_editor.glimmer.go", DefaultPageW, DefaultPageH)
	if err != nil {
		t.Fatalf("CheckGlimmerFile: %v", err)
	}
	for _, f := range findings {
		if f.Rule == conformance.RuleClipping {
			t.Errorf("clipping finding on files_editor at %dx%d: %s", DefaultPageW, DefaultPageH, f.Message)
		}
	}
}
