package gql

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/appsettings"
)

// writeServerBinding lays a configs/server.json binding under dir.
func writeServerBinding(t *testing.T, dir, url string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "configs", "server.json"), []byte(`{"serverURL": "`+url+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestServerURLForProject_Missing(t *testing.T) {
	if got := ServerURLForProject(t.TempDir()); got != "" {
		t.Fatalf("missing binding: got %q want empty", got)
	}
}

func TestServerURLForProject_Invalid(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "configs", "server.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ServerURLForProject(dir); got != "" {
		t.Fatalf("invalid binding: got %q want empty", got)
	}
}

func TestServerURLForProject_Blank(t *testing.T) {
	dir := t.TempDir()
	writeServerBinding(t, dir, "   ")
	if got := ServerURLForProject(dir); got != "" {
		t.Fatalf("blank binding: got %q want empty", got)
	}
}

func TestServerURLForProject_Valid(t *testing.T) {
	dir := t.TempDir()
	writeServerBinding(t, dir, "http://localhost:9999/query")
	if got := ServerURLForProject(dir); got != "http://localhost:9999/query" {
		t.Fatalf("valid binding: got %q", got)
	}
}

func TestClientFromAppSettings_FollowsProjectBinding(t *testing.T) {
	dir := t.TempDir()
	writeServerBinding(t, dir, "http://project-server.test/query")
	SetProjectDir(dir)
	defer SetProjectDir("")
	if got := ClientFromAppSettings().Endpoint; got != "http://project-server.test/query" {
		t.Fatalf("bound endpoint: got %q", got)
	}
	if got := CurrentServerURL(); got != "http://project-server.test/query" {
		t.Fatalf("CurrentServerURL: got %q", got)
	}
}

func TestClientFromAppSettings_FallsBackToGlobal(t *testing.T) {
	SetProjectDir(t.TempDir()) // bound to a project with no server.json
	defer SetProjectDir("")
	want := appsettings.Load().ServerURL
	if got := ClientFromAppSettings().Endpoint; got != want {
		t.Fatalf("fallback endpoint: got %q want %q", got, want)
	}
}

// TestClientFromAppSettings_TalksToBoundServer proves the retarget
// end-to-end: a project bound at a live (fake) server gets a client that
// actually queries it.
func TestClientFromAppSettings_TalksToBoundServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/query" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"ok":true}}`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	writeServerBinding(t, dir, srv.URL+"/query")
	SetProjectDir(dir)
	defer SetProjectDir("")

	data, err := ClientFromAppSettings().Execute(context.Background(), `{ok}`, nil)
	if err != nil {
		t.Fatalf("Execute against bound server: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("unexpected payload: %s", data)
	}
}

// The page in the browser talks to the server it came from, whatever a project says.
func TestServerURLForProject_BrowserKeepsItsServer(t *testing.T) {
	dir := t.TempDir()
	writeServerBinding(t, dir, "http://elsewhere.test/query")
	projectsBind = false
	t.Cleanup(func() { projectsBind = true; SetProjectDir("") })
	SetProjectDir(dir)
	if got := ServerURLForProject(dir); got != "" {
		t.Errorf("bound to %q", got)
	}
	if got := CurrentServerURL(); got == "http://elsewhere.test/query" {
		t.Errorf("talks to %q", got)
	}
}
