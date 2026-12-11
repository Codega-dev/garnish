package sourcetrip

import (
	"log"
	"sort"
	"sync"

	"github.com/ricochet2200/glimmer/core"
)

// BuilderTable returns a fresh map from opaque call key to a builder that runs
// that call; it is the GlimmerFileBuilders function genglimmerbuilders writes
// into each package that has glimmer files. The builder takes the receiver id
// (the document root's id, which is what goread resolves <recv>.ID() to), so
// parameterised builders for receiver-id calls (newX(r.ID()+".a")) can
// substitute it; literal-only builders ignore it.
type BuilderTable func() map[string]func(recvID string) core.Widget

var (
	opaqueMu     sync.Mutex
	opaqueTables = map[string]BuilderTable{}
	opaqueMissed = map[string]bool{}
)

// RegisterGlimmerFileBuilders adds the table of the package at pkgPath. The
// generated list in pages/page_builders_generated.go calls it from init for
// every glimmer and garnish package that exports GlimmerFileBuilders.
func RegisterGlimmerFileBuilders(pkgPath string, table BuilderTable) {
	if table == nil {
		return
	}
	opaqueMu.Lock()
	defer opaqueMu.Unlock()
	opaqueTables[pkgPath] = table
}

// BuildOpaque builds the real widget for an opaque node's call key by looking
// it up in the registered tables, in package-path order. A node does not
// record its owning package, so when two packages declare the same call text
// the first path wins; both closures run the same bare call in their own
// package, so the key text is all the designer can tell them apart by.
// recvID is the document root's id (what goread resolves <recv>.ID() to in
// this document); builders for receiver-id calls substitute it so the built
// widget's id carries the root id plus the file's suffix.
//
// ok is false when no table has the key — an out-of-date table or an
// unsupported call. The caller keeps its placeholder, and the miss is logged
// once per key. BuildOpaque never panics on a missing key or a builder that
// returns nil.
func BuildOpaque(call string, recvID string) (w core.Widget, ok bool) {
	opaqueMu.Lock()
	paths := make([]string, 0, len(opaqueTables))
	for p := range opaqueTables {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	tables := make([]BuilderTable, len(paths))
	for i, p := range paths {
		tables[i] = opaqueTables[p]
	}
	opaqueMu.Unlock()

	for _, t := range tables {
		if build := t()[call]; build != nil {
			if w := build(recvID); w != nil {
				return w, true
			}
		}
	}
	opaqueMu.Lock()
	first := !opaqueMissed[call]
	opaqueMissed[call] = true
	opaqueMu.Unlock()
	if first {
		log.Printf("sourcetrip: no preview builder for opaque call %q (run go generate); drawing a placeholder", call)
	}
	return nil, false
}

// ConstructOpaque builds the real widget for an opaque node's props, or
// returns nil when the node has no call key or no table builds it. recvID is
// the document root's id (what goread resolves <recv>.ID() to); it is
// substituted into receiver-id builders so the built widget carries the
// document's root id plus the file's suffix.
func ConstructOpaque(props map[string]interface{}, recvID string) core.Widget {
	call, _ := props[OpaqueCallKey].(string)
	if call == "" {
		return nil
	}
	w, _ := BuildOpaque(call, recvID)
	return w
}
