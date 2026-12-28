package serverproject

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/projectfs"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/session"
	"example.com/garnish/app/viewer"
	"example.com/garnish/internal/fakeomni"
	"example.com/garnish/internal/testconfig"
	"example.com/garnish/internal/testwait"
)

var bg = context.Background()

// shelf is a Storage in a folder: who is mounted has root, the others are beside it.
type shelf struct {
	t      *testing.T
	root   string
	mu     sync.Mutex
	user   string
	erased []string
	unsent bool
	memory atomic.Bool  // the browser stores nothing
	busy   error        // what Mount answers
	flush  func() error // what Flush does, nil for nothing; set by flushes
	hangs  atomic.Bool  // Flush never answers
}

// flushes sets what Flush does from now on. An engine may be running.
func (s *shelf) flushes(f func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush = f
}

func (s *shelf) storage() Storage {
	aside := func(user string) string { return s.root + "-" + user }
	return Storage{
		Root: s.root,
		Mount: func(_ context.Context, user string) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.busy != nil {
				return s.busy
			}
			if s.user != "" {
				s.t.Errorf("%s is mounted over %s", user, s.user)
			}
			s.user = user
			if os.Rename(aside(user), s.root) != nil {
				return os.MkdirAll(s.root, 0o755)
			}
			return nil
		},
		Unmount: func(context.Context) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			err := os.Rename(s.root, aside(s.user))
			s.user, s.unsent = "", false
			return err
		},
		Erase: func(context.Context) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.erased = append(s.erased, s.user)
			s.user, s.unsent = "", false
			return os.RemoveAll(s.root)
		},
		Flush: func(ctx context.Context) error {
			if s.hangs.Load() {
				<-ctx.Done()
				return ctx.Err()
			}
			s.mu.Lock()
			flush := s.flush
			s.mu.Unlock()
			if flush == nil {
				return nil
			}
			return flush()
		},
		SetUnsent: func(yes bool) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.unsent = yes
		},
		Persistent: func() bool { return !s.memory.Load() },
		LastError:  func() error { return nil },
		OnStatus:   func(func()) func() { return func() {} },
	}
}

func (s *shelf) warns() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unsent
}

type rig struct {
	*Host
	t     *testing.T
	omni  *fakeomni.Server
	shelf *shelf
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, shelf: &shelf{t: t, root: filepath.Join(t.TempDir(), "repo")}, omni: fakeomni.New(map[string]string{
		"README.md": "top\n", "a/garnish.json": "{}", "a/page": "one\n", "b/garnish.json": "{}", "b/page": "b\n"})}
	srv := httptest.NewServer(r.omni)
	t.Cleanup(srv.Close)
	r.Host = New(Config{
		Storage: r.shelf.storage(), Server: "test", Busy: func(string) bool { return false },
		Remote: func(token func() string) projectsync.Remote {
			return projectsync.NewHTTPRemote(func() (string, string) { return srv.URL, token() })
		},
		Tune: func(c *projectsync.Config) {
			c.Settle, c.Debounce, c.ScanEvery = time.Millisecond, time.Hour, time.Hour // tests flush
		},
	})
	t.Cleanup(r.Host.Close)
	return r
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func is(user string) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) { return user, nil }
}

func (r *rig) in(user string) *rig {
	r.t.Helper()
	r.must(r.SignIn(bg, "token of "+user, is(user)))
	return r
}

func (r *rig) openAt(folder string) *rig {
	r.t.Helper()
	r.must(r.Open(bg, folder, nil))
	return r
}

func (r *rig) edit(folder, text string) {
	r.t.Helper()
	r.must(r.Exclusive(func() error { return os.WriteFile(filepath.Join(r.Dir(folder), "page"), []byte(text), 0o644) }))
}

func (r *rig) page(folder string) string {
	b, _ := os.ReadFile(filepath.Join(r.Dir(folder), "page"))
	return string(b)
}

func (r *rig) draftHas(want string) {
	r.t.Helper()
	d := r.omni.Drafts()
	if len(d) != 1 || r.omni.Files(d[0])["a/page"] != want {
		r.t.Errorf("drafts %v, want one with %q", d, want)
	}
}

