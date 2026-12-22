package runsfeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlpage"
	"example.com/garnish/app/trainingdata"
)

// Timeout bounds a sync against the ticket store: runs load on the path
// between opening the console and its chips going live, so an unreachable
// server must cost a moment, never a stall.
const Timeout = 10 * time.Second

// TicketKind is the workflow kind for training runs, as mci seeds it
// (lower-cased ticket block name, pinned by omni-side tests).
const TicketKind = "sfttrainings"

// Run is one SftTrainings row: filing identity (dataset file + base), the
// adopt floor, nullable stage outputs, and the workflow state the rail
// syncs to. Null means "stage not reached yet" — omni/schema/mci.dsl
// documents each column's stage — so outputs are pointers: nil is
// unreached, never zero.
type Run struct {
	ID                 string
	Title              string
	Dataset            string // training dataset FILE under train/, e.g. train_v4.jsonl
	Base               string
	OutDir             string
	MinClassAccuracy   float64
	Holdout            *string
	BaselineCompile    *float64
	BaselineScore      *float64
	TunedCompile       *float64
	TunedScore         *float64
	WorstClass         *string
	WorstClassAccuracy *float64
	// MisfitsOpen is nil until the stage counts the queue — never zero:
	// a null ticket field reads unmeasured, not "0 open".
	MisfitsOpen *int
	// TrainSet is the training file the next arm trains on (the dataset at
	// filing, the relabelled file after misfits); JobKey is the GPU-queue
	// key of the job in flight for the current state; BaselineEval and
	// TunedEval are the per-row eval files the pair McNemar reads. Each is
	// "" when the column is null — the driver records "no job in flight" as
	// the empty string too.
	TrainSet     string
	JobKey       string
	BaselineEval string
	TunedEval    string
	// Data is the side-channel jsonb: row-file hashes, gate history, driver
	// scratch. The keys this page reads are named beside DataFloat.
	Data        map[string]any
	Description string
	CreatedAt   time.Time
	StateID     string
	// StateName is the workflow state ("misfits", "comparing", …) — the
	// rail position. StateTurn is "human" or "computer" — the chip tone.
	StateName string
	StateTurn string
	// Done reports a terminal category: adopted or abandoned, either way
	// no longer moving.
	Done bool
}

// State is one workflow state of the runs kind.
type State struct {
	ID       string
	Name     string
	Turn     string
	Category string
}

// Feed reads runs over GraphQL.
//
// **invariant:** a Feed with a nil client READS as inert — Runs returns
// nothing — so pages keep their design samples with no server configured.
type Feed struct {
	C *gql.Client
}

// FromAppSettings returns a Feed for the configured omni server, or an
// inert one when no server is configured.
func FromAppSettings() Feed {
	cfg := appsettings.Load()
	if cfg.ServerURL == "" || cfg.DataToken() == "" {
		return Feed{}
	}
	c := gql.New(cfg.ServerURL, cfg.DataToken())
	c.HTTP = &http.Client{Timeout: Timeout}
	return Feed{C: c}
}

// Configured reports whether this Feed will talk to a server.
func (f Feed) Configured() bool { return f.C != nil }

