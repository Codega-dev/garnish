package discussion

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

func seedThread(f *fakeOmni) {
	f.set("tickets", map[string]any{"id": "t-1", "groupId": "g-sales"})
	f.set("groups",
		map[string]any{"id": "g-sales", "name": "Sales", "path": "sales"},
		map[string]any{"id": "g-emea", "name": "EMEA", "path": "sales.emea"})
	f.set("users",
		map[string]any{"id": "u-me", "name": "Priya Shah", "kind": "human"},
		map[string]any{"id": "u-alex", "name": "Alex Chen", "kind": "human"})
	f.set("ticketComments",
		map[string]any{"id": "c1", "audience": "external", "authorName": "Jane Doe", "authorAddress": "jane@acme-corp.co",
			"body": "Just approved.", "createdAt": "2026-11-01T10:00:00Z", "updatedAt": "2026-11-01T10:00:00Z"},
		map[string]any{"id": "c2", "audience": "group", "audienceGroupId": "g-emea", "authorId": "u-me", "body": "Hold the rate.",
			"createdAt": "2026-11-01T11:00:00Z", "updatedAt": "2026-11-01T12:30:00Z"},
		map[string]any{"id": "c3", "parentId": "c2", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-alex", "body": "On it.",
			"createdAt": "2026-11-01T13:00:00Z", "updatedAt": "2026-11-01T13:00:00Z", "resolution": "resolved", "resolvedBy": "u-me", "resolvedAt": "2026-11-01T14:00:00Z"},
		map[string]any{"id": "c4", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-alex", "body": "pondering…",
			"createdAt": "2026-11-01T15:00:00Z", "updatedAt": "2026-11-01T15:00:00Z"},
		map[string]any{"id": "c5", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-alex", "body": "tool call",
			"createdAt": "2026-11-01T16:00:00Z", "updatedAt": "2026-11-01T16:00:00Z"},
		map[string]any{"id": "c6", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-alex", "body": "Here is the answer.",
			"createdAt": "2026-11-01T17:00:00Z", "updatedAt": "2026-11-01T17:00:00Z"})
	f.set("ticketCommentAnchors", map[string]any{"commentId": "c3", "kind": "quote", "before": "Hold ", "target": "the rate", "after": "."})
	f.set("ticketAttachments", map[string]any{"id": "a1", "commentId": "c1", "fileId": "f1", "file": map[string]any{"filename": "contract.pdf", "sizeBytes": 245760}})
	f.set("commMessages", map[string]any{"id": "m1", "commentId": "c1", "direction": "in", "status": "received",
		"authVerdict": "fail", "fromAddress": "jane@acme-corp.co", "mailbox": "sales@example.com"})
	f.set("commentDetails",
		map[string]any{"commentId": "c4", "role": "thinking"},
		map[string]any{"commentId": "c5", "role": "tool"},
		map[string]any{"commentId": "c6", "role": "assistant"})
}

func newSource(f *fakeOmni) *TicketSource {
	return NewTicketSource(Config{Endpoint: f.srv.URL, Exec: f.client(), TicketID: "t-1", MeID: "u-me"})
}

// The thread joins anchors, attachments, authors, audience groups and the
// comms message log onto each row.
func TestTicketSource_JoinsRows(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	byID := map[string]inputs.Comment{}
	for _, c := range pageAll(t, newSource(f)) {
		byID[c.ID] = c
	}

	c2 := byID["c2"]
	if c2.Author.Name != "Priya Shah" || c2.Author.Initials != "PS" || !c2.Mine {
		t.Errorf("c2 author = %+v mine=%v, want Priya Shah / PS / mine", c2.Author, c2.Mine)
	}
	if c2.Audience.Kind != inputs.AudienceGroup || c2.Audience.Label != "emea" {
		t.Errorf("c2 audience = %+v, want group labelled by its path below the ticket's group", c2.Audience)
	}
	if c2.EditedAt.IsZero() || c2.ReplyCount != 1 {
		t.Errorf("c2 editedAt=%v replies=%d, want edited with one reply", c2.EditedAt, c2.ReplyCount)
	}
	c3 := byID["c3"]
	if c3.ParentID != "c2" || c3.Audience.Label != "Sales" || c3.Mine {
		t.Errorf("c3 = parent %q audience %+v mine %v", c3.ParentID, c3.Audience, c3.Mine)
	}
	if c3.Anchor.Kind != inputs.AnchorQuote || c3.Anchor.Target != "the rate" {
		t.Errorf("c3 anchor = %+v, want the quote", c3.Anchor)
	}
	if c3.Resolution.State != inputs.Resolved || c3.Resolution.By != "Priya Shah" {
		t.Errorf("c3 resolution = %+v, want resolved by Priya Shah", c3.Resolution)
	}
}

