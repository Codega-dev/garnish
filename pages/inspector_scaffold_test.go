package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// newBoundScaffold builds the real inspector scaffold (widgets/inspector.glimmer.go
// Build) plus a populated registry — the fixtures the scaffold-bind tests share.
func newBoundScaffold(t *testing.T) (core.Widget, *catalog.Registry) {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return unmountAtEnd(t, cards.NewInspector()), reg
}

// TestBindCommonChrome_BindsValuesAndVisibility verifies the persistent scaffold
// chrome is bound per selection: the ID field shows node.ID, the type header
// always names the type (with the convert combo beside it for a convertible
// container), and the Variant combo hides for types with no Variant enum
// (no dead control).
func TestBindCommonChrome_BindsValuesAndVisibility(t *testing.T) {
	root, reg := newBoundScaffold(t)
	renameNoop := func(string, string) bool { return true }
	convertNoop := func(string, string) {}

	// Non-convertible type that has a Variant (TextInput): the ID binds, the
	// label header shows the type name, the convert combo is hidden, and the
	// Variant combo is visible.
	ti := &models.NodeJSON{Type: "TextInput", ID: "people-name", Props: map[string]interface{}{}}
	bindCommonChrome(root, reg, ti, nil, renameNoop, convertNoop, func() {})

	if in, ok := core.FindByID(root, "ip-id-input").(*inputs.TextInput); !ok || in.Text() != "people-name" {
		t.Errorf("ip-id-input should show node.ID, got %v", core.FindByID(root, "ip-id-input"))
	}
	if lbl, ok := core.FindByID(root, "ip-header").(*inputs.Label); !ok || lbl.Text != "TextInput" || !lbl.IsVisible() {
		t.Errorf("ip-header should show the type name and be visible for a non-convertible type")
	}
	if cmb, ok := core.FindByID(root, "ip-header-convert").(*inputs.ComboBox); !ok || cmb.IsVisible() {
		t.Errorf("convert combo should be hidden for a non-convertible type")
	}
	if cmb, ok := core.FindByID(root, "ed_fld_Variant").(*inputs.ComboBox); !ok || !cmb.IsVisible() {
		t.Errorf("Variant combo should be visible for a type with variants")
	}

	// Convertible container: convert combo shown beside the type label.
	ct := &models.NodeJSON{Type: "Container", ID: "box", Props: map[string]interface{}{}}
	bindCommonChrome(root, reg, ct, nil, renameNoop, convertNoop, func() {})
	if lbl, ok := core.FindByID(root, "ip-header").(*inputs.Label); !ok || !lbl.IsVisible() || lbl.Text != "Container" {
		t.Errorf("ip-header label should name the type beside the convert combo")
	}
	if cmb, ok := core.FindByID(root, "ip-header-convert").(*inputs.ComboBox); !ok || !cmb.IsVisible() {
		t.Errorf("convert combo should be visible for a convertible container type")
	}

	// Type with no Variant (GlimmerView, a doc host with no style variants):
	// Variant combo hidden.
	img := &models.NodeJSON{Type: "GlimmerView", ID: "view1", Props: map[string]interface{}{}}
	bindCommonChrome(root, reg, img, nil, renameNoop, convertNoop, func() {})
	if cmb, ok := core.FindByID(root, "ed_fld_Variant").(*inputs.ComboBox); !ok || cmb.IsVisible() {
		t.Errorf("Variant combo should be hidden for a type with no Variant field")
	}
}

// TestBindCommonChrome_MainWidgetRootLeavesVariantCombo verifies the
// ownership split: the scaffold bind hides the Variant combo for a
// MainWidget root (no catalog variants of its own), and the Inspector
// widget's own refreshVariantCombo — which runs after this bind through
// SetSelection — shows the six app-level layouts there.
func TestBindCommonChrome_MainWidgetRootLeavesVariantCombo(t *testing.T) {
	root, reg := newBoundScaffold(t)
	reg.RegisterRootType("MainWidget", "pages", "")
	renameNoop := func(string, string) bool { return true }
	convertNoop := func(string, string) {}

	node := &models.NodeJSON{Type: "MainWidget", ID: "main", Props: map[string]interface{}{}}
	bindCommonChrome(root, reg, node, nil, renameNoop, convertNoop, func() {})

	cmb, ok := core.FindByID(root, "ed_fld_Variant").(*inputs.ComboBox)
	if !ok {
		t.Fatal("inspector scaffold has no ed_fld_Variant combo")
	}
	if cmb.IsVisible() {
		t.Error("scaffold bind should hide the Variant combo for MainWidget (the Inspector widget owns it)")
	}
}

// A rename the owner rejects (duplicate id) must revert the ID field instead
// of leaving two widgets sharing one id, which would emit a duplicate Go
// variable on the next save (training's two "dataset-type" widgets).
func TestBindCommonChrome_RejectedRenameRevertsField(t *testing.T) {
	root, reg := newBoundScaffold(t)
	a := &models.NodeJSON{Type: "TextInput", ID: "a", Props: map[string]interface{}{}}
	bindCommonChrome(root, reg, a, nil, func(_, _ string) bool { return false }, nil, func() {})
	field := core.FindByID(root, "ip-id-input").(*inputs.TextInput)
	field.SetText("b")
	if got := field.Text(); got != "a" {
		t.Errorf("rejected rename should revert the field to %q, got %q", "a", got)
	}
	if a.ID != "a" {
		t.Errorf("rejected rename mutated the node: ID = %q", a.ID)
	}
}

// TestBindCommonChrome_DrainStopsStaleSubscribers is the regression for the
// central risk of a persistent scaffold: re-binding a handler onto a widget that
// survives across selections stacks closures (core.Publisher never compacts), so
// without draining the prior bind's handles a later edit fires every past
// selection's handler. Binding A, draining, then binding B and firing the
// persistent ID field must rename only B.
func TestBindCommonChrome_DrainStopsStaleSubscribers(t *testing.T) {
	root, reg := newBoundScaffold(t)

	renamedA, renamedB := "", ""
	a := &models.NodeJSON{Type: "TextInput", ID: "a", Props: map[string]interface{}{}}
	b := &models.NodeJSON{Type: "TextInput", ID: "b", Props: map[string]interface{}{}}

	unsubA := bindCommonChrome(root, reg, a, nil, func(_, nw string) bool { renamedA = nw; return true }, nil, func() {})
	for _, u := range unsubA { // what fillInspectorScaffold does before re-binding
		u()
	}
	bindCommonChrome(root, reg, b, nil, func(_, nw string) bool { renamedB = nw; return true }, nil, func() {})

	// SetText publishes to the field's live subscribers; only B's rename should run.
	core.FindByID(root, "ip-id-input").(*inputs.TextInput).SetText("zzz")

	if renamedA != "" {
		t.Errorf("stale subscriber from selection A fired (drain failed): renamedA = %q", renamedA)
	}
	if renamedB != "zzz" {
		t.Errorf("current selection B's rename should fire: renamedB = %q", renamedB)
	}
}
