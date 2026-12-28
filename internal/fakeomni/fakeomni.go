package fakeomni

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Server is the repository and an http.Handler for its plugin calls. Any goroutine may
// use it.
type Server struct {
	mu      sync.Mutex
	blobs   map[string][]byte
	commits map[string]*commit
	trunk   string
	drafts  map[string]*draft
	fail    func(op, token string) (status int, code, message string)
	calls   []string
}

type commit struct {
	tree   map[string]string // version by path
	parent []string
	n      int // how many commits there were before it
	// subject is the first line of its message, "" for commits that a test makes.
	subject string
}

type draft struct {
	head, name, creator string
	updated             time.Time
}

// New returns a server whose main version has files, content by path.
func New(files map[string]string) *Server {
	s := &Server{blobs: map[string][]byte{}, commits: map[string]*commit{}, drafts: map[string]*draft{}}
	tree := map[string]string{}
	for p, text := range files {
		tree[p] = s.blob([]byte(text))
	}
	s.trunk = s.add(tree)
	return s
}

// Fail has fn decide the answer to each call before it is carried out: a status of 0
// lets it pass, one below 0 breaks the connection. nil ends that.
func (s *Server) Fail(fn func(op, token string) (status int, code, message string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fn
}

// Offline breaks every connection, or ends that.
func (s *Server) Offline(yes bool) {
	if !yes {
		s.Fail(nil)
		return
	}
	s.Fail(func(string, string) (int, string, string) { return -1, "", "" })
}

// Files is the content of a draft, "" for the main version; nil for no such draft.
func (s *Server) Files(id string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.head(id)
	if h == "" {
		return nil
	}
	out := map[string]string{}
	for p, v := range s.commits[h].tree {
		out[p] = string(s.blobs[v])
	}
	return out
}

// Drafts lists the ids of the drafts in order.
func (s *Server) Drafts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.drafts))
}

// Calls lists the calls that came in, by the plugin's handler.
func (s *Server) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// Push is a commit by somebody else to a draft, "" for the main version. A draft that is
// not there is started by it. An empty content removes the file.
func (s *Server) Push(id string, files map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.head(id)
	if h == "" {
		h = s.trunk
		s.drafts[id] = &draft{name: "Draft " + id, creator: "bea@example.com"}
	}
	tree := maps.Clone(s.commits[h].tree)
	for p, text := range files {
		if text == "" {
			delete(tree, p)
		} else {
			tree[p] = s.blob([]byte(text))
		}
	}
	s.set(id, s.add(tree, h))
}

// Discard deletes a draft, as somebody else would.
func (s *Server) Discard(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.drafts, id)
}

func (s *Server) set(id, head string) {
	if id == "" {
		s.trunk = head
		return
	}
	s.drafts[id].head, s.drafts[id].updated = head, time.Now().UTC()
}

func (s *Server) head(id string) string {
	if id == "" {
		return s.trunk
	}
	if d := s.drafts[id]; d != nil {
		return d.head
	}
	return ""
}

// blob keeps b under git's id for it.
func (s *Server) blob(b []byte) string {
	sum := sha1.Sum(append(fmt.Appendf(nil, "blob %d\x00", len(b)), b...))
	v := hex.EncodeToString(sum[:])
	s.blobs[v] = slices.Clone(b)
	return v
}

func (s *Server) add(tree map[string]string, parent ...string) string {
	sum := sha1.Sum(fmt.Appendf(nil, "commit %d", len(s.commits)))
	id := hex.EncodeToString(sum[:])
	s.commits[id] = &commit{tree: tree, parent: parent, n: len(s.commits)}
	return id
}

// base is the commit that b and a both come from.
func (s *Server) base(a, b string) string {
	of := map[string]bool{}
	for todo := []string{a}; len(todo) > 0; {
		c := todo[0]
		todo = append(todo[1:], s.commits[c].parent...)
		of[c] = true
	}
	for todo := []string{b}; ; todo = append(todo[1:], s.commits[todo[0]].parent...) {
		if of[todo[0]] {
			return todo[0]
		}
	}
}

type conflict struct {
	Path  string `json:"path"`
	Base  string `json:"base_version"`
	Draft string `json:"draft_version"`
	Main  string `json:"trunk_version"`
}

func (s *Server) merge(head, main string) (map[string]string, []conflict) {
	tree, found := Merge(s.commits[s.base(main, head)].tree, s.commits[head].tree, s.commits[main].tree,
		func(v string) []byte { return s.blobs[v] }, s.blob)
	var conflicts []conflict
	for _, c := range found {
		conflicts = append(conflicts, conflict(c))
	}
	return tree, conflicts
}

