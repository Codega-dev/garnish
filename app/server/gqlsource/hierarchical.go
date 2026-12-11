package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// HierarchicalSource is a inputs.DataSource that serves a self-referencing
// tree (rows nested by a parent-id FK column) from a codegen-engine GraphQL
// list query. It exists because the flat Source is deliberately non-nested:
// its Page returns an empty window for any non-root parent. The glimmer Tree's
// Source contract is already lazy and hierarchical — Page(parent, offset,
// limit) plus HasKids on each row — so both of this source's modes satisfy the
// same contract and a bound Tree is oblivious to which is in use:
//
//   - Eager (default): one query pulls the whole scope (ScopeFilter, e.g. an
//     ltree `path _descendant_of X`) up front; the tree is assembled in memory
//     and Page serves roots/children from that index with HasKids known
//     exactly. Best for a bounded scope (a component's requirements) that the
//     user expands freely.
//   - Lazy: Page("") fetches root rows (RootFilter), Page(parentKey) fetches
//     just that parent's children (`{<ParentField>: {_eq: parentKey}}`), each a
//     normal windowed query. Scales to trees too large to prefetch. HasKids is
//     read from HasKidsField (a child-count column) when set, else assumed true
//     (the caret shows; expanding a childless row reveals nothing).
//
// Swapping modes is invisible to the widget, so a consumer can start eager and
// move to lazy when a tree outgrows one prefetch.
//
// **invariant:** every Page emits Total == streamingTotal (-1) — a forward,
// non-addressable stream, like Source.
// **invariant:** a row's RowKey is its GraphQL "id"; HasKids reflects whether
// the row has children (exactly, in eager mode; per HasKidsField/assumed, in
// lazy mode).
type HierarchicalSource struct {
	endpoint string
	apiKey   string
	apiKeyFn func() string
	query    string
	fields   []Field

	parentField string         // camelCase FK column nesting rows, e.g. "parentId"
	hasKidsFld  string         // optional child-count column driving HasKids in lazy mode
	baseFilter  map[string]any // applied to every fetch (e.g. group scope)
	rootFilter  map[string]any // added to the root-level fetch in lazy mode
	scopeFilter map[string]any // the whole-subtree filter for the eager prefetch
	orderBy     []OrderClause  // sibling order (e.g. createdAt ASC)
	selection   []string       // field names selected, incl. parentField/hasKidsFld
	lazy        bool
	pageSize    int
	http        *http.Client

	mu      sync.Mutex
	pending []pendingResult
	changes core.Publisher[inputs.Change]

	loadMu   sync.Mutex // guards the eager one-time load
	loaded   bool
	roots    []inputs.Row
	byParent map[string][]inputs.Row
}

// HierarchyConfig configures a HierarchicalSource. Endpoint, Query, and
// ParentField are required.
type HierarchyConfig struct {
	Endpoint    string
	APIKey      string
	Query       string
	Fields      []Field
	ParentField string // camelCase FK column that nests rows, e.g. "parentId"

	// HasKidsField, when set, is a numeric column whose value drives a row's
	// HasKids in lazy mode (a child-count selected via an aggregate/derived
	// field). When empty, lazy rows assume HasKids=true.
	HasKidsField string

	// BaseFilter is applied to every fetch (both modes) — e.g. a group scope.
	BaseFilter map[string]any
	// RootFilter selects the root rows for the lazy root-level fetch — e.g.
	// {"parentId": {"_is_null": true}} for a null-rooted tree, or a
	// {"parentId": {"_eq": <containerId>}} for a sub-tree hung off a container.
	RootFilter map[string]any
	// ScopeFilter selects the whole sub-tree in one eager prefetch — e.g.
	// {"path": {"_descendant_of": "<ltree>"}}.
	ScopeFilter map[string]any
	// OrderBy sets sibling order (e.g. createdAt ASC).
	OrderBy []OrderClause

	Lazy     bool // false = eager prefetch; true = per-parent fetch on expand
	PageSize int
	HTTP     *http.Client
}

var _ inputs.DataSource = (*HierarchicalSource)(nil)
var _ inputs.Poller = (*HierarchicalSource)(nil)

// NewHierarchical builds a HierarchicalSource from cfg.
func NewHierarchical(cfg HierarchyConfig) *HierarchicalSource {
	pageSize := cfg.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	httpc := cfg.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	fields := append([]Field(nil), cfg.Fields...)

	// The selection always includes the field cells plus the parent column
	// (needed to assemble the tree in eager mode) and the optional child-count
	// column. Duplicates are harmless — buildSelection dedupes.
	selection := make([]string, 0, len(fields)+2)
	for _, f := range fields {
		selection = append(selection, f.Name)
	}
	selection = append(selection, cfg.ParentField)
	if cfg.HasKidsField != "" {
		selection = append(selection, cfg.HasKidsField)
	}

	return &HierarchicalSource{
		endpoint:    cfg.Endpoint,
		apiKey:      cfg.APIKey,
		query:       cfg.Query,
		fields:      fields,
		parentField: cfg.ParentField,
		hasKidsFld:  cfg.HasKidsField,
		baseFilter:  cfg.BaseFilter,
		rootFilter:  cfg.RootFilter,
		scopeFilter: cfg.ScopeFilter,
		orderBy:     append([]OrderClause(nil), cfg.OrderBy...),
		selection:   selection,
		lazy:        cfg.Lazy,
		pageSize:    pageSize,
		http:        httpc,
	}
}

