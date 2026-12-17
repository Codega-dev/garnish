package chatloop

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/inputs"
)

const conversationStatesReply = `{"data":{"workflowStates":[{"id":"st-idle","name":"idle"},{"id":"st-run","name":"running"},{"id":"st-arch","name":"archived"}]}}`

func TestCreateSessionCallsConversationCreate(t *testing.T) {
	s, _, rec := newStoreRig(t, "tok-create", func(c storeCall) string {
		if c.Handler == "chat.conversation.create" {
			return `{"ticket_id":"t-new"}`
		}
		return `{"data":{}}`
	})
	id, err := s.CreateSession(context.Background(), "Hello there")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if id != "t-new" {
		t.Fatalf("id = %q, want t-new", id)
	}
	if got := rec.countHandler("chat.conversation.create"); got != 1 {
		t.Fatalf("conversation.create calls = %d, want 1", got)
	}
	for _, c := range rec.snapshot() {
		if c.Handler == "chat.conversation.create" {
			if c.Body["title"] != "Hello there" {
				t.Fatalf("create body = %v, want title", c.Body)
			}
		}
	}
}

func TestListSessionsAndOpenSessionsFilterAndImportOnce(t *testing.T) {
	var idleRows []string
	for _, i := range []int{3, 12, 7, 1, 10, 5, 2, 11, 4, 9, 6, 8} {
		idleRows = append(idleRows, fmt.Sprintf(
			`{"id":"t-%02d","title":"Chat %d","updatedAt":"2026-01-01T00:%02d:00Z","stateId":"st-idle"}`,
			i, i, i))
	}
	allRows := append([]string{`{"id":"t-arch","title":"Archived","updatedAt":"2026-01-01T00:59:00Z","stateId":"st-arch"}`}, idleRows...)
	listReply := `{"data":{"conversations":[` + strings.Join(allRows, ",") + `]}}`
	openReply := `{"data":{"conversations":[
		{"id":"t-b","title":"B","openScope":"main","tabOrder":2,"stateId":"st-idle"},
		{"id":"t-arch","title":"Old","openScope":"main","tabOrder":0,"stateId":"st-arch"},
		{"id":"t-a","title":"A","openScope":"main","tabOrder":1,"stateId":"st-run"}
	]}}`

	s, srv, rec := newStoreRig(t, "tok-list", func(c storeCall) string {
		switch {
		case c.Handler == "chat.conversations.import":
			return `{"copied":1,"skipped":0,"failed":[]}`
		case strings.Contains(c.Query, "ensurePersonalGroup"):
			return `{"data":{"ensurePersonalGroup":"g-personal"}}`
		case strings.Contains(c.Query, "workflowStates"):
			return conversationStatesReply
		case strings.Contains(c.Query, "UPDATED_AT"):
			return listReply
		case strings.Contains(c.Query, "TAB_ORDER"):
			return openReply
		}
		return `{"data":{}}`
	})

	got, err := s.ListSessions(context.Background())
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 10 {
		t.Fatalf("sessions = %d, want the 10 most recent", len(got))
	}
	for i, wantID := range []string{"t-12", "t-11", "t-10", "t-09", "t-08", "t-07", "t-06", "t-05", "t-04", "t-03"} {
		if got[i].ID != wantID {
			t.Fatalf("session %d = %q, want %q (newest first, archived left out)", i, got[i].ID, wantID)
		}
	}
	for _, row := range got {
		if row.ID == "t-arch" {
			t.Fatal("archived conversation listed")
		}
	}

	calls := rec.snapshot()
	idxEnsure, idxImport, idxList := -1, -1, -1
	for i, c := range calls {
		if c.Query != "" && strings.Contains(c.Query, "ensurePersonalGroup") && idxEnsure < 0 {
			idxEnsure = i
		}
		if c.Handler == "chat.conversations.import" && idxImport < 0 {
			idxImport = i
		}
		if c.Query != "" && strings.Contains(c.Query, "UPDATED_AT") && idxList < 0 {
			idxList = i
		}
	}
	if idxEnsure < 0 || idxImport < 0 || idxList < 0 {
		t.Fatalf("missing requests: ensure=%d import=%d list=%d", idxEnsure, idxImport, idxList)
	}
	if idxEnsure >= idxImport || idxImport >= idxList {
		t.Fatalf("import must wait before the first list query: ensure=%d import=%d list=%d", idxEnsure, idxImport, idxList)
	}

	listCall := rec.queryCalls("UPDATED_AT")[0]
	if listCall.Vars["g"] != "g-personal" || listCall.Vars["archived"] != "st-arch" {
		t.Fatalf("list vars = %v, want personal group and archived state", listCall.Vars)
	}
	for _, want := range []string{"groupId: {_eq: $g}", "stateId: {_neq: $archived}", "UPDATED_AT"} {
		if !strings.Contains(listCall.Query, want) {
			t.Fatalf("list query misses %q: %s", want, listCall.Query)
		}
	}
	for _, c := range calls {
		if c.Handler == "chat.conversations.import" {
			if c.Body["group_id"] != "g-personal" {
				t.Fatalf("import body = %v, want group_id g-personal", c.Body)
			}
		}
	}

	// A second store and more listings for the same signed-in person must
	// reuse the one group lookup and the one import.
	s2 := NewStore(gql.New(srv.URL, "tok-list"))
	open, err := s2.ListOpenSessions(context.Background(), "main")
	if err != nil {
		t.Fatalf("ListOpenSessions: %v", err)
	}
	if len(open) != 2 || open[0].ID != "t-a" || open[1].ID != "t-b" {
		t.Fatalf("open sessions = %+v, want t-a then t-b with archived left out", open)
	}
	openCall := rec.queryCalls("TAB_ORDER")[0]
	if openCall.Vars["g"] != "g-personal" || openCall.Vars["archived"] != "st-arch" || openCall.Vars["scope"] != "main" {
		t.Fatalf("open vars = %v", openCall.Vars)
	}
	for _, want := range []string{"groupId: {_eq: $g}", "stateId: {_neq: $archived}", "openScope: {_eq: $scope}", "TAB_ORDER"} {
		if !strings.Contains(openCall.Query, want) {
			t.Fatalf("open query misses %q: %s", want, openCall.Query)
		}
	}
	if _, err := s2.ListSessions(context.Background()); err != nil {
		t.Fatalf("second ListSessions: %v", err)
	}
	if got := rec.countHandler("chat.conversations.import"); got != 1 {
		t.Fatalf("import calls = %d, want 1 across stores and listings", got)
	}
	if got := rec.countQuery("ensurePersonalGroup"); got != 1 {
		t.Fatalf("personal group lookups = %d, want 1 across stores and listings", got)
	}

	before := len(rec.snapshot())
	empty, err := s2.ListOpenSessions(context.Background(), "")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty scope = %+v, %v, want nothing", empty, err)
	}
	if len(rec.snapshot()) != before {
		t.Fatal("empty scope made a request")
	}
}

