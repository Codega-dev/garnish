package models

// MainWidget layout variants: the six app-level shells a garnish project's
// MainWidget root can wear. Every one of them is a glimmer AppShell chrome —
// the root is inputs.NewAppShell("main-shell") with the picked variant applied
// (catalog.ApplyVariant(shell, "AppShell", <name>)) — and the page set is
// identical across variants, so switching one re-skins the app without
// touching page code. This table is the single source of truth both the New
// Project wizard and the designer's inspector (variant combo, Window rows)
// read, so the two surfaces can never disagree on names or order.
//
// It lives in app/models — not in glimmer (app shells must not leak into
// the framework) and not in pages (the widgets/ inspector also reads it,
// and widgets cannot import pages).
//
// A kind is the AppShell variant name (Props["Shell"] on the root node). An
// older project persisted the kebab-case name instead; NormalizeMainWidgetLayout
// reads both, so a legacy root still picks up its layout on open.

// MainWidget variant names are the named variants of glimmer's AppShell
// chrome (catalog.RegisterEnumVariants("AppShell", "Nav", …)), one per layout:
// the designer applies the picked one with catalog.ApplyVariant(shell,
// "AppShell", <name>) and persists the name on the root node's "Shell" prop.
// The table below is the picker order and the label each name shows.
const (
	LayoutRail    = "Rail"
	LayoutTopTabs = "Top Tabs"
	LayoutDrawer  = "Drawer"
	LayoutSidebar = "Sidebar"
	LayoutSearch  = "Search Header"
	LayoutTopBar  = "Top Bar"
)

// MainWidgetLayout is one app-level layout: its AppShell variant name and its
// picker-facing label.
type MainWidgetLayout struct {
	Kind  string
	Label string
}

// MainWidgetLayouts lists the six app-level layouts in picker order.
func MainWidgetLayouts() []MainWidgetLayout {
	return []MainWidgetLayout{
		{Kind: LayoutRail, Label: "Side rail"},
		{Kind: LayoutTopTabs, Label: "Top tabs"},
		{Kind: LayoutDrawer, Label: "Hamburger drawer"},
		{Kind: LayoutSidebar, Label: "Sidebar"},
		{Kind: LayoutSearch, Label: "Search header"},
		{Kind: LayoutTopBar, Label: "Top bar"},
	}
}

// MainWidgetLayoutLabel reports the picker-facing label for a layout kind,
// or "" when the kind is unknown.
func MainWidgetLayoutLabel(kind string) string {
	for _, l := range MainWidgetLayouts() {
		if l.Kind == kind {
			return l.Label
		}
	}
	return ""
}

// IsMainWidgetLayoutKind reports whether kind names one of the six
// app-level layouts.
func IsMainWidgetLayoutKind(kind string) bool {
	return MainWidgetLayoutLabel(kind) != ""
}

// DetectMainWidgetLayout best-effort reads the layout variant off a MainWidget
// root's chrome. An AppShell root reads its own recorded variant (Props["Shell"]
// — the name ApplyVariant was applied with); anything else is legacy chrome and
// is read by shape: a vertical TabView is the rail, a search field beside the
// tabs is the search header, any other TabView is top tabs, a permanent
// Drawer is the sidebar, a temporary one the hamburger drawer, and a bare
// stack the top bar. Roots with no recognizable shell read as Rail so an
// old or hand-edited project still opens onto the default.
func DetectMainWidgetLayout(root *NodeJSON) string {
	if root == nil {
		return LayoutRail
	}
	if shell := findNodeByType(root, "AppShell"); shell != nil {
		return NormalizeMainWidgetLayout(variantName(shell))
	}
	host := findShellHost(root)
	if host == nil {
		return LayoutRail
	}
	if host.Type == "TabView" {
		if hasDirectTextInputChild(root) {
			return LayoutSearch
		}
		if b, ok := host.Props["Vertical"].(bool); ok && b {
			return LayoutRail
		}
		return LayoutTopTabs
	}
	if drawer := findNodeByType(root, "Drawer"); drawer != nil {
		if variantName(drawer) == "Permanent" {
			return LayoutSidebar
		}
		return LayoutDrawer
	}
	return LayoutTopBar
}

// NormalizeMainWidgetLayout maps a recorded layout name onto one of the six
// variants, accepting the legacy kebab-case names an older project persisted
// ("rail", "search-header", …) so the inspector's picker and the re-skin both
// read the same kind. Unknown input reports the rail default.
func NormalizeMainWidgetLayout(kind string) string {
	if IsMainWidgetLayoutKind(kind) {
		return kind
	}
	switch kind {
	case "rail":
		return LayoutRail
	case "top-tabs":
		return LayoutTopTabs
	case "drawer":
		return LayoutDrawer
	case "sidebar":
		return LayoutSidebar
	case "search-header":
		return LayoutSearch
	case "top-bar":
		return LayoutTopBar
	}
	return LayoutRail
}

// findShellHost returns the first TabView/StackedWidget in document order —
// the shell's page host. Hosts precede page content structurally, so a
// nested tab strip inside a page never wins over the shell.
func findShellHost(root *NodeJSON) *NodeJSON {
	if root == nil {
		return nil
	}
	if root.Type == "TabView" || root.Type == "StackedWidget" {
		return root
	}
	for i := range root.Children {
		if host := findShellHost(&root.Children[i]); host != nil {
			return host
		}
	}
	return nil
}

// hasDirectTextInputChild reports a search field at the root's top level —
// the search-header bar. Inputs inside pages don't count.
func hasDirectTextInputChild(root *NodeJSON) bool {
	for i := range root.Children {
		if root.Children[i].Type == "TextInput" {
			return true
		}
		if root.Children[i].Type == "Container" {
			for j := range root.Children[i].Children {
				if root.Children[i].Children[j].Type == "TextInput" {
					return true
				}
			}
		}
	}
	return false
}

func findNodeByType(root *NodeJSON, typ string) *NodeJSON {
	if root == nil {
		return nil
	}
	if root.Type == typ {
		return root
	}
	for i := range root.Children {
		if found := findNodeByType(&root.Children[i], typ); found != nil {
			return found
		}
	}
	return nil
}

func variantName(node *NodeJSON) string {
	if node == nil || node.Props == nil {
		return ""
	}
	s, _ := node.Props["VariantName"].(string)
	return s
}
