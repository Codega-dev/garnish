package chattickets

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fakeExec answers the loader's queries from canned rows, matching on the
// query text the way a gqlsource test stub does. The id query returns only
// the rows whose id was asked for, so an id that is not a ticket (another
// table's row a mutate created) comes back missing.
type fakeExec struct {
	queries []string
}

var fakeTickets = map[string]string{
	"task":  `{"id":"task","kind":"tasks","title":"Add aside slot","stateId":"s-done","createdAt":"2026-10-27T10:00:00Z"}`,
	"plan":  `{"id":"plan","kind":"tasks","title":"Chat ticket checklist","stateId":"s-run","createdAt":"2026-10-27T11:00:00Z"}`,
	"bug":   `{"id":"bug","kind":"bugs","title":"Make ticket line never persisted","stateId":"s-open","createdAt":"2026-10-27T12:00:00Z"}`,
	"step2": `{"id":"step2","kind":"tasks","title":"Display list","parentId":"plan","stateId":"s-run","createdAt":"2026-10-27T11:02:00Z"}`,
}

func (f *fakeExec) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	f.queries = append(f.queries, doc)
	var body string
	switch {
	case strings.Contains(doc, "tickets(filter: {id:"):
		var rows []string
		ids, _ := vars["ids"].([]string)
		for _, id := range ids {
			if r, ok := fakeTickets[id]; ok {
				rows = append(rows, r)
			}
		}
		body = `{"tickets":[` + strings.Join(rows, ",") + `]}`
	case strings.Contains(doc, "tickets(filter: {parentId:"):
		body = `{"tickets":[]}`
		ids, _ := vars["ids"].([]string)
		for _, id := range ids {
			if id == "plan" {
				body = `{"tickets":[
			{"id":"step1","kind":"tasks","title":"Record parent","parentId":"plan","stateId":"s-done","createdAt":"2026-10-27T11:01:00Z"},
			{"id":"step2","kind":"tasks","title":"Display list","parentId":"plan","stateId":"s-run","createdAt":"2026-10-27T11:02:00Z"}]}`
			}
		}
	case strings.Contains(doc, "workflowStates"):
		body = `{"workflowStates":[
			{"id":"s-done","name":"done","category":"DONE"},
			{"id":"s-run","name":"running","category":"IN_PROGRESS"},
			{"id":"s-open","name":"open","category":"OPEN"}]}`
	case strings.Contains(doc, "planNumber"), strings.Contains(doc, "epicNumber"):
		body = `{"tasks":[{"id":"plan","number":117},{"id":"task","number":null}]}`
	default:
		body = `{}`
	}
	return json.RawMessage(body), nil
}

func rootIDs(set Set) string {
	var top []string
	for _, r := range set.Roots {
		top = append(top, r.ID)
	}
	return strings.Join(top, ",")
}

func TestLoadBuildsTheFiledForest(t *testing.T) {
	set, err := Load(context.Background(), &fakeExec{}, []string{"task", "plan", "bug", "step2"})
	if err != nil {
		t.Fatal(err)
	}
	if got := rootIDs(set); got != "task,plan,bug" {
		t.Fatalf("roots = %v, want filing order task,plan,bug", got)
	}
	plan := set.Roots[1]
	if plan.EpicNumber != 117 || plan.State != "running" || plan.Category != CategoryInProgress {
		t.Errorf("plan = %+v, want Plan 117 running/in_progress", plan)
	}
	if len(plan.Children) != 2 || plan.Children[0].ID != "step1" || plan.Children[1].ID != "step2" {
		t.Fatalf("plan children = %+v, want step1, step2 (a named step nests, not duplicates)", plan.Children)
	}
	if set.Count() != 5 || set.Done() != 2 {
		t.Errorf("count/done = %d/%d, want 5/2 (children count)", set.Count(), set.Done())
	}
	if got, ok := set.ByID("step2"); !ok || got.Title != "Display list" {
		t.Errorf("ByID(step2) = %+v, %v", got, ok)
	}
}

func TestLoadRootsFollowTheGivenOrder(t *testing.T) {
	// bug was created last but filed first in the transcript.
	set, err := Load(context.Background(), &fakeExec{}, []string{"bug", " ", "plan", "task", "bug"})
	if err != nil {
		t.Fatal(err)
	}
	if got := rootIDs(set); got != "bug,plan,task" {
		t.Errorf("roots = %v, want the input order bug,plan,task (blanks dropped, duplicates collapsed)", got)
	}
}

