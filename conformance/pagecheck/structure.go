package pagecheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"math"
	"os"
	"strconv"
	"strings"

	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// This file holds the page-level composition checks that walk a materialized,
// preview-populated widget tree for cross-widget layout/style smells the
// single-widget runtime checks can't see. Each is a standalone walker so it can
// run on a synthetic hand-built tree in a test, or on a whole page via
// CheckDocument. All findings are Advisory — these encode composition taste,
// not a hard invariant.

// walk visits w and every descendant depth-first.
func walk(w core.Widget, visit func(core.Widget)) {
	if w == nil {
		return
	}
	visit(w)
	for _, c := range w.Children() {
		walk(c, visit)
	}
}

// visitManagedOpt walks the tree carrying whether any ANCESTOR id is wired —
// the sibling's hand-written half manages that whole subtree at runtime, so
// findings inside it are about scaffolding that never renders, not about
// what the user sees. The widget's own id is deliberately NOT folded in:
// a wired widget's declared children were still written by hand, and only
// an ancestor's management says otherwise. Without a sibling this degrades
// to walk: managed stays false and every check behaves exactly as before.
//
// A widget's own parts count as managed too when skipOwnParts is set (see
// ownPart): they are the widget's to build and its own tests' to judge, not
// the page author's. visitManaged is the skipOwnParts=true wrapper; all
// existing callers keep their behaviour.
func visitManaged(w core.Widget, wired map[string]bool, managed bool, visit func(core.Widget, bool)) {
	visitManagedOpt(w, wired, managed, true, visit)
}

// visitManagedOpt is visitManaged with the own-part exemption as a switch.
// Only the text-truncation check clears it in live mode: a Kanban names its
// lanes and tiles "<kanban id>.card.<column>.<key>", so with real rows every
// tile label of every Kanban (and every Tree preview row, NotificationList
// part, ...) reads as own chrome and is skipped — the exemption that exists
// for designer placeholder rows. checkTree passes skipOwnParts=false in live
// mode so real data is judged; document mode keeps skipping.
func visitManagedOpt(w core.Widget, wired map[string]bool, managed bool, skipOwnParts bool, visit func(core.Widget, bool)) {
	if w == nil {
		return
	}
	visit(w, managed)
	next := managed || wired[w.ID()]
	for _, c := range w.Children() {
		childManaged := next
		if skipOwnParts && ownPart(w, c) {
			childManaged = true
		}
		visitManagedOpt(c, wired, childManaged, skipOwnParts, visit)
	}
}

// ownPart reports whether child is a part its parent composed for itself.
// glimmer composites name their own parts "<owner id>.<part>" — a
// NotificationList builds "<id>.tree", "<id>.stack" and "<id>.empty" and
// shows only the ones its layout uses — so a child named under its parent's
// id is the parent's chrome. Page rules judge what the page's author wrote;
// a hidden layout's unused part reading as an empty container, or the
// designer preview rows seeded into a list's internal tree reading as
// clipped labels, are false findings about the widget, not the page.
func ownPart(parent, child core.Widget) bool {
	pid := parent.ID()
	return pid != "" && strings.HasPrefix(child.ID(), pid+".")
}

// CheckChipContrast flags two chip-composition smells the designer's generated
// pages fall into: a *filled* chip painted in the neutral surface tone (which
// reads as a low-contrast blob rather than a data-distinguishing pill), and a
// pill-shaped Container hand-built to look like a chip instead of using the
// Chip widget (losing its ripple, focus ring, and delete affordance).
func CheckChipContrast(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	walk(root, func(w core.Widget) {
		switch t := w.(type) {
		case *inputs.Chip:
			// A filled pill in the default (surface) tone is the "pills should
			// basically never have surface color" case: it doesn't distinguish
			// the thing it labels. Outlined default chips are fine — they carry a
			// border, not a surface fill.
			if t.ChipVariant == inputs.ChipFilled && t.Color == inputs.WidgetColorDefault {
				out = append(out, conformance.Finding{
					File: name, Rule: conformance.RuleChipContrast, Severity: conformance.Advisory,
					Message: fmt.Sprintf("chip %s is a filled pill in the default surface tone — a chip that distinguishes data reads as low-contrast this way; give it a semantic Color (Primary/Secondary/Tertiary/Error) or switch to the Outlined variant", t.ID()),
				})
			}
		case *inputs.Container:
			if pillMimicsChip(t) {
				out = append(out, conformance.Finding{
					File: name, Rule: conformance.RuleChipContrast, Severity: conformance.Advisory,
					Message: fmt.Sprintf("container %s is pill-shaped and wraps only label/icon content — this is a hand-built chip; use inputs.Chip so it keeps ripple, focus ring, delete affordance, and theme reactivity", t.ID()),
				})
			}
		}
	})
	return out
}

