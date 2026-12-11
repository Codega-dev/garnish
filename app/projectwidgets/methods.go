package projectwidgets

import (
	"path/filepath"
	"strings"
	"unicode"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectmethods"
)

// A project widget is an opaque atom on a host page: its internal ids aren't
// addressable from the parent canvas, so the only way a page can drive one is
// by calling a method on it. Those methods are the widget's whole public
// surface — SetRecordID on a record-scoped widget, SetTitle on a card — and
// until they reach the catalog the Connect tab has nothing to offer for a
// project-widget node, so every connection to one has to be hand-written in a
// page handler where the designer can neither see nor edit it.
//
// The methods are SCANNED rather than declared, for the same reason page
// handlers are: they are ordinary Go the author writes (or that gowrite
// generates) in the widget's own file, and a declaration step would be one more
// thing to keep in sync with the code it describes.

// WireableMethods returns the methods each project widget offers as a wire
// target, keyed by widget type name. It scans the project's widget and page
// directories once each — one scan yields every receiver type in the folder —
// and keeps only what makes sense on the other end of a signal.
//
// root is the project root (the directory holding widgets/ and pages/).
func WireableMethods(root string) map[string][]catalog.MethodEntry {
	out := map[string][]catalog.MethodEntry{}
	if root == "" {
		return out
	}
	// One scan per directory, not per widget: BuilderQualifiers says which
	// folder a widget's source lives in, and there are only ever a handful.
	dirs := map[string]bool{}
	for _, qualifier := range BuilderQualifiers {
		if qualifier != "" {
			dirs[qualifier] = true
		}
	}
	dirs[WidgetsDirName] = true
	scanned := map[string]map[string][]catalog.MethodEntry{}
	for dir := range dirs {
		scanned[dir] = projectmethods.Scan(filepath.Join(root, dir))
	}
	for name, qualifier := range BuilderQualifiers {
		if qualifier == "" {
			qualifier = WidgetsDirName
		}
		byRecv := scanned[qualifier]
		if byRecv == nil {
			continue
		}
		if kept := wireableOnly(byRecv[name]); len(kept) > 0 {
			out[name] = kept
		}
	}
	return out
}

// wireableOnly keeps the methods a page may reasonably call on a project
// widget: exported ones, minus Build.
//
// Unexported methods are the widget's own internals — bindRecords, wire — and a
// host package could not call them even if the picker offered them. Build is
// exported but is the designer's own contract: it is the method garnish
// rewrites in place, it runs once at construction, and calling it from a signal
// would rebuild the widget's entire child tree mid-interaction.
func wireableOnly(methods []catalog.MethodEntry) []catalog.MethodEntry {
	var out []catalog.MethodEntry
	for _, m := range methods {
		if m.Name == models.BuildMethodName || !isExported(m.Name) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// isExported reports whether an identifier starts with an upper-case letter.
func isExported(name string) bool {
	if name == "" {
		return false
	}
	return unicode.IsUpper([]rune(name)[0])
}

// InstallWireableMethods deposits the scanned methods onto the registry's
// project-widget entries. Mirrors how
// refreshPageHandlers deposits scanned Subscribe* signals onto the root entry:
// registry entries are the one surface signal tooling reads, so anything
// discovered from source has to land there.
//
// Safe to call repeatedly — each call replaces a widget's list rather than
// appending, so re-scanning after an edit reflects what the file now says.
func InstallWireableMethods(reg *catalog.Registry, root string) {
	if reg == nil {
		return
	}
	for name, methods := range WireableMethods(root) {
		e := reg.Get(name)
		if e == nil || !strings.HasPrefix(e.Description, projectEntryPrefix) {
			continue // not ours to overwrite: a glimmer widget of the same name
		}
		e.Methods = methods
	}
}
