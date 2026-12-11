package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeManifest(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "webcorpus.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseManifest(t *testing.T) {
	p := writeManifest(t, `
# comment
- url: https://www.nngroup.com/articles/data-tables/
  tier: content
  context: table tasks
  license: excerpt with attribution
  probes: datagrid
- url: https://m3.material.io/components
  tier: catalog
`)
	seeds, err := parseManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(seeds) != 2 {
		t.Fatalf("seeds = %d, want 2", len(seeds))
	}
	if seeds[0].Tier != "content" || len(seeds[0].Probes) != 1 || seeds[0].Context != "table tasks" {
		t.Fatalf("seed[0] = %+v", seeds[0])
	}
	if seeds[1].Tier != "catalog" {
		t.Fatalf("seed[1] = %+v", seeds[1])
	}
}

func TestFetchSeedSendsConditionalHeaders(t *testing.T) {
	var gotMatch, gotSince string
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		gotMatch, gotSince = r.Header.Get("If-None-Match"), r.Header.Get("If-Modified-Since")
		if gotMatch == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v2"`)
		_, _ = w.Write([]byte("<main><p>hello</p></main>"))
	}))
	defer srv.Close()
	client := srv.Client()

	_, _, _, notMod, err := fetchSeed(client, Seed{URL: srv.URL}, PageState{ETag: `"v1"`, LastModified: time.Now().UTC().Format(http.TimeFormat)})
	if err != nil || !notMod {
		t.Fatalf("conditional = %v,%v", notMod, err)
	}
	if gotMatch != `"v1"` || gotSince == "" {
		t.Fatalf("headers match=%q since=%q", gotMatch, gotSince)
	}
	body, etag, _, notMod, err := fetchSeed(client, Seed{URL: srv.URL}, PageState{})
	if err != nil || notMod || !strings.Contains(body, "hello") || etag != `"v2"` {
		t.Fatalf("fetch = %q %q %v %v", body, etag, notMod, err)
	}
	if hits != 2 {
		t.Fatalf("hits = %d", hits)
	}
}

// Conversion is structural now (readability + html-to-markdown), so this
// only pins hash stability over converted text.
func TestContentHashStable(t *testing.T) {
	md := "# T\n\nbody text\n"
	if contentHash(md) != contentHash(md) {
		t.Fatal("hash unstable")
	}
	if contentHash(md) == contentHash(md+"extra") {
		t.Fatal("hash ignores content")
	}
}

func TestDocIDFor(t *testing.T) {
	id := docIDFor("https://www.nngroup.com/articles/data-tables/")
	if id == "" || strings.ContainsAny(id, "/:.") || strings.Contains(id, "--") {
		t.Fatalf("doc id = %q", id)
	}
	if docIDFor("https://a.io/x") == docIDFor("https://b.io/x") {
		t.Fatal("host must disambiguate ids")
	}
}

func TestCheckFreshDrift(t *testing.T) {
	dir := t.TempDir()
	st := StateFile{Pages: map[string]PageState{"https://example.com/a": {URL: "https://example.com/a", ContentHash: "x"}}}
	sp := filepath.Join(dir, "state.json")
	if err := saveState(sp, st); err != nil {
		t.Fatal(err)
	}
	loaded := loadState(sp)
	if _, ok := loaded.Pages["https://example.com/b"]; ok {
		t.Fatal("b must be missing")
	}
	if _, ok := loaded.Pages["https://example.com/a"]; !ok {
		t.Fatal("a must be present")
	}
}
