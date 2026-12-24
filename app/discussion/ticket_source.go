package discussion

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/viewer"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Executor is the GraphQL surface the joins need; *gql.Client satisfies it,
// tests substitute a fake server behind a real client.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// unverifiedFlag is the chip an inbound mail whose authentication verdict
// failed carries.
var unverifiedFlag = inputs.CommentFlag{
	Label: "Unverified sender", Tone: "warning",
	Help: "SPF and DKIM checks did not pass for this sender.",
}

// Config configures a TicketSource. Endpoint (or Exec) and TicketID are
// required. MeID, when set, pins the viewer id Mine compares against;
// when empty the source resolves it with app/viewer's one `{ viewer { id } }`
// lookup — the same signed-in person every other garnish writer signs as,
// never the first human on a list.
type Config struct {
	Endpoint string
	APIKey   string
	HTTP     *http.Client
	Exec     Executor
	TicketID string
	MeID     string
}

// TicketSource is an inputs.DiscussionSource over one ticket: a live query
// over its ticketComments, joined client-side with the comment anchors,
// attachments, authors, audience groups, the comms message log and mci's
// commentDetails. An mci row whose role is thinking or tool is left out of
// the thread; assistant and user rows show.
//
// The subscription is coarse: any comment event republishes one
// ChangeReload and the widget re-pages the whole thread.
//
// **invariant:** Page at offset 0 always re-reads the server; later offsets
// slice that read, so one reload sees one consistent snapshot.
// **invariant:** Page's done runs on the UI goroutine via Poll.
type TicketSource struct {
	exec    Executor
	inner   *gqlsource.Source
	unsub   func()
	changes core.Publisher[data.Change[inputs.Comment]]

	mu       sync.Mutex
	ticketID string
	meID     string
	cache    []inputs.Comment
	cacheFor string
	files    map[string]string // commentID+"\x00"+name -> file id, from the last read
	queue    []func()
}

var _ inputs.DiscussionSource = (*TicketSource)(nil)

// NewTicketSource builds a dormant source; Activate wakes it and Watch
// keeps the subscription open.
func NewTicketSource(cfg Config) *TicketSource {
	exec := cfg.Exec
	if exec == nil {
		c := gql.New(cfg.Endpoint, cfg.APIKey)
		if cfg.HTTP != nil {
			c.HTTP = cfg.HTTP
		}
		exec = c
	}
	inner := gqlsource.New(gqlsource.Config{
		Endpoint: cfg.Endpoint,
		APIKey:   cfg.APIKey,
		Query:    "ticketComments",
		Fields:   []gqlsource.Field{{Name: "id"}},
		Filter:   ticketFilter(cfg.TicketID),
		HTTP:     cfg.HTTP,
	})
	s := &TicketSource{exec: exec, inner: inner, ticketID: cfg.TicketID, meID: cfg.MeID}
	if strings.TrimSpace(cfg.TicketID) == "" {
		inner.SetSuspended(true)
	}
	s.unsub = inner.Changes().Subscribe(func(inputs.Change) {
		s.changes.Publish(data.Change[inputs.Comment]{Kind: data.ChangeReload})
	})
	return s
}

// ticketFilter is the ticketComments filter for id, nil when none — an
// empty id is never a valid UUID and must not reach the server.
func ticketFilter(id string) map[string]any {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	return map[string]any{"ticketId": map[string]any{"_eq": id}}
}

// Changes is the broadcast point the bound Discussion watches.
func (s *TicketSource) Changes() *core.Publisher[data.Change[inputs.Comment]] { return &s.changes }

// Activate wakes the source from its dormant state.
func (s *TicketSource) Activate() { s.inner.Activate() }

// Watch keeps the ticketComments subscription open until ctx ends. Run it
// in its own goroutine after Activate.
func (s *TicketSource) Watch(ctx context.Context) { s.inner.Watch(ctx) }

// SetAuthFailFn installs the callback invoked once on an HTTP 401.
func (s *TicketSource) SetAuthFailFn(fn func()) { s.inner.SetAuthFailFn(fn) }

// Close detaches the subscription. Idempotent.
func (s *TicketSource) Close() {
	if s.unsub != nil {
		s.unsub()
		s.unsub = nil
	}
}

// Refresh re-pages the thread now, for a mutation whose subscription event
// may be late. Safe from any goroutine; the reload lands via Poll.
func (s *TicketSource) Refresh() { s.inner.Reload() }

// TicketID reports the ticket the source is bound to.
func (s *TicketSource) TicketID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ticketID
}

