// Package workflowgraph carries the data behind the workflow GUI: the
// state graph, the gate board, and the merged timeline. Findings
// (this file) are its health checks: the `mci bindings` findings
// computed live over the fetched graph so the page shows them beside
// the diagram instead of once at converge time in a server log.
//
// Findings run on the fetched graph: FetchGraph selects the post-kind
// vocabulary (stateType, turn), so the handler checks read Turn
// directly with no display mapping in between.
//
// Two checks stay server-side and are intentionally absent here. The
// unbound-writer audit needs the ticketLog across a kind's tickets —
// FetchTimeline is per-ticket, so a kind-wide audit would fan out to
// one fetch per ticket on every Refresh. And the binding check for a
// default entry computer state needs the template's initial-state
// pointer, which the state's own selection does not carry; mci's
// checkWorkflowDef and findBindingGaps see it and stay authoritative.
package workflowgraph

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/omni/workflow"
)

// Finding kinds. Errors block automation; warnings ask for a human
// decision before the next save; advisories record reviewed-but-open
// gate gaps (an unguarded plugin move stays visible until it carries
// a guard — there is no "intentionally unguarded" flag, because a
// sentinel guard string would be evaluated by the server at
// crossing time and change runtime behaviour).
const (
	FindingUnboundHandler      = "unbound-handler"
	FindingUnregisteredHandler = "unregistered-handler"
	FindingMissingCancel       = "missing-cancel"
	FindingOutcomeMismatch     = "outcome-mismatch"
	FindingUnguardedMove       = "unguarded-plugin-move"
)

// Finding is one board-visible workflow health row: the state it
// belongs to (empty for graph-wide rows, which this package does not
// emit yet), what is wrong, and whether it is advisory.
type Finding struct {
	StateID  string
	State    string
	Kind     string
	Message  string
	Advisory bool
}

// Severity reads Error for automation-blocking findings, Warning for
// human-decision findings, Advisory for reviewed-but-open gaps.
func (f Finding) Severity() string {
	switch f.Kind {
	case FindingUnboundHandler, FindingUnregisteredHandler:
		return "error"
	case FindingUnguardedMove:
		return "advisory"
	default:
		return "warning"
	}
}

// needsHandler reports whether st must name a handler: a state on the
// computer's turn tickets can rest in. Terminal categories are closed by a
// reconciler — nothing acts during residency — so they are exempt even
// when on the computer's turn.
func needsHandler(st State) bool {
	return IsComputerTurn(st.Turn) && !isTerminalCategory(st.Category)
}

// pluginOf maps a handler name to its serving plugin: the prefix
// before the first dot (mci.bugs.fix serves on mci). A dotless name
// is its own plugin.
func pluginOf(handler string) string {
	if i := strings.Index(handler, "."); i >= 0 {
		return handler[:i]
	}
	return handler
}

