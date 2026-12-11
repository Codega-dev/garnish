package ops

import (
	"encoding/json"

	"example.com/garnish/app/server/gql"
)

// CreateGroupResult decodes a createGroups mutation response.
type CreateGroupResult struct {
	CreateGroups NodeResult `json:"createGroups"`
}

// CreateGroup creates a row in the groups table with an empty path.
// The caller should follow up with UpdateGroupPath using ltree.Child.
//
// Kind is the Groups.kind discriminator ("system" = bootstrap-seeded,
// "user" = created at runtime). The generated createGroups input requires
// it (non-null String), so it must be sent even though the column defaults
// to 'user'; an empty Kind falls back to "user".
type CreateGroup struct {
	Name string
	Kind string
}

func (op CreateGroup) GraphQL() string {
	return `mutation($n:String!,$k:String!){
        createGroups(input:{name:$n,kind:$k,path:""}){ id }
    }`
}
func (op CreateGroup) Vars() map[string]any {
	kind := op.Kind
	if kind == "" {
		kind = "user"
	}
	return map[string]any{"n": op.Name, "k": kind}
}

// UpdateGroupPathResult decodes an updateGroups mutation response.
type UpdateGroupPathResult struct {
	UpdateGroups NodeResult `json:"updateGroups"`
}

// UpdateGroupPath patches the path column on an existing group.
type UpdateGroupPath struct {
	ID   string
	Path string
}

func (op UpdateGroupPath) GraphQL() string {
	// $p is typed Ltree (not String): Groups.path is an ltree column, so the
	// generated updateGroups input expects the Ltree scalar.
	return `mutation($id:ID!,$p:Ltree!){ updateGroups(id:$id, input:{path:$p}){ id } }`
}
func (op UpdateGroupPath) Vars() map[string]any {
	return map[string]any{"id": op.ID, "p": op.Path}
}

// FetchGroupPathResult decodes the response for a single-group path lookup.
type FetchGroupPathResult struct {
	Groups []GroupPathRow `json:"groups"`
}

// GroupPathRow is one row from a FetchGroupPath query.
type GroupPathRow struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// FetchGroupPath looks up one group's ltree path by ID. It implements
// gql.BatchedOp so concurrent lookups against a loader-equipped Client
// fold into one groups(filter:{id:{_in:[…]}}) roundtrip.
type FetchGroupPath struct {
	GroupID string
}

func (op FetchGroupPath) GraphQL() string {
	return `query($id:ID!){ groups(filter:{id:$id}, limit:1){ id path } }`
}
func (op FetchGroupPath) Vars() map[string]any { return map[string]any{"id": op.GroupID} }

func (op FetchGroupPath) BatchKey() any { return op.GroupID }
func (op FetchGroupPath) BatchedGraphQL(keys []any) (string, map[string]any) {
	ids := make([]string, len(keys))
	for i, k := range keys {
		ids[i], _ = k.(string)
	}
	return `query($ids:[UUID!]!){ groups(filter:{id:{_in:$ids}}){ id path } }`,
		map[string]any{"ids": ids}
}
func (op FetchGroupPath) ProjectInto(raw json.RawMessage, key any) (json.RawMessage, error) {
	return gql.ProjectByField(raw, "groups", "id", key)
}

// DeleteGroup removes a row from the groups table.
type DeleteGroup struct {
	ID string
}

func (op DeleteGroup) GraphQL() string {
	return `mutation($id:ID!){ deleteGroups(id:$id) }`
}
func (op DeleteGroup) Vars() map[string]any { return map[string]any{"id": op.ID} }
