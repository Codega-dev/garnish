package chatloop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/server/gql"
)

type storeCall struct {
	Path    string
	Handler string
	Query   string
	Vars    map[string]any
	Body    map[string]any
}

type storeRecorder struct {
	mu    sync.Mutex
	calls []storeCall
}

func (r *storeRecorder) add(c storeCall) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

func (r *storeRecorder) snapshot() []storeCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]storeCall(nil), r.calls...)
}

func (r *storeRecorder) countHandler(handler string) int {
	n := 0
	for _, c := range r.snapshot() {
		if c.Handler == handler {
			n++
		}
	}
	return n
}

func (r *storeRecorder) countQuery(substr string) int {
	n := 0
	for _, c := range r.snapshot() {
		if c.Query != "" && strings.Contains(c.Query, substr) {
			n++
		}
	}
	return n
}

func (r *storeRecorder) queryCalls(substr string) []storeCall {
	var out []storeCall
	for _, c := range r.snapshot() {
		if c.Query != "" && strings.Contains(c.Query, substr) {
			out = append(out, c)
		}
	}
	return out
}

func newStoreRigStatus(t *testing.T, token string, reply func(storeCall) (int, string)) (*GQLStore, *httptest.Server, *storeRecorder) {
	t.Helper()
	rec := &storeRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		call := storeCall{Path: r.URL.Path}
		if strings.HasPrefix(r.URL.Path, "/plugin/") {
			call.Handler = strings.TrimPrefix(r.URL.Path, "/plugin/")
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			call.Body = body
		} else {
			var req struct {
				Query     string         `json:"query"`
				Variables map[string]any `json:"variables"`
			}
			if err := json.Unmarshal(raw, &req); err != nil {
				t.Errorf("request body: %v", err)
			}
			call.Query = req.Query
			call.Vars = req.Variables
		}
		rec.add(call)
		status, body := reply(call)
		if status == 0 {
			status = http.StatusOK
		}
		if body == "" {
			body = `{"data":{}}`
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewStore(gql.New(srv.URL, token)), srv, rec
}

func newStoreRig(t *testing.T, token string, reply func(storeCall) string) (*GQLStore, *httptest.Server, *storeRecorder) {
	t.Helper()
	return newStoreRigStatus(t, token, func(c storeCall) (int, string) { return http.StatusOK, reply(c) })
}

func TestGQLStoreTicketRows(t *testing.T) {
	s, _, _ := newStoreRig(t, "tok-rows", func(c storeCall) string {
		if strings.Contains(c.Query, "ticketCommentsByID") {
			id, _ := c.Vars["id"].(string)
			switch id {
			case "c-stream":
				return `{"data":{
					"ticketCommentsByID":{"id":"c-stream","ticketId":"t-1","body":"","createdAt":"2026-01-01T00:00:01Z"},
					"ticketCommentTurns":[{"id":"tr-1","commentId":"c-stream","ticketId":"t-1","turn":2,"role":"assistant","status":"streaming","draftBody":"live draft","thinking":"why","toolCalls":[{"id":"call-1","function":{"name":"search_docs","arguments":"{}"}}],"toolCallId":null,"error":null}],
					"ticketAttachments":[]}}`
			case "c-done":
				return `{"data":{
					"ticketCommentsByID":{"id":"c-done","ticketId":"t-1","body":"final answer","createdAt":"2026-01-01T00:00:02Z"},
					"ticketCommentTurns":[{"id":"tr-2","commentId":"c-done","ticketId":"t-1","turn":3,"role":"assistant","status":"done","draftBody":"stale draft","thinking":"","toolCalls":null,"toolCallId":null,"error":null}],
					"ticketAttachments":[{"commentId":"c-done","fileId":"f-1","file":{"filename":"shot.png","mimeType":"image/png"}}]}}`
			case "c-plain":
				return `{"data":{
					"ticketCommentsByID":{"id":"c-plain","ticketId":"t-1","body":"a person's note","createdAt":"2026-01-01T00:00:00Z"},
					"ticketCommentTurns":[],
					"ticketAttachments":[]}}`
			}
		}
		if strings.Contains(c.Query, "ticketComments(filter") {
			return `{"data":{
				"ticketComments":[
					{"id":"c-tail","ticketId":"t-1","body":"tail","createdAt":"2026-01-01T00:00:09Z"},
					{"id":"c-turn2","ticketId":"t-1","body":"second","createdAt":"2026-01-01T00:00:02Z"},
					{"id":"c-turn1","ticketId":"t-1","body":"first","createdAt":"2026-01-01T00:00:05Z"},
					{"id":"c-plain","ticketId":"t-1","body":"plain","createdAt":"2026-01-01T00:00:00Z"}
				],
				"ticketCommentTurns":[
					{"id":"tr-2","commentId":"c-turn2","ticketId":"t-1","turn":2,"role":"assistant","status":"done","draftBody":"ignored","thinking":"","toolCalls":null,"toolCallId":null,"error":null},
					{"id":"tr-1","commentId":"c-turn1","ticketId":"t-1","turn":1,"role":"user","status":"done","draftBody":null,"thinking":"","toolCalls":null,"toolCallId":null,"error":null}
				],
				"ticketAttachments":[
					{"commentId":"c-turn1","fileId":"f-2","file":{"filename":"report.pdf","mimeType":"application/pdf"}}
				]}}`
		}
		return `{"data":{}}`
	})

	streaming, err := s.Get(context.Background(), "c-stream")
	if err != nil {
		t.Fatalf("Get streaming: %v", err)
	}
	if streaming.ID != "c-stream" || streaming.SessionID != "t-1" || streaming.Seq != 2 {
		t.Fatalf("streaming identity = %+v", streaming)
	}
	if streaming.Role != "assistant" || streaming.Status != "streaming" || streaming.Content != "live draft" {
		t.Fatalf("streaming row = %+v, want draftBody while streaming", streaming)
	}
	if len(streaming.ToolCalls) != 1 || streaming.ToolCalls[0].ID != "call-1" || streaming.ToolCalls[0].Name != "search_docs" {
		t.Fatalf("streaming tool calls = %+v", streaming.ToolCalls)
	}

	done, err := s.Get(context.Background(), "c-done")
	if err != nil {
		t.Fatalf("Get done: %v", err)
	}
	if done.Content != "final answer" || done.Status != "done" || done.Role != "assistant" || done.Seq != 3 {
		t.Fatalf("done row = %+v, want the comment body after streaming ends", done)
	}
	if len(done.Attachments) != 1 || done.Attachments[0].FileID != "f-1" || done.Attachments[0].Name != "shot.png" {
		t.Fatalf("done attachments = %+v, want Files name shot.png", done.Attachments)
	}

	plain, err := s.Get(context.Background(), "c-plain")
	if err != nil {
		t.Fatalf("Get plain: %v", err)
	}
	if plain.Role != "user" || plain.Status != "done" || plain.Content != "a person's note" || plain.Seq != 0 {
		t.Fatalf("plain row = %+v, want a done user row", plain)
	}

	rows, err := s.List(context.Background(), "t-1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	want := []string{"c-plain", "c-turn1", "c-turn2", "c-tail"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("List order = %v, want %v (turn rows by turn, turnless by createdAt)", ids, want)
	}
	if rows[1].Seq != 1 || rows[2].Seq != 2 {
		t.Fatalf("turn seqs = %d, %d, want 1, 2", rows[1].Seq, rows[2].Seq)
	}
	if rows[2].Content != "second" {
		t.Fatalf("finished turn content = %q, want comment body", rows[2].Content)
	}
	if len(rows[1].Attachments) != 1 || rows[1].Attachments[0].Name != "report.pdf" {
		t.Fatalf("list attachments = %+v, want report.pdf from the Files row", rows[1].Attachments)
	}
}

func TestGQLStoreWatchParsesTurnRowEvent(t *testing.T) {
	raw := json.RawMessage(`{"data":{"ticketCommentTurnsEvents":{"resourceType":"ticketcommentturns","resourceID":"turn-9"}}}`)
	if id, ok := turnRowEventID(raw); !ok || id != "turn-9" {
		t.Fatalf("turnRowEventID = %q, %v, want turn-9", id, ok)
	}
	other := json.RawMessage(`{"data":{"ticketCommentTurnsEvents":{"resourceType":"ticketcomments","resourceID":"turn-9"}}}`)
	if _, ok := turnRowEventID(other); ok {
		t.Fatal("a non-turn event was accepted")
	}
}
