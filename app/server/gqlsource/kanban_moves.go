package gqlsource

import (
	"context"
	"sync"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// KanbanMoveError is one refused board move: the card, its title for the
// report, and the refusal the update returned.
type KanbanMoveError struct {
	Card  data.Key
	Title string
	Err   error
}

// KanbanTransitionMoves drives a board's moves through workflow
// transitions: each card may move only along the human edges out of its
// current state. A move is an ordinary update of the row's stateId; omni
// checks the edge, the roles and the guard, and refuses with a message.
//
// MoveTargets lists one target per legal edge; MoveCard writes stateId
// and reports through done; Warm preloads the transitions for the states
// the held rows are in, so the first drag of a card finds its moves
// loaded. Refusals queue until Poll publishes them on the UI goroutine
// through SubscribeMoveError.
//
// **invariant:** MoveCard calls done exactly once per call, with ok=false
// on a refused write.
// **invariant:** every queued refusal reaches every SubscribeMoveError
// subscriber exactly once, from Poll on the UI goroutine.
type KanbanTransitionMoves struct {
	cards       *KanbanAdapter
	transitions *TransitionOptions
	update      func(ctx context.Context, id string, fields map[string]any) error

	mu        sync.Mutex
	pending   []KanbanMoveError
	subs      map[int]func(KanbanMoveError)
	nextSub   int
	unsubRows func()
}

// NewKanbanTransitionMoves builds a move guide over the adapter's held
// cards and the transitions cache. update writes fields on the row id
// (typically src.Update closing over the board's own query source). After
// every adapter reload the moves object warms the transitions for the
// states the held rows are in.
func NewKanbanTransitionMoves(cards *KanbanAdapter, transitions *TransitionOptions, update func(ctx context.Context, id string, fields map[string]any) error) *KanbanTransitionMoves {
	m := &KanbanTransitionMoves{cards: cards, transitions: transitions, update: update, subs: map[int]func(KanbanMoveError){}}
	m.unsubRows = cards.Changes().Subscribe(func(c data.Change[inputs.KanbanCard]) {
		if c.Kind == data.ChangeReload {
			m.Warm()
		}
	})
	return m
}

// MoveTargets lists where card may move now: one target per legal human
// edge out of the card's current state, in the transitions' order. ID is
// the target state id, Value the target state name (what a lane
// collects), and Label the verb, an arrow and the state label. It returns
// nil for an unknown card, a card with no state, or while the card's
// transitions still load — then nothing accepts the drag.
func (m *KanbanTransitionMoves) MoveTargets(card data.Key) []inputs.KanbanMoveTarget {
	record, ok := m.cards.Record(card)
	if !ok {
		return nil
	}
	stateID := FormatRecordValue(record, "stateId")
	if stateID == "" {
		return nil
	}
	targets := m.transitions.Targets(stateID)
	if len(targets) == 0 {
		return nil
	}
	// A card with a `_access` answer is offered only the moves in its
	// record's `moves`; a record with no answer keeps every legal edge.
	if acc, ok := AccessOf(record); ok {
		allowed := map[string]bool{}
		for _, mv := range acc.Moves {
			allowed[mv] = true
		}
		filtered := targets[:0]
		for _, tg := range targets {
			if allowed[tg.StateID] {
				filtered = append(filtered, tg)
			}
		}
		targets = filtered
	}
	if len(targets) == 0 {
		return nil
	}
	out := make([]inputs.KanbanMoveTarget, 0, len(targets))
	for _, tg := range targets {
		label := tg.Verb + " → " + StateLabel(tg.StateName)
		if tg.Verb == "" {
			label = StateLabel(tg.StateName)
		}
		out = append(out, inputs.KanbanMoveTarget{
			ID:    data.Key(tg.StateID),
			Value: data.Key(tg.StateName),
			Label: label,
		})
	}
	return out
}

// MoveCard persists the drop — writing the target's state id to the row's
// stateId — and reports through done exactly once. A refused write queues
// one KanbanMoveError, published from Poll.
func (m *KanbanTransitionMoves) MoveCard(card data.Key, target inputs.KanbanMoveTarget, _ int, done func(ok bool)) {
	go func() {
		err := m.update(context.Background(), string(card), map[string]any{"stateId": string(target.ID)})
		if err != nil {
			title := ""
			if record, ok := m.cards.Record(card); ok {
				title = FormatRecordValue(record, titleFieldOf(m.cards))
			}
			m.mu.Lock()
			m.pending = append(m.pending, KanbanMoveError{Card: card, Title: title, Err: err})
			m.mu.Unlock()
			done(false)
			return
		}
		done(true)
	}()
}

// titleFieldOf reads the adapter's title field for error titles.
func titleFieldOf(a *KanbanAdapter) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mapping.TitleField
}

// Warm asks transitions.For for every distinct stateId among the
// adapter's held rows, so the first drag of a card finds its moves
// loaded. The moves object calls it after each adapter reload.
func (m *KanbanTransitionMoves) Warm() {
	seen := map[string]bool{}
	for _, id := range m.heldStateIDs() {
		if seen[id] {
			continue
		}
		seen[id] = true
		m.transitions.For(id)
	}
}

// heldStateIDs lists every non-empty stateId in the adapter's held rows.
func (m *KanbanTransitionMoves) heldStateIDs() []string {
	m.cards.mu.Lock()
	defer m.cards.mu.Unlock()
	var out []string
	for _, r := range m.cards.rows {
		if id := FormatRecordValue(r.Record, "stateId"); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// Poll publishes queued move errors to SubscribeMoveError subscribers, on
// the UI goroutine. The board pumps the moves object off its own Update
// each frame, beside the adapter's Poll.
func (m *KanbanTransitionMoves) Poll() {
	m.mu.Lock()
	queued := m.pending
	m.pending = nil
	subs := make([]func(KanbanMoveError), 0, len(m.subs))
	for _, fn := range m.subs {
		subs = append(subs, fn)
	}
	m.mu.Unlock()
	for _, e := range queued {
		for _, fn := range subs {
			fn(e)
		}
	}
}

// SubscribeMoveError registers fn for refused moves; it returns an
// unsubscribe func.
func (m *KanbanTransitionMoves) SubscribeMoveError(fn func(KanbanMoveError)) func() {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextSub
	m.nextSub++
	m.subs[id] = fn
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.subs, id)
	}
}

// Compile-time proof that transition moves guide the board's drags.
var _ inputs.KanbanMoveGuide = (*KanbanTransitionMoves)(nil)
