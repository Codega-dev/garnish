package chatloop

import (
	"regexp"
	"testing"
)

// snakeFilterKey matches a snake_case field used as a filter operand key,
// e.g. `session_id: {_eq`. omni's GraphQL filter inputs name fields in
// camelCase (ticketId), and the fake GraphQL client in these tests does not
// validate field names, so a snake_case key passes every other test here and
// fails only against a real server ("In field \"session_id\": Unknown field").
var snakeFilterKey = regexp.MustCompile(`\b[a-z]+(_[a-z]+)+:\s*\{\s*_`)

// singularLookup and uuidIDVar catch the other two spellings the fake
// accepts and omni refuses: a single-row read is <table>ByID, and its id
// argument is ID!, not UUID!.
var (
	singularLookup = regexp.MustCompile(`\{\s*(ticketComment|ticketCommentTurn|ticket|conversation|workflowState)\(`)
	uuidIDVar      = regexp.MustCompile(`\$id:\s*UUID!`)
)

// TestQueryDocsMatchOmniNaming is the regression test for the Chat tab
// failing against the real server while every fake accepted the document:
// omni filters are camelCase, single-row reads are <table>ByID, and ByID
// and update take ID!.
func TestQueryDocsMatchOmniNaming(t *testing.T) {
	docs := map[string]string{
		"ensurePersonalGroupDoc": ensurePersonalGroupDoc,
		"conversationStatesDoc":  conversationStatesDoc,
		"listSessionsDoc":        listSessionsDoc,
		"listOpenSessionsDoc":    listOpenSessionsDoc,
		"setSessionOpenDoc":      setSessionOpenDoc,
		"renameSessionDoc":       renameSessionDoc,
		"getTicketStateDoc":      getTicketStateDoc,
		"getCommentDoc":          getCommentDoc,
		"listThreadDoc":          listThreadDoc,
		"getTurnRefDoc":          getTurnRefDoc,
		"chatTurnEventsQuery":    chatTurnEventsQuery,
	}
	for name, doc := range docs {
		if m := snakeFilterKey.FindString(doc); m != "" {
			t.Errorf("%s uses snake_case filter key %q; omni filters are camelCase", name, m)
		}
		if m := singularLookup.FindString(doc); m != "" {
			t.Errorf("%s uses singular lookup %q; omni serves <table>ByID", name, m)
		}
		if m := uuidIDVar.FindString(doc); m != "" {
			t.Errorf("%s types $id as UUID!; ByID and update take ID!", name)
		}
	}
}
