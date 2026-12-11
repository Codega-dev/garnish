// Package workflowgraph is the data behind the workflow GUI: the state
// graph, the gate board, and the merged timeline.
//
// It is intentionally UI-free (pure data + DOT export + fetchers over an
// injected query func), so the designer canvas, a dialog, or a CLI can
// all render it without importing widgets. Fetching goes through the
// dumb tables — workflowStates, workflowTransitions, ticketLog,
// ticketComments — so the same code serves every plugin's kinds.
//
// **invariant:** Graph never fails on unknown shapes — missing states
// render as named stubs so a half-converged workflow draws instead of
// erroring.
package workflowgraph

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/omni/workflow"
)

// State is one workflow node. Handler names the plugin function bound
// to a computer state (the workflowStates.handler column); empty means
// unbound. Human states never carry one. Executor names the runner the
// bound handler runs through and Model the model id for it (both opaque
// to the server; empty means the plugin default; meaningless on human
// states). Category is the queue grouping (open, in_progress, done,
// dropped); StateType is the lifecycle completeness (todo, in_progress,
// done, dropped) and Turn whose turn it is while a ticket rests here
// (human or computer) — the post-kind vocabulary FetchGraph selects.
// Kind is the legacy mirror of Turn (computer reads "plugin", human
// reads "human") kept so stamped rows and node records keep their shape
// while callers move to Turn; FetchGraph derives it, never selects it.
// Outcomes maps a handler outcome word to the target state ID
// it routes to (outcomeRoutes); Routes is the richer successor (ordered
// When → To rows plus Fallback) that the panel edits — Outcomes mirrors
// its simple rows so edges, badges, and the server keep working
// unchanged. The timeouts and attempts bound how the handler's runs are
// supervised. Level is the work level (1 to 4) the computer state asks
// the scheduler for; 0 means none, the ticket's own level (also what a
// server without the level column reads as).
type State struct {
	ID                    string
	Name                  string
	Category              string
	StateType             string
	Turn                  string
	Kind                  string
	Handler               string
	Executor              string
	Model                 string
	Level                 int
	Outcomes              map[string]string
	Routes                []Route
	Fallback              string
	RPCTimeoutSecs        int
	CompletionTimeoutSecs int
	MaxAttempts           int
	SweepIntervalSecs     int
}

// StateBinding is the editable policy of one computer state: what runs on
// entry, where each outcome routes, and how runs are supervised. Executor
// and Model name the runner and model id (empty leaves the plugin
// default, and never clears an operator-tuned value — SetStateBinding
// patches them only when set). The panel edits this shape;
// SetStateBinding persists it. Level is the work level (1 to 4) sent
// when set; ClearLevel sends null instead (back to the ticket's own
// level). With neither, the level is left out of the patch, so servers
// without the column keep accepting every other save.
type StateBinding struct {
	Handler               string
	Executor              string
	Model                 string
	Level                 int
	ClearLevel            bool
	Outcomes              map[string]string
	Routes                []Route
	Fallback              string
	RPCTimeoutSecs        int
	CompletionTimeoutSecs int
	MaxAttempts           int
	SweepIntervalSecs     int
}

// BindingOf projects a state's stored policy into the editable shape.
func BindingOf(st State) StateBinding {
	out := make(map[string]string, len(st.Outcomes))
	for k, v := range st.Outcomes {
		out[k] = v
	}
	routes := append([]Route(nil), st.Routes...)
	return StateBinding{
		Handler:               st.Handler,
		Executor:              st.Executor,
		Model:                 st.Model,
		Level:                 st.Level,
		Outcomes:              out,
		Routes:                routes,
		Fallback:              st.Fallback,
		RPCTimeoutSecs:        st.RPCTimeoutSecs,
		CompletionTimeoutSecs: st.CompletionTimeoutSecs,
		MaxAttempts:           st.MaxAttempts,
		SweepIntervalSecs:     st.SweepIntervalSecs,
	}
}

// Transition is one labeled edge. Roles is the list of role names that may
// cross it: empty means anyone holding `transition` on the kind may cross,
// kind:human and kind:plugin read the caller's account kind, and any other
// entry is a role name. RolesText words the list for display.
type Transition struct {
	ID    string
	From  string
	To    string
	Name  string
	Roles []string
	Guard string
}

