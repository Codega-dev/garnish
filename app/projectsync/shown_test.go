package projectsync

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// conflicted is a client whose file "a" is in conflict with what somebody else made of
// it in the draft that both are on.
func conflicted(t *testing.T) (*fakeRepo, *client, string) {
	repo := newFakeRepo(map[string]string{"a": "one", "b": "b"})
	c := newClient(t, repo, "").open()
	c.write("b", "b2")
	c.flush()
	d := onlyDraft(t, repo)
	c.write("a", "mine")
	repo.push(d, one("a", "theirs"))
	c.pull()
	return repo, c, d
}

// A choice counts for the versions the person was shown, and for no others.
func TestResolve_WhatWasShown(t *testing.T) {
	for name, tc := range map[string]struct {
		meanwhile func(*fakeRepo, *client, string)
		refused   bool
	}{
		"nothing":                   {func(*fakeRepo, *client, string) {}, false},
		"theirs changed":            {func(r *fakeRepo, c *client, d string) { r.push(d, one("a", "theirs, more")); c.pull() }, true},
		"theirs was deleted":        {func(r *fakeRepo, c *client, d string) { r.push(d, one("a", "")); c.pull() }, true},
		"mine changed":              {func(_ *fakeRepo, c *client, _ string) { c.write("a", "mine, more") }, true},
		"another file came":         {func(r *fakeRepo, c *client, d string) { r.push(d, one("z", "z")); c.pull() }, false},
		"theirs changed, not known": {func(r *fakeRepo, _ *client, d string) { r.push(d, one("a", "theirs, more")) }, false},
	} {
		for _, side := range []Side{Mine, Theirs} {
			t.Run(name+"/"+string(side), func(t *testing.T) {
				repo, c, d := conflicted(t)
				shown, err := c.e.Compare(bg, "a")
				if err != nil || string(shown.Mine) != "mine" || string(shown.Theirs) != "theirs" {
					t.Fatalf("Compare = %+v, %v", shown, err)
				}
				tc.meanwhile(repo, c, d)
				here, there := c.files()["a"], repo.files(d)["a"]
				err = c.e.Resolve(bg, "a", side, shown.Seen)
				if tc.refused {
					if !errors.Is(err, ErrChangedAgain) || c.files()["a"] != here || repo.files(d)["a"] != there {
						t.Fatalf("Resolve = %v, here %q, there %q", err, c.files()["a"], repo.files(d)["a"])
					}
					if s := c.e.Status(); s.Err != nil || len(s.Conflicts) != 1 {
						t.Fatalf("status %+v", s)
					}
					if err = c.resolve("a", side); err != nil {
						t.Fatal(err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if name == "theirs changed, not known" && side == Mine {
					// The engine finds out on the way: that is another conflict.
					if len(c.e.Status().Conflicts) != 1 || repo.files(d)["a"] != there {
						t.Fatalf("a version nobody saw was replaced: %+v, %q", c.e.Status(), repo.files(d))
					}
				}
			})
		}
	}
}

// The same between the draft and the main version.
func TestResolve_WhatWasShown_Main(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "one"})
	c := newClient(t, repo, "").open()
	c.write("a", "draft")
	c.flush()
	repo.push("", one("a", "main"))
	var unsent *UnsentError
	if err := c.e.Publish(bg, ""); !errors.As(err, &unsent) {
		t.Fatal(err)
	}
	shown, err := c.e.Compare(bg, "a")
	if err != nil {
		t.Fatal(err)
	}
	repo.push("", one("a", "main, more"))
	if err := c.e.Publish(bg, ""); !errors.As(err, &unsent) {
		t.Fatal(err)
	}
	if err := c.e.Resolve(bg, "a", Mine, shown.Seen); !errors.Is(err, ErrChangedAgain) {
		t.Fatalf("Resolve = %v", err)
	}
	if err := c.resolve("a", Mine); err != nil {
		t.Fatal(err)
	}
	if err := c.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "main", repo.files(""), one("a", "draft"))
}

