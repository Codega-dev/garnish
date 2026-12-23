package themestate

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestUndoRedo covers discrete edits: each EditTokens is its own step, undo
// walks back, redo replays, and a fresh edit clears the redo branch.
func TestUndoRedo(t *testing.T) {
	t.Cleanup(func() { render.SetUIScale(1.0); Init() })
	render.SetUIScale(1.0)
	Init()

	orig := Logical().Primary
	a := color.RGBA{R: 0x11, A: 0xff}
	b := color.RGBA{R: 0x22, A: 0xff}
	EditTokens(func(tk *theme.Tokens) { tk.Primary = a })
	EditTokens(func(tk *theme.Tokens) { tk.Primary = b })

	if ok, err := Undo(); err != nil || !ok || Logical().Primary != a {
		t.Fatalf("undo 1: ok=%v err=%v Primary=%v want %v", ok, err, Logical().Primary, a)
	}
	if ok, err := Undo(); err != nil || !ok || Logical().Primary != orig {
		t.Fatalf("undo 2: ok=%v err=%v Primary=%v want orig %v", ok, err, Logical().Primary, orig)
	}
	if ok, err := Undo(); err != nil || ok {
		t.Fatalf("undo past start: ok=%v err=%v, want false, nil", ok, err)
	}
	if ok, err := Redo(); err != nil || !ok || Logical().Primary != a {
		t.Fatalf("redo 1: ok=%v err=%v Primary=%v want %v", ok, err, Logical().Primary, a)
	}
	// A new edit after undo invalidates redo.
	EditTokens(func(tk *theme.Tokens) { tk.Primary = b })
	if ok, err := Redo(); err != nil || ok {
		t.Fatalf("redo after a fresh edit: ok=%v err=%v, want false, nil", ok, err)
	}
}

// TestCoalesce verifies same-key edits in one burst collapse into a single undo
// step, while discrete edits don't.
func TestCoalesce(t *testing.T) {
	t.Cleanup(func() { render.SetUIScale(1.0); Init() })
	render.SetUIScale(1.0)
	Init()

	orig := Logical().SpacingBase
	EditTokensCoalesced("dim:SpacingBase", func(tk *theme.Tokens) { tk.SpacingBase = orig + 5 })
	EditTokensCoalesced("dim:SpacingBase", func(tk *theme.Tokens) { tk.SpacingBase = orig + 9 })
	if Logical().SpacingBase != orig+9 {
		t.Fatalf("coalesced value: got %d want %d", Logical().SpacingBase, orig+9)
	}
	if ok, err := Undo(); err != nil || !ok || Logical().SpacingBase != orig {
		t.Fatalf("one undo should revert the whole burst: ok=%v err=%v got %d want %d", ok, err, Logical().SpacingBase, orig)
	}
	if ok, err := Undo(); err != nil || ok {
		t.Fatalf("burst should have been a single step: ok=%v err=%v", ok, err)
	}
}

// TestPersistence verifies that, with a store path set, an edit is written to
// disk and reloaded by a fresh Init — and that the full Tokens value survives a
// JSON round-trip (no field type breaks marshalling).
func TestPersistence(t *testing.T) {
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})

	mu.Lock()
	storePath = filepath.Join(t.TempDir(), "theme.json")
	mu.Unlock()
	render.SetUIScale(1.0)
	Init()

	sentinel := color.RGBA{R: 9, G: 8, B: 7, A: 0xff}
	EditTokens(func(tk *theme.Tokens) { tk.Primary = sentinel })

	if _, err := os.Stat(storePath); err != nil {
		t.Fatalf("edit was not written to %s: %v", storePath, err)
	}

	// A fresh Init must reload the saved edit instead of the built-in default.
	Init()
	if got := Logical().Primary; got != sentinel {
		t.Fatalf("reloaded Primary=%v want persisted %v", got, sentinel)
	}
}

// TestKeyedEditDefersToSave verifies the save-on-blur model: a keyed
// (per-keystroke) edit applies live but does NOT write to disk until Save() is
// called (what a NumberInput's blur triggers).
func TestKeyedEditDefersToSave(t *testing.T) {
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})

	mu.Lock()
	storePath = filepath.Join(t.TempDir(), "theme.json")
	mu.Unlock()
	render.SetUIScale(1.0)
	Init()

	EditTokensCoalesced("dim:SpacingBase", func(tk *theme.Tokens) { tk.SpacingBase = 99 })
	if _, err := os.Stat(storePath); err == nil {
		t.Fatal("keyed edit wrote to disk before blur; want deferred until Save()")
	}

	Save()
	if _, err := os.Stat(storePath); err != nil {
		t.Fatalf("Save() did not write the file: %v", err)
	}
	Init()
	if got := Logical().SpacingBase; got != 99 {
		t.Fatalf("reloaded SpacingBase=%d want 99", got)
	}
}

