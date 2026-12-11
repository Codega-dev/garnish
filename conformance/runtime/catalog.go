package runtime

import (
	"example.com/garnish/conformance"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// CheckCatalogCompleteness flags an exported glimmer widget constructor that is
// not registered in the catalog. It reads the live registry via catalog.All()
// — so the caller must have populated it (CI blank-imports the glimmer widget
// packages via example.com/garnish/app/catalog) — then defers the source walk
// to the base package's Ebiten-free static core. Keeping this green guarantees
// the API digest and the designer palette see every widget.
func CheckCatalogCompleteness(cfg conformance.Config) []conformance.Finding {
	return conformance.CheckCatalogCompletenessAgainst(cfg, registeredConstructors())
}

// registeredConstructors returns the set of constructor names recorded in the
// live catalog (e.g. "NewBadge").
func registeredConstructors() map[string]bool {
	set := map[string]bool{}
	for _, w := range glimcat.All() {
		if w.Constructor != "" {
			set[w.Constructor] = true
		}
	}
	return set
}
