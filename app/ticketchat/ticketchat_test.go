package ticketchat

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/chattickets"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// pageErrKey collapses every rate limit to one sampling key (their
// retry-after text changes call to call), keys other errors by message,
// and maps nil to empty — so a dead thread logs once per distinct failure.
func TestPageErrKey_SamplesByKind(t *testing.T) {
	if got := pageErrKey(nil); got != "" {
		t.Errorf("nil key = %q, want empty", got)
	}
	a := gqlsource.RateLimitedError{RetryAfter: 5 * time.Second, Body: "rate limit exceeded"}
	b := gqlsource.RateLimitedError{RetryAfter: time.Second, Body: "rate limit exceeded"}
	if pageErrKey(a) != pageErrKey(b) {
		t.Errorf("rate-limit keys differ: %q vs %q", pageErrKey(a), pageErrKey(b))
	}
	if got := pageErrKey(errors.New("boom")); got != "boom" {
		t.Errorf("plain error key = %q, want the message", got)
	}
	if pageErrKey(errors.New("boom")) == pageErrKey(a) {
		t.Error("plain error and rate limit share a key")
	}
}

// fakeGQL serves the ticketComments list query, the groups query, and the
// createTicketComments mutation from canned data, recording each request.
type fakeGQL struct {
	t        *testing.T
	comments string // raw rows JSON for the ticketComments array
	details  string // raw rows JSON for the commentDetails array
	turns    string // raw rows JSON for the ticketCommentTurns array
	turnsErr bool   // answer the turns query with a GraphQL error
	requests []string
}

