package main

import (
	"testing"

	"example.com/garnish/app/fonts"
	"example.com/garnish/app/fontstore"
	"github.com/ricochet2200/glimmer/canvas"
)

// TestGPUFontCuts_OneSourcePerFile pins the one-ebiten-source-per-file
// rule: upright and slant-italic requests for a slant-axis family share
// the upright cut, so the file parses once (one map entry), and the
// shared CPU source off that parse measures the same as parsing the
// bytes again with canvas.ParseFaceSource.
func TestGPUFontCuts_OneSourcePerFile(t *testing.T) {
	rf, ok := fonts.Files["Roboto Flex"]
	if !ok || len(rf) == 0 {
		t.Fatal("bundled Roboto Flex bytes missing")
	}
	fc := newGPUFontCuts()
	// The registry resolves both slants of a slant-axis family from the
	// upright file, so both requests name the upright cut.
	cut := fontstore.Cut{Family: "Roboto Flex"}
	if f := fc.face(cut, canvas.FaceSpec{Family: "Roboto Flex", SizePx: 16, Weight: 400}, rf); f == nil {
		t.Fatal("upright GPU face = nil")
	}
	var slant float32
	if min, ok := canvas.SlntRange(rf); ok {
		slant = min
	}
	if f := fc.face(cut, canvas.FaceSpec{Family: "Roboto Flex", SizePx: 16, Weight: 400, Italic: true, Slant: slant}, rf); f == nil {
		t.Fatal("slant-italic GPU face = nil")
	}
	if n := len(fc.sources); n != 1 {
		t.Errorf("upright and slant-italic requests share one file: got %d sources, want 1", n)
	}
	shared := fc.shared(cut, rf)
	if shared == nil {
		t.Fatal("shared source = nil")
	}
	ref, err := canvas.ParseFaceSource(rf)
	if err != nil {
		t.Fatalf("ParseFaceSource: %v", err)
	}
	probes := []string{"fledge", "Widget", "Ag"}
	for _, size := range []float64{12, 16, 24} {
		for _, weight := range []int{400, 700} {
			a, b := shared.Face(size, weight, false), ref.Face(size, weight, false)
			for _, s := range probes {
				if advA, advB := a.Advance(s), b.Advance(s); advA != advB {
					t.Errorf("Advance(%q) size %v weight %d: shared=%d ref=%d", s, size, weight, advA, advB)
				}
			}
		}
	}
}
