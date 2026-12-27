// Package appsettings is garnish's app-global settings store: the data
// server URL the running designer talks to and the per-user SSO key, the
// only credential it sends to omni; the optional Google Fonts API key that
// sits beside it; and the codegen schema file the UML page writes. It persists as one small JSON file
// under the user's config directory, separate from per-project files.
//
// **invariant:** load never fails — a missing, unreadable, or partial
// file yields Defaults() for the affected fields, so callers always get a
// usable Settings.
//
// **invariant:** in the browser build ServerURL is always the page's own
// origin plus /query, and neither Load nor Save touches a file.
package appsettings

import (
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ricochet2200/glimmer/core"

	"example.com/garnish/app/userconfig"
)

// Settings is the app-global configuration garnish persists between runs.
// Removed model-routing keys (mcpCommand, mcpArgs, llmEndpoint, llmModel,
// llmApiKey) are still read harmlessly: unknown JSON keys are ignored by
// encoding/json, so an existing settings file needs no migration — the
// extra keys simply decode to nothing. Every model call is server-side.
type Settings struct {
	ServerURL  string `json:"serverURL"`  // GraphQL data server, e.g. https://codega.io/query
	SchemaPath string `json:"schemaPath"` // codegen schema.dsl the UML page overwrites
	APIKey     string `json:"apiKey"`     // per-user bearer minted by Google SSO; the only credential garnish sends to omni

	// GoogleFontsAPIKey is the optional Google Fonts API key, kept in
	// settings.json beside APIKey. When it is set, the desktop designer
	// upgrades the bundled fonts to the full Google Fonts catalog at
	// startup. It is native-only: the browser build does not persist it.
	GoogleFontsAPIKey string `json:"googleFontsAPIKey,omitempty"`

	// ExpertAskFirst spends no request until the user asks: the first
	// clarify turn offers suggestions instead of fetching them. False
	// (the default) fetches on the first turn. A client spend-guard for
	// the clarify dialog — nomination itself always routes server-side
	// (mci.nominate), never a desktop model call.
	ExpertAskFirst bool `json:"expertAskFirst,omitempty"`

	// SearchHideSources drops the sources list from a "/search" answer,
	// leaving only the summary. Phrased as "hide" rather than "show"
	// because a bool's zero value is what an absent key decodes to: the
	// default has to be the false one, and showing sources is the default.
	SearchHideSources bool `json:"searchHideSources,omitempty"`

	// ViewDirs maps plugin names to their view folders: each folder
	// holds cards/ and pages/ subfolders with one <kind>.glimmer.go
	// file per ticket kind the plugin renders. A plugin with no entry
	// renders nothing served — every kind resolves to the compiled
	// views and base.
	ViewDirs map[string]string `json:"viewDirs,omitempty"`

	// ClaimletURL is claimlet's base URL; empty means
	// http://127.0.0.1:8420.
	ClaimletURL string `json:"claimletURL,omitempty"`

	// CorpusDir is the training corpus directory override; empty means the
	// sibling mci checkout's train directory, searched upward from the
	// working directory.
	CorpusDir string `json:"corpusDir,omitempty"`
}

// DataToken is the bearer for all omni calls (/query, /subscriptions,
// every gqlsource binding, and the operator routes for schema apply and
// plugin approval): the per-user APIKey minted by SSO, or "" when the
// user has not signed in. The per-user key is the only credential garnish
// sends to omni; there is no operator token (the optional Google Fonts key
// sits beside it in settings.json and never goes to omni). A "" token means the caller must not
// issue an authenticated request: live sources 401 into an empty page
// (and authstate.Fail is a no-op with no key), and one-shot callers
// surface the auth error instead of sending anything unauthenticated.
func (s Settings) DataToken() string {
	return s.APIKey
}

// HasDataToken reports whether a per-user data token is stored. Pages use
// it to decide between the data-bearing panels and the sign-in affordance.
func (s Settings) HasDataToken() bool {
	return s.APIKey != ""
}

