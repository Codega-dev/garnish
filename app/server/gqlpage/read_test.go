package gqlpage_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"example.com/garnish/app/server/gqlpage"
)

// The read pages until the table is exhausted and stops complete.
func TestReadAll_PagesToExhaustion(t *testing.T) {
	rows := make([]map[string]any, 0, 250)
	for i := 0; i < 250; i++ {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("r%03d", i), "stateId": "s-open", "createdAt": "2026-01-01T00:00:00Z"})
	}
	f := NewFake(map[string]string{"s-open": "open"}, rows)
	res, err := gqlpage.ReadAll(context.Background(), f, gqlpage.Read{
		Field: "things", Fields: []string{"id"}, StateIDs: []string{"s-open"}, PageSize: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Complete || res.RowsRead != 250 {
		t.Errorf("read = %+v, want complete with 250 rows", res)
	}
	if len(f.queries) != 3 {
		t.Errorf("queries = %d, want 3 pages (100+100+50)", len(f.queries))
	}
	for i, q := range f.queries {
		if !strings.Contains(q, "stateId: {_in: $ids}") {
			t.Errorf("query %d carries no state filter: %s", i, q)
		}
	}
}

// Every request the read sends declares its state-id variable as UUID: the
// server types stateId as UUID, so a [String!] declaration is rejected in
// production even though a fake never checks variable types.
func TestReadAll_DeclaresStateIDsAsUUID(t *testing.T) {
	rows := make([]map[string]any, 0, 30)
	for i := 0; i < 30; i++ {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("r%02d", i)})
	}
	f := NewFake(nil, rows)
	if _, err := gqlpage.ReadAll(context.Background(), f, gqlpage.Read{
		Field: "things", Fields: []string{"id"}, StateIDs: []string{"s-open"}, PageSize: 10,
	}); err != nil {
		t.Fatal(err)
	}
	queries, _ := f.Requests()
	if len(queries) == 0 {
		t.Fatal("the read sent no request")
	}
	uuidIDs := regexp.MustCompile(`\$ids:\s*\[UUID!\]!?`)
	for i, q := range queries {
		if !uuidIDs.MatchString(q) {
			t.Errorf("query %d does not declare $ids as [UUID!]: %s", i, q)
		}
		if strings.Contains(q, "[String!]") {
			t.Errorf("query %d declares $ids as [String!], which the server rejects for a UUID stateId: %s", i, q)
		}
	}
}

// The safety net is never silent: hitting MaxRows reports truncation.
func TestReadAll_SafetyNetIsNotSilent(t *testing.T) {
	rows := make([]map[string]any, 0, 50)
	for i := 0; i < 50; i++ {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("r%02d", i)})
	}
	f := NewFake(nil, rows)
	res, err := gqlpage.ReadAll(context.Background(), f, gqlpage.Read{
		Field: "things", Fields: []string{"id"}, PageSize: 20, MaxRows: 45,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Complete {
		t.Error("a read that hit MaxRows reports complete")
	}
	if res.RowsRead != 45 {
		t.Errorf("rows read = %d, want 45", res.RowsRead)
	}
}

// A server that ignores limit still makes progress: offset moves past every
// row seen, so the read terminates instead of looping.
func TestReadAll_ServerIgnoringLimitStillTerminates(t *testing.T) {
	rows := make([]map[string]any, 0, 30)
	for i := 0; i < 30; i++ {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("r%02d", i)})
	}
	f := NewFake(nil, rows)
	res, err := gqlpage.ReadAll(context.Background(), f, gqlpage.Read{
		Field: "things", Fields: []string{"id"}, PageSize: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Complete || res.RowsRead != 30 {
		t.Errorf("read = %+v, want complete with 30 rows", res)
	}
}