// RolesText words a transition's roles list: "anyone" for an empty list,
// otherwise the entries with kind:human and kind:plugin rendered as
// "people" and "plugins".
func RolesText(roles []string) string {
	if len(roles) == 0 {
		return "anyone"
	}
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		switch r {
		case workflow.RoleKindHuman:
			out = append(out, "people")
		case workflow.RoleKindPlugin:
			out = append(out, "plugins")
		default:
			out = append(out, r)
		}
	}
	return strings.Join(out, ", ")
}

// Graph is a kind's workflow: nodes keyed by state id plus edges.
type Graph struct {
	Kind   string
	States map[string]State
	Edges  []Transition
}

// GateMark words an edge's roles for the gate board and DOT labels: the
// roles text (see RolesText), so each edge shows who may cross it.
func GateMark(t Transition) string {
	return RolesText(t.Roles)
}

// GateMode words an edge's roles for the gate board: the roles text (see
// RolesText), so each gate row shows who may cross it.
func GateMode(t Transition) string {
	return RolesText(t.Roles)
}

// Gate is one gate-board row: the action, its destination, how it fires,
// and whether a guard constrains it.
type Gate struct {
	Name    string
	To      string
	Mode    string
	Guarded bool
}

// GateGroup gathers one source state's gates in stable order.
type GateGroup struct {
	From  string
	Gates []Gate
}

// GroupedGates groups the graph's transitions by source state in stable
// order (by from, then to, then name), dropping rows that would read
// identically so a doubled transition lists once.
func (g Graph) GroupedGates() []GateGroup {
	edges := append([]Transition(nil), g.Edges...)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		return edges[i].Name < edges[j].Name
	})
	var out []GateGroup
	seen := map[string]bool{}
	for _, e := range edges {
		key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s",
			e.From, e.To, e.Name, strings.Join(e.Roles, ","), e.Guard)
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(out) == 0 || out[len(out)-1].From != e.From {
			out = append(out, GateGroup{From: e.From})
		}
		grp := &out[len(out)-1]
		grp.Gates = append(grp.Gates, Gate{
			Name: e.Name, To: e.To, Mode: GateMode(e), Guarded: e.Guard != "",
		})
	}
	return out
}

// GateBoard renders the gate list ("roles  from:to  name") in stable
// order, for the GUI panel: each row shows who may cross the edge.
func (g Graph) GateBoard() []string {
	edges := append([]Transition(nil), g.Edges...)
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
	var out []string
	for _, e := range edges {
		out = append(out, fmt.Sprintf("%s %s:%s  %q", GateMark(e), e.From, e.To, e.Name))
	}
	return out
}

// DOT exports the graph in Graphviz DOT for verification and future
// canvas rendering. Node shape follows category (box=open,
// box+rounded=in_progress, doublecircle=done-terminal).
func (g Graph) DOT() string {
	var b strings.Builder
	fmt.Fprintf(&b, "digraph %q {\n", g.Kind)
	names := make([]string, 0, len(g.States))
	for id := range g.States {
		names = append(names, id)
	}
	sort.Strings(names)
	for _, id := range names {
		st := g.States[id]
		shape := "box"
		if st.Category == "done" {
			shape = "doublecircle"
		}
		fmt.Fprintf(&b, "  %q [label=%q shape=%s]\n", id, st.Name, shape)
	}
	for _, e := range g.Edges {
		label := e.Name + " " + GateMark(e)
		if e.Guard != "" {
			label += " [guard]"
		}
		fmt.Fprintf(&b, "  %q -> %q [label=%q]\n", e.From, e.To, label)
	}
	b.WriteString("}\n")
	return b.String()
}

// QueryFunc runs one GraphQL document; satisfied by *gql.Client.Execute.
type QueryFunc func(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)

// fetchStatesByTemplateQuery and fetchStatesByKindQuery list a
// workflow's states (templated workflows key on templateID, typed ones
// on ticketKind). Both select the post-kind vocabulary (stateType,
// turn) — never the retired kind column. Kept as consts so the
// no-kind regression test scans the exact documents FetchGraph sends.
const fetchStatesByTemplateQuery = `query($t: UUID!) { workflowStates(filter: {templateId: {_eq: $t}}) { id name category stateType turn handler executor model outcomeRoutes rpcTimeoutSecs completionTimeoutSecs maxAttempts sweepIntervalSecs level } }`

