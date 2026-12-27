package cards

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectmethods"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/canvas"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func TestSigMethodMatch_NoArgSignalToConstMethod(t *testing.T) {
	reg := catalog.New()
	btn := reg.Get("Button")          // Signals: [{Clicked}]
	stack := reg.Get("StackedWidget") // Methods: [{Select, [int]}]
	if btn == nil || stack == nil {
		t.Fatal("registry missing expected entries")
	}

	pairs := compatiblePairs(btn, stack)
	if len(pairs) != 1 {
		t.Fatalf("Button->StackedWidget: want 1 compatible pair, got %d (%+v)", len(pairs), pairs)
	}
	if pairs[0].sig.Name != "Clicked" || pairs[0].method.Name != "Select" {
		t.Errorf("want Clicked->Select, got %s->%s", pairs[0].sig.Name, pairs[0].method.Name)
	}

	// A receiver that declares no methods offers nothing to wire. Stated with a
	// bare entry rather than a real widget: this used to name Label, and started
	// failing the day Label gained wireable methods — which said nothing about
	// the rule under test.
	if got := compatiblePairs(btn, &catalog.Entry{Type: "NoMethods"}); len(got) != 0 {
		t.Errorf("a receiver with no methods should offer no pairs, got %+v", got)
	}
}

// TestPageCandidates_OffersPageMethodsOnly confirms the picker's whole
// offering: matching methods on the page receiver, in scan order, with the
// root as receiver. Widget methods, package functions and dialog actions
// are never offered — a page wrapper calls through to them instead.
func TestPageCandidates_OffersPageMethodsOnly(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.ID = "designer"
	doc.Root.Type = "Designer"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "btn1"},
		{Type: "StackedWidget", ID: "stack1"},
	}

	sc := NewSignalConnector("c", reg, doc)
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "HandleSelect", ParamTypes: []string{"int"}},
		{Name: "HandleSave"},
	})
	sc.SetSource("btn1", "Button")

	btn := reg.Get("Button")
	if btn == nil || len(btn.Signals) == 0 {
		t.Fatal("Button has no signals in registry")
	}
	var clickedSig catalog.SignalEntry
	for _, s := range btn.Signals {
		if s.Name == "Clicked" {
			clickedSig = s
			break
		}
	}

	cands := sc.pageCandidates(clickedSig)
	if len(cands) != 2 {
		t.Fatalf("page candidates = %+v, want exactly the two page handlers", cands)
	}
	for _, c := range cands {
		if c.kind != candPage || c.recvID != "designer" {
			t.Errorf("candidate = %+v, want a page-receiver target", c)
		}
	}
}

