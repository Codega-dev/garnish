// gpuFontCuts owns the parsed ebiten sources behind the registry's GPU
// half: one text.GoTextFaceSource per font file cut (see
// fontstore.Cut), parsed on first use. Upright and italic requests for a
// slant-axis family share the upright cut, so that file parses once even
// though the registry resolves both slants from it; a family with a
// separate registered italic file holds two sources. The same source
// feeds the CPU side through shared, so a custom font parses once per
// cut for both backends instead of once each.
//
// **invariant:** Install face as fontstore.GPUFaceProvider and shared as
// fontstore.SharedSourceProvider together (main does); installing only
// one leaves the backends parsing independently.
package main

import (
	"bytes"
	"sync"

	"example.com/garnish/app/fontstore"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/gpu"
)

// gpuWght / gpuSlnt are the variable-axis tags applied per face, so
// marked runs keep their emphasis on the live GPU backend exactly as on
// the CPU backend. In-file slant (Roboto Flex) is the designer's own
// italics, strictly better than shearing and needing no gate.
var (
	gpuWght = text.MustParseTag("wght")
	gpuSlnt = text.MustParseTag("slnt")
)

type gpuFontCuts struct {
	mu      sync.Mutex
	sources map[fontstore.Cut]*text.GoTextFaceSource
}

func newGPUFontCuts() *gpuFontCuts {
	return &gpuFontCuts{sources: map[fontstore.Cut]*text.GoTextFaceSource{}}
}

// source returns the parsed ebiten source for cut, parsing fontBytes on
// first use. A parse error returns nil and caches nothing, as before.
func (g *gpuFontCuts) source(cut fontstore.Cut, fontBytes []byte) *text.GoTextFaceSource {
	g.mu.Lock()
	defer g.mu.Unlock()
	if src, ok := g.sources[cut]; ok {
		return src
	}
	src, err := text.NewGoTextFaceSource(bytes.NewReader(fontBytes))
	if err != nil {
		return nil
	}
	g.sources[cut] = src
	return src
}

// face builds the backend (GPU) half of a custom font Face from the
// cut's shared ebiten source — a text/v2 face wrapped via glimmer/gpu.
// Oblique synthesis rides the spec through to an oblique-flagged face,
// shearing identically to the CPU raster.
func (g *gpuFontCuts) face(cut fontstore.Cut, spec canvas.FaceSpec, fontBytes []byte) canvas.Face {
	spec = spec.Normalized()
	src := g.source(cut, fontBytes)
	if src == nil {
		return nil
	}
	gf := &text.GoTextFace{Source: src, Size: spec.SizePx}
	gf.SetVariation(gpuWght, float32(spec.Weight))
	if spec.Slant != 0 {
		gf.SetVariation(gpuSlnt, spec.Slant)
	}
	if spec.Oblique {
		return gpu.WrapGoTextFaceOblique(gf)
	}
	return gpu.WrapGoTextFace(gf)
}

// shared returns the CPU source built over the go-text font the cut's
// ebiten source already parsed, so the registry never parses the file a
// second time. It reports nil when the source cannot be shared (a parse
// error, or ebiten no longer exposing its parsed font), and the
// registry falls back to parsing the bytes itself.
func (g *gpuFontCuts) shared(cut fontstore.Cut, fontBytes []byte) *canvas.FaceSource {
	src := g.source(cut, fontBytes)
	if src == nil {
		return nil
	}
	fs, ok := gpu.FaceSourceOf(src, fontBytes)
	if !ok {
		return nil
	}
	return fs
}
