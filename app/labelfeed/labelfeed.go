package labelfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlpage"
)

// Workflow states this package acts on. They are mci's, seeded by its vocab
// package; naming them here rather than discovering them keeps the mapping
// to keep/relabel/drop explicit and reviewable.
const (
	StateDetected     = "detected"
	StateConfirmed    = "confirmed"
	StateDismissed    = "dismissed"
	StateMalformed    = "malformed"
	StateAutoResolved = "auto_resolved"
)

// TicketKind is the workflow the label states belong to, as mci seeds it.
const TicketKind = "labels"

// ClassNames is the claim-compare verdict vocabulary in label-index order,
// matching predict.py and the training rows: the picked class name doubles
// as the relabel target. Other families bring their own class lists; the
// panel, not the feed, owns which list is on offer.
var ClassNames = []string{"entailment", "neutral", "contradiction"}

// ClassIndex reports a class name's label index, or -1 when the vocabulary
// cannot name it.
func ClassIndex(name string) int {
	for i, n := range ClassNames {
		if strings.EqualFold(strings.TrimSpace(name), n) {
			return i
		}
	}
	return -1
}

// Timeout bounds a sync against the ticket store. It is short on purpose:
// this runs on the path between pressing a key and the queue reopening, so
// an unreachable server must cost a moment and a printed line, never a stall.
const Timeout = 5 * time.Second

// FromAppSettings returns a Feed for the configured omni server, or an inert
// one when no server is configured.
func FromAppSettings() Feed {
	cfg := appsettings.Load()
	if cfg.ServerURL == "" || cfg.DataToken() == "" {
		return Feed{}
	}
	c := gql.New(cfg.ServerURL, cfg.DataToken())
	c.HTTP = &http.Client{Timeout: Timeout}
	return Feed{C: c}
}

// Label is one open label ticket in a state the reviewer can act on,
// flattened to the fields the adjudication needs. Premise and Hypothesis
// are the full quoted context; Stored and Model are the two rival answers
// Question() adjudicates between.
type Label struct {
	ID          string
	Title       string
	State       string
	StateID     string
	Premise     string
	Hypothesis  string
	Stored      string
	Model       string
	Confidence  float64
	Stratum     string
	Domain      string
	Source      string
	TrainingSet string
	Scorer      string
	Family      string
	PairKind    string
}

// Question is the adjudicating question for a label, asked BEFORE the
// context per the text-tier rule. It names both rivals so the reviewer can
// answer without reading any other field.
func (l Label) Question() string {
	stored, model := strings.TrimSpace(l.Stored), strings.TrimSpace(l.Model)
	if stored == "" {
		stored = "?"
	}
	if model == "" {
		model = "?"
	}
	return fmt.Sprintf("Which label is right: %s (stored) or %s (model)?", stored, model)
}

// Feed reads and writes labels over GraphQL.
//
// **invariant:** a Feed with a nil client READS as inert — Open returns
// nothing — but every WRITE reports that it could not happen.
type Feed struct {
	C *gql.Client
}

// Configured reports whether this Feed will talk to a server.
func (f Feed) Configured() bool { return f.C != nil }

// Open returns the labels awaiting human judgement: those in detected.
//
// The read is state-filtered and paged through gqlpage: detected's id is
// resolved through the workflow lookup the feed already had, and every
// matching row arrives — the old unfiltered 1000-row labels read was silent when
// the table outgrew 1000. A truncated read is reported on the error, never
// dropped quietly.
func (f Feed) Open(ctx context.Context) ([]Label, error) {
	if f.C == nil {
		return nil, nil
	}
	states, err := f.stateNames(ctx)
	if err != nil {
		return nil, err
	}
	ids, ok := gqlpage.StateIDsNamed(states, []string{StateDetected})
	if !ok {
		return nil, nil // the workflow seeded no detected state
	}
	// Only the columns the review reads; no `data` column is selected —
	// a label's evidence IS the typed columns, so nothing needs the
	// side-channel here.
	res, err := gqlpage.ReadAll(ctx, f.C, gqlpage.Read{
		Field: "labels",
		Fields: []string{
			"id", "title", "stateId", "premise", "hypothesis",
			"storedLabel", "modelLabel", "confidence", "stratum", "domain",
			"source", "trainingSet", "scorer", "family", "pairKind",
		},
		StateIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("reading labels: %w", err)
	}
	if !res.Complete {
		return nil, fmt.Errorf("reading labels: only %d arrived before the %d-row safety net — the label feed is incomplete", res.RowsRead, gqlpage.DefaultMaxRows)
	}
	var out []Label
	for _, raw := range res.Rows {
		var l struct {
			ID          string  `json:"id"`
			Title       string  `json:"title"`
			StateID     string  `json:"stateId"`
			Premise     string  `json:"premise"`
			Hypothesis  string  `json:"hypothesis"`
			StoredLabel string  `json:"storedLabel"`
			ModelLabel  string  `json:"modelLabel"`
			Confidence  float64 `json:"confidence"`
			Stratum     string  `json:"stratum"`
			Domain      string  `json:"domain"`
			Source      string  `json:"source"`
			TrainingSet string  `json:"trainingSet"`
			Scorer      string  `json:"scorer"`
			Family      string  `json:"family"`
			PairKind    string  `json:"pairKind"`
		}
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, fmt.Errorf("decoding a label row: %w", err)
		}
		out = append(out, Label{
			ID: l.ID, Title: l.Title, State: StateDetected,
			Premise: l.Premise, Hypothesis: l.Hypothesis,
			Stored: strings.ToLower(l.StoredLabel), Model: strings.ToLower(l.ModelLabel),
			Confidence: l.Confidence, Stratum: l.Stratum, Domain: l.Domain,
			Source: l.Source, TrainingSet: l.TrainingSet, Scorer: l.Scorer,
			Family: l.Family, PairKind: l.PairKind,
		})
	}
	return out, nil
}

