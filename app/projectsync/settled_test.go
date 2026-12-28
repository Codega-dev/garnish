package projectsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
)

// told are the files that c's engine says are only here, by all who are asked: the status,
// the open project and the closed one.
func (c *client) told() []string {
	c.t.Helper()
	open, _, err := c.e.Unsent()
	if err != nil && !errors.Is(err, ErrNotCompared) {
		c.t.Fatal(err)
	}
	c.close()
	closed, _, err2 := Unsent(c.cfg)
	if !slices.Equal(open, closed) || !errors.Is(err2, err) {
		c.t.Errorf("the open project says %v, %v and the closed one %v, %v", open, err, closed, err2)
	}
	c.open()
	return closed
}

// She makes a mistake, the server gets it and she does not know, and she takes it back.
// The file is what it was, and the draft is not: nobody says that all is saved until the
// server has the old text again.
func TestLostAnswer_ThenSheUndoesIt(t *testing.T) {
	start := map[string]string{"a": "a\n", "k": "k"}
	for _, first := range []bool{true, false} { // it makes the draft
		for file, was := range map[string]string{"a": "a\n", "n": ""} {
			for _, then := range []string{"flush", "switch", "pull", "offline", "restart"} {
				t.Run(fmt.Sprintf("makes the draft %v/%s/%s", first, file, then), func(t *testing.T) {
					repo := newFakeRepo(start)
					c := newClient(t, repo, "").open()
					if !first {
						c.write("k", "k2")
						c.flush()
					}
					c.losing(lostAnswer)
					c.write(file, "a mistake\n")
					if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
						t.Fatal(err)
					}
					d := onlyDraft(t, repo)
					if was == "" {
						c.remove(file)
					} else {
						c.write(file, was)
					}
					switch then {
					case "flush":
						c.flush()
					case "switch":
						repo.drafts["other"], repo.born["other"] = repo.trunk, repo.n
						if err := c.e.SwitchDraft(bg, "other"); err != nil {
							t.Fatal(err)
						}
					case "pull":
						c.pull()
						if s := c.e.Status(); !slices.Equal(s.Waiting, []string{file}) {
							t.Errorf("waiting = %v", s.Waiting)
						}
						c.flush()
					case "offline":
						c.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
						if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
							t.Fatal(err)
						}
						if s := c.e.Status(); s.Saved() {
							t.Error("the status says that all is saved")
						}
						if got := c.told(); !slices.Equal(got, []string{file}) {
							t.Errorf("only here: %v", got)
						}
						c.remote.err = nil
						c.flush()
					case "restart":
						c.open()
						c.flush()
					}
					if got := repo.files(d)[file]; got != was {
						t.Errorf("the draft has %q", got)
					}
					if s := c.e.Status(); !s.Saved() || len(c.told()) > 0 {
						t.Errorf("status %+v", s)
					}
				})
			}
		}
	}
}

// She takes back what never got there. "Waiting" ends with the first look at the server,
// and should the send arrive after all, it is undone.
func TestLostAnswer_ThatNeverArrived(t *testing.T) {
	for _, first := range []bool{true, false} {
		repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
		c := newClient(t, repo, "").open()
		if !first {
			c.write("k", "k2")
			c.flush()
		}
		c.losing(lateAsked)
		c.write("a", "a mistake\n")
		if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		c.write("a", "a\n")
		if err := c.e.Pull(bg); err != nil {
			t.Fatal(err)
		}
		if s := c.e.Status(); !s.Saved() {
			t.Errorf("first %v: waiting = %v", first, s.Waiting)
		}
		c.flush()
		if got := c.told(); len(got) > 0 {
			t.Errorf("first %v: only here: %v", first, got)
		}
		c.remote.arrive()
		d := onlyDraft(t, repo)
		if repo.files(d)["a"] != "a mistake\n" {
			t.Fatal("it did not arrive")
		}
		c.flush()
		if got := repo.files(d)["a"]; got != "a\n" {
			t.Errorf("first %v: the draft has %q", first, got)
		}
	}
}

