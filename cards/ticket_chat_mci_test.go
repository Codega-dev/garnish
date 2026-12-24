package cards

import (
	"context"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/inputs"
)

type fakeMciExec struct {
	body string
}

func (f fakeMciExec) Execute(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	return json.RawMessage(f.body), nil
}

// The panel is transcript-only: no status line, no connection form — just
// the hosted chat. Binding is API-only.
func TestTicketChatPanel_NeverShowsConnectionForm(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp-noform")
	defer p.Close()
	kids := p.Base().Children()
	if len(kids) != 1 {
		t.Fatalf("panel has %d children, want exactly the transcript chat", len(kids))
	}
	if _, ok := kids[0].(*inputs.Chat); !ok {
		t.Fatalf("panel child is %T, want *inputs.Chat", kids[0])
	}
	if got := p.Chat().Placeholder(); !strings.Contains(got, "Ask") {
		t.Errorf("placeholder = %q, want a neutral prompt with no ticket ask", got)
	}
}

// A failed panel reports in the transcript and stays formless: the host
// rebinds with SetRecordID (or the user sends, opening a session) to retry.
func TestTicketChatPanel_FailStaysFormless(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp-failformless")
	defer p.Close()
	p.fail("boom")
	found := false
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "boom") {
			found = true
		}
	}
	if !found {
		t.Errorf("transcript = %+v, want the failure as a system line", p.Chat().Messages())
	}
	for _, kid := range p.Base().Children() {
		switch kid.(type) {
		case *inputs.TextInput, *inputs.Button, *inputs.Accordion:
			t.Errorf("failed panel exposes a form child %T", kid)
		}
	}
}

// mciTestServer serves a ticket thread, presence, and the mci.chat plugin
// route: questions come back as mci answer comments, like the live stack.
type mciTestServer struct {
	t         *testing.T
	mu        sync.Mutex
	comments  []string
	chatCalls int
	chatFail  bool
	presence  string
}

func (s *mciTestServer) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/plugin/") {
			s.mu.Lock()
			s.chatCalls++
			fail := s.chatFail
			s.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if fail {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = io.WriteString(w, `{"error":"dead"}`)
				return
			}
			s.mu.Lock()
			s.comments = append(s.comments, `{"id":"c-mci","body":"the model says hi"}`)
			s.mu.Unlock()
			_, _ = io.WriteString(w, `{"answer":"the model says hi","model":"test-model"}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"title"}]}}}`)
		case strings.Contains(req.Query, "plugins"):
			s.mu.Lock()
			presence := s.presence
			s.mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"plugins":[`+presence+`]}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			s.mu.Lock()
			rows := strings.Join(s.comments, ",")
			s.mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[`+rows+`]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "viewer"):
			_, _ = io.WriteString(w, `{"data":{"viewer":{"id":"u-1"}}}`)
		case strings.Contains(req.Query, "createTicketComments"):
			s.mu.Lock()
			s.comments = append(s.comments, `{"id":"c-user","body":"placeholder"}`)
			s.mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"createTicketComments":{"id":"c-user"}}}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			s.t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}
}

const mciReadyPresence = `{"connected":true,"status":"ready","lastSeenAt":"2026-09-12T09:16:35Z"}`

func waitThread(t *testing.T, p *TicketChatPanel, want int) []string {
	t.Helper()
	var texts []string
	testwait.UntilDo(t, 5*time.Second, "the thread to load", p.Update, func() bool {
		texts = nil
		for _, m := range p.Chat().Messages() {
			texts = append(texts, m.Text)
		}
		return len(texts) >= want
	})
	return texts
}

