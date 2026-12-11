package tickets

import (
	"os"
	"path/filepath"
	"testing"
)

// fileloadTestSource is a minimal valid view Go source: a root container
// with one label. Table empty (no Bindings const) means push-only.
const fileloadTestSource = `package views

//go:build ignore

func (b *Bugs) Build() {}
`

func writeGoViewFile(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func flattenKinds(plugins []PluginViews) []KindDoc {
	var out []KindDoc
	for _, p := range plugins {
		out = append(out, p.Kinds...)
	}
	return out
}

func TestLoadDirs_RegistersGoSources(t *testing.T) {
	plugin := t.TempDir()
	writeGoViewFile(t, plugin, "bugs.glimmer.go", fileloadTestSource)
	writeGoViewFile(t, plugin, "notes.glimmer.go", fileloadTestSource)
	writeGoViewFile(t, plugin, "empty.glimmer.go", "")
	if err := os.WriteFile(filepath.Join(plugin, "readme.txt"), []byte("ignored"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugin, "legacy.glimmer"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	plugins, rejected := LoadDirs(map[string]string{"plug": plugin})
	if len(rejected) != 1 {
		t.Fatalf("rejected = %v, want only the empty Go file", rejected)
	}
	kinds := flattenKinds(plugins)
	if len(kinds) != 2 {
		t.Fatalf("kinds = %+v, want bugs + notes (legacy JSON ignored)", kinds)
	}
	byKind := map[string]KindDoc{}
	for _, k := range kinds {
		byKind[k.Kind] = k
	}
	for _, k := range kinds {
		if k.Source == "" {
			t.Errorf("kind %q carries no Go source", k.Kind)
		}
		if k.Doc != nil {
			t.Errorf("kind %q carries a doc — the loader stores sources, parsing happens downstream", k.Kind)
		}
	}
}

func TestLoadDirs_MissingDirRejected(t *testing.T) {
	plugins, rejected := LoadDirs(map[string]string{"plug": filepath.Join(t.TempDir(), "absent")})
	if len(flattenKinds(plugins)) != 0 {
		t.Fatalf("plugins = %+v, want none", plugins)
	}
	if len(rejected) != 1 {
		t.Fatalf("rejected = %v, want the unreadable dir", rejected)
	}
}

func TestLoadDirs_CardsAndPagesSubdirs(t *testing.T) {
	plugin := t.TempDir()
	writeGoViewFile(t, plugin, "bugs.glimmer.go", fileloadTestSource)
	if err := os.Mkdir(filepath.Join(plugin, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(plugin, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeGoViewFile(t, filepath.Join(plugin, "cards"), "row.glimmer.go", fileloadTestSource)
	writeGoViewFile(t, filepath.Join(plugin, "pages"), "detail.glimmer.go", fileloadTestSource)

	plugins, rejected := LoadDirs(map[string]string{"plug": plugin})
	if len(rejected) != 0 {
		t.Fatalf("rejected = %v, want none", rejected)
	}
	kinds := flattenKinds(plugins)
	if len(kinds) != 3 {
		t.Fatalf("kinds = %+v, want bugs + row + detail", kinds)
	}
}

func TestLoadDirs_PagesWinOverLegacyRoot(t *testing.T) {
	plugin := t.TempDir()
	writeGoViewFile(t, plugin, "bugs.glimmer.go", fileloadTestSource)
	if err := os.Mkdir(filepath.Join(plugin, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	const override = "package views\n\n//go:build ignore\n\nfunc (b *Bugs) Build() {}\n"
	writeGoViewFile(t, filepath.Join(plugin, "pages"), "bugs.glimmer.go", override)

	plugins, _ := LoadDirs(map[string]string{"plug": plugin})
	kinds := flattenKinds(plugins)
	if len(kinds) != 1 {
		t.Fatalf("kinds = %+v, want one merged bugs kind", kinds)
	}
	if kinds[0].Source != override {
		t.Errorf("pages/ did not win over the legacy root")
	}
}

func TestViewFileKind_GoSourceOnly(t *testing.T) {
	if k, ok := ViewFileKind("status.glimmer.go"); !ok || k != "status" {
		t.Errorf("glimmer.go kind = %q %v", k, ok)
	}
	if _, ok := ViewFileKind("status.glimmer"); ok {
		t.Error("legacy glimmer accepted as view")
	}
	if _, ok := ViewFileKind("status.glimmer.json"); ok {
		t.Error("legacy glimmer.json accepted as view")
	}
	if _, ok := ViewFileKind("notes.md"); ok {
		t.Error("notes.md accepted as view")
	}
}
