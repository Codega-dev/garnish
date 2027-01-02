package savedfilters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// maxQueryLen is the omni-side bound on the stored EncodeTreeQuery text
// (check(length(query) <= 16384)). Saves beyond it fail here, before the
// round-trip, with the row's name in the error.
const maxQueryLen = 16384

// requestTimeout bounds one omni round-trip. The fake endpoint in tests
// answers at once; production List failures surface through the Tree's
// saved-filter error rather than hanging the picker.
const requestTimeout = 15 * time.Second

// listLimit caps one scope's list. A person's filters for one table are
// few; the cap only stops a degenerate scope from paging.
const listLimit = 500

// nilGroupID is how a client says "no group" for sharedGroupId: the nil
// UUID. The GraphQL library the server runs cannot carry an explicit null
// to a resolver (a null literal is a syntax error and a null variable is
// dropped), so for this one column the nil UUID is the spelling of null,
// stored as SQL NULL. Private on create, unshare on update.
const nilGroupID = "00000000-0000-0000-0000-000000000000"

// someoneElse is the Author of a filter whose author is not the viewer
// when their name cannot be read (or is empty). The listing still
// succeeds — the name lookup never breaks a good list.
const someoneElse = "someone else"

// ForTree returns the SavedFilterStore for one bound table, or nil when
// there is no backing to read: no server URL or no data token means the
// Tree shows no picker. cfg is read once for the endpoint; the token is
// re-read per request so a re-auth picks up without reopening the page.
func ForTree(cfg appsettings.Settings, scopeKey string) inputs.SavedFilterStore {
	if strings.TrimSpace(cfg.ServerURL) == "" || strings.TrimSpace(cfg.DataToken()) == "" {
		return nil
	}
	return newStore(strings.TrimSpace(cfg.ServerURL), appsettings.Load().DataToken, scopeKey, authstate.Fail)
}

// newStore builds the store with explicit plumbing so tests drive it
// against a fake endpoint without touching app settings on disk.
func newStore(endpoint string, apiKeyFn func() string, scopeKey string, onAuthFail func()) *store {
	return &store{
		endpoint:   endpoint,
		apiKeyFn:   apiKeyFn,
		scopeKey:   scopeKey,
		onAuthFail: onAuthFail,
	}
}

// store is the inputs.SavedFilterStore over omni's savedTreeFilters
// table. It reflects what omni decides: visibility, editing rights and
// the viewer's default pointer all come from the server, and the store
// enforces none of them itself.
type store struct {
	endpoint   string
	apiKeyFn   func() string
	scopeKey   string
	onAuthFail func()

	changes core.Publisher[struct{}]
	pubMu   sync.Mutex
}

// Changes implements inputs.SavedFilterStore.
func (s *store) Changes() *core.Publisher[struct{}] {
	return &s.changes
}

// publish broadcasts one write. Serialized so concurrent saves never
// interleave subscriber dispatch.
func (s *store) publish() {
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	s.changes.Publish(struct{}{})
}

// List implements inputs.SavedFilterStore. The listing offers the groups
// the viewer may share into as audiences; every filter omni returned is
// reported with omni's audience, author and read-only verdict.
func (s *store) List(done func(inputs.SavedFilterListing, error)) {
	go func() {
		listing, err := s.list()
		if err != nil {
			done(inputs.SavedFilterListing{}, err)
			return
		}
		done(listing, nil)
	}()
}

