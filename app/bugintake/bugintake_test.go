package bugintake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"example.com/garnish/app/viewer"
)

// fakeExec mirrors taskintake's: canned resolve rows, recorded create vars.
// The `users` root answers with human A first — the shape the retired
// first-human lookup consumed — so a caller that still guesses the reporter
// from the user list files as A, not as the signed-in viewer B.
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
		return json.RawMessage(`{"users":[{"id":"u-a","kind":"human","name":"Alice"},{"id":"u-b","kind":"human","name":"Bea"},{"id":"u-bot","kind":"agent"}]}`), nil
	case strings.Contains(doc, "viewer"):
		return json.RawMessage(`{"viewer":{"id":"u-b"}}`), nil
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
// attributed to the signed-in viewer, with the human filed_by/source pair.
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
	if in["ownerUserId"] != "u-b" {
		t.Errorf("ownerUserId = %v, want the signed-in viewer u-b (not the first human u-a)", in["ownerUserId"])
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

// TestIntakeAttributesToViewer is the attribution contract: the server's
// `users` list starts with human A (the retired first-human rule picked A),
// but `viewer` answers B — the person whose key is stored. The filed bug
// carries B as its reporter, and the lookup is the one `{ viewer { id } }`
// document, not a users query. Against the first-human lookup this fails:
// A answers first there, so the record would name A.
func TestIntakeAttributesToViewer(t *testing.T) {
	f := &fakeExec{}
	if _, err := FileHuman(context.Background(), f, Spec{
		Title: "ComboBox popup clips the trigger", Description: "repro: open, scroll, …",
	}); err != nil {
		t.Fatalf("FileHuman: %v", err)
	}
	in, _ := f.createVars()["in"].(map[string]any)
	if in == nil {
		t.Fatalf("create vars had no input object: %v", f.createVars())
	}
	if got := in["ownerUserId"]; got != "u-b" {
		t.Errorf("ownerUserId = %v, want the signed-in viewer u-b (never the first human u-a)", got)
	}
	sawViewer, sawUsers := false, false
	for _, d := range f.docs {
		switch {
		case strings.Contains(d, "viewer"):
			sawViewer = true
			if !strings.Contains(d, "viewer { id }") {
				t.Errorf("identity lookup = %q, want the one `{ viewer { id } }`", d)
			}
		case strings.Contains(d, "users"):
			sawUsers = true
		}
	}
	if !sawViewer {
		t.Error("no `{ viewer { id } }` lookup ran: attribution must come from the signed-in viewer")
	}
	if sawUsers {
		t.Error("a `users` query ran for attribution: the reporter is the viewer, never a list row")
	}
}

// TestFileHumanWithoutViewerErrors: a key the server shows no viewer for is
// signed out (or not accepted). Filing fails with the testable error value —
// the bug is never attributed to some other user on the list.
func TestFileHumanWithoutViewerErrors(t *testing.T) {
	f := &signedOutExec{&fakeExec{}}
	_, err := FileHuman(context.Background(), f, Spec{Title: "x", Description: "y"})
	if !errors.Is(err, viewer.ErrNoViewer) {
		t.Fatalf("FileHuman err = %v, want viewer.ErrNoViewer", err)
	}
	if got, _ := f.createVars()["in"].(map[string]any); got != nil {
		t.Errorf("a bug was filed with ownerUserId %v without a viewer", got["ownerUserId"])
	}
}

// signedOutExec answers `{ viewer { id } }` with a null viewer, as omni does
// for a key no one is signed in with; everything else passes through.
type signedOutExec struct{ *fakeExec }

func (s *signedOutExec) Execute(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	if strings.Contains(doc, "viewer") {
		return json.RawMessage(`{"viewer":null}`), nil
	}
	return s.fakeExec.Execute(ctx, doc, vars)
}
