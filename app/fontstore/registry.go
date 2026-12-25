package fontstore

import (
	"context"
	"errors"
	"log"
	"math"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
)

// GPUFaceProvider builds the backend (GPU) half of a custom font Face
// from its bytes — an ebiten text/v2 face wrapped via glimmer/gpu. The
// live app installs it (cmd/garnish); headless tools leave it nil, so
// Face returns a CPU-only DualFace. Keeping the GPU construction behind
// this hook is what lets this package — and the widgets/pages that import it —
// build cgo-free.
//
// The cut names the file the bytes came from (see Cut): the provider
// caches one parsed ebiten source per cut, so a slant-axis family whose
// upright and italic requests share one file parses it once. The spec
// carries the resolved request, including Oblique when the registry is
// satisfying italic via synthesis over upright bytes; the provider passes
// it through to the GPU face so both backends shear.
var GPUFaceProvider func(cut Cut, spec canvas.FaceSpec, fontBytes []byte) canvas.Face

// ErrNoAsset is returned by loaders for families with no on-demand asset.
// The registry treats it as a final failure: it is never retried.
var ErrNoAsset = errors.New("fontstore: no on-demand asset for family")

// SharedSourceProvider returns the CPU source for a cut's bytes without
// parsing them again: the live app builds it over the go-text font ebiten
// already parsed (see cmd/garnish), saving a second full parse per custom
// font cut. The registry calls it lazily on a cut's first Face call when
// one is installed and caches a non-nil result like a parsed source;
// nil (or unset) falls back to parsing with canvas.ParseFaceSource as
// today. Headless tools leave it nil and parse per cut as before.
var SharedSourceProvider func(cut Cut, fontBytes []byte) *canvas.FaceSource

// FaceRegistry parses downloaded font bytes into Ebiten GoTextFaceSources
// and caches sized GoTextFaces for rendering. Families carry up to two
// cuts — upright and italic — because slant lives in the outlines: no
// amount of weight-axis selection slants an upright file. Parsed sources
// are cached per cut and finished faces per key, so a new size or weight
// never re-parses the file.
//
// **invariant:** Register, RegisterItalic and RegisterBundled are the only
// ways to add a font; Face is safe to call concurrently from any goroutine
// after they return.
type FaceRegistry struct {
	mu    sync.RWMutex
	raw   map[string][]byte  // family (lower) → upright font bytes (CPU faces + the GPU provider)
	rawIt map[string][]byte  // family (lower) → italic font bytes, when fetched
	slnt  map[string]float32 // family (lower) → fvar slant minimum, when the file carries a slnt axis
	// sources caches one parsed canvas.FaceSource per cut (see Cut):
	// one file parses once no matter how many sizes or weights shape
	// from it. A source parses lazily on the first Face call for its
	// cut — via SharedSourceProvider when one is installed, else with
	// canvas.ParseFaceSource — never at registration, so families that
	// are registered but never drawn cost no parse. Registration stays
	// idempotent (the first bytes for a family win), so a cached source
	// never goes stale.
	sources map[Cut]*canvas.FaceSource
	faces   map[faceKey]canvas.Face
	// loader, when set, fetches a family's bytes on first use. Face
	// returns nil immediately and starts the load on a background
	// goroutine; success goes through Register.
	loader   func(string) ([]byte, error)
	loaderMu sync.RWMutex
	loadMu   sync.Mutex
	loading  map[string]bool
	failedAt map[string]time.Time
	final    map[string]bool
	failLog  map[string]bool
}

// Cut names one parsed-source cache entry: the normalised family plus
// whether it was parsed from the registered italic file cut (as opposed
// to the upright cut). Upright and italic requests for a slant-axis
// family share the upright cut, so the file parses once; a family with
// a separate registered italic file holds two cuts. Exported so the
// providers in cmd/garnish key their own ebiten-source cache on the
// same file the registry is handing them.
type Cut struct {
	Family string
	Italic bool
}

type faceKey struct {
	family string
	sizeQ  int // size in quarter-pixels
	weight int
	italic bool
	// oblique distinguishes a synthesized-slant face, slant an
	// axis-slanted face, from a real-cut face at the same axes — so a
	// later italic registration (which evicts both) can never serve a
	// stale stand-in.
	oblique bool
	slant   float32
}

// NewFaceRegistry returns an empty registry.
func NewFaceRegistry() *FaceRegistry {
	return &FaceRegistry{
		raw:      make(map[string][]byte),
		sources:  make(map[Cut]*canvas.FaceSource),
		faces:    make(map[faceKey]canvas.Face),
		loading:  make(map[string]bool),
		failedAt: make(map[string]time.Time),
		final:    make(map[string]bool),
		failLog:  make(map[string]bool),
	}
}