func TestConversationImportFailureStillLists(t *testing.T) {
	run := func(t *testing.T, importStatus int, importReply string) {
		t.Helper()
		s, _, rec := newStoreRigStatus(t, "tok-import-fail-"+fmt.Sprint(importStatus, importReply), func(c storeCall) (int, string) {
			switch {
			case c.Handler == "chat.conversations.import":
				if importStatus != http.StatusOK {
					return importStatus, "import exploded"
				}
				return http.StatusOK, importReply
			case strings.Contains(c.Query, "ensurePersonalGroup"):
				return http.StatusOK, `{"data":{"ensurePersonalGroup":"g-personal"}}`
			case strings.Contains(c.Query, "workflowStates"):
				return http.StatusOK, conversationStatesReply
			case strings.Contains(c.Query, "UPDATED_AT"):
				return http.StatusOK, `{"data":{"conversations":[{"id":"t-1","title":"One","updatedAt":"2026-01-01T00:01:00Z","stateId":"st-idle"}]}}`
			}
			return http.StatusOK, `{"data":{}}`
		})
		got, err := s.ListSessions(context.Background())
		if err != nil {
			t.Fatalf("ListSessions = %v, want the list despite import failure", err)
		}
		if len(got) != 1 || got[0].ID != "t-1" {
			t.Fatalf("sessions = %+v, want the list still shown", got)
		}
		if n := rec.countHandler("chat.conversations.import"); n != 1 {
			t.Fatalf("import calls = %d, want 1", n)
		}
		got2, err := s.ListSessions(context.Background())
		if err != nil || len(got2) != 1 {
			t.Fatalf("second list = %+v, %v", got2, err)
		}
		if n := rec.countHandler("chat.conversations.import"); n != 1 {
			t.Fatalf("import retried: calls = %d, want 1", n)
		}
	}
	t.Run("call fails", func(t *testing.T) {
		run(t, http.StatusInternalServerError, "")
	})
	t.Run("failed sessions", func(t *testing.T) {
		run(t, http.StatusOK, `{"copied":0,"skipped":0,"failed":[{"session_id":"s-old","messages":2,"copied":1}]}`)
	})
}

