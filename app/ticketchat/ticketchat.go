package ticketchat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// reloadThrottle is the fastest rate thread reloads relay while a thread
// is streaming: the server coalesces chunks no more often than every 400ms,
// so a 250ms cap stops a reload storm without delaying the steady cadence.
const reloadThrottle = 250 * time.Millisecond

// Executor is the narrow GraphQL surface posting and group resolution need;
// *gql.Client satisfies it, tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// Config configures a TicketChatSource. Endpoint and TicketID are required;
// Title and Description seed the opening message (empty omits it).
// GroupID attributes posted comments; when empty Post resolves it per call.
type Config struct {
	Endpoint    string
	APIKey      string
	GroupID     string
	TicketID    string
	Title       string
	Description string
	HTTP        *http.Client
}

// TicketChatSource is an inputs.ChatSource over one ticket's thread: the
// ticket header (title + description) followed by its ticketComments rows,
// filtered by ticketId and kept live by the ticketComments subscription.
// Comment rows map through the TicketCommentTurns role (omni core's typed
// side table, one row per comment) and fall back to the commentDetails role
// (the table mci keeps its pipeline facts in) to the glimmer roles (user,
// assistant, thinking, tool, approval, system); a comment with neither row
// keeps the historic user rule, and an approval's verdict is the comment's
// resolution. The header renders as the opening assistant message
// framing what the thread is about.
//
// The subscription is coarse (any comment, details or turn event re-pages
// the whole thread), so every Change published is ChangeReload; streaming
// token-level updates don't apply to a comment log.
//
// **invariant:** Page always serves the header first (when Title or
// Description is set) followed by the comment rows in server order, so
// index 0 is the header whenever one exists.
// **invariant:** a comment's role, tool and approval facts come from its
// TicketCommentTurns row when it has one, else from its commentDetails row;
// action, brief and filed always come from commentDetails.
// **invariant:** every Change published is ChangeReload — the inner
// subscription is coarse, and per-row insert/update deltas are never
// synthesized from it.
type TicketChatSource struct {
	inner      *gqlsource.Source
	innerUnsub func()
	// details watches the commentDetails table: a details update (the
	// streaming flip, usage) leaves the comment row untouched, so the
	// comment subscription alone would miss it.
	details      *gqlsource.Source
	detailsUnsub func()
	// turns watches the TicketCommentTurns table: the live text (draftBody),
	// the streaming flip and tool outcomes land there without touching the
	// comment row, so the comment subscription alone would miss them.
	turns      *gqlsource.Source
	turnsUnsub func()
	slots      []*pageSlot     // page results in arrival order, delivered by Poll
	delivered  map[string]bool // comment ids served since the last offset-0 page
	changes    core.Publisher[data.Change[inputs.ChatMessage]]

	mu          sync.Mutex
	ticketID    string
	title       string
	description string
	groupID     string
	pageErr     error
	lastRelay   time.Time
}

// TicketChatSource implements glimmer's ChatSource.
var _ inputs.ChatSource = (*TicketChatSource)(nil)

// New builds a TicketChatSource. It starts dormant: Page serves empty
// windows and Watch blocks until Activate wakes it — the gqlsource
// lifecycle, so a source built for a page that never becomes visible costs
// nothing. Bind it (Chat.SetSource), then call Activate.
func New(cfg Config) *TicketChatSource {
	inner := gqlsource.New(gqlsource.Config{
		Endpoint: cfg.Endpoint,
		APIKey:   cfg.APIKey,
		Query:    "ticketComments",
		Fields: []gqlsource.Field{
			{Name: "id"},
			{Name: "body"},
			{Name: "resolution"},
			{Name: "authorId"},
		},
		Filter: ticketFilter(cfg.TicketID),
		HTTP:   cfg.HTTP,
	})
	details := gqlsource.New(gqlsource.Config{
		Endpoint: cfg.Endpoint,
		APIKey:   cfg.APIKey,
		Query:    "commentDetails",
		Fields:   []gqlsource.Field{{Name: "commentId"}},
		HTTP:     cfg.HTTP,
	})
	turns := gqlsource.New(gqlsource.Config{
		Endpoint: cfg.Endpoint,
		APIKey:   cfg.APIKey,
		Query:    "ticketCommentTurns",
		Fields:   []gqlsource.Field{{Name: "commentId"}},
		Filter:   ticketFilter(cfg.TicketID),
		HTTP:     cfg.HTTP,
	})
	s := &TicketChatSource{inner: inner, details: details, turns: turns, ticketID: cfg.TicketID, title: cfg.Title, description: cfg.Description, groupID: cfg.GroupID}
	if strings.TrimSpace(cfg.TicketID) == "" {
		inner.SetSuspended(true)
		details.SetSuspended(true)
		turns.SetSuspended(true)
	}
	s.innerUnsub = inner.Changes().Subscribe(func(inputs.Change) {
		s.relayReload()
	})
	s.detailsUnsub = details.Changes().Subscribe(func(inputs.Change) {
		s.relayReload()
	})
	s.turnsUnsub = turns.Changes().Subscribe(func(inputs.Change) {
		s.relayReload()
	})
	return s
}