func (f *fakeGQL) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.Unmarshal(body, &req)
	f.requests = append(f.requests, req.Query)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.Contains(req.Query, "__type"):
		_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"body"}]}}}`)
	case strings.Contains(req.Query, "ticketCommentTurns"):
		if f.turnsErr {
			_, _ = io.WriteString(w, `{"errors":[{"message":"turns unavailable"}]}`)
			return
		}
		_, _ = io.WriteString(w, fmt.Sprintf(`{"data":{"ticketCommentTurns":[%s]}}`, f.turns))
	case strings.Contains(req.Query, "commentDetails"):
		_, _ = io.WriteString(w, fmt.Sprintf(`{"data":{"commentDetails":[%s]}}`, f.details))
	case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
		_, _ = io.WriteString(w, fmt.Sprintf(`{"data":{"ticketComments":[%s]}}`, f.comments))
	case strings.Contains(req.Query, "groups"):
		_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
	case strings.Contains(req.Query, "createTicketComments"):
		_, _ = io.WriteString(w, `{"data":{"createTicketComments":{"id":"c-9"}}}`)
	default:
		f.t.Errorf("unexpected query: %s", req.Query)
		_, _ = io.WriteString(w, `{"data":{}}`)
	}
}

const twoComments = `{"id":"c-1","body":"first comment"},{"id":"c-2","body":"second comment"},{"id":"c-3","body":"   "}`

func page(t *testing.T, s *TicketChatSource) (data.Page[inputs.ChatMessage], error) {
	t.Helper()
	var got data.Page[inputs.ChatMessage]
	var gotErr error
	called := false
	s.Page("", 0, 0, func(p data.Page[inputs.ChatMessage], err error) {
		got, gotErr, called = p, err, true
	})
	// The inner fetch runs on a background goroutine and queues for Poll,
	// so drain until the callback lands or the wait runs out.
	testwait.UntilDo(t, 5*time.Second, "Page done callback after Poll", s.Poll, func() bool {
		return called
	})
	return got, gotErr
}

func TestPageServesHeaderPlusComments(t *testing.T) {
	gql := &fakeGQL{t: t, comments: twoComments}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()

	s := New(Config{Endpoint: srv.URL, TicketID: "t-1", Title: "Fix the crash", Description: "It crashes on save."})
	defer s.Close()
	s.Activate()

	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 3 {
		t.Fatalf("page items = %+v, want header + 2 comments (empty body skipped)", p.Items)
	}
	head := p.Items[0]
	if head.ID != "ticket:t-1" || head.Role != inputs.ChatRoleAssistant {
		t.Errorf("header = %+v, want ticket:t-1 assistant", head)
	}
	if !strings.Contains(head.Text, "Fix the crash") || !strings.Contains(head.Text, "It crashes on save.") {
		t.Errorf("header text = %q, want title + description", head.Text)
	}
	if p.Items[1].ID != "c-1" || p.Items[1].Role != inputs.ChatRoleUser || p.Items[1].Text != "first comment" {
		t.Errorf("comment 1 = %+v", p.Items[1])
	}
	if p.Items[2].ID != "c-2" || p.Items[2].Text != "second comment" {
		t.Errorf("comment 2 = %+v", p.Items[2])
	}
}

func TestSetTicketRetargetsAndRepages(t *testing.T) {
	gql := &fakeGQL{t: t, comments: twoComments}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()

	s := New(Config{Endpoint: srv.URL, TicketID: "t-1", Title: "old"})
	defer s.Close()
	s.Activate()

	var reloads int
	unsub := s.Changes().Subscribe(func(c data.Change[inputs.ChatMessage]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()

	s.SetTicket("t-2", "new", "")
	testwait.UntilDo(t, time.Second, "SetTicket to publish a reload", s.Poll, func() bool {
		return reloads > 0
	})
	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if p.Items[0].ID != "ticket:t-2" || !strings.Contains(p.Items[0].Text, "new") {
		t.Errorf("header after SetTicket = %+v, want ticket:t-2/new", p.Items[0])
	}
	// The re-filter must reach the server query, nested under _eq: the
	// engine types ticketId as UUIDFilter, and a flat scalar fails
	// validation instead of matching.
	found := false
	nested := false
	for _, q := range gql.requests {
		if strings.Contains(q, "t-2") {
			found = true
		}
		if strings.Contains(q, "ticketId") && strings.Contains(q, "_eq") {
			nested = true
		}
	}
	if !found {
		t.Errorf("no request carried the new ticket filter: %v", gql.requests)
	}
	if !nested {
		t.Errorf("no request nested the ticket filter under _eq: %v", gql.requests)
	}
}

func TestSetTicketSameIDRefreshesHeader(t *testing.T) {
	gql := &fakeGQL{t: t, comments: twoComments}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()

	s := New(Config{Endpoint: srv.URL, TicketID: "t-1", Title: "old"})
	defer s.Close()
	s.Activate()

	var reloads int
	unsub := s.Changes().Subscribe(func(c data.Change[inputs.ChatMessage]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()

	s.SetTicket("t-1", "edited", "")
	if reloads != 1 {
		t.Fatalf("header-only SetTicket published %d reloads, want 1", reloads)
	}
}

func TestPostSendsMutation(t *testing.T) {
	exec := &stubExec{groupsID: "g-1"}
	s := New(Config{Endpoint: "http://unused/query", GroupID: "g-9", TicketID: "t-1"})
	defer s.Close()

	if err := s.Post(context.Background(), exec, "looks good"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(exec.doc, "createTicketComments") {
		t.Errorf("mutation = %q, want createTicketComments", exec.doc)
	}
	in, _ := exec.vars["in"].(map[string]any)
	if in["groupId"] != "g-9" || in["ticketId"] != "t-1" || in["body"] != "looks good" {
		t.Errorf("mutation input = %v", exec.vars["in"])
	}
	if in["authorId"] != "u-human" {
		t.Errorf("mutation authorId = %v, want the signed-in viewer", in["authorId"])
	}
	if err := s.Post(context.Background(), exec, "   "); err == nil {
		t.Error("blank post should fail, not file an empty comment")
	}
}

func TestPostResolvesGroupWhenUnconfigured(t *testing.T) {
	exec := &stubExec{groupsID: "g-7"}
	s := New(Config{Endpoint: "http://unused/query", TicketID: "t-1"})
	defer s.Close()

	if err := s.Post(context.Background(), exec, "hi"); err != nil {
		t.Fatal(err)
	}
	in, _ := exec.vars["in"].(map[string]any)
	if in["groupId"] != "g-7" {
		t.Errorf("mutation input = %v, want resolved group g-7", exec.vars["in"])
	}
}

// Refresh re-pages the thread without waiting on the subscription: one
// ChangeReload lands via Poll after the call.
func TestRefreshRepagesThread(t *testing.T) {
	gql := &fakeGQL{t: t, comments: twoComments}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()
	s := New(Config{Endpoint: srv.URL, TicketID: "t-1"})
	defer s.Close()
	s.Activate()

	var reloads int
	unsub := s.Changes().Subscribe(func(c data.Change[inputs.ChatMessage]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	s.Poll()
	base := reloads
	s.Refresh()
	testwait.UntilDo(t, time.Second, "Refresh to publish a reload", s.Poll, func() bool {
		return reloads > base
	})
	if reloads != base+1 {
		t.Errorf("reloads = %d after Refresh, want %d", reloads, base+1)
	}
}

// stubExec records the last document/vars and answers the groups query.
type stubExec struct {
	doc      string
	vars     map[string]any
	groupsID string
}

func (s *stubExec) Execute(_ context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	if strings.Contains(document, "groups") {
		return json.RawMessage(fmt.Sprintf(`{"groups":[{"id":%q}]}`, s.groupsID)), nil
	}
	if strings.Contains(document, "viewer") {
		return json.RawMessage(`{"viewer":{"id":"u-human"}}`), nil
	}
	s.doc, s.vars = document, vars
	return json.RawMessage(`{"createTicketComments":{"id":"c-9"}}`), nil
}

// fakeCaller substitutes for *gql.Client in ExplainViaMCI tests,
// answering one canned summary and recording the handler and body.
type fakeCaller struct {
	handler string
	body    map[string]any
	summary string
	err     error
}

func (f *fakeCaller) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	f.handler = handler
	raw, _ := json.Marshal(body)
	_ = json.Unmarshal(raw, &f.body)
	if f.err != nil {
		return nil, f.err
	}
	out, _ := json.Marshal(map[string]any{"summary": f.summary, "model": "test-model"})
	return out, nil
}

// TestExplainViaMCISummarizesThread pins the routed explain path: only
// user messages cross under the mci.explain route, and the summary comes
// back.
func TestExplainViaMCISummarizesThread(t *testing.T) {
	caller := &fakeCaller{summary: "It crashes on save; two comments agree."}
	got, err := ExplainViaMCI(context.Background(), caller,
		"Fix the crash", "It crashes on save.",
		[]inputs.ChatMessage{
			{ID: "h", Role: inputs.ChatRoleAssistant, Text: "header noise"},
			{ID: "c-1", Role: inputs.ChatRoleUser, Text: "repro on save"},
			{ID: "c-2", Role: inputs.ChatRoleUser, Text: "  "},
		})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "crashes on save") {
		t.Errorf("summary = %q", got)
	}
	if caller.handler != "mci.explain" {
		t.Errorf("handler = %q, want mci.explain", caller.handler)
	}
	if caller.body["title"] != "Fix the crash" || caller.body["description"] != "It crashes on save." {
		t.Errorf("body carried %v, want the ticket context", caller.body)
	}
	comments, _ := caller.body["comments"].([]any)
	if len(comments) != 1 {
		t.Errorf("comments = %v, want only the non-empty user message", caller.body["comments"])
	}
}

// TestExplainViaMCIFailsClosed: a caller error or a blank summary
// surfaces instead of an empty answer.
func TestExplainViaMCIFailsClosed(t *testing.T) {
	caller := &fakeCaller{err: errors.New("mci down")}
	if _, err := ExplainViaMCI(context.Background(), caller, "T", "D", nil); err == nil {
		t.Error("a caller failure must surface, not an empty summary")
	}
	blank := &fakeCaller{summary: "   "}
	if _, err := ExplainViaMCI(context.Background(), blank, "T", "D", nil); err == nil {
		t.Error("a blank summary must surface, not an empty answer")
	}
}

func TestEmptyTicketNeverSendsEmptyUUIDFilter(t *testing.T) {
	gql := &fakeGQL{t: t, comments: twoComments}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()

	s := New(Config{Endpoint: srv.URL, TicketID: "", Title: "No ticket"})
	defer s.Close()
	s.Activate()

	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || !strings.Contains(p.Items[0].Text, "No ticket") {
		t.Fatalf("page items = %+v, want header only while suspended", p.Items)
	}
	for _, q := range gql.requests {
		if strings.Contains(q, `ticketId: ""`) {
			t.Errorf("query sent empty UUID filter: %q", q)
		}
	}
}

func TestSetTicketEmptySuspends(t *testing.T) {
	gql := &fakeGQL{t: t, comments: twoComments}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()

	s := New(Config{Endpoint: srv.URL, TicketID: "t-1", Title: "old"})
	defer s.Close()
	s.Activate()

	if _, err := page(t, s); err != nil {
		t.Fatal(err)
	}
	nBefore := len(gql.requests)
	s.SetTicket("", "none", "")
	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || !strings.Contains(p.Items[0].Text, "none") {
		t.Fatalf("page items = %+v, want header only after clearing ticket", p.Items)
	}
	for _, q := range gql.requests[nBefore:] {
		if strings.Contains(q, `ticketId: ""`) {
			t.Errorf("query sent empty UUID filter after clear: %q", q)
		}
	}
}

func TestPostWithoutTicketFails(t *testing.T) {
	exec := &stubExec{groupsID: "g-1"}
	s := New(Config{Endpoint: "http://unused/query", TicketID: ""})
	defer s.Close()
	if err := s.Post(context.Background(), exec, "hi"); err == nil {
		t.Error("post with no ticket should fail, not file with ticketId \"\"")
	}
}

func TestRoleMappingCoversAllRoles(t *testing.T) {
	for _, tc := range []struct {
		role string
		want inputs.ChatRole
	}{
		{"user", inputs.ChatRoleUser},
		{"assistant", inputs.ChatRoleAssistant},
		{"thinking", inputs.ChatRoleThinking},
		{"tool", inputs.ChatRoleTool},
		{"approval", inputs.ChatRoleApproval},
		{"system", inputs.ChatRoleSystem},
		{"USER", inputs.ChatRoleUser},
		{"ASSISTANT", inputs.ChatRoleAssistant},
		{"bogus", inputs.ChatRoleUser},
	} {
		m := messageFromRecord("c-1", "body", map[string]any{}, &commentDetails{Role: tc.role})
		if m.Role != tc.want {
			t.Errorf("role %q = %v, want %v", tc.role, m.Role, tc.want)
		}
	}
	// No details row keeps the historic user rule.
	m := messageFromRecord("c-1", "plain discussion", map[string]any{}, nil)
	if m.Role != inputs.ChatRoleUser || m.Text != "plain discussion" || m.Meta != nil {
		t.Errorf("no-details = %+v, want plain user row with body", m)
	}
}

func TestToolRowDetailAndMeta(t *testing.T) {
	m := messageFromRecord("c-t", "running go_test", map[string]any{}, &commentDetails{
		Role: "TOOL", Tool: "go_test", ToolArgs: `{"pkg":"."}`, ToolStatus: "RUNNING",
	})
	if m.Role != inputs.ChatRoleTool {
		t.Fatalf("role = %v, want tool", m.Role)
	}
	if m.Text != "go_test" {
		t.Errorf("text = %q, want tool name", m.Text)
	}
	if m.Detail != `{"pkg":"."}` {
		t.Errorf("detail = %q, want args while running", m.Detail)
	}
	if m.Meta["status"] != "running" {
		t.Errorf("meta = %v, want status", m.Meta)
	}
	done := messageFromRecord("c-t", "ok", map[string]any{}, &commentDetails{
		Role: "tool", Tool: "go_test", ToolOutput: "PASS", ToolStatus: "ok",
	})
	if done.Detail != "PASS" || done.Meta["status"] != "done" {
		t.Errorf("done = %+v, want output + status", done)
	}
}

func TestApprovalRowDecisionFromResolution(t *testing.T) {
	d := &commentDetails{Role: "approval", ProposalID: "p-1", ProposalName: "rm", ProposalDetail: "rm -rf /tmp/x"}
	pending := messageFromRecord("c-a", "Approve rm?", map[string]any{}, d)
	if pending.Role != inputs.ChatRoleApproval {
		t.Fatalf("role = %v, want approval", pending.Role)
	}
	if pending.Meta["decision"] != "" {
		t.Errorf("pending decision = %q, want empty (buttons stay up)", pending.Meta["decision"])
	}
	if pending.Meta["proposalId"] != "p-1" {
		t.Errorf("meta = %v, want proposalId", pending.Meta)
	}
	if pending.Detail != "rm -rf /tmp/x" {
		t.Errorf("detail = %q, want proposal detail", pending.Detail)
	}
	for resolution, want := range map[string]string{"ACCEPTED": "allow", "rejected": "deny"} {
		m := messageFromRecord("c-a", "Approve rm?", map[string]any{"resolution": resolution}, d)
		if m.Meta["decision"] != want {
			t.Errorf("resolution %q: meta = %v, want decision %q", resolution, m.Meta, want)
		}
	}
}

func TestHostActionRidesInMeta(t *testing.T) {
	m := messageFromRecord("c-h", "opening", map[string]any{}, &commentDetails{
		Role: "assistant", Action: "open_new_page", Brief: "a kanban board",
	})
	if m.Meta["action"] != "open_new_page" || m.Meta["brief"] != "a kanban board" {
		t.Errorf("meta = %v, want action + brief", m.Meta)
	}
}

// The thread source joins the comments with their commentDetails rows (one
// further query) and the verdict from resolution; a comment without a details
// row renders as a plain user row.
func TestPageJoinsCommentDetailsAndResolution(t *testing.T) {
	gql := &fakeGQL{
		t: t,
		comments: `{"id":"c-1","body":"hello"},
{"id":"c-2","body":"thinking out loud"},
{"id":"c-3","body":"go_test"},
{"id":"c-4","body":"Approve rm?","resolution":"accepted"},
{"id":"c-5","body":"Filed it."}`,
		details: `{"commentId":"c-2","role":"assistant"},
{"commentId":"c-3","role":"tool","tool":"go_test","toolOutput":"PASS","toolStatus":"ok"},
{"commentId":"c-4","role":"approval","proposalId":"p-1","proposalName":"rm","proposalDetail":"rm -rf x"},
{"commentId":"c-5","role":"system","action":"open_new_page","brief":"b","filed":"a b"}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()
	s := New(Config{Endpoint: srv.URL, TicketID: "t-1"})
	defer s.Close()
	s.Activate()

	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 5 {
		t.Fatalf("items = %+v, want 5 comments", p.Items)
	}
	if m := p.Items[0]; m.Role != inputs.ChatRoleUser || m.Text != "hello" || m.Meta != nil {
		t.Errorf("no-details comment = %+v, want plain user row", m)
	}
	if m := p.Items[1]; m.Role != inputs.ChatRoleAssistant {
		t.Errorf("assistant = %+v", m)
	}
	if m := p.Items[2]; m.Role != inputs.ChatRoleTool || m.Text != "go_test" || m.Detail != "PASS" || m.Meta["status"] != "done" {
		t.Errorf("tool = %+v", m)
	}
	if m := p.Items[3]; m.Role != inputs.ChatRoleApproval || m.Meta["decision"] != "allow" || m.Meta["proposalId"] != "p-1" || m.Detail != "rm -rf x" {
		t.Errorf("approval = %+v", m)
	}
	m := p.Items[4]
	if m.Role != inputs.ChatRoleSystem || m.Meta["action"] != "open_new_page" || m.Meta["brief"] != "b" {
		t.Errorf("system = %+v", m)
	}
	if got := chattickets.FiledIDs(m.Meta); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("FiledIDs = %v, want [a b]", got)
	}
}