const fetchStatesByKindQuery = `query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name category stateType turn handler executor model outcomeRoutes rpcTimeoutSecs completionTimeoutSecs maxAttempts sweepIntervalSecs level } }`

// withoutLevel drops the level field from a states query: the document
// FetchGraph resends when the server does not know the column.
func withoutLevel(doc string) string {
	return strings.Replace(doc, " level }", " }", 1)
}

// FetchGraph loads a kind's states and transitions (typed kinds key on
// ticketKind; templated kinds pass templateID instead).
func FetchGraph(ctx context.Context, q QueryFunc, kind, templateID string) (Graph, error) {
	g := Graph{Kind: kind, States: map[string]State{}}
	var sresp struct {
		States []struct {
			ID                    string            `json:"id"`
			Name                  string            `json:"name"`
			Category              string            `json:"category"`
			StateType             string            `json:"stateType"`
			Turn                  string            `json:"turn"`
			Handler               string            `json:"handler"`
			Executor              string            `json:"executor"`
			Model                 string            `json:"model"`
			Level                 *int              `json:"level"`
			Outcomes              map[string]string `json:"outcomeRoutes"`
			RPCTimeoutSecs        int               `json:"rpcTimeoutSecs"`
			CompletionTimeoutSecs int               `json:"completionTimeoutSecs"`
			MaxAttempts           int               `json:"maxAttempts"`
			SweepIntervalSecs     int               `json:"sweepIntervalSecs"`
		} `json:"workflowStates"`
	}
	doc, vars := fetchStatesByKindQuery, map[string]any{"k": kind}
	if templateID != "" {
		doc, vars = fetchStatesByTemplateQuery, map[string]any{"t": templateID}
	}
	err := runQuery(ctx, q, doc, vars, &sresp)
	if err != nil && strings.Contains(err.Error(), "level") {
		// A server without the level column rejects the field by name:
		// load the states without it (Level stays 0) rather than fail
		// the page.
		sresp.States = nil
		err = runQuery(ctx, q, withoutLevel(doc), vars, &sresp)
	}
	if err != nil {
		return g, err
	}
	byID := map[string]string{}
	for _, s := range sresp.States {
		level := 0
		if s.Level != nil {
			level = *s.Level
		}
		g.States[s.ID] = State{ID: s.ID, Name: s.Name, Category: strings.ToLower(s.Category),
			StateType: strings.ToLower(s.StateType), Turn: strings.ToLower(s.Turn),
			Kind: legacyStateKind(s.Turn), Handler: s.Handler,
			Executor: s.Executor, Model: s.Model, Level: level,
			Outcomes: s.Outcomes, RPCTimeoutSecs: s.RPCTimeoutSecs, CompletionTimeoutSecs: s.CompletionTimeoutSecs,
			MaxAttempts: s.MaxAttempts, SweepIntervalSecs: s.SweepIntervalSecs}
		byID[s.ID] = s.Name
	}
	var tresp struct {
		Transitions []struct {
			ID        string   `json:"id"`
			FromState string   `json:"fromStateId"`
			ToState   string   `json:"toStateId"`
			Name      string   `json:"name"`
			Roles     []string `json:"roles"`
			Guard     string   `json:"guard"`
		} `json:"workflowTransitions"`
	}
	if err := runQuery(ctx, q, `query { workflowTransitions(limit: 1000) { id fromStateId toStateId name roles guard } }`, nil, &tresp); err != nil {
		return g, err
	}
	for _, tr := range tresp.Transitions {
		from, ok1 := byID[tr.FromState]
		to, ok2 := byID[tr.ToState]
		if !ok1 || !ok2 {
			continue // edge of another kind's workflow
		}
		g.Edges = append(g.Edges, Transition{
			ID: tr.ID, From: from, To: to, Name: tr.Name,
			Roles: append([]string(nil), tr.Roles...), Guard: tr.Guard,
		})
	}
	sort.Slice(g.Edges, func(i, j int) bool {
		if g.Edges[i].From != g.Edges[j].From {
			return g.Edges[i].From < g.Edges[j].From
		}
		return g.Edges[i].To < g.Edges[j].To
	})
	return g, nil
}

