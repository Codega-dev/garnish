package projectsync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
)

func TestMain(m *testing.M) {
	syncDisk = false
	os.Exit(m.Run())
}

var bg = context.Background()

// client is a folder with an engine on a fakeRepo.
type client struct {
	t      testing.TB
	remote *faulty
	cfg    Config
	e      *Engine
	busy   map[string]bool
	seen   []FileChange
}

func newClient(t testing.TB, repo *fakeRepo, project string) *client {
	return clientOf(t, fakeServer{repo}, project)
}

func clientOf(t testing.TB, to Remote, project string) *client {
	dir := t.TempDir()
	c := &client{t: t, remote: &faulty{to: to}, busy: map[string]bool{}}
	c.cfg = Config{Root: filepath.Join(dir, "repo"), State: filepath.Join(dir, "state", "s.json"), Server: "test",
		Project: project, Remote: c.remote, Settle: -1, Busy: func(p string) bool { return c.busy[p] }}
	t.Cleanup(c.close)
	return c
}

func (c *client) close() {
	if c.e != nil {
		c.e.Close()
		c.e = nil
	}
}

func (c *client) open() *client {
	c.t.Helper()
	if err := c.tryOpen(); err != nil {
		c.t.Fatalf("Open: %v", err)
	}
	return c
}

func (c *client) tryOpen() error {
	c.close()
	e, err := Open(bg, c.cfg)
	if err != nil {
		return err
	}
	c.e = e
	e.OnFiles(func(cs []FileChange) { c.seen = append(c.seen, cs...) })
	return nil
}

func (c *client) path(p string) string { return filepath.Join(c.cfg.Root, filepath.FromSlash(p)) }

func (c *client) write(p, s string) {
	c.t.Helper()
	if err := os.MkdirAll(filepath.Dir(c.path(p)), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(c.path(p), []byte(s), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) remove(p string) {
	c.t.Helper()
	if err := os.Remove(c.path(p)); err != nil {
		c.t.Fatal(err)
	}
}

// files is what is in the folder.
func (c *client) files() map[string]string {
	out := map[string]string{}
	err := filepath.WalkDir(c.cfg.Root, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) || err == nil && !d.Type().IsRegular() {
			return nil // a file that Run has just renamed or removed
		}
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil // or a test has hidden it
		}
		rel, _ := filepath.Rel(c.cfg.Root, p)
		if rel == markerName {
			return nil
		}
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c *client) flush() {
	c.t.Helper()
	if err := c.e.Flush(bg); err != nil {
		c.t.Fatalf("Flush: %v", err)
	}
}

func (c *client) pull() {
	c.t.Helper()
	if err := c.e.Pull(bg); err != nil {
		c.t.Fatalf("Pull: %v", err)
	}
}

// resolve picks a side of what Compare shows.
func (c *client) resolve(path string, side Side) error {
	shown, err := c.e.Compare(bg, path)
	if err != nil {
		return err
	}
	return c.e.Resolve(bg, path, side, shown.Seen)
}

// discard agrees to what PreviewDiscard shows.
func (c *client) discard() error {
	shown, err := c.e.PreviewDiscard(bg)
	if err != nil {
		return err
	}
	return c.e.DiscardDraft(bg, shown.Seen)
}

func same(t testing.TB, what string, got, want map[string]string) {
	t.Helper()
	if maps.Equal(got, want) {
		return
	}
	for _, p := range slices.Sorted(maps.Keys(want)) {
		if g, ok := got[p]; !ok {
			t.Errorf("%s: %s is missing", what, p)
		} else if g != want[p] {
			t.Errorf("%s: %s = %q, want %q", what, p, g, want[p])
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("%s: there is %s = %q", what, p, got[p])
		}
	}
	t.FailNow()
}

func one(p, s string) map[string]string { return map[string]string{p: s} }

// onlyDraft is the repo's one draft.
func onlyDraft(t testing.TB, r *fakeRepo) string {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.drafts) != 1 {
		t.Fatalf("drafts = %v, want one", r.drafts)
	}
	for id := range r.drafts {
		return id
	}
	return ""
}

const lines = "one\ntwo\nthree\nfour\nfive\nsix\nseven\n"

func TestOpen_LoadsTheProjectAndWhatRulesOverIt(t *testing.T) {
	repo := newFakeRepo(map[string]string{
		"go.mod": "module x\n", "go.sum": "", "go.work": "no", ".gitignore": "*.tmp\n", "README.md": "no",
		"apps/go.mod": "module y\n", "apps/a/garnish.json": "{}", "apps/a/pages/p.go": "package p\n", "apps/ab/x": "no",
	})
	repo.budget = 5 // many answers
	c := newClient(t, repo, "apps/a").open()
	same(t, "folder", c.files(), map[string]string{
		"go.mod": "module x\n", "go.sum": "", ".gitignore": "*.tmp\n", "apps/go.mod": "module y\n",
		"apps/a/garnish.json": "{}", "apps/a/pages/p.go": "package p\n",
	})
	c.flush()
	if n := repo.calls["Commit"]; n != 0 || len(repo.drafts) != 0 {
		t.Errorf("looking made %d commits and drafts %v", n, repo.drafts)
	}
	if !c.e.Status().Saved() {
		t.Errorf("status = %+v", c.e.Status())
	}
}

func TestSend_MakesOneDraftAndKeepsBytes(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": lines, "old.txt": "x"})
	c := newClient(t, repo, "").open()
	want := map[string]string{"a.txt": "crlf\r\nand no end", "bin": "\x00\xff\x01", "new/deep/f": "", "bom": "\ufeffx\r\n"}
	for p, s := range want {
		c.write(p, s)
	}
	c.remove("old.txt")
	c.flush()
	d := onlyDraft(t, repo)
	same(t, "draft", repo.files(d), want)
	if c.e.Status().Draft != d {
		t.Errorf("Draft = %q, want %q", c.e.Status().Draft, d)
	}
	c.write("a.txt", "again")
	c.flush()
	want["a.txt"] = "again"
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
	same(t, "main", repo.files(""), map[string]string{"a.txt": lines, "old.txt": "x"})
}

