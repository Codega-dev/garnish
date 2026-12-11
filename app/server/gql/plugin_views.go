package gql

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// DescribedView is one entry of a plugin's "<name>.views.describe"
// answer: the kind it renders, the typed view to fetch, and optional
// per-state variant sources, all as Go source text — plus the view's Go
// source. Source is the <kind>.glimmer.go bytes as text: compilable Go
// configuration the caller parses with go/ast (views.DocFromGoSource)
// and never executes. The convention mirrors "<name>.config.describe":
// the server only routes the reverse-RPC call and stays out of view
// semantics.
type DescribedView struct {
	Kind   string               `json:"kind"`
	View   string               `json:"view"`
	Source string               `json:"source,omitempty"`
	States []DescribedStateView `json:"states,omitempty"`
}

// DescribedStateView is one per-state variant source inside a
// DescribedView: the workflow-state name it renders plus the variant's
// Go source. State "" is never valid (the default source covers it); the
// caller rejects such variants the same way it rejects invalid sources.
type DescribedStateView struct {
	State  string `json:"state"`
	Source string `json:"source,omitempty"`
}

// DescribeViews asks the live plugin for the view docs it serves, over
// the same /plugin/<handler> shim (and the caller's own bearer) as every
// other plugin call. It is the fallback behind the folder loader: garnish
// reads a plugin's view folders where ones are configured and only asks
// over RPC where none are. An offline plugin errors; the caller keeps its
// compiled views and base fallback instead of failing.
func (c *Client) DescribeViews(ctx context.Context, pluginName string) ([]DescribedView, error) {
	views, _, err := c.Describe(ctx, pluginName)
	return views, err
}

// DescribedPage is one shell-page contribution in a plugin's
// "<name>.views.describe" answer: the destination the plugin offers the
// main widget. The envelope carries it under "pages" beside "views" —
// one method, one key, no fallback: a plugin without pages omits the key
// and contributes nothing. Unknown fields (old and future) decode past.
type DescribedPage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"`
	View  string `json:"view,omitempty"`
}

// Describe calls "<name>.views.describe" and returns both the served
// views and the contributed pages in one round trip. DescribeViews and
// DescribePages split the answer for callers that want one half.
func (c *Client) Describe(ctx context.Context, pluginName string) (views []DescribedView, pages []DescribedPage, err error) {
	name := strings.TrimSpace(pluginName)
	if name == "" || strings.ContainsAny(name, "/? ") {
		return nil, nil, fmt.Errorf("bad plugin name %q", pluginName)
	}
	raw, err := c.PluginCall(ctx, name+".views.describe", map[string]any{})
	if err != nil {
		return nil, nil, err
	}
	var out struct {
		Views []DescribedView `json:"views"`
		Pages []DescribedPage `json:"pages"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, nil, fmt.Errorf("decode %s views: %w", name, err)
	}
	return out.Views, out.Pages, nil
}

// DescribePages asks the live plugin for the shell pages it contributes.
// Empty (nil) when the envelope carries no pages. Transport and decode
// failures error — an offline plugin contributes nothing, and the caller
// keeps placeholders instead of failing.
func (c *Client) DescribePages(ctx context.Context, pluginName string) ([]DescribedPage, error) {
	_, pages, err := c.Describe(ctx, pluginName)
	return pages, err
}
