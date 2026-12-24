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
	"github.com/ricochet2200/glimmer/files"
)

// fakeStore is an in-memory fileStore. Callbacks run synchronously; Poll is a
// no-op.
type fakeStore struct {
	dirs   map[string][]files.FileEntry
	writes []string
	data   map[string][]byte
}

func newFakeStore() *fakeStore {
	return &fakeStore{dirs: map[string][]files.FileEntry{}, data: map[string][]byte{}}
}

func (f *fakeStore) Poll() {}

func (f *fakeStore) ReadDir(p string, _ files.Ref, done func([]files.FileEntry, error)) {
	done(f.dirs[p], nil)
}

func (f *fakeStore) WriteFile(p string, data []byte, done func(error)) {
	f.writes = append(f.writes, p)
	f.data[p] = append([]byte(nil), data...)
	done(nil)
}

func tempModule(t *testing.T, modulePath string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+modulePath+"\n\ngo 1.25.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeKbFile(t *testing.T, moduleRoot, relFromKb, content string) {
	t.Helper()
	p := filepath.Join(moduleRoot, "docs", "kb", filepath.FromSlash(relFromKb))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runWithStore(store fileStore, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	old := openStore
	openStore = func(appsettings.Settings) fileStore { return store }
	defer func() { openStore = old }()
	code := run(args, &out, &errOut, func() appsettings.Settings {
		return appsettings.Settings{ServerURL: "http://unused.invalid/query", APIKey: "test-token"}
	})
	return code, out.String(), errOut.String()
}

// TestFolderFromModulePath: glimmer and mci uploaded from their docs/kb land in
// two different wiki folders named by the last part of their module paths,
// and nothing is written outside its repository's folder.
func TestFolderFromModulePath(t *testing.T) {
	glimmer := tempModule(t, "github.com/ricochet2200/glimmer")
	writeKbFile(t, glimmer, "index.md", "# glimmer\n")
	mci := tempModule(t, "example.com/mci")
	writeKbFile(t, mci, "index.md", "# mci\n")

	gStore := newFakeStore()
	gCode, gOut, gErr := runWithStore(gStore, "-root", filepath.Join(glimmer, "docs", "kb"))
	if gCode != 0 {
		t.Fatalf("glimmer exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", gCode, gOut, gErr)
	}
	if len(gStore.writes) != 1 || gStore.writes[0] != "/glimmer/index.md" {
		t.Fatalf("glimmer writes = %v, want [/glimmer/index.md]", gStore.writes)
	}
	if !strings.Contains(gOut, "wiki folder: /glimmer\n") {
		t.Fatalf("glimmer folder not printed; stdout:\n%s", gOut)
	}
	if fi, ui := strings.Index(gOut, "wiki folder:"), strings.Index(gOut, "  ok "); fi < 0 || ui < 0 || fi > ui {
		t.Fatalf("wiki folder not printed before first upload; stdout:\n%s", gOut)
	}

	mStore := newFakeStore()
	mCode, mOut, mErr := runWithStore(mStore, "-root", filepath.Join(mci, "docs", "kb"))
	if mCode != 0 {
		t.Fatalf("mci exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", mCode, mOut, mErr)
	}
	if len(mStore.writes) != 1 || mStore.writes[0] != "/mci/index.md" {
		t.Fatalf("mci writes = %v, want [/mci/index.md]", mStore.writes)
	}
	if !strings.Contains(mOut, "wiki folder: /mci\n") {
		t.Fatalf("mci folder not printed; stdout:\n%s", mOut)
	}

	for _, w := range gStore.writes {
		if !strings.HasPrefix(w, "/glimmer/") {
			t.Fatalf("glimmer wrote outside /glimmer: %q", w)
		}
		if w == mStore.writes[0] {
			t.Fatalf("glimmer and mci wrote common path %q", w)
		}
	}
	for _, w := range mStore.writes {
		if !strings.HasPrefix(w, "/mci/") {
			t.Fatalf("mci wrote outside /mci: %q", w)
		}
	}
}

// TestWorktreeDirectoryNameIgnored: the wiki folder comes from the module path,
// not from the worktree directory's name.
func TestWorktreeDirectoryNameIgnored(t *testing.T) {
	module := filepath.Join(t.TempDir(), "renamed-worktree")
	if err := os.MkdirAll(module, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module example.com/garnish\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeKbFile(t, module, "pages/theme.md", "# theme\n")

	store := newFakeStore()
	code, out, errOut := runWithStore(store, "-root", filepath.Join(module, "docs", "kb", "pages"))
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if len(store.writes) != 1 || store.writes[0] != "/garnish/pages/theme.md" {
		t.Fatalf("writes = %v, want [/garnish/pages/theme.md]", store.writes)
	}
	if strings.Contains(out, "renamed-worktree") {
		t.Fatalf("worktree directory name leaked into output:\n%s", out)
	}
}

// TestSubdirectoryRootKeepsPath: a root inside docs/kb uploads each page at
// its path from the repository's docs/kb.
func TestSubdirectoryRootKeepsPath(t *testing.T) {
	module := tempModule(t, "example.com/garnish")
	writeKbFile(t, module, "pages/theme.md", "# theme\n")
	writeKbFile(t, module, "pages/designer/drag-and-drop/verification.md", "# verify\n")

	store := newFakeStore()
	code, out, errOut := runWithStore(store, "-root", filepath.Join(module, "docs", "kb", "pages"))
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	want := []string{
		"/garnish/pages/designer/drag-and-drop/verification.md",
		"/garnish/pages/theme.md",
	}
	if len(store.writes) != len(want) {
		t.Fatalf("writes = %v, want %v", store.writes, want)
	}
	for i := range want {
		if store.writes[i] != want[i] {
			t.Fatalf("writes = %v, want %v", store.writes, want)
		}
	}

	deep := newFakeStore()
	code, out, errOut = runWithStore(deep, "-root", filepath.Join(module, "docs", "kb", "pages", "designer"))
	if code != 0 {
		t.Fatalf("deep exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if len(deep.writes) != 1 || deep.writes[0] != "/garnish/pages/designer/drag-and-drop/verification.md" {
		t.Fatalf("deep writes = %v, want [/garnish/pages/designer/drag-and-drop/verification.md]", deep.writes)
	}
}

// TestRootErrors: a root outside a Go module or outside the module's docs/kb
// fails with an error saying so and writes nothing.
func TestRootErrors(t *testing.T) {
	t.Run("outside module", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "page.md"), []byte("# page\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		store := newFakeStore()
		code, _, errOut := runWithStore(store, "-root", dir)
		if code == 0 {
			t.Fatalf("exit code = 0, want non-zero")
		}
		if !strings.Contains(errOut, "not inside a Go module") {
			t.Fatalf("stderr does not say outside a module:\n%s", errOut)
		}
		if len(store.writes) != 0 {
			t.Fatalf("wrote %v", store.writes)
		}
	})

	t.Run("outside docs/kb", func(t *testing.T) {
		module := tempModule(t, "example.com/garnish")
		other := filepath.Join(module, "notes")
		if err := os.MkdirAll(other, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(other, "page.md"), []byte("# page\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		store := newFakeStore()
		code, _, errOut := runWithStore(store, "-root", other)
		if code == 0 {
			t.Fatalf("exit code = 0, want non-zero")
		}
		if !strings.Contains(errOut, "outside docs/kb") {
			t.Fatalf("stderr does not say outside docs/kb:\n%s", errOut)
		}
		if len(store.writes) != 0 {
			t.Fatalf("wrote %v", store.writes)
		}
	})
}

// TestDestFlagDoesNotExist: -dest is gone; passing it is an error.
func TestDestFlagDoesNotExist(t *testing.T) {
	module := tempModule(t, "example.com/garnish")
	writeKbFile(t, module, "index.md", "# index\n")
	store := newFakeStore()
	code, _, errOut := runWithStore(store, "-root", filepath.Join(module, "docs", "kb"), "-dest", "/elsewhere")
	if code == 0 {
		t.Fatalf("exit code = 0, want non-zero")
	}
	if !strings.Contains(errOut, "-dest") {
		t.Fatalf("stderr does not name -dest:\n%s", errOut)
	}
	if len(store.writes) != 0 {
		t.Fatalf("wrote %v", store.writes)
	}
}

// TestListStaleWithinRepositoryFolder: -list-stale prints server pages under
// the repository's folder with no local file, ignoring other folders, and
// changes nothing on the server.
func TestListStaleWithinRepositoryFolder(t *testing.T) {
	module := tempModule(t, "example.com/garnish")
	writeKbFile(t, module, "pages/theme.md", "# theme\n")

	store := newFakeStore()
	store.dirs["/"] = []files.FileEntry{
		{Name: "garnish", Path: "id-garnish", IsDir: true},
		{Name: "glimmer", Path: "id-glimmer", IsDir: true},
	}
	store.dirs["/id-garnish"] = []files.FileEntry{
		{Name: "pages", Path: "id-pages", IsDir: true},
		{Name: "stale.md", Path: "id-stale"},
	}
	store.dirs["/id-pages"] = []files.FileEntry{
		{Name: "theme.md", Path: "id-theme"},
		{Name: "old.md", Path: "id-old"},
	}
	store.dirs["/id-glimmer"] = []files.FileEntry{
		{Name: "index.md", Path: "id-glimmer-index"},
	}

	code, out, errOut := runWithStore(store, "-root", filepath.Join(module, "docs", "kb"), "-list-stale")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	got := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "wiki folder:") {
			continue
		}
		got[line] = true
	}
	want := map[string]bool{
		"/garnish/pages/old.md": true,
		"/garnish/stale.md":     true,
	}
	if len(got) != len(want) {
		t.Fatalf("stale paths = %v, want %v", got, want)
	}
	for p := range want {
		if !got[p] {
			t.Fatalf("stale paths = %v, want %v", got, want)
		}
	}
	if len(store.writes) != 0 {
		t.Fatalf("stale listing wrote %v", store.writes)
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

	module := tempModule(t, "example.com/garnish")
	writeKbFile(t, module, "pages/page.md", "# page\n")
	root := filepath.Join(module, "docs", "kb", "pages")
	var out, errOut bytes.Buffer
	code := run([]string{"-root", root}, &out, &errOut, func() appsettings.Settings {
		return appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "test-token"}
	})
	if code == 0 {
		t.Fatalf("exit code = 0, want non-zero; stdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "/garnish/pages/page.md") {
		t.Fatalf("failure output does not name the page; stdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
	if strings.Contains(out.String(), "  ok ") {
		t.Fatalf("timed-out page was reported ok; stdout:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "0 uploaded, 1 failed") {
		t.Fatalf("missing summary; stdout:\n%s", out.String())
	}
}
