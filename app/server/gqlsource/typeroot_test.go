package gqlsource

import (
	"context"
	"net/http"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestTypeRoot(t *testing.T) {
	for in, want := range map[string]string{
		"notes":      "Notes",
		"acme_Notes": "acme_Notes",
		"":           "",
	} {
		if got := typeRoot(in); got != want {
			t.Errorf("typeRoot(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSource_PrefixedTableMutationNames: a handle-prefixed table keeps its name
// as written in the create, update and delete documents.
func TestSource_PrefixedTableMutationNames(t *testing.T) {
	log := &mutationLog{}
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		log.add(req)
		return `{"data":{"createacme_Notes":{"id":"n1"}}}`, 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "acme_Notes"})
	if id, err := s.Create(context.Background(), map[string]any{"body": "x"}); err != nil || id != "n1" {
		t.Fatalf("Create = %q, %v", id, err)
	}
	if err := s.Update(context.Background(), "n1", map[string]any{"body": "y"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(context.Background(), "n1"); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{
		"acme_NotesCreateInput!", "createacme_Notes(input: $input)",
		"acme_NotesUpdateInput!", "updateacme_Notes(id: $id, input: $input)",
		"deleteacme_Notes(id: $id)",
	} {
		if _, ok := log.find(sub); !ok {
			t.Errorf("no mutation contained %q", sub)
		}
	}
	if _, ok := log.find("Acme_Notes"); ok {
		t.Error("a mutation used the capitalised Acme_Notes")
	}
}

func TestChainSource_PrefixedTableMutationNames(t *testing.T) {
	log := &mutationLog{}
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		log.add(req)
		return `{"data":{"createacme_Notes":{"id":"n9"}}}`, 200
	})
	s := ChainFromLevels(srv.URL, "", []models.LevelBinding{{Table: "acme_Notes", Label: "body", Columns: []string{"body"}}})
	lvl := s.Levels[0]
	wait := func(f func(done func(error))) {
		t.Helper()
		ch := make(chan error, 1)
		f(func(err error) { ch <- err })
		select {
		case err := <-ch:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("mutation never completed")
		}
	}
	wait(func(done func(error)) {
		lvl.Insert(inputs.Row{}, map[string]string{"body": "x"}, func(_ inputs.RowKey, err error) { done(err) })
	})
	wait(func(done func(error)) { lvl.Update("n9", map[string]string{"body": "y"}, done) })
	wait(func(done func(error)) { lvl.Delete("n9", done) })
	for _, sub := range []string{
		"acme_NotesCreateInput!", "createacme_Notes(input: $input)",
		"acme_NotesUpdateInput!", "updateacme_Notes(id: $id, input: $input)",
		"deleteacme_Notes(id: $id)",
	} {
		if _, ok := log.find(sub); !ok {
			t.Errorf("no mutation contained %q", sub)
		}
	}
	if _, ok := log.find("Acme_Notes"); ok {
		t.Error("a mutation used the capitalised Acme_Notes")
	}
}