// All returns every label the feed can see, in any state, with State
// populated from the workflow — the decided queue (kept, relabeled,
// dropped) alongside the open one. Same rows as Open plus the terminal
// states; callers group by State themselves.
//
// Like Open it is state-filtered and paged through gqlpage, over every
// state of the labels workflow, so no row is ever dropped by a silent
// cap; a truncated read is reported on the error, never dropped quietly.
func (f Feed) All(ctx context.Context) ([]Label, error) {
	if f.C == nil {
		return nil, nil
	}
	states, err := f.stateNames(ctx)
	if err != nil {
		return nil, err
	}
	ids, ok := gqlpage.StateIDsNamed(states, nil)
	if !ok {
		return nil, nil // the workflow has no states at all
	}
	res, err := gqlpage.ReadAll(ctx, f.C, gqlpage.Read{
		Field: "labels",
		Fields: []string{
			"id", "title", "stateId", "storedLabel", "modelLabel",
			"confidence", "stratum", "domain", "source", "trainingSet",
			"scorer", "family", "pairKind",
		},
		StateIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("reading labels: %w", err)
	}
	if !res.Complete {
		return nil, fmt.Errorf("reading labels: only %d arrived before the %d-row safety net — the label feed is incomplete", res.RowsRead, gqlpage.DefaultMaxRows)
	}
	out := make([]Label, 0, res.RowsRead)
	for _, raw := range res.Rows {
		var l struct {
			ID          string  `json:"id"`
			Title       string  `json:"title"`
			StateID     string  `json:"stateId"`
			StoredLabel string  `json:"storedLabel"`
			ModelLabel  string  `json:"modelLabel"`
			Confidence  float64 `json:"confidence"`
			Stratum     string  `json:"stratum"`
			Domain      string  `json:"domain"`
			Source      string  `json:"source"`
			TrainingSet string  `json:"trainingSet"`
			Scorer      string  `json:"scorer"`
			Family      string  `json:"family"`
			PairKind    string  `json:"pairKind"`
		}
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, fmt.Errorf("decoding a label row: %w", err)
		}
		out = append(out, Label{
			ID: l.ID, Title: l.Title, State: states[l.StateID], StateID: l.StateID,
			Stored: strings.ToLower(l.StoredLabel), Model: strings.ToLower(l.ModelLabel),
			Confidence: l.Confidence, Stratum: l.Stratum, Domain: l.Domain,
			Source: l.Source, TrainingSet: l.TrainingSet, Scorer: l.Scorer,
			Family: l.Family, PairKind: l.PairKind,
		})
	}
	return out, nil
}

