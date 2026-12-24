package fontstore

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"image"
	"image/color"
	"testing"

	"example.com/garnish/app/fonts"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/canvas"
)

func spec(family string, size float64, weight int, italic bool) canvas.FaceSpec {
	return canvas.FaceSpec{Family: family, SizePx: size, Weight: weight, Italic: italic}
}

// TestFaceRegistry_WeightItalicKeying pins the custom-font emphasis fix:
// weight rides the variable wght axis (faces differ per weight) and the
// italic cut is selected by slant. Before the fix, Face hardcoded
// weight 400 upright, so every marked run in a themed custom font
// rendered in the base cut — bold and italic silently vanished.
func TestFaceRegistry_WeightItalicKeying(t *testing.T) {
	raw, ok := fonts.Files["Roboto Flex"]
	if !ok || len(raw) == 0 {
		t.Fatal("bundled Roboto Flex bytes missing")
	}
	reg := NewFaceRegistry()
	if err := reg.Register("Roboto Flex", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	regular := reg.Face(spec("Roboto Flex", 16, 400, false))
	if regular == nil {
		t.Fatal("Face(400) = nil after Register")
	}
	bold := reg.Face(spec("Roboto Flex", 16, 700, false))
	if bold == nil {
		t.Fatal("Face(700) = nil after Register")
	}
	if regular == bold {
		t.Error("weight 700 returned the 400 face: marks would render unweighted")
	}
	if w, b := regular.Advance("fledge"), bold.Advance("fledge"); w == b {
		t.Errorf("700 advance == 400 advance (%d): wght axis not applied", w)
	}
	// Same args hit the cache.
	if again := reg.Face(spec("Roboto Flex", 16, 700, false)); again != bold {
		t.Error("same spec should return the cached face")
	}
	// Roboto Flex carries an fvar slant axis, so italic resolves from
	// the designer's own slant — advances preserved like shear, pixels
	// reshaped by the axis.
	axis := reg.Face(spec("Roboto Flex", 16, 400, true))
	if axis == nil {
		t.Fatal("axis-slanted Face = nil")
	}
	if axis == regular {
		t.Error("axis-slanted face must be a distinct instance from upright")
	}
	if a, b := regular.Advance("fledge"), axis.Advance("fledge"); a != b {
		t.Errorf("axis advance %d != upright %d: slant must not move the pen", b, a)
	}
	if samePaint(t, regular, axis) {
		t.Error("axis-slanted pixels identical to upright: slnt variation not shaping")
	}
	// A real slanted file cut supersedes the axis: registering one must
	// evict the axis face, not serve it stale.
	if err := reg.RegisterItalic("Roboto Flex", raw); err != nil {
		t.Fatalf("RegisterItalic: %v", err)
	}
	if after := reg.Face(spec("Roboto Flex", 16, 400, true)); after == axis {
		t.Error("real cut registered but stale axis face still served")
	}
	// Unknown family still resolves nil so callers fall back.
	if f := reg.Face(spec("Nope", 16, 700, true)); f != nil {
		t.Error("unknown family should resolve nil")
	}
}

// TestFaceRegistry_ShearSynthesis pins the fallback below the axis:
// Montserrat ships no slnt, so italic shears upright outlines — advances
// identical (shear never moves the pen), pixels reshaped, instance
// distinct from upright.
func TestFaceRegistry_ShearSynthesis(t *testing.T) {
	raw, ok := fonts.Files["Montserrat"]
	if !ok || len(raw) == 0 {
		t.Skip("bundled Montserrat bytes missing")
	}
	if _, hasSlnt := canvas.SlntRange(raw); hasSlnt {
		t.Skip("Montserrat carries slnt: shear path untestable on this bundle")
	}
	reg := NewFaceRegistry()
	if err := reg.Register("Montserrat", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	upright := reg.Face(spec("Montserrat", 16, 400, false))
	sheared := reg.Face(spec("Montserrat", 16, 400, true))
	if upright == nil || sheared == nil {
		t.Fatal("shear fallback must resolve, never nil")
	}
	if upright == sheared {
		t.Error("synthesized face must be a distinct instance from upright")
	}
	if a, b := upright.Advance("fledge"), sheared.Advance("fledge"); a != b {
		t.Errorf("sheared advance %d != upright %d: shear must not move the pen", b, a)
	}
	if samePaint(t, upright, sheared) {
		t.Error("sheared pixels identical to upright: shear not reaching the raster")
	}
}

// TestFaceRegistry_GatedFamilyNoSynthesis pins the handwriting gate:
// shearing a script face produces garbage, so gated families degrade to
// upright (the identical instance) instead of synthesizing.
func TestFaceRegistry_GatedFamilyNoSynthesis(t *testing.T) {
	raw, ok := fonts.Files["Caveat"]
	if !ok || len(raw) == 0 {
		t.Skip("bundled Caveat bytes missing")
	}
	reg := NewFaceRegistry()
	if err := reg.Register("Caveat", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	upright := reg.Face(spec("Caveat", 16, 400, false))
	slanted := reg.Face(spec("Caveat", 16, 400, true))
	if upright == nil || slanted == nil {
		t.Fatal("gated family faces must resolve (upright fallback, never nil)")
	}
	// Same advances (no shear ever moves the pen)…
	if a, b := upright.Advance("fledge"), slanted.Advance("fledge"); a != b {
		t.Errorf("gated advances differ: upright=%d slanted=%d", a, b)
	}
	// …and pixel-identical paint (no shear applied).
	if !samePaint(t, upright, slanted) {
		t.Error("gated family painted slanted: Caveat must degrade to upright")
	}
}

// TestFaceRegistry_OneParsePerCut pins the one-parse-per-cut rule: faces at
// many sizes and weights of one cut share a single parsed FaceSource, and a
// family with a separate registered italic file holds one source per cut.
func TestFaceRegistry_OneParsePerCut(t *testing.T) {
	raw, ok := fonts.Files["Roboto Flex"]
	if !ok || len(raw) == 0 {
		t.Fatal("bundled Roboto Flex bytes missing")
	}
	reg := NewFaceRegistry()
	if err := reg.Register("Roboto Flex", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	// Cuts parse lazily on first use, never at registration: eight bundled
	// families register at start-up and most are never drawn.
	if len(reg.sources) != 0 {
		t.Fatalf("sources parsed at registration: got %d, want 0", len(reg.sources))
	}
	sizes := []float64{12, 16, 24, 32}
	weights := []int{400, 700}
	for _, size := range sizes {
		for _, weight := range weights {
			for _, italic := range []bool{false, true} {
				if f := reg.Face(spec("Roboto Flex", size, weight, italic)); f == nil {
					t.Fatalf("Face(%v/%d/italic=%v) = nil", size, weight, italic)
				}
			}
		}
	}
	// Roboto Flex carries an in-file slant axis, so upright and italic both
	// shape from the same file: one source for all sixteen faces.
	if len(reg.sources) != 1 {
		t.Errorf("one cut should hold one source after faces at four sizes and two weights, upright and italic: got %d sources", len(reg.sources))
	}
	// A second family with a separate italic file holds two sources: the
	// upright cut and the italic cut parse independently. Montserrat ships
	// no slnt axis of its own, so its italic resolves from the registered
	// file (Oswald bytes stand in as the italic cut).
	mont, ok := fonts.Files["Montserrat"]
	if !ok || len(mont) == 0 {
		t.Fatal("bundled Montserrat bytes missing")
	}
	osw, ok := fonts.Files["Oswald"]
	if !ok || len(osw) == 0 {
		t.Fatal("bundled Oswald bytes missing")
	}
	if err := reg.Register("Montserrat", mont); err != nil {
		t.Fatalf("Register Montserrat: %v", err)
	}
	if err := reg.RegisterItalic("Montserrat", osw); err != nil {
		t.Fatalf("RegisterItalic Montserrat: %v", err)
	}
	if f := reg.Face(spec("Montserrat", 16, 400, false)); f == nil {
		t.Fatal("Montserrat upright Face = nil")
	}
	if f := reg.Face(spec("Montserrat", 16, 400, true)); f == nil {
		t.Fatal("Montserrat italic Face = nil")
	}
	n := 0
	for k := range reg.sources {
		if k.Family == "montserrat" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("a family with a separate italic file should hold two sources, got %d", n)
	}
}

// TestFaceRegistry_SharedSourceProvider pins the ask-before-parsing rule:
// with a SharedSourceProvider installed the registry builds a cut's
// source from it on first use and never parses the bytes itself; a nil
// result (or no provider) falls back to parsing once per cut as before.
func TestFaceRegistry_SharedSourceProvider(t *testing.T) {
	raw, ok := fonts.Files["Roboto Flex"]
	if !ok || len(raw) == 0 {
		t.Fatal("bundled Roboto Flex bytes missing")
	}
	sizes := []float64{12, 16, 24, 32}
	weights := []int{400, 700}
	faces := func(reg *FaceRegistry) {
		t.Helper()
		for _, size := range sizes {
			for _, weight := range weights {
				for _, italic := range []bool{false, true} {
					if f := reg.Face(spec("Roboto Flex", size, weight, italic)); f == nil {
						t.Fatalf("Face(%v/%d/italic=%v) = nil", size, weight, italic)
					}
				}
			}
		}
	}
	oldShared, oldGPU := SharedSourceProvider, GPUFaceProvider
	defer func() { SharedSourceProvider, GPUFaceProvider = oldShared, oldGPU }()
	GPUFaceProvider = nil

	// A provider serving a parsed source is asked once for the one cut a
	// slant-axis family holds (upright and italic share the upright
	// file), and the registry caches the result like a parsed source.
	calls := 0
	SharedSourceProvider = func(cut Cut, b []byte) *canvas.FaceSource {
		calls++
		if cut != (Cut{Family: "roboto flex"}) {
			t.Errorf("provider cut = %+v, want the shared upright cut", cut)
		}
		src, err := canvas.ParseFaceSource(b)
		if err != nil {
			t.Errorf("ParseFaceSource: %v", err)
			return nil
		}
		return src
	}
	reg := NewFaceRegistry()
	if err := reg.Register("Roboto Flex", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	faces(reg)
	if calls != 1 {
		t.Errorf("provider called %d times for sixteen faces of one cut, want 1", calls)
	}
	if len(reg.sources) != 1 {
		t.Errorf("one cut should hold one source, got %d", len(reg.sources))
	}

	// A provider that returns nil falls back to parsing the cut once.
	nilCalls := 0
	SharedSourceProvider = func(Cut, []byte) *canvas.FaceSource {
		nilCalls++
		return nil
	}
	reg = NewFaceRegistry()
	if err := reg.Register("Roboto Flex", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	faces(reg)
	if nilCalls != 1 {
		t.Errorf("nil provider called %d times, want 1 (asked once, then cached)", nilCalls)
	}
	if len(reg.sources) != 1 {
		t.Errorf("nil provider should fall back to one parse, got %d sources", len(reg.sources))
	}

	// No provider behaves as before: one parse for the sixteen faces.
	SharedSourceProvider = nil
	reg = NewFaceRegistry()
	if err := reg.Register("Roboto Flex", raw); err != nil {
		t.Fatalf("Register: %v", err)
	}
	faces(reg)
	if len(reg.sources) != 1 {
		t.Errorf("no provider should parse one cut once, got %d sources", len(reg.sources))
	}
}

// samePaint reports whether two faces rasterize a probe string to
// identical alpha masks — the pixel proof that no shear was applied.
func samePaint(t *testing.T, a, b canvas.Face) bool {
	t.Helper()
	paint := func(f canvas.Face) *image.RGBA {
		s := canvas.NewCPUSurface(300, 80)
		s.DrawText("fledge", f, image.Pt(20, 55), color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
		return s.Image()
	}
	ia, ib := paint(a), paint(b)
	if ia.Bounds() != ib.Bounds() {
		return false
	}
	for y := ia.Bounds().Min.Y; y < ia.Bounds().Max.Y; y++ {
		for x := ia.Bounds().Min.X; x < ia.Bounds().Max.X; x++ {
			_, _, _, aa := ia.At(x, y).RGBA()
			_, _, _, ab := ib.At(x, y).RGBA()
			if (aa > 0x8000) != (ab > 0x8000) {
				return false
			}
		}
	}
	return true
}

// TestFaceRegistry_RejectsBadBytes guards both cuts: unparsable bytes
// never enter the registry.
func TestFaceRegistry_RejectsBadBytes(t *testing.T) {
	reg := NewFaceRegistry()
	if err := reg.Register("Bad", []byte("not a font")); err == nil {
		t.Error("Register should reject unparsable bytes")
	}
	if err := reg.RegisterItalic("Bad", []byte("not a font")); err == nil {
		t.Error("RegisterItalic should reject unparsable bytes")
	}
}

// TestRegisterBundledDoesNotParse: bundled bytes are stored as they are, with
// only the slant axis probed, while Register still refuses bytes that are not
// a font.
func TestRegisterBundledDoesNotParse(t *testing.T) {
	notAFont := []byte("not a font")
	reg := NewFaceRegistry()
	reg.RegisterBundled(map[string][]byte{
		"Unparsed":    notAFont,
		"Roboto Flex": fonts.Files["Roboto Flex"],
	})
	if !reg.Has("Unparsed") {
		t.Error("RegisterBundled parsed the bytes: the unparseable family was refused")
	}
	if len(reg.sources) != 0 {
		t.Errorf("RegisterBundled left %d parsed sources, want 0", len(reg.sources))
	}
	if _, ok := reg.slnt["roboto flex"]; !ok {
		t.Error("RegisterBundled lost Roboto Flex's slant axis")
	}
	if reg.Face(spec("Roboto Flex", 16, 400, false)) == nil {
		t.Error("a bundled family does not resolve to a face")
	}
	if err := reg.Register("Downloaded", notAFont); err == nil || reg.Has("Downloaded") {
		t.Errorf("Register accepted bytes that are not a font (err = %v)", err)
	}
	if err := reg.RegisterItalic("Downloaded", notAFont); err == nil || reg.HasItalic("Downloaded") {
		t.Errorf("RegisterItalic accepted bytes that are not a font (err = %v)", err)
	}
}

// TestFaceRegistry_LoadOnFirstUse_ReturnsNilImmediately pins that a miss with a
// loader returns nil at once and never blocks the caller (Face runs on every
// text draw).
func TestFaceRegistry_LoadOnFirstUse_ReturnsNilImmediately(t *testing.T) {
	reg := NewFaceRegistry()
	release := make(chan struct{})
	reg.SetLoader(func(family string) ([]byte, error) {
		<-release
		return nil, errors.New("boom")
	})
	start := time.Now()
	if f := reg.Face(spec("Some Family", 16, 400, false)); f != nil {
		t.Fatalf("Face returned non-nil on first use: %v", f)
	}
	if time.Since(start) > time.Second {
		t.Fatal("Face blocked on load")
	}
	close(release)
}

// TestFaceRegistry_LoadOnFirstUse_SingleFlight pins that many concurrent
// Face calls for one family start at most one load.
func TestFaceRegistry_LoadOnFirstUse_SingleFlight(t *testing.T) {
	reg := NewFaceRegistry()
	var calls int
	var mu sync.Mutex
	started := make(chan struct{})
	release := make(chan struct{})
	reg.SetLoader(func(family string) ([]byte, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		close(started)
		<-release
		return nil, errors.New("boom")
	})
	var returned atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if f := reg.Face(spec("F", 16, 400, false)); f != nil {
				t.Errorf("Face returned non-nil before load finished")
			}
			returned.Add(1)
		}()
	}
	<-started
	// Face must not block: every caller returns while the load is
	// still held, so wait on the return count, not on a timer.
	testwait.Until(t, 5*time.Second, "all concurrent Face calls to return", func() bool {
		return returned.Load() == 20
	})
	close(release)
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("loader called %d times, want 1", calls)
	}
}

// TestFaceRegistry_LoadOnFirstUse_SuccessRegisters pins that after a successful
// load, Face returns a face for that family.
func TestFaceRegistry_LoadOnFirstUse_SuccessRegisters(t *testing.T) {
	raw, ok := fonts.Files["Montserrat"]
	if !ok || len(raw) == 0 {
		t.Skip("bundled Montserrat bytes missing")
	}
	reg := NewFaceRegistry()
	done := make(chan struct{})
	reg.SetLoader(func(family string) ([]byte, error) {
		defer close(done)
		return raw, nil
	})
	if f := reg.Face(spec("Montserrat", 16, 400, false)); f != nil {
		t.Fatal("first Face should be nil before the load finishes")
	}
	<-done
	testwait.Until(t, 5*time.Second, "Montserrat face after load", func() bool {
		return reg.Face(spec("Montserrat", 16, 400, false)) != nil
	})
}

// TestFaceRegistry_LoadFailure_NotRetriedWithin30s pins the 30-second backoff
// and final handling for non-retryable failures.
func TestFaceRegistry_LoadFailure_NotRetriedWithin30s(t *testing.T) {
	reg := NewFaceRegistry()
	var calls int
	var mu sync.Mutex
	reg.SetLoader(func(family string) ([]byte, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return nil, ErrNoAsset
	})
	reg.Face(spec("Nope", 16, 400, false))
	// Wait until the first load has run and the failure has been
	// recorded (the backoff entry that suppresses retries).
	testwait.Until(t, 5*time.Second, "first load to fail and be recorded", func() bool {
		// failedAt is written by the load goroutine under loadMu, so
		// read it under the same lock; calls is guarded by mu.
		reg.loadMu.Lock()
		_, recorded := reg.failedAt["nope"]
		reg.loadMu.Unlock()
		if !recorded {
			return false
		}
		mu.Lock()
		defer mu.Unlock()
		return calls == 1
	})
	reg.Face(spec("Nope", 16, 400, false))
	testwait.Stays(t, 100*time.Millisecond, "loader not called again within backoff", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return calls == 1
	})
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("loader called %d times within backoff, want 1", calls)
	}
}

// TestFaceRegistry_NoLoader_NothingStarted pins the legacy behaviour when no
// loader is installed.
func TestFaceRegistry_NoLoader_NothingStarted(t *testing.T) {
	reg := NewFaceRegistry()
	if f := reg.Face(spec("X", 16, 400, false)); f != nil {
		t.Fatalf("Face returned non-nil for unregistered family without loader: %v", f)
	}
}
