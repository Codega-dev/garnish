package projectsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
)

func TestVersionIsGitsBlobID(t *testing.T) {
	if v := Version(nil); v != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391" {
		t.Errorf("empty file: %s", v)
	}
	if v := Version([]byte("hello\n")); v != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("hello: %s", v)
	}
}

func TestPathRules(t *testing.T) {
	for p, ok := range map[string]bool{
		"a": true, "a/b.go": true, ".gitignore": true, "a/..b": true, "a b/ü.md": true, "x.git/y": true,
		"": false, "/a": false, "..": false, "a/../b": false, "../a": false, "a//b": false, "a/": false, "./a": false,
		".git": false, "a/.git/hooks/x": false, "a/.GIT": false, ".git./x": false, "GIT~1/x": false, "a\\b": false, "a\nb": false, "a/ /b": false,
	} {
		if got := unsafePath(p) == ""; got != ok {
			t.Errorf("unsafePath(%q) = %q", p, unsafePath(p))
		}
	}
	for n, never := range map[string]bool{
		".git": true, ".DS_Store": true, ".projectsync-1": true, ".atomicfile-x": true, ".modelemit-x": true, "seed-123.json": true,
		"seed-.json": false, "seed-users.json": false, ".gitignore": false, ".github": false, "garnish.json": false,
	} {
		if neverSynced(n) != never {
			t.Errorf("neverSynced(%q) = %v", n, !never)
		}
	}
	clash := caseClashes([]string{"A/x", "README", "a/x", "a/y", "b", "readme"})
	if len(clash) != 3 || !clash["a/x"] || !clash["a/y"] || !clash["readme"] {
		t.Errorf("caseClashes = %v", clash)
	}
}

