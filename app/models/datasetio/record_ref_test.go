package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// TestRoundTripRecordScopeRef confirms a record-scope clause survives
// emit → parse: a filter that resolved back to a constant would silently rebind
// a comment list to the literal string "detail-card" on the next save.
func TestRoundTripRecordScopeRef(t *testing.T) {
	ds := models.Dataset{
		Name: "comments",
		Op:   ops.TableQuery{Field: "ticketComments"},
		Filter: map[string]models.Ref{
			"ticketId": models.RefRecord("detail-card"),
		},
	}
	got := roundTrip(t, ds)
	assertDatasetEqual(t, got, ds)
	if k := got.Filter["ticketId"].Kind; k != models.RefKindRecord {
		t.Errorf("ticketId kind = %v, want RefKindRecord", k)
	}
	if src := got.Filter["ticketId"].Source; src != "detail-card" {
		t.Errorf("ticketId source = %q, want the scope widget id", src)
	}
}

// A page saved before own-filter clauses were removed must not parse
// silently into something else: the parser names the removal so the stale
// clause is deleted, not reinterpreted.
func TestParseRejectsRemovedOwnFilterRef(t *testing.T) {
	src := `package pages

import "example.com/garnish/app/models"

var GroupsTreeDataset = models.Dataset{
	Name:   "groupsTree",
	Filter: map[string]models.Ref{"name": models.RefOwnFilter(0)},
}
`
	_, err := Parse("groups.glimmer.go", []byte(src))
	if err == nil || !strings.Contains(err.Error(), "RefOwnFilter was removed") {
		t.Fatalf("Parse err = %v, want the removal named", err)
	}
}
