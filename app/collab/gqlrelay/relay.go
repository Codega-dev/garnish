package gqlrelay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlws"
)

// publishMutation is omni's ephemeral publish (subscriptions-and-events):
// type is both eventType and resourceType on the wire; the actor stamps
// from the verified identity, never the client.
const publishMutation = `mutation($type: String!, $payload: JSON) { publish(type: $type, payload: $payload) }`

// Relay is the production collab.Relay over omni's ephemeral pub/sub. Publish
// goes through the Executor (plain HTTP POST); Watch runs the shared
// graphql-transport-ws pump against the endpoint's subscriptions URL.
type Relay struct {
	Exec     collab.Executor
	Endpoint string
	APIKey   string
	// GroupID is the group events are published for and taken from, for a channel
	// that omni declares scoped; "" for every other (ForGroup).
	GroupID string
}

// ForGroup implements collab.GroupRelay.
func (r *Relay) ForGroup(groupID string) collab.Relay {
	in := *r
	in.GroupID = groupID
	return &in
}

const publishToMutation = `mutation($type: String!, $payload: JSON, $group: ID!) { publish(type: $type, payload: $payload, groupID: $group) }`

// Publish implements collab.Relay.
func (r *Relay) Publish(ctx context.Context, channel string, payload map[string]any) error {
	doc, vars := publishMutation, map[string]any{
		"type":    channel,
		"payload": payload,
	}
	if r.GroupID != "" {
		doc, vars["group"] = publishToMutation, r.GroupID
	}
	_, err := r.Exec.Execute(ctx, doc, vars)
	var refused *gql.GraphQLError
	if errors.As(err, &refused) && gqlws.NotAuthorized(refused.Message) {
		return fmt.Errorf("%w: %s", collab.ErrRefused, refused.Message)
	}
	return err
}

// docEventsQuery subscribes to exactly one ephemeral channel. The channel
// is JSON-quoted into the query text (paths carry slashes and may carry
// quotes); actorUserID vouches authorship on receipt.
func docEventsQuery(channel string) string {
	return `subscription { events(types: [` + strconv.Quote(channel) + `]) { eventType resourceType groupID payload actorUserID occurredAt } }`
}

// Watch implements collab.Relay.
func (r *Relay) Watch(ctx context.Context, channel string, onEvent func(collab.Event), onConnect func(), onDisconnect func()) error {
	err := gqlws.WatchChannel(ctx, gqlws.Endpoint(r.Endpoint), r.APIKey,
		docEventsQuery(channel),
		func(raw json.RawMessage) {
			if ev, ok := decodeEvent(raw, channel, r.GroupID); ok {
				onEvent(ev)
			}
		}, onConnect, onDisconnect)
	if msg, no := gqlws.Refusal(err); no {
		return fmt.Errorf("%w: %s", collab.ErrRefused, msg)
	}
	return err
}

// decodeEvent extracts our channel event from a subscription "next"
// payload (`{"data":{"events":{eventType, resourceType, payload,
// actorUserID, ...}}}`). It accepts the global `events` field and drops
// anything addressed elsewhere: a shared socket must never leak another
// channel's traffic into this session. Nor another group's: with
// a group, only an event published for it is taken.
func decodeEvent(raw json.RawMessage, channel, groupID string) (collab.Event, bool) {
	var frame struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Data == nil {
		return collab.Event{}, false
	}
	next, ok := frame.Data["events"]
	if !ok {
		return collab.Event{}, false
	}
	var ev struct {
		EventType   string          `json:"eventType"`
		Resource    string          `json:"resourceType"`
		GroupID     string          `json:"groupID"`
		Payload     json.RawMessage `json:"payload"`
		ActorUserID string          `json:"actorUserID"`
	}
	if err := json.Unmarshal(next, &ev); err != nil {
		return collab.Event{}, false
	}
	// The publish type is both eventType and resourceType on the wire;
	// require both to match so a misrouted frame can't inject.
	if ev.EventType != channel || ev.Resource != channel || groupID != "" && ev.GroupID != groupID || len(ev.Payload) == 0 {
		return collab.Event{}, false
	}
	return collab.Event{Channel: channel, Payload: ev.Payload, Actor: ev.ActorUserID}, true
}
