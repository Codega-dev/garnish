package wikireal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func linuxCache(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("cache directory is only pointed at a temporary folder on linux")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	return dir
}

func TestHandoffFile(t *testing.T) {
	if got, want := HandoffFile("/c"), filepath.Join("/c", "garnish-wiki-e2e", "server.json"); got != want {
		t.Fatalf("HandoffFile(%q) = %q, want %q", "/c", got, want)
	}
}

func TestOpenReadsHandoff(t *testing.T) {
	cache := linuxCache(t)
	details := filepath.Join(t.TempDir(), "details.json")
	people := map[string]Person{}
	for _, name := range []string{"rita", "eli", "emma", "pat"} {
		people[name] = Person{ID: name, Email: name + "@example.com", Name: name, Key: "key-" + name}
	}
	raw, err := json.Marshal(Server{Endpoint: "http://localhost/query", Control: "http://localhost", Secret: "secret", People: people})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(details, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	shots := t.TempDir()
	handoff := filepath.Join(cache, "garnish-wiki-e2e")
	if err := os.MkdirAll(handoff, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(Handoff{Details: details, Shots: shots})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(handoff, "server.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s := Open(t)
	for _, name := range []string{"rita", "eli", "emma", "pat"} {
		if got, want := s.People[name].Key, "key-"+name; got != want {
			t.Fatalf("People[%q].Key = %q, want %q", name, got, want)
		}
	}
	if got, want := ShotFile("x"), filepath.Join(shots, "x.png"); got != want {
		t.Fatalf("ShotFile(%q) = %q, want %q", "x", got, want)
	}
}

func TestShotFileWithoutHandoff(t *testing.T) {
	linuxCache(t)
	if got := ShotFile("x"); got != "" {
		t.Fatalf("ShotFile(%q) = %q, want %q", "x", got, "")
	}
}
