package chatloop

import (
	"context"
	"strings"

	"example.com/garnish/app/chattickets"
	"github.com/ricochet2200/glimmer/inputs"
)

// Load returns the session's stored transcript as chat messages, so a
// panel can show an earlier session. Thinking rides its own row above
// the answer it produced (the stored thinking column, ID suffixed the
// way follow sinks it); tool rows carry their call id and a done
// status, plus Meta[chattickets.MetaFiled] when the call was a mutate whose
// stored result created rows (filedIDs). An empty SessionID loads nothing — a panel with no session
// has no transcript.
func (l *Loop) Load(ctx context.Context) ([]inputs.ChatMessage, error) {
	if l.SessionID == "" {
		return nil, nil
	}
	rows, err := l.Store.List(ctx, l.SessionID)
	if err != nil {
		return nil, err
	}
	// A tool row stores only its call id; the name is on the assistant row
	// that asked for it.
	callNames := map[string]string{}
	for _, r := range rows {
		for _, c := range r.ToolCalls {
			callNames[c.ID] = c.Name
		}
	}
	out := make([]inputs.ChatMessage, 0, len(rows))
	var results []string
	for _, r := range rows {
		if r.Role == "assistant" && r.Thinking != "" {
			out = append(out, inputs.ChatMessage{
				ID:   r.ID + "#thinking",
				Role: inputs.ChatRoleThinking,
				Text: r.Thinking,
			})
		}
		switch r.Role {
		case "user":
			results = nil
			text := r.Content
			if len(r.Attachments) > 0 {
				names := make([]string, 0, len(r.Attachments))
				for _, a := range r.Attachments {
					names = append(names, a.Name)
				}
				text += "\nAttached: " + strings.Join(names, ", ")
			}
			out = append(out, inputs.ChatMessage{ID: r.ID, Role: inputs.ChatRoleUser, Text: text})
		case "assistant":
			text := r.Content
			if len(r.ToolCalls) == 0 {
				text = withSources(text, results)
			}
			out = append(out, inputs.ChatMessage{ID: r.ID, Role: inputs.ChatRoleAssistant, Text: text})
		case "tool":
			results = append(results, r.Content)
			meta := map[string]string{"status": "done", "tool_call_id": r.ToolCallID}
			if ids := filedIDs(callNames[r.ToolCallID], r.Content); len(ids) > 0 {
				meta[chattickets.MetaFiled] = strings.Join(ids, ",")
			}
			out = append(out, inputs.ChatMessage{
				ID:   r.ID,
				Role: inputs.ChatRoleTool,
				Text: r.Content,
				Meta: meta,
			})
		case "system":
			out = append(out, inputs.ChatMessage{ID: r.ID, Role: inputs.ChatRoleSystem, Text: r.Content})
		}
	}
	return out, nil
}
