package chatloop

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
)

// GQLStore is the production Store: a Conversations ticket's comments,
// turn rows and attachments over GraphQL, plus the turn-row events and
// chat.<ticket_id> channel subscriptions per Watch. The chat plugin owns
// the writes: the person's messages, tool results and model replies are
// comments and turn rows the plugin writes when the loop calls
// chat.turn.start.
var (
	_ Store        = (*GQLStore)(nil)
	_ SessionStore = (*GQLStore)(nil)
)

type GQLStore struct {
	gql *gql.Client
}

// NewStore builds the production Store over client, which carries the
// person's credential for queries, mutations, plugin calls and
// subscriptions.
func NewStore(client *gql.Client) *GQLStore {
	return &GQLStore{gql: client}
}

// personState is the once-per-signed-in-person state shared by every
// GQLStore built for the same endpoint and credential: their personal
// group id, whether the one conversation import has run, and the
// Conversations workflow states. NewStore is called many times for one
// person, so none of this belongs to one GQLStore.
type personState struct {
	mu       sync.Mutex
	groupID  string
	imported bool

	statesLoaded bool
	stateIDs     map[string]string
	stateNames   map[string]string
}

var (
	personStatesMu sync.Mutex
	personStates   = map[string]*personState{}
)

func personStateFor(c *gql.Client) *personState {
	key := c.Endpoint + "\x00" + c.APIKey
	personStatesMu.Lock()
	defer personStatesMu.Unlock()
	st := personStates[key]
	if st == nil {
		st = &personState{stateIDs: map[string]string{}, stateNames: map[string]string{}}
		personStates[key] = st
	}
	return st
}

const conversationKind = "conversations"

const ensurePersonalGroupDoc = `mutation { ensurePersonalGroup }`

func (s *GQLStore) ensurePersonalGroup(ctx context.Context) (string, error) {
	raw, err := s.gql.Execute(ctx, ensurePersonalGroupDoc, nil)
	if err != nil {
		return "", fmt.Errorf("chatloop: ensure personal group: %w", err)
	}
	var out struct {
		Group string `json:"ensurePersonalGroup"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("chatloop: decode ensure personal group: %w", err)
	}
	if strings.TrimSpace(out.Group) == "" {
		return "", fmt.Errorf("chatloop: ensure personal group returned no id")
	}
	return out.Group, nil
}

// importConversations calls the chat plugin's one-time conversations
// import, naming the person's personal group. It returns an error when
// the call fails or when any session is reported failed; the caller logs
// it and still shows the list.
func (s *GQLStore) importConversations(ctx context.Context, groupID string) error {
	body := map[string]any{}
	if groupID != "" {
		body["group_id"] = groupID
	}
	raw, err := s.gql.PluginCall(ctx, "chat.conversations.import", body)
	if err != nil {
		return err
	}
	var reply struct {
		Copied  int `json:"copied"`
		Skipped int `json:"skipped"`
		Failed  []struct {
			SessionID string `json:"session_id"`
			Messages  int    `json:"messages"`
			Copied    int    `json:"copied"`
		} `json:"failed"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return fmt.Errorf("decode chat.conversations.import: %w", err)
	}
	if len(reply.Failed) > 0 {
		ids := make([]string, 0, len(reply.Failed))
		for _, f := range reply.Failed {
			if f.SessionID != "" {
				ids = append(ids, f.SessionID)
			}
		}
		if len(ids) == 0 {
			return fmt.Errorf("%d conversation(s) failed to import", len(reply.Failed))
		}
		return fmt.Errorf("%d conversation(s) failed to import: %s", len(reply.Failed), strings.Join(ids, ", "))
	}
	return nil
}

const conversationStatesDoc = `query($k: String!) { workflowStates(filter: {ticketKind: {_eq: $k}}) { id name } }`

// loadConversationStatesLocked fetches the Conversations workflow states
// once per person. The caller holds st.mu.
func (s *GQLStore) loadConversationStatesLocked(ctx context.Context, st *personState) error {
	if st.statesLoaded {
		return nil
	}
	raw, err := s.gql.Execute(ctx, conversationStatesDoc, map[string]any{"k": conversationKind})
	if err != nil {
		return fmt.Errorf("chatloop: load conversation states: %w", err)
	}
	var out struct {
		States []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"workflowStates"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("chatloop: decode conversation states: %w", err)
	}
	for _, row := range out.States {
		if row.ID == "" || row.Name == "" {
			continue
		}
		st.stateIDs[row.Name] = row.ID
		st.stateNames[row.ID] = row.Name
	}
	st.statesLoaded = true
	return nil
}

