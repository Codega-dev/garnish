package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// Chain levels write through the engine's uniform mutation shape — the same
// create<T> / update<T> / delete<T> the flat Source builds from its list
// query field — with T derived from the level's Table (typeRoot). The three
// functions go on the inputs.ChainLevel only when the level is writable, so a
// nil function is what tells the Tree to hide the Add affordance there.
//
// Mutations run on a worker goroutine and call done from it: a network
// round-trip must not block the UI thread (ChainedSource accepts async done).

// levelWritable reports whether a level gets mutators. ReadOnly opts a level
// out; a lookup level (ParentField "id" — its rows are the parent's own
// target, as the role under a membership) has no foreign key to fill, so a new
// row under it cannot be linked to its parent and it is read-only too.
func levelWritable(l models.LevelBinding) bool {
	return !l.ReadOnly && l.ParentField != "id"
}

// attachMutators fills the level's Insert / Update / Delete when it is
// writable. Dotted fields ("group.name") are display paths through a
// relationship and cannot be written, so they are dropped from inputs.
func (s *ChainSource) attachMutators(lvl *inputs.ChainLevel, depth int, l models.LevelBinding) {
	if !levelWritable(l) {
		return
	}
	t := typeRoot(l.Table)
	lvl.Insert = func(parent inputs.Row, cells map[string]string, done func(inputs.RowKey, error)) {
		input := writableInput(cells, true)
		if depth > 0 {
			id, ok := parent.Record[parentValueKey(l)]
			if !ok || id == nil {
				done("", fmt.Errorf("gqlsource: parent row has no %q to fill %s.%s", parentValueKey(l), l.Table, l.ParentField))
				return
			}
			input[l.ParentField] = id
		}
		if len(input) == 0 {
			done("", fmt.Errorf("gqlsource: nothing to insert into %s", l.Table))
			return
		}
		q := fmt.Sprintf("mutation($input: %sCreateInput!){ create%s(input: $input){ id } }", t, t)
		go func() {
			data, err := s.mutate(q, map[string]any{"input": input})
			if err != nil {
				done("", err)
				return
			}
			var out map[string]struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(data, &out); err != nil {
				done("", err)
				return
			}
			done(inputs.RowKey(out["create"+t].ID), nil)
		}()
	}
	lvl.Update = func(key inputs.RowKey, cells map[string]string, done func(error)) {
		input := writableInput(cells, false)
		if len(input) == 0 {
			done(fmt.Errorf("gqlsource: %s has no writable field in this edit", l.Table))
			return
		}
		q := fmt.Sprintf("mutation($id: ID!, $input: %sUpdateInput!){ update%s(id: $id, input: $input){ id } }", t, t)
		go func() {
			_, err := s.mutate(q, map[string]any{"id": string(key), "input": input})
			done(err)
		}()
	}
	lvl.Delete = func(key inputs.RowKey, done func(error)) {
		q := fmt.Sprintf("mutation($id: ID!){ delete%s(id: $id) }", t)
		go func() {
			_, err := s.mutate(q, map[string]any{"id": string(key)})
			done(err)
		}()
	}
}

// writableInput turns a cell map into a mutation input: dotted display paths
// are dropped, and on create empty cells are left out so the engine applies
// its defaults instead of storing empty strings.
func writableInput(cells map[string]string, skipEmpty bool) map[string]any {
	out := make(map[string]any, len(cells))
	for field, text := range cells {
		if field == "" || strings.Contains(field, ".") {
			continue
		}
		if skipEmpty && strings.TrimSpace(text) == "" {
			continue
		}
		out[field] = text
	}
	return out
}

// mutate runs one mutation with the source's current key, routing an auth
// failure to the auth-fail callback like Fetch does.
func (s *ChainSource) mutate(query string, vars map[string]any) (json.RawMessage, error) {
	s.mu.Lock()
	httpc := s.httpc
	if httpc == nil {
		httpc = &http.Client{Timeout: 30 * time.Second}
		s.httpc = httpc
	}
	key := s.apiKey
	if s.apiKeyFn != nil {
		key = s.apiKeyFn()
	}
	s.mu.Unlock()
	data, err := doGraphQL(context.Background(), httpc, s.endpoint, key, query, vars)
	if err != nil && isAuth(err) {
		s.mu.Lock()
		fail := s.authFail
		s.mu.Unlock()
		if fail != nil {
			fail()
		}
	}
	return data, err
}