// relayReload publishes one coarse ChangeReload for an inner thread event,
// throttled to one per reloadThrottle: a 400ms server cadence passes
// through, a burst coalesces to the first. Every Change stays a
// ChangeReload — the subscription is coarse — and Chat re-pages cheaply, so
// dropping an intermediate reload loses nothing (the next page reads the
// latest rows).
func (s *TicketChatSource) relayReload() {
	s.mu.Lock()
	now := time.Now()
	if now.Sub(s.lastRelay) < reloadThrottle {
		s.mu.Unlock()
		return
	}
	s.lastRelay = now
	s.mu.Unlock()
	s.changes.Publish(data.Change[inputs.ChatMessage]{Kind: data.ChangeReload})
}

// allowRelayAt reports whether a reload at now would relay given last, and
// the new last. Pure for testability — relayReload owns the clock.
func allowRelayAt(now, last time.Time) (allow bool, next time.Time) {
	if now.Sub(last) < reloadThrottle {
		return false, last
	}
	return true, now
}

// pageErrKey is the log-sampling key for a page failure: rate limits all
// map to one key (their retry-after text changes call to call), every
// other error keys by its message. A nil error keys empty.
func pageErrKey(err error) string {
	if err == nil {
		return ""
	}
	var rl gqlsource.RateLimitedError
	if errors.As(err, &rl) {
		return "rate-limited"
	}
	return err.Error()
}

// ticketFilter returns the ticket-scoped filter for ticketID, or nil when
// no ticket is selected. ticketComments and TicketCommentTurns both carry a
// ticketId column, so the same filter scopes either. An empty ticketId is
// never a valid UUID, so it
// must never reach the server literal — the engine would reject it instead
// of returning nothing. The value nests under _eq: the engine types the
// column as UUIDFilter (an operator object), and a flat scalar fails
// validation instead of matching.
func ticketFilter(ticketID string) map[string]any {
	if strings.TrimSpace(ticketID) == "" {
		return nil
	}
	return map[string]any{"ticketId": map[string]any{"_eq": ticketID}}
}

// Activate wakes the source from its dormant state: Page fetches, and a
// Watch already waiting connects. Idempotent. Call it on the UI goroutine
// once the bound Chat is visible — typically right after SetSource.
func (s *TicketChatSource) Activate() {
	s.inner.Activate()
	s.details.Activate()
	s.turns.Activate()
}

// Watch keeps the thread's subscriptions (comments, details and turn rows)
// open so new comments and live text re-page the bound Chat live. Run it in
// its own goroutine — it blocks until ctx
// is cancelled — and only after Activate, which unblocks the dormant gate:
//
//	go src.Watch(ctx)
//
// Without it the source is a snapshot: paging still works, but nothing
// pushes. Cancel ctx to tear the subscription down; Close (or rebinding
// the Chat) drops the local subscription.
func (s *TicketChatSource) Watch(ctx context.Context) {
	go s.details.Watch(ctx)
	go s.turns.Watch(ctx)
	s.inner.Watch(ctx)
}

// SetAuthFailFn installs a callback the inner source invokes once on an
// HTTP 401 — the hook a host uses to prompt for a token instead of
// silently showing an empty thread. The callback fires on the fetch
// goroutine; marshal UI work back before touching widgets.
func (s *TicketChatSource) SetAuthFailFn(fn func()) {
	s.inner.SetAuthFailFn(fn)
	s.details.SetAuthFailFn(fn)
	s.turns.SetAuthFailFn(fn)
}