func TestMerge_BothChanged(t *testing.T) {
	start := map[string]string{"a.txt": lines, "crlf.txt": strings.ReplaceAll(lines, "\n", "\r\n") + "end"}
	repo := newFakeRepo(start)
	a := newClient(t, repo, "").open()
	a.write("a.txt", "ONE\n"+lines[4:])
	a.flush()
	d := onlyDraft(t, repo)
	b := newClient(t, repo, "")
	b.cfg.Draft = d
	b.open()
	a.write("a.txt", "ONE A\n"+lines[4:])
	a.write("crlf.txt", strings.Replace(start["crlf.txt"], "one", "ONE", 1))
	a.flush()
	b.write("a.txt", "ONE\n"+lines[4:]+"eight\n")
	b.write("crlf.txt", start["crlf.txt"]+" b")
	b.flush()
	a.pull()
	want := map[string]string{"a.txt": "ONE A\n" + lines[4:] + "eight\n",
		"crlf.txt": strings.Replace(start["crlf.txt"], "one", "ONE", 1) + " b"}
	same(t, "draft", repo.files(d), want)
	same(t, "a", a.files(), want)
	same(t, "b", b.files(), want)
	if len(b.seen) == 0 || b.seen[len(b.seen)-1].File == "" {
		t.Errorf("b was told of %+v", b.seen)
	}
}

func TestConflicts(t *testing.T) {
	const goBase = "package p\n\nfunc a() {\n}\n\n// middle\n\nfunc b() {\n}\n"
	for _, tc := range []struct {
		name, path              string
		base, mine, theirs, why string
	}{
		{"lines", "a.txt", lines, "MINE\n" + lines[4:], "THEIRS\n" + lines[4:], whyClash},
		{"binary", "a.bin", "\x00a", "\x00b", "\x00c", whyBinary},
		{"both added", "a.txt", "", "mine", "theirs", whyBothAdded},
		{"deleted here", "a.txt", lines, "", lines + "more\n", whyDeleted},
		{"deleted there", "a.txt", lines, lines + "more\n", "", whyDeletedOut},
		{"a name twice in Go", "a.go", goBase, "package p\n\nfunc c() {}\n" + goBase[10:], goBase + "\nfunc c() {}\n", whyBroken},
		{"JSON", "a.json", "{\n\"a\": 1,\n\n\n\"b\": 2\n}\n", "{\n\"b\": 2\n}\n", "{\n\"a\": 1\n\n\n}\n", whyClash},
	} {
		for _, side := range []Side{Mine, Theirs} {
			t.Run(tc.name+"/"+string(side), func(t *testing.T) {
				start := one("keep", "k")
				if tc.base != "" {
					start[tc.path] = tc.base
				}
				repo := newFakeRepo(start)
				c := newClient(t, repo, "").open()
				c.write("other", "o")
				c.flush()
				d := onlyDraft(t, repo)
				if tc.mine == "" {
					c.remove(tc.path)
				} else {
					c.write(tc.path, tc.mine)
				}
				c.write("other", "goes out all the same")
				repo.push(d, one(tc.path, tc.theirs))
				err := c.e.Flush(bg)
				var unsent *UnsentError
				if !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != tc.path {
					t.Fatalf("Flush = %v", err)
				}
				s := c.e.Status()
				if len(s.Conflicts) != 1 || s.Conflicts[0].Why != tc.why {
					t.Fatalf("conflicts = %+v, want %q", s.Conflicts, tc.why)
				}
				if repo.files(d)["other"] != "goes out all the same" {
					t.Error("one conflict kept another file back")
				}
				if c.files()[tc.path] != tc.mine || repo.files(d)[tc.path] != tc.theirs {
					t.Fatal("a conflict changed a file")
				}
				c.open() // it survives a restart
				shown, err := c.e.Compare(bg, tc.path)
				if err != nil || string(shown.Mine) != tc.mine || string(shown.Theirs) != tc.theirs {
					t.Errorf("Compare = %+v, %v", shown, err)
				}
				if err := c.resolve(tc.path, side); err != nil {
					t.Fatalf("Resolve: %v", err)
				}
				want := tc.mine
				if side == Theirs {
					want = tc.theirs
				}
				if c.files()[tc.path] != want || repo.files(d)[tc.path] != want {
					t.Errorf("here %q, there %q, want %q", c.files()[tc.path], repo.files(d)[tc.path], want)
				}
				if s := c.e.Status(); !s.Saved() || len(s.Conflicts) != 0 {
					t.Errorf("status = %+v", s)
				}
				if err := c.resolve(tc.path, side); !errors.Is(err, ErrNoConflict) {
					t.Errorf("resolving twice: %v", err)
				}
			})
		}
	}
}

// A fetch that broke off halfway is taken up again by the next send.
func TestPull_BrokenOff(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": lines, "b.txt": "b"})
	c := newClient(t, repo, "").open()
	repo.push("", map[string]string{"a.txt": lines + "main's\n", "b.txt": "B"})
	c.write("a.txt", "ONE\n"+lines[4:])
	broken := false
	c.remote.fault = func(m string) fault {
		if m == "ReadMany" && !broken {
			broken = true
			return lostAnswer
		}
		return fine
	}
	if err := c.e.Pull(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.flush()
	want := map[string]string{"a.txt": "ONE\n" + lines[4:] + "main's\n", "b.txt": "B"}
	same(t, "folder", c.files(), want)
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
}

// The server has a new file, the answer never came, and then the folder is lost.
func TestLostFolder_AfterALostAnswer(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "b": "b"})
	c := newClient(t, repo, "").open()
	c.write("new", "n")
	c.remote.fault = func(m string) fault {
		if m == "Commit" {
			return lostAnswer
		}
		return fine
	}
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.remote.fault = nil
	c.close()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		t.Fatal(err)
	}
	c.open()
	c.flush()
	want := map[string]string{"a": "a", "b": "b", "new": "n"}
	same(t, "folder", c.files(), want)
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
}

