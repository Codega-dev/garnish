package omniblocks

import (
	"context"
	"encoding/json"
	"sync"
)

// gqlExecutor is the narrow GraphQL surface omniblocks needs (the canPerform
// permission probe). *gql.Client satisfies it; tests substitute a canned fake.
type gqlExecutor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// pluginCaller is the plugin reverse-RPC surface (*gql.Client satisfies it):
// omni's /plugin/<handler> shim, which mci's requirement edits call through.
type pluginCaller interface {
	PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error)
}

// pluginClient is the UI-thread queue that marshals async results (the
// canPerform probe, mutation callbacks) from background goroutines back onto
// the embed widget's per-frame Update via poll().
//
// **invariant:** pending is only appended from background goroutines and only
// drained by poll(), which runs on the UI goroutine (embed widget Update).
type pluginClient struct {
	mu      sync.Mutex
	pending []func()
}

// newPluginClient builds an empty UI-thread queue.
func newPluginClient() *pluginClient { return &pluginClient{} }

func (c *pluginClient) poll() {
	c.mu.Lock()
	q := c.pending
	c.pending = nil
	c.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (c *pluginClient) enqueue(fn func()) {
	c.mu.Lock()
	c.pending = append(c.pending, fn)
	c.mu.Unlock()
}

// perms is the resolved canPerform pair for one resource.
type perms struct{ read, write bool }

// fetchPerms resolves canPerform(resource, read/write) in one aliased query.
// A transport or GraphQL error yields (read=true, write=false): the fallback
// exists for servers predating the canPerform query — they can still serve
// rows, but we never offer edit affordances we can't verify.
func fetchPerms(ctx context.Context, exec gqlExecutor, resource string) perms {
	raw, err := exec.Execute(ctx,
		`query($r: String!){ read: canPerform(resource: $r, action: "read") write: canPerform(resource: $r, action: "write") }`,
		map[string]any{"r": resource})
	if err != nil {
		return perms{read: true}
	}
	var resp struct {
		Read  bool `json:"read"`
		Write bool `json:"write"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return perms{read: true}
	}
	return perms{read: resp.Read, write: resp.Write}
}
