package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"example.com/omni/workflow"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/predicate"
)

// TransitionOptions caches, per current state id, the legal human workflow
// transitions out of that state — as options naming the state each leads to,
// for a workflow-state column's in-cell dropdown. Unlike ColumnOptions (one fixed list per
// column), the option list is per row: it depends on the row's current state,
// and only transitions a person may drive are offered — an edge whose roles
// list admits a human (the same human-gate the requirements detail pane
// enforces), so the dropdown can't drive a machine-only transition. garnish
// does not know which roles the signed-in person holds, so an edge naming a
// role is offered and the server decides; an edge for plugins alone is not.
//
// For never blocks: a miss returns nil and starts one background fetch for that
// state id (deduped); Drain reports, on the UI goroutine, that new results
// landed so the host can InvalidateColumnCells and rebuild. Safe for concurrent
// use. FSM knowledge lives here in garnish — glimmer sees only the resolved
// option pairs via inputs.CellDropdown.
// transitionCacheTTL bounds how long a state's transition list is served
// without revalidation. Transitions change only when an operator converges
// vocabulary (a seed), so five minutes is plenty fresh — and without it a
// page loaded before a seed serves its pre-seed list for the rest of its
// life: a newly converged edge (e.g. applied→Dismiss) never appears in an
// already-open State dropdown, with no error anywhere to say why.
const transitionCacheTTL = 5 * time.Minute

type TransitionOptions struct {
	// cache resolves per-state moves through one shared batch cache: the
	// first inhabitant of glimmer's ComputedCache beside the SLA standing
	// use. Miss/empty/error semantics below are the cache's; this type only
	// translates states to options and back.
	cache *data.ComputedCache[string, transitionInfo]
}

// StateInfo names a workflow state and says what it means.
type StateInfo struct {
	Name        string
	Description string
}

// WaitingMove is a transition out of a state that a person does not drive:
// the plugin, the system or an AI does. Conditions are the guard's own
// denial messages, one per leaf, so a ticket can say what it waits for.
type WaitingMove struct {
	Verb       string
	ToState    string
	Actor      string
	Conditions []string
}

// TransitionTarget is one legal move out of a state: the target state's id
// and raw (stored) name, and the verb on the edge that leads to it.
type TransitionTarget struct {
	StateID   string
	StateName string
	Verb      string
}

// transitionInfo is one state's fetched moves: the human options the State
// dropdown offers, the same edges as move targets, the non-human moves a
// ticket waits on, and the state's own name and description.
type transitionInfo struct {
	human   []Option
	targets []TransitionTarget
	waiting []WaitingMove
	state   StateInfo
}

// NewTransitionOptions builds a transitions cache against the given endpoint.
// httpc may be nil (a default client is used by the fetch).
func NewTransitionOptions(endpoint, apiKey string, httpc *http.Client) *TransitionOptions {
	return newTransitionOptions(endpoint, apiKey, httpc, transitionCacheTTL)
}

// newTransitionOptions is NewTransitionOptions with an explicit TTL for
// tests: production callers take the five-minute vocabulary budget.
func newTransitionOptions(endpoint, apiKey string, httpc *http.Client, ttl time.Duration) *TransitionOptions {
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	return &TransitionOptions{cache: data.NewComputedCache(
		func(ctx context.Context, ids []string) (map[string]transitionInfo, error) {
			// One query for the whole batch: a board of nine states is
			// one round trip, not nine. A failed query is returned, not
			// cached as "no options": the cache marks the states failed,
			// keeps serving each one's last good list, and retries on
			// its backoff — so an outage never passes for terminal
			// states with no legal moves.
			out, err := fetchTransitions(ctx, httpc, endpoint, apiKey, ids)
			if err != nil {
				log.Printf("gqlsource: human transitions out of %d states: %v", len(ids), err)
				return nil, err
			}
			return out, nil
		}, ttl)}
}

// For returns the legal human transitions out of stateID as dropdown options
// (Value = target state id, Label = the target state, Detail = what that state
// means), or nil while they first load. A miss starts one background fetch for
// stateID (deduped across rows); poll Drain to learn when to rebuild. A stale
// entry is served while its refresh lands, so the dropdown stays usable. An
// empty stateID has no transitions.
func (t *TransitionOptions) For(stateID string) []Option {
	info, _ := t.lookup(stateID)
	return info.human
}

// Targets returns the legal human transitions out of stateID as move
// targets: the same edges For returns, each with the target state's id,
// its raw (stored) name and the verb on the edge. A miss returns nil and
// starts one background fetch for that state id (deduped); poll Drain to
// learn when to rebuild. An empty stateID has no transitions.
func (t *TransitionOptions) Targets(stateID string) []TransitionTarget {
	info, _ := t.lookup(stateID)
	return append([]TransitionTarget(nil), info.targets...)
}

// Waiting returns the state's name and description and the moves out of it
// that a person does not drive, or false while they first load. It shares
// For's cache and its never-block, stale-while-revalidate behaviour.
func (t *TransitionOptions) Waiting(stateID string) (StateInfo, []WaitingMove, bool) {
	info, ok := t.lookup(stateID)
	return info.state, info.waiting, ok
}

func (t *TransitionOptions) lookup(stateID string) (transitionInfo, bool) {
	if stateID == "" {
		return transitionInfo{}, false
	}
	if info, ok := t.cache.Get(stateID); ok {
		return info, true
	}
	t.cache.Ensure([]string{stateID})
	return t.cache.GetStale(stateID)
}

