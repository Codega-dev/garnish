package pluginadmin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// configServer stands in for omni's /plugin/<handler> reverse-RPC shim,
// asserting the request shape and returning a scripted (status, body).
func configServer(t *testing.T, status int, body string, capturePath, captureBody *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method %s", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("auth header = %q, want Bearer tok", got)
		}
		if capturePath != nil {
			*capturePath = r.URL.Path
		}
		raw, _ := io.ReadAll(r.Body)
		if captureBody != nil {
			*captureBody = string(raw)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
}

// TestDescribeConfig_DecodesLiveSchema pins the transport contract: the
// plugins page reaches the live plugin through the existing shim at
// /plugin/<name>.config.describe with no new server endpoint.
func TestDescribeConfig_DecodesLiveSchema(t *testing.T) {
	var path, body string
	srv := configServer(t, http.StatusOK, `{
		"fields": [{"name":"EARS_MODEL_DIR","label":"Model directory","type":"string","required":true,"restartRequired":true}],
		"values": {"EARS_MODEL_DIR":"/models","LLM_API_KEY":""},
		"secretsSet": {"LLM_API_KEY": true}
	}`, &path, &body)
	defer srv.Close()

	desc, err := newClient(t, srv.URL).DescribeConfig(context.Background(), "ears")
	if err != nil {
		t.Fatalf("DescribeConfig: %v", err)
	}
	if path != "/plugin/ears.config.describe" {
		t.Errorf("path = %q, want the per-plugin prefixed handler", path)
	}
	if len(desc.Fields) != 1 || desc.Fields[0].Name != "EARS_MODEL_DIR" || !desc.Fields[0].Required {
		t.Errorf("fields = %+v", desc.Fields)
	}
	if desc.Values["EARS_MODEL_DIR"] != "/models" {
		t.Errorf("values = %v", desc.Values)
	}
	if !desc.SecretsSet["LLM_API_KEY"] {
		t.Errorf("secretsSet = %v", desc.SecretsSet)
	}
}

// TestSetConfig_PostsChangedValues pins the write path: only the pending
// edits ride in {"values":…} to /plugin/<name>.config.set, and the
// restart flag comes back for the UI's Kill affordance.
func TestSetConfig_PostsChangedValues(t *testing.T) {
	var path, reqBody string
	srv := configServer(t, http.StatusOK, `{
		"values": {"EARS_MODEL_DIR":"/new","LLM_API_KEY":""},
		"secretsSet": {"LLM_API_KEY": true},
		"restartRequired": true, "message": "Restart the plugin (Kill) to apply."
	}`, &path, &reqBody)
	defer srv.Close()

	res, err := newClient(t, srv.URL).SetConfig(context.Background(), "ears", map[string]any{"EARS_MODEL_DIR": "/new"})
	if err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if path != "/plugin/ears.config.set" {
		t.Errorf("path = %q", path)
	}
	var sent struct {
		Values map[string]any `json:"values"`
	}
	_ = json.Unmarshal([]byte(reqBody), &sent)
	if sent.Values["EARS_MODEL_DIR"] != "/new" || len(sent.Values) != 1 {
		t.Errorf("sent values = %v, want only the pending edit", sent.Values)
	}
	if !res.RestartRequired || !strings.Contains(res.Message, "Kill") {
		t.Errorf("result = %+v, want the restart report", res)
	}
}

// TestConfig_OfflineFallsBack: a plugin with no live handler (404/503
// from the shim) reports ErrNotConnected so the page shows the cached
// registration row instead of failing.
func TestConfig_OfflineFallsBack(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusServiceUnavailable} {
		srv := configServer(t, status, `{"error":"no handler"}`, nil, nil)
		_, err := newClient(t, srv.URL).DescribeConfig(context.Background(), "ears")
		srv.Close()
		if !errors.Is(err, ErrNotConnected) {
			t.Errorf("status %d: err = %v, want ErrNotConnected", status, err)
		}
	}
}

// TestConfig_Unauthorized: a rejected token stays ErrUnauthorized so the
// page explains the role requirement rather than a generic failure.
func TestConfig_Unauthorized(t *testing.T) {
	srv := configServer(t, http.StatusUnauthorized, "unauthorized", nil, nil)
	defer srv.Close()
	_, err := newClient(t, srv.URL).SetConfig(context.Background(), "ears", map[string]any{"A": "b"})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}

// TestConfig_RejectsBadName: handler names are built from the plugin id,
// so a blank or path-like name fails before any request goes out.
func TestConfig_RejectsBadName(t *testing.T) {
	c, err := New("http://example.com", "tok")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DescribeConfig(context.Background(), ""); err == nil {
		t.Error("empty plugin name passed")
	}
	if _, err := c.DescribeConfig(context.Background(), "a/b"); err == nil {
		t.Error("path-like plugin name passed")
	}
}