// Decide records a human's verdict on a DETECTED label: modelRight relabels
// the row to the model's label, storedRight keeps the stored label, and
// drop marks the pair malformed. All three are terminal — a label ticket
// asks a question, it never queues AI work.
//
// Model and stored verdicts also freeze the decided training row as a file
// object (content hash, shared with mci's filing path) and record its
// filename on the ticket: pre-training export concatenates files, never
// translates columns. A failed file write fails the verdict (nothing is
// recorded, retry is idempotent); drop writes no file, only the
// transition.
func (f Feed) Decide(ctx context.Context, labelID string, verdict string) error {
	switch verdict {
	case "model", "stored", "drop":
	default:
		return fmt.Errorf("unknown label verdict %q: want model|stored|drop", verdict)
	}
	if verdict == "drop" {
		return f.Transition(ctx, labelID, StateMalformed)
	}
	l, ok, err := f.Fetch(ctx, labelID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("label %s resolves null — refusing to decide a missing row", labelID)
	}
	pick := l.Model
	if verdict == "stored" {
		pick = l.Stored
	}
	set := l.TrainingSet
	if set == "" {
		set = "labels"
	}
	body, err := rowFileBytes(l, set, l.Scorer, pick, true)
	if err != nil {
		return fmt.Errorf("rendering decided row for %s: %w", labelID, err)
	}
	name := rowFilename(body)
	if _, err := f.ensureRowFile(ctx, name, body); err != nil {
		return fmt.Errorf("storing decided row for %s: %w", labelID, err)
	}
	target := map[string]string{"model": StateConfirmed, "stored": StateDismissed}[verdict]
	if err := f.writeRowVerdict(ctx, labelID, ClassIndex(pick), name); err != nil {
		return err
	}
	return f.Transition(ctx, labelID, target)
}

// writeRowVerdict records the picked class index and row filename on the
// ticket's data (read-modify-write, so the scorer's confidence and the
// dedup key survive).
func (f Feed) writeRowVerdict(ctx context.Context, labelID string, labelIdx int, rowFile string) error {
	if f.C == nil {
		return fmt.Errorf("no ticket store is configured, so a verdict cannot be recorded")
	}
	var resp struct {
		Label *struct {
			Data map[string]any `json:"data"`
		} `json:"labelsByID"`
	}
	const q = `query($id: ID!) { labelsByID(id: $id) { data } }`
	if err := do(ctx, f.C, q, map[string]any{"id": labelID}, &resp); err != nil {
		return fmt.Errorf("reading label %s data: %w", labelID, err)
	}
	data := map[string]any{}
	if resp.Label != nil && resp.Label.Data != nil {
		for k, v := range resp.Label.Data {
			data[k] = v
		}
	}
	data["pred"] = float64(labelIdx)
	data["row_file"] = rowFile
	const m = `mutation($id: ID!, $in: LabelsUpdateInput!) { updateLabels(id: $id, input: $in) { id } }`
	var ack struct{}
	if err := do(ctx, f.C, m, map[string]any{"id": labelID, "in": map[string]any{"data": data}}, &ack); err != nil {
		return fmt.Errorf("recording verdict on %s: %w", labelID, err)
	}
	return nil
}

// RelabelTo records a relabel verdict for a picked class: the picked label
// index is written into the ticket's data (read-modify-write, so the
// scorer's confidence and the dedup key survive) and the ticket transitions
// to confirmed. misfit-build flips the row to data.pred keeping prev_label,
// so a pick the scorer never made still lands exactly.
//
// The picked row is also frozen as a file object (new file per pick —
// re-picks never mutate) and named on the ticket, like Decide: export
// concatenates files, never translates columns. An out-of-vocabulary pick
// records without a file (today's behaviour); the row file for it can only
// be named, never rendered.
func (f Feed) RelabelTo(ctx context.Context, labelID string, labelIdx int) error {
	if f.C == nil {
		return fmt.Errorf("no ticket store is configured, so a relabel cannot be recorded")
	}
	l, ok, err := f.Fetch(ctx, labelID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("label %s resolves null — refusing to relabel a missing row", labelID)
	}
	set := l.TrainingSet
	if set == "" {
		set = "labels"
	}
	rowFile := ""
	if labelIdx >= 0 && labelIdx < len(ClassNames) {
		body, err := rowFileBytes(l, set, l.Scorer, ClassNames[labelIdx], true)
		if err != nil {
			return fmt.Errorf("rendering relabeled row for %s: %w", labelID, err)
		}
		name := rowFilename(body)
		if _, err := f.ensureRowFile(ctx, name, body); err != nil {
			return fmt.Errorf("storing relabeled row for %s: %w", labelID, err)
		}
		rowFile = name
	}
	var resp struct {
		Label *struct {
			Data map[string]any `json:"data"`
		} `json:"labelsByID"`
	}
	const q = `query($id: ID!) { labelsByID(id: $id) { data } }`
	if err := do(ctx, f.C, q, map[string]any{"id": labelID}, &resp); err != nil {
		return fmt.Errorf("reading label %s data: %w", labelID, err)
	}
	data := map[string]any{}
	if resp.Label != nil && resp.Label.Data != nil {
		for k, v := range resp.Label.Data {
			data[k] = v
		}
	}
	data["pred"] = float64(labelIdx)
	if rowFile != "" {
		data["row_file"] = rowFile
	}
	const m = `mutation($id: ID!, $in: LabelsUpdateInput!) { updateLabels(id: $id, input: $in) { id } }`
	var ack struct{}
	if err := do(ctx, f.C, m, map[string]any{"id": labelID, "in": map[string]any{"data": data}}, &ack); err != nil {
		return fmt.Errorf("recording picked label on %s: %w", labelID, err)
	}
	return f.Transition(ctx, labelID, StateConfirmed)
}