func (s *store) list() (inputs.SavedFilterListing, error) {
	q := fmt.Sprintf(`query($scope: String!) {
  viewer { id }
  savedTreeFilterAccess { groups { id name canShare canCurate } }
  savedTreeFilters(filter: {scopeKey: {_eq: $scope}}, orderBy: [{field: NAME, direction: ASC}], limit: %d) { id name query ownerUserId sharedGroupId }
  savedTreeFilterDefaults(filter: {scopeKey: {_eq: $scope}}) { id filterId }
}`, listLimit)
	raw, err := s.executeLoad(q, map[string]any{"scope": s.scopeKey})
	if err != nil {
		return inputs.SavedFilterListing{}, serverErr(err)
	}
	var resp struct {
		Viewer *struct {
			ID string `json:"id"`
		} `json:"viewer"`
		Access struct {
			Groups []struct {
				ID        string  `json:"id"`
				Name      *string `json:"name"`
				CanShare  bool    `json:"canShare"`
				CanCurate bool    `json:"canCurate"`
			} `json:"groups"`
		} `json:"savedTreeFilterAccess"`
		Rows []struct {
			ID            string  `json:"id"`
			Name          string  `json:"name"`
			Query         string  `json:"query"`
			OwnerUserID   string  `json:"ownerUserId"`
			SharedGroupID *string `json:"sharedGroupId"`
		} `json:"savedTreeFilters"`
		Defaults []struct {
			ID       string `json:"id"`
			FilterID string `json:"filterId"`
		} `json:"savedTreeFilterDefaults"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return inputs.SavedFilterListing{}, fmt.Errorf("savedfilters: decode list: %w", err)
	}
	if resp.Viewer == nil || strings.TrimSpace(resp.Viewer.ID) == "" {
		return inputs.SavedFilterListing{}, fmt.Errorf("savedfilters: saved filters need a signed-in person")
	}
	viewer := resp.Viewer.ID

	groupName := make(map[string]string, len(resp.Access.Groups))
	groupCurate := make(map[string]bool, len(resp.Access.Groups))
	audiences := make([]inputs.SavedFilterAudience, 0)
	for _, g := range resp.Access.Groups {
		name := ""
		if g.Name != nil {
			name = *g.Name
		}
		groupName[g.ID] = name
		groupCurate[g.ID] = g.CanCurate
		if g.CanShare {
			audiences = append(audiences, inputs.SavedFilterAudience{ID: g.ID, Label: name})
		}
	}
	sort.SliceStable(audiences, func(i, j int) bool {
		if audiences[i].Label != audiences[j].Label {
			return audiences[i].Label < audiences[j].Label
		}
		return audiences[i].ID < audiences[j].ID
	})

	defaultID := ""
	if len(resp.Defaults) > 0 {
		defaultID = resp.Defaults[0].FilterID
	}

	// Best-effort author names for filters the viewer did not write.
	owners := make([]string, 0)
	seen := map[string]bool{}
	for _, r := range resp.Rows {
		if r.OwnerUserID == "" || r.OwnerUserID == viewer || seen[r.OwnerUserID] {
			continue
		}
		seen[r.OwnerUserID] = true
		owners = append(owners, r.OwnerUserID)
	}
	names, err := s.authorNames(owners)
	if err != nil {
		return inputs.SavedFilterListing{}, err
	}

	out := make([]inputs.SavedFilter, 0, len(resp.Rows))
	for _, r := range resp.Rows {
		dec, err := inputs.DecodeTreeQuery(r.Query)
		if err != nil {
			log.Printf("savedfilters: skipping undecodable filter %q (id %s, scope %s): %v", r.Name, r.ID, s.scopeKey, err)
			continue
		}
		audience := ""
		if r.SharedGroupID != nil {
			audience = normalizeAudience(*r.SharedGroupID)
		}
		label := ""
		if audience != "" {
			label = groupName[audience]
			if _, ok := groupName[audience]; !ok || label == "" {
				label = "Shared"
			}
		}
		author := ""
		if r.OwnerUserID != viewer {
			author = names[r.OwnerUserID]
			if author == "" {
				author = someoneElse
			}
		}
		readOnly := true
		if r.OwnerUserID == viewer || (audience != "" && groupCurate[audience]) {
			readOnly = false
		}
		out = append(out, inputs.SavedFilter{
			ID:            r.ID,
			Name:          r.Name,
			Query:         dec,
			Audience:      audience,
			AudienceLabel: label,
			Author:        author,
			ReadOnly:      readOnly,
			Default:       r.ID == defaultID,
		})
	}
	return inputs.SavedFilterListing{Filters: out, Audiences: audiences}, nil
}

// loadMaxWait bounds how long executeLoad waits out rate limits in total, and
// loadFallbackWait is one wait when omni names none.
const (
	loadMaxWait      = 10 * time.Minute
	loadFallbackWait = 5 * time.Second
)

// loadSleep is the wait between refused loads; tests replace it.
var loadSleep = time.Sleep

// executeLoad is execute for what a page reads once when it opens. A 429 is
// waited out instead of reported: nobody asks again, so giving up would leave
// the page on its default lanes and filters until it is opened anew.
func (s *store) executeLoad(query string, vars map[string]any) (json.RawMessage, error) {
	var waited time.Duration
	for {
		raw, err := s.execute(query, vars)
		var refused *gql.RateLimitedError
		if !errors.As(err, &refused) {
			return raw, err
		}
		wait := refused.RetryAfter
		if wait <= 0 {
			wait = loadFallbackWait
		}
		if waited += wait; waited > loadMaxWait {
			return nil, err
		}
		loadSleep(wait)
	}
}

// authorNames asks omni once for the display names of ids. A caller that
// may not read users still gets a listing: any failure other than an
// auth failure maps every id to "" (the caller shows "someone else").
// An auth failure reports through onAuthFail (in execute) and fails the
// list, so a dead credential never renders as a quiet "someone else".
func (s *store) authorNames(ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	const q = `query($ids: [UUID!]) { users(filter: {id: {_in: $ids}}) { id name } }`
	raw, err := s.execute(q, map[string]any{"ids": ids})
	if err != nil {
		var auth gql.AuthError
		if errors.As(err, &auth) {
			return nil, fmt.Errorf("savedfilters: %w", err)
		}
		return out, nil
	}
	var resp struct {
		Users []struct {
			ID   string  `json:"id"`
			Name *string `json:"name"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return out, nil
	}
	for _, u := range resp.Users {
		if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
			out[u.ID] = *u.Name
		}
	}
	return out, nil
}

