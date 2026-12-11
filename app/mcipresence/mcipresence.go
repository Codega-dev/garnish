package mcipresence

import (
	"context"
	"encoding/json"
	"time"
)

// Executor is the narrow GraphQL surface presence needs; *gql.Client
// satisfies it, tests substitute a fake.
type Executor interface {
	Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error)
}

// heartbeatFreshWindow is how recent a heartbeat must be to count as live,
// mirroring the plugins page's pluginLive over the same rows.
const heartbeatFreshWindow = 90 * time.Second

// Available reports whether mci can act on tickets right now.
//
// This exists so ticket chats need no model configuration: endpoint and
// token already fall back to app settings on Connect, and whether mci is
// behind the server is read off Plugins - the server's own
// observation of what is attached - instead of a setting that drifts.
//
// Liveness is the socket flag or a fresh heartbeat: the flag observably
// lags a live exclusive registrant (heartbeats fresh, handlers routing),
// so the flag alone reads offline on a working plugin. Timestamps parse
// across the wire forms the server emits.
//
// A failed query reports false: if the server cannot be asked, work
// through mci will not happen either.
func Available(ctx context.Context, exec Executor) bool {
	raw, err := exec.Execute(ctx,
		`query{ plugins(filter:{name:{_eq:"mci"}}, limit:1){ connected status lastSeenAt } }`, nil)
	if err != nil {
		return false
	}
	var resp struct {
		PluginRegistrations []struct {
			Connected  bool   `json:"connected"`
			Status     string `json:"status"`
			LastSeenAt string `json:"lastSeenAt"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || len(resp.PluginRegistrations) == 0 {
		return false
	}
	reg := resp.PluginRegistrations[0]
	ready := reg.Status == "" || reg.Status == "ready"
	if reg.Connected && ready {
		return true
	}
	if !ready {
		return false
	}
	return heartbeatFresh(reg.LastSeenAt, time.Now())
}

// heartbeatFresh reports whether the last heartbeat is inside the live
// window. An empty status is the wire form of "ready"; anything else
// (needs-configuration, needs-schema) means the plugin is attached but
// cannot do the job.
func heartbeatFresh(lastSeenAt string, now time.Time) bool {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", time.DateTime} {
		if t, err := time.Parse(layout, lastSeenAt); err == nil {
			return now.Sub(t) <= heartbeatFreshWindow
		}
	}
	return false
}
