package omniblocks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gqlsource"
	"example.com/omni/omnitable"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// --- shared fakes / helpers -------------------------------------------------

// fakeExec answers the canPerform probe with canned booleans, or an error to
// simulate a server predating the query.
type fakeExec struct {
	read, write bool
	err         error
}

func (f *fakeExec) Execute(context.Context, string, map[string]any) (json.RawMessage, error) {
	if f.err != nil {
		return nil, f.err
	}
	raw, _ := json.Marshal(map[string]bool{"read": f.read, "write": f.write})
	return raw, nil
}

func testDeps(endpoint string, exec gqlExecutor) deps {
	return deps{
		rpc:      newPluginClient(),
		exec:     exec,
		endpoint: endpoint,
		apiKeyFn: func() string { return "test-key" },
	}
}

// pump drives the embed widget's per-frame Update (which drains the UI-thread
// queue) until cond holds or the deadline passes.
func pump(t *testing.T, w *embedWidget, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w.Update()
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("pump: condition not reached before deadline")
}

// recordHost records CommitBody payloads like the editor-side host would.
type recordHost struct{ bodies []string }

func (h *recordHost) CommitBody(b string) { h.bodies = append(h.bodies, b) }

func (h *recordHost) FollowLink(string) {}

// gqlStub answers every POST with an empty GraphQL data payload so gqlsource
// activation is harmless in tests.
func gqlStub(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

const tableBody = "query: table\ntable: users\ncolumns: [email, name]\nfilter: {\"kind\": {\"_eq\": \"admin\"}}"

func buildTable(t *testing.T, exec gqlExecutor) *tableEmbed {
	t.Helper()
	srv := gqlStub(t)
	fe := build(tableBody, nil, testDeps(srv.URL, exec))
	e, ok := fe.(*tableEmbed)
	if !ok {
		t.Fatalf("build: got %T, want *tableEmbed", fe)
	}
	return e
}

// --- flat table -------------------------------------------------------------

func TestTableEmbedColumnsFromBlock(t *testing.T) {
	e := buildTable(t, &fakeExec{read: true})
	cols := e.tree.Columns()
	if len(cols) != 2 || cols[0].Title != "email" || cols[1].Title != "name" {
		t.Fatalf("columns = %+v, want [email name]", cols)
	}
	if e.src == nil {
		t.Fatal("table embed should be source-backed")
	}
	if got := e.ds.Fields(); len(got) != 2 || got[0] != "email" || got[1] != "name" {
		t.Errorf("dataset fields = %v, want [email name]", got)
	}
}

// TestTableEmbedInstallsSavedFilterStore: a bound table installs the
// saved-filter store for its omni table, so the picker lists the viewer's
// filters for that table.
func TestTableEmbedInstallsSavedFilterStore(t *testing.T) {
	e := buildTable(t, &fakeExec{read: true})
	if e.tree == nil {
		t.Fatal("table embed should be tree-backed")
	}
	if !e.tree.HasSavedFilterStore() {
		t.Error("table embed should install a saved-filter store")
	}
}

func TestTableEmbedWriteGatesAffordances(t *testing.T) {
	// write=false: read-only table, no mutator.
	ro := buildTable(t, &fakeExec{read: true, write: false})
	pump(t, ro.root, func() bool { return ro.permsKnown })
	if anyColumnEditor(ro.tree) || ro.tree.Insertable || ro.tree.Deletable || ro.tree.Mutator != nil {
		t.Error("write=false must not enable table edit affordances")
	}

	// write=true: editable with the dataset mutator installed.
	rw := buildTable(t, &fakeExec{read: true, write: true})
	pump(t, rw.root, func() bool { return rw.permsKnown })
	if !anyColumnEditor(rw.tree) || !rw.tree.Insertable || !rw.tree.Deletable {
		t.Error("write=true should give columns Editors and enable Insertable/Deletable")
	}
	if rw.tree.Mutator == nil {
		t.Error("write=true should install the dataset mutator")
	}
}

func TestTableEmbedConfigCommitRebinds(t *testing.T) {
	srv := gqlStub(t)
	host := &recordHost{}
	fe := build(tableBody, host, testDeps(srv.URL, &fakeExec{read: true}))
	e := fe.(*tableEmbed)
	pump(t, e.root, func() bool { return e.permsKnown })

	blk := e.blk
	blk.Columns = []string{"id", "email", "kind"}
	blk.Params = map[string]string{"table": "groups"}
	e.commitConfig(blk)

	if len(host.bodies) != 1 {
		t.Fatalf("CommitBody called %d times, want 1", len(host.bodies))
	}
	if e.Body() != host.bodies[0] {
		t.Errorf("Body() = %q, want the committed body", e.Body())
	}
	cols := e.tree.Columns()
	if len(cols) != 3 || cols[0].Title != "id" {
		t.Errorf("rebind should rebuild the tree columns: %+v", cols)
	}
	if e.root.content != core.Widget(e.tree) {
		t.Error("rebind must swap the new tree into the stable root widget")
	}
	if got, _ := e.ds.Op.(ops.TableQuery); got.Field != "groups" {
		t.Errorf("rebind dataset table = %q, want groups", got.Field)
	}
}

// --- hierarchy table --------------------------------------------------------

const hierBody = "query: table\ntable: requirements\ncolumns: [title, coverageState]\nhierarchy: parentId\nfilter: {\"component\": {\"_in\": [\"glimmer\"]}}"

// TestTableEmbedHierarchyMode: the hierarchy key switches the standard table
// embed to a nested, self-referential tree backed by a HierarchicalSource,
// with the expand/collapse affordance on and the write-gated mutator still
// installed (driven through e.mut, not the flat source).
func TestTableEmbedHierarchyMode(t *testing.T) {
	srv := gqlStub(t)
	fe := build(hierBody, nil, testDeps(srv.URL, &fakeExec{read: true, write: true}))
	e, ok := fe.(*tableEmbed)
	if !ok {
		t.Fatalf("build: got %T, want *tableEmbed", fe)
	}
	if e.tree.SuppressHierarchy {
		t.Error("hierarchy mode must show the expand/collapse hierarchy (SuppressHierarchy=false)")
	}
	if _, ok := e.tree.Source().(*gqlsource.HierarchicalSource); !ok {
		t.Errorf("hierarchy mode should bind a *HierarchicalSource, got %T", e.tree.Source())
	}
	if e.src != nil {
		t.Error("hierarchy mode must not build a flat Source (e.src should be nil)")
	}
	if e.mut == nil {
		t.Error("hierarchy mode must set the mutation source (e.mut)")
	}
	pump(t, e.root, func() bool { return e.permsKnown })
	if !anyColumnEditor(e.tree) || e.tree.Mutator == nil {
		t.Error("write=true should enable editing in hierarchy mode too")
	}
}

// A flat block leaves the tree flat and source-backed by the plain Source.
func TestTableEmbedFlatByDefault(t *testing.T) {
	e := buildTable(t, &fakeExec{read: true})
	if !e.tree.SuppressHierarchy {
		t.Error("a block without a hierarchy key must stay flat (SuppressHierarchy=true)")
	}
	if e.src == nil {
		t.Error("flat mode should be backed by a flat Source")
	}
}

// hierInsertBody is a hierarchy block that also declares insertDefaults, as
// the mci contextgen emits for a requirements table.
const hierInsertBody = "query: table\ntable: requirements\ncolumns: [title, coverageState]\n" +
	"hierarchy: parentId\ninsertDefaults: {\"component\": \"glimmer/inputs/alert\"}\n" +
	"filter: {\"component\": {\"_in\": [\"glimmer\", \"glimmer/inputs\", \"glimmer/inputs/alert\"]}}"

// TestTableEmbedInsertDefaultsParsed: the insertDefaults JSON is parsed onto
// the embed, and applyInsertDefaults stamps a new row without clobbering a
// value the user actually entered.
func TestTableEmbedInsertDefaultsParsed(t *testing.T) {
	srv := gqlStub(t)
	fe := build(hierInsertBody, nil, testDeps(srv.URL, &fakeExec{read: true, write: true}))
	e := fe.(*tableEmbed)
	if got := e.insertDefaults["component"]; got != "glimmer/inputs/alert" {
		t.Fatalf("insertDefaults[component] = %v, want glimmer/inputs/alert", got)
	}
	// A default fills an absent field but never overrides a user-entered one.
	fields := map[string]any{"title": "typed by user"}
	e.applyInsertDefaults(fields)
	if fields["component"] != "glimmer/inputs/alert" {
		t.Errorf("default component not stamped: %v", fields)
	}
	if fields["title"] != "typed by user" {
		t.Errorf("default overrode a user-entered value: %v", fields)
	}
}

// TestTableEmbedHierarchyRowMenuWired: in hierarchy mode with write access the
// row context menu (the "Add child row" affordance) is installed; a flat or
// read-only table leaves it nil (no dead control).
func TestTableEmbedHierarchyRowMenuWired(t *testing.T) {
	srv := gqlStub(t)

	rw := build(hierInsertBody, nil, testDeps(srv.URL, &fakeExec{read: true, write: true})).(*tableEmbed)
	pump(t, rw.root, func() bool { return rw.permsKnown })
	if !rw.tree.HasDesignerRowMenu() {
		t.Error("hierarchy + write should wire the row context menu (Add child row)")
	}

	ro := build(hierInsertBody, nil, testDeps(srv.URL, &fakeExec{read: true, write: false})).(*tableEmbed)
	pump(t, ro.root, func() bool { return ro.permsKnown })
	if ro.tree.HasDesignerRowMenu() {
		t.Error("read-only table must not offer the add-child row menu")
	}

	flat := buildTable(t, &fakeExec{read: true, write: true})
	pump(t, flat.root, func() bool { return flat.permsKnown })
	if flat.tree.HasDesignerRowMenu() {
		t.Error("flat table (no hierarchy) must not offer the add-child row menu")
	}
}

// TestSerializeBlockInsertDefaultsRoundTrip: a Configure-data commit keeps the
// insertDefaults key so new rows stay in scope after a re-bind.
func TestSerializeBlockInsertDefaultsRoundTrip(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":          "requirements",
			"hierarchy":      "parentId",
			"insertDefaults": `{"component": "glimmer/inputs/alert"}`,
			"filter":         `{"component": {"_in": ["glimmer"]}}`,
		},
	}
	body := serializeBlock(blk)
	if !strings.Contains(body, `insertDefaults: {"component": "glimmer/inputs/alert"}`) {
		t.Fatalf("serialized body dropped insertDefaults: %q", body)
	}
	back, err := omnitable.Parse(body)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if back.Params["insertDefaults"] != `{"component": "glimmer/inputs/alert"}` {
		t.Errorf("insertDefaults round-trip mismatch: %+v", back.Params)
	}
}

