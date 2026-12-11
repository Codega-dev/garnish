package conformance

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryWidgetBuilderIsScanned is the completeness gate for the
// conformance walk: every non-test Go file that builds widgets must sit
// under a DefaultConfig root, or be listed in unscannedWidgetBuilders with a
// reason. A new widget-building file outside the roots fails with where it
// goes; a listed file that stopped building (or vanished) fails shrink-only.
func TestEveryWidgetBuilderIsScanned(t *testing.T) {
	// Reads the real tree and writes nothing; no theme, env or cwd.
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	cfg := DefaultConfig(filepath.Join(garnishRoot, "..", "glimmer"), garnishRoot)
	var garnishRoots []string
	for _, r := range cfg.Roots {
		if r.Repo != "garnish" {
			continue
		}
		rel, err := filepath.Rel(garnishRoot, r.Dir)
		if err != nil {
			t.Fatal(err)
		}
		garnishRoots = append(garnishRoots, filepath.ToSlash(rel))
	}
	excludedDirs := map[string]bool{
		".git": true, "testdata": true, "docs": true, "cmd": true,
		"conformance": true, "design-bundle": true, "research_notes": true,
		"reports": true, "web": true,
	}
	skip := func(rel string) bool {
		if rel == "" {
			return false
		}
		base := path.Base(rel)
		if excludedDirs[base] {
			return true
		}
		if strings.Contains(base, ":") {
			return true
		}
		for _, r := range garnishRoots {
			if rel == r || strings.HasPrefix(rel, r+"/") {
				return true
			}
		}
		return false
	}
	found, err := widgetBuilders(garnishRoot, skip)
	if err != nil {
		t.Fatal(err)
	}
	foundSet := map[string]bool{}
	for _, f := range found {
		foundSet[f] = true
		if _, ok := unscannedWidgetBuilders[f]; !ok {
			t.Errorf("%s builds widgets outside every conformance root: add its package to DefaultConfig (garnishAppUIPkgs) or list it with a reason", f)
		}
	}
	for f := range unscannedWidgetBuilders {
		if foundSet[f] {
			continue
		}
		if _, serr := os.Stat(filepath.Join(garnishRoot, filepath.FromSlash(f))); os.IsNotExist(serr) {
			t.Errorf("%s is gone — remove it from unscannedWidgetBuilders", f)
		} else {
			t.Errorf("%s no longer builds widgets — remove it from unscannedWidgetBuilders", f)
		}
	}
}

// TestWidgetBuildersFixtures drives the extracted pure function
// widgetBuilders through a fixture tree: a constructor call is found,
// AddChild alone is found, a composite literal without a constructor is not,
// and _test.go and testdata/ files are never reported.
func TestWidgetBuildersFixtures(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"a/ctor.go": "package a\n\nimport \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func f() {\n\t_ = inputs.NewLabel(\"x\", \"y\")\n}\n",
		"b/row.go": "package b\n\nimport \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"var _ = inputs.Row{}\n",
		"c/add.go": "package c\n\n" +
			"func f(host Host) {\n\thost.AddChild(mk())\n}\n",
		"d/skip_test.go": "package d\n\nimport \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func f() {\n\t_ = inputs.NewLabel(\"x\", \"y\")\n}\n",
		"testdata/e.go": "package e\n\nimport \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func f() {\n\t_ = inputs.NewLabel(\"x\", \"y\")\n}\n",
	}
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := widgetBuilders(dir, func(rel string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	gotSet := map[string]bool{}
	want := map[string]bool{"a/ctor.go": true, "c/add.go": true}
	for _, f := range got {
		gotSet[f] = true
		if !want[f] {
			t.Errorf("widgetBuilders reported %s, want only %v", f, want)
		}
	}
	for f := range want {
		if !gotSet[f] {
			t.Errorf("widgetBuilders missed %s, want %v", f, want)
		}
	}
}
