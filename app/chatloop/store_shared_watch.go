package chatloop

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"example.com/garnish/app/server/gqlws"
)

const (
	// turnBatchWindow collects the turn-row event ids that arrive in one
	// UI tick before refetching them together.
	turnBatchWindow = 25 * time.Millisecond
	// foreignTurnTTL remembers a row that belonged to no watched session
	// so repeated rewrites of it are not refetched for a while.
	foreignTurnTTL  = 30 * time.Second
	maxForeignTurns = 2048
)

// payloadWatchFunc is the subscription seam behind WatchPayload; tests
// replace it with a fake that captures the subscription callbacks.
type payloadWatchFunc func(ctx context.Context, wsURL, apiKey, subQuery string, onNext func(json.RawMessage), onConnect func(), onDrop func())

// turnWatcher is one Watch call's receiver: its own ticket stream buffer
// and non-blocking delivery channel. The shared turn-row subscription
// routes rows to it by sessionID.
type turnWatcher struct {
	sessionID string
	ctx       context.Context
	ch        chan Row

	emitMu sync.Mutex
	closed bool

	mu   sync.Mutex
	bufs map[string]*streamBuf
}

func newTurnWatcher(ctx context.Context, sessionID string) *turnWatcher {
	return &turnWatcher{
		sessionID: sessionID,
		ctx:       ctx,
		ch:        make(chan Row, 16),
		bufs:      map[string]*streamBuf{},
	}
}

func (w *turnWatcher) emit(row Row) {
	w.emitMu.Lock()
	defer w.emitMu.Unlock()
	if w.closed {
		return
	}
	select {
	case w.ch <- row:
	case <-w.ctx.Done():
	default:
	}
}

func (w *turnWatcher) close() {
	w.emitMu.Lock()
	if !w.closed {
		w.closed = true
		close(w.ch)
	}
	w.emitMu.Unlock()
}

// deliverTurn applies the watcher's streaming buffer to a row refetched
// from a turn-row event and sends it without blocking.
func (w *turnWatcher) deliverTurn(row Row) {
	w.mu.Lock()
	b, streaming := w.bufs[row.ID]
	if streaming {
		if row.Terminal() {
			delete(w.bufs, row.ID)
			w.mu.Unlock()
			w.emit(row)
			return
		}
		if b.text != "" {
			row.Content = b.text
		}
	}
	w.mu.Unlock()
	w.emit(row)
}