// SetTicket repoints the source and republishes ChangeReload. UI goroutine.
func (s *TicketSource) SetTicket(id string) {
	s.mu.Lock()
	s.ticketID = id
	s.cache, s.cacheFor = nil, ""
	s.mu.Unlock()
	s.inner.SetFilter(ticketFilter(id))
	s.inner.SetSuspended(strings.TrimSpace(id) == "")
	s.changes.Publish(data.Change[inputs.Comment]{Kind: data.ChangeReload})
}

// Poll delivers fetch results and subscription events on the UI goroutine.
func (s *TicketSource) Poll() {
	s.inner.Poll()
	s.mu.Lock()
	q := s.queue
	s.queue = nil
	s.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (s *TicketSource) post(fn func()) {
	s.mu.Lock()
	s.queue = append(s.queue, fn)
	s.mu.Unlock()
}

// Page serves the whole thread (parent is ignored: the widget threads by
// ParentID). Offset 0 re-reads; later offsets slice that read.
func (s *TicketSource) Page(_ data.Key, offset, limit int, done func(data.Page[inputs.Comment], error)) {
	if done == nil {
		return
	}
	s.mu.Lock()
	id := s.ticketID
	s.mu.Unlock()
	if offset > 0 {
		s.mu.Lock()
		rows := s.cache
		s.mu.Unlock()
		done(window(rows, offset, limit), nil)
		return
	}
	if strings.TrimSpace(id) == "" {
		s.post(func() { done(data.Page[inputs.Comment]{}, nil) })
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		rows, files, err := s.fetch(ctx, id)
		s.post(func() {
			s.mu.Lock()
			if s.ticketID != id {
				// Repointed while fetching: serve what the newer read left.
				rows, files, err = nil, nil, nil
				if s.cacheFor == s.ticketID {
					rows = s.cache
				}
			} else if err == nil {
				s.cache, s.cacheFor, s.files = rows, id, files
			}
			s.mu.Unlock()
			if err != nil {
				done(data.Page[inputs.Comment]{Total: -1}, err)
				return
			}
			done(window(rows, 0, limit), nil)
		})
	}()
}

// Comment returns the row with id from the last read.
func (s *TicketSource) Comment(id string) (inputs.Comment, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.cache {
		if c.ID == id {
			return c, true
		}
	}
	return inputs.Comment{}, false
}

// AttachmentFileID returns the Files row id behind a comment's attachment
// chip, from the last read.
func (s *TicketSource) AttachmentFileID(commentID, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.files[commentID+"\x00"+name]
}

func window(rows []inputs.Comment, offset, limit int) data.Page[inputs.Comment] {
	total := len(rows)
	offset = max(0, min(offset, total))
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return data.Page[inputs.Comment]{Items: append([]inputs.Comment(nil), rows[offset:end]...), Total: total}
}

func quote(s string) string { return strconv.Quote(s) }

func inList(ids []string) string {
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = quote(id)
	}
	return "[" + strings.Join(q, ",") + "]"
}

