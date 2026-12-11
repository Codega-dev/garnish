package taskintake

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// fakeExec answers intake's resolve queries with canned rows and records the
// create mutation's vars for payload-shape assertions.
type fakeExec struct {
	docs      []string
	vars      []map[string]any
	createErr error
}

func (f *fakeExec) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	f.docs = append(f.docs, doc)
	f.vars = append(f.vars, vars)
	switch {
	case strings.Contains(doc, "ticketKind"):
		return json.RawMessage(`{"workflowStates":[{"id":"st-rec","name":"recording"},{"id":"st-open","name":"open"}]}`), nil
	case strings.Contains(doc, "groups"):
		return json.RawMessage(`{"groups":[{"id":"g-1"}]}`), nil
	case strings.Contains(doc, "users"):
		return json.RawMessage(`{"users":[{"id":"u-agent","kind":"agent"},{"id":"u-human","kind":"human"}]}`), nil
	case strings.Contains(doc, "createTasks"):
		if f.createErr != nil {
			return nil, f.createErr
		}
		return json.RawMessage(`{"createTasks":{"id":"task-42"}}`), nil
	}
	return nil, fmt.Errorf("fakeExec: unexpected document: %s", doc)
}

func (f *fakeExec) createVars() map[string]any {
	for i, d := range f.docs {
		if strings.Contains(d, "createTasks") {
			return f.vars[i]
		}
	}
	return nil
}

// TestCreateFilesInOpenWithScopeSkill is the cross-component contract: a Task
// is created in the "open" state (not "recording"), attributed to the human
// owner and first group, with scope/skill as typed columns and the brief as
// the description.
func TestCreateFilesInOpenWithScopeSkill(t *testing.T) {
	f := &fakeExec{}
	id, err := Create(context.Background(), f, Spec{
		Title:       "Build a settings page",
		Description: "User: make a settings page\n\nAssistant: sure",
		Scope:       "page",
		Skill:       "build",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != "task-42" {
		t.Fatalf("id = %q, want task-42", id)
	}
	in, _ := f.createVars()["in"].(map[string]any)
	if in == nil {
		t.Fatalf("create vars had no input object: %v", f.createVars())
	}
	if in["stateId"] != "st-open" {
		t.Errorf("stateId = %v, want st-open (queued, skipping recording)", in["stateId"])
	}
	if _, ok := in["templateId"]; ok {
		t.Errorf("templateId = %v, want no template id (typed tasks kind)", in["templateId"])
	}
	if in["ownerUserId"] != "u-human" {
		t.Errorf("ownerUserId = %v, want the HUMAN user", in["ownerUserId"])
	}
	if in["groupId"] != "g-1" {
		t.Errorf("groupId = %v, want g-1", in["groupId"])
	}
	if in["description"] == nil || !strings.Contains(in["description"].(string), "settings page") {
		t.Errorf("description = %v, want the brief", in["description"])
	}
	if in["scope"] != "page" || in["skill"] != "build" {
		t.Errorf("scope/skill = %v/%v, want page/build as typed columns", in["scope"], in["skill"])
	}
	data, _ := in["data"].(map[string]any)
	if data != nil {
		if _, ok := data["scope"]; ok {
			t.Errorf("scope must not duplicate into data, got data=%v", data)
		}
		if _, ok := data["skill"]; ok {
			t.Errorf("skill must not duplicate into data, got data=%v", data)
		}
	}
}

// TestCreateOmitsEmptyScopeSkill: a voice-style general task leaves scope/skill
// out of the typed columns and data entirely rather than writing empty strings.
func TestCreateOmitsEmptyScopeSkill(t *testing.T) {
	f := &fakeExec{}
	if _, err := Create(context.Background(), f, Spec{Title: "do a thing"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	in, _ := f.createVars()["in"].(map[string]any)
	if _, ok := in["scope"]; ok {
		t.Errorf("empty scope should be omitted, got in=%v", in)
	}
	if _, ok := in["skill"]; ok {
		t.Errorf("empty skill should be omitted, got in=%v", in)
	}
	data, _ := in["data"].(map[string]any)
	if data != nil {
		if _, ok := data["scope"]; ok {
			t.Errorf("empty scope should be omitted, got data=%v", data)
		}
		if _, ok := data["skill"]; ok {
			t.Errorf("empty skill should be omitted, got data=%v", data)
		}
	}
}

// TestCreateNoTemplateSurfacesError: with no tasks workflow state seeded yet,
// Create returns a clear error rather than filing a malformed ticket.
func TestCreateNoTemplateSurfacesError(t *testing.T) {
	f := &fakeExec{}
	// Shadow the states answer with an empty set by intercepting via a wrapper.
	empty := &noTemplateExec{f}
	if _, err := Create(context.Background(), empty, Spec{Title: "x"}); err == nil {
		t.Fatal("expected an error when the tasks workflow is missing")
	}
}

type noTemplateExec struct{ *fakeExec }

func (n *noTemplateExec) Execute(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	if strings.Contains(doc, "ticketKind") {
		return json.RawMessage(`{"workflowStates":[]}`), nil
	}
	return n.fakeExec.Execute(ctx, doc, vars)
}
