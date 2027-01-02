package catalog

// Blank imports pull every glimmer widget package into the build so their
// init() catalog registrations fire before any garnish code reads from
// glimmer.catalog. Tests that import only internal/catalog still observe
// a fully-populated glimmer registry through this file. The widget
// packages themselves remain self-describing — this file only fixes
// import order, it performs no registration.

// The list is hand-written but not hand-maintained: TestEveryRegisteringPackageIsImported
// fails when a glimmer package registers widgets and is missing here. Charts
// used to be reachable only because one page happened to use it, and datetime
// was not reachable at all — a whole widget family built, themed, tested, and
// absent from the palette, with nothing failing anywhere.
import (
	_ "github.com/ricochet2200/glimmer/charts"
	_ "github.com/ricochet2200/glimmer/datetime"
	_ "github.com/ricochet2200/glimmer/dialogs"
	_ "github.com/ricochet2200/glimmer/dock"
	_ "github.com/ricochet2200/glimmer/editors"
	_ "github.com/ricochet2200/glimmer/editors/docx"
	_ "github.com/ricochet2200/glimmer/editors/golang"
	_ "github.com/ricochet2200/glimmer/editors/lsp"
	_ "github.com/ricochet2200/glimmer/files"
	_ "github.com/ricochet2200/glimmer/files/watch"
	_ "github.com/ricochet2200/glimmer/graphs"
	_ "github.com/ricochet2200/glimmer/icons/svg"
	_ "github.com/ricochet2200/glimmer/inputs"
	_ "github.com/ricochet2200/glimmer/menus"
	_ "github.com/ricochet2200/glimmer/slides"
	_ "github.com/ricochet2200/glimmer/uml"
)