// The same when the send was seen not to be there, and arrives after the folder was lost:
// the file is not one that she deleted.
func TestLostFolder_BeforeASendArrives(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "b": "b"})
	c := newClient(t, repo, "").open()
	c.losing(lateAsked)
	c.write("new", "n")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.write("aside", "n")
	c.remove("new")
	c.pull()
	c.close()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		t.Fatal(err)
	}
	c.open()
	c.remote.arrive()
	c.flush()
	want := map[string]string{"a": "a", "b": "b", "new": "n"}
	same(t, "folder", c.files(), want)
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
}

// The draft took in what main has, and was discarded before that got here. The
// local file must not look as if it had removed main's lines.
func TestDraftGone_AfterItMergedMain(t *testing.T) {
	repo := newFakeRepo(one("a.txt", lines))
	c := newClient(t, repo, "").open()
	c.write("a.txt", "ONE\n"+lines[4:])
	c.flush()
	d := onlyDraft(t, repo)
	repo.push("", one("a.txt", lines+"main's\n"))
	merged := map[string]string{"a.txt": repo.blob([]byte("ONE\n" + lines[4:] + "main's\n"))}
	repo.drafts[d] = repo.commit(merged, repo.drafts[d], repo.trunk)
	c.remote.fault = func(m string) fault {
		if m == "ReadMany" {
			return lostAsked
		}
		return fine
	}
	if err := c.e.Pull(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.remote.fault = nil
	delete(repo.drafts, d)
	c.pull()
	if got := c.files()["a.txt"]; got != "ONE\n"+lines[4:]+"main's\n" {
		t.Errorf("a.txt = %q", got)
	}
}

// A draft that moved a file was discarded when only the removal had got here.
func TestDraftGone_HalfHere(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "b": "b"})
	c := newClient(t, repo, "").open()
	c.write("b", "B")
	c.flush()
	d := onlyDraft(t, repo)
	repo.push(d, map[string]string{"a": "", "moved": "a and more"})
	c.remote.fault = func(m string) fault {
		if m == "ReadMany" {
			return lostAsked
		}
		return fine
	}
	if err := c.e.Pull(bg); !errors.Is(err, ErrOffline) || c.files()["a"] != "" {
		t.Fatal(err, c.files())
	}
	c.remote.fault = nil
	delete(repo.drafts, d)
	if err := c.e.Flush(bg); err == nil || !errors.Is(c.e.Status().Err, ErrDraftGone) {
		t.Fatalf("Flush = %v, %+v", err, c.e.Status())
	}
	c.flush() // the person knows now, and goes on
	same(t, "draft", repo.files(onlyDraft(t, repo)), map[string]string{"a": "a", "b": "B"})
}

// A folder is lost while a file is in a conflict, and the draft is discarded: the
// file was not deleted.
func TestLostFolder_WithAConflict(t *testing.T) {
	start := map[string]string{"a": "a", "b": "b"}
	repo := newFakeRepo(start)
	c := newClient(t, repo, "").open()
	c.write("a", "A")
	c.flush()
	d := onlyDraft(t, repo)
	repo.push(d, one("b", "theirs"))
	c.write("b", "mine")
	c.pull()
	if n := len(c.e.Status().Conflicts); n != 1 {
		t.Fatalf("%d conflicts", n)
	}
	c.close()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		t.Fatal(err)
	}
	delete(repo.drafts, d)
	c.open()
	same(t, "folder", c.files(), start)
	c.flush()
	if len(repo.drafts) != 0 {
		t.Errorf("sent %v", repo.files(onlyDraft(t, repo)))
	}
}

// A folder that was lost is loaded again also when its draft is gone by then.
func TestLostFolder_AndItsDraft(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "b": "b"})
	c := newClient(t, repo, "").open()
	c.write("a", "A")
	c.flush()
	c.close()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		t.Fatal(err)
	}
	c.remote.err = &RemoteError{Op: "x", Kind: ErrOffline}
	c.open()
	c.remote.err = nil
	delete(repo.drafts, onlyDraft(t, repo))
	c.write("c", "c")
	c.flush()
	want := map[string]string{"a": "a", "b": "b", "c": "c"}
	same(t, "folder", c.files(), want)
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
}

// A save while the commit is out goes out with the next one.
func TestSend_SavedDuringTheCommit(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "0"))
	c := newClient(t, repo, "").open()
	n := 0
	c.remote.during = func(m string) {
		if m == "Commit" && n < 3 {
			n++
			c.write("a.txt", strings.Repeat("x", n+1))
		}
	}
	c.write("a.txt", "x")
	c.flush()
	if got := repo.files(onlyDraft(t, repo))["a.txt"]; got != "xxxx" {
		t.Errorf("draft has %q", got)
	}
}

// A save between the look at a file and its replacement is never overwritten.
func TestReplace_SavedInTheLastInstant(t *testing.T) {
	repo := newFakeRepo(one("a.txt", lines))
	c := newClient(t, repo, "")
	hits := 0
	c.cfg.Swap = func(tmp, path string, old fs.FileInfo) (bool, error) {
		if old != nil && hits < 2 {
			hits++
			b, _ := os.ReadFile(path)
			c.write("a.txt", string(b)+strings.Repeat("saved\n", hits))
		}
		return swapFile(tmp, path, old)
	}
	c.open()
	repo.push("", one("a.txt", "ZERO\n"+lines))
	c.pull()
	c.flush()
	want := "ZERO\n" + lines + "saved\nsaved\nsaved\n"
	if got := c.files()["a.txt"]; got != want || hits != 2 {
		t.Errorf("after %d hits: %q", hits, got)
	}
	if got := repo.files(onlyDraft(t, repo))["a.txt"]; got != want {
		t.Errorf("draft has %q", got)
	}
}

func TestBusy_FileIsLeftAloneAndItsSaveMerged(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": lines, "b.txt": "b"})
	c := newClient(t, repo, "").open()
	c.busy["a.txt"] = true
	repo.push("", map[string]string{"a.txt": "ZERO\n" + lines, "b.txt": "B"})
	c.pull()
	same(t, "folder", c.files(), map[string]string{"a.txt": lines, "b.txt": "B"})
	if n := c.e.Status().NotLoaded; len(n) != 1 || n[0].Path != "a.txt" {
		t.Errorf("NotLoaded = %v", n)
	}
	// Saved, but typing goes on: it can neither be merged nor sent.
	c.write("a.txt", lines+"mine\n")
	if err := c.e.Flush(bg); err == nil {
		t.Error("Flush says all is sent")
	}
	if got := c.files()["a.txt"]; got != lines+"mine\n" {
		t.Errorf("replaced under the editor: %q", got)
	}
	delete(c.busy, "a.txt")
	c.flush()
	if got := repo.files(onlyDraft(t, repo))["a.txt"]; got != "ZERO\n"+lines+"mine\n" {
		t.Errorf("draft has %q", got)
	}
}

