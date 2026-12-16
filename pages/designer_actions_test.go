package pages

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/action"
	gcatalog "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// TestDesigner_FileActionsTakePathArg pins the file actions' optional "path"
// argument: it is declared on file.open, file.saveAs and file.exportGo, and a
// saveAs → open round trip through it works with no environment variable.
func TestDesigner_FileActionsTakePathArg(t *testing.T) {
	// (a) The declarations. The registry reads actions back only through
	// Available, which lists those with a handler, so bind no-op handlers.
	reg := action.New()
	declareDesignerActions(reg)
	ids := map[string]bool{"file.open": true, "file.saveAs": true, "file.exportGo": true}
	for id := range ids {
		if _, err := reg.Handle(nil, id, action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
			return action.Result{}, nil
		}}); err != nil {
			t.Fatalf("handle %s: %v", id, err)
		}
	}
	seen := 0
	for _, a := range reg.Available(core.Widget(nil)) {
		if !ids[a.ID] {
			continue
		}
		seen++
		if len(a.Params) != 1 {
			t.Fatalf("%s declares %d params, want 1", a.ID, len(a.Params))
		}
		p := a.Params[0]
		if p.Name != "path" || p.Type != gcatalog.FieldString || p.Required {
			t.Errorf("%s param = %+v, want optional FieldString \"path\"", a.ID, p)
		}
	}
	if seen != len(ids) {
		t.Fatalf("found %d of the %d file actions", seen, len(ids))
	}

	// (b) The round trip. Saving a .glimmer.go writes the session's custom
	// variants beside it and reopening re-registers them under the temp
	// project's owner, so a later project switch in another test would
	// unregister them process-wide (e.g. the ChatTabsPanel "Planning"
	// variant). Restore the variant registry when the test ends.
	before := catalog.CustomVariants()
	prevVariantsDir := loadedVariantsDir
	t.Cleanup(func() {
		if loadedVariantsDir != prevVariantsDir && loadedVariantsDir != "" {
			catalog.UnregisterOwner(projectOwner(loadedVariantsDir))
		}
		for _, v := range before {
			catalog.RegisterVariant(v)
		}
		loadedVariantsDir = prevVariantsDir
	})
	path := filepath.Join(t.TempDir(), "doc.glimmer.go")
	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("OnDrop should accept Button")
	}
	c.Doc().Root.Children[0].Props["text"] = "PathArg"

	mustRunActionWith(t, s, "file.saveAs", map[string]any{"path": path})
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("expected saved file at %s, got %v", path, err)
	}
	if !strings.Contains(string(saved), `"PathArg"`) {
		t.Fatalf("saved file should reference PathArg text:\n%s", saved)
	}

	s2 := newTestShell(t)
	mustRunActionWith(t, s2, "file.open", map[string]any{"path": path})
	c2 := designerOf(t, s2).ActiveCanvas()
	if c2.Path != path {
		t.Fatalf("active canvas path = %q, want %q", c2.Path, path)
	}
	doc := c2.Doc()
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected one child after reopen, got %d", len(doc.Root.Children))
	}
	if got := doc.Root.Children[0]; got.Type != "Button" || got.Props["text"] != "PathArg" {
		t.Errorf("reopened node mismatch: %+v", got)
	}
}
