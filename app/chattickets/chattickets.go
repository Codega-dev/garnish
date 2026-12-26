// Package chattickets reads the tickets a chat transcript names, and their
// children. The ids come from the transcript itself: a row's
// Meta["filed"] (MetaFiled) lists the tickets it filed — mci
// writes it on harness rows, and the built-in loop writes it on a mutate
// tool row whose result created rows. Children (epic steps under an epic,
// epics under a program) are reached through parent_id rather than being
// named in the transcript.
//
// It is data only: TicketChatPanel lists the result in the ChatTickets strip
// docked in its chat's drawer.
package chattickets

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Executor is the narrow GraphQL surface the loader needs; *gql.Client
// satisfies it, tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// Category is a workflow state's reporting category, lower-cased.
type Category string

const (
	CategoryOpen       Category = "open"
	CategoryInProgress Category = "in_progress"
	CategoryDone       Category = "done"
	CategoryDropped    Category = "dropped"
)

// Ticket is one filed ticket and the children filed beneath it.
type Ticket struct {
	ID         string
	Kind       string // storage slug: tasks, bugs, devs, …
	Title      string
	ParentID   string
	State      string // workflow state name, e.g. running
	Category   Category
	EpicNumber int // non-zero for an epic Task
	Created    string
	Children   []Ticket
}

// Set is a transcript's filed tickets as a forest, roots in filing order.
type Set struct {
	Roots []Ticket
}

// Count is every ticket in the set, children included.
func (s Set) Count() int { return walkCount(s.Roots, func(Ticket) bool { return true }) }

// Done is every ticket in the set whose state is in the done category.
func (s Set) Done() int {
	return walkCount(s.Roots, func(t Ticket) bool { return t.Category == CategoryDone })
}

// ByID finds a ticket anywhere in the set.
func (s Set) ByID(id string) (Ticket, bool) {
	var found Ticket
	ok := false
	walk(s.Roots, func(t Ticket) {
		if !ok && t.ID == id {
			found, ok = t, true
		}
	})
	return found, ok
}

func walk(ts []Ticket, fn func(Ticket)) {
	for _, t := range ts {
		fn(t)
		walk(t.Children, fn)
	}
}

func walkCount(ts []Ticket, keep func(Ticket) bool) int {
	n := 0
	walk(ts, func(t Ticket) {
		if keep(t) {
			n++
		}
	})
	return n
}

// row is one tickets query row.
type row struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	ParentID  string `json:"parentId"`
	StateID   string `json:"stateId"`
	CreatedAt string `json:"createdAt"`
}

const ticketFields = `id kind title parentId stateId createdAt`

// Load reads the tickets named by ids, and their children. Blank ids are
// dropped and duplicates collapse, keeping first order; no ids is an empty
// set and sends no query. An id the tickets query does not return is not a
// ticket (a mutate can create rows of any table) and is left out.
func Load(ctx context.Context, exec Executor, ids []string) (Set, error) {
	ids = cleanIDs(ids)
	if len(ids) == 0 {
		return Set{}, nil
	}
	rows, err := ticketRows(ctx, exec, "id", ids)
	if err != nil {
		return Set{}, err
	}
	if len(rows) == 0 {
		return Set{}, nil
	}
	found := make([]string, 0, len(rows))
	for _, r := range rows {
		found = append(found, r.ID)
	}
	kids, err := ticketRows(ctx, exec, "parentId", found)
	if err != nil {
		return Set{}, err
	}
	rows = append(rows, kids...)
	states, err := stateIndex(ctx, exec)
	if err != nil {
		return Set{}, err
	}
	epics, err := epicNumbers(ctx, exec, rows)
	if err != nil {
		return Set{}, err
	}
	return build(ids, rows, states, epics), nil
}

