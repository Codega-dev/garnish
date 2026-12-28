package serverproject

import (
	"context"
	"encoding/json"
	"time"

	"example.com/garnish/app/server/gqlws"
)

// mainChanged is the event of omni's git plugin after its main version moved. Drafts
// have none; the engine asks for those.
const mainChanged = `subscription { events(types: ["git.changed"]) { eventType payload } }`

// WatchMain calls changed when the main version moved on the server at endpoint, and
// after each time the connection was lost, until ctx ends or the server refuses because
// the person has no grant for it. It blocks. It is for Config.Watch.
func WatchMain(ctx context.Context, endpoint, token string, changed func()) {
	for ctx.Err() == nil {
		again := false
		err := gqlws.WatchChannel(ctx, gqlws.Endpoint(endpoint), token, mainChanged,
			func(json.RawMessage) { changed() },
			func() {
				if again {
					changed()
				}
				again = true
			}, nil)
		if msg, no := gqlws.Refusal(err); no && gqlws.NotAuthorized(msg) || err == nil {
			return
		}
		select { // a refusal for another reason may pass
		case <-ctx.Done():
		case <-time.After(time.Minute):
		}
	}
}