// TestRemoveWire_RemovesLegacyOpenDialogWire covers the one OpenDialog
// path that stays: wires authored before dialog actions left the offering
// still render (see the makeHandlerRow fallback) and delete by dialog
// name here.
func TestRemoveWire_RemovesLegacyOpenDialogWire(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{
		Wires: []models.Wire{
			{SenderID: "tbl", SignalName: "Activated", OpenDialog: "TicketDialog"},
			{SenderID: "tbl", SignalName: "Activated", ReceiverID: "page", Method: "Refresh"},
		},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("tbl", "Tree")

	sc.removeWire("tbl", "Activated", "", "", "TicketDialog", "")
	if len(doc.Wires) != 1 || doc.Wires[0].Method != "Refresh" {
		t.Errorf("want only the method wire remaining, got %+v", doc.Wires)
	}
}

// TestPageHandlerCandidates_OffersLiteralParams confirms page-handler
// candidates follow the buildable-call rule: the recvID points at the doc
// root (the page receiver var in emitted Build()), a payload-matching slot
// binds it, and literal-only params are offered as hardcoded constants —
// every signal can drive them as a side effect.
func TestPageHandlerCandidates_OffersLiteralParams(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.ID = "designer"
	doc.Root.Type = "Designer"
	doc.Root.Children = []models.NodeJSON{{Type: "ButtonGroup", ID: "sw1"}}

	sc := NewSignalConnector("c", reg, doc)
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "HandleDarkMode", ParamTypes: []string{"bool"}},
		{Name: "HandleSelect", ParamTypes: []string{"int"}},
		{Name: "HandleSave", ParamTypes: nil},
		{Name: "HandleRow", ParamTypes: []string{"RowActivated"}},
	})
	sc.SetSource("sw1", "ButtonGroup") // ButtonGroup.Changed(int)

	swEntry := reg.Get("ButtonGroup")
	if swEntry == nil {
		t.Fatal("ButtonGroup not in registry")
	}
	var changedSig catalog.SignalEntry
	for _, s := range swEntry.Signals {
		if s.Name == "Changed" {
			changedSig = s
			break
		}
	}

	cands := sc.pageCandidates(changedSig)
	// Changed(int) matches HandleSelect(int) by payload, HandleSave() as a
	// side effect discarding the payload, and HandleDarkMode(bool) as a
	// hardcoded constant. HandleRow(RowActivated) is excluded: a struct
	// slot no payload fills has no editor and no zero value.
	byName := map[string]string{}
	for _, c := range cands {
		byName[c.method.Name] = c.recvID
	}
	for _, want := range []string{"HandleSelect", "HandleSave", "HandleDarkMode"} {
		if byName[want] != "designer" {
			t.Errorf("%s should be offered on the page receiver, got %+v", want, cands)
		}
	}
	if _, ok := byName["HandleRow"]; ok {
		t.Errorf("HandleRow(RowActivated) cannot be built for an int payload, got %+v", cands)
	}
}

// TestBuildWireForCandidate_PassThrough covers the typed-payload case:
// a switch group's Changed(int) wired to a handler taking (int) yields a
// wire with PassSignalParam = true and no Args.
func TestBuildWireForCandidate_PassThrough(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.ID = "designer"
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("sw1", "ButtonGroup")

	sig := catalog.SignalEntry{Name: "Changed", ParamType: "int"}
	c := targetCandidate{
		recvID:   "designer",
		recvType: "Designer",
		method:   catalog.MethodEntry{Name: "HandleSelect", ParamTypes: []string{"int"}},
	}
	w := sc.buildWireForCandidate(sig, c, sc.sourceID, sc.sourceType)
	if w.SenderID != "sw1" || w.SignalName != "Changed" || w.ReceiverID != "designer" || w.Method != "HandleSelect" {
		t.Errorf("wire identity wrong: %+v", w)
	}
	if !w.PassSignalParam || len(w.Args) != 0 {
		t.Errorf("want PassSignalParam + no Args, got %+v", w)
	}
}

// TestBuildWireForCandidate_ConstArgs covers the nullary→literal-args case:
// Button.Clicked driving StackedWidget.Select(int) requires zero-filled args.
func TestBuildWireForCandidate_ConstArgs(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("btn1", "Button")

	sig := catalog.SignalEntry{Name: "Clicked"}
	c := targetCandidate{
		recvID:   "stack1",
		recvType: "StackedWidget",
		method:   catalog.MethodEntry{Name: "Select", ParamTypes: []string{"int"}},
	}
	w := sc.buildWireForCandidate(sig, c, sc.sourceID, sc.sourceType)
	if w.PassSignalParam {
		t.Errorf("PassSignalParam must be false: %+v", w)
	}
	if len(w.Args) != 1 {
		t.Fatalf("want 1 arg, got %d: %+v", len(w.Args), w.Args)
	}
}

