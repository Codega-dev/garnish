package chatloop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/garnish/app/server/gql"
)

// pluginFake serves /plugin/<handler> with canned replies and records
// each request body, decoded.
type pluginFake struct {
	replies map[string]string
	bodies  map[string]map[string]any
}

func newPluginModel(t *testing.T, replies map[string]string) (*GQLModel, *pluginFake) {
	t.Helper()
	f := &pluginFake{replies: replies, bodies: map[string]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler := r.URL.Path[len("/plugin/"):]
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("%s body: %v", handler, err)
		}
		f.bodies[handler] = body
		w.Write([]byte(f.replies[handler]))
	}))
	t.Cleanup(srv.Close)
	return NewModel(gql.New(srv.URL+"/query", "test-key")), f
}

// A turn with a tier sends tier and no model key at all, on the ticket
// path with the person's content, attachments and tool results.
func TestGQLModelStartTurnTier(t *testing.T) {
	m, f := newPluginModel(t, map[string]string{"chat.turn.start": `{"message_id":"m-1","ticket_id":"t-1"}`})
	id, err := m.StartTurn(context.Background(), TurnRequest{
		SessionID:   "t-1",
		Model:       "ignored",
		Tier:        "strong",
		System:      "sys",
		Content:     "hello",
		Attachments: []Attachment{{FileID: "f-1", Name: "a.png", MIME: "image/png"}},
		ToolResults: []ToolResult{{CallID: "c-1", Name: "search_docs", Text: "ok", Outcome: OutcomeOK}},
	})
	if err != nil || id != "m-1" {
		t.Fatalf("StartTurn = %q, %v", id, err)
	}
	body := f.bodies["chat.turn.start"]
	if body["tier"] != "strong" {
		t.Fatalf("tier = %v, want strong", body["tier"])
	}
	if _, ok := body["model"]; ok {
		t.Fatalf("model sent with a tier: %v", body)
	}
	if body["ticket_id"] != "t-1" {
		t.Fatalf("ticket_id = %v, want t-1", body["ticket_id"])
	}
	if _, ok := body["session_id"]; ok {
		t.Fatalf("chat.turn.start carries session_id: %v", body)
	}
	if body["content"] != "hello" || body["system"] != "sys" {
		t.Fatalf("body = %v", body)
	}
	atts, _ := body["attachments"].([]any)
	if len(atts) != 1 {
		t.Fatalf("attachments = %#v, want one", body["attachments"])
	}
	att, _ := atts[0].(map[string]any)
	if att["file_id"] != "f-1" || att["name"] != "a.png" || att["mime"] != "image/png" {
		t.Fatalf("attachment = %#v", att)
	}
	results, _ := body["tool_results"].([]any)
	if len(results) != 1 {
		t.Fatalf("tool_results = %#v, want one", body["tool_results"])
	}
	res, _ := results[0].(map[string]any)
	if res["tool_call_id"] != "c-1" || res["tool_name"] != "search_docs" || res["output"] != "ok" || res["outcome"] != "ok" {
		t.Fatalf("tool result = %#v", res)
	}
}

// A turn without a tier sends the model, as before, and no tier key.
func TestGQLModelStartTurnNoTier(t *testing.T) {
	m, f := newPluginModel(t, map[string]string{"chat.turn.start": `{"message_id":"m-2"}`})
	if _, err := m.StartTurn(context.Background(), TurnRequest{SessionID: "t-1", Model: "small-1"}); err != nil {
		t.Fatalf("StartTurn: %v", err)
	}
	body := f.bodies["chat.turn.start"]
	if _, ok := body["tier"]; ok {
		t.Fatalf("tier sent without one: %v", body)
	}
	if body["model"] != "small-1" {
		t.Fatalf("model = %v, want small-1", body["model"])
	}
	if body["ticket_id"] != "t-1" {
		t.Fatalf("ticket_id = %v, want t-1", body["ticket_id"])
	}
	if _, ok := body["session_id"]; ok {
		t.Fatalf("chat.turn.start carries session_id: %v", body)
	}
}

// chat.turn.stop names the ticket and the reply message.
func TestGQLModelStopTurnTicket(t *testing.T) {
	m, f := newPluginModel(t, map[string]string{"chat.turn.stop": `{}`})
	if err := m.StopTurn(context.Background(), "t-1", "m-1"); err != nil {
		t.Fatalf("StopTurn: %v", err)
	}
	body := f.bodies["chat.turn.stop"]
	if body["ticket_id"] != "t-1" || body["message_id"] != "m-1" {
		t.Fatalf("stop body = %v, want ticket_id and message_id", body)
	}
	if _, ok := body["session_id"]; ok {
		t.Fatalf("chat.turn.stop carries session_id: %v", body)
	}
}

// chat.models fills Tiers when the plugin reports them, and an older
// plugin with no tiers field reads as none.
func TestGQLModelModelsTiers(t *testing.T) {
	m, _ := newPluginModel(t, map[string]string{
		"chat.models": `{"default":"a","models":[{"id":"a","label":"A"}],"tiers":["strong"]}`,
	})
	list, err := m.Models(context.Background())
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if len(list.Tiers) != 1 || !list.HasTier("strong") || list.HasTier("weak") {
		t.Fatalf("tiers = %v", list.Tiers)
	}
	if list.Default != "a" || len(list.Items) != 1 {
		t.Fatalf("list = %+v", list)
	}

	old, _ := newPluginModel(t, map[string]string{
		"chat.models": `{"default":"a","models":[{"id":"a","label":"A"}]}`,
	})
	list, err = old.Models(context.Background())
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	if list.Tiers == nil || len(list.Tiers) != 0 || list.HasTier("strong") {
		t.Fatalf("absent tiers = %#v, want an empty list", list.Tiers)
	}
}

func TestModelListTakesImages(t *testing.T) {
	list := ModelList{Default: "d", Vision: []string{"d", "v"}, VisionTiers: []string{"strong"}}
	if !list.TakesImages("v", "strong") {
		t.Error("tier in VisionTiers should take images whatever the model")
	}
	if list.TakesImages("v", "weak") {
		t.Error("tier missing from VisionTiers should not take images")
	}
	if !list.TakesImages("v", "") {
		t.Error("model in Vision should take images")
	}
	if !list.TakesImages("", "") {
		t.Error("empty model should use Default, which is in Vision")
	}
	if list.TakesImages("other", "") {
		t.Error("model missing from Vision should not take images")
	}
	if list.TakesImages("", "") == list.TakesImages("missing", "") {
		t.Error("empty model should resolve to Default, not behave like an unknown model")
	}
}
