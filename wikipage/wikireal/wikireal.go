package wikireal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/omni/platform"
)

const (
	// Env names the file with the connection details, which omni's
	// TestWikiE2EHold writes.
	Env = "GARNISH_WIKI_E2E"
	// ShotsEnv names a folder for pictures of the pages. Without it none are taken.
	ShotsEnv = "GARNISH_WIKI_E2E_SHOTS"
)

// Person is somebody with an account and one wiki role: rita reads, eli and emma
// edit, pat publishes and has no name.
type Person struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Key   string `json:"key"`
	// Password is theirs at the test's sign-in provider, whose page asks for the
	// email address and it. "" with an omni from before it was told.
	Password string `json:"password"`
}

// Server is the server and its people.
type Server struct {
	Endpoint string            `json:"endpoint"` // the GraphQL URL
	Control  string            `json:"control"`
	Secret   string            `json:"secret"`
	People   map[string]Person `json:"people"`

	t testing.TB
}

// envValue reads a plumbing variable cmd/wiki-e2e set for its child tests,
// from the inherited environment through platform, the only package allowed
// to read it.
func envValue(key string) string {
	for _, kv := range platform.Environ() {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

// Open reads the connection details, and skips the test when there are none.
func Open(t testing.TB) *Server {
	t.Helper()
	file := envValue(Env)
	if file == "" {
		t.Skipf("needs a real omni server: go run ./cmd/wiki-e2e (%s names no file)", Env)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{t: t}
	if err := json.Unmarshal(raw, s); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rita", "eli", "emma", "pat"} {
		if s.People[name].Key == "" {
			t.Fatalf("%s names no %s", file, name)
		}
	}
	return s
}

// In answers s for a subtest, whose failures its own calls then are.
func (s *Server) In(t testing.TB) *Server {
	c := *s
	c.t = t
	return &c
}

func (s *Server) control(method, path string, q url.Values, body string) string {
	s.t.Helper()
	req, err := http.NewRequest(method, s.Control+path+"?"+q.Encode(), strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+s.Secret)
	res, err := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("%s %s: %s: %s", method, path, res.Status, raw)
	}
	return string(raw)
}

// StopOmni stops the server as a restart does; its plugins keep running.
func (s *Server) StopOmni() { s.t.Helper(); s.control(http.MethodPost, "/omni/stop", nil, "") }

// StartOmni starts it again and returns when the wiki answers.
func (s *Server) StartOmni() { s.t.Helper(); s.control(http.MethodPost, "/omni/start", nil, "") }

// SignIn signs a person in again and answers their new key.
func (s *Server) SignIn(who string) string {
	s.t.Helper()
	return s.control(http.MethodPost, "/signin", url.Values{"who": {who}}, "")
}

// Push commits a file to the published branch past the wiki, as somebody working in the
// repository does.
func (s *Server) Push(file, text string) {
	s.t.Helper()
	s.control(http.MethodPost, "/push", url.Values{"path": {file}}, text)
}

// Speak starts the wiki again with language folders, the default first, and returns when
// it answers. What it serves is another wiki from then on.
func (s *Server) Speak(folders string) {
	s.t.Helper()
	s.control(http.MethodPost, "/languages", url.Values{"folders": {folders}}, "")
}

// PublishApp publishes the built web app in dir (an absolute path), which the server
// then has at "/".
func (s *Server) PublishApp(dir string) {
	s.t.Helper()
	s.control(http.MethodPost, "/app", url.Values{"dir": {dir}}, "")
}

// Published is a file of the published branch, as the repository has it.
func (s *Server) Published(file string) string {
	s.t.Helper()
	return s.control(http.MethodGet, "/published", url.Values{"path": {file}}, "")
}

// Log is the last commits of a draft, "" for the published branch, newest first:
// a line with the author and the subject, then the files.
func (s *Server) Log(draft string) string {
	s.t.Helper()
	return s.control(http.MethodGet, "/log", url.Values{"draft": {draft}}, "")
}

// Call asks a handler of the wiki as a person, beside the page under test. It
// answers the status and decodes a success into out.
func (s *Server) Call(who, handler string, body, out any) (int, string) {
	s.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		s.t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimSuffix(s.Endpoint, "/query")+"/plugin/wiki."+handler, bytes.NewReader(raw))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.People[who].Key)
	res, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusOK && out != nil {
		if err := json.Unmarshal(got, out); err != nil {
			s.t.Fatalf("wiki.%s: %v", handler, err)
		}
	}
	return res.StatusCode, string(got)
}

// Must is Call for what has to succeed.
func (s *Server) Must(who, handler string, body, out any) {
	s.t.Helper()
	if code, text := s.Call(who, handler, body, out); code != http.StatusOK {
		s.t.Fatalf("wiki.%s as %s: %d %s", handler, who, code, text)
	}
}

// Source is a page of a draft, "" for the published pages, as the server has it.
func (s *Server) Source(draft, file string) (source, version string) {
	s.t.Helper()
	var p struct{ Source, Version string }
	s.Must("rita", "page", map[string]any{"draft": draft, "path": strings.TrimPrefix(file, "/")}, &p)
	return p.Source, p.Version
}

// ShotFile is where a picture of the given name goes, "" when none are wanted.
func ShotFile(name string) string {
	dir := envValue(ShotsEnv)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, fmt.Sprintf("%s.png", name))
}

// Fetch reads a link the wiki answered, as anybody can who has it.
func (s *Server) Fetch(link string) []byte {
	s.t.Helper()
	res, err := (&http.Client{Timeout: time.Minute}).Get(link)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		s.t.Fatalf("a link of the wiki: %s, %v", res.Status, err)
	}
	return raw
}
