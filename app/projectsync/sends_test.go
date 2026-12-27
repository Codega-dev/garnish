package projectsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// losing has the next Commit fail in the way f says, and all others get through.
func (c *client) losing(f fault) {
	c.remote.fault = func(m string) fault {
		if m == "Commit" && f != fine {
			defer func() { f = fine }()
			return f
		}
		return fine
	}
}

// A send got through and its answer did not. What others made of it afterwards is theirs
// to decide: nobody's deletion or revert is taken back by the next send.
func TestLostAnswer_ThenOthersUndoIt(t *testing.T) {
	const old = "1\n2\n3\n"
	start := map[string]string{"a": old, "gone": "gone\n", "k": "k"}
	for name, tc := range map[string]struct {
		ann, bea map[string]string
		draft    map[string]string // what the draft has then, and ann's folder
		conflict bool
	}{
		"a new file is deleted":      {ann: one("n", "new\n"), bea: one("n", ""), draft: map[string]string{"a": old, "gone": "gone\n"}},
		"a line is taken out":        {ann: one("a", "1\n2\n3\nann\n"), bea: one("a", old), draft: map[string]string{"a": old, "gone": "gone\n"}},
		"a line is taken out of two": {ann: one("a", "ann\n1\n2\n3\nann\n"), bea: one("a", "ann\n1\n2\n3\n"), draft: map[string]string{"a": "ann\n1\n2\n3\n", "gone": "gone\n"}},
		"a deleted file is restored": {ann: one("gone", ""), bea: one("gone", "gone\n"), draft: map[string]string{"a": old, "gone": "gone\n"}},
		"both files of a move":       {ann: map[string]string{"gone": "", "n": "gone\n"}, bea: map[string]string{"gone": "gone\n", "n": ""}, draft: map[string]string{"a": old, "gone": "gone\n"}},
	} {
		for _, firstSend := range []bool{false, true} { // it makes the draft
			for _, restart := range []bool{false, true} {
				for _, logs := range []int{0, 2} { // 2: the history does not go back so far
					t.Run(fmt.Sprintf("%s/makes the draft %v/restart %v/logs %d", name, firstSend, restart, logs), func(t *testing.T) {
						repo := newFakeRepo(start)
						ann := newClient(t, repo, "").open()
						k := "k"
						if !firstSend {
							ann.write("k", "k2")
							ann.flush()
							k = "k2"
						}
						ann.losing(lostAnswer)
						for p, s := range tc.ann {
							if s == "" {
								ann.remove(p)
							} else {
								ann.write(p, s)
							}
						}
						if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) {
							t.Fatal(err)
						}
						d := onlyDraft(t, repo)
						repo.push(d, tc.bea)
						repo.push(d, one("other", "bea\n"))
						repo.logs = logs
						if restart {
							ann.open()
						}
						if err := ann.e.Flush(bg); err != nil {
							t.Fatalf("%v, %+v", err, ann.e.Status())
						}
						want := map[string]string{"k": k, "other": "bea\n"}
						for p, s := range tc.draft {
							want[p] = s
						}
						same(t, "draft", repo.files(d), want)
						same(t, "ann", ann.files(), want)
						if len(ann.e.st.Sends) > 0 {
							t.Errorf("sends left: %+v", ann.e.st.Sends)
						}
					})
				}
			}
		}
	}
}

// Ann goes on with the file before she hears of it. Now both have changed what she sent.
func TestLostAnswer_ThenBothGoOn(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": lines, "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("k", "k2")
	ann.flush()
	d := onlyDraft(t, repo)
	ann.losing(lostAnswer)
	ann.write("a", "ann\n"+lines)
	ann.write("n", "new\n")
	_ = ann.e.Flush(bg)
	repo.push(d, map[string]string{"a": lines + "bea\n", "n": ""}) // without ann's line
	ann.write("a", "ann\n"+lines+"ann too\n")
	ann.write("n", "new\nmore\n")
	if err := ann.e.Flush(bg); err == nil {
		t.Error("Flush says all is sent")
	}
	st := ann.e.Status()
	if len(st.Conflicts) != 2 || st.Conflicts[1].Path != "n" || st.Conflicts[1].Why != whyDeletedOut {
		t.Errorf("conflicts %+v", st.Conflicts)
	}
	if got := repo.files(d); got["a"] != lines+"bea\n" || got["n"] != "" {
		t.Errorf("the draft was changed: %q", got)
	}
}

