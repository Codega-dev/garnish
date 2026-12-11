package gqlsource

import (
	"testing"

	"example.com/garnish/app/databinding"
)

// RecordSource must satisfy the runtime's RecordFetcher, so the generated
// bindRecords can hand one to databinding.BindRecord.
var _ databinding.RecordFetcher = (*RecordSource)(nil)

func TestBuildRecordQuery(t *testing.T) {
	got := buildRecordQuery("tickets", []string{"title", "description"})
	want := "query($id: ID!) { ticketsByID(id: $id) { id title description } }"
	if got != want {
		t.Errorf("buildRecordQuery:\n got: %s\nwant: %s", got, want)
	}
}

func TestBuildRecordQuery_relationPath(t *testing.T) {
	// A dotted path selects a relationship block, and id is always included.
	got := buildRecordQuery("tickets", []string{"assignee.name"})
	want := "query($id: ID!) { ticketsByID(id: $id) { id assignee { name } } }"
	if got != want {
		t.Errorf("buildRecordQuery relation:\n got: %s\nwant: %s", got, want)
	}
}

func TestBuildRecordQuery_noFields(t *testing.T) {
	// With no column fields, the query still selects the key.
	got := buildRecordQuery("persons", nil)
	want := "query($id: ID!) { personsByID(id: $id) { id } }"
	if got != want {
		t.Errorf("buildRecordQuery no fields:\n got: %s\nwant: %s", got, want)
	}
}