func TestSignOut_ErasesWhatIsOnTheServer(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.edit("a", "two\n")
	kept, err := r.SignOut(bg, false)
	if kept.Changes != 0 || err != nil || !slices.Equal(r.shelf.erased, []string{"ann"}) {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
	r.draftHas("two\n")
	if s := r.State(); s.User != "" || s.Project != nil {
		t.Errorf("state %+v", s)
	}
}

func TestSignOut_KeepsWhatIsNot(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.omni.Offline(true)
	r.edit("a", "two\n")
	kept, err := r.SignOut(bg, false)
	if kept.Changes != 1 || err != nil || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
	r.in("bea")
	if _, ok := r.Last(); ok || r.page("a") != "" {
		t.Error("bea has ann's project")
	}
	r.in("ann")
	if folder, ok := r.Last(); !ok || folder != "a" {
		t.Errorf("last %q, %v", folder, ok)
	}
	r.openAt("a") // offline
	if r.page("a") != "two\n" || len(r.State().Sync.Waiting) != 1 {
		t.Errorf("%q, %v", r.page("a"), r.State().Sync.Waiting)
	}
	r.omni.Offline(false)
	if kept, err := r.SignOut(bg, false); kept.Changes != 0 || err != nil {
		t.Errorf("kept %+v, %v", kept, err)
	}
	r.draftHas("two\n")
}

// A project that is not open may have changes too.
func TestSignOut_LooksAtEveryProject(t *testing.T) {
	r := newRig(t).in("ann").openAt("a").openAt("b").openAt("a")
	r.omni.Offline(true)
	r.edit("a", "two\n")
	r.openAt("b")
	if kept, err := r.SignOut(bg, false); kept.Changes != 1 || err != nil || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
}

// A file that is never sent is only here, so the copy stays, and it says which file.
func TestSignOut_KeepsIgnoredFiles(t *testing.T) {
	r := newRig(t)
	r.omni.Push("", map[string]string{"a/.gitignore": "*.local\n"})
	r.in("ann").openAt("a")
	r.must(os.WriteFile(filepath.Join(r.Dir("a"), "notes.local"), []byte("mine\n"), 0o644))
	r.edit("a", "two\n")
	r.shelf.memory.Store(true)
	if kept, err := r.SignOut(bg, false); !errors.Is(err, ErrNotKept) || !slices.Equal(kept.Ignored, []string{"a/notes.local"}) {
		t.Errorf("not stored: kept %+v, %v", kept, err)
	}
	r.shelf.memory.Store(false)
	if kept, err := r.SignOut(bg, false); err != nil || kept.Changes != 0 || !slices.Equal(kept.Ignored, []string{"a/notes.local"}) || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
	r.draftHas("two\n")
	r.in("ann").openAt("b") // the project with the file is not the open one
	if kept, err := r.SignOut(bg, false); err != nil || !slices.Equal(kept.Ignored, []string{"a/notes.local"}) || len(r.shelf.erased) > 0 {
		t.Errorf("another project: kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
	r.in("ann").openAt("a")
	if b, _ := os.ReadFile(filepath.Join(r.Dir("a"), "notes.local")); string(b) != "mine\n" {
		t.Errorf("back again it has %q", b)
	}
}

// In memory only is not all that the browser may have: nothing is erased for it.
func TestSignOut_InMemoryErasesNothing(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.shelf.memory.Store(true)
	if kept, err := r.SignOut(bg, false); kept.Any() || err != nil || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
}

func TestSignOut_DamagedIndexErasesNothing(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.must(r.CloseProject(bg))
	r.must(os.WriteFile(r.indexFile(), []byte("{"), 0o600))
	if kept, err := r.SignOut(bg, false); kept.Changes != 1 || err != nil || len(r.shelf.erased) > 0 {
		t.Errorf("kept %+v, %v, erased %v", kept, err, r.shelf.erased)
	}
}

func TestSignOut_AsksBeforeItLoses(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.shelf.memory.Store(true)
	r.omni.Offline(true)
	r.edit("a", "two\n")
	if kept, err := r.SignOut(bg, false); kept.Changes != 1 || !errors.Is(err, ErrNotKept) {
		t.Fatalf("kept %+v, %v", kept, err)
	}
	if s := r.State(); s.User != "ann" || s.Project == nil || !s.Unstored || !r.shelf.warns() {
		t.Errorf("after the refusal: %+v, warns %v", s, r.shelf.warns())
	}
	if _, err := r.SignOut(bg, true); err != nil || !slices.Equal(r.shelf.erased, []string{"ann"}) {
		t.Errorf("%v, erased %v", err, r.shelf.erased)
	}
}

// Ann's last changes go out with Ann's token, though Bea has signed in.
func TestSignIn_AnotherPerson(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.edit("a", "two\n")
	var tokens []string
	r.omni.Fail(func(op, token string) (int, string, string) { tokens = append(tokens, token); return 0, "", "" })
	r.in("bea")
	if got := slices.Compact(tokens); !slices.Equal(got, []string{"token of ann"}) {
		t.Errorf("asked with %q", got)
	}
	r.draftHas("two\n")
	if r.State().User != "bea" || r.State().Project != nil {
		t.Errorf("%+v", r.State())
	}
}

func TestSignIn_NoCopy(t *testing.T) {
	r := newRig(t)
	r.shelf.busy = projectfs.ErrOtherTab
	if err := r.SignIn(bg, "x", is("ann")); !errors.Is(err, projectfs.ErrOtherTab) || r.State().Line().Text != "Open in another tab" {
		t.Errorf("%v, %+v", err, r.State().Line())
	}
	if err := r.Open(bg, "a", nil); !errors.Is(err, ErrNoCopy) {
		t.Errorf("Open: %v", err)
	}
	r.shelf.busy = projectfs.ErrUnreadable
	if err := r.SignIn(bg, "x", is("ann")); !errors.Is(err, projectfs.ErrUnreadable) || r.State().Line().Text != "Projects cannot be read" {
		t.Errorf("%v, %+v", err, r.State().Line())
	}
	if _, err := r.SignOut(bg, false); err != nil || len(r.shelf.erased) > 0 {
		t.Errorf("signing out: %v, erased %v", err, r.shelf.erased)
	}
	r.shelf.busy = nil
	r.in("ann")
	if r.State().NoCopy != nil {
		t.Error("still no copy")
	}
}

// Looking around writes nothing on the server.
func TestOpen_MakesNoDraft(t *testing.T) {
	r := newRig(t).in("ann").openAt("a").openAt("b").openAt("a")
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	if d := r.omni.Drafts(); len(d) > 0 {
		t.Errorf("drafts %v", d)
	}
	if l := r.State().Line(); l.Text != "Main version" || r.shelf.warns() {
		t.Errorf("%+v", l)
	}
}

func TestOpen_FailureKeepsTheOther(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.omni.Offline(true)
	if err := r.Open(bg, "b", nil); !errors.Is(err, projectsync.ErrOffline) {
		t.Errorf("Open: %v", err)
	}
	s := r.State()
	if s.Project == nil || s.Project.Folder != "a" || s.Opening != nil {
		t.Errorf("%+v", s)
	}
	if folder, _ := r.Last(); folder != "a" {
		t.Errorf("last %q", folder)
	}
}

func TestOpen_OnADraftAndBack(t *testing.T) {
	r := newRig(t)
	r.omni.Push("d", map[string]string{"a/page": "draft\n"})
	r.in("ann")
	d, main := "d", ""
	r.must(r.Open(bg, "a", &d))
	if r.page("a") != "draft\n" || r.State().Line().Text != "Saved to draft d" {
		t.Errorf("%q, %+v", r.page("a"), r.State().Line())
	}
	r.must(r.Open(bg, "a", &main))
	if r.page("a") != "one\n" || r.State().Sync.Draft != "" {
		t.Errorf("%q, %+v", r.page("a"), r.State().Line())
	}
	files, yes := r.Changed()
	if !yes || !slices.ContainsFunc(files, func(f projectsync.FileChange) bool { return f.File == filepath.Join(r.Dir("a"), "page") }) {
		t.Errorf("told %v, %v", files, yes)
	}
}

func scaffold(dir string) error {
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "page"), []byte("new\n"), 0o644)
}

func TestCreate(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	if err := r.Create(bg, "b", scaffold); !errors.Is(err, ErrExists) {
		t.Errorf("over b: %v", err)
	}
	if err := r.Create(bg, "../c", scaffold); err == nil {
		t.Error("a bad name is taken")
	}
	broken := errors.New("broken")
	if err := r.Create(bg, "c", func(dir string) error { _ = scaffold(dir); return broken }); !errors.Is(err, broken) {
		t.Errorf("a broken scaffold: %v", err)
	}
	if s := r.State(); s.Project.Folder != "a" || r.page("c") != "" {
		t.Errorf("after it: %+v, %q", s.Project, r.page("c"))
	}
	r.must(r.Create(bg, "c", scaffold))
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	d := r.omni.Drafts()
	if len(d) != 1 || r.omni.Files(d[0])["c/page"] != "new\n" || r.omni.Files("")["c/page"] != "" {
		t.Errorf("drafts %v", d)
	}
	if err := r.Create(bg, "c", scaffold); !errors.Is(err, ErrExists) {
		t.Errorf("twice: %v", err)
	}
	r.must(r.Do(func(e *projectsync.Engine) error {
		shown, err := e.PreviewDiscard(bg)
		if err != nil {
			return err
		}
		return e.DiscardDraft(bg, shown.Seen)
	}))
	r.must(r.Create(bg, "c", scaffold))
}

// A page that goes to the background may never come back.
func TestSetVisible_SendsOnTheWayOut(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.edit("a", "two\n")
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) })) // sees the edit
	testwait.Until(t, 10*time.Second, "the edit is known", func() bool { return !r.State().Sync.Saved() })
	r.SetVisible(false)
	testwait.Until(t, 10*time.Second, "it is sent", func() bool { return r.State().Sync.Saved() })
	r.draftHas("two\n")
}