// HandlerOptions lists the distinct non-empty handlers bound anywhere in
// g, sorted. The workflow page offers these as the handler picker options
// — reuse across states with no extra query. Empty when nothing is bound
// yet; the page falls back to stub names then.
func HandlerOptions(g Graph) []string {
	seen := map[string]bool{}
	var out []string
	for _, st := range g.States {
		if st.Handler == "" || seen[st.Handler] {
			continue
		}
		seen[st.Handler] = true
		out = append(out, st.Handler)
	}
	sort.Strings(out)
	return out
}

// ExecutorOptions lists the distinct non-empty executors bound anywhere
// in g, sorted. The workflow page offers these as the executor picker
// options — what the workflow already uses — while still accepting new
// text. Empty when nothing is bound yet.
func ExecutorOptions(g Graph) []string {
	seen := map[string]bool{}
	var out []string
	for _, st := range g.States {
		if st.Executor == "" || seen[st.Executor] {
			continue
		}
		seen[st.Executor] = true
		out = append(out, st.Executor)
	}
	sort.Strings(out)
	return out
}

// ModelOptions lists the distinct non-empty models bound anywhere in g,
// sorted. The workflow page offers these as the model picker options —
// what the workflow already uses — while still accepting new text. Empty
// when nothing is bound yet.
func ModelOptions(g Graph) []string {
	seen := map[string]bool{}
	var out []string
	for _, st := range g.States {
		if st.Model == "" || seen[st.Model] {
			continue
		}
		seen[st.Model] = true
		out = append(out, st.Model)
	}
	sort.Strings(out)
	return out
}

// OutcomeMimeBase is the drag payload base for outcome icons torn off
// edge groups. The state parameter scopes it: edge groups accept only
// their own state's outcomes, so same-state matching falls out of MIME
// matching with no host hooks (see glimmer dnd.mimeMatch).
const OutcomeMimeBase = "application/x-garnish-outcome"

// OutcomeMime builds the drag payload type for one state's outcomes.
func OutcomeMime(stateID string) string {
	return OutcomeMimeBase + ";state=" + stateID
}

// OutcomeMimeState inverts OutcomeMime: the owning state ID, or false
// when the value is not an outcome payload type.
func OutcomeMimeState(v string) (string, bool) {
	if v == OutcomeMimeBase {
		return "", true
	}
	const prefix = OutcomeMimeBase + ";state="
	if !strings.HasPrefix(v, prefix) {
		return "", false
	}
	id := strings.TrimPrefix(v, prefix)
	if id == "" || strings.ContainsAny(id, ";=") {
		return "", false
	}
	return id, true
}

// EdgeOutcomes maps each transition ID to the outcome words routed
// through it: the state's outcome targets resolved against edge
// endpoints, sorted for stable groups. Words dedupe by case-folded form
// (first sorted key wins) so legacy case variants ("Success" beside
// "success") can't fan one meaning onto several badges. Transitions
// with no outcomes are absent — edges without badges build no group.
func EdgeOutcomes(g Graph) map[string][]string {
	byName := make(map[string]string, len(g.States))
	for id, st := range g.States {
		byName[st.Name] = id
	}
	out := map[string][]string{}
	for _, tr := range g.Edges {
		fromID, ok := byName[tr.From]
		if !ok {
			continue
		}
		st := g.States[fromID]
		keys := make([]string, 0, len(st.Outcomes))
		for outcome := range st.Outcomes {
			keys = append(keys, outcome)
		}
		sort.Strings(keys)
		seen := make(map[string]bool, len(keys))
		var words []string
		for _, outcome := range keys {
			targetID := st.Outcomes[outcome]
			if target, ok := g.States[targetID]; ok && target.Name == tr.To {
				if folded := strings.ToLower(outcome); !seen[folded] {
					seen[folded] = true
					words = append(words, outcome)
				}
			}
		}
		if len(words) > 0 {
			out[tr.ID] = words
		}
	}
	return out
}

