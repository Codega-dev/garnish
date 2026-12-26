// Package runtime holds the conformance checks that construct and drive a
// widget rather than parse its source: purity (Measure/Draw must not mutate
// observable state), field-fuzz (field extremes must not panic), catalog
// completeness against the live registry, and the min-size floor. Because they
// instantiate widgets, they import the glimmer widget packages and so pull in
// Ebiten's cgo — which is exactly why they live apart from the base
// conformance package. Headless, no-cgo consumers (the mci sweep, the RL
// scorer) import only base conformance and never link this package; garnish CI
// and the dev-box RL harness import both.
//
// The single-widget entry points (CheckPurity, CheckFieldFuzz) are written to
// score one generated widget for the RL reward harness; the …All wrappers run
// them over every registered widget for CI.
//
// **invariant:** every Finding this package returns carries a Rule drawn from
// the conformance.Rule* constants and a File:Line locating the widget's
// constructor (or "catalog:<Name>" when the source isn't scanned).
package runtime

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"example.com/garnish/app/widgetschema"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/canvas"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/gpu"
	"github.com/ricochet2200/glimmer/render"

	"github.com/hajimehoshi/ebiten/v2"
)

const guardW, guardH = 400, 300

// RunAll runs every runtime check over cfg and returns their findings. garnish
// CI merges this with conformance.RunAll (the static suite); the two share the
// Finding type so the caller reports them as one stream.
func RunAll(cfg conformance.Config) []conformance.Finding {
	var out []conformance.Finding
	out = append(out, CheckPurityAll(cfg)...)
	out = append(out, CheckFieldFuzzAll(cfg)...)
	out = append(out, CheckCatalogCompleteness(cfg)...)
	out = append(out, CheckMinSizeFloor(cfg)...)
	out = append(out, CheckClaimsOfferedHeight(cfg)...)
	out = append(out, CheckClippingAll(cfg)...)
	return out
}

// CheckPurityAll runs the purity guard over every registered widget. Requires
// the catalog to be populated (CI blank-imports the widget packages).
func CheckPurityAll(cfg conformance.Config) []conformance.Finding {
	loc := conformance.ConstructorLocations(cfg)
	var out []conformance.Finding
	for _, e := range glimcat.All() {
		if e.New == nil || cfg.Exempt(conformance.RulePurity, e.Name) {
			continue
		}
		w, ok, starterErr := constructSafe(e, "purity-"+e.Name)
		if starterErr != nil {
			out = append(out, starterFinding(conformance.RulePurity, conformance.Blocking, e, starterErr, loc)...)
			continue
		}
		if !ok {
			continue
		}
		out = append(out, stampLoc(CheckPurity(w, e.AllFields()), e, loc)...)
	}
	return out
}

// constructWithStarter builds a catalog widget the way every host now does:
// e.New(id), then glimmer's catalog.ApplyStarter (the widget's Starter
// content — e.g. BadgeOverlay's bell host), then core.PreviewTree for sample
// content. A panic in any of those is recovered into a *constructPanic error
// (callers skip the widget, as before); an ApplyStarter failure (unknown
// Starter field or child) is any other error, which callers report. A widget
// with no registry entry (test fixtures) skips the Starter step.
func constructWithStarter(e glimcat.Widget, id string) (w core.Widget, err error) {
	defer func() {
		if r := recover(); r != nil {
			w, err = nil, &constructPanic{msg: fmt.Sprintf("constructing %s (%s): %v", e.Name, e.Constructor, r)}
		}
	}()
	w = e.New(id)
	if _, registered := glimcat.Get(e.Name); registered {
		if err := glimcat.ApplyStarter(w, e.Name); err != nil {
			return nil, err
		}
	}
	core.PreviewTree(w)
	return w, nil
}

// constructPanic marks a recovered panic from the constructor, ApplyStarter or
// PreviewTree: the widget is unmeasurable headless, which callers skip rather
// than report (widget soundness is covered by glimmer's own tests).
type constructPanic struct{ msg string }

func (p *constructPanic) Error() string { return p.msg }

// starterError returns err unless it is a recovered construction panic, which
// is a skip (nil), not a Starter failure to report.
func starterError(err error) error {
	var p *constructPanic
	if errors.As(err, &p) {
		return nil
	}
	return err
}

// starterFinding turns a Starter error (unknown field or child) into a finding
// so a broken Starter is reported, not swallowed. It carries the widget's
// constructor location and the rule's own severity.
func starterFinding(rule string, sev conformance.Severity, e glimcat.Widget, err error, loc map[string]conformance.SrcLoc) []conformance.Finding {
	return stampLoc([]conformance.Finding{{
		Rule: rule, Severity: sev,
		Message: fmt.Sprintf("widget %s (%s) cannot be built with its Starter: %v", e.Name, e.Constructor, err),
	}}, e, loc)
}