// Origin returns the omni server origin (scheme://host[:port]) derived from
// ServerURL by stripping the GraphQL path — the base the SSO /auth routes hang
// off. Falls back to ServerURL unchanged if it can't be parsed.
func (s Settings) Origin() string {
	u, err := url.Parse(s.ServerURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimSuffix(s.ServerURL, "/query")
	}
	return u.Scheme + "://" + u.Host
}

// Defaults returns the settings a fresh install starts from — pointed at
// the production omni server. Override ServerURL with http://localhost:8080/query
// when developing locally against a dev server.
//
// Under `go test` the default server is a closed loopback port instead, for
// the same reason Path is a temp file there: a test that did not seed a
// server must not reach production. Each call to codega.io from a sandbox
// took seconds to fail (or, when DNS answered, sent requests to production),
// and the Designer-backed tests that bind data put garnish's pages package
// past go test's timeout in every plan gate (2026-11-07..10).
func Defaults() Settings {
	server := "https://codega.io/query"
	if testing.Testing() {
		server = testServerURL
	}
	return Settings{
		ServerURL:  server,
		SchemaPath: "",
	}
}

// testServerURL is the default server under `go test`. The URL parses, but
// the dialer rejects port 65536 ("invalid port") before sending a packet, so
// every request fails at once on every platform. A closed loopback port is
// not enough: under WSL's mirrored networking 127.0.0.1 is the Windows
// loopback, where a SYN to a closed port is dropped and the dial waits out
// the caller's deadline.
const testServerURL = "http://127.0.0.1:65536/query"

// Load reads the settings file, falling back to Defaults for a missing
// file or any field left blank. In the browser build it reads the page
// origin, the credentials and the preferences from localStorage instead
// and never reads a file. After PinKey the API key is the pinned one.
func Load() Settings {
	s := stored()
	if key := pinned.Load(); key != nil {
		s.APIKey = *key
	}
	return s
}

func stored() Settings { return loadFrom(browserStore(), pageOrigin()) }

// pinned is the API key that a loaded web page has, nil while Load follows the stored one.
var pinned atomic.Pointer[string]

// PinKey has Load answer key as the API key from here on, whatever is stored: a loaded web
// page acts with one key as long as it is there, and is loaded again for another one
// (KeyReplaced). The desktop build does not call it. unpin is for tests.
func PinKey(key string) (unpin func()) {
	pinned.Store(&key)
	return func() { pinned.Store(nil) }
}

// KeyReplaced reports whether another API key than the pinned one is stored, or none any
// more: by this page or by another tab of the browser.
func KeyReplaced() bool {
	key := pinned.Load()
	return key != nil && stored().APIKey != *key
}

// keyChanged publishes when Save stores a different API key from the one
// previously saved, so pages can retry a load that waited for a key.
var keyChanged core.Publisher[struct{}]

// SubscribeKeyChanged registers fn to run when Save stores an API key
// different from the one previously saved. fn runs on the goroutine that
// called Save. The returned cancel func stops delivery.
func SubscribeKeyChanged(fn func()) func() {
	return keyChanged.Subscribe(func(struct{}) { fn() })
}

// Save writes s to the settings file, creating the parent directory. In
// the browser build it writes the credentials and preferences to
// localStorage instead and never touches the file system. With a pinned API key it stores
// that key only when s has another one: who saves something else says nothing about the
// sign-in, and who ends the page's own one does not end that of another tab.
func Save(s Settings) error {
	prev := stored().APIKey
	if key := pinned.Load(); key != nil && (s.APIKey == *key || s.APIKey == "" && prev != *key) {
		s.APIKey = prev
	}
	if err := saveTo(browserStore(), s); err != nil {
		return err
	}
	if s.APIKey != prev {
		keyChanged.Publish(struct{}{})
	}
	return nil
}

// Path is the settings file location: <user-config-dir>/garnish/settings.json.
// A platform with no resolvable config dir falls back to the working dir.
// Under `go test` it is a temp file unless the test redirected the config dir
// (see userconfig.Path).
func Path() string {
	return userconfig.Path("settings.json", "garnish-settings.json")
}