// Close detaches the inner subscription. Idempotent.
func (s *TicketChatSource) Close() {
	if s.innerUnsub != nil {
		s.innerUnsub()
		s.innerUnsub = nil
	}
	if s.detailsUnsub != nil {
		s.detailsUnsub()
		s.detailsUnsub = nil
	}
	if s.turnsUnsub != nil {
		s.turnsUnsub()
		s.turnsUnsub = nil
	}
}

// Changes is the broadcast point a bound Chat watches for thread deltas.
func (s *TicketChatSource) Changes() *core.Publisher[data.Change[inputs.ChatMessage]] {
	return &s.changes
}

// Poll delivers inner fetch results and subscription events queued by
// background goroutines. Must be called on the UI goroutine - Chat.Update
// does this automatically for a bound source.
func (s *TicketChatSource) Poll() {
	s.inner.Poll()
	s.details.Poll()
	s.turns.Poll()
	for {
		s.mu.Lock()
		if len(s.slots) == 0 || s.slots[0].fn == nil {
			s.mu.Unlock()
			return
		}
		fn := s.slots[0].fn
		s.slots = s.slots[1:]
		s.mu.Unlock()
		fn()
	}
}

// pageSlot reserves one page result's place in line: Page results reach the
// bound Chat in the order the inner source delivered them, even though each
// waits on its own details fetch — a stale page never lands after a newer one.
type pageSlot struct{ fn func() }

// reserve takes the next place in line. Call it on the UI goroutine, where
// the inner source delivers.
func (s *TicketChatSource) reserve() *pageSlot {
	sl := &pageSlot{}
	s.mu.Lock()
	s.slots = append(s.slots, sl)
	s.mu.Unlock()
	return sl
}

// fill hands sl its delivery, run on the UI goroutine at a Poll once every
// earlier slot has delivered.
func (s *TicketChatSource) fill(sl *pageSlot, fn func()) {
	s.mu.Lock()
	sl.fn = fn
	s.mu.Unlock()
}

// Refresh re-pages the thread from the server now. Call it after a mutation
// the subscription has no finer signal for, so a posted comment appears even
// when the subscription event is delayed or lost. Safe from any goroutine;
// the reload lands via Poll on the UI thread. Explicit, so it resets the
// streaming throttle — the next inner event relays at once.
func (s *TicketChatSource) Refresh() {
	s.mu.Lock()
	s.lastRelay = time.Time{}
	s.mu.Unlock()
	s.inner.Reload()
}

// TicketID reports the ticket the source is bound to.
func (s *TicketChatSource) TicketID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ticketID
}

// PageError reports the last thread fetch failure, or nil when the latest
// fetch succeeded. Hosts surface it once per binding so a dead thread says
// why instead of showing blank gray.
func (s *TicketChatSource) PageError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pageErr
}

