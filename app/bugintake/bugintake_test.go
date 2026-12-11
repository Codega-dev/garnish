package bugintake

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// fakeExec mirrors taskintake's: canned resolve rows, recorded create vars.
type fakeExec struct {
	docs []string
	vars []map[string]any
}

func (f *fakeExec) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	f.docs = append(f.docs, doc)
	f.vars = append(f.vars, vars)
	switch {
	case strings.Contains(doc, "ticketKind"):
		return json.RawMessage(`{"workflowStates":[{"id":"st-conf","name":"confirmed"},{"id":"st-det","name":"detected"}]}`), nil
	case strings.Contains(doc, "groups"):
		return json.RawMessage(`{"groups":[{"id":"g-1"}]}`), nil
	case strings.Contains(doc, "users"):
		return json.RawMessage(`{"users":[{"id":"u-agent","kind":"agent"},{"id":"u-human","kind":"human"}]}`), nil
	case strings.Contains(doc, "createBugs"):
		return json.RawMessage(`{"createBugs":{"id":"bug-7"}}`), nil
	}
	return nil, fmt.Errorf("fakeExec: unexpected document: %s", doc)
}

func (f *fakeExec) createVars() map[string]any {
	for i, d := range f.docs {
		if strings.Contains(d, "createBugs") {
			return f.vars[i]
		}
	}
	return nil
}

// A human bug files in `confirmed` (triage skipped — filing confirms),
// attributed to the human owner, with the human filed_by/source pair.
func TestFileHuman(t *testing.T) {
	f := &fakeExec{}
	id, err := FileHuman(context.Background(), f, Spec{
		Title: "ComboBox popup clips the trigger", Description: "repro: open, scroll, …",
	})
	if err != nil {
		t.Fatalf("FileHuman: %v", err)
	}
	if id != "bug-7" {
		t.Fatalf("id = %q, want bug-7", id)
	}
	in, _ := f.createVars()["in"].(map[string]any)
	if in == nil {
		t.Fatalf("create vars had no input object: %v", f.createVars())
	}
	if in["stateId"] != "st-conf" {
		t.Errorf("stateId = %v, want st-conf (confirmed, skipping triage)", in["stateId"])
	}
	if in["ownerUserId"] != "u-human" {
		t.Errorf("ownerUserId = %v, want the human user", in["ownerUserId"])
	}
	if in["filedBy"] != "human" || in["source"] != "human" {
		t.Errorf("filedBy/source = %v/%v, want human/human", in["filedBy"], in["source"])
	}
	// Unknown component stays empty — never invent one.
	if _, ok := in["component"]; ok {
		t.Errorf("component present without a value: %v", in)
	}
}

func TestFileHuman_RequiresTitleAndDescription(t *testing.T) {
	for _, spec := range []Spec{{}, {Title: "x"}, {Description: "y"}} {
		if _, err := FileHuman(context.Background(), &fakeExec{}, spec); err == nil {
			t.Errorf("spec %+v must fail before any network call", spec)
		}
	}
}