// The answer to a commit is lost, and the person goes on typing on the same
// line: that is no conflict with oneself.
func TestLostAnswer_IsNoConflictWithOneself(t *testing.T) {
	for _, restart := range []bool{false, true} {
		repo := newFakeRepo(one("a.txt", "a"))
		c := newClient(t, repo, "").open()
		lose := lostAnswer
		c.remote.fault = func(m string) fault {
			if m == "Commit" && lose != fine {
				defer func() { lose = fine }()
				return lose
			}
			return fine
		}
		for i, text := range []string{"ab", "abc", "abcd"} { // the first makes the draft
			lose = lostAnswer
			c.write("a.txt", text)
			if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
				t.Fatalf("Flush %d = %v", i, err)
			}
			if restart {
				c.open()
			}
		}
		c.write("a.txt", "abcde")
		c.flush()
		if got := repo.files(onlyDraft(t, repo))["a.txt"]; got != "abcde" {
			t.Errorf("draft has %q", got)
		}
	}
}

// The request that makes a draft arrives only after the next one was sent.
func TestLateRequest_LeavesOneDraft(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "a"))
	c := newClient(t, repo, "").open()
	first := true
	c.remote.fault = func(m string) fault {
		if m == "Commit" && first {
			first = false
			return lateAsked
		}
		if m == "Commit" {
			c.remote.arrive()
		}
		return fine
	}
	c.write("a.txt", "ab")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.write("a.txt", "abc")
	c.flush()
	if got := repo.files(onlyDraft(t, repo))["a.txt"]; got != "abc" {
		t.Errorf("draft has %q", got)
	}
}

func TestDraftGone(t *testing.T) {
	start := map[string]string{"a.txt": "a", "del.txt": "d", "b.txt": "b"}
	draft := map[string]string{"a.txt": "A", "new.txt": "n", "b.txt": "b"}
	setup := func(t *testing.T) (*fakeRepo, *client, string) {
		repo := newFakeRepo(start)
		c := newClient(t, repo, "").open()
		c.write("a.txt", "A")
		c.write("new.txt", "n")
		c.remove("del.txt")
		c.flush()
		return repo, c, onlyDraft(t, repo)
	}
	t.Run("discarded elsewhere", func(t *testing.T) {
		repo, c, d := setup(t)
		delete(repo.drafts, d)
		c.pull()
		same(t, "folder", c.files(), draft)
		s := c.e.Status()
		if s.Draft != "" || !errors.Is(s.Err, ErrDraftGone) || len(s.Waiting) != 3 || s.sendable != 0 {
			t.Fatalf("status = %+v", s)
		}
		c.open()
		if s := c.e.Status(); s.sendable != 0 {
			t.Error("the hold does not survive a restart")
		}
		c.write("b.txt", "going on")
		_ = c.e.do(bg, PhaseSending, func(ctx context.Context) error { _ = c.e.scan(); return c.e.sendAll(ctx) })
		want := maps.Clone(draft)
		want["b.txt"] = "going on"
		same(t, "new draft", repo.files(onlyDraft(t, repo)), want)
		if onlyDraft(t, repo) == d {
			t.Error("the old name again")
		}
	})
	t.Run("discarded elsewhere with changes here", func(t *testing.T) {
		repo, c, d := setup(t)
		delete(repo.drafts, d)
		c.write("b.txt", "unsent")
		c.flush()
		want := maps.Clone(draft)
		want["b.txt"] = "unsent"
		same(t, "new draft", repo.files(onlyDraft(t, repo)), want)
	})
	t.Run("published elsewhere", func(t *testing.T) {
		repo, c, d := setup(t)
		if a, err := repo.publish(d, repo.drafts[d]); err != nil || a.Status != Published {
			t.Fatal(a, err)
		}
		repo.push("", one("b.txt", "main goes on"))
		c.pull()
		want := maps.Clone(draft)
		want["b.txt"] = "main goes on"
		same(t, "folder", c.files(), want)
		if s := c.e.Status(); s.Err != nil || !s.Saved() || len(repo.drafts) != 0 {
			t.Errorf("status = %+v", s)
		}
	})
	t.Run("published with another choice", func(t *testing.T) {
		repo, c, d := setup(t)
		repo.push(d, one("a.txt", "chosen by somebody else"))
		if a, err := repo.publish(d, repo.drafts[d]); err != nil || a.Status != Published {
			t.Fatal(a, err)
		}
		c.pull()
		if s := c.e.Status(); c.files()["a.txt"] != "chosen by somebody else" || !s.Saved() {
			t.Errorf("a.txt = %q, status = %+v", c.files()["a.txt"], s)
		}
	})
	t.Run("discarded while main took the same file elsewhere", func(t *testing.T) {
		repo, c, d := setup(t)
		repo.push("", map[string]string{"a.txt": "main's", "new.txt": "main's", "del.txt": "main's"})
		delete(repo.drafts, d)
		c.pull()
		if s := c.e.Status(); len(s.Conflicts) != 3 || c.files()["a.txt"] != "A" {
			t.Errorf("a.txt = %q, status = %+v", c.files()["a.txt"], s)
		}
	})
	t.Run("only in trouble", func(t *testing.T) {
		_, c, _ := setup(t)
		c.remote.err = &RemoteError{Op: "git.ls", Kind: ErrDraftGone}
		if c.e.Pull(bg) == nil || c.e.Status().Draft == "" {
			t.Error("one answer was enough to give up the draft")
		}
	})
}

