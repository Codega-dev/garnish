package pages

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/render"
)

// smallHost parents content under parent and gives it content-sized bounds,
// like wizard dialog content: smaller than any screen.
func smallHost(parent core.Widget) core.Widget {
	content := core.NewBaseWidget("picker-host-content")
	content.SetParent(parent)
	content.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 200})
	return content
}

func TestPickerBoundsPrefersOpenDialogAncestor(t *testing.T) {
	modal := dialogs.NewDialog("picker-host-modal")
	content := smallHost(modal)
	modal.Show(1280, 800)
	defer modal.Close()
	// The host is 320x200 dialog content: the picker must size to the
	// screen the modal was shown with, or its scrim ends mid-screen.
	if w, h := pickerBounds(content); w != 1280 || h != 800 {
		t.Errorf("pickerBounds = %d,%d, want 1280,800 (ancestor screen)", w, h)
	}
}

func TestPickerBoundsFallsBackToHostBounds(t *testing.T) {
	modal := dialogs.NewDialog("picker-host-unshown")
	content := smallHost(modal)
	// Never shown or laid out: no ancestor screen, top without bounds.
	if w, h := pickerBounds(content); w != 320 || h != 200 {
		t.Errorf("pickerBounds = %d,%d, want 320,200 (host fallback)", w, h)
	}
}

func TestPickerBoundsIgnoresClosedDialogAncestor(t *testing.T) {
	modal := dialogs.NewDialog("picker-host-closed")
	content := smallHost(modal)
	modal.Show(1280, 800)
	modal.Close()
	// Give the detached top a known size: the top rule, not the host,
	// decides — but it must never be the stale remembered screen.
	modal.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 500})
	w, h := pickerBounds(content)
	if w == 1280 && h == 800 {
		t.Fatalf("pickerBounds used the closed dialog's stale screen")
	}
	if w != 1000 || h != 500 {
		t.Errorf("pickerBounds = %d,%d, want 1000,500 (top bounds)", w, h)
	}
}

func TestPickerBoundsDefaults(t *testing.T) {
	if w, h := pickerBounds(nil); w != pickerW || h != pickerH {
		t.Errorf("pickerBounds(nil) = %d,%d, want %d,%d", w, h, pickerW, pickerH)
	}
	detached := core.NewBaseWidget("picker-host-detached")
	detached.Layout(render.Rect{X: 0, Y: 0, W: 640, H: 480})
	if w, h := pickerBounds(detached); w != 640 || h != 480 {
		t.Errorf("pickerBounds(detached) = %d,%d, want 640,480", w, h)
	}
}

func TestPickerDirSeedExistingDir(t *testing.T) {
	dir := t.TempDir()
	if got := pickerDirSeed(dir); got != dir {
		t.Errorf("pickerDirSeed(existing) = %q, want %q", got, dir)
	}
}

func TestPickerDirSeedNestedMissing(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "src")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// A not-yet-created project folder two levels deep still opens at
	// the nearest existing ancestor, not at cwd.
	want := sub
	if got := pickerDirSeed(filepath.Join(sub, "new folder", "deeper")); got != want {
		t.Errorf("pickerDirSeed(nested missing) = %q, want %q", got, want)
	}
}

func TestPickerDirSeedFilePath(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "main.go")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := pickerDirSeed(f); got != dir {
		t.Errorf("pickerDirSeed(file) = %q, want %q", got, dir)
	}
}

func TestPickerDirSeedEmptyFallsBack(t *testing.T) {
	if got := pickerDirSeed(""); got != pickerInitialDir("") {
		t.Errorf("pickerDirSeed(\"\") = %q, want fallback %q", got, pickerInitialDir(""))
	}
}
