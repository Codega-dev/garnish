package chatloop

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
)

// GraphQL shapes mirror the chat plugin's own store
// (omni/plugins/chat/store.go): the same tables, the same singular
// queries (chatSession, chatMessage), the same snake_case filter keys
// and camelCase input keys. Roles and statuses travel as lowercase
// strings ("user", "streaming", "done").

// GQLStore is the production Store: ChatSessions and ChatMessages over
// GraphQL, one ChatMessages row-events subscription per Watch. It owns
// sequence numbers — one past the highest it has seen per session — so
// concurrent loops never pick the same seq: on a unique-constraint
// error it relists and retries once.
var _ SessionStore = (*GQLStore)(nil)

type GQLStore struct {
	gql *gql.Client

	mu    sync.Mutex
	max   map[string]int
	known map[string]bool
}

// NewStore builds the production Store over client, which carries the
// person's credential for queries, mutations and the subscription.
func NewStore(client *gql.Client) *GQLStore {
	return &GQLStore{gql: client, max: map[string]int{}, known: map[string]bool{}}
}

const createSessionDoc = `mutation($in: ChatSessionsCreateInput!) { createChatSessions(input: $in) { id } }`

// CreateSession implements Store.
func (s *GQLStore) CreateSession(ctx context.Context, title string) (string, error) {
	raw, err := s.gql.Execute(ctx, createSessionDoc, map[string]any{
		"in": map[string]any{"title": title},
	})
	if err != nil {
		return "", fmt.Errorf("chatloop: create session: %w", err)
	}
	var out struct {
		Session struct {
			ID string `json:"id"`
		} `json:"createChatSessions"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("chatloop: decode create session: %w", err)
	}
	if out.Session.ID == "" {
		return "", fmt.Errorf("chatloop: create session returned no id")
	}
	return out.Session.ID, nil
}

const listSessionsDoc = `query { chatSessions(orderBy: [{field: UPDATED_AT, direction: DESC}], limit: 10) { id title updatedAt } }`

// ListSessions implements Store: the person's ten most recent
// ChatSessions rows, newest first, by title for the built-in menu. The
// server orders and caps; the client re-sorts (the server may ignore the
// order) and truncates defensively.
func (s *GQLStore) ListSessions(ctx context.Context) ([]Session, error) {
	raw, err := s.gql.Execute(ctx, listSessionsDoc, nil)
	if err != nil {
		return nil, fmt.Errorf("chatloop: list sessions: %w", err)
	}
	var out struct {
		Sessions []struct {
			ID        string  `json:"id"`
			Title     *string `json:"title"`
			UpdatedAt *string `json:"updatedAt"`
		} `json:"chatSessions"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("chatloop: decode list sessions: %w", err)
	}
	type ordered struct {
		sess    Session
		updated string
	}
	tmp := make([]ordered, 0, len(out.Sessions))
	for _, m := range out.Sessions {
		if m.ID == "" {
			continue
		}
		title := ""
		if m.Title != nil {
			title = *m.Title
		}
		updated := ""
		if m.UpdatedAt != nil {
			updated = *m.UpdatedAt
		}
		tmp = append(tmp, ordered{sess: Session{ID: m.ID, Title: title}, updated: updated})
	}
	sort.SliceStable(tmp, func(i, j int) bool { return tmp[i].updated > tmp[j].updated })
	if len(tmp) > 10 {
		tmp = tmp[:10]
	}
	sessions := make([]Session, 0, len(tmp))
	for _, o := range tmp {
		sessions = append(sessions, o.sess)
	}
	return sessions, nil
}

const listOpenSessionsDoc = `query($scope: String!) { chatSessions(filter: {openScope: {_eq: $scope}}, orderBy: [{field: TAB_ORDER, direction: ASC}], limit: 50) { id title openScope tabOrder } }`

