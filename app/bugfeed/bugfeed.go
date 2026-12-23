// Package bugfeed reads bugs from the ticket store and sends decisions back, so
// a bug opened in mci shows up on the designer's bugs page.
//
// It is the bridge between two things that were each complete and unconnected:
// mci files Bug tickets and drives them through a workflow, and garnish's
// fixset queue drives the badges. Without this package a bug reaches the queue
// only if a person writes JSON by hand.
//
// # Where a bug's component comes from
//
// Component, repo, and file_path are typed columns on Bugs, mirroring
// Requirements.component so both kinds filter the same way over the same
// vocabulary — glimmer's generated catalogsnapshot. They were jsonb keys until
// it became clear that a cross-repo contract in a side-channel is one a typo
// breaks in silence: the bug arrives with an empty component and never badges
// anything, with no error anywhere.
//
// The side-channel keeps what genuinely has no fixed shape: `rule` and
// `message` (a conformance rule name means nothing to a visual finding) and
// `patch` (workflow output, overwritten on every re-propose, not bug identity).
//
// Columns are read with a data fallback for bugs filed before the migration.
// Once the backfill has run everywhere, orData and the fallback should go —
//
//	UPDATE bugs_data SET component = data->>'component' WHERE component IS NULL;
//
// TestBugData_ReadsTheTypedColumns and TestBugData_FallsBackToPreMigrationRows
// pin both halves.
//
// # Which bugs become what
//
// The workflow state decides the face a bug wears on the bugs page:
//
//	needs_answer → a question. The triage model could not decide and posted
//	               numbered questions on the ticket. A person answers in a
//	               comment and moves the bug on: Answered, or confirmed or
//	               dismissed.
//	fix_proposed → a fix. A commit exists and passed mci's build+test gate, so
//	               the designer can build it and show before/after.
//	applied      → a fix waiting for a person's Verify. Bugs a check defines
//	               close themselves, so what rests here is a bug a person filed
//	               or one whose check still fails.
//
// `detected` is the triage model's queue, not a person's turn, so it is not
// shown. Every other state is somebody else's turn and is not shown either.
//
// # No local mirror
//
// This package reads and writes the ticket store directly. It used to fold the
// server's bugs into a local queue and push decisions back on a later launch,
// which meant two copies of the same state and a merge to reconcile them — and
// that merge was the loop's richest source of bugs, up to and including asking
// someone the same question they had just answered.
//
// The cost of having one copy is that a decision needs a reachable server. That
// is a real cost and it is paid loudly: every write reports failure rather than
// accepting something it cannot record.
//
// **invariant:** a write either reaches the ticket store or reports that it did
// not — this package never accepts a decision it cannot record.
package bugfeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/fixset"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlpage"
)

// Workflow states this package acts on. They are mci's, seeded by its vocab
// package; naming them here rather than discovering them keeps the mapping to
// suggestion-or-fix explicit and reviewable.
const (
	// StateDetected is the triage model's queue. Only the mutant preview reads it.
	StateDetected    = "detected"
	StateNeedsAnswer = "needs_answer"
	StateApplied     = "applied"
	StateFixProposed = "fix_proposed"
	StateConfirmed   = "confirmed"
	StateDismissed   = "dismissed"
	// The two terminals of a fix review. Neither is "done": an approved fix
	// still has to be applied and then verified, and changes_requested is a
	// bug that is still real with its fix sent back.
	StateFixApproved      = "fix_approved"
	StateChangesRequested = "changes_requested"
)

// TicketKind is the workflow the bug states belong to, as mci seeds them.
//
// It is "bugs", plural, because that is mci's tickets.KindBugs — the value
// EnsureKindState writes into ticket_kind. It read "bug" until 2026-08-29,
// which made every state lookup return nothing on a correctly seeded server
// and surface as "the bug workflow has no states — is this server seeded?".
// The server was seeded; the two repos simply disagreed by one character.
const TicketKind = "bugs"