// Changes whose draft somebody else discarded go into no new draft by themselves.
func TestDraftGone_IsLeftToThePerson(t *testing.T) {
	r := newRig(t).in("ann").openAt("a")
	r.edit("a", "two\n")
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	r.omni.Discard(r.omni.Drafts()[0])
	_ = r.Do(func(e *projectsync.Engine) error { return e.Pull(bg) })
	if l := r.State().Line(); l.Text != "The draft is gone" {
		t.Fatalf("%+v", l)
	}
	r.SetVisible(false)
	kept, err := r.SignOut(bg, false)
	if kept.Changes == 0 || err != nil || len(r.omni.Drafts()) > 0 {
		t.Errorf("kept %+v, %v, drafts %v", kept, err, r.omni.Drafts())
	}
}

func TestBadName(t *testing.T) {
	for _, good := range []string{"a", "lab-orders", "teams/lab_2"} {
		if why := BadName(good); why != "" {
			t.Errorf("%q: %s", good, why)
		}
	}
	for _, bad := range []string{"", "Lab", "1a", "a b", "a//b", "/a", "a/", "..", "a/../b", ".git", strings.Repeat("a", 61), "é"} {
		if BadName(bad) == "" {
			t.Errorf("%q is taken", bad)
		}
	}
}

// What each way a server can fail says to the person.
// The person moves a page to where the main version has another one by now, and the main version
// has changed the old one. Both sides of each question are texts that somebody wrote, and the
// page of the draft is published as it is.
func TestPublish_AMovedPage(t *testing.T) {
	text := func(second string) string { return "1\n" + second + "\n3\n4\n5\n6\n7\n" }
	r := newRig(t)
	r.omni.Push("", map[string]string{"a/old": text("2")})
	r.in("ann").openAt("a")
	r.must(os.Remove(filepath.Join(r.Dir("a"), "old")))
	r.must(os.WriteFile(filepath.Join(r.Dir("a"), "new"), []byte(text("ann's")), 0o644))
	r.must(r.Do(func(e *projectsync.Engine) error { return e.Flush(bg) }))
	r.omni.Push("", map[string]string{"a/old": text("bea's"), "a/new": "another\n"})
	publish := func() error {
		return r.Do(func(e *projectsync.Engine) error { return e.Publish(bg, "") })
	}
	var unsent *projectsync.UnsentError
	if err := publish(); !errors.As(err, &unsent) {
		t.Fatalf("Publish = %v", err)
	}
	want := map[string][2]string{"a/new": {text("ann's"), "another\n"}, "a/old": {"", text("bea's")}}
	for _, c := range r.State().Sync.Conflicts {
		r.must(r.Do(func(e *projectsync.Engine) error {
			shown, err := e.Compare(bg, c.Path)
			if err != nil {
				return err
			}
			if got := [2]string{string(shown.Mine), string(shown.Theirs)}; got != want[c.Path] {
				t.Errorf("%s: %q, want %q", c.Path, got, want[c.Path])
			}
			delete(want, c.Path)
			return e.Resolve(bg, c.Path, projectsync.Mine, shown.Seen)
		}))
	}
	if len(want) > 0 {
		t.Errorf("not asked about %v", want)
	}
	r.must(publish())
	got := r.omni.Files("")
	if old, there := got["a/old"]; there || got["a/new"] != text("ann's") {
		t.Errorf("published %q, and %q", got["a/new"], old)
	}
}

