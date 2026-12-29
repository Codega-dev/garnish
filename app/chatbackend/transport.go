package chatbackend

import (
	"context"
	"encoding/json"
	"strings"

	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlws"
	"example.com/omni/omnichat"
)

// Transport adapts a *gql.Client to omnichat.Transport: GraphQL
// documents run through Execute (its raw "data" payload is unmarshalled
// into into), plugin handlers through PluginCall, and uploads through
// the files folder "chat". It carries the person's credential, so
// every effect runs as the signed-in human.
type Transport struct {
	client *gql.Client
}

// NewTransport builds a Transport over client.
func NewTransport(client *gql.Client) *Transport { return &Transport{client: client} }

var _ omnichat.Transport = (*Transport)(nil)
var _ omnichat.Subscriber = (*Transport)(nil)

// Subscribe implements omnichat.Subscriber: it runs the GraphQL
// subscription over the endpoint's WebSocket and delivers each "next"
// payload to onEvent until ctx ends. The watch query text omnichat sends
// carries no variables; vars is accepted for the interface and ignored.
func (t *Transport) Subscribe(ctx context.Context, query string, _ map[string]any, onEvent func(json.RawMessage)) error {
	done := make(chan struct{})
	go func() {
		gqlws.WatchPayload(ctx, gqlws.Endpoint(t.client.Endpoint), t.client.APIKey, query, func(raw json.RawMessage) {
			select {
			case <-done:
			default:
				onEvent(raw)
			}
		}, nil, nil)
		close(done)
	}()
	<-ctx.Done()
	return ctx.Err()
}

// Query implements omnichat.Transport.
func (t *Transport) Query(ctx context.Context, query string, vars map[string]any, into any) error {
	raw, err := t.client.Execute(ctx, query, vars)
	if err != nil {
		return err
	}
	if into == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, into)
}

// PluginCall implements omnichat.Transport.
func (t *Transport) PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error) {
	return t.client.PluginCall(ctx, handler, body)
}

// Upload implements omnichat.Transport: the file goes to the files
// folder "chat" and the Files row id comes back.
func (t *Transport) Upload(ctx context.Context, name, mime string, data []byte) (string, error) {
	return omnifs.NewUploadsFS(t.client).UploadBytes(ctx, "chat", name, mime, data)
}

// Config builds the omnichat.Config for endpoint and token: the
// origin without its /query suffix, the bearer, and a Transport over
// a fresh client for the same endpoint.
func Config(endpoint, token string) omnichat.Config {
	return omnichat.Config{
		Origin:    strings.TrimSuffix(strings.TrimSpace(endpoint), "/query"),
		Bearer:    token,
		Transport: NewTransport(gql.New(endpoint, token)),
	}
}
