package ticketboard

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

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
)

// tieredKind is one ticket kind whose typed rows carry execTier: the
// kind's storage slug (as app/tickets knows it) and the typed query field
// its rows are read from.
type tieredKind struct {
	Kind  string
	Field string
}

// tieredKinds lists the kinds whose typed rows carry a tier. Only these
// slugs and fields name typed queries anywhere in the board; each slug is
// one of app/tickets' known kinds (tickets.KindFaces), checked when the
// list is built, so a kind app/tickets drops drops out here too.
var tieredKinds = func() []tieredKind {
	known := map[string]bool{}
	for _, f := range tickets.KindFaces() {
		known[f.Kind] = true
	}
	var out []tieredKind
	for _, k := range []tieredKind{{Kind: "tasks", Field: "tasks"}, {Kind: "epictasks", Field: "epicTasks"}} {
		if known[k.Kind] {
			out = append(out, k)
		}
	}
	return out
}()

// Category values a child's state reads in (workflowStates.category):
// done children count as done, dropped children are not counted at all.
const (
	categoryDone    = "done"
	categoryDropped = "dropped"
)

// extrasTimeout bounds one extras request.
const extrasTimeout = 10 * time.Second

// Extras is the board's background cache of what the tickets anchor row
// does not carry: each tiered card's tier (execTier on the typed tasks and
// epicTasks rows) and how many of each card's children are done. The
// page tells it which cards are on the board (Want) after each reload and
// that the tickets changed (Refresh); it answers in ONE GraphQL request
// with one aliased field per tiered kind present and one for the children
// of every card, never a request per card or per lane, and never on a
// timer. Answers land off the UI goroutine; Drain reports them on it.
//
// omni's list queries have no default page cap (no limit argument means
// every matching row), so the children alias is not paged.
//
// **invariant:** at most one request is in flight; a Want with a new id
// set or a Refresh during a request causes exactly one more after it.
// **invariant:** with the id set unchanged since the last request and no
// Refresh, Want sends nothing; with no ids, nothing is sent.
// **invariant:** a failed request keeps the previous answers and is not
// retried on its own: the next Want or Refresh sends again.
type Extras struct {
	endpoint string
	tokenFn  func() string
	authFail func()
	httpc    *http.Client

	mu sync.Mutex
	// want is the board's cards by kind (sorted, deduplicated ids) and
	// wantSig its canonical text; sentSig is the set the last request
	// asked after ("" after a failure, so the next Want retries).
	want    map[string][]string
	wantSig string
	sentSig string
	// inflight marks a request in progress; again asks for one more when
	// it lands.
	inflight bool
	again    bool

	tiers    map[string]string
	children map[string][2]int // id → {done, total}
	ready    bool
}

// NewExtras builds the cache against endpoint. tokenFn is read per
// request for the bearer (nil sends none); authFail, when non-nil, runs on
// a 401. httpc may be nil (a default client is used).
func NewExtras(endpoint string, tokenFn func() string, authFail func(), httpc *http.Client) *Extras {
	return &Extras{endpoint: endpoint, tokenFn: tokenFn, authFail: authFail, httpc: httpc}
}

// Want records which cards are on the board: ticket ids by kind slug. When
// the set differs from the one last asked after, it sends one request (or
// queues one after the request in flight) and reports true; an unchanged
// set sends nothing and reports false. An empty set sends nothing.
func (e *Extras) Want(ids map[string][]string) bool {
	if e == nil {
		return false
	}
	want, sig := normalizeWant(ids)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.want, e.wantSig = want, sig
	if sig == e.sentSig {
		return false
	}
	return e.kickLocked()
}

// Refresh asks again for the cards last wanted, whatever the set: a
// child's state can change without its parent's row changing. It sends
// one request, or queues one after the request in flight.
func (e *Extras) Refresh() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.kickLocked()
}

// kickLocked starts the request for the wanted set, or queues one more
// behind the request in flight. An empty set sends nothing and clears the
// answers. It reports whether a request was started or queued. Caller
// holds e.mu.
func (e *Extras) kickLocked() bool {
	if e.inflight {
		e.again = true
		return true
	}
	if len(e.want) == 0 {
		e.sentSig = e.wantSig
		if len(e.tiers) > 0 || len(e.children) > 0 {
			e.tiers, e.children = nil, nil
			e.ready = true
		}
		return false
	}
	e.inflight = true
	e.sentSig = e.wantSig
	want := e.want
	go e.fetch(want)
	return true
}

// fetch sends one extras request for want and lands its answers.
func (e *Extras) fetch(want map[string][]string) {
	tiers, children, err := e.request(want)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.inflight = false
	if err != nil {
		log.Printf("ticketboard: board extras: %v", err)
		e.sentSig = ""
		var auth gql.AuthError
		if errors.As(err, &auth) && e.authFail != nil {
			go e.authFail()
		}
	} else {
		e.tiers, e.children = tiers, children
		e.ready = true
	}
	if e.again {
		e.again = false
		e.kickLocked()
	}
}