// TestRemoveWire_RemovesAndFires confirms that removeWire deletes the matching
// wire from doc.Wires and fires OnWireRemoved once.
func TestRemoveWire_RemovesAndFires(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{
		Wires: []models.Wire{
			{SenderID: "btn1", SignalName: "Clicked", ReceiverID: "stack1", Method: "Select"},
			{SenderID: "btn1", SignalName: "Clicked", ReceiverID: "stack2", Method: "Select"},
			{SenderID: "other", SignalName: "Clicked", ReceiverID: "c", Method: "Z"},
		},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("btn1", "Button")

	removedCalls := 0
	sc.OnWireRemoved = func(pre []models.Wire) {
		removedCalls++
		if len(pre) != 3 {
			t.Errorf("pre-removal wires: want 3, got %d", len(pre))
		}
	}

	sc.removeWire(sc.sourceID, "Clicked", "stack1", "Select", "", "")

	if len(doc.Wires) != 2 {
		t.Fatalf("want 2 remaining wires, got %d: %+v", len(doc.Wires), doc.Wires)
	}
	for _, w := range doc.Wires {
		if w.ReceiverID == "stack1" && w.Method == "Select" {
			t.Errorf("removed wire still present: %+v", w)
		}
	}
	if removedCalls != 1 {
		t.Errorf("OnWireRemoved call count: want 1, got %d", removedCalls)
	}
}

// TestSetArg_PassesDeepPreSnapshot confirms setArg hands OnWireEdited a
// pre-mutation copy that later live edits cannot retroactively rewrite
// (the Args slice must be duplicated, not shared).
func TestSetArg_PassesDeepPreSnapshot(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{
		Wires: []models.Wire{
			{SenderID: "btn1", SignalName: "Clicked", ReceiverID: "stack1", Method: "Select",
				Args: []models.Arg{{Type: "int", Value: 1}}},
		},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("btn1", "Button")

	var pre []models.Wire
	sc.OnWireEdited = func(p []models.Wire) { pre = p }

	sc.setArg("btn1", "Clicked", "stack1", "Select", "", 0, models.Arg{Type: "int", Value: 2})

	if len(pre) != 1 {
		t.Fatalf("pre wires: want 1, got %d", len(pre))
	}
	if got, _ := pre[0].Args[0].Value.(int); got != 1 {
		t.Errorf("pre arg value: want 1, got %v", pre[0].Args[0].Value)
	}
	// Mutating live must not bleed into the captured pre.
	doc.Wires[0].Args[0] = models.Arg{Type: "int", Value: 3}
	if got, _ := pre[0].Args[0].Value.(int); got != 1 {
		t.Errorf("pre snapshot aliased live Args: want 1, got %v", got)
	}
}

// TestRemoveWire_PreservesOtherSignals confirms that removing a wire for one
// signal does not disturb wires belonging to a different signal.
func TestRemoveWire_PreservesOtherSignals(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{
		Wires: []models.Wire{
			{SenderID: "btn1", SignalName: "Clicked", ReceiverID: "stack1", Method: "Select"},
			{SenderID: "btn1", SignalName: "OtherSig", ReceiverID: "stack2", Method: "Select"},
		},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("btn1", "Button")

	sc.removeWire(sc.sourceID, "Clicked", "stack1", "Select", "", "")

	if len(doc.Wires) != 1 || doc.Wires[0].SignalName != "OtherSig" {
		t.Errorf("should have only OtherSig wire remaining, got: %+v", doc.Wires)
	}
}

// TestBuildWireForCandidate_FromSignalSlot covers the new multi-arg
// case: signal(T) → method(..., T, ...) defaults the first matching
// slot to FromSignal=true, other slots to constant zero values.
func TestBuildWireForCandidate_FromSignalSlot(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("sw1", "ButtonGroup")

	sig := catalog.SignalEntry{Name: "Changed", ParamType: "int"}
	cand := targetCandidate{
		recvID:   "designer",
		recvType: "Designer",
		method:   catalog.MethodEntry{Name: "HandleStateAt", ParamTypes: []string{"int", "bool"}},
	}
	w := sc.buildWireForCandidate(sig, cand, sc.sourceID, sc.sourceType)

	if w.PassSignalParam {
		t.Errorf("PassSignalParam should be false for multi-arg signature; the FromSignal flag carries it now")
	}
	if len(w.Args) != 2 {
		t.Fatalf("expected 2 args, got %d", len(w.Args))
	}
	if !w.Args[0].FromSignal {
		t.Errorf("args[0] (int) should be FromSignal by default — matches the signal payload type")
	}
	if w.Args[1].FromSignal {
		t.Errorf("args[1] should be a constant (bool), not FromSignal")
	}
}

// TestArgSelect_SetArgFromSignal confirms that setArg correctly stores a
// FromSignal binding — the write path makeArgSelect uses when the user picks
// "argN" from the Autocomplete dropdown. Each slot binds independently; no
// sibling is automatically demoted (unlike the old cycleFromSignal approach).
func TestArgSelect_SetArgFromSignal(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{
		Wires: []models.Wire{{
			SenderID: "sw1", SenderType: "ButtonGroup", SignalName: "Changed", SignalParamType: "int",
			ReceiverID: "designer", ReceiverType: "Designer", Method: "HandleStateAt",
			Args: []models.Arg{
				{Value: 3},
				{Value: true},
			},
		}},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("sw1", "ButtonGroup")

	// Pick "arg0" for slot 0 — slot 1 stays untouched.
	sc.setArg(sc.sourceID, "Changed", "designer", "HandleStateAt", "", 0,
		models.Arg{Type: "int", FromSignal: true, FromSignalIdx: 0})

	w := doc.Wires[0]
	if !w.Args[0].FromSignal || w.Args[0].FromSignalIdx != 0 {
		t.Errorf("slot 0: want FromSignal=true idx=0, got %+v", w.Args[0])
	}
	if w.Args[1].FromSignal {
		t.Errorf("slot 1 should be unaffected, got %+v", w.Args[1])
	}

	// Revert to a constant by writing a plain arg.
	sc.setArg(sc.sourceID, "Changed", "designer", "HandleStateAt", "", 0, models.Arg{Value: 7})
	w = doc.Wires[0]
	if w.Args[0].FromSignal {
		t.Errorf("slot 0 should be const after reverting, got %+v", w.Args[0])
	}
}

// TestSigMethodMatch_MultiArgPayloadRouting confirms the matcher offers
// signal(T) → method(...) when every slot is buildable — a payload type, a
// declared field, or a hardcoded literal — and rejects signatures with a
// slot no payload fills that no editor can hardcode.
func TestSigMethodMatch_MultiArgPayloadRouting(t *testing.T) {
	sig := catalog.SignalEntry{Name: "Changed", ParamType: "bool"}
	good := catalog.MethodEntry{Name: "HandleStateAt", ParamTypes: []string{"int", "bool"}}
	if !sigMethodMatch(sig, good) {
		t.Errorf("signal(bool) → method(int, bool) should match — one bool slot + literal int")
	}
	twoBool := catalog.MethodEntry{Name: "HandleBoolPair", ParamTypes: []string{"bool", "bool"}}
	if !sigMethodMatch(sig, twoBool) {
		t.Errorf("signal(bool) → method(bool, bool) should match — user picks which slot")
	}
	literals := catalog.MethodEntry{Name: "NoBool", ParamTypes: []string{"int", "string"}}
	if !sigMethodMatch(sig, literals) {
		t.Errorf("signal(bool) → method(int, string) should match — pure side effect with constants")
	}
	badNonLiteral := catalog.MethodEntry{Name: "Mixed", ParamTypes: []string{"bool", "Color"}}
	if sigMethodMatch(sig, badNonLiteral) {
		t.Errorf("signal(bool) → method(bool, Color) should NOT match — Color is not a literal type")
	}
}

// TestSigMethodMatch_PayloadedSignalToNullarySlot covers the row-Activated →
// dialog.Open() control-flow wire: a typed signal may fire a nullary slot,
// discarding the payload (the row identity reaches the detail via a data
// binding, not through Open's args).
func TestSigMethodMatch_PayloadedSignalToNullarySlot(t *testing.T) {
	activated := catalog.SignalEntry{Name: "Activated", ParamType: "RowActivated"}
	open := catalog.MethodEntry{Name: "Open"} // nullary
	if !sigMethodMatch(activated, open) {
		t.Error("signal(RowActivated) → Open() should match — payload discarded, slot fires as a side effect")
	}
	// A nullary signal → nullary slot still matches (unchanged).
	clicked := catalog.SignalEntry{Name: "Clicked"}
	if !sigMethodMatch(clicked, open) {
		t.Error("nullary signal → nullary slot should still match")
	}
}

// TestAddWire_AddsAndFires confirms that building a wire via buildWireForCandidate
// and appending it to doc.Wires matches the expected shape, and OnWireAdded fires.
func TestAddWire_AddsAndFires(t *testing.T) {
	reg := catalog.New()
	doc := &models.Document{}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSource("btn1", "Button")

	var added []models.Wire
	sc.OnWireAdded = func(w models.Wire) { added = append(added, w) }

	sig := catalog.SignalEntry{Name: "Clicked"}
	c := targetCandidate{
		recvID:   "stack1",
		recvType: "StackedWidget",
		method:   catalog.MethodEntry{Name: "Select", ParamTypes: []string{"int"}},
	}
	w := sc.buildWireForCandidate(sig, c, sc.sourceID, sc.sourceType)
	doc.Wires = append(doc.Wires, w)
	sc.OnWireAdded(w)

	if len(doc.Wires) != 1 || len(added) != 1 {
		t.Fatalf("want 1 wire + 1 callback, got wires=%d added=%d", len(doc.Wires), len(added))
	}
	if doc.Wires[0].ReceiverID != "stack1" || doc.Wires[0].Method != "Select" {
		t.Errorf("wrong wire: %+v", doc.Wires[0])
	}
}

// A string arg slot often names a widget (mergedCardDocs(cardID,
// recordID)), so the constant editor offers the page's node ids as
// free-solo completions — picking one writes the same constant Arg typed
// text would. Free text still commits for genuinely literal strings.
func TestStringArgSlot_OffersWidgetIDsAsCompletions(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.Root.ID = "page"
	doc.Root.Type = "Page"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Tree", ID: "Tree1"},
		{Type: "Container", ID: "card1"},
		{Type: "Label", ID: "lbl1"},
	}
	sc := NewSignalConnector("c", reg, doc)

	f, ok := sc.slotField("string")
	if !ok || f.Type != glimcat.FieldString {
		t.Fatalf("string slot field = %+v, want FieldString", f)
	}
	for _, want := range []string{"Tree1", "card1", "lbl1", "page"} {
		found := false
		for _, opt := range f.Options {
			if opt.Value == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("completions %v miss node id %q", f.Options, want)
		}
	}

	// Rendered: a wire holding card1 in its first string slot shows a
	// free-solo combo seeded with what the wire holds.
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "mergedCardDocs", ParamTypes: []string{"string", "string"}},
	})
	doc.Wires = []models.Wire{{
		SenderID: "Tree1", SenderType: "Tree", SignalName: "RowClicked",
		ReceiverID: "page", Method: "mergedCardDocs",
		Args: []models.Arg{{Value: "card1"}, {Value: ""}},
	}}
	sc.SetSource("Tree1", "Tree")
	layoutConnector(sc)
	row := findConnRow(sc, "/a0/v")
	if row == nil {
		t.Fatal("no value row for the first string slot")
	}
	ed := findCell(sc, "Connections-"+string(row.Key)+"-val")
	cb, ok := ed.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("string slot editor = %T, want *inputs.ComboBox with widget-id completions", ed)
	}
	if cb.ComboVariant() != inputs.ComboFreeSolo {
		t.Errorf("combo variant = %v, want FreeSolo so off-list strings still commit", cb.ComboVariant())
	}
	if got := cb.Value(); got != "card1" {
		t.Errorf("seeded combo value = %q, want card1", got)
	}
}