func TestPublish(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": lines, "b.txt": "b", "c.txt": "c", "gone.txt": "g", "out/x": lines})
	c := newClient(t, repo, "").open()
	if err := c.e.Publish(bg, ""); !errors.Is(err, ErrNothingToPublish) {
		t.Fatalf("Publish without a draft = %v", err)
	}
	c.write("a.txt", "ONE\n"+lines[4:])
	c.write("b.txt", "mine")
	c.write("c.txt", "mine")
	c.remove("gone.txt")
	c.flush()
	repo.push("", map[string]string{"a.txt": lines + "eight\n", "b.txt": "main's", "c.txt": "main's", "gone.txt": "g2", "d.txt": "new in main"})
	var unsent *UnsentError
	if err := c.e.Publish(bg, "m"); !errors.As(err, &unsent) || len(unsent.Files) != 3 {
		t.Fatalf("Publish = %v", err)
	}
	s := c.e.Status()
	if len(s.Conflicts) != 3 || !s.Conflicts[0].Main || !s.Saved() {
		t.Fatalf("status = %+v", s)
	}
	for p, side := range map[string]Side{"b.txt": Mine, "c.txt": Theirs, "gone.txt": Mine} {
		if err := c.resolve(p, side); err != nil {
			t.Fatal(err)
		}
	}
	c.open() // the picks survive
	if err := c.e.Publish(bg, "m"); err != nil {
		t.Fatalf("Publish = %v", err)
	}
	want := map[string]string{"a.txt": "ONE\n" + lines[4:] + "eight\n", "b.txt": "mine", "c.txt": "main's", "d.txt": "new in main", "out/x": lines}
	same(t, "main", repo.files(""), want)
	same(t, "folder", c.files(), want)
	if s := c.e.Status(); s.Draft != "" || !s.Saved() || len(repo.drafts) != 0 {
		t.Errorf("status = %+v, drafts %v", s, repo.drafts)
	}
}

func TestPublish_LostAnswer(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "a"))
	c := newClient(t, repo, "").open()
	c.write("a.txt", "b")
	c.remote.fault = func(m string) fault {
		if m == "Publish" {
			return lostAnswer
		}
		return fine
	}
	if err := c.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.pull()
	if s := c.e.Status(); s.Draft != "" || !s.Saved() || s.Err != nil || len(s.Conflicts) > 0 {
		t.Errorf("status = %+v", s)
	}
	same(t, "main", repo.files(""), one("a.txt", "b"))
}

func TestSwitchAndDiscard(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": "a", ".gitignore": "*.local\n"})
	c := newClient(t, repo, "").open()
	c.write("a.txt", "first")
	c.write("only.txt", "in the first")
	c.write("x.local", "stays here")
	c.flush()
	first := onlyDraft(t, repo)
	if ig := c.e.Status().Ignored; len(ig) != 1 || ig[0] != "x.local" {
		t.Errorf("Ignored = %v", ig)
	}
	c.write("a.txt", "unsent")
	if err := c.e.SwitchDraft(bg, "nope"); !errors.Is(err, ErrDraftGone) || c.e.Status().Draft != first {
		t.Fatalf("switch to no draft: %v", err)
	}
	c.busy["a.txt"] = true
	var busy *BusyError
	if err := c.e.SwitchDraft(bg, ""); !errors.As(err, &busy) {
		t.Fatalf("switch while busy: %v", err)
	}
	delete(c.busy, "a.txt")
	if err := c.e.SwitchDraft(bg, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "folder", c.files(), map[string]string{"a.txt": "a", ".gitignore": "*.local\n", "x.local": "stays here"})
	if repo.files(first)["a.txt"] != "unsent" {
		t.Error("switching dropped a change")
	}
	if err := c.e.SwitchDraft(bg, first); err != nil {
		t.Fatal(err)
	}
	c.write("a.txt", "given up")
	c.write("new.txt", "given up")
	// A save after the call began is not given up.
	c.remote.during = func(m string) {
		if m == "DeleteDraft" {
			c.write("late.txt", "late")
		}
	}
	if err := c.discard(); err != nil {
		t.Fatal(err)
	}
	same(t, "folder", c.files(), map[string]string{"a.txt": "a", ".gitignore": "*.local\n", "x.local": "stays here", "late.txt": "late"})
	if len(repo.drafts) != 0 {
		t.Errorf("drafts = %v", repo.drafts)
	}
}

// The draft was deleted and then the network went: what is saved before the main
// version is back is a change like any other.
func TestDiscard_SavedBeforeTheRestCame(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": lines, "b.txt": "b"})
	c := newClient(t, repo, "").open()
	c.write("a.txt", "ONE\n"+lines[4:])
	c.write("b.txt", "given up")
	c.flush()
	c.remote.fault = func(m string) fault {
		if m == "List" && repo.calls["DeleteDraft"] > 0 {
			return lostAsked
		}
		return fine
	}
	if err := c.discard(); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.write("a.txt", "ONE\n"+lines[4:]+"eight\n")
	if err := c.e.Flush(bg); err == nil || c.e.Status().Saved() {
		t.Fatalf("Flush = %v, %+v", err, c.e.Status())
	}
	c.remote.fault = nil
	c.flush()
	want := map[string]string{"a.txt": lines + "eight\n", "b.txt": "b"}
	same(t, "folder", c.files(), want)
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
}

