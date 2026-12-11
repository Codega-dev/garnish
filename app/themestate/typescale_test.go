package themestate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// builtDefaultBase reads the built default base size from the built tokens
// (not a literal), the value the migration moves old-default files to.
func builtDefaultBase(t *testing.T) int {
	t.Helper()
	prev := render.UIScale()
	render.SetUIScale(1.0)
	t.Cleanup(func() { render.SetUIScale(prev) })
	return themes.Build(themes.LightTokens()).Tokens.BaseFontSize
}

func TestLoadMovesOldDefaultBase(t *testing.T) {
	want := builtDefaultBase(t)
	path := filepath.Join(t.TempDir(), "theme.json")
	data, _ := json.Marshal(map[string]int{"BaseFontSize": 16})
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})

	mu.Lock()
	storePath = path
	mu.Unlock()
	Init()

	if got := Logical().BaseFontSize; got != want {
		t.Fatalf("old-default file loaded at base %d, want built default %d", got, want)
	}

	// One coalesced edit (and its Save) so the file is rewritten with the
	// migrated base and the TypeScale marker.
	orig := Logical().SpacingBase
	EditTokensCoalesced("dim:SpacingBase", func(tk *theme.Tokens) { tk.SpacingBase = orig + 1 })
	Save()

	var p persisted
	d, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("file not written after save: %v", err)
	}
	if err := json.Unmarshal(d, &p); err != nil {
		t.Fatal(err)
	}
	if p.TypeScale != currentTypeScale || p.BaseFontSize != want {
		t.Fatalf("saved file has TypeScale %d BaseFontSize %d, want %d %d", p.TypeScale, p.BaseFontSize, currentTypeScale, want)
	}
}

func TestLoadKeepsAChosenBase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})

	mu.Lock()
	storePath = path
	mu.Unlock()

	// A chosen base other than 16, written before the type scale moved: kept.
	data, _ := json.Marshal(map[string]int{"BaseFontSize": 20})
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	Init()
	if got := Logical().BaseFontSize; got != 20 {
		t.Fatalf("chosen base 20 not kept, got %d", got)
	}

	// Base 16 already recorded at the current type scale: a choice, kept.
	data, _ = json.Marshal(map[string]any{"BaseFontSize": 16, "TypeScale": 1})
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	Init()
	if got := Logical().BaseFontSize; got != 16 {
		t.Fatalf("base 16 at TypeScale 1 not kept, got %d", got)
	}
}

func TestNoFileUsesTheDefault(t *testing.T) {
	want := builtDefaultBase(t)
	path := filepath.Join(t.TempDir(), "missing", "theme.json")
	t.Cleanup(func() {
		mu.Lock()
		storePath = ""
		mu.Unlock()
		render.SetUIScale(1.0)
		Init()
	})

	mu.Lock()
	storePath = path
	mu.Unlock()
	Init()

	if got := Logical().BaseFontSize; got != want {
		t.Fatalf("no-file base %d, want built default %d", got, want)
	}
}
