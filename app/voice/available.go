package voice

import (
	"context"
	"encoding/json"
)

// Available reports whether speech-to-text can actually run right now: the
// ears plugin is registered with the server, its socket is open, and it did
// not register saying it cannot work.
//
// This exists because "no dead controls" needs a real answer, not a config
// string. A mic button gated on a setting is still a dead control when the
// plugin behind it is stopped or has no model files — the user presses it,
// talks, and gets an error. Plugins is the server's own
// observation of what is attached, so asking it is the difference between
// showing an affordance and showing a working one.
//
// A failed query reports false: if the server cannot be asked, transcription
// through it will not work either.
func Available(ctx context.Context, exec Executor) bool {
	raw, err := exec.Execute(ctx,
		`query{ plugins(filter:{name:{_eq:"ears"}}, limit:1){ connected status } }`, nil)
	if err != nil {
		return false
	}
	var resp struct {
		PluginRegistrations []struct {
			Connected bool   `json:"connected"`
			Status    string `json:"status"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || len(resp.PluginRegistrations) == 0 {
		return false
	}
	reg := resp.PluginRegistrations[0]
	// An empty status is the wire form of "ready"; anything else
	// (needs-configuration, needs-schema) means the plugin is attached but
	// cannot do the job.
	return reg.Connected && (reg.Status == "" || reg.Status == "ready")
}
