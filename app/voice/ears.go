package voice

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// handlerName is the omni plugin handler transcription goes through. There is
// no speech-to-text address to configure: the transcription plugin is reached
// the same way every other cross-process capability is, through the omni
// server the app is already talking to, with the key it already holds.
const handlerName = "transcribe"

// Word is one recognized word of a recording, with its timing in
// milliseconds from the recording's start. Pointer marks in a spoken command
// are resolved against these timings.
type Word struct {
	Text    string
	StartMS int
	EndMS   int
}

// Transcript is what one recording produced: its text and, when the server
// reports them, the timing of each word. A server reply without word
// timings is accepted with Words empty.
type Transcript struct {
	Text  string
	Words []Word
}

// ErrNoSpeech is Transcribe's answer to a recording in which the server heard no
// words.
var ErrNoSpeech = errors.New("voice: nothing was transcribed from that recording")

// transcribeTimeout bounds one call. Parakeet runs several times faster than
// real time on a CPU, so this is generous for anything a person holds a
// button through; it exists to fail a wedged call, not to pace a normal one.
const transcribeTimeout = 2 * time.Minute

// Transcriber calls the server's transcription plugin.
//
// **invariant:** base is an origin (scheme://host) with no path, so the plugin
// route is appended to the server root rather than to /query.
type Transcriber struct {
	base   string
	apiKey string
	http   *http.Client
}

// NewTranscriber builds a client from the omni endpoint and key the app
// already uses for GraphQL; the plugin route hangs off the server root, so the
// /query path is trimmed.
func NewTranscriber(omniEndpoint, apiKey string) (*Transcriber, error) {
	u, err := url.Parse(strings.TrimSpace(omniEndpoint))
	if err != nil {
		return nil, fmt.Errorf("voice: parse endpoint: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("voice: endpoint %q needs a scheme and host", omniEndpoint)
	}
	return &Transcriber{
		base:   u.Scheme + "://" + u.Host,
		apiKey: apiKey,
		http:   &http.Client{Timeout: transcribeTimeout},
	}, nil
}

// Transcribe sends a recording inline and returns its transcript with word
// timings.
//
// Inline is right for every caller here: a hotkey command was never uploaded
// and has no reason to be, and at 32 kB per second a few seconds of speech is
// a small request.
//
// The WAV must be the transport format; this fails early rather than letting
// the plugin reject it after a round trip.
func (t *Transcriber) Transcribe(ctx context.Context, wav []byte) (Transcript, error) {
	if err := ValidateWAV(wav); err != nil {
		return Transcript{}, err
	}
	body, err := json.Marshal(map[string]any{"wav": base64.StdEncoding.EncodeToString(wav)})
	if err != nil {
		return Transcript{}, fmt.Errorf("voice: encode transcription request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/plugin/"+handlerName, bytes.NewReader(body))
	if err != nil {
		return Transcript{}, fmt.Errorf("voice: build transcription request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.apiKey)

	resp, err := t.http.Do(req)
	if err != nil {
		return Transcript{}, fmt.Errorf("voice: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return Transcript{}, fmt.Errorf("voice: read transcription response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return Transcript{}, fmt.Errorf("voice: %s", proxyError(resp.StatusCode, raw))
	}

	var parsed struct {
		Text  string `json:"text"`
		Words []struct {
			Text    string `json:"text"`
			StartMS int    `json:"start_ms"`
			EndMS   int    `json:"end_ms"`
		} `json:"words"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Transcript{}, fmt.Errorf("voice: decode transcription response: %w", err)
	}
	transcript := strings.TrimSpace(parsed.Text)
	if transcript == "" {
		return Transcript{}, ErrNoSpeech
	}
	out := Transcript{Text: transcript}
	for _, w := range parsed.Words {
		out.Words = append(out.Words, Word{Text: w.Text, StartMS: w.StartMS, EndMS: w.EndMS})
	}
	return out, nil
}

// proxyError renders a failed call. The server answers a downstream plugin's
// own error as 502 with a message; surfacing that rather than the status line
// is the difference between a banner a user can act on and "server 502".
func proxyError(status int, payload []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(payload, &e) == nil && e.Message != "" {
		return e.Message
	}
	if status == http.StatusNotFound {
		return "speech-to-text is unavailable (the transcription plugin is not registered with the server)"
	}
	return fmt.Sprintf("transcription failed: server %d: %s", status, strings.TrimSpace(string(payload)))
}
