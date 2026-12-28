package projectsync

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// loseFiles removes every file and leaves the folder.
func (c *client) loseFiles() {
	c.t.Helper()
	for p := range c.files() {
		c.remove(p)
	}
}

func (c *client) loseFolder() {
	c.t.Helper()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		c.t.Fatal(err)
	}
}

// cutState leaves half of the state file, as a machine that stops may.
func (c *client) cutState() {
	c.t.Helper()
	raw, err := os.ReadFile(c.cfg.State)
	if err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(c.cfg.State, raw[:len(raw)/2], 0o600); err != nil {
		c.t.Fatal(err)
	}
}

// failing has every call of a method fail, "" for none.
func (c *client) failing(method string) {
	c.remote.fault = func(m string) fault {
		if m == method {
			return lostAsked
		}
		return fine
	}
}

// The folder is lost, the server is out of reach, and a file of an old name is
// made. Then the state file is damaged too. The one before it must know of the
// loss as well: else the new file is a change of the server's, which nobody here
// had seen. (TestRandomHistories/907)
func TestLostFolder_ThenTheState(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "theirs", "b": "b"})
	c := newClient(t, repo, "").open()
	c.close()
	c.loseFolder()
	c.failing("List")
	c.open()
	c.write("a", "mine")
	c.close()
	c.cutState()
	c.failing("")
	c.open()
	_ = c.e.Flush(bg)
	if n := len(c.e.Status().Conflicts); n != 1 || len(repo.drafts) != 0 {
		t.Errorf("%d conflicts, %d drafts: the server's file was replaced unseen", n, len(repo.drafts))
	}
	same(t, "folder", c.files(), map[string]string{"a": "mine", "b": "b"})
}

