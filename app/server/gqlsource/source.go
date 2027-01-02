package gqlsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/propvalue"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlws"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/timefmt"
)

const (
	defaultPageSize = 50
	defaultTimeout  = 30 * time.Second
	// streamingTotal is the Page.Total this source always reports. The
	// codegen engine has no total-row-count query, so the source takes
	// inputs.Page's cursor/streaming path (Total == -1): the bound widget
	// requests sequential pages and the scrollbar reflects rows loaded
	// so far, not a server-side count.
	streamingTotal = -1
)

// Field pairs a GraphQL node field with the Tree column that displays it.
type Field struct {
	Name   string            // GraphQL field on the row, e.g. "email"
	Column inputs.TreeColumn // header / sizing for this field's column
}

// Config configures a Source. Endpoint and Query are required. Query is the
// list query field on the GraphQL Query type (e.g. "persons").
type Config struct {
	Endpoint string       // GraphQL HTTP endpoint URL
	APIKey   string       // optional admin-issued Bearer token
	Query    string       // list query field, e.g. "persons"
	Fields   []Field      // row fields to select, in column order
	PageSize int          // rows per fetch; <= 0 uses the default (50)
	HTTP     *http.Client // optional; a 30s-timeout client is used when nil

	// Filter is an optional GraphQL filter literal — keys are camelCase
	// column names matching the engine's `<Table>Filter` input type
	// (e.g. "groupId"). Values are typically string UUIDs for FK fields
	// or enum names; gqlsource handles string/int/bool/float scalars.
	// An empty/nil Filter omits the filter arg entirely so the same
	// Source shape works for tables with or without @scoped.
	Filter map[string]any

	// OrderBy is an optional list of clauses written into the engine's
	// `orderBy: [{ field: <enum>, direction: ASC|DESC }]` argument. The
	// engine's order enum carries unquoted camelCase column names; an
	// empty Direction is treated as ASC.
	OrderBy []OrderClause

	// Eager, when true, starts the source active: Page fetches immediately and
	// Watch connects right away. By default sources start dormant and require
	// Activate() to begin fetching. Set Eager for on-demand sources that are
	// created at the moment the user requests data (not at widget construction).
	Eager bool

	// ExtraFields are additional GraphQL fields to select on each row beyond the
	// displayed columns — the machine values an in-cell dropdown needs but no
	// column shows. A relation dropdown displays the dotted label path (e.g.
	// "state.name") yet commits the foreign-key id ("stateId"), so the id must be
	// selected even though no column renders it. selectionSet dedups, so an
	// ExtraField that a column already selects costs nothing.
	ExtraFields []string

	// RelationKeys maps a relationship column's dotted field path (e.g.
	// "assignee.name") to the foreign-key filter field its values are ids of
	// (e.g. "assigneeId"). A Tree rule on such a column filters on the key;
	// a dotted column absent here cannot be filtered by the query, so the
	// Tree filters it in memory over the complete row set instead.
	RelationKeys map[string]string

	// ShownOnly says the rows are only shown: no cell of them is edited and no
	// row moved or deleted through a widget. The query then leaves out each
	// row's `_access`, which the server works out column by column.
	ShownOnly bool

	// writeFields, when set by NewFromDataset, is the write field per Field
	// (index-aligned), following datasetio's writeFieldFor rule. Nil for a
	// direct New caller, which then falls back to each field's own name.
	writeFields []string
}

// OrderClause is one orderBy entry: a camelCase column-enum name (e.g.
// "path", "createdAt") and a direction. Direction == "" means ASC.
type OrderClause struct {
	Field     string
	Direction string
}

// Source is a inputs.DataSource backed by a remote GraphQL list query in
// the codegen engine's shape: `<plural>(limit, offset): [T!]!`. It pages
// strictly forward, tracking the next offset internally.
//
// **invariant:** every Page the source emits has Total == streamingTotal
// (-1) — it is a forward stream, never a randomly-addressable window.
// **invariant:** a row's RowKey is the GraphQL "id"; the same row always
// maps to the same key, as inputs.DataSource requires.
// **invariant:** when dormant is true, Page returns empty windows and Watch
// blocks until Activate() is called; dormant transitions false→true only
// inside Activate(), which is therefore idempotent.
// pendingResult is one queued Children done-callback or change event waiting
// for Poll. Exactly one of done or change is non-nil.
type pendingResult struct {
	done   func(inputs.Page, error)
	page   inputs.Page
	err    error
	change *inputs.Change // non-nil for a queued ChangeReload
}