// A contact's mail shows the contact, its channel, its attachment and the
// unverified flag when the message verdict failed.
func TestTicketSource_ContactAuthorAndUnverifiedFlag(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	var c1 inputs.Comment
	for _, c := range pageAll(t, newSource(f)) {
		if c.ID == "c1" {
			c1 = c
		}
	}
	if c1.Author.Kind != inputs.AuthorContact || c1.Author.Name != "Jane Doe" || c1.Author.Detail != "jane@acme-corp.co" {
		t.Errorf("c1 author = %+v, want the contact", c1.Author)
	}
	if c1.Channel.Name != "Email" || !c1.Channel.Inbound || c1.Audience.Kind != inputs.AudienceExternal {
		t.Errorf("c1 channel = %+v audience %+v, want inbound external Email", c1.Channel, c1.Audience)
	}
	if c1.Delivery.Detail != "From jane@acme-corp.co via sales@example.com" {
		t.Errorf("c1 delivery detail = %q", c1.Delivery.Detail)
	}
	if len(c1.Flags) != 1 || c1.Flags[0].Label != "Unverified sender" {
		t.Errorf("c1 flags = %+v, want the unverified-sender flag", c1.Flags)
	}
	if len(c1.Attachments) != 1 || c1.Attachments[0].Name != "contract.pdf" || c1.Attachments[0].Size != "240 KB" {
		t.Errorf("c1 attachments = %+v", c1.Attachments)
	}
}

// A passing verdict raises no flag, and an outbound failure carries its error.
func TestTicketSource_PassVerdictAndFailedDelivery(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	f.set("commMessages",
		map[string]any{"commentId": "c1", "direction": "in", "status": "received", "authVerdict": "pass"},
		map[string]any{"commentId": "c2", "direction": "out", "status": "failed", "error": "relay refused"})
	byID := map[string]inputs.Comment{}
	for _, c := range pageAll(t, newSource(f)) {
		byID[c.ID] = c
	}
	if len(byID["c1"].Flags) != 0 {
		t.Errorf("pass verdict flags = %+v, want none", byID["c1"].Flags)
	}
	if d := byID["c2"].Delivery; d.State != inputs.DeliveryFailed || d.Detail != "relay refused" || byID["c2"].Channel.Inbound {
		t.Errorf("c2 delivery = %+v inbound=%v, want failed with the error, outbound", d, byID["c2"].Channel.Inbound)
	}
}

// mci's thinking and tool rows stay out of the thread; assistant rows show.
func TestTicketSource_HidesMciThinkingAndToolRows(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	var ids []string
	for _, c := range pageAll(t, newSource(f)) {
		ids = append(ids, c.ID)
	}
	want := []string{"c1", "c2", "c3", "c6"}
	if len(ids) != len(want) {
		t.Fatalf("thread = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("thread = %v, want %v", ids, want)
		}
	}
}

// With the comms and mci plugins absent the thread still reads.
func TestTicketSource_ReadsWithoutPluginTables(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	f.set("commMessages")
	f.set("commentDetails")
	if got := pageAll(t, newSource(f)); len(got) != 6 {
		t.Errorf("thread has %d rows, want all 6", len(got))
	}
}

