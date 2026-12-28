package appsettings

import (
	"os"
	"strings"
	"testing"

	"example.com/garnish/internal/testconfig"
)

// fakeStore is a map-backed KVStore so the browser load/save paths can be
// tested natively without localStorage.
type fakeStore struct {
	m map[string]string
}

func newFakeStore() *fakeStore { return &fakeStore{m: map[string]string{}} }

func (f *fakeStore) Get(key string) string { return f.m[key] }

func (f *fakeStore) Set(key, value string) error {
	if value == "" {
		delete(f.m, key)
		return nil
	}
	f.m[key] = value
	return nil
}

// isolateSettingsDir points the config dir at a fresh temp dir, so file-backed assertions never touch the developer's
// real settings or the shared per-process test file.
func isolateSettingsDir(t *testing.T) {
	t.Helper()
	testconfig.Redirect(t)
}

func TestQueryURLForOrigin(t *testing.T) {
	cases := []struct {
		origin, want string
	}{
		{"https://app.codega.io", "https://app.codega.io/query"},
		{"http://localhost:8080", "http://localhost:8080/query"},
		{"https://x.example/", "https://x.example/query"},
		{"https://x.example/some/path", "https://x.example/query"},
		{"null", ""},
		{"", ""},
		{"file:///tmp/x", ""},
		{"ftp://h", ""},
	}
	for _, c := range cases {
		if got := queryURLForOrigin(c.origin); got != c.want {
			t.Errorf("queryURLForOrigin(%q) = %q, want %q", c.origin, got, c.want)
		}
	}
}

func TestLoadInBrowserUsesThePageOrigin(t *testing.T) {
	isolateSettingsDir(t)
	st := newFakeStore()
	// Seed a settings file holding serverURL, schemaPath and viewDirs; the
	// browser load must ignore all of it.
	if err := saveTo(nil, Settings{
		ServerURL:  "https://stored.example/query",
		SchemaPath: "/tmp/schema.dsl",
		ViewDirs:   map[string]string{"p": "/tmp/views"},
		APIKey:     "file-key",
	}); err != nil {
		t.Fatal(err)
	}
	got := loadFrom(st, "https://app.example.com")
	if got.ServerURL != "https://app.example.com/query" {
		t.Errorf("browser ServerURL = %q, want the page origin + /query", got.ServerURL)
	}
	if got.SchemaPath != "" {
		t.Errorf("browser SchemaPath = %q, want empty", got.SchemaPath)
	}
	if len(got.ViewDirs) != 0 {
		t.Errorf("browser ViewDirs = %v, want empty", got.ViewDirs)
	}
	if got.APIKey != "" {
		t.Errorf("browser APIKey = %q, want empty (nothing stored)", got.APIKey)
	}
	// A file:// load has origin "null": the default server stays so there
	// is still a server.
	if got := loadFrom(newFakeStore(), "null"); got.ServerURL != Defaults().ServerURL {
		t.Errorf("origin null ServerURL = %q, want default %q", got.ServerURL, Defaults().ServerURL)
	}
}

func TestSaveInBrowserSkipsTheFile(t *testing.T) {
	isolateSettingsDir(t)
	st := newFakeStore()
	// No settings file exists here (fresh temp dir).
	if _, err := os.Stat(Path()); !os.IsNotExist(err) {
		t.Fatalf("expected no settings file, stat err = %v", err)
	}
	s := Settings{
		ServerURL:         "https://stored.example/query",
		SchemaPath:        "/tmp/schema.dsl",
		APIKey:            "user-key",
		ExpertAskFirst:    true,
		SearchHideSources: true,
		ViewDirs:          map[string]string{"p": "/tmp/views"},
	}
	if err := saveTo(st, s); err != nil {
		t.Fatalf("saveTo browser: %v", err)
	}
	if _, err := os.Stat(Path()); !os.IsNotExist(err) {
		t.Errorf("browser save created the settings file (stat err = %v)", err)
	}
	if got := st.Get(apiKeyStorageKey); got != "user-key" {
		t.Errorf("stored API key = %q, want user-key", got)
	}
	if got := st.Get(tokenStorageKey); got != "" {
		t.Errorf("stored operator token = %q, want removed (Save never writes it)", got)
	}
	prefs := st.Get(prefsStorageKey)
	if prefs == "" {
		t.Fatal("garnish_prefs missing after browser save")
	}
	for _, leak := range []string{"stored.example", "/tmp/schema.dsl", "op-token", "user-key", "viewDirs"} {
		if strings.Contains(prefs, leak) {
			t.Errorf("garnish_prefs %q contains %q — prefs must hold only the two booleans", prefs, leak)
		}
	}
}