func TestLostFolder(t *testing.T) {
	start := map[string]string{}
	for i := range 30 {
		start["dir/f"+string(rune('a'+i))] = string(rune('a' + i))
	}
	repo := newFakeRepo(start)
	c := newClient(t, repo, "").open()
	for _, how := range []string{"removed", "emptied"} {
		c.close()
		if err := os.RemoveAll(c.cfg.Root); err != nil {
			t.Fatal(err)
		}
		if how == "emptied" {
			if err := os.Mkdir(c.cfg.Root, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		c.open()
		c.flush()
		same(t, how, c.files(), start)
	}
	if len(repo.drafts) != 0 {
		t.Fatal("a lost folder was sent as deletions")
	}
	// While it is open, and only most of it: the person is asked.
	for i := range 20 {
		c.remove("dir/f" + string(rune('a'+i)))
	}
	c.write("other", "goes")
	if err := c.e.Flush(bg); err == nil {
		t.Fatal("20 of 30 files vanished without a question")
	}
	if n := len(c.e.Status().Missing); n != 20 {
		t.Fatalf("Missing = %d", n)
	}
	if err := c.e.ResolveMissing(bg, c.e.Status().Missing, false); err != nil {
		t.Fatal(err)
	}
	if len(c.files()) != 31 {
		t.Fatalf("%d files after loading them again", len(c.files()))
	}
	for i := range 20 {
		c.remove("dir/f" + string(rune('a'+i)))
	}
	_ = c.e.Flush(bg)
	if err := c.e.ResolveMissing(bg, c.e.Status().Missing, true); err != nil {
		t.Fatal(err)
	}
	if n := len(repo.files(onlyDraft(t, repo))); n != 11 {
		t.Errorf("%d files in the draft after confirming", n)
	}
	// Files that are gone at one moment and elsewhere at the next were moved.
	moved := c.files()
	for p := range moved {
		c.remove(p)
	}
	if err := c.e.Flush(bg); err == nil || len(c.e.Status().Missing) != len(moved) {
		t.Fatalf("Flush = %v, Missing = %v", err, c.e.Status().Missing)
	}
	for p, s := range moved {
		c.write("dir/slowly/"+p, s)
	}
	c.flush()
	if n := len(repo.files(onlyDraft(t, repo))); n != 11 {
		t.Errorf("%d files in the draft after the move", n)
	}
	// A folder that was renamed asks nothing.
	if err := os.Rename(c.path("dir"), c.path("moved")); err != nil {
		t.Fatal(err)
	}
	c.flush()
}

func TestState(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": "a", "b.txt": "b"})
	c := newClient(t, repo, "").open()
	c.write("a.txt", "A")
	c.flush()
	d := onlyDraft(t, repo)
	c.write("b.txt", "unsent")
	c.close()

	other := *c
	other.cfg.Project = "x"
	if _, err := Open(bg, other.cfg); !errors.Is(err, ErrOtherProject) {
		t.Fatalf("another project's state: %v", err)
	}

	if err := os.WriteFile(c.cfg.State, []byte(`{"format":1,"dra`), 0o600); err != nil {
		t.Fatal(err)
	}
	c.remove("a.txt") // lost with the state's end, or deleted: nobody knows
	c.open()          // from the backup
	if _, err := Open(bg, c.cfg); !errors.Is(err, ErrAlreadyOpen) {
		t.Fatalf("opened twice: %v", err)
	}
	c.flush()
	if onlyDraft(t, repo) != d {
		t.Error("another draft")
	}
	same(t, "draft", repo.files(d), map[string]string{"a.txt": "A", "b.txt": "unsent"})

	// No state at all: nothing here or there is overwritten.
	c.write("b.txt", "again")
	c.close()
	if err := os.RemoveAll(filepath.Dir(c.cfg.State)); err != nil {
		t.Fatal(err)
	}
	c.cfg.Draft = d
	c.open()
	if s := c.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Path != "b.txt" || c.files()["b.txt"] != "again" {
		t.Errorf("status = %+v", s)
	}
}

func TestOffline(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "a"))
	c := newClient(t, repo, "")
	c.remote.err = &RemoteError{Op: "x", Kind: ErrOffline}
	if err := c.tryOpen(); !errors.Is(err, ErrOffline) {
		t.Fatalf("a first Open offline = %v", err)
	}
	c.remote.err = nil
	c.open()
	c.remote.err = &RemoteError{Op: "x", Kind: ErrOffline}
	c.open() // it was loaded before
	c.write("a.txt", "written offline")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	s := c.e.Status()
	if !errors.Is(s.Err, ErrOffline) || s.Retry.IsZero() || len(s.Waiting) != 1 {
		t.Errorf("status = %+v", s)
	}
	c.open()
	c.remote.err = nil
	c.flush()
	if got := repo.files(onlyDraft(t, repo))["a.txt"]; got != "written offline" {
		t.Errorf("draft has %q", got)
	}
}

func TestUnsafeNames(t *testing.T) {
	repo := newFakeRepo(map[string]string{"ok": "1", "../out": "x", "/abs": "x", "a/../../out": "x", ".git/config": "x",
		"sub/.GIT/hooks/x": "x", "a\\..\\b": "x", "a//b": "x", "./c": "x", ".DS_Store": "x", "p/.modelemit-12": "x"})
	c := newClient(t, repo, "").open()
	same(t, "folder", c.files(), one("ok", "1"))
	if entries, _ := os.ReadDir(filepath.Dir(c.cfg.Root)); len(entries) != 2 {
		t.Errorf("beside the folder: %v", entries)
	}
	if n := len(c.e.Status().NotLoaded); n != 8 {
		t.Errorf("NotLoaded = %+v", c.e.Status().NotLoaded)
	}
	c.write(".DS_Store", "local")
	c.write("x/.atomicfile-1", "local")
	c.write("ok", "2")
	c.flush()
	got := repo.files(onlyDraft(t, repo))
	if got["../out"] != "x" || got[".DS_Store"] != "x" || got["ok"] != "2" || len(got) != 11 {
		t.Errorf("draft = %v", got)
	}
}

// A link that leads out of the folder is not followed, in either direction.
func TestLinks(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "1", "dir/f": "1"})
	c := newClient(t, repo, "").open()
	outside := t.TempDir()
	if err := os.RemoveAll(c.path("dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, c.path("dir")); err != nil {
		t.Skip(err)
	}
	repo.push("", map[string]string{"dir/f": "2", "dir/g": "2", "a": "2"})
	_ = c.e.Pull(bg)
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("written through the link: %v", entries)
	}
	if err := c.e.Flush(bg); err == nil || len(repo.drafts) != 0 {
		t.Errorf("Flush = %v, drafts %v", err, repo.drafts)
	}
	if c.files()["a"] != "2" {
		t.Error("the other file did not come")
	}
}

