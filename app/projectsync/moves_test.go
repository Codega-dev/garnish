package projectsync

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// move renames a file here, and puts text in it if that is not "".
func (c *client) move(from, to, text string) {
	c.t.Helper()
	b := c.files()[from]
	c.remove(from)
	_ = os.Remove(filepath.Dir(c.path(from))) // an empty folder in the way
	if text == "" {
		text = b
	}
	c.write(to, text)
}

// inDraft is a client on a draft that others are on too.
func inDraft(t *testing.T, files map[string]string) (*fakeRepo, *client, string) {
	repo := newFakeRepo(files)
	c := newClient(t, repo, "").open()
	c.write("start", "start")
	c.flush()
	d := onlyDraft(t, repo)
	repo.push(d, one("start", ""))
	c.pull()
	return repo, c, d
}

// A file moved to where the server cannot take it, because somebody made a file or a
// folder of that name. Then it stays there in its old place until the new one can go.
func TestMoveOntoAClash(t *testing.T) {
	for name, tc := range map[string]struct {
		start    map[string]string
		from, to string
		theirs   string
	}{
		"onto a folder":                   {map[string]string{"a": "text"}, "a", "x", "x/y"},
		"into a folder of its own name":   {map[string]string{"a": "text"}, "a", "x/a", "x"},
		"out of its folder, onto that":    {map[string]string{"x/a": "text"}, "x/a", "x", "x/y"},
		"where its folder becomes a file": {map[string]string{"d/a": "text"}, "d/a", "d", "d/y"},
	} {
		for _, text := range []string{"", "edited"} {
			t.Run(name+"/"+text, func(t *testing.T) {
				repo, c, d := inDraft(t, tc.start)
				c.move(tc.from, tc.to, text)
				repo.push(d, one(tc.theirs, "theirs"))
				var unsent *UnsentError
				if err := c.e.Flush(bg); !errors.As(err, &unsent) {
					t.Fatalf("Flush = %v", err)
				}
				want := maps.Clone(tc.start)
				want[tc.theirs] = "theirs"
				same(t, "draft", repo.files(d), want)
				if s := c.e.Status(); len(s.Unsendable) != 1 || s.Unsendable[0].Path != tc.to {
					t.Errorf("status %+v", s)
				}
				c.move(tc.to, "free", "")
				c.flush()
				if text == "" {
					text = "text"
				}
				same(t, "draft", repo.files(d), map[string]string{"free": text, tc.theirs: "theirs"})
				same(t, "here", c.files(), repo.files(d))
			})
		}
	}
}

// A removal that waits for a move is the one that makes room for a write: that one waits
// as well, and is not called unsendable.
func TestMoveOntoAClash_AndRoomIsWaitedFor(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"a": "moves", "f": "file", "g/in": "in g", "k": "k", "l": "l", "m": "m"})
	c.move("a", "x", "edited")
	c.remove("f")
	c.write("f/new", "new")
	c.remove("g/in")
	c.remove("g")
	c.write("g", "a file")
	repo.push(d, one("x/y", "theirs"))
	if err := c.e.Flush(bg); err == nil {
		t.Fatal("all is sent")
	}
	same(t, "draft", repo.files(d), map[string]string{"a": "moves", "f": "file", "g/in": "in g", "x/y": "theirs", "k": "k", "l": "l", "m": "m"})
	if s := c.e.Status(); len(s.Unsendable) != 1 || s.Unsendable[0].Path != "x" || len(s.Waiting) != 6 {
		t.Errorf("status %+v", s)
	}
	c.move("x", "z", "")
	c.flush()
	same(t, "draft", repo.files(d), map[string]string{"z": "edited", "f/new": "new", "g": "a file", "x/y": "theirs", "k": "k", "l": "l", "m": "m"})
}

// Files that are saved all the time go out one state behind. The removal of a moved file
// is not sent without its new place.
func TestTornSave_SendsNoRemoval(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"a": "moves", "f": "file"})
	c.move("a", "x", "")
	c.remove("f")
	c.write("f/new", "new") // needs the room of a removal
	c.write("k", "k")
	if err := c.e.scan(); err != nil {
		t.Fatal(err)
	}
	part := c.e.changes().send
	c.write("x", "moves on")
	if got, err := c.e.sendPart(bg, part, len(part), true, true); got != tornSave || err != nil {
		t.Fatalf("whole: %v, %v", got, err)
	}
	if got, err := c.e.sendPart(bg, part, len(part), true, false); got != Committed || err != nil {
		t.Fatalf("%v, %v", got, err)
	}
	same(t, "draft", repo.files(d), map[string]string{"a": "moves", "f": "file", "k": "k"})
	c.flush()
	same(t, "draft", repo.files(d), map[string]string{"x": "moves on", "f/new": "new", "k": "k"})
}