func TestSetSessionOpenWritesScopeAndOrder(t *testing.T) {
	s, _, rec := newStoreRig(t, "tok-open", func(storeCall) string {
		return `{"data":{"updateConversations":{"id":"t1"}}}`
	})
	if err := s.SetSessionOpen(context.Background(), "t1", "main", 2); err != nil {
		t.Fatalf("SetSessionOpen: %v", err)
	}
	updates := rec.queryCalls("updateConversations")
	if len(updates) != 1 {
		t.Fatalf("update calls = %d, want 1", len(updates))
	}
	if !strings.Contains(updates[0].Query, "ConversationsUpdateInput") {
		t.Fatalf("query = %q, want ConversationsUpdateInput", updates[0].Query)
	}
	in, _ := updates[0].Vars["in"].(map[string]any)
	if in["openScope"] != "main" {
		t.Fatalf("openScope = %v, want main", in)
	}
	if n, _ := in["tabOrder"].(float64); n != 2 {
		t.Fatalf("tabOrder = %v, want 2", in)
	}
	if updates[0].Vars["id"] != "t1" {
		t.Fatalf("vars = %v", updates[0].Vars)
	}

	if err := s.SetSessionOpen(context.Background(), "t1", "", 0); err != nil {
		t.Fatalf("close tab: %v", err)
	}
	updates = rec.queryCalls("updateConversations")
	if len(updates) != 2 {
		t.Fatalf("update calls = %d, want 2", len(updates))
	}
	in, _ = updates[1].Vars["in"].(map[string]any)
	v, ok := in["openScope"]
	if !ok || v != "" {
		t.Fatalf("close writes openScope = %#v (present %v), want empty string", v, ok)
	}
}

func TestRenameSessionRefusesBlank(t *testing.T) {
	s, _, rec := newStoreRig(t, "tok-rename", func(storeCall) string {
		return `{"data":{"updateConversations":{"id":"t1"}}}`
	})
	for _, title := range []string{"", "   ", "\n\t "} {
		if err := s.RenameSession(context.Background(), "t1", title); err == nil {
			t.Fatalf("RenameSession(%q) = nil, want error", title)
		}
	}
	if n := rec.countQuery("updateConversations"); n != 0 {
		t.Fatalf("blank rename sent %d requests", n)
	}
	if err := s.RenameSession(context.Background(), "t1", "New title"); err != nil {
		t.Fatalf("RenameSession: %v", err)
	}
	updates := rec.queryCalls("updateConversations")
	if len(updates) != 1 {
		t.Fatalf("update calls = %d, want 1", len(updates))
	}
	in, _ := updates[0].Vars["in"].(map[string]any)
	if in["title"] != "New title" {
		t.Fatalf("title = %v", in)
	}
}

func TestArchiveSessionIdleAndRunning(t *testing.T) {
	s, _, rec := newStoreRig(t, "tok-archive", func(c storeCall) string {
		switch {
		case strings.Contains(c.Query, "workflowStates"):
			return conversationStatesReply
		case strings.Contains(c.Query, "ticketsByID"):
			id, _ := c.Vars["id"].(string)
			if id == "t-run" {
				return `{"data":{"ticketsByID":{"stateId":"st-run"}}}`
			}
			return `{"data":{"ticketsByID":{"stateId":"st-idle"}}}`
		case strings.Contains(c.Query, "updateConversations"):
			return `{"data":{"updateConversations":{"id":"t-idle"}}}`
		}
		return `{"data":{}}`
	})

	err := s.ArchiveSession(context.Background(), "t-run")
	if err == nil || !strings.Contains(err.Error(), "stop the reply first") {
		t.Fatalf("ArchiveSession(running) = %v, want an error saying to stop the reply first", err)
	}
	if n := rec.countQuery("updateConversations"); n != 0 {
		t.Fatalf("running archive sent %d updates, want none", n)
	}

	if err := s.ArchiveSession(context.Background(), "t-idle"); err != nil {
		t.Fatalf("ArchiveSession(idle): %v", err)
	}
	updates := rec.queryCalls("updateConversations")
	if len(updates) != 1 {
		t.Fatalf("update calls = %d, want 1", len(updates))
	}
	if updates[0].Vars["id"] != "t-idle" {
		t.Fatalf("update vars = %v", updates[0].Vars)
	}
	in, _ := updates[0].Vars["in"].(map[string]any)
	if in["stateId"] != "st-arch" {
		t.Fatalf("stateId = %v, want st-arch", in)
	}
}

func TestRespondReportsSessionOpened(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "done"
		r.Content = "hello"
	}
	tools := &fakeTools{}
	approver := &fakeApprover{}
	loop := testLoop(store, model, tools, approver)
	var ids []string
	var titles []string
	loop.SessionOpened = func(id, title string) {
		ids = append(ids, id)
		titles = append(titles, title)
	}
	sink := &chunkSink{}
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "Hello\nworld"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(ids) != 1 || ids[0] != "sess-1" {
		t.Fatalf("ids = %v", ids)
	}
	if len(titles) != 1 || titles[0] != TitleOf("Hello\nworld") {
		t.Fatalf("titles = %v, want %q", titles, TitleOf("Hello\nworld"))
	}
	if titles[0] != "Hello" {
		t.Fatalf("title = %q, want Hello", titles[0])
	}
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "follow-up"}, (&chunkSink{}).fn); err != nil {
		t.Fatalf("second Respond: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("second Respond called SessionOpened again: %v", ids)
	}
}
