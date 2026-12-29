package omnifs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
)

// fakeFolderServer is a GraphQL endpoint that answers createFolders calls
// with sequential ids and records each (name, parentId) it was asked to
// create.
type fakeFolderServer struct {
	created []struct{ Name, Parent string }
}

func (s *fakeFolderServer) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables struct {
				Input map[string]any `json:"input"`
			} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		name, _ := req.Variables.Input["name"].(string)
		parent, _ := req.Variables.Input["parentId"].(string)
		s.created = append(s.created, struct{ Name, Parent string }{name, parent})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"createFolders": map[string]any{"id": "new-" + name}},
		})
	}
}

// idPathFS seeds a UploadsFS whose cached folders mirror the server shape: FS
// paths are ID-BASED ltree labels, names are the human labels.
//
//	rowid_a ("kb") / rowid_b ("widgets")
func idPathFS(t *testing.T) (*UploadsFS, *fakeFolderServer) {
	t.Helper()
	srv := &fakeFolderServer{}
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	f := NewUploadsFS(gql.New(ts.URL, "test-key"))
	f.folders = []folderRow{
		{ID: "id-a", Name: "kb", Path: "rowid_a"},
		{ID: "id-b", ParentID: "id-a", Name: "widgets", Path: "rowid_a.rowid_b"},
	}
	return f, srv
}

// TestEnsureFolder_ResolvesIDPathWithoutCreating is the "wiki page turned
// into hash folders" regression: the FS paths WriteFile receives are built
// from the server's id-based ltree, so saving into an existing folder must
// resolve that path to its folder row — never create folders literally NAMED
// with the id labels.
func TestEnsureFolder_ResolvesIDPathWithoutCreating(t *testing.T) {
	f, srv := idPathFS(t)
	id, err := f.ensureFolder(context.Background(), "rowid_a/rowid_b", "g1")
	if err != nil {
		t.Fatalf("ensureFolder: %v", err)
	}
	if id != "id-b" {
		t.Fatalf("resolved folder id = %q, want id-b", id)
	}
	if len(srv.created) != 0 {
		t.Fatalf("existing id path must not create folders, created %+v", srv.created)
	}
}

// TestEnsureFolder_CreatesOnlyTheNewLeaf: a path whose prefix is an existing
// id path but whose leaf is a human name (a new directory from Mkdir/Rename)
// creates exactly that leaf under the resolved parent.
func TestEnsureFolder_CreatesOnlyTheNewLeaf(t *testing.T) {
	f, srv := idPathFS(t)
	id, err := f.ensureFolder(context.Background(), "rowid_a/rowid_b/notes", "g1")
	if err != nil {
		t.Fatalf("ensureFolder: %v", err)
	}
	if len(srv.created) != 1 || srv.created[0].Name != "notes" || srv.created[0].Parent != "id-b" {
		t.Fatalf("created = %+v, want exactly notes under id-b", srv.created)
	}
	if id != "new-notes" {
		t.Fatalf("returned id = %q, want new-notes", id)
	}
	// A second ensure of the same path reuses the remembered leaf by
	// (parent, name) — no duplicate.
	if _, err := f.ensureFolder(context.Background(), "rowid_a/rowid_b/notes", "g1"); err != nil {
		t.Fatalf("re-ensure: %v", err)
	}
	if len(srv.created) != 1 {
		t.Fatalf("re-ensure duplicated the folder: %+v", srv.created)
	}
}

// TestEnsureFolder_NameMatchStillWorks: a plain name path (no id labels
// cached — the cold-start / name-created case) keeps the old (parent, name)
// match, so nothing regresses for folders the client itself created.
func TestEnsureFolder_NameMatchStillWorks(t *testing.T) {
	f, srv := idPathFS(t)
	f.folders = append(f.folders, folderRow{ID: "id-c", ParentID: "", Name: "docs"})
	id, err := f.ensureFolder(context.Background(), "docs", "g1")
	if err != nil {
		t.Fatalf("ensureFolder: %v", err)
	}
	if id != "id-c" || len(srv.created) != 0 {
		t.Fatalf("name match broken: id=%q created=%+v", id, srv.created)
	}
	if !strings.HasPrefix(id, "id-") {
		t.Fatal("unexpected id")
	}
}