// An answer about missing files is about those that were shown.
func TestResolveMissing_WhatWasShown(t *testing.T) {
	start := map[string]string{"left": "left", "later": "later"}
	for i := range 12 {
		start["f"+string(rune('a'+i))] = string(rune('a' + i))
	}
	repo := newFakeRepo(start)
	c := newClient(t, repo, "").open()
	for i := range 12 {
		c.remove("f" + string(rune('a'+i)))
	}
	c.pull()
	shown := c.e.Status().Missing
	if len(shown) != 12 {
		t.Fatalf("missing %v", shown)
	}
	if err := c.e.ResolveMissing(bg, shown[1:], true); err != nil {
		t.Fatal(err)
	}
	if m := c.e.Status().Missing; !slices.Equal(m, shown[:1]) {
		t.Errorf("still missing: %v, want %v", m, shown[:1])
	}
	same(t, "draft", repo.files(onlyDraft(t, repo)), map[string]string{"left": "left", "later": "later", "fa": "a"})
}

// A discard deletes the changes that were listed, and none that came after.
func TestDiscard_WhatWasShown(t *testing.T) {
	for name, tc := range map[string]struct {
		meanwhile func(*fakeRepo, *client, string)
		refused   bool
	}{
		"nothing":                      {func(*fakeRepo, *client, string) {}, false},
		"own changes were sent":        {func(_ *fakeRepo, c *client, _ string) { c.flush() }, false},
		"somebody committed":           {func(r *fakeRepo, _ *client, d string) { r.push(d, one("z", "z")) }, true},
		"somebody changed a file more": {func(r *fakeRepo, _ *client, d string) { r.push(d, one("a", "a3")) }, true},
		"another save":                 {func(_ *fakeRepo, c *client, _ string) { c.write("b", "b3") }, true},
		"somebody published it": {func(r *fakeRepo, _ *client, d string) {
			if _, err := r.publish(d, r.drafts[d]); err != nil {
				panic(err)
			}
		}, true},
		"somebody discarded it": {func(r *fakeRepo, _ *client, d string) { delete(r.drafts, d) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			start := map[string]string{"a": "a", "b": "b", "c": "c", "out/side": "x"}
			repo := newFakeRepo(start)
			c := newClient(t, repo, "").open()
			c.write("a", "a2")
			c.flush()
			d := onlyDraft(t, repo)
			repo.push(d, one("c", "c2"))
			c.pull()
			c.write("b", "b2")
			shown, err := c.e.PreviewDiscard(bg)
			if err != nil || shown.Draft != d || !slices.Equal(shown.Files, []string{"a", "b", "c"}) {
				t.Fatalf("PreviewDiscard = %+v, %v", shown, err)
			}
			tc.meanwhile(repo, c, d)
			here, there := c.files(), repo.files(d)
			err = c.e.DiscardDraft(bg, shown.Seen)
			if !tc.refused {
				if err != nil || len(repo.drafts) != 0 {
					t.Fatalf("DiscardDraft = %v, drafts %v", err, repo.drafts)
				}
				same(t, "folder", c.files(), start)
				return
			}
			if !errors.Is(err, ErrChangedAgain) {
				t.Fatalf("DiscardDraft = %v", err)
			}
			same(t, "draft", repo.files(d), there)
			if name != "somebody published it" {
				same(t, "folder", c.files(), here)
				if err := c.discard(); err != nil {
					t.Fatal(err)
				}
				same(t, "folder", c.files(), start)
			} else if c.files()["b"] != "b2" {
				t.Errorf("an unsent change is gone: %q", c.files())
			}
		})
	}
}