// prepareListing ensures the person's personal group is known, runs the
// one conversation import before the first list query, and resolves the
// archived state id. The personal group and import are per signed-in
// person, not per GQLStore.
func (s *GQLStore) prepareListing(ctx context.Context) (groupID, archivedID string, err error) {
	st := personStateFor(s.gql)
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.groupID == "" {
		group, err := s.ensurePersonalGroup(ctx)
		if err != nil {
			return "", "", err
		}
		st.groupID = group
	}
	if !st.imported {
		st.imported = true
		if err := s.importConversations(ctx, st.groupID); err != nil {
			log.Printf("chatloop: chat.conversations.import: %v", err)
		}
	}
	if err := s.loadConversationStatesLocked(ctx, st); err != nil {
		return "", "", err
	}
	archived := st.stateIDs["archived"]
	if archived == "" {
		return "", "", fmt.Errorf("chatloop: conversations workflow has no archived state")
	}
	return st.groupID, archived, nil
}

// CreateSession implements Store: it calls chat.conversation.create
// with title and returns the new Conversations ticket id.
func (s *GQLStore) CreateSession(ctx context.Context, title string) (string, error) {
	raw, err := s.gql.PluginCall(ctx, "chat.conversation.create", map[string]any{"title": title})
	if err != nil {
		return "", fmt.Errorf("chatloop: create conversation: %w", err)
	}
	var out struct {
		TicketID string `json:"ticket_id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("chatloop: decode create conversation: %w", err)
	}
	if strings.TrimSpace(out.TicketID) == "" {
		return "", fmt.Errorf("chatloop: create conversation returned no ticket_id")
	}
	return out.TicketID, nil
}

const listSessionsDoc = `query($g: UUID!, $archived: UUID!) { conversations(filter: {groupId: {_eq: $g}, stateId: {_neq: $archived}}, orderBy: [{field: UPDATED_AT, direction: DESC}], limit: 10) { id title updatedAt stateId } }`

// ListSessions implements Store: the person's ten most recently
// updated conversation tickets in their personal group, archived ones
// left out, newest first. The server orders and caps; the client
// re-sorts (the server may ignore the order) and truncates defensively.
func (s *GQLStore) ListSessions(ctx context.Context) ([]Session, error) {
	groupID, archivedID, err := s.prepareListing(ctx)
	if err != nil {
		return nil, fmt.Errorf("chatloop: list conversations: %w", err)
	}
	raw, err := s.gql.Execute(ctx, listSessionsDoc, map[string]any{"g": groupID, "archived": archivedID})
	if err != nil {
		return nil, fmt.Errorf("chatloop: list conversations: %w", err)
	}
	var out struct {
		Conversations []struct {
			ID        string  `json:"id"`
			Title     *string `json:"title"`
			UpdatedAt *string `json:"updatedAt"`
			StateID   string  `json:"stateId"`
		} `json:"conversations"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("chatloop: decode list conversations: %w", err)
	}
	type ordered struct {
		sess    Session
		updated string
	}
	tmp := make([]ordered, 0, len(out.Conversations))
	for _, m := range out.Conversations {
		if m.ID == "" || (archivedID != "" && m.StateID == archivedID) {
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

const listOpenSessionsDoc = `query($g: UUID!, $archived: UUID!, $scope: String!) { conversations(filter: {groupId: {_eq: $g}, stateId: {_neq: $archived}, openScope: {_eq: $scope}}, orderBy: [{field: TAB_ORDER, direction: ASC}], limit: 50) { id title openScope tabOrder stateId } }`

// ListOpenSessions implements SessionStore: the person's conversation
// tickets open in scope, in their personal group, archived ones left
// out, in tab order. An empty scope is not open anywhere, so it returns
// nothing without a request.
func (s *GQLStore) ListOpenSessions(ctx context.Context, scope string) ([]Session, error) {
	if scope == "" {
		return nil, nil
	}
	groupID, archivedID, err := s.prepareListing(ctx)
	if err != nil {
		return nil, fmt.Errorf("chatloop: list open conversations: %w", err)
	}
	raw, err := s.gql.Execute(ctx, listOpenSessionsDoc, map[string]any{"g": groupID, "archived": archivedID, "scope": scope})
	if err != nil {
		return nil, fmt.Errorf("chatloop: list open conversations: %w", err)
	}
	var out struct {
		Conversations []struct {
			ID        string  `json:"id"`
			Title     *string `json:"title"`
			OpenScope *string `json:"openScope"`
			TabOrder  *int    `json:"tabOrder"`
			StateID   string  `json:"stateId"`
		} `json:"conversations"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("chatloop: decode list open conversations: %w", err)
	}
	sessions := make([]Session, 0, len(out.Conversations))
	for _, m := range out.Conversations {
		if m.ID == "" || (archivedID != "" && m.StateID == archivedID) {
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

const setSessionOpenDoc = `mutation($id: ID!, $in: ConversationsUpdateInput!) { updateConversations(id: $id, input: $in) { id } }`

const renameSessionDoc = `mutation($id: ID!, $in: ConversationsUpdateInput!) { updateConversations(id: $id, input: $in) { id } }`

// SetSessionOpen implements SessionStore: it writes the tab's scope and
// position on the Conversations ticket. An empty scope closes the tab,
// written as the empty string (a null in an update input is ignored).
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

// RenameSession implements SessionStore: it writes the Conversations
// ticket's title. A blank title is refused without a request.
func (s *GQLStore) RenameSession(ctx context.Context, id, title string) error {
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("chatloop: rename conversation: blank title")
	}
	_, err := s.gql.Execute(ctx, renameSessionDoc, map[string]any{
		"id": id,
		"in": map[string]any{"title": title},
	})
	if err != nil {
		return fmt.Errorf("chatloop: rename conversation: %w", err)
	}
	return nil
}

const getTicketStateDoc = `query($id: ID!) { ticketsByID(id: $id) { stateId } }`

// ArchiveSession implements SessionStore: it moves the Conversations
// ticket to archived. A ticket whose workflow state is running is
// refused — the reply must be stopped first.
func (s *GQLStore) ArchiveSession(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("chatloop: archive conversation: no id")
	}
	st := personStateFor(s.gql)
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := s.loadConversationStatesLocked(ctx, st); err != nil {
		return err
	}
	raw, err := s.gql.Execute(ctx, getTicketStateDoc, map[string]any{"id": id})
	if err != nil {
		return fmt.Errorf("chatloop: archive conversation: %w", err)
	}
	var ticket struct {
		Ticket *struct {
			StateID string `json:"stateId"`
		} `json:"ticketsByID"`
	}
	if err := json.Unmarshal(raw, &ticket); err != nil {
		return fmt.Errorf("chatloop: decode archive conversation: %w", err)
	}
	if ticket.Ticket == nil {
		return fmt.Errorf("chatloop: archive conversation: no ticket %s", id)
	}
	switch st.stateNames[ticket.Ticket.StateID] {
	case "running":
		return fmt.Errorf("chatloop: archive conversation %s: the reply is running; stop the reply first", id)
	case "archived":
		return nil
	}
	archivedID := st.stateIDs["archived"]
	if archivedID == "" {
		return fmt.Errorf("chatloop: conversations workflow has no archived state")
	}
	if _, err := s.gql.Execute(ctx, setSessionOpenDoc, map[string]any{
		"id": id,
		"in": map[string]any{"stateId": archivedID},
	}); err != nil {
		return fmt.Errorf("chatloop: archive conversation: %w", err)
	}
	return nil
}

const turnFields = `id commentId ticketId turn role status draftBody thinking toolCalls toolCallId error`

const getCommentDoc = `query($id: ID!, $c: UUID!) { ticketCommentsByID(id: $id) { id ticketId body createdAt } ticketCommentTurns(filter: {commentId: {_eq: $c}}) { ` + turnFields + ` } ticketAttachments(filter: {commentId: {_eq: $c}}) { commentId fileId file { filename mimeType } } }`

const listThreadDoc = `query($t: UUID!) { ticketComments(filter: {ticketId: {_eq: $t}}) { id ticketId body createdAt } ticketCommentTurns(filter: {ticketId: {_eq: $t}}) { ` + turnFields + ` } ticketAttachments(filter: {ticketId: {_eq: $t}}) { commentId fileId file { filename mimeType } } }`

// gqlComment is one TicketComments row on the wire.
type gqlComment struct {
	ID        string  `json:"id"`
	TicketID  string  `json:"ticketId"`
	Body      *string `json:"body"`
	CreatedAt string  `json:"createdAt"`
}

// gqlTurn is one TicketCommentTurns row on the wire: nullable columns
// arrive as pointers, toolCalls as raw JSON.
type gqlTurn struct {
	ID         string          `json:"id"`
	CommentID  string          `json:"commentId"`
	TicketID   string          `json:"ticketId"`
	Turn       int             `json:"turn"`
	Role       string          `json:"role"`
	Status     string          `json:"status"`
	DraftBody  *string         `json:"draftBody"`
	Thinking   *string         `json:"thinking"`
	ToolCalls  json.RawMessage `json:"toolCalls"`
	ToolCallID *string         `json:"toolCallId"`
	Error      *string         `json:"error"`
}

// gqlAttachment is one TicketAttachments row beside its Files row.
type gqlAttachment struct {
	CommentID string `json:"commentId"`
	FileID    string `json:"fileId"`
	File      *struct {
		Filename string `json:"filename"`
		MIMEType string `json:"mimeType"`
	} `json:"file"`
}

func (a gqlAttachment) attachment() Attachment {
	out := Attachment{FileID: a.FileID}
	if a.File != nil {
		out.Name = a.File.Filename
		out.MIME = a.File.MIMEType
	}
	return out
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Get implements Store: it fetches one comment, its turn row and its
// attachments. While the turn row is streaming the content is its
// draftBody, afterwards the comment's body.
func (s *GQLStore) Get(ctx context.Context, id string) (Row, error) {
	raw, err := s.gql.Execute(ctx, getCommentDoc, map[string]any{"id": id, "c": id})
	if err != nil {
		return Row{}, fmt.Errorf("chatloop: get row: %w", err)
	}
	var out struct {
		Comment     *gqlComment     `json:"ticketCommentsByID"`
		Turns       []gqlTurn       `json:"ticketCommentTurns"`
		Attachments []gqlAttachment `json:"ticketAttachments"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Row{}, fmt.Errorf("chatloop: decode get row: %w", err)
	}
	if out.Comment == nil || out.Comment.ID == "" {
		return Row{}, fmt.Errorf("chatloop: no row %s", id)
	}
	var turn *gqlTurn
	for i := range out.Turns {
		if out.Turns[i].CommentID == id {
			turn = &out.Turns[i]
			break
		}
	}
	atts := make([]Attachment, 0, len(out.Attachments))
	for _, a := range out.Attachments {
		if a.CommentID == id {
			atts = append(atts, a.attachment())
		}
	}
	row, _, _ := buildRow(*out.Comment, turn, atts)
	return row, nil
}

// buildRow converts one comment and its optional turn row and
// attachments into the loop's Row. It reports whether a turn row was
// present and the comment's creation time.
func buildRow(c gqlComment, turn *gqlTurn, atts []Attachment) (Row, bool, time.Time) {
	body := derefStr(c.Body)
	created := parseTicketTime(c.CreatedAt)
	row := Row{
		ID:          c.ID,
		SessionID:   c.TicketID,
		Role:        "user",
		Status:      "done",
		Content:     body,
		Attachments: append([]Attachment(nil), atts...),
	}
	if turn == nil {
		return row, false, created
	}
	row.Seq = turn.Turn
	row.Role = turn.Role
	if row.Role == "" {
		row.Role = "user"
	}
	row.Status = turn.Status
	if row.Status == "" {
		row.Status = "done"
	}
	if row.Status == "streaming" {
		row.Content = derefStr(turn.DraftBody)
	} else {
		row.Content = body
	}
	row.Thinking = derefStr(turn.Thinking)
	row.ToolCalls = parseToolCalls(turn.ToolCalls)
	row.ToolCallID = derefStr(turn.ToolCallID)
	row.Error = derefStr(turn.Error)
	return row, true, created
}

// parseToolCalls reads a turn row's toolCalls JSON array, tolerating a
// null, empty or string-wrapped value and both the lowercase and
// capitalized call shapes.
func parseToolCalls(raw json.RawMessage) []ToolCall {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var wrapped string
		if err := json.Unmarshal(raw, &wrapped); err != nil {
			return nil
		}
		trimmed = strings.TrimSpace(wrapped)
		if trimmed == "" || trimmed == "null" {
			return nil
		}
	}
	var wire []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments any    `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wire); err != nil {
		return nil
	}
	var calls []ToolCall
	for _, c := range wire {
		args := ""
		switch a := c.Function.Arguments.(type) {
		case string:
			args = a
		case nil:
			args = ""
		default:
			if rawArgs, err := json.Marshal(a); err == nil {
				args = string(rawArgs)
			}
		}
		calls = append(calls, ToolCall{ID: c.ID, Name: c.Function.Name, Arguments: args})
	}
	return calls
}

func parseTicketTime(s string) time.Time {
	if strings.TrimSpace(s) == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// List implements Store: a ticket's rows in thread order. Turn rows
// order the thread by turn; a comment without a turn row is a person's
// message placed by its createdAt. While a turn row is streaming its
// content is draftBody, afterwards the comment's body.
func (s *GQLStore) List(ctx context.Context, sessionID string) ([]Row, error) {
	raw, err := s.gql.Execute(ctx, listThreadDoc, map[string]any{"t": sessionID})
	if err != nil {
		return nil, fmt.Errorf("chatloop: list rows: %w", err)
	}
	var out struct {
		Comments    []gqlComment    `json:"ticketComments"`
		Turns       []gqlTurn       `json:"ticketCommentTurns"`
		Attachments []gqlAttachment `json:"ticketAttachments"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("chatloop: decode list rows: %w", err)
	}
	turns := make(map[string]*gqlTurn, len(out.Turns))
	for i := range out.Turns {
		t := &out.Turns[i]
		if t.CommentID != "" {
			turns[t.CommentID] = t
		}
	}
	atts := map[string][]Attachment{}
	for _, a := range out.Attachments {
		atts[a.CommentID] = append(atts[a.CommentID], a.attachment())
	}
	type item struct {
		row     Row
		created time.Time
		hasTurn bool
		comment string
	}
	items := make([]item, 0, len(out.Comments))
	for _, c := range out.Comments {
		row, hasTurn, created := buildRow(c, turns[c.ID], atts[c.ID])
		items = append(items, item{row: row, created: created, hasTurn: hasTurn, comment: c.ID})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.hasTurn && b.hasTurn && a.row.Seq != b.row.Seq {
			return a.row.Seq < b.row.Seq
		}
		if !a.created.Equal(b.created) {
			return a.created.Before(b.created)
		}
		if a.hasTurn != b.hasTurn {
			return a.hasTurn
		}
		if a.row.Seq != b.row.Seq {
			return a.row.Seq < b.row.Seq
		}
		return a.row.ID < b.row.ID
	})
	rows := make([]Row, 0, len(items))
	for _, it := range items {
		rows = append(rows, it.row)
	}
	return rows, nil
}

