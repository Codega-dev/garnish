package gqlsource

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestNewFromDatasetSelectsTextPartFields: a column whose parts read subject
// and snippet puts snippet in the query selection although no column shows it,
// and a field two columns' parts name appears once.
func TestNewFromDatasetSelectsTextPartFields(t *testing.T) {
	fields := []Field{
		{Name: "subject", Column: inputs.TreeColumn{Title: "Message", TextParts: []inputs.TextPart{
			{Field: "subject", Style: inputs.TextPartStrong},
			{Field: "snippet", Style: inputs.TextPartMuted},
		}}},
		{Name: "sender", Column: inputs.TreeColumn{Title: "From", TextParts: []inputs.TextPart{{Field: "snippet"}}}},
	}
	ds := models.Dataset{Name: "mail", Op: ops.TableQuery{Field: "messages"}}
	s := NewFromDataset("http://srv", "key", ds, fields)
	if n := strings.Count(s.queryText, "snippet"); n != 1 {
		t.Errorf("snippet selected %d times, want once:\n%s", n, s.queryText)
	}
	if got := textPartFields(fields); len(got) != 2 || got[0] != "subject" || got[1] != "snippet" {
		t.Errorf("textPartFields = %v", got)
	}
}