// pillMimicsChip reports whether a Container is a hand-rolled chip: a pill
// shape wrapping a small amount of pure display content (no nested layout
// hosts). A pill-shaped *panel* (which would hold its own containers) is left
// alone — only leaf-content pills read as chips.
func pillMimicsChip(c *inputs.Container) bool {
	if c.Base().Shape() != render.Pill {
		return false
	}
	kids := core.VisibleChildren(c.Children())
	if len(kids) == 0 || len(kids) > 3 {
		return false
	}
	for _, k := range kids {
		if _, nested := k.(*inputs.Container); nested {
			return false // a pill holding panels is a shaped panel, not a chip
		}
	}
	return true
}

// CheckRedundantNesting flags a Container whose only visible child is another
// Container painting the same background fill: the inner panel adds a redundant
// same-colour layer that could be collapsed onto its parent. A scrolling inner
// (a viewport) or a bordered/outlined inner (a deliberate visual separator) is
// left alone — those earn their nesting.
func CheckRedundantNesting(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	walk(root, func(w core.Widget) {
		outer, ok := w.(*inputs.Container)
		if !ok {
			return
		}
		kids := core.VisibleChildren(outer.Children())
		if len(kids) != 1 {
			return
		}
		inner, ok := kids[0].(*inputs.Container)
		if !ok {
			return
		}
		if !redundantWrapper(outer, inner) {
			return
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleRedundantNesting, Severity: conformance.Advisory,
			Message: fmt.Sprintf("container %s wraps a single child container %s that paints the same background fill — the inner panel is a redundant same-colour layer; merge them (move the inner's layout/padding onto the outer) unless the inner deliberately adds a border or scrolling", outer.ID(), inner.ID()),
		})
	})
	return out
}

// redundantWrapper reports whether inner is a pointless same-fill wrapper of
// outer's sole content. Both fills must be opaque and equal (a transparent
// Plain container shares no *visible* background, so it never reads as
// redundant); a scrolling or outlined inner is excused.
func redundantWrapper(outer, inner *inputs.Container) bool {
	if inner.Variant() == theme.ContainerOutlined {
		return false // border is a deliberate separator
	}
	if inner.EffectiveOverflowX() != inputs.OverflowVisible || inner.EffectiveOverflowY() != inputs.OverflowVisible {
		return false // a viewport (explicit or a fixed axis's derived scroll) earns its own layer
	}
	of, inf := outer.EffectiveFill(), inner.EffectiveFill()
	if of.A == 0 || inf.A == 0 {
		return false // transparent — no shared visible background
	}
	return of == inf
}

// CheckRaggedWidth flags a horizontal layout holding two or more sibling
// Container panels that none of them size — no stretch weight, no fixed width —
// so each sizes to its own content and the panels come out visibly unequal
// ("ragged columns"). Give each the same stretch (e.g. SetStretch(1,0)) or a
// fixed width. A row of leaf controls (a toolbar of buttons/chips) is *not*
// flagged: it legitimately hugs content; the smell is specific to peer panels.
func CheckRaggedWidth(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	walk(root, func(w core.Widget) {
		if _, ok := w.Base().LayoutEngine().(*layout.HorizontalLayout); !ok {
			return
		}
		var panels []*inputs.Container
		for _, k := range core.VisibleChildren(w.Children()) {
			if c, ok := k.(*inputs.Container); ok {
				panels = append(panels, c)
			}
		}
		if len(panels) < 2 {
			return
		}
		var ids []string
		for _, p := range panels {
			if widthSized(p) {
				return // at least one panel is sized — this isn't the ragged-columns smell
			}
			ids = append(ids, p.ID())
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleRaggedWidth, Severity: conformance.Advisory,
			Message: fmt.Sprintf("%d sibling panels (%s) in a horizontal layout set neither a stretch weight nor a fixed width — they size to their own content and read as ragged/unequal columns; give each the same stretch (SetStretch(1,0)) or a fixed width", len(panels), strings.Join(ids, ", ")),
		})
	})
	return out
}

