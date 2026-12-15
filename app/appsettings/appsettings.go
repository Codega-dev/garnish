// Package appsettings is garnish's app-global settings store: the data
// server URL and admin token the running designer talks to, and the codegen
// schema file the UML page writes. It persists as one small JSON file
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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Settings is the app-global configuration garnish persists between runs.
// Removed model-routing keys (mcpCommand, mcpArgs, llmEndpoint, llmModel,
// llmApiKey) are still read harmlessly: unknown JSON keys are ignored by
// encoding/json, so an existing settings file needs no migration — the
// extra keys simply decode to nothing. Every model call is server-side.
type Settings struct {
	ServerURL  string `json:"serverURL"`  // GraphQL data server, e.g. https://codega.io/query
	SchemaPath string `json:"schemaPath"` // codegen schema.dsl the UML page overwrites
	APIKey     string `json:"apiKey"`     // per-user bearer minted by Google SSO; the only credential garnish holds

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
}

// DataToken is the bearer for all omni calls (/query, /subscriptions,
// every gqlsource binding, and the operator routes for schema apply and
// plugin approval): the per-user APIKey minted by SSO, or "" when the
// user has not signed in. The per-user key is the only credential garnish
// holds; there is no operator token. A "" token means the caller must not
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
// and never reads a file.
func Load() Settings {
	return loadFrom(browserStore(), pageOrigin())
}

// Save writes s to the settings file, creating the parent directory. In
// the browser build it writes the credentials and preferences to
// localStorage instead, returns nil and never touches the file system.
func Save(s Settings) error {
	return saveTo(browserStore(), s)
}

// underTempDir reports whether dir lies inside the OS temp directory, or
// inside $GOTMPDIR: since Go 1.26 t.TempDir() roots there when it is set, so
// a test-redirected config dir lives under it rather than os.TempDir().
func underTempDir(dir string) bool {
	d, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	for _, root := range []string{os.TempDir(), os.Getenv("GOTMPDIR")} {
		if root == "" {
			continue
		}
		tmp, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(tmp, d)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// testDir is this test process's own, new settings directory. It is never
// named by the process id: ids are reused (they restart at a reboot and in
// every PID namespace) and the directory outlives the process, so a test then
// loaded the API key another package's test had saved days before.
var testDir = sync.OnceValue(func() string {
	dir, err := os.MkdirTemp("", "garnish-test-")
	if err != nil {
		panic(err)
	}
	return dir
})

// startConfigDir is the config dir the process started with. A gate may run
// with HOME itself under the temp dir; that is no redirection by a test, and
// honouring it shared one settings file between every package's tests.
var startConfigDir, _ = os.UserConfigDir()

// Path is the settings file location: <user-config-dir>/garnish/settings.json.
// A platform with no resolvable config dir falls back to the working dir.
//
// Under `go test` the path is a per-process temp file instead. The Settings
// page saves on every toggle and auth saves on sign-in, so a test that drives
// either would otherwise overwrite the developer's real settings with
// defaults (it did: the WSL copy lost its server URL and keys on 2026-10-16).
func Path() string {
	dir, err := os.UserConfigDir()
	if testing.Testing() && (err != nil || dir == startConfigDir || !underTempDir(dir)) {
		// A test that redirected the config dir into a temp dir (t.Setenv of
		// APPDATA / XDG_CONFIG_HOME / HOME, as the fake-omni helper does)
		// keeps its seeded file; anything else gets a per-process temp file.
		return filepath.Join(testDir(), "settings.json")
	}
	if err != nil {
		return "garnish-settings.json"
	}
	return filepath.Join(dir, "garnish", "settings.json")
}