func TestLargeFiles(t *testing.T) {
	big := strings.Repeat("x", 5000)
	repo := newFakeRepo(map[string]string{"big": big, "server-says": strings.Repeat("y", 900), "a": "a"})
	repo.tooBig = 800
	c := newClient(t, repo, "")
	c.cfg.MaxFile, c.cfg.MaxSend = 1000, 2000+3*600
	c.open()
	same(t, "folder", c.files(), one("a", "a"))
	if n := len(c.e.Status().NotLoaded); n != 2 {
		t.Errorf("NotLoaded = %v", c.e.Status().NotLoaded)
	}
	// Seven files that need several commits, and one no commit can take.
	for _, p := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		c.write(p, strings.Repeat(p, 400))
	}
	c.write("huge", big)
	c.remove("a")
	var unsent *UnsentError
	if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != "huge" {
		t.Fatalf("Flush = %v", err)
	}
	if u := c.e.Status().Unsendable; len(u) != 1 || u[0].Path != "huge" {
		t.Errorf("Unsendable = %v", u)
	}
	c.cfg.MaxSend = 1 << 20 // one commit could take it, but nobody would load it again
	c.open()
	if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != "huge" {
		t.Fatalf("Flush = %v", err)
	}
	got := repo.files(onlyDraft(t, repo))
	if len(got) != 9 || got["big"] != big || repo.calls["Commit"] < 3 {
		t.Errorf("%d files in the draft after %d commits", len(got), repo.calls["Commit"])
	}
	c.remove("huge")
	// One's own file under the name of one that was not loaded is a conflict.
	c.write("big", "small")
	if err := c.e.Flush(bg); err == nil || len(c.e.Status().Conflicts) != 1 {
		t.Fatalf("Flush = %v, %+v", err, c.e.Status())
	}
	if err := c.resolve("big", Mine); err != nil {
		t.Fatal(err)
	}
	if got := repo.files(onlyDraft(t, repo))["big"]; got != "small" {
		t.Errorf("big = %q", got)
	}
}

// A server that takes less than MaxSend gets less, and is not asked again and again
// for what it can never take.
func TestServerTakesLess(t *testing.T) {
	repo := newFakeRepo(one("z", "z"))
	repo.most = 1000
	c := newClient(t, repo, "").open()
	for _, p := range []string{"1", "2", "3", "4", "5"} {
		c.write(p, strings.Repeat(p, 400))
	}
	c.write("huge", strings.Repeat("x", 1001))
	var unsent *UnsentError
	if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != "huge" {
		t.Fatalf("Flush = %v", err)
	}
	if n := len(repo.files(onlyDraft(t, repo))); n != 6 {
		t.Errorf("%d files in the draft", n)
	}
	calls := repo.calls["Commit"]
	_ = c.e.do(bg, PhaseSending, c.e.sendAll) // as Run does; Flush is the person's wish to try again
	if u := c.e.Status().Unsendable; repo.calls["Commit"] != calls || len(u) != 1 || u[0].Path != "huge" {
		t.Errorf("sent again; Unsendable = %v", u)
	}
	c.write("huge", "small now")
	c.flush()
}

func TestManyFiles(t *testing.T) {
	repo := newFakeRepo(one("a", "a"))
	c := newClient(t, repo, "").open()
	for i := range 2*partFiles + 1 {
		c.write(fmt.Sprintf("d/%d", i), fmt.Sprint(i))
	}
	c.flush()
	if n := len(repo.files(onlyDraft(t, repo))); n != 2*partFiles+2 || repo.calls["Commit"] != 3 {
		t.Errorf("%d files in the draft after %d commits", n, repo.calls["Commit"])
	}
}

func TestFileAndFolderOfOneName(t *testing.T) {
	repo := newFakeRepo(map[string]string{"x": "file", "d/f": "in d", "k": "k"})
	c := newClient(t, repo, "").open()
	// Swapped here: x becomes a folder, d a file.
	c.remove("x")
	c.write("x/f", "in x")
	c.remove("d/f")
	c.remove("d")
	c.write("d", "file")
	c.flush()
	want := map[string]string{"x/f": "in x", "d": "file", "k": "k"}
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
	// And taken over by somebody else.
	b := newClient(t, repo, "").open()
	if err := b.e.SwitchDraft(bg, onlyDraft(t, repo)); err != nil {
		t.Fatal(err)
	}
	same(t, "other", b.files(), want)
	// A folder there where there is a new file here: both stay.
	b.write("n", "mine")
	repo.push(onlyDraft(t, repo), one("n/deep", "theirs"))
	if err := b.e.Flush(bg); err == nil {
		t.Error("Flush says all is sent")
	}
	if s := b.e.Status(); len(s.Unsendable) != 1 || b.files()["n"] != "mine" {
		t.Errorf("status = %+v", s)
	}
}

// The repository stores other bytes than were sent (line ends by a rule).
func TestServerNormalises(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "a\n"))
	repo.norm = func(_ string, b []byte) []byte { return []byte(strings.ReplaceAll(string(b), "\r\n", "\n")) }
	c := newClient(t, repo, "").open()
	c.write("a.txt", "b\r\n")
	c.flush()
	c.pull()
	n := repo.calls["Commit"]
	c.flush()
	if repo.calls["Commit"] != n || c.files()["a.txt"] != "b\r\n" {
		t.Errorf("%d commits, file %q", repo.calls["Commit"], c.files()["a.txt"])
	}
	repo.push(onlyDraft(t, repo), one("a.txt", "c\n"))
	c.pull()
	if c.files()["a.txt"] != "c\n" {
		t.Errorf("file %q", c.files()["a.txt"])
	}
}

func TestRefusedFileKeepsNoOtherBack(t *testing.T) {
	repo := newFakeRepo(one("a", "a"))
	c := newClient(t, repo, "").open()
	c.remote.fault = func(m string) fault {
		c.remote.err = nil
		if m == "Commit" {
			if v, _ := c.e.disk.version("sec ret.x"); v != "" && c.e.refused["sec ret.x "+v] == "" {
				c.remote.err = &RemoteError{Op: "git.commit", Kind: ErrRefused,
					Message: "The following paths are ignored by one of your .gitignore files:\nsec ret.x\nhint: (nothing was saved)"}
			}
		}
		return fine
	}
	c.write("sec ret.x", "s")
	c.write("ret.x", "not that one")
	if err := c.e.Flush(bg); err == nil {
		t.Error("Flush says all is sent")
	}
	same(t, "draft", repo.files(onlyDraft(t, repo)), map[string]string{"a": "a", "ret.x": "not that one"})
}