// The same loss in all the ways it can happen, met by everything the engine does
// next. Whatever the order, no file on the server is replaced or deleted, as
// nobody here has seen it since, and what was made here stays.
func TestLostFolder_AnyOrder(t *testing.T) {
	const fresh = "made after the loss"
	write := func(c *client) { c.write("a", fresh) }
	offline := func(c *client) { c.failing("List"); c.open() }
	halfway := func(c *client) { c.failing("ReadMany"); _ = c.tryOpen(); c.failing("") }
	reopen := func(c *client) { c.failing(""); c.open() }
	// Out of reach too: else the files are back before the write, which is then a
	// change like any other.
	noticed := func(c *client) { c.failing("List"); _ = c.e.Flush(bg); c.failing("") }
	cut := func(c *client) { c.close(); c.cutState() }
	noState := func(c *client) {
		c.cfg.Draft = "d"
		c.close()
		if err := os.RemoveAll(strings.TrimSuffix(c.cfg.State, "/s.json")); err != nil {
			c.t.Fatal(err)
		}
	}
	ways := map[string][]func(*client){
		"closed, write":                           {(*client).close, (*client).loseFolder, offline, write},
		"closed, write, cut":                      {(*client).close, (*client).loseFolder, offline, write, cut, reopen},
		"closed, cut, write":                      {(*client).close, (*client).loseFolder, offline, cut, offline, write},
		"closed, cut, write, cut":                 {(*client).close, (*client).loseFolder, offline, cut, offline, write, cut, reopen},
		"cut, closed, write":                      {cut, (*client).loseFolder, offline, write},
		"cut, closed, write, cut":                 {cut, (*client).loseFolder, offline, write, cut, reopen},
		"closed, write before opening":            {(*client).close, (*client).loseFolder, write, reopen},
		"closed, write before opening, cut":       {(*client).close, (*client).loseFolder, write, cut, reopen},
		"closed, half loaded, write":              {(*client).close, (*client).loseFolder, halfway, write, reopen},
		"closed, half loaded, write, cut":         {(*client).close, (*client).loseFolder, halfway, write, cut, reopen},
		"closed, half loaded, closed again, cut":  {(*client).close, (*client).loseFolder, halfway, (*client).loseFolder, write, cut, reopen},
		"open, noticed, write":                    {(*client).loseFolder, noticed, write},
		"open, noticed, write, cut":               {(*client).loseFolder, noticed, write, cut, reopen},
		"open, noticed, write, closed":            {(*client).loseFolder, noticed, write, (*client).close, reopen},
		"open, write":                             {(*client).loseFolder, write},
		"open, write, closed":                     {(*client).loseFolder, write, (*client).close, reopen},
		"open, write, cut":                        {(*client).loseFolder, write, cut, reopen},
		"open, noticed, reopened, write, cut":     {(*client).loseFolder, noticed, (*client).close, offline, write, cut, reopen},
		"no state, write":                         {noState, (*client).loseFolder, write, reopen},
		"no state, half loaded, write, cut":       {noState, (*client).loseFolder, halfway, write, (*client).close, reopen},
		"answered, offline, write, cut":           {(*client).loseFolder, noticed, answerOffline, write, cut, reopen},
		"switched halfway, closed, write, cut":    {switchHalfway, (*client).close, (*client).loseFolder, offline, write, cut, reopen},
		"in a conflict, closed, write, cut":       {inConflict, (*client).close, (*client).loseFolder, offline, write, cut, reopen},
		"in a conflict, open, noticed, write":     {inConflict, (*client).loseFolder, noticed, write},
		"unsent, answer lost, closed, write, cut": {answerLost, (*client).close, (*client).loseFolder, offline, write, cut, reopen},
	}
	then := map[string]func(c *client, repo *fakeRepo){
		"open":    func(c *client, _ *fakeRepo) { c.open() },
		"pull":    func(c *client, _ *fakeRepo) { _ = c.e.Pull(bg) },
		"flush":   func(c *client, _ *fakeRepo) { _ = c.e.Flush(bg) },
		"publish": func(c *client, _ *fakeRepo) { _ = c.e.Publish(bg, "") },
		"switch":  func(c *client, _ *fakeRepo) { _ = c.e.SwitchDraft(bg, "") },
		"the draft is discarded elsewhere": func(c *client, repo *fakeRepo) {
			delete(repo.drafts, "d")
			_ = c.e.Pull(bg)
		},
		"others push": func(c *client, repo *fakeRepo) {
			repo.push("d", one("b", "theirs, newer"))
			_ = c.e.Pull(bg)
		},
	}
	sizes := []int{4, 30}
	if testing.Short() {
		sizes = sizes[:1]
	}
	for _, name := range slices.Sorted(maps.Keys(ways)) {
		// As much is lost, but it is the same folder.
		var events []func(*client)
		for _, event := range ways[name] {
			if reflect.ValueOf(event).Pointer() == reflect.ValueOf((*client).loseFolder).Pointer() {
				event = (*client).loseFiles
			}
			events = append(events, event)
		}
		ways[name+", the files only"] = events
	}
	for _, size := range sizes {
		for way, events := range ways {
			for next, op := range then {
				t.Run(fmt.Sprintf("%d files/%s/%s", size, way, next), func(t *testing.T) {
					t.Parallel()
					start := map[string]string{}
					for i := range size {
						start[fmt.Sprintf("dir/%d", i)] = fmt.Sprint("main's ", i)
					}
					repo := newFakeRepo(start)
					repo.drafts["d"] = repo.trunk
					repo.push("d", map[string]string{"a": "theirs", "b": "theirs too"})
					c := newClient(t, repo, "")
					c.cfg.Draft = "d"
					c.open()
					for _, event := range events {
						event(c)
					}
					c.failing("")
					want := repo.files("d")
					op(c, repo)
					if repo.drafts["d"] != "" && next == "others push" {
						want = repo.files("d")
					}
					// Go on for as long as anything goes out by itself.
					for range 3 {
						_ = c.e.Flush(bg)
					}
					if len(c.e.Status().Missing) > 0 {
						if err := c.e.ResolveMissing(bg, c.e.Status().Missing, false); err != nil && !errors.Is(err, ErrDraftGone) {
							t.Fatal(err)
						}
						_ = c.e.Flush(bg)
					}
					if got := c.files()["a"]; got != fresh {
						t.Errorf("a = %q here", got)
					}
					for _, id := range append(repo.ids(), "") {
						files := repo.files(id)
						for p, s := range want {
							if _, there := files[p]; !there && (id == "d" || start[p] != "") {
								t.Errorf("%q: %s is gone", id, p)
							} else if there && files[p] != s && !(id != "d" && p == "a") {
								t.Errorf("%q: %s = %q", id, p, files[p])
							}
						}
					}
				})
			}
		}
	}
}

