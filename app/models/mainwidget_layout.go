package models

// MainWidget layout variants: the six app-level shells a garnish project's
// MainWidget root can wear. The page set is identical across variants —
// only the navigation chrome differs. This table is the single source of
// truth both the New Project wizard (via pages.ShellKind) and the
// designer's inspector (variant combo, Window rows) read, so the two
// surfaces can never disagree on names or order.
//
// It lives in app/models — not in glimmer (app shells must not leak into
// the framework) and not in pages (the widgets/ inspector also reads it,
// and widgets cannot import pages).
//
// Kind strings are the persisted form (node Props["Shell"], ShellKind).
// Unknown kinds normalize to the rail through ParseShellKind on the pages
// side; this package reports "" for unknown input and "rail" when no shell
// chrome is detectable at all.

// MainWidgetLayout is one app-level layout: its persisted kind and its
// picker-facing label.
type MainWidgetLayout struct {
	Kind  string
	Label string
}

// MainWidgetLayouts lists the six app-level layouts in picker order.
func MainWidgetLayouts() []MainWidgetLayout {
	return []MainWidgetLayout{
		{Kind: "rail", Label: "Side rail"},
		{Kind: "top-tabs", Label: "Top tabs"},
		{Kind: "drawer", Label: "Hamburger drawer"},
		{Kind: "sidebar", Label: "Sidebar"},
		{Kind: "search-header", Label: "Search header"},
		{Kind: "top-bar", Label: "Top bar"},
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

// DetectMainWidgetLayout best-effort reads the layout kind off a MainWidget
// root's chrome: a vertical TabView is the rail, a search field beside the
// tabs is the search header, any other TabView is top tabs, a permanent
// Drawer is the sidebar, a temporary one the hamburger drawer, and a bare
// stack the top bar. Roots with no recognizable shell read as "rail" so an
// old or hand-edited project still opens onto the default.
func DetectMainWidgetLayout(root *NodeJSON) string {
	if root == nil {
		return "rail"
	}
	host := findShellHost(root)
	if host == nil {
		return "rail"
	}
	if host.Type == "TabView" {
		if hasDirectTextInputChild(root) {
			return "search-header"
		}
		if b, ok := host.Props["Vertical"].(bool); ok && b {
			return "rail"
		}
		return "top-tabs"
	}
	if drawer := findNodeByType(root, "Drawer"); drawer != nil {
		if variantName(drawer) == "Permanent" {
			return "sidebar"
		}
		return "drawer"
	}
	return "top-bar"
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