// constructSafe builds a widget through constructWithStarter. A panicking
// constructor is recovered and reported as ok=false rather than crashing the
// whole suite. A Starter error is returned separately so callers report it as
// a finding instead of skipping the widget silently.
func constructSafe(e glimcat.Widget, id string) (w core.Widget, ok bool, starterErr error) {
	w, err := constructWithStarter(e, id)
	if err != nil {
		return nil, false, starterError(err)
	}
	return w, true, nil
}

// CheckPurity verifies the core/layout invariant "Measure must be pure" and its
// Draw twin: neither Measure nor Draw may mutate observable widget state
// (bounds, children, or catalog field values), and neither may panic at default
// state. Reusable as an RL reward term on a single constructed widget.
//
// Observable state is scoped to the catalog's public fields + bounds + children
// — a widget caching a computed size in a private field is fine; mutating a
// designer-visible field or a child's bounds is the bug this catches.
func CheckPurity(w core.Widget, fields []glimcat.FieldSpec) []conformance.Finding {
	if w == nil {
		return nil
	}
	w.Layout(render.Rect{W: guardW, H: guardH})
	s0 := snapshot(w, fields)

	// Measure purity — no GPU needed.
	if msg, real := safeRun(func() {
		w.Measure(render.Constraints{MaxW: guardW, MaxH: guardH})
		w.Measure(render.Constraints{MaxW: guardW, MaxH: guardH})
	}); real {
		return []conformance.Finding{{Rule: conformance.RulePurity, Severity: conformance.Blocking, Message: "panic during Measure at default state: " + msg}}
	}
	var out []conformance.Finding
	if sM := snapshot(w, fields); sM != s0 {
		out = append(out, conformance.Finding{Rule: conformance.RulePurity, Severity: conformance.Blocking,
			Message: "Measure mutated observable state (must be pure):\n    before: " + s0 + "\n    after:  " + sM})
		s0 = sM // re-baseline so the Draw check reports only Draw's delta
	}

	// Draw purity — needs an Ebiten image; self-skip where Ebiten is unavailable.
	img, ok := newGuardImage()
	if !ok {
		return out
	}
	if msg, real := safeRun(func() { w.Draw(img); w.Draw(img) }); real {
		return append(out, conformance.Finding{Rule: conformance.RulePurity, Severity: conformance.Blocking, Message: "panic during Draw at default state: " + msg})
	}
	if sD := snapshot(w, fields); sD != s0 {
		out = append(out, conformance.Finding{Rule: conformance.RulePurity, Severity: conformance.Blocking,
			Message: "Draw mutated observable state (must be a pure render):\n    before: " + s0 + "\n    after:  " + sD})
	}
	return out
}

// CheckFieldFuzzAll runs the field-fuzz guard over every registered widget.
func CheckFieldFuzzAll(cfg conformance.Config) []conformance.Finding {
	loc := conformance.ConstructorLocations(cfg)
	var out []conformance.Finding
	for _, e := range glimcat.All() {
		if e.New == nil || cfg.Exempt(conformance.RuleFieldFuzz, e.Name) {
			continue
		}
		w, ok, starterErr := constructSafe(e, "fuzz-"+e.Name)
		if starterErr != nil {
			out = append(out, starterFinding(conformance.RuleFieldFuzz, conformance.Blocking, e, starterErr, loc)...)
			continue
		}
		if !ok {
			continue
		}
		out = append(out, stampLoc(CheckFieldFuzz(w, e.AllFields()), e, loc)...)
	}
	return out
}

// CheckFieldFuzz drives each catalog field to type-appropriate extremes (-1,
// huge, NaN/Inf, empty/long strings) and requires that Layout+Measure+Draw never
// panic. This is the generic enforcement of every "clamped to […]" invariant:
// a missing clamp surfaces as an index-out-of-range or non-finite-geometry
// panic. Each field is restored to its original value before the next, so a
// panic is attributed to one field. Reusable as an RL reward term.
func CheckFieldFuzz(w core.Widget, fields []glimcat.FieldSpec) []conformance.Finding {
	if w == nil {
		return nil
	}
	img, hasImg := newGuardImage()
	var out []conformance.Finding
	for _, f := range fields {
		if f.Set == nil || f.Get == nil {
			continue
		}
		vals := fuzzValues(f)
		if len(vals) == 0 {
			continue
		}
		orig := f.Get(w)
		for _, v := range vals {
			if !trySet(f, w, v) {
				continue // harness type mismatch, not a widget bug
			}
			// Layout+Measure+Draw: many clamp invariants are "clamped before
			// draw", so the out-of-range access surfaces at Draw. Draw is cheap
			// here (its Ebiten commands panic on flush and are recovered).
			if msg, real := safeRun(func() {
				w.Layout(render.Rect{W: guardW, H: guardH})
				w.Measure(render.Constraints{MaxW: guardW, MaxH: guardH})
				if hasImg {
					w.Draw(img)
				}
			}); real {
				out = append(out, conformance.Finding{Rule: conformance.RuleFieldFuzz, Severity: conformance.Blocking,
					Message: fmt.Sprintf("panic when %s = %v — missing clamp/validation: %s", f.Name, v, msg)})
			}
		}
		trySet(f, w, orig) // restore before fuzzing the next field
	}
	return out
}