// Timeout bounds a sync against the ticket store. It is short on purpose: this
// runs on the path between pressing a key and the designer reopening, so an
// unreachable server must cost a moment and a printed line, never a stall.
const Timeout = 5 * time.Second

// FromAppSettings returns a Feed for the configured omni server, or an inert one
// when no server is configured. The open project's binding wins over the
// global ServerURL, so a project switch retargets the feed.
//
// An unconfigured install is the ordinary case, not a misconfiguration: someone
// reviewing on a plane has a local queue and no server, and the loop is supposed
// to work for them. Only the absence of a token makes it inert — an endpoint
// with no bearer would spend the timeout on every rebuild to be told no.
func FromAppSettings() Feed {
	cfg := appsettings.Load()
	url := gql.CurrentServerURL()
	if url == "" || cfg.DataToken() == "" {
		return Feed{}
	}
	c := gql.New(url, cfg.DataToken())
	c.HTTP = &http.Client{Timeout: Timeout}
	return Feed{C: c}
}

// Configured reports whether this Feed will talk to a server.
func (f Feed) Configured() bool { return f.C != nil }

// Bug is one open bug in a state the designer can act on, flattened to the
// fields the review loop needs.
type Bug struct {
	ID        string
	Title     string
	State     string
	Component string
	Repo      string
	Path      string
	Rule      string
	Patch     string
	// SHA is the commit the proposed fix lives on, recorded by the producer.
	// A review build materializes file contents from it (see
	// app/fixgraft), and an approval lands those contents.
	SHA string
	// Files is the fix as CONTENT, when the producer records it that way: what
	// each touched file should contain, and what it contained when drafted. It
	// supersedes SHA, and a fix carrying it needs no shared object database — so
	// the producer no longer has to be the same machine as the reviewer.
	Files []fixset.File
	// Scene is the widget-state name the finding was seen in, from the
	// producer's shot list. It is what lets the review preview show the widget
	// as the finding saw it rather than in its default state.
	Scene string
	// Shots is the producer's full shot list (data.shots). Guards on
	// visual evidence read it; Scene above is just the first name.
	Shots []string
}

// Feed reads and writes bugs over GraphQL.
//
// **invariant:** a Feed with a nil client READS as inert — Open returns nothing
// — but every WRITE reports that it could not happen.
//
// The asymmetry is the point, and it changed when the local queue went away.
// An answer used to be safe to accept with no server because it waited in the
// queue for one; now the ticket store is the only place a decision can live, so
// silently accepting one would lose it. Reading nothing is honest (there is
// nothing to read); accepting a decision you cannot record is not.
type Feed struct {
	C *gql.Client
}

