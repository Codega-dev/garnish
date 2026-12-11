package fontstore

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// Curated is the ordered short-list of visually-distinct variable-font
// families shown in the picker before the user types (the "Curated 9" set).
// Names must match Google Fonts family names exactly;
// unrecognised entries are silently dropped at runtime when the catalog loads.
var Curated = []string{
	"Roboto Flex",      // Neutral variable sans
	"Montserrat",       // Geometric sans
	"Roboto Slab",      // Slab serif
	"Roboto Mono",      // Monospace
	"Oswald",           // Condensed sans
	"Playfair Display", // High-contrast Didone serif
	"Crimson Pro",      // Old-style serif
	"Dancing Script",   // Flowing script
	"Caveat",           // Casual handwritten
}

// Source is a data.QuerySource[string] backed by a Catalog.
// When filter is empty it returns the Curated list (families present in
// the catalog, in curated order). When filter is non-empty it returns all
// catalog families whose name contains the filter string
// (case-insensitive), ordered by catalog popularity rank.
//
// **invariant:** Query calls done synchronously (the catalog is in-memory);
// callers must not assume a background goroutine.
type Source struct {
	cat     *Catalog
	changes core.Publisher[data.Change[string]]
}

// NewSource returns a Source backed by cat.
func NewSource(cat *Catalog) *Source {
	return &Source{cat: cat}
}

// Changes returns the broadcast point. The font catalog never mutates
// after Load, so this publisher never fires — it exists to satisfy the
// data.Source[string] interface.
func (s *Source) Changes() *core.Publisher[data.Change[string]] {
	return &s.changes
}

// Query calls done synchronously with the matching family names.
// When filter is empty, the Curated list is returned. Otherwise all
// catalog families containing filter (case-insensitive) are returned,
// capped at limit starting from offset.
func (s *Source) Query(filter string, offset, limit int, done func(data.Page[string], error)) {
	var names []string
	if strings.TrimSpace(filter) == "" {
		names = s.curatedNames()
	} else {
		names = s.search(filter)
	}
	total := len(names)
	if offset >= total {
		done(data.Page[string]{Total: total}, nil)
		return
	}
	end := offset + limit
	if end > total {
		end = total
	}
	done(data.Page[string]{Items: names[offset:end], Total: total}, nil)
}

// curatedNames returns the Curated families in order. When a catalog is
// present, families not in the catalog are filtered out. Without a catalog
// the full Curated slice is returned as-is (bundled fonts are always available).
func (s *Source) curatedNames() []string {
	if s.cat == nil {
		return append([]string(nil), Curated...)
	}
	out := make([]string, 0, len(Curated))
	for _, name := range Curated {
		if _, ok := s.cat.EntryByFamily(name); ok {
			out = append(out, name)
		}
	}
	return out
}

// search returns all catalog families containing filter (case-insensitive),
// in catalog popularity order. Returns nil when no catalog is loaded.
func (s *Source) search(filter string) []string {
	if s.cat == nil {
		return nil
	}
	q := strings.ToLower(filter)
	out := make([]string, 0, 16)
	for i := range s.cat.entries {
		if strings.Contains(strings.ToLower(s.cat.entries[i].Family), q) {
			out = append(out, s.cat.entries[i].Family)
		}
	}
	return out
}

// compile-time assertion
var _ data.QuerySource[string] = (*Source)(nil)