type Source struct {
	endpoint    string
	apiKey      string
	apiKeyFn    func() string // when non-nil, called per-request instead of apiKey
	authFailFn  func()        // when non-nil, called once on a 401 auth error
	query       string
	queryText   string
	queryErr    error  // non-nil when a configured name failed validation
	wsURL       string // GraphQL subscription endpoint as ws:// or wss://
	subQuery    string // the subscription operation text
	fields      []Field
	fieldNames  []string // selection set passed to buildQuery; cached for SetFilter
	extraFields []string // extra selections beyond columns (dropdown machine values); cached for SetFilter
	writeFields []string // per-field write field, index-aligned with fields (see writeFieldsFor)
	orderBy     []OrderClause
	pageSize    int
	http        *http.Client

	relationKeys map[string]string // dotted relation path → FK filter field (see Config.RelationKeys)
	labels       RelationLabels    // label-keyed foreign keys (SetRelationLabels); nil = values are ids

	mu           sync.Mutex
	filter       map[string]any  // the binding's filter literal; SetFilter compares against it
	ruleFilter   map[string]any  // the bound Tree's rules, lowered (SetRules); ANDed with filter
	sortOverride *OrderClause    // the bound Tree's sort (SetSort), ahead of orderBy
	schema       schemaState     // the table's filter/order schema (pushdown.go)
	schemaMu     sync.Mutex      // serialises the synchronous `_access` probe (pushdown.go)
	accessProbed bool            // the `_access` probe has answered for this Source
	accessOK     bool            // the probe found `_access` on the row type
	shownOnly    bool            // Config.ShownOnly: never select `_access`
	suspended    bool            // when true, Page yields no rows (master-detail SkipQuery)
	dormant      bool            // true until Activate(); defers fetches and Watch connection
	dormantCh    chan struct{}   // closed by Activate(); Watch blocks on it
	nextOff      int             // offset to send on the next Children call
	exhausted    bool            // last page returned fewer rows than requested — no more
	pending      []pendingResult // queued results for Poll; written by goroutines, drained on UI goroutine
	changes      core.Publisher[inputs.Change]
	fetching     int  // page requests on the network now
	reloadHeld   bool // a backend event came while fetching; one reload follows (publishReload)

	// Rate-limit parking: after a 429 the source answers Page from
	// memory until limitedUntil instead of hitting the network, so a
	// subscription-driven reload storm degrades to quiet errors rather
	// than holding the server's budget at zero. limitStreak counts
	// consecutive limits for the fallback backoff.
	// retryDue asks Poll for one reload when the park ends: nothing else
	// would ask again, so a refused page would stay empty for good.
	limitedUntil time.Time
	limitStreak  int
	retryDue     bool
}

// maxRateLimitBackoff caps the fallback park when the server sends no
// Retry-After: 5s doubling per consecutive limit.
const maxRateLimitBackoff = time.Minute

// Source is the GraphQL implementation of glimmer's inputs.DataSource.
var _ inputs.DataSource = (*Source)(nil)
var _ inputs.Poller = (*Source)(nil)

// Poll delivers all results that arrived from background goroutines since
// the last call. Must be called on the UI goroutine (Tree.Update does
// this automatically). Implements inputs.Poller.
func (s *Source) Poll() {
	s.mu.Lock()
	if s.retryDue && !time.Now().Before(s.limitedUntil) {
		s.retryDue = false
		s.queueReloadLocked()
	}
	// Hand the queue off whole: a result queued while these are delivered
	// starts a fresh slice. Reusing the backing array (pending[:0]) let it
	// overwrite a result not yet delivered.
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, r := range pending {
		if r.change != nil {
			s.changes.Publish(*r.change)
		} else {
			r.done(r.page, r.err)
		}
	}
}

// SetAuthFailFn installs a callback invoked when the source receives an HTTP
// 401 from the server. Use it to clear the stale credential and trigger
// re-authentication. The callback is called from the fetch goroutine.
func (s *Source) SetAuthFailFn(fn func()) { s.authFailFn = fn }

// SetAPIKeyFn installs a dynamic API-key resolver called on every request.
// Use this when the key may change after the source is created (e.g. the user
// updates the token in the settings page). Replaces the static key passed to
// New / NewFromDataset for all subsequent fetches.
func (s *Source) SetAPIKeyFn(fn func() string) { s.apiKeyFn = fn }

// RelationLabels resolves a relation column's filter value when the column
// filters by its related rows' label rather than their id — the picker that
// offers "done" once although each ticket kind owns its own done state.
// *ColumnOptions implements it from the same load that fills the picker.
type RelationLabels interface {
	// KeysByLabel reports whether filter values on foreign key fk are labels.
	KeysByLabel(fk string) bool
	// RelationIDs returns every related id labelled label; ok is false while
	// the ids are unknown or incomplete.
	RelationIDs(fk, label string) (ids []string, ok bool)
}

// SetRelationLabels installs the label resolver for the source's relation
// columns: a rule on a label-keyed foreign key lowers each label to the ids
// carrying it, and is refused (filtered in memory) while they are unknown.
// Install the ColumnOptions whose FilterOptions feed the Tree's picker, so
// the values the picker commits are the values this source reads.
func (s *Source) SetRelationLabels(r RelationLabels) { s.labels = r }

// resolveKey returns the API key for the current request: the dynamic resolver
// when one was installed via SetAPIKeyFn, otherwise the static key from New.
func (s *Source) resolveKey() string {
	if s.apiKeyFn != nil {
		return s.apiKeyFn()
	}
	return s.apiKey
}