// distinctIDs collects the non-empty distinct values of keys across rows, in
// first-seen order.
func distinctIDs(rows []map[string]any, keys ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rows {
		for _, k := range keys {
			v := str(r, k)
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// rows runs one list query and returns its rows.
func (s *TicketSource) rows(ctx context.Context, root, doc string) ([]map[string]any, error) {
	raw, err := s.exec.Execute(ctx, doc, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", root, err)
	}
	var resp map[string][]map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("%s: decode: %w", root, err)
	}
	return resp[root], nil
}

func str(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return v
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05Z07"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// side holds the joined tables a comment row maps through.
type side struct {
	anchors  map[string]map[string]any
	attached map[string][]map[string]any
	messages map[string]map[string]any
	hidden   map[string]bool
	users    map[string]string
	groups   map[string]map[string]any
	ticketGp string
	me       string
}

// fetch reads the thread and its joins. The viewer id (Mine) comes from
// app/viewer's one `{ viewer { id } }` lookup when Config.MeID is empty —
// the signed-in person, never the first human on a list. A key with no
// viewer fails the read rather than guessing someone as "me".
func (s *TicketSource) fetch(ctx context.Context, ticketID string) ([]inputs.Comment, map[string]string, error) {
	comments, err := s.rows(ctx, "ticketComments", `{ ticketComments(filter:{ticketId:{_eq:`+quote(ticketID)+`}}, orderBy:[{field:CREATED_AT, direction:ASC}]) { id parentId body audience audienceGroupId authorId authorName authorAddress createdAt updatedAt resolution resolvedBy resolvedAt } }`)
	if err != nil || len(comments) == 0 {
		return nil, nil, err
	}
	if s.meID == "" {
		if s.meID, err = viewer.ID(ctx, s.exec); err != nil {
			return nil, nil, err
		}
	}
	ids := make([]string, len(comments))
	for i, c := range comments {
		ids[i] = str(c, "id")
	}
	in := inList(ids)
	sd := side{
		anchors:  map[string]map[string]any{},
		attached: map[string][]map[string]any{},
		messages: map[string]map[string]any{},
		hidden:   map[string]bool{},
		users:    map[string]string{},
		groups:   map[string]map[string]any{},
		me:       s.meID,
	}
	// The ticket's own group is needed both for its name and as the path base
	// of a descendant audience group, so read it before the filtered groups
	// query.
	ticketRows, err := s.rows(ctx, "tickets", `{ tickets(filter:{id:{_eq:`+quote(ticketID)+`}}) { id groupId } }`)
	if err != nil {
		return nil, nil, err
	}
	if len(ticketRows) > 0 {
		sd.ticketGp = str(ticketRows[0], "groupId")
	}
	userIDs := distinctIDs(comments, "authorId", "resolvedBy")
	groupIDs := distinctIDs(comments, "audienceGroupId")
	if sd.ticketGp != "" {
		found := false
		for _, id := range groupIDs {
			if id == sd.ticketGp {
				found = true
				break
			}
		}
		if !found {
			groupIDs = append(groupIDs, sd.ticketGp)
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	run := func(root, doc string, optional bool, fill func([]map[string]any)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := s.rows(ctx, root, doc)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				// commMessages and commentDetails belong to plugins that
				// may be absent: a thread still reads without them.
				if !optional && firstErr == nil {
					firstErr = err
				}
				return
			}
			fill(got)
		}()
	}
	run("ticketCommentAnchors", `{ ticketCommentAnchors(filter:{commentId:{_in:`+in+`}}) { commentId kind before target after blockHint alt } }`, false, func(r []map[string]any) {
		for _, a := range r {
			sd.anchors[str(a, "commentId")] = a
		}
	})
	run("ticketAttachments", `{ ticketAttachments(filter:{commentId:{_in:`+in+`}}) { id commentId fileId file { filename sizeBytes } } }`, false, func(r []map[string]any) {
		for _, a := range r {
			sd.attached[str(a, "commentId")] = append(sd.attached[str(a, "commentId")], a)
		}
	})
	run("commMessages", `{ commMessages(filter:{commentId:{_in:`+in+`}}) { id commentId direction status error authVerdict fromAddress mailbox } }`, true, func(r []map[string]any) {
		for _, m := range r {
			sd.messages[str(m, "commentId")] = m
		}
	})
	run("commentDetails", `{ commentDetails(filter:{commentId:{_in:`+in+`}}) { commentId role } }`, true, func(r []map[string]any) {
		for _, d := range r {
			if role := strings.ToLower(str(d, "role")); role == "thinking" || role == "tool" {
				sd.hidden[str(d, "commentId")] = true
			}
		}
	})
	if len(userIDs) > 0 {
		run("users", `{ users(filter:{id:{_in:`+inList(userIDs)+`}}) { id name email } }`, false, func(r []map[string]any) {
			// Author display names only: `me` (the Mine comparison) is the
			// signed-in viewer, resolved once in fetch — never the first
			// human on this list.
			for _, u := range r {
				name := str(u, "name")
				if name == "" {
					name = str(u, "email")
				}
				sd.users[str(u, "id")] = name
			}
		})
	}
	if len(groupIDs) > 0 {
		run("groups", `{ groups(filter:{id:{_in:`+inList(groupIDs)+`}}) { id name path } }`, false, func(r []map[string]any) {
			for _, g := range r {
				sd.groups[str(g, "id")] = g
			}
		})
	}
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}

	files := map[string]string{}
	for cid, as := range sd.attached {
		for _, a := range as {
			f, _ := a["file"].(map[string]any)
			files[cid+"\x00"+str(f, "filename")] = str(a, "fileId")
		}
	}
	var out []inputs.Comment
	replies := map[string]int{}
	for _, row := range comments {
		if sd.hidden[str(row, "id")] {
			continue
		}
		c := commentFrom(row, sd)
		if c.ParentID != "" {
			replies[c.ParentID]++
		}
		out = append(out, c)
	}
	for i := range out {
		out[i].ReplyCount = replies[out[i].ID]
	}
	return out, files, nil
}

// AudienceLabel names a group-audience group: its own name for the ticket's
// group, its path below the ticket's group for a descendant.
func AudienceLabel(groups map[string]map[string]any, ticketGroup, id string) string {
	g := groups[id]
	if g == nil {
		return ""
	}
	if id == ticketGroup {
		return str(g, "name")
	}
	path, base := str(g, "path"), str(groups[ticketGroup], "path")
	if base != "" && strings.HasPrefix(path, base+".") {
		return strings.ReplaceAll(strings.TrimPrefix(path, base+"."), ".", " / ")
	}
	return str(g, "name")
}

// commentFrom maps one ticketComments row and its joins to a widget row.
func commentFrom(row map[string]any, sd side) inputs.Comment {
	var c inputs.Comment
	c.ID, c.ParentID, c.Body = str(row, "id"), str(row, "parentId"), str(row, "body")
	c.At = parseTime(str(row, "createdAt"))
	if up := parseTime(str(row, "updatedAt")); up.After(c.At) {
		c.EditedAt = up
	}

	authorID := str(row, "authorId")
	switch {
	case authorID == "" && str(row, "authorAddress") != "":
		c.Author.Kind = inputs.AuthorContact
		c.Author.Name, c.Author.Detail = str(row, "authorName"), str(row, "authorAddress")
		if c.Author.Name == "" {
			c.Author.Name = c.Author.Detail
		}
	default:
		c.Author.Name = sd.users[authorID]
		if c.Author.Name == "" {
			c.Author.Name = "Unknown"
		}
		c.Author.Initials = Initials(c.Author.Name)
		c.Mine = authorID != "" && authorID == sd.me
	}

	if strings.EqualFold(str(row, "audience"), "external") {
		c.Audience.Kind = inputs.AudienceExternal
	} else {
		c.Audience.Kind = inputs.AudienceGroup
		c.Audience.Label = AudienceLabel(sd.groups, sd.ticketGp, str(row, "audienceGroupId"))
	}

	switch strings.ToLower(str(row, "resolution")) {
	case "resolved":
		c.Resolution.State = inputs.Resolved
	case "accepted":
		c.Resolution.State = inputs.Accepted
	case "rejected":
		c.Resolution.State = inputs.Rejected
	}
	if c.Resolution.State != inputs.Unresolved {
		c.Resolution.By = sd.users[str(row, "resolvedBy")]
		c.Resolution.At = parseTime(str(row, "resolvedAt"))
	}

	if a := sd.anchors[c.ID]; a != nil {
		c.Anchor.Kind = anchorKind(str(a, "kind"))
		c.Anchor.Before, c.Anchor.Target, c.Anchor.After = str(a, "before"), str(a, "target"), str(a, "after")
	}
	for _, a := range sd.attached[c.ID] {
		f, _ := a["file"].(map[string]any)
		c.Attachments = append(c.Attachments, inputs.CommentAttachment{Name: str(f, "filename"), Size: humanSize(str(f, "sizeBytes"))})
	}

	if m := sd.messages[c.ID]; m != nil {
		c.Channel.Name = "Email"
		c.Channel.Inbound = strings.EqualFold(str(m, "direction"), "in")
		switch strings.ToLower(str(m, "status")) {
		case "queued":
			c.Delivery.State = inputs.DeliverySending
		case "failed":
			c.Delivery.State, c.Delivery.Detail = inputs.DeliveryFailed, str(m, "error")
		default:
			c.Delivery.State = inputs.DeliverySent
			if c.Channel.Inbound {
				c.Delivery.Detail = "From " + str(m, "fromAddress")
				if mb := str(m, "mailbox"); mb != "" {
					c.Delivery.Detail += " via " + mb
				}
			}
		}
		if c.Channel.Inbound && strings.EqualFold(str(m, "authVerdict"), "fail") {
			c.Flags = append(c.Flags, unverifiedFlag)
		}
	}
	return c
}

func anchorKind(k string) inputs.AnchorKind {
	switch strings.ToLower(k) {
	case "quote":
		return inputs.AnchorQuote
	case "block":
		return inputs.AnchorBlock
	case "document":
		return inputs.AnchorDocument
	case "preview":
		return inputs.AnchorPreview
	case "board":
		return inputs.AnchorBoard
	case "widget":
		return inputs.AnchorWidget
	}
	return inputs.AnchorNone
}

// Initials renders a name as up to two uppercase letters ("Ada Lovelace" →
// "AL").
func Initials(name string) string {
	got := ""
	for _, w := range strings.Fields(name) {
		for _, r := range w {
			got += strings.ToUpper(string(r))
			break
		}
		if len([]rune(got)) == 2 {
			break
		}
	}
	return got
}

// humanSize renders a byte count ("240 KB"); a non-number passes through.
func humanSize(s string) string {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", n/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", n/(1<<10))
	}
	return fmt.Sprintf("%.0f B", n)
}