// Nobody can tell whether the mistake that she took back had got there, and the server has
// another version now: she is asked, although her file is what it was.
func TestLostAnswer_UndoneAndNobodyKnows(t *testing.T) {
	for _, side := range []Side{Mine, Theirs} {
		repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
		repo.logs = 1
		c := newClient(t, repo, "").open()
		c.write("k", "k2")
		c.flush()
		d := onlyDraft(t, repo)
		c.losing(lostAsked)
		c.write("a", "a mistake\n")
		if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		repo.push(d, one("a", "a mistake\n")) // bea's own, word for word
		repo.push(d, one("a", "bea's\n"))
		c.write("a", "a\n")
		c.pull()
		s := c.e.Status()
		if len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyUnsure || !slices.Equal(s.Waiting, []string{"a"}) || c.files()["a"] != "a\n" {
			t.Fatalf("status %+v, here %v", s, c.files())
		}
		if err := c.resolve("a", side); err != nil {
			t.Fatal(err)
		}
		c.flush()
		want := map[Side]string{Mine: "a\n", Theirs: "bea's\n"}[side]
		if got := repo.files(d)["a"]; got != want || c.files()["a"] != want {
			t.Errorf("%s: the draft has %q, and she %q", side, got, c.files()["a"])
		}
	}
}

// All is on the server by the answers, and no listing has shown it: the copy is not to be
// erased, and the draft not to be left.
func TestUnsent_NotCompared(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	c := newClient(t, repo, "").open()
	check := func(what string, want error) {
		t.Helper()
		waiting, _, err := c.e.Unsent()
		c.close()
		waiting2, _, err2 := Unsent(c.cfg)
		if len(waiting)+len(waiting2) > 0 || !errors.Is(err, want) || !errors.Is(err2, want) {
			t.Errorf("%s: %v, %v; %v, %v", what, waiting, err, waiting2, err2)
		}
		c.open()
	}
	c.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
	check("a project that was only loaded", nil)
	c.remote.err = nil
	c.open()

	sent := false
	c.remote.fault = func(m string) fault {
		if sent {
			return lostAsked
		}
		sent = m == "Commit"
		return fine
	}
	c.write("a", "a2\n")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatalf("Flush = %v, and no listing showed it", err)
	}
	if err := c.e.SwitchDraft(bg, ""); !errors.Is(err, ErrOffline) || c.e.Status().Draft == "" {
		t.Errorf("SwitchDraft = %v, on %q", err, c.e.Status().Draft)
	}
	check("after a commit", ErrNotCompared)
	c.remote.fault = nil
	c.flush()
	check("after a listing", nil)

	// The older state file does not know what was sent after it.
	c.write("a", "a3\n")
	c.flush()
	c.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
	c.close()
	c.cutState()
	if _, _, err := Unsent(c.cfg); err == nil {
		t.Error("the older state passes for one that knows")
	}
}

// When all is well, making sure costs a sign-out one more call.
func TestFlush_ListsOnce(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	c := newClient(t, repo, "").open()
	c.write("a", "a2\n")
	c.flush()
	repo.calls = map[string]int{}
	c.flush()
	if n := repo.calls["List"]; n != 1 || len(repo.calls) != 1 {
		t.Errorf("calls: %v", repo.calls)
	}
	c.write("a", "a3\n")
	repo.calls = map[string]int{}
	c.flush()
	if n := repo.calls["List"]; n != 1 || repo.calls["Commit"] != 1 || len(repo.calls) != 2 {
		t.Errorf("calls: %v", repo.calls)
	}
}

// The merge got through, and the server is gone before the removal that has to follow it:
// before it was asked for, or right after that.
func removalPending(t *testing.T, asked bool) (*fakeRepo, *client, string) {
	repo, ann, d := removedAgainstMain(t)
	how := "the next look does not arrive"
	if asked {
		how = "the removal does not arrive"
	}
	ann.remote.fault = afterTheMerge[how]()
	if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	if repo.files(d)["n"] != "main's" {
		t.Fatal("the merge is not there")
	}
	ann.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
	return repo, ann, d
}

func TestRemovalPending_IsSaid(t *testing.T) {
	for _, asked := range []bool{false, true} {
		_, ann, _ := removalPending(t, asked)
		if s := ann.e.Status(); !slices.Equal(s.Waiting, []string{"n"}) {
			t.Errorf("waiting = %v", s.Waiting)
		}
		if err := ann.e.SwitchDraft(bg, ""); err == nil {
			t.Error("she left the draft")
		}
		if got := ann.told(); !slices.Equal(got, []string{"n"}) {
			t.Errorf("only here: %v", got)
		}
	}
}

