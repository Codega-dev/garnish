package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/discussion"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/ticketchat"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ticketDiscussionBackend is the omni surface the card drives: GraphQL for
// comments, memberships and attachments, the plugin RPC shim for comms.
// *gql.Client satisfies it; tests substitute a fake.
type ticketDiscussionBackend interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
	PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error)
}

// noMailbox is the caption the Email mode carries when comms cannot name a
// mailbox (or is not there to ask).
const noMailbox = "No external party or mailbox to send from"

// TicketDiscussion is the card the Tickets page mounts in its thread pane:
// an inputs.Discussion over one ticket's comments, with every command the
// widget publishes wired to omni and comms.
//
//   - Note and Email modes (Email only when comms.conversation.parties
//     answers with a mailbox; recipients prefill from its parties);
//   - Submitted writes createTicketComments, then for Email calls
//     comms.comment.send; Retry calls the send again;
//   - Edit / Delete / Resolve / Reopen / Accept / Reject are ticketComments
//     mutations; View original resolves comms.message.raw and hands the
//     file to the host's opener.
//
// It is the card contract other ticket cards follow: SetRecordID(id)
// repoints it, "" unbinds.
//
// **invariant:** the discussion never edits its rows itself — every
// mutation lands through the source's subscription (or Refresh), so a
// posted comment is never appended locally and double-added.
// **invariant:** background results reach widgets only through pendingUI,
// drained by Update on the UI goroutine.
type TicketDiscussion struct {
	*core.BaseWidget

	disc  *inputs.Discussion
	alert *inputs.Notice

	// endpoint and token override app settings when non-blank (tests,
	// escape hatches); backend overrides the live client.
	endpoint string
	token    string
	backend  ticketDiscussionBackend

	// PickFile asks the host for a local file to attach (its picker calls
	// onPick with "" on cancel). OpenFile hands a Files row to the host's
	// file opener. Both are host seams; nil hides or reports the gap.
	PickFile func(onPick func(path string))
	OpenFile func(fileID, name string)

	ticketID  string
	src       *discussion.TicketSource
	stopWatch context.CancelFunc

	groupID   string
	mailbox   string
	parties   []string
	members   []inputs.MentionCandidate
	modes     []inputs.DiscussionMode
	audiences []inputs.ComboOption
	staged    map[string]string // attachment name -> local path
	pendingUI chan func()
	inflight  atomic.Int32
	serial    keyedQueue // per-comment order for edit, delete, resolve
}

// NewTicketDiscussion builds an unbound card. The constructor takes only
// the id so it round-trips through the designer's code generator.
func NewTicketDiscussion(id string) *TicketDiscussion {
	p := &TicketDiscussion{
		BaseWidget: core.NewBaseWidget(id),
		pendingUI:  make(chan func(), 64),
		staged:     map[string]string{},
	}
	p.SetSelf(p)
	p.Build()
	p.alert = core.FindByID(p, p.ID()+".alert").(*inputs.Notice)
	p.disc = core.FindByID(p, p.ID()+".discussion").(*inputs.Discussion)
	p.setModes()

	p.disc.SubscribeSubmitted(p.onSubmitted)
	p.disc.SubscribeEditRequested(p.onEdit)
	p.disc.SubscribeDeleteRequested(p.onDelete)
	p.disc.SubscribeResolveRequested(p.onResolve)
	p.disc.SubscribeRetryRequested(p.onRetry)
	p.disc.SubscribeOriginalRequested(p.onOriginal)
	p.disc.SubscribeAttachmentOpened(p.onAttachment)
	p.disc.SubscribeAttachRequested(p.onAttach)
	p.disc.SetMentionSupplier(p.suggestMentions)
	return p
}

// Discussion returns the hosted widget (tests, hosts that target a row).
func (p *TicketDiscussion) Discussion() *inputs.Discussion { return p.disc }

// Source returns the bound ticket source, nil when unbound.
func (p *TicketDiscussion) Source() *discussion.TicketSource { return p.src }

// Close tears the live source down. Idempotent.
func (p *TicketDiscussion) Close() { p.teardown() }

// SetEndpointURL / SetAPIToken preset the connection (app settings
// otherwise). Test seams; there is no visible form.
func (p *TicketDiscussion) SetEndpointURL(url string) { p.endpoint = url }
func (p *TicketDiscussion) SetAPIToken(token string)  { p.token = token }