// Page serves one window of the thread, the header leading the first
// (offset 0) window only. parent is ignored — the thread is flat. limit <= 0
// pages the inner default window. Total is -1 (streaming): offset 0 restarts
// the inner cursor and any later offset continues it, so a bound Chat reads
// the whole thread by paging until an empty window (data.FetchAll) — a long
// thread is never cut at the first page, and the header never repeats.
// done runs on the UI goroutine via Poll, like every gqlsource.
func (s *TicketChatSource) Page(parent data.Key, offset, limit int, done func(data.Page[inputs.ChatMessage], error)) {
	if done == nil {
		return
	}
	s.mu.Lock()
	ticketID := s.ticketID
	s.mu.Unlock()
	s.inner.Page("", offset, limit, func(p inputs.Page, err error) {
		if err != nil {
			s.mu.Lock()
			prev := s.pageErr
			s.pageErr = err
			s.mu.Unlock()
			// Log failures on transition only: a dead thread logs once
			// per distinct failure, not once per page. Rate limits
			// key by kind — their retry-after text changes every
			// call and would otherwise defeat the sampling.
			if pageErrKey(err) != pageErrKey(prev) {
				log.Printf("ticketchat: page thread %s: %v", ticketID, err)
			}
			done(data.Page[inputs.ChatMessage]{Total: -1}, err)
			return
		}
		s.mu.Lock()
		s.pageErr = nil
		s.mu.Unlock()
		type commentRow struct {
			id, body string
			record   map[string]any
		}
		// Every comment row is collected, empty body included: a streaming
		// turn row carries the live text for a comment whose body is still
		// empty. The skip rule applies at delivery, once the turn rows are
		// known (see commentText).
		var rows []commentRow
		ids := make([]string, 0, len(p.Items))
		for _, row := range p.Items {
			rows = append(rows, commentRow{string(row.Key), gqlsource.FormatRecordValue(row.Record, "body"), row.Record})
			ids = append(ids, string(row.Key))
		}
		finish := func(byID map[string]*commentDetails, byTurn map[string]*commentTurn) {
			// The header is read at delivery, not at the Page call: the
			// details fetch widens the window in which SetTicket lands, and a
			// page must carry the newest header.
			s.mu.Lock()
			ticketID, title, desc := s.ticketID, s.title, s.description
			s.mu.Unlock()
			msgs := make([]inputs.ChatMessage, 0, len(rows)+1)
			if header := headerText(title, desc); header != "" && offset == 0 {
				msgs = append(msgs, inputs.ChatMessage{
					ID:   "ticket:" + ticketID,
					Role: inputs.ChatRoleAssistant,
					Text: header,
				})
			}
			// The inner cursor is shared by every in-flight paging walk; when a
			// walk's later window lands after another walk restarted the
			// cursor, it re-reads rows already served. Serve each id once per
			// restart so the transcript never double-feeds.
			s.mu.Lock()
			if offset == 0 || s.delivered == nil {
				s.delivered = map[string]bool{}
			}
			var fresh []inputs.ChatMessage
			for _, r := range rows {
				if offset > 0 && s.delivered[r.id] {
					continue
				}
				// A comment with no body and no live text is skipped; it is
				// not marked delivered, so it shows once its turn streams.
				if strings.TrimSpace(commentText(r.body, byTurn[r.id])) == "" {
					continue
				}
				s.delivered[r.id] = true
				fresh = append(fresh, messageFromRows(r.id, r.body, r.record, byID[r.id], byTurn[r.id]))
			}
			s.mu.Unlock()
			msgs = append(msgs, fresh...)
			done(data.Page[inputs.ChatMessage]{Items: msgs, Total: -1}, nil)
		}
		slot := s.reserve()
		if len(ids) == 0 {
			s.fill(slot, func() { finish(nil, nil) })
			return
		}
		// Further queries for the page's details and turn rows, off the UI
		// goroutine; the joined result lands on the next Poll.
		go func() {
			byID, err := s.fetchDetails(context.Background(), ids)
			if err != nil {
				// The details table is an enhancement: a thread still
				// lists as plain rows when it cannot be read.
				log.Printf("ticketchat: comment details for thread %s: %v", ticketID, err)
			}
			byTurn, err := s.fetchTurns(context.Background(), ids)
			if err != nil {
				// The turns table is an enhancement too: a thread still
				// lists from the comment and details rows alone.
				log.Printf("ticketchat: comment turns for thread %s: %v", ticketID, err)
			}
			s.fill(slot, func() { finish(byID, byTurn) })
		}()
	})
}

// commentDetails is one commentDetails row, the columns a chat row reads.
type commentDetails struct {
	CommentID      string `json:"commentId"`
	Role           string `json:"role"`
	Tool           string `json:"tool"`
	ToolArgs       string `json:"toolArgs"`
	ToolOutput     string `json:"toolOutput"`
	ToolStatus     string `json:"toolStatus"`
	ProposalID     string `json:"proposalId"`
	ProposalName   string `json:"proposalName"`
	ProposalDetail string `json:"proposalDetail"`
	Action         string `json:"action"`
	Brief          string `json:"brief"`
	Filed          string `json:"filed"`
}

const commentDetailsQuery = `query($ids: [UUID!]!) {
  commentDetails(filter: {commentId: {_in: $ids}}) { commentId role tool toolArgs toolOutput toolStatus proposalId proposalName proposalDetail action brief filed }
}`

