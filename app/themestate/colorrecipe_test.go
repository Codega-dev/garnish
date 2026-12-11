package themestate

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// oldWarning is the light Warning default before colour recipe 1.
var oldWarning = color.RGBA{R: 0x98, G: 0x6a, B: 0x00, A: 0xff}

// statusFields names one status role's four tokens.
type statusFields struct {
	name                     string
	accent, on, cont, onCont func(*theme.Tokens) *color.RGBA
}

func statusFieldList() []statusFields {
	return []statusFields{
		{"Error", func(t *theme.Tokens) *color.RGBA { return &t.Error }, func(t *theme.Tokens) *color.RGBA { return &t.OnError },
			func(t *theme.Tokens) *color.RGBA { return &t.ErrorContainer }, func(t *theme.Tokens) *color.RGBA { return &t.OnErrorContainer }},
		{"Warning", func(t *theme.Tokens) *color.RGBA { return &t.Warning }, func(t *theme.Tokens) *color.RGBA { return &t.OnWarning },
			func(t *theme.Tokens) *color.RGBA { return &t.WarningContainer }, func(t *theme.Tokens) *color.RGBA { return &t.OnWarningContainer }},
		{"Success", func(t *theme.Tokens) *color.RGBA { return &t.Success }, func(t *theme.Tokens) *color.RGBA { return &t.OnSuccess },
			func(t *theme.Tokens) *color.RGBA { return &t.SuccessContainer }, func(t *theme.Tokens) *color.RGBA { return &t.OnSuccessContainer }},
		{"Info", func(t *theme.Tokens) *color.RGBA { return &t.Info }, func(t *theme.Tokens) *color.RGBA { return &t.OnInfo },
			func(t *theme.Tokens) *color.RGBA { return &t.InfoContainer }, func(t *theme.Tokens) *color.RGBA { return &t.OnInfoContainer }},
	}
}

// builtLight is the built light default at scale 1 — what Init captures.
func builtLight(t *testing.T) theme.Tokens {
	t.Helper()
	prev := render.UIScale()
	render.SetUIScale(1.0)
	t.Cleanup(func() { render.SetUIScale(prev) })
	return themes.Build(themes.LightTokens()).Tokens
}

// oldRecipeFile returns tokens as the old recipe saved them: the built light
// default with the old light Warning, and every status container,
// on-container and on-colour derived by the old formulas (12% over the
// ground, 35% toward OnSurface, white below luma 0.5 else #1a1a1a).
func oldRecipeFile(base theme.Tokens) theme.Tokens {
	old := base
	old.Warning = oldWarning
	for _, f := range statusFieldList() {
		accent := *f.accent(&old)
		*f.cont(&old) = render.MixRGB(old.SurfaceDim, accent, 0.12)
		*f.onCont(&old) = render.MixRGB(accent, old.OnSurface, 0.35)
		if render.Luma(accent) < 0.5 {
			*f.on(&old) = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		} else {
			*f.on(&old) = color.RGBA{R: 0x1a, G: 0x1a, B: 0x1a, A: 0xff}
		}
	}
	return old
}

// writeStore writes v as the theme file at a t.TempDir() path, points the
// store at it and runs Init; the store is cleared again when the test ends.
func writeStore(t *testing.T, v any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "theme.json")
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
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
	render.SetUIScale(1.0)
	Init()
	return path
}

// oldPersisted is the on-disk shape before ColorRecipe existed.
type oldPersisted struct {
	theme.Tokens
	EditorChrome EditorChrome
	TypeScale    int
}

