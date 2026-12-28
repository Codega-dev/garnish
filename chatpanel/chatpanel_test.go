package chatpanel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// answering is a server that gives every call the same answer, and the keys it saw.
func answering(t *testing.T, status int, body string) (url string, keys func() string) {
	t.Helper()
	var mu sync.Mutex
	seen := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen += strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") + " "
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/query", func() string {
		mu.Lock()
		defer mu.Unlock()
		return seen
	}
}

func TestOffered(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		want   bool
	}{
		"allowed":        {200, `{"data":[{"id":"m","name":"M"}]}`, true},
		"no model":       {200, `{"data":[]}`, false},
		"not allowed":    {403, `{"code":"FORBIDDEN"}`, false},
		"no such plugin": {503, `{"code":"NO_PLUGIN"}`, false},
	} {
		url, _ := answering(t, c.status, c.body)
		if got := Offered(t.Context(), gql.New(url, "key")); got != c.want {
			t.Errorf("%s: offered %v", name, got)
		}
	}
	if Offered(t.Context(), gql.New("http://127.0.0.1:1/query", "key")) {
		t.Error("a server that does not answer offers a chat")
	}
}

func TestWikiCallsAreSaidInWords(t *testing.T) {
	for _, c := range [][3]string{
		{"wiki_search", `{"query":"mooring"}`, "Search the wiki for “mooring”"},
		{"wiki_find_pages", `{"query":"setup"}`, "Look for pages named like “setup”"},
		{"wiki_get_page", `{"slug":"guides/setup"}`, "Read the page “guides/setup”"},
		{"wiki_get_page", `{"path":"guides/setup.md"}`, "Read the page “guides/setup.md”"},
		{"wiki_get_page", `{}`, ""},
		{"wiki_search", `not json`, ""},
		{"send_mail", `{"query":"setup"}`, ""},
	} {
		if got := wikiCall(c[0], c[1]); got != c[2] {
			t.Errorf("%s %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// ask asks p a question on another goroutine, as the chat does, and draws frames until
// it is answered.
func ask(t *testing.T, p *Panel, q inputs.ChatRequest) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- p.Respond(t.Context(), q, func(inputs.ChatChunk) {}) }()
	var err error
	testwait.UntilDo(t, 10*time.Second, "an answer", p.Update, func() bool {
		select {
		case err = <-done:
			return true
		default:
			return false
		}
	})
	return err
}

// After another sign-in the conversation goes on, as whoever is signed in now.
func TestAConversationOutlivesAKey(t *testing.T) {
	var mu sync.Mutex
	seen := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen += strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") + " "
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/query") { // the stored conversation: empty
			_, _ = w.Write([]byte(`{"data":{"ticketComments":[],"ticketCommentTurns":[]}}`))
			return
		}
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"code":"FORBIDDEN","message":"no"}`))
	}))
	defer srv.Close()
	keys := func() string {
		mu.Lock()
		defer mu.Unlock()
		return seen
	}
	key := "first"
	p := NewPanel("p", chatprofiles.Wiki, func() *gql.Client { return gql.New(srv.URL+"/query", key) })
	defer p.Close()
	p.session = "conversation"
	if err := ask(t, p, inputs.ChatRequest{}); err == nil {
		t.Error("the refusal is not told")
	}
	first := p.svc
	if p.current() != first {
		t.Error("another service for the same key")
	}
	if first.ConversationID() != "conversation" {
		t.Errorf("the first service is on %q", first.ConversationID())
	}
	key = "second"
	_ = ask(t, p, inputs.ChatRequest{})
	if p.svc == first || p.svc.ConversationID() != p.session || p.session != "conversation" {
		t.Errorf("the service was kept: %v, its conversation %q, the panel's %q",
			p.svc == first, p.svc.ConversationID(), p.session)
	}
	if got := keys(); !strings.Contains(got, "first") || !strings.Contains(got, "second ") {
		t.Errorf("keys used: %s", got)
	}
}

func TestPicturesAreRefusedBeforeAnythingIsSent(t *testing.T) {
	url, keys := answering(t, 200, `{}`)
	p := NewPanel("p", chatprofiles.Wiki, func() *gql.Client { return gql.New(url, "key") })
	defer p.Close()
	err := ask(t, p, inputs.ChatRequest{Attachments: []inputs.ChatAttachment{{MIME: "image/png"}}})
	if err == nil || keys() != "" {
		t.Errorf("%v, keys %q", err, keys())
	}
	if w := core.FindByID(p.chat, "p.chat.composer.plus"); w == nil || w.Base().IsVisible() {
		t.Error("the button that adds things shows")
	}
}

// What comes back after the panel was closed changes nothing.
func TestAClosedPanelStaysAsItWas(t *testing.T) {
	url, _ := answering(t, 200, `{}`)
	p := NewPanel("p", chatprofiles.Wiki, func() *gql.Client { return gql.New(url, "key") })
	ran := false
	p.post(func() { ran = true })
	p.Close()
	p.Update()
	if ran {
		t.Error("it ran")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := p.Respond(ctx, inputs.ChatRequest{}, nil); err == nil {
		t.Error("a closed panel answers")
	}
}

// A question names a model: the profile's tier, or with none the server's own choice.
func TestAQuestionNamesAModel(t *testing.T) {
	for profile, want := range map[string]string{chatprofiles.Wiki: "default", chatprofiles.Planning: "strong"} {
		var mu sync.Mutex
		var asked []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1/chat/completions":
				var req struct{ Model string }
				_ = json.NewDecoder(r.Body).Decode(&req)
				mu.Lock()
				asked = append(asked, req.Model)
				mu.Unlock()
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`+"\n\ndata: [DONE]\n\n")
			case "/mcp": // no tools
				_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"tools":[]}}`)
			case "/plugin/chat.conversation.create":
				_, _ = io.WriteString(w, `{"ticket_id":"conversation"}`)
			default:
				_, _ = io.WriteString(w, `{}`)
			}
		}))
		p := NewPanel("p", profile, func() *gql.Client { return gql.New(srv.URL+"/query", "key") })
		if err := ask(t, p, inputs.ChatRequest{Text: "where?"}); err != nil {
			t.Errorf("%s: %v", profile, err)
		}
		mu.Lock()
		if len(asked) != 1 || asked[0] != want {
			t.Errorf("%s: asked for %q, want %q", profile, asked, want)
		}
		mu.Unlock()
		p.Close()
		srv.Close()
	}
}
