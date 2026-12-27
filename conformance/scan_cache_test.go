package conformance

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// TestWalkFilesParsesEachFileOnce pins the process-wide parse cache: two
// walks over the same fixture tree parse each file exactly once, and
// rewriting one file with new content re-parses only that file, with the
// new walk seeing the new AST.
func TestWalkFilesParsesEachFileOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"a.go": "package w\n\nvar A = 1\n",
		"b.go": "package w\n\nvar B = 2\n",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{Roots: []Root{{Dir: dir, RepoRoot: dir, Repo: "fixture", Tier: Framework}}}

	// Assert per fixture path: other tests share the process, so only
	// this test's unique temp-dir paths can prove parse-once.
	collect := func() map[string]string {
		seen := map[string]string{}
		walkFiles(cfg, func(_ Config, f parsedFile) []Finding {
			seen[filepath.Base(f.Abs)] = f.AST.Name.Name
			return nil
		})
		return seen
	}
	first := collect()
	second := collect()
	for _, name := range []string{"a.go", "b.go"} {
		if got := parseCountFor(filepath.Join(dir, name)); got != 1 {
			t.Fatalf("two walks parsed %s %d times, want 1", name, got)
		}
	}
	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("walks saw %v then %v, want 2 files each", first, second)
	}

	// Rewrite one file with new content: only that file re-parses, and the
	// next walk sees its new declaration.
	newSrc := "package w\n\nvar A = 1\n\nvar C = 3\n"
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(newSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	var decls int
	walkFiles(cfg, func(_ Config, f parsedFile) []Finding {
		if filepath.Base(f.Abs) == "a.go" {
			decls = len(f.AST.Decls)
		}
		return nil
	})
	if got := parseCountFor(filepath.Join(dir, "a.go")); got != 2 {
		t.Fatalf("after rewrite, a.go parsed %d times total, want 2 (once per content)", got)
	}
	if got := parseCountFor(filepath.Join(dir, "b.go")); got != 1 {
		t.Fatalf("after rewrite, b.go parsed %d times total, want 1 (unchanged)", got)
	}
	if decls != 2 {
		t.Fatalf("rewritten a.go: AST has %d decls, want 2", decls)
	}
}

// TestCheckGofmtSkipsUnparseable pins that a file format.Source cannot
// parse is skipped by CheckGofmt (the scan rule reports it), not flagged
// as not gofmt-clean — the gofmt cache must preserve the format-error skip.
func TestCheckGofmtSkipsUnparseable(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"broken.go":  "package w\n\nvar = \n",
		"unfmt.go":   "package w\nvar b=2\n",
		"clean.go":   "package w\n\nvar c = 3\n",
		"alsofmt.go": "package w\nvar d=4\n",
	})
	got := byRule(CheckGofmt(cfg), ruleGofmt)
	if n := len(findingsIn(got, "broken.go")); n != 0 {
		t.Errorf("unparseable broken.go must be skipped, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "unfmt.go")); n != 1 {
		t.Errorf("unfmt.go must flag once, got %d: %+v", n, got)
	}
	// Second call exercises the cached result for the same content.
	got = byRule(CheckGofmt(cfg), ruleGofmt)
	if n := len(findingsIn(got, "broken.go")); n != 0 {
		t.Errorf("cached: unparseable broken.go must still be skipped, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "unfmt.go")); n != 1 {
		t.Errorf("cached: unfmt.go must still flag once, got %d: %+v", n, got)
	}
}

// TestWalkFilesParseCacheConcurrent parses the same path from several
// goroutines at once and expects a single parse. It drives a fresh cache
// directly so the global parseCount (shared with other tests running in
// this process) cannot pollute the assertion.
func TestWalkFilesParseCacheConcurrent(t *testing.T) {
	t.Parallel()
	c := parseCache{m: map[string]*parseEntry{}}
	src := []byte("package w\n\nvar A = 1\n")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := c.parseFileCached("/fixture/a.go", src); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := c.parses.Load(); got != 1 {
		t.Fatalf("8 concurrent parses of one path/content parsed %d times, want 1", got)
	}
	// Same content hits the cache; different content parses once more.
	if _, _, err := c.parseFileCached("/fixture/a.go", src); err != nil {
		t.Fatal(err)
	}
	if got := c.parses.Load(); got != 1 {
		t.Fatalf("byte-equal re-read parsed again: %d parses, want 1", got)
	}
	if _, _, err := c.parseFileCached("/fixture/a.go", []byte("package w\n\nvar A = 2\n")); err != nil {
		t.Fatal(err)
	}
	if got := c.parses.Load(); got != 2 {
		t.Fatalf("changed content parsed %d times total, want 2", got)
	}
}