// Fetch loads one label by id with every column the panel renders: the
// before/after pair, both rivals, and the workflow state that decides
// whether actions are offered. A wrong-kind id resolves null — the caller
// falls back to the pushed anchor row rather than blanking.
func (f Feed) Fetch(ctx context.Context, id string) (Label, bool, error) {
	if f.C == nil {
		return Label{}, false, fmt.Errorf("no ticket store is configured, so label %q cannot be read", id)
	}
	states, err := f.stateNames(ctx)
	if err != nil {
		return Label{}, false, err
	}
	var resp struct {
		Label *struct {
			ID          string  `json:"id"`
			Title       string  `json:"title"`
			StateID     string  `json:"stateId"`
			Premise     string  `json:"premise"`
			Hypothesis  string  `json:"hypothesis"`
			StoredLabel string  `json:"storedLabel"`
			ModelLabel  string  `json:"modelLabel"`
			Confidence  float64 `json:"confidence"`
			Stratum     string  `json:"stratum"`
			Domain      string  `json:"domain"`
			Source      string  `json:"source"`
			TrainingSet string  `json:"trainingSet"`
			Scorer      string  `json:"scorer"`
			Family      string  `json:"family"`
			PairKind    string  `json:"pairKind"`
		} `json:"labelsByID"`
	}
	const q = `query($id: ID!) { labelsByID(id: $id) { id title stateId premise hypothesis storedLabel modelLabel confidence stratum domain source trainingSet scorer family pairKind } }`
	if err := do(ctx, f.C, q, map[string]any{"id": id}, &resp); err != nil {
		return Label{}, false, fmt.Errorf("reading label %s: %w", id, err)
	}
	if resp.Label == nil {
		return Label{}, false, nil
	}
	l := resp.Label
	return Label{
		ID: l.ID, Title: l.Title, State: states[l.StateID], StateID: l.StateID,
		Premise: l.Premise, Hypothesis: l.Hypothesis,
		Stored: strings.ToLower(l.StoredLabel), Model: strings.ToLower(l.ModelLabel),
		Confidence: l.Confidence, Stratum: l.Stratum, Domain: l.Domain,
		Source: l.Source, TrainingSet: l.TrainingSet, Scorer: l.Scorer,
		Family: l.Family, PairKind: l.PairKind,
	}, true, nil
}

// Transition drives the label's state machine to a named state.
//
// Every move this package makes is a human-actor transition in mci's
// workflow, which is exactly right — a person reviewing is what just
// decided. The plugin's own move (detected→auto_resolved) belongs to the
// reconciler and is never made from here.
func (f Feed) Transition(ctx context.Context, labelID, target string) error {
	if f.C == nil {
		return fmt.Errorf("no ticket store is configured, so %q cannot be recorded", target)
	}
	states, err := f.stateNames(ctx)
	if err != nil {
		return err
	}
	var id string
	for sid, name := range states {
		if name == target {
			id = sid
			break
		}
	}
	if id == "" {
		return fmt.Errorf("no %q state in the labels workflow — cannot record the answer", target)
	}
	var resp struct {
		Label struct {
			ID string `json:"id"`
		} `json:"updateLabels"`
	}
	const m = `mutation($id: ID!, $s: UUID!) { updateLabels(id: $id, input: {stateId: $s}) { id } }`
	if err := do(ctx, f.C, m, map[string]any{"id": labelID, "s": id}, &resp); err != nil {
		return fmt.Errorf("moving label %s to %s: %w", labelID, target, err)
	}
	return nil
}

// stateNames maps workflow state id → name for the labels kind.
func (f Feed) stateNames(ctx context.Context) (map[string]string, error) {
	var resp struct {
		States []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"workflowStates"`
	}
	const q = `query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name } }`
	if err := do(ctx, f.C, q, map[string]any{"k": TicketKind}, &resp); err != nil {
		return nil, fmt.Errorf("reading the labels workflow: %w", err)
	}
	if len(resp.States) == 0 {
		return nil, fmt.Errorf("the labels workflow has no states — is this server seeded?")
	}
	out := make(map[string]string, len(resp.States))
	for _, s := range resp.States {
		out[s.ID] = s.Name
	}
	return out, nil
}

func do(ctx context.Context, c *gql.Client, document string, vars map[string]any, out any) error {
	raw, err := c.Execute(ctx, document, vars)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}
