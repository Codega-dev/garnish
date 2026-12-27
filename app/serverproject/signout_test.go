package serverproject

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/projectsync"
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

// The page goes away as soon as SignOut or AddEdits returns. A browser takes a moment to
// store what was written, and may find only then that it has no room.
func TestStoredWhenThePageGoes(t *testing.T) {
	t.Run("edits", func(t *testing.T) {
		r := newRig(t).in("ann")
		stored := ""
		r.shelf.flush = func() error {
			b, err := os.ReadFile(r.shelf.root + "/edits.json")
			stored = string(b)
			return err
		}
		r.must(r.AddEdits(bg, "ann", []Edits{{Page: "a page"}}))
		if !strings.Contains(stored, "a page") {
			t.Errorf("AddEdits returned, and the browser has %q", stored)
		}
	})
	t.Run("the engine's state", func(t *testing.T) {
		r := newRig(t).in("ann").openAt("a")
		var stored atomic.Int32
		r.shelf.flush = func() error { stored.Add(1); return nil }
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
		r.shelf.flush = func() error { return errors.New("the browser's storage is full") }
		kept, err := r.SignOut(soon(t), false)
		if kept.Changes != 1 || !errors.Is(err, ErrNotKept) || !strings.Contains(err.Error(), "full") {
			t.Fatalf("kept %+v, %v", kept, err)
		}
		if s := r.State(); s.User != "ann" || s.Project == nil || r.page("a") != "two\n" {
			t.Errorf("after the refusal: %+v, %q", s, r.page("a"))
		}
		r.shelf.flush = nil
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
