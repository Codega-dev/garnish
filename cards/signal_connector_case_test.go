package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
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

// headings flattens the connector tree's section labels.
func headings(sc *SignalConnector) []string {
	var out []string
	tree := sc.tree()
	if tree == nil || tree.Root() == nil {
		return out
	}
	for _, n := range tree.Root().Children {
		out = append(out, n.Label)
	}
	return out
}

func findHeading(sc *SignalConnector, substr string) *inputs.TreeNode {
	tree := sc.tree()
	if tree == nil || tree.Root() == nil {
		return nil
	}
	for _, n := range tree.Root().Children {
		if strings.Contains(n.Label, substr) {
			return n
		}
	}
	return nil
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
	// children = handler rows + trailing Add row
	if len(sec.Children) != 2 {
		t.Fatalf("want 1 handler + 1 add row under the button heading, got %d", len(sec.Children))
	}
	key, ok := sc.wireKeyByNode[sec.Children[0]]
	if !ok {
		t.Fatal("handler row not registered in wireKeyByNode")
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
	if sec == nil || len(sec.Children) < 2 {
		t.Fatalf("RowClicked section missing its handler row: %+v", sec)
	}
	row := sec.Children[0].Cells[0]
	// The row is a horizontal composite: "ghost.OnRowPicked(" + editors + ")".
	// With two args resolved off the wire it must carry more than the two
	// scaffolding labels — an arg select for the RowActivated slot and a text
	// input for the string constant.
	kids := row.Children()
	if len(kids) < 4 {
		t.Fatalf("unresolved handler row has %d children, want the two arg editors between the parens: %v", len(kids), kids)
	}
	// The constant's TextInput may sit inside the select+editor wrap (a slot
	// the signal can also feed — payload, field, or column — pairs the source
	// select with the typed editor), so search the subtree, not one level.
	var sawText bool
	var findText func(ws []core.Widget)
	findText = func(ws []core.Widget) {
		for _, k := range ws {
			if _, ok := k.(*inputs.TextInput); ok {
				sawText = true
			}
			findText(k.Children())
		}
	}
	findText(kids)
	if !sawText {
		t.Error("string constant slot has no TextInput editor")
	}
}
