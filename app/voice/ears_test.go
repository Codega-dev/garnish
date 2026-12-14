package voice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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

// TestTranscribe_PostsInlineAudioToThePlugin pins the path: a short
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
	if transcript.Text != "make the button red" {
		t.Errorf("transcript = %q", transcript.Text)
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

// TestTranscribeReturnsWords pins the pointer-mark contract: word timings
// travel with the text, so a spoken "here" can be matched against the
// pointer samples taken while it was said.
func TestTranscribeReturnsWords(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		json.NewEncoder(w).Encode(map[string]any{
			"text": "put a button here",
			"words": []map[string]any{
				{"text": "put", "start_ms": 0, "end_ms": 120},
				{"text": "a", "start_ms": 130, "end_ms": 180},
				{"text": "button", "start_ms": 200, "end_ms": 480},
				{"text": "here", "start_ms": 500, "end_ms": 700},
			},
		})
	})
	got, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600))
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if got.Text != "put a button here" {
		t.Errorf("text = %q", got.Text)
	}
	want := []Word{
		{Text: "put", StartMS: 0, EndMS: 120},
		{Text: "a", StartMS: 130, EndMS: 180},
		{Text: "button", StartMS: 200, EndMS: 480},
		{Text: "here", StartMS: 500, EndMS: 700},
	}
	if !reflect.DeepEqual(got.Words, want) {
		t.Errorf("words = %+v, want %+v", got.Words, want)
	}
}

// TestTranscribeAcceptsReplyWithoutWords pins that a server which does not
// report timings still yields a usable transcript — the words are simply
// absent, and the command then resolves pointers against the selection.
func TestTranscribeAcceptsReplyWithoutWords(t *testing.T) {
	srv, _ := fakeOmni(t, func(w http.ResponseWriter, _ map[string]any) {
		json.NewEncoder(w).Encode(map[string]any{"text": "make that bold"})
	})
	got, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600))
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if got.Text != "make that bold" {
		t.Errorf("text = %q", got.Text)
	}
	if len(got.Words) != 0 {
		t.Errorf("words = %+v, want none", got.Words)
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
		json.NewEncoder(w).Encode(map[string]any{"text": "  make that bold\n"})
	})
	got, err := newTestTranscriber(t, srv.URL).Transcribe(context.Background(), goodWAV(1600))
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if got.Text != "make that bold" {
		t.Errorf("transcript = %q, want trimmed", got.Text)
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
	if !strings.Contains(err.Error(), "transcription plugin") {
		t.Errorf("error %q does not explain that speech-to-text is unavailable", err)
	}
}

func TestNewTranscriber_RejectsAMalformedEndpoint(t *testing.T) {
	if _, err := NewTranscriber("localhost:8080", "k"); err == nil {
		t.Fatal("NewTranscriber accepted an endpoint with no scheme")
	}
}

// fakeCaller records the handler and body it was called with and answers
// from canned JSON, mirroring what *gql.Client does over the wire.
type fakeCaller struct {
	handler string
	body    any
	reply   string
	err     error
}

func (f *fakeCaller) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	f.handler = handler
	f.body = body
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(f.reply), nil
}

// TestAvailableReadsVoiceFromChatModels pins the gate the voice hotkey hangs
// off: the server's chat.models reply says whether voice works, and the
// message explains the answer. Every other state means the affordance would
// be a dead control.
func TestAvailableReadsVoiceFromChatModels(t *testing.T) {
	for _, tc := range []struct {
		name        string
		call        fakeCaller
		wantOK      bool
		wantMessage string
	}{
		{
			name:        "voice on carries its message",
			call:        fakeCaller{reply: `{"voice":true,"voice_message":"voice is ready"}`},
			wantOK:      true,
			wantMessage: "voice is ready",
		},
		{
			name:        "voice off explains itself",
			call:        fakeCaller{reply: `{"voice":false,"voice_message":"no transcription is configured"}`},
			wantOK:      false,
			wantMessage: "no transcription is configured",
		},
		{
			name:        "voice off without a message still explains",
			call:        fakeCaller{reply: `{"voice":false}`},
			wantOK:      false,
			wantMessage: "voice is turned off on the server",
		},
		{
			name:   "reply without a voice capability",
			call:   fakeCaller{reply: `{"models":[{"executor":"agentloop"}]}`},
			wantOK: false,
		},
		{
			name:   "server unreachable",
			call:   fakeCaller{err: context.DeadlineExceeded},
			wantOK: false,
		},
		{
			name:   "malformed reply",
			call:   fakeCaller{reply: `not json`},
			wantOK: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ok, message := Available(context.Background(), &tc.call)
			if ok != tc.wantOK {
				t.Errorf("Available ok = %v, want %v", ok, tc.wantOK)
			}
			if message == "" {
				t.Error("Available returned no message; a false gate must say why")
			}
			if tc.wantMessage != "" && message != tc.wantMessage {
				t.Errorf("message = %q, want %q", message, tc.wantMessage)
			}
			if tc.call.handler != "chat.models" {
				t.Errorf("handler = %q, want chat.models", tc.call.handler)
			}
		})
	}
}
