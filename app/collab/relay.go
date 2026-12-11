package collab

import (
	"context"
	"encoding/json"
	"strconv"

	"example.com/garnish/app/server/gqlsource"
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
// no persistence and no op semantics. GQLRelay speaks omni's ephemeral
// pub/sub; tests substitute an in-memory fake.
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

// publishMutation is omni's ephemeral publish (subscriptions-and-events):
// type is both eventType and resourceType on the wire; the actor stamps
// from the verified identity, never the client.
const publishMutation = `mutation($type: String!, $payload: JSON) { publish(type: $type, payload: $payload) }`

// GQLRelay is the production Relay over omni's ephemeral pub/sub. Publish
// goes through the Executor (plain HTTP POST); Watch runs the shared
// graphql-transport-ws pump against the endpoint's subscriptions URL.
type GQLRelay struct {
	Exec     Executor
	Endpoint string
	APIKey   string
}

// Publish implements Relay.
func (r *GQLRelay) Publish(ctx context.Context, channel string, payload map[string]any) error {
	_, err := r.Exec.Execute(ctx, publishMutation, map[string]any{
		"type":    channel,
		"payload": payload,
	})
	return err
}

// docEventsQuery subscribes to exactly one ephemeral channel. The channel
// is JSON-quoted into the query text (paths carry slashes and may carry
// quotes); actorUserID vouches authorship on receipt.
func docEventsQuery(channel string) string {
	return `subscription { events(types: [` + strconv.Quote(channel) + `]) { eventType resourceType payload actorUserID occurredAt } }`
}

// Watch implements Relay.
func (r *GQLRelay) Watch(ctx context.Context, channel string, onEvent func(Event), onConnect func(), onDisconnect func()) {
	gqlsource.WatchPayload(ctx, gqlsource.WsEndpoint(r.Endpoint), r.APIKey,
		docEventsQuery(channel),
		func(raw json.RawMessage) {
			if ev, ok := decodeEvent(raw, channel); ok {
				onEvent(ev)
			}
		}, onConnect, onDisconnect)
}