// Nobody publishes or flushes: the loop carries it out, also after a restart. The same
// for a send without an answer.
func TestRun_CarriesOutWhatIsOwed(t *testing.T) {
	for _, what := range []string{"a removal", "an undo"} {
		var repo *fakeRepo
		var c *client
		var d string
		if what == "a removal" {
			repo, c, d = removalPending(t, true)
		} else {
			repo = newFakeRepo(map[string]string{"k": "k"})
			c = newClient(t, repo, "").open()
			c.losing(lostAnswer)
			c.write("n", "a mistake")
			_ = c.e.Flush(bg)
			d = onlyDraft(t, repo)
			c.remove("n")
		}
		c.close()
		c.remote.err, c.remote.fault = nil, nil
		c.cfg.Debounce, c.cfg.ScanEvery, c.cfg.RetryMin = time.Millisecond, 5*time.Millisecond, time.Millisecond
		c.cfg.PullEvery = time.Hour
		c.open()
		ctx, cancel := context.WithCancel(bg)
		done := make(chan bool)
		go func() { c.e.Run(ctx); close(done) }()
		testwait.Until(t, 10*time.Second, what, func() bool { return repo.files(d)["n"] == "" && c.e.Status().Saved() })
		cancel()
		<-done
	}
}

// Somebody publishes the draft before the removal: the file is in the main version. It is
// a deletion of hers then, or a question: when others have changed it since, or when nobody
// can tell whether the removal had got there before that.
func TestRemovalPending_ThenPublished(t *testing.T) {
	for _, why := range []string{"", whyDeleted, whyUnsure} {
		repo, ann, d := removalPending(t, why == whyUnsure)
		bea := newClient(t, repo, "")
		bea.cfg.Draft = d
		bea.open()
		if err := bea.e.Publish(bg, ""); err != nil {
			t.Fatal(err)
		}
		if why == whyDeleted {
			repo.push("", one("n", "bea's"))
		}
		ann.remote.err, ann.remote.fault = nil, nil
		ann.pull()
		s := ann.e.Status()
		if !slices.Equal(s.Waiting, []string{"n"}) || len(s.Conflicts) > 0 != (why != "") || ann.files()["n"] != "" {
			t.Fatalf("%q: status %+v, here %v", why, s, ann.files())
		}
		if why != "" {
			if s.Conflicts[0].Why != why {
				t.Errorf("why = %q, want %q", s.Conflicts[0].Why, why)
			}
			if err := ann.resolve("n", Mine); err != nil {
				t.Fatal(err)
			}
		}
		ann.flush()
		same(t, "her new draft", repo.files(onlyDraft(t, repo)), map[string]string{"k": "k"})
	}
}

// She makes a new file in that place, and takes it back before anybody could look at the
// server: the removal stands.
func TestRemovalPending_ThenAMistake(t *testing.T) {
	for _, asked := range []bool{false, true} {
		repo, ann, d := removalPending(t, asked)
		ann.write("n", "a mistake")
		if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		ann.remove("n")
		if got := ann.told(); !slices.Equal(got, []string{"n"}) {
			t.Errorf("only here: %v", got)
		}
		ann.remote.err, ann.remote.fault = nil, nil
		ann.flush()
		if got, ok := repo.files(d)["n"]; ok || ann.files()["n"] != "" {
			t.Errorf("the draft has %q, the folder %q", got, ann.files()["n"])
		}
		// Left there, it is another file than the one that came back.
		repo, ann, d = removalPending(t, asked)
		ann.write("n", "a new one")
		ann.remote.err, ann.remote.fault = nil, nil
		var unsent *UnsentError
		if err := ann.e.Flush(bg); !errors.As(err, &unsent) || repo.files(d)["n"] != "main's" {
			t.Fatalf("Flush = %v, draft %v", err, repo.files(d))
		}
		if err := ann.resolve("n", Mine); err != nil {
			t.Fatal(err)
		}
		if ann.flush(); repo.files(d)["n"] != "a new one" {
			t.Errorf("draft %v", repo.files(d))
		}
	}
}

