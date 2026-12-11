package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
)

// The picker's whole value is its brevity: page handlers only, in scan
// order, under one heading. Pin it.
func TestGroupCandidates_SinglePageGroupInScanOrder(t *testing.T) {
	cands := []targetCandidate{
		{kind: candPage, recvID: "root", recvType: "FilterDemo",
			method: catalog.MethodEntry{Name: "refresh"}, label: "root.refresh()"},
		{kind: candPage, recvID: "root", recvType: "FilterDemo",
			method: catalog.MethodEntry{Name: "onAdd"}, label: "root.onAdd()"},
	}

	groups := groupCandidates(cands, "FilterDemo")
	if len(groups) != 1 {
		t.Fatalf("groups = %v, want the single page group", groups)
	}
	if groups[0].title != "This page (FilterDemo)" {
		t.Errorf("group title = %q, want the page heading", groups[0].title)
	}
	if len(groups[0].cands) != 2 || groups[0].cands[0].method.Name != "refresh" {
		t.Errorf("group order = %+v, want scan order preserved", groups[0].cands)
	}
	if out := groupCandidates(nil, "FilterDemo"); len(out) != 0 {
		t.Errorf("empty candidates = %v, want no groups", out)
	}
}

// The picker is a CONFIGURED ComboBox, not a bespoke widget: grouping rides
// GroupBy, each row's synopsis rides OptionDetail (which the dropdown renders
// as a wrapped supporting line and the filter matches), and the trigger is the
// filter box. This pins the delegation — an earlier revision hand-built a
// Popover + TextInput + Tree here and re-implemented all three.
func TestHandlerPicker_DelegatesToComboBox(t *testing.T) {
	cands := []targetCandidate{
		{kind: candPage, recvID: "root", recvType: "FilterDemo",
			method: catalog.MethodEntry{Name: "onAdd", Doc: "Inserts a blank person row."}},
		{kind: candPage, recvID: "root", recvType: "FilterDemo",
			method: catalog.MethodEntry{Name: "refresh", Doc: "Re-runs the query."}},
	}
	cb := newHandlerPicker("p", cands, "FilterDemo", func(targetCandidate) {})

	if got := cb.Placeholder(); got != "Add handler…" {
		t.Errorf("placeholder = %q, want the add affordance's text", got)
	}
	opts := cb.Options()
	if len(opts) != 2 || opts[0] != "onAdd()" || opts[1] != "refresh()" {
		t.Errorf("options = %v, want the callables in order", opts)
	}
	if cb.GroupBy == nil || cb.OptionDetail == nil {
		t.Fatal("picker must delegate grouping and supporting text to the ComboBox")
	}
	if got := cb.GroupBy(0, opts[0]); got != "This page (FilterDemo)" {
		t.Errorf("group[0] = %q, want the page heading", got)
	}
	if got := cb.GroupBy(1, opts[1]); got != "This page (FilterDemo)" {
		t.Errorf("group[1] = %q, want the page heading", got)
	}
	if got := cb.OptionDetail(0, opts[0]); got != "Inserts a blank person row." {
		t.Errorf("detail[0] = %q, want the doc sentence", got)
	}
}

// Grouping is trivial now, but the picker still keeps three parallel
// slices — labels, headings, and the candidates a pick maps back through.
// If they ever drift apart, choosing a row wires the wrong handler silently.
// This walks every index and checks the three agree.
func TestHandlerPicker_OptionsStayAlignedWithTheirCandidates(t *testing.T) {
	cands := []targetCandidate{
		{kind: candPage, recvID: "root", recvType: "FilterDemo",
			method: catalog.MethodEntry{Name: "onAdd", Doc: "Inserts a blank person row."}},
		{kind: candPage, recvID: "root", recvType: "FilterDemo",
			method: catalog.MethodEntry{Name: "refresh", Doc: "Re-runs the query."}},
	}
	cb := newHandlerPicker("p", cands, "FilterDemo", func(targetCandidate) {})

	opts := cb.Options()
	want := []string{"onAdd()", "refresh()"}
	if len(opts) != len(cands) {
		t.Fatalf("options = %v, want one per candidate", opts)
	}

	// Every row's supporting text must be its OWN doc — the check that catches
	// a labels/candidates misalignment, which would wire the wrong handler.
	docByLabel := map[string]string{
		"onAdd()":   "Inserts a blank person row.",
		"refresh()": "Re-runs the query.",
	}
	for i, o := range opts {
		if o != want[i] {
			t.Errorf("option %d = %q, want %q", i, o, want[i])
		}
		if got := cb.OptionDetail(i, o); got != docByLabel[o] {
			t.Errorf("option %d (%q): detail = %q, want %q — slices are misaligned", i, o, got, docByLabel[o])
		}
	}
	// Headings track the same order.
	for i, o := range opts {
		if got := cb.GroupBy(i, o); got != "This page (FilterDemo)" {
			t.Errorf("group[%d] = %q, want the page heading", i, got)
		}
	}
}
