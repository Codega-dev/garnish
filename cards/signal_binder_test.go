package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/workflowgraph"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func TestSignalBinder_UnwiredFiltersByCompatibility(t *testing.T) {
	b := NewSignalBinder("tb-test", TicketEnterSignal())
	b.SetCandidates([]BinderCandidate{
		{Label: "Dismiss()", Method: catalog.MethodEntry{Name: "Dismiss"}},
		{Label: "Bad(Widget)", Method: catalog.MethodEntry{Name: "Bad", ParamTypes: []string{"Widget"}}},
	})
	avail := b.unwired()
	if len(avail) != 1 || avail[0].Method.Name != "Dismiss" {
		t.Fatalf("unwired = %+v, want only Dismiss", avail)
	}
}

func TestSignalBinder_BuildBindingDefaultsPassThrough(t *testing.T) {
	b := NewSignalBinder("tb-test", TicketEnterSignal())
	b.SetCandidates(StubHandlerCandidates())
	var runChecks BinderCandidate
	for _, c := range b.candidates {
		if c.Method.Name == "RunChecks" {
			runChecks = c
		}
	}
	bd := b.buildBinding(runChecks)
	if !bd.passThrough {
		t.Error("RunChecks(string) on OnEnter(string) should be compact pass-through")
	}
	var autoAssign BinderCandidate
	for _, c := range b.candidates {
		if c.Method.Name == "AutoAssign" {
			autoAssign = c
		}
	}
	bd = b.buildBinding(autoAssign)
	if bd.passThrough || len(bd.args) != 2 {
		t.Fatalf("AutoAssign(string,int) should seed 2 arg slots, got %+v", bd)
	}
	if !bd.args[0].FromSignal {
		t.Error("first slot should default-bind the ticket payload")
	}
	if bd.args[1].FromSignal {
		t.Error("int slot has no ticket source, should stay a constant")
	}
}

func TestSignalBinder_SourcesOfferPayloadAndField(t *testing.T) {
	b := NewSignalBinder("tb-test", TicketEnterSignal())
	srcs := b.sources("string")
	labels := map[string]bool{}
	for _, s := range srcs {
		labels[s.Label] = true
	}
	if !labels["arg0"] || !labels[".Key"] {
		t.Errorf("string sources = %+v, want arg0 and .Key", srcs)
	}
}

func TestWorkflowStateCard_BinderVisibility(t *testing.T) {
	plugin := NewWorkflowStateCard()
	plugin.SetWorkflowState(workflowgraph.State{Name: "queued", Category: "todo", Kind: "plugin"})
	if plugin.HandlerRow() == nil {
		t.Fatal("plugin state should construct a handler row")
	}
	if !plugin.HandlerVisible() {
		t.Error("plugin state should show the handler row")
	}
	computer := NewWorkflowStateCard()
	computer.SetWorkflowState(workflowgraph.State{Name: "queued", Category: "todo", Kind: "computer"})
	if !computer.HandlerVisible() {
		t.Error("computer alias should also show the handler row")
	}
	human := NewWorkflowStateCard()
	human.SetWorkflowState(workflowgraph.State{Name: "confirmed", Category: "in_progress", Kind: "human"})
	if human.HandlerVisible() {
		t.Error("human state should hide the handler row")
	}
}

func TestSignalBinder_ChildIDsUniquePerInstance(t *testing.T) {
	a := NewSignalBinder("same-id", TicketEnterSignal())
	c := NewSignalBinder("same-id", TicketEnterSignal())
	ids := map[string]bool{}
	for _, id := range descendantIDs(a) {
		ids[id] = true
	}
	for _, id := range descendantIDs(c) {
		if ids[id] {
			t.Fatalf("duplicate descendant ID %q across binder instances sharing a widget id", id)
		}
	}
}

// descendantIDs walks the whole subtree under w.
func descendantIDs(w core.Widget) []string {
	var out []string
	var walk func(x core.Widget)
	walk = func(x core.Widget) {
		if x == nil {
			return
		}
		for _, ch := range x.Children() {
			out = append(out, ch.ID())
			walk(ch)
		}
	}
	walk(w)
	return out
}

