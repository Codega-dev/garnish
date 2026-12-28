package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers garnish's reusable screens in glimmer's catalog so the
// designer palette offers them as draggable pages. The rule for what goes
// here versus Category "widgets": pages are full screens — dropped as a
// tab/stack page or a whole document — while widgets are leaf parts dropped
// inside a page (FontCard, WorkflowStateCard). Both use the same mechanism;
// only the Category differs, which is what grows the "Pages" palette
// section. glimmer stays ignorant of garnish (garnish calls the generic
// Register), and construction mirrors the project-widget generator's
// page_builders_generated.go (zero-arg constructors, qualifier "pages").
func init() {
	catalog.Register(catalog.Widget{
		Name:        "Plugins",
		Summary:     "Plugin registrations browser with health charts — installed plugins and their state of health.",
		Category:    "pages",
		Constructor: "NewPlugins",
		Qualifier:   "pages",
		ImportPath:  "example.com/garnish/pages",
		New:         func(string) core.Widget { return NewPlugins() },
	})

	catalog.Register(catalog.Widget{
		Name:        "Templates",
		Summary:     "Process template seed browser and editor — pick a template, edit its epic hierarchy, save seed.json.",
		Category:    "pages",
		Constructor: "NewTemplates",
		Qualifier:   "pages",
		ImportPath:  "example.com/garnish/pages",
		New:         func(string) core.Widget { return NewTemplates() },
	})
}
