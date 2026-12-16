package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/server/schemaadmin"
)

// A stand-in omni server, so the page-open tests exercise the real fetch →
// parse → seed → arrange path without a live server.
//
// This matters more than a convenience shim. The bugs that reached users were
// invisible to hermetic tests precisely because those tests hand-built a page
// and never let a schema arrive: nothing seeded, so nothing arranged, so the
// side effects of arranging had nothing to fire into. A fake server puts the
// whole happy path under test at unit-test speed.

// fakeOmni is an httptest server implementing the schema endpoints garnish uses.
//
// The page under test fetches from its own goroutines, so every handler runs
// concurrently: the call counter is mutex-guarded.
type fakeOmni struct {
	*httptest.Server
	DSL string

	mu    sync.Mutex
	calls map[string]int

	// connectionsStatus, when non-zero, is the HTTP status the
	// /auth/connections handler answers with instead of the list.
	connectionsStatus int

	// mutationCount counts /query requests whose operation is a mutation.
	mutationCount int
}

// hits returns the fake server's hit count for path.
func (f *fakeOmni) hits(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

// mutations returns the number of /query requests whose operation was a
// mutation.
func (f *fakeOmni) mutations() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mutationCount
}

// setConnectionsStatus makes the /auth/connections handler answer with
// code (0 restores the default list answer).
func (f *fakeOmni) setConnectionsStatus(code int) {
	f.mu.Lock()
	f.connectionsStatus = code
	f.mu.Unlock()
}

// count records one request for path.
func (f *fakeOmni) count(path string) {
	f.mu.Lock()
	f.calls[path]++
	f.mu.Unlock()
}

// newFakeOmni starts a server serving dsl from GET /schema/dsl and a matching
// structural description from POST /schema/describe. Plan reports a no-op;
// Apply succeeds. Stopped automatically when the test ends.
func newFakeOmni(t *testing.T, dsl string) *fakeOmni {
	t.Helper()
	f := &fakeOmni{DSL: dsl, calls: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/schema/dsl", func(w http.ResponseWriter, r *http.Request) {
		f.count("/schema/dsl")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(f.DSL))
	})
	mux.HandleFunc("/schema/describe", func(w http.ResponseWriter, r *http.Request) {
		f.count("/schema/describe")
		var req struct {
			DSL string `json:"dsl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(describeDSL(req.DSL))
	})
	mux.HandleFunc("/schema/plan", func(w http.ResponseWriter, r *http.Request) {
		f.count("/schema/plan")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(schemaadmin.Result{NoOp: true})
	})
	mux.HandleFunc("/schema/apply", func(w http.ResponseWriter, r *http.Request) {
		f.count("/schema/apply")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(schemaadmin.Result{Reloaded: true})
	})
	mux.HandleFunc("/auth/connections", func(w http.ResponseWriter, r *http.Request) {
		f.count("/auth/connections")
		f.mu.Lock()
		status := f.connectionsStatus
		f.mu.Unlock()
		if status != 0 {
			http.Error(w, "down", status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"connections":[{"name":"google","type":"oidc","display_name":"Google","login":"oidc"}]}`))
	})
	// Anything else (GraphQL, plugin routes) answers empty rather than hanging.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		f.count(r.URL.Path)
		if r.URL.Path == "/query" {
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Query string `json:"query"`
			}
			_ = json.Unmarshal(body, &req)
			q := strings.TrimSpace(req.Query)
			if strings.HasPrefix(strings.ToLower(q), "mutation") {
				f.mu.Lock()
				f.mutationCount++
				f.mu.Unlock()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Server.Close)
	return f
}

// describeDSL turns DSL text into the structural description omni's
// /schema/describe returns: one entry per top-level block, carrying the kind
// flags and the block's field names. Deliberately simple — it exists to drive
// the page, not to reimplement the server's parser.
func describeDSL(dsl string) schemaadmin.DescribeResponse {
	var resp schemaadmin.DescribeResponse
	var cur *schemaadmin.TableDesc
	for _, line := range strings.Split(dsl, "\n") {
		trimmed := strings.TrimSpace(line)
		if m := blockOpenerRe.FindStringSubmatch(trimmed); m != nil {
			resp.Tables = append(resp.Tables, schemaadmin.TableDesc{
				Name:     m[2],
				IsTicket: m[1] == "ticket",
				IsFile:   m[1] == "file",
				IsSeries: m[1] == "series",
				Fields: []schemaadmin.FieldDesc{
					{Name: "id", Type: "uuid", PK: true},
				},
			})
			cur = &resp.Tables[len(resp.Tables)-1]
			continue
		}
		if cur == nil || trimmed == "" || strings.HasPrefix(trimmed, "@") ||
			strings.HasPrefix(trimmed, "#") || trimmed == "}" {
			if trimmed == "}" {
				cur = nil
			}
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 || fields[0] == "id" {
			continue
		}
		cur.Fields = append(cur.Fields, schemaadmin.FieldDesc{
			Name: fields[0],
			Type: baseType(fields[1]),
		})
	}
	return resp
}

// baseType maps a DSL type token to the scalar name describe reports.
func baseType(tok string) string {
	if i := strings.IndexByte(tok, '('); i > 0 {
		return tok[:i] // enum(a,b) → enum, vector(3) → vector
	}
	return tok
}

// useFakeOmni points app settings at f for the duration of the test, in an
// isolated config directory. Isolating the config dir also empties the saved
// session, so a test never opens whatever document the developer last had open.
func useFakeOmni(t *testing.T, f *fakeOmni) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // windows
	t.Setenv("XDG_CONFIG_HOME", dir) // linux
	t.Setenv("HOME", dir)            // darwin

	settings := map[string]string{
		"serverURL":       f.URL + "/query",
		"apiKey":          "test-token",
	}
	body, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	// Mirror appsettings.Path(): <user config dir>/garnish/settings.json.
	cfgDir := filepath.Join(dir, "garnish")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}