// Others change the file in the draft before the removal: she is asked.
func TestRemovalPending_ThenChanged(t *testing.T) {
	repo, ann, d := removalPending(t, false)
	repo.push(d, one("n", "bea's"))
	ann.remote.err, ann.remote.fault = nil, nil
	var unsent *UnsentError
	if err := ann.e.Flush(bg); !errors.As(err, &unsent) {
		t.Fatalf("Flush = %v", err)
	}
	if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyDeleted || repo.files(d)["n"] != "bea's" {
		t.Errorf("status %+v, draft %v", s, repo.files(d))
	}
}

// The file is one of another project, which this folder cannot show: a new draft removes
// it. Once somebody has discarded the draft there is nothing left to do.
func TestRemovalPending_OfAnotherProject(t *testing.T) {
	for _, end := range []string{"published", "discarded"} {
		repo := newFakeRepo(map[string]string{"p/a": "a", "q/n": "n"})
		ann := newClient(t, repo, "p").open()
		ann.write("p/a", "a2")
		ann.flush()
		d := onlyDraft(t, repo)
		repo.push(d, one("q/n", "")) // bea works on q in this draft
		repo.push("", one("q/n", "main's"))
		if err := ann.e.Publish(bg, ""); err == nil {
			t.Fatal("published")
		}
		if err := ann.resolve("q/n", Mine); err != nil {
			t.Fatal(err)
		}
		ann.remote.fault = afterTheMerge["the removal does not arrive"]()
		if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		if got := ann.e.Status().Waiting; !slices.Equal(got, []string{"q/n"}) {
			t.Errorf("waiting = %v", got)
		}
		r := fakeServer{repo}
		l, err := r.List(bg, d, "")
		if err != nil {
			t.Fatal(err)
		}
		if end == "published" {
			if ans, err := r.Publish(bg, d, l.Head, "", ""); err != nil || ans.Status != Published {
				t.Fatal(ans, err)
			}
		} else if err := r.DeleteDraft(bg, d, l.Head); err != nil {
			t.Fatal(err)
		}
		for i, lose := range []func(string) fault{nth("Commit", 1, lostAnswer), nil} { // once more
			ann.remote.fault = lose
			err := ann.e.Pull(bg)
			if err == nil {
				err = ann.e.Flush(bg)
			}
			if end == "discarded" {
				if got := ann.e.Status().Waiting; slices.Contains(got, "q/n") {
					t.Errorf("waiting = %v", got)
				}
				break
			}
			if i == 0 && !errors.Is(err, ErrOffline) || i == 1 && err != nil {
				t.Fatal(i, err)
			}
			if i == 1 {
				same(t, "her new draft", repo.files(onlyDraft(t, repo)), map[string]string{"p/a": "a2"})
				if s := ann.e.Status(); !s.Saved() {
					t.Errorf("waiting = %v", s.Waiting)
				}
			}
		}
		if _, err := os.Stat(ann.path("q")); err == nil {
			t.Error("the other project is in the folder")
		}
	}
}

// The send that made the draft landed. Bea deleted its file there and merged the main
// version so that the draft is the same as that: git's history names neither. It landed
// all the same, for nobody else knew the draft's name and the server knows the contents.
func TestLostAnswer_AMergeHidesIt(t *testing.T) {
	for _, how := range []string{"", "a second send was to make the draft too", "a file that the main version has", "the server stores other line ends"} {
		repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
		end := "\n"
		if how == "the server stores other line ends" {
			end = "\r\n" // so it knows no such version as the one that was sent
			repo.norm = func(_ string, b []byte) []byte { return []byte(strings.ReplaceAll(string(b), "\r\n", "\n")) }
		}
		ann := newClient(t, repo, "").open()
		if how == "a second send was to make the draft too" {
			ann.losing(lostAsked)
			ann.write("other", "x")
			if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
				t.Fatal(err)
			}
			ann.remove("other")
		}
		ann.losing(lostAnswer)
		alone := how == "a file that the main version has" // then not even that file's history tells
		if end == "\n" && !alone {
			ann.write("n", "ann's\n") // git's history of this file alone would tell
		}
		ann.write("k", "ann's k"+end)
		if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		d := onlyDraft(t, repo)
		repo.push("", one("k", "main's k\n"))
		bea := newClient(t, repo, "")
		bea.cfg.Draft = d
		bea.open()
		if end == "\n" && !alone {
			bea.remove("n")
			bea.flush()
		}
		mergeAsMain(t, bea, "k")
		want := map[string]string{"a": "a\n", "k": "main's k\n"}
		if err := ann.e.Flush(bg); end != "\n" {
			// The content does not prove it, so she is asked.
			if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyUnsure {
				t.Errorf("status %+v", s)
			}
			same(t, "draft", repo.files(d), want)
			if err := ann.resolve("k", Theirs); err != nil {
				t.Fatal(err)
			}
			ann.flush()
		} else if err != nil {
			t.Fatal(err)
		}
		same(t, "draft", repo.files(d), want)
		same(t, "ann", ann.files(), want)
	}
}

