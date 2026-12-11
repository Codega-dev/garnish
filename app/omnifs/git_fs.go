package omnifs

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// GitPluginFS is a files.FS backed by omni's git plugin (a cloned repo served
// over the server's reverse-RPC proxy at POST /plugin/git.<op>). Bytes never
// transit the designer directly — every op is an authenticated HTTP call to the
// same omni server (same bearer as /query), and the plugin operates on the repo.
//
// It is a versioned backend: reads accept a ref (a git worktree id; "" = the
// default branch) and it implements files.Refser to enumerate worktrees. Writes
// follow the plugin's draft model — a write against the default branch branches
// off into a new worktree, whose id the FS captures so subsequent edits land in
// the same draft. Merging ("publishing") a draft is a separate concern.
//
//   - ReadDir(p, ref)  -> git.readdir {worktree, path}
//   - ReadFile(p, ref) -> git.read    {worktree, path} (base64)
//   - WriteFile        -> git.write   {worktree, path, content_b64, message}
//   - Remove / Rename  -> git.remove / git.rename
//   - Mkdir            -> no-op (git has no empty directories)
//   - Refs             -> git.worktrees.list
//
// Each op runs its HTTP round-trip on a background goroutine and delivers its
// done callback + Changes/error broadcasts on the UI goroutine via Poll
// (FileExplorer.Update calls it each frame).
//
// **invariant:** done is invoked exactly once per call, on the UI goroutine
// (drained by Poll). worktree is the draft writes target; it advances when a
// write against the default branch forks a new worktree.
type GitPluginFS struct {
	base  string // server base, e.g. http://localhost:8080 (no /plugin, no /query)
	token string
	http  *http.Client

	changes core.Publisher[files.FSChange]
	errs    core.Publisher[error]

	mu       sync.Mutex
	pending  []func()
	worktree files.Ref // current draft for writes; "" = default branch
}

// NewGitPluginFS returns a files.FS over the git plugin reached through the omni
// server at serverURL (the same URL the GraphQL client uses; its "/query"
// suffix is trimmed to find the plugin base), authenticated with token.
func NewGitPluginFS(serverURL, token string) *GitPluginFS {
	return &GitPluginFS{
		base:  pluginBase(serverURL),
		token: token,
		http:  &http.Client{Timeout: 60 * time.Second},
	}
}

// pluginBase derives the server origin from a GraphQL endpoint URL by trimming a
// trailing "/query".
func pluginBase(serverURL string) string {
	return strings.TrimSuffix(strings.TrimSuffix(serverURL, "/"), "/query")
}

func (g *GitPluginFS) Changes() *core.Publisher[files.FSChange] { return &g.changes }

// SubscribeError registers fn for FS operation failures. The FileBrowser drives
// its error banner off this.
func (g *GitPluginFS) SubscribeError(fn func(error)) func() { return g.errs.Subscribe(fn) }

// Worktree returns the draft the FS currently writes to ("" = default branch).
func (g *GitPluginFS) Worktree() files.Ref {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.worktree
}

// SetWorktree pins the worktree writes (and ref-less reads) target. Selecting a
// ref in the explorer should call this so edits land in the viewed draft.
func (g *GitPluginFS) SetWorktree(ref files.Ref) {
	g.mu.Lock()
	g.worktree = ref
	g.mu.Unlock()
}

