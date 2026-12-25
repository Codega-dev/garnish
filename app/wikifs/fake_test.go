package wikifs

import (
	"crypto/sha1" //nolint:gosec // git blob ids
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/files"
)

// fake is the wiki plugin over in-memory branches, answering in the plugin's
// own JSON shapes (plugins/wiki: pageResponse, saveOutcome, PageNode,
// draftRow) and the server's {code, message} 502 for a handler error.
type fake struct {
	mu       sync.Mutex
	url      string
	branches map[string]map[string]string // draft ("" trunk) → path → source
	log      []request
	// hold, when set, runs after the answer is computed and before it is sent.
	hold func(op string, req map[string]any)
	// answer, when set, may replace an answer; ok false means handle normally.
	answer func(op string, req map[string]any) (status int, body any, ok bool)
	token  string
	// old answers as a plugin did before its tree named folder pages and a
	// missing page had a code.
	old bool
	// images are the files wiki.image.read finds, by repo path.
	images map[string][]byte
	// header, when set, sees each call's headers.
	header func(op string, h http.Header)
}

type request struct {
	op  string
	req map[string]any
}

func version(s string) string {
	return fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(s), s))) //nolint:gosec // git blob id
}

func newFake(t *testing.T, trunk map[string]string) *fake {
	t.Helper()
	f := &fake{branches: map[string]map[string]string{"": trunk, "d1": maps.Clone(trunk)}, token: "tok"}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	f.url = srv.URL
	t.Cleanup(srv.Close)
	return f
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	if p, ok := strings.CutPrefix(r.URL.Path, "/blob/"); ok {
		f.mu.Lock()
		defer f.mu.Unlock()
		_, _ = w.Write(f.images[p])
		return
	}
	op := strings.TrimPrefix(r.URL.Path, "/plugin/wiki.")
	raw, _ := io.ReadAll(r.Body)
	req := map[string]any{}
	_ = json.Unmarshal(raw, &req)
	f.mu.Lock()
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		f.mu.Unlock()
		http.Error(w, "not authorized to invoke wiki."+op, http.StatusForbidden)
		return
	}
	if r.URL.Path == "/query" {
		id := str(req["variables"].(map[string]any), "id")
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"filesDownloadURL": f.url + "/blob/" + id}})
		return
	}
	f.log = append(f.log, request{op, req})
	if f.header != nil {
		f.header(op, r.Header)
	}
	status, out, ok := 0, any(nil), false
	if f.answer != nil {
		status, out, ok = f.answer(op, req)
	}
	if !ok {
		status, out = f.handle(op, req)
	}
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		hold(op, req)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}