// SetStateHandler persists one state's handler binding. Shape follows the
// updateTickets(id:, input:) precedent in app/ops; a server that names the
// field differently fails loudly here and the page surfaces it in the
// status line, leaving the diagram untouched.
func SetStateHandler(ctx context.Context, q QueryFunc, stateID, handler string) error {
	var resp struct {
		Updated struct {
			ID string `json:"id"`
		} `json:"updateWorkflowStates"`
	}
	return runQuery(ctx, q, `mutation($id:ID!,$h:String!){ updateWorkflowStates(id:$id, input:{handler:$h}){ id } }`,
		map[string]any{"id": stateID, "h": handler}, &resp)
}

// SetStateBinding persists a state's full edited policy: handler,
// outcome routes, and supervision numbers. Executor and model patch
// only when set: a definition that leaves them empty never clears an
// operator-tuned value, so what the panel saves stays saved. Clearing
// back to the seed is ClearStateBinding. Same updateWorkflowStates
// input shape mci's SetStateBinding patches.
func SetStateBinding(ctx context.Context, q QueryFunc, stateID string, b StateBinding) error {
	var resp struct {
		Updated struct {
			ID string `json:"id"`
		} `json:"updateWorkflowStates"`
	}
	out := make(map[string]string, len(b.Outcomes))
	for k, v := range b.Outcomes {
		out[k] = v
	}
	in := map[string]any{
		"handler":               b.Handler,
		"outcomeRoutes":         out,
		"rpcTimeoutSecs":        b.RPCTimeoutSecs,
		"completionTimeoutSecs": b.CompletionTimeoutSecs,
		"maxAttempts":           b.MaxAttempts,
		"sweepIntervalSecs":     b.SweepIntervalSecs,
	}
	if b.Executor != "" {
		in["executor"] = b.Executor
	}
	if b.Model != "" {
		in["model"] = b.Model
	}
	switch {
	case b.Level >= 1 && b.Level <= 4:
		in["level"] = b.Level
	case b.ClearLevel:
		in["level"] = nil
	}
	return runQuery(ctx, q, `mutation($id:ID!,$in:WorkflowStatesUpdateInput!){ updateWorkflowStates(id:$id, input:$in){ id } }`,
		map[string]any{"id": stateID, "in": in}, &resp)
}

// ClearStateBinding resets one state's edited policy so the next
// converge re-seeds it: converge writes only the bindings its
// definitions name and skips empty ones, so zeroing the row hands the
// state back to the seed instead of persisting an operator override.
// Executor and model clear explicitly here (SetStateBinding omits empty
// values, so routing through it would preserve them). The workflow
// page's Reset action calls this, then re-fetches.
func ClearStateBinding(ctx context.Context, q QueryFunc, stateID string) error {
	var resp struct {
		Updated struct {
			ID string `json:"id"`
		} `json:"updateWorkflowStates"`
	}
	return runQuery(ctx, q, `mutation($id:ID!,$in:WorkflowStatesUpdateInput!){ updateWorkflowStates(id:$id, input:$in){ id } }`,
		map[string]any{"id": stateID, "in": map[string]any{
			"handler":               "",
			"executor":              "",
			"model":                 "",
			"outcomeRoutes":         map[string]string{},
			"rpcTimeoutSecs":        0,
			"completionTimeoutSecs": 0,
			"maxAttempts":           0,
			"sweepIntervalSecs":     0,
		}}, &resp)
}

// SetTransitionGuard persists one transition's guard expression. Shape
// mirrors mci's EnsureTransition patch (updateWorkflowTransitions with a
// WorkflowTransitionsUpdateInput carrying guard); empty clears the guard.
func SetTransitionGuard(ctx context.Context, q QueryFunc, transitionID, guard string) error {
	var resp struct {
		Updated struct {
			ID string `json:"id"`
		} `json:"updateWorkflowTransitions"`
	}
	return runQuery(ctx, q, `mutation($id:ID!,$in:WorkflowTransitionsUpdateInput!){ updateWorkflowTransitions(id:$id, input:$in){ id } }`,
		map[string]any{"id": transitionID, "in": map[string]any{"guard": guard}}, &resp)
}

