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
	"github.com/ricochet2200/glimmer/inputs"
)

type sessReq struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

func serveSess(t *testing.T, mu *sync.Mutex, docs *[]string, varsList *[]map[string]any, reply func(query string, vars map[string]any) string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req sessReq
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Errorf("request body: %v", err)
		}
		mu.Lock()
		*docs = append(*docs, req.Query)
		*varsList = append(*varsList, req.Variables)
		mu.Unlock()
		w.Write([]byte(reply(req.Query, req.Variables)))
	}))
}

func TestListOpenSessionsFiltersAndOrders(t *testing.T) {
	var mu sync.Mutex
	var docs []string
	var varsList []map[string]any
	srv := serveSess(t, &mu, &docs, &varsList, func(query string, _ map[string]any) string {
		return `{"data":{"chatSessions":[{"id":"s1","title":"A","openScope":"main","tabOrder":0},{"id":"s2","title":"B","openScope":"main","tabOrder":1}]}}`
	})
	t.Cleanup(srv.Close)
	s := NewStore(gql.New(srv.URL, "k"))

	got, err := s.ListOpenSessions(context.Background(), "main")
	if err != nil {
		t.Fatalf("ListOpenSessions: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("sessions = %+v, want 2", got)
	}
	if got[0].ID != "s1" || got[0].OpenScope != "main" || got[0].TabOrder != 0 || got[0].Title != "A" {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].ID != "s2" || got[1].OpenScope != "main" || got[1].TabOrder != 1 {
		t.Fatalf("second = %+v", got[1])
	}
	if len(docs) != 1 {
		t.Fatalf("requests = %d, want 1", len(docs))
	}
	q := docs[0]
	if !strings.Contains(q, "openScope: {_eq: $scope}") {
		t.Fatalf("query does not filter on openScope: %q", q)
	}
	if !strings.Contains(q, "TAB_ORDER") || !strings.Contains(q, "ASC") {
		t.Fatalf("query does not order by TAB_ORDER ASC: %q", q)
	}
	if varsList[0]["scope"] != "main" {
		t.Fatalf("vars = %v, want scope main", varsList[0])
	}

	before := len(docs)
	empty, err := s.ListOpenSessions(context.Background(), "")
	if err != nil {
		t.Fatalf("empty scope: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty scope = %+v, want nothing", empty)
	}
	if len(docs) != before {
		t.Fatalf("empty scope made a request: %q", docs[before:])
	}
}

func TestSetSessionOpenWritesScopeAndOrder(t *testing.T) {
	var mu sync.Mutex
	var docs []string
	var varsList []map[string]any
	srv := serveSess(t, &mu, &docs, &varsList, func(query string, _ map[string]any) string {
		return `{"data":{"updateChatSessions":{"id":"s1"}}}`
	})
	t.Cleanup(srv.Close)
	s := NewStore(gql.New(srv.URL, "k"))

	if err := s.SetSessionOpen(context.Background(), "s1", "main", 2); err != nil {
		t.Fatalf("SetSessionOpen: %v", err)
	}
	if len(docs) != 1 || !strings.Contains(docs[0], "updateChatSessions") {
		t.Fatalf("docs = %v", docs)
	}
	in, _ := varsList[0]["in"].(map[string]any)
	if in["openScope"] != "main" {
		t.Fatalf("openScope = %v, want main", in)
	}
	if n, _ := in["tabOrder"].(float64); n != 2 {
		t.Fatalf("tabOrder = %v, want 2", in)
	}
	if varsList[0]["id"] != "s1" {
		t.Fatalf("vars = %v", varsList[0])
	}

	if err := s.SetSessionOpen(context.Background(), "s1", "", 0); err != nil {
		t.Fatalf("close tab: %v", err)
	}
	if len(docs) != 2 {
		t.Fatalf("docs = %v", docs)
	}
	in, _ = varsList[1]["in"].(map[string]any)
	v, ok := in["openScope"]
	if !ok || v != "" {
		t.Fatalf("close writes openScope = %#v (present %v), want empty string", v, ok)
	}
}

func TestRenameSessionRefusesBlank(t *testing.T) {
	var mu sync.Mutex
	var docs []string
	var varsList []map[string]any
	srv := serveSess(t, &mu, &docs, &varsList, func(query string, _ map[string]any) string {
		return `{"data":{"updateChatSessions":{"id":"s1"}}}`
	})
	t.Cleanup(srv.Close)
	s := NewStore(gql.New(srv.URL, "k"))

	for _, title := range []string{"", "   ", "\n\t "} {
		if err := s.RenameSession(context.Background(), "s1", title); err == nil {
			t.Fatalf("RenameSession(%q) = nil, want error", title)
		}
	}
	if len(docs) != 0 {
		t.Fatalf("blank rename sent %d requests", len(docs))
	}
	if err := s.RenameSession(context.Background(), "s1", "New title"); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("docs = %v", docs)
	}
	in, _ := varsList[0]["in"].(map[string]any)
	if in["title"] != "New title" {
		t.Fatalf("title = %v", in)
	}
}

