package cards

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

var discRootRE = regexp.MustCompile(`^\s*(?:query\s*)?\{\s*(\w+)`)

type discCall struct {
	Doc  string
	Vars map[string]any
}

type pluginCall struct {
	Handler string
	Body    map[string]any
}

// fakeDiscBackend answers list queries from canned rows, records every
// mutation and plugin call, and lets a test script a plugin reply or error.
type fakeDiscBackend struct {
	mu        sync.Mutex
	rows      map[string][]map[string]any
	mutations []discCall
	plugin    []pluginCall
	reply     map[string]string
	pluginErr map[string]error
	// beforeMutation, when set, runs at the start of every mutation, ahead of
	// its recording: a test uses it to make an early request slow.
	beforeMutation func(doc string, vars map[string]any)
}

func newFakeDisc() *fakeDiscBackend {
	return &fakeDiscBackend{
		rows: map[string][]map[string]any{
			"tickets": {{"id": "t-1", "groupId": "g-sales"}},
			"groups": {
				{"id": "g-sales", "name": "Sales", "path": "sales"},
				{"id": "g-emea", "name": "EMEA", "path": "sales.emea"},
				{"id": "g-other", "name": "Support", "path": "support"},
			},
			"memberships": {{"userId": "u-me"}, {"userId": "u-alex"}, {"userId": "u-bot"}, {"userId": "u-off"}},
			"users": {
				{"id": "u-me", "name": "Priya Shah", "email": "priya@x.io", "kind": "human", "disabled": false},
				{"id": "u-alex", "name": "Alex Chen", "email": "alex@x.io", "kind": "human", "disabled": false},
				{"id": "u-bot", "name": "Alpha Bot", "email": "bot@x.io", "kind": "plugin", "disabled": false},
				{"id": "u-off", "name": "Al Gone", "email": "gone@x.io", "kind": "human", "disabled": true},
				{"id": "u-out", "name": "Al Outsider", "email": "out@x.io", "kind": "human", "disabled": false},
			},
		},
		reply: map[string]string{
			"comms.conversation.parties": `{"mailbox":"sales@example.com","parties":[{"address":"jane@acme.com","name":"Jane"},{"address":"bob@acme.com"}]}`,
			"comms.message.raw":          `{"fileId":"f-raw"}`,
		},
		pluginErr: map[string]error{},
	}
}

func (f *fakeDiscBackend) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	if f.beforeMutation != nil && strings.Contains(doc, "mutation") {
		f.beforeMutation(doc, vars)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Contains(doc, "mutation") {
		f.mutations = append(f.mutations, discCall{doc, vars})
		if strings.Contains(doc, "createTicketComments") {
			return json.RawMessage(`{"createTicketComments":{"id":"c-new"}}`), nil
		}
		return json.RawMessage(`{}`), nil
	}
	if strings.Contains(doc, "viewer { id }") {
		// The signed-in viewer the card signs posts as and Mine
		// compares against: u-me, not the first human on the users list.
		return json.RawMessage(`{"viewer":{"id":"u-me"}}`), nil
	}
	root := ""
	if m := discRootRE.FindStringSubmatch(doc); m != nil {
		root = m[1]
	}
	rows := f.rows[root]
	if rows == nil {
		rows = []map[string]any{}
	}
	return json.Marshal(map[string]any{root: rows})
}

func (f *fakeDiscBackend) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, _ := body.(map[string]any)
	f.plugin = append(f.plugin, pluginCall{handler, m})
	if err := f.pluginErr[handler]; err != nil {
		return nil, err
	}
	return json.RawMessage(f.reply[handler]), nil
}

func (f *fakeDiscBackend) mutation(sub string) *discCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.mutations {
		if strings.Contains(f.mutations[i].Doc, sub) {
			return &f.mutations[i]
		}
	}
	return nil
}

func (f *fakeDiscBackend) recorded() []discCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]discCall(nil), f.mutations...)
}

func (f *fakeDiscBackend) pluginCalls(handler string) []pluginCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []pluginCall
	for _, c := range f.plugin {
		if c.Handler == handler {
			out = append(out, c)
		}
	}
	return out
}