// widthSized reports whether a widget declares an explicit horizontal size — a
// stretch weight or a pinned (Min==Max) width. An unsized widget falls back to
// its natural content width, which is what makes sibling panels ragged.
func widthSized(w core.Widget) bool {
	h := w.Base().Hints
	if h.StretchH > 0 {
		return true
	}
	return h.Max.W > 0 && h.Min.W == h.Max.W
}

// --- laid-out-tree checks ------------------------------------------------
//
// These run on the same materialized, preview-populated tree as the checks
// above, but read real Bounds() (populated by Measure+Layout in CheckDocument)
// and resolved styles — so they see geometry and contrast defects a structure-
// only walk can't. Like the others, all are Advisory heuristics.

// isVertical / isHorizontal report the widget's linear layout engine, if any. A
// stack/overlay layout is neither, so intentional overlap there is not flagged.
func isVertical(w core.Widget) bool {
	_, ok := w.Base().LayoutEngine().(*layout.VerticalLayout)
	return ok
}
func isHorizontal(w core.Widget) bool {
	_, ok := w.Base().LayoutEngine().(*layout.HorizontalLayout)
	return ok
}

// CheckWidgetOverlap flags two sibling widgets in a linear layout whose laid-out
// bounds intersect. A vertical/horizontal layout stacks its children edge to
// edge; when siblings overlap, a fixed size or a min-size hint is exceeding the
// slot the layout gave it and painting over its neighbour.
func CheckWidgetOverlap(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	walk(root, func(w core.Widget) {
		if !isVertical(w) && !isHorizontal(w) {
			return
		}
		kids := core.VisibleChildren(w.Children())
		for i := 0; i < len(kids); i++ {
			for j := i + 1; j < len(kids); j++ {
				a, b := kids[i].Bounds(), kids[j].Bounds()
				if a.Overlaps(b) {
					ov := a.Intersect(b)
					out = append(out, conformance.Finding{
						File: name, Rule: conformance.RuleWidgetOverlap, Severity: conformance.Advisory,
						Message: fmt.Sprintf("widgets %s and %s overlap by %dx%d px inside a linear layout — siblings stacked by a vertical/horizontal layout must not intersect; a fixed or min size is exceeding the slot the layout gave it", kids[i].ID(), kids[j].ID(), ov.W, ov.H),
					})
				}
			}
		}
	})
	return out
}

// CheckOffGridSpacing flags a gap between adjacent siblings in a linear layout
// that is not a whole multiple of the theme's spacing grid unit. It complements
// the source-level custom-spacing rule (which flags literal gaps passed to a
// layout constructor) by catching off-grid spacing that only shows up in the
// laid-out result — an odd-sized spacer, padding-derived slack. Only gaps within
// the spacing range (up to the largest grid rung) count, so a large distribution
// gap from a justified layout is not mistaken for a spacing literal.
func CheckOffGridSpacing(root core.Widget, name string) []conformance.Finding {
	unit := theme.Active().Tokens.SpacingBase
	if unit <= 0 {
		unit = 4 // bare unit-test theme; matches Tokens.Space's own fallback
	}
	maxGap := unit * 8 // top of the spacing scale; beyond this a gap is distribution, not spacing
	var out []conformance.Finding
	walk(root, func(w core.Widget) {
		vert, horiz := isVertical(w), isHorizontal(w)
		if !vert && !horiz {
			return
		}
		kids := core.VisibleChildren(w.Children())
		for i := 0; i+1 < len(kids); i++ {
			a, b := kids[i].Bounds(), kids[i+1].Bounds()
			gap := b.X - a.Right()
			if vert {
				gap = b.Y - a.Bottom()
			}
			if gap > 0 && gap <= maxGap && gap%unit != 0 {
				out = append(out, conformance.Finding{
					File: name, Rule: conformance.RuleOffGridSpacing, Severity: conformance.Advisory,
					Message: fmt.Sprintf("gap of %dpx between %s and %s is not a multiple of the %dpx grid unit — spacing should resolve through tk.Space(mult); an off-grid gap breaks the layout's rhythm", gap, kids[i].ID(), kids[i+1].ID(), unit),
				})
			}
		}
	})
	return out
}

