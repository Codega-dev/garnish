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

// More files wait than one commit takes. A page that comes about where the commit
// is full goes out with its models and variants, before or after the cut.
func TestExclusive_IsNotCutByAFullCommit(t *testing.T) {
	save := []string{"pages/p/models/a.go", "pages/p/models/gone.go", "pages/p/page.go", "pages/p/variants.json"}
	for before := partFiles - len(save); before <= partFiles; before++ {
		repo := newFakeRepo(one("pages/p/models/gone.go", "package models"))
		c := newClient(t, repo, "").open()
		for i := range before {
			c.write(fmt.Sprintf("pages/a%03d/page.go", i), fmt.Sprintf("package a%d", i))
		}
		for i := range 3 {
			c.write(fmt.Sprintf("pages/z%d/page.go", i), fmt.Sprintf("package z%d", i))
		}
		err := c.e.Exclusive(func() error {
			for _, p := range save {
				c.write(p, "package p // new")
			}
			return os.Remove(c.path("pages/p/models/gone.go"))
		})
		if err != nil {
			t.Fatal(err)
		}
		c.flush()
		if n := repo.calls["Commit"]; n != 2 {
			t.Errorf("%d files before the page: %d commits", before, n)
		}
		for _, commit := range repo.commits {
			has := 0
			for _, p := range save {
				if there := commit.tree[p] != ""; there == (p != "pages/p/models/gone.go") {
					has++
				}
			}
			if has != 0 && has != len(save) {
				t.Errorf("%d files before the page: a commit has %d of its %d", before, has, len(save))
			}
		}
	}
}

// What a commit leaves for the next one must not be what it needs itself.
func TestFirstPart_KeepsTogether(t *testing.T) {
	big := int64(1 << 20)
	write := func(p, v string) change { return change{path: p, version: v, size: big} }
	for _, tc := range []struct {
		name string
		send []change
		want string // the paths of each part; it takes three files, removals are small
	}{
		{"pages of their own", []change{write("a/x", "1"), write("b/x", "2"), write("c/x", "3"), write("d/x", "4")}, "a/x b/x c/x, d/x"},
		{"a page and its model", []change{write("a/x", "1"), write("b/x", "2"), write("c/models/m", "3"), write("c/x", "4")}, "a/x b/x, c/models/m c/x"},
		{"a file that moved", []change{write("a/x", "1"), write("b/x", "2"), write("c/x", "3"), write("d/x", "4"), {path: "e/x", base: "4"}},
			"a/x b/x c/x, d/x e/x"},
		{"a file that moved, and another in its place", []change{{path: "a/x", version: "5", base: "4", size: big}, write("b/x", "2"), write("c/x", "3"), write("d/x", "4")},
			"a/x b/x d/x, c/x"},
		{"a file where a folder comes", []change{{path: "d", base: "9"}, write("a/x", "1"), write("b/x", "2"), write("d/e/x", "3"), write("d/x", "4")},
			"a/x b/x, d d/e/x d/x"},
		{"a folder where a file comes", []change{{path: "d/x", base: "9"}, write("a/x", "1"), write("b/x", "2"), write("c/x", "3"), write("d", "4")},
			"a/x b/x c/x, d/x d"},
		{"rules for what is new", []change{write("b/.gitignore", "1"), write("a/x", "2"), write("a/y", "3"), write("c/x", "4")},
			"b/.gitignore a/x a/y, c/x"},
		{"a page larger than a commit", []change{write("a/1", "1"), write("a/2", "2"), write("a/3", "3"), write("a/4", "4"), write("b/x", "5")},
			"a/1 a/2 a/3, a/4 b/x"},
		{"a file larger than a commit", []change{{path: "a/1", version: "1", size: 9 * big}, write("a/2", "2")}, "a/1, a/2"},
	} {
		var parts []string
		for send := tc.send; len(send) > 0; {
			part := firstPart(send, 3*wireSize(change{size: big})+3000, partFiles)
			var paths []string
			for _, c := range part {
				paths = append(paths, c.path)
			}
			parts = append(parts, strings.Join(paths, " "))
			send = slices.DeleteFunc(slices.Clone(send), func(c change) bool { return slices.Contains(paths, c.path) })
		}
		if got := strings.Join(parts, ", "); got != tc.want {
			t.Errorf("%s: %s; want %s", tc.name, got, tc.want)
		}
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

// What was saved a moment ago is not on the server: the app shows that, and sends it
// when the page is left before its time.
func TestNotifyChanged_ShowsAtOnce(t *testing.T) {
	repo := newFakeRepo(one("a.txt", "one"))
	c := newClient(t, repo, "")
	c.cfg.Debounce, c.cfg.ScanEvery, c.cfg.PullEvery, c.cfg.Busy = time.Hour, time.Hour, time.Hour, nil
	c.open()
	at := func() time.Time { c.e.disk.mu.Lock(); defer c.e.disk.mu.Unlock(); return c.e.disk.at }
	opened := at()
	ctx, cancel := context.WithCancel(bg)
	done := make(chan bool)
	go func() { c.e.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	testwait.Until(t, 10*time.Second, "the first look", func() bool { return at().After(opened) })
	c.write("a.txt", "two")
	c.e.NotifyChanged()
	testwait.Until(t, 10*time.Second, "a.txt waiting", func() bool { return !c.e.Status().Saved() })
	if len(repo.drafts) != 0 {
		t.Error("it was sent before its time")
	}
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
		got, _, err := Unsent(Config{Root: c.cfg.Root, State: c.cfg.State, Server: c.cfg.Server, Project: c.cfg.Project})
		if err != nil || !slices.Equal(got, files) || len(repo.calls) != calls {
			t.Errorf("Unsent = %q, %v; want %q", got, err, files)
		}
	}
	if _, _, err := Unsent(c.cfg); err != ErrAlreadyOpen {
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
