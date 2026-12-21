package chatloop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

func TestSourcesSectionMergesAndRenumbers(t *testing.T) {
	first := "found pages\n\n## Sources\n\n\n1. Alpha page — https://example.com/a\n2. Beta page — https://example.com/b\n3. Gamma page\n"
	second := "more pages\n\n## Sources\n\n1. Beta page — https://example.com/b\n2. Delta page — https://example.com/d\n"
	got := SourcesSection([]string{first, second})
	want := "## Sources\n\n" +
		"1. Alpha page — https://example.com/a\n" +
		"2. Beta page — https://example.com/b\n" +
		"3. Gamma page\n" +
		"4. Delta page — https://example.com/d\n"
	if got != want {
		t.Fatalf("SourcesSection = %q, want %q", got, want)
	}
}

func TestSourcesSectionNoneIsEmpty(t *testing.T) {
	if got := SourcesSection([]string{"just text", "", "another\nline"}); got != "" {
		t.Fatalf("SourcesSection = %q, want empty", got)
	}
	if got := SourcesSection(nil); got != "" {
		t.Fatalf("SourcesSection(nil) = %q, want empty", got)
	}
}

func TestWithSourcesKeepsModelSection(t *testing.T) {
	answer := "Model answer.\n\n## Sources\n\n1. Mine\n"
	results := []string{"hit\n\n## Sources\n\n1. Alpha page\n2. Beta page\n"}
	if got := withSources(answer, results); got != answer {
		t.Fatalf("withSources = %q, want unchanged %q", got, answer)
	}
}

func lastAssistantRow(t *testing.T, sink *chunkSink) inputs.ChatMessage {
	t.Helper()
	var got inputs.ChatMessage
	found := false
	for _, ch := range sink.chunks {
		for _, r := range ch.Rows {
			if r.Role == inputs.ChatRoleAssistant {
				got, found = r, true
			}
		}
	}
	if !found {
		t.Fatal("no assistant row sunk")
	}
	return got
}

func TestRespondAppendsSourcesToFinalAnswer(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{{ID: "call-1", Name: "search_docs", Arguments: `{"q":"x"}`}}
		} else {
			r.Content = "The answer."
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	tools.handler = func(name string, _ json.RawMessage) (string, bool, error) {
		return "hit\n\n## Sources\n\n1. Alpha page\n2. Beta page\n", false, nil
	}
	approver := &fakeApprover{}
	sink := &chunkSink{}

	if err := testLoop(store, model, tools, approver).Respond(context.Background(), inputs.ChatRequest{Text: "q"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	wantSection := "## Sources\n\n1. Alpha page\n2. Beta page\n"
	row := lastAssistantRow(t, sink)
	if !strings.HasSuffix(row.Text, wantSection) {
		t.Fatalf("last assistant row text = %q, want suffix %q", row.Text, wantSection)
	}
	rows, err := store.List(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, r := range rows {
		if r.Role == "assistant" && strings.Contains(r.Content, "## Sources") {
			t.Fatalf("stored assistant answer carries sources: %q", r.Content)
		}
	}
}

func TestLoadAppendsSourcesToAnswer(t *testing.T) {
	store := newFakeStore()
	put := func(seq int, role, status, content string, calls []ToolCall) {
		store.put(Row{
			ID:        fmt.Sprintf("id-%d", seq),
			SessionID: "sess-9",
			Seq:       seq,
			Role:      role,
			Status:    status,
			Content:   content,
			ToolCalls: calls,
		})
	}
	put(1, "user", "done", "q", nil)
	put(2, "assistant", "done", "", []ToolCall{{ID: "c1", Name: "search_docs"}})
	put(3, "tool", "done", "hit\n\n## Sources\n\n1. Alpha page\n2. Beta page\n", nil)
	put(4, "assistant", "done", "The answer.", nil)
	loop := &Loop{Store: store, SessionID: "sess-9"}

	msgs, err := loop.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var assistants []inputs.ChatMessage
	for _, m := range msgs {
		if m.Role == inputs.ChatRoleAssistant {
			assistants = append(assistants, m)
		}
	}
	if len(assistants) != 2 {
		t.Fatalf("assistant messages = %+v", assistants)
	}
	wantSection := "## Sources\n\n1. Alpha page\n2. Beta page\n"
	if assistants[0].Text != "" {
		t.Fatalf("assistant-with-call row text = %q, want empty", assistants[0].Text)
	}
	if assistants[1].Text != "The answer.\n\n"+wantSection {
		t.Fatalf("final assistant row text = %q, want answer plus %q", assistants[1].Text, wantSection)
	}
}