func paths(trees ...map[string]string) []string {
	all := map[string]string{}
	for _, t := range trees {
		maps.Copy(all, t)
	}
	return slices.Sorted(maps.Keys(all))
}

// request is every field a call may have.
type request struct {
	Worktree   string   `json:"worktree"`
	Prefix     string   `json:"prefix"`
	Versions   []string `json:"versions"`
	DraftName  string   `json:"draft_name"`
	ExpectHead string   `json:"expect_head"`
	ExpectMain string   `json:"expect_trunk"`
	Commit     string   `json:"commit"`
	MergeTrunk string   `json:"merge_trunk"`
	Message    string   `json:"message"`
	Path       string   `json:"path"`
	Limit      int      `json:"limit"`
	Ops        []struct {
		Op      string `json:"op"`
		Path    string `json:"path"`
		Content string `json:"content_b64"`
		Base    string `json:"base"`
	} `json:"ops"`
}

// refusal is an error of the plugin's own.
type refusal string

func (r refusal) Error() string { return string(r) }

// ServeHTTP answers POST /plugin/git.<call>, and 503 to any other plugin's, in the way
// of omni.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	op := strings.TrimPrefix(r.URL.Path, "/plugin/")
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var in request
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, op)
	if s.fail != nil {
		status, code, message := s.fail(op, token)
		if status < 0 {
			panic(http.ErrAbortHandler)
		}
		if status != 0 {
			answerError(w, status, code, message)
			return
		}
	}
	serve := map[string]func(request) (any, error){
		"git.ls": s.ls, "git.read_many": s.readMany, "git.changes": s.changes, "git.commit": s.commit,
		"git.drafts.list": s.listDrafts, "git.worktrees.delete": s.delete, "git.publish": s.publish,
		"git.contains": s.contains, "git.log": s.log,
	}[op]
	if serve == nil {
		answerError(w, http.StatusServiceUnavailable, "", fmt.Sprintf("no plugin registered for %q", op))
		return
	}
	out, err := serve(in)
	if err != nil {
		answerError(w, http.StatusBadGateway, "HANDLER_ERROR", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func answerError(w http.ResponseWriter, status int, code, message string) {
	if code == "" {
		http.Error(w, message, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": message})
}

func (s *Server) at(id string) (string, error) {
	h := s.head(id)
	if h == "" {
		return "", refusal(fmt.Sprintf("unknown worktree %q", id))
	}
	return h, nil
}

func (s *Server) ls(in request) (any, error) {
	h, err := s.at(in.Worktree)
	if err != nil {
		return nil, err
	}
	tree := s.commits[h].tree
	files := []map[string]any{}
	for _, p := range paths(tree) {
		if strings.HasPrefix(p, in.Prefix) {
			files = append(files, map[string]any{"path": p, "version": tree[p], "size": len(s.blobs[tree[p]])})
		}
	}
	return map[string]any{"head": h, "files": files}, nil
}

func (s *Server) readMany(in request) (any, error) {
	files := map[string]string{}
	for _, v := range in.Versions {
		b, ok := s.blobs[v]
		if !ok {
			return nil, refusal("unknown version " + v)
		}
		files[v] = base64.StdEncoding.EncodeToString(b)
	}
	return map[string]any{"files": files}, nil
}

func (s *Server) changes(in request) (any, error) {
	h, err := s.at(in.Worktree)
	if err != nil {
		return nil, err
	}
	b, d := s.commits[s.base(s.trunk, h)].tree, s.commits[h].tree
	files := []map[string]string{}
	for _, p := range paths(b, d) {
		if b[p] != d[p] {
			files = append(files, map[string]string{"path": p, "version": d[p], "old_version": b[p]})
		}
	}
	return map[string]any{"files": files}, nil
}

func (s *Server) commit(in request) (any, error) {
	h, err := s.at(in.Worktree)
	if err != nil {
		return nil, err
	}
	if in.ExpectHead != "" && in.ExpectHead != h {
		return map[string]any{"status": "moved"}, nil
	}
	tree := maps.Clone(s.commits[h].tree)
	named := map[string]bool{}
	for _, o := range in.Ops {
		if tree[o.Path] != o.Base {
			return map[string]any{"status": "stale"}, nil
		}
		named[o.Path] = true
	}
	parent := []string{h}
	if in.MergeTrunk != "" {
		merged, conflicts := s.merge(h, in.MergeTrunk)
		if slices.ContainsFunc(conflicts, func(c conflict) bool { return !named[c.Path] }) {
			return map[string]any{"status": "conflict", "trunk": in.MergeTrunk, "files": conflicts}, nil
		}
		tree, parent = merged, append(parent, in.MergeTrunk)
	}
	versions := map[string]string{}
	for _, o := range in.Ops {
		if o.Op == "remove" {
			delete(tree, o.Path)
			versions[o.Path] = ""
			continue
		}
		b, err := base64.StdEncoding.DecodeString(o.Content)
		if err != nil {
			return nil, refusal(err.Error())
		}
		tree[o.Path] = s.blob(b)
		versions[o.Path] = tree[o.Path]
	}
	id := in.Worktree
	if id == "" {
		id = in.DraftName
		for i := 2; s.drafts[id] != nil; i++ {
			id = fmt.Sprintf("%s-%d", in.DraftName, i)
		}
		s.drafts[id] = &draft{name: in.DraftName, creator: "ann@example.com"}
	}
	s.set(id, s.add(tree, parent...))
	s.commits[s.head(id)].subject, _, _ = strings.Cut(in.Message, "\n")
	return map[string]any{"status": "committed", "worktree": id, "commit": s.head(id), "versions": versions}, nil
}

func (s *Server) listDrafts(request) (any, error) {
	drafts := []map[string]any{}
	for _, id := range slices.Sorted(maps.Keys(s.drafts)) {
		d := s.drafts[id]
		drafts = append(drafts, map[string]any{"id": id, "updated": d.updated, "ahead": 1,
			"details": map[string]string{"name": d.name, "creator": d.creator}})
	}
	return map[string]any{"drafts": drafts}, nil
}

func (s *Server) delete(in request) (any, error) {
	if in.Worktree == "" {
		return nil, refusal("the main version is no draft")
	}
	h, err := s.at(in.Worktree)
	if err != nil {
		return nil, err
	}
	if in.ExpectHead != "" && in.ExpectHead != h {
		return map[string]any{"status": "moved", "head": h}, nil
	}
	delete(s.drafts, in.Worktree)
	return map[string]any{"ok": true, "status": "deleted"}, nil
}

func (s *Server) contains(in request) (any, error) {
	status := "not_contained"
	switch {
	case s.commits[in.Commit] == nil:
		status = "unknown"
	case s.base(s.trunk, in.Commit) == in.Commit:
		status = "contained"
	}
	return map[string]any{"status": status, "trunk": s.trunk}, nil
}

// log is git log of a path, "." for all of them: of a merge that is the same as one side
// there, only that side is followed.
func (s *Server) log(in request) (any, error) {
	h, err := s.at(in.Worktree)
	if err != nil {
		return nil, err
	}
	at := func(id string) map[string]string {
		tree := maps.Clone(s.commits[id].tree)
		maps.DeleteFunc(tree, func(p, _ string) bool {
			return in.Path != "." && p != in.Path && !strings.HasPrefix(p, in.Path+"/")
		})
		return tree
	}
	history := []map[string]any{}
	limit := min(max(in.Limit, 1), 100)
	seen := map[string]bool{}
	for todo := []string{h}; len(todo) > 0 && len(history) < limit; {
		id := slices.MaxFunc(todo, func(a, b string) int { return s.commits[a].n - s.commits[b].n })
		todo = slices.DeleteFunc(todo, func(o string) bool { return o == id })
		if seen[id] {
			continue
		}
		seen[id] = true
		c := s.commits[id]
		if i := slices.IndexFunc(c.parent, func(p string) bool { return maps.Equal(at(p), at(id)) }); i >= 0 {
			todo = append(todo, c.parent[i])
			continue
		}
		if todo = append(todo, c.parent...); len(c.parent) > 0 || len(at(id)) > 0 {
			history = append(history, map[string]any{"sha": id, "message": c.subject})
		}
	}
	return map[string]any{"history": history}, nil
}

func (s *Server) publish(in request) (any, error) {
	h, err := s.at(in.Worktree)
	if err != nil {
		return nil, err
	}
	if in.ExpectHead != h {
		return map[string]any{"status": "moved"}, nil
	}
	if in.ExpectMain != "" && in.ExpectMain != s.trunk {
		return map[string]any{"status": "trunk_moved", "trunk": s.trunk}, nil
	}
	tree, conflicts := s.merge(h, s.trunk)
	if len(conflicts) > 0 {
		return map[string]any{"status": "conflict", "trunk": s.trunk, "files": conflicts}, nil
	}
	s.trunk = s.add(tree, s.trunk, h)
	delete(s.drafts, in.Worktree)
	return map[string]any{"status": "published"}, nil
}
