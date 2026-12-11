package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sync"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// FunnelFilter scopes one ticketFunnel query: the ticket population
// (TicketKind), the workflow under study (StateIDs — the only path
// covering template-owned states), the dwell window (From/To, RFC3339;
// empty means the server default), and the tenant (GroupID).
type FunnelFilter struct {
	TicketKind string
	StateIDs   []string
	From       string
	To         string
	GroupID    string
}

func (f FunnelFilter) equal(o FunnelFilter) bool {
	return f.TicketKind == o.TicketKind && slices.Equal(f.StateIDs, o.StateIDs) &&
		f.From == o.From && f.To == o.To && f.GroupID == o.GroupID
}

// FunnelConfig configures a FunnelSource. Endpoint is the omni /query
// URL; Filter is the initial scope.
//
// **invariant:** QueryFrames returns two frames. The "funnel" frame
// carries one row per funnel stage in workflow order — ascending "rank",
// the server's longest-forward-path position over the workflow's
// declared transitions, so a stage named "applied" never sorts ahead of
// "detected" — with "stage" (string), "rank" (number), "count" (current
// inventory), "avgSecs" (mean dwell over the window, NaN where the stage
// went untouched), "currentAvgSecs" (mean time the tickets in the stage
// now have been there, NaN when unknown), "stateId" (the link join key),
// "category", "stateType" (lifecycle completeness), "turn" (whose turn),
// and "initial" (1 for the workflow's entry state, else 0) columns.
// The "funnel-links" frame carries one row per in-window state→state
// route, with "from", "to" (state ids), "count" (moves), and "avgSecs"
// (mean stay in the "from" state before the move, NaN when unknown)
// columns — the shape a Sankey layer joins against the stages.
type FunnelConfig struct {
	Endpoint string
	APIKey   string
	Filter   FunnelFilter
	HTTP     *http.Client
}

// FunnelSource presents omni's ticketFunnel field as a data.FrameSource,
// which is what a Funnel-variant Chart binds to via SetSource. Stages
// arrive in workflow order, so bar order follows frame order with no
// client sorting.
//
// QueryFrames ignores the SeriesQuery Range/Bucket — a funnel is a
// windowed aggregate over the filter's From/To, not server buckets —
// which the FrameSource contract permits ("a source is free to ignore
// parts of q"). There is no funnel subscription, so unlike the table
// sources this one has no Watch: call Reload after a ticket mutation
// the funnel should reflect.
type FunnelSource struct {
	endpoint string
	apiKey   string
	http     *http.Client

	mu      sync.Mutex
	filter  FunnelFilter
	pending []pendingFunnelResult
	changes core.Publisher[data.Change[data.Frame]]
}

type pendingFunnelResult struct {
	done   func([]data.Frame, error)
	frames []data.Frame
	err    error
}

// Compile-time assertions: the funnel source is a frame source whose
// results are drained on the UI goroutine via Poll.
var (
	_ data.FrameSource = (*FunnelSource)(nil)
	_ data.Poller      = (*FunnelSource)(nil)
)

// NewFunnelSource builds a FunnelSource from cfg.
func NewFunnelSource(cfg FunnelConfig) *FunnelSource {
	httpc := cfg.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	return &FunnelSource{
		endpoint: cfg.Endpoint,
		apiKey:   cfg.APIKey,
		http:     httpc,
		filter:   cfg.Filter,
	}
}

// Changes implements data.Source[data.Frame]. SetFilter and Reload
// publish a ChangeReload so the bound chart re-fetches.
func (s *FunnelSource) Changes() *core.Publisher[data.Change[data.Frame]] { return &s.changes }

// Poll drains results that arrived from background QueryFrames
// goroutines. Must be called on the UI goroutine. Implements
// data.Poller.
func (s *FunnelSource) Poll() {
	s.mu.Lock()
	pending := s.pending
	s.pending = s.pending[:0]
	s.mu.Unlock()
	for _, p := range pending {
		p.done(p.frames, p.err)
	}
}

// QueryFrames runs the ticketFunnel query under the current filter and
// delivers the stages and links frames. Asynchronous: it returns
// immediately and invokes done from a goroutine once the HTTP round-trip
// completes; done is drained on the UI goroutine via Poll.
func (s *FunnelSource) QueryFrames(_ data.SeriesQuery, done func([]data.Frame, error)) {
	if done == nil {
		return
	}
	s.mu.Lock()
	filter := s.filter
	s.mu.Unlock()
	go func() {
		frames, err := s.run(context.Background(), filter)
		s.mu.Lock()
		s.pending = append(s.pending, pendingFunnelResult{done: done, frames: frames, err: err})
		s.mu.Unlock()
	}()
}

// SetFilter swaps the funnel scope and publishes a ChangeReload so the
// bound chart re-fetches. No-op when the filter is unchanged — the same
// double-fetch guard the paging Source applies.
func (s *FunnelSource) SetFilter(filter FunnelFilter) {
	s.mu.Lock()
	if s.filter.equal(filter) {
		s.mu.Unlock()
		return
	}
	s.filter = filter
	s.mu.Unlock()
	s.Reload()
}

// Reload publishes a ChangeReload so the bound chart re-fetches. Call
// it after a ticket mutation the funnel should reflect.
func (s *FunnelSource) Reload() {
	s.changes.Publish(data.Change[data.Frame]{Kind: data.ChangeReload})
}