// request runs the extras document for want and decodes its aliases.
func (e *Extras) request(want map[string][]string) (map[string]string, map[string][2]int, error) {
	doc, vars := ExtrasDocument(want)
	if doc == "" {
		return nil, nil, nil
	}
	token := ""
	if e.tokenFn != nil {
		token = e.tokenFn()
	}
	c := gql.New(e.endpoint, token)
	if e.httpc != nil {
		c.HTTP = e.httpc
	}
	ctx, cancel := context.WithTimeout(context.Background(), extrasTimeout)
	defer cancel()
	raw, err := c.Execute(ctx, doc, vars)
	if err != nil {
		return nil, nil, err
	}
	var resp map[string][]struct {
		ID       string `json:"id"`
		ExecTier any    `json:"execTier"`
		ParentID string `json:"parentId"`
		State    *struct {
			Category string `json:"category"`
		} `json:"state"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, nil, fmt.Errorf("decoding board extras: %w", err)
	}
	tiers := map[string]string{}
	for _, k := range tieredKinds {
		for _, r := range resp[k.Field] {
			if r.ExecTier == nil {
				continue
			}
			if t := strings.TrimSpace(fmt.Sprint(r.ExecTier)); t != "" {
				tiers[r.ID] = strings.ToLower(t)
			}
		}
	}
	children := map[string][2]int{}
	for _, r := range resp[childrenAlias] {
		if r.ParentID == "" {
			continue
		}
		cat := ""
		if r.State != nil {
			cat = strings.ToLower(strings.TrimSpace(r.State.Category))
		}
		if cat == categoryDropped {
			continue
		}
		c := children[r.ParentID]
		c[1]++
		if cat == categoryDone {
			c[0]++
		}
		children[r.ParentID] = c
	}
	return tiers, children, nil
}

// childrenAlias is the extras document's alias for the children of every
// card on the board.
const childrenAlias = "children"

// ExtrasDocument is the one GraphQL document the extras request sends for
// want (ids by kind slug), with its variables: an aliased typed field per
// tiered kind with ids, selecting id and execTier, and the tickets whose
// parentId is any wanted id, selecting parentId and the state's category.
// A tiered kind with no ids contributes no alias; with no ids at all the
// document is "".
func ExtrasDocument(want map[string][]string) (string, map[string]any) {
	var all []string
	for _, ids := range want {
		all = append(all, ids...)
	}
	if len(all) == 0 {
		return "", nil
	}
	sort.Strings(all)
	all = dedupSorted(all)
	var params, fields []string
	vars := map[string]any{}
	for _, k := range tieredKinds {
		ids := want[k.Kind]
		if len(ids) == 0 {
			continue
		}
		params = append(params, "$"+k.Field+": [UUID!]!")
		fields = append(fields, fmt.Sprintf("%s: %s(filter: {id: {_in: $%s}}) { id execTier }", k.Field, k.Field, k.Field))
		vars[k.Field] = ids
	}
	params = append(params, "$parents: [UUID!]!")
	fields = append(fields, childrenAlias+": tickets(filter: {parentId: {_in: $parents}}) { parentId state { category } }")
	vars["parents"] = all
	return "query BoardExtras(" + strings.Join(params, ", ") + ") { " + strings.Join(fields, " ") + " }", vars
}

// Tier is the ticket's tier word ("mid"), or "" when it has none or the
// answers have not arrived.
func (e *Extras) Tier(id string) string {
	if e == nil {
		return ""
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tiers[id]
}

// Children reports how many of the ticket's children are done: total
// counts every child whose state's category is not dropped, done those
// whose category is done. ok is false for a ticket with no counted
// children (or before the answers arrive).
func (e *Extras) Children(id string) (done, total int, ok bool) {
	if e == nil {
		return 0, 0, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	c, hit := e.children[id]
	if !hit || c[1] == 0 {
		return 0, 0, false
	}
	return c[0], c[1], true
}

// Drain reports whether new answers landed since the last call, clearing
// the flag. The page calls it on the UI goroutine each frame and, when
// true, re-projects the cards.
func (e *Extras) Drain() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.ready
	e.ready = false
	return r
}

// normalizeWant lower-cases kinds, drops empty ids and kinds with none,
// and sorts and deduplicates each list; sig is the set's canonical text.
func normalizeWant(ids map[string][]string) (map[string][]string, string) {
	out := map[string][]string{}
	for kind, list := range ids {
		kind = strings.ToLower(strings.TrimSpace(kind))
		for _, id := range list {
			if id = strings.TrimSpace(id); id != "" {
				out[kind] = append(out[kind], id)
			}
		}
	}
	kinds := make([]string, 0, len(out))
	for kind, list := range out {
		sort.Strings(list)
		out[kind] = dedupSorted(list)
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	var b strings.Builder
	for _, kind := range kinds {
		b.WriteString(kind)
		b.WriteByte('=')
		b.WriteString(strings.Join(out[kind], ","))
		b.WriteByte(';')
	}
	return out, b.String()
}

// dedupSorted drops adjacent duplicates from a sorted list in place.
func dedupSorted(list []string) []string {
	if len(list) < 2 {
		return list
	}
	out := list[:1]
	for _, s := range list[1:] {
		if s != out[len(out)-1] {
			out = append(out, s)
		}
	}
	return out
}
