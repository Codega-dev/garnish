package gql

import "encoding/json"

// Operation is a typed GraphQL operation — a query or mutation that owns
// its document text and variable bindings.
//
// **invariant:** GraphQL() returns a syntactically valid GraphQL document
// whose declared variables are consistent with the map returned by Vars().
type Operation interface {
	GraphQL() string
	Vars() map[string]any
}

// Validator is implemented by Operations that can self-validate before being
// sent to the server. Run calls Validate() when present and returns a
// ValidationError on failure, short-circuiting the network call.
type Validator interface {
	Validate() error
}

// ListQuery extends Operation for paginated list queries. gqlsource's
// NewFromDataset uses QueryField to identify the root field in the response.
type ListQuery interface {
	Operation
	QueryField() string // GraphQL root field name, e.g. "persons"
}

// BatchedOp is implemented by Operations that can be coalesced with peers
// of the same shape into a single multi-key query. When a Client carries a
// non-nil Loader, Run routes BatchedOp calls through the loader, which
// merges pending requests within a short window and dispatches one HTTP
// roundtrip per shape.
//
// The contract:
//   - BatchKey returns this instance's canonical key. The loader collects
//     peer instances and passes the deduped key list to BatchedGraphQL.
//   - BatchedGraphQL builds the merged document + vars for keys; the
//     response carries rows for every key.
//   - ProjectInto slices the merged response down to just the rows matching
//     this caller's key, in the shape Operation's unbatched response would
//     have produced — so Run's generic Res decoder reads it identically.
//
// Ops that don't implement BatchedOp pass through as individual HTTP calls.
type BatchedOp interface {
	Operation
	BatchKey() any
	BatchedGraphQL(keys []any) (query string, vars map[string]any)
	ProjectInto(raw json.RawMessage, key any) (json.RawMessage, error)
}