// fuzzValues returns extreme values matching f's type, coerced to the field's
// concrete Go type (via the Default's dynamic type, so named int/float/string
// types work). Color/Enum/Func fields are skipped — their values are
// type-specific, low-signal, and easy to game.
func fuzzValues(f glimcat.FieldSpec) []any {
	var raw []any
	switch f.Type {
	case glimcat.FieldInt:
		// Kept modest: a field used as a grid dimension allocates O(n) or
		// O(n²), so a huge value OOMs the harness rather than testing a clamp.
		// -1 and 1000 catch the index-out-of-range and missing-upper-clamp bugs.
		raw = []any{-1, 0, 1000}
	case glimcat.FieldFloat:
		raw = []any{-1.0, 0.0, 1e4, math.NaN(), math.Inf(1), math.Inf(-1)}
	case glimcat.FieldBool:
		raw = []any{true, false}
	case glimcat.FieldString, glimcat.FieldIcon:
		// An icon name is a string; an unknown one must resolve to "no glyph"
		// rather than panic, so it fuzzes on the same values.
		raw = []any{"", strings.Repeat("x", 512), "a\nb\tc"}
	default:
		return nil
	}
	out := make([]any, 0, len(raw))
	for _, x := range raw {
		if f.Default == nil {
			out = append(out, x)
			continue
		}
		if v, ok := widgetschema.ConvertLike(f.Default, x); ok {
			out = append(out, v)
		}
	}
	return out
}

// trySet calls f.Set, recovering a type-assertion panic from the harness
// passing a value the setter doesn't expect (returns false — not a widget bug).
func trySet(f glimcat.FieldSpec, w core.Widget, v any) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	f.Set(w, v)
	return true
}

// snapshot stringifies the observable state Measure/Draw must not mutate: bounds,
// children (id + bounds), and every readable non-Func catalog field.
func snapshot(w core.Widget, fields []glimcat.FieldSpec) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "bounds=%v", w.Bounds())
	for _, ch := range w.Children() {
		if ch == nil {
			continue
		}
		fmt.Fprintf(&sb, " child:%s=%v", ch.ID(), ch.Bounds())
	}
	for _, f := range fields {
		if f.Get == nil || f.Type == glimcat.FieldFunc {
			continue
		}
		fmt.Fprintf(&sb, " %s=%v", f.Name, f.Get(w))
	}
	return sb.String()
}

// safeRun runs fn, recovering panics. realPanic is true only for a genuine bug —
// the Ebiten "outside a game loop" panics (command queue flush, ReadPixels) are
// expected here and reported as realPanic=false.
func safeRun(fn func()) (msg string, realPanic bool) {
	defer func() {
		if r := recover(); r != nil {
			s := fmt.Sprint(r)
			if isEbitenLoopPanic(s) {
				return
			}
			msg, realPanic = s, true
		}
	}()
	fn()
	return
}

func isEbitenLoopPanic(s string) bool {
	return strings.Contains(s, "command queue") ||
		strings.Contains(s, "delayed commands") ||
		strings.Contains(s, "ReadPixels")
}

// newGuardImage creates the offscreen Surface target, recovering if Ebiten is
// unavailable in the current environment (ok=false → callers skip the Draw leg).
func newGuardImage() (img canvas.Surface, ok bool) {
	defer func() {
		if recover() != nil {
			img, ok = nil, false
		}
	}()
	return gpu.NewEbitenSurface(ebiten.NewImage(guardW, guardH)), true
}

// stampLoc fills File/Line on runtime findings from the widget's constructor
// location (or "catalog:<Name>" when the source isn't scanned).
func stampLoc(findings []conformance.Finding, e glimcat.Widget, loc map[string]conformance.SrcLoc) []conformance.Finding {
	file, line := "catalog:"+e.Name, 0
	if l, ok := loc[e.Constructor]; ok {
		file, line = l.File, l.Line
	}
	for i := range findings {
		findings[i].File, findings[i].Line = file, line
	}
	return findings
}
