//go:build shots

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestDragGhostShotPaintsAGhost renders the drag-ghost entry with and without
// its overlay and requires the PNGs to differ: the ghost must paint on top
// of the plain columns shot.
func TestDragGhostShotPaintsAGhost(t *testing.T) {
	theme.SetTheme(themes.Light())
	var ghost *shot
	for _, s := range shotTable() {
		if s.name == "garnish-configure-data-drag-ghost" {
			c := s
			ghost = &c
			break
		}
	}
	if ghost == nil {
		t.Fatal("shot garnish-configure-data-drag-ghost not in table")
	}
	if ghost.overlay == nil {
		t.Fatal("drag-ghost shot has no overlay")
	}
	withDir := t.TempDir()
	withoutDir := t.TempDir()
	if err := renderOne(withDir, *ghost); err != nil {
		t.Fatal(err)
	}
	plain := *ghost
	plain.overlay = nil
	if err := renderOne(withoutDir, plain); err != nil {
		t.Fatal(err)
	}
	withRaw, err := os.ReadFile(filepath.Join(withDir, ghost.dir, ghost.name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	withoutRaw, err := os.ReadFile(filepath.Join(withoutDir, plain.dir, plain.name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(withRaw, withoutRaw) {
		t.Fatal("overlay painted nothing: with-overlay PNG equals plain PNG")
	}
}

// TestDarkShotRendersOnTheDarkThemeAndRestores renders the plain board
// shot and the dark board shot and requires the PNGs to differ: the dark
// shot must render on the dark theme. It also requires the dark render to
// restore the theme that was active before it.
func TestDarkShotRendersOnTheDarkThemeAndRestores(t *testing.T) {
	theme.SetTheme(themes.Light())
	var plain, dark *shot
	for _, s := range shotTable() {
		switch s.name {
		case "garnish-board":
			c := s
			plain = &c
		case "garnish-board-dark":
			c := s
			dark = &c
		}
	}
	if plain == nil {
		t.Fatal("shot garnish-board not in table")
	}
	if dark == nil {
		t.Fatal("shot garnish-board-dark not in table")
	}
	if !dark.dark {
		t.Fatal("garnish-board-dark does not set dark: true")
	}
	plainDir := t.TempDir()
	darkDir := t.TempDir()
	if err := renderOne(plainDir, *plain); err != nil {
		t.Fatal(err)
	}
	before := theme.Active()
	if err := renderOne(darkDir, *dark); err != nil {
		t.Fatal(err)
	}
	if theme.Active() != before {
		t.Fatal("dark render did not restore the previously active theme")
	}
	plainRaw, err := os.ReadFile(filepath.Join(plainDir, plain.dir, plain.name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	darkRaw, err := os.ReadFile(filepath.Join(darkDir, dark.dir, dark.name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(plainRaw, darkRaw) {
		t.Fatal("dark shot painted nothing: dark PNG equals plain PNG")
	}
}

// TestFileDialogShotHasPlacesAndFilters requires the file-dialog shot's
// dialog to carry its sidebar and filter chrome: three places and two
// filters.
func TestFileDialogShotHasPlacesAndFilters(t *testing.T) {
	d, ok := buildFileDialog().(*files.OpenFileDialog)
	if !ok {
		t.Fatal("buildFileDialog did not return an *files.OpenFileDialog")
	}
	if len(d.Places) != 3 {
		t.Fatalf("places = %d, want 3", len(d.Places))
	}
	if len(d.Filters) != 2 {
		t.Fatalf("filters = %d, want 2", len(d.Filters))
	}
}
