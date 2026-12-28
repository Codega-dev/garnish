package projectsync

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

// retried has c ask again for a commit whose first request is still under way. That one
// arrives just before the second, or after it when f, the second one's fate, is an answer
// that has nothing to do with the first; and then the connection is gone.
func (c *client) retried(call func() error, f fault) {
	c.t.Helper()
	gone := false
	c.remote.fault = func(m string) fault {
		switch {
		case gone:
			return lostAsked
		case m == "Commit":
			gone = true
			return f
		}
		return fine
	}
	c.remote.during = func(m string) {
		if m == "Commit" {
			c.remote.arrive()
		}
	}
	if err := call(); err == nil {
		c.t.Fatal("the second try got through")
	}
	c.remote.arrive()
	c.remote.fault, c.remote.during = nil, nil
}

// A change is on its way, the engine asks for it once more, and the first request lands. The
// answer to the second says nothing of that. What somebody makes of the change after that is
// not overwritten, whatever else goes wrong.
func TestRetry_TheFirstTryLands(t *testing.T) {
	for _, first := range []bool{false, true} { // it makes the draft
		for _, f := range []fault{fine, denied} {
			for _, looked := range []bool{true, false} { // in between, and the first was not there
				for _, restart := range []bool{false, true} {
					t.Run(fmt.Sprintf("makes the draft %v/%v/looked %v/restart %v", first, f, looked, restart), func(t *testing.T) {
						repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
						ann := newClient(t, repo, "").open()
						if !first {
							ann.write("k", "k2")
							ann.flush()
						}
						ann.losing(lateAsked)
						ann.write("a", "ann's\n")
						if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
							t.Fatal(err)
						}
						if looked {
							ann.pull()
						}
						ann.retried(func() error { return ann.e.Flush(bg) }, f)
						d := repo.ids()[0]
						if got := repo.files(d)["a"]; got != "ann's\n" {
							t.Fatalf("the first try did not land: %q", got)
						}
						repo.push(d, one("a", "a\n"))
						if restart {
							ann.open()
						}
						if err := ann.e.Flush(bg); err != nil {
							t.Errorf("%v, %+v", err, ann.e.Status())
						}
						if there, here := repo.files(d)["a"], ann.files()["a"]; there != "a\n" || here != "a\n" {
							t.Errorf("Bea took it back: there %q, here %q", there, here)
						}
						if n := len(ann.e.st.Sends); n > 0 {
							t.Errorf("%d sends are left", n)
						}
					})
				}
			}
		}
	}
}

