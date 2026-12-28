package gql

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The shim call carries the client's bearer to /plugin/<handler> on the
// endpoint's origin, and the reply comes back verbatim.
func TestPluginCall(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/query", "test-key")
	raw, err := c.PluginCall(context.Background(), "search.query", map[string]any{"query": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"ok":true}` {
		t.Errorf("reply = %s", raw)
	}
	if gotPath != "/plugin/search.query" {
		t.Errorf("path = %s", gotPath)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("auth = %q", gotAuth)
	}
	if gotBody["query"] != "x" {
		t.Errorf("body = %v", gotBody)
	}
}

// Handler names are path segments: anything else is refused before any
// network call, mirroring the server's own rejection.
func TestPluginCall_RejectsBadHandler(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
	}))
	defer srv.Close()

	c := New(srv.URL+"/query", "k")
	for _, h := range []string{"", "a/b", "a?b", "a b"} {
		if _, err := c.PluginCall(context.Background(), h, nil); err == nil {
			t.Errorf("handler %q accepted", h)
		}
	}
	if hits != 0 {
		t.Errorf("%d requests reached the network", hits)
	}
}

// A failing handler surfaces its body: the shim wraps the real failure in
// JSON the status code alone hides.
func TestPluginCall_SurfacesErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"embedder down"}`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/query", "k")
	_, err := c.PluginCall(context.Background(), "search.query", nil)
	if err == nil || !strings.Contains(err.Error(), "502") || !strings.Contains(err.Error(), "embedder down") {
		t.Errorf("err = %v, want status + body", err)
	}
}

// A caller can branch on the plugin's own refusal code.
func TestPluginCall_TypedRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"code":"NOT_ALLOWED","message":"no"}`))
	}))
	defer srv.Close()

	_, err := New(srv.URL+"/query", "k").PluginCall(context.Background(), "git.ls", nil)
	var se *PluginStatusError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want a *PluginStatusError", err)
	}
	if se.Handler != "git.ls" || se.Status != 502 || se.Code != "NOT_ALLOWED" || se.Message != "no" {
		t.Errorf("refusal = %+v", se)
	}
}

func TestPluginCall_RejectsInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/query", "k")
	if _, err := c.PluginCall(context.Background(), "h", nil); err == nil {
		t.Error("invalid JSON accepted")
	}
}