// LintGraph checks g and returns its findings in stable order (by
// state name, then kind). livePlugins maps plugin name to liveness;
// a nil map means presence is unknown and the unregistered-handler
// check is skipped rather than guessed.
func LintGraph(g Graph, livePlugins map[string]bool) []Finding {
	var out []Finding
	ids := make([]string, 0, len(g.States))
	for id := range g.States {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if g.States[ids[i]].Name != g.States[ids[j]].Name {
			return g.States[ids[i]].Name < g.States[ids[j]].Name
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		st := g.States[id]
		out = append(out, lintState(g, st, livePlugins)...)
	}
	for _, tr := range g.Edges {
		if !workflow.MayAdmitHuman(tr.Roles) && strings.TrimSpace(tr.Guard) == "" {
			out = append(out, Finding{
				State: tr.From, Kind: FindingUnguardedMove, Advisory: true,
				Message: fmt.Sprintf("%s → %s %q fires without a guard — add one or leave this row visible as the record", tr.From, tr.To, tr.Name),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].State != out[j].State {
			return out[i].State < out[j].State
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// lintState checks one state's handler binding and its exits against
// the template rules: every bound state needs a lawful human
// preemption edge, and plugin-only exits matching the declared outcome
// set.
func lintState(g Graph, st State, livePlugins map[string]bool) []Finding {
	var out []Finding
	handler := strings.TrimSpace(st.Handler)
	if needsHandler(st) && handler == "" {
		return append(out, Finding{
			StateID: st.ID, State: st.Name, Kind: FindingUnboundHandler,
			Message: fmt.Sprintf("%s is automated but names no handler — tickets resting here get no work", st.Name),
		})
	}
	if handler != "" && livePlugins != nil && !livePlugins[pluginOf(handler)] {
		out = append(out, Finding{
			StateID: st.ID, State: st.Name, Kind: FindingUnregisteredHandler,
			Message: fmt.Sprintf("%s is bound to %q, which has no live plugin — the binding declares an interface nobody serves", st.Name, handler),
		})
	}
	if handler == "" {
		return out
	}
	var humanExit bool
	for _, tr := range g.Edges {
		if tr.From != st.Name {
			continue
		}
		if workflow.MayAdmitHuman(tr.Roles) {
			humanExit = true
		}
	}
	if !humanExit {
		out = append(out, Finding{
			StateID: st.ID, State: st.Name, Kind: FindingMissingCancel,
			Message: fmt.Sprintf("%s is bound but has no human exit — no lawful preemption while the handler works", st.Name),
		})
	}
	if msg := outcomeMismatch(g, st, st.Outcomes); msg != "" {
		out = append(out, Finding{
			StateID: st.ID, State: st.Name, Kind: FindingOutcomeMismatch,
			Message: msg,
		})
	}
	return out
}

// outcomeMismatch compares a state's outcome routes against its plugin-only
// exits: every outcome should land along a plugin-only move, and every
// plugin-only move should carry an outcome. Empty when they agree, so the
// caller appends only real drift.
func outcomeMismatch(g Graph, st State, outcomes map[string]string) string {
	routed := map[string]bool{}
	for _, targetID := range outcomes {
		target, ok := g.States[targetID]
		if !ok {
			continue
		}
		routed[target.Name] = true
	}
	pluginDests := map[string]bool{}
	for _, tr := range g.Edges {
		if tr.From == st.Name && !workflow.MayAdmitHuman(tr.Roles) {
			pluginDests[tr.To] = true
		}
	}
	var missing, extra []string
	for d := range pluginDests {
		if !routed[d] {
			missing = append(missing, d)
		}
	}
	for d := range routed {
		if !pluginDests[d] {
			extra = append(extra, d)
		}
	}
	if len(missing) == 0 && len(extra) == 0 {
		return ""
	}
	sort.Strings(missing)
	sort.Strings(extra)
	switch {
	case len(missing) > 0 && len(extra) > 0:
		return fmt.Sprintf("%s outcomes miss plugin moves to %s and route outside them to %s", st.Name, strings.Join(missing, ", "), strings.Join(extra, ", "))
	case len(missing) > 0:
		return fmt.Sprintf("%s plugin moves to %s carry no outcome — the handler cannot route there", st.Name, strings.Join(missing, ", "))
	default:
		return fmt.Sprintf("%s outcomes route to %s with no plugin move — the move is denied at crossing time", st.Name, strings.Join(extra, ", "))
	}
}

// ValidateStateBinding checks a panel save before it persists: blocks
// are save-stoppers (the page refuses and names them), warns ride
// along with the save as status text. Unknown outcome targets and a
// missing handler on an automated state block; exit-shape drift only
// warns, because the operator may be mid-repair (adding the edge
// next) and the findings board keeps the row visible either way.
func ValidateStateBinding(g Graph, stateID string, b StateBinding) (blocks, warns []string) {
	st, ok := g.States[stateID]
	if !ok {
		return []string{fmt.Sprintf("unknown state %q — refresh before saving", stateID)}, nil
	}
	if needsHandler(st) && strings.TrimSpace(b.Handler) == "" {
		blocks = append(blocks, fmt.Sprintf("%s is automated — clearing its handler strands tickets with no work", st.Name))
	}
	var names []string
	for outcome := range b.Outcomes {
		names = append(names, outcome)
	}
	sort.Strings(names)
	for _, outcome := range names {
		targetID := b.Outcomes[outcome]
		if _, ok := g.States[targetID]; !ok {
			blocks = append(blocks, fmt.Sprintf("outcome %q routes to unknown state %q", outcome, targetID))
			continue
		}
		if targetID == stateID {
			warns = append(warns, fmt.Sprintf("outcome %q routes back to %s — self-routes never fire", outcome, st.Name))
		}
	}
	if len(blocks) > 0 {
		return blocks, warns
	}
	if strings.TrimSpace(b.Handler) == "" {
		return blocks, warns
	}
	proposed := st
	proposed.Handler = b.Handler
	proposed.Outcomes = b.Outcomes
	for _, f := range lintState(g, proposed, nil) {
		if f.Kind == FindingUnregisteredHandler {
			continue
		}
		warns = append(warns, f.Message)
	}
	sort.Strings(warns)
	return blocks, warns
}

// FindingsSummary renders counts for the status line: errors and
// warnings first, unguarded moves last, so a board with no errors
// but open gate gaps never reads as done. Empty input reads
// "no findings".
func FindingsSummary(fs []Finding) string {
	var errors, warnings, advisory int
	for _, f := range fs {
		switch f.Severity() {
		case "error":
			errors++
		case "advisory":
			advisory++
		default:
			warnings++
		}
	}
	var parts []string
	if errors == 1 {
		parts = append(parts, "1 error")
	} else if errors > 1 {
		parts = append(parts, fmt.Sprintf("%d errors", errors))
	}
	if warnings == 1 {
		parts = append(parts, "1 warning")
	} else if warnings > 1 {
		parts = append(parts, fmt.Sprintf("%d warnings", warnings))
	}
	if advisory == 1 {
		parts = append(parts, "1 unguarded move")
	} else if advisory > 1 {
		parts = append(parts, fmt.Sprintf("%d unguarded moves", advisory))
	}
	if len(parts) == 0 {
		return "no findings"
	}
	return strings.Join(parts, " · ")
}

// heartbeatFreshWindow mirrors mcipresence: how recent a heartbeat
// must be to count a non-flagged plugin as live.
const heartbeatFreshWindow = 90 * time.Second

// FetchPluginPresence maps plugin name to liveness over the server's
// own attachment table: connected and ready, or a fresh heartbeat.
// A failed query is an error the caller degrades — the page skips
// the unregistered-handler check when presence is unknown, it never
// blocks the diagram on it.
func FetchPluginPresence(ctx context.Context, q QueryFunc) (map[string]bool, error) {
	var resp struct {
		Regs []struct {
			Name       string `json:"name"`
			Connected  bool   `json:"connected"`
			Status     string `json:"status"`
			LastSeenAt string `json:"lastSeenAt"`
		} `json:"plugins"`
	}
	if err := runQuery(ctx, q, `query { plugins(limit: 1000) { name connected status lastSeenAt } }`, nil, &resp); err != nil {
		return nil, err
	}
	now := time.Now()
	out := make(map[string]bool, len(resp.Regs))
	for _, r := range resp.Regs {
		if r.Name == "" {
			continue
		}
		ready := r.Status == "" || r.Status == "ready"
		live := r.Connected && ready
		if !live && ready {
			live = heartbeatFresh(r.LastSeenAt, now)
		}
		if live {
			out[r.Name] = true
		} else if _, seen := out[r.Name]; !seen {
			out[r.Name] = false
		}
	}
	return out, nil
}

// heartbeatFresh reports whether the last heartbeat is inside the
// live window. Mirrors mcipresence over the same rows and wire forms.
func heartbeatFresh(lastSeenAt string, now time.Time) bool {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", time.DateTime} {
		if t, err := time.Parse(layout, strings.TrimSpace(lastSeenAt)); err == nil {
			return now.Sub(t) <= heartbeatFreshWindow
		}
	}
	return false
}