// Open returns the bugs the designer should show: those in needs_answer,
// fix_proposed and applied, the states that are a person's turn.
//
// The read is state-filtered and paged through gqlpage: the wanted state
// names resolve to ids first (through the workflow lookup the feed already
// had), the server sends only the rows in those states, and every matching
// row arrives — the old unfiltered 1000-row bugs read was silent when the table
// outgrew 1000, so rows the user was waiting on could simply be missing.
// A truncated read (MaxRows reached) is reported on the error, never
// dropped quietly.
func (f Feed) Open(ctx context.Context) ([]Bug, error) {
	if f.C == nil {
		return nil, nil
	}
	states, err := f.stateNames(ctx)
	if err != nil {
		return nil, err
	}
	ids, ok := gqlpage.StateIDsNamed(states, []string{StateNeedsAnswer, StateFixProposed, StateApplied})
	if !ok {
		return nil, nil // the workflow seeded none of the states a person's turn
	}
	// Only the columns the review loop reads. `data` stays in the selection:
	// rule, patch, fixSha, the shot list and the content-form fix all live in
	// the side-channel for rows filed before the typed columns existed, and
	// the page size (DefaultPageSize, gqlpage) keeps a reply well under the
	// client's 8 MiB body cap even with large `data`.
	res, err := gqlpage.ReadAll(ctx, f.C, gqlpage.Read{
		Field:    "bugs",
		Fields:   []string{"id", "title", "stateId", "component", "repo", "filePath", "data"},
		StateIDs: ids,
	})
	if err != nil {
		return nil, fmt.Errorf("reading bugs: %w", err)
	}
	if !res.Complete {
		return nil, fmt.Errorf("reading bugs: only %d of the queue arrived before the %d-row safety net — the bug feed is incomplete", res.RowsRead, gqlpage.DefaultMaxRows)
	}
	var out []Bug
	for _, raw := range res.Rows {
		var b struct {
			ID        string         `json:"id"`
			Title     string         `json:"title"`
			StateID   string         `json:"stateId"`
			Component string         `json:"component"`
			Repo      string         `json:"repo"`
			FilePath  string         `json:"filePath"`
			Data      map[string]any `json:"data"`
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, fmt.Errorf("decoding a bug row: %w", err)
		}
		// The server filtered by state, so every row is in a wanted state;
		// the name is still resolved here because the Bug carries it.
		state := states[b.StateID]
		out = append(out, Bug{
			ID:    b.ID,
			Title: b.Title,
			State: state,
			// The three contract fields are typed columns. The data fallback is
			// for bugs filed before those columns existed; drop it once the
			// backfill has run everywhere (see the package doc).
			Component: orData(b.Component, b.Data, "component"),
			Repo:      orData(b.Repo, b.Data, "repo"),
			Path:      orData(b.FilePath, b.Data, "path"),
			// Per-source metadata and workflow output stay in the side-channel
			// on purpose: a rule name means nothing to a non-conformance
			// finding, and a patch is overwritten on every re-propose.
			Rule:  str(b.Data, "rule"),
			Patch: str(b.Data, "patch"),
			SHA:   str(b.Data, "fixSha"),
			Scene: firstScene(b.Data),
			Shots: shotList(b.Data),
			Files: fixFiles(b.Data),
		})
	}
	return out, nil
}

// Transition drives the bug's state machine to a named state.
//
// Every move this package makes is a human-actor transition in mci's workflow,
// which is exactly right — a person in the designer is what just decided. The
// AI's own moves (confirmed→fix_proposed, fix_approved→applied) belong to the
// worker and are never made from here.
//
// The write goes straight to the ticket store as the signed-in user: one
// updateBugs write of stateId. The server checks the edge and the guard and
// its message is the error. There is deliberately no local outbox: an answer
// used to be queued here and pushed on a later launch, which meant the queue
// and the store could disagree about what a person had already decided, and
// reconciling them was the loop's richest source of bugs — up to and
// including asking someone the same question they had just answered. One
// source of truth costs a reachable server, and says so when there isn't one.
func (f Feed) Transition(ctx context.Context, bugID, target string) error {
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
		return fmt.Errorf("no %q state in the bug workflow — cannot record the answer", target)
	}
	var resp struct {
		Bug struct {
			ID string `json:"id"`
		} `json:"updateBugs"`
	}
	const m = `mutation($id: ID!, $s: UUID!) { updateBugs(id: $id, input: {stateId: $s}) { id } }`
	if err := do(ctx, f.C, m, map[string]any{"id": bugID, "s": id}, &resp); err != nil {
		return refusal(err)
	}
	return nil
}

// Answer records a human's yes or no to a question about a bug in needs_answer: yes
// confirms it as real and queues the AI to draft a fix, no dismisses it.
func (f Feed) Answer(ctx context.Context, bugID string, yes bool) error {
	if yes {
		return f.Transition(ctx, bugID, StateConfirmed)
	}
	return f.Transition(ctx, bugID, StateDismissed)
}