func TestExplain(t *testing.T) {
	r := newRig(t).in("ann")
	for _, c := range []struct {
		status        int
		code, message string
		want          string
	}{
		{-1, "", "", "does not answer"},
		{401, "", "no", "Sign out and in again"},
		{403, "", "not authorized", "Ask whoever runs it"},
		{503, "", `no plugin registered for "git.ls"`, "git plugin is not installed"},
	} {
		r.omni.Fail(func(string, string) (int, string, string) { return c.status, c.code, c.message })
		if got := Explain(r.Open(bg, "a", nil)); !strings.Contains(got, c.want) {
			t.Errorf("%d %s: %q, want %q", c.status, c.message, got, c.want)
		}
	}
	r.omni.Fail(func(op, _ string) (int, string, string) {
		if op == "git.read_many" {
			return 503, "", fmt.Sprintf("no plugin registered for %q", op)
		}
		return 0, "", ""
	})
	if got := Explain(r.Open(bg, "a", nil)); !strings.Contains(got, "too old") {
		t.Errorf("without read_many: %q", got)
	}
	if Explain(nil) != "" || Explain(context.Canceled) != "" {
		t.Error("nothing is something")
	}
}

func TestLine(t *testing.T) {
	open := func(s projectsync.Status) State { return State{User: "ann", Project: &Project{Folder: "a"}, Sync: s} }
	one := []string{"a/page"}
	offline := &projectsync.RemoteError{Kind: projectsync.ErrOffline}
	for _, c := range []struct {
		state State
		text  string
		tone  Tone
	}{
		{State{}, "", Calm},
		{State{User: "ann", Opening: &Opening{Loaded: 3, ToLoad: 9}}, "Loading 3 of 9", Working},
		{open(projectsync.Status{}), "Main version", Calm},
		{open(projectsync.Status{Phase: projectsync.PhaseFetching, Draft: "x"}), "Saved to draft x", Calm},
		{open(projectsync.Status{Waiting: one}), "Sending…", Working},
		{open(projectsync.Status{Waiting: one, Err: offline}), "1 change waiting", Warning},
		{open(projectsync.Status{Err: offline}), "Main version", Calm},
		{open(projectsync.Status{Waiting: one, Err: projectsync.ErrMaybeSent, Held: projectsync.ErrMaybeSent}), "1 change waiting", Warning},
		{open(projectsync.Status{Waiting: one, Err: offline, Held: projectsync.ErrMaybeSent}), "1 change waiting", Warning},
		{open(projectsync.Status{Waiting: one, Err: offline, Held: projectsync.ErrDraftGone}), "The draft is gone", Warning},
		{open(projectsync.Status{Waiting: one, Err: &projectsync.RemoteError{Kind: projectsync.ErrDenied}}), "Not allowed to save", Warning},
		{open(projectsync.Status{Waiting: one, Conflicts: make([]projectsync.Conflict, 2)}), "2 conflicts", Warning},
		{open(projectsync.Status{Missing: one}), "1 missing file", Warning},
		{State{User: "ann", Project: &Project{Folder: "a"}, Unstored: true, Sync: projectsync.Status{Ignored: one}}, "1 file only in this tab", Warning},
		{open(projectsync.Status{Phase: projectsync.PhasePublishing}), "Publishing…", Working},
		{open(projectsync.Status{Waiting: one, Unsendable: []projectsync.FileNote{{Path: "x", Why: "y"}}}), "1 file not sent", Warning},
	} {
		if got := c.state.Line(); got.Text != c.text || got.Tone != c.tone {
			t.Errorf("%+v: %+v, want %q", c.state.Sync, got, c.text)
		}
	}
}