// SetBackend injects the omni client (tests).
func (p *TicketDiscussion) SetBackend(b ticketDiscussionBackend) { p.backend = b }

// TicketID returns the bound ticket id, "" when unbound.
func (p *TicketDiscussion) TicketID() string { return strings.TrimSpace(p.ticketID) }

// SetTicketID presets the ticket without connecting; SetRecordID sets and
// connects in one step.
func (p *TicketDiscussion) SetTicketID(id string) { p.ticketID = id }

// SetTarget highlights a comment (the notification deep link). The row
// scrolls into view once the source has it.
func (p *TicketDiscussion) SetTarget(commentID string) { p.disc.SetTarget(commentID) }

// Update drains background results and pumps the hosted source.
func (p *TicketDiscussion) Update() {
	for {
		select {
		case fn := <-p.pendingUI:
			fn()
		default:
			goto drained
		}
	}
drained:
	p.disc.Update()
}

func (p *TicketDiscussion) post(fn func()) { p.pendingUI <- fn }

// work runs fn off the UI goroutine under a timeout and posts its error
// (as the alert) back; after runs on the UI goroutine on success.
func (p *TicketDiscussion) work(what string, fn func(ctx context.Context) error, after func()) {
	p.workOn("", what, fn, after)
}

// workOn is work with a serial key: jobs sharing a non-empty key (a comment
// id) run one at a time in the order they were issued, so a quick Resolve
// then Reopen can never land reversed. "" is unordered. The timeout starts
// when the job runs, not while it waits its turn.
func (p *TicketDiscussion) workOn(key, what string, fn func(ctx context.Context) error, after func()) {
	p.inflight.Add(1)
	job := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		err := fn(ctx)
		p.post(func() {
			defer p.inflight.Add(-1)
			if err != nil {
				p.fail(what + " failed: " + err.Error())
				return
			}
			p.alert.SetVisible(false)
			if after != nil {
				after()
			}
		})
	}
	if key == "" {
		go job()
		return
	}
	p.serial.run(key, job)
}

// keyedQueue runs jobs one at a time per key, first in first out; jobs of
// different keys run concurrently.
//
// **invariant:** a key has at most one drain goroutine, and its entry exists
// only while jobs are queued or running.
type keyedQueue struct {
	mu      sync.Mutex
	pending map[string][]func()
}

func (q *keyedQueue) run(key string, job func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pending == nil {
		q.pending = map[string][]func(){}
	}
	jobs, busy := q.pending[key]
	q.pending[key] = append(jobs, job)
	if !busy {
		go q.drain(key)
	}
}

func (q *keyedQueue) drain(key string) {
	for {
		q.mu.Lock()
		jobs := q.pending[key]
		if len(jobs) == 0 {
			delete(q.pending, key)
			q.mu.Unlock()
			return
		}
		job := jobs[0]
		q.pending[key] = jobs[1:]
		q.mu.Unlock()
		job()
	}
}

func (p *TicketDiscussion) fail(msg string) {
	p.alert.SetBody(msg)
	p.alert.SetVisible(true)
	p.Repaint()
}

func (p *TicketDiscussion) client() ticketDiscussionBackend {
	if p.backend != nil {
		return p.backend
	}
	endpoint, token := p.resolveEndpointToken()
	return gql.New(endpoint, token)
}

func (p *TicketDiscussion) resolveEndpointToken() (endpoint, token string) {
	endpoint = ticketchat.NormalizeEndpoint(strings.TrimSpace(p.endpoint))
	if endpoint == "" {
		endpoint = ticketchat.NormalizeEndpoint(appsettings.Load().ServerURL)
	}
	token = strings.TrimSpace(p.token)
	if token == "" {
		token = appsettings.Load().DataToken()
	}
	return endpoint, token
}

// SetRecordID binds the card to id's thread: the record-binding entry
// point other ticket cards expose. "" unbinds. Repeated calls repoint.
func (p *TicketDiscussion) SetRecordID(id string) {
	p.ticketID = id
	p.Connect()
}

