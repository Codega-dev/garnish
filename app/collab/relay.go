package collab

import (
	"context"
	"encoding/json"
)

// Executor is the narrow GraphQL surface publishing needs;
// *gql.Client satisfies it, tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// Event is one relay delivery on our channel: the published payload plus
// the server-stamped actor ("" when the transport carries none, as in
// tests — production omni always stamps the verified identity).
type Event struct {
	Channel string
	Payload json.RawMessage
	Actor   string
}

// Relay is the dumb transport a Session syncs over: opaque fan-out with
// no persistence and no op semantics. Package gqlrelay speaks omni's
// ephemeral pub/sub; tests substitute an in-memory fake.
type Relay interface {
	// Publish fans payload to live subscribers of channel (fire-and-
	// forget: zero subscribers is not an error).
	Publish(ctx context.Context, channel string, payload map[string]any) error
	// Watch delivers channel events to onEvent and fires onConnect after
	// every (re)subscribe. It blocks until ctx is cancelled, reconnecting
	// after any drop. Both callbacks run on the pump goroutine: they must
	// only decode and enqueue, never touch UI-thread state.
	// onDisconnect fires once after each connection that fired onConnect
	// ends, on the pump goroutine under the same rules.
	Watch(ctx context.Context, channel string, onEvent func(Event), onConnect func(), onDisconnect func())
}