// CheckTextTruncation flags text a widget paints itself — every run its
// core.TextPainter reports — that needs more width than its laid-out box
// provides and whose box is too short to wrap, so the text clips or
// ellipsizes rather than wrapping. A run with room to wrap (a box taller
// than a single line) is left alone. A TextInput's value run is exempt —
// an input scrolls its value — while its placeholder run is judged.
// Document mode keeps the historical meaning: only a widget's own parts are
// skipped (see ownPart). A hidden widget, or one under a hidden ancestor,
// is skipped too: a hidden subtree paints nothing (see hiddenInTree).
func CheckTextTruncation(root core.Widget, name string) []conformance.Finding {
	return checkTextTruncation(root, name, false)
}

// checkTextTruncation is CheckTextTruncation with the live-mode switch: in
// live mode the tree carries the page's real rows, so a widget's own parts
// are judged too (skipOwnParts=false) — the Kanban tile titles a compiled
// page actually paints. In document mode the same labels are designer
// placeholder rows and stay exempt.
func checkTextTruncation(root core.Widget, name string, live bool) []conformance.Finding {
	var out []conformance.Finding
	// No wired set: only a widget's own parts are skipped (see ownPart). A
	// label the sibling .go manages still paints, so it is still judged.
	visitManagedOpt(root, nil, false, !live, func(w core.Widget, ownChrome bool) {
		if ownChrome {
			return
		}
		// A hidden widget, or one under a hidden ancestor, paints
		// nothing, and its runs report the box no parent ever laid out
		// for it — a hidden TabView's stack pages are the live case:
		// main_page's rail stays hidden signed-out, and the tab pages
		// under it still carry their declared text. Nothing in the
		// subtree reaches the screen, so nothing in it is judged; this
		// matches CheckTextContrast, which walks core.VisibleChildren,
		// and CheckEmptyContainer's hidden exemption.
		if hiddenInTree(w) {
			return
		}
		tp, ok := w.(core.TextPainter)
		if !ok {
			return
		}
		in, isInput := w.(*inputs.TextInput)
		runs := tp.PaintedText()
		for i, run := range runs {
			if strings.TrimSpace(run.Text) == "" || run.Box.IsEmpty() {
				continue
			}
			// An input scrolls its value: a value wider than its field is
			// normal, so the value run is exempt. The value run is the
			// first run, present exactly when the field holds text (see
			// glimmer inputs/textinput_painted_text.go); Text() reports the
			// held text even for a masked field, whose first run paints the
			// mask characters, so a masked value is exempt too. The
			// placeholder only shows while the value is empty, so it is
			// never the exempt run and is always judged.
			if isInput && i == 0 && in.Text() != "" {
				continue
			}
			// run.NaturalW is the single-line natural size. A box narrower
			// than the text that also can't fit a second line will clip
			// rather than wrap.
			if run.NaturalW > run.Box.W && run.Box.H < run.NaturalH*2 {
				if _, ok := w.(*inputs.Label); ok {
					out = append(out, conformance.Finding{
						File: name, Rule: conformance.RuleTextTruncation, Severity: conformance.Advisory,
						Message: fmt.Sprintf("label %s needs %dpx for %q but its box is only %dpx wide on a single line — the text clips/ellipsizes; widen it, let it stretch, or allow wrapping", w.ID(), run.NaturalW, truncateText(run.Text, 40), run.Box.W),
					})
					continue
				}
				out = append(out, conformance.Finding{
					File: name, Rule: conformance.RuleTextTruncation, Severity: conformance.Advisory,
					Message: fmt.Sprintf("%s %s paints %q in %dpx but needs %dpx on one line — the text clips/ellipsizes; widen it, let it stretch, or shorten it", widgetKind(w), w.ID(), truncateText(run.Text, 40), run.Box.W, run.NaturalW),
				})
			}
		}
	})
	return out
}

