package datasetio

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// bugsDerivedDataset is the bugs page's exclusion clause: union of the done
// states and the plugin-turn states, each gated by its switch group.
func bugsDerivedDataset() models.Dataset {
	return models.Dataset{
		Name:   "bugs",
		Target: "bugs-table",
		Op:     ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "state.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "stateId"}},
		},
		Filter: map[string]models.Ref{
			"stateId": {
				Kind:    models.RefKindDerived,
				Op:      models.OpNin,
				OnEmpty: models.EmptyDropClause,
				Derived: []models.StatePredicate{
					{Gate: "hide-done", Field: "category", Value: "done"},
					{Gate: "hide-waiting", Field: "kind", Value: "plugin"},
				},
			},
		},
	}
}

func derivedTypes() map[string]string {
	return map[string]string{"bugs-table": "Table", "hide-done": "ButtonGroup", "hide-waiting": "ButtonGroup"}
}

// TestEmitBindData_DerivedClause wires a switch-gated state exclusion: the
// state-id cache, now the union (no kinds) cache, a Read unioning the enabled
// predicates (nil while empty, so DropClause omits it), a chained gate
// subscription, and a Drain→Refresh pump so newly resolved ids apply.
func TestEmitBindData_DerivedClause(t *testing.T) {
	got, err := EmitBindData([]models.Dataset{bugsDerivedDataset()}, bindContext(derivedTypes()))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		`bugs_tableStateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)`,
		`if hide_done.SwitchOn() { out = append(out, bugs_tableStateIDs.Matching("category", "done")...) }`,
		`if hide_waiting.SwitchOn() { out = append(out, bugs_tableStateIDs.Matching("kind", "plugin")...) }`,
		`if len(out) == 0 { return nil }`,
		`hide_done.SubscribeChanged(func(int) { notify() })`,
		`hide_waiting.SubscribeChanged(func(int) { notify() })`,
		`Op: "_nin"`,
		`OnEmpty: databinding.DropClause`,
		`if bugs_tableStateIDs.Drain() {`,
		`bugsBinding.Refresh()`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("derived bindData missing %q:\n%s", want, got)
		}
	}
	// The cache is constructed ahead of the binding that closes over it.
	mkCache := `bugs_tableStateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)`
	mkBind := `bugsBinding := databinding.Bind(`
	if i, j := strings.Index(got, mkCache), strings.Index(got, mkBind); i < 0 || j < 0 || i > j {
		t.Errorf("state-id cache must be constructed before the binding:\n%s", got)
	}
}

