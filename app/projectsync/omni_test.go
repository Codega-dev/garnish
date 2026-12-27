package projectsync

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// omniServe is a test file laid over omni's git plugin (go test -overlay writes
// nothing into that repository). It answers the plugin's own handlers over HTTP
// the way omni's /plugin/ shim does.
const omniServe = `package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"example.com/omni-plugin-git/gitrepo"
)

func TestServeForGarnish(t *testing.T) {
	repo, err := gitrepo.Open(gitrepo.Config{URL: "file://" + os.Getenv("GARNISH_ORIGIN"), Dir: os.Getenv("GARNISH_CLONE")})
	if err != nil {
		t.Fatal(err)
	}
	srv := &server{repo: repo, changed: func(context.Context) {}}
	routes := map[string]func(context.Context, []byte) ([]byte, error){
%s	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op := strings.TrimPrefix(r.URL.Path, "/plugin/")
		h := routes[op]
		if h == nil {
			http.Error(w, fmt.Sprintf("no plugin registered for %%q", op), http.StatusServiceUnavailable)
			return
		}
		body, _ := io.ReadAll(r.Body)
		out, err := h(r.Context(), body)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "HANDLER_ERROR", "message": err.Error()})
			return
		}
		_, _ = w.Write(out)
	}))
	defer s.Close()
	fmt.Printf("\nSERVING %%s\n", s.URL)
	_, _ = io.Copy(io.Discard, os.Stdin) // until the other side is done
}
`

// omniServer is a real omni git plugin on a repository of its own.
type omniServer struct {
	Remote
	t      testing.TB
	origin string
	git    func(dir string, args ...string) string
}

// omniBinary builds the plugin with omniServe in it.
func omniBinary(t testing.TB) string {
	if testing.Short() {
		t.Skip("builds omni's git plugin; the tests on fakeRepo stand in for it")
	}
	omni := os.Getenv("OMNI_SRC")
	if omni == "" {
		wd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		omni = filepath.Join(wd, "..", "..", "..", "omni")
	}
	plugin := filepath.Join(omni, "plugins", "git")
	src, err := os.ReadFile(filepath.Join(plugin, "main.go"))
	if err != nil {
		t.Skipf("no omni checkout: %v (OMNI_SRC names one)", err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	if !strings.Contains(string(src), `"git.read_many"`) {
		t.Skip("this omni has no git.read_many yet")
	}
	var routes strings.Builder
	for _, m := range regexp.MustCompile(`p\.Handle\(("git\.[a-z_.]+"), (srv\.[A-Za-z]+)\)`).FindAllStringSubmatch(string(src), -1) {
		fmt.Fprintf(&routes, "\t\t%s: %s,\n", m[1], m[2])
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "serve_test.go")
	if err := os.WriteFile(file, fmt.Appendf(nil, omniServe, routes.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if plugin, err = filepath.EvalSymlinks(plugin); err != nil {
		t.Fatal(err)
	}
	overlay, _ := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(plugin, "garnish_serve_test.go"): file}})
	if err := os.WriteFile(filepath.Join(dir, "overlay.json"), overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "gitplugin.test")
	cmd := exec.Command("go", "test", "-c", "-o", bin, "-overlay", filepath.Join(dir, "overlay.json"), ".")
	cmd.Dir, cmd.Env = plugin, append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("this omni does not build: %v\n%s", err, out)
	}
	return bin
}