// Register validates fontBytes and stores them under family. Safe to call from
// a background goroutine. Calling Register for the same family twice is
// idempotent (the first bytes win). The parse goes through the pure-Go go-text
// path (canvas), so registration needs no GPU.
func (r *FaceRegistry) Register(family string, fontBytes []byte) error {
	return r.registerCut(family, fontBytes, false)
}

// RegisterItalic validates fontBytes and stores them as family's italic cut.
// Slant lives in the outlines, so an italic request can only resolve when
// these bytes exist; without them Face degrades to the upright cut (never
// nil when the family is registered). Same idempotency as Register.
func (r *FaceRegistry) RegisterItalic(family string, fontBytes []byte) error {
	return r.registerCut(family, fontBytes, true)
}

func (r *FaceRegistry) registerCut(family string, fontBytes []byte, italic bool) error {
	key := normKey(family)
	r.mu.RLock()
	if italic {
		_, exists := r.rawIt[key]
		r.mu.RUnlock()
		if exists {
			return nil
		}
	} else {
		_, exists := r.raw[key]
		r.mu.RUnlock()
		if exists {
			return nil
		}
	}
	// Validate the bytes are a usable font by parsing them once (cgo-free);
	// the parsed source is dropped — the registry parses each cut lazily
	// on its first Face call.
	if _, err := canvas.ParseFaceSource(fontBytes); err != nil {
		return err
	}
	r.store(key, fontBytes, italic)
	return nil
}

// store keeps fontBytes as a cut of the family with normalised name key,
// unless that cut is already registered. It does not check the bytes.
func (r *FaceRegistry) store(key string, fontBytes []byte, italic bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Fonts finish downloading on background goroutines; text drawn in the
	// family's fallback face changes once the cut lands, so the window must
	// draw again (core.MarkFrameDirty is atomic, safe off the UI thread).
	// MarkFrameDirty bumps the frame generation, which is what
	// LayoutIfChanged keys on, so the host re-measures, re-lays out and
	// re-draws text instead of repainting it at the old width. It is the
	// existing glimmer invalidation mechanism; no separate layout-dirty
	// signal exists.
	defer core.MarkFrameDirty()
	if italic {
		if r.rawIt == nil {
			r.rawIt = map[string][]byte{}
		}
		if _, dup := r.rawIt[key]; !dup {
			r.rawIt[key] = fontBytes
			// A real slanted cut supersedes any stand-in built
			// earlier (shear or axis): evict them so later resolves
			// shape the true outlines instead of a stale substitute.
			for fk := range r.faces {
				if fk.family == key && fk.italic && (fk.oblique || fk.slant != 0) {
					delete(r.faces, fk)
				}
			}
		}
		return
	}
	if _, dup := r.raw[key]; !dup {
		r.raw[key] = fontBytes
		// Probe the upright bytes for a slant axis once, at registration:
		// families like Roboto Flex carry italics as slnt in-file rather
		// than as a separate cut, and the axis is strictly better than
		// shearing (designer outlines, no gate needed).
		if min, ok := canvas.SlntRange(fontBytes); ok {
			if r.slnt == nil {
				r.slnt = map[string]float32{}
			}
			r.slnt[key] = min
		}
	}
}

// SetLoader installs a function used to fetch a family's bytes on first use.
// Passing nil clears the loader and restores the previous (no on-demand
// loading) behaviour. Safe to call from any goroutine.
func (r *FaceRegistry) SetLoader(load func(string) ([]byte, error)) {
	r.loaderMu.Lock()
	defer r.loaderMu.Unlock()
	r.loader = load
}

// loaderFunc returns the currently installed loader, if any.
func (r *FaceRegistry) loaderFunc() func(string) ([]byte, error) {
	r.loaderMu.RLock()
	defer r.loaderMu.RUnlock()
	return r.loader
}

