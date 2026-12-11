package main

import (
	"errors"
	"path/filepath"
	"testing"
)

// notCanonicalByDesign is the gate fixtures whose point is a lossless save
// that is not byte-identical: each restates a value a save writes once, so the
// designer-save gate (TestDesignerSaveLosesNothing) walks them and they must
// drift here. It is checked in both directions: a listed file that stops
// drifting no longer exercises its fold, and a listed file must exist.
var notCanonicalByDesign = map[string]string{
	"cmd/glimmer-roundtrip/testdata/lossless/restated_ctor_args.glimmer.go": "restates constructor arguments; a save writes each once",
}

// TestEveryGlimmerFileRoundTripsByteIdentically asserts that every
// .glimmer.go in garnish and in the glimmer module reads back and equals its
// re-emission, the same check the tool's exit status reports. The only
// exceptions are the gate fixtures in notCanonicalByDesign: a file that drifts
// is rewritten with -w (after its diff is reviewed), and a file the emitter
// cannot reproduce is an emitter bug.
func TestEveryGlimmerFileRoundTripsByteIdentically(t *testing.T) {
	if testing.Short() {
		t.Skip("TestEveryGlimmerFileRoundTripsByteIdentically walks every .glimmer.go " +
			"in garnish and glimmer and is full-tier only; under -short " +
			"TestRoundTripFixedSetCoversEmitterFeatures checks one file per emitter feature")
	}
	garnishRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	glimmerRoot := glimmerModuleDir(t)
	glimmerDir = glimmerRoot
	reg := newRegistry()

	seen := map[string]bool{}
	type root struct{ dir, prefix string }
	for _, r := range []root{{garnishRoot, ""}, {glimmerRoot, "glimmer/"}} {
		files := walkGlimmerFiles(t, r.dir)
		if len(files) == 0 {
			t.Fatalf("no %s files under %s", glimmerSuffix, r.dir)
		}
		for _, path := range files {
			rel, _ := filepath.Rel(r.dir, path)
			key := r.prefix + filepath.ToSlash(rel)
			seen[key] = true
			_, byDesign := notCanonicalByDesign[key]
			switch err := check(path, reg, false, true); {
			case err == nil && byDesign:
				t.Errorf("%s is byte-identical to its re-emission but is in notCanonicalByDesign — it no longer exercises its fold", key)
			case err == nil:
			case errors.Is(err, errDrift) && byDesign:
			case errors.Is(err, errDrift):
				t.Errorf("%s is not byte-identical to its re-emission (run glimmer-roundtrip on it for the diff)", key)
			default:
				t.Errorf("%s: %v", key, err)
			}
		}
	}
	for k := range notCanonicalByDesign {
		if !seen[k] {
			t.Errorf("notCanonicalByDesign names %s, which no longer exists", k)
		}
	}
}