// TestSignalBinder_SectionGroupsHeaderAndIndentedRows pins the visual
// contract: one outlined section holding the signal header plus an
// indented rows container — never bare rows beside a bare label.
func TestSignalBinder_SectionGroupsHeaderAndIndentedRows(t *testing.T) {
	b := NewSignalBinder("tb-section", TicketEnterSignal())
	b.SetCandidates(StubHandlerCandidates())
	b.SetBoundHandler("RunChecks")
	kids := b.Children()
	if len(kids) != 1 {
		t.Fatalf("binder children = %d, want exactly the section", len(kids))
	}
	section, ok := kids[0].(*inputs.Container)
	if !ok {
		t.Fatalf("binder child = %T, want *inputs.Container", kids[0])
	}
	if section.Variant() != theme.ContainerOutlined {
		t.Errorf("section variant = %v, want Outlined (the shared outline)", section.Variant())
	}
	if pad := section.EffectivePadding(); pad.Top > theme.Active().Tokens.Space(2) || pad.Bottom > theme.Active().Tokens.Space(2) {
		t.Errorf("section padding = %+v, want tight top/bottom so the node stays dense", pad)
	}
	secKids := section.Children()
	if len(secKids) != 2 {
		t.Fatalf("section children = %d, want header + rows", len(secKids))
	}
	hdr, ok := secKids[0].(*inputs.Label)
	if !ok || !strings.Contains(hdr.Text, "OnEnter") {
		t.Errorf("section header = %v, want the signal label", secKids[0])
	}
	rows, ok := secKids[1].(*inputs.Container)
	if !ok {
		t.Fatalf("section rows = %T, want *inputs.Container", secKids[1])
	}
	if st := rows.Style(); st == nil || st.Padding.Left <= 0 {
		t.Error("rows container has no left padding, want the handlers indented under the signal")
	}
	// Grid cells build lazily from Measure/Layout, so the binder must be
	// laid out before the descendant walk can see a row's cells.
	b.Measure(render.Constraints{MaxW: 400, MaxH: 300})
	b.Layout(render.Rect{W: 400, H: 300})
	found := false
	for _, id := range descendantIDs(rows) {
		if strings.Contains(id, "-row-") {
			found = true
		}
	}
	if !found {
		t.Error("no handler row inside the rows container")
	}
	for _, ch := range b.Children() {
		if strings.Contains(ch.ID(), "-row-") {
			t.Errorf("handler row %q is a direct binder child, want it nested in the rows container", ch.ID())
		}
	}
}

func TestSignalBinder_SingleReplacesAndHidesPicker(t *testing.T) {
	b := NewSignalBinder("tb-single", TicketEnterSignal())
	b.Single = true
	b.SetCandidates(StubHandlerCandidates())
	if b.makeAddRow() == nil {
		t.Fatal("empty single binder should offer the picker")
	}
	b.bindings = []binderBinding{b.buildBinding(b.candidates[0])}
	b.refresh()
	if b.makeAddRow() != nil {
		t.Error("bound single binder should hide the picker until ✕ clears it")
	}
	if got := b.BindingCount(); got != 1 {
		t.Fatalf("bindings = %d, want 1", got)
	}
}

func TestSignalBinder_SetBoundHandlerSeedsAndClears(t *testing.T) {
	b := NewSignalBinder("tb-seed", TicketEnterSignal())
	b.SetCandidates(StubHandlerCandidates())
	b.SetBoundHandler("mci.bugs.fix")
	if got := b.BoundHandler(); got != "mci.bugs.fix" {
		t.Fatalf("BoundHandler = %q, want the stored value even when unknown", got)
	}
	if got := b.BindingCount(); got != 1 {
		t.Fatalf("bindings = %d, want the seeded row to render", got)
	}
	before := len(b.Children())
	b.SetBoundHandler("mci.bugs.fix")
	if got := len(b.Children()); got != before {
		t.Error("re-seeding the same value should not churn rows")
	}
	b.SetBoundHandler("")
	if got := b.BoundHandler(); got != "" {
		t.Errorf("BoundHandler after clear = %q, want empty", got)
	}
}