// The same with the merge of the main version: what it brings back against Ann's choice is
// removed again, or she is told.
func TestRetry_AMergeLands(t *testing.T) {
	for i, f := range []fault{fine, denied, fine, denied} {
		repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
		ann := newClient(t, repo, "").open()
		traces := i < 2 // else the merge makes the draft the main version, and git tells nothing
		if traces {
			ann.write("k", "k2")
		}
		ann.remove("n")
		ann.flush()
		repo.push("", one("n", "main's\n"))
		if err := ann.e.Publish(bg, ""); err == nil {
			t.Fatal("published")
		}
		if err := ann.resolve("n", Mine); err != nil {
			t.Fatal(err)
		}
		ann.losing(lateAsked)
		if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		ann.retried(func() error { return ann.e.Publish(bg, "") }, f)
		if got := repo.files(onlyDraft(t, repo))["n"]; got != "main's\n" {
			t.Fatalf("the merge is not there: %q", got)
		}
		err := ann.e.Publish(bg, "")
		if !traces {
			if s := ann.e.Status(); err == nil || len(s.Conflicts) != 1 {
				t.Errorf("%v: she is not asked: %v, %+v", f, err, s)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if there, here := repo.files("")["n"], ann.files()["n"]; there != "" || here != "" {
			t.Errorf("%v: she deleted it: there %q, here %q", f, there, here)
		}
	}
}

// And with the removal that follows such a merge. Bea restores the file after it.
func TestRetry_ARemovalLands(t *testing.T) {
	repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.remove("n")
	ann.flush()
	repo.push("", one("n", "main's\n"))
	if err := ann.e.Publish(bg, ""); err == nil {
		t.Fatal("published")
	}
	if err := ann.resolve("n", Mine); err != nil {
		t.Fatal(err)
	}
	n := 0
	ann.remote.fault = func(m string) fault {
		if m == "Commit" {
			if n++; n == 2 {
				return lateAsked
			}
		}
		return fine
	}
	if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	ann.retried(func() error { return ann.e.Flush(bg) }, fine)
	d := onlyDraft(t, repo)
	if got, there := repo.files(d)["n"]; there {
		t.Fatalf("the removal is not there: %q", got)
	}
	repo.push(d, one("n", "main's\n"))
	ann.flush()
	if there, here := repo.files(d)["n"], ann.files()["n"]; there != "main's\n" || here != "main's\n" {
		t.Errorf("Bea wants it: there %q, here %q", there, here)
	}
}

// A reader's sends are all denied. None of them is kept, and nothing waits for them but the
// file itself.
func TestRetry_DeniedForGood(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n"})
	ann := newClient(t, repo, "").open()
	ann.losing(lostAsked)
	ann.write("a", "ann's\n")
	_ = ann.e.Flush(bg)
	ann.pull()
	ann.remote.fault = func(m string) fault {
		if m == "Commit" {
			return denied
		}
		return fine
	}
	for i := range 2 * mostSends {
		ann.write("a", fmt.Sprintf("ann's %d\n", i%7))
		if err := ann.e.Flush(bg); !errors.Is(err, ErrDenied) {
			t.Fatal(err)
		}
	}
	if n := len(ann.e.st.Sends); n > 1 {
		t.Errorf("%d sends are remembered", n)
	}
	ann.write("a", "a\n") // she gives up
	ann.flush()
	if got := ann.told(); len(got) > 0 {
		t.Errorf("only here: %v", got)
	}
}

// Many sends get no answer. What is forgotten of them is asked about, not guessed.
func TestManyLostSends(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("k", "k2")
	ann.flush()
	d := onlyDraft(t, repo)
	late := lateAsked
	ann.remote.fault = func(m string) fault {
		if m == "Commit" {
			defer func() { late = lostAsked }()
			return late
		}
		return fine
	}
	for i := range mostSends + 3 {
		ann.write("a", fmt.Sprintf("ann's %d\n", i))
		_ = ann.e.Flush(bg)
	}
	if n := len(ann.e.st.Sends); n > mostSends {
		t.Errorf("%d sends are remembered", n)
	}
	ann.remote.fault = nil
	ann.remote.arrive()
	repo.push(d, one("a", "a\n"))
	if err := ann.e.Flush(bg); err == nil || repo.files(d)["a"] != "a\n" {
		t.Errorf("Flush = %v, the draft has %q", err, repo.files(d)["a"])
	}
	if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyUnsure {
		t.Errorf("status %+v", s)
	}
}

// The first try made the draft, so the second made another one. By the time ann looks for the
// first, Bea has published it, and taken the change back in the main version.
func TestRetry_TheDraftWasPublished(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.losing(lateAsked)
	ann.write("a", "ann's\n")
	if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	calls := 0
	ann.remote.during = func(m string) {
		if m != "Commit" {
			return
		}
		if calls++; calls == 1 {
			ann.remote.arrive()
			return
		}
		d := repo.ids()[0]
		repo.mu.Lock()
		a, err := repo.publish(d, repo.drafts[d])
		repo.mu.Unlock()
		if err != nil || a.Status != Published {
			t.Error(a, err)
		}
		repo.push("", one("a", "a\n"))
		ann.remote.during = nil
	}
	if err := ann.e.Flush(bg); err != nil {
		t.Fatal(err)
	}
	if ds := repo.ids(); len(ds) > 0 || ann.files()["a"] != "a\n" {
		t.Errorf("drafts %v, here %q", ds, ann.files()["a"])
	}
}

// The first try lands and Bea takes it back, both after the last look and before the second
// try. An open tab keeps another file behind meanwhile, so the folder is not level with the
// draft. The second try is refused all the same.
func TestRetry_BetweenTheLookAndTheCommit(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "b": "b\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("k", "k2")
	ann.flush()
	d := onlyDraft(t, repo)
	ann.busy["b"] = true
	repo.push(d, one("b", "bea's\n"))
	ann.pull()
	ann.losing(lateAsked)
	ann.write("a", "ann's\n")
	if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	ann.remote.during = func(m string) {
		if m == "Commit" {
			ann.remote.during = nil
			ann.remote.arrive()
			if got := repo.files(d)["a"]; got != "ann's\n" {
				t.Errorf("the first try did not land: %q", got)
			}
			repo.push(d, one("a", "a\n"))
		}
	}
	_ = ann.e.Flush(bg)
	ann.busy["b"] = false
	ann.flush()
	if there, here := repo.files(d)["a"], ann.files()["a"]; there != "a\n" || here != "a\n" {
		t.Errorf("Bea took it back: there %q, here %q", there, here)
	}
}

// After a second try that was refused, the first may well be there. That is found out soon,
// and until then nobody says that all is saved, also if she has taken her change back.
func TestRetry_CountsUntilTheNextLook(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("k", "k2")
	ann.flush()
	ann.losing(lateAsked)
	ann.write("a", "a mistake\n")
	_ = ann.e.Flush(bg)
	ann.pull() // it is not there
	ann.retried(func() error { return ann.e.Flush(bg) }, fine)
	ann.write("a", "a\n")
	ann.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
	_ = ann.e.Pull(bg)
	if s := ann.e.Status(); s.Saved() || s.sendable == 0 {
		t.Errorf("status %+v", s)
	}
	ann.remote.err = nil
	ann.flush()
	if got := repo.files(onlyDraft(t, repo))["a"]; got != "a\n" {
		t.Errorf("the draft has %q", got)
	}
}

// The state file is damaged after a send whose answer did not come. The one before it knows
// of the send too: what got there and was taken back by Bea does not come back.
func TestLostAnswer_ThenTheStateIsDamaged(t *testing.T) {
	for _, tries := range []int{1, 2} {
		t.Run(fmt.Sprintf("%d sends", tries), func(t *testing.T) {
			repo := newFakeRepo(map[string]string{"a": "a\n", "b": "b\n", "k": "k"})
			ann := newClient(t, repo, "").open()
			ann.write("k", "k2")
			ann.flush()
			d := onlyDraft(t, repo)
			ann.write("a", "ann's\n")
			if tries == 2 {
				ann.losing(lostAsked)
				_ = ann.e.Flush(bg)
				ann.pull() // it is not there
				ann.write("b", "b2\n")
			}
			ann.losing(lostAnswer)
			if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
				t.Fatal(err)
			}
			if got := repo.files(d)["a"]; got != "ann's\n" {
				t.Fatalf("the draft has %q", got)
			}
			repo.push(d, one("a", "a\n"))
			if err := os.WriteFile(ann.cfg.State, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
			ann.open()
			ann.flush()
			if there, here := repo.files(d)["a"], ann.files()["a"]; there != "a\n" || here != "a\n" {
				t.Errorf("Bea took it back: there %q, here %q", there, here)
			}
		})
	}
}