const chatTurnEventsQuery = `subscription { ticketCommentTurnsEvents { eventType resourceType resourceID } }`

// Watch implements Store: one TicketCommentTurns row-events subscription
// plus the ticket stream channel (events(types: ["chat.<ticketID>"])) for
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
				chatTurnEventsQuery,
				func(raw json.RawMessage) {
					turnID, ok := turnRowEventID(raw)
					if !ok {
						return
					}
					commentID, ticketID, ok := s.turnComment(ctx, turnID)
					if !ok || ticketID != sessionID {
						return
					}
					row, err := s.Get(ctx, commentID)
					if err != nil {
						return
					}
					if row.SessionID != sessionID {
						return
					}
					mu.Lock()
					b, streaming := bufs[commentID]
					if streaming {
						if row.Terminal() {
							delete(bufs, commentID)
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

const getTurnRefDoc = `query($id: ID!) { ticketCommentTurnsByID(id: $id) { commentId ticketId } }`

// turnComment resolves a changed turn row id to its comment and ticket
// so a turn-row event can refetch the comment's row.
func (s *GQLStore) turnComment(ctx context.Context, turnID string) (commentID, ticketID string, ok bool) {
	raw, err := s.gql.Execute(ctx, getTurnRefDoc, map[string]any{"id": turnID})
	if err != nil {
		return "", "", false
	}
	var out struct {
		Turn *struct {
			CommentID string `json:"commentId"`
			TicketID  string `json:"ticketId"`
		} `json:"ticketCommentTurnsByID"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Turn == nil || out.Turn.CommentID == "" {
		return "", "", false
	}
	return out.Turn.CommentID, out.Turn.TicketID, true
}

// chatStreamEnvelope extracts one chat chunk envelope from a ticket
// stream ("next" payload on events(types: ["chat.<ticketID>"])): the
// published {stream_id, seq, delta, done} object. It requires the event
// to address this ticket's channel and to carry a stream id, so a
// misrouted frame never injects.
func chatStreamEnvelope(raw json.RawMessage, ticketID string) (streamID string, seq int, delta string, done bool, ok bool) {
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
	want := "chat." + ticketID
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

// turnRowEventID extracts the changed turn row id from a row-events
// "next" payload, accepting only TicketCommentTurns table events.
func turnRowEventID(raw json.RawMessage) (string, bool) {
	var frame struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Data == nil {
		return "", false
	}
	payload, ok := frame.Data["ticketCommentTurnsEvents"]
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
	if !strings.EqualFold(ev.ResourceType, "ticketcommentturns") || ev.ResourceID == "" {
		return "", false
	}
	return ev.ResourceID, true
}
