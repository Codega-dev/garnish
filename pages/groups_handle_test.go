package pages

import (
	"example.com/garnish/internal/testwait"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// groupsPage builds the Groups page against a fake server that answers reads
// with one group (id g1) and writes through write, and waits for the row.
func groupsPage(t *testing.T, write func(gqlReq) string) (*Groups, *fakeGQL, *inputs.TreeNode) {
	t.Helper()
	gql := newFakeGQL(t, func(r gqlReq) string {
		if strings.HasPrefix(strings.TrimSpace(r.Query), "mutation") {
			return write(r)
		}
		return `{"data":{"groups":[{"id":"g1","name":"Acme","path":"g1","handle":null}]}}`
	})
	seedTestSettings(t, appsettings.Settings{ServerURL: gql.srv.URL, APIKey: "tok"})
	g := NewGroups()
	g.Layout(render.Rect{W: 800, H: 600})
	g.tree.OnAppear()
	var row *inputs.TreeNode
	testwait.UntilDo(t, 10*time.Second, "the group row to load", func() {
		g.tree.Update()
		g.Layout(render.Rect{W: 800, H: 600})
		for _, n := range g.tree.VisibleNodes() {
			if g.tree.RowKeyOf(n) == "g1" {
				row = n
			}
		}
	}, func() bool { return row != nil })
	if row == nil {
		t.Fatalf("the group row never loaded; requests=%v", gql.reqs)
	}
	return g, gql, row
}

func groupsCol(t *testing.T, field string) int {
	t.Helper()
	for i, f := range GroupsTreeDataset.Fields() {
		if f == field {
			return i
		}
	}
	t.Fatalf("GroupsTreeDataset has no %q column", field)
	return -1
}

func waitReq(t *testing.T, g *fakeGQL, sub string) gqlReq {
	t.Helper()
	var r gqlReq
	testwait.Until(t, 10*time.Second, "a request containing "+sub, func() bool {
		var ok bool
		r, ok = g.find(sub)
		return ok
	})
	return r
}

func TestGroups_HandleColumnIsBoundAndEditable(t *testing.T) {
	g := NewGroups()
	cols := g.tree.Columns()
	i := groupsCol(t, "handle")
	if i >= len(cols) || cols[i].Title != "Handle" || cols[i].Editor.Kind != inputs.EditText {
		t.Fatalf("Handle column missing or without a text Editor: %v", cols)
	}
}

func TestGroups_HandleEditSendsHandle(t *testing.T) {
	g, gql, row := groupsPage(t, func(gqlReq) string { return `{"data":{"updateGroups":{"id":"g1"}}}` })
	g.tree.Mutator.UpdateCell(row, groupsCol(t, "handle"), "acme")
	req := waitReq(t, gql, "updateGroups")
	in, _ := req.Variables["input"].(map[string]any)
	if req.Variables["id"] != "g1" || in["handle"] != "acme" || len(in) != 1 {
		t.Errorf("variables = %v", req.Variables)
	}
}

func TestGroups_NameEditStillWorks(t *testing.T) {
	g, gql, row := groupsPage(t, func(gqlReq) string { return `{"data":{"updateGroups":{"id":"g1"}}}` })
	g.tree.Mutator.UpdateCell(row, groupsCol(t, "name"), "Renamed")
	req := waitReq(t, gql, "updateGroups")
	in, _ := req.Variables["input"].(map[string]any)
	if req.Variables["id"] != "g1" || in["name"] != "Renamed" || len(in) != 1 {
		t.Errorf("variables = %v", req.Variables)
	}
}

func TestGroups_RefusedHandleShowsServerMessageAndReloads(t *testing.T) {
	const msg = "handle is fixed once a fragment exists"
	g, gql, row := groupsPage(t, func(gqlReq) string {
		return `{"errors":[{"message":"` + msg + `"}],"data":null}`
	})
	var mu sync.Mutex
	reloaded := 0
	g.src.Changes().Subscribe(func(c inputs.Change) {
		if c.Kind == inputs.ChangeReload {
			mu.Lock()
			reloaded++
			mu.Unlock()
		}
	})
	g.tree.Mutator.UpdateCell(row, groupsCol(t, "handle"), "other")
	waitReq(t, gql, "updateGroups")
	testwait.UntilDo(t, 10*time.Second, "the reload and alert", g.src.Poll, func() bool {
		mu.Lock()
		n := reloaded
		mu.Unlock()
		return n > 0 && g.status.Open
	})
	if !g.status.Open || !strings.Contains(g.status.BodyText(), msg) {
		t.Errorf("alert open=%v body=%q, want the server's message", g.status.Open, g.status.BodyText())
	}
	mu.Lock()
	defer mu.Unlock()
	if reloaded == 0 {
		t.Error("the tree was not reloaded after the refused write")
	}
}

// TestGroups_RefusedFieldCommitShowsServerMessage: the tree commits by Field,
// and a refused write still shows the server's message.
func TestGroups_RefusedFieldCommitShowsServerMessage(t *testing.T) {
	const msg = "handle is fixed once a fragment exists"
	g, gql, row := groupsPage(t, func(gqlReq) string {
		return `{"errors":[{"message":"` + msg + `"}],"data":null}`
	})
	fu, ok := g.tree.Mutator.(inputs.FieldUpdater)
	if !ok {
		t.Fatal("the groups mutator is no FieldUpdater")
	}
	fu.UpdateField(row, "handle", "other")
	waitReq(t, gql, "updateGroups")
	testwait.UntilDo(t, 10*time.Second, "a refused write to show its message", g.src.Poll, func() bool {
		return g.status.Open
	})
	if !g.status.Open {
		t.Error("a refused write committed by Field shows no message")
	}
}
