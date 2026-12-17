package omniblocks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

// TestMaterializeForIndex: fences expand to the rendered rows for the
// index (spec replaced by content), unparsable blocks become visible
// notes, and fence-free docs pass through untouched.
func TestMaterializeForIndex(t *testing.T) {
	render := func(b omnitable.Block) (string, error) {
		return omnitable.RenderRequirements([]omnitable.Requirement{
			{Summary: "crash on open", State: "covered"},
		}, b.Columns), nil
	}
	doc := "# Notes\n\n```omni-table\nquery: table\ntable: requirements\ncolumns: [summary, state]\n```\n"
	got := MaterializeForIndex(doc, render)
	if strings.Contains(got, "```omni-table") {
		t.Errorf("fence spec leaked into index text: %q", got)
	}
	for _, want := range []string{"crash on open", "covered", "# Notes"} {
		if !strings.Contains(got, want) {
			t.Errorf("index text lacks %q: %q", want, got)
		}
	}

	broken := "# T\n\n```omni-table\nnot a key value\n```\n"
	if got := MaterializeForIndex(broken, render); !strings.Contains(got, "omni-table block could not be parsed") {
		t.Errorf("unparsable block should become a visible note: %q", got)
	}

	plain := "# Just prose\n\nNothing fenced here.\n"
	if got := MaterializeForIndex(plain, render); got != plain {
		t.Errorf("fence-free doc must pass through: %q", got)
	}
}

// TestMaterializeForIndex_Aggressive: render errors become visible
// notes naming the block (never a silent drop), every fence in a
// multi-fence doc expands, and non-omni-table fences pass through
// untouched for their own pipelines.
func TestMaterializeForIndex_Aggressive(t *testing.T) {
	fail := func(b omnitable.Block) (string, error) {
		return "", errors.New("server down for " + b.Params["table"])
	}
	doc := "# T\n\n```omni-table\nquery: table\ntable: tickets\ncolumns: [title]\n```\n"
	if got := MaterializeForIndex(doc, fail); !strings.Contains(got, "server down for tickets") {
		t.Errorf("render error should surface in the note: %q", got)
	}

	multi := "```omni-table\nquery: table\ntable: a\ncolumns: [x]\n```\n\ntext\n\n```omni-table\nquery: table\ntable: b\ncolumns: [y]\n```\n"
	ok := func(b omnitable.Block) (string, error) { return "rows-of-" + b.Params["table"], nil }
	if got := MaterializeForIndex(multi, ok); !strings.Contains(got, "rows-of-a") || !strings.Contains(got, "rows-of-b") || !strings.Contains(got, "text") {
		t.Errorf("multi-fence doc not fully expanded: %q", got)
	}

	other := "```mermaid\ngraph TD\n```\n"
	if got := MaterializeForIndex(other, ok); got != other {
		t.Errorf("non-omni-table fence must pass through: %q", got)
	}

	if got := MaterializeForIndex("", ok); got != "" {
		t.Errorf("empty doc must pass through: %q", got)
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