// templateValuePrefix marks a kind-box machine value as a template id.
// Plain values are ticketKind slugs.
const templateValuePrefix = "template:"

// WorkflowID names one drawable workflow: a typed kind or a template.
// Exactly one of Kind / TemplateID is set.
type WorkflowID struct {
	Kind       string
	TemplateID string
}

// Label renders the kind-box text: the kind slug, or Template plus the
// id shortened to a readable tag.
func (w WorkflowID) Label() string {
	if w.TemplateID != "" {
		id := w.TemplateID
		if len(id) > 8 {
			id = id[:8]
		}
		return "Template " + id
	}
	return w.Kind
}

// DisplayName renders Label, preferring a resolved template name: names
// maps template IDs to their ticketTemplates names. Unknown ids (or a nil
// map) fall back to Label, so the box never blanks before names arrive.
func (w WorkflowID) DisplayName(names map[string]string) string {
	if w.TemplateID != "" {
		if n, ok := names[w.TemplateID]; ok && n != "" {
			return n
		}
	}
	return w.Label()
}

// Value is the kind-box machine value: the slug, or the prefixed uuid.
func (w WorkflowID) Value() string {
	if w.TemplateID != "" {
		return templateValuePrefix + w.TemplateID
	}
	return w.Kind
}

// ParseWorkflowValue inverts Value: a prefixed value resolves to its
// template, anything else to a lower-cased kind slug.
func ParseWorkflowValue(v string) WorkflowID {
	if strings.HasPrefix(v, templateValuePrefix) {
		return WorkflowID{TemplateID: strings.TrimPrefix(v, templateValuePrefix)}
	}
	return WorkflowID{Kind: strings.ToLower(strings.TrimSpace(v))}
}

// workflowIDLess orders box entries: bugs first, kinds alphabetical,
// templates last by id.
func workflowIDLess(a, c WorkflowID) bool {
	if (a.TemplateID == "") != (c.TemplateID == "") {
		return c.TemplateID != ""
	}
	if a.TemplateID != "" {
		return a.TemplateID < c.TemplateID
	}
	if a.Kind == "bugs" || c.Kind == "bugs" {
		return c.Kind != "bugs"
	}
	return a.Kind < c.Kind
}

// FetchWorkflows lists every workflow-owning identity: distinct ticketKind
// slugs plus template-owned states grouped by templateId. The union form
// carries no filter, so template states (which set templateId instead of
// ticketKind) are included. Rows with neither are skipped.
func FetchWorkflows(ctx context.Context, q QueryFunc) ([]WorkflowID, error) {
	var resp struct {
		States []struct {
			TicketKind string `json:"ticketKind"`
			TemplateID string `json:"templateId"`
		} `json:"workflowStates"`
	}
	if err := runQuery(ctx, q, `query { workflowStates(limit: 1000) { ticketKind templateId } }`, nil, &resp); err != nil {
		return nil, err
	}
	seen := map[WorkflowID]bool{}
	var out []WorkflowID
	for _, s := range resp.States {
		id := WorkflowID{Kind: strings.ToLower(strings.TrimSpace(s.TicketKind))}
		if id.Kind == "" {
			if s.TemplateID == "" {
				continue
			}
			id = WorkflowID{TemplateID: s.TemplateID}
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return workflowIDLess(out[i], out[j]) })
	return out, nil
}

