package main

import (
	"context"
	"encoding/json"
	"github.com/ricochet2200/glimmer/inputs"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/llmchat"
)

// TestScoreToolMatch passes when the expected tool was called.
func TestScoreToolMatch(t *testing.T) {
	calls := []callRecord{{Name: "search_find", Args: `{"query":"refund policy"}`}}
	if ok, why := scoreCase(evalExpect{Tool: "search_find"}, calls); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
}

// TestScoreMissingTool fails with the missing tool named.
func TestScoreMissingTool(t *testing.T) {
	calls := []callRecord{{Name: "search_find", Args: `{}`}}
	ok, why := scoreCase(evalExpect{Tool: "query"}, calls)
	if ok {
		t.Fatal("pass = true, want false")
	}
	if !strings.Contains(why, `"query"`) {
		t.Fatalf("reason = %q, want it to name the missing tool", why)
	}
}

// TestScoreArgsContain checks every substring against the call's JSON.
func TestScoreArgsContain(t *testing.T) {
	calls := []callRecord{{Name: "mutate", Args: `{"query":"mutation { createTickets(input: {title: \"x\"}) }"}`}}
	exp := evalExpect{Tool: "mutate", ArgsContain: []string{"createTickets"}}
	if ok, why := scoreCase(exp, calls); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
	bad := evalExpect{Tool: "mutate", ArgsContain: []string{"createTickets", "nope"}}
	if ok, _ := scoreCase(bad, calls); ok {
		t.Fatal("pass = true, want false for a missing substring")
	}
}

// TestScoreArgsMatch checks the regular expression against the call's JSON.
func TestScoreArgsMatch(t *testing.T) {
	calls := []callRecord{{Name: "search_find", Args: `{"query":"Vacation rules"}`}}
	if ok, why := scoreCase(evalExpect{Tool: "search_find", ArgsMatch: "(?i)vacation"}, calls); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
	if ok, _ := scoreCase(evalExpect{Tool: "search_find", ArgsMatch: "zebracake"}, calls); ok {
		t.Fatal("pass = true, want false for a non-matching expression")
	}
}

// TestScoreBeforeOrdering requires every before tool earlier in the turn.
func TestScoreBeforeOrdering(t *testing.T) {
	exp := evalExpect{Tool: "query", Before: []string{"schema_guide"}}
	good := []callRecord{
		{Name: "schema_guide", Args: `{"page":"table:Tickets"}`},
		{Name: "query", Args: `{"query":"{ tickets { id } }"}`},
	}
	if ok, why := scoreCase(exp, good); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
	missing := []callRecord{{Name: "query", Args: `{}`}}
	if ok, _ := scoreCase(exp, missing); ok {
		t.Fatal("pass = true, want false when the before tool never ran")
	}
	late := []callRecord{
		{Name: "query", Args: `{"query":"{ tickets { id } }"}`},
		{Name: "schema_guide", Args: `{}`},
	}
	ok, why := scoreCase(exp, late)
	if ok {
		t.Fatal("pass = true, want false when the before tool came after")
	}
	if !strings.Contains(why, "schema_guide") {
		t.Fatalf("reason = %q, want it to name the before tool", why)
	}
}

// TestScoreFirstSatisfyingCall picks the call whose arguments satisfy the
// checks: an earlier same-name call with wrong arguments does not fail
// the case when a later one matches.
func TestScoreFirstSatisfyingCall(t *testing.T) {
	exp := evalExpect{Tool: "search_read", ArgsContain: []string{"notes.md"}}
	calls := []callRecord{
		{Name: "search_read", Args: `{"doc_id":"other.md"}`},
		{Name: "search_read", Args: `{"doc_id":"orchard/notes.md"}`},
	}
	if ok, why := scoreCase(exp, calls); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
}

// TestScoreNoTool passes only when no tool was called.
func TestScoreNoTool(t *testing.T) {
	if ok, why := scoreCase(evalExpect{}, nil); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
	ok, why := scoreCase(evalExpect{}, []callRecord{{Name: "search_find", Args: `{}`}})
	if ok {
		t.Fatal("pass = true, want false when a tool ran")
	}
	if !strings.Contains(why, "search_find") {
		t.Fatalf("reason = %q, want it to name the unexpected tool", why)
	}
}

// TestScoreBeforeWithNoToolExpectationSkipsBefore: a no-tool case ignores
// Before (there is no decisive call to order against) and still fails on
// any call.
func TestScoreNoToolIgnoresBefore(t *testing.T) {
	if ok, _ := scoreCase(evalExpect{Before: []string{"schema_guide"}}, nil); !ok {
		t.Fatal("pass = false, want true for an empty turn")
	}
}

// TestDeclinedWriteCountsAsCalled covers the write contract without a
// network: the approver records the proposal and refuses, the tool source
// never runs, and the recorded proposal still satisfies the expectation.
func TestDeclinedWriteCountsAsCalled(t *testing.T) {
	rec := &recorder{}
	approver := &declineApprover{rec: rec}
	inner := &failTools{}
	src := &recordSource{inner: inner, rec: rec}

	allow, err := approver.AwaitApproval(context.Background(), inputs.ChatToolProposal{Name: "mutate", Detail: `{"query":"mutation { createTickets }"}`})
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if allow {
		t.Fatal("allow = true, want the approver to decline every write")
	}
	if inner.called {
		t.Fatal("tool source ran after a decline; writes must never execute")
	}
	calls := rec.list()
	if len(calls) != 1 || calls[0].Name != "mutate" {
		t.Fatalf("recorded = %+v, want the declined mutate proposal", calls)
	}
	exp := evalExpect{Tool: "mutate", ArgsContain: []string{"createTickets"}, Before: []string{"schema_guide"}}
	// The guide (read-only) runs through the tool source; the write is
	// the declined proposal. Together they satisfy the ticket expectation.
	withGuide := append([]callRecord{{Name: "schema_guide", Args: `{"page":"ticket-recipes"}`}}, calls...)
	_ = src // the wrapper stays the recording path for real calls
	if ok, why := scoreCase(exp, withGuide); !ok {
		t.Fatalf("pass = false, reason %q", why)
	}
}

// TestRecordSourceRecordsActualCalls covers the read path: a real tool
// call is recorded once with its arguments.
func TestRecordSourceRecordsActualCalls(t *testing.T) {
	rec := &recorder{}
	src := &recordSource{inner: &failTools{text: "ok"}, rec: rec}
	if _, err := src.Call(context.Background(), "search_find", json.RawMessage(`{"query":"x"}`)); err != nil {
		t.Fatalf("Call: %v", err)
	}
	calls := rec.list()
	if len(calls) != 1 || calls[0].Name != "search_find" || calls[0].Args != `{"query":"x"}` {
		t.Fatalf("recorded = %+v", calls)
	}
}

// failTools is a ToolSource that must never run (for decline paths) or
// answers canned text (for record paths).
type failTools struct {
	called bool
	text   string
}

func (f *failTools) Tools(context.Context) ([]llmchat.Tool, error) { return nil, nil }

func (f *failTools) Call(_ context.Context, name string, _ json.RawMessage) (llmchat.ToolResult, error) {
	f.called = true
	return llmchat.ToolResult{Text: f.text}, nil
}
