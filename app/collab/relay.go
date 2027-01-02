package collab

import (
	"context"
	"encoding/json"
	"errors"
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
	// forget: zero subscribers is not an error). An error that matches
	// ErrRefused says that this person may not publish there.
	Publish(ctx context.Context, channel string, payload map[string]any) error
	// Watch delivers channel events to onEvent and fires onConnect each time
	// the server has accepted the subscription, after every (re)connect. It
	// blocks until ctx is cancelled, reconnecting after any drop, and then
	// returns nil. A refused subscription ends it: it returns an error that
	// matches ErrRefused and asks no more. Both callbacks run on the pump goroutine: they must
	// only decode and enqueue, never touch UI-thread state.
	// onDisconnect fires once after each connection that fired onConnect
	// ends, on the pump goroutine under the same rules.
	Watch(ctx context.Context, channel string, onEvent func(Event), onConnect func(), onDisconnect func()) error
}

// GroupRelay is a Relay that can keep a channel within one group of the server
// (omni's scoped channels).
type GroupRelay interface {
	Relay
	// ForGroup is the relay that publishes for the group and delivers only what was
	// published for it.
	ForGroup(groupID string) Relay
}

// ErrRefused marks what the server does not allow this person on a channel.
var ErrRefused = errors.New("collab: the server does not allow this channel")