func TestBrowserPrefsRoundTrip(t *testing.T) {
	isolateSettingsDir(t)
	st := newFakeStore()
	s := Settings{
		ServerURL:         "https://stored.example/query",
		APIKey:            "user-key",
		ExpertAskFirst:    true,
		SearchHideSources: true,
	}
	if err := saveTo(st, s); err != nil {
		t.Fatal(err)
	}
	got := loadFrom(st, "https://app.example.com")
	if !got.ExpertAskFirst || !got.SearchHideSources {
		t.Errorf("round trip prefs = %+v, want both true", got)
	}
	if got.APIKey != "user-key" {
		t.Errorf("round trip API key = %q, want user-key", got.APIKey)
	}
	// Saving with both booleans false removes the prefs key.
	got.ExpertAskFirst = false
	got.SearchHideSources = false
	if err := saveTo(st, got); err != nil {
		t.Fatal(err)
	}
	if v := st.Get(prefsStorageKey); v != "" {
		t.Errorf("prefs key after clearing = %q, want removed", v)
	}
	// Corrupt prefs never panics and never fails Load: both stay false.
	st.Set(prefsStorageKey, "{not json")
	loaded := loadFrom(st, "https://app.example.com")
	if loaded.ExpertAskFirst || loaded.SearchHideSources {
		t.Errorf("corrupt prefs gave %+v, want both false", loaded)
	}
}

// TestBrowserLoadRemovesLegacyOperatorToken: a store holding the retired
// operator-token key no longer holds it after Load, and Save never writes
// it.
func TestBrowserLoadRemovesLegacyOperatorToken(t *testing.T) {
	isolateSettingsDir(t)
	st := newFakeStore()
	st.Set(tokenStorageKey, "old-secret")
	st.Set(apiKeyStorageKey, "user-key")
	got := loadFrom(st, "https://app.example.com")
	if got.APIKey != "user-key" {
		t.Errorf("browser APIKey = %q, want user-key", got.APIKey)
	}
	if v := st.Get(tokenStorageKey); v != "" {
		t.Errorf("legacy operator token still stored after Load = %q, want removed", v)
	}
	if err := saveTo(st, got); err != nil {
		t.Fatal(err)
	}
	if v := st.Get(tokenStorageKey); v != "" {
		t.Errorf("operator token stored after Save = %q, want never written", v)
	}
}

func TestNativeSaveLoadUnchanged(t *testing.T) {
	isolateSettingsDir(t)
	s := Settings{
		ServerURL:         "https://native.example/query",
		SchemaPath:        "/tmp/native.dsl",
		APIKey:            "user-key",
		ExpertAskFirst:    true,
		SearchHideSources: true,
		ViewDirs:          map[string]string{"p": "/tmp/views"},
	}
	if err := saveTo(nil, s); err != nil {
		t.Fatal(err)
	}
	got := loadFrom(nil, "")
	if got.ServerURL != s.ServerURL {
		t.Errorf("native ServerURL = %q, want %q", got.ServerURL, s.ServerURL)
	}
	if got.SchemaPath != s.SchemaPath {
		t.Errorf("native SchemaPath = %q, want %q", got.SchemaPath, s.SchemaPath)
	}
	if !got.ExpertAskFirst || !got.SearchHideSources {
		t.Errorf("native prefs = %+v, want both true", got)
	}
	if got.ViewDirs["p"] != "/tmp/views" {
		t.Errorf("native ViewDirs = %v, want the seeded entry", got.ViewDirs)
	}
}

// A loaded web page has one key. What other pages store does not change that, and it does
// not store its own one over theirs.
func TestPinnedKey(t *testing.T) {
	isolateSettingsDir(t)
	store := func(key, other string) {
		t.Helper()
		if err := Save(Settings{ServerURL: "http://x.example/query", APIKey: key, ClaimletURL: other}); err != nil {
			t.Fatal(err)
		}
	}
	is := func(when, key string, replaced bool) {
		t.Helper()
		if got := Load().APIKey; got != "ann" || stored().APIKey != key || KeyReplaced() != replaced {
			t.Errorf("%s: the page has %q, stored is %q, replaced %v", when, got, stored().APIKey, KeyReplaced())
		}
	}
	store("ann", "")
	unpin := PinKey("ann")
	defer func() { unpin() }()
	is("at first", "ann", false)
	store("ann", "http://y.example")
	is("another setting", "ann", false)

	unpin()
	store("bea", "")
	unpin = PinKey("ann")
	is("another tab", "bea", true)
	store("ann", "http://y.example")
	is("another setting", "bea", true)
	if stored().ClaimletURL != "http://y.example" {
		t.Error("the other setting is not stored")
	}
	store("", "")
	is("the end of ann's key", "bea", true)
	store("cleo", "")
	is("a sign-in here", "cleo", true)

	unpin()
	store("ann", "")
	unpin = PinKey("ann")
	store("", "")
	is("the end of the page's own key", "", true)
	store("ann", "http://y.example") // no other setting brings it back
	is("another setting", "", true)
	unpin()
	if KeyReplaced() || Load().APIKey != "" {
		t.Error("without a pinned key Load does not follow")
	}
}
