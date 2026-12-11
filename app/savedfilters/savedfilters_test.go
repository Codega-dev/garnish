package savedfilters

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/inputs"
)

// fakeFilter is one SavedTreeFilters row on the fake server. shared is
// the shared group id, "" for a private filter.
type fakeFilter struct {
	id     string
	scope  string
	owner  string
	name   string
	query  string
	shared string
}

// fakeGroup is one savedTreeFilterAccess group: what the viewer may do
// in a group whose shared filters they see.
type fakeGroup struct {
	id     string
	name   string
	share  bool
	curate bool
}

// fakeOmni answers the single list query, the filter and default-pointer
// mutations and the author-name users lookup. Rows live in a
// mutex-guarded slice; every request's document is recorded for
// assertions about what the store sends.
type fakeOmni struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	viewer string
	users  map[string]string
	groups []fakeGroup
	rows   []fakeFilter
	// defaults maps viewer+"\x00"+scope to the pointer row.
	defaults map[string]fakeDefault
	nextF    int
	nextD    int
	docs     []string
	vars     []map[string]any
	fail401  bool
	// usersPermFail answers the author-name lookup with a GraphQL
	// permission refusal (no auth failure). usersAuthFail answers it
	// with a 401.
	usersPermFail bool
	usersAuthFail bool
}

type fakeDefault struct {
	id       string
	filterID string
}

