package main

import (
	"path/filepath"
	"testing"
)

// TestGlimmerGeneratorFixturesPassTheGate holds the glimmer generator's test
// inputs (glimmer's cmd/genglimmerbuilders/testdata) to the designer-save
// rule under -short too: each reads back, is byte-identical to its
// re-emission and loses nothing on a save. The full-tier walks check the
// same files, but nothing else did under -short, so a fixture the reader
// refuses went unnoticed until the full suite ran.
func TestGlimmerGeneratorFixturesPassTheGate(t *testing.T) {
	glimmerRoot := glimmerModuleDir(t)
	glimmerDir = glimmerRoot
	t.Logf("glimmer module: %s", glimmerRoot)
	reg := newRegistry()

	dir := filepath.Join(glimmerRoot, "cmd", "genglimmerbuilders", "testdata")
	files := walkGlimmerFiles(t, dir)
	if len(files) < 4 {
		t.Fatalf("want at least 4 %s files under %s, got %d: %v", glimmerSuffix, dir, len(files), files)
	}
	for _, path := range files {
		rel, _ := filepath.Rel(glimmerRoot, path)
		key := "glimmer/" + filepath.ToSlash(rel)
		if err := check(path, reg, false, true); err != nil {
			t.Errorf("%s: not byte-identical to its re-emission: %v", key, err)
			continue
		}
		problems, skipped := gateCheck(path, reg)
		if skipped != "" {
			t.Errorf("%s: goread refuses the fixture: %s", key, skipped)
			continue
		}
		for _, p := range problems {
			t.Errorf("%s: a designer save loses content: %s", key, p)
		}
	}
}
