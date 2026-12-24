package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
)

// TestNormalizeDestPrefix pins the shell-agnostic behaviour: PowerShell/cmd pass
// "/" through untouched, while Git Bash mangles a leading "/" into the Git
// install root (EXEPATH's dir). Both must yield the same logical wiki path.
func TestNormalizeDestPrefix(t *testing.T) {
	// Mirrors the real Git Bash EXEPATH observed on Windows, passed in as
	// exePath: it points at the Git program dir, and "/" maps to its parent
	// ("…/Git").
	const exePath = `C:\Program Files\Git\bin`

	cases := []struct {
		name string
		arg  string
		want string
	}{
		// PowerShell / cmd: no mangling.
		{"pwsh root", "/", "/"},
		{"pwsh section", "/designer", "/designer"},
		{"pwsh nested", "/designer/drag-and-drop", "/designer/drag-and-drop"},
		// Git Bash MSYS mangling of a leading slash.
		{"gitbash root", "C:/Program Files/Git", "/"},
		{"gitbash section", "C:/Program Files/Git/designer", "/designer"},
		{"gitbash nested", "C:/Program Files/Git/designer/drag-and-drop", "/designer/drag-and-drop"},
		{"gitbash backslashes", `C:\Program Files\Git\designer`, "/designer"},
		// Leading-slash-free form nobody mangles.
		{"no slash", "designer", "/designer"},
		{"no slash trailing", "designer/", "/designer"},
		// Idempotence / tidy-up.
		{"empty", "", "/"},
		{"spaces", "  /designer  ", "/designer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := normalizeDestPrefix(c.arg, exePath); got != c.want {
				t.Fatalf("normalizeDestPrefix(%q) = %q, want %q", c.arg, got, c.want)
			}
		})
	}
}

// TestNormalizeDestPrefix_UnknownRoot: with no exePath ("") to identify the install
// root, a mangled drive-letter prefix falls back to the wiki root rather than
// creating a "C:/…" folder tree.
func TestNormalizeDestPrefix_UnknownRoot(t *testing.T) {
	if got := normalizeDestPrefix("D:/some/other/root/designer", ""); got != "/" {
		t.Fatalf("unknown-root mangled prefix = %q, want %q", got, "/")
	}
	// A clean logical path is still untouched even with an empty exePath.
	if got := normalizeDestPrefix("/omni", ""); got != "/omni" {
		t.Fatalf("clean prefix = %q, want %q", got, "/omni")
	}
}

// TestRootFlagRequired: without -root the tool prints usage and exits non-zero
// without touching settings or the server.
func TestRootFlagRequired(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(nil, &out, &errOut, func() appsettings.Settings {
		t.Fatal("settings loaded without -root")
		return appsettings.Settings{}
	})
	if code == 0 {
		t.Fatalf("exit code = 0, want non-zero; stdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "Usage of kbupload") {
		t.Fatalf("usage not printed; stderr:\n%s", errOut.String())
	}
}

// TestUploadTimeoutIsAnError: a server that stalls the page upload makes that
// page fail and the process exit non-zero, never reporting it ok.
func TestUploadTimeoutIsAnError(t *testing.T) {
	oldTimeout := opTimeout
	opTimeout = 300 * time.Millisecond
	defer func() { opTimeout = oldTimeout }()

	release := make(chan struct{})
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var data map[string]any
		switch {
		case strings.Contains(req.Query, "requestUploadFiles"):
			data = map[string]any{"requestUploadFiles": map[string]any{
				"id": "r1", "presignedURL": srv.URL + "/stall", "method": "PUT",
				"headers": []any{}, "formParams": []any{},
				"expiresAt": "2020-01-01T00:00:00Z",
			}}
		case strings.Contains(req.Query, "confirmUploadFiles"):
			data = map[string]any{"confirmUploadFiles": map[string]any{"id": "r1"}}
		case strings.Contains(req.Query, "files("):
			data = map[string]any{"files": []any{}, "folders": []any{}}
		default:
			data = map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	mux.HandleFunc("/stall", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
			w.WriteHeader(http.StatusServiceUnavailable)
		case <-r.Context().Done():
		}
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "page.md"), []byte("# page\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := run([]string{"-root", root}, &out, &errOut, func() appsettings.Settings {
		return appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "test-token"}
	})
	if code == 0 {
		t.Fatalf("exit code = 0, want non-zero; stdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "/page.md") {
		t.Fatalf("failure output does not name the page; stdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
	if strings.Contains(out.String(), "  ok ") {
		t.Fatalf("timed-out page was reported ok; stdout:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "0 uploaded, 1 failed") {
		t.Fatalf("missing summary; stdout:\n%s", out.String())
	}
}