func newFakeOmni(t *testing.T) *fakeOmni {
	t.Helper()
	f := &fakeOmni{defaults: map[string]fakeDefault{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string         `json:"query"`
			Vars  map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.docs = append(f.docs, req.Query)
		f.vars = append(f.vars, req.Vars)
		fail := f.fail401
		f.mu.Unlock()
		if fail {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "users("):
			f.mu.Lock()
			perm, auth := f.usersPermFail, f.usersAuthFail
			f.mu.Unlock()
			if auth {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if perm {
				_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{
					"message": "savedtreefilters: permission denied",
				}}})
				return
			}
			want := map[string]bool{}
			if ids, ok := req.Vars["ids"].([]any); ok {
				for _, id := range ids {
					if s, ok := id.(string); ok {
						want[s] = true
					}
				}
			}
			f.mu.Lock()
			var out []any
			for id, name := range f.users {
				if len(want) > 0 && !want[id] {
					continue
				}
				out = append(out, map[string]any{"id": id, "name": name})
			}
			f.mu.Unlock()
			sort.Slice(out, func(i, j int) bool {
				return out[i].(map[string]any)["id"].(string) < out[j].(map[string]any)["id"].(string)
			})
			if out == nil {
				out = []any{}
			}
			writeData(w, map[string]any{"users": out})
		case strings.Contains(req.Query, "createSavedTreeFilters"):
			in, _ := req.Vars["in"].(map[string]any)
			f.mu.Lock()
			f.nextF++
			id := fmt.Sprintf("gen-f%d", f.nextF)
			shared := str(in["sharedGroupId"])
			if shared == nilGroupID {
				shared = ""
			}
			f.rows = append(f.rows, fakeFilter{
				id: id, scope: str(in["scopeKey"]), owner: f.viewer,
				name: str(in["name"]), query: str(in["query"]), shared: shared,
			})
			f.mu.Unlock()
			writeData(w, map[string]any{"createSavedTreeFilters": map[string]any{"id": id}})
		case strings.Contains(req.Query, "updateSavedTreeFilters"):
			id := str(req.Vars["id"])
			in, _ := req.Vars["in"].(map[string]any)
			f.mu.Lock()
			found := false
			for i, row := range f.rows {
				if row.id != id {
					continue
				}
				found = true
				if v, ok := in["name"]; ok {
					f.rows[i].name = str(v)
				}
				if v, ok := in["query"]; ok {
					f.rows[i].query = str(v)
				}
				if v, ok := in["sharedGroupId"]; ok {
					shared := str(v)
					if shared == nilGroupID {
						shared = ""
					}
					f.rows[i].shared = shared
				}
			}
			f.mu.Unlock()
			if !found {
				writeErr(w, "savedtreefilters: not found")
				return
			}
			writeData(w, map[string]any{"updateSavedTreeFilters": map[string]any{"id": id}})
		case strings.Contains(req.Query, "deleteSavedTreeFilters"):
			id := str(req.Vars["id"])
			f.mu.Lock()
			found := false
			kept := f.rows[:0]
			for _, row := range f.rows {
				if row.id != id {
					kept = append(kept, row)
				} else {
					found = true
				}
			}
			f.rows = kept
			f.mu.Unlock()
			if !found {
				writeErr(w, "savedtreefilters: not found")
				return
			}
			writeData(w, map[string]any{"deleteSavedTreeFilters": true})
		case strings.Contains(req.Query, "createSavedTreeFilterDefaults"):
			in, _ := req.Vars["in"].(map[string]any)
			f.mu.Lock()
			f.nextD++
			id := fmt.Sprintf("gen-d%d", f.nextD)
			f.defaults[f.viewer+"\x00"+str(in["scopeKey"])] = fakeDefault{id: id, filterID: str(in["filterId"])}
			f.mu.Unlock()
			writeData(w, map[string]any{"createSavedTreeFilterDefaults": map[string]any{"id": id}})
		case strings.Contains(req.Query, "updateSavedTreeFilterDefaults"):
			id := str(req.Vars["id"])
			in, _ := req.Vars["in"].(map[string]any)
			f.mu.Lock()
			found := false
			for k, d := range f.defaults {
				if d.id == id {
					f.defaults[k] = fakeDefault{id: id, filterID: str(in["filterId"])}
					found = true
				}
			}
			f.mu.Unlock()
			if !found {
				writeErr(w, "savedtreefilterdefaults: not found")
				return
			}
			writeData(w, map[string]any{"updateSavedTreeFilterDefaults": map[string]any{"id": id}})
		case strings.Contains(req.Query, "deleteSavedTreeFilterDefaults"):
			id := str(req.Vars["id"])
			f.mu.Lock()
			found := false
			for k, d := range f.defaults {
				if d.id == id {
					delete(f.defaults, k)
					found = true
				}
			}
			f.mu.Unlock()
			if !found {
				writeErr(w, "savedtreefilterdefaults: not found")
				return
			}
			writeData(w, map[string]any{"deleteSavedTreeFilterDefaults": true})
		case strings.Contains(req.Query, "savedTreeFilterAccess"):
			// The single list round trip: viewer, access, filters by
			// scope, and the viewer's default pointer for the scope.
			scope := ""
			if req.Vars != nil {
				scope, _ = req.Vars["scope"].(string)
			}
			f.mu.Lock()
			data := map[string]any{}
			if f.viewer == "" {
				data["viewer"] = nil
			} else {
				data["viewer"] = map[string]any{"id": f.viewer}
			}
			var groups []any
			for _, g := range f.groups {
				groups = append(groups, map[string]any{
					"id": g.id, "name": g.name, "canShare": g.share, "canCurate": g.curate,
				})
			}
			if groups == nil {
				groups = []any{}
			}
			data["savedTreeFilterAccess"] = map[string]any{"groups": groups}
			var filters []any
			for _, row := range f.rows {
				if scope != "" && row.scope != scope {
					continue
				}
				var shared any
				if row.shared != "" {
					shared = row.shared
				}
				filters = append(filters, map[string]any{
					"id": row.id, "name": row.name, "query": row.query,
					"ownerUserId": row.owner, "sharedGroupId": shared,
				})
			}
			// The server sorts by name; the store asks with orderBy NAME.
			sort.Slice(filters, func(i, j int) bool {
				return filters[i].(map[string]any)["name"].(string) < filters[j].(map[string]any)["name"].(string)
			})
			if filters == nil {
				filters = []any{}
			}
			data["savedTreeFilters"] = filters
			var defs []any
			if d, ok := f.defaults[f.viewer+"\x00"+scope]; ok {
				defs = append(defs, map[string]any{"id": d.id, "filterId": d.filterID})
			}
			if defs == nil {
				defs = []any{}
			}
			data["savedTreeFilterDefaults"] = defs
			f.mu.Unlock()
			writeData(w, data)
		case strings.Contains(req.Query, "savedTreeFilterDefaults"):
			// The SetDefault pointer read.
			scope := ""
			if req.Vars != nil {
				scope, _ = req.Vars["scope"].(string)
			}
			f.mu.Lock()
			var defs []any
			if d, ok := f.defaults[f.viewer+"\x00"+scope]; ok {
				defs = append(defs, map[string]any{"id": d.id, "filterId": d.filterID})
			}
			f.mu.Unlock()
			if defs == nil {
				defs = []any{}
			}
			writeData(w, map[string]any{"savedTreeFilterDefaults": defs})
		default:
			writeData(w, map[string]any{})
		}
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func writeData(w http.ResponseWriter, data map[string]any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func writeErr(w http.ResponseWriter, msg string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"message": msg}}})
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

