package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"

	"github.com/ricochet2200/glimmer/core"
)

// RecordConfig configures a RecordSource. Endpoint and Query are required.
// Query is the list query field on the GraphQL Query type (e.g. "tickets");
// the single-row field is derived as "<Query>ByID", the engine's by-id shape.
type RecordConfig struct {
	Endpoint string
	APIKey   string
	Query    string   // list query field, e.g. "tickets"
	Fields   []string // column paths to select; "id" is always included
	HTTP     *http.Client
}

// RecordSource fetches one row of a table by id and exposes its column values —
// the data context a record-bound container and its field widgets read. It is
// the single-entity counterpart to Source: where Source answers "the rows
// matching this filter", RecordSource answers "this one row, by id". Fetches
// run on a background goroutine and land on Poll (the UI goroutine), matching
// the rest of gqlsource; Changes fires after each successful load so bound
// fields refresh.
//
// **invariant:** Row returns the most recently fetched row for the current id,
// or nil before the first successful fetch and after SetID("") clears it.
// **invariant:** a fetch that overlapped a write (HoldFetches) is never
// applied: it may carry the value from before the write, so it is made again.
// **invariant:** ID is the id last passed to SetID — the id a write-back
// Update targets — regardless of whether a fetch has completed.
type RecordSource struct {
	endpoint string
	apiKey   string
	apiKeyFn func() string
	query    string
	fields   []string
	http     *http.Client

	mu          sync.Mutex
	id          string
	row         map[string]any
	pending     []recordResult
	pendingOpts []func()
	watched     []*TransitionOptions
	changes     core.Publisher[struct{}]
	// accessProbed / accessOK mirror Source's `_access` probe (pushdown.go):
	// whether the row type carries `_access`, learned once per source. A
	// probe that fails transiently is not remembered, so a later fetch retries.
	accessProbed bool
	accessOK     bool
	// writing counts the writes under way and writes the ones ever begun; see
	// HoldFetches.
	writing int
	writes  int
	// finished holds the outcomes of writes awaiting Poll.
	finished []func()
}

// recordResult is one queued fetch outcome awaiting Poll. A zero value (empty
// id, nil row, nil err, nil done) is the "record cleared" signal SetID("")
// queues.
//
// id is the record the outcome is FOR, not necessarily the one the source is on
// now: fetches run concurrently and land in completion order, so a slow answer
// for a row the user has already moved off can arrive last. Poll compares.
//
// writes is the source's count of writes when the fetch was sent.
type recordResult struct {
	id     string
	row    map[string]any
	err    error
	done   func(error)
	writes int
}

// NewRecord builds a RecordSource from cfg. HTTP falls back to a 30s client.
func NewRecord(cfg RecordConfig) *RecordSource {
	httpc := cfg.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	return &RecordSource{
		endpoint: cfg.Endpoint,
		apiKey:   cfg.APIKey,
		query:    cfg.Query,
		fields:   append([]string(nil), cfg.Fields...),
		http:     httpc,
	}
}

// SetAPIKeyFn installs a per-request key resolver (auth refresh), mirroring
// Source.SetAPIKeyFn.
func (s *RecordSource) SetAPIKeyFn(fn func() string) { s.apiKeyFn = fn }

func (s *RecordSource) resolveKey() string {
	if s.apiKeyFn != nil {
		return s.apiKeyFn()
	}
	return s.apiKey
}

// Changes publishes after each successful fetch (and on clear) so a bound
// container re-applies the record to its fields.
func (s *RecordSource) Changes() *core.Publisher[struct{}] { return &s.changes }

// ID returns the id the source is currently pointed at (the write-back target).
func (s *RecordSource) ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

// SetID points the source at a record id and fetches it. An empty id clears the
// current row — the container is then in create / no-record mode — and queues a
// change so bound fields blank out. A no-op when id is unchanged.
func (s *RecordSource) SetID(id string) {
	s.mu.Lock()
	if id == s.id {
		s.mu.Unlock()
		return
	}
	s.id = id
	if id == "" {
		s.row = nil
		s.pending = append(s.pending, recordResult{})
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.Fetch(nil)
}

// Row returns a copy of the current record's fields, or nil before the first
// successful fetch.
func (s *RecordSource) Row() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.row == nil {
		return nil
	}
	out := make(map[string]any, len(s.row))
	for k, v := range s.row {
		out[k] = v
	}
	return out
}

// Reload re-fetches the current id — used after a write to pick up server-
// computed fields (a done-state rollup, a resolved_at timestamp).
func (s *RecordSource) Reload() { s.Fetch(nil) }

// SetRowValue writes one field into the stored row after a write-back the
// server accepted, so the scope's row takes the new value without a refetch.
// A no-op when no row is stored yet.
func (s *RecordSource) SetRowValue(field string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.row != nil {
		s.row[field] = value
	}
}

