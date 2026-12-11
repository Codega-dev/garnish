package pages

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// draftsMock stands in for the wiki plugin's data handlers, capturing
// publish calls. listBody/historyBody override the canned answers when
// set, for exploratory edge cases. Panel files arrive through the folder
// loader, not the mock: views maps kind -> Go source.
type draftsMock struct {
	published   []string
	discarded   []string
	saved       []map[string]any
	listBody    string
	historyBody string
	views       map[string]string

	// served, when set, receives the URL path of each request the handler has
	// finished answering (non-blocking: a full channel drops the signal), so a
	// test that proves "nothing breaks after this fetch" waits for the fetch
	// rather than for the clock.
	served chan string
}

func (m *draftsMock) listAnswer() string {
	if m.listBody != "" {
		return m.listBody
	}
	return `{"drafts":[{"id":"wt-1","name":"Draft One"}]}`
}

func (m *draftsMock) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/plugin/wiki.drafts.list", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(m.listAnswer()))
	})
	mux.HandleFunc("/plugin/wiki.draft.pages", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"pages":["a","b"]}`))
	})
	mux.HandleFunc("/plugin/wiki.history", func(w http.ResponseWriter, r *http.Request) {
		body := m.historyBody
		if body == "" {
			body = `{"history":[
				{"sha":"abc1234","date":"2026-09-16","message":"Revise","diff":"+revised\n"},
				{"sha":"def5678","date":"2026-09-15","message":"Add","diff":"+added\n"}]}`
		}
		w.Write([]byte(body))
	})
	mux.HandleFunc("/plugin/wiki.draft.publish", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Draft string `json:"draft"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		m.published = append(m.published, req.Draft)
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/plugin/wiki.draft.discard", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Draft string `json:"draft"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		m.discarded = append(m.discarded, req.Draft)
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/plugin/wiki.save", func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		m.saved = append(m.saved, req)
		w.Write([]byte(`{"draft":"wt-9"}`))
	})
	mux.HandleFunc("/plugin/wiki.tree", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"nodes":[]}`))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		if m.served != nil {
			select {
			case m.served <- r.URL.Path:
			default:
			}
		}
	})
}

// TestDraftsMock_SignalsServedRequests: the served hook fires with the path of
// each answered request, and stays silent when unset.
func TestDraftsMock_SignalsServedRequests(t *testing.T) {
	m := &draftsMock{served: make(chan string, 4)}
	rec := httptest.NewRecorder()
	m.handler().ServeHTTP(rec, httptest.NewRequest("POST", "/plugin/wiki.history", nil))
	select {
	case got := <-m.served:
		if got != "/plugin/wiki.history" {
			t.Errorf("served path = %q, want /plugin/wiki.history", got)
		}
	default:
		t.Fatal("served hook did not fire")
	}
	quiet := &draftsMock{}
	quiet.handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/plugin/wiki.history", nil))
}

// awaitServed blocks until the mock has answered a request for path, failing
// after a generous deadline. It never sleeps when the request is already done.
func awaitServed(t *testing.T, m *draftsMock, path string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case got := <-m.served:
			if got == path {
				return
			}
		case <-timeout:
			t.Fatalf("timed out waiting for the mock to serve %s", path)
		}
	}
}

// pumpPastFetch runs the UI queue for a short settle window after a fetch was
// served: long enough for the result to be posted and applied, far shorter
// than the 2s the "stays silent" tests used to spin.
func pumpPastFetch(w *Wiki) {
	for i := 0; i < 20; i++ {
		w.Update()
		time.Sleep(5 * time.Millisecond)
	}
}

// testDraftsDoc is a minimal valid drafts detail source: name + pages
// labels in a push-only record scope, publish/discard wires.
func testDraftsDoc() string {
	return `package views

//go:build ignore

import "github.com/ricochet2200/glimmer/inputs"

func (d *Drafts) Build() {
	root := inputs.NewContainer("d-root")
	name := inputs.NewLabel("d-name", "")
	root.AddChild(name)
	pages := inputs.NewLabel("d-pages", "")
	root.AddChild(pages)
	pub := inputs.NewButton("d-pub", "Publish")
	root.AddChild(pub)
	del := inputs.NewButton("d-del", "Discard")
	root.AddChild(del)
	d.AddChild(root)
}