func startOmni(t testing.TB, bin string, files map[string]string) *omniServer {
	dir := t.TempDir()
	env := append(slices.DeleteFunc(os.Environ(), func(s string) bool { return strings.HasPrefix(s, "GIT_") }),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	s := &omniServer{t: t, origin: filepath.Join(dir, "origin.git")}
	s.git = func(dir string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	seed := filepath.Join(dir, "seed")
	s.git(dir, "init", "-q", "-b", "main", seed)
	s.git(dir, "init", "-q", "--bare", "-b", "main", s.origin)
	for p, text := range files {
		full := filepath.Join(seed, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.git(seed, "-c", "core.autocrlf=false", "add", "-A", "-f")
	s.git(seed, "commit", "-q", "-m", "start")
	s.git(seed, "push", "-q", s.origin, "main")

	cmd := exec.Command(bin, "-test.run=^TestServeForGarnish$", "-test.v", "-test.timeout=60m")
	cmd.Dir = dir
	cmd.Env = append(env, "GARNISH_ORIGIN="+s.origin, "GARNISH_CLONE="+filepath.Join(dir, "clone"))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); _ = cmd.Wait() })
	url, said := "", ""
	r := bufio.NewReader(stdout)
	for url == "" {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("the plugin did not start: %s", said)
		}
		said += line
		url, _ = strings.CutPrefix(strings.TrimSpace(line), "SERVING ")
		if !strings.HasPrefix(url, "http") {
			url = ""
		}
	}
	go func() { _, _ = io.Copy(io.Discard, r) }()
	s.Remote = NewHTTPRemote(func() (string, string) { return url, "token" })
	return s
}

