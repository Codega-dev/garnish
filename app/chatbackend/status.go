package chatbackend

import (
	"context"
	"encoding/json"
	"fmt"
)

// Executor is the narrow GraphQL surface the status probe needs;
// *gql.Client satisfies it, tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// PluginStatus is the server's own observation of the chat plugin: the
// registration row's columns. Registered is false when no row exists.
type PluginStatus struct {
	Registered    bool
	Connected     bool
	Status        string
	StatusMessage string
}

// Ready reports whether the plugin's status says it can answer. An empty
// status is the wire form of "ready".
func (s PluginStatus) Ready() bool { return s.Status == "" || s.Status == "ready" }

// FetchPluginStatus reads the chat plugin's registration row off plugins,
// the same row the mci and ears presence checks read.
//
// This exists so the Chat tab's gate line names what the server itself
// observes (not installed, needs-schema, not connected) instead of
// guessing one cause for every models failure. An empty Status is the
// wire form of "ready". An empty list is Registered=false with a nil
// error; a transport or decode failure is returned.
func FetchPluginStatus(ctx context.Context, exec Executor) (PluginStatus, error) {
	raw, err := exec.Execute(ctx,
		`query{ plugins(filter:{name:{_eq:"chat"}}, limit:1){ connected status statusMessage } }`, nil)
	if err != nil {
		return PluginStatus{}, err
	}
	var resp struct {
		Plugins []struct {
			Connected     bool   `json:"connected"`
			Status        string `json:"status"`
			StatusMessage string `json:"statusMessage"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return PluginStatus{}, fmt.Errorf("chatbackend: decode plugin status: %w", err)
	}
	if len(resp.Plugins) == 0 {
		return PluginStatus{}, nil
	}
	row := resp.Plugins[0]
	return PluginStatus{Registered: true, Connected: row.Connected, Status: row.Status, StatusMessage: row.StatusMessage}, nil
}
