package gqlsource

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/inputs"
)

// fetchH drives HierarchicalSource.Page and waits for its async done callback,
// polling on the caller's goroutine the way a bound Tree's Update tick does.
func fetchH(t *testing.T, h *HierarchicalSource, parent inputs.RowKey, offset, limit int) (inputs.Page, error) {
	t.Helper()
	type result struct {
		page inputs.Page
		err  error
	}
	ch := make(chan result, 1)
	h.Page(parent, offset, limit, func(p inputs.Page, e error) { ch <- result{p, e} })
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case r := <-ch:
			return r.page, r.err
		case <-tick.C:
			h.Poll()
		case <-deadline:
			t.Fatal("Page did not invoke done within 5s")
			return inputs.Page{}, nil
		}
	}
}

func keysOf(p inputs.Page) []string {
	out := make([]string, len(p.Items))
	for i, r := range p.Items {
		out[i] = string(r.Key)
	}
	return out
}

// The scope: two top-level requirements under component "comp"; r1 has two
// children (c1a, c1b); c1a has one grandchild (g). r2 and c1b are leaves.
//
//	comp
//	├─ r1
//	│  ├─ c1a
//	│  │  └─ g
//	│  └─ c1b
//	└─ r2
const (
	nodeR1  = `{"id":"r1","title":"Req 1","parentId":"comp","childCount":2}`
	nodeR2  = `{"id":"r2","title":"Req 2","parentId":"comp","childCount":0}`
	nodeC1a = `{"id":"c1a","title":"Child A","parentId":"r1","childCount":1}`
	nodeC1b = `{"id":"c1b","title":"Child B","parentId":"r1","childCount":0}`
	nodeG   = `{"id":"g","title":"Grandchild","parentId":"c1a","childCount":0}`
)

func hierConfig(endpoint string, lazy bool) HierarchyConfig {
	return HierarchyConfig{
		Endpoint:     endpoint,
		Query:        "requirements",
		Fields:       []Field{{Name: "title", Column: inputs.TreeColumn{Title: "Requirement"}}},
		ParentField:  "parentId",
		HasKidsField: "childCount",
		RootFilter:   map[string]any{"parentId": map[string]any{"_eq": "comp"}},
		ScopeFilter:  map[string]any{"path": map[string]any{"_descendant_of": "comp"}},
		Lazy:         lazy,
	}
}

// TestHierarchical_Eager proves the eager mode pulls the whole scope in ONE
// query and then serves roots and every parent's children from the in-memory
// index, with HasKids computed exactly from the tree shape.
func TestHierarchical_Eager(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		requests++
		mu.Unlock()
		// One prefetch query returns the entire scope regardless of filter.
		return listJSON("requirements", strings.Join([]string{nodeR1, nodeR2, nodeC1a, nodeC1b, nodeG}, ",")), 200
	})
	h := NewHierarchical(hierConfig(srv.URL, false))

	roots, err := fetchH(t, h, "", 0, 0)
	if err != nil {
		t.Fatalf("roots: %v", err)
	}
	if got := keysOf(roots); len(got) != 2 || got[0] != "r1" || got[1] != "r2" {
		t.Fatalf("roots = %v, want [r1 r2]", got)
	}
	if !roots.Items[0].HasKids {
		t.Error("r1 should have kids")
	}
	if roots.Items[1].HasKids {
		t.Error("r2 is a leaf, should not have kids")
	}
	if roots.Items[0].Label != "Req 1" {
		t.Errorf("r1 label = %q, want Req 1", roots.Items[0].Label)
	}

	kids, err := fetchH(t, h, "r1", 0, 0)
	if err != nil {
		t.Fatalf("children of r1: %v", err)
	}
	if got := keysOf(kids); len(got) != 2 || got[0] != "c1a" || got[1] != "c1b" {
		t.Fatalf("children of r1 = %v, want [c1a c1b]", got)
	}
	if !kids.Items[0].HasKids || kids.Items[1].HasKids {
		t.Errorf("c1a should have kids, c1b should not (got %v/%v)", kids.Items[0].HasKids, kids.Items[1].HasKids)
	}

	gk, err := fetchH(t, h, "c1a", 0, 0)
	if err != nil {
		t.Fatalf("children of c1a: %v", err)
	}
	if got := keysOf(gk); len(got) != 1 || got[0] != "g" {
		t.Fatalf("children of c1a = %v, want [g]", got)
	}

	// A second page of any parent ends the stream (all delivered on page 0).
	empty, _ := fetchH(t, h, "r1", 2, 0)
	if len(empty.Items) != 0 {
		t.Errorf("second page of r1 = %v, want empty", keysOf(empty))
	}

	// The prefetch is the only read: the scope, plus the page that proves it
	// exhausted (this fake ignores offset, so the repeat brings nothing new).
	// Serving roots and children afterwards issues no query at all.
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 2 {
		t.Errorf("eager mode issued %d requests, want 2 (the scope read and its end check)", n)
	}
}