// Poll drains callbacks queued by completed background ops. Called on the UI
// goroutine each frame by a bound FileExplorer (data.Poller).
func (g *GitPluginFS) Poll() {
	g.mu.Lock()
	q := g.pending
	g.pending = nil
	g.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (g *GitPluginFS) enqueue(fn func()) {
	g.mu.Lock()
	g.pending = append(g.pending, fn)
	g.mu.Unlock()
}

// refOr returns the worktree to use: the explicit ref when non-empty, else the
// FS's current draft.
func (g *GitPluginFS) refOr(ref files.Ref) string {
	if ref != "" {
		return string(ref)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return string(g.worktree)
}

// ---- files.FS ----------------------------------------------------------------

func (g *GitPluginFS) ReadDir(p string, ref files.Ref, done func([]files.FileEntry, error)) {
	wt := g.refOr(ref)
	gp := gitPath(p)
	go func() {
		raw, err := g.call("readdir", map[string]any{"worktree": wt, "path": gp})
		if err != nil {
			g.failEntries(done, err)
			return
		}
		var out struct {
			Entries []struct {
				Name  string `json:"name"`
				IsDir bool   `json:"isDir"`
				Size  int64  `json:"size"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			g.failEntries(done, err)
			return
		}
		entries := make([]files.FileEntry, 0, len(out.Entries))
		for _, e := range out.Entries {
			entries = append(entries, files.FileEntry{
				Path: gitFSPath(p, e.Name), Name: e.Name, IsDir: e.IsDir, Size: e.Size,
			})
		}
		g.enqueue(func() { done(entries, nil) })
	}()
}

func (g *GitPluginFS) ReadFile(p string, ref files.Ref, done func([]byte, error)) {
	wt := g.refOr(ref)
	gp := gitPath(p)
	go func() {
		raw, err := g.call("read", map[string]any{"worktree": wt, "path": gp})
		if err != nil {
			g.failBytesGit(done, err)
			return
		}
		var out struct {
			ContentB64 string `json:"content_b64"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			g.failBytesGit(done, err)
			return
		}
		data, err := base64.StdEncoding.DecodeString(out.ContentB64)
		g.enqueue(func() {
			if err != nil {
				g.errs.Publish(err)
			}
			done(data, err)
		})
	}()
}

func (g *GitPluginFS) WriteFile(p string, data []byte, done func(error)) {
	gp := gitPath(p)
	go func() {
		raw, err := g.call("write", map[string]any{
			"worktree":    string(g.Worktree()),
			"path":        gp,
			"content_b64": base64.StdEncoding.EncodeToString(data),
			"message":     "Update " + path.Base(gp),
		})
		if err != nil {
			g.fail(done, err)
			return
		}
		var out struct {
			Worktree string `json:"worktree"`
		}
		_ = json.Unmarshal(raw, &out)
		g.enqueue(func() {
			// A write off the default branch forks a draft worktree; ride it for
			// subsequent edits so they accumulate in one draft.
			if out.Worktree != "" {
				g.mu.Lock()
				g.worktree = files.Ref(out.Worktree)
				g.mu.Unlock()
			}
			done(nil)
			g.changes.Publish(files.FSChange{Kind: files.FSChangeWrite, Path: p})
		})
	}()
}

// Mkdir is a no-op: git has no empty directories — a folder materialises when a
// file is written beneath it.
func (g *GitPluginFS) Mkdir(p string, done func(error)) { done(nil) }

func (g *GitPluginFS) Remove(p string, done func(error)) {
	gp := gitPath(p)
	go func() {
		_, err := g.call("remove", map[string]any{"worktree": string(g.Worktree()), "path": gp})
		g.enqueue(func() {
			if err != nil {
				done(err)
				g.errs.Publish(err)
				return
			}
			done(nil)
			g.changes.Publish(files.FSChange{Kind: files.FSChangeRemove, Path: p})
		})
	}()
}

func (g *GitPluginFS) Rename(oldPath, newPath string, done func(error)) {
	go func() {
		_, err := g.call("rename", map[string]any{
			"worktree": string(g.Worktree()), "oldPath": gitPath(oldPath), "newPath": gitPath(newPath),
		})
		g.enqueue(func() {
			if err != nil {
				done(err)
				g.errs.Publish(err)
				return
			}
			done(nil)
			g.changes.Publish(files.FSChange{Kind: files.FSChangeReload, Path: ""})
		})
	}()
}

// ---- files.Refser ------------------------------------------------------------

// Refs lists the selectable refs: the default branch ("") first, then each draft
// worktree id. Implements files.Refser so a host can populate a worktree picker.
func (g *GitPluginFS) Refs(_ string, done func([]files.Ref, error)) {
	go func() {
		raw, err := g.call("worktrees.list", map[string]any{})
		if err != nil {
			g.enqueue(func() { done(nil, err); g.errs.Publish(err) })
			return
		}
		var out struct {
			Worktrees []struct {
				ID string `json:"id"`
			} `json:"worktrees"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			g.enqueue(func() { done(nil, err); g.errs.Publish(err) })
			return
		}
		refs := make([]files.Ref, 0, len(out.Worktrees)+1)
		refs = append(refs, files.Ref("")) // the default branch
		for _, w := range out.Worktrees {
			refs = append(refs, files.Ref(w.ID))
		}
		g.enqueue(func() { done(refs, nil) })
	}()
}

// ---- transport ---------------------------------------------------------------

// call POSTs req as JSON to /plugin/git.<op> and returns the raw response body.
func (g *GitPluginFS) call(op string, req map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequest(http.MethodPost, g.base+"/plugin/git."+op, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if g.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := g.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("git.%s: %s: %s", op, resp.Status, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

func (g *GitPluginFS) fail(done func(error), err error) {
	g.enqueue(func() { done(err); g.errs.Publish(err) })
}

func (g *GitPluginFS) failEntries(done func([]files.FileEntry, error), err error) {
	g.enqueue(func() { done(nil, err); g.errs.Publish(err) })
}

func (g *GitPluginFS) failBytesGit(done func([]byte, error), err error) {
	g.enqueue(func() { done(nil, err); g.errs.Publish(err) })
}

// ---- path helpers ------------------------------------------------------------

// gitPath converts an FS path ("/", "/docs/x.md") to a repo-relative path
// ("", "docs/x.md") the plugin expects.
func gitPath(p string) string {
	return strings.TrimPrefix(normalizeFS(p), "/")
}

// gitFSPath builds the FS path of a readdir entry named name inside FS dir p.
func gitFSPath(dir, name string) string {
	d := normalizeFS(dir)
	if d == "/" {
		return "/" + name
	}
	return d + "/" + name
}