func refusal(msg string) (int, any) {
	return http.StatusBadGateway, map[string]string{"code": "", "message": msg}
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// front reads the fixture's title and hidden keys.
func front(src string) (title string, hidden bool) {
	for line := range strings.Lines(src) {
		line = strings.TrimRight(strings.TrimPrefix(line, "\ufeff"), "\r\n")
		if t, ok := strings.CutPrefix(line, "title: "); ok {
			title = t
		}
		hidden = hidden || line == "hidden: true"
	}
	return title, hidden
}

func (f *fake) handle(op string, req map[string]any) (int, any) {
	draft := str(req, "draft")
	branch, known := f.branches[draft]
	if !known && op != "drafts.list" && op != "refresh" {
		return refusal("wiki: unknown draft " + draft)
	}
	switch op {
	case "tree":
		out := map[string]any{"nodes": f.nodes(branch, "")}
		if page, title, hidden, _ := folderPage(branch, ""); page != "" && !f.old {
			out["root"] = map[string]any{"slug": strings.TrimSuffix(page, ".md"), "title": title, "hidden": hidden, "page": page}
		}
		return 200, out
	case "image.read":
		p := path.Join(path.Dir(str(req, "slug")), str(req, "ref"))
		if r := str(req, "ref"); strings.HasPrefix(r, "/") {
			p = "static" + r
		}
		if _, ok := f.images[p]; !ok {
			return 200, map[string]any{"path": p, "missing": true}
		}
		return 200, map[string]any{"path": p, "file_id": p}
	case "page":
		p := str(req, "path")
		src, ok := branch[p]
		if !ok {
			status, body := refusal("wiki: page not found: " + strings.TrimSuffix(p, ".md"))
			if !f.old {
				body = map[string]string{"code": "NOT_FOUND", "message": "wiki: page not found: " + p}
			}
			return status, body
		}
		title, hidden := front(src)
		return 200, map[string]any{"title": title, "body": src, "path": p, "source": src,
			"front_matter": "", "version": version(src), "head": "head-" + draft, "owner": "", "doc_version": "", "hidden": hidden}
	case "save_many":
		return f.saveMany(draft, branch, req)
	case "drafts.list":
		return 200, map[string]any{"drafts": []map[string]any{{"id": "d1", "name": "My draft", "creator": "a@x", "assignee": "",
			"created": "", "updated": "", "head": "h", "pages": []string{}, "errors": 0, "pushed": true, "signatures": nil}}}
	case "refresh":
		return 200, map[string]any{"ok": true}
	}
	return refusal("unknown " + op)
}

// folderPage is the page of folder dir ("" or "a/"): its _index.md, else its
// index.md, which is shadowed when both exist.
func folderPage(branch map[string]string, dir string) (page, title string, hidden bool, shadowed string) {
	for _, name := range []string{"_index.md", "index.md"} {
		src, ok := branch[dir+name]
		switch {
		case ok && page == "":
			page = dir + name
			title, hidden = front(src)
		case ok:
			shadowed = dir + name
		}
	}
	return page, title, hidden, shadowed
}

// nodes is the plugin's editor tree: folders carry their own page's slug and
// title, and entries sort by title.
func (f *fake) nodes(branch map[string]string, dir string) []map[string]any {
	var out []map[string]any
	dirs := map[string]bool{}
	for p, src := range branch {
		rest, ok := strings.CutPrefix(p, dir)
		if !ok || !strings.HasSuffix(p, ".md") {
			continue
		}
		if name, _, nested := strings.Cut(rest, "/"); nested {
			dirs[name] = true
			continue
		}
		if base := strings.TrimSuffix(rest, ".md"); base != "_index" && base != "index" {
			title, hidden := front(src)
			out = append(out, map[string]any{"slug": strings.TrimSuffix(p, ".md"), "title": title, "hidden": hidden})
		}
	}
	for name := range dirs {
		n := map[string]any{"slug": "", "title": name, "collapsed": true,
			"children": f.nodes(branch, dir+name+"/")}
		if page, title, hidden, shadowed := folderPage(branch, dir+name+"/"); page != "" {
			n["slug"], n["title"], n["hidden"] = strings.TrimSuffix(page, ".md"), title, hidden
			if !f.old {
				n["page"] = page
				if shadowed != "" {
					n["shadowed_page"] = shadowed
				}
			}
		}
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return strings.Compare(a["title"].(string), b["title"].(string)) })
	return out
}

func (f *fake) saveMany(draft string, branch map[string]string, req map[string]any) (int, any) {
	if draft == "" || str(req, "message") == "" {
		return refusal("wiki: save_many: bad request")
	}
	list := func(k string) []map[string]any {
		var out []map[string]any
		l, _ := req[k].([]any)
		for _, e := range l {
			out = append(out, e.(map[string]any))
		}
		return out
	}
	var stale []map[string]any
	for _, e := range append(list("files"), list("deletes")...) {
		p := str(e, "path")
		cur := ""
		if src, ok := branch[p]; ok {
			cur = version(src)
		}
		if base, sent := e["base_version"]; !sent || base != cur {
			stale = append(stale, map[string]any{"path": p, "base_version": base, "current_version": cur})
		}
	}
	if len(stale) > 0 {
		return 200, map[string]any{"status": "stale", "draft": draft, "stale": stale}
	}
	versions := map[string]string{}
	for _, e := range list("files") {
		branch[str(e, "path")] = str(e, "source")
		versions[str(e, "path")] = version(str(e, "source"))
	}
	for _, e := range list("deletes") {
		delete(branch, str(e, "path"))
		versions[str(e, "path")] = ""
	}
	return 200, map[string]any{"status": "saved", "draft": draft, "commit": "c1", "pushed": true, "versions": versions,
		"diagnostics": []map[string]any{{"path": "a.md", "findings": []map[string]any{{"severity": "warning", "message": "empty link",
			"code": "empty_link", "anchor": map[string]any{"kind": "link"}, "fixes": nil, "new": false}}}},
		"counts": map[string]int{"errors": 0, "warnings": 1, "new_errors": 0}}
}

