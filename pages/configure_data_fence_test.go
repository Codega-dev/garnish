package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/omni/omnitable"
)

// TestFenceFilterRefs_SplitsRepresentableFromOpaque: string scalars and
// single supported-operator objects become editable constant clauses; _in
// lists, unsupported operators, and non-string operands stay opaque.
func TestFenceFilterRefs_SplitsRepresentableFromOpaque(t *testing.T) {
	raw := `{
		"status": "open",
		"title": {"_search": "crash"},
		"component": {"_in": ["glimmer", "glimmer/display"]},
		"rank": {"_gte": "3"},
		"count": 5
	}`
	refs, opaque := fenceFilterRefs(raw)

	if ref := refs["status"]; ref.Kind != models.RefKindConstant || ref.Source != "open" || ref.Operator() != "_eq" {
		t.Errorf("status ref = %+v, want constant open/_eq", ref)
	}
	if ref := refs["title"]; ref.Source != "crash" || ref.Op != models.OpSearch {
		t.Errorf("title ref = %+v, want constant crash/_search", ref)
	}
	if len(refs) != 2 {
		t.Errorf("refs = %+v, want exactly status + title", refs)
	}
	for _, k := range []string{"component", "rank", "count"} {
		if _, ok := opaque[k]; !ok {
			t.Errorf("%s should be preserved opaquely, got opaque=%+v", k, opaque)
		}
	}
}

// TestFenceBlock_RoundTripsThroughDoc: block → synthetic doc → block is
// lossless for table, columns, editable clauses, AND the opaque filter
// remainder — the _in component filter every generated wiki page carries
// must survive a wizard session untouched.
func TestFenceBlock_RoundTripsThroughDoc(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title", "origin", "coverageState"},
		Params: map[string]string{
			"table":  "requirements",
			"filter": `{"component":{"_in":["glimmer","glimmer/display"]},"status":"open"}`,
		},
	}
	doc, opaque := fenceDocFromBlock(blk)

	ds := datasetForTarget(doc, fenceTableTarget)
	if ds == nil {
		t.Fatal("no dataset projected from the block")
	}
	if got := ds.Fields(); !reflect.DeepEqual(got, []string{"title", "origin", "coverageState"}) {
		t.Fatalf("projected fields = %v", got)
	}
	if _, ok := ds.Filter["status"]; !ok {
		t.Fatalf("representable clause missing from projected filter: %+v", ds.Filter)
	}
	if _, ok := ds.Filter["component"]; ok {
		t.Fatal("_in clause must stay out of the editable filter")
	}

	out := fenceBlockFromDoc(doc, blk, opaque)
	if out.Params["table"] != "requirements" {
		t.Errorf("table = %q", out.Params["table"])
	}
	if !reflect.DeepEqual(out.Columns, blk.Columns) {
		t.Errorf("columns = %v, want %v", out.Columns, blk.Columns)
	}
	back, backOpaque := fenceFilterRefs(out.Params["filter"])
	if ref := back["status"]; ref.Source != "open" || ref.Operator() != "_eq" {
		t.Errorf("status did not round-trip: %+v", ref)
	}
	comp, ok := backOpaque["component"].(map[string]any)
	if !ok {
		t.Fatalf("component _in filter lost: %q", out.Params["filter"])
	}
	if in, ok := comp["_in"].([]any); !ok || len(in) != 2 || in[0] != "glimmer" {
		t.Errorf("component _in contents mangled: %+v", comp)
	}
}

// TestFenceBlock_UnboundAndUnbind: a table-less block projects to a
// dataset-free doc (the wizard's "pick a source" state), and a doc whose
// dataset was removed (the Standalone pick) maps back to an unbound block.
func TestFenceBlock_UnboundAndUnbind(t *testing.T) {
	blk := omnitable.Block{Query: "table", Params: map[string]string{}}
	doc, opaque := fenceDocFromBlock(blk)
	if datasetForTarget(doc, fenceTableTarget) != nil {
		t.Fatal("unbound block must project no dataset")
	}
	out := fenceBlockFromDoc(doc, blk, opaque)
	if out.Params["table"] != "" || len(out.Columns) != 0 {
		t.Errorf("unbound block round-trip = %+v", out)
	}
}

// TestFenceBlock_PreservesNonFilterParams: hierarchy, insertDefaults, and
// hand-authored computed:/actions: keys survive a wizard session — the
// adapter only owns table/columns/filter.
func TestFenceBlock_PreservesNonFilterParams(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":          "requirements",
			"hierarchy":      "parentId",
			"insertDefaults": `{"component": "glimmer/inputs"}`,
			"computed":       `{"label": {"func": "titleCase"}}`,
			"actions":        `{"open": {"label": "Open"}}`,
		},
	}
	doc, opaque := fenceDocFromBlock(blk)
	out := fenceBlockFromDoc(doc, blk, opaque)
	for k, want := range map[string]string{
		"hierarchy":      "parentId",
		"insertDefaults": `{"component": "glimmer/inputs"}`,
		"computed":       `{"label": {"func": "titleCase"}}`,
		"actions":        `{"open": {"label": "Open"}}`,
	} {
		if out.Params[k] != want {
			t.Errorf("Params[%q] = %q, want %q (full: %+v)", k, out.Params[k], want, out.Params)
		}
	}
}

