package ticketsource

import (
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

var (
	orderFieldRE = regexp.MustCompile(`field:\s*([A-Za-z_][A-Za-z0-9_]*)`)
	enumNameRE   = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	orderByRE    = regexp.MustCompile(`orderBy:\s*\[[^\]]*\]`)
)

// orderError is omni's refusal of an orderBy field that is not an
// upper-case enum name (<Table>OrderField values are CREATED_AT, not createdAt).
func orderError(root, query string) string {
	for _, ob := range orderByRE.FindAllString(query, -1) {
		for _, m := range orderFieldRE.FindAllStringSubmatch(ob, -1) {
			if !enumNameRE.MatchString(m[1]) {
				return `Argument "orderBy" has invalid value ` + ob[len("orderBy:"):] + `. In element #1: In field "field": Expected type "` + exportName(root) + `OrderField", found ` + m[1] + `.`
			}
		}
	}
	return ""
}

func exportName(root string) string {
	if root == "" {
		return ""
	}
	return strings.ToUpper(root[:1]) + root[1:]
}

var (
	rootRE   = regexp.MustCompile(`^\s*(?:query\s*)?\{\s*(\w+)`)
	idInRE   = regexp.MustCompile(`\bid\s*:\s*\{\s*_in\s*:\s*\[([^\]]*)\]`)
	quotedRE = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
)

// idInFilter returns the ids of an `id: {_in: [...]}` filter in query.
func idInFilter(query string) ([]string, bool) {
	m := idInRE.FindStringSubmatch(query)
	if m == nil {
		return nil, false
	}
	var ids []string
	for _, q := range quotedRE.FindAllStringSubmatch(m[1], -1) {
		if s, err := strconv.Unquote(`"` + q[1] + `"`); err == nil {
			ids = append(ids, s)
		}
	}
	return ids, true
}

// filterByIDIn applies an `id: {_in: [...]}` filter to rows, as omni does; a
// query without that filter keeps every seeded row.
func filterByIDIn(query string, rows []map[string]any) []map[string]any {
	ids, ok := idInFilter(query)
	if !ok {
		return rows
	}
	keep := map[string]bool{}
	for _, id := range ids {
		keep[id] = true
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if id, _ := r["id"].(string); keep[id] {
			out = append(out, r)
		}
	}
	return out
}

// fakeOmni serves list queries from canned rows keyed by root field and
// records every query document.
type fakeOmni struct {
	mu     sync.Mutex
	rows   map[string][]map[string]any
	docs   []string
	viewer map[string]any // nil answers a null viewer: signed out
	srv    *httptest.Server
}

func newFakeOmni(t *testing.T) *fakeOmni {
	t.Helper()
	f := &fakeOmni{rows: map[string][]map[string]any{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		f.mu.Lock()
		f.docs = append(f.docs, req.Query)
		viewer, rows := f.viewer, []map[string]any(nil)
		root := ""
		if strings.Contains(req.Query, "viewer") {
			root = "viewer"
		} else if m := rootRE.FindStringSubmatch(req.Query); m != nil {
			root = m[1]
			rows = f.rows[root]
		}
		f.mu.Unlock()
		rows = filterByIDIn(req.Query, rows)
		if rows == nil {
			rows = []map[string]any{}
		}
		if msg := orderError(root, req.Query); msg != "" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]any{{"message": msg}}})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if root == "viewer" {
			if viewer == nil {
				viewer = map[string]any(nil)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"viewer": viewer}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{root: rows}})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// setViewer pins the signed-in viewer the server answers `{ viewer { id } }`
// with; nil (the default) answers a null viewer, as a signed-out key does.
func (f *fakeOmni) setViewer(id string) {
	f.mu.Lock()
	if id == "" {
		f.viewer = nil
	} else {
		f.viewer = map[string]any{"id": id}
	}
	f.mu.Unlock()
}

func (f *fakeOmni) set(root string, rows ...map[string]any) {
	f.mu.Lock()
	f.rows[root] = rows
	f.mu.Unlock()
}

func (f *fakeOmni) client() *gql.Client { return gql.New(f.srv.URL, "") }

// pageAll pages src from offset 0, polling until the answer lands.
func pageAll(t *testing.T, src *TicketSource) []inputs.Comment {
	t.Helper()
	var got []inputs.Comment
	var gotErr error
	done := false
	src.Page("", 0, 100, func(p data.Page[inputs.Comment], err error) {
		got, gotErr, done = p.Items, err, true
	})
	testwait.UntilDo(t, 2*time.Second, "Page to answer", src.Poll, func() bool {
		return done
	})
	if gotErr != nil {
		t.Fatalf("Page: %v", gotErr)
	}
	return got
}
