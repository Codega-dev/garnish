package serverproject

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/projectsync"
	"example.com/garnish/internal/testwait"
)

// hang makes the server stop answering, from its next call on, and returns once that
// call is there.
func (r *rig) hang() {
	r.t.Helper()
	there, end := make(chan bool), make(chan bool)
	r.t.Cleanup(func() { close(end) }) // before the server closes, which waits for its calls
	var once sync.Once
	r.omni.Fail(func(string, string) (int, string, string) {
		once.Do(func() { close(there) })
		<-end
		return -1, "", ""
	})
	go func() { _ = r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) }) }()
	select {
	case <-there:
	case <-time.After(10 * time.Second):
		r.t.Fatal("nobody asked the server")
	}
}

// soon is a context for a call that need not wait flushTime for a dead server.
func soon(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(bg, 200*time.Millisecond)
	t.Cleanup(cancel)
	return ctx
}

// While a call waits for a server that does not answer, no status tells of a new change.
func TestSignOut_WhileACallHangs(t *testing.T) {
	leave := map[string]func(*rig) (Kept, error){
		"sign out": func(r *rig) (Kept, error) { return r.SignOut(soon(r.t), false) },
		"another person": func(r *rig) (Kept, error) {
			return Kept{Changes: 1}, r.SignIn(soon(r.t), "token of bea", is("bea"))
		},
	}
	for name, out := range leave {
		t.Run(name, func(t *testing.T) {
			r := newRig(t).in("ann").openAt("a")
			r.hang()
			r.edit("a", "two\n")
			began := time.Now()
			kept, err := out(r)
			if err != nil || kept.Changes != 1 || len(r.shelf.erased) > 0 {
				t.Fatalf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
			}
			if d := time.Since(began); d > 5*time.Second {
				t.Errorf("it took %v", d)
			}
			if b, _ := os.ReadFile(r.shelf.root + "-ann/" + r.Dir("a")[len(r.shelf.root):] + "/page"); string(b) != "two\n" {
				t.Errorf("ann's copy has %q", b)
			}
		})
	}
	t.Run("not stored", func(t *testing.T) {
		r := newRig(t).in("ann").openAt("a")
		r.shelf.memory.Store(true)
		r.hang()
		r.edit("a", "two\n")
		if kept, err := r.SignOut(soon(t), false); kept.Changes != 1 || !errors.Is(err, ErrNotKept) {
			t.Fatalf("kept %+v, %v", kept, err)
		}
		if s := r.State(); s.User != "ann" || s.Project == nil || r.page("a") != "two\n" {
			t.Errorf("after the refusal: %+v, %q", s, r.page("a"))
		}
		r.edit("a", "three\n") // the project goes on
	})
}

// A save while the last answers of the last Flush are on their way.
func TestSignOut_SavedDuringTheFlush(t *testing.T) {
	for _, op := range []string{"git.ls", "git.changes", "git.commit", "last git.read_many"} {
		t.Run(op, func(t *testing.T) {
			r := newRig(t).in("ann").openAt("a")
			r.edit("a", "first\n")
			r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
			r.omni.Push(r.omni.Drafts()[0], map[string]string{"a/more": "bea's\n"}) // to be fetched
			if op, last := strings.CutPrefix(op, "last "); last {
				r.omni.Fail(func(got, _ string) (int, string, string) {
					if got == op {
						return -1, "", ""
					}
					return 0, "", ""
				})
				_ = r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) }) // breaks off
			} else {
				r.edit("a", "two\n")
			}
			saved := false
			r.omni.Fail(func(got, _ string) (int, string, string) {
				if strings.HasSuffix(op, got) && !saved {
					saved = true
					r.edit("a", "three\n")
				}
				return 0, "", ""
			})
			kept, err := r.SignOut(bg, false)
			if err != nil {
				t.Fatal(err)
			}
			d := r.omni.Drafts()
			there := len(d) == 1 && r.omni.Files(d[0])["a/page"] == "three\n"
			if erased := slices.Equal(r.shelf.erased, []string{"ann"}); !saved || erased != there || kept.Any() == there {
				t.Errorf("saved %v, sent %v, kept %+v, erased %v", saved, there, kept, r.shelf.erased)
			}
		})
	}
}