// Somebody commits while the request to delete is on its way.
func TestDiscard_CommitOnTheWay(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a"})
	c := newClient(t, repo, "").open()
	c.write("a", "a2")
	c.flush()
	d := onlyDraft(t, repo)
	c.remote.during = func(m string) {
		if m == "DeleteDraft" && repo.calls[m] == 0 {
			repo.push(d, one("z", "z"))
		}
	}
	if err := c.discard(); !errors.Is(err, ErrChangedAgain) {
		t.Fatalf("DiscardDraft = %v", err)
	}
	same(t, "draft", repo.files(d), map[string]string{"a": "a2", "z": "z"})
	same(t, "folder", c.files(), one("a", "a2"))
}

func TestDiscard_OldServer(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a"})
	repo.old = true
	c := newClient(t, repo, "").open()
	c.write("a", "a2")
	c.flush()
	if err := c.discard(); !errors.Is(err, ErrTooOld) || len(repo.drafts) != 1 || c.files()["a"] != "a2" {
		t.Fatalf("DiscardDraft = %v, drafts %v, folder %v", err, repo.drafts, c.files())
	}
}

// The content of a file that a .gitignore excludes is nowhere but in this folder: it is
// listed, and the file it was moved from is not removed from the server unasked.
func TestIgnored_OnlyCopy(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		repo := newFakeRepo(map[string]string{".gitignore": "*.local\n", "a": "the only copy", "b": "b"})
		c := newClient(t, repo, "").open()
		if err := os.Rename(c.path("a"), c.path("a.local")); err != nil {
			t.Fatal(err)
		}
		var unsent *UnsentError
		if err := c.e.Flush(bg); !errors.As(err, &unsent) || !strings.Contains(unsent.Error(), "a.local") || len(repo.drafts) != 0 {
			t.Fatalf("Flush = %v, drafts %v", err, repo.drafts)
		}
		if m := c.e.Status().Missing; !slices.Equal(m, []string{"a"}) {
			t.Fatalf("missing %v", m)
		}
		if err := c.e.ResolveMissing(bg, []string{"a"}, deleted); err != nil {
			t.Fatal(err)
		}
		c.flush()
		if deleted {
			same(t, "draft", repo.files(onlyDraft(t, repo)), map[string]string{".gitignore": "*.local\n", "b": "b"})
		} else if c.files()["a"] != "the only copy" || len(repo.drafts) != 0 {
			t.Fatalf("folder %v, drafts %v", c.files(), repo.drafts)
		}
		c.close()
		waiting, ignored, err := Unsent(c.cfg)
		if err != nil || len(waiting) != 0 || !slices.Equal(ignored, []string{"a.local"}) {
			t.Errorf("Unsent = %v, %v, %v", waiting, ignored, err)
		}
	}
}

// A draft was discarded, and meanwhile somebody made one of its changes in the main
// version and others to its other files: that is not a published draft.
func TestDraftGone_LooksPublished(t *testing.T) {
	for _, old := range []bool{false, true} {
		repo := newFakeRepo(map[string]string{"a": "a", "b": lines})
		repo.old = old
		c := newClient(t, repo, "").open()
		c.write("a", "a2")
		c.write("b", "MINE\n"+lines[4:])
		c.flush()
		repo.push("", map[string]string{"a": "a2", "b": lines + "theirs\n"})
		delete(repo.drafts, onlyDraft(t, repo))
		c.pull()
		want := map[string]string{"a": "a2", "b": "MINE\n" + lines[4:] + "theirs\n"}
		same(t, "folder", c.files(), want)
		if s := c.e.Status(); !errors.Is(s.Err, ErrDraftGone) || !slices.Equal(s.Waiting, []string{"b"}) {
			t.Errorf("old %v: status %+v", old, s)
		}
	}
}

// A published draft whose files others changed since comes back as they left it.
func TestDraftGone_PublishedAndChanged(t *testing.T) {
	for _, old := range []bool{false, true} {
		publishedAndChanged(t, old)
	}
}

