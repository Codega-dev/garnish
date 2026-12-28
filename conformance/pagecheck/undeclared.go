package pagecheck

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// documentDrivenTypes lists the widget types whose content is a document the
// user edits or reads, and so is not declared child-by-child in a
// .glimmer.go file: the designer canvas, the materialized glimmer view, a
// doc or wiki body (the editor), and a chat transcript. Their subtrees are
// built from the document itself, not from Build() statements, so the
// undeclared-running check never walks below them. Only the types the cards
// sweep actually meets belong here — a type that never appears in a swept
// tree adds nothing. An entry whose type no longer exists is caught by
// TestDocumentDrivenTypesStillExist, which fails on a stale entry.
var documentDrivenTypes = map[string]string{
	"*widgets.Canvas":    "the designer canvas",
	"*cards.GlimmerView": "the materialized glimmer view",
	"*editors.Editor":    "a doc or wiki body",
	"*inputs.Chat":       "a chat transcript",
}

// isDocumentDriven reports whether w is one of the document-driven types in
// documentDrivenTypes.
func isDocumentDriven(w core.Widget) bool {
	if w == nil {
		return false
	}
	_, ok := documentDrivenTypes[fmt.Sprintf("%T", w)]
	return ok
}

// isSourceWidget reports whether w takes its rows from a data source: it is
// one of the widgets glimmer gives a Source() seam, and that source is
// bound. The check walks nothing below such a widget, because rows differ
// by nature between a running page and a preview. The type switch is
// exhaustive over the Source() seams glimmer ships; a future source-backed
// widget must be added here, and the sweep's backlog is the tripwire that
// notices a missing entry.
func isSourceWidget(w core.Widget) bool {
	switch t := w.(type) {
	case *inputs.Tree:
		return t.Source() != nil
	case *inputs.Kanban:
		return t.Source() != nil
	case *inputs.Timeline:
		return t.Source() != nil
	case *inputs.NotificationList:
		return t.Source() != nil
	case *inputs.Stepper:
		return t.Source() != nil
	case *inputs.TabView:
		return t.Source() != nil
	case *inputs.ComboBox:
		return t.Source() != nil
	case *inputs.SelectableList:
		return t.Source() != nil
	case *inputs.ButtonGroup:
		return t.Source() != nil
	case *inputs.Container:
		return t.Source() != nil
	case *inputs.PropertyGrid:
		return t.Source() != nil
	case *inputs.Chat:
		return t.Source() != nil
	case *charts.Chart:
		return t.Source() != nil
	default:
		return false
	}
}

// CheckUndeclaredRunning compares the constructor-built tree against the
// designer's preview of the same file, reporting the shapes
// CheckPreviewParity deliberately skips: widgets the running tree has that
// the file does not declare. It builds the preview the same way
// CheckPreviewParity does (cards.Materialize) and reports, under the
// undeclared-running rule, one Advisory finding per:
//
//   - a running-only widget: an id in the constructor-built tree that the
//     preview does not have;
//   - extra children: a widget whose id is in both trees and that has more
//     direct children in the constructor-built tree than in the preview; the
//     finding names the parent id and the extra children by id, or by type
//     where they have no id;
//   - a Go cell builder: a table or list (an *inputs.Tree) whose id is in
//     both trees and whose cell-builder callback (Tree.CellFor, the field
//     SetCellFor installs) is set in the constructor-built tree and not set
//     in the preview. Comparing with the preview, not with nil, keeps a
//     callback a glimmer widget installs on itself out of the findings.
//
// The check never walks below a widget that takes its rows from a data
// source (Tree, Table, List, Kanban and any other widget glimmer gives a
// source to): rows differ by nature between a running page and a preview,
// and how their cells are made is what the third finding judges. It never
// walks below a type in documentDrivenTypes, skips ids ending in _tooltip
// (materializer scaffolding), and reports nothing when the preview is nil
// or a walk panics, like CheckPreviewParity.
func CheckUndeclaredRunning(compiled core.Widget, doc *models.Document, reg *catalog.Registry, name string) []conformance.Finding {
	var preview core.Widget
	if !guard(func() { preview = cards.Materialize(reg, doc) }) || preview == nil {
		return nil
	}
	defer unmount(preview)
	compiledByID := indexByID(compiled)
	previewByID := indexByID(preview)
	if compiledByID == nil || previewByID == nil {
		return nil
	}
	// The constructor-built root is the card itself, whose id is the
	// card's own (e.g. "access-request-card"), while the preview root is
	// a shell carrying the document's root id ("accessRequestCard"):
	// preview-parity's root handling never compares the root's type, and
	// the same aliasing applies here — the compiled root is in both
	// trees under the document's root id, so its id is never reported
	// as running-only. Its children are judged normally.
	// Pass 1: collect every running-only id in walkable territory, so
	// extra-children findings never count one again.
	runningOnly := map[string]bool{}
	var walk func(cw core.Widget)
	walk = func(cw core.Widget) {
		if cw == nil {
			return
		}
		if isDocumentDriven(cw) {
			return
		}
		if cw != compiled {
			if id := cw.ID(); id != "" && !strings.HasSuffix(id, "_tooltip") {
				if _, inPreview := previewByID[id]; !inPreview {
					runningOnly[id] = true
				}
			}
		}
		if isSourceWidget(cw) {
			return
		}
		for _, child := range fullChildren(cw) {
			walk(child)
		}
	}
	walk(compiled)

	var out []conformance.Finding
	for id := range runningOnly {
		out = append(out, conformance.Finding{
			File: name, Line: 0, Rule: conformance.RuleUndeclaredRunning, Severity: conformance.Advisory,
			Message: fmt.Sprintf("widget %s: the running page has it but the file does not declare it; declare the widget in Build() (hidden with SetVisible(false) when it is only sometimes shown)", id),
		})
	}
	// Pass 2: extra children and Go cell builders, for widgets in both trees.
	// The compiled root is judged against the preview root (the shell),
	// not by its own id.
	judged := map[string]bool{}
	var judge func(cw core.Widget)
	judge = func(cw core.Widget) {
		if cw == nil {
			return
		}
		if isDocumentDriven(cw) {
			return
		}
		var pw core.Widget
		var inPreview bool
		if cw == compiled {
			pw, inPreview = preview, true
		} else {
			pw, inPreview = previewByID[cw.ID()]
		}
		if inPreview && !judged[cw.ID()] {
			judged[cw.ID()] = true
			reportSelf(cw, pw, name, runningOnly, &out)
		}
		if isSourceWidget(cw) {
			return
		}
		for _, child := range fullChildren(cw) {
			judge(child)
		}
	}
	judge(compiled)
	// Sort for deterministic output.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Message < out[j].Message })
	return out
}

