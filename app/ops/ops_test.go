package ops_test

import (
	"strings"
	"testing"

	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gql"
)

// assertVars checks that the op's Vars() map contains exactly the given
// key-value pairs and panics if any are missing or have wrong values.
func assertVars(t *testing.T, op gql.Operation, want map[string]any) {
	t.Helper()
	got := op.Vars()
	for k, wv := range want {
		gv, ok := got[k]
		if !ok {
			t.Errorf("Vars() missing key %q", k)
			continue
		}
		if gv != wv {
			t.Errorf("Vars()[%q] = %v (%T), want %v (%T)", k, gv, gv, wv, wv)
		}
	}
}

func assertGraphQLContains(t *testing.T, op gql.Operation, fragments ...string) {
	t.Helper()
	doc := op.GraphQL()
	for _, f := range fragments {
		if !strings.Contains(doc, f) {
			t.Errorf("GraphQL() missing %q\ndoc: %s", f, doc)
		}
	}
}

// --- people ---

func TestCreatePersonVars(t *testing.T) {
	op := ops.CreatePerson{Name: "Alice", Email: "alice@x.com"}
	assertVars(t, op, map[string]any{"n": "Alice", "e": "alice@x.com"})
	assertGraphQLContains(t, op, "createPersons", "name:$n", "email:$e")
}

func TestDeletePersonVars(t *testing.T) {
	op := ops.DeletePerson{ID: "p1"}
	assertVars(t, op, map[string]any{"id": "p1"})
	assertGraphQLContains(t, op, "deletePersons", "$id:ID!")
}

func TestListPersonsQueryField(t *testing.T) {
	var lq gql.ListQuery = ops.ListPersons{}
	if lq.QueryField() != "persons" {
		t.Errorf("QueryField = %q, want %q", lq.QueryField(), "persons")
	}
}

// --- tickets ---

func TestCreateTicketVarsWithParent(t *testing.T) {
	op := ops.CreateTicket{Title: "fix", GroupID: "g1", ParentID: "p1"}
	assertGraphQLContains(t, op, "createTickets", "title:$t", "groupId:$g", "parentId:$p")
	vars := op.Vars()
	if vars["t"] != "fix" || vars["g"] != "g1" || vars["p"] != "p1" {
		t.Errorf("unexpected vars: %v", vars)
	}
}

func TestCreateTicketNilParentWhenEmpty(t *testing.T) {
	op := ops.CreateTicket{Title: "fix", GroupID: "g1"}
	if op.Vars()["p"] != nil {
		t.Errorf("empty ParentID should be nil in Vars, got %v", op.Vars()["p"])
	}
}

func TestUpdateTicketParentVars(t *testing.T) {
	op := ops.UpdateTicketParent{ID: "t1", ParentID: "p1"}
	assertVars(t, op, map[string]any{"id": "t1", "p": "p1"})
	assertGraphQLContains(t, op, "updateTickets", "parentId:$p")
	op2 := ops.UpdateTicketParent{ID: "t1"}
	if op2.Vars()["p"] != nil {
		t.Errorf("empty ParentID should be nil in Vars, got %v", op2.Vars()["p"])
	}
}

func TestCreateTicketOmitsPath(t *testing.T) {
	op := ops.CreateTicket{Title: "fix", GroupID: "g1", ParentID: "p1"}
	doc := op.GraphQL()
	if strings.Contains(doc, "path") {
		t.Errorf("CreateTicket must not send path (server auto-manages it), got %s", doc)
	}
}

func TestDeleteTicketVars(t *testing.T) {
	op := ops.DeleteTicket{ID: "t1"}
	assertVars(t, op, map[string]any{"id": "t1"})
	assertGraphQLContains(t, op, "deleteTickets")
}

// --- groups ---

func TestCreateGroupVars(t *testing.T) {
	op := ops.CreateGroup{Name: "eng"}
	assertVars(t, op, map[string]any{"n": "eng"})
	assertGraphQLContains(t, op, "createGroups", "name:$n")
}

func TestFetchGroupPathVars(t *testing.T) {
	op := ops.FetchGroupPath{GroupID: "g1"}
	assertVars(t, op, map[string]any{"id": "g1"})
	assertGraphQLContains(t, op, "groups", "filter:{id:$id}")
}

// --- templates ---

func TestCreateTicketTemplateVars(t *testing.T) {
	op := ops.CreateTicketTemplate{Name: "Bug", GroupID: "g1"}
	assertVars(t, op, map[string]any{"n": "Bug", "g": "g1"})
	assertGraphQLContains(t, op, "createTicketTemplates")
}

func TestCreateTicketTemplateFieldVars(t *testing.T) {
	op := ops.CreateTicketTemplateField{TemplateID: "t1", FieldName: "severity", FieldType: "text"}
	assertVars(t, op, map[string]any{"t": "t1", "n": "severity", "ft": "text"})
	assertGraphQLContains(t, op, "createTicketTemplateFields", "templateId:$t")
}

// --- ticket_links ---

func TestCreateTicketLinkNilNoteWhenEmpty(t *testing.T) {
	op := ops.CreateTicketLink{GroupID: "g1", FromTicketID: "f1", ToTicketID: "t1", Kind: "blocks"}
	if op.Vars()["n"] != nil {
		t.Errorf("empty Note should be nil in Vars, got %v", op.Vars()["n"])
	}
}

func TestCreateTicketLinkWithNote(t *testing.T) {
	op := ops.CreateTicketLink{GroupID: "g1", FromTicketID: "f1", ToTicketID: "t1", Kind: "blocks", Note: "see PR"}
	if op.Vars()["n"] != "see PR" {
		t.Errorf("Note var = %v, want %q", op.Vars()["n"], "see PR")
	}
}

// --- workflow ---

func TestCreateWorkflowStateVars(t *testing.T) {
	op := ops.CreateWorkflowState{TemplateID: "tpl1", Name: "open", Category: "started", Kind: "unstarted"}
	assertVars(t, op, map[string]any{"t": "tpl1", "n": "open", "c": "started", "k": "unstarted"})
	assertGraphQLContains(t, op, "createWorkflowStates", "templateId:$t")
}

func TestCreateWorkflowTransitionVars(t *testing.T) {
	op := ops.CreateWorkflowTransition{FromStateID: "s1", ToStateID: "s2", Name: "start", Roles: []string{"kind:human"}}
	doc := op.GraphQL()
	for _, f := range []string{"createWorkflowTransitions", "WorkflowTransitionsCreateInput", "input:$in"} {
		if !strings.Contains(doc, f) {
			t.Errorf("GraphQL() missing %q\ndoc: %s", f, doc)
		}
	}
	for _, bad := range []string{"actorKind", "autoFire", "pluginUserId"} {
		if strings.Contains(doc, bad) {
			t.Errorf("GraphQL() still names %q\ndoc: %s", bad, doc)
		}
	}
	in, ok := op.Vars()["in"].(map[string]any)
	if !ok {
		t.Fatalf("Vars() has no input map: %v", op.Vars())
	}
	if in["fromStateId"] != "s1" || in["toStateId"] != "s2" || in["name"] != "start" {
		t.Errorf("input endpoints/name = %v, want s1/s2/start", in)
	}
	roles, ok := in["roles"].([]string)
	if !ok || len(roles) != 1 || roles[0] != "kind:human" {
		t.Errorf("input roles = %v (%T), want [kind:human]", in["roles"], in["roles"])
	}
}