// CheckTextContrast flags text whose resolved color falls below the WCAG
// AA contrast ratio (4.5:1) against the background it is painted on. Every
// run a widget reports through core.TextPainter is judged: the background
// is the run's own opaque fill when it paints one under its text, else the
// background threaded down the tree — each opaque container fill replaces
// it for that subtree, starting from the theme surface. Semi-transparent
// fills are skipped — compositing them is out of scope. A label the layout
// has not measured reports no run yet but still declares the colour it
// will paint; it is judged on the threaded background, as always.
func CheckTextContrast(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	flag := func(kind, id string, fg, under color.RGBA) {
		if fg.A != 0xff || under.A != 0xff {
			return
		}
		if r := contrastRatio(fg, under); r < 4.5 {
			out = append(out, conformance.Finding{
				File: name, Rule: conformance.RuleTextContrast, Severity: conformance.Advisory,
				Message: fmt.Sprintf("%s %s has a text/background contrast of %.1f:1 — below the WCAG AA minimum of 4.5:1 for body text; use a stronger On* token or shift the surface", kind, id, r),
			})
		}
	}
	var recur func(w core.Widget, bg color.RGBA)
	recur = func(w core.Widget, bg color.RGBA) {
		if c, ok := w.(*inputs.Container); ok {
			if f := c.EffectiveFill(); f.A == 0xff {
				bg = f
			}
		}
		var runs []core.TextRun
		if tp, ok := w.(core.TextPainter); ok {
			runs = tp.PaintedText()
		}
		if len(runs) > 0 {
			for _, run := range runs {
				if strings.TrimSpace(run.Text) == "" {
					continue
				}
				under := bg
				if run.Fill.A == 0xff {
					under = run.Fill
				}
				flag(widgetKind(w), w.ID(), run.Color, under)
			}
		} else if l, ok := w.(*inputs.Label); ok && strings.TrimSpace(l.Text) != "" {
			flag("label", l.ID(), l.ResolvedTextColor(), bg)
		}
		for _, ch := range core.VisibleChildren(w.Children()) {
			recur(ch, bg)
		}
	}
	recur(root, theme.Active().Tokens.Surface)
	return out
}

// wiredIDs are the widget ids the page's hand-written half looks up by ID.
//
// A .glimmer.go file DECLARES the whole surface and its sibling .go file wires
// it — that is the convention here, not a lapse. A ComboBox of assignees is
// declared `NewComboBox("assignee", []string{})` and filled with real users at
// runtime. Reading only the declaration, this rule called every one of them
// unbound: 21 findings in one sweep, each becoming a ticket nobody could ever
// action, on code that was doing exactly what the convention asks. That is
// precisely the false positive CheckUnboundView's own comment calls worse than
// a miss on an Advisory rule.
//
// A FindByID(root, "x") in the sibling is evidence that x is somebody's
// responsibility at runtime. Best-effort by design: no sibling, an unreadable
// one, or one that does not parse yields nothing and the rule behaves as it
// always did.
func wiredIDs(pageFile string) map[string]bool {
	base, ok := strings.CutSuffix(pageFile, ".glimmer.go")
	if !ok {
		return nil
	}
	// BOTH files, because wire() sits in either one. A composition-heavy widget
	// keeps Build() and wire() together in the .glimmer.go itself — bug.glimmer.go
	// declares NewComboBox("assignee", …) and looks it up again a few lines
	// later — while a page with a bigger behavioural half puts wire() in the
	// sibling. Reading only the sibling caught half of them.
	out := map[string]bool{}
	for _, f := range []string{pageFile, base + ".go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, src, 0)
		if err != nil {
			continue
		}
		collectFindByID(file, out)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// WiredIDs exposes wiredIDs for producers that walk their own trees: the
// unlabeled-input filer judges the same sibling evidence with its own
// ancestor tracking rather than borrowing the unbound-view check.
func WiredIDs(pageFile string) map[string]bool {
	return wiredIDs(pageFile)
}

// collectFindByID records every id passed to a FindByID call.
func collectFindByID(file *ast.File, out map[string]bool) {
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "FindByID" {
			return true
		}
		if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if id, err := strconv.Unquote(lit.Value); err == nil {
				out[id] = true
			}
		}
		return true
	})
}

// hiddenInTree reports whether w itself is hidden or any ancestor up to the
// root is hidden — a hidden subtree renders nothing, so emptiness there is
// not a page defect.
func hiddenInTree(w core.Widget) bool {
	for cur := w; cur != nil; {
		if !cur.Base().IsVisible() {
			return true
		}
		cur = cur.Base().Parent()
	}
	return false
}