func publishedAndChanged(t *testing.T, old bool) {
	repo := newFakeRepo(map[string]string{"a": lines, "b": "b"})
	repo.old = old
	c := newClient(t, repo, "").open()
	c.write("a", "MINE\n"+lines[4:])
	c.flush()
	d := onlyDraft(t, repo)
	repo.push(d, one("b", "b2")) // which this folder has not seen
	if _, err := repo.publish(d, repo.drafts[d]); err != nil {
		t.Fatal(err)
	}
	repo.push("", one("a", "ANOTHER\n"+lines[4:]))
	c.pull()
	same(t, "folder", c.files(), map[string]string{"a": "ANOTHER\n" + lines[4:], "b": "b2"})
	if s := c.e.Status(); !s.Saved() || s.Err != nil || len(s.Conflicts) != 0 {
		t.Errorf("status %+v", s)
	}
}

// The draft deleted a file outside the project that the main version changed, and the
// person keeps it deleted. The merge brings it back, and what takes it out again gets
// lost, or the answer to the merge does.
func TestPublish_KeepsADeletionOutside(t *testing.T) {
	for _, lost := range []struct {
		commit int
		how    fault
	}{{0, fine}, {1, lostAsked}, {1, lostAnswer}, {2, lostAsked}, {2, lostAnswer}} {
		repo := newFakeRepo(map[string]string{"app/a": "a", "out": "out"})
		c := newClient(t, repo, "app").open()
		c.write("app/a", "a2")
		c.flush()
		repo.push(onlyDraft(t, repo), one("out", ""))
		repo.push("", one("out", "changed"))
		c.pull()
		var unsent *UnsentError
		if err := c.e.Publish(bg, ""); !errors.As(err, &unsent) {
			t.Fatal(err)
		}
		if err := c.resolve("out", Mine); err != nil {
			t.Fatal(err)
		}
		n := 0
		c.remote.fault = func(m string) fault {
			if m == "Commit" {
				if n++; n == lost.commit {
					return lost.how
				}
			}
			return fine
		}
		err := c.e.Publish(bg, "")
		if lost.how != fine {
			if !errors.Is(err, ErrOffline) {
				t.Fatalf("%+v: Publish = %v", lost, err)
			}
			c.open()
			err = c.e.Publish(bg, "")
		}
		if err != nil {
			t.Fatalf("%+v: Publish = %v", lost, err)
		}
		same(t, "main", repo.files(""), one("app/a", "a2"))
	}
}

// After a merge that never arrived the person has the file again, with the very
// content of the main version: that is not what was to go.
func TestPublish_DeletedAndMadeAgain(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "b": "b"})
	c := newClient(t, repo, "").open()
	c.remove("a")
	c.flush()
	repo.push("", one("a", "changed"))
	var unsent *UnsentError
	if err := c.e.Publish(bg, ""); !errors.As(err, &unsent) {
		t.Fatal(err)
	}
	if err := c.resolve("a", Mine); err != nil {
		t.Fatal(err)
	}
	c.remote.fault = func(m string) fault {
		if m == "Commit" {
			return lostAsked
		}
		return fine
	}
	if err := c.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
		t.Fatalf("Publish = %v", err)
	}
	c.remote.fault = nil
	c.write("a", "changed")
	c.flush()
	c.flush()
	if err := c.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "main", repo.files(""), map[string]string{"a": "changed", "b": "b"})
	same(t, "the folder", c.files(), repo.files(""))
}