func TestWho_WorksOffline(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "viewer.json")
	calls := 0
	online := func(context.Context) (string, error) { calls++; return "ann", nil }
	offline := func(context.Context) (string, error) { return "", errors.New("no answer") }
	nobody := func(context.Context) (string, error) { return "", viewer.ErrNoViewer }
	if id, err := Who(bg, file, "key-1", offline); id != "" || !errors.Is(err, projectsync.ErrOffline) {
		t.Errorf("unknown: %q, %v", id, err)
	}
	if id, err := Who(bg, file, "key-1", online); id != "ann" || err != nil || calls != 1 {
		t.Errorf("asked: %q, %v", id, err)
	}
	if id, err := Who(bg, file, "key-1", offline); id != "ann" || err != nil {
		t.Errorf("offline: %q, %v", id, err)
	}
	if id, err := Who(bg, file, "key-2", offline); id != "" || err == nil {
		t.Errorf("another key: %q, %v", id, err)
	}
	if _, err := Who(bg, file, "key-1", nobody); !errors.Is(err, projectsync.ErrSignedOut) {
		t.Errorf("a key that is not taken: %v", err)
	}
	rejected := func(context.Context) (string, error) { return "", gql.AuthError("no such key") }
	if _, err := Who(bg, file, "key-1", rejected); !errors.Is(err, projectsync.ErrSignedOut) {
		t.Errorf("a key that was revoked: %v", err)
	}
	if b, _ := os.ReadFile(file); strings.Contains(string(b), "key-1") {
		t.Error("the key itself is in the file")
	}
}

