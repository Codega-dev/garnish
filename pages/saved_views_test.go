package pages

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

const savedViewSource = `//go:build ignore

package views

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

type Hello struct{ *core.BaseWidget }

func (hello *Hello) Build() {
	hello.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	greeting := inputs.NewLabel("greeting", "Hello from a saved view")
	hello.AddChild(greeting)
	act := inputs.NewButton("act", "Save")
	hello.AddChild(act)
	list := inputs.NewTree("list")
	hello.AddChild(list)
}

const HelloBindings = ` + "`" + `{
  "Datasets": [{"Name": "rows", "Target": "list", "Table": "acme_Notes", "Columns": ["title"]}],
  "Wires": [{"SenderID": "act", "Signal": "Clicked", "Command": "WIRE"}]
}` + "`" + `
`

func newTestSavedViews(t *testing.T, gql *fakeGQL) *SavedViewsPage {
	t.Helper()
	p := unmountAtEnd(t, NewSavedViewsPage())
	p.endpoint = func() (string, string) { return gql.srv.URL, "viewer-token" }
	p.async = func(f func()) { f() }
	p.post = func(f func()) { f() }
	p.watch = false
	return p
}

func noticeOf(p *SavedViewsPage) string {
	l, _ := core.FindByID(p.view, "saved-views-view-notice").(*inputs.Label)
	if l == nil || !l.Base().IsVisible() {
		return ""
	}
	return l.Text
}

func hasWidget(root core.Widget, id string) bool { return core.FindByID(root, id) != nil }

// Nothing is fetched until the tab first appears, and the list never asks for
// the source column.
func TestSavedViews_LoadsNothingUntilShown(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{"savedViews":[]}}` })
	p := newTestSavedViews(t, gql)
	if gql.count() != 0 {
		t.Fatalf("building fetched %d requests", gql.count())
	}
	core.FireAppear(p)
	pageOnceSrc(t, p)
	req, ok := gql.find("savedViews")
	if !ok {
		t.Fatal("first appearance did not query savedViews")
	}
	if strings.Contains(req.Query, "source") {
		t.Errorf("list query selects source: %s", req.Query)
	}
	for _, col := range []string{"title", "name", "updatedAt"} {
		if !strings.Contains(req.Query, col) {
			t.Errorf("list query lacks %s: %s", col, req.Query)
		}
	}
	n := gql.count()
	core.FireAppear(p)
	if gql.count() != n {
		t.Error("a second appearance reloaded the list")
	}
}

func pageOnceSrc(t *testing.T, p *SavedViewsPage) {
	t.Helper()
	done := make(chan struct{})
	p.src.Page("", 0, 50, func(inputs.Page, error) { close(done) })
	for {
		p.src.Poll()
		select {
		case <-done:
			return
		case <-timeAfter():
		}
	}
}

// Selecting a row fetches that one row's source and mounts the doc.
func TestSavedViews_SelectingMountsDoc(t *testing.T) {
	src := strings.ReplaceAll(savedViewSource, "WIRE", "refresh")
	gql := newFakeGQL(t, func(r gqlReq) string {
		if strings.Contains(r.Query, "source") {
			b, _ := jsonString(src)
			return `{"data":{"savedViews":[{"source":` + b + `}]}}`
		}
		return `{"data":{"savedViews":[]}}`
	})
	p := newTestSavedViews(t, gql)
	p.rowKey = func(*inputs.TreeNode) string { return "v1" }
	p.selectNode(&inputs.TreeNode{Label: "x"})
	req, ok := gql.find("source")
	if !ok || !strings.Contains(req.Query, `"v1"`) {
		t.Fatalf("no one-row source query for v1: %+v", req)
	}
	if !hasWidget(p.view, "greeting") {
		t.Fatal("the selected view's widgets were not mounted")
	}
	if n := noticeOf(p); n != "" {
		t.Errorf("notice = %q on a good view", n)
	}
}

// A source that fails to parse shows its reasons and mounts nothing.
func TestSavedViews_BadSourceShowsReasons(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	p := newTestSavedViews(t, gql)
	p.Mount(strings.ReplaceAll(savedViewSource, `"Target": "list"`, `"Target": "ghost"`))
	if n := noticeOf(p); !strings.Contains(n, "unknown widget") {
		t.Errorf("notice = %q, want the validation reason", n)
	}
	if hasWidget(p.view, "greeting") {
		t.Error("a rejected source still mounted")
	}
	p.Mount("not go at all")
	if n := noticeOf(p); !strings.Contains(n, "unparseable") {
		t.Errorf("notice = %q, want a parse reason", n)
	}
}

// A staged host type is for ticket hosts: a saved view naming one is rejected.
func TestSavedViews_StagedHostRejected(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	p := newTestSavedViews(t, gql)
	src := strings.Replace(savedViewSource, `list := inputs.NewTree("list")`, `list := views.NewEvidence("list")`, 1)
	src = strings.Replace(src, `"github.com/ricochet2200/glimmer/inputs"`, `"github.com/ricochet2200/glimmer/inputs"`+"\n\t\"example.com/garnish/app/views\"", 1)
	p.Mount(strings.ReplaceAll(src, "WIRE", "refresh"))
	if n := noticeOf(p); n == "" {
		t.Error("a staged host type mounted without a reason")
	}
	if hasWidget(p.view, "greeting") {
		t.Error("a staged host source still mounted")
	}
	if e := p.reg.Get(views.EvidenceType); e != nil {
		t.Error("saved-view registry carries the Evidence staging slot")
	}
}

// The scope holds only bare refresh: a dotted id runs nothing and no
// proxy fallback exists to reach a plugin handler.
func TestSavedViews_OnlyBareRefresh(t *testing.T) {
	refreshed := 0
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	p := newTestSavedViews(t, gql)
	scope := p.savedViewsScope(func() { refreshed++ })
	if _, err := scope.Fire(p.view, "refresh", nil); err != nil || refreshed != 1 {
		t.Fatalf("refresh ran=%d err=%v", refreshed, err)
	}
	for _, id := range []string{"mci.decide", "wiki.save", "selectTicket", "refresh.all", ""} {
		if _, err := scope.Fire(p.view, id, nil); err == nil {
			t.Errorf("command %q ran under a saved view's scope", id)
		}
	}
	// Through the mounted view: a Save button wired to a dotted plugin command.
	p.Mount(strings.ReplaceAll(savedViewSource, "WIRE", "plugin.save"))
	btn, _ := core.FindByID(p.view, "act").(*inputs.Button)
	if btn == nil {
		t.Fatal("button not mounted")
	}
	before := gql.count()
	btn.TriggerClick()
	if gql.count() != before {
		t.Error("clicking a dotted-command button reached the server")
	}
}

// A mounted saved view installs no Mutator on any tree: it cannot change a row.
func TestSavedViews_MountedTreeHasNoMutator(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{"acme_Notes":[]}}` })
	p := newTestSavedViews(t, gql)
	p.Mount(strings.ReplaceAll(savedViewSource, "WIRE", "refresh"))
	tree, _ := core.FindByID(p.view, "list").(*inputs.Tree)
	if tree == nil {
		t.Fatal("dataset tree not mounted")
	}
	if tree.Mutator != nil || tree.Editable || tree.Insertable || tree.Deletable {
		t.Errorf("mounted tree is writable: mutator=%v editable=%v insertable=%v deletable=%v",
			tree.Mutator, tree.Editable, tree.Insertable, tree.Deletable)
	}
}