// CheckEmptyContainer flags a Container with no visible children — it renders
// as a blank region. A container the page's hand-written half fills (a
// FindByID target in the sibling .go, the same convention CheckUnboundView
// honours) is left alone: it is declared empty on purpose. Everything else
// must either go away or explain itself with a header/empty-state message, so
// the finding names the container and points at those two resolutions.
//
// Two further containers are exempt, because neither renders empty: one that
// is hidden itself or sits under a hidden ancestor (a hidden subtree does not
// render, so nothing in it can render blank), and one with a non-nil Source()
// (the documented data-row form: its rows are stamped from the source, so zero
// children before the first page is not a defect).
func CheckEmptyContainer(root core.Widget, name string) []conformance.Finding {
	return checkEmptyContainer(root, name, false)
}

// checkEmptyContainer is CheckEmptyContainer with the live-mode switch. In
// live mode the tree was built by its own constructor, so the sibling-lookup
// excuse is retired: an empty visible container is judged by what it carries
// (a bound source) and by visibility, not by a FindByID mention in a Go file.
// Only the widget's own parts stay exempt (they are the widget's to build,
// not the page author's). In both modes a hidden container and a container
// with a data source are not reported.
func checkEmptyContainer(root core.Widget, name string, live bool) []conformance.Finding {
	var out []conformance.Finding
	if live {
		// visitManaged with a nil wired set: only own parts count as
		// managed. The sibling evidence is never consulted in live mode.
		visitManaged(root, nil, false, func(w core.Widget, managed bool) {
			c, ok := w.(*inputs.Container)
			if !ok {
				return
			}
			if managed {
				return
			}
			if len(core.VisibleChildren(c.Children())) != 0 {
				return
			}
			if c.Source() != nil {
				return
			}
			if hiddenInTree(w) {
				return
			}
			out = append(out, conformance.Finding{
				File: name, Rule: conformance.RuleEmptyContainer, Severity: conformance.Advisory,
				Message: fmt.Sprintf("container %s renders empty: bind it with SetSource, or declare it hidden in Build() and show it when it has content", c.ID()),
			})
		})
		return out
	}
	wired := wiredIDs(name)
	// visitManaged, not the live-tolerant form: a widget's own parts stay
	// exempt here even in live mode. A hidden NotificationList part really
	// is empty scaffolding (its layout shows a different part), not a page
	// defect — only text-truncation judges own parts when the tree carries
	// real data; see checkTextTruncation.
	visitManaged(root, wired, false, func(w core.Widget, managed bool) {
		c, ok := w.(*inputs.Container)
		if !ok {
			return
		}
		if len(core.VisibleChildren(c.Children())) != 0 {
			return
		}
		if c.Source() != nil {
			return
		}
		if hiddenInTree(w) {
			return
		}
		if managed || wired[c.ID()] {
			return
		}
		out = append(out, conformance.Finding{
			File: name, Rule: conformance.RuleEmptyContainer, Severity: conformance.Advisory,
			Message: fmt.Sprintf("container %s renders empty — remove it, or give it a header/empty-state message; skip only when the sibling .go fills it by ID", c.ID()),
		})
	})
	return out
}

// IsCollectionView reports whether w is a collection widget — one that takes
// rows from a source rather than sinking a single value. Tree/Table/List
// (all *inputs.Tree) take rows from a Source or a Root; a ComboBox takes its
// options from a source or a static list. The unbound-collection check and
// the record inspector's value-sink rule share this predicate: a collection
// with no declared input is excused from "Bind field", not flagged for it.
func IsCollectionView(w core.Widget) bool {
	switch w.(type) {
	case *inputs.Tree, *inputs.ComboBox:
		return true
	}
	return false
}

// CheckUnboundView flags a collection widget with no data source and no static
// content — it renders as an empty region. Tree/Table/List (all *inputs.Tree)
// need a Source or a Root; a ComboBox needs a source or options. SelectableList
// is intentionally left out: it has no exported static-options getter, so a list
// populated with static options couldn't be told apart from a truly empty one,
// and a false "unbound" on a populated list is worse than a miss on an Advisory
// rule.
func CheckUnboundView(root core.Widget, name string) []conformance.Finding {
	return checkUnboundView(root, name, false)
}