// FetchWorkflowNames resolves template IDs to their ticketTemplates
// names for kind-box labels. Best-effort by design: DisplayName falls
// back to the id tag when names are absent, so a names-fetch failure
// must never fail the page — callers ignore the error.
func FetchWorkflowNames(ctx context.Context, q QueryFunc) (map[string]string, error) {
	var resp struct {
		Templates []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"ticketTemplates"`
	}
	if err := runQuery(ctx, q, `query { ticketTemplates(limit: 1000) { id name } }`, nil, &resp); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(resp.Templates))
	for _, t := range resp.Templates {
		if t.ID != "" && t.Name != "" {
			out[t.ID] = t.Name
		}
	}
	return out, nil
}

// MergeWorkflows unions registry slugs with live workflows for the kind
// box: registered kinds with no states yet still appear (they draw the
// empty diagram, and typing reaches anything else), live entries win on
// conflict. Bugs first, kinds alphabetical, templates last.
func MergeWorkflows(registered []string, live []WorkflowID) []WorkflowID {
	seen := map[WorkflowID]bool{}
	var out []WorkflowID
	push := func(id WorkflowID) {
		if id == (WorkflowID{}) || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, id := range live {
		push(id)
	}
	var kinds []string
	for _, k := range registered {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" || k == "*" {
			continue
		}
		if !seen[WorkflowID{Kind: k}] {
			kinds = append(kinds, k)
		}
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		push(WorkflowID{Kind: k})
	}
	sort.Slice(out, func(i, j int) bool { return workflowIDLess(out[i], out[j]) })
	return out
}

// TimelineFilter selects timeline rows: all, comment, transition, run,
// error. Combined date-sorted is the default view.
type TimelineFilter string

const (
	FilterAll        TimelineFilter = "all"
	FilterComments   TimelineFilter = "comment"
	FilterTransition TimelineFilter = "transition"
	FilterRuns       TimelineFilter = "run"
	FilterErrors     TimelineFilter = "error"
)

// FetchTimeline loads ticketLog + ticketComments for one ticket and
// merges them date-sorted via the shared lib, applying the filter.
func FetchTimeline(ctx context.Context, q QueryFunc, ticketID string, filter TimelineFilter) ([]workflow.Item, error) {
	var lresp struct {
		Rows []struct {
			Kind       string         `json:"kind"`
			ActorID    string         `json:"actorId"`
			FromState  string         `json:"fromStateId"`
			ToState    string         `json:"toStateId"`
			Transition string         `json:"transition"`
			Status     string         `json:"status"`
			Message    string         `json:"message"`
			Data       map[string]any `json:"data"`
			CreatedAt  string         `json:"createdAt"`
		} `json:"ticketLog"`
	}
	if err := runQuery(ctx, q, `query($t: UUID!) { ticketLog(filter: {ticketId: {_eq: $t}}, limit: 1000) { kind actorId fromStateId toStateId transition status message data createdAt } }`,
		map[string]any{"t": ticketID}, &lresp); err != nil {
		return nil, err
	}
	var cresp struct {
		Rows []struct {
			AuthorID  string         `json:"authorId"`
			Body      string         `json:"body"`
			Data      map[string]any `json:"data"`
			CreatedAt string         `json:"createdAt"`
		} `json:"ticketComments"`
	}
	if err := runQuery(ctx, q, `query($t: UUID!) { ticketComments(filter: {ticketId: {_eq: $t}}, limit: 1000) { authorId body data createdAt } }`,
		map[string]any{"t": ticketID}, &cresp); err != nil {
		return nil, err
	}
	var logs []workflow.LogEntry
	for _, r := range lresp.Rows {
		logs = append(logs, workflow.LogEntry{
			TicketID: ticketID, Kind: strings.ToLower(r.Kind), ActorID: r.ActorID,
			FromState: r.FromState, ToState: r.ToState, Transition: r.Transition,
			Status: strings.ToLower(r.Status), Message: r.Message, Data: r.Data,
			At: parseTime(r.CreatedAt),
		})
	}
	var comments []workflow.Comment
	for _, r := range cresp.Rows {
		comments = append(comments, workflow.Comment{
			Actor: r.AuthorID, Body: r.Body, Data: r.Data, At: parseTime(r.CreatedAt),
		})
	}
	items := workflow.MergeTimeline(logs, comments)
	if filter == "" || filter == FilterAll {
		return items, nil
	}
	var out []workflow.Item
	for _, it := range items {
		if string(filter) == it.Kind {
			out = append(out, it)
		}
	}
	return out, nil
}

func runQuery(ctx context.Context, q QueryFunc, doc string, vars map[string]any, out any) error {
	raw, err := q(ctx, doc, vars)
	if err != nil {
		return err
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	if len(env.Errors) > 0 {
		return fmt.Errorf("%s", env.Errors[0].Message)
	}
	payload := raw
	if len(env.Data) > 0 {
		payload = env.Data
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("decoding payload: %w", err)
	}
	return nil
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t
		}
	}
	return time.Time{}
}
