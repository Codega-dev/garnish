package gqlsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/authstate"
)

// WorkflowStateIDs resolves workflow-state id sets at runtime for filter
// clauses over whole state classes — the tickets queue's open-category
// inclusion as well as per-kind "hide done" / "hide waiting on
// AI" exclusions. State ids are per-environment data seeded by the ticket server, so a
// dataset must never bake them in as literals; the enum vocabulary each
// predicate names (category=done, turn=computer) is the stable contract part
// and stays in the dataset, while this cache turns it into ids against the
// live server. Stored datasets may still name the retired `kind` column
// (kind=plugin, kind=human); Matching maps those to their post-kind
// equivalents (see matchWorkflowState), so old datasets resolve without
// being rewritten.
//
// A single-kind cache covers a per-kind table (e.g. "bugs" —
// workflowStates.ticket_kind names the same value), like bugfeed's state
// lookup. A tickets-queue table spans kinds (and template-owned states, which
// carry template_id instead of ticket_kind), so it uses the multi-kind form
// with no kinds: one unfiltered fetch whose ids are globally unique, matched
// by category/kind regardless of turn.
//
// **invariant:** Matching never invents ids — before the fetch lands it
// returns nil (no constraint under DropClause), never a guessed list. A
// successful fetch is served from the cache; a failed one is not remembered
// as "no states": the previous rows (if any) stay, the object stays
// unloaded, and a later lookup retries after a back-off.
type WorkflowStateIDs struct {
	endpoint    string
	apiKey      string
	ticketKinds []string
	httpc       *http.Client

	// Seams a test may replace: the fetch itself and the clock its
	// back-off reads. Both default to the real thing.
	fetchFn  func(httpc *http.Client, endpoint, apiKey string, kinds []string) ([]workflowStateRow, error)
	now      func() time.Time
	authFail func() // when non-nil, called once on a 401 auth error

	mu         sync.Mutex
	rows       []workflowStateRow
	loaded     bool
	inflight   bool
	ready      bool // a background fetch completed since the last Drain
	retryAt    time.Time
	backoff    time.Duration
	authFailed bool // a 401 stopped retrying until the source is rebuilt
}

// Back-off between failed workflow-state fetches: the first retry waits
// workflowStateRetryBase, each further failure doubles the wait up to
// workflowStateRetryMax, and a success resets it.
const (
	workflowStateRetryBase = time.Second
	workflowStateRetryMax  = time.Minute
)

type workflowStateRow struct {
	id         string
	category   string
	stateType  string
	turn       string
	name       string
	ticketKind string
}

// WorkflowState is one workflow state behind an id: its stored name, the
// ticket kind that owns it, and the reporting columns a filter matches on.
// Template-owned states carry no ticket kind.
type WorkflowState struct {
	ID         string
	Name       string
	TicketKind string
	Category   string
	StateType  string
	Turn       string
}

// NewWorkflowStateIDs builds the state-id cache for ticketKind (the dataset's
// own table, e.g. "bugs" — workflowStates.ticket_kind names the same value).
// httpc may be nil (a default client is used by the fetch).
func NewWorkflowStateIDs(endpoint, apiKey, ticketKind string, httpc *http.Client) *WorkflowStateIDs {
	return newWorkflowStateIDs(endpoint, apiKey, []string{ticketKind}, httpc)
}

// NewWorkflowStateIDsForKinds builds the state-id cache unioned over kinds.
// An empty kinds fetches every workflow state — the tickets-queue form, where
// the human-only inclusion must cover typed-kind states
// (ticket_kind) and template-owned states (template_id) alike. A non-empty
// list restricts to those ticket kinds. httpc may be nil.
func NewWorkflowStateIDsForKinds(endpoint, apiKey string, kinds []string, httpc *http.Client) *WorkflowStateIDs {
	return newWorkflowStateIDs(endpoint, apiKey, append([]string(nil), kinds...), httpc)
}