// A file is edited and moved to where a .gitignore keeps it from the server: nothing tells
// that it is the same. The person is asked before the server's copy goes.
func TestMoveToAnIgnoredPlace(t *testing.T) {
	start := map[string]string{".gitignore": "*.local\n", "a": "one", "b": "b", "c": "c"}
	for name, tc := range map[string]struct {
		do     func(*client)
		reopen bool
		asked  bool
	}{
		"edited and moved":         {func(c *client) { c.move("a", "a.local", "two") }, false, true},
		"while closed":             {func(c *client) { c.close(); c.move("a", "a.local", "two") }, true, true},
		"moved first, then edited": {func(c *client) { c.move("a", "a.local", ""); c.pull(); c.write("a.local", "two") }, false, true},
		"in two steps":             {func(c *client) { c.write("a.local", "two"); c.flush(); c.remove("a") }, false, true},
		"in two steps, reopened":   {func(c *client) { c.write("a.local", "two"); c.flush(); c.close(); c.remove("a") }, true, true},
		"the other way": {func(c *client) {
			c.failing("List")
			c.remove("a")
			_ = c.e.Pull(bg)
			c.write("a.local", "two")
			c.failing("")
		}, false, true},
		"by way of a new file": {func(c *client) {
			c.failing("List")
			c.move("a", "z", "two")
			_ = c.e.Pull(bg)
			c.e.disk.files["a"].since = time.Now().Add(-strayTime)
			c.failing("")
			c.move("z", "a.local", "")
		}, false, true},
		"by way of one that was sent and did not arrive": {func(c *client) {
			c.losing(lostAsked)
			c.move("a", "z", "two")
			_ = c.e.Flush(bg)
			c.failing("")
			c.move("z", "a.local", "")
		}, true, true},
		"only deleted":                {func(c *client) { c.remove("a") }, false, false},
		"moved elsewhere":             {func(c *client) { c.move("a", "z", ""); c.write("x.local", "x") }, false, false},
		"an ignored one goes as well": {func(c *client) { c.remove("a"); c.remove("old.local") }, false, false},
	} {
		for _, deleted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", name, deleted), func(t *testing.T) {
				repo := newFakeRepo(start)
				c := newClient(t, repo, "").open()
				c.write("old.local", "old")
				c.pull()
				c.e.strays["old.local"] = time.Now().Add(-strayTime)
				c.pull()
				tc.do(c)
				if tc.reopen {
					c.open()
				}
				err := c.e.Flush(bg)
				if missing := c.e.Status().Missing; !tc.asked {
					if err != nil || len(missing) > 0 || repo.files(onlyDraft(t, repo))["a"] != "" {
						t.Fatalf("Flush = %v, missing %v", err, missing)
					}
					return
				} else if err == nil || len(missing) != 1 || missing[0] != "a" || len(repo.drafts) > 0 {
					t.Fatalf("Flush = %v, missing %v, drafts %v", err, missing, repo.ids())
				}
				if why := err.Error(); !strings.Contains(why, "a.local") {
					t.Errorf("why = %q", why)
				}
				c.open()
				if err := c.e.ResolveMissing(bg, []string{"a"}, deleted); err != nil {
					t.Fatal(err)
				}
				c.flush()
				if deleted != (c.files()["a"] == "") || deleted && repo.files(onlyDraft(t, repo))["a"] != "" || !deleted && len(repo.drafts) > 0 {
					t.Errorf("here %v, drafts %v", c.files(), repo.ids())
				}
				if c.files()["a.local"] != "two" {
					t.Error("the ignored file is another")
				}
			})
		}
	}
}