// TestSerializeBlockUnknownParamsRoundTrip: hand-authored keys the wizard
// cannot represent (computed:/actions: bindings for registry value
// functions) round-trip verbatim instead of being dropped on commit.
func TestSerializeBlockUnknownParamsRoundTrip(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":    "tickets",
			"computed": `{"label": {"func": "titleCase", "args": {"in": "title"}}}`,
			"actions":  `{"open": {"label": "Open", "kind": "dialog"}}`,
		},
	}
	body := serializeBlock(blk)
	for _, want := range []string{"computed:", "titleCase", "actions:", `"kind": "dialog"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("serialized body dropped unknown params, missing %q: %q", want, body)
		}
	}
	back, err := omnitable.Parse(body)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if back.Params["computed"] != blk.Params["computed"] {
		t.Errorf("computed round-trip mismatch: %q", back.Params["computed"])
	}
	if back.Params["actions"] != blk.Params["actions"] {
		t.Errorf("actions round-trip mismatch: %q", back.Params["actions"])
	}
}

// TestSerializeBlockSkipsBlankUnknowns: empty or whitespace unknown
// values are dropped — Parse ignores blank lines, so emitting them
// would not round-trip and only litters the body.
func TestSerializeBlockSkipsBlankUnknowns(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":    "tickets",
			"computed": "",
			"actions":  "   ",
		},
	}
	if body := serializeBlock(blk); strings.Contains(body, "computed") || strings.Contains(body, "actions") {
		t.Errorf("blank unknown params should be dropped: %q", body)
	}
}

// --- dispatch / serialization ----------------------------------------------

func TestBuildDispatchErrors(t *testing.T) {
	d := testDeps("http://127.0.0.1:0", &fakeExec{read: true})

	// A block that can't be understood at all stays a dead error embed. With
	// the bespoke requirements embed gone, `query: requirements` is now an
	// unknown kind — it fails loudly rather than rendering a stale embed.
	for _, tc := range []struct{ name, body string }{
		{"parse error", "not a key value"},
		{"unknown kind", "query: mystery"},
		{"stale requirements kind", "query: requirements\ncomponent: glimmer/inputs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fe := build(tc.body, nil, d)
			ee, ok := fe.(*errorEmbed)
			if !ok {
				t.Fatalf("got %T, want *errorEmbed", fe)
			}
			if ee.Body() != tc.body {
				t.Errorf("error embed must round-trip its body: got %q", ee.Body())
			}
			if ee.Widget() == nil {
				t.Error("error embed should expose its label widget")
			}
		})
	}

	// A well-formed `query: table` block that is merely unconfigured (missing
	// table/columns or invalid filter JSON) is NOT a dead error — it is a
	// configurable table embed whose gear can bind it in place.
	for _, tc := range []struct{ name, body string }{
		{"table without table param", "query: table"},
		{"table without columns", "query: table\ntable: users"},
		{"table with bad filter", "query: table\ntable: users\ncolumns: [a]\nfilter: not-json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fe := build(tc.body, nil, d)
			te, ok := fe.(*tableEmbed)
			if !ok {
				t.Fatalf("got %T, want *tableEmbed (configurable placeholder)", fe)
			}
			if te.configured() {
				t.Error("incomplete block: configured() must be false")
			}
			if te.Body() != tc.body {
				t.Errorf("embed must round-trip its body: got %q", te.Body())
			}
			if te.Widget() == nil {
				t.Error("placeholder embed should expose its widget")
			}
		})
	}
}

func TestSerializeBlockTableRoundTrip(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"email", "name"},
		Params: map[string]string{
			"table":  "users",
			"filter": `{"kind": {"_eq": "admin"}}`,
		},
	}
	body := serializeBlock(blk)
	want := "query: table\ntable: users\ncolumns: [email, name]\nfilter: {\"kind\": {\"_eq\": \"admin\"}}"
	if body != want {
		t.Fatalf("serialized body = %q, want %q", body, want)
	}
	back, err := omnitable.Parse(body)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if back.Params["table"] != "users" || back.Params["filter"] != blk.Params["filter"] {
		t.Errorf("round-trip params mismatch: %+v", back.Params)
	}
	if len(back.Columns) != 2 || back.Columns[0] != "email" || back.Columns[1] != "name" {
		t.Errorf("round-trip columns mismatch: %v", back.Columns)
	}
}

// TestSerializeBlockHierarchyRoundTrip: a wizard commit must not drop the
// hierarchy binding — the key round-trips through serialize→parse.
func TestSerializeBlockHierarchyRoundTrip(t *testing.T) {
	blk := omnitable.Block{
		Query:   "table",
		Columns: []string{"title"},
		Params: map[string]string{
			"table":     "requirements",
			"hierarchy": "parentId",
			"filter":    `{"component": {"_in": ["glimmer"]}}`,
		},
	}
	body := serializeBlock(blk)
	if !strings.Contains(body, "hierarchy: parentId") {
		t.Fatalf("serialized body dropped the hierarchy key: %q", body)
	}
	back, err := omnitable.Parse(body)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if back.Params["hierarchy"] != "parentId" {
		t.Errorf("hierarchy round-trip mismatch: %+v", back.Params)
	}
}

func TestPermsFallbackForServersPredatingCanPerform(t *testing.T) {
	p := fetchPerms(context.Background(), &fakeExec{err: errors.New(`Cannot query field "canPerform"`)}, "tickets")
	if !p.read || p.write {
		t.Errorf("canPerform error should fall back to read-only: got %+v", p)
	}
}

// anyColumnEditor reports whether any of the tree's columns has an Editor.
func anyColumnEditor(tree *inputs.Tree) bool {
	for _, c := range tree.Columns() {
		if c.Editor.Kind != inputs.EditNone {
			return true
		}
	}
	return false
}

// --- requirement edits go to mci -------------------------------------------

const reqHierBody = "query: table\ntable: requirements\ncolumns: [title, origin, coverageState]\n" +
	"hierarchy: parentId\ninsertDefaults: {\"component\": \"plugins/mci/admission\"}\n" +
	"filter: {\"component\": {\"_in\": [\"plugins\", \"plugins/mci\", \"plugins/mci/admission\"]}}"

const reqFlatBody = "query: table\ntable: requirements\ncolumns: [title, origin, coverageState]\n" +
	"insertDefaults: {\"component\": \"plugins/mci/admission\"}\n" +
	"filter: {\"component\": {\"_in\": [\"plugins\", \"plugins/mci\", \"plugins/mci/admission\"]}}"

type recordedPluginCall struct {
	handler string
	body    map[string]any
}

type recordingPlugin struct {
	mu    sync.Mutex
	calls []recordedPluginCall
	err   error
}

func (p *recordingPlugin) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	raw, _ := json.Marshal(body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	p.mu.Lock()
	p.calls = append(p.calls, recordedPluginCall{handler: handler, body: m})
	err := p.err
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return json.RawMessage(`{"row":{"ticket_id":"new-req"}}`), nil
}

func (p *recordingPlugin) recorded() []recordedPluginCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]recordedPluginCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *recordingPlugin) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

// gqlTestServer answers list queries with canned rows and records mutation
// documents so a test can assert edits either went to omni GraphQL or did not.
type gqlTestServer struct {
	url          string
	mu           sync.Mutex
	mutations    []string
	reads        int
	requirements []map[string]any
	users        []map[string]any
}

func startGQLServer(t *testing.T, requirements, users []map[string]any) *gqlTestServer {
	t.Helper()
	if requirements == nil {
		requirements = []map[string]any{}
	}
	if users == nil {
		users = []map[string]any{}
	}
	s := &gqlTestServer{requirements: requirements, users: users}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(raw, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "mutation") {
			s.mu.Lock()
			s.mutations = append(s.mutations, req.Query)
			s.mu.Unlock()
			data := map[string]any{}
			switch {
			case strings.Contains(req.Query, "createUsers"):
				data["createUsers"] = map[string]any{"id": "u-new"}
			case strings.Contains(req.Query, "updateUsers"):
				data["updateUsers"] = map[string]any{"id": "u1"}
			case strings.Contains(req.Query, "deleteUsers"):
				data["deleteUsers"] = true
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
			return
		}
		s.mu.Lock()
		s.reads++
		s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
			"requirements": s.requirements,
			"users":        s.users,
		}})
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

func (s *gqlTestServer) mutationList() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.mutations))
	copy(out, s.mutations)
	return out
}

func (s *gqlTestServer) readCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

func buildBlock(t *testing.T, body string, d deps) *tableEmbed {
	t.Helper()
	fe := build(body, nil, d)
	e, ok := fe.(*tableEmbed)
	if !ok {
		t.Fatalf("build: got %T, want *tableEmbed", fe)
	}
	return e
}

// pumpTree drives both the embed's UI queue and the tree's source poll until
// cond holds or the deadline passes.
func pumpTree(t *testing.T, e *tableEmbed, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		e.root.Update()
		if e.tree != nil {
			e.tree.Update()
		}
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	rootKids, visible := -1, -1
	if e.tree != nil {
		if r := e.tree.Root(); r != nil {
			rootKids = len(r.Children)
		}
		visible = len(e.tree.VisibleNodes())
	}
	t.Fatalf("pumpTree: condition not reached before deadline (rootKids=%d visible=%d)", rootKids, visible)
}

func nodeByKey(e *tableEmbed, key string) *inputs.TreeNode {
	if e.tree == nil {
		return nil
	}
	var find func(n *inputs.TreeNode) *inputs.TreeNode
	find = func(n *inputs.TreeNode) *inputs.TreeNode {
		if n == nil {
			return nil
		}
		if string(e.tree.RowKeyOf(n)) == key {
			return n
		}
		for _, c := range n.Children {
			if got := find(c); got != nil {
				return got
			}
		}
		return nil
	}
	if got := find(e.tree.Root()); got != nil {
		return got
	}
	for _, n := range e.tree.VisibleNodes() {
		if got := find(n); got != nil {
			return got
		}
	}
	return nil
}

func nestedRowTicketID(body map[string]any) string {
	row, _ := body["row"].(map[string]any)
	if row == nil {
		return ""
	}
	return stringValue(row["ticket_id"])
}

func TestRequirementEditsGoToMCI(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		hierarchy bool
	}{
		{"hierarchy", reqHierBody, true},
		{"flat", reqFlatBody, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := []map[string]any{
				{"id": "r1", "title": "Root one", "origin": "mci", "coverageState": "open", "parentId": nil},
				{"id": "r2", "title": "Root two", "origin": "mci", "coverageState": "open", "parentId": nil},
			}
			srv := startGQLServer(t, rows, nil)
			plug := &recordingPlugin{}
			d := testDeps(srv.url, &fakeExec{read: true, write: true})
			d.plugin = plug
			e := buildBlock(t, tc.body, d)
			pumpTree(t, e, func() bool { return e.permsKnown })
			pumpTree(t, e, func() bool { return nodeByKey(e, "r1") != nil && nodeByKey(e, "r2") != nil })

			// Add a root row.
			done := make(chan bool, 1)
			e.tree.Mutator.InsertRow([]string{"Brand new root"}, func(ok bool) { done <- ok })
			pumpTree(t, e, func() bool { return plug.count() >= 1 })
			select {
			case ok := <-done:
				if !ok {
					t.Fatal("root insert reported failure")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("root insert did not complete")
			}

			// Rename a row.
			n1 := nodeByKey(e, "r1")
			if n1 == nil {
				t.Fatal("no r1 row to rename")
			}
			e.tree.Mutator.UpdateCell(n1, 0, "Renamed root")
			pumpTree(t, e, func() bool { return plug.count() >= 2 })

			// Delete a row.
			n2 := nodeByKey(e, "r2")
			if n2 == nil {
				t.Fatal("no r2 row to delete")
			}
			e.tree.Mutator.DeleteRow(n2)
			pumpTree(t, e, func() bool { return plug.count() >= 3 })

			// Add a child row (hierarchy mode only).
			wantCalls := 3
			if tc.hierarchy {
				e.insertChild("r1")
				wantCalls = 4
				pumpTree(t, e, func() bool { return plug.count() >= 4 })
			}

			calls := plug.recorded()
			if len(calls) != wantCalls {
				t.Fatalf("plugin calls = %d, want %d", len(calls), wantCalls)
			}
			if calls[0].handler != "requirements.insert_node" {
				t.Errorf("root insert handler = %q, want requirements.insert_node", calls[0].handler)
			}
			if got := stringValue(calls[0].body["component"]); got != "plugins/mci/admission" {
				t.Errorf("root insert component = %q, want plugins/mci/admission", got)
			}
			if got := stringValue(calls[0].body["ticket_id"]); got != "" {
				t.Errorf("root insert ticket_id = %q, want empty", got)
			}
			if got := stringValue(calls[0].body["text"]); got != "Brand new root" {
				t.Errorf("root insert text = %q, want Brand new root", got)
			}

			if calls[1].handler != "requirements.update_node" {
				t.Errorf("rename handler = %q, want requirements.update_node", calls[1].handler)
			}
			if got := nestedRowTicketID(calls[1].body); got != "r1" {
				t.Errorf("rename row.ticket_id = %q, want r1", got)
			}
			if got := stringValue(calls[1].body["text"]); got != "Renamed root" {
				t.Errorf("rename text = %q, want Renamed root", got)
			}

			if calls[2].handler != "requirements.delete_node" {
				t.Errorf("delete handler = %q, want requirements.delete_node", calls[2].handler)
			}
			if got := nestedRowTicketID(calls[2].body); got != "r2" {
				t.Errorf("delete row.ticket_id = %q, want r2", got)
			}

			if tc.hierarchy {
				if calls[3].handler != "requirements.insert_node" {
					t.Errorf("child insert handler = %q, want requirements.insert_node", calls[3].handler)
				}
				if got := stringValue(calls[3].body["ticket_id"]); got != "r1" {
					t.Errorf("child insert ticket_id = %q, want r1", got)
				}
			}

			if muts := srv.mutationList(); len(muts) != 0 {
				t.Errorf("requirements edits sent %d omni mutations, want 0: %v", len(muts), muts)
			}
		})
	}
}

func TestRequirementsOnlyTitleIsEditable(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"hierarchy", reqHierBody},
		{"flat", reqFlatBody},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := startGQLServer(t, nil, nil)
			d := testDeps(srv.url, &fakeExec{read: true, write: true})
			d.plugin = &recordingPlugin{}
			e := buildBlock(t, tc.body, d)
			pumpTree(t, e, func() bool { return e.permsKnown })
			cols := map[string]inputs.TreeColumn{}
			for _, c := range e.tree.Columns() {
				cols[c.Title] = c
			}
			if cols["title"].Editor.Kind == inputs.EditNone {
				t.Error("title column has no editor")
			}
			for _, ro := range []string{"origin", "coverageState"} {
				if cols[ro].Editor.Kind != inputs.EditNone {
					t.Errorf("%s column is editable (kind %v), want read-only", ro, cols[ro].Editor.Kind)
				}
			}
		})
	}
}

func TestAddChildRequirementTitlesAreUnique(t *testing.T) {
	rows := []map[string]any{{"id": "r1", "title": "Parent", "parentId": nil}}
	srv := startGQLServer(t, rows, nil)
	plug := &recordingPlugin{}
	d := testDeps(srv.url, &fakeExec{read: true, write: true})
	d.plugin = plug
	e := buildBlock(t, reqHierBody, d)
	pumpTree(t, e, func() bool { return e.permsKnown })
	pumpTree(t, e, func() bool { return nodeByKey(e, "r1") != nil })

	e.insertChild("r1")
	pumpTree(t, e, func() bool { return plug.count() >= 1 })
	e.insertChild("r1")
	pumpTree(t, e, func() bool { return plug.count() >= 2 })

	calls := plug.recorded()
	if len(calls) != 2 {
		t.Fatalf("plugin calls = %d, want 2", len(calls))
	}
	for i, want := range []string{"New row", "New row 2"} {
		if got := stringValue(calls[i].body["text"]); got != want {
			t.Errorf("child %d title = %q, want %q", i+1, got, want)
		}
		if got := stringValue(calls[i].body["ticket_id"]); got != "r1" {
			t.Errorf("child %d ticket_id = %q, want r1", i+1, got)
		}
	}
}

func TestRequirementEditFailuresAreShown(t *testing.T) {
	rows := []map[string]any{
		{"id": "r1", "title": "Saved title", "parentId": nil},
		{"id": "r2", "title": "Delete me", "parentId": nil},
	}
	srv := startGQLServer(t, rows, nil)
	plug := &recordingPlugin{err: errors.New("mci down")}
	d := testDeps(srv.url, &fakeExec{read: true, write: true})
	d.plugin = plug
	e := buildBlock(t, reqHierBody, d)
	pumpTree(t, e, func() bool { return e.permsKnown })
	pumpTree(t, e, func() bool { return nodeByKey(e, "r1") != nil && nodeByKey(e, "r2") != nil })

	var deleteErr string
	e.tree.SubscribeDeleteError(func(msg string) { deleteErr = msg })
	n2 := nodeByKey(e, "r2")
	if n2 == nil {
		t.Fatal("no r2 row to delete")
	}
	e.tree.Mutator.DeleteRow(n2)
	pumpTree(t, e, func() bool { return deleteErr != "" })
	if deleteErr != "mci down" {
		t.Errorf("delete error = %q, want mci down", deleteErr)
	}

	readsBefore := srv.readCount()
	n1 := nodeByKey(e, "r1")
	if n1 == nil {
		t.Fatal("no r1 row to rename")
	}
	e.tree.Mutator.UpdateCell(n1, 0, "Changed title")
	pumpTree(t, e, func() bool {
		if plug.count() < 2 || srv.readCount() <= readsBefore {
			return false
		}
		n := nodeByKey(e, "r1")
		return n != nil && stringValue(e.tree.CellRawValue(n, 0)) == "Saved title"
	})
	n := nodeByKey(e, "r1")
	if n == nil {
		t.Fatal("r1 vanished after failed rename")
	}
	if got := stringValue(e.tree.CellRawValue(n, 0)); got != "Saved title" {
		t.Errorf("cell after failed rename = %q, want Saved title", got)
	}
}

func TestOtherTableEditsGoToOmni(t *testing.T) {
	rows := []map[string]any{{"id": "u1", "email": "a@example.com", "name": "Alice"}}
	srv := startGQLServer(t, nil, rows)
	plug := &recordingPlugin{}
	d := testDeps(srv.url, &fakeExec{read: true, write: true})
	d.plugin = plug
	e := buildBlock(t, tableBody, d)
	pumpTree(t, e, func() bool { return e.permsKnown })
	pumpTree(t, e, func() bool { return nodeByKey(e, "u1") != nil })

	done := make(chan bool, 1)
	e.tree.Mutator.InsertRow([]string{"new@example.com", "New"}, func(ok bool) { done <- ok })
	pumpTree(t, e, func() bool { return len(srv.mutationList()) >= 1 })
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("insert did not complete")
	}

	n1 := nodeByKey(e, "u1")
	if n1 == nil {
		t.Fatal("no u1 row to rename")
	}
	e.tree.Mutator.UpdateCell(n1, 1, "Alicia")
	pumpTree(t, e, func() bool { return len(srv.mutationList()) >= 2 })

	e.tree.Mutator.DeleteRow(n1)
	pumpTree(t, e, func() bool { return len(srv.mutationList()) >= 3 })

	qs := strings.Join(srv.mutationList(), "\n")
	for _, want := range []string{"createUsers", "updateUsers", "deleteUsers"} {
		if !strings.Contains(qs, want) {
			t.Errorf("omni mutations missing %s: %s", want, qs)
		}
	}
	if got := plug.count(); got != 0 {
		t.Errorf("plugin calls = %d, want 0", got)
	}
}
