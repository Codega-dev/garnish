package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
)

// dropLine renders one counted drop the way the no-drops failures list it:
// file:line reason stmt.
func dropLine(file string, d sourcetrip.Drop) string {
	return fmt.Sprintf("%s:%d %s %s", file, d.Pos.Line, d.Reason, d.Stmt)
}

// isFixture reports whether key is a fixture: a designed file under a
// directory named testdata. Fixtures hold drops on purpose, to test that an
// unknown statement in a user's own file is kept on save, so they are
// exempt from the no-drops rule.
func isFixture(key string) bool {
	for _, elem := range strings.Split(key, "/") {
		if elem == "testdata" {
			return true
		}
	}
	return false
}

// TestGlimmerFilesHaveNoDrops holds every .glimmer.go in garnish and in the
// glimmer module to zero drops. A drop is a Build() statement the
// designer's reader cannot model: it is kept on save, but the designer
// cannot show or edit it, so no designed file may have one. The rule has
// no number to raise: when this test fails, teach the reader the
// statement (teach sourcetrip the shape) or move the statement out of
// Build(); there is no list to add the file to. Files under a directory
// named testdata are fixtures and hold deliberate drops; they are exempt.
// Full-tier only: under -short TestChangedGlimmerFilesPassTheFullGate
// checks changed files instead, and
// TestRoundTripFixedSetCoversEmitterFeatures checks the fixed set.
func TestGlimmerFilesHaveNoDrops(t *testing.T) {
	if testing.Short() {
		t.Skip("TestGlimmerFilesHaveNoDrops walks every .glimmer.go in garnish " +
			"and glimmer and is full-tier only; under -short " +
			"TestChangedGlimmerFilesPassTheFullGate checks changed files")
	}
	garnishRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	glimmerRoot := glimmerModuleDir(t)
	glimmerDir = glimmerRoot

	reg := newRegistry()

	type root struct{ dir, prefix string }
	for _, r := range []root{{garnishRoot, ""}, {glimmerRoot, "glimmer/"}} {
		files := walkGlimmerFiles(t, r.dir)
		if len(files) == 0 {
			t.Fatalf("no %s files under %s — the rule would pass vacuously", glimmerSuffix, r.dir)
		}
		for _, path := range files {
			rel, _ := filepath.Rel(r.dir, path)
			key := r.prefix + filepath.ToSlash(rel)
			if isFixture(key) {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", key, err)
			}
			_, drops, err := goread.ParseSourceWithDrops(path, src, reg)
			if err != nil {
				// Files goread refuses are skipped here:
				// TestEveryGlimmerFileRoundTripsByteIdentically already fails them.
				t.Logf("skip %s: %s", key, err)
				continue
			}
			for _, d := range drops {
				t.Errorf("%s", dropLine(key, d))
			}
		}
	}
}
