package gqlsource

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// polled waits for ch while polling s, as the bound Tree does each frame:
// the chain source delivers pages and writes only from Poll.
func polled[T any](t *testing.T, s *ChainSource, ch <-chan T) T {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		s.Poll()
		select {
		case v := <-ch:
			return v
		default:
		}
	}
	t.Fatal("the chain source never delivered")
	panic("unreachable")
}

// chainPage waits for a chained Page (Fetch runs on a worker goroutine)
// and fails on error or timeout.
func chainPage(t *testing.T, s *ChainSource, parent inputs.RowKey) inputs.Page {
	t.Helper()
	type result struct {
		p   inputs.Page
		err error
	}
	ch := make(chan result, 1)
	s.Page(parent, 0, 0, func(p inputs.Page, err error) { ch <- result{p, err} })
	r := polled(t, s, ch)
	if r.err != nil {
		t.Fatalf("Page(%q): %v", string(parent), r.err)
	}
	return r.p
}

// TestChainFromLevels_UsersMembershipsRoles walks a three-level chain
// against a stubbed engine: roots unscoped, children filtered by the
// parent id, labels from each level's Label field.
func TestChainFromLevels_UsersMembershipsRoles(t *testing.T) {
	var filters []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		filters = append(filters, req.Query)
		switch {
		case strings.Contains(req.Query, "users("):
			return `{"data":{"users":[{"id":"u1","email":"rick@x.com"},{"id":"u2","email":"ada@x.com"}]}}`, 200
		case strings.Contains(req.Query, "memberships("):
			if strings.Contains(req.Query, "u1") {
				return `{"data":{"memberships":[{"id":"m1","userId":"u1","groupId":"g1","group":{"name":"eng"}}]}}`, 200
			}
			return `{"data":{"memberships":[]}}`, 200
		case strings.Contains(req.Query, "groupRoles("):
			return `{"data":{"groupRoles":[{"id":"r1","name":"admin"}]}}`, 200
		}
		return `{"data":{}}`, 200
	})
	s := ChainFromLevels(srv.URL, "", []models.LevelBinding{
		{Table: "users", Label: "email"},
		{Table: "memberships", Label: "group.name", ParentField: "userId", Extra: []string{"groupId", "groupRoleId"}},
		{Table: "groupRoles", Label: "name", ParentField: "id", ParentValue: "groupRoleId"},
	})

	root := chainPage(t, s, "")
	if root.Total != 2 || root.Items[0].Label != "rick@x.com" {
		t.Fatalf("root: %+v", root.Items)
	}
	if root.Items[0].Key != "L0/u1" {
		t.Fatalf("root key: %q, want prefixed L0/u1", root.Items[0].Key)
	}
	if !root.Items[0].HasKids {
		t.Fatal("root rows must carry carets (levels remain)")
	}

	kids := chainPage(t, s, root.Items[0].Key)
	if kids.Total != 1 || kids.Items[0].Label != "eng" {
		t.Fatalf("memberships: %+v", kids.Items)
	}
	// The child fetch must scope to the parent user id.
	scoped := false
	for _, q := range filters {
		if strings.Contains(q, "memberships(") && strings.Contains(q, "u1") {
			scoped = true
		}
	}
	if !scoped {
		t.Fatalf("no memberships query scoped to u1 in %d queries", len(filters))
	}
	if rec := kids.Items[0].Record; rec["groupId"] != "g1" {
		t.Fatalf("membership Record must carry link fields: %+v", rec)
	}
}

// TestChainFromLevels_SetFilterRescopesRoots shows the dataset Filter
// reaching the root query (e.g. a search box) while children stay
// parent-scoped.
func TestChainFromLevels_SetFilterRescopesRoots(t *testing.T) {
	var queries []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		queries = append(queries, req.Query)
		return `{"data":{"users":[]}}`, 200
	})
	s := ChainFromLevels(srv.URL, "", []models.LevelBinding{{Table: "users", Label: "email"}})
	s.SetFilter(map[string]any{"email": map[string]any{"_ilike": "%rick%"}})
	chainPage(t, s, "")
	found := false
	for _, q := range queries {
		if strings.Contains(q, "users(") && strings.Contains(q, "rick") {
			found = true
		}
	}
	if !found {
		t.Fatalf("root query must carry the pushed filter: %v", queries)
	}
}

// TestChainFromLevels_MissingParentID yields an empty child page (not an
// unscoped full-table read) when the parent row lacks the link value.
func TestChainFromLevels_MissingParentID(t *testing.T) {
	calls := 0
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		calls++
		return `{"data":{"users":[{"id":"u1","email":"a@x.com"}]}}`, 200
	})
	s := ChainFromLevels(srv.URL, "", []models.LevelBinding{
		{Table: "users", Label: "email"},
		{Table: "memberships", Label: "groupId", ParentField: "userId", ParentValue: "noSuchKey"},
	})
	root := chainPage(t, s, "")
	callsAfterRoot := calls
	kids := chainPage(t, s, root.Items[0].Key)
	if kids.Total != 0 || len(kids.Items) != 0 {
		t.Fatalf("missing link value must page empty: %+v", kids.Items)
	}
	if calls != callsAfterRoot {
		t.Fatal("missing link value must not hit the network")
	}
}

// mutationLog records the mutations a stub engine receives.
type mutationLog struct {
	mu   sync.Mutex
	reqs []gqlRequest
}

func (m *mutationLog) add(r gqlRequest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reqs = append(m.reqs, r)
}

func (m *mutationLog) find(sub string) (gqlRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.reqs {
		if strings.Contains(r.Query, sub) {
			return r, true
		}
	}
	return gqlRequest{}, false
}