// runStreamSubscription keeps this watcher's own chat.<sessionID>
// channel stream open, accumulating deltas by seq and reconciling on a
// drop. It uses the store's Get/List, never the shared turn subscription.
func (w *turnWatcher) runStreamSubscription(s *GQLStore) {
	ctx := w.ctx
	s.runWatchPayload(ctx, streamQuery(w.sessionID),
		func(raw json.RawMessage) {
			streamID, seq, delta, done, ok := chatStreamEnvelope(raw, w.sessionID)
			if !ok {
				return
			}
			if done {
				row, err := s.Get(ctx, streamID)
				if err != nil {
					return
				}
				if row.SessionID != w.sessionID {
					return
				}
				w.mu.Lock()
				delete(w.bufs, streamID)
				w.mu.Unlock()
				w.emit(row)
				return
			}
			if seq <= 0 {
				return
			}
			w.mu.Lock()
			b, has := w.bufs[streamID]
			if !has {
				b = &streamBuf{next: 1, pending: map[int]string{}}
				w.bufs[streamID] = b
			}
			text, progressed := b.add(seq, delta)
			w.mu.Unlock()
			if !progressed {
				return
			}
			w.emit(Row{ID: streamID, SessionID: w.sessionID, Role: "assistant", Status: "streaming", Content: text})
		}, nil, func() {
			if ctx.Err() != nil {
				return
			}
			rows, err := s.List(ctx, w.sessionID)
			if err != nil {
				return
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			for _, r := range rows {
				if r.SessionID != w.sessionID || r.Terminal() {
					continue
				}
				if b, has := w.bufs[r.ID]; has && b.text != "" {
					if len(b.text) > len(r.Content) {
						r.Content = b.text
					} else if len(r.Content) > len(b.text) {
						b.text = r.Content
					}
				}
				w.emit(r)
			}
		})
}

type foreignTurn struct {
	expires time.Time
	session string
}

// sharedTurnWatch owns the store's one TicketCommentTurns row-events
// subscription and the batching/routing state shared by its watchers.
type sharedTurnWatch struct {
	store *GQLStore

	mu       sync.Mutex
	watchers map[*turnWatcher]struct{}
	sessions map[string]int

	runCtx context.Context
	cancel context.CancelFunc

	pending map[string]struct{}
	timer   *time.Timer
	gen     uint64

	foreign map[string]foreignTurn
}

func (s *GQLStore) sharedTurns() *sharedTurnWatch {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	if s.shared == nil {
		s.shared = &sharedTurnWatch{
			store:    s,
			watchers: map[*turnWatcher]struct{}{},
			sessions: map[string]int{},
			pending:  map[string]struct{}{},
			foreign:  map[string]foreignTurn{},
		}
	}
	return s.shared
}

func (s *GQLStore) runWatchPayload(ctx context.Context, subQuery string, onNext func(json.RawMessage), onConnect, onDrop func()) {
	wsURL := gqlws.Endpoint(s.gql.Endpoint)
	if s.payloadWatch != nil {
		s.payloadWatch(ctx, wsURL, s.gql.APIKey, subQuery, onNext, onConnect, onDrop)
		return
	}
	gqlws.WatchPayload(ctx, wsURL, s.gql.APIKey, subQuery, onNext, onConnect, onDrop)
}

func (s *GQLStore) execute(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	if s.exec != nil {
		return s.exec.Execute(ctx, doc, vars)
	}
	return s.gql.Execute(ctx, doc, vars)
}

func (sh *sharedTurnWatch) add(w *turnWatcher) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.watchers[w] = struct{}{}
	sh.sessions[w.sessionID]++
	for id, f := range sh.foreign {
		if f.session == w.sessionID {
			delete(sh.foreign, id)
		}
	}
	if sh.cancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		sh.runCtx = ctx
		sh.cancel = cancel
		go sh.runSubscription(ctx)
	}
}

func (sh *sharedTurnWatch) remove(w *turnWatcher) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if _, ok := sh.watchers[w]; !ok {
		return
	}
	delete(sh.watchers, w)
	sh.sessions[w.sessionID]--
	if sh.sessions[w.sessionID] <= 0 {
		delete(sh.sessions, w.sessionID)
	}
	if len(sh.watchers) == 0 {
		if sh.cancel != nil {
			sh.cancel()
			sh.cancel = nil
		}
		sh.runCtx = nil
		sh.gen++
		if sh.timer != nil {
			sh.timer.Stop()
			sh.timer = nil
		}
		sh.pending = map[string]struct{}{}
	}
}