// A new comment reaches a bound widget: Refresh republishes ChangeReload
// and the next page carries the row.
func TestTicketSource_LiveUpdate(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	src := newSource(f)
	src.Activate()
	if n := len(pageAll(t, src)); n != 4 {
		t.Fatalf("first page = %d rows, want 4", n)
	}
	reloads := 0
	src.Changes().Subscribe(func(c data.Change[inputs.Comment]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	f.mu.Lock()
	f.rows["ticketComments"] = append(f.rows["ticketComments"], map[string]any{"id": "c7", "audience": "group", "audienceGroupId": "g-sales",
		"authorId": "u-alex", "body": "late", "createdAt": "2026-11-01T18:00:00Z", "updatedAt": "2026-11-01T18:00:00Z"})
	f.mu.Unlock()
	src.Refresh()
	for i := 0; i < 400 && reloads == 0; i++ {
		src.Poll()
		time.Sleep(5 * time.Millisecond)
	}
	if reloads == 0 {
		t.Fatal("Refresh published no ChangeReload")
	}
	got := pageAll(t, src)
	if len(got) != 5 || got[4].ID != "c7" {
		t.Errorf("after the update thread = %d rows (last %q), want 5 ending c7", len(got), got[len(got)-1].ID)
	}
}

// Repointing swaps the ticket the next page reads.
func TestTicketSource_SetTicketRepoints(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	src := newSource(f)
	src.SetTicket("")
	if got := pageAll(t, src); len(got) != 0 {
		t.Errorf("no ticket served %d rows, want none", len(got))
	}
	src.SetTicket("t-1")
	if got := pageAll(t, src); len(got) != 4 {
		t.Errorf("ticket served %d rows, want 4", len(got))
	}
}

// The fake refuses what omni refuses: a lower-case order field is not a
// member of the OrderField enum.
func TestFakeRefusesLowerCaseOrderField(t *testing.T) {
	f := newFakeOmni(t)
	_, err := f.client().Execute(context.Background(), `{ ticketComments(orderBy:[{field:createdAt, direction:ASC}]) { id } }`, nil)
	if err == nil || !strings.Contains(err.Error(), `Expected type "TicketCommentsOrderField", found createdAt`) {
		t.Fatalf("err = %v, want omni's enum refusal", err)
	}
	if _, err := f.client().Execute(context.Background(), `{ ticketComments(orderBy:[{field:CREATED_AT, direction:ASC}]) { id } }`, nil); err != nil {
		t.Fatalf("upper-case field refused: %v", err)
	}
}

// TestTicketSource_MinesIsTheViewer pins the thread's attribution: `users`
// lists human A ("u-me") first and the signed-in viewer is B ("u-b"), so
// only B's own comment is Mine — with its Edit and Delete affordances — and
// A's is somebody else's post, exactly as cards/ticket_discussion.go signs a
// posted comment (the author id the viewer lookup returned). Against the
// retired first-human lookup this fails: `me` would be u-me, so A's comment
// would show as the reader's own.
func TestTicketSource_MinesIsTheViewer(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	f.setViewer("u-b")
	f.set("users",
		map[string]any{"id": "u-me", "name": "Priya Shah", "kind": "human"},
		map[string]any{"id": "u-b", "name": "Bea Bo", "kind": "human"},
		map[string]any{"id": "u-alex", "name": "Alex Chen", "kind": "human"})
	f.set("ticketComments",
		map[string]any{"id": "c1", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-me",
			"body": "Hold the rate.", "createdAt": "2026-11-01T10:00:00Z", "updatedAt": "2026-11-01T10:00:00Z"},
		map[string]any{"id": "c2", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-b",
			"body": "On it.", "createdAt": "2026-11-01T11:00:00Z", "updatedAt": "2026-11-01T11:00:00Z"},
		map[string]any{"id": "c3", "audience": "group", "audienceGroupId": "g-sales", "authorId": "u-alex",
			"body": "Here is the answer.", "createdAt": "2026-11-01T12:00:00Z", "updatedAt": "2026-11-01T12:00:00Z"})
	src := NewTicketSource(Config{Endpoint: f.srv.URL, Exec: f.client(), TicketID: "t-1"})
	mine := map[string]bool{}
	names := map[string]string{}
	for _, c := range pageAll(t, src) {
		mine[c.ID] = c.Mine
		names[c.ID] = c.Author.Name
	}
	if !mine["c2"] {
		t.Errorf("c2 (author u-b, the viewer) mine = false, want the signed-in person's own post")
	}
	if mine["c1"] || mine["c3"] {
		t.Errorf("mine = %v for c1/c3, want false: only u-b's comments are the reader's own", map[string]bool{"c1": mine["c1"], "c3": mine["c3"]})
	}
	if names["c2"] != "Bea Bo" {
		t.Errorf("c2 author name = %q, want Bea Bo (names still come from the user list)", names["c2"])
	}
	if names["c1"] != "Priya Shah" {
		t.Errorf("c1 author name = %q, want Priya Shah (the first human on the list keeps her name, she is just not me)", names["c1"])
	}
}

// TestTicketSource_WithoutViewerIsNotMine: a key the server shows no viewer
// for marks nothing Mine and says so, rather than calling somebody else's
// post the reader's own.
func TestTicketSource_WithoutViewerIsNotMine(t *testing.T) {
	f := newFakeOmni(t)
	seedThread(f)
	f.setViewer("") // null viewer: signed out
	src := NewTicketSource(Config{Endpoint: f.srv.URL, Exec: f.client(), TicketID: "t-1"})
	var got []inputs.Comment
	var gotErr error
	done := false
	src.Page("", 0, 100, func(p data.Page[inputs.Comment], err error) {
		got, gotErr, done = p.Items, err, true
	})
	for i := 0; i < 400 && !done; i++ {
		src.Poll()
		time.Sleep(5 * time.Millisecond)
	}
	if !done {
		t.Fatal("Page never answered")
	}
	if gotErr == nil {
		t.Fatalf("a signed-out key read %d rows with no error; want the viewer failure surfaced", len(got))
	}
	if !strings.Contains(gotErr.Error(), "viewer") {
		t.Errorf("err = %v, want the missing viewer named", gotErr)
	}
}
