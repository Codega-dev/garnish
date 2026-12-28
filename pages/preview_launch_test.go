package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
)

// The page that the preview reads is taken away when nothing reads it any more: once the
// preview's window has closed, and when it did not start.
func TestPreviewTidiesUp(t *testing.T) {
	bin, tmp, seen := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "seen")
	t.Setenv("PATH", bin)
	t.Setenv("TMPDIR", tmp)
	d := newTestDesigner(t)
	d.OpenCanvasTab("")
	notes := map[notify.Kind]string{}
	reg := action.New()
	d.RegisterCommands(reg, func(n notify.Note) { notes[n.Kind] = n.Text })
	preview := func() {
		clear(notes)
		if _, err := reg.Run(t.Context(), core.Widget(d), "view.preview", action.EmptyArgs()); err != nil {
			t.Fatal(err)
		}
	}
	left := func() int {
		dirs, _ := filepath.Glob(filepath.Join(tmp, "garnish-preview-*"))
		return len(dirs)
	}

	preview()
	if !strings.Contains(notes[notify.Error], "Preview failed") || left() != 0 {
		t.Errorf("without the program: %v, and %d folders are left", notes, left())
	}

	// It keeps what it was given, and ends.
	script := "#!/bin/sh\n/bin/cp \"$1\" '" + seen + ".part' && /bin/mv '" + seen + ".part' '" + seen + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "garnish-preview"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	preview()
	if notes[notify.Error] != "" {
		t.Fatal(notes)
	}
	testwait.Until(t, 10*time.Second, "the preview's folder to go", func() bool { return left() == 0 })
	if page, err := os.ReadFile(seen); err != nil || !strings.Contains(string(page), "package") {
		t.Errorf("the preview read %q, %v", page, err)
	}
}