// findConnRow finds the first row, at any level of the connector's grid
// source, whose key ends in suffix.
func findConnRow(sc *SignalConnector, suffix string) *inputs.PropertyRow {
	var walk func(parent data.Key) *inputs.PropertyRow
	walk = func(parent data.Key) *inputs.PropertyRow {
		for _, r := range connRows(sc, parent) {
			if strings.HasSuffix(string(r.Key), suffix) {
				r := r
				return &r
			}
			if r.HasKids {
				if found := walk(r.Key); found != nil {
					return found
				}
			}
		}
		return nil
	}
	return walk("")
}

// With no document there are no ids to complete, so the slot keeps its
// plain text editor rather than an empty dropdown.
func TestStringArgSlot_WithoutDocKeepsTextEditor(t *testing.T) {
	reg := catalog.New()
	sc := NewSignalConnector("c", reg, nil)
	f, ok := sc.slotField("string")
	if !ok || f.Type != glimcat.FieldString || len(f.Options) != 0 {
		t.Fatalf("doc-less string slot field = %+v, want FieldString with no options", f)
	}
	row := sc.valueRow("h/a0/v", "Slot 1: string", "string", models.Arg{Value: "card1"})
	g := inputs.NewPropertyGrid("g")
	g.SetSource(newPropertyFuncSource(func() []inputs.PropertyRow { return []inputs.PropertyRow{row} }, nil))
	g.Measure(render.Constraints{MaxW: 640, MaxH: 480})
	g.Layout(render.Rect{W: 640, H: 480})
	if ed := findCell(g, "g-h/a0/v-val"); ed == nil {
		t.Fatal("doc-less string slot has no value cell")
	} else if _, ok := ed.(*inputs.TextInput); !ok {
		t.Fatalf("doc-less string slot editor = %T, want *inputs.TextInput", ed)
	}
}