func TestThrottleCoalescesBursts(t *testing.T) {
	now := time.Now()
	allow, next := allowRelayAt(now, time.Time{})
	if !allow {
		t.Fatal("first relay must pass")
	}
	if allow, _ := allowRelayAt(now, next); allow {
		t.Error("immediate second relay must drop (250ms throttle)")
	}
	if allow, _ := allowRelayAt(now.Add(300*time.Millisecond), next); !allow {
		t.Error("relay after 300ms must pass (server cadence is 400ms)")
	}

	// Integration: two rapid inner relays publish once.
	s := New(Config{Endpoint: "http://unused/query", TicketID: "t-1"})
	defer s.Close()
	var reloads int
	unsub := s.Changes().Subscribe(func(c data.Change[inputs.ChatMessage]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	s.relayReload()
	s.relayReload()
	if reloads != 1 {
		t.Errorf("rapid relays published %d, want 1", reloads)
	}
}

// The details' filed ids ride into Meta so the Assistant can card the tickets
// a comment filed; a comment that filed nothing carries no key.
func TestMessageFromRecordCarriesFiledIDs(t *testing.T) {
	m := messageFromRecord("c-f", "Filed Task a", map[string]any{}, &commentDetails{Role: "system", Filed: "a b"})
	if got := chattickets.FiledIDs(m.Meta); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("FiledIDs = %v, want [a b]", got)
	}
	plain := messageFromRecord("c-p", "hi", map[string]any{}, &commentDetails{Role: "user"})
	if _, ok := plain.Meta[chattickets.MetaFiled]; ok {
		t.Errorf("plain message Meta = %v, want no filed key", plain.Meta)
	}
}

// A streaming turn row is the comment's live text: the draftBody is served
// even while the comment's body is empty, and the body takes over once the
// turn is done. A comment with neither stays skipped.
func TestPageStreamsDraftBodyFromTurnRow(t *testing.T) {
	live := &fakeGQL{
		t:        t,
		comments: `{"id":"c-1","body":""}`,
		turns:    `{"commentId":"c-1","role":"assistant","status":"streaming","draftBody":"thinking..."}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(live.handler))
	defer srv.Close()
	s := New(Config{Endpoint: srv.URL, TicketID: "t-1"})
	defer s.Close()
	s.Activate()
	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].ID != "c-1" || p.Items[0].Text != "thinking..." {
		t.Fatalf("items = %+v, want only c-1 with its live draft", p.Items)
	}

	for _, tc := range []struct {
		name     string
		comments string
		turns    string
		want     string
	}{
		{"done serves the body", `{"id":"c-1","body":"the answer"}`, `{"commentId":"c-1","role":"assistant","status":"done"}`, "the answer"},
		{"empty body and no live text stays skipped", `{"id":"c-1","body":""}`, `{"commentId":"c-1","role":"assistant","status":"done"}`, ""},
	} {
		gql := &fakeGQL{t: t, comments: tc.comments, turns: tc.turns}
		srv := httptest.NewServer(http.HandlerFunc(gql.handler))
		s := New(Config{Endpoint: srv.URL, TicketID: "t-1"})
		s.Activate()
		p, err := page(t, s)
		s.Close()
		srv.Close()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.want == "" {
			if len(p.Items) != 0 {
				t.Errorf("%s: items = %+v, want none", tc.name, p.Items)
			}
			continue
		}
		if len(p.Items) != 1 || p.Items[0].Text != tc.want {
			t.Errorf("%s: items = %+v, want %q", tc.name, p.Items, tc.want)
		}
	}
}

// The thread joins both side tables: a comment's role, tool and approval
// facts come from its turn row, while action, brief and filed stay on the
// details row.
func TestPageJoinsCommentTurns(t *testing.T) {
	gql := &fakeGQL{
		t:        t,
		comments: `{"id":"c-1","body":"go_test"}`,
		details:  `{"commentId":"c-1","role":"user","tool":"old","toolOutput":"old out","toolStatus":"error","action":"open_new_page","brief":"b"}`,
		turns:    `{"commentId":"c-1","role":"tool","toolName":"go_test","toolOutput":"PASS","toolOutcome":"ok"}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()
	s := New(Config{Endpoint: srv.URL, TicketID: "t-1"})
	defer s.Close()
	s.Activate()
	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 {
		t.Fatalf("items = %+v, want one comment", p.Items)
	}
	m := p.Items[0]
	if m.Role != inputs.ChatRoleTool || m.Text != "go_test" || m.Detail != "PASS" || m.Meta["status"] != "done" || m.Meta["tool"] != "go_test" {
		t.Errorf("message = %+v, want the turn's role, tool, output and status", m)
	}
	if m.Meta["action"] != "open_new_page" || m.Meta["brief"] != "b" {
		t.Errorf("meta = %v, want action and brief from the details row", m.Meta)
	}
}

func TestTurnFactsOverrideDetails(t *testing.T) {
	d := &commentDetails{
		Role: "user", Tool: "details_tool", ToolArgs: "details args", ToolOutput: "details out", ToolStatus: "error",
		ProposalID: "dp-1", ProposalName: "details rm", ProposalDetail: "details detail",
		Action: "open_new_page", Brief: "a brief", Filed: "a b",
	}
	m := messageFromRows("c-1", "run it", map[string]any{}, d, &commentTurn{
		Role: "tool", ToolName: "go_test", ToolArgs: json.RawMessage(`{"pkg":"."}`), ToolOutput: "PASS", ToolOutcome: "ok",
	})
	if m.Role != inputs.ChatRoleTool || m.Text != "go_test" || m.Detail != "PASS" || m.Meta["status"] != "done" || m.Meta["tool"] != "go_test" {
		t.Errorf("turn tool row = %+v, want the turn's role, tool, output and status", m)
	}
	if m.Meta["action"] != "open_new_page" || m.Meta["brief"] != "a brief" {
		t.Errorf("meta = %v, want action and brief from the details row", m.Meta)
	}
	if got := chattickets.FiledIDs(m.Meta); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("FiledIDs = %v, want [a b] from the details row", got)
	}
	a := messageFromRows("c-2", "Approve rm?", map[string]any{"resolution": "accepted"}, d, &commentTurn{
		Role: "approval", ProposalID: "tp-1", ProposalName: "turn rm", ProposalDetail: "turn detail",
	})
	if a.Role != inputs.ChatRoleApproval || a.Meta["proposalId"] != "tp-1" || a.Meta["proposal"] != "turn rm" || a.Detail != "turn detail" || a.Meta["decision"] != "allow" {
		t.Errorf("turn approval row = %+v, want the turn's proposal facts", a)
	}
}

// A turn's toolOutcome maps onto the widget's status words: a declined call
// reads done (as the built-in chat loop shows it), error stays error.
func TestToolOutcomeStatusWords(t *testing.T) {
	for outcome, want := range map[string]string{
		"running": "running", "ok": "done", "error": "error", "declined": "done",
	} {
		m := messageFromRows("c-t", "call", nil, nil, &commentTurn{Role: "tool", ToolName: "x", ToolOutcome: outcome})
		if got := m.Meta["status"]; got != want {
			t.Errorf("outcome %q: status = %q, want %q", outcome, got, want)
		}
	}
}

// A turn row's toolArgs is JSON: a JSON string is the call text itself,
// anything else renders as compact JSON.
func TestTurnToolArgsRendering(t *testing.T) {
	m := messageFromRows("c-t", "", nil, nil, &commentTurn{Role: "tool", ToolName: "bash", ToolArgs: json.RawMessage(`"go test ./..."`), ToolOutcome: "running"})
	if m.Detail != "go test ./..." {
		t.Errorf("string args = %q, want the string", m.Detail)
	}
	m = messageFromRows("c-t", "", nil, nil, &commentTurn{Role: "tool", ToolName: "bash", ToolArgs: json.RawMessage(`{ "cmd" : "ls" }`), ToolOutcome: "running"})
	if m.Detail != `{"cmd":"ls"}` {
		t.Errorf("object args = %q, want compact JSON", m.Detail)
	}
}

// An event on the ticket's turn rows relays one ChangeReload, coalesced by
// the existing throttle.
func TestTurnRowEventRelaysReload(t *testing.T) {
	s := New(Config{Endpoint: "http://unused/query", TicketID: "t-1"})
	defer s.Close()
	s.Activate()
	var reloads int
	unsub := s.Changes().Subscribe(func(c data.Change[inputs.ChatMessage]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	s.Poll() // drain the activation reloads; the throttle coalesces them
	base := reloads
	time.Sleep(reloadThrottle + 10*time.Millisecond)
	s.turns.Reload()
	s.Poll()
	if reloads != base+1 {
		t.Fatalf("reloads = %d after a turn row event, want %d", reloads, base+1)
	}
	s.turns.Reload()
	s.Poll()
	if reloads != base+1 {
		t.Errorf("reloads = %d after a burst, want the throttle to coalesce", reloads)
	}
}

// Either side table failing to load is an enhancement loss: the thread still
// lists from the comment rows.
func TestPageListsThreadWhenTurnsFail(t *testing.T) {
	gql := &fakeGQL{
		t:        t,
		comments: `{"id":"c-1","body":"hello"}`,
		details:  `{"commentId":"c-1","role":"assistant"}`,
		turnsErr: true,
	}
	srv := httptest.NewServer(http.HandlerFunc(gql.handler))
	defer srv.Close()
	s := New(Config{Endpoint: srv.URL, TicketID: "t-1"})
	defer s.Close()
	s.Activate()
	p, err := page(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].ID != "c-1" || p.Items[0].Role != inputs.ChatRoleAssistant || p.Items[0].Text != "hello" {
		t.Fatalf("items = %+v, want the thread from the comment and details rows", p.Items)
	}
}