func writableChainServer(t *testing.T) (*ChainSource, *mutationLog) {
	log := &mutationLog{}
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		log.add(req)
		switch {
		case strings.Contains(req.Query, "createMemberships"):
			return `{"data":{"createMemberships":{"id":"m9"}}}`, 200
		case strings.Contains(req.Query, "updateMemberships"), strings.Contains(req.Query, "deleteMemberships"):
			return `{"data":{"ok":true}}`, 200
		case strings.Contains(req.Query, "users("):
			return `{"data":{"users":[{"id":"u1","email":"rick@x.com","name":"Rick"}]}}`, 200
		}
		return `{"data":{}}`, 200
	})
	s := ChainFromLevels(srv.URL, "", []models.LevelBinding{
		{Table: "users", Label: "email", Columns: []string{"email", "name"}},
		{Table: "memberships", Label: "group.name", ParentField: "userId", Columns: []string{"group.name", "role"}},
		{Table: "groupRoles", Label: "name", ParentField: "id", ParentValue: "groupRoleId"},
	})
	return s, log
}

// TestChainFromLevels_InsertFillsParentField: a child insert sends the create
// mutation with the foreign key taken from the parent row, drops dotted
// display paths and empty cells, and publishes the new row.
func TestChainFromLevels_InsertFillsParentField(t *testing.T) {
	s, log := writableChainServer(t)
	root := chainPage(t, s, "")
	var got []inputs.Change
	var mu sync.Mutex
	s.Changes().Subscribe(func(c inputs.Change) { mu.Lock(); got = append(got, c); mu.Unlock() })

	type result struct {
		key inputs.RowKey
		err error
	}
	ch := make(chan result, 1)
	s.InsertUnder(root.Items[0].Key, map[string]string{"group.name": "eng", "role": "admin", "groupId": ""},
		func(k inputs.RowKey, err error) { ch <- result{k, err} })
	if r := polled(t, s, ch); r.err != nil || r.key != "L1/m9" {
		t.Fatalf("insert = %q, %v; want L1/m9", r.key, r.err)
	}
	req, ok := log.find("createMemberships")
	if !ok {
		t.Fatal("no createMemberships mutation was sent")
	}
	in, _ := req.Variables["input"].(map[string]any)
	if in["userId"] != "u1" || in["role"] != "admin" || len(in) != 2 {
		t.Errorf("create input = %v, want {userId: u1, role: admin} only", in)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].Kind != inputs.ChangeInsert || got[0].Parent != root.Items[0].Key {
		t.Errorf("changes = %+v, want one ChangeInsert under the user", got)
	}
}

// TestChainFromLevels_UpdateAndDeleteUseRawID: update and delete address the
// row by its unprefixed id.
func TestChainFromLevels_UpdateAndDeleteUseRawID(t *testing.T) {
	s, log := writableChainServer(t)
	level := s.Levels[1]
	wait := func(f func(done func(error))) {
		t.Helper()
		ch := make(chan error, 1)
		f(func(err error) { ch <- err })
		select {
		case err := <-ch:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("mutation never completed")
		}
	}
	wait(func(done func(error)) {
		level.Update("m1", map[string]string{"role": "viewer", "group.name": "x"}, done)
	})
	wait(func(done func(error)) { level.Delete("m1", done) })
	up, ok := log.find("updateMemberships")
	if !ok || up.Variables["id"] != "m1" {
		t.Fatalf("update request = %+v", up)
	}
	if in, _ := up.Variables["input"].(map[string]any); in["role"] != "viewer" || len(in) != 1 {
		t.Errorf("update input = %v, want only role", in)
	}
	if del, ok := log.find("deleteMemberships"); !ok || del.Variables["id"] != "m1" {
		t.Errorf("delete request = %+v", del)
	}
}

// TestChainFromLevels_ReadOnlyLevelsGetNoMutators: ReadOnly, and a lookup
// level (ParentField "id"), leave Insert/Update/Delete nil so the Tree hides
// its Add affordance there.
func TestChainFromLevels_ReadOnlyLevelsGetNoMutators(t *testing.T) {
	s := ChainFromLevels("http://unused", "", []models.LevelBinding{
		{Table: "users", Label: "email"},
		{Table: "memberships", Label: "role", ParentField: "userId", ReadOnly: true},
		{Table: "groupRoles", Label: "name", ParentField: "id", ParentValue: "groupRoleId"},
	})
	if l := s.Levels[0]; l.Insert == nil || l.Update == nil || l.Delete == nil {
		t.Error("a default level must be writable")
	}
	for i := 1; i <= 2; i++ {
		if l := s.Levels[i]; l.Insert != nil || l.Update != nil || l.Delete != nil {
			t.Errorf("level %d should be read-only", i)
		}
	}
}

// TestChainFromLevels_ColumnsReachProjectionAndRows: a level's Columns are
// selected, and its rows show them by position.
func TestChainFromLevels_ColumnsReachProjectionAndRows(t *testing.T) {
	s, log := writableChainServer(t)
	root := chainPage(t, s, "")
	q, ok := log.find("users(")
	if !ok || !strings.Contains(q.Query, "name") {
		t.Fatalf("the Columns field name was not selected: %q", q.Query)
	}
	row := root.Items[0]
	if len(row.Texts) < 2 || row.Texts[0] != "rick@x.com" || row.Texts[1] != "Rick" {
		t.Errorf("texts = %v, want [rick@x.com Rick]", row.Texts)
	}
	if s.LevelNames()[1] != "memberships" {
		t.Errorf("level names = %v", s.LevelNames())
	}
}