// TestFenceBlock_UnbindKeepsNonFilterParams: unbinding (the Standalone
// pick) clears table/columns/filter but keeps the block's other keys, so
// rebinding later doesn't lose hierarchy or hand-authored bindings.
func TestFenceBlock_UnbindKeepsNonFilterParams(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":     "requirements",
			"hierarchy": "parentId",
			"computed":  `{"label": {"func": "titleCase"}}`,
			"filter":    `{"status": "open"}`,
		},
	}
	doc, opaque := fenceDocFromBlock(blk)
	_ = opaque
	// Simulate the Standalone pick: no dataset for the target.
	empty := doc
	empty.Datasets = nil
	out := fenceBlockFromDoc(empty, blk, map[string]any{})
	if out.Params["table"] != "" || len(out.Columns) != 0 {
		t.Errorf("unbind should clear table/columns: %+v", out)
	}
	if _, ok := out.Params["filter"]; ok {
		t.Errorf("unbind should clear the filter: %+v", out.Params)
	}
	if out.Params["hierarchy"] != "parentId" || out.Params["computed"] != `{"label": {"func": "titleCase"}}` {
		t.Errorf("unbind dropped non-filter params: %+v", out.Params)
	}
}

// fenceWizard opens a ConfigureData over blk with test schema closures,
// recording each committed block.
func fenceWizard(blk omnitable.Block, commits *[]omnitable.Block) (*ConfigureData, *models.Document) {
	doc, opaque := fenceDocFromBlock(blk)
	ct := NewConfigureData()
	ct.Configure(fenceTableTarget, bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"requirements", "tickets"} },
		columnsFor:  func(string) []string { return []string{"title", "origin", "coverageState", "status"} },
		columnsMeta: func(string) []schemaColumn { return nil },
		template:    func() (ids, labels []string) { return nil, nil },
		kind:        bindRows,
		fenceTable:  true,
		commit: func() {
			*commits = append(*commits, fenceBlockFromDoc(doc, blk, opaque))
		},
	})
	return ct, doc
}

// TestConfigureData_SourceComboShowsBoundTable: opening the wizard over a
// bound block must SHOW the bound table in the Source picker. The picker is
// an autocomplete combo — a bare Selected assignment leaves the trigger on
// its placeholder ("Select a table") even though requirements is bound.
func TestConfigureData_SourceComboShowsBoundTable(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params:  map[string]string{"table": "requirements"},
	}
	var commits []omnitable.Block
	ct, _ := fenceWizard(blk, &commits)
	if got := ct.picker.TableValue(); got != "requirements" {
		t.Fatalf("source combo value = %q, want requirements", got)
	}
}

// TestConfigureData_FenceStepsAndEdits: a fence session is Source/Bind/Filter
// (no Preview — the document is the preview), and a filter edit through the
// wizard commits a block whose body carries the new clause alongside the
// preserved opaque remainder.
func TestConfigureData_FenceStepsAndEdits(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":  "requirements",
			"filter": `{"component":{"_in":["glimmer"]}}`,
		},
	}
	var commits []omnitable.Block
	ct, _ := fenceWizard(blk, &commits)

	if got := ct.stepper.Count(); got != 3 {
		t.Fatalf("fence wizard has %d steps, want 3 (Source/Bind/Filter)", got)
	}
	for i := 0; i < ct.stepper.Count(); i++ {
		if ct.stepper.StepLabel(i) == "Display" {
			t.Fatal("Display step must be removed for a fence block")
		}
	}

	// Add a clause (first unfiltered field: title) and give it a value.
	ct.addClause()
	if len(ct.clauses) == 0 {
		t.Fatal("addClause did not build a clause row")
	}
	ct.clauses[len(ct.clauses)-1].valueEd.SetValue("crash")
	ct.persistFilters()

	if len(commits) == 0 {
		t.Fatal("edits did not commit")
	}
	last := commits[len(commits)-1]
	refs, opaque := fenceFilterRefs(last.Params["filter"])
	if ref := refs["title"]; ref.Source != "crash" {
		t.Errorf("authored clause missing from committed filter: %q", last.Params["filter"])
	}
	if _, ok := opaque["component"]; !ok {
		t.Errorf("opaque _in filter dropped by the commit: %q", last.Params["filter"])
	}
}