// HoldFetches marks a write to the current row as under way until finish is
// called, from any goroutine, with what to do about its outcome; the next Poll
// does it, on the UI goroutine. A fetch sent before that may answer with the
// value the write replaced, so Poll holds such an answer back and, once no
// write is under way, fetches again instead of applying it.
func (s *RecordSource) HoldFetches() (finish func(outcome func())) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writing++
	s.writes++
	return func(outcome func()) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.finished = append(s.finished, outcome)
	}
}

// Fetch asynchronously loads the current id; done (optional) fires on Poll with
// the fetch error (nil on success). A no-op — done invoked immediately — when
// no id is set.
func (s *RecordSource) Fetch(done func(error)) {
	s.mu.Lock()
	id, writes := s.id, s.writes
	key := s.resolveKey()
	s.mu.Unlock()
	if id == "" {
		if done != nil {
			done(nil)
		}
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()
		// Probe (once) whether the row type carries `_access`, so the fetch
		// selects it when the server has it and stays byte-for-byte the plain
		// query when it doesn't — same rule as Source.Page.
		query := buildRecordQuery(s.query, s.fields, s.accessKnown(ctx))
		row, err := fetchRecord(ctx, s.http, s.endpoint, key, query, s.query, id)
		s.mu.Lock()
		s.pending = append(s.pending, recordResult{id: id, row: row, err: err, done: done, writes: writes})
		s.mu.Unlock()
	}()
}

// Poll drains fetch results on the UI goroutine: updates the row, fires
// Changes, and invokes done callbacks. Call it from the bound container's
// Update, as Tree does for its Source.
//
// An outcome for an id the source has since moved off is discarded rather than
// applied. Selecting rows faster than the server answers otherwise leaves the
// form on whichever response happened to land last — which is usually the row
// BEFORE the one selected, and reads as an off-by-one in the master widget
// rather than as a race down here. done still fires: the caller asked about a
// specific fetch and is owed its outcome either way.
func (s *RecordSource) Poll() {
	s.mu.Lock()
	pending := s.pending
	s.pending = nil
	opts := s.pendingOpts
	s.pendingOpts = nil
	watched := s.watched
	finished := s.finished
	s.finished = nil
	current := s.id
	s.mu.Unlock()
	for _, outcome := range finished {
		outcome()
		s.mu.Lock()
		s.writing--
		s.writes++ // a fetch sent during the write is as doubtful
		s.mu.Unlock()
	}
	// A transitions cache answers per current-state id, so its first answer for
	// a row always arrives after that row did. Draining it here folds it into
	// the same "re-apply the row" step the option lists use — the scope has one
	// pump, and everything asynchronous it depends on lands through this.
	for _, t := range watched {
		if t.Drain() {
			opts = append(opts, func() {})
		}
	}
	// Options first, then the row: a field that picks its value out of an
	// option list can only resolve it once the list is there.
	for _, fn := range opts {
		fn()
	}
	if len(opts) > 0 {
		// Re-apply the current row against the options that just arrived. A
		// combo's SetValue resolves against the list it holds AT THE TIME, and
		// the row almost always lands first — so without this the field keeps
		// the empty selection it made when the list was still empty.
		s.changes.Publish(struct{}{})
	}
	for _, r := range pending {
		if r.err != nil {
			// A failed fetch used to vanish here, leaving a form that simply
			// never filled in and no way to tell a broken query from a row the
			// person hasn't picked yet. The list Source logs its fetches; so
			// does this one.
			log.Printf("gqlsource: fetch %sByID %s: %v", s.query, r.id, r.err)
		}
		if r.err == nil && r.id == current {
			s.mu.Lock()
			if r.id != "" && r.writes != s.writes {
				hold := s.writing > 0
				if hold {
					s.pending = append(s.pending, r)
				}
				s.mu.Unlock()
				if !hold {
					s.Fetch(r.done)
				}
				continue
			}
			s.row = r.row
			s.mu.Unlock()
			s.changes.Publish(struct{}{})
		}
		if r.done != nil {
			r.done(r.err)
		}
	}
}

// LoadOptions fetches an option list for one of the record's foreign-key fields
// and hands it to apply on the next Poll — the UI goroutine — then republishes
// Changes so the row re-applies against the list that just arrived.
//
// It rides on the record source rather than standing alone because the scope
// already has exactly one pump (the container's OnUpdate calls Poll), and a
// second async producer with its own delivery would need a second one. A field
// bound to an FK column holds an id; without the list it can only ever render
// that id, or nothing.
//
// Best-effort: a failed fetch leaves the field with no options, which is the
// state it was already in. There is nothing useful to do with the error here —
// the field still shows whatever the row gave it.
func (s *RecordSource) LoadOptions(q ValueQuery, apply func([]Option)) {
	if apply == nil || q.Table == "" {
		return
	}
	if q.Limit <= 0 {
		q.Limit = optionListCap
	}
	key := s.resolveKey()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
		defer cancel()
		opts, err := FetchValues(ctx, s.http, s.endpoint, key, q)
		if err != nil {
			return
		}
		s.mu.Lock()
		s.pendingOpts = append(s.pendingOpts, func() { apply(opts) })
		s.mu.Unlock()
	}()
}

