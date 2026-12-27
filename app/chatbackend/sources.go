package chatbackend

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
)

// SourcesSection extracts the ordered sources lists the tool results carry
// (each after a line that is exactly "## Sources") and returns one merged
// GLFM sources section: entries in first-seen order, deduplicated by
// entry text and numbered from 1. It returns "" when no result holds an
// entry.
//
// **invariant:** entry text is never rewritten; only its number changes
// when lists merge.
func SourcesSection(results []string) string {
	var entries []string
	seen := map[string]bool{}
	for _, text := range results {
		lines := strings.Split(text, "\n")
		for i := 0; i < len(lines); i++ {
			if strings.TrimSuffix(lines[i], "\r") != "## Sources" {
				continue
			}
			j := i + 1
			for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
				j++
			}
			for ; j < len(lines); j++ {
				entry, ok := sourceEntry(lines[j])
				if !ok {
					break
				}
				if !seen[entry] {
					seen[entry] = true
					entries = append(entries, entry)
				}
			}
			i = j - 1
		}
	}
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Sources\n\n")
	for i, e := range entries {
		fmt.Fprintf(&b, "%d. %s\n", i+1, e)
	}
	return b.String()
}

// sourceEntry parses one ordered-list line ("<digits>. <text>") and
// returns the entry text verbatim.
func sourceEntry(line string) (string, bool) {
	line = strings.TrimSuffix(line, "\r")
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 0 || !strings.HasPrefix(line[i:], ". ") {
		return "", false
	}
	entry := line[i+2:]
	if entry == "" {
		return "", false
	}
	return entry, true
}

// WithSources returns answer with the merged sources section appended,
// unless there is nothing to append or answer already carries a
// "## Sources" line.
func WithSources(answer string, results []string) string {
	section := SourcesSection(results)
	if section == "" {
		return answer
	}
	for _, line := range strings.Split(answer, "\n") {
		if strings.TrimSuffix(line, "\r") == "## Sources" {
			return answer
		}
	}
	return strings.TrimRight(answer, "\n") + "\n\n" + section
}

// AugmentLoaded applies the sources rule to a stored transcript: tool
// rows since the last user row feed the next assistant row that has no
// tool calls after it. The stored rows are not changed; the returned
// slice carries the augmented text.
func AugmentLoaded(rows []inputs.ChatMessage) []inputs.ChatMessage {
	out := make([]inputs.ChatMessage, len(rows))
	copy(out, rows)
	var results []string
	for i, row := range out {
		switch row.Role {
		case inputs.ChatRoleUser:
			results = nil
		case inputs.ChatRoleTool:
			if row.Detail != "" {
				results = append(results, row.Detail)
			}
		case inputs.ChatRoleAssistant:
			if i+1 < len(out) && out[i+1].Role == inputs.ChatRoleTool {
				continue // this answer still makes tool calls
			}
			if len(results) > 0 {
				out[i].Text = WithSources(row.Text, results)
			}
			results = nil
		}
	}
	return out
}

// TurnSink wraps a chunk sink for one turn: it forwards every chunk and
// collects tool results, then Finish re-sinks the last chunk with the
// sources section appended to the final assistant row. Stopped and
// error turns get no augmentation when no final answer row was seen.
type TurnSink struct {
	sink    func(inputs.ChatChunk)
	results []string
	last    []inputs.ChatMessage
}

// NewTurnSink wraps sink for one Respond.
func NewTurnSink(sink func(inputs.ChatChunk)) *TurnSink {
	return &TurnSink{sink: sink}
}

// Sink forwards ch, recording tool results and the latest rows.
func (t *TurnSink) Sink(ch inputs.ChatChunk) {
	if len(ch.Rows) > 0 {
		t.last = ch.Rows
		for _, row := range ch.Rows {
			if row.Role == inputs.ChatRoleTool && row.Detail != "" &&
				row.Meta != nil && (row.Meta["status"] == "done" || row.Meta["status"] == "error") {
				t.results = append(t.results, toolResultText(row.Detail))
			}
		}
	}
	if t.sink != nil {
		t.sink(ch)
	}
}

// Finish re-sinks the last chunk with the merged sources section on
// the last assistant row, when there is a section and an answer.
func (t *TurnSink) Finish() {
	if len(t.results) == 0 || len(t.last) == 0 || t.sink == nil {
		return
	}
	rows := make([]inputs.ChatMessage, len(t.last))
	copy(rows, t.last)
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Role != inputs.ChatRoleAssistant {
			continue
		}
		augmented := WithSources(rows[i].Text, t.results)
		if augmented == rows[i].Text {
			return
		}
		rows[i].Text = augmented
		t.sink(inputs.ChatChunk{Rows: rows})
		return
	}
}

// toolResultText drops the call arguments a tool row's Detail prefixes
// before the result text (arguments, a newline, then the result).
func toolResultText(detail string) string {
	if _, after, ok := strings.Cut(detail, "\n"); ok {
		return after
	}
	return detail
}

// SortedTools wraps src so each Tools call returns the list sorted by
// name. llmchat.Session reads the list once per Respond and reuses the
// same slice on every round, so sorting here keeps the request prefix
// byte-identical across rounds and the provider's prompt cache hits.
func SortedTools(src llmchat.ToolSource) llmchat.ToolSource {
	return sortedSource{src: src}
}

type sortedSource struct{ src llmchat.ToolSource }

func (s sortedSource) Tools(ctx context.Context) ([]llmchat.Tool, error) {
	tools, err := s.src.Tools(ctx)
	if err != nil {
		return nil, err
	}
	out := append([]llmchat.Tool(nil), tools...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s sortedSource) Call(ctx context.Context, name string, args json.RawMessage) (llmchat.ToolResult, error) {
	return s.src.Call(ctx, name, args)
}