// Connect (re)binds the thread: tears down the previous source, builds the
// ticket source with its live subscription, and loads the host context
// (group, audiences, members, mailbox parties) in the background.
func (p *TicketDiscussion) Connect() {
	p.teardown()
	p.resetContext()
	p.disc.SetTarget("")
	id := p.TicketID()
	if id == "" {
		p.disc.SetSource(nil)
		return
	}
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" && p.backend == nil {
		p.fail("No server URL — set serverURL in app settings.")
		return
	}
	be := p.client()
	src := discussion.NewTicketSource(discussion.Config{Endpoint: endpoint, APIKey: token, Exec: be, TicketID: id})
	src.SetAuthFailFn(func() {
		p.post(func() { p.fail("Server rejected the token (401) — check the API token in app settings.") })
	})
	ctx, stop := context.WithCancel(context.Background())
	p.stopWatch = stop
	p.src = src
	p.disc.SetSource(src)
	src.Activate()
	go src.Watch(ctx)
	p.loadContext(id, be)
}

func (p *TicketDiscussion) teardown() {
	if p.stopWatch != nil {
		p.stopWatch()
		p.stopWatch = nil
	}
	if p.src != nil {
		p.src.Close()
		p.src = nil
	}
}

func (p *TicketDiscussion) resetContext() {
	p.groupID, p.mailbox, p.parties, p.members = "", "", nil, nil
	p.staged = map[string]string{}
	p.alert.SetVisible(false)
	p.setModes()
	p.audiences = nil
	p.disc.SetAudiences(nil)
}

// groupRow is one Groups row the audience picker offers.
type groupRow struct{ ID, Name, Path string }

// ticketContext is what loadContext reads for the composer.
type ticketContext struct {
	groupID string
	groups  []groupRow // the ticket's group first, then descendants by path
	members []inputs.MentionCandidate
	mailbox string
	parties []string
}

func (p *TicketDiscussion) loadContext(ticketID string, be ticketDiscussionBackend) {
	var tc ticketContext
	p.inflight.Add(1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tc = readTicketContext(ctx, be, ticketID)
		p.post(func() {
			defer p.inflight.Add(-1)
			if p.TicketID() != ticketID {
				return
			}
			p.applyContext(tc)
		})
	}()
}

// readTicketContext gathers the composer's context. Each read degrades
// alone: a server without comms still takes notes.
func readTicketContext(ctx context.Context, be ticketDiscussionBackend, ticketID string) ticketContext {
	var tc ticketContext
	if rows := listRows(ctx, be, "tickets", `{ tickets(filter:{id:{_eq:`+qstr(ticketID)+`}}) { id groupId } }`); len(rows) > 0 {
		tc.groupID, _ = rows[0]["groupId"].(string)
	}
	if tc.groupID != "" {
		all := listRows(ctx, be, "groups", `{ groups { id name path } }`)
		var base string
		for _, g := range all {
			if strOf(g, "id") == tc.groupID {
				base = strOf(g, "path")
				tc.groups = append(tc.groups, groupRow{ID: tc.groupID, Name: strOf(g, "name"), Path: base})
			}
		}
		var below []groupRow
		for _, g := range all {
			if path := strOf(g, "path"); base != "" && strings.HasPrefix(path, base+".") {
				below = append(below, groupRow{ID: strOf(g, "id"), Name: strOf(g, "name"), Path: path})
			}
		}
		sort.Slice(below, func(i, j int) bool { return below[i].Path < below[j].Path })
		tc.groups = append(tc.groups, below...)

		in := map[string]bool{}
		for _, m := range listRows(ctx, be, "memberships", `{ memberships(filter:{groupId:{_eq:`+qstr(tc.groupID)+`}}) { userId } }`) {
			in[strOf(m, "userId")] = true
		}
		for _, u := range listRows(ctx, be, "users", `{ users { id name email kind disabled } }`) {
			if !in[strOf(u, "id")] || !strings.EqualFold(strOf(u, "kind"), "human") {
				continue
			}
			if off, ok := u["disabled"].(bool); ok && off {
				continue
			}
			name := strOf(u, "name")
			if name == "" {
				name = strOf(u, "email")
			}
			tc.members = append(tc.members, inputs.MentionCandidate{ID: strOf(u, "id"), Name: name, Detail: strOf(u, "email")})
		}
		sort.Slice(tc.members, func(i, j int) bool { return tc.members[i].Name < tc.members[j].Name })
	}
	if raw, err := be.PluginCall(ctx, "comms.conversation.parties", map[string]any{"ticketId": ticketID}); err == nil {
		var out struct {
			Mailbox string `json:"mailbox"`
			Parties []struct {
				Address string `json:"address"`
			} `json:"parties"`
		}
		if json.Unmarshal(raw, &out) == nil {
			tc.mailbox = strings.TrimSpace(out.Mailbox)
			for _, party := range out.Parties {
				if a := strings.TrimSpace(party.Address); a != "" {
					tc.parties = append(tc.parties, a)
				}
			}
		}
	}
	return tc
}