type listResult struct {
	listing inputs.SavedFilterListing
	err     error
}

type saveResult struct {
	filter inputs.SavedFilter
	err    error
}

func doList(t *testing.T, s *store) listResult {
	t.Helper()
	ch := make(chan listResult, 1)
	s.List(func(l inputs.SavedFilterListing, err error) { ch <- listResult{l, err} })
	select {
	case r := <-ch:
		return r
	case <-time.After(10 * time.Second):
		t.Fatal("List did not complete")
		return listResult{}
	}
}

func doSave(t *testing.T, s *store, f inputs.SavedFilter) saveResult {
	t.Helper()
	ch := make(chan saveResult, 1)
	s.Save(f, func(got inputs.SavedFilter, err error) { ch <- saveResult{got, err} })
	select {
	case r := <-ch:
		return r
	case <-time.After(10 * time.Second):
		t.Fatal("Save did not complete")
		return saveResult{}
	}
}

func doSetDefault(t *testing.T, s *store, id string) error {
	t.Helper()
	ch := make(chan error, 1)
	s.SetDefault(id, func(err error) { ch <- err })
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("SetDefault did not complete")
		return nil
	}
}

func doDelete(t *testing.T, s *store, id string) error {
	t.Helper()
	ch := make(chan error, 1)
	s.Delete(id, func(err error) { ch <- err })
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Delete did not complete")
		return nil
	}
}

func testStore(t *testing.T, f *fakeOmni, fails *int) *store {
	t.Helper()
	return newStore(f.srv.URL, func() string { return "test-token" }, "pages.Tickets/Tree1", func() {
		*fails++
	})
}

func validQuery() string {
	return inputs.EncodeTreeQuery(inputs.TreeQuery{})
}

// seedSharingModel holds one private filter of the viewer's, one filter
// the viewer shared, another author's shared filters with and without
// curation, and one shared with a group outside the access list.
func seedSharingModel(f *fakeOmni) {
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera", "u-other": "Owen", "u-noname": ""}
	f.groups = []fakeGroup{
		{id: "g-eng", name: "Engineering", share: true, curate: true},
		{id: "g-sales", name: "Sales", share: true, curate: false},
		{id: "g-ro", name: "ReadOnly", share: false, curate: false},
	}
	f.rows = []fakeFilter{
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f-mine", name: "mine private", query: validQuery()},
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f-shared", name: "mine shared", query: validQuery(), shared: "g-sales"},
		{scope: "pages.Tickets/Tree1", owner: "u-other", id: "f-ro", name: "owen readonly", query: validQuery(), shared: "g-sales"},
		{scope: "pages.Tickets/Tree1", owner: "u-other", id: "f-edit", name: "owen editable", query: validQuery(), shared: "g-eng"},
		{scope: "pages.Tickets/Tree1", owner: "u-other", id: "f-gone", name: "owen elsewhere", query: validQuery(), shared: "g-zzz"},
		{scope: "pages.Tickets/Tree1", owner: "u-noname", id: "f-noname", name: "nameless author", query: validQuery(), shared: "g-sales"},
		{scope: "pages.Groups/groups-tree", owner: "u-viewer", id: "f-other-scope", name: "elsewhere", query: validQuery()},
	}
	f.defaults["u-viewer\x00pages.Tickets/Tree1"] = fakeDefault{id: "d1", filterID: "f-edit"}
}