// Two files of one size and time that change places are two changes.
func TestScan_FilesChangePlaces(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "1", "b": "2"})
	c := newClient(t, repo, "")
	c.cfg.Settle = 1 // file times are trusted
	c.open()
	info, err := os.Stat(c.path("a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(c.path("b"), info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	c.pull()
	for _, move := range [][2]string{{"a", "t"}, {"b", "a"}, {"t", "b"}} {
		if err := os.Rename(c.path(move[0]), c.path(move[1])); err != nil {
			t.Fatal(err)
		}
	}
	c.flush()
	same(t, "draft", repo.files(onlyDraft(t, repo)), map[string]string{"a": "2", "b": "1"})
}

func TestMerge_KeyTwice(t *testing.T) {
	base := "{\n  \"a\": 1,\n  \"b\": [\n    {\"x\": 1}\n  ],\n  \"c\": 3\n}\n"
	mine := strings.Replace(base, "{\n", "{\n  \"new\": 1,\n", 1)
	theirs := strings.Replace(base, "\"c\": 3", "\"c\": 3,\n  \"new\": 2", 1)
	if got, why := Merge("x.json", []byte(base), []byte(mine), []byte(theirs)); why != whyBroken {
		t.Errorf("Merge = %q, %q", got, why)
	}
	// The same key at two levels, or in two objects of an array, is no such thing.
	theirs = strings.Replace(base, "{\"x\": 1}", "{\"x\": 1},\n    {\"x\": 2, \"new\": {\"new\": []}}", 1)
	if _, why := Merge("x.json", []byte(base), []byte(mine), []byte(theirs)); why != "" {
		t.Errorf("a good merge is refused: %s", why)
	}
	// A file that had it before is not held to it.
	if _, why := Merge("x.json", []byte(base), []byte(strings.Replace(mine, "\"a\"", "\"c\"", 1)), []byte(theirs)); why != "" {
		t.Errorf("a file with a key twice cannot be merged any more: %s", why)
	}
}

// A side that exists and cannot be shown is not taken for a deleted one.
func TestCompare_Hidden(t *testing.T) {
	big := strings.Repeat("x", 100)
	check := func(t *testing.T, c *client, mine, theirs bool) {
		t.Helper()
		got, err := c.e.Compare(bg, "a")
		if err != nil || got.Seen == "" {
			t.Fatalf("Compare = %+v, %v", got, err)
		}
		if got.MineHidden != mine || got.TheirsHidden != theirs || mine && got.Mine != nil || theirs && got.Theirs != nil {
			t.Fatalf("Compare = %+v, want hidden %v, %v", got, mine, theirs)
		}
	}
	for name, tc := range map[string]struct {
		theirs string
		prep   func(*fakeRepo)
		hidden bool
	}{
		"text":        {"theirs", func(*fakeRepo) {}, false},
		"deleted":     {"", func(*fakeRepo) {}, false},
		"empty":       {emptyFile, func(*fakeRepo) {}, false},
		"too large":   {big, func(r *fakeRepo) { r.tooBig = 50 }, true},
		"not there":   {"theirs", func(r *fakeRepo) { delete(r.blobs, Version([]byte("theirs"))) }, true},
		"only theirs": {big, func(*fakeRepo) {}, false},
	} {
		t.Run(name, func(t *testing.T) {
			repo, c, d := conflicted(t)
			repo.push(d, one("a", tc.theirs))
			c.pull()
			tc.prep(repo)
			check(t, c, false, tc.hidden)
			// It can be replaced all the same, once the person was told.
			if err := c.resolve("a", Mine); err != nil {
				t.Fatal(err)
			}
			if got := repo.files(d)["a"]; got != "mine" {
				t.Errorf("a = %q", got)
			}
		})
	}
	for _, large := range []Side{Mine, Theirs} {
		t.Run("main/"+string(large), func(t *testing.T) {
			text := map[Side]string{Mine: "draft", Theirs: "main"}
			text[large] = big
			repo := newFakeRepo(map[string]string{"a": "one"})
			c := newClient(t, repo, "").open()
			c.write("a", text[Mine])
			c.flush()
			repo.push("", one("a", text[Theirs]))
			repo.tooBig = 50
			if err := c.e.Publish(bg, ""); err == nil {
				t.Fatal("published")
			}
			check(t, c, large == Mine, large == Theirs)
		})
	}
}