// NewFromDataset translates a models.Dataset declaration into a Source.
// fields carries both the GraphQL field names (used to build the paged query)
// and the column metadata (Title, Width) for inputs. The Op must implement
// gql.ListQuery so its QueryField is available; if it does not, the returned
// Source has an empty query and will error on first fetch.
//
// Constant-valued filter Refs (models.RefKindConstant) are resolved into
// concrete filter values. Widget and context Refs are skipped — they require
// the Phase 4 binding runtime and have no value at declaration time.
func NewFromDataset(endpoint, apiKey string, ds models.Dataset, fields []Field) *Source {
	var queryField string
	if lq, ok := ds.Op.(gql.ListQuery); ok {
		queryField = lq.QueryField()
	}
	filter := make(map[string]any, len(ds.Filter))
	for k, ref := range ds.Filter {
		if ref.Kind == models.RefKindConstant {
			// Constant operands resolve immediately, nested under their
			// operator to match the engine's `{col: {_eq: val}}` shape.
			filter[k] = map[string]any{ref.Operator(): ref.Source}
		}
	}
	var orderBy []OrderClause
	for _, oc := range ds.OrderBy {
		orderBy = append(orderBy, OrderClause{Field: oc.Field, Direction: string(oc.Dir)})
	}
	return New(Config{
		Endpoint:     endpoint,
		APIKey:       apiKey,
		Query:        queryField,
		Fields:       fields,
		Filter:       filter,
		OrderBy:      orderBy,
		ExtraFields:  append(append(dropdownExtraFields(ds), funcColumnArgs(ds)...), textPartFields(fields)...),
		RelationKeys: relationKeys(ds),
		writeFields:  writeFieldsFor(ds, fields),
	})
}

// writeFieldsFor returns the write field per Field, index-aligned: the
// relation dropdown's foreign-key field for a relation column (its display
// path is dotted, the commit is the FK), else the column's own field — the
// same rule datasetio's writeFieldFor applies. Fields past the dataset's
// columns keep their own name; a column with no field writes nothing.
func writeFieldsFor(ds models.Dataset, fields []Field) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		if i < len(ds.Columns) {
			c := ds.Columns[i]
			switch {
			case c.Field == "":
				out[i] = ""
			case c.Dropdown != "" && c.FilterSource != nil && c.FilterSource.Kind == "relation" && c.FilterSource.FKField != "":
				out[i] = c.FilterSource.FKField
			default:
				out[i] = c.Field
			}
			continue
		}
		out[i] = f.Name
	}
	return out
}

// textPartFields returns the deduped row fields every column's TextParts read.
// A part may read a field no column shows (a mail row's snippet beside its
// subject column), so each is selected as an extra field, the same path
// relation-dropdown FKs use; selectionSet dedups against the shown columns.
func textPartFields(fields []Field) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range fields {
		for _, p := range f.Column.TextParts {
			if p.Field == "" || seen[p.Field] {
				continue
			}
			seen[p.Field] = true
			out = append(out, p.Field)
		}
	}
	return out
}

// relationKeys maps each relation-backed column's dotted field path to the
// foreign-key filter field its option values are ids of, so a Tree rule on
// "assignee.name" filters the query on "assigneeId".
func relationKeys(ds models.Dataset) map[string]string {
	keys := map[string]string{}
	for _, c := range ds.Columns {
		if c.Field != "" && c.FilterSource != nil && c.FilterSource.Kind == "relation" && c.FilterSource.FKField != "" {
			keys[c.Field] = c.FilterSource.FKField
		}
	}
	return keys
}