// Ordinary work without a connection asks nothing, whatever others do meanwhile and
// however little the server's history tells.
func TestLostRequest_IsQuiet(t *testing.T) {
	for _, logs := range []int{0, 2, 1} {
		for _, firstSend := range []bool{false, true} {
			for _, f := range []fault{lostAsked, lateAsked} {
				t.Run(fmt.Sprintf("logs %d/makes the draft %v/%v", logs, firstSend, f), func(t *testing.T) {
					repo := newFakeRepo(map[string]string{"a": lines, "k": "k", "gone": "gone"})
					ann := newClient(t, repo, "").open()
					where := ""
					if !firstSend {
						ann.write("k", "k2")
						ann.flush()
						where = onlyDraft(t, repo)
					}
					ann.remote.fault = func(m string) fault {
						if m == "Commit" {
							return f
						}
						return fine
					}
					want := map[string]string{"k": repo.files(where)["k"]}
					for i := range 6 {
						text := strings.Repeat("ann\n", i+1)
						ann.write("a", text+lines)
						ann.write("n", text)
						if err := ann.e.Flush(bg); err == nil {
							t.Fatal("sent")
						}
						p := fmt.Sprint("bea", i)
						repo.push(where, one(p, p))
						want[p] = p
						want["a"], want["n"] = text+lines+"bea\n", text
					}
					ann.remove("gone")
					_ = ann.e.Flush(bg)
					repo.push(where, one("a", lines+"bea\n"))
					repo.logs = logs
					ann.remote.fault = nil
					if err := ann.e.Flush(bg); logs == 0 || firstSend {
						if err != nil {
							t.Fatalf("%v, %+v", err, ann.e.Status())
						}
						same(t, "draft", repo.files(onlyDraft(t, repo)), want)
					} else if s := ann.e.Status(); len(s.Conflicts) > 1 || len(s.Conflicts) == 1 && s.Conflicts[0].Path != "gone" {
						// Only of the deletion the server has nothing to say.
						t.Errorf("%v, %+v", err, s.Conflicts)
					}
					// The late ones are too late.
					before := repo.files(onlyDraft(t, repo))
					ann.remote.arrive()
					same(t, "draft", repo.files(ann.e.Status().Draft), before)
				})
			}
		}
	}
}

// Nobody can tell whether the send was there: then the person is asked, and nothing is
// done before.
func TestLostAnswer_CannotBeTold(t *testing.T) {
	for _, side := range []Side{Mine, Theirs} {
		for _, dumb := range []bool{false, true} { // the server tells no history at all
			t.Run(fmt.Sprintf("%s/%v", side, dumb), func(t *testing.T) {
				repo := newFakeRepo(map[string]string{"a": lines, "k": "k"})
				ann := newClient(t, repo, "").open()
				ann.write("k", "k2")
				ann.flush()
				d := onlyDraft(t, repo)
				ann.losing(lostAsked)
				ann.write("n", "new\n")
				_ = ann.e.Flush(bg)
				repo.push(d, one("old", "new\n")) // the server knows the content, from elsewhere
				repo.push(d, one("old", ""))
				if repo.logs = 1; dumb {
					was := ann.remote.fault
					ann.remote.fault = func(m string) fault {
						if m == "Log" {
							return denied
						}
						return was(m)
					}
				}
				var unsent *UnsentError
				if err := ann.e.Flush(bg); !errors.As(err, &unsent) {
					t.Fatal(err)
				}
				for range 2 {
					if s := ann.e.Status(); len(s.Conflicts) != 1 || s.Conflicts[0].Why != whyUnsure || repo.files(d)["n"] != "" {
						t.Fatalf("status %+v", s)
					}
					ann.open()
				}
				ann.write("n", "new\nmore\n")
				if err := ann.e.Flush(bg); err == nil || repo.files(d)["n"] != "" {
					t.Fatalf("sent without an answer: %v", err)
				}
				if err := ann.resolve("n", side); err != nil {
					t.Fatal(err)
				}
				want := map[Side]string{Mine: "new\nmore\n"}[side]
				if repo.files(d)["n"] != want || ann.files()["n"] != want || !ann.e.Status().Saved() {
					t.Errorf("there %q, here %q", repo.files(d)["n"], ann.files()["n"])
				}
			})
		}
	}
}

