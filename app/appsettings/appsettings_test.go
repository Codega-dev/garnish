package appsettings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDataToken(t *testing.T) {
	// The per-user API key is the only credential sent to omni: no operator fallback.
	if got := (Settings{APIKey: "user-key"}).DataToken(); got != "user-key" {
		t.Errorf("DataToken with APIKey = %q, want user-key", got)
	}
	if got := (Settings{}).DataToken(); got != "" {
		t.Errorf("DataToken with nothing set = %q, want empty", got)
	}
}

func TestHasDataToken(t *testing.T) {
	if !(Settings{APIKey: "user-key"}).HasDataToken() {
		t.Error("HasDataToken with APIKey must be true")
	}
	if (Settings{}).HasDataToken() {
		t.Error("HasDataToken with nothing set must be false")
	}
}

// TestLegacyOperatorTokenDropped: a settings file left behind by an older
// build (with a superAdminToken line) loads without error, and the next
// Save writes the file without the retired key.
func TestLegacyOperatorTokenDropped(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	body := `{"serverURL":"https://example.com/query","superAdminToken":"old-secret","apiKey":"user-key"}`
	cfgDir := filepath.Join(dir, "garnish")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if got.APIKey != "user-key" {
		t.Errorf("Load APIKey = %q, want user-key", got.APIKey)
	}
	if got.ServerURL != "https://example.com/query" {
		t.Errorf("Load ServerURL = %q, want the stored server", got.ServerURL)
	}
	if err := Save(got); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(cfgDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), "superAdminToken") {
		t.Errorf("saved settings still contain superAdminToken: %s", saved)
	}
}

// TestClaimletURLRoundTrip: a saved claimlet address survives Load.
func TestClaimletURLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if err := Save(Settings{ClaimletURL: "http://claimlet.example:9000"}); err != nil {
		t.Fatal(err)
	}
	if got := Load().ClaimletURL; got != "http://claimlet.example:9000" {
		t.Errorf("Load ClaimletURL = %q, want http://claimlet.example:9000", got)
	}
	if got := Defaults().ClaimletURL; got != "" {
		t.Errorf("Defaults ClaimletURL = %q, want empty", got)
	}
}

// TestGoogleFontsAPIKeyRoundTrip: a saved Google Fonts key survives Load,
// and a fresh install has none.
func TestGoogleFontsAPIKeyRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if err := Save(Settings{GoogleFontsAPIKey: "fonts-key"}); err != nil {
		t.Fatal(err)
	}
	if got := Load().GoogleFontsAPIKey; got != "fonts-key" {
		t.Errorf("Load GoogleFontsAPIKey = %q, want fonts-key", got)
	}
	if got := Defaults().GoogleFontsAPIKey; got != "" {
		t.Errorf("Defaults GoogleFontsAPIKey = %q, want empty", got)
	}
}

// TestCorpusDirRoundTrip: a saved corpus directory override survives Load.
func TestCorpusDirRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	if err := Save(Settings{CorpusDir: "/srv/corpus/train"}); err != nil {
		t.Fatal(err)
	}
	if got := Load().CorpusDir; got != "/srv/corpus/train" {
		t.Errorf("Load CorpusDir = %q, want /srv/corpus/train", got)
	}
	if got := Defaults().CorpusDir; got != "" {
		t.Errorf("Defaults CorpusDir = %q, want empty", got)
	}
}

func TestOrigin(t *testing.T) {
	cases := []struct {
		url, want string
	}{
		{"https://codega.io/query", "https://codega.io"},
		{"http://localhost:8080/query", "http://localhost:8080"},
		{"https://codega.io", "https://codega.io"},
		{"", ""},
	}
	for _, c := range cases {
		if got := (Settings{ServerURL: c.url}).Origin(); got != c.want {
			t.Errorf("Origin(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}