func sessListReply(n int) string {
	rows := make([]string, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, `{"id":"m-`+itoa(i)+`","sessionId":"s1","seq":`+itoa(i)+`}`)
	}
	return `{"data":{"chatMessages":[` + strings.Join(rows, ",") + `]}}`
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b[p:])
}

func TestDeleteSessionDeletesRowsThenSession(t *testing.T) {
	var mu sync.Mutex
	var docs []string
	var varsList []map[string]any
	srv := serveSess(t, &mu, &docs, &varsList, func(query string, _ map[string]any) string {
		switch {
		case strings.Contains(query, "chatMessages(filter"):
			return sessListReply(30)
		case strings.Contains(query, "deleteChatMessages"):
			return `{"data":{}}`
		case strings.Contains(query, "deleteChatSessions"):
			return `{"data":{}}`
		default:
			return `{"data":{}}`
		}
	})
	t.Cleanup(srv.Close)
	s := NewStore(gql.New(srv.URL, "k"))

	if err := s.DeleteSession(context.Background(), "s1"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	// First doc is the List; then two message batches, then the session.
	if len(docs) != 4 {
		t.Fatalf("docs = %d: %v", len(docs), docs)
	}
	if !strings.Contains(docs[0], "chatMessages") {
		t.Fatalf("first doc is not the list: %q", docs[0])
	}
	n0 := strings.Count(docs[1], "deleteChatMessages")
	n1 := strings.Count(docs[2], "deleteChatMessages")
	if n0 != 25 || n1 != 5 {
		t.Fatalf("batch fields = %d, %d; want 25, 5", n0, n1)
	}
	if !strings.Contains(docs[3], "deleteChatSessions") {
		t.Fatalf("last doc is not the session delete: %q", docs[3])
	}
	if len(varsList[1]) != 25 || len(varsList[2]) != 5 {
		t.Fatalf("batch vars = %d, %d; want 25, 5", len(varsList[1]), len(varsList[2]))
	}
	if varsList[3]["id"] != "s1" {
		t.Fatalf("session delete vars = %v", varsList[3])
	}

	// When the first batch fails, the session delete is not sent.
	var mu2 sync.Mutex
	var docs2 []string
	var vars2 []map[string]any
	srv2 := serveSess(t, &mu2, &docs2, &vars2, func(query string, _ map[string]any) string {
		switch {
		case strings.Contains(query, "chatMessages(filter"):
			return sessListReply(30)
		case strings.Contains(query, "deleteChatMessages"):
			return `{"errors":[{"message":"boom"}]}`
		default:
			return `{"data":{}}`
		}
	})
	t.Cleanup(srv2.Close)
	s2 := NewStore(gql.New(srv2.URL, "k"))
	if err := s2.DeleteSession(context.Background(), "s1"); err == nil {
		t.Fatal("DeleteSession with failing batch = nil, want error")
	}
	for _, d := range docs2 {
		if strings.Contains(d, "deleteChatSessions") {
			t.Fatalf("session delete sent after batch failure: %q", docs2)
		}
	}
}

func TestRespondReportsSessionOpened(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "done"
		r.Content = "hello"
	}
	tools := &fakeTools{}
	approver := &fakeApprover{}
	loop := testLoop(store, model, tools, approver)
	var mu sync.Mutex
	var ids []string
	var titles []string
	loop.SessionOpened = func(id, title string) {
		mu.Lock()
		defer mu.Unlock()
		ids = append(ids, id)
		titles = append(titles, title)
	}
	sink := &chunkSink{}
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "Hello\nworld"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(ids) != 1 || ids[0] != "sess-1" {
		t.Fatalf("ids = %v", ids)
	}
	if len(titles) != 1 || titles[0] != TitleOf("Hello\nworld") {
		t.Fatalf("titles = %v, want %q", titles, TitleOf("Hello\nworld"))
	}
	if titles[0] != "Hello" {
		t.Fatalf("title = %q, want Hello", titles[0])
	}
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "follow-up"}, (&chunkSink{}).fn); err != nil {
		t.Fatalf("second Respond: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("second Respond called SessionOpened again: %v", ids)
	}
}
