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

// gqlFake answers the GraphQL endpoint: createChatMessages inputs are
// recorded (the first failCreates of them refused as a duplicate seq),
// every other document is recorded and answered with an empty list.
type gqlFake struct {
	mu          sync.Mutex
	failCreates int
	creates     []map[string]any
	docs        []string
}

func newGQLStore(t *testing.T, failCreates int) (*GQLStore, *gqlFake) {
	t.Helper()
	f := &gqlFake{failCreates: failCreates}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Errorf("request body: %v", err)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.docs = append(f.docs, req.Query)
		if strings.Contains(req.Query, "createChatMessages") {
			in, _ := req.Variables["in"].(map[string]any)
			f.creates = append(f.creates, in)
			if len(f.creates) <= f.failCreates {
				w.Write([]byte(`{"errors":[{"message":"duplicate key value violates unique constraint"}]}`))
				return
			}
			w.Write([]byte(`{"data":{"createChatMessages":{"id":"row-1"}}}`))
			return
		}
		w.Write([]byte(`{"data":{"chatMessages":[]}}`))
	}))
	t.Cleanup(srv.Close)
	return NewStore(gql.New(srv.URL, "k")), f
}

func TestGQLStoreToolRowCarriesOutcome(t *testing.T) {
	for _, o := range []Outcome{OutcomeOK, OutcomeError, OutcomeDeclined} {
		s, f := newGQLStore(t, 0)
		if _, err := s.AppendTool(context.Background(), "s1", "c1", "text", o); err != nil {
			t.Fatalf("AppendTool: %v", err)
		}
		if len(f.creates) != 1 || f.creates[0]["outcome"] != string(o) || f.creates[0]["role"] != "tool" {
			t.Fatalf("outcome %q: create inputs = %v", o, f.creates)
		}
	}
}

func TestGQLStoreUserRowHasNoOutcome(t *testing.T) {
	s, f := newGQLStore(t, 0)
	if _, err := s.AppendUser(context.Background(), "s1", "hi", nil); err != nil {
		t.Fatalf("AppendUser: %v", err)
	}
	if len(f.creates) != 1 {
		t.Fatalf("create inputs = %v", f.creates)
	}
	if _, has := f.creates[0]["outcome"]; has {
		t.Fatalf("user row input names outcome: %v", f.creates[0])
	}
}

func TestGQLStoreDuplicateSeqRetryKeepsOutcome(t *testing.T) {
	s, f := newGQLStore(t, 1)
	if _, err := s.AppendTool(context.Background(), "s1", "c1", "text", OutcomeDeclined); err != nil {
		t.Fatalf("AppendTool: %v", err)
	}
	if len(f.creates) != 2 {
		t.Fatalf("create inputs = %v, want a retry", f.creates)
	}
	for i, in := range f.creates {
		if in["outcome"] != "declined" {
			t.Fatalf("create %d outcome = %v", i, in["outcome"])
		}
	}
}

func TestGQLStoreReadsDoNotSelectOutcome(t *testing.T) {
	for name, doc := range map[string]string{"get": getMessageDoc, "list": listMessagesDoc, "sessions": listSessionsDoc, "create": createMessageDoc} {
		if strings.Contains(doc, "outcome") {
			t.Errorf("%s document selects outcome", name)
		}
	}
}

func TestStoreAppendUserWritesAttachments(t *testing.T) {
	s, f := newGQLStore(t, 0)
	atts := []Attachment{{FileID: "file-1", Name: "pic.png", MIME: "image/png"}}
	if _, err := s.AppendUser(context.Background(), "s1", "hi", atts); err != nil {
		t.Fatalf("AppendUser: %v", err)
	}
	if len(f.creates) != 1 {
		t.Fatalf("create inputs = %v", f.creates)
	}
	raw, ok := f.creates[0]["attachments"]
	if !ok {
		t.Fatalf("create input has no attachments key: %v", f.creates[0])
	}
	list, ok := raw.([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("attachments = %#v, want one entry", raw)
	}
	entry, ok := list[0].(map[string]any)
	if !ok || entry["file_id"] != "file-1" || entry["name"] != "pic.png" || entry["mime"] != "image/png" {
		t.Fatalf("attachment entry = %#v", raw)
	}

	plain, g := newGQLStore(t, 0)
	if _, err := plain.AppendUser(context.Background(), "s1", "hi", nil); err != nil {
		t.Fatalf("AppendUser: %v", err)
	}
	if _, has := g.creates[0]["attachments"]; has {
		t.Fatalf("create input names attachments with none: %v", g.creates[0])
	}
}
