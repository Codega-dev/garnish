package gql

import (
	"context"
	"encoding/json"
	"fmt"
)

// Run executes op against c and decodes the "data" response into Res. If op
// implements Validator, Validate() is called first — a non-nil result is
// wrapped in ValidationError and returned without touching the network.
// Transport failures return TransportError, HTTP 401 returns AuthError,
// GraphQL-level errors return GraphQLError.
//
// When op implements BatchedOp and c.Loader is non-nil, Run routes the call
// through the loader so peers in the same window coalesce into one HTTP
// roundtrip. The loader's response is shaped like the unbatched op's, so
// the Res decoder is identical on both paths.
func Run[Res any](ctx context.Context, c *Client, op Operation) (Res, error) {
	var zero Res
	if v, ok := op.(Validator); ok {
		if err := v.Validate(); err != nil {
			return zero, &ValidationError{Cause: err}
		}
	}
	var data json.RawMessage
	var err error
	if bop, ok := op.(BatchedOp); ok && c.Loader != nil {
		data, err = c.Loader.Enqueue(ctx, bop)
	} else {
		data, err = c.Execute(ctx, op.GraphQL(), op.Vars())
	}
	if err != nil {
		return zero, err
	}
	var result Res
	if err := json.Unmarshal(data, &result); err != nil {
		return zero, &TransportError{Cause: fmt.Errorf("decoding result: %w", err)}
	}
	return result, nil
}