// A file is made in the place of a lost one, and given up and deleted before the
// lost one is back: that is no deletion of the server's. (TestRandomLosses/20488)
func TestLostFolder_ItsPlaceIsEmptiedAgain(t *testing.T) {
	start := map[string]string{"a": "theirs", "b": "b"}
	repo := newFakeRepo(start)
	c := newClient(t, repo, "").open()
	c.loseFolder()
	c.failing("List")
	_ = c.e.Pull(bg)
	c.write("a", "mine")
	c.failing("")
	c.remote.during = func(string) { _ = os.Remove(c.path("a")) }
	if err := c.discard(); err != nil {
		t.Fatal(err)
	}
	c.remote.during = nil
	c.flush()
	same(t, "folder", c.files(), start)
	if len(repo.drafts) != 0 {
		t.Error("the server's file was deleted")
	}
}

// The only copy of a moved file is in the draft: the folder is lost, and then the draft is
// discarded. The main version keeps the file where it was; its removal belonged to the
// move. (TestRandomHistories/50163)
func TestLostFolder_ThenTheDraftOfAMove(t *testing.T) {
	start := map[string]string{"a": "moves", "b": "b", "c": "c"}
	repo := newFakeRepo(start)
	c := newClient(t, repo, "").open()
	if err := os.Rename(c.path("a"), c.path("to")); err != nil {
		t.Fatal(err)
	}
	c.flush()
	c.close()
	c.loseFolder()
	c.failing("List")
	c.open()
	delete(repo.drafts, onlyDraft(t, repo))
	c.failing("")
	c.open()
	c.write("c", "goes on")
	c.flush()
	want := map[string]string{"a": "moves", "b": "b", "c": "goes on"}
	same(t, "draft", repo.files(onlyDraft(t, repo)), want)
	same(t, "folder", c.files(), want)
}

// Flush on the main version, too, is done only when lost files are back.
func TestLostFolder_FlushLoadsIt(t *testing.T) {
	start := map[string]string{"a": "a", "b": "b"}
	c := newClient(t, newFakeRepo(start), "").open()
	c.loseFolder()
	c.flush()
	same(t, "folder", c.files(), start)
}

// A file moved to where the server has another one, which is a conflict. Until
// that is resolved the server keeps the file where it was: its only other copy is
// in this folder. (TestRandomLosses/20466)
//
// The same when a new file is in its old place, which replaces it there.
// (TestRandomLosses/61721) And when the file was edited after it moved.
// (TestRandomLosses/544)
func TestMoveOntoAConflict(t *testing.T) {
	for name, want := range map[string]map[string]string{
		"moved":              {"to": "moves", "b": "b"},
		"moved and replaced": {"to": "moves", "b": "b", "a": "new"},
		"moved and edited":   {"to": "moves on", "b": "b"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo(map[string]string{"a": "moves", "b": "b"})
			c := newClient(t, repo, "").open()
			repo.push("", one("to", "theirs"))
			if err := os.Rename(c.path("a"), c.path("to")); err != nil {
				t.Fatal(err)
			}
			if want["a"] != "" {
				c.write("a", want["a"])
			}
			if want["to"] != "moves" {
				c.write("to", want["to"])
			}
			var unsent *UnsentError
			if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 2 || len(repo.drafts) != 0 {
				t.Fatalf("Flush = %v, drafts %v", err, repo.drafts)
			}
			if err := c.resolve("to", Mine); err != nil {
				t.Fatal(err)
			}
			c.flush()
			same(t, "draft", repo.files(onlyDraft(t, repo)), want)
		})
	}
}

// answerOffline has the person say that the files were lost while the server is
// out of reach.
func answerOffline(c *client) {
	c.failing("List")
	_ = c.e.ResolveMissing(bg, c.e.Status().Missing, false)
}

func switchHalfway(c *client) {
	if err := c.e.SwitchDraft(bg, ""); err != nil {
		c.t.Fatal(err)
	}
	c.failing("ReadMany")
	_ = c.e.SwitchDraft(bg, "d")
	c.failing("")
}

// inConflict leaves b in a conflict.
func inConflict(c *client) {
	c.remote.to.(fakeServer).push("d", one("b", "theirs, changed"))
	c.write("b", "mine")
	c.pull()
	if len(c.e.Status().Conflicts) != 1 {
		c.t.Fatal("no conflict")
	}
}

// answerLost leaves a change of b sent without an answer.
func answerLost(c *client) {
	c.write("b", "sent from here")
	c.remote.fault = func(m string) fault {
		if m == "Commit" {
			return lostAnswer
		}
		return fine
	}
	_ = c.e.Flush(bg)
	c.failing("")
}
