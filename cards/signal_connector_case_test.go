package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// caseConnectorDoc is a Tree bound to a dataset whose last column is an action
// button, plus a seeded delete wire scoped to it — the shape addActionColumn
// authors.
func caseConnectorDoc() *models.Document {
	doc := models.New()
	doc.Root.Children = []models.NodeJSON{{Type: "Tree", ID: "grid"}}
	doc.Datasets = []models.Dataset{{
		Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "", Action: &models.ColumnAction{Label: "Assign"}},
		},
	}}
	doc.Wires = []models.Wire{{
		SenderID: "grid", SenderType: "Tree",
		SignalName: "RowAction", SignalParamType: "RowActionEvent",
		ReceiverID: "grid", ReceiverType: "Tree", Method: "DeleteRow",
		Args: []models.Arg{{Type: "RowActivated", FromSignal: true}},
		Case: "1",
	}}
	return doc
}

// connRows pages the rows the connector's grid source serves under parent
// ("" for the headings).
func connRows(sc *SignalConnector, parent data.Key) []inputs.PropertyRow {
	var out []inputs.PropertyRow
	sc.ConnectionsSource().Page(parent, 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		if err == nil {
			out = p.Items
		}
	})
	return out
}

// headings lists the connector grid's signal heading labels.
func headings(sc *SignalConnector) []string {
	var out []string
	for _, r := range connRows(sc, "") {
		out = append(out, r.Label)
	}
	return out
}

// connSection is one signal heading with the rows under it (handler rows,
// then the add row).
type connSection struct {
	row  inputs.PropertyRow
	kids []inputs.PropertyRow
}

func findHeading(sc *SignalConnector, substr string) *connSection {
	for _, r := range connRows(sc, "") {
		if strings.Contains(r.Label, substr) {
			return &connSection{row: r, kids: connRows(sc, r.Key)}
		}
	}
	return nil
}

// findCell finds the widget with id anywhere under root.
func findCell(root core.Widget, id string) core.Widget {
	if root == nil {
		return nil
	}
	if root.ID() == id {
		return root
	}
	for _, ch := range root.Children() {
		if w := findCell(ch, id); w != nil {
			return w
		}
	}
	return nil
}

// layoutConnector measures and lays the connector out at 640x480, so the
// grid pages its rows and builds their cells.
func layoutConnector(sc *SignalConnector) {
	sc.Measure(render.Constraints{MaxW: 640, MaxH: 480})
	sc.Layout(render.Rect{W: 640, H: 480})
}

// A cased signal never shows its bundle heading: each action column fans out
// as its own section, labelled by its button, and a tree with no action
// columns shows no RowAction section at all — one heading for the bundle
// would wire every button at once.
func TestConnector_CasedSignalFansOutPerActionColumn(t *testing.T) {
	doc := caseConnectorDoc()
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("grid", "Tree")

	got := headings(sc)
	var plainRowAction, fanned bool
	for _, h := range got {
		if h == "RowAction" {
			plainRowAction = true
		}
		if strings.Contains(h, "Assign button") {
			fanned = true
		}
	}
	if plainRowAction {
		t.Errorf("bundle RowAction heading shown alongside the fan-out: %v", got)
	}
	if !fanned {
		t.Errorf("no per-column heading for the Assign button: %v", got)
	}

	// The seeded delete wire hangs under the fanned heading (its case), and
	// its wireKey carries the case so the ✕ removes the right wire.
	sec := findHeading(sc, "Assign button")
	if sec == nil {
		t.Fatal("fanned heading missing")
	}
	// kids = handler rows + trailing Add row
	if len(sec.kids) != 2 {
		t.Fatalf("want 1 handler + 1 add row under the button heading, got %d", len(sec.kids))
	}
	key, ok := sc.wireByKey[sec.kids[0].Key]
	if !ok {
		t.Fatal("handler row not registered in wireByKey")
	}
	if key.caseValue != "1" || key.method != "DeleteRow" {
		t.Errorf("wireKey = %+v, want DeleteRow with case 1", key)
	}
}

// The tree with no action columns offers no RowAction section: nothing can
// fire the signal, so a heading would be a dead control.
func TestConnector_NoActionColumnsNoRowActionSection(t *testing.T) {
	doc := caseConnectorDoc()
	doc.Datasets[0].Columns = doc.Datasets[0].Columns[:1] // drop the action column
	doc.Wires = nil
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("grid", "Tree")

	for _, h := range headings(sc) {
		if strings.Contains(h, "RowAction") || strings.Contains(h, "button") {
			t.Errorf("RowAction offered with no action columns: %v", headings(sc))
		}
	}
}

// The signal filter scopes the connector to the named signals — the wizard's
// Row behaviour section shows a table's row-level surface, nothing else.
func TestConnector_SignalFilterScopesTheTree(t *testing.T) {
	doc := caseConnectorDoc()
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("grid", "Tree")
	sc.SetSignalFilter([]string{"RowClicked", "Activated", "RowAction"})

	got := headings(sc)
	if len(got) != 3 {
		t.Fatalf("filtered headings = %v, want RowClicked + Activated + the fanned button", got)
	}
	for _, h := range got {
		if strings.Contains(h, "SelectionChanged") || strings.Contains(h, "DeleteError") {
			t.Errorf("filter leaked %q", h)
		}
	}

	// Clearing the filter restores the full surface.
	sc.SetSignalFilter(nil)
	if len(headings(sc)) <= 3 {
		t.Errorf("cleared filter still scoped: %v", headings(sc))
	}
}