// removedAgainstMain is a draft in which ann deleted n, and the main version changed it.
// She has said that it stays deleted, and her Publish is to carry that out.
func removedAgainstMain(t *testing.T) (*fakeRepo, *client, string) {
	repo := newFakeRepo(map[string]string{"n": "n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.remove("n")
	ann.flush()
	d := onlyDraft(t, repo)
	repo.push("", one("n", "main's"))
	if err := ann.e.Publish(bg, ""); err == nil {
		t.Fatal("published")
	}
	if err := ann.resolve("n", Mine); err != nil {
		t.Fatal(err)
	}
	return repo, ann, d
}

// Her merge never arrives, and bea settles the conflict by keeping the main version's
// file. That is the last word.
func TestRemovalAfterAMerge_OthersSettledIt(t *testing.T) {
	for _, f := range []fault{lostAsked, lateAsked} {
		repo, ann, d := removedAgainstMain(t)
		ann.losing(f)
		if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		bea := newClient(t, repo, "")
		bea.cfg.Draft = d
		bea.open()
		bea.write("k", "bea")
		if err := bea.e.Publish(bg, ""); err == nil {
			t.Fatal("published")
		}
		if err := bea.resolve("n", Theirs); err != nil {
			t.Fatal(err)
		}
		bea.remote.fault = func(m string) fault { // it is merged and not published
			if m == "Publish" && repo.files(d)["n"] != "" {
				return lostAsked
			}
			return fine
		}
		_ = bea.e.Publish(bg, "")
		want := map[string]string{"n": "main's", "k": "bea"}
		same(t, "draft", repo.files(d), want)
		ann.remote.arrive()
		ann.open()
		ann.flush()
		same(t, "draft", repo.files(d), want)
		same(t, "ann", ann.files(), want)
	}
}

// Her merge arrives, its answer does not, and she writes the file again: with the very
// content that the main version has.
func TestRemovalAfterAMerge_SheWroteItAgain(t *testing.T) {
	for name, lose := range afterTheMerge {
		for _, pulled := range []bool{false, true} {
			t.Run(fmt.Sprint(name, pulled), func(t *testing.T) {
				repo, ann, d := removedAgainstMain(t)
				ann.remote.fault = lose()
				if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
					t.Fatal(err)
				}
				ann.remote.fault = nil
				if repo.files(d)["n"] != "main's" {
					t.Fatal("the merge is not there")
				}
				if pulled {
					ann.pull()
					if ann.files()["n"] != "" {
						t.Error("the file that she removed came back")
					}
				}
				ann.write("n", "main's")
				ann.remote.during = func(string) {
					if repo.files(d)["n"] == "" {
						t.Error("what she wrote is removed")
					}
				}
				ann.flush()
				ann.pull()
				want := map[string]string{"n": "main's", "k": "k"}
				same(t, "draft", repo.files(d), want)
				same(t, "ann", ann.files(), want)
			})
		}
	}
}

// afterTheMerge are the ways in which a Publish that merges, and has to remove a file
// after that, stops between the two.
var afterTheMerge = map[string]func() func(string) fault{
	"the merge's answer is lost":    func() func(string) fault { return nth("Commit", 1, lostAnswer) },
	"the next look does not arrive": func() func(string) fault { return nth("List", 2, lostAsked) },
	"the removal does not arrive":   func() func(string) fault { return nth("Commit", 2, lostAsked) },
}

// nth is a fault of the nth call of method, and all after it.
func nth(method string, n int, f fault) func(string) fault {
	return func(m string) fault {
		if m == method {
			if n--; n <= 0 {
				return f
			}
		}
		return fine
	}
}

// Nobody interferes: then the removal is carried out, whatever answer is lost.
func TestRemovalAfterAMerge_IsCarriedOut(t *testing.T) {
	for lost := range 4 {
		repo, ann, _ := removedAgainstMain(t)
		n := 0
		ann.remote.fault = func(m string) fault {
			if m == "Commit" || m == "Publish" {
				if n++; n == lost {
					return lostAnswer
				}
			}
			return fine
		}
		for i := 0; ; i++ {
			err := ann.e.Publish(bg, "")
			if err == nil {
				break
			}
			if c := ann.e.Status().Conflicts; len(c) == 1 && c[0].Why == whyUnsure {
				err = errors.Join(ErrOffline, ann.resolve("n", Mine)) // git keeps no trace of such a merge
			}
			if !errors.Is(err, ErrOffline) || i == 5 {
				t.Fatalf("%d: %v", lost, err)
			}
			if i%2 == 0 {
				ann.open()
			}
		}
		same(t, fmt.Sprint("main ", lost), repo.files(""), map[string]string{"k": "k"})
		same(t, "ann", ann.files(), map[string]string{"k": "k"})
	}
}

// One side has a file where the other has a folder. No choice settles that, so the person
// is told what to do, and it works.
func TestPublish_FileAndFolderOfOneName(t *testing.T) {
	for name, tc := range map[string]struct{ ann, main, says string }{
		"the draft has the folder": {"x/y", "x", "main version has a file"},
		"the draft has the file":   {"x", "x/y", "main version has a folder"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo(map[string]string{"k": "k", "both": "1"})
			ann := newClient(t, repo, "").open()
			ann.write(tc.ann, "ann")
			ann.write("both", "2")
			ann.flush()
			repo.push("", map[string]string{tc.main: "main", "both": "3"})
			var unsent *UnsentError
			if err := ann.e.Publish(bg, ""); !errors.As(err, &unsent) || len(unsent.Files) != 2 {
				t.Fatalf("Publish = %v", err)
			}
			if c := ann.e.Status().Conflicts; len(c) != 1 || c[0].Path != "both" {
				t.Fatalf("conflicts %+v", c)
			}
			if err := ann.resolve("both", Theirs); err != nil {
				t.Fatal(err)
			}
			if err := ann.e.Publish(bg, ""); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != "x" || !strings.Contains(unsent.Files[0].Why, tc.says) {
				t.Fatalf("Publish = %v", err)
			}
			for _, side := range []Side{Mine, Theirs} {
				for _, p := range []string{"x", "x~HEAD", "x~draft"} {
					if err := ann.e.Resolve(bg, p, side, ""); !errors.Is(err, ErrNoConflict) {
						t.Errorf("Resolve(%s, %s) = %v", p, side, err)
					}
				}
			}
			ann.move(tc.ann, "z", "")
			if err := ann.e.Publish(bg, ""); err != nil {
				t.Fatal(err)
			}
			same(t, "main", repo.files(""), map[string]string{"k": "k", "both": "3", "z": "ann", tc.main: "main"})
		})
	}
}