// Live repro: parse the real plugins page (which now carries two
// databinding row wires), provision the connector exactly like the
// designer's Actions step, and render it.
func TestConnectorRepro_LivePluginsPage(t *testing.T) {
	useLightTheme()
	reg := catalog.New()
	// The page holds the approval card. The package that registers every
	// project widget imports this one, so its entry is stated here.
	reg.Register(&catalog.Entry{Type: "AccessRequestCard", Constructor: "NewAccessRequestCard", Qualifier: "cards"})
	sourcetrip.RegisterProjectWidget("AccessRequestCard", sourcetrip.ProjectWidget{
		Qualifier: "cards",
		Build:     func(string) core.Widget { return NewAccessRequestCard() },
	})
	reg.Register(&catalog.Entry{Type: "PluginPermissionsCard", Constructor: "NewPluginPermissionsCard", Qualifier: "cards"})
	sourcetrip.RegisterProjectWidget("PluginPermissionsCard", sourcetrip.ProjectWidget{
		Qualifier: "cards",
		Build:     func(string) core.Widget { return NewPluginPermissionsCard() },
	})
	doc, err := goread.Parse("../pages/plugins.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse plugins page: %v", err)
	}
	t.Logf("parsed %d wires", len(doc.Wires))
	for _, w := range doc.Wires {
		t.Logf("wire: %s.%s -> %s.%s args=%+v", w.SenderID, w.SignalName, w.ReceiverID, w.Method, w.Args)
	}
	byRecv := projectmethods.Scan("../pages")
	sc := NewSignalConnector("c", reg, doc)
	sc.SetPageHandlers(byRecv[doc.Root.Type])
	sc.SetSignalFilter([]string{"RowClicked", "Activated", "RowAction"})
	sc.SetSource("Tree1", "Tree")
	sc.Refresh()

	const W, H = 640, 520
	surf := canvas.NewCPUSurface(W, H)
	sc.Layout(render.Rect{X: 0, Y: 0, W: W, H: H})
	sc.Draw(surf)
	out := filepath.Join(os.TempDir(), "conn-live.png")
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	t.Logf("rendered to %s", out)
}