// checkUnboundView is CheckUnboundView with the live-mode switch. In live
// mode the tree was built by its own constructor, so the sibling-lookup
// excuse is retired: an option-less collection with no source is judged by
// what it carries (source, root, options) and by visibility, not by a
// FindByID mention in a Go file. A template id stays exempt (a placeholder
// no user ever sees), as do the widget's own parts. In both modes a hidden
// collection is not reported.
func checkUnboundView(root core.Widget, name string, live bool) []conformance.Finding {
	var out []conformance.Finding
	if live {
		flag := func(id, kind string, managed bool, w core.Widget) {
			if managed {
				return
			}
			// A template id is an instantiation pattern, not a widget: "{ID}-op"
			// is cloned per row and filled under its constructed id, so the
			// headless check materializes a placeholder no user ever sees.
			if strings.Contains(id, "{") {
				return
			}
			if hiddenInTree(w) {
				return
			}
			out = append(out, conformance.Finding{
				File: name, Rule: conformance.RuleUnboundView, Severity: conformance.Advisory,
				Message: fmt.Sprintf("%s %s has no data source and no content: bind it with SetSource in bindData(), or give it static rows/options", kind, id),
			})
		}
		// visitManaged with a nil wired set: only own parts count as managed.
		// The sibling evidence is never consulted in live mode.
		visitManaged(root, nil, false, func(w core.Widget, managed bool) {
			if !IsCollectionView(w) {
				return
			}
			switch t := w.(type) {
			case *inputs.Tree:
				if t.Source() == nil && t.Root() == nil {
					flag(t.ID(), "collection", managed, w)
				}
			case *inputs.ComboBox:
				if !t.HasSource() && len(t.Options()) == 0 {
					flag(t.ID(), "combobox", managed, w)
				}
			}
		})
		return out
	}
	var outDoc []conformance.Finding
	wired := wiredIDs(name)
	flag := func(id, kind string, managed bool, w core.Widget) {
		// Declared empty on purpose: the page's hand-written half fills it —
		// or manages the whole section above it (a section the sibling looks
		// up to rebuild has no declared child that ever renders: the ThemePage
		// font combos lived under such a section and filed fifteen tickets
		// for scaffolding). Either way there is nothing on screen to fix.
		if managed || wired[id] {
			return
		}
		// A template id is an instantiation pattern, not a widget: "{ID}-op"
		// is cloned per row and filled under its constructed id, so the
		// headless check materializes a placeholder no user ever sees.
		if strings.Contains(id, "{") {
			return
		}
		if hiddenInTree(w) {
			return
		}
		outDoc = append(outDoc, conformance.Finding{
			File: name, Rule: conformance.RuleUnboundView, Severity: conformance.Advisory,
			Message: fmt.Sprintf("%s %s has no data source and no content — an unbound collection renders empty; bind it with SetSource or give it static rows/options", kind, id),
		})
	}
	// visitManaged, not the live-tolerant form: same reasoning as
	// CheckEmptyContainer — a widget's own parts stay exempt even in live
	// mode, where a hidden part is still scaffolding rather than an unbound
	// collection the page left empty.
	visitManaged(root, wired, false, func(w core.Widget, managed bool) {
		if !IsCollectionView(w) {
			return
		}
		switch t := w.(type) {
		case *inputs.Tree:
			if t.Source() == nil && t.Root() == nil {
				flag(t.ID(), "collection", managed, w)
			}
		case *inputs.ComboBox:
			if !t.HasSource() && len(t.Options()) == 0 {
				flag(t.ID(), "combobox", managed, w)
			}
		}
	})
	return outDoc
}

// contrastRatio is the WCAG 2.x contrast ratio between two opaque colors.
func contrastRatio(a, b color.RGBA) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// relLuminance is the WCAG relative luminance of an opaque color.
func relLuminance(c color.RGBA) float64 {
	return 0.2126*linearize(c.R) + 0.7152*linearize(c.G) + 0.0722*linearize(c.B)
}

// linearize converts one 8-bit sRGB channel to linear light for luminance.
func linearize(v uint8) float64 {
	s := float64(v) / 255
	if s <= 0.03928 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// widgetKind is the widget's type name in lower case ("button", "chip",
// "tree"), for messages that name the kind of widget a finding is about.
func widgetKind(w core.Widget) string {
	t := fmt.Sprintf("%T", w)
	t = strings.TrimPrefix(t, "*")
	if i := strings.LastIndexByte(t, '.'); i >= 0 {
		t = t[i+1:]
	}
	return strings.ToLower(t)
}

// truncateText shortens s to n runes with an ellipsis, for messages.
func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
