package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers GlimmerView in glimmer's catalog so the designer palette
// lists it as a droppable placeholder: glimmer stays ignorant of the widget
// (garnish calls the generic Register), following the WorkflowStateCard
// precedent. Content arrives at runtime via SetViewDoc/SetViewSpec, so the
// entry carries no fields — the palette drop lands an empty host the page
// seeds by id.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "GlimmerView",
		Summary:     "Plugin-served view host — placeholder for a served view doc; the host page mounts content at runtime.",
		Category:    "widgets",
		Constructor: "NewGlimmerView",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewGlimmerView(id) },
	})
}