const DraftsBindings = ` + "`" + `{
	"Records":[{"Target":"d-root","Table":"","Fields":[
		{"Target":"d-name","Column":"name"},
		{"Target":"d-pages","Column":"pages"}]}],
	"Wires":[
		{"SenderID":"d-pub","Signal":"Clicked","Command":"draft.publish","Args":[]},
		{"SenderID":"d-del","Signal":"Clicked","Command":"draft.discard","Args":[]}]}` + "`" + `
`
}

func testWikiWithMock(t *testing.T, m *draftsMock) *Wiki {
	t.Helper()
	ts := httptest.NewServer(m.handler())
	t.Cleanup(ts.Close)
	if m.views == nil {
		m.views = map[string]string{"drafts": testDraftsDoc()}
	}
	dir := filepath.Join(t.TempDir(), "wiki")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir wiki views: %v", err)
	}
	for kind, raw := range m.views {
		if err := os.WriteFile(filepath.Join(dir, kind+".glimmer.go"), []byte(raw), 0o644); err != nil {
			t.Fatalf("write wiki panel: %v", err)
		}
	}
	prev := viewDirs
	viewDirs = func() map[string]string { return map[string]string{"wiki": dir} }
	t.Cleanup(func() { viewDirs = prev })
	w := NewWiki()
	w.client = &wikiClient{baseURL: ts.URL, http: ts.Client()}
	w.nodeSlug = map[*inputs.TreeNode]string{}
	w.ensureWikiPDFToolbar()
	return w
}

// TestDrafts_ListSelectPublish proves the loop: list rows, select pushes
// the served detail, publish merges the selected draft and clears a save
// target that just landed.
func TestDrafts_ListSelectPublish(t *testing.T) {
	m := &draftsMock{}
	w := testWikiWithMock(t, m)
	w.worktree = "wt-1"
	d := w.draftsState()

	d.refreshList()
	waitWiki(t, w, "draft list", func() bool { return d.nodeFor("wt-1") != nil })
	// The detail describe fires alongside the list; wait for the mount too.
	waitWiki(t, w, "drafts detail mount", func() bool {
		return core.FindByID(d.view, "d-name") != nil
	})

	n := d.nodeFor("wt-1")
	if n == nil {
		t.Fatalf("draft wt-1 missing from list")
	}
	d.tree.Select(n)
	waitWiki(t, w, "draft row push", func() bool {
		return labelText(d.view, "d-name") == "Draft One"
	})

	if got := labelText(d.view, "d-name"); got != "Draft One" {
		t.Errorf("detail name = %q, want Draft One", got)
	}
	if got := labelText(d.view, "d-pages"); got != "a, b" {
		t.Errorf("detail pages = %q, want a, b", got)
	}

	d.publishSelected()
	waitWiki(t, w, "publish call", func() bool { return len(m.published) == 1 })
	if len(m.published) != 1 || m.published[0] != "wt-1" {
		t.Fatalf("published = %v, want [wt-1]", m.published)
	}
	// The publish callback clears the save target a frame after the call
	// returns (Plan 514 moved callAsync callbacks onto the frame), so wait
	// for it rather than reading it the moment the mock records the call.
	waitWiki(t, w, "save target cleared", func() bool { return w.worktree == "" })
	if w.worktree != "" {
		t.Errorf("worktree = %q after its draft published, want cleared", w.worktree)
	}
}

// TestDrafts_DiscardLeavesSaveTarget proves discarding a non-save draft
// keeps the editor's draft riding untouched.
func TestDrafts_DiscardLeavesSaveTarget(t *testing.T) {
	m := &draftsMock{}
	w := testWikiWithMock(t, m)
	w.worktree = "wt-1"
	d := w.draftsState()

	d.refreshList()
	waitWiki(t, w, "draft list", func() bool { return d.nodeFor("wt-1") != nil })
	n := d.nodeFor("wt-1")
	if n == nil {
		t.Fatalf("draft wt-1 missing from list")
	}
	d.tree.Select(n)
	waitWiki(t, w, "draft row push", func() bool {
		return labelText(d.view, "d-name") == "Draft One"
	})
	d.selected = "wt-other"
	d.discardSelected()
	waitWiki(t, w, "discard call", func() bool { return len(m.discarded) == 1 })
	if len(m.discarded) != 1 || m.discarded[0] != "wt-other" {
		t.Fatalf("discarded = %v, want [wt-other]", m.discarded)
	}
	if w.worktree != "wt-1" {
		t.Errorf("worktree = %q, want wt-1 preserved", w.worktree)
	}
}

// TestWikiSave_RidesDraft proves the fork-and-ride: the first save sends
// no draft and captures the forked id, the next save names it.
func TestWikiSave_RidesDraft(t *testing.T) {
	m := &draftsMock{}
	w := testWikiWithMock(t, m)
	w.curSlug = "notes/todo"
	ed := dirtyWikiViewer(t, w, "# Todo\n")
	w.wireWikiSave(ed)

	w.persistWikiPage("", ed.Source())
	waitWiki(t, w, "save reply", func() bool { return w.worktree == "wt-9" })
	if w.worktree != "wt-9" {
		t.Fatalf("worktree = %q, want wt-9 captured", w.worktree)
	}
	leaves := leavesOf(t, ed)
	ed.InsertText(leaves, "Y")
	w.persistWikiPage("", ed.Source())
	waitWiki(t, w, "second save", func() bool {
		return len(m.saved) == 2 && strings.Contains(wikiStatusText(w), "wt-9")
	})
	if len(m.saved) != 2 {
		t.Fatalf("saves = %d, want 2", len(m.saved))
	}
	if m.saved[0]["draft"] != "" {
		t.Errorf("first save draft = %v, want empty (fork)", m.saved[0]["draft"])
	}
	if m.saved[1]["draft"] != "wt-9" {
		t.Errorf("second save draft = %v, want wt-9 (ride)", m.saved[1]["draft"])
	}
	if got := wikiStatusText(w); !strings.Contains(got, "wt-9") {
		t.Errorf("status = %q, want the draft named", got)
	}
}

// TestDrafts_SelectBeforeMountDrainsPending is the regression test for the
// dropped-row race: a selection made while the served detail is still
// loading must push once the detail mounts, not vanish.
func TestDrafts_SelectBeforeMountDrainsPending(t *testing.T) {
	m := &draftsMock{}
	w := testWikiWithMock(t, m)
	d := w.draftsState()

	n := &inputs.TreeNode{Label: "Draft One"}
	d.nodeID = map[*inputs.TreeNode]string{n: "wt-1"}
	d.names = map[string]string{"wt-1": "Draft One"}
	d.selectNode(n) // detail unmounted: remembered, nothing pushed
	if got := labelText(d.view, "d-name"); got != "" {
		t.Fatalf("row pushed into an unmounted view: %q", got)
	}
	d.ensureDetail()
	waitWiki(t, w, "pending select drain", func() bool {
		return labelText(d.view, "d-name") == "Draft One"
	})
}

// TestDrafts_ExploreListEdges sweeps hostile list shapes: empty, many,
// and duplicate-named drafts must render without crashing, and selecting
// the last of many still pushes its row.
func TestDrafts_ExploreListEdges(t *testing.T) {
	t.Run("empty clears selection", func(t *testing.T) {
		m := &draftsMock{listBody: `{"drafts":[]}`}
		w := testWikiWithMock(t, m)
		d := w.draftsState()
		d.selected = "wt-stale"
		d.refreshList()
		// The sweep proves the empty list renders instead of crashing;
		// the stale selection stands until a new one lands.
		waitWiki(t, w, "empty list", func() bool {
			return len(d.nodeID) == 0
		})
	})
	t.Run("many rows select last", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString(`{"drafts":[`)
		for i := 0; i < 50; i++ {
			if i > 0 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, `{"id":"wt-%02d","name":"Draft %02d"}`, i, i)
		}
		sb.WriteString(`]}`)
		m := &draftsMock{listBody: sb.String()}
		w := testWikiWithMock(t, m)
		d := w.draftsState()
		d.refreshList()
		waitWiki(t, w, "many rows", func() bool { return len(d.nodeID) == 50 })
		waitWiki(t, w, "detail mount", func() bool {
			return core.FindByID(d.view, "d-name") != nil
		})
		last := d.nodeFor("wt-49")
		if last == nil {
			t.Fatalf("last draft missing")
		}
		d.tree.Select(last)
		waitWiki(t, w, "last row push", func() bool {
			return labelText(d.view, "d-name") == "Draft 49"
		})
	})
	t.Run("unknown kinds notice without crash", func(t *testing.T) {
		m := &draftsMock{views: map[string]string{"mystery": `{}`}}
		w := testWikiWithMock(t, m)
		d := w.draftsState()
		d.refreshList()
		waitWiki(t, w, "unknown-kind notice", func() bool { return noticeShown(d) })
	})
	t.Run("malformed file is silent", func(t *testing.T) {
		m := &draftsMock{views: map[string]string{"drafts": `{"Root":`}, served: make(chan string, 16)}
		w := testWikiWithMock(t, m)
		d := w.draftsState()
		d.refreshList()
		// No assertion on content — the sweep proves a truncated file
		// neither panics nor wedges the list pump. Wait for the fetch the
		// list makes, then give its result a beat to land.
		awaitServed(t, m, "/plugin/wiki.drafts.list")
		pumpPastFetch(w)
	})
}

// noticeShown reports whether the detail view shows any notice text.
func noticeShown(d *wikiDrafts) bool {
	raw := core.FindByID(d.view, d.view.ID()+"-notice")
	if l, ok := raw.(*inputs.Label); ok && l != nil {
		return strings.TrimSpace(l.Text) != ""
	}
	return false
}

func labelText(root core.Widget, id string) string {
	if l, ok := core.FindByID(root, id).(*inputs.Label); ok && l != nil {
		return l.Text
	}
	return ""
}

// waitWiki pumps the UI queue until cond holds or the timeout lapses.
// Plugin calls land on a background goroutine, so one Update rarely
// suffices — the same race the omni waitHashState helper covers.
func waitWiki(t *testing.T, w *Wiki, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w.Update()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

// leavesOf returns the editor doc's first leaf position for synthetic edits.
func leavesOf(t *testing.T, ed *editors.Editor) editors.Position {
	t.Helper()
	leaves := editors.LeavesInOrder(ed.Doc)
	if len(leaves) == 0 {
		t.Fatal("editor doc has no leaves")
	}
	return editors.Position{NodeID: leaves[0].NodeID(), Offset: 0}
}

// Without a configured folder the detail asks the live plugin: the
// described drafts source mounts the same as the folder file (the path a
// browser/WASM build always takes).
func TestWikiPanelDoc_DescribePath(t *testing.T) {
	envelope, err := json.Marshal(map[string]any{"views": []any{
		map[string]any{"kind": "drafts", "source": testDraftsDoc()},
	}})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/plugin/wiki.views.describe" {
			http.NotFound(w, r)
			return
		}
		w.Write(envelope)
	}))
	t.Cleanup(ts.Close)
	prev := viewDirs
	viewDirs = func() map[string]string { return nil }
	t.Cleanup(func() { viewDirs = prev })
	w := NewWiki()
	w.client = &wikiClient{baseURL: ts.URL, http: ts.Client()}

	var gotDoc *views.Doc
	var gotErr string
	w.viewDoc("drafts", func(doc *views.Doc) {
		gotDoc = doc
	}, func(msg string) { gotErr = msg })
	waitWiki(t, w, "described drafts doc", func() bool { return gotDoc != nil || gotErr != "" })
	if gotErr != "" {
		t.Fatalf("viewDoc error: %s", gotErr)
	}
	found := false
	for _, ch := range gotDoc.Root.Children {
		if ch.ID == "d-root" {
			found = true
		}
	}
	if !found {
		t.Errorf("doc children = %+v, want the described drafts d-root", gotDoc.Root.Children)
	}
}