// SetAPIKeyFn installs a dynamic API-key resolver called on every request.
func (h *HierarchicalSource) SetAPIKeyFn(fn func() string) { h.apiKeyFn = fn }

func (h *HierarchicalSource) resolveKey() string {
	if h.apiKeyFn != nil {
		return h.apiKeyFn()
	}
	return h.apiKey
}

// Changes implements data.Source: a broadcast point for mid-life reloads.
func (h *HierarchicalSource) Changes() *core.Publisher[inputs.Change] { return &h.changes }

// Execute runs an arbitrary GraphQL operation (typically a mutation) against
// the source's endpoint with the same key resolution as its fetches. The
// mutation methods below build on it, mirroring the flat Source so a bound
// Tree's edit affordances drive create/update/delete identically in either
// mode.
func (h *HierarchicalSource) Execute(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error) {
	return doGraphQL(ctx, h.http, h.endpoint, h.resolveKey(), query, vars)
}

// Create inserts a row in this source's table and returns the new id. The new
// row's parent field is whatever fields carries; the generic Tree draft has no
// parent slot, so an insert through the pinned "+ row" lands at the root (the
// parent column is absent). Nesting a new row under a specific parent needs a
// caller that supplies the parent id in fields.
func (h *HierarchicalSource) Create(ctx context.Context, fields map[string]any) (string, error) {
	t := typeRoot(h.query)
	q := fmt.Sprintf("mutation($input: %sCreateInput!){ create%s(input: $input){ id } }", t, t)
	data, err := h.Execute(ctx, q, map[string]any{"input": fields})
	if err != nil {
		return "", err
	}
	var out map[string]struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	return out["create"+t].ID, nil
}

// Delete removes the row with id from this source's table.
func (h *HierarchicalSource) Delete(ctx context.Context, id string) error {
	t := typeRoot(h.query)
	q := fmt.Sprintf("mutation($id: ID!){ delete%s(id: $id) }", t)
	_, err := h.Execute(ctx, q, map[string]any{"id": id})
	return err
}

// Update edits the row with id from a partial column set.
func (h *HierarchicalSource) Update(ctx context.Context, id string, fields map[string]any) error {
	t := typeRoot(h.query)
	q := fmt.Sprintf("mutation($id: ID!, $input: %sUpdateInput!){ update%s(id: $id, input: $input){ id } }", t, t)
	_, err := h.Execute(ctx, q, map[string]any{"id": id, "input": fields})
	return err
}

// Columns implements inputs.DataSource. Empty column bindings take the
// field's name, like the flat Source — see bindColumnFields.
func (h *HierarchicalSource) Columns() []inputs.TreeColumn {
	return bindColumnFields(h.fields)
}

// Poll delivers results that arrived from background goroutines since the last
// call. Must be called on the UI goroutine. Implements inputs.Poller.
func (h *HierarchicalSource) Poll() {
	h.mu.Lock()
	pending := h.pending
	h.pending = h.pending[:0]
	h.mu.Unlock()
	for _, r := range pending {
		if r.change != nil {
			h.changes.Publish(*r.change)
		} else {
			r.done(r.page, r.err)
		}
	}
}

// Reload drops the eager cache and asks the bound widget to re-page. A no-op
// content-wise for a lazy source (it holds no cache) beyond the reload signal.
func (h *HierarchicalSource) Reload() {
	h.loadMu.Lock()
	h.loaded = false
	h.roots = nil
	h.byParent = nil
	h.loadMu.Unlock()
	h.mu.Lock()
	h.pending = append(h.pending, pendingResult{change: &inputs.Change{Kind: inputs.ChangeReload}})
	h.mu.Unlock()
}

// Page fetches the rows under parent. It is asynchronous: it returns
// immediately and invokes done from a goroutine (the bound Tree marshals UI
// work via Poll). parent == "" requests the root level.
func (h *HierarchicalSource) Page(parent inputs.RowKey, offset, limit int, done func(inputs.Page, error)) {
	if done == nil {
		return
	}
	if h.lazy {
		go h.pageLazy(parent, offset, limit, done)
		return
	}
	go h.pageEager(parent, offset, done)
}

// pageEager serves parent's rows from the in-memory index, loading the whole
// scope on first use. All of a parent's children come back on the first page
// (offset 0); a follow-up page (offset > 0) is empty, ending the stream.
func (h *HierarchicalSource) pageEager(parent inputs.RowKey, offset int, done func(inputs.Page, error)) {
	if err := h.ensureLoaded(); err != nil {
		h.enqueue(done, inputs.Page{Total: streamingTotal}, err)
		return
	}
	if offset > 0 {
		h.enqueue(done, inputs.Page{Total: streamingTotal}, nil)
		return
	}
	h.loadMu.Lock()
	var rows []inputs.Row
	if parent == "" {
		rows = h.roots
	} else {
		rows = h.byParent[string(parent)]
	}
	h.loadMu.Unlock()
	h.enqueue(done, inputs.Page{Items: rows, Total: streamingTotal}, nil)
}