// funcColumnArgs returns the deduped arg columns every function-computed
// column reads: selected but never cell-rendered (func columns carry no
// Field, so the factory — not a pre-populated cell — paints them), the
// same extra-fields path relation-dropdown FKs use. selectionSet dedups,
// so an arg a column already selects is harmless.
func funcColumnArgs(ds models.Dataset) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range ds.Columns {
		if c.Func == nil {
			continue
		}
		for _, a := range c.Func.Args {
			if a == "" || seen[a] {
				continue
			}
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}

// its FKField (e.g. "stateId", "assigneeId") — the machine value the dropdown
// commits, distinct from the dotted label path the column shows. Enum dropdowns
// need nothing extra (the column already selects the value). selectionSet
// dedups, so a returned field a column already selects is harmless.
// dropdownExtraFields returns the foreign-key fields an in-cell dropdown needs
// selected but no column displays: for every relation-backed dropdown column,
func dropdownExtraFields(ds models.Dataset) []string {
	var extra []string
	for _, c := range ds.Columns {
		if c.Dropdown != "" && c.FilterSource != nil && c.FilterSource.Kind == "relation" && c.FilterSource.FKField != "" {
			extra = append(extra, c.FilterSource.FKField)
		}
	}
	return extra
}

// FieldsFromColumns pairs a Tree's live columns with their per-column field
// bindings (fields[i] is the GraphQL field shown in column i, authored via the
// designer's column kebab and stored in models.Dataset.Columns). The column's
// header / width / cell type carry through; a column with no binding (fields[i]
// empty or absent) keeps its place and renders empty. This is what the
// generated bindData passes to NewFromDataset, so the source's columns are the
// widget's authored columns, each reading the field its kebab bound it to.
func FieldsFromColumns(cols []inputs.TreeColumn, fields []string) []Field {
	out := make([]Field, len(cols))
	for i, c := range cols {
		name := ""
		if i < len(fields) {
			name = fields[i]
		}
		out[i] = Field{Name: name, Column: c}
	}
	return out
}

// FieldsFromNames builds the projection for a consumer with no column layout
// — a bound container reading rows by Record field, not by column position.
// Each name becomes a Field with a zero Column.
func FieldsFromNames(names []string) []Field {
	out := make([]Field, len(names))
	for i, n := range names {
		out[i] = Field{Name: n}
	}
	return out
}

// New builds a Source from cfg. Endpoint and Query must be set; PageSize and
// HTTP fall back to defaults.
func New(cfg Config) *Source {
	pageSize := cfg.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	httpc := cfg.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	fields := append([]Field(nil), cfg.Fields...)
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.Name
	}
	queryText, queryErr := buildQueryChecked(cfg.Query, names, cfg.ExtraFields, cfg.Filter, cfg.OrderBy)
	wsURL := gqlws.Endpoint(cfg.Endpoint)
	subQuery := fmt.Sprintf("subscription { %sEvents { eventType } }", cfg.Query)
	if queryErr != nil {
		// A subscription is another request carrying the table name; keep the
		// invalid source from dialling anything at all.
		wsURL, subQuery = "", ""
	}
	return &Source{
		endpoint:    cfg.Endpoint,
		apiKey:      cfg.APIKey,
		query:       cfg.Query,
		queryText:   queryText,
		queryErr:    queryErr,
		wsURL:       wsURL,
		subQuery:    subQuery,
		fields:      fields,
		fieldNames:  names,
		writeFields: append([]string(nil), cfg.writeFields...),
		extraFields: append([]string(nil), cfg.ExtraFields...),
		orderBy:     append([]OrderClause(nil), cfg.OrderBy...),
		filter:      cloneFilter(cfg.Filter),
		relationKeys: func() map[string]string {
			m := make(map[string]string, len(cfg.RelationKeys))
			for k, v := range cfg.RelationKeys {
				m[k] = v
			}
			return m
		}(),
		pageSize:  pageSize,
		shownOnly: cfg.ShownOnly,
		http:      httpc,
		dormant:   !cfg.Eager,
		dormantCh: make(chan struct{}),
	}
}

// SetFilter swaps the source's filter literal and re-pages the bound widget
// from the top. It is the dynamic-filter entry point the Phase 4 binding
// runtime drives: a widget value changes, the runtime rebuilds the filter
// map, and calls SetFilter to push it through. When filter is byte-for-byte
// equal to the current one it is a no-op — no query rebuild, no Reload, no
// network round-trip — so redundant emits from a debounced/no-change widget
// don't trigger a refetch.
//
// SetFilter must be called on the UI goroutine (it touches the same state
// Page does under s.mu and publishes a Change the bound widget consumes via
// Poll); the binding runtime's Subscribe callbacks already run there.
func (s *Source) SetFilter(filter map[string]any) {
	s.mu.Lock()
	if filtersEqual(s.filter, filter) {
		s.mu.Unlock()
		return
	}
	s.filter = cloneFilter(filter)
	s.rebuildQueryLocked() // the Tree's rules and sort stay ANDed in
	dormant := s.dormant
	s.mu.Unlock()
	if !dormant {
		s.Reload()
	}
}

// Activate wakes the source from its dormant state: it accepts Page requests,
// triggers an initial reload, and unblocks the Watch goroutine so the
// subscription connects. A no-op when the source is already active. Call it
// from the UI goroutine when the page that owns this source first becomes
// visible.
func (s *Source) Activate() {
	s.mu.Lock()
	if !s.dormant {
		s.mu.Unlock()
		return
	}
	s.dormant = false
	ch := s.dormantCh
	s.nextOff = 0
	s.exhausted = false
	s.pending = append(s.pending, pendingResult{change: &inputs.Change{Kind: inputs.ChangeReload}})
	s.mu.Unlock()
	close(ch)
}

// Activated returns a channel that is closed once the source is active: now,
// for an eager or already-activated source, else when Activate first runs.
// Work that should wait for the page to show (ColumnOptions.PrefetchWhen)
// selects on it.
func (s *Source) Activated() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dormant {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return s.dormantCh
}

// SetSuspended toggles the source's empty state. While suspended every Page
// resolves to an empty window, so a bound widget shows nothing — the
// master-detail "no master row selected" case (SkipQuery). Flipping the state
// publishes a ChangeReload so the bound widget re-pages into (or out of) the
// empty state. A no-op when the state is unchanged.
func (s *Source) SetSuspended(b bool) {
	s.mu.Lock()
	if s.suspended == b {
		s.mu.Unlock()
		return
	}
	s.suspended = b
	s.nextOff = 0
	s.exhausted = false
	s.pending = append(s.pending, pendingResult{change: &inputs.Change{Kind: inputs.ChangeReload}})
	s.mu.Unlock()
}

