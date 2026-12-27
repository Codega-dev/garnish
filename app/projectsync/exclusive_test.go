package projectsync

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
)

// A page is several files. While Run looks at the folder all the time, every
// commit has all of one save or nothing of it.
func TestExclusive_IsSentAsOneSet(t *testing.T) {
	repo := newFakeRepo(one("x", "x"))
	c := newClient(t, repo, "")
	c.cfg.Settle, c.cfg.Debounce, c.cfg.ScanEvery = 8*time.Millisecond, time.Millisecond, time.Millisecond
	c.cfg.Busy = nil
	c.open()
	ctx, cancel := context.WithCancel(bg)
	done := make(chan bool)
	go func() { c.e.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	paths := []string{"page", "models/a", "models/b", "variants"}
	const saves = 15
	whole := func() bool {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		for _, commit := range repo.commits {
			for _, p := range paths[1:] {
				if commit.tree[p] != commit.tree[paths[0]] { // versions of the same text are equal
					return false
				}
			}
		}
		return true
	}
	for i := range saves {
		err := c.e.Exclusive(func() error {
			for _, p := range paths {
				c.write(p, fmt.Sprint(i))
				testwait.Stays(t, 3*time.Millisecond, "commits with one save each", whole) // a scan would come in between
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		c.e.NotifyChanged()
		if i%4 == 0 { // time to send it, or just not
			testwait.Stays(t, time.Duration(20+5*i)*time.Millisecond, "commits with one save each", whole)
		}
	}
	testwait.Until(t, 10*time.Second, "the last save is sent", func() bool {
		return repo.files(c.e.Status().Draft)["variants"] == fmt.Sprint(saves-1)
	})
	if !whole() {
		t.Error("a commit has parts of several saves")
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	sent := len(repo.commits)
	if sent < 3 {
		t.Errorf("only %d commits: nothing was tried", sent)
	}
}

// What fn has read is still there when it writes: the engine puts no file of the
// server's in between.
func TestExclusive_NothingIsReplacedMeanwhile(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "one"))
	c := newClient(t, repo, "").open()
	repo.push("", one("a.txt", "theirs"))
	pulled := make(chan error)
	err := c.e.Exclusive(func() error {
		before, _ := os.ReadFile(c.path("a.txt"))
		go func() { pulled <- c.e.Pull(bg) }()
		testwait.Stays(t, 50*time.Millisecond, "the file as it was", func() bool {
			now, _ := os.ReadFile(c.path("a.txt"))
			return string(now) == string(before)
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-pulled; err != nil {
		t.Fatal(err)
	}
	same(t, "folder", c.files(), one("a.txt", "theirs"))
}

func TestRefresh_AsksNowIfAnybodyLooks(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "one"))
	c := newClient(t, repo, "")
	c.cfg.PullEvery, c.cfg.Busy = time.Hour, nil
	c.open()
	text := func() string { b, _ := os.ReadFile(c.path("a.txt")); return string(b) }
	ctx, cancel := context.WithCancel(bg)
	done := make(chan bool)
	go func() { c.e.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	repo.push("", one("a.txt", "two"))
	c.e.Refresh()
	testwait.Until(t, 10*time.Second, "the change", func() bool { return text() == "two" })
	c.e.SetVisible(false)
	testwait.Until(t, 10*time.Second, "hidden", func() bool { return len(c.e.visible) == 0 })
	repo.push("", one("a.txt", "three"))
	c.e.Refresh()
	testwait.Stays(t, 50*time.Millisecond, "nobody looks", func() bool { return text() == "two" })
	c.e.SetVisible(true)
	testwait.Until(t, 10*time.Second, "coming back", func() bool { return text() == "three" })
}

func TestOpen_TellsHowFarItIs(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": strings.Repeat("a", 90), "b": strings.Repeat("b", 90), "c": "c"})
	repo.budget = 100
	c := newClient(t, repo, "")
	var seen []string
	c.cfg.OnStatus = func(s Status) { seen = append(seen, fmt.Sprintf("%s %d/%d", s.Phase, s.Loaded, s.ToLoad)) }
	c.open()
	if got := strings.Join(slices.Compact(seen), ", "); got != "opening 0/0, opening 2/3, opening 3/3, idle 0/0" {
		t.Errorf("told %s", got)
	}
}

func TestUnsent(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a.txt": "a", "b.txt": "b"})
	c := newClient(t, repo, "").open()
	want := func(files ...string) {
		t.Helper()
		calls := len(repo.calls)
		got, err := Unsent(Config{Root: c.cfg.Root, State: c.cfg.State, Server: c.cfg.Server, Project: c.cfg.Project})
		if err != nil || !slices.Equal(got, files) || len(repo.calls) != calls {
			t.Errorf("Unsent = %q, %v; want %q", got, err, files)
		}
	}
	if _, err := Unsent(c.cfg); err != ErrAlreadyOpen {
		t.Errorf("of an open project: %v", err)
	}
	c.close()
	want()
	c.write("new.txt", "n")
	c.remove("a.txt")
	want("a.txt", "new.txt")
	want("a.txt", "new.txt")
	c.open().flush()
	c.close()
	want()
}