// fetchDetails reads the commentDetails rows for ids, keyed by comment id.
func (s *TicketChatSource) fetchDetails(ctx context.Context, ids []string) (map[string]*commentDetails, error) {
	raw, err := s.inner.Execute(ctx, commentDetailsQuery, map[string]any{"ids": ids})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Details []commentDetails `json:"commentDetails"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode comment details: %w", err)
	}
	out := make(map[string]*commentDetails, len(resp.Details))
	for i := range resp.Details {
		out[resp.Details[i].CommentID] = &resp.Details[i]
	}
	return out, nil
}

// commentTurn is one TicketCommentTurns row, the columns a chat row reads.
type commentTurn struct {
	CommentID      string          `json:"commentId"`
	Role           string          `json:"role"`
	Status         string          `json:"status"`
	DraftBody      string          `json:"draftBody"`
	ToolName       string          `json:"toolName"`
	ToolArgs       json.RawMessage `json:"toolArgs"`
	ToolOutput     string          `json:"toolOutput"`
	ToolOutcome    string          `json:"toolOutcome"`
	ProposalID     string          `json:"proposalId"`
	ProposalName   string          `json:"proposalName"`
	ProposalDetail string          `json:"proposalDetail"`
}

const commentTurnsQuery = `query($ids: [UUID!]!) {
  ticketCommentTurns(filter: {commentId: {_in: $ids}}) { commentId role status draftBody toolName toolArgs toolOutput toolOutcome proposalId proposalName proposalDetail }
}`

// fetchTurns reads the TicketCommentTurns rows for ids, keyed by comment id.
func (s *TicketChatSource) fetchTurns(ctx context.Context, ids []string) (map[string]*commentTurn, error) {
	raw, err := s.inner.Execute(ctx, commentTurnsQuery, map[string]any{"ids": ids})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Turns []commentTurn `json:"ticketCommentTurns"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode comment turns: %w", err)
	}
	out := make(map[string]*commentTurn, len(resp.Turns))
	for i := range resp.Turns {
		out[resp.Turns[i].CommentID] = &resp.Turns[i]
	}
	return out, nil
}

// commentText is the text a comment row shows: its body, except a streaming
// turn row shows its live draft while there is one. An empty result is the
// skip rule: a comment with no body and no live text never reaches the
// thread.
func commentText(body string, t *commentTurn) string {
	if t != nil && strings.EqualFold(strings.TrimSpace(t.Status), "streaming") && strings.TrimSpace(t.DraftBody) != "" {
		return t.DraftBody
	}
	return body
}

// turnToolArgs renders a turn row's JSON toolArgs: a JSON string shows as the
// string itself (the call text), anything else as compact JSON.
func turnToolArgs(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return str
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}

// messageFromRecord maps one ticketComments row to a ChatMessage from its
// details row alone (see messageFromRows).
func messageFromRecord(id, body string, record map[string]any, d *commentDetails) inputs.ChatMessage {
	return messageFromRows(id, body, record, d, nil)
}

// messageFromRows maps one ticketComments row to a ChatMessage: the role
// selects the glimmer role (user, assistant, thinking, tool, approval,
// system; a comment with neither side row keeps the historic user rule),
// and tool and approval rows carry Detail and Meta from the row facts
// (output, status, proposal) and the comment's resolution (the approval
// verdict) so the widget can expand and verdict without another fetch.
// Role, tool and approval facts come from the turn row when it has one,
// else from the details row; action, brief and filed always come from the
// details row. A streaming turn row shows its draft body as the text.
func messageFromRows(id, body string, record map[string]any, d *commentDetails, t *commentTurn) inputs.ChatMessage {
	if d == nil {
		d = &commentDetails{}
	}
	role := d.Role
	tool, toolArgs, toolOutput, callStatus := d.Tool, d.ToolArgs, d.ToolOutput, d.ToolStatus
	proposalID, proposalName, proposalDetail := d.ProposalID, d.ProposalName, d.ProposalDetail
	if t != nil {
		if t.Role != "" {
			role = t.Role
		}
		tool, toolArgs, toolOutput = t.ToolName, turnToolArgs(t.ToolArgs), t.ToolOutput
		callStatus = t.ToolOutcome
		proposalID, proposalName, proposalDetail = t.ProposalID, t.ProposalName, t.ProposalDetail
	}
	msg := inputs.ChatMessage{ID: id, Role: roleFor(role), Text: commentText(body, t)}
	switch msg.Role {
	case inputs.ChatRoleTool:
		if tool != "" {
			msg.Text = tool
		}
		if toolOutput != "" {
			msg.Detail = toolOutput
		} else {
			msg.Detail = toolArgs
		}
		meta := map[string]string{}
		if status := toolStatus(callStatus); status != "" {
			meta["status"] = status
		}
		if tool != "" {
			meta["tool"] = tool
		}
		if len(meta) > 0 {
			msg.Meta = meta
		}
	case inputs.ChatRoleApproval:
		msg.Detail = proposalDetail
		meta := map[string]string{}
		if decision := decisionFor(gqlsource.FormatRecordValue(record, "resolution")); decision != "" {
			meta["decision"] = decision
		}
		if proposalID != "" {
			meta["proposalId"] = proposalID
		}
		if proposalName != "" {
			meta["proposal"] = proposalName
		}
		if len(meta) > 0 {
			msg.Meta = meta
		}
	}
	// Host actions ride beside the role (e.g. action=open_new_page with a
	// brief on an assistant comment): surface them in Meta so the host can
	// act without parsing prose.
	if strings.TrimSpace(d.Action) != "" {
		if msg.Meta == nil {
			msg.Meta = map[string]string{}
		}
		msg.Meta["action"] = d.Action
		if strings.TrimSpace(d.Brief) != "" {
			msg.Meta["brief"] = d.Brief
		}
	}
	// Tickets the comment filed (mci stamps them on the reply or tool row
	// that filed them) ride as a comma-joined id list, so the host can show
	// each one where it was filed.
	if ids := filedIDs(d.Filed); len(ids) > 0 {
		if msg.Meta == nil {
			msg.Meta = map[string]string{}
		}
		msg.Meta[MetaFiled] = strings.Join(ids, ",")
	}
	return msg
}