func byName(filters []inputs.SavedFilter) map[string]inputs.SavedFilter {
	out := map[string]inputs.SavedFilter{}
	for _, fl := range filters {
		out[fl.Name] = fl
	}
	return out
}

// TestStore_ListMapsSharingModel: the listing reflects omni's model —
// audiences, per-row audience labels, authors, read-only verdicts and
// the viewer's default pointer, including another author's filter.
func TestStore_ListMapsSharingModel(t *testing.T) {
	f := newFakeOmni(t)
	seedSharingModel(f)
	var fails int
	r := doList(t, testStore(t, f, &fails))
	if r.err != nil {
		t.Fatalf("List: %v", r.err)
	}
	if fails != 0 {
		t.Errorf("list called the fail hook %d times, want 0", fails)
	}
	got := byName(r.listing.Filters)
	if len(got) != 6 {
		t.Fatalf("filters = %v, want the 6 rows in scope", names(r.listing.Filters))
	}
	for _, tc := range []struct {
		name                    string
		audience, label, author string
		readOnly, def           bool
	}{
		{"mine private", "", "", "", false, false},
		{"mine shared", "g-sales", "Sales", "", false, false},
		{"owen readonly", "g-sales", "Sales", "Owen", true, false},
		{"owen editable", "g-eng", "Engineering", "Owen", false, true},
		{"owen elsewhere", "g-zzz", "Shared", "Owen", true, false},
		{"nameless author", "g-sales", "Sales", "someone else", true, false},
	} {
		fl, ok := got[tc.name]
		if !ok {
			t.Errorf("missing filter %q", tc.name)
			continue
		}
		if fl.Audience != tc.audience || fl.AudienceLabel != tc.label || fl.Author != tc.author {
			t.Errorf("%q: audience=%q label=%q author=%q, want %q %q %q",
				tc.name, fl.Audience, fl.AudienceLabel, fl.Author, tc.audience, tc.label, tc.author)
		}
		if fl.ReadOnly != tc.readOnly || fl.Default != tc.def {
			t.Errorf("%q: readOnly=%v default=%v, want %v %v",
				tc.name, fl.ReadOnly, fl.Default, tc.readOnly, tc.def)
		}
	}
	// Audiences are the canShare groups, ordered by name.
	var auds []string
	for _, a := range r.listing.Audiences {
		auds = append(auds, a.ID+"="+a.Label)
	}
	want := []string{"g-eng=Engineering", "g-sales=Sales"}
	if fmt.Sprint(auds) != fmt.Sprint(want) {
		t.Errorf("audiences = %v, want %v", auds, want)
	}
}

func names(filters []inputs.SavedFilter) []string {
	var out []string
	for _, fl := range filters {
		out = append(out, fl.Name)
	}
	return out
}

