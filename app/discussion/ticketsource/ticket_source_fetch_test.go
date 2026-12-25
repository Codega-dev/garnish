package ticketsource

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

var unfilteredPeopleRE = regexp.MustCompile(`\{\s*(?:users|groups)\s*\{`)

// checkIDFilter asserts that doc is a root query whose id filter names exactly
// want and none of unreferenced.
func checkIDFilter(t *testing.T, doc, root string, want, unreferenced []string) {
	t.Helper()
	ids, ok := idInFilter(doc)
	if !ok {
		t.Fatalf("%s query has no id filter: %s", root, doc)
	}
	got := append([]string(nil), ids...)
	sort.Strings(got)
	w := append([]string(nil), want...)
	sort.Strings(w)
	if strings.Join(got, ",") != strings.Join(w, ",") {
		t.Errorf("%s query ids = %v, want %v (doc %s)", root, got, w, doc)
	}
	set := map[string]bool{}
	for _, id := range got {
		set[id] = true
	}
	for _, id := range unreferenced {
		if set[id] {
			t.Errorf("%s query asks for unreferenced id %q: %s", root, id, doc)
		}
	}
}

// TestDiscussionFetchesOnlyReferencedPeople: a ticket discussion asks omni
// only for the users and groups the thread references — authors, resolvers,
// audience groups and the ticket's own group — never the whole tables.
func TestDiscussionFetchesOnlyReferencedPeople(t *testing.T) {
	f := newFakeOmni(t)
	f.set("tickets", map[string]any{"id": "t-1", "groupId": "g-root"})
	f.set("users",
		map[string]any{"id": "u-ada", "name": "Ada Lovelace", "email": "ada@acme.co"},
		map[string]any{"id": "u-email", "email": "noname@acme.co"},
		map[string]any{"id": "u-res", "name": "Rita Resolver", "email": "rita@acme.co"},
		map[string]any{"id": "u-ghost", "name": "Ghost One", "email": "ghost1@acme.co"},
		map[string]any{"id": "u-ghost2", "name": "Ghost Two", "email": "ghost2@acme.co"})
	f.set("groups",
		map[string]any{"id": "g-root", "name": "Root", "path": "org.root"},
		map[string]any{"id": "g-sub", "name": "Sub", "path": "org.root.sub"},
		map[string]any{"id": "g-other", "name": "Other", "path": "org.other"})
	f.set("ticketComments",
		map[string]any{"id": "c1", "audience": "group", "audienceGroupId": "g-sub", "authorId": "u-ada",
			"body": "first", "createdAt": "2026-11-01T10:00:00Z", "updatedAt": "2026-11-01T10:00:00Z"},
		map[string]any{"id": "c2", "audience": "group", "audienceGroupId": "g-sub", "authorId": "u-email",
			"body": "second", "createdAt": "2026-11-01T11:00:00Z", "updatedAt": "2026-11-01T11:00:00Z",
			"resolution": "resolved", "resolvedBy": "u-res", "resolvedAt": "2026-11-01T12:00:00Z"})

	src := NewTicketSource(Config{Endpoint: f.srv.URL, Exec: f.client(), TicketID: "t-1", MeID: "u-ada"})
	got := pageAll(t, src)
	byID := map[string]inputs.Comment{}
	for _, c := range got {
		byID[c.ID] = c
	}
	if len(got) != 2 {
		t.Fatalf("thread has %d rows, want 2", len(got))
	}

	if c := byID["c1"]; c.Author.Name != "Ada Lovelace" {
		t.Errorf("c1 author = %q, want Ada Lovelace", c.Author.Name)
	}
	if c := byID["c2"]; c.Author.Name != "noname@acme.co" {
		t.Errorf("c2 author = %q, want the email fallback noname@acme.co", c.Author.Name)
	}
	if c := byID["c2"]; c.Resolution.By != "Rita Resolver" {
		t.Errorf("c2 resolved by %q, want Rita Resolver", c.Resolution.By)
	}
	for _, id := range []string{"c1", "c2"} {
		if c := byID[id]; c.Audience.Kind != inputs.AudienceGroup || c.Audience.Label != "sub" {
			t.Errorf("%s audience = %+v, want group labelled sub (path below the ticket group)", id, c.Audience)
		}
	}

	f.mu.Lock()
	docs := append([]string(nil), f.docs...)
	f.mu.Unlock()

	wantUsers := []string{"u-ada", "u-email", "u-res"}
	wantGroups := []string{"g-root", "g-sub"}
	unrefUsers := []string{"u-ghost", "u-ghost2"}
	unrefGroups := []string{"g-other"}
	sawUsers, sawGroups := false, false
	for _, doc := range docs {
		if unfilteredPeopleRE.MatchString(doc) {
			t.Errorf("unfiltered users/groups query recorded: %s", doc)
		}
		m := rootRE.FindStringSubmatch(doc)
		if m == nil {
			continue
		}
		switch m[1] {
		case "users":
			sawUsers = true
			checkIDFilter(t, doc, "users", wantUsers, unrefUsers)
		case "groups":
			sawGroups = true
			checkIDFilter(t, doc, "groups", wantGroups, unrefGroups)
		}
	}
	if !sawUsers {
		t.Error("no users query recorded")
	}
	if !sawGroups {
		t.Error("no groups query recorded")
	}
}
