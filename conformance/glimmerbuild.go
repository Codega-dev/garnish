package conformance

import "fmt"

// glimmerBuildRoots are the garnish package directories whose widget types
// must have a Build() in a .glimmer.go file of their own package, or paint,
// or be listed in glimmerBuildExceptions. They are the designer's pages,
// cards and the importable panel packages.
var glimmerBuildRoots = []string{"pages", "cards", "chatpanel", "docpage", "wikipage", "servedhost", "widgets"}

// glimmerWidget is one named struct type, declared in a non-test Go file of
// a glimmerBuildRoots package, whose value or pointer implements glimmer's
// core.Widget as the default build compiles it.
type glimmerWidget struct {
	// Qualified is the package-qualified type name: the package import path
	// plus "." plus the type name, e.g. "example.com/garnish/pages.PrintingHelp".
	Qualified string
	// File is the repo-relative slash path of the file that declares the type.
	File string
	// Line is the line of the type declaration in File.
	Line int
	// HasOwnBuild reports a Build method declared on the type itself (an
	// inherited Build from an embedded type does not count).
	HasOwnBuild bool
	// BuildInGlimmer reports that the type's own Build is declared in a
	// file of its own package whose name ends in .glimmer.go.
	BuildInGlimmer bool
	// HasOwnDraw reports a Draw method declared on the type itself: the
	// type paints, and the painting rules judge it separately.
	HasOwnDraw bool
}

// glimmerBuildExceptions is the shrink-only map of widget types that have no
// own Build() in a .glimmer.go of their package and no own Draw, keyed by
// package-qualified type name to a one-line reason written from what the
// code shows.
//
// This list may only shrink. A new page or card starts as a glimmer file:
// write its Build() in a .glimmer.go, do not add an entry here. An entry
// whose type no longer exists, or whose type now passes without it, fails
// the test, as does an empty reason — so the list cannot outlive the debt
// it records.
var glimmerBuildExceptions = map[string]string{
	"example.com/garnish/cards.ChatTabsPanel":    "wraps chatpanel.Tabbed and adds no children; tabs are built at runtime",
	"example.com/garnish/cards.LabelTicketPanel": "embeds *ReviewPanel, whose Build is in cards/review_panel.glimmer.go",
	"example.com/garnish/cards.PrintPreview":     "print layout whose file carries dated \"no .glimmer.go by design\" markers (2026-09-08)",
	"example.com/garnish/pages.PrintingHelp":     "pure-Go page whose file carries dated \"no .glimmer.go by design\" markers (2026-09-08)",
	"example.com/garnish/pages.bugShotHost":      "internal bug-shot swap/relayout host, never opened in the designer",
	"example.com/garnish/wikipage.detail":        "base type embedded by HistoryDetail and SignaturesDetail, whose Builds are in wikipage/*.glimmer.go",
	"example.com/garnish/wikipage.dialogShelf":   "internal holder for the dialogs Page's glimmer Build declares; never shown",
	"example.com/garnish/wikipage.printed":       "print-only type: BuildPrint renders text on paper, no screen composition",
}

// evaluateGlimmerBuilds checks types against the exception list and returns
// one problem per failure, each naming the type, its file and the fix:
// a type with no glimmer Build and no own Draw and no exception entry; an
// exception entry whose type no longer exists; an entry whose type now
// passes without it; and an entry with an empty reason.
func evaluateGlimmerBuilds(types []glimmerWidget, exceptions map[string]string) []string {
	byQualified := make(map[string]glimmerWidget, len(types))
	for _, w := range types {
		byQualified[w.Qualified] = w
	}
	var problems []string
	for _, w := range types {
		if w.BuildInGlimmer || w.HasOwnDraw {
			continue
		}
		if _, ok := exceptions[w.Qualified]; ok {
			continue
		}
		problems = append(problems, fmt.Sprintf(
			"%s declared at %s:%d has no own Build() in a .glimmer.go file of its package and no own Draw — declare Build() in a .glimmer.go file of its package",
			w.Qualified, w.File, w.Line))
	}
	for _, key := range sortedKeys(exceptions) {
		w, ok := byQualified[key]
		if !ok {
			problems = append(problems, fmt.Sprintf(
				"glimmerBuildExceptions entry %s names no widget type — remove it from glimmerBuildExceptions", key))
			continue
		}
		if exceptions[key] == "" {
			problems = append(problems, fmt.Sprintf(
				"glimmerBuildExceptions entry %s (declared at %s:%d) has an empty reason — write a reason from what the code shows, or remove the entry",
				key, w.File, w.Line))
			continue
		}
		if w.BuildInGlimmer || w.HasOwnDraw {
			problems = append(problems, fmt.Sprintf(
				"glimmerBuildExceptions entry %s (declared at %s:%d) now passes without it — remove it from glimmerBuildExceptions",
				key, w.File, w.Line))
		}
	}
	return problems
}