// cloneFilter returns an independent copy of a filter map so a caller that
// mutates its map after SetFilter can't reach into the source's state. A nil
// or empty map clones to nil (the "no filter" form buildQuery expects).
// Nested operator objects (`{_eq: val}`) are copied one level deep.
func cloneFilter(m map[string]any) map[string]any {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneOperand(v)
	}
	return out
}

// cloneOperand duplicates a filter value: a nested operator map is copied so
// the source doesn't share the caller's inner map; list operands (e.g. the
// []string behind {_nin: [...]}) are copied so a caller that reuses its
// backing array can't reach into the source's state. Scalars pass through.
func cloneOperand(v any) any {
	return cloneValue(v)
}

// cloneValue deep-copies a filter value one structure at a time: operator
// maps recurse, a listed slice type is reallocated ([]any elements that are
// themselves maps recurse), and scalars pass through.
//
// The slice types filter values really carry are the cases below:
// []string (a binding's set clause, e.g. {_nin: []string{...}}), []any (a
// JSON-decoded block filter), []int, []float64, []bool and []map[string]any.
// A slice of any other element type is NOT copied: it is returned unchanged,
// shared with the caller, because guessing at a type's element semantics is
// worse than the sharing. Add the type here (and to asList)
// before a caller can put it in a filter.
func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, vv := range x {
			out[k] = cloneValue(vv)
		}
		return out
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneValue(e)
		}
		return out
	case []int:
		return append([]int(nil), x...)
	case []float64:
		return append([]float64(nil), x...)
	case []bool:
		return append([]bool(nil), x...)
	case []map[string]any:
		out := make([]map[string]any, len(x))
		for i, e := range x {
			out[i] = cloneValue(e).(map[string]any)
		}
		return out
	default:
		// An unlisted slice type: shared, not copied (see the comment above).
		return v
	}
}

// filtersEqual reports whether two filter maps carry the same keys and
// values. Values are GraphQL scalars, list operands (`{_nin: [...]}`), or
// one-level operator objects (`{_eq: val}`); operandEqual compares all of
// them without panicking on uncomparable types. Treat nil and empty as equal.
func filtersEqual(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || !operandEqual(av, bv) {
			return false
		}
	}
	return true
}

// operandEqual compares two filter values: nested operator maps are compared
// key-by-key, bare values by valueEqual. Both paths must stay panic-safe:
// operands arrive as any, and list operators (e.g. {_nin: []string{...}})
// are uncomparable with == — a direct comparison panics and takes down the
// UI goroutine (bugs page, hide-done/hide-waiting switches).
func operandEqual(a, b any) bool {
	return valueEqual(a, b)
}

// valueEqual compares two filter values without panicking on uncomparable
// dynamic types. Operator maps recurse key-by-key; the listed slice types
// compare element-wise through listEqual; everything else is compared by
// propvalue.Equal, which falls back to == and reads an uncomparable dynamic
// type as unequal instead of panicking.
//
// This package's rule for lists is its own, not DeepEqual's: two slices of
// different element types ([]string versus []any, the same ids from a binding
// and from a JSON-decoded block filter) are equal when their elements are,
// and a nil slice equals an empty one — both render the same `[]` literal.
func valueEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	am, aok := a.(map[string]any)
	bm, bok := b.(map[string]any)
	if aok || bok {
		if !aok || !bok || len(am) != len(bm) {
			return false
		}
		for k, av := range am {
			bv, ok := bm[k]
			if !ok || !valueEqual(av, bv) {
				return false
			}
		}
		return true
	}
	if la, ok := asList(a); ok {
		lb, ok := asList(b)
		return ok && listEqual(la, lb)
	}
	if _, ok := asList(b); ok {
		return false
	}
	return propvalue.Equal(a, b)
}

// asList converts a listed slice type to []any. The listed types are exactly
// those cloneValue copies and the callers really pass: []string, []any, []int,
// []float64, []bool and []map[string]any.
func asList(v any) ([]any, bool) {
	switch x := v.(type) {
	case []string:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out, true
	case []any:
		return x, true
	case []int:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out, true
	case []float64:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out, true
	case []bool:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out, true
	case []map[string]any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out, true
	}
	return nil, false
}

