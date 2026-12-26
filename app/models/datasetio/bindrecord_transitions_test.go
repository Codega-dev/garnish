package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A workflow-state field is not a free choice of every state — it offers the
// legal moves out of the state the row is currently IN. That makes it different
// from every other picker in two ways the emitter has to honour: the list
// depends on the row, and the field's own value is never in it.

func transitionBinding() models.RecordBinding {
	return models.RecordBinding{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{
			{Target: "title", Column: "title", Field: "Text"},
			{Target: "state", Column: "stateId", Display: "state.name", Options: &models.ColumnFilterSource{
				Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "stateId",
			}},
		},
	}
}

func transitionContext() BindContext {
	bc := bindContext(map[string]string{"bug": "Container", "title": "Label", "state": "ComboBox"})
	bc.RootID, bc.RecvVar = "bug", "bug"
	return bc
}

// The list is derived INSIDE Apply, from the row's current state — not fetched
// once at bind time the way a fixed option list is. A transitions call hoisted
// out of Apply would answer for whichever row happened to be showing when the
// page was built, and never change again.
func TestEmitBindRecords_TransitionsAreDerivedPerRow(t *testing.T) {
	got, err := EmitBindRecords([]models.RecordBinding{transitionBinding()}, transitionContext())
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	apply := got[strings.Index(got, "Apply: func(row map[string]any)"):]
	if !strings.Contains(apply, "bugTrans.For(stateCur)") {
		t.Errorf("the transition list is not derived from the row inside Apply:\n%s", got)
	}
	// The list is narrowed to the moves the row's _access allows.
	if !strings.Contains(apply, "gqlsource.AllowedMoves(row, bugTrans.For(stateCur))") {
		t.Errorf("the transition list is not narrowed by the row's moves:\n%s", got)
	}
	// And its access is read when the row offers no moves.
	if !strings.Contains(got, `state.SetAccess(databinding.RecordFieldAccess(row, "stateId", true))`) {
		t.Errorf("the transitions field's access is not moves-aware:\n%s", got)
	}
	// And it must NOT also be fetched once at bind time.
	if strings.Contains(got, "LoadOptions(gqlsource.ValueQuery{Table: \"workflowStates\"") {
		t.Errorf("a workflow-state field emitted a fixed list of every state:\n%s", got)
	}
}

// The trigger paints from a separate path. The current state is never one of
// its own legal transitions, so nothing in the list is selected — a control
// rendering its selection would show nothing on every row, which is exactly the
// blank-combo failure this whole shape exists to avoid.
func TestEmitBindRecords_TransitionFieldPaintsFromItsDisplayPath(t *testing.T) {
	got, err := EmitBindRecords([]models.RecordBinding{transitionBinding()}, transitionContext())
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	// Through StateLabel: the trigger shows the current state spelled the way
	// the states in its own dropdown are.
	if !strings.Contains(got, `state.RenderValue = gqlsource.ConstLabel(gqlsource.StateLabel(gqlsource.FormatRecordValue(row, "state.name")))`) {
		t.Errorf("the field does not paint from its display path:\n%s", got)
	}
	// The display path has to be SELECTED, or the row never carries it.
	if !strings.Contains(got, `"stateId", "state.name"`) {
		t.Errorf("the display path is missing from the projection, so the row won't contain it:\n%s", got)
	}
}

// The scope watches its transitions cache through the one pump it already has.
// TransitionOptions.For is non-blocking — a miss starts a fetch and returns nil
// — so the first Apply for a row always sees an empty list and has to be re-run.
func TestEmitBindRecords_TransitionsCacheIsWatchedByTheScope(t *testing.T) {
	got, err := EmitBindRecords([]models.RecordBinding{transitionBinding()}, transitionContext())
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	for _, want := range []string{
		"bugTrans := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)",
		"bugRec.WatchTransitions(bugTrans)",
		"bug.OnUpdate = bugRec.Poll",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// A scope with no workflow field needs no cache — the extra machinery would be
// dead code in every generated page that has nothing to transition.
func TestEmitBindRecords_NoTransitionsCacheWithoutAWorkflowField(t *testing.T) {
	types := map[string]string{"bug": "Container", "assignee": "ComboBox"}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "bug", Op: ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{
			{Target: "assignee", Column: "assigneeId", Options: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name", FKField: "assigneeId",
			}},
		},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if strings.Contains(got, "NewTransitionOptions") {
		t.Errorf("a scope with no workflow field built a transitions cache:\n%s", got)
	}
	// A plain relation still gets its fixed list.
	if !strings.Contains(got, "LoadOptions(") {
		t.Errorf("the plain foreign key lost its option list:\n%s", got)
	}
}

// Two workflow fields on one scope share a cache: it is keyed by state id, so a
// second one would refetch what the first already has.
func TestEmitBindRecords_OneTransitionsCachePerScope(t *testing.T) {
	rb := transitionBinding()
	rb.Fields = append(rb.Fields, models.RecordFieldBinding{
		Target: "state2", Column: "prevStateId", Display: "prevState.name",
		Options: &models.ColumnFilterSource{Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "prevStateId"},
	})
	bc := transitionContext()
	types := map[string]string{"bug": "Container", "title": "Label", "state": "ComboBox", "state2": "ComboBox"}
	bc.NodeType = func(id string) string { return types[id] }

	got, err := EmitBindRecords([]models.RecordBinding{rb}, bc)
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if n := strings.Count(got, "NewTransitionOptions("); n != 1 {
		t.Errorf("%d transition caches, want 1 shared by the scope", n)
	}
}

// Display has to survive the file, or a re-opened page loses the path its
// workflow field paints from and goes blank.
func TestRecordRoundTrip_DisplayPathSurvives(t *testing.T) {
	src := EmitRecord(transitionBinding())
	parsed, err := ParseRecords("bug.glimmer.go", []byte("package widgets\n\n"+src))
	if err != nil {
		t.Fatalf("ParseRecords: %v\n%s", err, src)
	}
	for _, f := range parsed[0].Fields {
		if f.Target != "state" {
			continue
		}
		if f.Display != "state.name" {
			t.Errorf("Display = %q, want state.name", f.Display)
		}
		if f.Options == nil || f.Options.Table != "workflowStates" {
			t.Errorf("options = %+v, want the workflowStates relation", f.Options)
		}
		return
	}
	t.Fatalf("the state field did not survive the round trip:\n%s", src)
}

// The rule that makes a workflow reference a transition picker rather than a
// full list lives on the model, so the Tree's in-cell dropdown and a record
// scope's field cannot disagree about the same column.
func TestDropdownKindFor_WorkflowStatesIsATransitionPicker(t *testing.T) {
	rel := func(table string) *models.ColumnFilterSource {
		return &models.ColumnFilterSource{Kind: "relation", Table: table}
	}
	if got := models.DropdownKindFor(rel("workflowStates")); got != "transitions" {
		t.Errorf("workflowStates → %q, want transitions", got)
	}
	if got := models.DropdownKindFor(rel("users")); got != "options" {
		t.Errorf("users → %q, want options", got)
	}
	if got := models.DropdownKindFor(nil); got != "" {
		t.Errorf("nil → %q, want empty", got)
	}
}
