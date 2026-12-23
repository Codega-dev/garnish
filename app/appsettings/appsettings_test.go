package appsettings

import (
	"os"
	"path/filepath"
	"runtime"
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

// TestSettingsFileIsPrivate: the settings file holds the API key, so the
// first save creates it 0600 inside a 0700 directory, a wider pre-existing
// file and directory are tightened on the next save, and the content
// round-trips.
func TestSettingsFileIsPrivate(t *testing.T) {
	isolateSettingsDir(t)
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not enforce Unix mode bits; the per-user profile directory restricts access")
	}
	p := Path()
	dir := filepath.Dir(p)
	want := Settings{
		ServerURL: "https://example.com/query",
		APIKey:    "user-key",
	}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(p); err != nil {
		t.Fatal(err)
	} else if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("first save settings file mode = %04o, want 0600", got)
	}
	if info, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	} else if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("first save settings dir mode = %04o, want 0700", got)
	}
	// A file and directory an older build created wider are tightened.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(p); err != nil {
		t.Fatal(err)
	} else if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("after save over 0644 settings file mode = %04o, want 0600", got)
	}
	if info, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	} else if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("after save over 0755 settings dir mode = %04o, want 0700", got)
	}
	got := Load()
	if got.ServerURL != want.ServerURL || got.APIKey != want.APIKey {
		t.Errorf("Load = ServerURL %q APIKey %q, want %q %q", got.ServerURL, got.APIKey, want.ServerURL, want.APIKey)
	}
}

// TestKeyChangeIsPublished: saving a different API key publishes once, saving
// the same key publishes nothing, and cancelling stops delivery.
func TestKeyChangeIsPublished(t *testing.T) {
	isolateSettingsDir(t)
	calls := 0
	cancel := SubscribeKeyChanged(func() { calls++ })
	defer cancel()

	if err := Save(Settings{APIKey: "key-1"}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("saving a new key published %d times, want 1", calls)
	}
	if err := Save(Settings{APIKey: "key-1"}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("saving the same key published %d times, want no change", calls)
	}
	if err := Save(Settings{APIKey: "key-2"}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("saving a changed key published %d times total, want 2", calls)
	}
	cancel()
	if err := Save(Settings{APIKey: "key-3"}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("cancel did not stop delivery: calls = %d, want 2", calls)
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