// reportSelf judges one widget that is in both trees: extra direct children
// against its preview counterpart, and (for a table or list) a cell-builder
// callback set only in the constructor-built tree. runningOnly holds the
// ids already reported as running-only, so extra-children findings do not
// count them a second time.
func reportSelf(cw core.Widget, pw core.Widget, name string, runningOnly map[string]bool, out *[]conformance.Finding) {
	id := cw.ID()
	if id == "" || strings.HasSuffix(id, "_tooltip") {
		return
	}
	// Extra direct children, by multiset difference of child identity:
	// a preview child is matched by id when it has one, else by type.
	// Extra children already reported as running-only are not counted.
	// A data-source widget's direct children are rows, not declared
	// children, so they are never counted as extra.
	var extra []string
	if !isSourceWidget(cw) {
		extra = extraChildren(cw, pw)
		extra = filterReported(extra, runningOnly)
	}
	if len(extra) > 0 {
		*out = append(*out, conformance.Finding{
			File: name, Line: 0, Rule: conformance.RuleUndeclaredRunning, Severity: conformance.Advisory,
			Message: fmt.Sprintf("widget %s: the running page has extra children %s that the file does not declare; declare the extra children in Build()", id, strings.Join(extra, ", ")),
		})
	}
	if ct, ok := cw.(*inputs.Tree); ok {
		if pt, ok := pw.(*inputs.Tree); ok && ct.CellFor != nil && pt.CellFor == nil {
			*out = append(*out, conformance.Finding{
				File: name, Line: 0, Rule: conformance.RuleUndeclaredRunning, Severity: conformance.Advisory,
				Message: fmt.Sprintf("widget %s: the constructor sets a Go cell builder (Tree.CellFor / SetCellFor) that the file does not declare; declare the column's cell as a CellTemplate", id),
			})
		}
	}
}

// filterReported drops extra children whose id was already reported as a
// running-only widget, so a child is never counted twice.
func filterReported(extra []string, reported map[string]bool) []string {
	if len(extra) == 0 {
		return extra
	}
	out := extra[:0]
	for _, name := range extra {
		if !reported[name] {
			out = append(out, name)
		}
	}
	return out
}

// extraChildren returns the direct children of compiled that have no
// counterpart among preview's direct children, as ids or %T names. A
// preview child matches a compiled child by non-empty id, or by type when
// either side has no id. The comparison is by multiset: a child present
// twice in the preview matches only twice in the compiled tree.
func extraChildren(compiled, preview core.Widget) []string {
	if compiled == nil || preview == nil {
		return nil
	}
	pool := fullChildren(preview)
	var extra []string
	for _, c := range fullChildren(compiled) {
		if c == nil {
			continue
		}
		matched := false
		for i, p := range pool {
			if p == nil {
				continue
			}
			if childMatches(c, p) {
				pool = append(pool[:i], pool[i+1:]...)
				matched = true
				break
			}
		}
		if !matched {
			if id := c.ID(); id != "" {
				extra = append(extra, id)
			} else {
				extra = append(extra, fmt.Sprintf("%T", c))
			}
		}
	}
	return extra
}

// childMatches reports whether compiled and preview children are the same
// declared child: same non-empty id, or, when either side has no id, the
// same concrete type.
func childMatches(compiled, preview core.Widget) bool {
	if id := compiled.ID(); id != "" && id == preview.ID() {
		return true
	}
	if compiled.ID() == "" || preview.ID() == "" {
		return fmt.Sprintf("%T", compiled) == fmt.Sprintf("%T", preview)
	}
	return false
}

// CheckGlimmerFileUndeclaredRunning parses path and checks the document it
// declares against compiled, the widget its own constructor built, for
// widgets the running tree has that the file does not declare. It mirrors
// CheckGlimmerFileParity.
func CheckGlimmerFileUndeclaredRunning(path string, compiled core.Widget) ([]conformance.Finding, error) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(path, reg)
	if err != nil {
		return nil, err
	}
	return CheckUndeclaredRunning(compiled, doc, reg, path), nil
}
