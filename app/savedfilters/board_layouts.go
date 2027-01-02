package savedfilters

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"github.com/ricochet2200/glimmer/inputs"
)

// maxLayoutLen is the omni-side bound on the stored EncodeKanbanLayout
// text (check(length(layout) <= 16384)). Saves beyond it fail here,
// before the round-trip.
const maxLayoutLen = 16384

// ForBoardLayout returns the KanbanLayoutStore for one board's lane
// arrangement (scopeKey, e.g. "pages.Board/Board1" for the board's widget
// id), or nil when there is no backing to read: no server URL or no data
// token means the lane editor keeps the arrangement for the life of the
// widget instead of a stored one. cfg is read once for the endpoint; the
// token is re-read per request so a re-auth picks up without reopening
// the page.
//
// Like the saved-filter store, this store sends no owner and never looks
// up who the viewer is: omni stamps the owner on create and returns only
// the caller's rows, at most one per scope.
func ForBoardLayout(cfg appsettings.Settings, scopeKey string) inputs.KanbanLayoutStore {
	if strings.TrimSpace(cfg.ServerURL) == "" || strings.TrimSpace(cfg.DataToken()) == "" {
		return nil
	}
	return newBoardLayoutStore(strings.TrimSpace(cfg.ServerURL), appsettings.Load().DataToken, scopeKey)
}

// newBoardLayoutStore builds the store with explicit plumbing so tests
// drive it against a fake endpoint without touching app settings on disk.
func newBoardLayoutStore(endpoint string, apiKeyFn func() string, scopeKey string) *boardLayoutStore {
	return &boardLayoutStore{inner: newStore(endpoint, apiKeyFn, scopeKey, authstate.Fail)}
}

// boardLayoutStore is the inputs.KanbanLayoutStore over omni's
// savedBoardLayouts table: one row per person per board. Load lists by
// scope; Save encodes and updates the row when one exists, creating it
// when none does. It shares the package's endpoint, token and execute
// plumbing with the saved-filter store.
//
// **invariant:** Load reports found only after a Save (or a row the list
// already holds); what it returns equals the last layout saved.
// **invariant:** a row whose layout text no longer decodes reads as not
// found, never as an error.
// **invariant:** every request runs off the UI thread with the viewer's
// token; auth failures report through authstate.Fail.
type boardLayoutStore struct {
	inner *store

	mu    sync.Mutex
	rowID string
}

// Load implements inputs.KanbanLayoutStore.
func (s *boardLayoutStore) Load(done func(inputs.KanbanLayout, bool, error)) {
	go func() {
		layout, found, err := s.load()
		done(layout, found, err)
	}()
}

func (s *boardLayoutStore) load() (inputs.KanbanLayout, bool, error) {
	const q = `query($scope: String!) { savedBoardLayouts(filter: {scopeKey: {_eq: $scope}}) { id layout } }`
	raw, err := s.inner.executeLoad(q, map[string]any{"scope": s.inner.scopeKey})
	if err != nil {
		return inputs.KanbanLayout{}, false, serverErr(err)
	}
	var resp struct {
		Rows []struct {
			ID     string `json:"id"`
			Layout string `json:"layout"`
		} `json:"savedBoardLayouts"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return inputs.KanbanLayout{}, false, fmt.Errorf("savedfilters: decode board layout list: %w", err)
	}
	if len(resp.Rows) == 0 {
		return inputs.KanbanLayout{}, false, nil
	}
	row := resp.Rows[0]
	layout, err := inputs.DecodeKanbanLayout(row.Layout)
	if err != nil {
		log.Printf("savedfilters: skipping undecodable board layout (id %s, scope %s): %v", row.ID, s.inner.scopeKey, err)
		return inputs.KanbanLayout{}, false, nil
	}
	s.mu.Lock()
	s.rowID = row.ID
	s.mu.Unlock()
	return layout, true, nil
}

// Save implements inputs.KanbanLayoutStore.
func (s *boardLayoutStore) Save(layout inputs.KanbanLayout, done func(error)) {
	go func() {
		done(s.save(layout))
	}()
}

func (s *boardLayoutStore) save(layout inputs.KanbanLayout) error {
	enc := inputs.EncodeKanbanLayout(layout)
	if len(enc) > maxLayoutLen {
		return fmt.Errorf("savedfilters: board layout for scope %q exceeds %d bytes", s.inner.scopeKey, maxLayoutLen)
	}
	s.mu.Lock()
	id := s.rowID
	s.mu.Unlock()
	if id == "" {
		var err error
		id, err = s.findRowID()
		if err != nil {
			return err
		}
	}
	if id != "" {
		const q = `mutation($id: ID!, $in: SavedBoardLayoutsUpdateInput!) { updateSavedBoardLayouts(id: $id, input: $in) { id } }`
		if _, err := s.inner.execute(q, map[string]any{"id": id, "in": map[string]any{"layout": enc}}); err != nil {
			return serverErr(err)
		}
		s.mu.Lock()
		s.rowID = id
		s.mu.Unlock()
		return nil
	}
	const q = `mutation($in: SavedBoardLayoutsCreateInput!) { createSavedBoardLayouts(input: $in) { id } }`
	raw, err := s.inner.execute(q, map[string]any{"in": map[string]any{"scopeKey": s.inner.scopeKey, "layout": enc}})
	if err != nil {
		// A create that loses a race with another of the same person's
		// sessions is refused by the unique; list again and update.
		if id, ferr := s.findRowID(); ferr == nil && id != "" {
			const u = `mutation($id: ID!, $in: SavedBoardLayoutsUpdateInput!) { updateSavedBoardLayouts(id: $id, input: $in) { id } }`
			if _, uerr := s.inner.execute(u, map[string]any{"id": id, "in": map[string]any{"layout": enc}}); uerr == nil {
				s.mu.Lock()
				s.rowID = id
				s.mu.Unlock()
				return nil
			}
		}
		return serverErr(err)
	}
	var resp struct {
		Created struct {
			ID string `json:"id"`
		} `json:"createSavedBoardLayouts"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("savedfilters: decode board layout create: %w", err)
	}
	if resp.Created.ID == "" {
		return fmt.Errorf("savedfilters: board layout create returned no id")
	}
	s.mu.Lock()
	s.rowID = resp.Created.ID
	s.mu.Unlock()
	return nil
}

// findRowID lists the scope's rows and reports the first row's id, or ""
// when the scope holds none.
func (s *boardLayoutStore) findRowID() (string, error) {
	const q = `query($scope: String!) { savedBoardLayouts(filter: {scopeKey: {_eq: $scope}}) { id layout } }`
	raw, err := s.inner.execute(q, map[string]any{"scope": s.inner.scopeKey})
	if err != nil {
		return "", serverErr(err)
	}
	var resp struct {
		Rows []struct {
			ID string `json:"id"`
		} `json:"savedBoardLayouts"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("savedfilters: decode board layout list: %w", err)
	}
	if len(resp.Rows) == 0 {
		return "", nil
	}
	return resp.Rows[0].ID, nil
}