func listRows(ctx context.Context, be ticketDiscussionBackend, root, doc string) []map[string]any {
	raw, err := be.Execute(ctx, doc, nil)
	if err != nil {
		return nil
	}
	var resp map[string][]map[string]any
	if json.Unmarshal(raw, &resp) != nil {
		return nil
	}
	return resp[root]
}

func qstr(v string) string { return fmt.Sprintf("%q", v) }

func strOf(m map[string]any, k string) string {
	v, _ := m[k].(string)
	return v
}

// applyContext installs the loaded context on the widget: modes, audience
// options, recipients, and the mention candidates.
func (p *TicketDiscussion) applyContext(tc ticketContext) {
	p.groupID, p.mailbox, p.parties, p.members = tc.groupID, tc.mailbox, tc.parties, tc.members
	p.setModes()
	var opts []inputs.ComboOption
	if len(tc.groups) > 1 {
		for i, g := range tc.groups {
			label := g.Name
			if i > 0 {
				label = strings.ReplaceAll(strings.TrimPrefix(g.Path, tc.groups[0].Path+"."), ".", " / ")
			}
			opts = append(opts, inputs.ComboOption{Value: g.ID, Label: label})
		}
	}
	p.audiences = opts
	p.disc.SetAudiences(opts)
	p.disc.SetRecipientSuggestions(tc.parties)
	if to, _ := core.FindByID(p.disc, p.disc.ID()+".composer-recipients").(*inputs.ChipInput); to != nil && p.mailbox != "" {
		to.SetValues(tc.parties)
	}
}

// setModes installs the Note and Email modes from what is known: the
// audience row shows only when the ticket's group has descendants (that is
// decided by SetAudiences), and Email is available only with a mailbox.
func (p *TicketDiscussion) setModes() {
	email := inputs.DiscussionMode{Key: "email", Label: "Email", Placeholder: "Write a reply…", SubmitLabel: "Send", WithRecipients: true}
	if p.mailbox == "" {
		email.Unavailable = noMailbox
	}
	p.modes = []inputs.DiscussionMode{
		{Key: "note", Label: "Note", Placeholder: "Write a note for the group…", SubmitLabel: "Add note", Tinted: true, WithAudience: true},
		email,
	}
	p.disc.SetModes(p.modes)
}

// mode returns the composer mode with key.
func (p *TicketDiscussion) mode(key string) (inputs.DiscussionMode, bool) {
	for _, m := range p.modes {
		if m.Key == key {
			return m, true
		}
	}
	return inputs.DiscussionMode{}, false
}

// suggestMentions answers the "@" completion: the human, enabled members
// of the ticket's group where query is a case-insensitive prefix of the name
// or of any word in it ("chen" finds "Alex Chen"; "ex" does not).
func (p *TicketDiscussion) suggestMentions(query string, deliver func([]inputs.MentionCandidate)) {
	q := strings.ToLower(query)
	var out []inputs.MentionCandidate
	for _, m := range p.members {
		if nameHasPrefix(m.Name, q) {
			out = append(out, m)
		}
	}
	deliver(out)
}