// eagerScopePage is the window ensureLoaded requests per call while reading
// the whole scope. It shapes request granularity only.
const eagerScopePage = 1000

// ensureLoaded fetches the whole scope once and assembles the parent index.
// A row is a root when its parent id is empty or points outside the fetched
// set (e.g. a requirement whose parent is the component node), so the eager
// scope needn't include the container itself.
func (h *HierarchicalSource) ensureLoaded() error {
	h.loadMu.Lock()
	defer h.loadMu.Unlock()
	if h.loaded {
		return nil
	}
	q := buildQuery(h.query, h.selection, nil, mergeFilters(h.baseFilter, h.scopeFilter), h.orderBy)
	// The whole scope, page by page until the server runs dry: one capped
	// page would drop rows past the cap and promote their children to roots
	// (their parents "outside the set"). A page that brings no row the walk
	// has not seen also ends it — a server ignoring offset would otherwise
	// serve the same window forever.
	var nodes []map[string]any
	seen := map[string]bool{}
	for {
		page, err := fetchPage(context.Background(), h.http, h.endpoint, h.resolveKey(), h.query, q, eagerScopePage, len(nodes))
		if err != nil {
			return err // not cached: a later Page retries the load
		}
		fresh := 0
		for _, n := range page {
			id, _ := n["id"].(string)
			if id != "" && seen[id] {
				continue
			}
			seen[id] = true
			nodes = append(nodes, n)
			fresh++
		}
		if fresh == 0 {
			break
		}
	}

	inSet := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		if id, _ := n["id"].(string); id != "" {
			inSet[id] = true
		}
	}
	byParent := map[string][]inputs.Row{}
	var roots []inputs.Row
	for _, n := range nodes {
		row := rowFromNode(h.fields, n)
		pid, _ := n[h.parentField].(string)
		if pid == "" || !inSet[pid] {
			roots = append(roots, row)
		} else {
			byParent[pid] = append(byParent[pid], row)
		}
	}
	// HasKids is exact: a row has children iff it appears as a parent.
	setHasKids := func(rows []inputs.Row) {
		for i := range rows {
			rows[i].HasKids = len(byParent[string(rows[i].Key)]) > 0
		}
	}
	setHasKids(roots)
	for k := range byParent {
		setHasKids(byParent[k])
	}
	h.roots, h.byParent, h.loaded = roots, byParent, true
	return nil
}

// pageLazy fetches just parent's children (or the roots) as a windowed query.
func (h *HierarchicalSource) pageLazy(parent inputs.RowKey, offset, limit int, done func(inputs.Page, error)) {
	lim := limit
	if lim <= 0 {
		lim = h.pageSize
	}
	q := buildQuery(h.query, h.selection, nil, h.childFilter(parent), h.orderBy)
	nodes, err := fetchPage(context.Background(), h.http, h.endpoint, h.resolveKey(), h.query, q, lim, offset)
	if err != nil {
		h.enqueue(done, inputs.Page{Total: streamingTotal}, err)
		return
	}
	rows := make([]inputs.Row, 0, len(nodes))
	for _, n := range nodes {
		row := rowFromNode(h.fields, n)
		row.HasKids = h.lazyHasKids(n)
		rows = append(rows, row)
	}
	h.enqueue(done, inputs.Page{Items: rows, Total: streamingTotal}, nil)
}

// childFilter builds the per-parent filter for a lazy fetch: the base filter
// plus either the root filter (parent == "") or `{<ParentField>: {_eq: parent}}`.
func (h *HierarchicalSource) childFilter(parent inputs.RowKey) map[string]any {
	if parent == "" {
		return mergeFilters(h.baseFilter, h.rootFilter)
	}
	return mergeFilters(h.baseFilter, map[string]any{
		h.parentField: map[string]any{"_eq": string(parent)},
	})
}

// lazyHasKids decides whether to show an expand caret for a lazily-fetched
// row: the child-count column when configured, otherwise assume it may have
// children (the caret shows; expanding a childless row reveals nothing).
func (h *HierarchicalSource) lazyHasKids(node map[string]any) bool {
	if h.hasKidsFld == "" {
		return true
	}
	switch v := node[h.hasKidsFld].(type) {
	case float64:
		return v > 0
	case int:
		return v > 0
	case bool:
		return v
	default:
		return false
	}
}

// enqueue adds a pending done-callback under the lock; Poll delivers it on the
// UI goroutine.
func (h *HierarchicalSource) enqueue(done func(inputs.Page, error), page inputs.Page, err error) {
	h.mu.Lock()
	h.pending = append(h.pending, pendingResult{done: done, page: page, err: err})
	h.mu.Unlock()
}

// mergeFilters returns a new filter map with a's keys overlaid by b's. Either
// may be nil/empty; the result is nil when both are empty (the "no filter"
// form buildQuery expects).
func mergeFilters(a, b map[string]any) map[string]any {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