// A file may have such a name itself.
func TestPublish_ATildeInTheName(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "a~HEAD": "1", "a~b": "1"})
	c := newClient(t, repo, "").open()
	c.write("a~HEAD", "2")
	c.remove("a~b")
	c.flush()
	repo.push("", map[string]string{"a~HEAD": "3", "a~b": "3"})
	if err := c.e.Publish(bg, ""); err == nil || len(c.e.Status().Conflicts) != 2 {
		t.Fatalf("Publish = %v, %+v", err, c.e.Status().Conflicts)
	}
	for _, p := range []string{"a~HEAD", "a~b"} {
		if err := c.resolve(p, Mine); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "main", repo.files(""), map[string]string{"a": "a", "a~HEAD": "2"})
}

// An empty folder, as is left when somebody moves the files out of it, does not keep a
// file of that name from arriving; one with a file in it does.
func TestEmptyFolderIsNotInTheWay(t *testing.T) {
	for _, kept := range []bool{false, true} {
		t.Run(fmt.Sprint(kept), func(t *testing.T) {
			repo := newFakeRepo(map[string]string{"k": "k"})
			c := newClient(t, repo, "").open()
			if err := os.MkdirAll(c.path("x/deep/er"), 0o755); err != nil {
				t.Fatal(err)
			}
			if kept {
				c.write("x/deep/a", "mine")
			}
			repo.push("", one("x", "theirs"))
			err := c.e.Pull(bg)
			want := map[string]string{"k": "k", "x": "theirs"}
			if kept {
				want = map[string]string{"k": "k", "x/deep/a": "mine"}
			}
			same(t, "folder", c.files(), want)
			if loaded := len(c.e.Status().NotLoaded) == 0; err != nil || loaded == kept {
				t.Fatalf("%v, %+v", err, c.e.Status())
			}
		})
	}
}

// Somebody publishes a file where the first commit of a new draft needs a folder, or the
// other way round. The server refuses that commit; the next look tells why.
func TestFirstCommitOntoAClash(t *testing.T) {
	for mine, theirs := range map[string]string{"x/a": "x", "x": "x/a"} {
		t.Run(mine, func(t *testing.T) {
			repo := newFakeRepo(map[string]string{"k": "k"})
			c := newClient(t, repo, "").open()
			c.write(mine, "mine")
			repo.push("", one(theirs, "theirs"))
			var unsent *UnsentError
			if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != mine ||
				!strings.Contains(unsent.Files[0].Why, "the server has a f") {
				t.Fatalf("Flush = %v", err)
			}
			c.move(mine, "y", "")
			c.flush()
			same(t, "draft", repo.files(onlyDraft(t, repo)), map[string]string{"k": "k", "y": "mine", theirs: "theirs"})
		})
	}
}