func TestLoadLeavesOutIDsThatAreNotTickets(t *testing.T) {
	set, err := Load(context.Background(), &fakeExec{}, []string{"view-row", "bug"})
	if err != nil {
		t.Fatal(err)
	}
	if got := rootIDs(set); got != "bug" {
		t.Errorf("roots = %v, want only bug (view-row is not a ticket)", got)
	}
	if _, ok := set.ByID("view-row"); ok {
		t.Error("a non-ticket id is in the set")
	}
}

func TestLoadMatchesUpperCaseCategories(t *testing.T) {
	set, err := Load(context.Background(), &fakeExec{}, []string{"task", "plan", "bug"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Category{"task": CategoryDone, "plan": CategoryInProgress, "bug": CategoryOpen}
	for id, cat := range want {
		got, _ := set.ByID(id)
		if got.Category != cat {
			t.Errorf("%s category = %q, want %q (omni returns upper case)", id, got.Category, cat)
		}
	}
	if categoryOf(" DROPPED ") != CategoryDropped {
		t.Errorf("categoryOf(DROPPED) = %q", categoryOf(" DROPPED "))
	}
}

func TestLoadWithNoIDsSendsNoQuery(t *testing.T) {
	for _, ids := range [][]string{nil, {}, {" ", ""}} {
		exec := &fakeExec{}
		set, err := Load(context.Background(), exec, ids)
		if err != nil || set.Count() != 0 || len(exec.queries) != 0 {
			t.Errorf("ids %q: set=%+v err=%v queries=%d, want empty and no queries", ids, set, err, len(exec.queries))
		}
	}
}

// epicFake answers the ticket id query with a tasks row and an epics row,
// and the epic-number request from canned numbers. rejectEpics makes the
// server refuse epics the way an older schema does.
type epicFake struct {
	rejectEpics bool
	numbered    []string
}

func (f *epicFake) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	switch {
	case strings.Contains(doc, "tickets(filter: {id:"):
		return json.RawMessage(`{"tickets":[
			{"id":"task","kind":"tasks","title":"A task plan","stateId":"s","createdAt":"2026-10-27T10:00:00Z"},
			{"id":"dp","kind":"epics","title":"A filed Epic","stateId":"s","createdAt":"2026-10-27T11:00:00Z"}]}`), nil
	case strings.Contains(doc, "tickets(filter: {parentId:"):
		return json.RawMessage(`{"tickets":[]}`), nil
	case strings.Contains(doc, "workflowStates"):
		return json.RawMessage(`{"workflowStates":[{"id":"s","name":"open","category":"OPEN"}]}`), nil
	case strings.Contains(doc, "planNumber"), strings.Contains(doc, "epicNumber"):
		f.numbered = append(f.numbered, doc)
		hasEpics := strings.Contains(doc, "epics")
		if hasEpics && f.rejectEpics {
			return nil, errors.New(`Cannot query field "epicNumber" on type "Epics"`)
		}
		body := `{"tasks":[{"id":"task","number":117}]`
		if hasEpics {
			body += `,"epics":[{"id":"dp","number":856}]`
		}
		return json.RawMessage(body + `}`), nil
	}
	return json.RawMessage(`{}`), nil
}

func TestEpicNumbersReadsEpics(t *testing.T) {
	exec := &epicFake{}
	set, err := Load(context.Background(), exec, []string{"task", "dp"})
	if err != nil {
		t.Fatal(err)
	}
	if len(exec.numbered) != 1 {
		t.Fatalf("epic-number requests = %d, want 1 (tasks and epics together)", len(exec.numbered))
	}
	doc := exec.numbered[0]
	if !strings.Contains(doc, "tasks: tasks(") || !strings.Contains(doc, "epics: epics(") {
		t.Errorf("request %q lacks the aliased tasks and epics fields", doc)
	}
	if got, _ := set.ByID("dp"); got.EpicNumber != 856 {
		t.Errorf("epics row epic number = %d, want 856", got.EpicNumber)
	}
	if got, _ := set.ByID("task"); got.EpicNumber != 117 {
		t.Errorf("tasks row epic number = %d, want 117", got.EpicNumber)
	}
}

func TestEpicNumbersFallsBackWithoutEpics(t *testing.T) {
	exec := &epicFake{rejectEpics: true}
	set, err := Load(context.Background(), exec, []string{"task", "dp"})
	if err != nil {
		t.Fatal(err)
	}
	if len(exec.numbered) != 2 || strings.Contains(exec.numbered[1], "epics") {
		t.Fatalf("requests = %q, want the combined one then tasks alone", exec.numbered)
	}
	if got, _ := set.ByID("task"); got.EpicNumber != 117 {
		t.Errorf("tasks row epic number = %d, want 117", got.EpicNumber)
	}
	if got, ok := set.ByID("dp"); !ok || got.EpicNumber != 0 {
		t.Errorf("epics row = %+v, %v, want present without a number", got, ok)
	}
}
