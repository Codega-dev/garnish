package voice

import (
	"context"
	"encoding/json"
	"fmt"
)

// PluginCaller is the slice of the omni client the availability gate needs;
// *gql.Client satisfies it, tests substitute a fake.
type PluginCaller interface {
	PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error)
}

// Available reports whether speech-to-text can actually run right now: it
// asks the server's chat.models handler, which answers with the voice
// capability ("voice") and the message that explains the answer
// ("voice_message").
//
// This exists because "no dead controls" needs a real answer, not a config
// string. A voice affordance gated on a setting is still a dead control when
// the server behind it has no transcription configured — the user holds the
// hotkey, speaks, and gets an error. chat.models is the server's own account
// of what it can do, so asking it is the difference between showing an
// affordance and showing a working one.
//
// A failed call or a reply without a voice capability reports false with a
// message: if the server cannot be asked, transcription through it will not
// work either.
func Available(ctx context.Context, call PluginCaller) (ok bool, message string) {
	raw, err := call.PluginCall(ctx, "chat.models", map[string]any{})
	if err != nil {
		return false, fmt.Sprintf("voice availability unknown: %v", err)
	}
	var resp struct {
		Voice        *bool  `json:"voice"`
		VoiceMessage string `json:"voice_message"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return false, "voice availability unknown: the server did not answer chat.models with an object"
	}
	if resp.Voice == nil {
		return false, "voice availability unknown: the server does not report a voice capability"
	}
	if !*resp.Voice {
		if resp.VoiceMessage != "" {
			return false, resp.VoiceMessage
		}
		return false, "voice is turned off on the server"
	}
	return true, resp.VoiceMessage
}
