// Package pagecheck runs conformance checks on a whole composed page — a
// materialized .glimmer.go document — rather than on a single widget in
// isolation. It is the page-level counterpart to conformance/runtime: it
// parses a document, builds its live widget tree the same way the designer
// and the generated app do (cards.Materialize), populates its data-driven
// widgets with representative sample rows (core.PreviewTree), lays the tree
// out at a realistic page size, and walks it for layout and composition
// defects: containment escapes (clipping) plus the cross-widget composition
// smells in structure.go (surface-toned pills, redundant same-fill nesting,
// ragged unsized columns).
//
// It lives apart from conformance/runtime because it depends on the whole
// garnish materialization stack (catalog, goread, pages), which the widget-
// level runtime checks deliberately avoid. Nothing under conformance/ imports
// this package, so there is no cycle.
//
// **invariant:** every Finding carries the source .glimmer.go path (or the
// document name) in File and names the offending widget by ID in Message, so a
// developer can jump from the finding to the widget that misbehaves.
package pagecheck

import (
	"fmt"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// DefaultPageW/H is a realistic page/dialog canvas. Clipping surfaces when a
// fixed region is too small for its (now populated) content — so the tree is
// laid out at a concrete size rather than its unconstrained natural size,
// where nothing would ever overflow.
const (
	DefaultPageW = 1000
	DefaultPageH = 700
)

// layoutRoot gives a root the page, capped on each axis by the maximum the
// root itself declares, which is what any host layout does.
func layoutRoot(root core.Widget, w, h int) {
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	lw, lh := w, h
	if b := root.Base(); b != nil {
		if maxW := b.Hints.Max.W; maxW > 0 && maxW < lw {
			lw = maxW
		}
		if maxH := b.Hints.Max.H; maxH > 0 && maxH < lh {
			lh = maxH
		}
	}
	root.Layout(render.Rect{X: 0, Y: 0, W: lw, H: lh})
}

// CheckDocument materializes doc, previews it, lays it out at w×h, and returns
// a clipping finding for the first child whose bounds escape its parent.
// Returns nil when the document's root type has no catalog entry (nothing to
// build) or when materialization/layout panics — a page that can't be built
// headless is not a clipping result.
func CheckDocument(reg *catalog.Registry, doc *models.Document, name string, w, h int) []conformance.Finding {
	var root core.Widget
	if !guard(func() { root = cards.Materialize(reg, doc) }) || root == nil {
		return nil
	}
	// The findings are plain values, so nothing outlives this call that needs
	// the tree; see unmount.
	defer unmount(root)
	guard(func() { core.PreviewTree(root) })

	if !guard(func() {
		layoutRoot(root, w, h)
	}) {
		return nil
	}

	return checkTree(root, name, w, h, false)
}

// CheckWidget judges the compiled page with its real rows; a page's own
// test calls it with the widget NewX() returns.
//
// Unlike CheckDocument it takes an already-built widget: no materialize, no
// PreviewTree. The widget was built by its own constructor with its data
// bound, so the page rules see the page's own SetSource rows rather than
// designer placeholder rows, and every hidden tab and collapsed section is
// selected, relaid out and judged (see eachState).
func CheckWidget(root core.Widget, name string, w, h int) []conformance.Finding {
	if root == nil {
		return nil
	}
	if !guard(func() {
		layoutRoot(root, w, h)
	}) {
		return nil
	}
	return checkTree(root, name, w, h, true)
}

// checkTree runs the page checks over an already laid-out tree, once per UI
// state (the current state plus every hidden tab and collapsed section via
// eachState, each relaid out at w×h before judging). live selects the live
// (compiled-page) variant of the checks that differ by mode; document mode
// keeps the historical behaviour exactly. A finding from a non-default
// state carries a (tab "<label>") suffix on its message; a finding whose
// Rule and Message equal one already collected (an identical widget judged
// reachable in several states) is reported once.
func checkTree(root core.Widget, name string, w, h int, live bool) []conformance.Finding {
	relayout := func() {
		guard(func() {
			layoutRoot(root, w, h)
		})
	}
	var out []conformance.Finding
	seen := map[string]bool{}
	run := func(state string) {
		var cur []conformance.Finding
		if escaped := firstEscape(root); escaped != "" {
			cur = append(cur, conformance.Finding{
				File: name, Line: 0, Rule: conformance.RuleClipping, Severity: conformance.Advisory,
				Message: fmt.Sprintf("page clipping at %dx%d: %s — a fixed region is too small for its content (widen it, let it stretch, or make it scroll)", w, h, escaped),
			})
		}
		// Composition heuristics over the laid-out tree.
		// Each guards its own walk so a panic in one widget's introspection can't
		// sink the others.
		guard(func() { cur = append(cur, CheckChipContrast(root, name)...) })
		guard(func() { cur = append(cur, CheckRedundantNesting(root, name)...) })
		guard(func() { cur = append(cur, CheckRaggedWidth(root, name)...) })
		guard(func() { cur = append(cur, CheckWidgetOverlap(root, name)...) })
		guard(func() { cur = append(cur, CheckOffGridSpacing(root, name)...) })
		guard(func() { cur = append(cur, checkTextTruncation(root, name, live)...) })
		guard(func() { cur = append(cur, CheckTextContrast(root, name)...) })
		// A file judged live is judged once, on the built widget: the
		// empty-container and unbound-view slots of a file with a live
		// builder are skipped in document mode and judged only by the
		// live sweep over the constructor-built tree.
		if !live {
			if _, _, ok := liveBuilderForFile(name); ok {
			} else {
				guard(func() { cur = append(cur, checkUnboundView(root, name, live)...) })
				guard(func() { cur = append(cur, checkEmptyContainer(root, name, live)...) })
			}
		} else {
			guard(func() { cur = append(cur, checkUnboundView(root, name, live)...) })
			guard(func() { cur = append(cur, checkEmptyContainer(root, name, live)...) })
		}
		guard(func() { cur = append(cur, CheckTouchingButtons(root, name)...) })
		// Button emphasis and icon use (buttonrules.go).
		guard(func() { cur = append(cur, CheckSinglePrimary(root, name)...) })
		guard(func() { cur = append(cur, CheckActionRun(root, name)...) })
		guard(func() { cur = append(cur, CheckIconFirstAction(root, name)...) })
		guard(func() { cur = append(cur, CheckIconNeedsLabel(root, name)...) })
		guard(func() { cur = append(cur, CheckIconButtonTooltip(root, name)...) })
		guard(func() { cur = append(cur, checkButtonAreaBudget(root, name, w*h)...) })
		// Live icon and glyph checks (iconglyph.go): names and runes that
		// only exist on the built tree, not in source literals.
		guard(func() { cur = append(cur, CheckIconUnresolved(root, name)...) })
		guard(func() { cur = append(cur, CheckUndrawableText(root, name)...) })
		// Row alignment (rowalignment.go): over the laid-out tree, in every
		// state the sweep visits, like every other check in this list.
		guard(func() { cur = append(cur, CheckRowAlignment(root, name)...) })
		for _, f := range cur {
			key := f.Rule + "\x00" + f.Message
			if seen[key] {
				continue
			}
			seen[key] = true
			if state != "" {
				f.Message += fmt.Sprintf(" (tab %q)", state)
			}
			out = append(out, f)
		}
	}
	eachState(root, relayout, run)
	return out
}

// CheckGlimmerFile parses a .glimmer.go file and checks the document it
// declares. Each file gets a fresh registry so goread can register the file's
// own receiver root type without leaking across files.
func CheckGlimmerFile(path string, w, h int) ([]conformance.Finding, error) {
	reg := catalog.New()
	// Resolve project widgets (cards.NewX constructors) the way the live
	// app does — a bare catalog can only parse glimmer built-ins, so files
	// referencing project widgets would skip here while rendering live.
	projectwidgets.RegisterAll(reg)
	// Lenient: a page embedding a same-package project widget (pages calling
	// bare NewDataSourcePicker, NewDesigner, …) still parses — the widget
	// becomes an opaque placeholder this process cannot construct, and the
	// rest of the page checks normally. A checker cannot import the page
	// package for the real constructor without an import cycle.
	doc, err := goread.ParseLenient(path, reg)
	if err != nil {
		return nil, err
	}
	return CheckDocument(reg, doc, path, w, h), nil
}

// firstEscape describes the first child whose bounds escape its parent, or ""
// when every visible child is contained — the one-line form a Finding carries.
// The full list (with the rectangles, which a picture of the defect needs) is
// Escapes; a finding names only the first because a single escape usually
// cascades into its siblings and listing all of them buries the cause.
func firstEscape(root core.Widget) string {
	if esc := Escapes(root); len(esc) > 0 {
		return esc[0].Describe()
	}
	return ""
}

// unmount tears down a tree this package built for one headless pass.
//
// Invariant: every function here that materializes a tree unmounts it before
// returning. A widget whose style carries theme tokens subscribes to theme
// changes when it is built, and glimmer holds that subscription — and through
// it the widget, its subtree and its cache layers — until core.FireUnmount
// cancels it. A tree that is only dropped is therefore never collected: each
// rendered page stayed live, which is how one test binary reached 5.9 GB.
// Guarded like every other step, because a widget built for a live game loop
// can panic in its teardown headless too.
func unmount(root core.Widget) {
	guard(func() { core.FireUnmount(root) })
}

// guard runs fn and reports whether it completed without panicking. Headless
// materialization/layout of a widget built for a live game loop can panic in
// the graphics layer; such a panic means "not checkable here", not a defect.
func guard(fn func()) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	fn()
	return true
}