func TestChanges(t *testing.T) {
	long := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	for _, c := range []struct{ a, b, want string }{
		{"a\n", "a\n", ""},
		{"", "a\nb\n", "+ a\n+ b\n"},
		{"a\nb\n", "", "- a\n- b\n"},
		{long, strings.Replace(long, "5\n", "five\n", 1), "  3\n  4\n- 5\n+ five\n  6\n  7\n"},
		{long, "0\n" + long + "10\n", "+ 0\n  1\n  2\n…\n  8\n  9\n+ 10\n"},
	} {
		if got := Changes(c.a, c.b); got != c.want {
			t.Errorf("%q to %q:\n%s", c.a, c.b, got)
		}
	}
}

// The projects of the next person are in the folders of the last one's.
func TestSession_IsThePersons(t *testing.T) {
	testconfig.Redirect(t)
	session.EnablePersistence()
	r := newRig(t).in("ann").openAt("a")
	page := filepath.Join(r.Dir("a"), "page")
	r.must(session.SaveProject(r.Dir("a"), 3, page))
	if at := session.Load().ForProject(r.Dir("a")); at.Document != page {
		t.Errorf("ann is at %+v", at)
	}
	if _, err := r.SignOut(bg, false); err != nil {
		t.Fatal(err)
	}
	r.in("bea").openAt("a")
	if at := session.Load().ForProject(r.Dir("a")); at.Document != "" || at.Tab != 0 {
		t.Errorf("bea is at %+v", at)
	}
}