func newWorkflowStateIDs(endpoint, apiKey string, kinds []string, httpc *http.Client) *WorkflowStateIDs {
	return &WorkflowStateIDs{
		endpoint:    endpoint,
		apiKey:      apiKey,
		ticketKinds: kinds,
		httpc:       httpc,
		fetchFn:     fetchWorkflowStates,
		now:         time.Now,
		// A 401 defaults to the shared auth-failure path so it clears the
		// stale credential and raises the sign-in signal even where the
		// call site does not install a hook.
		authFail: authstate.Fail,
	}
}

// SetAuthFailFn overrides the callback invoked when a workflow-state fetch
// gets an HTTP 401 from the server. It defaults to authstate.Fail, the same
// path the other sources use. The callback is called from the fetch
// goroutine.
func (w *WorkflowStateIDs) SetAuthFailFn(fn func()) {
	w.mu.Lock()
	w.authFail = fn
	w.mu.Unlock()
}

// Matching returns the ids of the ticket kind's states whose column field
// equals value (compared case-insensitively — the server speaks enum names,
// the dataset DSL values), or nil while the lookup is in flight or when
// nothing matches. Field names the post-kind workflowStates vocabulary:
// category, stateType, turn, or name. The retired kind column is still
// accepted for stored datasets and mapped to its backfill equivalent
// (see matchWorkflowState). A miss starts one background fetch; poll Drain
// to learn when to re-apply the binding.
func (w *WorkflowStateIDs) Matching(field, value string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.loaded {
		w.startFetchLocked()
		return nil
	}
	var out []string
	for _, r := range w.rows {
		if matchWorkflowState(r, field, value) {
			out = append(out, r.id)
		}
	}
	return out
}

// matchWorkflowState reports whether one cached state row satisfies a
// single predicate. An unknown field never matches (Matching stays nil,
// so the clause drops), and an unknown legacy kind value matches nothing
// rather than everything.
func matchWorkflowState(r workflowStateRow, field, value string) bool {
	switch field {
	case "category":
		return strings.EqualFold(r.category, value)
	case "stateType":
		return strings.EqualFold(r.stateType, value)
	case "turn":
		return strings.EqualFold(r.turn, value)
	case "name":
		return strings.EqualFold(r.name, value)
	case "kind":
		// Legacy values predate the state_type/turn split; each maps to
		// its backfill arm (omni ticketmigrate kindBackfillValues):
		// initial and human backfilled to todo/human, plugin to
		// in_progress/computer, terminal to done/human.
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "plugin":
			return strings.EqualFold(r.turn, "computer")
		case "human":
			return strings.EqualFold(r.turn, "human")
		case "initial":
			return strings.EqualFold(r.stateType, "todo") && strings.EqualFold(r.turn, "human")
		case "terminal":
			return strings.EqualFold(r.stateType, "done")
		default:
			return false
		}
	default:
		return false
	}
}

// States returns every cached workflow state — id, stored name, ticket
// kind, category, state type and turn — in a stable order (kind, then the
// order the server returns), or nil while the lookup is in flight.
func (w *WorkflowStateIDs) States() []WorkflowState {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.loaded {
		w.startFetchLocked()
		return nil
	}
	out := make([]WorkflowState, 0, len(w.rows))
	for _, r := range w.rows {
		out = append(out, WorkflowState{
			ID:         r.id,
			Name:       r.name,
			TicketKind: r.ticketKind,
			Category:   r.category,
			StateType:  r.stateType,
			Turn:       r.turn,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TicketKind < out[j].TicketKind })
	return out
}

// Drain reports whether the background fetch has completed since the last
// call, clearing the flag. The host calls it on the UI goroutine each frame
// and, when true, refreshes the binding so the newly resolved ids apply.
func (w *WorkflowStateIDs) Drain() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.ready
	w.ready = false
	return r
}

