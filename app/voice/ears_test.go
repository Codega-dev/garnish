package voice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeOmni stands in for the omni server's plugin proxy.
func fakeOmni(t *testing.T, handle func(w http.ResponseWriter, body map[string]any)) (*httptest.Server, *string) {
	t.Helper()
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q, want the app's own key", got)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		handle(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &path
}

func newTestTranscriber(t *testing.T, endpoint string) *Transcriber {
	t.Helper()
	// The app's GraphQL endpoint, path and all — the client must reduce it to
	// an origin, since the plugin route hangs off the server root.
	tr, err := NewTranscriber(endpoint+"/query", "test-key")
	if err != nil {
		t.Fatalf("NewTranscriber: %v", err)
	}
	return tr
}

// goodWAV is a valid transport-format recording of the given frame count.
func goodWAV(frames int) []byte {
	return wavFile(SampleRate, BitsPerSample, Channels, make([]byte, frames*2))
}

// TestTranscribe_PostsInlineAudioToThePlugin pins the chat path: a short
// utterance that was never uploaded travels inline, to the plugin route.
func TestTranscribe_PostsInlineAudioToThePlugin(t *testing.T) {
	var got map[string]any
	srv, path := fakeOmni(t, func(w http.ResponseWriter, body map[string]any) {
		got = body
		json.NewEncoder(w).Encode(map[string]any{"text": "make the button red"})
	})

	wav := goodWAV(1600)
	transcript, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), wav)
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if transcript != "make the button red" {
		t.Errorf("transcript = %q", transcript)
	}
	if *path != "/plugin/transcribe" {
		t.Errorf("called %s, want /plugin/transcribe", *path)
	}
	encoded, _ := got["wav"].(string)
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("request wav is not base64: %v", err)
	}
	if len(decoded) != len(wav) {
		t.Errorf("request carried %d bytes, want the %d-byte recording", len(decoded), len(wav))
	}
}

// TestTranscribe_RejectsUnconvertedAudioBeforeSending is the point of doing
// the check client-side: conversion is this side's job, so a format mistake
// fails here rather than after a round trip.
func TestTranscribe_RejectsUnconvertedAudioBeforeSending(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		t.Error("unconverted audio was sent to the server")
	})
	unconverted := wavFile(48000, 32, 2, make([]byte, 960))
	_, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), unconverted)
	if err == nil {
		t.Fatal("Transcribe accepted 48 kHz stereo audio")
	}
	if !strings.Contains(err.Error(), "48000 Hz") && !strings.Contains(err.Error(), "mono") {
		t.Errorf("error %q does not name the format problem", err)
	}
}

func TestTranscribe_TrimsWhitespace(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		json.NewEncoder(w).Encode(map[string]any{"text": "  file a bug\n"})
	})
	got, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600))
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if got != "file a bug" {
		t.Errorf("transcript = %q, want trimmed", got)
	}
}

// TestTranscribe_EmptyTranscriptIsAnError keeps a silent recording from
// submitting an empty message to the agent.
func TestTranscribe_EmptyTranscriptIsAnError(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		json.NewEncoder(w).Encode(map[string]any{"text": "   "})
	})
	if _, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600)); err == nil {
		t.Fatal("Transcribe accepted an empty transcript")
	}
}

// TestTranscribe_SurfacesPluginError pins that the plugin's own message
// reaches the user's error banner rather than a bare status code.
func TestTranscribe_SurfacesPluginError(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]any{"message": "transcribe: no audio to transcribe"})
	})
	_, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600))
	if err == nil {
		t.Fatal("Transcribe hid a plugin failure")
	}
	if !strings.Contains(err.Error(), "no audio to transcribe") {
		t.Errorf("error %q loses the plugin's explanation", err)
	}
}

func TestTranscribe_ExplainsAMissingPlugin(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600))
	if err == nil {
		t.Fatal("Transcribe accepted a 404")
	}
	if !strings.Contains(err.Error(), "ears plugin") {
		t.Errorf("error %q does not explain that speech-to-text is unavailable", err)
	}
}

func TestNewTranscriber_RejectsAMalformedEndpoint(t *testing.T) {
	if _, err := NewTranscriber("localhost:8080", "k"); err == nil {
		t.Fatal("NewTranscriber accepted an endpoint with no scheme")
	}
}

// fakeExecutor answers the availability query with a canned registration row.
type fakeAvailExec struct {
	body string
	err  error
}

func (f fakeAvailExec) Execute(context.Context, string, map[string]any) (json.RawMessage, error) {
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(f.body), nil
}

// TestAvailable pins the gate the mic button hangs off: only a connected,
// ready ears plugin counts. Every other state means the button would be a
// dead control.
func TestAvailable(t *testing.T) {
	for _, tc := range []struct {
		name string
		exec fakeAvailExec
		want bool
	}{
		{"connected and ready", fakeAvailExec{body: `{"plugins":[{"connected":true,"status":"ready"}]}`}, true},
		{"connected, empty status is ready on the wire", fakeAvailExec{body: `{"plugins":[{"connected":true,"status":""}]}`}, true},
		{"registered but disconnected", fakeAvailExec{body: `{"plugins":[{"connected":false,"status":"ready"}]}`}, false},
		{"connected but has no model", fakeAvailExec{body: `{"plugins":[{"connected":true,"status":"needs-configuration"}]}`}, false},
		{"never registered", fakeAvailExec{body: `{"plugins":[]}`}, false},
		{"server unreachable", fakeAvailExec{err: context.DeadlineExceeded}, false},
		{"malformed reply", fakeAvailExec{body: `not json`}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Available(context.Background(), tc.exec); got != tc.want {
				t.Errorf("Available = %v, want %v", got, tc.want)
			}
		})
	}
}