// The history cannot be asked now: nothing is settled and nothing is sent.
func TestLostAnswer_AsksAgain(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a", "k": "k"})
	ann := newClient(t, repo, "").open()
	ann.write("k", "k2")
	ann.flush()
	d := onlyDraft(t, repo)
	ann.losing(lostAnswer)
	ann.write("n", "new\n")
	_ = ann.e.Flush(bg)
	repo.push(d, one("n", ""))
	ann.failing("Log")
	for range 2 {
		if err := ann.e.Flush(bg); !errors.Is(err, ErrOffline) || repo.files(d)["n"] != "" || ann.files()["n"] == "" {
			t.Fatalf("Flush = %v, there %q, here %q", err, repo.files(d)["n"], ann.files()["n"])
		}
		ann.open()
	}
	ann.failing("")
	ann.flush()
	same(t, "ann", ann.files(), map[string]string{"a": "a", "k": "k2"})
}

// Bea publishes or discards the draft that ann's unanswered send went to.
func TestLostAnswer_ThenTheDraftGoes(t *testing.T) {
	type world struct {
		repo *fakeRepo
		ann  *client
		d    string
	}
	publish := func(t *testing.T, w *world) {
		if a, err := w.repo.publish(w.d, w.repo.drafts[w.d]); err != nil || a.Status != Published {
			t.Fatal(a, err)
		}
	}
	main := func(more map[string]string) map[string]string {
		out := map[string]string{"a": "a", "k": "k"}
		for p, s := range more {
			if out[p] = s; s == "" {
				delete(out, p)
			}
		}
		return out
	}
	for name, tc := range map[string]struct {
		f     fault
		then  func(*testing.T, *world)
		main  map[string]string // the main version's files then, and ann's
		held  bool              // ann's changes wait for her word, here only
		again bool              // they go into another draft
		asked bool              // the main version's history has nothing of the draft's
	}{
		"published": {lostAnswer, publish, one("n", "new\n"), false, false, false},
		"deleted and published": {lostAnswer, func(t *testing.T, w *world) {
			w.repo.push(w.d, map[string]string{"n": "", "bea": "bea"})
			publish(t, w)
		}, one("bea", "bea"), false, false, false},
		"changed and published": {lostAnswer, func(t *testing.T, w *world) {
			w.repo.push(w.d, one("n", "bea\n"))
			publish(t, w)
		}, one("n", "bea\n"), false, false, false},
		"deleted, published, much later": {lostAnswer, func(t *testing.T, w *world) {
			w.repo.push(w.d, one("n", ""))
			publish(t, w)
			w.repo.push("", one("m", "m"))
			w.repo.logs = 1
		}, one("m", "m"), false, false, true},
		"discarded":              {lostAnswer, func(_ *testing.T, w *world) { delete(w.repo.drafts, w.d) }, nil, true, false, false},
		"discarded, never there": {lostAsked, func(_ *testing.T, w *world) { delete(w.repo.drafts, w.d) }, nil, false, true, false},
		"published, never there": {lostAsked, publish, nil, false, true, false},
	} {
		for _, firstSend := range []bool{false, true} {
			if tc.f == lostAsked && firstSend {
				continue // there is no draft
			}
			t.Run(fmt.Sprintf("%s/makes the draft %v", name, firstSend), func(t *testing.T) {
				w := &world{repo: newFakeRepo(map[string]string{"a": "a", "k": "k"})}
				w.ann = newClient(t, w.repo, "").open()
				k := map[string]string{}
				if !firstSend {
					w.ann.write("k", "k2")
					w.ann.flush()
				}
				w.ann.losing(tc.f)
				w.ann.write("n", "new\n")
				_ = w.ann.e.Flush(bg)
				w.d = onlyDraft(t, w.repo)
				if !firstSend && !strings.HasPrefix(name, "discarded") {
					k["k"] = "k2"
				}
				tc.then(t, w)
				for p, s := range tc.main {
					k[p] = s
				}
				same(t, "main", w.repo.files(""), main(k))
				err := w.ann.e.Flush(bg)
				switch {
				case tc.asked:
					if s := w.ann.e.Status(); err == nil || s.Saved() || w.repo.files("")["n"] != "" || len(w.repo.drafts) > 0 ||
						len(s.Conflicts) == 0 && !errors.Is(s.Err, ErrDraftGone) && !errors.Is(s.Err, ErrMaybeSent) {
						t.Fatalf("Flush = %v, %+v, drafts %v", err, s, w.repo.ids())
					}
				case tc.held:
					want := ErrDraftGone
					if firstSend {
						want = ErrMaybeSent // she never heard of a draft
					}
					if !errors.Is(w.ann.e.Status().Err, want) || w.ann.files()["n"] != "new\n" || len(w.repo.drafts) > 0 {
						t.Fatalf("Flush = %v, %+v, drafts %v", err, w.ann.e.Status(), w.repo.ids())
					}
					w.ann.flush() // she wants it
					fallthrough
				case tc.again:
					if got := w.repo.files(onlyDraft(t, w.repo)); got["n"] != "new\n" {
						t.Errorf("draft %q, %v", got, err)
					}
				default:
					if err != nil || len(w.repo.drafts) > 0 {
						t.Fatalf("Flush = %v, %+v, drafts %v", err, w.ann.e.Status(), w.repo.ids())
					}
					same(t, "ann", w.ann.files(), main(k))
				}
			})
		}
	}
}

