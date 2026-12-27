package projectsync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The first change is one whose contents the server knows already: a file that was renamed,
// copied or deleted. The request never got there. There was no draft, so nobody published or
// discarded one, and the change goes out as soon as the server is there again.
func TestFirstSend_OfKnownContents(t *testing.T) {
	for name, change := range map[string]func(*client){
		"rename": func(c *client) { c.remove("n"); c.write("moved", "n\n") },
		"copy":   func(c *client) { c.write("copy", "n\n") },
		"delete": func(c *client) { c.remove("n") },
	} {
		for _, main := range []string{"stays", "moves", "published", "no history", "short history"} {
			for _, restart := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/restart %v", name, main, restart), func(t *testing.T) {
					repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
					bea := newClient(t, repo, "").open()
					beas := func(text string) {
						bea.write("k", text)
						if err := bea.e.Publish(bg, ""); err != nil {
							t.Fatal(err)
						}
					}
					if main == "published" {
						beas("k2") // git leaves this merge out of the history
					}
					ann := newClient(t, repo, "").open()
					change(ann)
					want := ann.files()
					ann.losing(lostAsked)
					if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
						t.Fatal(err)
					}
					switch main {
					case "moves", "published":
						beas("k3")
						want["k"] = "k3"
					case "no history":
						lose := ann.remote.fault
						ann.remote.fault = func(m string) fault {
							if m == "Log" {
								return denied
							}
							return lose(m)
						}
					case "short history":
						repo.logs = 1
					}
					if restart {
						ann.open()
					}
					if err := ann.e.Flush(bg); err != nil {
						t.Fatalf("%v, %+v", err, ann.e.Status())
					}
					same(t, "ann", ann.files(), want)
					d := repo.files(onlyDraft(t, repo))
					if main == "moves" || main == "published" {
						d["k"] = "k3"
					}
					same(t, "draft", d, want)
				})
			}
		}
	}
}

// Whoever leaves has not said what becomes of changes that are held. The engine sees that in
// the files, whatever its last status was about.
func TestFlushUnlessHeld(t *testing.T) {
	for name, tc := range map[string]struct {
		why  error
		hold func(*testing.T, *fakeRepo, *client)
	}{
		"gone": {ErrDraftGone, func(t *testing.T, repo *fakeRepo, ann *client) {
			ann.write("n", "mine\n")
			if err := ann.e.FlushUnlessHeld(bg); err != nil || !ann.e.Status().Saved() || repo.files(onlyDraft(t, repo))["n"] != "mine\n" {
				t.Fatalf("with nothing held: %v", err)
			}
			delete(repo.drafts, onlyDraft(t, repo))
		}},
		"doubt": {ErrMaybeSent, func(t *testing.T, repo *fakeRepo, ann *client) {
			ann.write("copy", "n\n")
			ann.losing(lostAsked)
			_ = ann.e.Flush(bg)
			repo.push("", one("k", "k2"))
			repo.push("", one("k", "k3"))
			repo.logs = 1
		}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
			ann := newClient(t, repo, "").open()
			tc.hold(t, repo, ann)
			stays := func(when string) {
				t.Helper()
				var unsent *UnsentError
				if err := ann.e.FlushUnlessHeld(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || len(repo.ids()) > 0 {
					t.Errorf("%s: %v, drafts %v", when, err, repo.ids())
				}
				if s := ann.e.Status(); !errors.Is(s.Held, tc.why) || !errors.Is(s.Err, tc.why) {
					t.Errorf("%s: held %v, %v", when, s.Held, s.Err)
				}
			}
			_ = ann.e.Pull(bg)
			stays("at once")
			ann.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
			_ = ann.e.Pull(bg)
			if s := ann.e.Status(); !errors.Is(s.Err, ErrOffline) || !errors.Is(s.Held, tc.why) {
				t.Errorf("offline: held %v, %v", s.Held, s.Err)
			}
			ann.remote.err = nil
			stays("after a moment without a server")
			k := ann.files()["k"]
			ann.write("k", "something else for a moment")
			_ = ann.e.do(bg, phaseLooking, func(context.Context) error { return ann.e.scan() })
			if s := ann.e.Status(); s.Held != nil {
				t.Errorf("another change, and held is %v", s.Held)
			}
			ann.write("k", k)
			stays("after a moment with another file")
			ann.open()
			stays("after a restart")
			ann.write("k", "going on")
			if err := ann.e.FlushUnlessHeld(bg); err != nil || repo.files(onlyDraft(t, repo))["k"] != "going on" || ann.e.Status().Held != nil {
				t.Errorf("after an edit: %v", err)
			}
		})
	}
}

