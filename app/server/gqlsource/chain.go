package gqlsource

import (
	"context"
	"net/http"
	"sync"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// chainPageSize is the per-fetch window when a level Fetch asks for "all
// remaining" (limit <= 0): small enough to stay under engine limits, paged
// forward until a short page ends the stream.
const chainPageSize = 50

// ChainSource is an inputs.ChainedSource fed level by level from GraphQL
// list queries: each depth queries its own table, scoped to the parent row
// by the level's foreign-key field. It satisfies databinding.FilterSource —
// SetFilter re-scopes the root level (the dataset's own Filter, e.g. a
// search box) and reloads — plus the generated binding's Activate / Watch /
// Reload / SetAPIKeyFn / SetAuthFailFn seams, so chained datasets emit
// through the same bindData shape as flat ones.
//
// Live backend events are not subscribed per level in v1: Watch is a no-op
// and freshness comes from Reload (mutation paths call the binding's
// Refresh, which reloads). Per-level subscriptions can arrive later without
// changing the emitted shape.
type ChainSource struct {
	*inputs.ChainedSource

	mu       sync.Mutex
	endpoint string
	httpc    *http.Client
	apiKey   string
	apiKeyFn func() string
	authFail func()
	base     map[string]any
}

// Compile-time proof the chain source plugs into the generated binding:
// a Tree DataSource and a filter-driven binding source at once.
var (
	_ inputs.DataSource = (*ChainSource)(nil)
	_ chainFilterSource = (*ChainSource)(nil)
)

// chainFilterSource is the databinding.FilterSource shape (SetFilter) without
// importing the databinding package from gqlsource.
type chainFilterSource interface {
	SetFilter(map[string]any)
}

// ChainFromLevels builds the chained source for levels: Levels[0] serves
// the roots unscoped; each deeper level filters ParentField {_eq: parent
// id}, where the id reads out of the parent row's Record under ParentValue
// (default "id"). Each level projects its Label, its Columns and its Extra
// fields; Columns map the level's own fields onto the Tree's shared column
// slots, and the Record carries the link fields the next depth scopes
// against. A writable level (see levelWritable) also gets create/update/delete
// mutators, with ParentField filled from the parent row on insert.
func ChainFromLevels(endpoint, apiKey string, levels []models.LevelBinding) *ChainSource {
	s := &ChainSource{endpoint: endpoint, apiKey: apiKey}
	chain := make([]inputs.ChainLevel, 0, len(levels))
	for i, l := range levels {
		l := l
		depth := i
		lvl := inputs.ChainLevel{
			Name:    l.Table,
			Columns: l.Columns,
			Fetch: func(parent inputs.Row, offset, limit int) (inputs.Page, error) {
				return s.fetchLevel(depth, l, parent, offset, limit)
			},
		}
		s.attachMutators(&lvl, depth, l)
		chain = append(chain, lvl)
	}
	s.ChainedSource = &inputs.ChainedSource{Levels: chain}
	return s
}

// SetAPIKeyFn installs the token reader Fetch calls per round-trip, so key
// rotation applies without rebuilding the source. A nil fn keeps the
// construction-time key.
func (s *ChainSource) SetAPIKeyFn(fn func() string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apiKeyFn = fn
}

// SetAuthFailFn installs the callback Fetch invokes on an auth error,
// mirroring Source.
func (s *ChainSource) SetAuthFailFn(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authFail = fn
}

// SetFilter re-scopes the root level (the dataset's own Filter) and
// reloads. Deeper levels stay parent-scoped; their base never changes.
func (s *ChainSource) SetFilter(filter map[string]any) {
	s.mu.Lock()
	s.base = cloneFilter(filter)
	s.mu.Unlock()
	s.Reload()
}

// Activate is a no-op: chain levels fetch on first Page without a dormant
// state. Present so generated bindData compiles unchanged.
func (s *ChainSource) Activate() {}

// Watch is a no-op in v1 (see ChainSource): freshness comes from Reload.
// Present so generated bindData compiles unchanged.
func (s *ChainSource) Watch(context.Context) {}

// fetchLevel runs one level's query synchronously (ChainedSource.Page
// already moved off the UI goroutine): root takes the SetFilter base,
// deeper levels merge ParentField {_eq: parent id}, then pages forward to
// fill the requested window.
func (s *ChainSource) fetchLevel(depth int, l models.LevelBinding, parent inputs.Row, offset, limit int) (inputs.Page, error) {
	filter := map[string]any{}
	if depth == 0 {
		s.mu.Lock()
		for k, v := range s.base {
			filter[k] = cloneValue(v)
		}
		s.mu.Unlock()
	} else {
		id, ok := parent.Record[parentValueKey(l)].(string)
		if !ok || id == "" {
			return inputs.Page{Total: 0}, nil
		}
		filter[l.ParentField] = map[string]any{"_eq": id}
	}
	names := projection(l)
	queryText := buildQuery(l.Table, names, nil, filter, nil)

	s.mu.Lock()
	httpc := s.httpc
	if httpc == nil {
		httpc = &http.Client{Timeout: 30 * time.Second}
		s.httpc = httpc
	}
	key := s.apiKey
	if s.apiKeyFn != nil {
		key = s.apiKeyFn()
	}
	s.mu.Unlock()

	fields := make([]Field, len(names))
	for i, n := range names {
		fields[i] = Field{Name: n}
	}
	var rows []inputs.Row
	off := 0
	for {
		lim := limit
		if lim <= 0 || lim > chainPageSize {
			lim = chainPageSize
		}
		// The requested window may start past what earlier fetches hold:
		// keep paging until the window is covered or the stream ends.
		need := offset + limit
		if limit <= 0 {
			need = -1
		}
		raw, err := fetchPage(context.Background(), httpc, s.endpoint, key, l.Table, queryText, lim, off)
		if err != nil {
			if isAuth(err) {
				s.mu.Lock()
				fail := s.authFail
				s.mu.Unlock()
				if fail != nil {
					fail()
				}
			}
			return inputs.Page{Total: 0}, err
		}
		for _, node := range raw {
			rows = append(rows, rowFromNode(fields, node))
		}
		off += len(raw)
		if len(raw) < lim {
			break
		}
		if need >= 0 && len(rows) >= need {
			break
		}
	}
	total := len(rows)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return inputs.Page{Items: rows[offset:end], Total: total}, nil
}

// parentValueKey reads the parent id out of a chain row: ParentValue names
// the Record key, defaulting to "id" when empty.
func parentValueKey(l models.LevelBinding) string {
	if l.ParentValue != "" {
		return l.ParentValue
	}
	return "id"
}

// projection returns one level's GraphQL projection: the label, the level's
// own Columns, plus the machine Extra fields, deduplicated with the label first. rowFromNode
// paints the label into column 0 and keeps every field on Record for the
// next depth to scope against.
func projection(l models.LevelBinding) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range append(append([]string{l.Label}, l.Columns...), l.Extra...) {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// isAuth reports whether err is an auth failure. It mirrors the check the
// flat Source applies before invoking its auth-fail callback.
func isAuth(err error) bool {
	_, ok := err.(AuthError)
	return ok
}