// A candidate wired for one column's button stays available for another
// column's: dedup is scoped to the case, not the method.
func TestConnector_CaseScopedDedup(t *testing.T) {
	doc := caseConnectorDoc()
	// Second action column, no wire yet.
	doc.Datasets[0].Columns = append(doc.Datasets[0].Columns,
		models.ColumnBinding{Field: "", Action: &models.ColumnAction{Label: "Archive"}})
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("grid", "Tree")
	sc.SetPageHandlers([]catalog.MethodEntry{
		{Name: "HandleRowAction", ParamTypes: []string{"string"}},
	})

	entry := catalog.New().Get("Tree")
	var rowAction catalog.SignalEntry
	for _, s := range entry.Signals {
		if s.Name == "RowAction" {
			rowAction = s
			break
		}
	}
	eff := rowAction
	eff.ParamType = rowAction.Case.ParamType
	eff.ParamTypes = nil

	cands := sc.pageCandidates(eff)
	if !hasCandidate(cands, sc.doc.Root.ID, "HandleRowAction") {
		t.Fatalf("page HandleRowAction not offered for a cased signal: %+v", cands)
	}

	// Column 1 wires it; column 2 must still offer it.
	doc.Wires = append(doc.Wires, models.Wire{
		SenderID: "grid", SenderType: "Tree",
		SignalName: "RowAction", SignalParamType: eff.ParamType,
		ReceiverID: sc.doc.Root.ID, Method: "HandleRowAction",
		Args: []models.Arg{{Value: ""}}, Case: "1",
	})
	if avail := sc.unwiredCandidates(eff, cands, "grid", "2"); !hasCandidate(avail, sc.doc.Root.ID, "HandleRowAction") {
		t.Error("HandleRowAction unavailable for column 2 though only column 1 wired it")
	}
	if avail := sc.unwiredCandidates(eff, cands, "grid", "1"); hasCandidate(avail, sc.doc.Root.ID, "HandleRowAction") {
		t.Error("HandleRowAction still offered for column 1, which already wired it")
	}
}

func hasCandidate(cands []targetCandidate, recvID, method string) bool {
	for _, c := range cands {
		if c.recvID == recvID && c.method.Name == method {
			return true
		}
	}
	return false
}

// A handler row whose target can't be resolved right now (an untitled page
// before its handler scan, a receiver renamed underneath the wire) must still
// show its arg editors, read off the wire's own Arg types — otherwise the row
// collapses to bare parens and the args it WILL emit are invisible and
// uneditable.
func TestConnector_UnresolvedHandlerKeepsItsArgEditors(t *testing.T) {
	doc := caseConnectorDoc()
	doc.Wires = append(doc.Wires, models.Wire{
		SenderID: "grid", SenderType: "Tree",
		SignalName: "RowClicked", SignalParamType: "RowActivated",
		ReceiverID: "ghost", ReceiverType: "Board", Method: "OnRowPicked", // no such candidate
		Args: []models.Arg{{Type: "RowActivated", FromSignal: true}, {Type: "string", Value: "detail"}},
	})
	sc := NewSignalConnector("c", catalog.New(), doc)
	sc.SetSource("grid", "Tree")

	sec := findHeading(sc, "RowClicked")
	if sec == nil || len(sec.kids) < 2 {
		t.Fatalf("RowClicked section missing its handler row: %+v", sec)
	}
	h := sec.kids[0]
	if !h.HasKids {
		t.Fatalf("unresolved handler row %q has no slot rows", h.Label)
	}
	// Both slots, read off the wire's own Arg types: a source select for the
	// RowActivated slot and the string constant's typed value row.
	var src, val *inputs.PropertyRow
	slots := connRows(sc, h.Key)
	for i := range slots {
		switch slots[i].Key {
		case h.Key + "/a0":
			src = &slots[i]
		case h.Key + "/a1/v":
			val = &slots[i]
		}
	}
	if src == nil || src.Field.Type != glimcat.FieldEnum {
		t.Fatalf("slot 1 has no source select: %+v", slots)
	}
	if val == nil || val.Field.Type != glimcat.FieldString || val.Value != "detail" {
		t.Fatalf("slot 2 has no string value row holding detail: %+v", slots)
	}

	// Rendered, the string constant's editor holds a TextInput (the free-text
	// combo over the page's node ids is a TextInput trigger).
	layoutConnector(sc)
	cell := findCell(sc, "Connections-"+string(val.Key)+"-val")
	if cell == nil {
		t.Fatal("string constant slot has no rendered value cell")
	}
	var sawText bool
	var findText func(w core.Widget)
	findText = func(w core.Widget) {
		if _, ok := w.(*inputs.TextInput); ok {
			sawText = true
		}
		for _, k := range w.Children() {
			findText(k)
		}
	}
	findText(cell)
	if !sawText {
		t.Error("string constant slot has no TextInput editor")
	}
}