// Regression: the eager prefetch read one page of 5000, so a larger scope
// lost rows and promoted their children to roots. It now pages to the end.
func TestHierarchical_EagerReadsTheWholeScope(t *testing.T) {
	const n = 2500 // more than one eager page
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		off, _ := req.Variables["offset"].(float64)
		lim, _ := req.Variables["limit"].(float64)
		var rows []string
		for i := int(off); i < int(off+lim) && i < n; i++ {
			parent := ""
			if i > 0 {
				parent = "n0"
			}
			rows = append(rows, fmt.Sprintf(`{"id":"n%d","title":"N%d","parentId":%q,"childCount":0}`, i, i, parent))
		}
		return listJSON("requirements", strings.Join(rows, ",")), 200
	})
	h := NewHierarchical(hierConfig(srv.URL, false))
	roots, err := fetchH(t, h, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := keysOf(roots); len(got) != 1 || got[0] != "n0" {
		t.Fatalf("roots = %d rows, want just n0 (children past the first page must not become roots)", len(got))
	}
	kids, err := fetchH(t, h, "n0", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(kids.Items) != n-1 {
		t.Fatalf("children of n0 = %d, want all %d", len(kids.Items), n-1)
	}
}

// TestHierarchical_Lazy proves the lazy mode fetches per parent on expand:
// Page("") queries the root filter, Page(parentKey) queries
// {parentId: {_eq: parentKey}}, and HasKids comes from the child-count column.
// This is the pattern verification for large trees that can't be prefetched.
func TestHierarchical_Lazy(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		queries = append(queries, req.Query)
		mu.Unlock()
		switch {
		case strings.Contains(req.Query, `_eq: "r1"`):
			return listJSON("requirements", nodeC1a+","+nodeC1b), 200
		case strings.Contains(req.Query, `_eq: "c1a"`):
			return listJSON("requirements", nodeG), 200
		case strings.Contains(req.Query, `_eq: "r2"`), strings.Contains(req.Query, `_eq: "c1b"`):
			return listJSON("requirements", ""), 200
		case strings.Contains(req.Query, `_eq: "comp"`):
			// The root filter (parentId _eq the component node).
			return listJSON("requirements", nodeR1+","+nodeR2), 200
		}
		return listJSON("requirements", ""), 200
	})
	h := NewHierarchical(hierConfig(srv.URL, true))

	roots, err := fetchH(t, h, "", 0, 0)
	if err != nil {
		t.Fatalf("roots: %v", err)
	}
	if got := keysOf(roots); len(got) != 2 || got[0] != "r1" || got[1] != "r2" {
		t.Fatalf("roots = %v, want [r1 r2]", got)
	}
	if !roots.Items[0].HasKids || roots.Items[1].HasKids {
		t.Errorf("HasKids from childCount wrong: r1=%v r2=%v, want true/false", roots.Items[0].HasKids, roots.Items[1].HasKids)
	}

	kids, err := fetchH(t, h, "r1", 0, 0)
	if err != nil {
		t.Fatalf("children of r1: %v", err)
	}
	if got := keysOf(kids); len(got) != 2 || got[0] != "c1a" || got[1] != "c1b" {
		t.Fatalf("children of r1 = %v, want [c1a c1b]", got)
	}

	gk, err := fetchH(t, h, "c1a", 0, 0)
	if err != nil {
		t.Fatalf("children of c1a: %v", err)
	}
	if got := keysOf(gk); len(got) != 1 || got[0] != "g" {
		t.Fatalf("children of c1a = %v, want [g]", got)
	}

	// Every expand is its own query — the whole point of lazy loading.
	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 3 {
		t.Fatalf("lazy mode issued %d queries, want 3 (roots, r1, c1a)", len(queries))
	}
	if !strings.Contains(queries[1], `parentId: {_eq: "r1"}`) {
		t.Errorf("expand query did not filter by parent: %q", queries[1])
	}
}
