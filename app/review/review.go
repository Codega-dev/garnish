// Package review resolves a bug's component path to the widget it is about,
// so the bugs page can build that widget for a preview.
//
// It is the half of the loop glimmer deliberately cannot do: knowing WHICH
// widget a bug names means knowing about bugs and catalogs, which are consumer
// concepts.
//
// It used to also map widget types to canvas document nodes, for the badges
// the designer once drew over the open page. That surface is gone — a badge
// could only be seen if the widget happened to be on the page you were looking
// at, which for a queue of sixty findings meant showing none of them. The bugs
// page shows every finding regardless of what is open, and can build the
// widget in the scene the finding was seen in, so resolution now stops at the
// widget.
//
// **invariant:** none — the package is pure functions over values.
package review

import (
	"strings"
	"sync"

	"github.com/ricochet2200/glimmer/catalog"
	// The GoEditor catalog widget is registered by the golang leaf, not the
	// base editors package: without this import a binary that links only
	// review (including this package's own tests) resolves every component
	// path except glimmer/inputs/goeditor. The app-wide catalog aggregation
	// (app/catalog) imports all three editor leaves; this import keeps this
	// package's view of the catalog identical when linked standalone.
	_ "github.com/ricochet2200/glimmer/editors/golang"
)

// ComponentWidget resolves a bug's component path ("glimmer/inputs/spacer") to
// the catalog widget name it refers to ("Spacer").
//
// It is the inverse of mci's grounding.WidgetComponent, which builds that path
// from a widget's source file by lower-casing the catalog name — so this
// matches the leaf case-insensitively. catalog.Get would not do: it is an
// exact map hit, and the path's leaf is lower-case by construction.
//
// Matching also ignores underscores, because a component's leaf is often a
// FILE basename (mci names what it can prove — the file — and files are
// snake_case where widget names are CamelCase): garnish/widgets/font_card is
// the FontCard, glimmer/datetime/date_time_picker the DateTimePicker.
//
// Garnish's own project widgets resolve here too, from the names
// projectwidgets.RegisterAll deposits — see RegisterProjectWidget. They are a
// separate registry because garnish widgets deliberately never enter glimmer's
// catalog (no leaky abstractions), yet a bug about one still needs a badge.
func ComponentWidget(component string) (string, bool) {
	leaf := component
	if i := strings.LastIndex(leaf, "/"); i >= 0 {
		leaf = leaf[i+1:]
	}
	if leaf == "" {
		return "", false
	}
	if w, ok := catalog.Get(leaf); ok {
		return w.Name, true
	}
	flat := flatten(leaf)
	for _, w := range catalog.All() {
		if flatten(w.Name) == flat {
			return w.Name, true
		}
	}
	for _, name := range snapshotProjectWidgets() {
		if flatten(name) == flat {
			return name, true
		}
	}
	return "", false
}

// projectWidgets holds the canvas-placeable garnish widget names, keyed by
// canonical name (the node Type a placed instance carries).
//
// Guarded by projectWidgetsMu: projectwidgets.RegisterAll runs per MCP tool
// call on the server's request goroutines, so concurrent calls wrote this
// map concurrently (fatal "concurrent map writes"). ComponentWidget
// snapshots under RLock to avoid holding the lock while flattening.
var (
	projectWidgetsMu sync.RWMutex
	projectWidgets   = map[string]bool{}
)

// snapshotProjectWidgets returns the registered names under RLock.
func snapshotProjectWidgets() []string {
	projectWidgetsMu.RLock()
	defer projectWidgetsMu.RUnlock()
	out := make([]string, 0, len(projectWidgets))
	for name := range projectWidgets {
		out = append(out, name)
	}
	return out
}

// RegisterProjectWidget makes a garnish project widget resolvable by
// ComponentWidget. projectwidgets.RegisterAll calls this for every builder it
// registers; review cannot import that package itself (projectwidgets builds
// real widgets, and widgets already imports review — a cycle).
func RegisterProjectWidget(name string) {
	if name != "" {
		projectWidgetsMu.Lock()
		defer projectWidgetsMu.Unlock()
		projectWidgets[name] = true
	}
}

// flatten is the naming bridge between files and widgets: case- and
// underscore-insensitive comparison form.
func flatten(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "_", ""))
}
