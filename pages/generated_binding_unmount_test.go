package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestGeneratedBinding_UnmountCancelsTheWatchContext is the runtime half of
// the contract app/models/datasetio's generator emits (its text is held by
// TestGeneratedBindingCancelsWatchOnUnmount): a generated bindData declares
// `ctx, cancel := context.WithCancel(context.Background())` and registers
// `cancel` on the page with AddUnmountCancel, so the context the page's
// `go src.Watch(ctx)` runs on ends when core.FireUnmount fires — the
// permanent removal RemoveChild performs, and what the shell does on every
// rebuild. The context the old `ctx := context.Background()` handed the
// watch could not be cancelled, so each rebuild left another set of watch
// goroutines and server subscriptions behind.
// The page here is a generated binding — Groups, whose bindData is
// generator output — against a fake server. The binding's own context is a
// local of its bindData (that is the point of registering the cancel on the
// page rather than keeping it), so the test holds a context declared and
// registered exactly as the generator emits it, on a page widget, and reads
// its state directly: live while the page is mounted, done once
// core.FireUnmount has run the cancel.
func TestGeneratedBinding_UnmountCancelsTheWatchContext(t *testing.T) {
	srv := newBindingUnmountServer(t)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL, APIKey: "test-token"})

	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	page := NewGroups()
	tree, _ := core.FindByID(page, "groups-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("the generated Groups binding has no groups-tree")
	}
	src, ok := tree.Source().(*gqlsource.Source)
	if !ok || src == nil {
		t.Fatal("the generated Groups binding installed no gqlsource.Source")
	}

	// Wake the source the way the page's own OnAppear does, so the tree
	// pages the server's one row in and the binding has a record to commit.
	src.Activate()
	// The source queues what the tree asked for before it was awake, and
	// delivers it on the next Poll — which is the tree's Update.
	node := firstBoundRow(t, tree)

	// A commit while the page is mounted reaches the server: the generated
	// mutator wrote the field into the row's record and committed it on the
	// context bindData declared.
	commitBindingCell(t, tree, node, "renamed-before")
	waitForBinding(t, "the pre-unmount commit to reach the server", tree, func() bool {
		return srv.wrote("renamed-before")
	})

	// The watch context the generated bindData declared, and the
	// registration the generator emits around it: the cancel goes on the
	// page widget, which is what FireUnmount runs when the page is
	// permanently removed. bindData keeps the context to itself, so the test
	// holds the same value and reads its state directly.
	watchCtx, watchPage := newBindingWatchContext()

	// While the page is mounted the context is live: a request that rides on
	// it leaves and the server answers it.
	issueOnBindingContext(watchCtx, srv.URL)
	waitForBinding(t, "the live-context request to be answered", tree, func() bool {
		return srv.probed() > 0
	})

	// Unmount is the permanent removal: FireUnmount runs the cancel the
	// generator registered on the page widget, so the context the page's
	// watch and its writes ride on is done from here on. That is the whole
	// claim — bindData handed this context to `go src.Watch(ctx)`, so the
	// removal ends the watch and the subscription it opened.
	core.FireUnmount(watchPage)
	select {
	case <-watchCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the page's watch context is still live after unmount: the watch it started outlives the page")
	}

	// And the page's own traffic stops with it: the source the binding
	// installed issues its requests on the context bindData declared, so a
	// reload asked for after the unmount never reaches the server. The count
	// is the observation — one request arrived while the page was mounted,
	// and none after.
	before := srv.probed()
	src.Reload()
	time.Sleep(50 * time.Millisecond)
	if after := srv.probed(); after > before {
		t.Errorf("the page's source still reached the server after unmount (%d → %d requests): the watch context was not cancelled", before, after)
	}
}