func TestOldDerivedStatusMigrates(t *testing.T) {
	base := builtLight(t)
	old := oldRecipeFile(base)
	path := writeStore(t, oldPersisted{Tokens: old, TypeScale: currentTypeScale})

	// What the new rules build for the file's seeds: the new light Warning,
	// the derived tones left to glimmer.
	seeds := old
	seeds.Warning = base.Warning
	for _, f := range statusFieldList() {
		*f.on(&seeds), *f.cont(&seeds), *f.onCont(&seeds) = color.RGBA{}, color.RGBA{}, color.RGBA{}
	}
	want := themes.Build(seeds).Tokens

	got := Logical()
	if got.Warning != base.Warning {
		t.Errorf("light Warning = %v, want the new default %v", got.Warning, base.Warning)
	}
	for _, f := range statusFieldList() {
		for _, c := range []struct {
			field string
			get   func(*theme.Tokens) *color.RGBA
		}{{"On" + f.name, f.on}, {f.name + "Container", f.cont}, {"On" + f.name + "Container", f.onCont}} {
			if g, w := *c.get(&got), *c.get(&want); g != w {
				t.Errorf("%s = %v, want the new built %v (old %v)", c.field, g, w, *c.get(&old))
			}
		}
		if g, o := *f.cont(&got), *f.cont(&old); g == o {
			t.Errorf("%sContainer stayed at the old recipe's %v", f.name, o)
		}
	}

	// One edit writes the migrated values with the recipe marker.
	EditTokens(func(tk *theme.Tokens) { tk.Primary = color.RGBA{R: 1, G: 2, B: 3, A: 0xff} })
	d, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var p persisted
	if err := json.Unmarshal(d, &p); err != nil {
		t.Fatal(err)
	}
	if p.ColorRecipe != 1 {
		t.Errorf("saved ColorRecipe = %d, want 1", p.ColorRecipe)
	}
	if p.WarningContainer != want.WarningContainer || p.Warning != base.Warning {
		t.Errorf("saved Warning %v / WarningContainer %v, want the migrated %v / %v",
			p.Warning, p.WarningContainer, base.Warning, want.WarningContainer)
	}
}

func TestChosenStatusKept(t *testing.T) {
	base := builtLight(t)

	// A hand-picked container the old recipe would not derive is the user's.
	old := oldRecipeFile(base)
	chosen := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}
	old.WarningContainer = chosen
	writeStore(t, oldPersisted{Tokens: old, TypeScale: currentTypeScale})
	got := Logical()
	if got.WarningContainer != chosen {
		t.Errorf("chosen WarningContainer = %v, want it kept as %v", got.WarningContainer, chosen)
	}
	if got.ErrorContainer == old.ErrorContainer {
		t.Errorf("old-derived ErrorContainer %v was not migrated beside the kept one", old.ErrorContainer)
	}

	// A file already at ColorRecipe 1 is never migrated.
	old = oldRecipeFile(base)
	writeStore(t, persisted{Tokens: old, TypeScale: currentTypeScale, ColorRecipe: 1})
	got = Logical()
	for _, f := range statusFieldList() {
		for _, get := range []func(*theme.Tokens) *color.RGBA{f.accent, f.on, f.cont, f.onCont} {
			if g, o := *get(&got), *get(&old); g != o {
				t.Errorf("%s: a ColorRecipe 1 file moved %v to %v", f.name, o, g)
			}
		}
	}
}

func TestPaletteMissingTakesDefault(t *testing.T) {
	base := builtLight(t)
	raw, err := json.Marshal(oldPersisted{Tokens: oldRecipeFile(base), TypeScale: currentTypeScale})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "Categorical")
	writeStore(t, m)
	if got, want := Logical().Categorical, theme.DefaultCategorical(false); got != want {
		t.Errorf("Categorical = %v, want the default palette %v", got, want)
	}
}

func TestNearRGBAIsPerChannel(t *testing.T) {
	a := color.RGBA{R: 10, G: 0, B: 255, A: 0xff}
	if !nearRGBA(a, color.RGBA{R: 11, G: 1, B: 254, A: 0xff}) {
		t.Error("±1 per channel should match")
	}
	if nearRGBA(a, color.RGBA{R: 12, G: 0, B: 255, A: 0xff}) {
		t.Error("a 2-step channel should not match")
	}
	if nearRGBA(color.RGBA{A: 0xff}, color.RGBA{R: 0xff, A: 0xff}) {
		t.Error("0 and 255 must not wrap into a match")
	}
}
