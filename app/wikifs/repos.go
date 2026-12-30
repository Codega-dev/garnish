package wikifs

import "encoding/json"

// Repo is one repository of a wiki that has several (the plugin's
// WIKI_REPOSITORIES).
type Repo struct {
	// Name is what SetRepo takes, "" for the wiki's first repository.
	Name        string `json:"repo"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// GroupID is the group whose roles reach the repository, "" for a wiki
	// without groups. Its events and co-editing carry it.
	GroupID string `json:"group_id"`
	Access  Access `json:"access"`
}

// Repos asks which repositories the caller may read (wiki.repos), in the wiki's
// order. A plugin from before there could be several refuses it.
func (w *WikiFS) Repos(done func([]Repo, error)) {
	ask(w, "repos", nil, map[string]any{}, func(a struct {
		Repos []Repo `json:"repos"`
	}, err error) {
		done(a.Repos, err)
	})
}

// SetRepo makes every call about the repository named name; "" is the wiki's first.
//
// **Requires:** w has not been used yet. Another repository is another WikiFS.
func (w *WikiFS) SetRepo(name string) {
	w.mu.Lock()
	w.conn.repo = name
	w.mu.Unlock()
}

// RepoChangeSubscription is ChangeSubscription for the repositories of groups: the
// changes of all those the subscriber may read, each with Change.Repo.
const RepoChangeSubscription = `subscription { events(types: ["wiki.repo.changed"]) { eventType payload } }`

// withRepo adds "repo" to a request body.
func withRepo(body []byte, repo string) ([]byte, error) {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	name, err := json.Marshal(repo)
	if err != nil {
		return nil, err
	}
	fields["repo"] = name
	return json.Marshal(fields)
}