// What the person does while the copy goes away is refused, not lost.
func TestExclusive_WhileSigningOut(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	var late error
	erase := r.cfg.Storage.Erase
	r.cfg.Storage.Erase = func(ctx context.Context) error {
		late = r.Exclusive(func() error { t.Error("it ran"); return nil })
		return erase(ctx)
	}
	if _, err := r.SignOut(bg, false); err != nil || !errors.Is(late, ErrLeaving) {
		t.Errorf("SignOut %v, Exclusive %v", err, late)
	}
	if err := r.in("ann").openAt("a").Exclusive(func() error { return nil }); err != nil {
		t.Errorf("signed in again: %v", err)
	}
}

// The page goes away as soon as SignOut returns. A browser takes a moment to
// store what was written, and may find only then that it has no room.
func TestStoredWhenThePageGoes(t *testing.T) {
	t.Run("the engine's state", func(t *testing.T) {
		r := newRig(t).in("ann").openAt("a")
		var stored atomic.Int32
		r.shelf.flushes(func() error { stored.Add(1); return nil })
		at := int32(0) // how often until the commit
		r.omni.Fail(func(op, _ string) (int, string, string) {
			if op == "git.commit" {
				at = stored.Load()
			}
			return 0, "", ""
		})
		r.edit("a", "two\n")
		r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
		if at == 0 || stored.Load() <= at {
			t.Errorf("stored %d times before the commit and %d in all", at, stored.Load())
		}
	})
	t.Run("no room", func(t *testing.T) {
		r := newRig(t).in("ann").openAt("a")
		r.hang()
		r.edit("a", "two\n")
		r.shelf.flushes(func() error { return errors.New("the browser's storage is full") })
		kept, err := r.SignOut(soon(t), false)
		if kept.Changes != 1 || !errors.Is(err, ErrNotKept) || !strings.Contains(err.Error(), "full") {
			t.Fatalf("kept %+v, %v", kept, err)
		}
		if s := r.State(); s.User != "ann" || s.Project == nil || r.page("a") != "two\n" {
			t.Errorf("after the refusal: %+v, %q", s, r.page("a"))
		}
		r.shelf.flushes(nil)
		if kept, err := r.SignOut(soon(t), false); kept.Changes != 1 || err != nil || len(r.shelf.erased) > 0 {
			t.Errorf("with room again: kept %+v, %v, erased %v", kept, err, r.shelf.erased)
		}
	})
}

// Nobody can say what is in a project that cannot be looked at, so it is not erased.
func TestSignOut_WhenTheLookFails(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	dir := r.Dir("a")
	r.must(os.Chmod(dir, 0))
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("everything can be read here")
	}
	aside := r.shelf.root + "-ann" + dir[len(r.shelf.root):]
	t.Cleanup(func() { _, _ = os.Chmod(dir, 0o755), os.Chmod(aside, 0o755) })
	kept, err := r.SignOut(soon(t), false)
	if err != nil || !kept.Any() || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
}

// The connection goes after a commit has got there: ann knows nothing of it, and takes back
// what she wrote. Her files are what they were, and the draft is not.
func TestSignOut_AfterAnUndo(t *testing.T) {
	for _, back := range []bool{false, true} {
		r := newRig(t).in("ann").openAt("a")
		r.edit("a", "first\n")
		r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
		d := r.omni.Drafts()[0]
		r.edit("a", "a mistake\n")
		ctx, cancel := context.WithCancel(bg)
		var away atomic.Bool
		r.omni.Fail(func(op, _ string) (int, string, string) {
			if away.Load() {
				return 502, "", ""
			}
			if op == "git.commit" {
				away.Store(true)
				cancel()
			}
			return 0, "", ""
		})
		_ = r.Do(func(e *projectsync.Engine) error { return e.Flush(ctx) })
		testwait.Until(t, 10*time.Second, "the commit", func() bool { return r.omni.Files(d)["a/page"] == "a mistake\n" })
		r.edit("a", "first\n")
		if back {
			r.omni.Fail(nil)
		}
		kept, err := r.SignOut(bg, false) // the server answers at once, if only with an error
		if err != nil {
			t.Fatal(err)
		}
		if back {
			if r.draftHas("first\n"); kept.Any() || len(r.shelf.erased) == 0 {
				t.Errorf("kept %+v, erased %v", kept, r.shelf.erased)
			}
			continue
		}
		if kept.Changes != 1 || len(r.shelf.erased) > 0 {
			t.Errorf("kept %+v, erased %v", kept, r.shelf.erased)
		}
		r.omni.Fail(nil)
		r.in("ann").openAt("a")
		r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
		r.draftHas("first\n")
	}
}

