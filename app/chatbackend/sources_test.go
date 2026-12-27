package chatbackend

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
)

func TestSourcesSectionMergesFirstSeenDedup(t *testing.T) {
	results := []string{
		"result one\n## Sources\n\n1. [Alpha](alpha)\n2. [Beta](beta)\n",
		"other\n## Sources\n\n1. [Beta](beta)\n2. [Gamma](gamma)\n",
	}
	got := SourcesSection(results)
	want := "## Sources\n\n1. [Alpha](alpha)\n2. [Beta](beta)\n3. [Gamma](gamma)\n"
	if got != want {
		t.Errorf("SourcesSection = %q, want %q", got, want)
	}
	if got := SourcesSection([]string{"no sources here"}); got != "" {
		t.Errorf("no sources: got %q, want empty", got)
	}
}

func TestWithSourcesSkipsExisting(t *testing.T) {
	if got := WithSources("answer\n## Sources\n\n1. x", []string{"## Sources\n\n1. y"}); !strings.HasPrefix(got, "answer\n## Sources") {
		t.Errorf("answer already sourced: %q", got)
	}
	if got := WithSources("answer", []string{"## Sources\n\n1. y"}); got != "answer\n\n## Sources\n\n1. y\n" {
		t.Errorf("augmented = %q", got)
	}
}

func TestAugmentLoaded(t *testing.T) {
	rows := []inputs.ChatMessage{
		{Role: inputs.ChatRoleUser, Text: "q"},
		{Role: inputs.ChatRoleTool, Text: "search", Detail: "hits\n## Sources\n\n1. [A](a)\n"},
		{Role: inputs.ChatRoleAssistant, Text: "the answer"},
	}
	got := AugmentLoaded(rows)
	if !strings.Contains(got[2].Text, "## Sources") || !strings.Contains(got[2].Text, "[A](a)") {
		t.Errorf("loaded answer = %q, want sources appended", got[2].Text)
	}
	if rows[2].Text != "the answer" {
		t.Errorf("input mutated: %q", rows[2].Text)
	}
}

type staticSource struct {
	tools []llmchat.Tool
}

func (s staticSource) Tools(context.Context) ([]llmchat.Tool, error) { return s.tools, nil }
func (s staticSource) Call(context.Context, string, json.RawMessage) (llmchat.ToolResult, error) {
	return llmchat.ToolResult{}, nil
}

func TestSortedTools(t *testing.T) {
	src := SortedTools(staticSource{tools: []llmchat.Tool{{Name: "zebra"}, {Name: "alpha"}, {Name: "mid"}}})
	got, err := src.Tools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Name != "alpha" || got[1].Name != "mid" || got[2].Name != "zebra" {
		t.Errorf("sorted = %+v", got)
	}
}

func TestTurnSinkFinishAugments(t *testing.T) {
	var chunks []inputs.ChatChunk
	ts := NewTurnSink(func(c inputs.ChatChunk) { chunks = append(chunks, c) })
	ts.Sink(inputs.ChatChunk{Rows: []inputs.ChatMessage{
		{ID: "t1", Role: inputs.ChatRoleTool, Text: "search", Detail: `{"q":1}` + "\n" + "hits\n## Sources\n\n1. [A](a)\n", Meta: map[string]string{"status": "done"}},
	}})
	ts.Sink(inputs.ChatChunk{Rows: []inputs.ChatMessage{
		{ID: "t1", Role: inputs.ChatRoleTool, Text: "search", Detail: `{"q":1}` + "\n" + "hits\n## Sources\n\n1. [A](a)\n", Meta: map[string]string{"status": "done"}},
		{ID: "a1", Role: inputs.ChatRoleAssistant, Text: "answer"},
	}})
	ts.Finish()
	last := chunks[len(chunks)-1]
	if len(last.Rows) != 2 || !strings.Contains(last.Rows[1].Text, "## Sources") {
		t.Errorf("finish chunk = %+v, want sources on the assistant row", last)
	}
}