func (s *omniServer) files(draft string) map[string]string {
	l, err := s.List(bg, draft, "")
	if errors.Is(err, ErrDraftGone) {
		return nil
	}
	if err != nil {
		s.t.Fatal(err)
	}
	var ask []string
	for _, f := range l.Files {
		ask = append(ask, f.Version)
	}
	content, out := map[string]string{}, map[string]string{}
	err = readAll(bg, s, ask, func(c Contents) error {
		for v, b := range c.Files {
			content[v] = string(b)
		}
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	for _, f := range l.Files {
		out[f.Path] = content[f.Version]
	}
	return out
}

func (s *omniServer) ids() []string {
	ds, err := s.Drafts(bg)
	if err != nil {
		s.t.Fatal(err)
	}
	slices.SortStableFunc(ds, func(a, b Draft) int { return strings.Compare(a.ID, b.ID) })
	var out []string
	for _, d := range ds {
		out = append(out, d.ID)
	}
	return out
}

// TestOmni does with the real plugin what the other tests do with fakeRepo.
func TestOmni(t *testing.T) {
	bin := omniBinary(t)

	// TestLostAnswer_AMergeHidesIt on real git: its log leaves the send out.
	t.Run("a merge hides a send", func(t *testing.T) {
		s := startOmni(t, bin, map[string]string{"a": "a\n", "k": "k\n"})
		ann := clientOf(t, s, "").open()
		ann.losing(lostAnswer)
		ann.write("n", "ann's\n")
		ann.write("k", "ann's k\n")
		if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		d, mark := s.ids()[0], ann.e.st.Sends[0].mark()
		cat := clientOf(t, s, "").open()
		cat.write("k", "main's k\n")
		if err := cat.e.Publish(bg, ""); err != nil {
			t.Fatal(err)
		}
		bea := clientOf(t, s, "")
		bea.cfg.Draft = d
		bea.open()
		bea.remove("n")
		bea.flush()
		mergeAsMain(t, bea, "k")
		if h, err := s.Log(bg, d, ".", 100); err != nil || slices.ContainsFunc(h, func(c LoggedCommit) bool { return strings.HasSuffix(c.Subject, mark) }) {
			t.Fatalf("git tells of it: %+v, %v", h, err)
		}
		ann.flush()
		want := map[string]string{"a": "a\n", "k": "main's k\n"}
		same(t, "draft", s.files(d), want)
		same(t, "ann", ann.files(), want)
	})

	// She takes back what got there without her knowing.
	t.Run("an undo after a lost answer", func(t *testing.T) {
		s := startOmni(t, bin, map[string]string{"a": "a\n"})
		ann := clientOf(t, s, "").open()
		for _, text := range []string{"a mistake\n", "another\n"} { // the first one makes the draft
			ann.losing(lostAnswer)
			ann.write("a", text)
			if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
				t.Fatal(err)
			}
			ann.write("a", "a\n")
			if waiting, _, err := ann.e.Unsent(); err != nil || !slices.Equal(waiting, []string{"a"}) {
				t.Errorf("only here: %v, %v", waiting, err)
			}
			ann.flush()
			if got := s.files(s.ids()[0])["a"]; got != "a\n" {
				t.Errorf("the draft has %q", got)
			}
		}
	})

	t.Run("a day's work", func(t *testing.T) {
		start := map[string]string{".gitignore": "*.local\n", "go.mod": "module x\n", "app/garnish.json": `{"name":"App"}`,
			"app/a.txt": lines, "app/crlf.txt": strings.ReplaceAll(lines, "\n", "\r\n") + "end", "app/pic.bin": "\x00\x01\xff",
			"app/mine.txt": "x\n", "app/theirs.txt": "x\n", "app/gone.txt": "x\n", "app/del.txt": "x\n", "other/f": "not ours\n"}
		s := startOmni(t, bin, start)
		if ps, err := Projects(bg, s, ""); err != nil || !slices.Equal(ps, []Project{{"app", "App"}}) {
			t.Fatalf("Projects = %v, %v", ps, err)
		}
		a := clientOf(t, s, "app").open()
		if _, there := a.files()["other/f"]; there || len(a.files()) != 10 {
			t.Fatalf("folder = %v", a.files())
		}
		a.write("app/a.txt", "ONE\n"+lines[4:])
		a.write("app/new dir/ü.txt", "new\r\nno end")
		a.write("app/empty", "")
		a.write("app/pic.bin", "\x00\x02\xfe")
		a.write("app/mine.txt", "a\n")
		a.write("app/theirs.txt", "a\n")
		a.remove("app/gone.txt")
		a.remove("app/del.txt")
		// The answer to the first commit is lost, the second must find its draft.
		n := 0
		a.remote.fault = func(m string) fault {
			if m == "Commit" {
				if n++; n == 1 {
					return lostAnswer
				}
			}
			return fine
		}
		if err := a.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		a.write("app/a.txt", "ONE!\n"+lines[4:])
		a.flush()
		a.write("app/secret.local", "stays")
		ds, err := Drafts(bg, s)
		if err != nil || len(ds) != 1 || ds[0].ID != a.e.Status().Draft {
			t.Fatalf("Drafts = %+v, %v; status %+v", ds, err, a.e.Status())
		}
		d := ds[0].ID
		want := maps.Clone(start)
		delete(want, "app/gone.txt")
		delete(want, "app/del.txt")
		maps.Copy(want, map[string]string{"app/a.txt": "ONE!\n" + lines[4:], "app/new dir/ü.txt": "new\r\nno end", "app/empty": "",
			"app/pic.bin": "\x00\x02\xfe", "app/mine.txt": "a\n", "app/theirs.txt": "a\n"})
		same(t, "draft", s.files(d), want)

		b := clientOf(t, s, "app")
		b.cfg.Draft = d
		b.open()
		b.write("app/a.txt", b.files()["app/a.txt"]+"eight\n")
		b.write("app/crlf.txt", start["app/crlf.txt"]+" b")
		a.write("app/a.txt", "ONE?\n"+lines[4:])
		a.write("app/pic.bin", "\x00a")
		a.flush()
		b.write("app/pic.bin", "\x00b")
		if err := b.e.Flush(bg); err == nil || len(b.e.Status().Conflicts) != 1 {
			t.Fatalf("Flush = %v, %+v", err, b.e.Status())
		}
		if err := b.resolve("app/pic.bin", Mine); err != nil {
			t.Fatal(err)
		}
		a.pull()
		maps.Copy(want, map[string]string{"app/a.txt": "ONE?\n" + lines[4:] + "eight\n", "app/crlf.txt": start["app/crlf.txt"] + " b", "app/pic.bin": "\x00b"})
		same(t, "draft", s.files(d), want)

		// Somebody else publishes changes to the same files.
		c := clientOf(t, s, "").open()
		for p, text := range map[string]string{"app/a.txt": lines + "nine\n", "app/mine.txt": "c\n", "app/theirs.txt": "c\n", "app/gone.txt": "c\n", "other/f": "c\n"} {
			c.write(p, text)
		}
		c.remove("app/del.txt")
		if err := c.e.Publish(bg, "Theirs"); err != nil {
			t.Fatal(err)
		}
		var unsent *UnsentError
		if err := b.e.Publish(bg, "Ours"); !errors.As(err, &unsent) {
			t.Fatalf("Publish = %v", err)
		}
		for _, cf := range b.e.Status().Conflicts {
			side := map[string]Side{"app/mine.txt": Mine, "app/gone.txt": Mine, "app/theirs.txt": Theirs, "app/a.txt": Mine}[cf.Path]
			if !cf.Main || side == "" {
				t.Fatalf("conflict %+v", cf)
			}
			if err := b.resolve(cf.Path, side); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.e.Publish(bg, "Ours"); err != nil {
			t.Fatalf("Publish = %v", err)
		}
		maps.Copy(want, map[string]string{"app/theirs.txt": "c\n", "other/f": "c\n"})
		same(t, "main", s.files(""), want)
		if left := s.ids(); len(left) != 0 {
			t.Errorf("drafts left: %v", left)
		}
		a.pull()
		delete(want, "other/f")
		same(t, "b", b.files(), want)
		want["app/secret.local"] = "stays"
		same(t, "a", a.files(), want)
		if st := a.e.Status(); st.Draft != "" || !st.Saved() || st.Err != nil {
			t.Errorf("status = %+v", st)
		}

		// A draft thrown away.
		a.write("app/a.txt", "no\n")
		a.flush()
		if err := a.discard(); err != nil {
			t.Fatal(err)
		}
		same(t, "a", a.files(), want)
		if left := s.ids(); len(left) != 0 {
			t.Errorf("drafts left: %v", left)
		}
	})

	t.Run("renames", func(t *testing.T) {
		s := startOmni(t, bin, map[string]string{"f": lines, "g": lines + "g\n"})
		mv := func(c *client, from, to, text string) {
			c.remove(from)
			c.write(to, text)
		}
		a, b := clientOf(t, s, "").open(), clientOf(t, s, "").open()
		a.write("f", "ONE A\n"+lines[4:]) // b moves it and changes the same line
		mv(a, "g", "g-a", lines+"g\n")
		a.flush()
		mv(b, "f", "f-b", "ONE B\n"+lines[4:])
		mv(b, "g", "g-b", lines+"g\n")
		if err := b.e.Publish(bg, ""); err != nil {
			t.Fatal(err)
		}
		var err error
		for range 3 {
			if err = a.e.Publish(bg, ""); err == nil {
				break
			}
			for _, c := range a.e.Status().Conflicts {
				if err := a.resolve(c.Path, Mine); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err != nil {
			t.Fatalf("Publish = %v, %+v", err, a.e.Status())
		}
		want := map[string]string{"f-b": "ONE A\n" + lines[4:], "g-a": lines + "g\n"}
		same(t, "main", s.files(""), want)
		same(t, "a", a.files(), want)
	})

	t.Run("a refused file", func(t *testing.T) {
		s := startOmni(t, bin, map[string]string{"a": "a\n"})
		a := clientOf(t, s, "").open()
		// The engine reads .gitignore itself; here the server knows more rules.
		clone := filepath.Join(filepath.Dir(s.origin), "clone")
		excl := strings.TrimSpace(s.git(filepath.Dir(s.origin), "-C", mainOf(t, clone), "rev-parse", "--git-path", "info/exclude"))
		if !filepath.IsAbs(excl) {
			excl = filepath.Join(mainOf(t, clone), excl)
		}
		if err := os.WriteFile(excl, []byte("*.x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		a.write("my secret.x", "s")
		a.write("a", "b\n")
		if err := a.e.Flush(bg); err == nil || len(a.e.Status().Unsendable) != 1 {
			t.Fatalf("Flush = %v, %+v", err, a.e.Status())
		}
		if got := s.files(a.e.Status().Draft); got["a"] != "b\n" || len(got) != 1 {
			t.Errorf("draft = %v", got)
		}
	})

	t.Run("large", func(t *testing.T) {
		s := startOmni(t, bin, map[string]string{"a": "a\n", "huge": strings.Repeat("x", 6<<20)})
		a := clientOf(t, s, "").open()
		if n := a.e.Status().NotLoaded; len(n) != 1 || n[0].Path != "huge" || len(a.files()) != 1 {
			t.Errorf("NotLoaded = %v", n)
		}
		for i := range 5 {
			a.write(fmt.Sprintf("big%d", i), strings.Repeat(fmt.Sprint(i), 3<<20))
		}
		a.flush()
		if len(s.files(a.e.Status().Draft)) != 7 {
			t.Error("not all is there")
		}
		b := clientOf(t, s, "")
		b.cfg.Draft = a.e.Status().Draft
		b.open()
		same(t, "b", b.files(), a.files())
	})

	t.Run("lost answers", func(t *testing.T) {
		s := startOmni(t, bin, map[string]string{"k": "k\n", "f": lines})
		a, b := clientOf(t, s, "").open(), clientOf(t, s, "")
		a.write("k", "k2\n")
		a.flush()
		d := a.e.Status().Draft
		b.cfg.Draft = d
		b.open()
		if h, err := s.Log(bg, d, ".", 100); err != nil || len(h) != 2 || !strings.HasPrefix(h[0].Subject, "Update k [") || h[1].ID == "" {
			t.Fatalf("Log = %+v, %v", h, err)
		}
		if h, err := s.Log(bg, d, "f", 1); err != nil || len(h) != 1 {
			t.Fatalf("Log = %+v, %v", h, err)
		}
		if _, err := s.Log(bg, "none", ".", 100); !errors.Is(err, ErrDraftGone) {
			t.Fatalf("Log = %v", err)
		}
		lose := func(f fault) {
			a.remote.fault = func(m string) fault {
				if m == "Commit" {
					return f
				}
				return fine
			}
			if err := a.e.Flush(bg); !errors.Is(err, ErrOffline) {
				t.Fatalf("Flush = %v", err)
			}
			a.remote.fault = nil
		}
		// It arrived, and b has undone it since.
		a.write("n", "new\n")
		a.write("f", lines+"eight\n")
		lose(lostAnswer)
		b.pull()
		b.remove("n")
		b.write("f", lines+"b\n")
		b.flush()
		a.flush()
		same(t, "a", a.files(), map[string]string{"k": "k2\n", "f": lines + "b\n"})
		same(t, "draft", s.files(d), a.files())
		// It never arrived, and b goes on with something else.
		a.write("n", "newer\n")
		lose(lostAsked)
		b.write("k", "k3\n")
		b.flush()
		a.flush()
		same(t, "draft", s.files(d), map[string]string{"k": "k3\n", "f": lines + "b\n", "n": "newer\n"})
		// It arrived, and b publishes.
		a.write("n", "newest\n")
		lose(lostAnswer)
		b.pull()
		b.remove("n")
		if err := b.e.Publish(bg, ""); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := a.e.Flush(bg); err != nil && !errors.Is(err, ErrDraftGone) {
				t.Fatalf("Flush = %v, %+v", err, a.e.Status())
			}
		}
		want := map[string]string{"k": "k3\n", "f": lines + "b\n"}
		same(t, "a", a.files(), want)
		same(t, "main", s.files(""), want)
		if left := s.ids(); len(left) != 0 {
			t.Errorf("drafts left: %v", left)
		}
	})

	// A file and a folder of one name, on the two sides of a publish.
	t.Run("one name", func(t *testing.T) {
		for mine, theirs := range map[string]string{"x/y": "x", "x": "x/y"} {
			t.Run(mine, func(t *testing.T) {
				s := startOmni(t, bin, map[string]string{"k": "k\n"})
				a, b := clientOf(t, s, "").open(), clientOf(t, s, "").open()
				first := clientOf(t, s, "").open() // whose first commit meets it
				first.write(mine, "first\n")
				a.write(mine, "a\n")
				a.flush()
				b.write(theirs, "b\n")
				if err := b.e.Publish(bg, ""); err != nil {
					t.Fatal(err)
				}
				var unsent *UnsentError
				if err := first.e.Flush(bg); !errors.As(err, &unsent) || !strings.Contains(err.Error(), "the server has a f") {
					t.Errorf("first: Flush = %v", err)
				}
				for range 2 {
					err := a.e.Publish(bg, "")
					if !errors.As(err, &unsent) || !strings.Contains(err.Error(), "Rename or delete") || strings.Contains(err.Error(), "~") {
						t.Fatalf("Publish = %v", err)
					}
				}
				a.remove(mine)
				a.write("z", "a\n")
				if err := a.e.Publish(bg, ""); err != nil {
					t.Fatalf("Publish = %v, %+v", err, a.e.Status())
				}
				same(t, "main", s.files(""), map[string]string{"k": "k\n", "z": "a\n", theirs: "b\n"})
				same(t, "a", a.files(), s.files(""))
			})
		}
	})

	// The file that has the name of the folder was moved there, and the main version has
	// changed it where it was: git merges the two, so the conflict has a content of its own.
	t.Run("one name, moved and merged", func(t *testing.T) {
		text := strings.Repeat("a line\n", 20)
		s := startOmni(t, bin, map[string]string{"k": "k\n", "old": text})
		a, b := clientOf(t, s, "").open(), clientOf(t, s, "").open()
		a.move("old", "x", "first\n"+text)
		a.flush()
		b.write("old", text+"last\n")
		b.write("x/y", "b\n")
		if err := b.e.Publish(bg, ""); err != nil {
			t.Fatal(err)
		}
		var unsent *UnsentError
		for range 2 {
			if err := a.e.Publish(bg, ""); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != "x" || !strings.Contains(err.Error(), "Rename or delete") {
				t.Fatalf("Publish = %v", err)
			}
		}
		a.move("x", "z", "")
		if err := a.e.Publish(bg, ""); err != nil {
			t.Fatalf("Publish = %v, %+v", err, a.e.Status())
		}
		same(t, "main", s.files(""), map[string]string{"k": "k\n", "x/y": "b\n", "z": "first\n" + text + "last\n"})
	})

	t.Run("moved files", func(t *testing.T) {
		n, p, z := numbered("2", "8"), "q\nw\ne\nr\nt\ny\n", "x\n"+numbered("z", "y")
		type files = map[string]string
		folder := files{"a/n": n, "a/p": p, "z": z}
		for _, m := range append(movedShapes(),
			// One moves the folder, and the other puts the file z into it that both change.
			movedShape{"main puts it into a folder that moved", folder,
				files{"b/n": n, "b/p": p, "z": "x\n" + numbered("D", "y"), "b/x": "D x\n"},
				files{"a/n": n, "a/p": p, "a/x": "x\n" + numbered("T", "y")}, true},
			movedShape{"put into a folder that main moved", folder,
				files{"a/n": n, "a/p": p, "a/x": "x\n" + numbered("D", "y")},
				files{"b/n": n, "b/p": p, "z": "x\n" + numbered("T", "y"), "b/x": "T x\n"}, true}) {
			for _, side := range []Side{Mine, Theirs} {
				t.Run(fmt.Sprintf("%s/%s", m.name, side), func(t *testing.T) {
					t.Parallel()
					m.play(t, startOmni(t, bin, m.base), side)
				})
			}
		}
		for _, s := range takenShapes() {
			for _, side := range []Side{Mine, Theirs} {
				t.Run(fmt.Sprintf("away from a folder, %s/%s", s.name, side), func(t *testing.T) {
					t.Parallel()
					s.play(t, startOmni(t, bin, s.base), side)
				})
			}
		}
		for _, s := range stuckShapes() {
			t.Run("into a file, "+s.name, func(t *testing.T) {
				t.Parallel()
				s.playStuck(t, startOmni(t, bin, s.base))
			})
		}
	})
	t.Run("histories", func(t *testing.T) {
		for seed := *seedFrom; seed < *seedFrom+int64(max(3, *seeds/20)); seed++ {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				t.Parallel()
				began := time.Now()
				newWorld(t, seed, func(start map[string]string, _ *rand.Rand) server { return startOmni(t, bin, start) }).play(80)
				if d := time.Since(began); d > time.Minute {
					t.Logf("it took %v", d)
				}
			})
		}
	})
}

// mainOf finds the plugin's checkout of the main version.
func mainOf(t testing.TB, clone string) string {
	t.Helper()
	for _, d := range []string{clone, filepath.Join(clone, "main")} {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
	}
	found, _ := filepath.Glob(filepath.Join(clone, "*"))
	t.Fatalf("no checkout in %v", found)
	return ""
}