// Without a connection nothing goes out, so there is nothing to wonder about.
func TestFirstSend_Offline(t *testing.T) {
	repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.remote.err = &RemoteError{Op: "all", Kind: ErrOffline}
	ann.remove("n")
	ann.write("moved", "n\n")
	if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	if n := len(ann.e.st.Sends); n > 0 {
		t.Errorf("%d sends without an answer", n)
	}
	repo.push("", one("k", "k2"))
	repo.push("", one("k", "k3"))
	repo.logs = 1
	ann.remote.err = nil
	ann.flush()
	if got := repo.files(onlyDraft(t, repo)); got["moved"] != "n\n" || got["n"] != "" {
		t.Errorf("the draft has %v", got)
	}
}

// What was written after the send that got lost was never sent. It waits with the rest, and
// nobody says that the server may have it.
func TestFirstSend_WrittenAfterTheLostOne(t *testing.T) {
	repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("copy", "n\n")
	ann.write("changed", "n\n")
	ann.losing(lostAsked)
	if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	ann.write("changed", "k") // the server knows this too: nothing tells of a draft
	ann.write("fresh", "n\n")
	repo.push("", one("k", "k2"))
	repo.push("", one("k", "k3"))
	repo.logs = 1
	for range 2 {
		ann.pull()
		s := ann.e.Status()
		if !errors.Is(s.Err, ErrMaybeSent) || len(s.Waiting) != 3 || s.Why["copy"] != ErrMaybeSent.Error() {
			t.Errorf("status %+v", s)
		}
		var u *UnsentError
		if !errors.As(ann.e.unsent(), &u) || len(u.Files) != 3 {
			t.Fatalf("unsent %v", u)
		}
		for _, f := range u.Files {
			for _, why := range []string{f.Why, s.Why[f.Path]} {
				if (why == ErrMaybeSent.Error()) != (f.Path == "copy") || why == "" || strings.Contains(why, ErrDraftGone.Error()) {
					t.Errorf("%s: %q", f.Path, why)
				}
			}
		}
		ann.open() // the state says so too
	}
	ann.flush()
	if got := repo.files(onlyDraft(t, repo)); got["fresh"] != "n\n" || got["changed"] != "k" {
		t.Errorf("the draft has %v", got)
	}
}

// The main version has gone on so far that its history does not tell whether the change was
// published and taken back since. Ann is told just that, and nothing goes out before she
// says so, once.
func TestFirstSend_NobodyCanTell(t *testing.T) {
	for _, landed := range []bool{false, true} {
		repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
		ann := newClient(t, repo, "").open()
		ann.write("copy", "n\n")
		if ann.losing(lostAsked); landed {
			ann.losing(lostAnswer)
		}
		if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
			t.Fatal(err)
		}
		if landed {
			d := onlyDraft(t, repo)
			if a, err := repo.publish(d, repo.drafts[d]); err != nil || a.Status != Published {
				t.Fatal(a, err)
			}
			repo.push("", one("copy", ""))
		}
		repo.push("", one("k", "k2"))
		repo.push("", one("k", "k3"))
		repo.logs = 1
		ann.pull()
		for range 2 {
			s := ann.e.Status()
			if !errors.Is(s.Err, ErrMaybeSent) || errors.Is(s.Err, ErrDraftGone) || s.Saved() || s.sendable > 0 || len(repo.ids()) > 0 {
				t.Errorf("landed %v: status %+v, drafts %v", landed, s, repo.ids())
			}
			if got := ann.told(); len(got) != 1 {
				t.Errorf("landed %v: only here: %v", landed, got)
			}
			_ = ann.e.Pull(bg)
		}
		if err := ann.e.unsent(); err == nil || strings.Contains(err.Error(), ErrDraftGone.Error()) {
			t.Errorf("landed %v: %v", landed, err)
		}
		ann.flush()
		if got := repo.files(onlyDraft(t, repo)); got["copy"] != "n\n" || !ann.e.Status().Saved() {
			t.Errorf("landed %v: the draft has %v, %+v", landed, got, ann.e.Status())
		}
	}
}

// It is not made up either way: a change that was published and taken back stays taken back.
func TestFirstSend_PublishedAndTakenBack(t *testing.T) {
	repo := newFakeRepo(map[string]string{"n": "n\n", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("copy", "n\n")
	ann.losing(lostAnswer)
	_ = ann.e.Flush(bg)
	d := onlyDraft(t, repo)
	if a, err := repo.publish(d, repo.drafts[d]); err != nil || a.Status != Published {
		t.Fatal(a, err)
	}
	repo.push("", one("copy", ""))
	ann.flush()
	if got, there := ann.files()["copy"]; there || len(repo.ids()) > 0 {
		t.Errorf("she has %q, drafts %v", got, repo.ids())
	}
}
