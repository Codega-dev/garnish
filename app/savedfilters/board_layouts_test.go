package savedfilters

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// boardFakeOmni answers the savedBoardLayouts list and mutations. Rows
// live in a mutex-guarded slice; every request's document is recorded.
type boardFakeOmni struct {
	t    *testing.T
	srv  *httptest.Server
	mu   sync.Mutex
	rows []boardFakeRow
	next int
	docs []string
}

type boardFakeRow struct {
	id     string
	scope  string
	layout string
}

func newBoardFakeOmni(t *testing.T) *boardFakeOmni {
	t.Helper()
	f := &boardFakeOmni{}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string         `json:"query"`
			Vars  map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.docs = append(f.docs, req.Query)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "createSavedBoardLayouts"):
			in, _ := req.Vars["in"].(map[string]any)
			f.mu.Lock()
			f.next++
			id := "gen-b1"
			if f.next > 1 {
				id = "gen-b1"
			}
			f.rows = append(f.rows, boardFakeRow{
				id: id, scope: str(in["scopeKey"]), layout: str(in["layout"]),
			})
			f.mu.Unlock()
			writeData(w, map[string]any{"createSavedBoardLayouts": map[string]any{"id": id}})
		case strings.Contains(req.Query, "updateSavedBoardLayouts"):
			id := str(req.Vars["id"])
			in, _ := req.Vars["in"].(map[string]any)
			f.mu.Lock()
			found := false
			for i, row := range f.rows {
				if row.id == id {
					f.rows[i].layout = str(in["layout"])
					found = true
				}
			}
			f.mu.Unlock()
			if !found {
				writeErr(w, "savedboardlayouts: not found")
				return
			}
			writeData(w, map[string]any{"updateSavedBoardLayouts": map[string]any{"id": id}})
		case strings.Contains(req.Query, "savedBoardLayouts"):
			scope, _ := req.Vars["scope"].(string)
			f.mu.Lock()
			var out []any
			for _, row := range f.rows {
				if scope == "" || row.scope == scope {
					out = append(out, map[string]any{"id": row.id, "layout": row.layout})
				}
			}
			f.mu.Unlock()
			if out == nil {
				out = []any{}
			}
			writeData(w, map[string]any{"savedBoardLayouts": out})
		default:
			writeData(w, map[string]any{})
		}
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func boardTestStore(f *boardFakeOmni) *boardLayoutStore {
	return newBoardLayoutStore(f.srv.URL, func() string { return "test-token" }, "pages.Board/Board1")
}

func doBoardLoad(t *testing.T, s *boardLayoutStore) (inputs.KanbanLayout, bool, error) {
	t.Helper()
	type res struct {
		l     inputs.KanbanLayout
		found bool
		err   error
	}
	ch := make(chan res, 1)
	s.Load(func(l inputs.KanbanLayout, found bool, err error) { ch <- res{l, found, err} })
	select {
	case r := <-ch:
		return r.l, r.found, r.err
	case <-time.After(10 * time.Second):
		t.Fatal("Load did not complete")
		return inputs.KanbanLayout{}, false, nil
	}
}

func doBoardSave(t *testing.T, s *boardLayoutStore, l inputs.KanbanLayout) error {
	t.Helper()
	ch := make(chan error, 1)
	s.Save(l, func(err error) { ch <- err })
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Save did not complete")
		return nil
	}
}

func boardTestLayout() inputs.KanbanLayout {
	return inputs.KanbanLayout{Lanes: []inputs.KanbanColumn{
		{Key: "queued", Title: "Queued", Values: []data.Key{"queued"}},
		{Key: "done", Title: "Done", Values: []data.Key{"done"}},
	}}
}

