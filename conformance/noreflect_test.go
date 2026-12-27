package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// garnishFixtureRoot writes files into a temp tree shaped like the garnish
// repository and returns the Config DefaultConfig hands the rule: every root
// labels garnish, they share one RepoRoot (the temp tree), and nothing is
// exempted. The rule then walks the repository from RepoRoot rather than from
// the union of the root directories, so the fixture proves both halves of
// that: a root DefaultConfig lists is read, and so is a directory no root
// lists. `listed` names the directories the roots point at.
func garnishFixtureRoot(t *testing.T, files map[string]string, listed ...string) Config {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var roots []Root
	for _, d := range listed {
		roots = append(roots, Root{Dir: filepath.Join(dir, d), RepoRoot: dir, Repo: "garnish", Tier: Consumer})
	}
	return Config{Roots: roots}
}

// TestReflectRuleCoversEveryGarnishDirectory is the scope test: a reflect
// import is a finding in every top-level directory of garnish — including one
// no root lists — whatever the file's import name or build tag. The roots here
// are the ones DefaultConfig lists for garnish (widgets, cards, pages and the
// app/ UI packages); cmd, conformance and scripts are covered by the walk.
func TestReflectRuleCoversEveryGarnishDirectory(t *testing.T) {
	t.Parallel()
	cfg := garnishFixtureRoot(t, map[string]string{
		// A listed root.
		"app/bad.go":     "package app\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"cards/bad.go":   "package cards\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"pages/bad.go":   "package pages\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"widgets/bad.go": "package widgets\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		// A directory no root lists: found by walking the repository.
		"cmd/bad.go":       "package main\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"conformance/x.go": "package conformance\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"scripts/bad.go":   "package scripts\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		// A renamed import: the path is what counts, not the local name.
		"app/renamed.go": "package app\nimport r \"reflect\"\nvar _ = r.TypeOf(0)\n",
		// A blank import: an import implies use, and nothing else compiles.
		"app/blank.go": "package app\nimport _ \"reflect\"\n",
		// A build-tagged file: the walk parses bytes, it never loads a package.
		"app/jsbad.go": "//go:build js\n\npackage app\n\nimport \"reflect\"\n\nvar _ = reflect.TypeOf(0)\n",
		// The message names the means.
		"app/message.go": "package app\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
	}, "app", "cards", "pages", "widgets")

	got := CheckNoRuntimeReflect(cfg)
	byFile := map[string]int{}
	for _, f := range got {
		byFile[filepath.Base(f.File)]++
		if f.Rule != ruleNoReflect || f.Severity != Blocking {
			t.Errorf("%s: finding is %s/%v, want %s/Blocking", f.File, f.Rule, f.Severity, ruleNoReflect)
		}
		if f.Line <= 0 {
			t.Errorf("%s: finding carries no line", f.File)
		}
	}
	want := map[string]int{
		"bad.go":     6, // app, cards, widgets (listed roots) + cmd, conformance, scripts
		"x.go":       1, // conformance
		"renamed.go": 1,
		"blank.go":   1,
		"jsbad.go":   1,
		"message.go": 1,
	}
	for name, n := range want {
		if got := byFile[name]; got != n {
			t.Errorf("%s: want %d findings, got %d", name, n, got)
		}
	}
	for _, f := range got {
		if !strings.Contains(f.Message, "do not import reflect") {
			t.Errorf("%s: message does not say what to do instead: %q", f.File, f.Message)
		}
	}
}

// TestReflectRuleSkipsTestFilesTestdataAndComments is the negative half:
// the shapes the rule must not read — a test file, testdata, a hidden
// directory, and the word in a comment.
func TestReflectRuleSkipsTestFilesTestdataAndComments(t *testing.T) {
	t.Parallel()
	cfg := garnishFixtureRoot(t, map[string]string{
		// A test file is not shipped, so it is not checked.
		"app/ok_test.go": "package app\nimport \"reflect\"\nvar _ = reflect.DeepEqual(1, 1)\n",
		// testdata is data.
		"app/testdata/golden.go": "package testdata\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"testdata/anywhere.go":   "package testdata\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		// A hidden directory is not source.
		".git/hooks/x.go": "package hooks\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		// The word in a comment carries no import.
		"app/comment.go": "package app\n\n// gridEqual avoids reflect.DeepEqual on purpose.\nvar x = 1\n",
	}, "app", "widgets")

	if got := CheckNoRuntimeReflect(cfg); len(got) != 0 {
		t.Errorf("want no findings, got %+v", got)
	}
}

// TestReflectRuleSkipsReviewMutants pins the mutant skip the shared walk
// applies: `*_mut.go` and `*_mut_<op>.go` are temporary defect carriers for
// live adjudication, so a reflect import in one is not reported.
func TestReflectRuleSkipsReviewMutants(t *testing.T) {
	t.Parallel()
	cfg := garnishFixtureRoot(t, map[string]string{
		"app/chip_mut.go":           "package app\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"app/chip_mut_swap.go":      "package app\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		"cards/panel_mut_delete.go": "package cards\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
		// A mutant-shaped name that is not a file the walk skips is still read.
		"app/mutant.go": "package app\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
	}, "app", "cards", "widgets")

	got := CheckNoRuntimeReflect(cfg)
	for _, f := range got {
		base := filepath.Base(f.File)
		if base == "chip_mut.go" || base == "chip_mut_swap.go" || base == "panel_mut_delete.go" {
			t.Errorf("%s: a review mutant must not be reported", base)
		}
	}
	if n := len(findingsIn(got, "mutant.go")); n != 1 {
		t.Errorf("mutant.go is an ordinary file: want 1 finding, got %d", n)
	}
}

// TestNoRuntimeReflectHasNoExemption pins the decision on the record: the rule
// takes no exemption, so an entry naming one of its files changes nothing.
func TestNoRuntimeReflectHasNoExemption(t *testing.T) {
	t.Parallel()
	cfg := garnishFixtureRoot(t, map[string]string{
		"app/bad.go": "package app\nimport \"reflect\"\nvar _ = reflect.TypeOf(0)\n",
	}, "app")
	if len(defaultExemptions()[ruleNoReflect]) != 0 {
		t.Errorf("%s carries exemptions in defaultExemptions: %v", ruleNoReflect, defaultExemptions()[ruleNoReflect])
	}
	if n := RuleBacklog(ruleNoReflect); n != 0 {
		t.Errorf("%s has a backlog of %d entries; it must have none", ruleNoReflect, n)
	}

	exempted := cfg
	exempted.Exemptions = map[string][]string{ruleNoReflect: {"app/bad.go"}}
	if got := byRule(CheckNoRuntimeReflect(exempted), ruleNoReflect); len(got) != 1 {
		t.Errorf("an exemption entry must not excuse the rule, got %d findings: %+v", len(got), got)
	}
}

// TestNoRuntimeReflectOnTheRealRepository is the gate: garnish today carries no
// reflect import outside a test file, so the whole-tree walk reports nothing.
func TestNoRuntimeReflectOnTheRealRepository(t *testing.T) {
	t.Parallel()
	root := browserModuleRoot(t)
	cfg := Config{Roots: []Root{{Dir: root, RepoRoot: root, Repo: "garnish", Tier: Consumer}}}
	if got := CheckNoRuntimeReflect(cfg); len(got) != 0 {
		for _, f := range got {
			t.Errorf("%s:%d: %s", f.File, f.Line, f.Message)
		}
		t.Fatalf("%d reflect findings in the real repository", len(got))
	}
}