// startFetchLocked kicks one background fetch if none is in flight and the
// back-off after the last failure has elapsed. The caller holds w.mu.
// Without the back-off a miss would retry every frame while the server is
// down; with it, lookups during the wait answer from the previous rows (or
// "not loaded yet"), exactly as before the first load.
func (w *WorkflowStateIDs) startFetchLocked() {
	if w.inflight || w.authFailed {
		return
	}
	if w.now().Before(w.retryAt) {
		return
	}
	w.inflight = true
	go w.fetch()
}

func (w *WorkflowStateIDs) fetch() {
	rows, err := w.fetchFn(w.httpc, w.endpoint, w.apiKey, w.ticketKinds)
	now := w.now()
	var authErr AuthError
	authFailed := errors.As(err, &authErr)
	if authFailed {
		// Told first: whoever hears that this fetch is over can count on the
		// sign-in signal being out.
		w.mu.Lock()
		authFail := w.authFail
		w.mu.Unlock()
		if authFail != nil {
			authFail()
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.inflight = false
	w.ready = true
	if err != nil {
		log.Printf("gqlsource: workflow states for %q: %v", w.ticketKinds, err)
		// A failed fetch is not "no states": keep the previous rows,
		// stay unloaded so a later lookup retries, and back off.
		if authFailed {
			w.authFailed = true
		} else {
			if w.backoff == 0 {
				w.backoff = workflowStateRetryBase
			} else {
				w.backoff *= 2
				if w.backoff > workflowStateRetryMax {
					w.backoff = workflowStateRetryMax
				}
			}
			w.retryAt = now.Add(w.backoff)
		}
		return
	}
	w.rows = rows
	w.loaded = true
	w.backoff = 0
	w.retryAt = time.Time{}
}

// workflowStatesAllQuery and workflowStatesScopedQuery list workflow
// states with the reporting columns a filter predicate matches on, plus
// the display name for per-state queues (a helpdesk "waiting on
// customer" tab names its state, never its id). The selection names the
// post-kind vocabulary (stateType, turn) — never the retired kind
// column. Kept as consts so the no-kind regression test scans the exact
// documents the fetch sends.
const workflowStatesAllQuery = `query S { workflowStates { id category stateType turn name ticketKind } }`

const workflowStatesScopedQuery = `query S($k: [String!]) { workflowStates(filter: {ticketKind: {_in: $k}}) { id category stateType turn name ticketKind } }`

// fetchWorkflowStates lists workflow states with the reporting columns a
// filter predicate matches on, plus the display name for per-state queues
// (a helpdesk "waiting on customer" tab names its state, never its id).
// No kinds fetches every state (the union form); otherwise only the named
// ticket kinds. Template-owned states carry template_id instead of
// ticket_kind, so only the union form sees them. The shape mirrors
// bugfeed's state lookup; httpc may be nil.
func fetchWorkflowStates(httpc *http.Client, endpoint, apiKey string, kinds []string) ([]workflowStateRow, error) {
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	query := workflowStatesAllQuery
	var vars map[string]any
	if len(kinds) != 0 {
		query = workflowStatesScopedQuery
		vars = map[string]any{"k": kinds}
	}
	data, err := doGraphQL(ctx, httpc, endpoint, apiKey, query, vars)
	if err != nil {
		return nil, err
	}
	var resp struct {
		States []struct {
			ID         string `json:"id"`
			Category   string `json:"category"`
			StateType  string `json:"stateType"`
			Turn       string `json:"turn"`
			Name       string `json:"name"`
			TicketKind string `json:"ticketKind"`
		} `json:"workflowStates"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding workflow states: %w", err)
	}
	out := make([]workflowStateRow, 0, len(resp.States))
	for _, s := range resp.States {
		out = append(out, workflowStateRow{id: s.ID, category: s.Category, stateType: s.StateType, turn: s.Turn, name: s.Name, ticketKind: s.TicketKind})
	}
	return out, nil
}