// toolStatus maps the details' tool_status or the turn's tool_outcome onto
// the chat widget's status words: running stays, ok and declined are done
// (a declined call ended, as the built-in chat loop shows it), error stays.
func toolStatus(status string) string {
	switch s := strings.ToLower(strings.TrimSpace(status)); s {
	case "ok", "declined":
		return "done"
	default:
		return s
	}
}

// decisionFor maps an approval comment's resolution onto the verdict the
// widget reads: accepted allows, rejected denies, anything else is pending.
func decisionFor(resolution string) string {
	switch strings.ToLower(strings.TrimSpace(resolution)) {
	case "accepted":
		return "allow"
	case "rejected":
		return "deny"
	default:
		return ""
	}
}

// MetaFiled is the ChatMessage.Meta key listing, comma-joined, the ticket
// ids the message filed. Split it with FiledIDs.
const MetaFiled = "filed"

// FiledIDs reads a message's filed ticket ids from its Meta.
func FiledIDs(meta map[string]string) []string {
	var out []string
	for _, id := range strings.Split(meta[MetaFiled], ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// filedIDs reads the details' filed column, a space-separated id list.
func filedIDs(filed string) []string {
	var out []string
	for _, s := range strings.Fields(filed) {
		if !strings.Contains(s, ",") {
			out = append(out, s)
		}
	}
	return out
}

// roleFor maps a details role to a glimmer role. Empty or missing keeps the
// historic rule (plain user discussion); unknown values do too rather than
// blanking the thread.
func roleFor(role string) inputs.ChatRole {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "assistant":
		return inputs.ChatRoleAssistant
	case "thinking":
		return inputs.ChatRoleThinking
	case "tool":
		return inputs.ChatRoleTool
	case "approval":
		return inputs.ChatRoleApproval
	case "system":
		return inputs.ChatRoleSystem
	default:
		return inputs.ChatRoleUser
	}
}

// SetTicket repoints the source at another ticket: the header is replaced
// and the comment filter swaps, re-paging the bound Chat from the top.
// Must be called on the UI goroutine. Explicit navigation resets the
// streaming throttle so the re-filter relays at once.
func (s *TicketChatSource) SetTicket(ticketID, title, description string) {
	s.mu.Lock()
	same := s.ticketID == ticketID
	s.ticketID, s.title, s.description = ticketID, title, description
	s.lastRelay = time.Time{}
	s.mu.Unlock()
	// SetFilter re-pages on change; when only the header moved it no-ops,
	// so republish to carry the new header through.
	s.inner.SetFilter(ticketFilter(ticketID))
	s.inner.SetSuspended(strings.TrimSpace(ticketID) == "")
	s.details.SetSuspended(strings.TrimSpace(ticketID) == "")
	s.turns.SetFilter(ticketFilter(ticketID))
	s.turns.SetSuspended(strings.TrimSpace(ticketID) == "")
	if same {
		s.changes.Publish(data.Change[inputs.ChatMessage]{Kind: data.ChangeReload})
	}
}

// headerText renders the ticket header message, or "" when there is
// nothing to say (no title and no description).
func headerText(title, description string) string {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	switch {
	case title != "" && description != "":
		return title + "\n\n" + description
	default:
		return title + description
	}
}

// PluginCaller is the reverse-RPC surface ExplainViaMCI needs;
// *gql.Client satisfies it, tests substitute a fake.
type PluginCaller interface {
	PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error)
}