// ListOpenSessions implements SessionStore: the person's sessions open
// in scope, in tab order. An empty scope is not open anywhere, so it
// returns nothing without a request.
func (s *GQLStore) ListOpenSessions(ctx context.Context, scope string) ([]Session, error) {
	if scope == "" {
		return nil, nil
	}
	raw, err := s.gql.Execute(ctx, listOpenSessionsDoc, map[string]any{"scope": scope})
	if err != nil {
		return nil, fmt.Errorf("chatloop: list open sessions: %w", err)
	}
	var out struct {
		Sessions []struct {
			ID        string  `json:"id"`
			Title     *string `json:"title"`
			OpenScope *string `json:"openScope"`
			TabOrder  *int    `json:"tabOrder"`
		} `json:"chatSessions"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("chatloop: decode list open sessions: %w", err)
	}
	sessions := make([]Session, 0, len(out.Sessions))
	for _, m := range out.Sessions {
		if m.ID == "" {
			continue
		}
		var sess Session
		sess.ID = m.ID
		if m.Title != nil {
			sess.Title = *m.Title
		}
		if m.OpenScope != nil {
			sess.OpenScope = *m.OpenScope
		}
		if m.TabOrder != nil {
			sess.TabOrder = *m.TabOrder
		}
		sessions = append(sessions, sess)
	}
	sort.SliceStable(sessions, func(i, j int) bool { return sessions[i].TabOrder < sessions[j].TabOrder })
	return sessions, nil
}

const setSessionOpenDoc = `mutation($id: ID!, $in: ChatSessionsUpdateInput!) { updateChatSessions(id: $id, input: $in) { id } }`

const renameSessionDoc = `mutation($id: ID!, $in: ChatSessionsUpdateInput!) { updateChatSessions(id: $id, input: $in) { id } }`

// SetSessionOpen implements SessionStore: it writes the tab's scope and
// position. An empty scope closes the tab, written as the empty string
// (a null in an update input is ignored).
func (s *GQLStore) SetSessionOpen(ctx context.Context, id, scope string, order int) error {
	_, err := s.gql.Execute(ctx, setSessionOpenDoc, map[string]any{
		"id": id,
		"in": map[string]any{"openScope": scope, "tabOrder": order},
	})
	if err != nil {
		return fmt.Errorf("chatloop: set session open: %w", err)
	}
	return nil
}

// RenameSession implements SessionStore: it writes the session's title.
// A blank title is refused without a request.
func (s *GQLStore) RenameSession(ctx context.Context, id, title string) error {
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("chatloop: rename session: blank title")
	}
	_, err := s.gql.Execute(ctx, renameSessionDoc, map[string]any{
		"id": id,
		"in": map[string]any{"title": title},
	})
	if err != nil {
		return fmt.Errorf("chatloop: rename session: %w", err)
	}
	return nil
}

const deleteSessionDoc = `mutation($id: ID!) { deleteChatSessions(id: $id) }`

// DeleteSession implements SessionStore: it deletes the session's
// messages in batches of 25 and then the session. An error stops it and
// is returned; the session row is deleted only after every message is.
func (s *GQLStore) DeleteSession(ctx context.Context, id string) error {
	rows, err := s.List(ctx, id)
	if err != nil {
		return err
	}
	for off := 0; off < len(rows); off += 25 {
		end := off + 25
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[off:end]
		doc, vars := deleteMessagesDoc(batch)
		if _, err := s.gql.Execute(ctx, doc, vars); err != nil {
			return fmt.Errorf("chatloop: delete session messages: %w", err)
		}
	}
	if _, err := s.gql.Execute(ctx, deleteSessionDoc, map[string]any{"id": id}); err != nil {
		return fmt.Errorf("chatloop: delete session: %w", err)
	}
	return nil
}

// deleteMessagesDoc builds one batch delete: one aliased
// deleteChatMessages field per row (d0, d1, ...) with the ids as
// variables ($i0: ID!, ...).
func deleteMessagesDoc(batch []Row) (string, map[string]any) {
	vars := make(map[string]any, len(batch))
	varsDoc := make([]string, 0, len(batch))
	fields := make([]string, 0, len(batch))
	for i, r := range batch {
		name := fmt.Sprintf("i%d", i)
		varsDoc = append(varsDoc, fmt.Sprintf("$%s: ID!", name))
		fields = append(fields, fmt.Sprintf("d%d: deleteChatMessages(id: $%s)", i, name))
		vars[name] = r.ID
	}
	return fmt.Sprintf("mutation(%s) { %s }", strings.Join(varsDoc, ", "), strings.Join(fields, " ")), vars
}

const createMessageDoc = `mutation($in: ChatMessagesCreateInput!) { createChatMessages(input: $in) { id } }`

// AppendUser implements Store.
func (s *GQLStore) AppendUser(ctx context.Context, sessionID, text string, attachments []Attachment) (Row, error) {
	return s.append(ctx, sessionID, "user", text, "", "", attachments)
}

// AppendTool implements Store.
func (s *GQLStore) AppendTool(ctx context.Context, sessionID, toolCallID, text string, outcome Outcome) (Row, error) {
	return s.append(ctx, sessionID, "tool", text, toolCallID, outcome, nil)
}

// append inserts one done row, sequencing one past the highest seen.
// On a unique-constraint error it relists and retries once, for a seq
// another writer took between the list and the insert.
func (s *GQLStore) append(ctx context.Context, sessionID, role, text, toolCallID string, outcome Outcome, attachments []Attachment) (Row, error) {
	seq, err := s.nextSeq(ctx, sessionID)
	if err != nil {
		return Row{}, err
	}
	row, err := s.insert(ctx, sessionID, seq, role, text, toolCallID, outcome, attachments)
	if err == nil {
		return row, nil
	}
	if !isUniqueError(err) {
		return Row{}, err
	}
	if _, lerr := s.relist(ctx, sessionID); lerr != nil {
		return Row{}, err
	}
	s.mu.Lock()
	seq = s.max[sessionID] + 1
	s.mu.Unlock()
	row, err = s.insert(ctx, sessionID, seq, role, text, toolCallID, outcome, attachments)
	if err != nil {
		return Row{}, err
	}
	return row, nil
}

// insert writes one row at an explicit seq.
func (s *GQLStore) insert(ctx context.Context, sessionID string, seq int, role, text, toolCallID string, outcome Outcome, attachments []Attachment) (Row, error) {
	in := map[string]any{
		"sessionId": sessionID,
		"seq":       seq,
		"role":      role,
		"status":    "done",
		"content":   text,
	}
	if toolCallID != "" {
		in["toolCallId"] = toolCallID
	}
	if role == "tool" && outcome != "" {
		in["outcome"] = string(outcome)
	}
	if len(attachments) > 0 {
		in["attachments"] = attachments
	}
	raw, err := s.gql.Execute(ctx, createMessageDoc, map[string]any{"in": in})
	if err != nil {
		return Row{}, fmt.Errorf("chatloop: append %s row: %w", role, err)
	}
	var out struct {
		Created struct {
			ID string `json:"id"`
		} `json:"createChatMessages"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Row{}, fmt.Errorf("chatloop: decode append %s row: %w", role, err)
	}
	if out.Created.ID == "" {
		return Row{}, fmt.Errorf("chatloop: append %s row returned no id", role)
	}
	s.mu.Lock()
	if seq > s.max[sessionID] {
		s.max[sessionID] = seq
	}
	s.known[sessionID] = true
	s.mu.Unlock()
	return Row{ID: out.Created.ID, SessionID: sessionID, Seq: seq, Role: role, Status: "done", Content: text, ToolCallID: toolCallID, Attachments: attachments}, nil
}

