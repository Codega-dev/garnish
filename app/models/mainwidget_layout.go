package models

import (
	"sort"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// MainWidget layout variants: the six app-level shells a garnish project's
// MainWidget root can wear. Every one of them is a glimmer AppShell chrome —
// the root is a glimmer AppShell with the picked variant applied
// (catalog.ApplyVariant(shell, "AppShell", <name>)) — and the page set is
// identical across variants, so switching one re-skins the app without
// touching page code.
//
// There is no garnish copy of the variant list: the names, their order and
// their validity come from glimmer's own AppShell catalog
// (catalog.RegisterEnumVariants("AppShell", "Nav", …), read through
// glimcat.VariantsInfo), so a new chrome shape reaches every garnish
// surface — wizard picker, inspector combo, scaffold — the moment glimmer
// ships it.
//
// It lives in app/models — not in glimmer (app shells must not leak into
// the framework) and not in pages (the widgets/ inspector also reads it,
// and widgets cannot import pages).
//
// A kind is the AppShell variant name (Props["VariantName"] on the AppShell node,
// the name ApplyVariant was applied with). An older project persisted the
// kebab-case layout name instead ("rail", "search-header", …);
// NormalizeMainWidgetLayout reads both, so a legacy root still picks up
// its layout on open.

// MainWidgetLayout is one app-level layout: its AppShell variant name (the
// value catalog.ApplyVariant is called with) and its picker-facing label.
type MainWidgetLayout struct {
	Kind  string
	Label string
}

// AppShellVariants lists the AppShell chrome variants in picker order —
// glimmer's registration order over the ShellNav enum values, which is the
// chrome order (rail, top tabs, drawer, sidebar, search header, top bar).
func AppShellVariants() []MainWidgetLayout {
	var out []MainWidgetLayout
	for _, v := range glimcat.VariantsInfo("AppShell") {
		out = append(out, MainWidgetLayout{Kind: v.Name, Label: v.Name})
	}
	if len(out) == 0 {
		// The AppShell variants are registered by the inputs package's
		// init(); fall back to the enum's own order if a binary somehow
		// reads this table before that ran.
		for i := range appShellNavValues {
			out = append(out, MainWidgetLayout{Kind: appShellNavValues[i].String()})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return shellNavOrder(out[i].Kind) < shellNavOrder(out[j].Kind) })
	return out
}

// appShellNavValues is the ShellNav enum in chrome order, indexed by value.
var appShellNavValues = []inputs.ShellNav{
	inputs.ShellRail,
	inputs.ShellTopTabs,
	inputs.ShellDrawer,
	inputs.ShellSidebar,
	inputs.ShellSearchHeader,
	inputs.ShellTopBar,
}

// shellNavOrder ranks a variant name by its ShellNav value (unknown names
// sort last, keeping the stable picker order intact).
func shellNavOrder(kind string) int {
	for i, v := range appShellNavValues {
		if v.String() == kind {
			return i
		}
	}
	return len(appShellNavValues)
}

// MainWidgetLayouts is the picker-facing list of layouts: AppShellVariants
// under the name the inspector's variant combo already calls.
func MainWidgetLayouts() []MainWidgetLayout { return AppShellVariants() }

// LayoutRailName is the default MainWidget layout: the Rail variant of
// glimmer's AppShell chrome.
func LayoutRailName() string { return inputs.ShellRail.String() }

// IsMainWidgetLayoutKind reports whether kind names one of the app-level
// layouts: any variant glimmer's AppShell registers, or one of the legacy
// kebab-case names an older project persisted (NormalizeMainWidgetLayout
// maps those onto a variant).
func IsMainWidgetLayoutKind(kind string) bool {
	return isAppShellVariantName(kind) || legacyLayoutVariant(kind) != ""
}

func isAppShellVariantName(kind string) bool {
	for _, v := range glimcat.VariantsInfo("AppShell") {
		if v.Name == kind {
			return true
		}
	}
	return false
}

// legacyLayoutVariant maps a legacy kebab-case layout name to its variant
// name, or "" for any other string.
func legacyLayoutVariant(kind string) string {
	switch kind {
	case "rail":
		return inputs.ShellRail.String()
	case "top-tabs":
		return inputs.ShellTopTabs.String()
	case "drawer":
		return inputs.ShellDrawer.String()
	case "sidebar":
		return inputs.ShellSidebar.String()
	case "search-header":
		return inputs.ShellSearchHeader.String()
	case "top-bar":
		return inputs.ShellTopBar.String()
	}
	return ""
}

// MainWidgetLayoutLabel reports the picker-facing label for a layout kind,
// or "" when the kind is unknown. The label is the variant name itself:
// garnish keeps no copy of a chrome's naming — glimmer's catalog is the
// source of truth.
func MainWidgetLayoutLabel(kind string) string {
	if !IsMainWidgetLayoutKind(kind) {
		return ""
	}
	return NormalizeMainWidgetLayout(kind)
}

// DetectMainWidgetLayout best-effort reads the layout variant off a MainWidget
// root's chrome. An AppShell reads its own recorded variant (Props["VariantName"]
// — the name ApplyVariant was applied with); anything else is legacy chrome and
// is read by shape: a vertical TabView is the rail, a search field beside the
// tabs is the search header, any other TabView is top tabs, a permanent
// Drawer is the sidebar, a temporary one the hamburger drawer, and a bare
// stack the top bar. Roots with no recognizable shell read as Rail so an
// old or hand-edited project still opens onto the default.
func DetectMainWidgetLayout(root *NodeJSON) string {
	if root == nil {
		return inputs.ShellRail.String()
	}
	if shell := findNodeByType(root, "AppShell"); shell != nil {
		return NormalizeMainWidgetLayout(variantName(shell))
	}
	host := findShellHost(root)
	if host == nil {
		return inputs.ShellRail.String()
	}
	if host.Type == "TabView" {
		if hasDirectTextInputChild(root) {
			return inputs.ShellSearchHeader.String()
		}
		if b, ok := host.Props["Vertical"].(bool); ok && b {
			return inputs.ShellRail.String()
		}
		return inputs.ShellTopTabs.String()
	}
	if drawer := findNodeByType(root, "Drawer"); drawer != nil {
		if variantName(drawer) == "Permanent" {
			return inputs.ShellSidebar.String()
		}
		return inputs.ShellDrawer.String()
	}
	return inputs.ShellTopBar.String()
}

// NormalizeMainWidgetLayout maps a recorded layout name onto one of the
// variants, accepting the legacy kebab-case layout names an older
// project persisted ("rail", "search-header", …) so the inspector's picker
// and the re-skin both read the same kind. Unknown input reports the rail
// default.
func NormalizeMainWidgetLayout(kind string) string {
	if isAppShellVariantName(kind) {
		return kind
	}
	if v := legacyLayoutVariant(kind); v != "" {
		return v
	}
	return inputs.ShellRail.String()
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