// A question posted with mci present comes back answered: the thinking
// line swaps for mci's answer comment, exactly one chat call.
func TestTicketChatPanel_QuestionAnsweredByMCI(t *testing.T) {
	withTheme(t)
	fake := &mciTestServer{t: t,
		comments: []string{`{"id":"c-1","body":"first"}`},
		presence: mciReadyPresence,
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	p := NewTicketChatPanel("tcp-ask")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetRecordID("t-1")
	waitThread(t, p, 2)

	p.send(gql.New(srv.URL, ""), "why is this slow?")
	p.Update()
	if !p.Chat().Busy() {
		t.Error("chat is not busy while mci answers - no progress wheel can show")
	}
	answered := false
	var texts []string
	testwait.UntilDo(t, 5*time.Second, "the mci answer to arrive", p.Update, func() bool {
		texts = nil
		for _, m := range p.Chat().Messages() {
			texts = append(texts, m.Text)
			if strings.Contains(m.Text, "the model says hi") {
				answered = true
				return true
			}
		}
		return false
	})
	if !answered {
		t.Fatalf("thread has no mci answer: %v", texts)
	}
	if p.Chat().Busy() {
		t.Error("chat still busy after the answer landed")
	}
	for _, m := range texts {
		if strings.Contains(m, "thinking") {
			t.Errorf("thinking line survived the answer: %v", texts)
		}
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.chatCalls != 1 {
		t.Errorf("mci.chat called %d times, want exactly 1", fake.chatCalls)
	}
}

// Discussion posts as a plain comment with no model involved.
func TestTicketChatPanel_DiscussionSkipsMCI(t *testing.T) {
	withTheme(t)
	fake := &mciTestServer{t: t,
		comments: []string{`{"id":"c-1","body":"first"}`},
		presence: mciReadyPresence,
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	p := NewTicketChatPanel("tcp-discuss")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	waitThread(t, p, 2)

	p.send(gql.New(srv.URL, ""), "looks good")
	// The send's last step clears busy once the post is done and mci was
	// (or was not) asked: wait on that, then assert nothing asked it.
	waitPanel(t, func() bool {
		p.Update()
		return !p.Chat().Busy()
	})
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.chatCalls != 0 {
		t.Errorf("mci.chat called %d times for discussion, want 0", fake.chatCalls)
	}
}

// A failed answer rewrites the thinking line instead of stranding it.
func TestTicketChatPanel_MCIAnswerFailureSurfaces(t *testing.T) {
	withTheme(t)
	fake := &mciTestServer{t: t,
		comments: []string{`{"id":"c-1","body":"first"}`},
		presence: mciReadyPresence,
		chatFail: true,
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	p := NewTicketChatPanel("tcp-askfail")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	waitThread(t, p, 2)

	p.send(gql.New(srv.URL, ""), "why?")
	found := false
	testwait.UntilDo(t, 5*time.Second, "the failed answer to surface", p.Update, func() bool {
		for _, m := range p.Chat().Messages() {
			if strings.Contains(m.Text, "couldn't answer") {
				found = true
				return true
			}
		}
		return false
	})
	if !found {
		t.Fatal("failed answer produced no visible error")
	}
}

// With mci offline the question posts plainly: no call, no thinking line.
func TestTicketChatPanel_QuestionWithoutMCIStaysPlain(t *testing.T) {
	withTheme(t)
	fake := &mciTestServer{t: t,
		comments: []string{`{"id":"c-1","body":"first"}`},
		presence: `{"connected":false,"status":"ready","lastSeenAt":"2020-01-01T00:00:00Z"}`,
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	p := NewTicketChatPanel("tcp-noMCI")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	waitThread(t, p, 2)

	p.send(gql.New(srv.URL, ""), "why is this slow?")
	// The send's last step clears busy once the post is done and mci was
	// (or was not) asked: wait on that, then assert nothing asked it.
	waitPanel(t, func() bool {
		p.Update()
		return !p.Chat().Busy()
	})
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.chatCalls != 0 {
		t.Errorf("mci.chat called %d times while offline, want 0", fake.chatCalls)
	}
	for _, m := range p.Chat().Messages() {
		if strings.Contains(m.Text, "thinking") {
			t.Errorf("thinking line with mci offline: %+v", p.Chat().Messages())
		}
	}
}

// A failed post is a transcript system line, never a teardown: the thread
// stays bound and a managed panel keeps its Connection section hidden.
func TestTicketChatPanel_SendFailureKeepsThread(t *testing.T) {
	withTheme(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"title"},{"name":"description"}]}}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[{"id":"c-1","body":"first"}]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash","description":"On save"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "viewer"):
			_, _ = io.WriteString(w, `{"data":{"viewer":{"id":"u-1"}}}`)
		case strings.Contains(req.Query, "createTicketComments"):
			_, _ = io.WriteString(w, `{"data":null,"errors":[{"message":"In field \"authorId\": Expected \"UUID\", found null."}]}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	defer srv.Close()

	p := NewTicketChatPanel("tcp-sendfail")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetRecordID("t-1")
	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})

	p.send(gql.New(srv.URL, ""), "hello")
	marked := false
	testwait.UntilDo(t, 5*time.Second, "the failed post to be marked", p.Update, func() bool {
		for _, m := range p.Chat().Messages() {
			if strings.Contains(m.Text, "hello") && strings.Contains(m.Text, "not sent") {
				marked = true
				return true
			}
			// A background re-page can sweep the optimistic echo before
			// the failure lands; send() then surfaces the same failure
			// as a system line instead of an in-place mark.
			if strings.Contains(m.Text, "Post failed") {
				marked = true
				return true
			}
		}
		return false
	})
	if !marked {
		t.Fatal("failed post neither kept nor marked the echo")
	}
	msgs := p.Chat().Messages()
	if msgs[0].ID != "ticket:t-1" {
		t.Errorf("header = %+v, want the bound thread to survive the failed post", msgs[0])
	}
	found := false
	for _, m := range msgs {
		if m.ID == "c-1" {
			found = true
		}
	}
	if !found {
		t.Errorf("thread lost its comment after the failed post: %+v", msgs)
	}
	if p.src == nil || p.TicketID() != "t-1" {
		t.Error("failed post unbound the thread - the connection was fine, only the write failed")
	}
	for _, kid := range p.Base().Children() {
		switch kid.(type) {
		case *inputs.TextInput, *inputs.Button, *inputs.Accordion:
			t.Errorf("failed post revealed a form child %T", kid)
		}
	}
}

// A torn-down binding revives on the next send instead of swallowing it:
// the panel still holds the endpoint and ticket, so Connect rebuilds the
// session and the post goes through exactly once.
func TestTicketChatPanel_SendRevivesTornDownBinding(t *testing.T) {
	withTheme(t)
	var mu sync.Mutex
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"title"},{"name":"description"}]}}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[{"id":"c-1","body":"first"}]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash","description":"On save"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "viewer"):
			_, _ = io.WriteString(w, `{"data":{"viewer":{"id":"u-1"}}}`)
		case strings.Contains(req.Query, "createTicketComments"):
			mu.Lock()
			posts++
			mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"createTicketComments":{"id":"c-9"}}}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	defer srv.Close()

	p := NewTicketChatPanel("tcp-revive")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetRecordID("t-1")
	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})

	p.Close()
	if p.src != nil {
		t.Fatal("pre: Close should unbind the source")
	}
	if p.stopUnsub != nil || p.approveUnsub != nil {
		t.Error("pre: Close left session subscriptions live - repoints would act twice")
	}

	p.send(gql.New(srv.URL, ""), "back again")
	rebound := false
	testwait.UntilDo(t, 5*time.Second, "the revived send to re-page the thread", p.Update, func() bool {
		rebound = len(p.Chat().Messages()) >= 2
		return rebound
	})
	if !rebound {
		t.Fatal("revived send never re-paged the thread")
	}
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "Post failed") {
			t.Fatalf("revived send reported failure: %q", m.Text)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if posts != 1 {
		t.Errorf("revived send posted %d comments, want exactly 1", posts)
	}
}

// The echo appears synchronously on send - before the server answers - and
// the post's re-page swaps it for the server row with no duplicate.
func TestTicketChatPanel_SendEchoesInstantlyAndReconciles(t *testing.T) {
	withTheme(t)
	release := make(chan struct{})
	var mu sync.Mutex
	comments := []string{`{"id":"c-1","body":"first"}`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"title"}]}}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			mu.Lock()
			rows := strings.Join(comments, ",")
			mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[`+rows+`]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "viewer"):
			_, _ = io.WriteString(w, `{"data":{"viewer":{"id":"u-1"}}}`)
		case strings.Contains(req.Query, "createTicketComments"):
			<-release
			mu.Lock()
			comments = append(comments, `{"id":"c-2","body":"echo me"}`)
			mu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"createTicketComments":{"id":"c-2"}}}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	defer srv.Close()

	p := NewTicketChatPanel("tcp-echo")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})
	testwait.StaysDo(t, 20*time.Millisecond, "the initial thread to settle", p.Update, func() bool {
		return len(p.Chat().Messages()) >= 2
	})

	p.send(gql.New(srv.URL, ""), "echo me")
	p.Update()
	if !p.Chat().Busy() {
		t.Error("chat is not busy mid-post")
	}
	msgs := p.Chat().Messages()
	if n := len(msgs); n == 0 {
		t.Fatal("echo never appeared")
	} else if last := msgs[n-1]; last.Role != inputs.ChatRoleUser || last.Text != "echo me" {
		t.Errorf("echo = (%v, %q), want the sent text as the last user message", last.Role, last.Text)
	}

	close(release)
	done := false
	testwait.UntilDo(t, 5*time.Second, "the echo to reconcile", p.Update, func() bool {
		msgs = p.Chat().Messages()
		copies := 0
		for _, m := range msgs {
			if m.Text == "echo me" {
				copies++
			}
		}
		done = !p.Chat().Busy() && copies == 1
		return done
	})
	if !done {
		t.Fatalf("echo never reconciled: busy=%v msgs=%+v", p.Chat().Busy(), p.Chat().Messages())
	}
}

// A dead thread says why: a failing fetch surfaces once per binding as a
// transcript system line instead of blank gray, and never spams.
func TestTicketChatPanel_ThreadErrorSurfacesOnce(t *testing.T) {
	withTheme(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"title"}]}}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash"}}}`)
		case strings.Contains(req.Query, "ticketComments"):
			_, _ = io.WriteString(w, `{"data":null,"errors":[{"message":"boom"}]}`)
		default:
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	defer srv.Close()

	p := NewTicketChatPanel("tcp-threaderr")
	defer p.Close()
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	found := 0
	testwait.UntilDo(t, 5*time.Second, "the thread error line to surface", p.Update, func() bool {
		found = 0
		for _, m := range p.Chat().Messages() {
			if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "Couldn't load thread") {
				found++
			}
		}
		return found > 0
	})
	if found != 1 {
		t.Fatalf("thread error lines = %d, want exactly 1: %+v", found, p.Chat().Messages())
	}
	testwait.StaysDo(t, 100*time.Millisecond, "the thread error not to spam", p.Update, func() bool {
		n := 0
		for _, m := range p.Chat().Messages() {
			if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "Couldn't load thread") {
				n++
			}
		}
		return n == 1
	})
	found = 0
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "Couldn't load thread") {
			found++
		}
	}
	if found != 1 {
		t.Errorf("thread error lines after more pumps = %d, want still 1 (no spam)", found)
	}
}