// The rules must be git's: what git ignores and this does not would be refused
// by the server, what this ignores and git does not would silently stay here.
func TestIgnoreIsGits(t *testing.T) {
	if testing.Short() {
		t.Skip("runs git; TestSwitchAndDiscard covers an ignored file")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	ignores := map[string]string{
		"":    "# comment\n*.log\n!keep.log\n/top\nbuild/\ndoc/*.txt\n**/deep/x\na/**/z\nabc/**\n\\#hash\ntrail  \nq?.c\n[a-c]1\n[!a-c]2\nsp ace\r\nfoo*bar\n*.d/\n",
		"sub": "!*.log\nlocal\n/only\nin/side\n",
	}
	paths := []string{
		"x.log", "keep.log", "sub/x.log", "sub/deeper/y.log", "top", "sub/top", "build/a", "sub/build/b/c", "xbuild", "doc/a.txt", "doc/s/a.txt",
		"deep/x", "p/deep/x", "p/deep/y", "a/z", "a/b/z", "a/b/c/z", "a/b/y", "abc/d/e", "p/abc/d", "#hash", "trail", "qq.c", "q.c", "a1", "d1", "a2", "d2",
		"sp ace", "foo1bar", "p/foobar", "foo/bar", "k.d/f", "sub/local", "sub/p/local", "local", "sub/only", "sub/p/only", "sub/in/side", "sub/p/in/side",
	}
	run := func(in string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(in)
		// A hook that runs these tests must not lend its own repository.
		cmd.Env = append(slices.DeleteFunc(os.Environ(), func(s string) bool { return strings.HasPrefix(s, "GIT_") }),
			"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(out)
	}
	run("", "init", "-q")
	var rules ignoreRules
	for _, d := range []string{"", "sub"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, d, ".gitignore"), []byte(ignores[d]), 0o600); err != nil {
			t.Fatal(err)
		}
		rules = append(rules, parseIgnore(d, ignores[d])...)
	}
	for _, p := range paths { // on the disk one after another: "local" and "local/x" could not both be
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := strings.Split(run(strings.Join(paths, "\x00"), "check-ignore", "-z", "--no-index", "--stdin"), "\x00")
	for _, p := range paths {
		if want := slices.Contains(git, p); rules.ignored(p) != want {
			t.Errorf("ignored(%q) = %v, git says %v", p, !want, want)
		}
	}
}

func TestMergeKeepsBytes(t *testing.T) {
	for _, tc := range []struct{ name, base, mine, theirs, want, why string }{
		{"no final newline", "a\n\n\n\nb", "A\n\n\n\nb", "a\n\n\n\nB", "A\n\n\n\nB", ""},
		{"final newline added", "a\n\n\n\nb", "A\n\n\n\nb", "a\n\n\n\nb\n", "A\n\n\n\nb\n", ""},
		{"CRLF", "a\r\n\r\n\r\n\r\nb\r\n", "A\r\n\r\n\r\n\r\nb\r\n", "a\r\n\r\n\r\n\r\nB\r\n", "A\r\n\r\n\r\n\r\nB\r\n", ""},
		{"same edit", "a", "b", "b", "b", ""},
		{"not UTF-8", "a\n\n\n\xff", "b\n\n\n\xff", "a\n\n\n\xfe", "", whyBinary},
		{"clash", "a", "b", "c", "", whyClash},
	} {
		got, why := Merge("f.txt", []byte(tc.base), []byte(tc.mine), []byte(tc.theirs))
		if string(got) != tc.want || why != tc.why {
			t.Errorf("%s: %q, %q", tc.name, got, why)
		}
	}
	if !wellFormed("a.json", []byte("{ // c"), []byte("{ // a"), []byte("{}")) {
		t.Error("a file that is not JSON on one side is held to it")
	}
}

func TestHTTPRemote(t *testing.T) {
	var handle func(op string, in map[string]any) (int, any)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("authorization %q", r.Header.Get("Authorization"))
		}
		var in map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &in)
		status, out := handle(strings.TrimPrefix(r.URL.Path, "/plugin/"), in)
		w.WriteHeader(status)
		if s, ok := out.(string); ok {
			_, _ = io.WriteString(w, s)
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	token := "tok"
	r := NewHTTPRemote(func() (string, string) { return srv.URL + "/", token })
	coded := func(code, msg string) map[string]string { return map[string]string{"code": code, "message": msg} }
	for _, tc := range []struct {
		status int
		body   any
		want   error
	}{
		{401, "no", ErrSignedOut},
		{403, "no", ErrDenied},
		{502, coded("NOT_ALLOWED", "no"), ErrDenied},
		{502, coded("HANDLER_ERROR", `gitrepo: unknown worktree "x"`), ErrDraftGone},
		{502, coded("HANDLER_ERROR", "write a: is a directory"), ErrRefused},
		{502, coded("PLUGIN_DISCONNECTED", "the plugin went away"), ErrOffline},
		{502, coded("REQUEST_TOO_LARGE", "over 8 MiB"), ErrTooLarge},
		{413, "too large", ErrTooLarge},
		{502, coded("REPLY_TOO_LARGE", "over 16 MiB"), ErrRefused},
		{502, "<html>bad gateway</html>", ErrOffline},
		{503, `no plugin registered for "git.ls"`, ErrOffline},
		{504, "late", ErrOffline},
		{200, "not json", ErrOffline},
		{200, map[string]any{}, ErrOffline},
	} {
		handle = func(string, map[string]any) (int, any) { return tc.status, tc.body }
		if _, err := r.List(bg, "x", ""); !errors.Is(err, tc.want) {
			t.Errorf("%d %v: %v, want %v", tc.status, tc.body, err, tc.want)
		}
	}

	// A commit whose answer got lost on the way was carried out.
	handle = func(string, map[string]any) (int, any) { return 502, coded("REPLY_TOO_LARGE", "over 16 MiB") }
	if _, err := r.Commit(bg, CommitRequest{Draft: "d"}); !errors.Is(err, ErrOffline) {
		t.Errorf("a commit without its answer: %v", err)
	}

	// A server that would delete whatever the draft holds is not asked to.
	for _, tc := range []struct {
		status int
		body   any
		want   error
		ops    string
	}{
		{200, map[string]any{"status": "not_contained"}, nil, "git.contains git.worktrees.delete"},
		{200, map[string]any{"status": "moved", "head": "newer"}, ErrChangedAgain, "git.contains git.worktrees.delete"},
		{403, "no", ErrDenied, "git.contains"},
		{503, `no plugin registered for "git.contains"`, ErrTooOld, "git.contains git.ls"},
	} {
		var ops []string
		handle = func(op string, in map[string]any) (int, any) {
			switch ops = append(ops, op); op {
			case "git.ls":
				return 200, map[string]any{"head": "h", "files": []any{}}
			case "git.worktrees.delete":
				if in["expect_head"] != "h" {
					t.Errorf("expect_head %v", in["expect_head"])
				}
			}
			return tc.status, tc.body
		}
		if err := r.DeleteDraft(bg, "d", "h"); !errors.Is(err, tc.want) || strings.Join(ops, " ") != tc.ops {
			t.Errorf("DeleteDraft at %v = %v, after %v", tc.body, err, ops)
		}
	}

	hello, bye := Version([]byte("hello")), Version([]byte("bye"))
	handle = func(op string, _ map[string]any) (int, any) {
		if op == "git.ls" {
			return 200, map[string]any{"head": "h", "files": []any{}}
		}
		return 503, `no plugin registered for "` + op + `"`
	}
	if _, err := r.ReadMany(bg, []string{hello}); !errors.Is(err, ErrTooOld) {
		t.Errorf("without read_many: %v", err)
	}
	if _, err := r.Log(bg, "d", ".", 100); !errors.Is(err, ErrTooOld) {
		t.Errorf("without git.log: %v", err)
	}
	handle = func(op string, in map[string]any) (int, any) {
		if op != "git.log" || in["worktree"] != "d" || in["path"] != "a/b" || in["limit"] != 7.0 {
			t.Errorf("%s %v", op, in)
		}
		return 200, map[string]any{"history": []any{map[string]any{"sha": "c", "message": "Update b [12345678]", "author": "x"}}}
	}
	if h, err := r.Log(bg, "d", "a/b", 7); err != nil || !slices.Equal(h, []LoggedCommit{{"c", "Update b [12345678]"}}) {
		t.Errorf("Log = %+v, %v", h, err)
	}
	handle = func(string, map[string]any) (int, any) { return 502, coded("HANDLER_ERROR", "gitrepo: no object "+bye) }
	if c, err := r.ReadMany(bg, []string{hello, bye}); err != nil || !slices.Equal(c.Unknown, []string{bye}) || !slices.Equal(c.Rest, []string{hello}) {
		t.Errorf("unknown version: %+v, %v", c, err)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte("hello"))
	handle = func(string, map[string]any) (int, any) {
		return 200, map[string]any{"files": map[string]string{hello: b64}, "rest": []string{bye}, "too_large": []any{map[string]any{"version": "v", "size": 9}}}
	}
	if c, err := r.ReadMany(bg, []string{hello, bye, "v"}); err != nil || string(c.Files[hello]) != "hello" || len(c.Rest) != 1 || len(c.TooLarge) != 1 {
		t.Errorf("ReadMany = %+v, %v", c, err)
	}
	handle = func(string, map[string]any) (int, any) {
		return 200, map[string]any{"files": map[string]string{bye: b64}}
	}
	if _, err := r.ReadMany(bg, []string{bye}); !errors.Is(err, ErrOffline) {
		t.Errorf("a file with other bytes: %v", err)
	}
	var got string
	handle = func(_ string, in map[string]any) (int, any) {
		got = fmt.Sprint(in)
		return 200, map[string]any{"status": "committed", "worktree": "d", "commit": "c", "versions": map[string]string{"a": hello, "b": ""}}
	}
	ans, err := r.Commit(bg, CommitRequest{NewDraft: "d", Message: "m", Ops: []Op{{Path: "a", Content: []byte("hello")}, {Path: "b", Remove: true, Base: bye}, {Path: "empty"}}})
	if err != nil || ans.Draft != "d" || ans.Versions["a"] != hello {
		t.Errorf("Commit = %+v, %v", ans, err)
	}
	if want := "map[draft_name:d message:m ops:[map[base: content_b64:" + b64 + " op:write path:a] map[base:" + bye + " op:remove path:b] map[base: content_b64: op:write path:empty]]]"; got != want {
		t.Errorf("sent %s\nwant %s", got, want)
	}

	token = ""
	if _, err := r.List(bg, "", ""); !errors.Is(err, ErrSignedOut) {
		t.Errorf("without a token: %v", err)
	}
	token = "tok"
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := r.List(ctx, "", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	srv.Close()
	if _, err := r.List(bg, "", ""); !errors.Is(err, ErrOffline) {
		t.Errorf("no server: %v", err)
	}
	var se *gql.PluginStatusError
	if errors.As(remoteError("x", errors.New("y")), &se) {
		t.Error("an error of the transport is no answer")
	}
}
