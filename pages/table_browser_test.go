package pages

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

	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// fakeSchema is a tableSchemaClient serving canned fragments and tables.
type fakeSchema struct {
	frags         []schemaadmin.FragmentInfo
	tables        map[string][]schemaadmin.TableDesc // DSL → tables
	calls         int
	describeError error
}

func (f *fakeSchema) Fragments(context.Context) ([]schemaadmin.FragmentInfo, error) {
	f.calls++
	return append([]schemaadmin.FragmentInfo(nil), f.frags...), nil
}

func (f *fakeSchema) Describe(_ context.Context, dsl string) (schemaadmin.DescribeResponse, error) {
	f.calls++
	if f.describeError != nil {
		return schemaadmin.DescribeResponse{}, f.describeError
	}
	return schemaadmin.DescribeResponse{Tables: f.tables[dsl]}, nil
}

// fakeGQL records every GraphQL request and answers through reply.
type fakeGQL struct {
	mu    sync.Mutex
	reqs  []gqlReq
	reply func(gqlReq) string
	srv   *httptest.Server
}

type gqlReq struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

func newFakeGQL(t *testing.T, reply func(gqlReq) string) *fakeGQL {
	g := &fakeGQL{reply: reply}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req gqlReq
		_ = json.Unmarshal(body, &req)
		g.mu.Lock()
		g.reqs = append(g.reqs, req)
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, g.reply(req))
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGQL) find(sub string) (gqlReq, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, r := range g.reqs {
		if strings.Contains(r.Query, sub) {
			return r, true
		}
	}
	return gqlReq{}, false
}

func (g *fakeGQL) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.reqs)
}

const (
	dslCore  = "core dsl"
	dslGroup = "group dsl"
)

func notesTable() schemaadmin.TableDesc {
	return schemaadmin.TableDesc{Name: "acme_Notes", Fields: []schemaadmin.FieldDesc{
		{Name: "id", Type: "uuid", PK: true},
		{Name: "title", Type: "text"},
		{Name: "secret", Type: "text", Hidden: true},
		{Name: "group_id", Type: "uuid"},
		{Name: "owner_id", Type: "uuid", FK: &schemaadmin.FKRef{Table: "Users", Field: "id"}},
		{Name: "pages", Type: "int"},
		{Name: "rating", Type: "decimal", Nullable: true},
		{Name: "done", Type: "bool"},
		{Name: "status", Type: "enum", EnumValues: []string{"open", "closed"}},
		{Name: "created_at", Type: "timestamptz"},
	}}
}

func newTestBrowser(t *testing.T, schema *fakeSchema, gql *fakeGQL) *TableBrowser {
	t.Helper()
	tb := unmountAtEnd(t, NewTableBrowser())
	tb.newSchema = func() (tableSchemaClient, error) { return schema, nil }
	tb.endpoint = func() (string, string) { return gql.srv.URL, "tok" }
	tb.async = func(f func()) { f() }
	tb.watch = false
	return tb
}

func testSchema() *fakeSchema {
	return &fakeSchema{
		frags: []schemaadmin.FragmentInfo{
			{Name: "core", Kind: "core", DSL: dslCore},
			{Name: "acme", Kind: "group", DSL: dslGroup},
			{Name: "plug", Kind: "plugin", DSL: "plug dsl"},
		},
		tables: map[string][]schemaadmin.TableDesc{
			dslGroup: {notesTable()},
			dslCore:  {{Name: "Users", Fields: []schemaadmin.FieldDesc{{Name: "id", Type: "uuid", PK: true}, {Name: "email", Type: "text"}}}},
		},
	}
}

