package conformance

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// writePkgDocTree materializes name -> source files under a temp root and
// returns the root.
func writePkgDocTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, src := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMissingPackageDocs_PassAndFail(t *testing.T) {
	t.Parallel()
	root := writePkgDocTree(t, map[string]string{
		"ok/doc.go":        "// Package ok states its promise.\n//\n// **invariant:** always.\npackage ok\n",
		"ok/widget.go":     "package ok\n",
		"nodoc/widget.go":  "package nodoc\n",
		"badline/doc.go":   "// Package badline has no keyword.\npackage badline\n",
		"badline/other.go": "package badline\n",
	})
	got, err := missingPackageDocs(root, pkgDocSkip)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"badline", "nodoc"}
	sort.Strings(got)
	if !equalStrings(got, want) {
		t.Errorf("missingPackageDocs = %v, want %v", got, want)
	}
}

func TestMissingPackageDocs_SkipsNonPackages(t *testing.T) {
	t.Parallel()
	root := writePkgDocTree(t, map[string]string{
		// A _test.go-only directory is not a package.
		"onlytests/widget_test.go": "package onlytests\n",
		// testdata holds fixtures, not a package.
		"testdata/widget.go": "package testdata\n",
		// Binaries are held by step 3's gate, not step 1's.
		"cmd/x/main.go": "package main\n\nfunc main() {}\n",
		// Generated and vendored trees are not garnish packages.
		"docs/widget.go":           "package docs\n",
		"web/widget.go":            "package web\n",
		"reports/widget.go":        "package reports\n",
		"research_notes/widget.go": "package researchnotes\n",
	})
	got, err := missingPackageDocs(root, pkgDocSkip)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("non-package directories must not be examined, got %v", got)
	}
}

func TestMissingPackageDocs_EscapePhrasePasses(t *testing.T) {
	t.Parallel()
	root := writePkgDocTree(t, map[string]string{
		"none/doc.go": "// Package none is pure data.\n//\n// **invariant:** none — see individual exported symbols.\npackage none\n",
	})
	got, err := missingPackageDocs(root, pkgDocSkip)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("the escape phrase satisfies the gate, got %v", got)
	}
}

// TestStalePkgDocEntriesIsShrinkOnly pins both directions of the backlog
// discipline: an unlisted failure and a stale listing are both reported.
func TestStalePkgDocEntriesIsShrinkOnly(t *testing.T) {
	t.Parallel()
	missing := []string{"a", "b"}
	backlog := map[string]string{
		"a":    "pre-existing: no doc.go yet; write the invariant and delete the entry",
		"gone": "pre-existing: no doc.go yet; write the invariant and delete the entry",
	}
	if stale := stalePkgDocEntries(missing, backlog); !equalStrings(stale, []string{"gone"}) {
		t.Errorf("stale = %v, want [gone]", stale)
	}
	if stale := stalePkgDocEntries(missing, map[string]string{"a": "x", "b": "x"}); len(stale) != 0 {
		t.Errorf("a backlog that matches the failures exactly is not stale, got %v", stale)
	}
}