// cleanIDs trims ids, drops blanks and collapses duplicates, keeping the
// first occurrence's order.
func cleanIDs(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ticketRows reads tickets whose field is in ids.
func ticketRows(ctx context.Context, exec Executor, field string, ids []string) ([]row, error) {
	raw, err := exec.Execute(ctx,
		`query($ids: [UUID!]) { tickets(filter: {`+field+`: {_in: $ids}}, limit: 1000) { `+ticketFields+` } }`,
		map[string]any{"ids": ids})
	if err != nil {
		return nil, fmt.Errorf("read the chat's tickets: %w", err)
	}
	var resp struct {
		Tickets []row `json:"tickets"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode the chat's tickets: %w", err)
	}
	return resp.Tickets, nil
}

// state is one workflow state's name and category.
type state struct {
	Name     string
	Category Category
}

// stateIndex maps every workflow state id to its name and category. The
// state table is small and spans every kind the chat may have filed.
func stateIndex(ctx context.Context, exec Executor) (map[string]state, error) {
	raw, err := exec.Execute(ctx, `{ workflowStates(limit: 5000) { id name category } }`, nil)
	if err != nil {
		return nil, fmt.Errorf("read workflow states: %w", err)
	}
	var resp struct {
		States []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Category string `json:"category"`
		} `json:"workflowStates"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode workflow states: %w", err)
	}
	out := make(map[string]state, len(resp.States))
	for _, s := range resp.States {
		out[s.ID] = state{Name: s.Name, Category: categoryOf(s.Category)}
	}
	return out, nil
}

// categoryOf maps omni's category enum (IN_PROGRESS, DONE, …) onto a
// Category, ignoring case and surrounding space.
func categoryOf(c string) Category {
	return Category(strings.ToLower(strings.TrimSpace(c)))
}

// epicNumbers reads the epic number of every Epic (kind epics) and epic
// Task (kind tasks) among rows; other tickets and non-epic tasks carry none.
// Both lookups go in one request as aliased fields. A server that rejects
// epics or their epicNumber (an older one) gets the tasks lookup alone.
func epicNumbers(ctx context.Context, exec Executor, rows []row) (map[string]int, error) {
	var taskIDs, epicIDs []string
	for _, r := range rows {
		switch {
		case strings.EqualFold(r.Kind, "tasks"):
			taskIDs = append(taskIDs, r.ID)
		case strings.EqualFold(r.Kind, "epics"):
			epicIDs = append(epicIDs, r.ID)
		}
	}
	if len(taskIDs) == 0 && len(epicIDs) == 0 {
		return nil, nil
	}
	out := map[string]int{}
	err := readEpicNumbers(ctx, exec, taskIDs, epicIDs, out)
	if err != nil && len(epicIDs) > 0 && strings.Contains(strings.ToLower(err.Error()), "epics") {
		clear(out)
		if len(taskIDs) == 0 {
			return out, nil
		}
		err = readEpicNumbers(ctx, exec, taskIDs, nil, out)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// readEpicNumbers fills out with the epic numbers of the tasks and Epics
// named, in one request; an empty id list leaves its field out.
func readEpicNumbers(ctx context.Context, exec Executor, taskIDs, epicIDs []string, out map[string]int) error {
	var params, fields []string
	vars := map[string]any{}
	if len(taskIDs) > 0 {
		params = append(params, "$taskIds: [UUID!]")
		fields = append(fields, "tasks: tasks(filter: {id: {_in: $taskIds}}, limit: 1000) { id number: planNumber }")
		vars["taskIds"] = taskIDs
	}
	if len(epicIDs) > 0 {
		params = append(params, "$epicIds: [UUID!]")
		fields = append(fields, "epics: epics(filter: {id: {_in: $epicIds}}, limit: 1000) { id number: epicNumber }")
		vars["epicIds"] = epicIDs
	}
	raw, err := exec.Execute(ctx,
		`query(`+strings.Join(params, ", ")+`) { `+strings.Join(fields, " ")+` }`, vars)
	if err != nil {
		return fmt.Errorf("read epic numbers: %w", err)
	}
	type numbered struct {
		ID         string `json:"id"`
		EpicNumber *int   `json:"number"`
	}
	var resp struct {
		Tasks []numbered `json:"tasks"`
		Epics []numbered `json:"epics"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("decode epic numbers: %w", err)
	}
	for _, t := range append(resp.Tasks, resp.Epics...) {
		if t.EpicNumber != nil && *t.EpicNumber > 0 {
			out[t.ID] = *t.EpicNumber
		}
	}
	return nil
}

// build assembles the forest: a ticket nests under its parent when the
// parent is in the set, otherwise it is a root. Roots keep the order of
// named (the order the transcript filed them in); children keep creation
// order (created, then id), so a new step lands at the bottom.
func build(named []string, rows []row, states map[string]state, epics map[string]int) Set {
	byID := map[string]row{}
	var order []string
	for _, r := range rows {
		if r.ID == "" {
			continue
		}
		if _, dup := byID[r.ID]; !dup {
			order = append(order, r.ID)
		}
		byID[r.ID] = r
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := byID[order[i]], byID[order[j]]
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt < b.CreatedAt
		}
		return a.ID < b.ID
	})
	rank := make(map[string]int, len(named))
	for i, id := range named {
		if _, dup := rank[id]; !dup {
			rank[id] = i
		}
	}
	children := map[string][]string{}
	var roots []string
	for _, id := range order {
		p := byID[id].ParentID
		if _, inSet := byID[p]; p != "" && p != id && inSet {
			children[p] = append(children[p], id)
		} else {
			roots = append(roots, id)
		}
	}
	// Roots follow the transcript; a root that was not named itself (a
	// child whose parent did not load) follows the named ones in creation
	// order.
	sort.SliceStable(roots, func(i, j int) bool {
		ri, iok := rank[roots[i]]
		rj, jok := rank[roots[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return false
	})
	var node func(id string, depth int) Ticket
	node = func(id string, depth int) Ticket {
		r := byID[id]
		st := states[r.StateID]
		t := Ticket{
			ID: r.ID, Kind: r.Kind, Title: r.Title, ParentID: r.ParentID,
			State: st.Name, Category: st.Category, EpicNumber: epics[r.ID], Created: r.CreatedAt,
		}
		if depth < 8 { // the ltree has no cycles; the cap only bounds a bad row
			for _, c := range children[id] {
				t.Children = append(t.Children, node(c, depth+1))
			}
		}
		return t
	}
	set := Set{}
	for _, id := range roots {
		set.Roots = append(set.Roots, node(id, 0))
	}
	return set
}

// MetaFiled is the ChatMessage.Meta key listing, comma-joined, the ticket
// ids the message filed. Split it with FiledIDs.
const MetaFiled = "filed"

// FiledIDs reads a message's filed ticket ids from its Meta.
func FiledIDs(meta map[string]string) []string {
	var out []string
	for _, id := range strings.Split(meta[MetaFiled], ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}