// Repro render: the Actions-step connector with a 2-arg page wire whose
// first slot holds a constant widget id (picked from the new completions)
// must render its rows — picking a handler blanked the live step.
func TestConnectorRepro_RendersConstantWidgetIDSlot(t *testing.T) {
	useLightTheme()
	reg := catalog.New()
	reg.Register(&catalog.Entry{Type: "NoMethods"})
	doc := models.New()
	doc.Root.ID = "page"
	doc.Root.Type = "Page"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Tree", ID: "Tree1"},
		{Type: "NoMethods", ID: "card1"},
		{Type: "NoMethods", ID: "card2"},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSignalFilter([]string{"RowClicked", "Activated", "RowAction"})
	sc.SetSource("Tree1", "Tree")
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "mergedCardDocs", ParamTypes: []string{"string", "string"}},
	})

	sig := rowSignal(t, reg)
	var picked *targetCandidate
	for _, c := range sc.pageCandidates(sig) {
		if c.method.Name == "mergedCardDocs" {
			c := c
			picked = &c
			break
		}
	}
	if picked == nil {
		t.Fatal("mergedCardDocs not offered")
	}
	w := sc.buildWireForCandidate(sig, *picked, "Tree1", "Tree")
	doc.Wires = append(doc.Wires, w)
	// User picks the widget id from the new completions into slot 0.
	sc.setArg("Tree1", "RowClicked", "page", "mergedCardDocs", "", 0, models.Arg{Value: "card1"})
	sc.Refresh()

	const W, H = 460, 260
	surf := canvas.NewCPUSurface(W, H)
	natural := sc.Measure(render.Constraints{MaxW: W, MaxH: H})
	t.Logf("connector natural size: %+v", natural)
	sc.Layout(render.Rect{X: 0, Y: 0, W: W, H: H})
	sc.Draw(surf)
	out := filepath.Join(os.TempDir(), "conn-repro.png")
	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	t.Logf("rendered to %s", out)
}
func TestConnectorRepro_RowsStayLabelledAfterPick(t *testing.T) {
	reg := catalog.New()
	reg.Register(&catalog.Entry{Type: "NoMethods"})
	doc := models.New()
	doc.Root.ID = "page"
	doc.Root.Type = "Page"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Tree", ID: "Tree1"},
		{Type: "NoMethods", ID: "card1"},
	}
	sc := NewSignalConnector("c", reg, doc)
	sc.SetSignalFilter([]string{"RowClicked", "Activated", "RowAction"})
	sc.SetSource("Tree1", "Tree")
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "mergedCardDocs", ParamTypes: []string{"string", "string"}},
	})

	sig := rowSignal(t, reg)
	for _, c := range sc.pageCandidates(sig) {
		if c.method.Name == "mergedCardDocs" {
			w := sc.buildWireForCandidate(sig, c, "Tree1", "Tree")
			doc.Wires = append(doc.Wires, w)
		}
	}
	sc.Refresh()

	var assertLabelled func(parent data.Key)
	assertLabelled = func(parent data.Key) {
		for _, r := range connRows(sc, parent) {
			if r.Label == "" && r.Note == "" {
				t.Errorf("blank grid row %q (no label, no note)", r.Key)
			}
			if r.HasKids {
				assertLabelled(r.Key)
			}
		}
	}
	assertLabelled("")
	if len(connRows(sc, "")) == 0 {
		t.Error("connector grid has no signal sections")
	}
}