// TestEmitBindData_DerivedGateFindsSwitches: the gates must resolve through
// FindByID or the emitted Read names vars that don't exist.
func TestEmitBindData_DerivedGateFindsSwitches(t *testing.T) {
	got, err := EmitBindData([]models.Dataset{bugsDerivedDataset()}, bindContext(derivedTypes()))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	for _, want := range []string{
		`hide_done, _ := core.FindByID(p, "hide-done").(*inputs.ButtonGroup)`,
		`hide_waiting, _ := core.FindByID(p, "hide-waiting").(*inputs.ButtonGroup)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("gates must be looked up, missing %q:\n%s", want, got)
		}
	}
}

// TestEmitBindData_DerivedErrors: an empty predicate set, an unknown gate,
// and a gate with no bool output are authoring errors, not silent no-ops.
func TestEmitBindData_DerivedErrors(t *testing.T) {
	base := bugsDerivedDataset()
	empty := base
	empty.Filter = map[string]models.Ref{"stateId": {Kind: models.RefKindDerived, Op: models.OpNin}}
	if _, err := EmitBindData([]models.Dataset{empty}, bindContext(derivedTypes())); err == nil {
		t.Error("empty Derived set should error")
	}
	ghost := base
	ghost.Filter = map[string]models.Ref{"stateId": {Kind: models.RefKindDerived, Op: models.OpNin,
		Derived: []models.StatePredicate{{Gate: "ghost", Field: "category", Value: "done"}}}}
	if _, err := EmitBindData([]models.Dataset{ghost}, bindContext(derivedTypes())); err == nil {
		t.Error("unknown gate widget should error")
	}
	// A ComboBox has a string output, not a bool one — it cannot gate.
	text := map[string]string{"bugs-table": "Table", "kind-pick": "ComboBox"}
	combo := base
	combo.Filter = map[string]models.Ref{"stateId": {Kind: models.RefKindDerived, Op: models.OpNin,
		Derived: []models.StatePredicate{{Gate: "kind-pick", Field: "category", Value: "done"}}}}
	if _, err := EmitBindData([]models.Dataset{combo}, bindContext(text)); err == nil {
		t.Error("non-bool gate should error")
	}
}

// TestEmitRef_DerivedInRoundTrips: an ungated _in inclusion (the tickets
// queue's human-only filter) emits and parses back with its operator.
func TestEmitRef_DerivedInRoundTrips(t *testing.T) {
	ref := models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{
			{Field: "kind", Value: "human"},
		},
	}
	lit := emitRef(ref)
	for _, want := range []string{
		"Kind: models.RefKindDerived",
		"Op: models.OpIn",
		"OnEmpty: models.EmptyDropClause",
		`{Gate: "", Field: "kind", Value: "human"}`,
	} {
		if !strings.Contains(lit, want) {
			t.Fatalf("emitRef missing %q: %s", want, lit)
		}
	}
	back, err := decodeRef(parseExpr(t, lit))
	if err != nil {
		t.Fatalf("decodeRef: %v", err)
	}
	if back.Kind != models.RefKindDerived || back.Op != models.OpIn || back.OnEmpty != models.EmptyDropClause {
		t.Errorf("kind/op/policy did not round-trip: %+v", back)
	}
	if len(back.Derived) != 1 || back.Derived[0] != ref.Derived[0] {
		t.Errorf("predicates did not round-trip: %+v", back.Derived)
	}
}

// TestEmitBindData_DerivedInclusionUngated: an ungated _in clause reads the
// predicate's ids with no switch gate and no subscription — the binding
// refreshes through the state's Drain pump instead.
func TestEmitBindData_DerivedInclusionUngated(t *testing.T) {
	ds := models.Dataset{
		Name:   "tree1",
		Target: "tree1",
		Op:     ops.TableQuery{Field: "tickets"},
		Filter: map[string]models.Ref{
			"stateId": {
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				OnEmpty: models.EmptyDropClause,
				Derived: []models.StatePredicate{
					{Field: "kind", Value: "human"},
				},
			},
		},
	}
	got, err := EmitBindData([]models.Dataset{ds}, bindContext(map[string]string{"tree1": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		`tree1StateIDs := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)`,
		`out = append(out, tree1StateIDs.Matching("kind", "human")...)`,
		`Op: "_in"`,
		`Subscribe: nil`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("derived inclusion bindData missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "SwitchOn()") {
		t.Errorf("ungated inclusion must not reference a switch group:\n%s", got)
	}
}

// TestEmitBindData_DerivedUsesUnionLookup: a Derived clause builds the union
// (no kinds) state-id cache whatever the dataset's table — the tickets queue
// spans every kind plus template-owned states, and state ids are globally
// unique, so a category predicate resolves on every page. A table-scoped fetch
// would see none of the typed-kind states.
func TestEmitBindData_DerivedUsesUnionLookup(t *testing.T) {
	ds := models.Dataset{
		Name:   "tree1",
		Target: "Tree1",
		Op:     ops.TableQuery{Field: "tickets"},
		Filter: map[string]models.Ref{
			"stateId": {
				Kind:    models.RefKindDerived,
				Op:      models.OpIn,
				OnEmpty: models.EmptyDropClause,
				Derived: []models.StatePredicate{
					{Field: "category", Value: "open"},
					{Field: "category", Value: "in_progress"},
				},
			},
		},
	}
	got, err := EmitBindData([]models.Dataset{ds}, bindContext(map[string]string{"Tree1": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		`NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)`,
		`Matching("category", "open")`,
		`Matching("category", "in_progress")`,
		`Op: "_in"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("derived union bindData missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "NewWorkflowStateIDs(cfg.ServerURL") {
		t.Errorf("derived clause must use the union cache, not a table-scoped one:\n%s", got)
	}
}

func parseExpr(t *testing.T, src string) ast.Expr {
	t.Helper()
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatalf("ParseExpr(%q): %v", src, err)
	}
	return e
}

// TestEmitRef_DerivedRoundTrips: the dataset-var literal parses back to the
// same predicate set, operator, and empty policy.
func TestEmitRef_DerivedRoundTrips(t *testing.T) {
	ref := bugsDerivedDataset().Filter["stateId"]
	lit := emitRef(ref)
	for _, want := range []string{
		"Kind: models.RefKindDerived",
		"Op: models.OpNin",
		"OnEmpty: models.EmptyDropClause",
		`{Gate: "hide-done", Field: "category", Value: "done"}`,
		`{Gate: "hide-waiting", Field: "kind", Value: "plugin"}`,
	} {
		if !strings.Contains(lit, want) {
			t.Fatalf("emitRef missing %q: %s", want, lit)
		}
	}
	back, err := decodeRef(parseExpr(t, lit))
	if err != nil {
		t.Fatalf("decodeRef: %v", err)
	}
	if back.Kind != models.RefKindDerived || back.Op != models.OpNin || back.OnEmpty != models.EmptyDropClause {
		t.Errorf("kind/op/policy did not round-trip: %+v", back)
	}
	if len(back.Derived) != 2 || back.Derived[0] != ref.Derived[0] || back.Derived[1] != ref.Derived[1] {
		t.Errorf("predicates did not round-trip: %+v", back.Derived)
	}
}
