package pages

// MainWidgetVariant is one named configuration of the MainWidget root: the
// app-level layout half of every garnish project. The page set is identical
// across variants — only the navigation chrome differs, so switching
// variants re-skins the app without touching page code.
//
// This is the variant set ShellKind enumerates, lifted into data so the New
// Project wizard, the scaffold, and (future) designer re-skin surfaces all
// read one list instead of three hardcoded options. Each variant names the
// inspector-relevant chrome a designer would tune on an instance of that
// shape — the same role InspectorFields plays for glimmer catalog variants.
//
// It lives in garnish, not glimmer: app shells stay out of the framework
// (see ShellKind). The runtime behind each variant is the matching AppShell
// implementation built by NewAppShell.
type MainWidgetVariant struct {
	// Kind is the ShellKind this variant selects.
	Kind ShellKind
	// Summary is the one-line picker description.
	Summary string
	// Chrome lists the tunable chrome fields for the shape (inspector
	// allow-list vocabulary, e.g. "RailWidth", "DrawerSize", "SearchLabel").
	Chrome []string
}

// MainWidgetVariants lists the six app-level layouts in picker order. It
// mirrors AllShellKinds: every kind has exactly one variant entry, and the
// wizard renders this list verbatim.
func MainWidgetVariants() []MainWidgetVariant {
	return []MainWidgetVariant{
		{
			Kind:    ShellRail,
			Summary: "Compact icon-only left nav rail beside the pages.",
			Chrome:  []string{"RailWidth", "IconOnly", "NavRail"},
		},
		{
			Kind:    ShellTopTabs,
			Summary: "Horizontal tab strip above the pages.",
			Chrome:  []string{"Emphasis", "Centered"},
		},
		{
			Kind:    ShellDrawer,
			Summary: "Top bar with a hamburger button opening a nav drawer.",
			Chrome:  []string{"DrawerSize", "Title"},
		},
		{
			Kind:    ShellSidebar,
			Summary: "Always-visible labeled left sidebar beside the pages.",
			Chrome:  []string{"DrawerSize", "Title"},
		},
		{
			Kind:    ShellSearch,
			Summary: "Search header over a tabbed content stack.",
			Chrome:  []string{"SearchPlaceholder", "Emphasis"},
		},
		{
			Kind:    ShellTopBar,
			Summary: "Title bar with inline page buttons over the content.",
			Chrome:  []string{"Title"},
		},
	}
}

// MainWidgetVariantFor reports the variant descriptor for kind, defaulting
// to the side rail for unknown kinds so an old persisted name still opens.
func MainWidgetVariantFor(kind ShellKind) MainWidgetVariant {
	for _, v := range MainWidgetVariants() {
		if v.Kind == kind {
			return v
		}
	}
	return MainWidgetVariant{
		Kind:    ShellRail,
		Summary: "Compact icon-only left nav rail beside the pages.",
		Chrome:  []string{"RailWidth", "IconOnly", "NavRail"},
	}
}