// Save implements inputs.SavedFilterStore.
func (s *store) Save(f inputs.SavedFilter, done func(inputs.SavedFilter, error)) {
	go func() {
		done(s.save(f))
	}()
}

func (s *store) save(f inputs.SavedFilter) (inputs.SavedFilter, error) {
	name := strings.TrimSpace(f.Name)
	if name == "" {
		return inputs.SavedFilter{}, fmt.Errorf("savedfilters: name is required")
	}
	enc := inputs.EncodeTreeQuery(f.Query)
	if len(enc) > maxQueryLen {
		return inputs.SavedFilter{}, fmt.Errorf("savedfilters: filter %q exceeds %d bytes", name, maxQueryLen)
	}
	audience := normalizeAudience(strings.TrimSpace(f.Audience))
	shared := audience
	if shared == "" {
		shared = nilGroupID
	}
	id := strings.TrimSpace(f.ID)
	if id == "" {
		const q = `mutation($in: SavedTreeFiltersCreateInput!) { createSavedTreeFilters(input: $in) { id } }`
		raw, err := s.execute(q, map[string]any{"in": map[string]any{
			"scopeKey": s.scopeKey, "name": name, "query": enc, "sharedGroupId": shared,
		}})
		if err != nil {
			return inputs.SavedFilter{}, serverErr(err)
		}
		var resp struct {
			Created struct {
				ID string `json:"id"`
			} `json:"createSavedTreeFilters"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return inputs.SavedFilter{}, fmt.Errorf("savedfilters: decode create: %w", err)
		}
		if resp.Created.ID == "" {
			return inputs.SavedFilter{}, fmt.Errorf("savedfilters: create returned no id")
		}
		id = resp.Created.ID
	} else {
		// omni treats a value equal to the stored one as no change, so
		// an update sends every field.
		const q = `mutation($id: ID!, $in: SavedTreeFiltersUpdateInput!) { updateSavedTreeFilters(id: $id, input: $in) { id } }`
		if _, err := s.execute(q, map[string]any{"id": id, "in": map[string]any{
			"name": name, "query": enc, "sharedGroupId": shared,
		}}); err != nil {
			return inputs.SavedFilter{}, serverErr(err)
		}
	}
	s.publish()
	return inputs.SavedFilter{ID: id, Name: name, Query: f.Query, Audience: audience}, nil
}

// SetDefault implements inputs.SavedFilterStore: the row with id becomes
// the viewer's one default for the scope; "" clears it. The pointer is
// the viewer's own row in savedTreeFilterDefaults, so it may name another
// author's shared filter, or a filter that is gone (which means none).
func (s *store) SetDefault(id string, done func(error)) {
	go func() {
		done(s.setDefault(id))
	}()
}

func (s *store) setDefault(id string) error {
	const rq = `query($scope: String!) { savedTreeFilterDefaults(filter: {scopeKey: {_eq: $scope}}) { id filterId } }`
	raw, err := s.execute(rq, map[string]any{"scope": s.scopeKey})
	if err != nil {
		return serverErr(err)
	}
	var resp struct {
		Rows []struct {
			ID       string `json:"id"`
			FilterID string `json:"filterId"`
		} `json:"savedTreeFilterDefaults"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("savedfilters: decode defaults: %w", err)
	}
	rowID := ""
	if len(resp.Rows) > 0 {
		rowID = resp.Rows[0].ID
	}
	id = strings.TrimSpace(id)
	switch {
	case id != "" && rowID != "":
		const u = `mutation($id: ID!, $in: SavedTreeFilterDefaultsUpdateInput!) { updateSavedTreeFilterDefaults(id: $id, input: $in) { id } }`
		if _, err := s.execute(u, map[string]any{"id": rowID, "in": map[string]any{"filterId": id}}); err != nil {
			return serverErr(err)
		}
	case id != "" && rowID == "":
		const c = `mutation($in: SavedTreeFilterDefaultsCreateInput!) { createSavedTreeFilterDefaults(input: $in) { id } }`
		raw, err := s.execute(c, map[string]any{"in": map[string]any{"scopeKey": s.scopeKey, "filterId": id}})
		if err != nil {
			return serverErr(err)
		}
		var created struct {
			Row struct {
				ID string `json:"id"`
			} `json:"createSavedTreeFilterDefaults"`
		}
		if err := json.Unmarshal(raw, &created); err != nil {
			return fmt.Errorf("savedfilters: decode default create: %w", err)
		}
		if created.Row.ID == "" {
			return fmt.Errorf("savedfilters: default create returned no id")
		}
	default:
		if rowID == "" {
			return nil
		}
		const d = `mutation($id: ID!) { deleteSavedTreeFilterDefaults(id: $id) }`
		if _, err := s.execute(d, map[string]any{"id": rowID}); err != nil {
			return serverErr(err)
		}
	}
	s.publish()
	return nil
}

// Delete implements inputs.SavedFilterStore.
func (s *store) Delete(id string, done func(error)) {
	go func() {
		done(s.delete(id))
	}()
}

func (s *store) delete(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("savedfilters: id is required")
	}
	const q = `mutation($id: ID!) { deleteSavedTreeFilters(id: $id) }`
	if _, err := s.execute(q, map[string]any{"id": id}); err != nil {
		return serverErr(err)
	}
	s.publish()
	return nil
}