// Ann stands by a deletion when she publishes, and the server is gone before it is carried
// out: the draft has the file.
func TestSignOut_BeforeARemoval(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.must(os.Remove(filepath.Join(r.Dir("a"), "page")))
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	d := r.omni.Drafts()[0]
	r.omni.Push("", map[string]string{"a/page": "main's\n"})
	if err := r.Do(func(e *projectsync.Engine) error { return e.Publish(bg, "") }); err == nil {
		t.Fatal("published")
	}
	r.must(r.Do(func(e *projectsync.Engine) error {
		c, err := e.Compare(bg, "a/page")
		if err != nil {
			return err
		}
		return e.Resolve(bg, "a/page", projectsync.Mine, c.Seen)
	}))
	commits := 0
	r.omni.Fail(func(op, _ string) (int, string, string) {
		if op == "git.commit" {
			commits++
		}
		if commits > 1 {
			return 502, "", ""
		}
		return 0, "", ""
	})
	_ = r.Do(func(e *projectsync.Engine) error { return e.Publish(bg, "") })
	if r.omni.Files(d)["a/page"] != "main's\n" {
		t.Fatal("the merge is not there")
	}
	if l := r.State().Line(); !strings.Contains(l.Text, "1 change") {
		t.Errorf("line %+v", l)
	}
	if kept, err := r.SignOut(bg, false); err != nil || kept.Changes != 1 || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
	r.omni.Fail(nil)
	r.in("ann").openAt("a")
	if kept, err := r.SignOut(bg, false); err != nil || kept.Any() || r.omni.Files(d)["a/page"] != "" {
		t.Errorf("kept %+v, %v, the draft has %q", kept, err, r.omni.Files(d)["a/page"])
	}
}

// All changes were sent, by the answers, and then the server is gone: nobody has seen that
// it has them. That counts, for a project that is not open any more too, and an untouched
// one goes as ever.
func TestSignOut_NobodyMadeSure(t *testing.T) {
	for _, open := range []bool{true, false} {
		r := newRig(t).in("ann").openAt("b").openAt("a")
		sent := false
		r.omni.Fail(func(op, _ string) (int, string, string) {
			if sent {
				return 502, "", ""
			}
			sent = op == "git.commit"
			return 0, "", ""
		})
		r.edit("a", "two\n")
		_ = r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) })
		if s := r.State().Sync; !s.Saved() {
			t.Errorf("waiting %v", s.Waiting)
		}
		if !open {
			r.must(r.CloseProject(bg))
		}
		if kept, err := r.SignOut(bg, false); err != nil || kept.Changes != 1 || len(r.shelf.erased) > 0 {
			t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
		}
	}
	r := newRig(t).in("ann").openAt("a")
	r.omni.Fail(func(string, string) (int, string, string) { return 502, "", "" })
	if kept, err := r.SignOut(bg, false); err != nil || kept.Any() || len(r.shelf.erased) != 1 {
		t.Errorf("untouched: kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
}

// The browser's storage does not answer. That is as good as storing nothing.
func TestSignOut_TheStorageHangs(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.storeTime = 10 * time.Millisecond
	r.omni.Fail(func(string, string) (int, string, string) { return 502, "", "" })
	r.edit("a", "two\n")
	r.shelf.hangs.Store(true)
	ctx, cancel := context.WithTimeout(bg, 100*time.Millisecond) // the engine waits longer
	defer cancel()
	r.send(ctx)
	if err := r.stored(bg); !errors.Is(err, ErrNotKept) {
		t.Errorf("stored = %v", err)
	}
	if kept, err := r.SignOut(bg, false); kept.Changes != 1 || !errors.Is(err, ErrNotKept) || r.page("a") != "two\n" {
		t.Errorf("kept %+v, %v", kept, err)
	}
}

// A project that is closed gets a file in the place of one that is too large for a browser.
// The server has the large one only, so the copy is kept.
func TestSignOut_InThePlaceOfALargeFile(t *testing.T) {
	for _, open := range []bool{false, true} {
		r := newRig(t).in("ann")
		r.omni.Push("", map[string]string{"b/large": strings.Repeat("x", 6<<20)})
		r.openAt("b")
		file := filepath.Join(r.Dir("b"), "large")
		if _, err := os.Stat(file); err == nil {
			t.Fatal("it was loaded")
		}
		if !open {
			r.openAt("a")
		}
		r.must(os.WriteFile(file, []byte("ann's\n"), 0o644))
		if kept, err := r.SignOut(bg, false); err != nil || kept.Changes != 1 || len(r.shelf.erased) > 0 {
			t.Errorf("open %v: kept %+v, %v, erased %v", open, kept, err, r.shelf.erased)
		}
	}
}

// Ann copies a file, and the first request does not get through. There was no draft, so nobody
// published or discarded it: signing out sends the copy when the server is there again.
func TestSignOut_AfterALostFirstSend(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.omni.Fail(func(op, _ string) (int, string, string) {
		if op == "git.commit" {
			return 502, "", ""
		}
		return 0, "", ""
	})
	r.must(os.WriteFile(filepath.Join(r.Dir("a"), "copy"), []byte("one\n"), 0o644))
	for range 2 {
		_ = r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) })
		if s := r.State(); errors.Is(s.Sync.Err, projectsync.ErrDraftGone) || !strings.Contains(s.Line().Text, "1 change") {
			t.Errorf("line %+v, %v", s.Line(), s.Sync.Err)
		}
	}
	r.omni.Fail(nil)
	kept, err := r.SignOut(bg, false)
	if err != nil || kept.Any() || len(r.omni.Drafts()) != 1 || r.omni.Files(r.omni.Drafts()[0])["a/copy"] != "one\n" {
		t.Errorf("kept %+v, %v, drafts %v", kept, err, r.omni.Drafts())
	}
}

