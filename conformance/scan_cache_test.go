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

	// Count only parses of this fixture: reset, walk twice, expect exactly
	// one parse per file (other tests may share the process, but each walk
	// here is serial and the fixture paths are unique to this test).
	parseCount.Store(0)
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
	if got := parseCount.Load(); got != 2 {
		t.Fatalf("two walks parsed %d times, want 2 (once per file)", got)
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
	parseCount.Store(0)
	var decls int
	walkFiles(cfg, func(_ Config, f parsedFile) []Finding {
		if filepath.Base(f.Abs) == "a.go" {
			decls = len(f.AST.Decls)
		}
		return nil
	})
	if got := parseCount.Load(); got != 1 {
		t.Fatalf("after rewrite, walk parsed %d times, want 1 (only a.go)", got)
	}
	if decls != 2 {
		t.Fatalf("rewritten a.go: AST has %d decls, want 2", decls)
	}
}

// TestWalkFilesParseCacheConcurrent parses the same path from several
// goroutines at once and expects a single parse.
func TestWalkFilesParseCacheConcurrent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package w\n\nvar A = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Roots: []Root{{Dir: dir, RepoRoot: dir, Repo: "fixture", Tier: Framework}}}
	parseCount.Store(0)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			walkFiles(cfg, func(_ Config, f parsedFile) []Finding { return nil })
		}()
	}
	wg.Wait()
	if got := parseCount.Load(); got != 1 {
		t.Fatalf("8 concurrent walks parsed %d times, want 1", got)
	}
}