// A file is edited and moved, among more changes than one commit takes. Its new place is on
// the server before its old one is empty, wherever the sending stops.
func TestEditedMove_InSeveralParts(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"box/a": "a", "box/k": "k"})
	c.move("box/a", "z/a", "edited")
	for i := range 5 {
		c.write(fmt.Sprintf("box/n%d", i), "new")
	}
	c.e.partFiles = 2
	c.remote.during = func(method string) {
		if f := repo.files(d); f["box/a"] == "" && f["z/a"] == "" {
			t.Error("the draft has the file nowhere")
		}
	}
	c.flush()
	same(t, "draft", repo.files(d), c.files())
}

// Something else takes the old place at once, and needs it for a folder.
func TestEditedMove_ItsRoomIsTaken(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"box": "a", "k": "k", "l": "l"})
	c.move("box", "z", "edited")
	c.write("box/n", "new")
	c.write("k", "2")
	c.e.partFiles = 1
	c.remote.during = func(string) {
		if f := repo.files(d); f["box"] == "" && f["z"] == "" {
			t.Error("the draft has the file nowhere")
		}
	}
	c.flush()
	same(t, "draft", repo.files(d), c.files())
}

// A file is edited and takes the place of another one, which somebody else has changed.
func TestEditedMove_OntoAConflict(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"a": "a", "over": "o", "k": "k"})
	repo.push(d, one("over", "theirs"))
	c.move("a", "over", "edited")
	var unsent *UnsentError
	if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 2 {
		t.Errorf("Flush = %v", err)
	}
	same(t, "draft", repo.files(d), map[string]string{"a": "a", "over": "theirs", "k": "k"})
	if err := c.resolve("over", Mine); err != nil {
		t.Fatal(err)
	}
	c.flush()
	same(t, "draft", repo.files(d), map[string]string{"over": "edited", "k": "k"})
}

// A file is edited and moved, and nobody can read it in its new place for a while.
func TestEditedMove_Unreadable(t *testing.T) {
	for _, locked := range []string{"z/a", "z", "over"} {
		repo, c, d := inDraft(t, map[string]string{"a": "a", "k": "k", "over": "o"})
		to := "z/a"
		if locked == "over" {
			to = locked // a file that the server has
		}
		c.move("a", to, "edited")
		full := filepath.Join(c.cfg.Root, locked)
		if err := os.Chmod(full, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(full, 0o755) })
		if _, err := os.ReadFile(full); err == nil {
			t.Skip("everything can be read here")
		}
		c.write("k", "2")
		var unsent *UnsentError
		if err := c.e.Flush(bg); !errors.As(err, &unsent) {
			t.Errorf("Flush = %v", err)
		}
		same(t, "draft", repo.files(d), map[string]string{"a": "a", "k": "2", "over": "o"})
		if err := os.Chmod(full, 0o755); err != nil {
			t.Fatal(err)
		}
		c.flush()
		want := map[string]string{"k": "2", "over": "o"}
		want[to] = "edited"
		same(t, "draft", repo.files(d), want)
	}
}

// The same when something goes out of the new folder as well, so that the old one has its
// turn first.
func TestEditedMove_BothFoldersLoseAFile(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"box/a": "a", "box/k": "k", "z/old": "old", "k": "k", "l": "l"})
	c.move("box/a", "z/a", "edited")
	c.write("box/k", "2")
	c.remove("z/old")
	c.e.partFiles = 2
	c.remote.during = func(string) {
		if f := repo.files(d); f["box/a"] == "" && f["z/a"] == "" {
			t.Error("the draft has the file nowhere")
		}
	}
	c.flush()
	same(t, "draft", repo.files(d), c.files())
}

// Her merge is there and its removal is not yet, when bea changes the file.
func TestRemovalAfterAMerge_OthersWriteTheFile(t *testing.T) {
	for name, lose := range afterTheMerge {
		t.Run(name, func(t *testing.T) {
			repo, ann, d := removedAgainstMain(t)
			ann.remote.fault = lose()
			if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
				t.Fatal(err)
			}
			ann.remote.fault = nil
			repo.push(d, one("n", "bea's"))
			var unsent *UnsentError
			if err := ann.e.Flush(bg); errors.As(err, &unsent) {
				err = ann.resolve("n", Theirs) // git keeps no trace of such a merge, so she is asked
				if err != nil {
					t.Fatal(err)
				}
			}
			ann.flush()
			ann.pull()
			want := map[string]string{"n": "bea's", "k": "k"}
			same(t, "draft", repo.files(d), want)
			same(t, "ann", ann.files(), want)
		})
	}
}