// ExplainViaMCI summarizes one ticket thread through mci.explain: the
// desktop never dials a model for this — the turn runs on mci's
// interactive lane under admission control and the leak policy. Only
// user messages cross; the answer is ephemeral, never posted as a
// comment. An unreachable mci (or a blank summary) returns an error for
// the caller's onError path.
func ExplainViaMCI(ctx context.Context, exec PluginCaller, title, description string, comments []inputs.ChatMessage) (string, error) {
	req := make([]map[string]string, 0, len(comments))
	for _, m := range comments {
		if m.Role != inputs.ChatRoleUser || strings.TrimSpace(m.Text) == "" {
			continue
		}
		req = append(req, map[string]string{"text": m.Text})
	}
	raw, err := exec.PluginCall(ctx, "mci.explain", map[string]any{
		"title": title, "description": description, "comments": req,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Summary) == "" {
		return "", fmt.Errorf("the model returned no summary (it may have stopped while still reasoning)")
	}
	return out.Summary, nil
}

// Post publishes text as a comment on the source's ticket. The comment
// arrives back through the subscription — the caller must not also append
// it locally, or it will double-add. GroupID resolves per call when the
// source wasn't configured with one (intake happens at human speed, so the
// extra roundtrip is cheaper than a staleness bug).
func (s *TicketChatSource) Post(ctx context.Context, exec Executor, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to post")
	}
	s.mu.Lock()
	groupID, ticketID := s.groupID, s.ticketID
	s.mu.Unlock()
	if strings.TrimSpace(ticketID) == "" {
		return fmt.Errorf("no ticket selected")
	}
	if groupID == "" {
		var err error
		if groupID, err = ResolveGroupID(ctx, exec); err != nil {
			return err
		}
	}
	authorID, err := resolveAuthorID(ctx, exec)
	if err != nil {
		return err
	}
	_, err = exec.Execute(ctx,
		`mutation($in: TicketCommentsCreateInput!){ createTicketComments(input:$in){ id } }`,
		map[string]any{"in": map[string]any{
			"groupId":  groupID,
			"ticketId": ticketID,
			"authorId": authorID,
			"body":     text,
		}})
	if err != nil {
		return fmt.Errorf("post ticket comment: %w", err)
	}
	log.Printf("ticketchat: posted comment on ticket %s", ticketID)
	return nil
}

// resolveAuthorID returns the human user a comment posts as: the first
// HUMAN user visible to the key, the same rule intake uses for owner
// attribution. The comments table carries a non-null author_id, so posting
// without one fails validation instead of filing anonymously.
func resolveAuthorID(ctx context.Context, exec Executor) (string, error) {
	raw, err := exec.Execute(ctx, `{ users { id kind } }`, nil)
	if err != nil {
		return "", fmt.Errorf("look up users: %w", err)
	}
	var resp struct {
		Users []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode users: %w", err)
	}
	for _, u := range resp.Users {
		if strings.EqualFold(u.Kind, "human") {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("no HUMAN user on the server to author the comment as")
}

// ResolveGroupID returns the first group id — the attribution group a
// posted comment files under. Mirrors taskintake's group resolution without
// pulling the whole Task template identity along.
func ResolveGroupID(ctx context.Context, exec Executor) (string, error) {
	raw, err := exec.Execute(ctx, `{ groups { id } }`, nil)
	if err != nil {
		return "", fmt.Errorf("look up groups: %w", err)
	}
	var resp struct {
		Groups []struct {
			ID string `json:"id"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode groups: %w", err)
	}
	if len(resp.Groups) == 0 {
		return "", fmt.Errorf("no groups on the server to file the comment under")
	}
	return resp.Groups[0].ID, nil
}