// TestEditSurvivesScaleChange is the regression guard for the bug this package
// exists to prevent: a runtime token edit (Theme-page color pick) must not be
// discarded when the UI scale later changes, and a scale change must rescale
// geometry without reverting edits.
func TestEditSurvivesScaleChange(t *testing.T) {
	t.Cleanup(func() { render.SetUIScale(1.0); Init() })

	Init()
	spacing1 := theme.Active().Tokens.SpacingBase
	if spacing1 == 0 {
		t.Fatal("expected non-zero SpacingBase after Init")
	}

	sentinel := color.RGBA{R: 1, G: 2, B: 3, A: 0xff}
	EditTokens(func(tk *theme.Tokens) { tk.Primary = sentinel })
	if got := theme.Active().Tokens.Primary; got != sentinel {
		t.Fatalf("edit not applied: Primary=%v want %v", got, sentinel)
	}

	// Scale up: the color edit must persist, geometry must double.
	SetUIScale(2.0)
	if got := theme.Active().Tokens.Primary; got != sentinel {
		t.Errorf("color edit lost after scale change: Primary=%v want %v", got, sentinel)
	}
	if got := theme.Active().Tokens.SpacingBase; got != spacing1*2 {
		t.Errorf("geometry did not scale: SpacingBase=%d want %d", got, spacing1*2)
	}

	// Scale back: edit still present, geometry restored.
	SetUIScale(1.0)
	if got := theme.Active().Tokens.Primary; got != sentinel {
		t.Errorf("color edit lost after scale reset: Primary=%v want %v", got, sentinel)
	}
	if got := theme.Active().Tokens.SpacingBase; got != spacing1 {
		t.Errorf("geometry not restored: SpacingBase=%d want %d", got, spacing1)
	}
}

// TestEditorChromePersistsAndUndoes covers the editor chrome that EditorStyles
// holds: an edit reaches theme.Active().Editor, is written beside the Tokens and
// reloaded by the next Init, and undoes like a Tokens edit. A file written before
// the chrome existed still loads.
func TestEditorChromePersistsAndUndoes(t *testing.T) {
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})
	mu.Lock()
	storePath = filepath.Join(t.TempDir(), "theme.json")
	mu.Unlock()
	render.SetUIScale(1.0)
	Init()

	strike := color.RGBA{R: 200, G: 10, B: 30, A: 0xff}
	bg := color.RGBA{R: 1, G: 2, B: 3, A: 0xff}
	EditEditorChrome("", func(c *EditorChrome) { c.StrikethroughText = strike; c.CodeBackground = bg })
	EditEditorChrome("", func(c *EditorChrome) { c.CodeBlockPadding = 20; c.CodeBlockRadius = 9 })

	ed := theme.Active().Editor
	if ed.StrikethroughText != strike || ed.CodeBackground != bg {
		t.Fatalf("active theme did not get the chrome colours: %+v", ed)
	}
	if ed.BlockSpacing.CodeBlockPadding != 20 || ed.BlockSpacing.CodeBlockRadius != 9 {
		t.Fatalf("active theme did not get the code-block geometry: %+v", ed.BlockSpacing)
	}

	Init() // a restart
	if got := LogicalEditorChrome(); got.StrikethroughText != strike || got.CodeBlockPadding != 20 {
		t.Fatalf("chrome not reloaded: %+v", got)
	}
	if theme.Active().Editor.CodeBackground != bg {
		t.Fatal("reloaded chrome not applied to the active theme")
	}

	Init()
	EditEditorChrome("", func(c *EditorChrome) { c.CodeBorder = bg })
	if ok, err := Undo(); err != nil || !ok || LogicalEditorChrome().CodeBorder.A != 0 {
		t.Fatalf("undo did not revert the chrome edit: ok=%v err=%v %+v", ok, err, LogicalEditorChrome())
	}

	// A file from before EditorChrome existed: bare Tokens JSON.
	old := Logical()
	data, _ := json.Marshal(old)
	if err := os.WriteFile(storePath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	Init()
	if Logical().Primary != old.Primary || LogicalEditorChrome().CodeBlockPadding == 0 {
		t.Fatalf("old-format file did not load with default chrome: %+v", LogicalEditorChrome())
	}
}