// maybeStartLoad schedules a background load for family unless one is already
// running, the family is a final failure, or it failed recently (within
// 30 seconds). It never blocks the caller.
func (r *FaceRegistry) maybeStartLoad(family, key string, load func(string) ([]byte, error)) {
	r.loadMu.Lock()
	defer r.loadMu.Unlock()
	if r.loading[key] {
		return
	}
	if r.final[key] {
		return
	}
	if t, ok := r.failedAt[key]; ok && time.Since(t) < 30*time.Second {
		return
	}
	r.loading[key] = true
	go func() {
		b, err := load(family)

		if err != nil {
			r.loadMu.Lock()
			delete(r.loading, key)
			r.failedAt[key] = time.Now()
			if errors.Is(err, ErrNoAsset) {
				r.final[key] = true
			}
			needLog := !r.failLog[key]
			if needLog {
				r.failLog[key] = true
			}
			r.loadMu.Unlock()
			if needLog {
				log.Printf("fontstore: load failed for %q: %v", family, err)
			}
			return
		}

		regErr := r.Register(family, b)

		r.loadMu.Lock()
		delete(r.loading, key)
		if regErr != nil {
			r.failedAt[key] = time.Now()
			needLog := !r.failLog[key]
			if needLog {
				r.failLog[key] = true
			}
			r.loadMu.Unlock()
			if needLog {
				log.Printf("fontstore: register failed for %q: %v", family, regErr)
			}
			return
		}
		r.loadMu.Unlock()
	}()
}