// TestBoardLayout_CreateUpdateLoad: load with no row reports not found;
// save creates; a second save updates the same row; load returns what was
// saved.
func TestBoardLayout_CreateUpdateLoad(t *testing.T) {
	f := newBoardFakeOmni(t)
	s := boardTestStore(f)

	if _, found, err := doBoardLoad(t, s); err != nil || found {
		t.Fatalf("initial load = found %v err %v, want not found", found, err)
	}
	if err := doBoardSave(t, s, boardTestLayout()); err != nil {
		t.Fatalf("create: %v", err)
	}
	f.mu.Lock()
	if len(f.rows) != 1 {
		t.Fatalf("rows = %d, want one created row", len(f.rows))
	}
	id := f.rows[0].id
	f.mu.Unlock()

	changed := boardTestLayout()
	changed.Lanes = append(changed.Lanes, inputs.KanbanColumn{Key: "extra", Title: "Extra", Values: []data.Key{}})
	if err := doBoardSave(t, s, changed); err != nil {
		t.Fatalf("update: %v", err)
	}
	f.mu.Lock()
	if len(f.rows) != 1 || f.rows[0].id != id {
		t.Errorf("rows = %+v, want the same single row updated", f.rows)
	}
	f.mu.Unlock()

	got, found, err := doBoardLoad(t, s)
	if err != nil || !found {
		t.Fatalf("load after save = found %v err %v, want found", found, err)
	}
	if inputs.EncodeKanbanLayout(got) != inputs.EncodeKanbanLayout(changed) {
		t.Errorf("loaded = %+v, want what was saved", got)
	}

	// A fresh store learns the row id from its first load, then updates.
	s2 := boardTestStore(f)
	if _, found, err := doBoardLoad(t, s2); err != nil || !found {
		t.Fatalf("fresh load = found %v err %v, want found", found, err)
	}
	if err := doBoardSave(t, s2, boardTestLayout()); err != nil {
		t.Fatalf("save after load: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.rows) != 1 {
		t.Errorf("rows = %d after save-by-fresh-store, want the same row updated", len(f.rows))
	}
}

// TestBoardLayout_UndecodableRowReadsNotFound: a row whose text no longer
// decodes reads as not found, and the list still succeeds.
func TestBoardLayout_UndecodableRowReadsNotFound(t *testing.T) {
	f := newBoardFakeOmni(t)
	f.rows = []boardFakeRow{{id: "b1", scope: "pages.Board/Board1", layout: "hand-edited junk"}}
	s := boardTestStore(f)
	if _, found, err := doBoardLoad(t, s); err != nil || found {
		t.Fatalf("load = found %v err %v, want not found for an undecodable row", found, err)
	}
}

// TestBoardLayout_OversizedLayoutRefusedBeforeAnyRequest: text over the
// bound fails before any round trip.
func TestBoardLayout_OversizedLayoutRefusedBeforeAnyRequest(t *testing.T) {
	f := newBoardFakeOmni(t)
	s := boardTestStore(f)
	big := inputs.KanbanLayout{Lanes: []inputs.KanbanColumn{
		{Key: "k", Title: strings.Repeat("x", 20000)},
	}}
	f.mu.Lock()
	before := len(f.docs)
	f.mu.Unlock()
	if err := doBoardSave(t, s, big); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversize save = %v, want the bound error", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.docs) != before {
		t.Error("oversize save ran a round trip, want none (bound checked first)")
	}
}

// TestBoardLayout_SendsNoOwner: requests carry the scope and the layout
// only — no owner, no viewer lookup.
func TestBoardLayout_SendsNoOwner(t *testing.T) {
	f := newBoardFakeOmni(t)
	s := boardTestStore(f)
	if err := doBoardSave(t, s, boardTestLayout()); err != nil {
		t.Fatalf("save: %v", err)
	}
	changed := boardTestLayout()
	changed.Lanes[0].Title = "Q"
	if err := doBoardSave(t, s, changed); err != nil {
		t.Fatalf("second save (update): %v", err)
	}
	if _, _, err := doBoardLoad(t, s); err != nil {
		t.Fatalf("load: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, doc := range f.docs {
		for _, bad := range []string{"owner", "viewer", "sharedGroup"} {
			if strings.Contains(strings.ToLower(doc), bad) {
				t.Errorf("board layout request mentions %q:\n%s", bad, doc)
			}
		}
	}
	sawList, sawCreate, sawUpdate := false, false, false
	for _, doc := range f.docs {
		switch {
		case strings.Contains(doc, "savedBoardLayouts("):
			sawList = true
		case strings.Contains(doc, "createSavedBoardLayouts"):
			sawCreate = true
		case strings.Contains(doc, "updateSavedBoardLayouts"):
			sawUpdate = true
		}
	}
	if !sawList || !sawCreate || !sawUpdate {
		t.Errorf("list=%v create=%v update=%v, want all three across the test", sawList, sawCreate, sawUpdate)
	}
}

// TestForBoardLayout_NilWithoutTokenOrServer: without a token or a server
// URL ForBoardLayout returns nil, so the lane editor keeps no store.
func TestForBoardLayout_NilWithoutTokenOrServer(t *testing.T) {
	if got := ForBoardLayout(appsettings.Settings{}, "s"); got != nil {
		t.Errorf("empty settings: got %v, want nil", got)
	}
	if got := ForBoardLayout(appsettings.Settings{ServerURL: "http://127.0.0.1:9/query"}, "s"); got != nil {
		t.Errorf("no token: got %v, want nil", got)
	}
	if got := ForBoardLayout(appsettings.Settings{ServerURL: "http://127.0.0.1:9/query", APIKey: "tok"}, "s"); got == nil {
		t.Error("token+server should return a store")
	}
}