// Runs returns every training run on the server, oldest first. The ticket's
// state table is small (one ticket per dataset+base pair); filtering and
// latest-wins happen client-side in LatestFor, so no filter literal can
// mistarget. Workflow states resolve through States, so each run carries the
// name the rail syncs to.
//
// The read is paged through gqlpage over every state of the runs workflow:
// the old unfiltered 1000-row sftTrainings read was silent when the table outgrew
// 1000, so runs a page was waiting on could simply be missing. A truncated
// read is reported on the error, never dropped quietly.
func (f Feed) Runs(ctx context.Context) ([]Run, error) {
	if f.C == nil {
		return nil, nil
	}
	states, err := f.States(ctx)
	if err != nil {
		return nil, err
	}
	ids, ok := gqlpage.StateIDsNamed(stateIDNames(states), nil)
	if !ok {
		return nil, nil // the workflow has no states at all
	}
	// `data` stays in the selection: the page reads gate history, provenance
	// stamps and budget numbers out of the side-channel (DataFloat and
	// friends), and the page size (DefaultPageSize, gqlpage) keeps a reply
	// well under the client's 8 MiB body cap even with large `data`.
	res, err := gqlpage.ReadAll(ctx, f.C, gqlpage.Read{
		Field: "sftTrainings",
		Fields: []string{
			"id", "title", "stateId", "dataset", "base", "outDir",
			"minClassAccuracy", "holdout", "baselineCompile", "baselineScore",
			"tunedCompile", "tunedScore", "worstClass", "worstClassAccuracy",
			"misfitsOpen", "trainSet", "jobKey", "baselineEval", "tunedEval",
			"data", "description", "createdAt",
		},
		StateIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("reading sftTrainings: %w", err)
	}
	if !res.Complete {
		return nil, fmt.Errorf("reading sftTrainings: only %d arrived before the %d-row safety net — the run feed is incomplete", res.RowsRead, gqlpage.DefaultMaxRows)
	}
	out := make([]Run, 0, res.RowsRead)
	for _, raw := range res.Rows {
		var r struct {
			ID                 string         `json:"id"`
			Title              string         `json:"title"`
			StateID            string         `json:"stateId"`
			Dataset            string         `json:"dataset"`
			Base               string         `json:"base"`
			OutDir             string         `json:"outDir"`
			MinClassAccuracy   float64        `json:"minClassAccuracy"`
			Holdout            *string        `json:"holdout"`
			BaselineCompile    *float64       `json:"baselineCompile"`
			BaselineScore      *float64       `json:"baselineScore"`
			TunedCompile       *float64       `json:"tunedCompile"`
			TunedScore         *float64       `json:"tunedScore"`
			WorstClass         *string        `json:"worstClass"`
			WorstClassAccuracy *float64       `json:"worstClassAccuracy"`
			MisfitsOpen        *int           `json:"misfitsOpen"`
			TrainSet           *string        `json:"trainSet"`
			JobKey             *string        `json:"jobKey"`
			BaselineEval       *string        `json:"baselineEval"`
			TunedEval          *string        `json:"tunedEval"`
			Data               map[string]any `json:"data"`
			Description        *string        `json:"description"`
			CreatedAt          string         `json:"createdAt"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, fmt.Errorf("decoding a run row: %w", err)
		}
		desc := ""
		if r.Description != nil {
			desc = *r.Description
		}
		st := states[r.StateID]
		out = append(out, Run{
			ID: r.ID, Title: r.Title, Dataset: r.Dataset, Base: r.Base,
			OutDir: r.OutDir, MinClassAccuracy: r.MinClassAccuracy,
			Holdout: r.Holdout, BaselineCompile: r.BaselineCompile,
			BaselineScore: r.BaselineScore, TunedCompile: r.TunedCompile,
			TunedScore: r.TunedScore, WorstClass: r.WorstClass,
			WorstClassAccuracy: r.WorstClassAccuracy,
			MisfitsOpen:        r.MisfitsOpen, TrainSet: deref0(r.TrainSet), JobKey: deref0(r.JobKey),
			BaselineEval: deref0(r.BaselineEval), TunedEval: deref0(r.TunedEval), Data: r.Data,
			Description: desc, CreatedAt: parseTime(r.CreatedAt),
			StateID: r.StateID, StateName: st.Name, StateTurn: st.Turn,
			Done: st.Category == "done",
		})
	}
	return out, nil
}

// stateIDNames flattens the resolved workflow states to an id → name map,
// the shape gqlpage.StateIDsNamed takes.
func stateIDNames(states map[string]State) map[string]string {
	out := make(map[string]string, len(states))
	for id, st := range states {
		out[id] = st.Name
	}
	return out
}

// States maps workflow state id to State for the runs kind.
func (f Feed) States(ctx context.Context) (map[string]State, error) {
	out := map[string]State{}
	if f.C == nil {
		return out, nil
	}
	var resp struct {
		States []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Turn     string `json:"turn"`
			Category string `json:"category"`
		} `json:"workflowStates"`
	}
	const q = `query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name turn category } }`
	raw, err := f.C.Execute(ctx, q, map[string]any{"k": TicketKind})
	if err != nil {
		return nil, fmt.Errorf("reading the sft workflow: %w", err)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decoding the sft workflow: %w", err)
	}
	for _, s := range resp.States {
		out[s.ID] = State{ID: s.ID, Name: s.Name, Turn: s.Turn, Category: s.Category}
	}
	return out, nil
}

// StateSpec is the kind's entry state, where a filed run starts.
const StateSpec = "spec"

// Transition drives a run's state machine to a named state — the human
// decisions on the rail (Accept spec, Adopt, Next arm, Withdraw). It writes
// the target state id alone with the kind's own update mutation
// (updateSftTrainings) as the signed-in user, so the server checks the
// edge, the caller and the guard and appends the TicketLog row itself. The
// state write carries no data: the server replaces a jsonb column whole,
// so anything the training driver writes between a read and a joint write
// would be lost — and Withdraw is offered from every running state, exactly
// when the driver is writing.
//
// reason is what the person said about the move ("" when nothing was
// asked); when given and the move succeeded, it is read back and written
// after the move in a second mutation, merged into the run's data under
// data.<target>.reason with every other key kept, which the withdrawn card
// reads. By then the run sits in a person-owned state and the driver has
// stopped acting on it, so nothing else writes data in between. When there
// is no reason nothing is read. A denial returns the server's refusal
// message, which the page shows in its status banner. When the move
// succeeded but the reason write did not, Transition returns a
// *ReasonNotSavedError: the move stands and the page reports the reason on
// its own.
func (f Feed) Transition(ctx context.Context, runID, target, reason string) error {
	if f.C == nil {
		return fmt.Errorf("no ticket store is configured, so %q cannot be recorded", target)
	}
	states, err := f.States(ctx)
	if err != nil {
		return err
	}
	var targetID string
	for id, st := range states {
		if st.Name == target {
			targetID = id
			break
		}
	}
	if targetID == "" {
		return fmt.Errorf("no %q state in the sft workflow — cannot record the move", target)
	}
	var resp struct {
		Row struct {
			ID string `json:"id"`
		} `json:"updateSftTrainings"`
	}
	const m = `mutation($id: ID!, $s: UUID!) { updateSftTrainings(id: $id, input: {stateId: $s}) { id } }`
	raw, err := f.C.Execute(ctx, m, map[string]any{"id": runID, "s": targetID})
	if err != nil {
		return refusal(err)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("decoding the move of run %s to %s: %w", runID, target, err)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil
	}
	data, err := f.runData(ctx, runID)
	if err != nil {
		return &ReasonNotSavedError{Err: refusal(err)}
	}
	merged := make(map[string]any, len(data)+1)
	for k, v := range data {
		merged[k] = v
	}
	sub := map[string]any{}
	if cur, ok := merged[target].(map[string]any); ok && cur != nil {
		for k, v := range cur {
			sub[k] = v
		}
	}
	sub["reason"] = reason
	merged[target] = sub
	const m2 = `mutation($id: ID!, $d: JSON) { updateSftTrainings(id: $id, input: {data: $d}) { id } }`
	raw2, err := f.C.Execute(ctx, m2, map[string]any{"id": runID, "d": merged})
	if err != nil {
		return &ReasonNotSavedError{Err: refusal(err)}
	}
	var resp2 struct {
		Row struct {
			ID string `json:"id"`
		} `json:"updateSftTrainings"`
	}
	if err := json.Unmarshal(raw2, &resp2); err != nil {
		return &ReasonNotSavedError{Err: fmt.Errorf("decoding the reason of run %s: %w", runID, err)}
	}
	return nil
}

// ReasonNotSavedError reports that the move succeeded but the reason write
// after it did not: the run is in its new state and only the reason is
// missing. The page shows its message in the status banner and still
// reloads, rather than reporting a failed move.
type ReasonNotSavedError struct {
	Err error
}

func (e *ReasonNotSavedError) Error() string {
	return fmt.Sprintf("Withdrawn, but the reason was not saved: %v", e.Err)
}

func (e *ReasonNotSavedError) Unwrap() error { return e.Err }

// refusal returns the server's refusal message verbatim: the GraphQL layer
// prefixes it with "graphql: ", but the banner shows what the server said,
// the way the owner denial showed before it.
func refusal(err error) error {
	var gqlErr *gql.GraphQLError
	if errors.As(err, &gqlErr) {
		return errors.New(gqlErr.Message)
	}
	return err
}

// runData reads a run's side-channel data by id, or nil when the row
// carries none. A missing row is an error: there is nothing to move.
func (f Feed) runData(ctx context.Context, runID string) (map[string]any, error) {
	var resp struct {
		Run *struct {
			Data map[string]any `json:"data"`
		} `json:"sftTrainingsByID"`
	}
	const q = `query($id: ID!) { sftTrainingsByID(id: $id) { data } }`
	raw, err := f.C.Execute(ctx, q, map[string]any{"id": runID})
	if err != nil {
		return nil, fmt.Errorf("reading run %s: %w", runID, err)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decoding run %s: %w", runID, err)
	}
	if resp.Run == nil {
		return nil, fmt.Errorf("run %s not found", runID)
	}
	return resp.Run.Data, nil
}

// Title is the deterministic ticket title a run is filed under: one ticket
// per dataset and base, so a retried run shares it.
func Title(dataset, base string) string {
	return fmt.Sprintf("SFT %s on %s", dataset, base)
}

// File files a new run as an SftTrainings ticket in the kind's entry state
// (spec), titled "SFT <dataset> on <base>" so refiling the same dataset and
// base dedups the way `training sft file` does: a second filing returns an error
// naming the collision instead of stacking a ticket. Identity columns
// travel as columns (bindable); floor is the adopt bar the adopting→done
// guard enforces, and 0 leaves the schema default (0.80). It returns the
// new ticket's id.
func (f Feed) File(ctx context.Context, dataset, base, outDir string, floor float64) (string, error) {
	if f.C == nil {
		return "", errors.New("no ticket store is configured, so a run cannot be filed")
	}
	if dataset == "" || base == "" || outDir == "" {
		return "", errors.New("a run needs a dataset file, a base model, and an out dir")
	}
	title := Title(dataset, base)
	var found struct {
		Rows []struct {
			ID string `json:"id"`
		} `json:"sftTrainings"`
	}
	raw, err := f.C.Execute(ctx, `query($n: String!) { sftTrainings(filter: {title: {_eq: $n}}) { id } }`, map[string]any{"n": title})
	if err != nil {
		return "", fmt.Errorf("checking for an existing run titled %q: %w", title, err)
	}
	if err := json.Unmarshal(raw, &found); err != nil {
		return "", fmt.Errorf("decoding the existing-run check: %w", err)
	}
	if len(found.Rows) > 0 {
		return "", fmt.Errorf("an SFT training ticket titled %q is already on the board", title)
	}
	states, err := f.States(ctx)
	if err != nil {
		return "", err
	}
	stateID := ""
	for id, st := range states {
		if st.Name == StateSpec {
			stateID = id
		}
	}
	if stateID == "" {
		return "", fmt.Errorf("the sft workflow has no %q state, so a run cannot be filed", StateSpec)
	}
	group, err := f.firstGroup(ctx)
	if err != nil {
		return "", err
	}
	owner, err := f.firstHuman(ctx)
	if err != nil {
		return "", err
	}
	in := map[string]any{
		"groupId": group, "title": title, "ownerUserId": owner, "stateId": stateID,
		"dataset": dataset, "base": base, "outDir": outDir,
		"description": fmt.Sprintf("SFT run: dataset %s, base %s, out %s. Tracked through the SftTrainings kind workflow (spec → done).", dataset, base, outDir),
	}
	if floor != 0 {
		in["minClassAccuracy"] = floor
	}
	var created struct {
		Row struct {
			ID string `json:"id"`
		} `json:"createSftTrainings"`
	}
	raw, err = f.C.Execute(ctx, `mutation($in: SftTrainingsCreateInput!) { createSftTrainings(input: $in) { id } }`, map[string]any{"in": in})
	if err != nil {
		return "", fmt.Errorf("filing run %q: %w", title, err)
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return "", fmt.Errorf("decoding the filed run %q: %w", title, err)
	}
	if created.Row.ID == "" {
		return "", fmt.Errorf("filing run %q: no id came back", title)
	}
	return created.Row.ID, nil
}

// firstGroup returns the first group on the server, the group a filed run
// belongs to (the same convention as the make-ticket intake).
func (f Feed) firstGroup(ctx context.Context) (string, error) {
	raw, err := f.C.Execute(ctx, `{ groups { id } }`, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decoding groups: %w", err)
	}
	if len(resp.Groups) == 0 {
		return "", errors.New("no group on the server to file the run under")
	}
	return resp.Groups[0].ID, nil
}

// firstHuman returns the first HUMAN user, the owner a filed run is
// attributed to.
func (f Feed) firstHuman(ctx context.Context) (string, error) {
	raw, err := f.C.Execute(ctx, `{ users { id kind } }`, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Users []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decoding users: %w", err)
	}
	for _, u := range resp.Users {
		if u.Kind == "human" {
			return u.ID, nil
		}
	}
	return "", errors.New("no HUMAN user on the server to own the run as")
}

// RailOrder is the kind's workflow states in rail order, as mci seeds them
// (internal/vocab sftTrainingKinds): the entry state first, the two human
// exits last. The Stepper's steps follow it.
var RailOrder = []string{
	"spec", "planning", "generating", "holdout", "baseline", "budget", "training",
	"mining", "misfits", "comparing", "adopting", "done", "withdrawn",
}

// RailIndex is a state's position on the rail, or -1 for a state the rail
// does not name.
func RailIndex(state string) int {
	for i, s := range RailOrder {
		if s == state {
			return i
		}
	}
	return -1
}

// RailStates orders the kind's states for the rail: RailOrder first, then
// any state the server carries beyond it, by name.
func RailStates(states map[string]State) []State {
	out := make([]State, 0, len(states))
	for _, st := range states {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := RailIndex(out[i].Name), RailIndex(out[j].Name)
		switch {
		case ri >= 0 && rj >= 0:
			return ri < rj
		case ri >= 0:
			return true
		case rj >= 0:
			return false
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Rail returns the kind's workflow states in rail order.
func (f Feed) Rail(ctx context.Context) ([]State, error) {
	states, err := f.States(ctx)
	if err != nil {
		return nil, err
	}
	return RailStates(states), nil
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// LatestFor returns the newest run filed for one dataset. The ticket's
// dataset is the train FILE (omni/schema/mci.dsl: "Training dataset file
// under train/"), so the file join comes first; the name fallback covers
// dynamic datasets and runs filed by use-name. Newest wins by CreatedAt;
// undated rows sort before dated ones, never ahead.
func LatestFor(runs []Run, ds trainingdata.Dataset) (Run, bool) {
	var best Run
	found := false
	for _, r := range runs {
		if r.Dataset != ds.TrainFile && r.Dataset != ds.Name {
			continue
		}
		if !found || r.CreatedAt.After(best.CreatedAt) {
			best, found = r, true
		}
	}
	return best, found
}

// Stage derives a run's pipeline stage from its null pattern — the schema
// documents each column's stage ("null until split/baseline/comparing"),
// so the nulls ARE the state machine. INFERENCE, flagged: stage names
// follow the live Training page's stepper vocabulary; confirm against a
// running pipeline before treating them as canonical.
func Stage(r Run) string {
	switch {
	case r.TunedScore != nil:
		return "comparing"
	case r.MisfitsOpen != nil && *r.MisfitsOpen > 0:
		return "misfits · gate"
	case r.BaselineScore != nil:
		return "baseline"
	case r.Holdout != nil:
		return "holdout"
	default:
		return "filed"
	}
}

// AdoptBlocked evaluates the adopt guard (mci vocab guardSFTAdopt): the
// tuned model clears both the overall mean (>= 0.85) and every class
// (>= 0.80 static floor, v1 — promotion-vs-incumbent comparison is the
// scheduled follow-up). It reports the failing class, named, exactly as
// the guard does. A run with no verdict yet reads blocked: nothing
// measured, nothing adopted.
func AdoptBlocked(r Run) (blocked bool, reason string) {
	if r.WorstClassAccuracy == nil || *r.WorstClassAccuracy < 0.80 {
		worst := "—"
		if r.WorstClass != nil && *r.WorstClass != "" {
			worst = *r.WorstClass
		}
		floor := 0.80
		return true, fmt.Sprintf("%s at %.2f against a floor of %.2f", worst, deref(r.WorstClassAccuracy), floor)
	}
	if r.TunedScore == nil || *r.TunedScore < 0.85 {
		return true, fmt.Sprintf("mean score %.2f below 0.85", deref(r.TunedScore))
	}
	return false, ""
}

func deref0(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func deref(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

// RecordFields are the record columns a run's record scope selects: every
// column the step cards read, plus the workflow state through its relation
// (state.name, state.turn, state.category are what the rail and the state
// chip read).
var RecordFields = []string{
	"title", "dataset", "base", "outDir", "minClassAccuracy", "holdout",
	"baselineCompile", "baselineScore", "tunedCompile", "tunedScore",
	"worstClass", "worstClassAccuracy", "misfitsOpen",
	"trainSet", "jobKey", "baselineEval", "tunedEval",
	"description", "data", "createdAt", "stateId",
	"state.name", "state.turn", "state.category",
}

// RunFromRow reads a run from one record row (the shape a record scope
// holds: json-decoded, numbers as float64, the state as a nested map). A
// missing or null column reads as the zero value of its pointer or string,
// never as a measured zero.
func RunFromRow(row map[string]any) Run {
	if row == nil {
		return Run{}
	}
	r := Run{
		ID:               rowString(row, "id"),
		Title:            rowString(row, "title"),
		Dataset:          rowString(row, "dataset"),
		Base:             rowString(row, "base"),
		OutDir:           rowString(row, "outDir"),
		Holdout:          rowStringPtr(row, "holdout"),
		BaselineCompile:  rowFloatPtr(row, "baselineCompile"),
		BaselineScore:    rowFloatPtr(row, "baselineScore"),
		TunedCompile:     rowFloatPtr(row, "tunedCompile"),
		TunedScore:       rowFloatPtr(row, "tunedScore"),
		WorstClass:       rowStringPtr(row, "worstClass"),
		TrainSet:         rowString(row, "trainSet"),
		JobKey:           rowString(row, "jobKey"),
		BaselineEval:     rowString(row, "baselineEval"),
		TunedEval:        rowString(row, "tunedEval"),
		Description:      rowString(row, "description"),
		CreatedAt:        parseTime(rowString(row, "createdAt")),
		StateID:          rowString(row, "stateId"),
		MinClassAccuracy: 0.80,
	}
	if v := rowFloatPtr(row, "minClassAccuracy"); v != nil {
		r.MinClassAccuracy = *v
	}
	r.WorstClassAccuracy = rowFloatPtr(row, "worstClassAccuracy")
	if v := rowFloatPtr(row, "misfitsOpen"); v != nil {
		n := int(*v)
		r.MisfitsOpen = &n
	}
	if d, ok := row["data"].(map[string]any); ok {
		r.Data = d
	}
	if st, ok := row["state"].(map[string]any); ok {
		r.StateName = rowString(st, "name")
		r.StateTurn = rowString(st, "turn")
		r.Done = rowString(st, "category") == "done"
	}
	return r
}

func rowString(row map[string]any, key string) string {
	s, _ := row[key].(string)
	return s
}

func rowStringPtr(row map[string]any, key string) *string {
	if s, ok := row[key].(string); ok {
		return &s
	}
	return nil
}

func rowFloatPtr(row map[string]any, key string) *float64 {
	switch v := row[key].(type) {
	case float64:
		return &v
	case string:
		// Decimal columns may arrive as strings; an unparseable one is absent.
		var f float64
		if _, err := fmt.Sscanf(v, "%g", &f); err == nil {
			return &f
		}
	}
	return nil
}

// dataAt walks the side-channel by key path; nil when any step is absent.
func (r Run) dataAt(path ...string) any {
	var cur any = r.Data
	for _, k := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[k]
	}
	return cur
}

// DataFloat reads a number from the side-channel at a key path, nil when
// absent. The driver-written keys this page reads: mcnemar.p,
// mcnemar.discordant, mcnemar.adopt, plan.gpu_hours_cap, plan.train_quota,
// plan.holdout_quota, gpu_hours,
// budget.separating, budget.unmatched, withdrawn.reason,
// training.step, training.steps, training.epoch, training.epochs,
// training.loss. Until the driver writes a key its line reads "—".
func (r Run) DataFloat(path ...string) *float64 {
	switch v := r.dataAt(path...).(type) {
	case float64:
		return &v
	case int:
		f := float64(v)
		return &f
	}
	return nil
}

// DataBool reads a boolean from the side-channel at a key path, nil when
// absent.
func (r Run) DataBool(path ...string) *bool {
	if v, ok := r.dataAt(path...).(bool); ok {
		return &v
	}
	return nil
}

// DataString reads a string from the side-channel at a key path, "" when
// absent.
func (r Run) DataString(path ...string) string {
	s, _ := r.dataAt(path...).(string)
	return s
}

// Reached reports whether the run has got as far as a rail state, from its
// workflow state. The mining route is reached only while the run is in it
// (a run past it either took the route or skipped it, and the ticket does
// not say which), and withdrawn only when the run is withdrawn. A withdrawn
// run reaches the states its recorded outputs show it passed through.
func (r Run) Reached(state string) bool {
	idx := RailIndex(state)
	if idx < 0 {
		return false
	}
	switch state {
	case "withdrawn":
		return r.StateName == "withdrawn"
	case "mining":
		return r.StateName == "mining"
	}
	at := RailIndex(r.StateName)
	if r.StateName == "withdrawn" {
		at = r.farthestRecorded()
	}
	return at >= 0 && idx <= at
}

// farthestRecorded is the last rail position a withdrawn run's recorded
// outputs prove it reached: the nulls are the stage record, so a run with a
// tuned score reached comparing, one with a baseline reached baseline, and
// one with a holdout file reached holdout. A run with none recorded reached
// only the spec.
func (r Run) farthestRecorded() int {
	switch {
	case r.TunedScore != nil:
		return RailIndex("comparing")
	case r.MisfitsOpen != nil:
		return RailIndex("misfits")
	case r.BaselineScore != nil:
		return RailIndex("baseline")
	case r.Holdout != nil:
		return RailIndex("holdout")
	}
	return RailIndex("spec")
}

// InFlight counts runs with no tuned score yet.
func InFlight(runs []Run) int {
	n := 0
	for _, r := range runs {
		if r.TunedScore == nil {
			n++
		}
	}
	return n
}