func (c *discCall) in() map[string]any {
	for _, k := range []string{"in", "input"} {
		if m, ok := c.Vars[k].(map[string]any); ok {
			return m
		}
	}
	return nil
}

// newDiscCard binds a card to ticket t-1 over fb, settled.
func newDiscCard(t *testing.T, fb *fakeDiscBackend) *TicketDiscussion {
	t.Helper()
	withTheme(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"ticketComments":[]}}`))
	}))
	t.Cleanup(srv.Close)
	p := NewTicketDiscussion("td")
	p.SetBackend(fb)
	p.SetEndpointURL(srv.URL)
	p.SetAPIToken("tok")
	p.SetRecordID("t-1")
	t.Cleanup(p.teardown)
	settleDiscussion(t, p)
	return p
}

// settleDiscussion pumps the card until its background work is done.
func settleDiscussion(t *testing.T, p *TicketDiscussion) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "background work to settle", p.Update, func() bool {
		return atomic.LoadInt32(&p.inflight) == 0
	})
}

func modeOf(p *TicketDiscussion, key string) (inputs.DiscussionMode, bool) {
	return p.mode(key)
}

// A note posts with the group audience and the chosen group id.
func TestTicketDiscussion_NotePostsWithAudienceGroup(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	p.onSubmitted(inputs.DiscussionSubmission{ModeKey: "note", AudienceKey: "g-emea", Text: "Hold the rate."})
	settleDiscussion(t, p)

	m := fb.mutation("createTicketComments")
	if m == nil {
		t.Fatal("no createTicketComments mutation")
	}
	in := m.in()
	if in["audience"] != "group" || in["audienceGroupId"] != "g-emea" || in["ticketId"] != "t-1" || in["body"] != "Hold the rate." {
		t.Errorf("note input = %v, want group audience on g-emea for t-1", in)
	}
	if in["authorId"] != "u-me" {
		t.Errorf("authorId = %v, want the signed-in viewer", in["authorId"])
	}
	if len(fb.pluginCalls("comms.comment.send")) != 0 {
		t.Error("a note called comms.comment.send")
	}
}

// An email posts the comment external, then sends it with the edited To/Cc.
func TestTicketDiscussion_EmailPostsThenSendsWithEditedRecipients(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	p.onSubmitted(inputs.DiscussionSubmission{ModeKey: "email", Text: "Thanks!", To: []string{"jane@acme.com", "new@acme.com"}, Cc: []string{"boss@acme.com"}})
	settleDiscussion(t, p)

	in := fb.mutation("createTicketComments").in()
	if in["audience"] != "external" {
		t.Errorf("email audience = %v, want external", in["audience"])
	}
	if _, has := in["audienceGroupId"]; has {
		t.Errorf("an external comment carried audienceGroupId %v", in["audienceGroupId"])
	}
	sends := fb.pluginCalls("comms.comment.send")
	if len(sends) != 1 {
		t.Fatalf("comms.comment.send called %d times, want 1", len(sends))
	}
	b := sends[0].Body
	if b["commentId"] != "c-new" || !sameStrings(b["to"], "jane@acme.com", "new@acme.com") || !sameStrings(b["cc"], "boss@acme.com") {
		t.Errorf("send body = %v, want comment c-new to the edited To and Cc", b)
	}
}

func sameStrings(v any, want ...string) bool {
	got, _ := v.([]string)
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// The Email composer opens with the parties comms named as recipients.
func TestTicketDiscussion_EmailRecipientsPrefillFromParties(t *testing.T) {
	p := newDiscCard(t, newFakeDisc())
	m, _ := modeOf(p, "email")
	if m.Unavailable != "" {
		t.Fatalf("email unavailable: %q", m.Unavailable)
	}
	to, _ := core.FindByID(p.disc, "td.discussion.composer-recipients").(*inputs.ChipInput)
	if to == nil {
		t.Fatal("no recipients input")
	}
	got := to.Values()
	if len(got) != 2 || got[0] != "jane@acme.com" || got[1] != "bob@acme.com" {
		t.Errorf("To = %v, want the conversation's parties", got)
	}
}

// Without a mailbox Email is unavailable and says why.
func TestTicketDiscussion_EmailUnavailableWithoutMailbox(t *testing.T) {
	fb := newFakeDisc()
	fb.reply["comms.conversation.parties"] = `{"mailbox":"","parties":[]}`
	p := newDiscCard(t, fb)
	m, _ := modeOf(p, "email")
	if m.Unavailable != "No external party or mailbox to send from" {
		t.Errorf("Email.Unavailable = %q, want the stated caption", m.Unavailable)
	}
}

// With comms absent entirely (the RPC errors) Email is unavailable too and
// notes still post.
func TestTicketDiscussion_EmailUnavailableWhenCommsErrors(t *testing.T) {
	fb := newFakeDisc()
	fb.pluginErr["comms.conversation.parties"] = errors.New("no such handler")
	p := newDiscCard(t, fb)
	if m, _ := modeOf(p, "email"); m.Unavailable == "" {
		t.Error("Email available with comms failing")
	}
	p.onSubmitted(inputs.DiscussionSubmission{ModeKey: "note", Text: "still works"})
	settleDiscussion(t, p)
	if fb.mutation("createTicketComments") == nil {
		t.Error("note did not post")
	}
}

// A reply carries its parent's id.
func TestTicketDiscussion_ReplyCarriesParentID(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	p.onSubmitted(inputs.DiscussionSubmission{ModeKey: "note", Text: "agreed", ParentID: "c-2"})
	settleDiscussion(t, p)
	if got := fb.mutation("createTicketComments").in()["parentId"]; got != "c-2" {
		t.Errorf("parentId = %v, want c-2", got)
	}
}

// An email reply sends to the conversation's parties when its inline
// composer carries no recipients.
func TestTicketDiscussion_EmailReplyAnswersTheParties(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	p.onSubmitted(inputs.DiscussionSubmission{ModeKey: "email", Text: "ok", ParentID: "c-1"})
	settleDiscussion(t, p)
	sends := fb.pluginCalls("comms.comment.send")
	if len(sends) != 1 || !sameStrings(sends[0].Body["to"], "jane@acme.com", "bob@acme.com") {
		t.Errorf("sends = %v, want one to the parties", sends)
	}
}

// A mention pick is written as the GLFM user link.
func TestTicketDiscussion_MentionWritesUserLink(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	p.onSubmitted(inputs.DiscussionSubmission{
		ModeKey:  "note",
		Text:     "Please look @Alex Chen thanks",
		Mentions: []inputs.Mention{{ID: "u-alex", Name: "Alex Chen"}},
	})
	settleDiscussion(t, p)
	want := "Please look [@Alex Chen](user:u-alex) thanks"
	if got := fb.mutation("createTicketComments").in()["body"]; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestWriteMentions_LongerNameFirst(t *testing.T) {
	got := WriteMentions("@Anna and @Ann", []inputs.Mention{{ID: "1", Name: "Ann"}, {ID: "2", Name: "Anna"}})
	want := "[@Anna](user:2) and [@Ann](user:1)"
	if got != want {
		t.Errorf("WriteMentions = %q, want %q", got, want)
	}
}

// The mention supplier lists only human, enabled members of the ticket's
// group.
func TestTicketDiscussion_MentionSupplierListsHumanEnabledMembers(t *testing.T) {
	p := newDiscCard(t, newFakeDisc())
	var got []inputs.MentionCandidate
	p.suggestMentions("al", func(c []inputs.MentionCandidate) { got = c })
	if len(got) != 1 || got[0].ID != "u-alex" {
		t.Errorf("candidates for \"al\" = %+v, want only Alex Chen (no plugin, disabled or non-member)", got)
	}
	// A prefix of any word matches; a mid-word fragment does not.
	p.suggestMentions("CHEN", func(c []inputs.MentionCandidate) { got = c })
	if len(got) != 1 || got[0].ID != "u-alex" {
		t.Errorf("candidates for \"CHEN\" = %+v, want Alex Chen by his last name", got)
	}
	p.suggestMentions("lex", func(c []inputs.MentionCandidate) { got = c })
	if len(got) != 0 {
		t.Errorf("candidates for \"lex\" = %+v, want none (prefix, not substring)", got)
	}
	p.suggestMentions("", func(c []inputs.MentionCandidate) { got = c })
	if len(got) != 2 {
		t.Errorf("candidates for \"\" = %+v, want the two human enabled members", got)
	}
}

// The audience options are the ticket's group and its descendants; a
// group without descendants offers none.
func TestTicketDiscussion_AudienceOptions(t *testing.T) {
	p := newDiscCard(t, newFakeDisc())
	opts := p.audiences
	if len(opts) != 2 || opts[0].Value != "g-sales" || opts[0].Label != "Sales" || opts[1].Value != "g-emea" || opts[1].Label != "emea" {
		t.Errorf("audiences = %+v, want Sales then its descendant emea", opts)
	}

	fb := newFakeDisc()
	fb.rows["groups"] = fb.rows["groups"][:1]
	p = newDiscCard(t, fb)
	if got := p.audiences; len(got) != 0 {
		t.Errorf("audiences without descendants = %+v, want none", got)
	}
}

func TestTicketDiscussion_EditDeleteResolveMutations(t *testing.T) {
	fb := newFakeDisc()
	// The first c-4 request is slow, so a card that let mutations race would
	// land the reopen before the resolve.
	fb.beforeMutation = func(_ string, vars map[string]any) {
		if vars["id"] == "c-4" {
			if in, _ := vars["in"].(map[string]any); in["resolution"] == "resolved" {
				time.Sleep(50 * time.Millisecond)
			}
		}
	}
	p := newDiscCard(t, fb)
	p.onEdit(inputs.DiscussionEdit{ID: "c-2", Text: "fixed"})
	p.onDelete("c-3")
	p.onResolve(inputs.DiscussionResolve{ID: "c-4", State: inputs.Resolved})
	p.onResolve(inputs.DiscussionResolve{ID: "c-4", State: inputs.Unresolved})
	p.onResolve(inputs.DiscussionResolve{ID: "c-5", State: inputs.Accepted})
	p.onResolve(inputs.DiscussionResolve{ID: "c-6", State: inputs.Rejected})
	settleDiscussion(t, p)

	var updates []discCall
	var deletes []discCall
	for _, m := range fb.recorded() {
		switch {
		case strings.Contains(m.Doc, "updateTicketComments"):
			updates = append(updates, m)
		case strings.Contains(m.Doc, "deleteTicketComments"):
			deletes = append(deletes, m)
		}
	}
	if len(deletes) != 1 || deletes[0].Vars["id"] != "c-3" {
		t.Errorf("deletes = %+v, want c-3", deletes)
	}
	if len(updates) != 5 {
		t.Fatalf("%d updates, want 5", len(updates))
	}
	byID := map[string][]any{}
	for _, u := range updates {
		in := u.in()
		id := u.Vars["id"].(string)
		if _, ok := in["resolution"]; ok {
			byID[id] = append(byID[id], in["resolution"])
		} else if in["body"] != "fixed" || id != "c-2" {
			t.Errorf("unexpected update %v on %s", in, id)
		}
	}
	if r := byID["c-4"]; len(r) != 2 || r[0] != "resolved" || r[1] != nil {
		t.Errorf("c-4 resolutions = %v, want resolved then cleared", r)
	}
	if r := byID["c-5"]; len(r) != 1 || r[0] != "accepted" {
		t.Errorf("c-5 resolutions = %v, want accepted", r)
	}
	if r := byID["c-6"]; len(r) != 1 || r[0] != "rejected" {
		t.Errorf("c-6 resolutions = %v, want rejected", r)
	}
}

// Retry calls the same comms send for the failed comment.
func TestTicketDiscussion_RetryCallsSendAgain(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	p.onRetry("c-fail")
	settleDiscussion(t, p)
	sends := fb.pluginCalls("comms.comment.send")
	if len(sends) != 1 || sends[0].Body["commentId"] != "c-fail" || !sameStrings(sends[0].Body["to"], "jane@acme.com", "bob@acme.com") {
		t.Errorf("retry sends = %+v, want comms.comment.send for c-fail", sends)
	}
}

// A failed send surfaces as the card's alert.
func TestTicketDiscussion_FailedSendShowsAlert(t *testing.T) {
	fb := newFakeDisc()
	fb.pluginErr["comms.comment.send"] = errors.New("relay refused")
	p := newDiscCard(t, fb)
	p.onRetry("c-fail")
	settleDiscussion(t, p)
	if !p.alert.Base().IsVisible() {
		t.Error("a failed send showed no alert")
	}
	if !strings.Contains(p.alert.BodyText(), "relay refused") {
		t.Errorf("alert body = %q, want it to contain the error %q", p.alert.BodyText(), "relay refused")
	}
}

// View original resolves comms.message.raw and hands the file to the opener.
func TestTicketDiscussion_ViewOriginalOpensTheRawFile(t *testing.T) {
	fb := newFakeDisc()
	fb.rows["commMessages"] = []map[string]any{{"id": "m-9"}}
	p := newDiscCard(t, fb)
	var opened string
	p.OpenFile = func(id, name string) { opened = id }
	p.onOriginal("c-1")
	settleDiscussion(t, p)
	calls := fb.pluginCalls("comms.message.raw")
	if len(calls) != 1 || calls[0].Body["messageId"] != "m-9" || opened != "f-raw" {
		t.Errorf("raw calls = %+v, opened %q; want messageId m-9 opened as f-raw", calls, opened)
	}
}

// Unbinding clears the thread, and repointing swaps the ticket.
func TestTicketDiscussion_SetRecordIDRepoints(t *testing.T) {
	fb := newFakeDisc()
	p := newDiscCard(t, fb)
	if p.TicketID() != "t-1" || p.Source().TicketID() != "t-1" {
		t.Fatalf("bound to %q / %q, want t-1", p.TicketID(), p.Source().TicketID())
	}
	first := p.Source()
	p.SetRecordID("t-2")
	settleDiscussion(t, p)
	if p.Source() == first || p.Source().TicketID() != "t-2" {
		t.Error("repoint kept the old source")
	}
	p.SetRecordID("")
	if p.Source() != nil {
		t.Error("unbinding left a source")
	}
}

// TestTicketDiscussion_BuildDeclaresChildIDs holds the converted tree: the
// card declares its alert and discussion children in Build with stable ids,
// bound to a representative thread and unbound alike.
func TestTicketDiscussion_BuildDeclaresChildIDs(t *testing.T) {
	childIDs := func(p *TicketDiscussion) []string {
		var got []string
		for _, ch := range p.Children() {
			got = append(got, ch.ID())
		}
		return got
	}

	// Unbound: the skeleton exists before any record binds.
	withTheme(t)
	bare := NewTicketDiscussion("td-skel")
	t.Cleanup(bare.teardown)
	if got := childIDs(bare); len(got) != 2 || got[0] != "td-skel.alert" || got[1] != "td-skel.discussion" {
		t.Fatalf("unbound children = %v, want [td-skel.alert td-skel.discussion]", got)
	}
	if bare.Discussion() != findWidget(t, bare, "td-skel.discussion") {
		t.Error("Discussion() is not the declared .discussion child")
	}
	if findWidget(t, bare, "td-skel.alert") == nil {
		t.Error("no .alert child")
	}

	// Bound to a representative thread: the same two ids, no extra chrome.
	p := newDiscCard(t, newFakeDisc())
	if got := childIDs(p); len(got) != 2 || got[0] != "td.alert" || got[1] != "td.discussion" {
		t.Fatalf("bound children = %v, want [td.alert td.discussion]", got)
	}
	if p.Discussion() != findWidget(t, p, "td.discussion") {
		t.Error("Discussion() is not the declared .discussion child")
	}
}

// findWidget locates a descendant by exact ID.
func findWidget(t *testing.T, root core.Widget, id string) core.Widget {
	t.Helper()
	var walk func(w core.Widget) core.Widget
	walk = func(w core.Widget) core.Widget {
		if w.ID() == id {
			return w
		}
		for _, ch := range w.Children() {
			if got := walk(ch); got != nil {
				return got
			}
		}
		return nil
	}
	got := walk(root)
	if got == nil {
		t.Fatalf("widget %q not found", id)
	}
	return got
}