// What a send's id costs the reader of a history.
// Where a write takes a moment to be there for good, the note of a commit is there before
// that goes out, and what a call has found out is there when it returns: the page may be
// gone right after either.
func TestStored_BeforeACommitAndAtTheEnd(t *testing.T) {
	repo := newFakeRepo(map[string]string{"k": "k"})
	c := newClient(t, repo, "")
	stored := "" // the state that outlives the page
	c.cfg.Stored = func(context.Context) error {
		b, err := os.ReadFile(c.cfg.State)
		stored = string(b)
		return errors.Join(err, errors.New("the browser's storage is full")) // stops nothing
	}
	c.open()
	c.write("n", "new")
	asked := false
	c.remote.during = func(method string) {
		if method == "Commit" {
			asked = true
			if s := c.e.st.Sends; len(s) != 1 || !strings.Contains(stored, s[0].ID) {
				t.Errorf("a commit goes out, and the state that is stored does not know it: %s", stored)
			}
		}
	}
	c.flush()
	b, err := os.ReadFile(c.cfg.State)
	if !asked || err != nil || stored != string(b) || strings.Contains(stored, `"sends"`) {
		t.Errorf("asked %v, %v; stored after Flush:\n%s\nthe state:\n%s", asked, err, stored, b)
	}
}

func TestMessage_EndsWithTheID(t *testing.T) {
	repo := newFakeRepo(map[string]string{"a": "a"})
	c := newClient(t, repo, "").open()
	c.write("a", "b")
	c.flush()
	h, err := repo.history(onlyDraft(t, repo), "a", 1)
	if err != nil || len(h) != 1 || !strings.HasPrefix(h[0].Subject, "Update a [") || len(h[0].Subject) != len("Update a [12345678]") {
		t.Errorf("%q, %v", h, err)
	}
}