// Drain reports whether any background fetch has completed since the last call,
// clearing the flag. The host calls it on the UI goroutine each frame and, when
// true, invalidates the state column's cells so For serves the new options.
func (t *TransitionOptions) Drain() bool {
	return t.cache.Drain()
}

// transitionOption labels a move by its verb — what the person is doing
// ("Answered", "Verify", "Retry") — and names the state it leads to, with that
// state's description, on the supporting line ("→ Clarify · The implementing
// model reads the plan…"). Labelling by target state alone hid the workflow's
// own words: a person told to click Answered found only "Clarify". A
// transition with no name falls back to the target state, and a target with
// no name to the bare verb — an option has to say something.
func transitionOption(toStateID, verb, toName, toDesc string) Option {
	state := StateLabel(toName)
	label := strings.TrimSpace(verb)
	if label == "" {
		return Option{Value: toStateID, Label: state, Detail: toDesc}
	}
	detail := toDesc
	if state != "" {
		detail = "→ " + state
		if toDesc != "" {
			detail += " · " + toDesc
		}
	}
	return Option{Value: toStateID, Label: label, Detail: detail}
}

// fetchHumanTransitions lists the workflow transitions out of fromStateID that
// a person may drive — the moves whose roles list admits a human — as options
// naming the state each one leads TO. garnish knows omni's workflow schema,
// glimmer does not. Each option is shaped by transitionOption.
func fetchHumanTransitions(ctx context.Context, httpc *http.Client, endpoint, apiKey, fromStateID string) ([]Option, error) {
	infos, err := fetchTransitions(ctx, httpc, endpoint, apiKey, []string{fromStateID})
	return infos[fromStateID].human, err
}

// fetchTransitions reads every transition out of the given states in one
// query and sorts each state's edges: moves a person may drive become
// dropdown options, moves for plugins alone become WaitingMoves carrying
// their guards' messages. An edge is offered exactly when
// workflow.MayAdmitHuman finds its roles list human-admitting: an empty
// list, kind:human, or any named role is offered, and a list of only
// kind:plugin entries is waited on. garnish never sees the person's roles,
// so a named role is offered and the server refuses what the person may not
// make. A missing roles list reads as empty, as on the server.
//
// **invariant:** on success every requested state has an entry, so a
// terminal state (no edges out) caches as empty rather than reading as a
// miss and refetching every frame. Rows for states not asked for are
// dropped.
func fetchTransitions(ctx context.Context, httpc *http.Client, endpoint, apiKey string, fromStateIDs []string) (map[string]transitionInfo, error) {
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	query := `query T($s: [UUID!]){ workflowTransitions(filter: {fromStateId: {_in: $s}}){ fromStateId toStateId name roles guard toState { name description } fromState { name description } } }`
	data, err := doGraphQL(ctx, httpc, endpoint, apiKey, query, map[string]any{"s": fromStateIDs})
	if err != nil {
		return nil, err
	}
	type stateRef struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	var resp struct {
		Trans []struct {
			FromStateID string   `json:"fromStateId"`
			ToStateID   string   `json:"toStateId"`
			Name        string   `json:"name"`
			Roles       []string `json:"roles"`
			Guard       string   `json:"guard"`
			ToState     stateRef `json:"toState"`
			FromState   stateRef `json:"fromState"`
		} `json:"workflowTransitions"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("gqlsource: decoding transitions: %w", err)
	}
	out := make(map[string]transitionInfo, len(fromStateIDs))
	for _, id := range fromStateIDs {
		out[id] = transitionInfo{}
	}
	for _, tr := range resp.Trans {
		info, asked := out[tr.FromStateID]
		if !asked {
			continue
		}
		if info.state.Name == "" {
			info.state = StateInfo{Name: tr.FromState.Name, Description: tr.FromState.Description}
		}
		if workflow.MayAdmitHuman(tr.Roles) {
			info.human = append(info.human, transitionOption(tr.ToStateID, tr.Name, tr.ToState.Name, tr.ToState.Description))
			info.targets = append(info.targets, TransitionTarget{
				StateID:   tr.ToStateID,
				StateName: tr.ToState.Name,
				Verb:      strings.TrimSpace(tr.Name),
			})
		} else {
			// Only kind:plugin entries reach here (any empty list,
			// kind:human, or named role is offered above), so the
			// waiting line names the plugin.
			info.waiting = append(info.waiting, WaitingMove{
				Verb:       strings.TrimSpace(tr.Name),
				ToState:    StateLabel(tr.ToState.Name),
				Actor:      "plugin",
				Conditions: guardConditions(tr.FromStateID, tr.Name, tr.Guard),
			})
		}
		out[tr.FromStateID] = info
	}
	return out, nil
}

// guardConditions lists the denial messages of a guard's leaves, in order. An
// empty guard has none; one that does not decode contributes none and is
// logged, so a malformed row costs a missing line, never the whole list.
func guardConditions(fromStateID, verb, guard string) []string {
	if strings.TrimSpace(guard) == "" {
		return nil
	}
	node, err := predicate.Decode(guard)
	if err != nil {
		log.Printf("gqlsource: guard on %q out of state %q: %v", verb, fromStateID, err)
		return nil
	}
	var msgs []string
	var walk func(n predicate.Node)
	walk = func(n predicate.Node) {
		if len(n.Args) == 0 && n.Arg == nil {
			if m := strings.TrimSpace(n.Msg); m != "" {
				msgs = append(msgs, m)
			}
			return
		}
		for _, a := range n.Args {
			walk(a)
		}
		if n.Arg != nil {
			walk(*n.Arg)
		}
	}
	walk(node)
	return msgs
}