func (f *fake) set(draft, p, src string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.branches[draft][p] = src
}

func (f *fake) branch(draft string) map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.branches[draft])
}

// requests returns the bodies sent to op.
func (f *fake) requests(op string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, r := range f.log {
		if r.op == op {
			out = append(out, r.req)
		}
	}
	return out
}

func (f *fake) with(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// gate holds the first answer to op that match accepts until release is called.
func (f *fake) gate(t *testing.T, op string, match func(map[string]any) bool) (reached <-chan struct{}, release func()) {
	t.Helper()
	in, out := make(chan struct{}), make(chan struct{})
	var once, rel sync.Once
	f.with(func() {
		f.hold = func(o string, req map[string]any) {
			if o != op || (match != nil && !match(req)) {
				return
			}
			first := false
			once.Do(func() { first = true })
			if first {
				close(in)
				<-out
			}
		}
	})
	release = func() { rel.Do(func() { close(out) }) }
	t.Cleanup(release)
	return in, release
}

const wait = 5 * time.Second

func pump(t *testing.T, w *WikiFS, what string, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, wait, what, w.Poll, cond)
}

// result collects one done call and fails a second.
type result[T any] struct {
	n   int
	v   T
	err error
}

func (r *result[T]) set(v T, err error) { r.n++; r.v, r.err = v, err }

func (r *result[T]) wait(t *testing.T, w *WikiFS) (T, error) {
	t.Helper()
	pump(t, w, "done", func() bool { return r.n > 0 })
	w.Poll()
	if r.n != 1 {
		t.Fatalf("done called %d times", r.n)
	}
	return r.v, r.err
}

func readDir(t *testing.T, w *WikiFS, p string, ref files.Ref) ([]files.FileEntry, error) {
	t.Helper()
	var r result[[]files.FileEntry]
	w.ReadDir(p, ref, r.set)
	return r.wait(t, w)
}

func readFile(t *testing.T, w *WikiFS, p string, ref files.Ref) (string, error) {
	t.Helper()
	var r result[[]byte]
	w.ReadFile(p, ref, r.set)
	b, err := r.wait(t, w)
	return string(b), err
}

func errOf(t *testing.T, w *WikiFS, call func(done func(error))) error {
	t.Helper()
	var r result[struct{}]
	call(func(err error) { r.set(struct{}{}, err) })
	_, err := r.wait(t, w)
	return err
}

func batch(t *testing.T, w *WikiFS, ops ...files.BatchOp) files.BatchResult {
	t.Helper()
	var r result[files.BatchResult]
	w.WriteBatch(ops, func(b files.BatchResult) { r.set(b, nil) })
	res, _ := r.wait(t, w)
	return res
}

// rows is a listing as "name|label" with a trailing / on folders and ~ on
// dimmed rows.
func rows(entries []files.FileEntry) string {
	var out []string
	for _, e := range entries {
		s := e.Name
		if e.IsDir {
			s += "/"
		}
		if e.Label != "" {
			s += "|" + e.Label
		}
		if e.Dimmed {
			s += "~"
		}
		if path.Base(e.Path) != e.Name {
			s += " BADPATH " + e.Path
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}