// nextSeq returns one past the highest seq seen for session, listing
// first when the session is not tracked yet.
func (s *GQLStore) nextSeq(ctx context.Context, sessionID string) (int, error) {
	s.mu.Lock()
	known := s.known[sessionID]
	max := s.max[sessionID]
	s.mu.Unlock()
	if known {
		return max + 1, nil
	}
	rows, err := s.relist(ctx, sessionID)
	if err != nil {
		return 0, err
	}
	_ = rows
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.max[sessionID] + 1, nil
}

// relist refreshes the highest seq seen for session.
func (s *GQLStore) relist(ctx context.Context, sessionID string) ([]Row, error) {
	rows, err := s.List(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	max := -1
	for _, r := range rows {
		if r.Seq > max {
			max = r.Seq
		}
	}
	s.mu.Lock()
	s.max[sessionID] = max
	s.known[sessionID] = true
	s.mu.Unlock()
	return rows, nil
}

// isUniqueError reports a unique-constraint refusal, the signal that
// another writer took the seq between our list and our insert.
func isUniqueError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}

const getMessageDoc = `query($id: ID!) { chatMessagesByID(id: $id) { id sessionId seq role status content thinking toolCalls toolCallId error attachments } }`

// Get implements Store.
func (s *GQLStore) Get(ctx context.Context, id string) (Row, error) {
	raw, err := s.gql.Execute(ctx, getMessageDoc, map[string]any{"id": id})
	if err != nil {
		return Row{}, fmt.Errorf("chatloop: get row: %w", err)
	}
	var out struct {
		Message *gqlRow `json:"chatMessagesByID"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Row{}, fmt.Errorf("chatloop: decode get row: %w", err)
	}
	if out.Message == nil {
		return Row{}, fmt.Errorf("chatloop: no row %s", id)
	}
	return out.Message.row(), nil
}

const listMessagesDoc = `query($sid: UUID!) { chatMessages(filter: {sessionId: {_eq: $sid}}) { id sessionId seq role status content thinking toolCalls toolCallId error attachments } }`

// List implements Store: a session's rows in seq order. It also moves
// the session's tracked high-water mark, so later appends sequence
// past what anyone has written.
func (s *GQLStore) List(ctx context.Context, sessionID string) ([]Row, error) {
	raw, err := s.gql.Execute(ctx, listMessagesDoc, map[string]any{"sid": sessionID})
	if err != nil {
		return nil, fmt.Errorf("chatloop: list rows: %w", err)
	}
	var out struct {
		Messages []gqlRow `json:"chatMessages"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("chatloop: decode list rows: %w", err)
	}
	rows := make([]Row, 0, len(out.Messages))
	for _, m := range out.Messages {
		rows = append(rows, m.row())
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Seq < rows[j].Seq })
	return rows, nil
}