// TestSignalBinder_StampedRowsFollowBindings pins the grid-rows contract:
// the rows grid pages one handler row per binding, in attach order — a
// note per call, argument-slot rows under it — with the add picker after
// the grid. Several bindings show several rows, fewer show fewer, and
// none shows no rows at all.
func TestSignalBinder_StampedRowsFollowBindings(t *testing.T) {
	b := NewSignalBinder("tb-stamped", TicketEnterSignal())
	b.SetCandidates(StubHandlerCandidates())
	// page returns the rows the grid source serves under parent.
	page := func(parent data.Key) []inputs.PropertyRow {
		var out []inputs.PropertyRow
		b.rowsSrc.Page(parent, 0, 0, func(p data.Page[inputs.PropertyRow], _ error) { out = p.Items })
		return out
	}
	// shown lists every row the grid would page: each top-level key, the
	// kids of a row with them indented under it.
	shown := func() []string {
		var out []string
		var walk func(parent data.Key, depth int)
		walk = func(parent data.Key, depth int) {
			for _, r := range page(parent) {
				out = append(out, strings.Repeat("  ", depth)+string(r.Key))
				if r.HasKids {
					walk(r.Key, depth+1)
				}
			}
		}
		walk("", 0)
		return out
	}
	check := func(label string, want []string) {
		t.Helper()
		got := shown()
		if strings.Join(got, " | ") != strings.Join(want, " | ") {
			t.Fatalf("%s: grid rows\n  %q\nwant\n  %q", label, got, want)
		}
	}

	// RunChecks(string) passes through, AutoAssign(string, int) carries a
	// source select and an int value row, Dismiss() is nullary.
	b.bindings = []binderBinding{
		b.buildBinding(b.candidates[0]),
		b.buildBinding(b.candidates[1]),
		b.buildBinding(b.candidates[3]),
	}
	b.refresh()
	check("several", []string{
		"row-0",
		"row-1",
		"  row-1/a0",
		"  row-1/a1/v",
		"row-2",
	})
	top := page("")
	if len(top) != 3 || top[0].Label != "RunChecks(string)" || top[1].Label != "AutoAssign(string, int)" || top[2].Label != "Dismiss()" {
		t.Fatalf("handler rows = %+v, want RunChecks(string), AutoAssign(string, int), Dismiss()", top)
	}
	kids := page("row-1")
	if len(kids) != 2 || kids[0].Key != "row-1/a0" || kids[0].Field.Type != glimcat.FieldEnum || kids[0].Value != "arg0" {
		t.Errorf("row-1 slot 1 = %+v, want the FieldEnum source row valued arg0", kids)
	}
	if len(kids) != 2 || kids[1].Key != "row-1/a1/v" || kids[1].Field.Type != glimcat.FieldInt {
		t.Errorf("row-1 slot 2 = %+v, want the FieldInt value row", kids)
	}
	b.Measure(render.Constraints{MaxW: 400, MaxH: 300})
	b.Layout(render.Rect{W: 400, H: 300})
	found := false
	for _, id := range descendantIDs(b) {
		if id == b.prefix+"-grid-row-0-act-remove" {
			found = true
		}
	}
	if !found {
		t.Error("no remove action cell " + b.prefix + "-grid-row-0-act-remove after layout")
	}
	hostKids := b.rowsHost.Children()
	if len(hostKids) == 0 || hostKids[len(hostKids)-1].ID() != b.prefix+"-add" {
		t.Error("the add picker is not the last child of the rows container")
	}

	b.bindings = b.bindings[1:2]
	b.refresh()
	check("fewer", []string{
		"row-0",
		"  row-0/a0",
		"  row-0/a1/v",
	})
	if top := page(""); len(top) != 1 || top[0].Label != "AutoAssign(string, int)" {
		t.Errorf("handler rows = %+v, want the single AutoAssign(string, int) row", top)
	}

	b.bindings = nil
	b.refresh()
	check("none", nil)
	if !b.addPicker.IsVisible() {
		t.Error("the add picker should still show with no bindings")
	}
}

// TestSignalBinder_GridEditsWriteArgs pins the grid's write paths: a value
// row writes its constant through without a rebuild (the editor keeps
// focus), a source row's switch to Constant rebinds the slot and rebuilds
// (the value row appears), and the remove action detaches the binding.
func TestSignalBinder_GridEditsWriteArgs(t *testing.T) {
	b := NewSignalBinder("tb-edits", TicketEnterSignal())
	b.SetCandidates(StubHandlerCandidates())
	b.bindings = []binderBinding{b.buildBinding(b.candidates[1])}
	b.refresh()
	fired := 0
	b.OnChanged = func() { fired++ }

	rowsBefore := b.rows
	b.OnRowsEdited(inputs.PropertyEdited{Key: "row-0/a1/v", Value: 3})
	if got := b.bindings[0].args[1].Value; got != 3 {
		t.Errorf("int arg after the value edit = %v, want 3", got)
	}
	if fired != 1 {
		t.Errorf("OnChanged fired %d times after the value edit, want 1", fired)
	}
	if len(b.rows) != len(rowsBefore) || (len(rowsBefore) > 0 && &b.rows[0] != &rowsBefore[0]) {
		t.Error("the value edit rebuilt the row snapshot; it should write through without a refresh")
	}

	b.OnRowsEdited(inputs.PropertyEdited{Key: "row-0/a0", Value: binderOther})
	if b.bindings[0].args[0].FromSignal {
		t.Error("picking Constant should rebind slot 1 to a constant")
	}
	var valueRow bool
	for _, k := range b.kids["row-0"] {
		if k.Key == "row-0/a0/v" {
			valueRow = true
		}
	}
	if !valueRow {
		t.Error("no row-0/a0/v value row after the slot became a constant")
	}

	b.OnRowsAction(inputs.PropertyActionEvent{Key: "row-0", Action: "remove"})
	if got := b.BindingCount(); got != 0 {
		t.Errorf("bindings after remove = %d, want 0", got)
	}
}