// WatchTransitions folds a per-row transition cache into this source's pump.
// When the cache reports new results, Poll republishes Changes so the record's
// Apply re-runs and the field picks up the moves that just landed.
//
// TransitionOptions.For is deliberately non-blocking — a miss starts a fetch and
// returns nil — so a field asking it during Apply gets nothing the first time
// and must be asked again. In a Tree the host does that by invalidating cells;
// a record scope has no cells, so it re-applies the whole row instead.
func (s *RecordSource) WatchTransitions(t *TransitionOptions) {
	if t == nil {
		return
	}
	s.mu.Lock()
	s.watched = append(s.watched, t)
	s.mu.Unlock()
}

// ConstLabel adapts a fixed string to ComboBox.RenderValue, which paints the
// trigger regardless of what is selected. It is how a transition picker shows
// the state a row IS IN while offering only the states it can move to — the
// current state is never one of its own legal transitions, so there is nothing
// selected to render.
func ConstLabel(s string) func([]int) string {
	return func([]int) string { return s }
}

// buildRecordQuery assembles the single-row query in the engine's by-id shape:
// <query>ByID(id: $id) { id …fields }. id is always selected (buildSelection
// prepends it), since it is the record's key. When withAccess is set the row's
// `_access { writable delete moves }` is selected too — only when the row type
// carries it, per accessKnown.
func buildRecordQuery(queryField string, fields []string, withAccess ...bool) string {
	if len(withAccess) > 0 && withAccess[0] {
		fields = append(append([]string{}, fields...), "_access { writable delete moves }")
	}
	return fmt.Sprintf("query($id: ID!) { %sByID(id: $id) { %s } }",
		queryField, buildSelection(fields))
}

// accessKnown reports whether the row type carries `_access`, probing once
// and remembering the answer. It is called from the fetch goroutine, never
// the UI goroutine. A failed probe is not remembered, so a later fetch retries.
func (s *RecordSource) accessKnown(ctx context.Context) bool {
	s.mu.Lock()
	if s.accessProbed {
		ok := s.accessOK
		s.mu.Unlock()
		return ok
	}
	s.mu.Unlock()
	if v, ok := accessCache.Load(endpointKey(s.endpoint, s.query)); ok {
		s.mu.Lock()
		s.accessProbed, s.accessOK = true, v.(bool)
		s.mu.Unlock()
		return v.(bool)
	}
	has, answered := rowTypeHasAccessRecord(ctx, s)
	if !answered {
		return false
	}
	accessCache.Store(endpointKey(s.endpoint, s.query), has)
	s.mu.Lock()
	s.accessProbed, s.accessOK = true, has
	s.mu.Unlock()
	return has
}

// rowTypeHasAccessRecord is rowTypeHasAccess for a RecordSource, whose probe
// needs only the source's endpoint, key and HTTP client.
func rowTypeHasAccessRecord(ctx context.Context, s *RecordSource) (has, answered bool) {
	raw, err := doGraphQL(ctx, s.http, s.endpoint, s.resolveKey(),
		`query RowType($f: String!) { __type(name: $f) { fields { name } } }`,
		map[string]any{"f": rowTypeName(s.query)})
	if err != nil {
		return false, false
	}
	var resp struct {
		Type *struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return false, false
	}
	if resp.Type == nil {
		return false, true
	}
	for _, f := range resp.Type.Fields {
		if f.Name == "_access" {
			return true, true
		}
	}
	return false, true
}

// Update edits the row with id, building the engine's update<T>(id: ID!, input:
// <T>UpdateInput!) mutation from the list query field — the same generic update
// Source.Update sends. fields is the partial set of changed columns (a record
// write-back passes the one field it changed).
func (s *RecordSource) Update(ctx context.Context, id string, fields map[string]any) error {
	if err := ValidateGraphQLName("table", s.query); err != nil {
		return err
	}
	t := typeRoot(s.query)
	q := fmt.Sprintf("mutation($id: ID!, $input: %sUpdateInput!){ update%s(id: $id, input: $input){ id } }", t, t)
	_, err := doGraphQL(ctx, s.http, s.endpoint, s.resolveKey(), q, map[string]any{"id": id, "input": fields})
	return err
}

// fetchRecord runs the by-id query and returns the row's fields. A nil row (no
// error) means the id resolved to null — the record does not exist.
func fetchRecord(ctx context.Context, client *http.Client, endpoint, apiKey, queryText, queryField, id string) (map[string]any, error) {
	data, err := doGraphQL(ctx, client, endpoint, apiKey, queryText, map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	var byField map[string]json.RawMessage
	if err := json.Unmarshal(data, &byField); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding response data: %w", err)
	}
	field := queryField + "ByID"
	raw, ok := byField[field]
	if !ok {
		return nil, fmt.Errorf("gqlsource: response has no %q field", field)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding %s: %w", field, err)
	}
	return row, nil
}