// mergeAsMain has bea merge the main version into her draft and take its side in file, and
// not publish yet.
func mergeAsMain(t *testing.T, bea *client, file string) {
	t.Helper()
	if err := bea.e.Publish(bg, ""); err == nil {
		t.Fatal("published")
	}
	merged := false
	bea.remote.fault = func(m string) fault {
		if m == "Publish" && merged {
			return lostAsked
		}
		merged = merged || m == "Commit"
		return fine
	}
	if err := bea.resolve(file, Theirs); err != nil {
		t.Fatal(err)
	}
	if err := bea.e.Publish(bg, ""); !errors.Is(err, ErrOffline) || !merged {
		t.Fatal(err)
	}
}

// The same with a draft that was there already and had no change: its commit is one of the
// main version, and proves nothing. Nobody can tell, so ann is asked before her line comes
// back.
func TestLostAnswer_AMergeHidesIt_InAnEmptyDraft(t *testing.T) {
	repo := newFakeRepo(map[string]string{"k": lines, "x": "x"})
	repo.drafts["d"], repo.born["d"] = repo.trunk, 1
	ann := newClient(t, repo, "")
	ann.cfg.Draft = "d"
	ann.open()
	ann.losing(lostAnswer)
	ann.write("k", lines+"ann\n")
	if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	repo.push("", map[string]string{"k": "main\n" + lines, "x": "main's"})
	bea := newClient(t, repo, "")
	bea.cfg.Draft = "d"
	bea.open()
	bea.write("k", lines)
	bea.write("x", "bea's")
	bea.flush()
	mergeAsMain(t, bea, "x")
	var unsent *UnsentError
	if err := ann.e.Flush(bg); !errors.As(err, &unsent) || repo.files("d")["k"] != "main\n"+lines {
		t.Fatalf("Flush = %v, draft %v", err, repo.files("d"))
	}
	if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyUnsure {
		t.Errorf("status %+v", s)
	}
}

// A send that made the draft is in no state file, for an older copy of the state was put
// back. The one that is known did not land, so its file is not one that somebody deleted from the draft.
func TestLostAnswer_AnotherMadeTheDraft(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	c := newClient(t, repo, "").open()
	c.losing(lostAsked)
	c.write("n", "n")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	older, err := os.ReadFile(c.cfg.State)
	if err != nil {
		t.Fatal(err)
	}
	c.write("n", "")
	c.losing(lostAnswer)
	c.write("a", "a2\n")
	c.write("n", "n2")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.close()
	if len(c.stateSends(".bak")) != 2 {
		t.Fatal("the state before this one does not know of both")
	}
	if err := os.WriteFile(c.cfg.State, older, 0o600); err != nil {
		t.Fatal(err)
	}
	if len(c.stateSends("")) != 1 {
		t.Fatal("the older copy knows of both")
	}
	repo.push(onlyDraft(t, repo), one("n", "")) // somebody removes it
	c.write("n", "n")
	c.open()
	if got := c.files()["n"]; got != "n" {
		t.Errorf("the folder has %q", got)
	}
}

// The folder and the state come from a backup, made when the answer to the first send was
// lost. Another send has made the draft since. The one that is known did not, which its
// content tells: what is here is not the draft's, and is not replaced without a word.
func TestLostAnswer_ThenABackupComesBack(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	c := newClient(t, repo, "").open()
	c.losing(lostAsked)
	for i := range 7 {
		c.write(fmt.Sprint("0", i), fmt.Sprint(i)) // the server will know these
	}
	c.write("a", "a, a day's work\n")
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.close()
	backup := t.TempDir()
	kept := map[string]string{c.cfg.Root: backup + "/folder", c.cfg.State: backup + "/state", c.cfg.State + ".bak": backup + "/bak"}
	for from, to := range kept {
		copyTree(t, from, to)
	}
	c.open()
	c.write("a", "a, all new\n")
	c.flush()
	c.close()
	for to, from := range kept {
		if err := os.RemoveAll(to); err != nil {
			t.Fatal(err)
		}
		copyTree(t, from, to)
	}
	c.open()
	if got := c.files()["a"]; got != "a, a day's work\n" {
		t.Errorf("the folder has %q", got)
	}
	if s := c.e.Status(); len(s.Conflicts) != 1 {
		t.Errorf("status %+v", s)
	}
}