// Nobody can tell whether the change got there and was taken back since. Signing out does
// not decide that: it is kept, and nothing says that there was a draft.
func TestSignOut_WhenNobodyCanTell(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	lost := true
	r.omni.Fail(func(op, _ string) (int, string, string) {
		if op == "git.log" {
			return 403, "", ""
		}
		if op == "git.commit" && lost {
			return 502, "", ""
		}
		return 0, "", ""
	})
	r.must(os.WriteFile(filepath.Join(r.Dir("a"), "copy"), []byte("one\n"), 0o644))
	_ = r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) })
	r.omni.Push("", map[string]string{"README.md": "other\n"})
	lost = false
	_ = r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) })
	s := r.State()
	if !errors.Is(s.Sync.Err, projectsync.ErrMaybeSent) || s.Line().Tone != Warning || strings.Contains(s.Line().Why, "published") {
		t.Errorf("line %+v, %v", s.Line(), s.Sync.Err)
	}
	if kept, err := r.SignOut(bg, false); err != nil || kept.Changes != 1 || len(r.omni.Drafts()) > 0 || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, drafts %v", kept, err, r.omni.Drafts())
	}
	r.in("ann").openAt("a")
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	if ds := r.omni.Drafts(); len(ds) != 1 || r.omni.Files(ds[0])["a/copy"] != "one\n" {
		t.Errorf("drafts %v", ds)
	}
}

// Changes are held, and the server is away for a moment: the last thing the status tells of is
// that. It answers again when the person signs out, who still has not said what is to happen.
func TestSignOut_HeldWhileAway(t *testing.T) {
	for name, hold := range map[string]func(*rig){
		"the draft is gone": func(r *rig) {
			r.edit("a", "two\n")
			r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
			r.omni.Discard(r.omni.Drafts()[0])
		},
		"nobody can tell": func(r *rig) {
			r.omni.Fail(func(op, _ string) (int, string, string) {
				if op == "git.commit" {
					return 502, "", ""
				}
				return 0, "", ""
			})
			r.must(os.WriteFile(filepath.Join(r.Dir("a"), "copy"), []byte("one\n"), 0o644))
			_ = r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) })
			r.omni.Push("", map[string]string{"README.md": "other\n"})
			r.omni.Fail(func(op, _ string) (int, string, string) {
				if op == "git.log" {
					return 403, "", ""
				}
				return 0, "", ""
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t).in("ann").openAt("a")
			hold(r)
			_ = r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) })
			held := r.State()
			if held.Line().Tone != Warning || held.Sync.Saved() {
				t.Fatalf("%+v, %+v", held.Line(), held.Sync)
			}
			r.omni.Fail(func(string, string) (int, string, string) { return 502, "", "" })
			_ = r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) })
			s := r.State()
			if l := s.Line(); !errors.Is(s.Sync.Err, projectsync.ErrOffline) || l.Text != held.Line().Text ||
				!strings.Contains(l.Why, held.Line().Why) || !strings.Contains(l.Why, "does not answer") || strings.Contains(l.Why, "as soon as") {
				t.Errorf("without a server: %+v, %v", l, s.Sync.Err)
			}
			r.omni.Fail(nil)
			kept, err := r.SignOut(bg, false)
			if err != nil || kept.Changes != 1 || len(r.omni.Drafts()) > 0 || len(r.shelf.erased) > 0 {
				t.Errorf("kept %+v, %v, drafts %v, erased %v", kept, err, r.omni.Drafts(), r.shelf.erased)
			}
		})
	}
}
