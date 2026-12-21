package models

import (
	"testing"
)

// tabHost builds a TabView node hosting pages, with tabLabels/tabIcons in
// the shapes goread produces.
func tabHost(vertical bool, labels, icons []string) NodeJSON {
	props := map[string]interface{}{}
	if vertical {
		props["Vertical"] = true
	}
	toIface := func(in []string) []interface{} {
		out := make([]interface{}, len(in))
		for i, s := range in {
			out[i] = s
		}
		return out
	}
	props["tabLabels"] = toIface(labels)
	props["tabIcons"] = toIface(icons)
	children := make([]NodeJSON, len(labels))
	for i := range labels {
		children[i] = NodeJSON{Type: "Label", ID: "page"}
	}
	return NodeJSON{Type: "TabView", ID: "shell", Props: props, Children: children}
}

func stackHost() NodeJSON {
	return NodeJSON{Type: "StackedWidget", ID: "stack", Children: []NodeJSON{
		{Type: "Label", ID: "home-page"},
		{Type: "Label", ID: "settings-page"},
	}}
}

// TestMainWidgetLayouts_CoversSix pins the shared variant table: six kinds
// in picker order, every kind labeled, labels unique.
func TestMainWidgetLayouts_CoversSix(t *testing.T) {
	layouts := MainWidgetLayouts()
	if len(layouts) != 6 {
		t.Fatalf("MainWidgetLayouts = %d entries, want 6", len(layouts))
	}
	seen := map[string]bool{}
	for _, l := range layouts {
		if l.Kind == "" || l.Label == "" {
			t.Errorf("layout entry has empty kind/label: %+v", l)
		}
		if seen[l.Label] {
			t.Errorf("duplicate layout label %q", l.Label)
		}
		seen[l.Label] = true
		if MainWidgetLayoutLabel(l.Kind) != l.Label {
			t.Errorf("MainWidgetLayoutLabel(%q) mismatch", l.Kind)
		}
		if !IsMainWidgetLayoutKind(l.Kind) {
			t.Errorf("IsMainWidgetLayoutKind(%q) = false", l.Kind)
		}
	}
	if MainWidgetLayoutLabel("nope") != "" {
		t.Error("unknown kind should label as empty")
	}
	if IsMainWidgetLayoutKind("") {
		t.Error("empty kind should not validate")
	}
}

// TestDetectMainWidgetLayout_AllShapes pins chrome detection per shell:
// the same vocabulary the inspector pre-selects from.
func TestDetectMainWidgetLayout_AllShapes(t *testing.T) {
	bar := func(kids ...NodeJSON) NodeJSON {
		return NodeJSON{Type: "Container", ID: "bar", Children: kids}
	}
	btn := func(id string) NodeJSON { return NodeJSON{Type: "Button", ID: id} }
	label := func(id string) NodeJSON { return NodeJSON{Type: "Label", ID: id} }
	drawer := func(variant string) NodeJSON {
		return NodeJSON{Type: "Drawer", ID: "drawer", Props: map[string]interface{}{"VariantName": variant}}
	}
	search := func() NodeJSON {
		return NodeJSON{Type: "TextInput", ID: "search"}
	}
	cases := []struct {
		name string
		root *NodeJSON
		want string
	}{
		{"nil root", nil, "Rail"},
		{"empty root", &NodeJSON{Type: "MainWidget"}, "Rail"},
		{"rail", &NodeJSON{Type: "MainWidget", Children: []NodeJSON{
			tabHost(true, []string{"Home"}, []string{"home"}),
		}}, "Rail"},
		{"top tabs", &NodeJSON{Type: "MainWidget", Children: []NodeJSON{
			tabHost(false, []string{"Home"}, []string{""}),
		}}, "Top Tabs"},
		{"search header", &NodeJSON{Type: "MainWidget", Children: []NodeJSON{
			bar(search()), tabHost(false, []string{"Home"}, []string{""}),
		}}, "Search Header"},
		{"hamburger drawer", &NodeJSON{Type: "MainWidget", Children: []NodeJSON{
			bar(btn("menu"), label("title")), stackHost(), drawer("Temporary"),
		}}, "Drawer"},
		{"sidebar", &NodeJSON{Type: "MainWidget", Children: []NodeJSON{
			drawer("Permanent"), stackHost(),
		}}, "Sidebar"},
		{"top bar", &NodeJSON{Type: "MainWidget", Children: []NodeJSON{
			bar(label("title")), stackHost(),
		}}, "Top Bar"},
	}
	for _, c := range cases {
		if got := DetectMainWidgetLayout(c.root); got != c.want {
			t.Errorf("%s: detect = %q, want %q", c.name, got, c.want)
		}
	}
}