// funnelQuery is the ticketFunnel document. Variables left out of the
// map fall back to the server defaults (trailing 30d window, all
// kinds, all states, all caller groups). Stages select omni's post-kind
// shape (stateType, turn, initial) — never the retired kind field.
const funnelQuery = `query TicketFunnel($ticketKind: String, $stateIds: [String!], $from: String, $to: String, $groupId: String) {
  ticketFunnel(ticketKind: $ticketKind, stateIds: $stateIds, from: $from, to: $to, groupId: $groupId) {
    stages { stateId name category stateType turn initial rank countNow touchedInPeriod avgSecs currentAvgSecs }
    links { fromStateId toStateId count avgSecs }
    unassignedCountNow
  }
}`

// funnelVars renders the non-empty filter fields as GraphQL variables.
func funnelVars(f FunnelFilter) map[string]any {
	vars := map[string]any{}
	if f.TicketKind != "" {
		vars["ticketKind"] = f.TicketKind
	}
	if len(f.StateIDs) > 0 {
		vars["stateIds"] = f.StateIDs
	}
	if f.From != "" {
		vars["from"] = f.From
	}
	if f.To != "" {
		vars["to"] = f.To
	}
	if f.GroupID != "" {
		vars["groupId"] = f.GroupID
	}
	return vars
}

type funnelStageWire struct {
	StateID   string   `json:"stateId"`
	Name      string   `json:"name"`
	Category  string   `json:"category"`
	StateType string   `json:"stateType"`
	Turn      string   `json:"turn"`
	Initial   bool     `json:"initial"`
	Rank      float64  `json:"rank"`
	Count     float64  `json:"countNow"`
	AvgSecs   *float64 `json:"avgSecs"`
	AgeSecs   *float64 `json:"currentAvgSecs"`
}

type funnelLinkWire struct {
	From    string   `json:"fromStateId"`
	To      string   `json:"toStateId"`
	Count   float64  `json:"count"`
	AvgSecs *float64 `json:"avgSecs"`
}

// run posts the ticketFunnel query and projects the response into the
// stages and links frames. A null avgSecs (stage untouched in the
// window) becomes NaN, which the chart renders as a gap rather than a
// zero.
func (s *FunnelSource) run(ctx context.Context, filter FunnelFilter) ([]data.Frame, error) {
	raw, err := doGraphQL(ctx, s.http, s.endpoint, s.apiKey, funnelQuery, funnelVars(filter))
	if err != nil {
		return nil, err
	}
	var shell struct {
		Funnel struct {
			Stages []funnelStageWire `json:"stages"`
			Links  []funnelLinkWire  `json:"links"`
		} `json:"ticketFunnel"`
	}
	if err := json.Unmarshal(raw, &shell); err != nil {
		return nil, fmt.Errorf("gqlsource: decode funnel response: %w", err)
	}
	stages := shell.Funnel.Stages
	ids := make([]string, 0, len(stages))
	names := make([]string, 0, len(stages))
	categories := make([]string, 0, len(stages))
	stateTypes := make([]string, 0, len(stages))
	turns := make([]string, 0, len(stages))
	initials := make([]float64, 0, len(stages))
	ranks := make([]float64, 0, len(stages))
	counts := make([]float64, 0, len(stages))
	avgs := make([]float64, 0, len(stages))
	ages := make([]float64, 0, len(stages))
	for _, st := range stages {
		ids = append(ids, st.StateID)
		names = append(names, st.Name)
		categories = append(categories, st.Category)
		stateTypes = append(stateTypes, st.StateType)
		turns = append(turns, st.Turn)
		if st.Initial {
			initials = append(initials, 1)
		} else {
			initials = append(initials, 0)
		}
		ranks = append(ranks, st.Rank)
		counts = append(counts, st.Count)
		avgs = append(avgs, funnelNum(st.AvgSecs))
		ages = append(ages, funnelNum(st.AgeSecs))
	}
	links := shell.Funnel.Links
	froms := make([]string, 0, len(links))
	tos := make([]string, 0, len(links))
	moves := make([]float64, 0, len(links))
	stays := make([]float64, 0, len(links))
	for _, l := range links {
		froms = append(froms, l.From)
		tos = append(tos, l.To)
		moves = append(moves, l.Count)
		stays = append(stays, funnelNum(l.AvgSecs))
	}
	return []data.Frame{
		data.NewFrame("funnel",
			data.StringField("stage", names),
			data.StringField("stateId", ids),
			data.StringField("category", categories),
			data.StringField("stateType", stateTypes),
			data.StringField("turn", turns),
			data.NumberField("initial", initials),
			data.NumberField("rank", ranks),
			data.NumberField("count", counts),
			data.NumberField("avgSecs", avgs),
			data.NumberField("currentAvgSecs", ages),
		),
		data.NewFrame("funnel-links",
			data.StringField("from", froms),
			data.StringField("to", tos),
			data.NumberField("count", moves),
			data.NumberField("avgSecs", stays),
		),
	}, nil
}

// funnelNum maps a nullable wire number to a frame cell: null reads NaN,
// which the frame consumers treat as unmeasured rather than zero.
func funnelNum(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}