// nameHasPrefix reports whether q (already lower-cased) starts name or one of
// its words.
func nameHasPrefix(name, q string) bool {
	name = strings.ToLower(name)
	if strings.HasPrefix(name, q) {
		return true
	}
	for _, w := range strings.Fields(name) {
		if strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}

// WriteMentions rewrites each picked "@Name" in text to the GLFM link
// `[@Name](user:<id>)`. Longer names win so "@Anna" is not eaten by "@Ann".
func WriteMentions(text string, mentions []inputs.Mention) string {
	ms := append([]inputs.Mention(nil), mentions...)
	sort.SliceStable(ms, func(i, j int) bool { return len(ms[i].Name) > len(ms[j].Name) })
	var alts []string
	ids := map[string]string{}
	for _, m := range ms {
		if m.ID == "" || m.Name == "" {
			continue
		}
		if _, dup := ids["@"+m.Name]; dup {
			continue
		}
		ids["@"+m.Name] = m.ID
		alts = append(alts, regexp.QuoteMeta("@"+m.Name))
	}
	if len(alts) == 0 {
		return text
	}
	// One pass, longest alternative first: a rewritten link is never
	// re-scanned, so "@Ann" cannot eat the front of "@Anna".
	return regexp.MustCompile(strings.Join(alts, "|")).ReplaceAllStringFunc(text, func(m string) string {
		return "[" + m + "](user:" + ids[m] + ")"
	})
}

// onAttach asks the host for a file and stages its name with the next
// submission.
func (p *TicketDiscussion) onAttach() {
	if p.PickFile == nil {
		p.fail("Attaching files is not available here.")
		return
	}
	p.PickFile(func(path string) {
		if path == "" {
			return
		}
		name := filepath.Base(path)
		p.staged[name] = path
		p.disc.StageAttachment(name)
	})
}

// onSubmitted posts a note or an email, or a reply in the parent's mode.
func (p *TicketDiscussion) onSubmitted(sub inputs.DiscussionSubmission) {
	ticketID := p.TicketID()
	if ticketID == "" {
		return
	}
	email := sub.ModeKey == "email"
	in := map[string]any{
		"ticketId": ticketID,
		"body":     WriteMentions(sub.Text, sub.Mentions),
	}
	if p.groupID != "" {
		in["groupId"] = p.groupID
	}
	if email {
		in["audience"] = "external"
	} else {
		in["audience"] = "group"
		if sub.AudienceKey != "" {
			in["audienceGroupId"] = sub.AudienceKey
		}
	}
	if sub.ParentID != "" {
		in["parentId"] = sub.ParentID
	}
	to, cc := sub.To, sub.Cc
	if email && len(to) == 0 {
		to = p.parties // an inline reply carries no recipients: answer the parties
	}
	if email && len(to) == 0 {
		p.fail("Send failed: no recipient to send to")
		return
	}
	attach := map[string]string{}
	for _, name := range sub.Attachments {
		attach[name] = p.staged[name]
		delete(p.staged, name)
	}
	be := p.client()
	groupID := p.groupID
	var commentID string
	p.work("Post", func(ctx context.Context) error {
		author, err := firstHumanID(ctx, be)
		if err != nil {
			return err
		}
		in["authorId"] = author
		raw, err := be.Execute(ctx, `mutation($in: TicketCommentsCreateInput!){ createTicketComments(input:$in){ id } }`, map[string]any{"in": in})
		if err != nil {
			return fmt.Errorf("post ticket comment: %w", err)
		}
		var out struct {
			Create struct {
				ID string `json:"id"`
			} `json:"createTicketComments"`
		}
		if err := json.Unmarshal(raw, &out); err != nil || out.Create.ID == "" {
			return fmt.Errorf("post ticket comment: no id returned")
		}
		commentID = out.Create.ID
		for name, path := range attach {
			if err := p.uploadAttachment(ctx, be, groupID, ticketID, commentID, name, path); err != nil {
				return fmt.Errorf("attach %s: %w", name, err)
			}
		}
		if email {
			return sendComment(ctx, be, commentID, to, cc)
		}
		return nil
	}, p.refresh)
}

// sendComment is the comms send, shared by a fresh email and Retry.
func sendComment(ctx context.Context, be ticketDiscussionBackend, commentID string, to, cc []string) error {
	if to == nil {
		to = []string{}
	}
	if cc == nil {
		cc = []string{}
	}
	_, err := be.PluginCall(ctx, "comms.comment.send", map[string]any{"commentId": commentID, "to": to, "cc": cc})
	return err
}

func (p *TicketDiscussion) refresh() {
	if p.src != nil {
		p.src.Refresh()
	}
}

// uploadAttachment uploads the local file and links it to the comment.
func (p *TicketDiscussion) uploadAttachment(ctx context.Context, be ticketDiscussionBackend, groupID, ticketID, commentID, name, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	c, ok := be.(*gql.Client)
	if !ok {
		return fmt.Errorf("uploads need the live server client")
	}
	fileID, err := omnifs.NewFilesFS(c).UploadBytes(ctx, "", name, "application/octet-stream", data)
	if err != nil {
		return err
	}
	in := map[string]any{"ticketId": ticketID, "commentId": commentID, "fileId": fileID, "kind": "file"}
	if groupID != "" {
		in["groupId"] = groupID
	}
	_, err = be.Execute(ctx, `mutation($in: TicketAttachmentsCreateInput!){ createTicketAttachments(input:$in){ id } }`, map[string]any{"in": in})
	return err
}

// firstHumanID is the author a posted comment carries: the first human
// user, the rule every garnish writer shares (garnish keeps no signed-in
// user id: appsettings holds only the bearer token). The ticket source's
// Mine falls back to the same first human, so own posts and Edit/Delete
// agree with it.
func firstHumanID(ctx context.Context, be ticketDiscussionBackend) (string, error) {
	for _, u := range listRows(ctx, be, "users", `{ users { id kind } }`) {
		if strings.EqualFold(strOf(u, "kind"), "human") {
			return strOf(u, "id"), nil
		}
	}
	return "", fmt.Errorf("no HUMAN user on the server to author the comment as")
}

func (p *TicketDiscussion) update(what, id string, fields map[string]any) {
	be := p.client()
	p.workOn(id, what, func(ctx context.Context) error {
		_, err := be.Execute(ctx, `mutation($id: ID!, $in: TicketCommentsUpdateInput!){ updateTicketComments(id: $id, input: $in){ id } }`,
			map[string]any{"id": id, "in": fields})
		return err
	}, p.refresh)
}

func (p *TicketDiscussion) onEdit(e inputs.DiscussionEdit) {
	// The inline editor shows the GLFM body, so a mention's link is already
	// in the text the user edits.
	p.update("Edit", e.ID, map[string]any{"body": e.Text})
}

func (p *TicketDiscussion) onDelete(id string) {
	be := p.client()
	p.workOn(id, "Delete", func(ctx context.Context) error {
		_, err := be.Execute(ctx, `mutation($id: ID!){ deleteTicketComments(id: $id) }`, map[string]any{"id": id})
		return err
	}, p.refresh)
}

// onResolve maps the widget's verb to the resolution column: Reopen clears
// it, the rest name it.
func (p *TicketDiscussion) onResolve(r inputs.DiscussionResolve) {
	var value any
	switch r.State {
	case inputs.Resolved:
		value = "resolved"
	case inputs.Accepted:
		value = "accepted"
	case inputs.Rejected:
		value = "rejected"
	}
	p.update("Update", r.ID, map[string]any{"resolution": value})
}

// onRetry calls the same comms send the first attempt did, to the thread's
// parties.
func (p *TicketDiscussion) onRetry(id string) {
	be := p.client()
	to := p.parties
	p.work("Send", func(ctx context.Context) error {
		return sendComment(ctx, be, id, to, nil)
	}, p.refresh)
}

// onOriginal resolves the stored original mail and hands it to the host's
// file opener.
func (p *TicketDiscussion) onOriginal(id string) {
	be := p.client()
	var fileID string
	p.work("Open original", func(ctx context.Context) error {
		msgs := listRows(ctx, be, "commMessages", `{ commMessages(filter:{commentId:{_eq:`+qstr(id)+`}}) { id } }`)
		if len(msgs) == 0 {
			return fmt.Errorf("no stored message for this comment")
		}
		raw, err := be.PluginCall(ctx, "comms.message.raw", map[string]any{"messageId": strOf(msgs[0], "id")})
		if err != nil {
			return err
		}
		var out struct {
			FileID string `json:"fileId"`
		}
		if err := json.Unmarshal(raw, &out); err != nil || out.FileID == "" {
			return fmt.Errorf("no original stored")
		}
		fileID = out.FileID
		return nil
	}, func() { p.openFile(fileID, "original message") })
}

func (p *TicketDiscussion) onAttachment(a inputs.DiscussionAttachment) {
	if p.src == nil {
		return
	}
	p.openFile(p.src.AttachmentFileID(a.ID, a.Name), a.Name)
}

func (p *TicketDiscussion) openFile(fileID, name string) {
	if fileID == "" {
		p.fail("Couldn't find the file behind " + name + ".")
		return
	}
	if p.OpenFile == nil {
		p.fail("Opening files is not available here.")
		return
	}
	p.OpenFile(fileID, name)
}
