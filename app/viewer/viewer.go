// Package viewer is the one signed-in identity lookup garnish shares:
// ID runs `{ viewer { id } }` through the narrow Execute(ctx, query, vars)
// shape every garnish site already carries (a *gql.Client satisfies it,
// tests substitute a fake), so attribution — comments, filed bugs and
// tasks, the runs feed, page-design annotations, the ticket thread's Mine
// and the top bar's avatar — speaks as the person whose key is stored,
// never as some other user guessed from a list.
//
// **invariant:** ID never returns a guessed id: a null viewer (signed
// out), an empty id, or an executor failure returns ErrNoViewer or the
// executor's error, and every caller surfaces it instead of substituting
// another user's id.
package viewer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Query is the one lookup, kept verbatim so a fake answers it and the
// shape stays reviewable.
const Query = `{ viewer { id } }`

// ErrNoViewer means the server answered `{ viewer { id } }` with no viewer
// or an empty id: the key is signed out or not accepted. Callers test for
// it (errors.Is) and surface it; no caller substitutes another user's id.
var ErrNoViewer = errors.New("viewer: no signed-in viewer for the key")

// ID returns the signed-in user's id by executing `{ viewer { id } }`.
// exec is the caller's narrow GraphQL surface; *gql.Client satisfies it.
func ID(ctx context.Context, exec interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}) (string, error) {
	raw, err := exec.Execute(ctx, Query, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Viewer *struct {
			ID string `json:"id"`
		} `json:"viewer"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("decode viewer: %w", err)
	}
	if resp.Viewer == nil || resp.Viewer.ID == "" {
		return "", ErrNoViewer
	}
	return resp.Viewer.ID, nil
}

// Who returns the signed-in user's id and display name, "" for a name they do not have. It
// asks the viewer and not the list of users, which only few people may read.
//
// **On error:** as ID.
func Who(ctx context.Context, exec interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}) (id, name string, err error) {
	raw, err := exec.Execute(ctx, `{ viewer { id name } }`, nil)
	if err != nil {
		return "", "", err
	}
	var resp struct {
		Viewer struct{ ID, Name string } `json:"viewer"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", "", fmt.Errorf("decode viewer: %w", err)
	}
	if resp.Viewer.ID == "" {
		return "", "", ErrNoViewer
	}
	return resp.Viewer.ID, resp.Viewer.Name, nil
}