// The loop sends what it is told of and finds what it is not told of, and a
// file somebody is in the middle of writing waits until they are done.
func TestRun(t *testing.T) {
	repo := newFakeRepo(one("a.txt", lines))
	c := newClient(t, repo, "")
	c.cfg.Settle, c.cfg.Debounce = 60*time.Millisecond, 20*time.Millisecond
	c.cfg.ScanEvery, c.cfg.PullEvery, c.cfg.RetryMin = 30*time.Millisecond, 50*time.Millisecond, 10*time.Millisecond
	c.open()
	ctx, cancel := context.WithCancel(bg)
	done := make(chan bool)
	go func() { c.e.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	until := func(what string, ok func() bool) {
		t.Helper()
		testwait.Until(t, 10*time.Second, what, ok)
	}
	draft := func() map[string]string { return repo.files(c.e.Status().Draft) }
	c.write("told", "x")
	c.e.NotifyChanged()
	until("told", func() bool { return draft()["told"] == "x" })
	c.write("untold", "x")
	until("untold", func() bool { return draft()["untold"] == "x" })

	f, err := os.Create(c.path("a.txt")) // empties it, as os.WriteFile does
	if err != nil {
		t.Fatal(err)
	}
	c.e.NotifyChanged()
	repo.push(c.e.Status().Draft, one("a.txt", "ZERO\n"+lines))
	testwait.Stays(t, 30*time.Millisecond, "a file that is being written", func() bool {
		return draft()["a.txt"] == "ZERO\n"+lines
	})
	if _, err := f.WriteString(lines + "eight\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	until("merged", func() bool { return draft()["a.txt"] == "ZERO\n"+lines+"eight\n" })
	repo.push(c.e.Status().Draft, one("theirs", "x"))
	until("pulled", func() bool { return c.files()["theirs"] == "x" })
}

// Two people save all the time while their engines run and others call in.
func TestRun_SavesAllTheTime(t *testing.T) {
	repo := newFakeRepo(one("shared.txt", "A\n\n\n\n\nB\n"))
	var wg sync.WaitGroup
	ctx, stop := context.WithCancel(bg)
	defer wg.Wait()
	defer stop()
	var cs []*client
	const saves = 60
	for _, name := range []string{"A", "B"} {
		c := newClient(t, repo, "")
		var disk sync.Mutex // the step Config.Swap asks for
		c.cfg.Swap = func(tmp, path string, old fs.FileInfo) (bool, error) {
			disk.Lock()
			defer disk.Unlock()
			return swapFile(tmp, path, old)
		}
		c.cfg.Busy = nil
		c.cfg.Settle, c.cfg.Debounce, c.cfg.RetryMin = 2*time.Millisecond, 3*time.Millisecond, time.Millisecond
		c.cfg.ScanEvery, c.cfg.PullEvery = 5*time.Millisecond, 7*time.Millisecond
		if len(cs) > 0 {
			c.cfg.Draft = cs[0].e.Status().Draft
		}
		c.open()
		if len(cs) == 0 {
			c.write("start", "")
			c.flush()
		}
		cs = append(cs, c)
		wg.Add(3)
		go func() { defer wg.Done(); c.e.Run(ctx) }()
		go func() { // a person
			defer wg.Done()
			pace := time.NewTicker(3 * time.Millisecond)
			defer pace.Stop()
			for i := range saves {
				<-pace.C
				disk.Lock()
				b, _ := os.ReadFile(c.path("shared.txt"))
				text := strings.Replace(string(b), name+"\n", fmt.Sprintf("%s\n%s%d\n", name, name, i), 1)
				tmp := c.path(".atomicfile-" + name)
				if os.WriteFile(tmp, []byte(text), 0o600) != nil || os.Rename(tmp, c.path("shared.txt")) != nil {
					t.Error("cannot write")
				}
				disk.Unlock()
				if i%3 == 0 {
					c.e.NotifyChanged()
				}
			}
		}()
		go func() { // the app
			defer wg.Done()
			pace := time.NewTicker(2 * time.Millisecond)
			defer pace.Stop()
			for i := range saves {
				<-pace.C
				c.e.SetVisible(i%5 != 0)
				_ = c.e.Status().Saved()
				if i%10 == 0 {
					_ = c.e.Flush(ctx)
				}
			}
			c.e.SetVisible(true)
		}()
	}
	got := ""
	testwait.Until(t, 20*time.Second, "both to be level", func() bool {
		if a, b := cs[0].e.Status(), cs[1].e.Status(); len(a.Conflicts)+len(b.Conflicts) > 0 {
			t.Fatalf("a conflict: %+v\n%+v", a, b)
		}
		got = repo.files(cs[0].e.Status().Draft)["shared.txt"]
		return strings.Contains(got, fmt.Sprintf("A%d\n", saves-1)) && strings.Contains(got, fmt.Sprintf("B%d\n", saves-1)) &&
			cs[0].files()["shared.txt"] == got && cs[1].files()["shared.txt"] == got
	})
	for i := range saves {
		for _, name := range []string{"A", "B"} {
			if strings.Count(got, fmt.Sprintf("%s%d\n", name, i)) != 1 {
				t.Errorf("save %s%d is there %d times", name, i, strings.Count(got, fmt.Sprintf("%s%d\n", name, i)))
			}
		}
	}
}

func TestProjectsAndDrafts(t *testing.T) {
	repo := newFakeRepo(map[string]string{"garnish.json": `{"name":"Root"}`, "apps/a/garnish.json": `{"name":" A "}`,
		"apps/b/garnish.json": "damaged", "../x/garnish.json": "{}", "apps/garnish.json.md": ""})
	r := fakeServer{repo}
	got, err := Projects(bg, r, "")
	want := []Project{{"", "Root"}, {"apps/a", "A"}, {"apps/b", "b"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Projects = %v, %v", got, err)
	}
	if _, err := Projects(bg, r, "nope"); !errors.Is(err, ErrDraftGone) {
		t.Errorf("err = %v", err)
	}
}