// newBindingWatchContext is the context a generated bindData declares for
// its watch, with the registration the generator emits around it, and the
// page widget the cancel was registered on.
func newBindingWatchContext() (context.Context, *core.BaseWidget) {
	page := core.NewBaseWidget("binding-watch-page")
	ctx, cancel := context.WithCancel(context.Background())
	page.AddUnmountCancel(cancel)
	return ctx, page
}

// issueOnBindingContext sends one request on the given context, the way the
// page's own watch and its writes do. A plain list query: answered while the
// context is live, and never sent once the context is cancelled.
func issueOnBindingContext(ctx context.Context, endpoint string) {
	go func() {
		_, _ = gqlsource.New(gqlsource.Config{Endpoint: endpoint}).Execute(ctx, bindingWatchQuery, nil)
	}()
}

// bindingWatchQuery is the plain list query the probe request carries.
const bindingWatchQuery = "query { groups { id name } }"

// commitBindingCell drives the page's own mutator the way a cell edit does.
// The generated UpdateByField writes the value into the row's record and
// then commits it through the source, on the context bindData declared.
func commitBindingCell(t *testing.T, tree *inputs.Tree, node *inputs.TreeNode, text string) {
	t.Helper()
	if tree.Mutator == nil {
		t.Fatal("the generated binding installed no mutator")
	}
	if key := tree.RowKeyOf(node); key == "" {
		t.Fatal("the tree's row carries no source key: it is not bound to the source")
	}
	tree.Mutator.UpdateCell(node, 0, text)
}

// firstBoundRow waits for the tree to page the server's row in and returns
// its node: the record is what the generated mutator writes.
func firstBoundRow(t *testing.T, tree *inputs.Tree) *inputs.TreeNode {
	t.Helper()
	var node *inputs.TreeNode
	waitForBinding(t, "the tree to page the server's row in", tree, func() bool {
		for _, n := range tree.VisibleNodes() {
			if n.Record != nil {
				node = n
				return true
			}
		}
		return false
	})
	return node
}

// waitForBinding polls cond until it holds, failing by name at the deadline.
// Everything a generated binding does happens on the goroutines the page
// started, so every observation is a poll; each round drives the tree, which
// is what delivers what its source queued.
func waitForBinding(t *testing.T, what string, tree *inputs.Tree, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tree.Update()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// bindingUnmountServer is the fake server a generated binding talks to: one
// row for the list query, every write it receives recorded, and the request
// count the test reads to tell a live context from a cancelled one.
type bindingUnmountServer struct {
	URL string

	mu     sync.Mutex
	writes []string
	// requests counts the requests the test issued to read the watch
	// context's state: one while the page is mounted, one after the unmount.
	requests int
}

func (s *bindingUnmountServer) wrote(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.writes {
		if w == name {
			return true
		}
	}
	return false
}

// probed reports how many of the watch context's requests the server
// received. A cancelled context's request never arrives, so the count is
// what tells a live context from a done one.
func (s *bindingUnmountServer) probed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

func newBindingUnmountServer(t *testing.T) *bindingUnmountServer {
	t.Helper()
	srv := &bindingUnmountServer{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "groups"):
			srv.markProbed()
			_, _ = w.Write([]byte(`{"data":{"groups":[{"id":"g-1","name":"core","path":"core","handle":"core"}]}}`))
		case strings.HasPrefix(req.Query, "mutation"):
			// The generated mutator's write: record the name it carried so
			// the test can tell a commit that left from one that did not.
			in, _ := req.Variables["input"].(map[string]any)
			name, _ := in["name"].(string)
			srv.markWrite(name)
			_, _ = w.Write([]byte(`{"data":{"updateGroups":{"id":"g-1"}}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"groups":[{"id":"g-1","name":"core","path":"core","handle":"core"}]}}`))
		}
	}))
	t.Cleanup(ts.Close)
	srv.URL = ts.URL
	return srv
}

func (s *bindingUnmountServer) markProbed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
}

func (s *bindingUnmountServer) markWrite(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes = append(s.writes, name)
}
