package gql

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func describeStub(t *testing.T, handlers map[string]string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for handler, body := range handlers {
		mux.HandleFunc("/plugin/"+handler, func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(body))
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// DescribeViews decodes the envelope: kinds, views, default docs, and
// per-state variants arrive as raw JSON for the caller to decode.
func TestDescribeViews_Success(t *testing.T) {
	srv := describeStub(t, map[string]string{
		"mci.views.describe": `{"views": [{"kind": "bugs", "view": "bugs",
			"doc": {"Root": {"Type": "Container", "ID": "root"}},
			"states": [{"state": "proposed", "doc": {"Root": {"Type": "Container", "ID": "s"}}}] }]}`,
	})
	got, err := New(srv.URL+"/query", "k").DescribeViews(context.Background(), "mci")
	if err != nil {
		t.Fatalf("DescribeViews: %v", err)
	}
	if len(got) != 1 || got[0].Kind != "bugs" || got[0].View != "bugs" {
		t.Fatalf("views = %+v, want the bugs entry", got)
	}
	if len(got[0].States) != 1 || got[0].States[0].State != "proposed" {
		t.Errorf("states = %+v, want the proposed variant", got[0].States)
	}
}

// An offline plugin errors instead of serving half an answer.
func TestDescribeViews_OfflineErrors(t *testing.T) {
	srv := describeStub(t, map[string]string{"mci.views.describe": `{"views": []}`})
	srv.Close()
	if _, err := New(srv.URL+"/query", "k").DescribeViews(context.Background(), "mci"); err == nil {
		t.Error("offline plugin succeeded, want an error")
	}
}

// Bad plugin names never reach the wire.
func TestDescribeViews_RejectsBadNames(t *testing.T) {
	srv := describeStub(t, map[string]string{"mci.views.describe": `{"views": []}`})
	for _, name := range []string{"", "a/b", "a b", "a?b"} {
		if _, err := New(srv.URL+"/query", "k").DescribeViews(context.Background(), name); err == nil {
			t.Errorf("plugin name %q accepted", name)
		}
	}
}

// DescribePages decodes the single "pages" key beside views: contributed
// destinations arrive with the same round trip, and a plugin without the
// key contributes nothing (nil, no error).
func TestDescribePages_DecodesSingleKey(t *testing.T) {
	srv := describeStub(t, map[string]string{
		"mci.views.describe": `{"views": [], "pages": [
			{"id": "plugin:mci/bugs", "title": "Bugs", "icon": "bug_report", "view": "bugs"},
			{"id": "plugin:mci/graph", "title": "Graph"}]}`,
		"empty.views.describe": `{"views": []}`,
	})
	got, err := New(srv.URL+"/query", "k").DescribePages(context.Background(), "mci")
	if err != nil {
		t.Fatalf("DescribePages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("pages = %+v, want 2 entries", got)
	}
	if got[0].ID != "plugin:mci/bugs" || got[0].Title != "Bugs" || got[0].Icon != "bug_report" || got[0].View != "bugs" {
		t.Errorf("page 0 = %+v, want the bugs contribution", got[0])
	}
	if got[1].Icon != "" || got[1].View != "" {
		t.Errorf("page 1 = %+v, want omitempty gaps to stay empty", got[1])
	}
	empty, err := New(srv.URL+"/query", "k").DescribePages(context.Background(), "empty")
	if err != nil {
		t.Fatalf("DescribePages without key: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("pages = %+v, want none when the key is absent", empty)
	}
}
