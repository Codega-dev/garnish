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

// fakeServer stands in for omni's /plugins/kill, asserting the request
// shape and returning a scripted (status, body).
func fakeServer(t *testing.T, status int, body string, capture *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/plugins/kill" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("auth header = %q, want Bearer tok", got)
		}
		raw, _ := io.ReadAll(r.Body)
		if capture != nil {
			*capture = string(raw)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
}

func newClient(t *testing.T, url string) *Client {
	t.Helper()
	c, err := New(url, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestKill_Success(t *testing.T) {
	var reqBody string
	srv := fakeServer(t, http.StatusOK, `{"killed":true}`, &reqBody)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Kill(context.Background(), "row-1")
	if err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if !res.Killed {
		t.Error("Killed = false, want true")
	}
	// The row id rides in the JSON body.
	var sent struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(reqBody), &sent)
	if sent.ID != "row-1" {
		t.Errorf("request id = %q, want row-1", sent.ID)
	}
}

func TestKill_NotConnected(t *testing.T) {
	srv := fakeServer(t, http.StatusNotFound, `{"killed":false,"error":"plugin not connected"}`, nil)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Kill(context.Background(), "row-1")
	if err != nil {
		t.Fatalf("404 should not be an error, got %v", err)
	}
	if res.Killed {
		t.Error("Killed = true on 404")
	}
	if !strings.Contains(res.Reason, "not connected") {
		t.Errorf("Reason = %q", res.Reason)
	}
}

func TestKill_Unauthorized(t *testing.T) {
	srv := fakeServer(t, http.StatusUnauthorized, "unauthorized", nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Kill(context.Background(), "row-1")
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}

func TestKill_ServerError(t *testing.T) {
	srv := fakeServer(t, http.StatusInternalServerError, `{"error":"boom"}`, nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Kill(context.Background(), "row-1")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want it to carry the server message", err)
	}
}

func TestNew_RejectsBadURL(t *testing.T) {
	if _, err := New("not-a-url", "tok"); err == nil {
		t.Error("expected error for a schemeless URL")
	}
}

// fakeLifecycleServer stands in for one lifecycle endpoint, asserting the
// request shape and returning a scripted (status, body).
func fakeLifecycleServer(t *testing.T, path string, status int, body string, capture *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != path {
			t.Errorf("unexpected request %s %s, want POST %s", r.Method, r.URL.Path, path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("auth header = %q, want Bearer tok", got)
		}
		raw, _ := io.ReadAll(r.Body)
		if capture != nil {
			*capture = string(raw)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
}

func TestEnable_Success(t *testing.T) {
	var reqBody string
	srv := fakeLifecycleServer(t, "/plugins/enable", http.StatusOK, `{"enabled":true}`, &reqBody)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Enable(context.Background(), "row-1")
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !res.Enabled {
		t.Error("Enabled = false, want true")
	}
	var sent struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(reqBody), &sent)
	if sent.ID != "row-1" {
		t.Errorf("request id = %q, want row-1", sent.ID)
	}
}

func TestEnable_Unknown(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/enable", http.StatusNotFound, `{"enabled":false,"error":"unknown plugin"}`, nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Enable(context.Background(), "row-nope")
	if !errors.Is(err, ErrUnknownPlugin) {
		t.Fatalf("err = %v, want ErrUnknownPlugin", err)
	}
}

func TestDisable_StopsLiveSession(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/disable", http.StatusOK, `{"enabled":false,"stopped":true}`, nil)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Disable(context.Background(), "row-1")
	if err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if res.Enabled || !res.Stopped {
		t.Errorf("result = %+v, want {Enabled:false Stopped:true}", res)
	}
}

func TestDisable_Unauthorized(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/disable", http.StatusUnauthorized, "unauthorized", nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Disable(context.Background(), "row-1")
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}

func TestRestart_Success(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/restart", http.StatusOK, `{"restarted":true}`, nil)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Restart(context.Background(), "row-1")
	if err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if !res.Restarted {
		t.Error("Restarted = false, want true")
	}
}

func TestRestart_NotConnected(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/restart", http.StatusNotFound, `{"restarted":false,"error":"plugin not connected"}`, nil)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Restart(context.Background(), "row-1")
	if err != nil {
		t.Fatalf("404 should not be an error, got %v", err)
	}
	if res.Restarted {
		t.Error("Restarted = true on 404")
	}
}

func TestRestart_Disabled(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/restart", http.StatusConflict, `{"restarted":false,"error":"plugin is disabled"}`, nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Restart(context.Background(), "row-1")
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v, want ErrDisabled", err)
	}
}

func TestSetApproved_Approve(t *testing.T) {
	var reqBody string
	srv := fakeLifecycleServer(t, "/plugins/approve", http.StatusOK, `{"approved":true,"stopped":false}`, &reqBody)
	defer srv.Close()

	res, err := newClient(t, srv.URL).SetApproved(context.Background(), "row-1", true)
	if err != nil {
		t.Fatalf("SetApproved: %v", err)
	}
	if !res.Approved || res.Stopped {
		t.Errorf("result = %+v, want {Approved:true Stopped:false}", res)
	}
	var sent struct {
		ID       string `json:"id"`
		Approved bool   `json:"approved"`
	}
	_ = json.Unmarshal([]byte(reqBody), &sent)
	if sent.ID != "row-1" || !sent.Approved {
		t.Errorf("request = %+v, want {row-1 true}", sent)
	}
}

func TestSetApproved_RejectStopsSession(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/approve", http.StatusOK, `{"approved":false,"stopped":true}`, nil)
	defer srv.Close()

	res, err := newClient(t, srv.URL).SetApproved(context.Background(), "row-1", false)
	if err != nil {
		t.Fatalf("SetApproved: %v", err)
	}
	if res.Approved || !res.Stopped {
		t.Errorf("result = %+v, want {Approved:false Stopped:true}", res)
	}
}

func TestSetApproved_Unknown(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/approve", http.StatusNotFound, `{"approved":false,"error":"unknown plugin"}`, nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).SetApproved(context.Background(), "row-nope", true)
	if !errors.Is(err, ErrUnknownPlugin) {
		t.Fatalf("err = %v, want ErrUnknownPlugin", err)
	}
}

func TestRebind_Success(t *testing.T) {
	var reqBody string
	srv := fakeLifecycleServer(t, "/plugins/approve", http.StatusOK, `{"rebound":true,"approved":false,"stopped":true}`, &reqBody)
	defer srv.Close()

	res, err := newClient(t, srv.URL).Rebind(context.Background(), "row-mci")
	if err != nil {
		t.Fatalf("Rebind: %v", err)
	}
	if !res.Stopped {
		t.Error("Stopped = false, want the live session reported stopped")
	}
	var sent struct {
		ID     string `json:"id"`
		Rebind bool   `json:"rebind"`
	}
	_ = json.Unmarshal([]byte(reqBody), &sent)
	if sent.ID != "row-mci" || !sent.Rebind {
		t.Errorf("request = %s, want id row-mci with rebind true", reqBody)
	}
}

// A server that predates rebind answers 400 (no verdict given); the page
// must say so rather than report a generic failure.
func TestRebind_OldServer(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/approve", http.StatusBadRequest, `{"error":"id and approved are required"}`, nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Rebind(context.Background(), "row-mci")
	if err == nil || !strings.Contains(err.Error(), "update omni") {
		t.Fatalf("err = %v, want a hint to update omni", err)
	}
}

func TestRebind_Unknown(t *testing.T) {
	srv := fakeLifecycleServer(t, "/plugins/approve", http.StatusNotFound, `{"rebound":false,"error":"unknown plugin"}`, nil)
	defer srv.Close()

	_, err := newClient(t, srv.URL).Rebind(context.Background(), "row-nope")
	if !errors.Is(err, ErrUnknownPlugin) {
		t.Fatalf("err = %v, want ErrUnknownPlugin", err)
	}
}
