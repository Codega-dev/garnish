package chatloop

import (
	"context"
	"encoding/json"
	"fmt"

	"example.com/garnish/app/server/gql"
)

// GQLModel is the production Model: chat.models, chat.turn.start and
// chat.turn.stop over the shared plugin transport — the same origin
// and bearer as the GraphQL client, so nothing hand-rolls plugin HTTP.
type GQLModel struct {
	gql *gql.Client
}

// NewModel builds the production Model over client, which carries the
// person's credential: every turn runs as the signed-in human, and the
// plugin refuses anything else.
func NewModel(client *gql.Client) *GQLModel { return &GQLModel{gql: client} }

// Models implements Model.
func (m *GQLModel) Models(ctx context.Context) (ModelList, error) {
	raw, err := m.gql.PluginCall(ctx, "chat.models", map[string]any{})
	if err != nil {
		return ModelList{}, fmt.Errorf("chatloop: chat.models: %w", err)
	}
	var out struct {
		Default string `json:"default"`
		Models  []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"models"`
		Tiers       []string `json:"tiers"`
		Vision      []string `json:"vision"`
		VisionTiers []string `json:"vision_tiers"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return ModelList{}, fmt.Errorf("chatloop: decode chat.models: %w", err)
	}
	// An older plugin sends no tiers: that reads as none configured.
	list := ModelList{Default: out.Default, Tiers: append([]string{}, out.Tiers...), Vision: append([]string{}, out.Vision...), VisionTiers: append([]string{}, out.VisionTiers...)}
	for _, item := range out.Models {
		list.Items = append(list.Items, ModelOption{ID: item.ID, Label: item.Label})
	}
	return list, nil
}

// StartTurn implements Model: it returns at once with the new reply
// comment's id while the plugin's worker fills the turn row in place.
// tier goes on the wire only when set, and then no model goes with it.
// The ticket path takes the person's content and attachments and the
// outstanding tool results with the request; it never names a session.
func (m *GQLModel) StartTurn(ctx context.Context, req TurnRequest) (string, error) {
	wire := make([]map[string]any, 0, len(req.Tools))
	for _, t := range req.Tools {
		entry := map[string]any{"name": t.Name, "description": t.Description}
		if len(t.Parameters) > 0 {
			entry["parameters"] = t.Parameters
		}
		wire = append(wire, entry)
	}
	atts := append([]Attachment(nil), req.Attachments...)
	results := append([]ToolResult(nil), req.ToolResults...)
	body := map[string]any{
		"ticket_id":    req.SessionID,
		"content":      req.Content,
		"attachments":  atts,
		"tool_results": results,
		"system":       req.System,
		"tools":        wire,
	}
	if req.Tier != "" {
		body["tier"] = req.Tier
	} else {
		body["model"] = req.Model
	}
	raw, err := m.gql.PluginCall(ctx, "chat.turn.start", body)
	if err != nil {
		return "", fmt.Errorf("chatloop: chat.turn.start: %w", err)
	}
	var out struct {
		MessageID string `json:"message_id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("chatloop: decode chat.turn.start: %w", err)
	}
	if out.MessageID == "" {
		return "", fmt.Errorf("chatloop: chat.turn.start returned no message_id")
	}
	return out.MessageID, nil
}

// StopTurn implements Model: the worker is cancelled and the row is
// left stopped with the text so far.
func (m *GQLModel) StopTurn(ctx context.Context, sessionID, messageID string) error {
	_, err := m.gql.PluginCall(ctx, "chat.turn.stop", map[string]any{
		"ticket_id":  sessionID,
		"message_id": messageID,
	})
	if err != nil {
		return fmt.Errorf("chatloop: chat.turn.stop: %w", err)
	}
	return nil
}