func (sh *sharedTurnWatch) runSubscription(ctx context.Context) {
	for ctx.Err() == nil {
		sh.store.runWatchPayload(ctx, chatTurnEventsQuery, sh.onTurnEvent, nil, nil)
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (sh *sharedTurnWatch) onTurnEvent(raw json.RawMessage) {
	turnID, ok := turnRowEventID(raw)
	if !ok {
		return
	}
	now := time.Now()
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.cancel == nil {
		return
	}
	if f, seen := sh.foreign[turnID]; seen {
		if now.Before(f.expires) {
			return
		}
		delete(sh.foreign, turnID)
	}
	if _, dup := sh.pending[turnID]; dup {
		return
	}
	sh.pending[turnID] = struct{}{}
	if sh.timer == nil {
		sh.gen++
		gen := sh.gen
		sh.timer = time.AfterFunc(turnBatchWindow, func() { sh.flush(gen) })
	}
}

func (sh *sharedTurnWatch) flush(gen uint64) {
	sh.mu.Lock()
	if gen != sh.gen || sh.cancel == nil {
		sh.mu.Unlock()
		return
	}
	sh.timer = nil
	if len(sh.pending) == 0 {
		sh.mu.Unlock()
		return
	}
	ids := make([]string, 0, len(sh.pending))
	for id := range sh.pending {
		ids = append(ids, id)
	}
	sh.pending = map[string]struct{}{}
	tickets := make([]string, 0, len(sh.sessions))
	for id := range sh.sessions {
		tickets = append(tickets, id)
	}
	ctx := sh.runCtx
	sh.mu.Unlock()
	if ctx == nil || ctx.Err() != nil || len(tickets) == 0 {
		return
	}
	sh.fetchAndRoute(ctx, ids, tickets)
}

// batchTurnRowsDoc refetches every changed turn row and its comment in
// one request, plus the attachments of the currently watched sessions.
// The turn-row relation `comment` follows the same FK-minus-Id naming as
// ticketAttachments.file.
const batchTurnRowsDoc = `query($ids: [UUID!], $tickets: [UUID!]) {
  ticketCommentTurns(filter: {id: {_in: $ids}}) {
    ` + turnFields + `
    comment { id ticketId body createdAt }
  }
  ticketAttachments(filter: {ticketId: {_in: $tickets}}) { commentId fileId file { filename mimeType } }
}`

type gqlTurnRow struct {
	gqlTurn
	Comment *gqlComment `json:"comment"`
}

func (sh *sharedTurnWatch) fetchAndRoute(ctx context.Context, ids, tickets []string) {
	raw, err := sh.store.execute(ctx, batchTurnRowsDoc, map[string]any{"ids": ids, "tickets": tickets})
	if err != nil {
		return
	}
	var out struct {
		Turns       []gqlTurnRow    `json:"ticketCommentTurns"`
		Attachments []gqlAttachment `json:"ticketAttachments"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return
	}
	atts := map[string][]Attachment{}
	for _, a := range out.Attachments {
		if a.CommentID != "" {
			atts[a.CommentID] = append(atts[a.CommentID], a.attachment())
		}
	}
	now := time.Now()
	routed := map[string]bool{}
	seen := map[string]bool{}
	for _, tr := range out.Turns {
		if tr.ID != "" {
			seen[tr.ID] = true
		}
		ticketID := tr.TicketID
		if tr.Comment != nil && tr.Comment.TicketID != "" {
			ticketID = tr.Comment.TicketID
		}
		if tr.ID == "" || tr.Comment == nil || tr.Comment.ID == "" {
			sh.markForeign(tr.ID, ticketID, now)
			continue
		}
		row, _, _ := buildRow(*tr.Comment, &tr.gqlTurn, atts[tr.Comment.ID])
		targets := sh.watchersFor(row.SessionID)
		if len(targets) == 0 {
			sh.markForeign(tr.ID, row.SessionID, now)
			continue
		}
		routed[tr.ID] = true
		for _, w := range targets {
			w.deliverTurn(row)
		}
	}
	for _, id := range ids {
		if !routed[id] && !seen[id] {
			sh.markForeign(id, "", now)
		}
	}
}

func (sh *sharedTurnWatch) watchersFor(sessionID string) []*turnWatcher {
	if sessionID == "" {
		return nil
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	var out []*turnWatcher
	for w := range sh.watchers {
		if w.sessionID == sessionID {
			out = append(out, w)
		}
	}
	return out
}

func (sh *sharedTurnWatch) markForeign(turnID, sessionID string, now time.Time) {
	if turnID == "" {
		return
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if len(sh.watchers) == 0 {
		return
	}
	for id, f := range sh.foreign {
		if !now.Before(f.expires) {
			delete(sh.foreign, id)
		}
	}
	if len(sh.foreign) >= maxForeignTurns {
		var oldestID string
		var oldest time.Time
		for id, f := range sh.foreign {
			if oldestID == "" || f.expires.Before(oldest) {
				oldestID, oldest = id, f.expires
			}
		}
		delete(sh.foreign, oldestID)
	}
	sh.foreign[turnID] = foreignTurn{expires: now.Add(foreignTurnTTL), session: sessionID}
}

// streamQuery builds the session stream subscription for one chat
// session: the ephemeral channel chat.<sessionID> the plugin's worker
// publishes its chunk envelopes on. It rides alongside the
// ChatMessages row-events subscription — the channel is live progress,
// the row is the transcript truth — so a watcher opens both and
// reconciles the stream against a row refetch on its terminal envelope.
func streamQuery(sessionID string) string {
	return `subscription { events(types: [` + strconv.Quote("chat."+sessionID) + `]) { eventType resourceType payload actorUserID occurredAt } }`
}
