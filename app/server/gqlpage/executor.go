package gqlpage

import (
	"context"
	"encoding/json"
)

// Executor is the narrow surface ReadAll needs: one GraphQL request in, the
// "data" payload out. *gql.Client satisfies it, so every feed hands over its
// own client; tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}