// Decide records a human's verdict on a PROPOSED fix: keeping approves it for
// the worker to apply, dropping sends it back with the finding still open.
//
// Neither terminal is "done". A kept fix still has to be applied and then
// verified, and a dropped one is a bug that is still real — which is why drop
// lands in changes_requested rather than dismissed.
func (f Feed) Decide(ctx context.Context, bugID string, keep bool) error {
	if keep {
		return f.Transition(ctx, bugID, StateFixApproved)
	}
	return f.Transition(ctx, bugID, StateChangesRequested)
}

// stateNames maps workflow state id → name for the bug kind.
func (f Feed) stateNames(ctx context.Context) (map[string]string, error) {
	var resp struct {
		States []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"workflowStates"`
	}
	const q = `query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name } }`
	if err := do(ctx, f.C, q, map[string]any{"k": TicketKind}, &resp); err != nil {
		return nil, fmt.Errorf("reading the bug workflow: %w", err)
	}
	if len(resp.States) == 0 {
		return nil, fmt.Errorf("the bug workflow has no states — is this server seeded?")
	}
	out := make(map[string]string, len(resp.States))
	for _, s := range resp.States {
		out[s.ID] = s.Name
	}
	return out, nil
}

// Waiting counts the bugs that wait on a person: questions are those in
// needs_answer, verifies are those in applied.
func Waiting(bugs []Bug) (questions, verifies int) {
	for _, b := range bugs {
		switch b.State {
		case StateNeedsAnswer:
			questions++
		case StateApplied:
			verifies++
		}
	}
	return questions, verifies
}

func Question(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return "Is something wrong here?"
	}
	if strings.HasSuffix(t, "?") {
		return t
	}
	return t + "?"
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// firstScene reads the producer's shot list and returns the first name. The
// audit records every shot a widget has; the first is the one its report and
// ticket already name, and one configured state is what the preview can show.
func firstScene(data map[string]any) string {
	shots, _ := data["shots"].([]any)
	for _, s := range shots {
		if name, _ := s.(string); name != "" {
			return name
		}
	}
	return ""
}

// shotList reads the producer's full shot list. Tolerates a missing or
// malformed entry by returning nothing — same contract as fixFiles.
func shotList(data map[string]any) []string {
	raw, ok := data["shots"].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, s := range raw {
		if name, _ := s.(string); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// fixFiles reads the content form of a proposed fix out of the side-channel.
//
// It tolerates a missing or malformed entry by returning nothing rather than by
// failing: a producer mid-write, or one still on the commit transport, must
// leave the rest of the queue readable. A fix with neither files nor a commit
// can still be READ on the ticket; it just cannot be built.
func fixFiles(data map[string]any) []fixset.File {
	raw, ok := data["files"]
	if !ok {
		return nil
	}
	// Re-encoded and decoded into the typed shape rather than walked by hand, so
	// there is one place to change when the shape does and no silent field drops.
	blob, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var files []fixset.File
	if err := json.Unmarshal(blob, &files); err != nil {
		return nil
	}
	var out []fixset.File
	for _, f := range files {
		if f.Path != "" {
			out = append(out, f)
		}
	}
	return out
}

// orData prefers a typed column, falling back to the side-channel key the same
// value used to live under. Bugs filed before those columns existed carry it
// only in data; once the backfill has run, this fallback is dead and should go.
func orData(column string, data map[string]any, key string) string {
	if column != "" {
		return column
	}
	return str(data, key)
}

// refusal returns the server's refusal message verbatim: the GraphQL layer
// prefixes it with "graphql: ", but the banner shows what the server said.
func refusal(err error) error {
	var gqlErr *gql.GraphQLError
	if errors.As(err, &gqlErr) {
		return errors.New(gqlErr.Message)
	}
	return err
}

// do runs a document and unmarshals the data payload into out.
func do(ctx context.Context, c *gql.Client, document string, vars map[string]any, out any) error {
	raw, err := c.Execute(ctx, document, vars)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}