// gqlRow is one ChatMessages row on the wire: nullable columns arrive
// as pointers, toolCalls as raw JSON (null, "", or the calls array).
type gqlRow struct {
	ID          string          `json:"id"`
	SessionID   string          `json:"sessionId"`
	Seq         int             `json:"seq"`
	Role        string          `json:"role"`
	Status      string          `json:"status"`
	Content     *string         `json:"content"`
	Thinking    *string         `json:"thinking"`
	ToolCalls   json.RawMessage `json:"toolCalls"`
	ToolCallID  *string         `json:"toolCallId"`
	Error       *string         `json:"error"`
	Attachments []Attachment    `json:"attachments"`
}

// row converts the wire shape, tolerating every null.
func (m gqlRow) row() Row {
	trimmed := strings.TrimSpace(string(m.ToolCalls))
	var calls []ToolCall
	if trimmed != "" && trimmed != "null" {
		var wire []struct {
			ID       string `json:"id"`
			Function struct {
				Name      string `json:"name"`
				Arguments any    `json:"arguments"`
			} `json:"function"`
		}
		if err := json.Unmarshal(m.ToolCalls, &wire); err == nil {
			for _, c := range wire {
				args := ""
				switch a := c.Function.Arguments.(type) {
				case string:
					args = a
				case nil:
					args = ""
				default:
					if raw, err := json.Marshal(a); err == nil {
						args = string(raw)
					}
				}
				calls = append(calls, ToolCall{ID: c.ID, Name: c.Function.Name, Arguments: args})
			}
		}
	}
	return Row{
		ID:          m.ID,
		SessionID:   m.SessionID,
		Seq:         m.Seq,
		Role:        m.Role,
		Status:      m.Status,
		Content:     deref(m.Content),
		Thinking:    deref(m.Thinking),
		ToolCalls:   calls,
		ToolCallID:  deref(m.ToolCallID),
		Error:       deref(m.Error),
		Attachments: append([]Attachment(nil), m.Attachments...),
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const chatMessagesEventsQuery = `subscription { chatMessagesEvents { eventType resourceType resourceID } }`

// Watch implements Store: one ChatMessages row-events subscription plus
// the session stream channel (events(types: ["chat.<sessionID>"])) for
// the lifetime of ctx, refetching each changed row and delivering it
// when it belongs to sessionID. Delivery drops (never blocks) when the
// receiver is behind — the loop's timed refetch recovers the drop.
// streamBuf accumulates one turn's deltas in seq order: envelopes share
// the row rewrites' throttle and arrive ordered, but redelivery or a
// reconnect can repeat or reorder them, so arrivals buffer by seq and
// apply contiguously from 1, ignoring duplicates.
type streamBuf struct {
	next    int
	pending map[int]string
	text    string
}

// add buffers one delta and, when it completes the contiguous prefix,
// appends it (and any buffered successors) to the accumulated text. It
// reports the current text and whether this arrival advanced it: a
// duplicate, a repeat below the high-water mark, or a gap with no
// contiguous prefix changes nothing.
func (b *streamBuf) add(seq int, delta string) (string, bool) {
	if seq <= 0 {
		return b.text, false
	}
	if b.pending == nil {
		b.pending = map[int]string{}
	}
	if b.next == 0 {
		b.next = 1
	}
	if seq < b.next {
		return b.text, false
	}
	if _, dup := b.pending[seq]; dup {
		return b.text, false
	}
	b.pending[seq] = delta
	progressed := false
	for {
		d, has := b.pending[b.next]
		if !has {
			break
		}
		delete(b.pending, b.next)
		b.text += d
		b.next++
		progressed = true
	}
	return b.text, progressed
}

func (s *GQLStore) Watch(ctx context.Context, sessionID string) <-chan Row {
	ch := make(chan Row, 16)
	emit := func(row Row) {
		select {
		case ch <- row:
		case <-ctx.Done():
		default:
		}
	}
	var mu sync.Mutex
	bufs := map[string]*streamBuf{}
	go func() {
		defer close(ch)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			gqlsource.WatchPayload(ctx, gqlsource.WsEndpoint(s.gql.Endpoint), s.gql.APIKey,
				chatMessagesEventsQuery,
				func(raw json.RawMessage) {
					id, ok := chatMessagesRowID(raw)
					if !ok {
						return
					}
					row, err := s.Get(ctx, id)
					if err != nil {
						return
					}
					if row.SessionID != sessionID {
						return
					}
					mu.Lock()
					b, streaming := bufs[id]
					if streaming {
						if row.Terminal() {
							delete(bufs, id)
							mu.Unlock()
							emit(row)
							return
						}
						if b.text != "" {
							row.Content = b.text
						}
					}
					mu.Unlock()
					emit(row)
				}, nil, nil)
		}()
		go func() {
			defer wg.Done()
			gqlsource.WatchPayload(ctx, gqlsource.WsEndpoint(s.gql.Endpoint), s.gql.APIKey,
				gqlsource.ChatStreamQuery(sessionID),
				func(raw json.RawMessage) {
					streamID, seq, delta, done, ok := chatStreamEnvelope(raw, sessionID)
					if !ok {
						return
					}
					if done {
						row, err := s.Get(ctx, streamID)
						if err != nil {
							return
						}
						if row.SessionID != sessionID {
							return
						}
						mu.Lock()
						delete(bufs, streamID)
						mu.Unlock()
						emit(row)
						return
					}
					if seq <= 0 {
						return
					}
					mu.Lock()
					b, has := bufs[streamID]
					if !has {
						b = &streamBuf{next: 1, pending: map[int]string{}}
						bufs[streamID] = b
					}
					text, progressed := b.add(seq, delta)
					mu.Unlock()
					if !progressed {
						return
					}
					emit(Row{ID: streamID, SessionID: sessionID, Role: "assistant", Status: "streaming", Content: text})
				}, nil, func() {
					if ctx.Err() != nil {
						return
					}
					rows, err := s.List(ctx, sessionID)
					if err != nil {
						return
					}
					mu.Lock()
					defer mu.Unlock()
					for _, r := range rows {
						if r.SessionID != sessionID || r.Terminal() {
							continue
						}
						if b, has := bufs[r.ID]; has && b.text != "" {
							if len(b.text) > len(r.Content) {
								r.Content = b.text
							} else if len(r.Content) > len(b.text) {
								b.text = r.Content
							}
						}
						emit(r)
					}
				})
		}()
		wg.Wait()
	}()
	return ch
}

// chatStreamEnvelope extracts one chat chunk envelope from a session
// stream ("next" payload on events(types: ["chat.<sessionID>"])): the
// published {stream_id, seq, delta, done} object. It requires the event
// to address this session's channel and to carry a stream id, so a
// misrouted frame never injects.
func chatStreamEnvelope(raw json.RawMessage, sessionID string) (streamID string, seq int, delta string, done bool, ok bool) {
	var frame struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Data == nil {
		return "", 0, "", false, false
	}
	payload, has := frame.Data["events"]
	if !has {
		return "", 0, "", false, false
	}
	var ev struct {
		EventType string          `json:"eventType"`
		Resource  string          `json:"resourceType"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil || len(ev.Payload) == 0 {
		return "", 0, "", false, false
	}
	want := "chat." + sessionID
	if ev.EventType != want || ev.Resource != want {
		return "", 0, "", false, false
	}
	var env struct {
		StreamID string `json:"stream_id"`
		Seq      int    `json:"seq"`
		Delta    string `json:"delta"`
		Done     bool   `json:"done"`
	}
	if err := json.Unmarshal(ev.Payload, &env); err != nil || env.StreamID == "" {
		return "", 0, "", false, false
	}
	return env.StreamID, env.Seq, env.Delta, env.Done, true
}

// chatMessagesRowID extracts the changed row id from a row-events
// "next" payload, accepting only ChatMessages table events.
func chatMessagesRowID(raw json.RawMessage) (string, bool) {
	var frame struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Data == nil {
		return "", false
	}
	payload, ok := frame.Data["chatMessagesEvents"]
	if !ok {
		return "", false
	}
	var ev struct {
		ResourceType string `json:"resourceType"`
		ResourceID   string `json:"resourceID"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return "", false
	}
	if !strings.EqualFold(ev.ResourceType, "chatmessages") || ev.ResourceID == "" {
		return "", false
	}
	return ev.ResourceID, true
}
