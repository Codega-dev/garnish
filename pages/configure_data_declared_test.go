package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestColumnActionFormIsDeclared(t *testing.T) {
	f := NewColumnActionForm()
	var got []string
	for _, c := range f.Children() {
		got = append(got, c.ID())
	}
	want := []string{"colaction-label", "colaction-icon"}
	if len(got) != len(want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("child %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestColumnFuncFormIsDeclared(t *testing.T) {
	f := NewColumnFuncForm()
	var got []string
	for _, c := range f.Children() {
		got = append(got, c.ID())
	}
	want := []string{"colfunc-fn", "colfunc-args", "colfunc-note"}
	if len(got) != len(want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("child %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// colfunc-args is empty until a function is picked, so at construction it
// must be bound to an empty source (the live sweep's rule for a blank
// container) — with no fake sample rows. openColumnFunc's rebuildArgs
// rebinds it with the picked function's argument rows.
func TestColumnFuncFormArgsBoundFromConstruction(t *testing.T) {
	f := NewColumnFuncForm()
	args, _ := core.FindByID(f, "colfunc-args").(*inputs.Container)
	if args == nil {
		t.Fatal("colfunc-args missing")
	}
	if args.Source() == nil {
		t.Fatal("colfunc-args is not bound from construction")
	}
	if kids := args.Children(); len(kids) != 0 {
		t.Fatalf("colfunc-args children = %d, want none (no fake sample rows)", len(kids))
	}
}

func TestAddComputedColumnButtonIsDeclared(t *testing.T) {
	ct := NewConfigureBinding()
	// before any target set: AddComputedCol sibling right after AddActionCol
	step, _ := core.FindByID(ct, "ColumnsBody").(*inputs.Container)
	if step == nil {
		t.Fatal("ColumnsBody missing")
	}
	at, after := -1, -1
	for i, ch := range step.Children() {
		switch ch.ID() {
		case "AddComputedCol":
			at = i
		case "AddActionCol":
			after = i
		}
	}
	if at < 0 || after < 0 || at != after+1 {
		t.Errorf("AddComputedCol should sit right after AddActionCol: at=%d after=%d", at, after)
	}
	if btn, _ := core.FindByID(ct, "AddComputedCol").(*inputs.Button); btn == nil || btn.Base().IsVisible() {
		t.Error("AddComputedCol must be hidden initially")
	}
	// wire twice leaves exactly one
	ct.wireAddComputedColumn()
	ct.wireAddComputedColumn()
	count := 0
	for _, ch := range step.Children() {
		if ch.ID() == "AddComputedCol" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("AddComputedCol count after re-wire = %d, want 1", count)
	}
}

func TestToolbarBehaviorCaptionsAreDeclared(t *testing.T) {
	ct := NewConfigureBinding()
	emptyCap, _ := core.FindByID(ct, "tb-behavior-empty").(*inputs.Label)
	noneCap, _ := core.FindByID(ct, "tb-behavior-none").(*inputs.Label)
	if emptyCap == nil || noneCap == nil {
		t.Fatal("the toolbar behavior captions must be declared")
	}
	if emptyCap.IsVisible() || noneCap.IsVisible() {
		t.Error("both captions must start hidden")
	}
	host, _ := core.FindByID(ct, "RowBehaviorHost").(*inputs.Container)
	empty, _ := core.FindByID(ct, "RowBehaviorEmpty").(*inputs.EmptyState)
	if host == nil || empty == nil {
		t.Fatal("the Actions host and its empty state must be declared")
	}
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(empty) {
		t.Error("RowBehaviorHost must hold exactly RowBehaviorEmpty at construction")
	}

	ct.bindTarget = TargetToolbar
	ct.toolbarSelected = ""
	ct.rescopeToolbarBehavior()
	if !emptyCap.IsVisible() || noneCap.IsVisible() {
		t.Error("no section selected: the empty caption must show and the none caption must not")
	}
	if kids := host.Children(); len(kids) != 0 {
		t.Errorf("RowBehaviorHost must hold no child with no section, got %d", len(kids))
	}

	ct.toolbarSelected = "x"
	ct.rescopeToolbarBehavior()
	if !noneCap.IsVisible() || emptyCap.IsVisible() {
		t.Error("no behavior factory: the none caption must show and the empty caption must not")
	}
	if kids := host.Children(); len(kids) != 0 {
		t.Errorf("RowBehaviorHost must hold no child without a factory, got %d", len(kids))
	}

	ct.bindTarget = TargetRows
	ct.rescopeToolbarBehavior()
	if emptyCap.IsVisible() || noneCap.IsVisible() {
		t.Error("off the toolbar target both captions must hide")
	}
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(empty) {
		t.Error("RowBehaviorHost must hold RowBehaviorEmpty again")
	}
}

func TestRowBehaviorHostHoldsOneConnector(t *testing.T) {
	ct := NewConfigureBinding()
	doc := tableBindingDoc()
	conn := cards.NewSignalConnector("tb", catalog.New(), doc)
	ct.cx.toolbarBehavior = func(string) *cards.SignalConnector { return conn }
	ct.bindTarget = TargetToolbar
	ct.toolbarSelected = "x"
	ct.rescopeToolbarBehavior()
	host, _ := core.FindByID(ct, "RowBehaviorHost").(*inputs.Container)
	if host == nil {
		t.Fatal("RowBehaviorHost is missing")
	}
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(conn) {
		t.Error("RowBehaviorHost must hold the section's connector as its only child")
	}
	ct.rescopeToolbarBehavior()
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(conn) {
		t.Errorf("re-scoping the same section must keep exactly one child, got %d", len(kids))
	}
	ct.toolbarSelected = ""
	ct.rescopeToolbarBehavior()
	if kids := host.Children(); len(kids) != 0 {
		t.Errorf("deselecting the section must leave no child, got %d", len(kids))
	}
}