func pageOnce(t *testing.T, tb *TableBrowser) inputs.Page {
	t.Helper()
	type res struct {
		p   inputs.Page
		err error
	}
	ch := make(chan res, 1)
	tb.src.Page("", 0, 50, func(p inputs.Page, err error) { ch <- res{p, err} })
	deadline := time.After(10 * time.Second)
	for {
		tb.src.Poll() // a flat source delivers results on the UI thread's Poll
		select {
		case r := <-ch:
			if r.err != nil {
				t.Fatalf("page: %v", r.err)
			}
			return r.p
		case <-deadline:
			t.Fatal("page never completed")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// TestTableBrowser_LoadsNothingUntilShown: building the page fetches nothing;
// the first appearance loads the fragments, group first, then plugin, then core.
func TestTableBrowser_LoadsNothingUntilShown(t *testing.T) {
	schema := testSchema()
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	tb := newTestBrowser(t, schema, gql)
	if schema.calls != 0 || gql.count() != 0 {
		t.Fatalf("before appearing: %d schema calls, %d gql requests; want none", schema.calls, gql.count())
	}
	core.FireAppear(tb)
	if schema.calls == 0 {
		t.Fatal("first appearance did not load fragments")
	}
	want := []string{"acme (group)", "plug (plugin)", "core (core)"}
	got := tb.fragPick.Options()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("fragment options = %v, want %v", got, want)
	}
	calls := schema.calls
	core.FireAppear(tb)
	if schema.calls != calls {
		t.Error("a second appearance reloaded the fragments")
	}
}

// TestTableBrowser_BindsDeclaredColumns: choosing a table binds columns in
// declared order, hidden fields excluded, and queries the prefixed list field.
func TestTableBrowser_BindsDeclaredColumns(t *testing.T) {
	schema := testSchema()
	gql := newFakeGQL(t, func(gqlReq) string {
		return `{"data":{"acme_Notes":[{"id":"n1","title":"hi"}]}}`
	})
	tb := newTestBrowser(t, schema, gql)
	tb.refresh()
	tb.chooseFragment("acme (group)")
	if got := tb.tablePick.Options(); len(got) != 1 || got[0] != "acme_Notes" {
		t.Fatalf("table options = %v", got)
	}
	tb.chooseTable("acme_Notes")

	var titles []string
	for _, c := range tb.tree.Columns() {
		titles = append(titles, c.Title)
	}
	want := "id|title|group_id|owner_id|pages|rating|done|status|created_at"
	if strings.Join(titles, "|") != want {
		t.Errorf("columns = %v, want %s", titles, want)
	}
	pageOnce(t, tb)
	req, ok := gql.find("acme_Notes")
	if !ok {
		t.Fatal("no query for acme_Notes")
	}
	if strings.Contains(req.Query, "secret") {
		t.Errorf("hidden field requested: %s", req.Query)
	}
	i, j := strings.Index(req.Query, "title"), strings.Index(req.Query, "pages")
	if i < 0 || j < 0 || i > j {
		t.Errorf("projection not in declared order: %s", req.Query)
	}
}

// TestTableBrowser_ChoosingAgainReplacesBinding: a second table replaces the
// source and columns cleanly.
func TestTableBrowser_ChoosingAgainReplacesBinding(t *testing.T) {
	schema := testSchema()
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{"users":[],"acme_Notes":[]}}` })
	tb := newTestBrowser(t, schema, gql)
	tb.refresh()
	tb.chooseFragment("acme (group)")
	tb.chooseTable("acme_Notes")
	first := tb.src
	tb.chooseFragment("core (core)")
	tb.chooseTable("Users")
	if tb.src == first || tb.tree.Source() != tb.src {
		t.Error("source was not replaced")
	}
	if n := len(tb.tree.Columns()); n != 2 {
		t.Errorf("columns after switching = %d, want 2", n)
	}
	pageOnce(t, tb)
	if _, ok := gql.find("users"); !ok {
		t.Error("no query for users")
	}
}

// TestTableBrowser_DescribeFailureShowsAlert: a schema failure reaches the
// alert strip instead of an empty picker.
func TestTableBrowser_DescribeFailureShowsAlert(t *testing.T) {
	schema := testSchema()
	schema.describeError = errors.New("server returned 403: forbidden")
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	tb := newTestBrowser(t, schema, gql)
	tb.refresh()
	tb.chooseFragment("acme (group)")
	if !tb.alert.Open || !strings.Contains(tb.alert.BodyText(), "forbidden") {
		t.Errorf("alert open=%v body=%q, want the server's refusal", tb.alert.Open, tb.alert.BodyText())
	}
}

// editBrowser opens acme_Notes (a plain table) against a server that answers
// reads with one row and writes through write.
func editBrowser(t *testing.T, write func(gqlReq) string) (*TableBrowser, *fakeGQL) {
	t.Helper()
	gql := newFakeGQL(t, func(r gqlReq) string {
		if strings.HasPrefix(strings.TrimSpace(r.Query), "mutation") {
			return write(r)
		}
		return `{"data":{"acme_Notes":[{"id":"n1","title":"hi"}]}}`
	})
	tb := newTestBrowser(t, testSchema(), gql)
	tb.rowKey = func(*inputs.TreeNode) string { return "n1" }
	tb.refresh()
	tb.chooseFragment("acme (group)")
	tb.chooseTable("acme_Notes")
	return tb, gql
}

func colIndex(t *testing.T, tb *TableBrowser, name string) int {
	t.Helper()
	for i, c := range tb.cols {
		if c.Field.Name == name {
			return i
		}
	}
	t.Fatalf("no column %q", name)
	return -1
}

func okWrite(gqlReq) string { return `{"data":{"updateacme_Notes":{"id":"n1"}}}` }

// TestTableBrowser_EditSendsMutation: a text edit sends updateacme_Notes with
// the row id and only the changed column.
func TestTableBrowser_EditSendsMutation(t *testing.T) {
	tb, gql := editBrowser(t, okWrite)
	if !browserHasEditor(tb) || tb.tree.Mutator == nil {
		t.Fatal("plain table is not editable")
	}
	tb.tree.Mutator.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "title"), "renamed")
	req, ok := gql.find("updateacme_Notes(id: $id, input: $input)")
	if !ok {
		t.Fatal("no update mutation sent")
	}
	if !strings.Contains(req.Query, "acme_NotesUpdateInput!") {
		t.Errorf("wrong input type: %s", req.Query)
	}
	in, _ := req.Variables["input"].(map[string]any)
	if req.Variables["id"] != "n1" || in["title"] != "renamed" || len(in) != 1 {
		t.Errorf("variables = %v", req.Variables)
	}
	if tb.alert.Open {
		t.Errorf("alert open after a good write: %q", tb.alert.BodyText())
	}
}

// TestTableBrowser_CoercesByType: numbers, booleans and enum members arrive as
// typed JSON values.
func TestTableBrowser_CoercesByType(t *testing.T) {
	tb, gql := editBrowser(t, okWrite)
	m := tb.tree.Mutator
	m.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "pages"), " 42 ")
	m.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "rating"), "4.5")
	m.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "done"), "true")
	m.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "status"), "closed")
	gql.mu.Lock()
	defer gql.mu.Unlock()
	got := map[string]any{}
	for _, r := range gql.reqs {
		if in, ok := r.Variables["input"].(map[string]any); ok {
			for k, v := range in {
				got[k] = v
			}
		}
	}
	want := map[string]any{"pages": float64(42), "rating": 4.5, "done": true, "status": "closed"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s sent as %v (%T), want %v", k, got[k], got[k], v)
		}
	}
}

// TestTableBrowser_BadIntSendsNothing: an unconvertible value shows a message,
// sends no mutation, and reloads so the cell does not keep the bad text.
func TestTableBrowser_BadIntSendsNothing(t *testing.T) {
	tb, gql := editBrowser(t, okWrite)
	before := gql.count()
	tb.tree.Mutator.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "pages"), "twelve")
	if gql.count() != before {
		t.Errorf("a request was sent for a bad int")
	}
	if !tb.alert.Open || !strings.Contains(tb.alert.BodyText(), "whole number") {
		t.Errorf("alert open=%v body=%q", tb.alert.Open, tb.alert.BodyText())
	}
	tb.tree.Mutator.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "status"), "pending")
	if gql.count() != before || !strings.Contains(tb.alert.BodyText(), "one of open, closed") {
		t.Errorf("bad enum member: sent=%v body=%q", gql.count() != before, tb.alert.BodyText())
	}
}

// TestTableBrowser_ServerRefusalShownAndReloaded: a rejected write puts the
// server's message in the alert strip and re-fetches the rows.
func TestTableBrowser_ServerRefusalShownAndReloaded(t *testing.T) {
	tb, _ := editBrowser(t, func(gqlReq) string {
		return `{"errors":[{"message":"title may not be empty"}],"data":null}`
	})
	pageOnce(t, tb)
	var mu sync.Mutex
	reloaded := 0
	tb.src.Changes().Subscribe(func(c inputs.Change) {
		if c.Kind == inputs.ChangeReload {
			mu.Lock()
			reloaded++
			mu.Unlock()
		}
	})
	tb.tree.Mutator.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, "title"), "")
	tb.src.Poll()
	if !tb.alert.Open || !strings.Contains(tb.alert.BodyText(), "title may not be empty") {
		t.Errorf("alert open=%v body=%q, want the server's message", tb.alert.Open, tb.alert.BodyText())
	}
	mu.Lock()
	defer mu.Unlock()
	if reloaded == 0 {
		t.Error("the source was not reloaded after the failed write")
	}
}

// TestTableBrowser_NonWritableColumnsRefuseLocally: the key, a foreign key and
// server-managed columns refuse with a message and send nothing.
func TestTableBrowser_NonWritableColumnsRefuseLocally(t *testing.T) {
	tb, gql := editBrowser(t, okWrite)
	before := gql.count()
	for _, name := range []string{"id", "owner_id", "group_id", "created_at"} {
		tb.say("", inputs.NoticeInfo)
		tb.tree.Mutator.UpdateCell(new(inputs.TreeNode), colIndex(t, tb, name), "x")
		if !tb.alert.Open || !strings.Contains(tb.alert.BodyText(), name) {
			t.Errorf("%s: alert open=%v body=%q, want a refusal naming it", name, tb.alert.Open, tb.alert.BodyText())
		}
	}
	if gql.count() != before {
		t.Error("a refused edit reached the server")
	}
}

// TestTableBrowser_BlockKindsAreReadOnly: file, series and ticket tables get no
// editing and say why.
func TestTableBrowser_BlockKindsAreReadOnly(t *testing.T) {
	for name, td := range map[string]schemaadmin.TableDesc{
		"file":   {Name: "Docs", IsFile: true},
		"series": {Name: "Temps", IsSeries: true},
		"ticket": {Name: "Bugs", IsTicket: true},
	} {
		td.Fields = []schemaadmin.FieldDesc{{Name: "id", Type: "uuid", PK: true}, {Name: "label", Type: "text"}}
		schema := testSchema()
		schema.tables[dslGroup] = []schemaadmin.TableDesc{td}
		gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
		tb := newTestBrowser(t, schema, gql)
		tb.refresh()
		tb.chooseFragment("acme (group)")
		tb.chooseTable(td.Name)
		if browserHasEditor(tb) || tb.tree.Insertable || tb.tree.Deletable || tb.tree.Mutator != nil {
			t.Errorf("%s block is editable", name)
		}
		if !tb.alert.Open || !strings.Contains(tb.alert.BodyText(), "read-only") {
			t.Errorf("%s block: alert open=%v body=%q, want a stated reason", name, tb.alert.Open, tb.alert.BodyText())
		}
	}
}

// TestTableBrowser_InsertAndDeleteReportFailures: neither write path discards
// the server's error.
func TestTableBrowser_InsertAndDeleteReportFailures(t *testing.T) {
	tb, _ := editBrowser(t, func(gqlReq) string {
		return `{"errors":[{"message":"group_id is required"}],"data":null}`
	})
	ok := true
	cells := make([]string, len(tb.cols))
	cells[colIndex(t, tb, "title")] = "new"
	tb.tree.Mutator.InsertRow(cells, func(v bool) { ok = v })
	if ok || !strings.Contains(tb.alert.BodyText(), "group_id is required") {
		t.Errorf("insert: ok=%v body=%q", ok, tb.alert.BodyText())
	}
	tb.say("", inputs.NoticeInfo)
	tb.tree.Mutator.DeleteRow(new(inputs.TreeNode))
	if !strings.Contains(tb.alert.BodyText(), "group_id is required") {
		t.Errorf("delete: body=%q", tb.alert.BodyText())
	}
}

func browserHasEditor(tb *TableBrowser) bool {
	for _, c := range tb.tree.Columns() {
		if c.Editor.Kind != inputs.EditNone {
			return true
		}
	}
	return false
}

// TestTableBrowserEditingGivesWritableColumnsEditors: turning editing on
// declares an Editor on each column the server lets the page write, none on a
// refused one (key, foreign key, server-managed), and unbinding clears them.
func TestTableBrowserEditingGivesWritableColumnsEditors(t *testing.T) {
	tb, _ := editBrowser(t, okWrite)
	cols := tb.tree.Columns()
	if tb.tree.Editable {
		t.Error("Tree.Editable set; editing is per column")
	}
	for i, c := range tb.cols {
		got := cols[i].Editor.Kind
		if refused := fieldRefusal(c.Field) != ""; refused && got != inputs.EditNone {
			t.Errorf("refused column %s has Editor %v", c.Field.Name, got)
		} else if !refused && got == inputs.EditNone {
			t.Errorf("writable column %s has no Editor", c.Field.Name)
		}
	}
	if k := cols[colIndex(t, tb, "title")].Editor.Kind; k != inputs.EditText {
		t.Errorf("title Editor = %v, want EditText", k)
	}
	tb.unbindTree()
	if browserHasEditor(tb) {
		t.Error("unbinding left Editors on the columns")
	}
}

// TestTableBrowser_FieldCommitSendsMutation: the tree commits by Field (every
// bound column has one), so that path writes like the index path does.
func TestTableBrowser_FieldCommitSendsMutation(t *testing.T) {
	tb, gql := editBrowser(t, okWrite)
	col := tb.tree.Columns()[colIndex(t, tb, "title")]
	fu, ok := tb.tree.Mutator.(inputs.FieldUpdater)
	if !ok || col.Field == "" {
		t.Fatalf("FieldUpdater %v, title column Field %q", ok, col.Field)
	}
	fu.UpdateField(new(inputs.TreeNode), col.Field, "renamed")
	req, ok := gql.find("updateacme_Notes(id: $id, input: $input)")
	if !ok {
		t.Fatal("no update mutation sent")
	}
	in, _ := req.Variables["input"].(map[string]any)
	if req.Variables["id"] != "n1" || in["title"] != "renamed" || len(in) != 1 {
		t.Errorf("variables = %v", req.Variables)
	}
	before := gql.count()
	fu.UpdateField(new(inputs.TreeNode), tb.tree.Columns()[colIndex(t, tb, "pages")].Field, "twelve")
	if gql.count() != before || !tb.alert.Open {
		t.Errorf("a bad int committed by Field: sent=%v alert=%v", gql.count() != before, tb.alert.Open)
	}
}
