package gqlsource

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// StringAdapter wraps a Source so it satisfies the string-based widget
// binding interfaces — data.PagedSource[string] for ComboBox and
// data.QuerySource[string] for Autocomplete — by projecting each Row's
// Label. The underlying GraphQL paging, subscription, and Poll plumbing
// is delegated to the wrapped Source.
//
// **invariant:** every Items[i] in a Page returned from Page / Query is
// the Label of the underlying row at the same index.
type StringAdapter struct {
	src     *Source
	changes core.Publisher[data.Change[string]]
	unsub   func()
}

// NewStringAdapter builds an adapter and starts forwarding source-side
// Changes (translated from inputs.Change → data.Change[string]). Call
// Close to drop the subscription when the adapter goes out of scope; not
// calling Close leaks one subscription slot per adapter.
func NewStringAdapter(src *Source) *StringAdapter {
	a := &StringAdapter{src: src}
	a.unsub = src.Changes().Subscribe(func(c inputs.Change) {
		out := data.Change[string]{
			Kind:   c.Kind,
			Parent: c.Parent,
			Index:  c.Index,
			Key:    c.Key,
		}
		if c.Item != nil {
			label := c.Item.Label
			out.Item = &label
		}
		a.changes.Publish(out)
	})
	return a
}

// Close detaches the inputs.Change subscription. Idempotent.
func (a *StringAdapter) Close() {
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
}

// Changes returns the broadcast point widgets subscribe to.
func (a *StringAdapter) Changes() *core.Publisher[data.Change[string]] {
	return &a.changes
}

// Page projects the wrapped Source's Page result to a slice of labels.
// parent is forwarded but the GraphQL backend is flat, so non-empty
// parents return an empty page — same as the wrapped Source.
func (a *StringAdapter) Page(parent data.Key, offset, limit int, done func(data.Page[string], error)) {
	a.src.Page(inputs.RowKey(parent), offset, limit, func(p inputs.Page, err error) {
		if err != nil {
			done(data.Page[string]{Total: p.Total}, err)
			return
		}
		labels := make([]string, len(p.Items))
		for i, r := range p.Items {
			labels[i] = r.Label
		}
		done(data.Page[string]{Items: labels, Total: p.Total}, nil)
	})
}

// Query satisfies data.QuerySource[string] for Autocomplete: it answers
// with the labels containing filter (case-insensitively) across the whole
// table, never only a first page. The search goes to the server as a
// contains rule on the label field when the table's schema can express it
// (Source.QueryPage); otherwise the adapter reads every label (FetchAll)
// and searches that complete set itself. An empty filter lists labels in
// source order.
func (a *StringAdapter) Query(filter string, offset, limit int, done func(data.Page[string], error)) {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		a.Page("", offset, limit, done)
		return
	}
	if ref := a.labelRef(); ref != "" {
		rule := predicate.Node{Op: predicate.OpContains, Ref: ref, Val: filter}
		if a.src.QueryPage(rule, offset, limit, func(p inputs.Page, err error) {
			done(labelsPage(p), err)
		}) {
			return
		}
	}
	data.FetchAll[string](a, "", func(labels []string, err error) {
		if err != nil {
			done(data.Page[string]{}, err)
			return
		}
		needle := strings.ToLower(filter)
		var hits []string
		for _, l := range labels {
			if strings.Contains(strings.ToLower(l), needle) {
				hits = append(hits, l)
			}
		}
		total := len(hits)
		if offset > total {
			offset = total
		}
		end := total
		if limit > 0 && offset+limit < end {
			end = offset + limit
		}
		done(data.Page[string]{Items: hits[offset:end], Total: total}, nil)
	})
}

// labelRef is the rule reference for the label field (the first projected
// field, which Row.Label reads), or "" when the source projects none.
func (a *StringAdapter) labelRef() string {
	cols := a.src.Columns()
	if len(cols) == 0 {
		return ""
	}
	return cols[0].Field
}

// labelsPage projects a row page to its labels.
func labelsPage(p inputs.Page) data.Page[string] {
	labels := make([]string, len(p.Items))
	for i, r := range p.Items {
		labels[i] = r.Label
	}
	return data.Page[string]{Items: labels, Total: p.Total}
}

// Poll delegates to the wrapped Source so the adapter satisfies
// data.Poller. ComboBox / Autocomplete consumers that own a UI tick
// should call Poll on the adapter each frame to drain pending results.
func (a *StringAdapter) Poll() { a.src.Poll() }

// Compile-time assertions: StringAdapter satisfies the three interfaces
// it advertises.
var (
	_ data.PagedSource[string] = (*StringAdapter)(nil)
	_ data.QuerySource[string] = (*StringAdapter)(nil)
	_ data.Poller              = (*StringAdapter)(nil)
)
