package chatbackend

import (
	"context"
	"encoding/json"

	"example.com/garnish/app/server/gql"
)

// ModelsTiers reads only the tiers list of the chat.models handler:
// whether the plugin has a strong seat. An older plugin with no tiers
// field reads as none.
func ModelsTiers(ctx context.Context, client *gql.Client) ([]string, error) {
	raw, err := client.PluginCall(ctx, "chat.models", map[string]any{})
	if err != nil {
		return nil, err
	}
	var reply struct {
		Tiers []string `json:"tiers"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, err
	}
	return reply.Tiers, nil
}

// HasTier reports whether tiers includes name, e.g. "strong".
func HasTier(tiers []string, name string) bool {
	for _, t := range tiers {
		if t == name {
			return true
		}
	}
	return false
}