// A send landed without an answer, and the folder was lost. What is written at its place
// since comes from nobody who saw that version, so it does not replace it unasked.
func TestLostAnswer_ThenTheFolderIsLost(t *testing.T) {
	repo := newFakeRepo(one("a", "a"))
	c := newClient(t, repo, "").open()
	c.write("n", "sent")
	c.losing(lostAnswer)
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	d := onlyDraft(t, repo)
	c.close()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		t.Fatal(err)
	}
	c.remote.err = &RemoteError{Op: "x", Kind: ErrOffline}
	c.open()
	c.write("n", "made anew")
	c.remote.err = nil
	if err := c.e.Flush(bg); err == nil {
		t.Error("sent without a question")
	}
	if got := c.e.Status().Conflicts; len(got) != 1 || got[0].Path != "n" {
		t.Errorf("conflicts %+v", got)
	}
	same(t, "draft", repo.files(d), map[string]string{"a": "a", "n": "sent"})
}

// She moves a new file to a place that a .gitignore excludes, and only then learns that it
// had got to the server: that copy goes only when she says so.
func TestLateSend_OfAFileThatIsIgnoredNow(t *testing.T) {
	for _, late := range []bool{false, true} {
		for _, edited := range []bool{false, true} {
			repo, c, d := inDraft(t, map[string]string{".gitignore": "*.local\n", "a": "a"})
			c.write("n", "n\n")
			if c.losing(lostAnswer); late {
				c.losing(lateAsked)
			}
			if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
				t.Fatal(err)
			}
			if late {
				c.pull() // it is not there
			}
			c.remove("n")
			if c.write("n.local", "n\n"); edited {
				c.write("n.local", "n2\n")
			}
			if !edited { // some time goes by: then nothing but the content tells
				c.pull()
				for p := range c.e.strays {
					c.e.strays[p] = time.Now().Add(-2 * strayTime)
				}
				c.pull()
			}
			c.remote.arrive()
			var unsent *UnsentError
			if err := c.e.Flush(bg); !errors.As(err, &unsent) || repo.files(d)["n"] != "n\n" {
				t.Fatalf("late %v, edited %v: Flush = %v, draft %v", late, edited, err, repo.files(d))
			}
			if got := c.e.Status().Missing; !slices.Equal(got, []string{"n"}) {
				t.Errorf("missing %v", got)
			}
			if err := c.e.ResolveMissing(bg, []string{"n"}, true); err != nil {
				t.Fatal(err)
			}
			if c.flush(); repo.files(d)["n"] != "" {
				t.Errorf("the draft has it still")
			}
		}
	}
}

// The same for files that went missing and that the person wants back.
func TestLateSend_AfterMissingFilesCameBack(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"a": "a", "k": "k"})
	c.write("a", "sent")
	c.losing(lateAsked)
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.remove("a")
	c.remove("k")
	c.pull()
	if got := c.e.Status().Missing; len(got) != 2 {
		t.Fatalf("missing %v", got)
	}
	if err := c.e.ResolveMissing(bg, []string{"a", "k"}, false); err != nil {
		t.Fatal(err)
	}
	if c.files()["a"] != "a" {
		t.Fatalf("loaded %v", c.files())
	}
	c.remote.arrive()
	c.write("k", "2")
	c.flush()
	want := map[string]string{"a": "sent", "k": "2"}
	same(t, "draft", repo.files(d), want)
	same(t, "folder", c.files(), want)
}

// The send arrives after the folder was lost and loaded again: what was loaded does not
// take back what was sent.
func TestLateSend_AfterTheFolderWasLoadedAgain(t *testing.T) {
	repo, c, d := inDraft(t, map[string]string{"a": "a", "k": "k"})
	c.write("a", "sent")
	c.losing(lateAsked)
	if err := c.e.Flush(bg); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	c.close()
	if err := os.RemoveAll(c.cfg.Root); err != nil {
		t.Fatal(err)
	}
	c.open()
	c.pull()
	if c.files()["a"] != "a" {
		t.Fatalf("loaded %v", c.files())
	}
	c.remote.arrive()
	c.write("k", "2")
	c.flush()
	want := map[string]string{"a": "sent", "k": "2"}
	same(t, "draft", repo.files(d), want)
	same(t, "folder", c.files(), want)
}