// The draft has a new file, which Ann has changed and Bea has replaced. Ann, asked which it
// is to be, deletes it. Then the draft is discarded, and the main version has a file of that
// name by now: it does not take the place of hers without a word.
func TestDeletedHere_ThenTheDraftIsDiscarded(t *testing.T) {
	for _, moved := range []bool{false, true} { // out of the project, and she says that she deleted it
		repo, ann, d := inDraft(t, map[string]string{".gitignore": "*.local\n", "k": "k"})
		repo.push(d, one("n", "one\n"))
		ann.pull()
		ann.write("n", "one\nann's\n")
		repo.push(d, one("n", ""))
		ann.pull()
		repo.push(d, one("n", "two\n"))
		ann.pull()
		if s := ann.e.Status(); len(s.Conflicts) != 1 {
			t.Fatalf("status %+v", s)
		}
		ann.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
		if moved {
			ann.write("n.local", ann.files()["n"])
		}
		ann.remove("n")
		if err := ann.e.Flush(bg); err == nil {
			t.Fatal("all is sent")
		}
		if moved {
			if err := ann.e.ResolveMissing(bg, []string{"n"}, true); !errors.Is(err, ErrOffline) {
				t.Fatal(err)
			}
		}
		repo.push("", one("n", "main's\n"))
		r := fakeServer{repo}
		l, err := r.List(bg, d, "")
		if err == nil {
			err = r.DeleteDraft(bg, d, l.Head)
		}
		if err != nil {
			t.Fatal(err)
		}
		ann.remote.err = nil
		_ = ann.e.Pull(bg)
		if got, there := ann.files()["n"]; there {
			t.Errorf("moved %v: she has %q again", moved, got)
		}
		if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyDeleted {
			t.Errorf("moved %v: status %+v", moved, s)
		}
	}
}

// stateSends are the sends that a state file knows of.
func (c *client) stateSends(suffix string) []*send {
	c.t.Helper()
	raw, err := os.ReadFile(c.cfg.State + suffix)
	st := &state{}
	if err == nil {
		err = json.Unmarshal(raw, st)
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return st.Sends
}

// The browser's storage hangs. Sending goes on without it after a while.
func TestStored_Hangs(t *testing.T) {
	repo := newFakeRepo(one("a", "a"))
	c := newClient(t, repo, "")
	c.open()
	c.close()
	c.cfg.Stored = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	e, err := openFolder(c.cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if e.storeTime < time.Second || e.storeTime > flushWait/2 {
		t.Errorf("it waits %v", e.storeTime)
	}
	e.storeTime = 10 * time.Millisecond
	c.write("a", "a2")
	if err := e.Flush(bg); err != nil {
		t.Fatal(err)
	}
	if got := repo.files(onlyDraft(t, repo))["a"]; got != "a2" {
		t.Errorf("the draft has %q", got)
	}
}

// flushWait is how long app/serverproject waits for a Flush.
const flushWait = 10 * time.Second

// Each file that waits has its reason, where that is not simply a change to send.
func TestStatus_WhyItWaits(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "b": "b\n", "c": "c\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("k", "k2")
	ann.flush()
	ann.write("a", "a mistake\n")
	ann.write("b", "b2\n")
	ann.losing(lostAnswer)
	_ = ann.e.Flush(bg)
	ann.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
	ann.write("a", "a\n")  // as it was
	ann.write("c", "c2\n") // never sent
	_ = ann.e.Flush(bg)
	s := ann.e.Status()
	if !slices.Equal(s.Waiting, []string{"a", "b", "c"}) {
		t.Fatalf("waiting %v", s.Waiting)
	}
	for p, want := range map[string]string{"a": "did not say", "b": "did not say", "c": ""} {
		if got := s.Why[p]; !strings.Contains(got, want) || want == "" && got != "" {
			t.Errorf("%s waits because %q", p, got)
		}
	}
}