// Face resolves spec to a canvas.Face: a canvas.DualFace whose CPU half
// is a pure-Go go-text face (so the real custom font renders on a
// headless CPU surface and measures identically), plus — when the app
// has installed GPUFaceProvider — a GPU face for the live window.
// Weight rides the variable wght axis, so marked runs keep their
// thickness in custom typefaces. Italic resolves in preference order:
// a registered slanted file cut; an in-file slnt axis (the designer's
// own slant, needing no gate); an oblique-sheared upright face where
// ObliqueAllowed permits synthesis; otherwise upright, logged once per
// family. Returns nil when the family has not been registered yet;
// callers fall back to the default UI font.
func (r *FaceRegistry) Face(spec canvas.FaceSpec) canvas.Face {
	spec = spec.Normalized()
	key := normKey(spec.Family)

	if load := r.loaderFunc(); load != nil {
		r.mu.RLock()
		_, ok := r.raw[key]
		r.mu.RUnlock()
		if !ok {
			r.maybeStartLoad(spec.Family, key, load)
			return nil
		}
	}

	r.mu.RLock()
	_, ok := r.raw[key]
	_, hasIt := r.rawIt[key]
	minSlnt, hasSlnt := r.slnt[key]
	r.mu.RUnlock()

	synth, slant := resolveItalic(spec, ok, hasIt, hasSlnt, minSlnt)
	fk := faceKey{family: key, sizeQ: int(spec.SizePx*4 + 0.5), weight: spec.Weight, italic: spec.Italic, oblique: synth, slant: slant}

	r.mu.RLock()
	f, cached := r.faces[fk]
	r.mu.RUnlock()
	if cached {
		return f
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	// Re-read inventory under the write lock: cuts may have landed
	// between the optimistic check above and now. Recompute the key so
	// a real cut never caches under a stand-in key.
	raw, ok := r.raw[key]
	_, hasIt = r.rawIt[key]
	minSlnt, hasSlnt = r.slnt[key]
	synth, slant = resolveItalic(spec, ok, hasIt, hasSlnt, minSlnt)
	fk = faceKey{family: key, sizeQ: int(spec.SizePx*4 + 0.5), weight: spec.Weight, italic: spec.Italic, oblique: synth, slant: slant}
	if f, cached = r.faces[fk]; cached {
		return f
	}
	if !ok {
		return nil
	}
	if spec.Italic && hasIt {
		raw = r.rawIt[key]
	}
	size := math.Round(spec.SizePx*4) / 4
	// One parsed source per cut: every face of the bytes in use is built
	// from it, so a new size or weight never re-parses the file. A parse
	// error resolves nil as today and caches nothing.
	cut := Cut{Family: key, Italic: spec.Italic && hasIt}
	src, ok := r.sources[cut]
	if !ok {
		if SharedSourceProvider != nil {
			src = SharedSourceProvider(cut, raw)
		}
		if src == nil {
			parsed, err := canvas.ParseFaceSource(raw)
			if err != nil {
				return nil
			}
			src = parsed
		}
		r.sources[cut] = src
	}
	var cpuFace canvas.Face
	switch {
	case synth:
		cpuFace = src.ObliqueFace(size, spec.Weight)
	case slant != 0:
		cpuFace = src.SlantedFace(size, spec.Weight, slant)
	default:
		cpuFace = src.Face(size, spec.Weight, spec.Italic)
	}
	// Custom fonts render at the requested weight on both backends; the GPU
	// half is nil headless.
	var gpuFace canvas.Face
	if GPUFaceProvider != nil {
		spec.SizePx = size
		spec.Oblique = synth
		spec.Slant = slant
		gpuFace = GPUFaceProvider(cut, spec, raw)
	}
	f = &canvas.DualFace{CPU: cpuFace, GPU: gpuFace}
	r.faces[fk] = f
	return f
}

// resolveItalic picks how an italic request is satisfied: a real file
// cut wins; otherwise an in-file slant axis; otherwise shear synthesis
// where permitted; otherwise upright with a once-per-family log. It
// returns the synthesis flag and the slant value (0 when unused). Pure
// function of inventory — called both optimistically and under lock.
func resolveItalic(spec canvas.FaceSpec, ok, hasIt, hasSlnt bool, minSlnt float32) (synth bool, slant float32) {
	if !spec.Italic || !ok || hasIt {
		return false, 0
	}
	if hasSlnt {
		return false, minSlnt
	}
	if canvas.ObliqueAllowed(spec.Family) {
		logSynthOnce(normKey(spec.Family))
		return true, 0
	}
	// Script/handwriting families shear into garbage: stay upright and
	// say so once, instead of synthesizing.
	logItalicMissOnce(normKey(spec.Family))
	return false, 0
}

// italicMissLogged records families already warned about a missing
// italic cut, so the hot Face path logs once per family instead of per
// glyph run.
var italicMissLogged = struct {
	mu sync.Mutex
	m  map[string]bool
}{m: map[string]bool{}}

func logItalicMissOnce(family string) {
	italicMissLogged.mu.Lock()
	defer italicMissLogged.mu.Unlock()
	if italicMissLogged.m[family] {
		return
	}
	italicMissLogged.m[family] = true
	log.Printf("fontstore: no italic cut registered for %q — slanted runs degrade to upright (fetch via DownloadItalic or pick a family with an italic cut)", family)
}

// synthLogged records families already reported as synthesizing slant,
// so the hot Face path logs once per family instead of per glyph run.
var synthLogged = struct {
	mu sync.Mutex
	m  map[string]bool
}{m: map[string]bool{}}

func logSynthOnce(family string) {
	synthLogged.mu.Lock()
	defer synthLogged.mu.Unlock()
	if synthLogged.m[family] {
		return
	}
	synthLogged.m[family] = true
	log.Printf("fontstore: no italic cut registered for %q — slanted runs shear upright outlines (fetch via DownloadItalic for true italics)", family)
}

// Has reports whether family has been registered.
func (r *FaceRegistry) Has(family string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.raw[normKey(family)]
	return ok
}

// HasItalic reports whether family's italic cut has been registered.
// Slanted runs degrade to upright without it — never nil, but never
// slanted either — so preload and pick paths consult this before
// skipping an italic fetch.
func (r *FaceRegistry) HasItalic(family string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.rawIt[normKey(family)]
	return ok
}

// RegisterBundled registers pre-loaded font bytes (e.g. from go:embed) into
// the registry. It is synchronous and requires no network call. Families
// already registered are silently skipped.
//
// The bytes are not validated: parsing all the bundled fonts took about
// 0.3 s of the browser build's start, and each parses anyway on its first
// Face call. TestBundledFontsParse in app/fonts checks the embedded files
// instead. Bytes that arrive at run time go through Register.
func (r *FaceRegistry) RegisterBundled(files map[string][]byte) {
	for family, b := range files {
		r.store(normKey(family), b, false)
	}
}

// Preload downloads and registers each family in the Curated list using
// cat and cache. All families are fetched concurrently; errors for
// individual families are silently skipped. Call this once at startup
// in a background goroutine.
func (r *FaceRegistry) Preload(ctx context.Context, cat *Catalog, cache Cache) {
	var wg sync.WaitGroup
	for _, family := range Curated {
		if ctx.Err() != nil {
			return
		}
		if r.Has(family) && r.HasItalic(family) {
			continue
		}
		family := family
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !r.Has(family) {
				b, err := cat.Download(ctx, family, cache)
				if err != nil {
					return
				}
				_ = r.Register(family, b)
			}
			// Slanted runs need the italic cut: same background fetch,
			// separately cached, silently skipped when the catalog
			// lists none for the family. Checked independently of the
			// upright cut above so a warm cache (or a concurrent
			// on-select register) can't strand a family slant-less.
			if !r.HasItalic(family) {
				if ib, err := cat.DownloadItalic(ctx, family, cache); err == nil {
					_ = r.RegisterItalic(family, ib)
				} else {
					log.Printf("fontstore: no italic cut for %q (%v)", family, err)
				}
			}
		}()
	}
	wg.Wait()
}

func normKey(s string) string {
	// lower-case only; spaces preserved so "Roboto Flex" stays distinct from "RobotoFlex"
	out := make([]byte, len(s))
	for i := range s {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}
