package authconn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestList_StripsOrigin: the client keeps only scheme+host (like
// schemaadmin) and decodes the connections array.
func TestList_StripsOrigin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/connections" {
			t.Errorf("path = %q, want /auth/connections", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("connections endpoint is unauthenticated; the client must send no bearer")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"connections":[{"name":"vault","type":"oidc","display_name":"Vault","login":"oidc"},{"name":"email","type":"email","display_name":"Email","login":"email"}]}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL + "/query")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.BaseURL, "http://") || strings.Contains(c.BaseURL, "/query") {
		t.Errorf("BaseURL = %q, want the bare origin", c.BaseURL)
	}
	conns, err := c.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(conns) != 2 || conns[0].Name != "vault" || conns[0].Display() != "Vault" {
		t.Fatalf("conns = %+v", conns)
	}
	if !conns[0].IsOIDC() || !conns[1].IsEmail() {
		t.Errorf("login kinds misread: %+v", conns)
	}
}

// TestList_ErrorKeepsDefault: an old server (404) or garbage body is an
// error, so the gate keeps its default single-button layout.
func TestList_ErrorKeepsDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c, err := New(srv.URL + "/query")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.List(context.Background()); err == nil {
		t.Error("non-200 must be an error")
	}
}

// TestList_EmptyIsNotAnError: a server with no connections answers an
// empty array — the gate shows the reason and no button.
func TestList_EmptyIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"connections":[]}`))
	}))
	defer srv.Close()
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	conns, err := c.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(conns) != 0 {
		t.Errorf("conns = %+v, want empty", conns)
	}
}
