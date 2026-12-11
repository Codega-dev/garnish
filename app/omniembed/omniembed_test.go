package omniembed

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// This client sits behind a search box and talks to a server that may be any
// version, misconfigured, or down. Everything here is a response the plugin
// could plausibly return; the question each time is whether a caller ends up
// ranking against something meaningless.

func serving(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/plugin/search.embed" {
			t.Errorf("posted to %q, want /plugin/search.embed", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method %q, want POST", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "")
}

func TestEmbedHappyPath(t *testing.T) {
	c := serving(t, 200, `{"model":"jina-embeddings-v2-base-code","dims":3,"vectors":[[1,0,0],[0,1,0]]}`)
	got, err := c.Embed([]string{"a", "b"})
	if err != nil {
		t.Fatalf("Embed: %v", err)
	}
	if len(got) != 2 || len(got[0]) != 3 {
		t.Fatalf("got %v", got)
	}
	if c.Model() != "jina-embeddings-v2-base-code" {
		t.Errorf("Model() = %q", c.Model())
	}
}

// The model stamp is what decides whether a precomputed corpus is comparable.
// Reporting one from a failed call would let a caller rank against vectors it
// never received.
func TestModelIsEmptyUntilASuccessfulEmbed(t *testing.T) {
	c := serving(t, 500, `{"error":"embedder down"}`)
	if c.Model() != "" {
		t.Errorf("Model() = %q before any call", c.Model())
	}
	if _, err := c.Embed([]string{"a"}); err == nil {
		t.Fatal("a 500 was not reported")
	}
	if c.Model() != "" {
		t.Errorf("Model() = %q after a failed call", c.Model())
	}
}

// Responses that are the right shape but carry nothing usable are the dangerous
// ones: every cosine against an empty vector is zero, so the caller silently
// concludes the query matched nothing.
func TestMalformedResponsesAreRejected(t *testing.T) {
	cases := map[string]string{
		"wrong count":        `{"model":"m","dims":3,"vectors":[[1,0,0]]}`,
		"no vectors":         `{"model":"m","dims":3}`,
		"empty vector":       `{"model":"m","dims":3,"vectors":[[],[]]}`,
		"dims disagree":      `{"model":"m","dims":768,"vectors":[[1,0,0],[0,1,0]]}`,
		"not json":           `<html>502 Bad Gateway</html>`,
		"vectors are null":   `{"model":"m","dims":3,"vectors":null}`,
		"vectors are string": `{"model":"m","dims":3,"vectors":"nope"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c := serving(t, 200, body)
			got, err := c.Embed([]string{"a", "b"})
			if err == nil {
				t.Fatalf("accepted a malformed response: %v", got)
			}
			if c.Model() != "" {
				t.Errorf("a malformed response still stamped model %q", c.Model())
			}
		})
	}
}

// A non-2xx must carry the server's own explanation: "HTTP 500" alone sends
// someone to the wrong place, since the plugin router wraps the real failure.
func TestErrorCarriesTheServersExplanation(t *testing.T) {
	c := serving(t, 503, `{"error":"search plugin is not registered"}`)
	_, err := c.Embed([]string{"a"})
	if err == nil {
		t.Fatal("no error")
	}
	if !strings.Contains(err.Error(), "not registered") {
		t.Errorf("error loses the server's detail: %v", err)
	}
}

// An unconfigured client must refuse rather than dial an empty address.
func TestUnconfiguredClientRefuses(t *testing.T) {
	c := &Client{}
	if _, err := c.Embed([]string{"a"}); err == nil {
		t.Error("a client with no BaseURL tried to embed")
	}
}

// Embedding nothing is a no-op, not a round trip.
func TestEmbedNothingDoesNotCallTheServer(t *testing.T) {
	var called bool
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	defer srv.Close()
	c := New(srv.URL, "")
	got, err := c.Embed(nil)
	if err != nil || got != nil {
		t.Errorf("Embed(nil) = %v, %v", got, err)
	}
	if called {
		t.Error("Embed(nil) still called the server")
	}
}

// The app settings carry a URL with /query on it. Every spelling has to end up
// at the same endpoint.
func TestBaseURLNormalisation(t *testing.T) {
	cases := map[string]string{
		"http://x:8080/query":  "http://x:8080",
		"http://x:8080/query/": "http://x:8080",
		"http://x:8080/":       "http://x:8080",
		"http://x:8080":        "http://x:8080",
	}
	for in, want := range cases {
		if got := New(in, "").BaseURL; got != want {
			t.Errorf("New(%q).BaseURL = %q, want %q", in, got, want)
		}
	}
}

// The token is what authorises the call; dropping it turns every search into a
// 401 that looks like the feature is broken.
func TestTokenIsSentWhenPresent(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"model":"m","dims":1,"vectors":[[1]]}`))
	}))
	defer srv.Close()

	if _, err := New(srv.URL, "secret").Embed([]string{"a"}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer secret" {
		t.Errorf("Authorization = %q", auth)
	}

	auth = ""
	if _, err := New(srv.URL, "").Embed([]string{"a"}); err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		t.Errorf("an empty token still sent %q", auth)
	}
}

// An unreachable server must return an error rather than blocking: this is
// behind a text box, and the picker falls back to lexical search on failure.
func TestUnreachableServerFailsRatherThanHanging(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing is listening now

	c := New(url, "")
	if _, err := c.Embed([]string{"a"}); err == nil {
		t.Error("a closed server did not produce an error")
	}
}