// normalizeAudience maps the server's spellings of "no group" to "":
// JSON null decodes to nil before this is called, and the nil UUID is
// the wire spelling of null for sharedGroupId.
func normalizeAudience(a string) string {
	if a == nilGroupID {
		return ""
	}
	return a
}

// serverErr maps a round-trip failure to the error the picker shows:
// omni's own refusal (a GraphQL error) passes through verbatim, without
// a Go prefix chain in front of it; an auth failure passes through so
// re-auth still triggers; anything else keeps the savedfilters: prefix.
func serverErr(err error) error {
	var auth gql.AuthError
	if errors.As(err, &auth) {
		return err
	}
	var graph *gql.GraphQLError
	if errors.As(err, &graph) {
		return errors.New(graph.Message)
	}
	return fmt.Errorf("savedfilters: %w", err)
}

// execute runs one GraphQL document with the current token, reporting
// auth failures through onAuthFail like every other garnish binding.
func (s *store) execute(document string, vars map[string]any) (json.RawMessage, error) {
	token := ""
	if s.apiKeyFn != nil {
		token = s.apiKeyFn()
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	raw, err := gql.New(s.endpoint, token).Execute(ctx, document, vars)
	if err != nil {
		var auth gql.AuthError
		if errors.As(err, &auth) && s.onAuthFail != nil {
			s.onAuthFail()
		}
		return nil, err
	}
	return raw, nil
}