// listEqual compares two lists element-wise with valueEqual. Lengths must
// match; a nil and an empty list are equal (both render `[]`).
func listEqual(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !valueEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

// Columns returns the column layout this source advertises to a Tree on
// SetSource — one column per configured Field. Empty column bindings take
// the field's name, so a source-connected tree reads field-keyed (cells,
// funnel refs, row conditions) while its titles, widths and cell types
// carry through untouched. Hand-set bindings win: filling never overwrites
// one.
func (s *Source) Columns() []inputs.TreeColumn {
	return bindColumnFields(s.fields)
}

// bindColumnFields copies each field's widget column, filling an empty
// binding with the field's own name. Positional like FieldsFromColumns:
// the i-th column shows the i-th field.
func bindColumnFields(fields []Field) []inputs.TreeColumn {
	cols := make([]inputs.TreeColumn, len(fields))
	for i, f := range fields {
		cols[i] = f.Column
		if strings.TrimSpace(cols[i].Field) == "" && strings.TrimSpace(f.Name) != "" {
			cols[i].Field = f.Name
		}
	}
	return cols
}

// Changes returns the broadcast point a Tree subscribes to for row-level
// deltas. Watch publishes a ChangeReload on every backend event; Reload
// also publishes one for caller-driven invalidation.
func (s *Source) Changes() *core.Publisher[inputs.Change] { return &s.changes }

// Reload broadcasts a coarse ChangeReload so the bound widget re-pages from
// the first page. Call it after a mutation the source has no finer signal
// for. It also resets the internal offset so the next Children(offset == 0)
// starts cleanly. A no-op when the source is dormant — Activate() issues the
// first reload.
func (s *Source) Reload() {
	s.mu.Lock()
	if s.dormant {
		s.mu.Unlock()
		return
	}
	s.nextOff = 0
	s.exhausted = false
	s.pending = append(s.pending, pendingResult{change: &inputs.Change{Kind: inputs.ChangeReload}})
	s.mu.Unlock()
}

// Execute runs an arbitrary GraphQL operation (typically a mutation)
// against the source's endpoint, authenticated with the same API key, and
// returns the response's raw "data" payload. A GraphQL or transport error
// comes back as a non-nil error. After a successful mutation call Reload
// so the bound widget re-pages from the top.
func (s *Source) Execute(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error) {
	return doGraphQL(ctx, s.http, s.endpoint, s.resolveKey(), query, vars)
}

// typeRoot upcases the first byte of the plural list-query field to form the
// engine's type-name root: "persons" → "Persons", which names create<T> /
// delete<T> / <T>CreateInput. The engine's mutation shape is uniform, so this
// is all a generic create/delete needs — no per-table mutation Op.
//
// A field containing an underscore is returned unchanged: omni names mutations
// after the table as written, and a prefixed table ("acme_Notes") already has a
// list field equal to its table name. No core or packaged table name contains
// an underscore, so the rule cannot misfire on them.
func typeRoot(query string) string {
	if query == "" {
		return query
	}
	if err := ValidateGraphQLName("table", query); err != nil {
		return encodeInvalidQuery(err)
	}
	if strings.Contains(query, "_") {
		return query
	}
	return strings.ToUpper(query[:1]) + query[1:]
}

// Create inserts a row in this source's table from input fields and returns the
// new row id, building the engine's create<T>(input: <T>CreateInput!){ id }
// mutation from the list query field. Fields arrive as a generic map (the
// emitted bindData reads them from the create-form widgets); the server coerces
// them against <T>CreateInput. Call Reload after a successful create to re-page.
func (s *Source) Create(ctx context.Context, fields map[string]any) (string, error) {
	if err := ValidateGraphQLName("table", s.query); err != nil {
		return "", err
	}
	t := typeRoot(s.query)
	q := fmt.Sprintf("mutation($input: %sCreateInput!){ create%s(input: $input){ id } }", t, t)
	data, err := s.Execute(ctx, q, map[string]any{"input": fields})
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

// Delete removes the row with id from this source's table, building the
// engine's delete<T>(id: ID!) mutation from the list query field. Call Reload
// after a successful delete to re-page.
func (s *Source) Delete(ctx context.Context, id string) error {
	if err := ValidateGraphQLName("table", s.query); err != nil {
		return err
	}
	t := typeRoot(s.query)
	q := fmt.Sprintf("mutation($id: ID!){ delete%s(id: $id) }", t)
	_, err := s.Execute(ctx, q, map[string]any{"id": id})
	return err
}

// Update edits the row with id, building the engine's update<T>(id: ID!, input:
// <T>UpdateInput!) mutation from the list query field. fields is the partial
// set of changed columns (the inline cell edit passes the one column it
// changed). The server reports the change back through Watch.
func (s *Source) Update(ctx context.Context, id string, fields map[string]any) error {
	if err := ValidateGraphQLName("table", s.query); err != nil {
		return err
	}
	t := typeRoot(s.query)
	q := fmt.Sprintf("mutation($id: ID!, $input: %sUpdateInput!){ update%s(id: $id, input: $input){ id } }", t, t)
	_, err := s.Execute(ctx, q, map[string]any{"id": id, "input": fields})
	return err
}

// Page fetches the next window of rows. It is asynchronous: it returns
// immediately and invokes done from a goroutine once the HTTP round-trip
// completes (inputs.Tree marshals UI work via Repaint).
//
// The source is flat — a GraphQL list query has no hierarchy — so a
// non-root parent has no children. offset == 0 restarts the stream from
// the first page; any other offset continues from where the previous
// fetch left off.
func (s *Source) Page(parent inputs.RowKey, offset, limit int, done func(inputs.Page, error)) {
	if done == nil {
		return
	}
	if parent != "" {
		s.enqueue(done, inputs.Page{Total: streamingTotal}, nil)
		return
	}

	s.mu.Lock()
	if s.suspended || s.dormant {
		s.mu.Unlock()
		s.enqueue(done, inputs.Page{Total: streamingTotal}, nil)
		return
	}
	if s.queryErr != nil {
		err := s.queryErr
		s.mu.Unlock()
		s.enqueue(done, inputs.Page{Total: streamingTotal}, err)
		return
	}
	if offset == 0 {
		s.nextOff = 0
		s.exhausted = false
	}
	if s.exhausted {
		s.mu.Unlock()
		s.enqueue(done, inputs.Page{Total: streamingTotal}, nil)
		return
	}
	if now := time.Now(); now.Before(s.limitedUntil) {
		// Rate-limit park: answer from memory, no network round-trip.
		// The bound widget keeps showing its PageError state instead of
		// hammering a budget that has nothing left to give.
		wait := s.limitedUntil.Sub(now)
		s.mu.Unlock()
		s.enqueue(done, inputs.Page{Total: streamingTotal}, RateLimitedError{RetryAfter: wait})
		return
	}
	off := s.nextOff
	// Snapshot under the lock: SetFilter, SetRules and SetSort rewrite the
	// query text from the UI goroutine while this page is in flight. The
	// first page probes whether the row type carries `_access` and rebuilds
	// the query to select it, so the first fetch already carries the answer;
	// a server without the field keeps the query byte for byte.
	queryText := s.queryText
	if err := decodeInvalidQuery(queryText); err != nil {
		s.mu.Unlock()
		s.enqueue(done, inputs.Page{Total: streamingTotal}, err)
		return
	}
	s.mu.Unlock()

	lim := limit
	if lim <= 0 {
		lim = s.pageSize
	}

	s.mu.Lock()
	s.fetching++
	s.mu.Unlock()
	go func() {
		defer s.fetchEnded()
		// The probe is a network round-trip: it runs here, off the
		// caller's goroutine.
		if s.accessKnown() {
			s.mu.Lock()
			s.queryText = buildQuery(s.query, s.fieldNames, s.extraFields, s.effectiveFilterLocked(), s.effectiveOrderLocked(), true)
			queryText = s.queryText
			s.mu.Unlock()
		}
		rowsRaw, err := fetchPage(context.Background(), s.http, s.endpoint, s.resolveKey(),
			s.query, queryText, lim, off)
		if err != nil {
			var rl RateLimitedError
			if errors.As(err, &rl) {
				// A 429 is a signal to wait, not a fetch failure to
				// shout about: park the source and let the parked
				// error (and the widget's PageError state) speak
				// once, instead of once per reload.
				s.noteRateLimited(rl.RetryAfter)
			} else {
				log.Printf("gqlsource: fetch %s: %v", s.query, err)
			}
			if _, isAuth := err.(AuthError); isAuth && s.authFailFn != nil {
				s.authFailFn()
			}
			s.enqueue(done, inputs.Page{Total: streamingTotal}, err)
			return
		}
		rows := make([]inputs.Row, 0, len(rowsRaw))
		for _, r := range rowsRaw {
			rows = append(rows, s.fillRowAccess(s.buildRow(r)))
		}
		s.mu.Lock()
		s.nextOff = off + len(rows)
		if len(rows) < lim {
			s.exhausted = true
		}
		s.limitStreak = 0
		s.mu.Unlock()
		s.enqueue(done, inputs.Page{Items: rows, Total: streamingTotal}, nil)
	}()
}

// fetchEnded notes that a page request is over. The last one to end queues the
// reload that backend events asked for meanwhile, after its own result.
func (s *Source) fetchEnded() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetching--
	if s.fetching == 0 && s.reloadHeld {
		s.queueReloadLocked()
	}
}

// noteRateLimited parks fetching after a 429: it honors the server's
// Retry-After when present, else backs off 5s doubling per consecutive
// limit up to maxRateLimitBackoff. Any successful fetch resets the
// streak (see Page). Poll reloads once when the wait is over.
func (s *Source) noteRateLimited(retryAfter time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wait := retryAfter
	if wait <= 0 {
		wait = 5 * time.Second << s.limitStreak
		if wait > maxRateLimitBackoff {
			wait = maxRateLimitBackoff
		}
	}
	s.limitStreak++
	s.limitedUntil = time.Now().Add(wait)
	s.retryDue = true
}

// enqueue adds a pending done-callback under the lock. Safe to call from
// any goroutine; Poll delivers it on the UI goroutine.
func (s *Source) enqueue(done func(inputs.Page, error), page inputs.Page, err error) {
	s.mu.Lock()
	s.pending = append(s.pending, pendingResult{done: done, page: page, err: err})
	s.mu.Unlock()
}

// buildRow turns one GraphQL row into a inputs.Row: the "id" is the RowKey,
// the first field's value is the Label (Tree's column 0 / List mode), and
// every field becomes a text cell. The decoded node is kept as Record so
// field-keyed consumers (bound-container item templates) can read values
// by name rather than column position.
func (s *Source) buildRow(node map[string]any) inputs.Row {
	return rowFromNode(s.fields, node)
}

// rowFromNode turns one decoded GraphQL row into a inputs.Row: the "id" is the
// RowKey, the first field's value is the Label (Tree column 0 / List mode), and
// every field becomes a text cell. The decoded node is kept as Record so
// field-keyed consumers (bound-container item templates) read values by name.
// Shared by the flat Source and the HierarchicalSource.
func rowFromNode(fields []Field, node map[string]any) inputs.Row {
	key, _ := node["id"].(string)
	row := inputs.Row{Key: inputs.RowKey(key), Record: node}
	if len(fields) > 0 {
		row.Label = formatValue(valueAtPath(node, fields[0].Name))
	}
	cells := make([]core.Widget, len(fields))
	texts := make([]string, len(fields))
	for i, f := range fields {
		texts[i] = formatValue(valueAtPath(node, f.Name))
		// Leave the cell slot nil for hook-rendered columns so the Tree builds
		// them through Designer.CellFromType / CellDropdownFor. A pre-populated
		// Label would win over those hooks on a non-Editable tree (Tree.cellFor
		// prefers node.Cells[col]). The hook-rendered cases are an action column
		// (no bound field, rendered as a Button) and the in-cell dropdown / button
		// cell types; a plain field keeps its text Label.
		if f.Name == "" || f.Column.CellType == "Dropdown" || f.Column.CellType == "Button" {
			continue
		}
		cells[i] = inputs.NewLabel(cellID(key, i), displayText(f, node, texts[i]))
	}
	row.Cells = cells
	row.Texts = texts // raw values so an editable Tree can edit them
	return row
}

// clock is the clock displayText formats against; a test replaces it.
var clock = time.Now

// displayText is the text a field's cell shows for raw, the field's formatted
// value text. It follows glimmer's Tree rule (Tree.formatCellDisplay): a
// "date" column shows timefmt.FormatDate and a "datetime" column
// timefmt.FormatDateTime for a value that detects as a time; a column with no
// cell type shows timefmt.Auto for one; any other cell type, and any value that
// is not a time, shows raw unchanged. Detection reads the decoded value first
// so a time.Time and a string timestamp both work, then falls back to raw.
func displayText(f Field, node map[string]any, raw string) string {
	ct := f.Column.CellType
	if ct != "" && ct != "date" && ct != "datetime" {
		return raw
	}
	v, ok := timefmt.Detect(valueAtPath(node, f.Name))
	if !ok {
		if v, ok = timefmt.Detect(raw); !ok {
			return raw
		}
	}
	switch ct {
	case "date":
		return timefmt.FormatDate(v, clock())
	case "datetime":
		return timefmt.FormatDateTime(v, clock())
	}
	return timefmt.Auto(v, clock())
}

// RecordValue reads a possibly-dotted field path from a Row.Record — the
// accessor generated item-template updaters use, so "groupRole.name"
// resolves through the nested relationship object exactly like a column
// cell does. Returns nil for a missing path; FormatRecordValue renders
// that as empty text.
func RecordValue(record map[string]any, path string) any {
	if record == nil {
		return nil
	}
	return valueAtPath(record, path)
}

// FormatRecordValue renders a RecordValue result as display text using the
// same scalar formatting the Tree cells use.
func FormatRecordValue(record map[string]any, path string) string {
	return formatValue(RecordValue(record, path))
}

// valueAtPath reads a possibly-dotted field path from a decoded row: "name"
// returns node["name"]; "groupRole.name" returns node["groupRole"]["name"]
// (the nested object a relationship selection produces). A missing key or a
// non-object intermediate yields nil, which formatValue renders empty.
func valueAtPath(node map[string]any, path string) any {
	head, rest, nested := strings.Cut(path, ".")
	if !nested {
		return node[path]
	}
	sub, ok := node[head].(map[string]any)
	if !ok {
		return nil
	}
	return valueAtPath(sub, rest)
}

// SetRecordValue writes a possibly-dotted field path into a Row.Record, the
// write-side twin of RecordValue. Missing intermediate objects are created, so
// a relation label path lands even on a row whose join came back null.
//
// A committed cell edit calls this so the row keeps reading correctly until the
// next fetch. Without it the record still holds the pre-edit value: the visible
// control shows the new one, but any rebuild of that cell — a column
// invalidation, a re-layout that drops the cache — silently reverts the display
// to what the server last sent.
func SetRecordValue(record map[string]any, path string, val any) {
	if record == nil || path == "" {
		return
	}
	head, rest, nested := strings.Cut(path, ".")
	if !nested {
		record[path] = val
		return
	}
	sub, ok := record[head].(map[string]any)
	if !ok {
		sub = map[string]any{}
		record[head] = sub
	}
	SetRecordValue(sub, rest, val)
}

// OptionLabel is the label an option list shows for value, or value itself when
// the list doesn't carry it (options still warming, or a stale row whose value
// has since been removed from the set).
func OptionLabel(opts []Option, value string) string {
	for _, o := range opts {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

// cellID is a stable, unique widget id for the cell at (rowKey, col).
func cellID(rowKey string, col int) string {
	return "gqlcell-" + rowKey + "-" + strconv.Itoa(col)
}

// formatValue renders a JSON-decoded field value as display text. GraphQL
// scalars arrive as string (ID/Time/Decimal/String), float64 (Int), or bool;
// a missing or null field renders empty.
func formatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}