// TestStore_ListIsOneRequestWithoutOwnerFilter: the list is a single
// round trip that filters by scope only — no owner variable, no
// isDefault, and no users-by-kind viewer guess.
func TestStore_ListIsOneRequestWithoutOwnerFilter(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera"}
	f.groups = []fakeGroup{{id: "g-sales", name: "Sales", share: true}}
	f.rows = []fakeFilter{
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f1", name: "mine", query: validQuery()},
	}
	var fails int
	r := doList(t, testStore(t, f, &fails))
	if r.err != nil {
		t.Fatalf("List: %v", r.err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	lists := 0
	for i, doc := range f.docs {
		if !strings.Contains(doc, "savedTreeFilterAccess") {
			continue
		}
		lists++
		if strings.Contains(doc, "$owner") || strings.Contains(doc, "ownerUserId: {_eq") {
			t.Errorf("list request filters by owner:\n%s", doc)
		}
		if strings.Contains(doc, "isDefault") {
			t.Errorf("list request mentions isDefault:\n%s", doc)
		}
		for _, k := range []string{"owner", "ownerUserId", "isDefault"} {
			if _, ok := f.vars[i][k]; ok {
				t.Errorf("list vars carry %q: %v", k, f.vars[i])
			}
		}
		if f.vars[i]["scope"] != "pages.Tickets/Tree1" {
			t.Errorf("list vars = %v, want the scope key", f.vars[i])
		}
		for _, want := range []string{"viewer", "savedTreeFilterAccess", "savedTreeFilters", "savedTreeFilterDefaults", "orderBy: [{field: NAME, direction: ASC}]"} {
			if !strings.Contains(doc, want) {
				t.Errorf("list request lacks %q:\n%s", want, doc)
			}
		}
	}
	if lists != 1 {
		t.Errorf("%d list requests, want exactly one", lists)
	}
	for _, doc := range f.docs {
		if strings.Contains(doc, "users") && !strings.Contains(doc, "_in") {
			t.Errorf("request guesses the viewer through users:\n%s", doc)
		}
	}
	// Every filter belongs to the viewer, so no author-name lookup runs:
	// one request total.
	if len(f.docs) != 1 {
		t.Errorf("%d requests for an all-own list, want 1 (no users lookup)", len(f.docs))
	}
}

// TestStore_ListDefaultPointer: the pointer marks the right filter,
// including another author's; a pointer to a missing filter marks none.
func TestStore_ListDefaultPointer(t *testing.T) {
	f := newFakeOmni(t)
	seedSharingModel(f)
	var fails int
	s := testStore(t, f, &fails)
	marked := func() string {
		t.Helper()
		r := doList(t, s)
		if r.err != nil {
			t.Fatalf("List: %v", r.err)
		}
		for _, fl := range r.listing.Filters {
			if fl.Default {
				return fl.ID
			}
		}
		return ""
	}
	if got := marked(); got != "f-edit" {
		t.Errorf("default = %q, want the other author's filter f-edit", got)
	}
	f.mu.Lock()
	f.defaults["u-viewer\x00pages.Tickets/Tree1"] = fakeDefault{id: "d1", filterID: "gone"}
	f.mu.Unlock()
	if got := marked(); got != "" {
		t.Errorf("default = %q for a missing filter, want none marked", got)
	}
	f.mu.Lock()
	delete(f.defaults, "u-viewer\x00pages.Tickets/Tree1")
	f.mu.Unlock()
	if got := marked(); got != "" {
		t.Errorf("default = %q with no pointer, want none marked", got)
	}
}

// TestStore_UsersLookupPermissionFailureLists: a permission refusal on
// the author-name lookup still yields a listing with "someone else",
// and never calls the fail hook.
func TestStore_UsersLookupPermissionFailureLists(t *testing.T) {
	f := newFakeOmni(t)
	seedSharingModel(f)
	f.usersPermFail = true
	var fails int
	r := doList(t, testStore(t, f, &fails))
	if r.err != nil {
		t.Fatalf("List over a refused users lookup: %v", r.err)
	}
	if fails != 0 {
		t.Errorf("permission refusal called the fail hook %d times, want 0", fails)
	}
	for _, fl := range r.listing.Filters {
		if fl.Author != "" && fl.Author != someoneElse {
			t.Errorf("filter %q author = %q, want %q", fl.Name, fl.Author, someoneElse)
		}
	}
}

// TestStore_UsersLookupAuthFailureFails: an auth failure on the lookup
// reports through the fail hook.
func TestStore_UsersLookupAuthFailureFails(t *testing.T) {
	f := newFakeOmni(t)
	seedSharingModel(f)
	f.usersAuthFail = true
	var fails int
	r := doList(t, testStore(t, f, &fails))
	if r.err == nil {
		t.Fatal("List over a 401 users lookup should error")
	}
	if fails == 0 {
		t.Error("auth failure on the users lookup did not call the fail hook")
	}
}

// TestStore_SaveWritesAudience: creates carry scope, name, query and the
// shared group (the nil UUID for "Only me"); updates rename, re-share
// and unshare; nothing sends an owner or a default.
func TestStore_SaveWritesAudience(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera"}
	var fails int
	s := testStore(t, f, &fails)
	changes := 0
	unsub := s.Changes().Subscribe(func(struct{}) { changes++ })
	defer unsub()

	priv := doSave(t, s, inputs.SavedFilter{Name: "private", Query: inputs.TreeQuery{}})
	if priv.err != nil {
		t.Fatalf("create private: %v", priv.err)
	}
	if priv.filter.Audience != "" {
		t.Errorf("private create returned audience %q, want none", priv.filter.Audience)
	}
	shared := doSave(t, s, inputs.SavedFilter{Name: "team", Query: inputs.TreeQuery{}, Audience: "g-sales"})
	if shared.err != nil {
		t.Fatalf("create shared: %v", shared.err)
	}
	if shared.filter.Audience != "g-sales" {
		t.Errorf("shared create returned audience %q, want g-sales", shared.filter.Audience)
	}
	// Rename the shared filter and re-share it.
	renamed := doSave(t, s, inputs.SavedFilter{ID: shared.filter.ID, Name: "team v2", Query: inputs.TreeQuery{}, Audience: "g-eng"})
	if renamed.err != nil {
		t.Fatalf("re-share: %v", renamed.err)
	}
	if renamed.filter.Name != "team v2" || renamed.filter.Audience != "g-eng" {
		t.Errorf("re-share returned %+v, want the new name and audience", renamed.filter)
	}
	// Unshare it back to private.
	unshared := doSave(t, s, inputs.SavedFilter{ID: shared.filter.ID, Name: "team v2", Query: inputs.TreeQuery{}})
	if unshared.err != nil {
		t.Fatalf("unshare: %v", unshared.err)
	}
	if unshared.filter.Audience != "" {
		t.Errorf("unshare returned audience %q, want none", unshared.filter.Audience)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.rows) != 2 {
		t.Fatalf("rows = %+v, want exactly two", f.rows)
	}
	stored := map[string]fakeFilter{}
	for _, row := range f.rows {
		stored[row.id] = row
	}
	if stored[priv.filter.ID].shared != "" || stored[priv.filter.ID].owner != "u-viewer" {
		t.Errorf("private row = %+v, want the viewer as owner and no group", stored[priv.filter.ID])
	}
	if stored[shared.filter.ID].name != "team v2" || stored[shared.filter.ID].shared != "" {
		t.Errorf("unshared row = %+v, want the new name and no group", stored[shared.filter.ID])
	}
	// The wire: private sends the nil UUID, shared sends the group; no
	// request sends an owner or a default.
	sawNil, sawGroup := false, false
	for i, doc := range f.docs {
		if !strings.Contains(doc, "SavedTreeFilters") || strings.Contains(doc, "savedTreeFilters(") {
			continue
		}
		in, _ := f.vars[i]["in"].(map[string]any)
		for _, k := range []string{"ownerUserId", "owner", "owner_user_id", "isDefault", "is_default"} {
			if _, ok := in[k]; ok {
				t.Errorf("save sends %q: vars %v", k, in)
			}
		}
		if strings.Contains(doc, "createSavedTreeFilters") || strings.Contains(doc, "updateSavedTreeFilters") {
			switch str(in["sharedGroupId"]) {
			case nilGroupID:
				sawNil = true
			case "g-sales", "g-eng":
				sawGroup = true
			default:
				t.Errorf("save sharedGroupId = %v, want nil UUID or a group", in["sharedGroupId"])
			}
		}
		if strings.Contains(doc, "isDefault") || strings.Contains(doc, "$owner") || strings.Contains(doc, "ownerUserId: {_eq") {
			t.Errorf("save carries an owner or default filter:\n%s", doc)
		}
	}
	if !sawNil || !sawGroup {
		t.Errorf("sawNil=%v sawGroup=%v, want a private (nil UUID) and a shared save", sawNil, sawGroup)
	}
	if changes != 4 {
		t.Errorf("Changes fired %d times, want 4 (one per write)", changes)
	}
}

// TestStore_SaveFailures: validation fails before the round trip, a
// server refusal surfaces without a Go prefix chain, and neither
// publishes.
func TestStore_SaveFailures(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera"}
	var fails int
	s := testStore(t, f, &fails)
	changes := 0
	unsub := s.Changes().Subscribe(func(struct{}) { changes++ })
	defer unsub()

	if r := doSave(t, s, inputs.SavedFilter{Name: "  ", Query: inputs.TreeQuery{}}); r.err == nil {
		t.Error("blank name should error")
	}
	big := inputs.TreeQuery{Sort: inputs.QuerySort{Field: strings.Repeat("x", 20000), Dir: inputs.SortAsc}}
	f.mu.Lock()
	docsBefore := len(f.docs)
	f.mu.Unlock()
	if r := doSave(t, s, inputs.SavedFilter{Name: "big", Query: big}); r.err == nil || !strings.Contains(r.err.Error(), "exceeds") {
		t.Errorf("oversize query should fail on the bound, got %v", r.err)
	}
	f.mu.Lock()
	if len(f.docs) != docsBefore {
		t.Error("oversize save ran a round trip, want none (bound checked first)")
	}
	f.mu.Unlock()
	// A server refusal (unknown id) reaches the caller as omni's text.
	if r := doSave(t, s, inputs.SavedFilter{ID: "missing", Name: "ghost", Query: inputs.TreeQuery{}}); r.err == nil {
		t.Error("updating an unknown id should error")
	} else if strings.Contains(r.err.Error(), "savedfilters:") || strings.Contains(r.err.Error(), "graphql:") {
		t.Errorf("refusal carries a Go prefix chain: %v", r.err)
	}
	if changes != 0 {
		t.Errorf("Changes fired %d times over failures, want 0", changes)
	}
}

// TestStore_SetDefaultMovesPointer: the viewer's pointer row is created,
// moved and cleared; clearing an absent pointer is a no-op.
func TestStore_SetDefaultMovesPointer(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera"}
	f.rows = []fakeFilter{
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f1", name: "one", query: validQuery()},
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f2", name: "two", query: validQuery()},
	}
	var fails int
	s := testStore(t, f, &fails)
	changes := 0
	unsub := s.Changes().Subscribe(func(struct{}) { changes++ })
	defer unsub()

	pointer := func() string {
		t.Helper()
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.defaults["u-viewer\x00pages.Tickets/Tree1"].filterID
	}
	if err := doSetDefault(t, s, "f1"); err != nil {
		t.Fatalf("create pointer: %v", err)
	}
	if got := pointer(); got != "f1" {
		t.Errorf("pointer = %q, want f1", got)
	}
	if err := doSetDefault(t, s, "f2"); err != nil {
		t.Fatalf("move pointer: %v", err)
	}
	if got := pointer(); got != "f2" {
		t.Errorf("pointer = %q, want f2", got)
	}
	f.mu.Lock()
	n := len(f.defaults)
	f.mu.Unlock()
	if n != 1 {
		t.Errorf("%d pointer rows, want exactly one", n)
	}
	if err := doSetDefault(t, s, ""); err != nil {
		t.Fatalf("clear pointer: %v", err)
	}
	if got := pointer(); got != "" {
		t.Errorf("pointer = %q after clear, want none", got)
	}
	if err := doSetDefault(t, s, ""); err != nil {
		t.Fatalf("clear absent pointer: %v", err)
	}
	if changes != 3 {
		t.Errorf("Changes fired %d times, want 3 (create, move, clear)", changes)
	}
	// The pointer read carries the scope and nothing else.
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, doc := range f.docs {
		if strings.Contains(doc, "mutation") || !strings.Contains(doc, "savedTreeFilterDefaults") {
			continue
		}
		if f.vars[i]["scope"] != "pages.Tickets/Tree1" {
			t.Errorf("pointer read vars = %v, want the scope key", f.vars[i])
		}
	}
}

// TestStore_Delete: deleting removes the row and publishes; an unknown
// id errors and publishes nothing.
func TestStore_Delete(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera"}
	var fails int
	s := testStore(t, f, &fails)
	created := doSave(t, s, inputs.SavedFilter{Name: "bye", Query: inputs.TreeQuery{}})
	if created.err != nil {
		t.Fatalf("create: %v", created.err)
	}
	changes := 0
	unsub := s.Changes().Subscribe(func(struct{}) { changes++ })
	defer unsub()
	if err := doDelete(t, s, created.filter.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	r := doList(t, s)
	if r.err != nil {
		t.Fatalf("list after delete: %v", r.err)
	}
	if len(r.listing.Filters) != 0 {
		t.Errorf("filters after delete = %+v, want none", r.listing.Filters)
	}
	if changes != 1 {
		t.Errorf("Changes fired %d times, want 1", changes)
	}
	if err := doDelete(t, s, "missing"); err == nil {
		t.Error("deleting an unknown id should error")
	} else if strings.Contains(err.Error(), "savedfilters:") || strings.Contains(err.Error(), "graphql:") {
		t.Errorf("refusal carries a Go prefix chain: %v", err)
	}
	if changes != 1 {
		t.Errorf("Changes fired %d times after a failed delete, want 1", changes)
	}
}

// TestStore_BadQueryRowSkipped: a row whose query text no longer decodes
// is left out of the list, and the list itself still succeeds.
func TestStore_BadQueryRowSkipped(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = "u-viewer"
	f.users = map[string]string{"u-viewer": "Vera"}
	f.rows = []fakeFilter{
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f-good", name: "good", query: validQuery()},
		{scope: "pages.Tickets/Tree1", owner: "u-viewer", id: "f-bad", name: "rotten", query: "hand-edited junk"},
	}
	var fails int
	r := doList(t, testStore(t, f, &fails))
	if r.err != nil {
		t.Fatalf("List: %v", r.err)
	}
	if len(r.listing.Filters) != 1 || r.listing.Filters[0].Name != "good" {
		t.Errorf("filters = %+v, want only [good]", r.listing.Filters)
	}
}

// TestStore_AuthFailureFails: a 401 reports through the fail hook and
// reaches done as an error.
func TestStore_AuthFailureFails(t *testing.T) {
	f := newFakeOmni(t)
	f.fail401 = true
	var fails int
	s := testStore(t, f, &fails)
	r := doList(t, s)
	if r.err == nil {
		t.Fatal("List over a 401 should error")
	}
	if fails == 0 {
		t.Error("auth failure did not call the fail hook")
	}
}

// TestStore_NullViewerIsAnError: a token with no user identity cannot
// have saved filters — the picker shows the error.
func TestStore_NullViewerIsAnError(t *testing.T) {
	f := newFakeOmni(t)
	f.viewer = ""
	var fails int
	r := doList(t, testStore(t, f, &fails))
	if r.err == nil {
		t.Fatal("List with a null viewer should error")
	}
	if !strings.Contains(r.err.Error(), "signed-in person") {
		t.Errorf("null-viewer error = %v, want the signed-in-person message", r.err)
	}
	if fails != 0 {
		t.Errorf("null viewer called the fail hook %d times, want 0", fails)
	}
}

// TestForTree_NilWithoutTokenOrServer: without a token or a server URL
// ForTree returns nil, so the Tree shows no picker.
func TestForTree_NilWithoutTokenOrServer(t *testing.T) {
	if got := ForTree(appsettings.Settings{}, "pages.Tickets/Tree1"); got != nil {
		t.Errorf("empty settings: got %v, want nil", got)
	}
	if got := ForTree(appsettings.Settings{ServerURL: "http://127.0.0.1:9/query"}, "s"); got != nil {
		t.Errorf("no token: got %v, want nil", got)
	}
	if got := ForTree(appsettings.Settings{APIKey: "tok"}, "s"); got != nil {
		t.Errorf("no server: got %v, want nil", got)
	}
	if got := ForTree(appsettings.Settings{ServerURL: "http://127.0.0.1:9/query", APIKey: "tok"}, "s"); got == nil {
		t.Error("token+server should return a store")
	}
}