func timeAfter() <-chan time.Time { return time.After(10 * time.Millisecond) }

func jsonString(s string) (string, error) {
	b, err := json.Marshal(s)
	return string(b), err
}

// An application action declared on the registry cannot be reached from a
// wire inside a mounted saved view: the button click runs nothing and
// makes no network call.
func TestSavedViews_SealedScopeBlocksApplicationActions(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	p := newTestSavedViews(t, gql)
	reg := action.New()
	ranApp := 0
	if err := reg.Declare(action.Action{ID: "apptest", Label: "apptest"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Handle(nil, "apptest", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		ranApp++
		return action.Result{}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	p.commands = reg
	p.Mount(strings.ReplaceAll(savedViewSource, "WIRE", "apptest"))
	btn, _ := core.FindByID(p.view, "act").(*inputs.Button)
	if btn == nil {
		t.Fatal("button not mounted")
	}
	before := gql.count()
	btn.TriggerClick()
	if ranApp != 0 {
		t.Fatal("application action ran from a wire inside the saved view")
	}
	if gql.count() != before {
		t.Error("clicking an application-command button reached the server")
	}
}

// After a rejected source unmounts the view, the scope's handlers are gone
// from the registry.
func TestSavedViews_UnmountRemovesScope(t *testing.T) {
	gql := newFakeGQL(t, func(gqlReq) string { return `{"data":{}}` })
	p := newTestSavedViews(t, gql)
	reg := action.New()
	p.commands = reg
	p.Mount(strings.ReplaceAll(savedViewSource, "WIRE", "refresh"))
	if _, ok := reg.Resolve(p.view, "refresh"); !ok {
		t.Fatal("premise: refresh should resolve inside the mounted view")
	}
	p.Mount("not go at all")
	if p.viewScope != nil {
		t.Fatal("rejected source left the view scope behind")
	}
	if _, ok := reg.Resolve(p.view, "refresh"); ok {
		t.Fatal("unmount left the view's handlers on the registry")
	}
}
