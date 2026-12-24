package omnifs

import (
	"encoding/base64"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/files"
)

// mockGitServer stands in for omni's /plugin/git.<op> proxy.
type mockGitServer struct {
	mu           sync.Mutex
	lastWorktree map[string]string // op -> worktree seen
	lastWrite    []byte            // decoded content of the last git.write
	url          string
}

func newMockGitServer(t *testing.T) *mockGitServer {
	t.Helper()
	m := &mockGitServer{lastWorktree: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/plugin/", func(w http.ResponseWriter, r *http.Request) {
		op := strings.TrimPrefix(r.URL.Path, "/plugin/git.")
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		wt, _ := req["worktree"].(string)
		m.mu.Lock()
		m.lastWorktree[op] = wt
		var out any
		switch op {
		case "readdir":
			out = map[string]any{"entries": []map[string]any{
				{"name": "src", "isDir": true, "size": 0},
				{"name": "README.md", "isDir": false, "size": 5},
			}}
		case "read":
			out = map[string]any{"content_b64": base64.StdEncoding.EncodeToString([]byte("hello"))}
		case "write":
			if c, ok := req["content_b64"].(string); ok {
				m.lastWrite, _ = base64.StdEncoding.DecodeString(c)
			}
			out = map[string]any{"worktree": "draft-1", "commit": "c1"}
		case "remove", "rename":
			out = map[string]any{"ok": true}
		case "worktrees.list":
			out = map[string]any{"worktrees": []map[string]any{{"id": "draft-1"}, {"id": "draft-2"}}}
		}
		m.mu.Unlock()
		_ = json.NewEncoder(w).Encode(out)
	})
	srv := httptest.NewServer(mux)
	m.url = srv.URL
	t.Cleanup(srv.Close)
	return m
}

func (m *mockGitServer) worktreeFor(op string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastWorktree[op]
}

// pollUntil drives any Poller's delivery queue until cond holds or it times out.
func pollUntil(t *testing.T, p interface{ Poll() }, cond func() bool) bool {
	t.Helper()
	testwait.UntilDo(t, 2*time.Second, "poller condition", p.Poll, cond)
	return true
}

func newTestGitFS(t *testing.T) (*GitPluginFS, *mockGitServer) {
	m := newMockGitServer(t)
	return NewGitPluginFS(m.url+"/query", "tok"), m
}

func TestGitPluginFS_ReadDir(t *testing.T) {
	g, _ := newTestGitFS(t)
	var got []files.FileEntry
	done := false
	g.ReadDir("/", "", func(e []files.FileEntry, err error) {
		if err != nil {
			t.Errorf("ReadDir: %v", err)
		}
		got, done = e, true
	})
	if !pollUntil(t, g, func() bool { return done }) {
		t.Fatal("ReadDir did not deliver")
	}
	if len(got) != 2 || got[0].Name != "src" || !got[0].IsDir || got[0].Path != "/src" ||
		got[1].Name != "README.md" || got[1].Path != "/README.md" {
		t.Fatalf("ReadDir = %+v, want [src/ README.md]", got)
	}
}

func TestGitPluginFS_WriteForksAndRidesWorktree(t *testing.T) {
	g, m := newTestGitFS(t)
	wrote := false
	g.WriteFile("/a.md", []byte("body"), func(err error) {
		if err != nil {
			t.Errorf("WriteFile: %v", err)
		}
		wrote = true
	})
	if !pollUntil(t, g, func() bool { return wrote }) {
		t.Fatal("WriteFile did not deliver")
	}
	if string(m.lastWrite) != "body" {
		t.Fatalf("git.write content = %q, want body", m.lastWrite)
	}
	// The write off the default branch forked draft-1; the FS now rides it.
	if g.Worktree() != "draft-1" {
		t.Fatalf("Worktree() = %q, want draft-1 after a forking write", g.Worktree())
	}
	// A subsequent ref-less read targets that draft.
	read := false
	g.ReadFile("/a.md", "", func(_ []byte, err error) { read = err == nil })
	if !pollUntil(t, g, func() bool { return read }) {
		t.Fatal("ReadFile did not deliver")
	}
	if m.worktreeFor("read") != "draft-1" {
		t.Fatalf("read used worktree %q, want draft-1", m.worktreeFor("read"))
	}
}

func TestGitPluginFS_RefsListsWorktrees(t *testing.T) {
	g, _ := newTestGitFS(t)
	var refs []files.Ref
	done := false
	g.Refs("/", func(r []files.Ref, err error) {
		if err != nil {
			t.Errorf("Refs: %v", err)
		}
		refs, done = r, true
	})
	if !pollUntil(t, g, func() bool { return done }) {
		t.Fatal("Refs did not deliver")
	}
	// Default branch ("") first, then the worktree ids.
	if len(refs) != 3 || refs[0] != "" || refs[1] != "draft-1" || refs[2] != "draft-2" {
		t.Fatalf("Refs = %v, want [\"\" draft-1 draft-2]", refs)
	}
}

func TestGitPluginFS_IsRefser(t *testing.T) {
	var _ files.Refser = (*GitPluginFS)(nil) // compile-time: GitPluginFS implements Refser
}
