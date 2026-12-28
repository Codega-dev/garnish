//go:build wikireal

package projectsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage/wikireal"
)

// real is the server that cmd/project-e2e holds.
type real struct {
	*wikireal.Server
	t *testing.T
}

// step is a subtest with a server whose failures are its own.
func (s real) step(name string, fn func(real)) {
	s.t.Run(name, func(t *testing.T) { fn(real{s.In(t), t}) })
}

func (s real) token(key func() string) *HTTPRemote {
	return NewHTTPRemote(func() (string, string) { return strings.TrimSuffix(s.Endpoint, "/query"), key() })
}

func (s real) as(who string) *HTTPRemote {
	return s.token(func() string { return s.People[who].Key })
}

// person is a folder of who's on a project, not open yet.
func (s real) person(who, project, draft string) *client {
	c := clientOf(s.t, s.as(who), project)
	c.cfg.Draft = draft
	return c
}

// git reads the bare repository.
func (s real) git(args ...string) []byte {
	s.t.Helper()
	var said bytes.Buffer
	cmd := exec.Command("git", append([]string{"--git-dir", s.Origin}, args...)...)
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, said.Bytes())
	}
	return out
}

func branch(draft string) string {
	if draft == "" {
		return "main"
	}
	return "garnish-draft/" + draft
}

// tree is what the bare repository has below a folder of a draft.
func (s real) tree(draft, folder string) map[string]string {
	s.t.Helper()
	out := map[string]string{}
	for _, entry := range strings.Split(string(s.git("ls-tree", "-r", "-z", branch(draft), "--", folder)), "\x00") {
		if info, p, ok := strings.Cut(entry, "\t"); ok {
			out[p] = string(s.git("cat-file", "blob", strings.Fields(info)[2]))
		}
	}
	return out
}

// sameFiles is same without the contents in what it says.
func (s real) sameFiles(what string, got, want map[string]string) {
	s.t.Helper()
	short := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for p, text := range m {
			if out[p] = text; len(text) > 300 {
				out[p] = fmt.Sprintf("%d bytes, %s", len(text), Version([]byte(text)))
			}
		}
		return out
	}
	same(s.t, what, short(got), short(want))
}

func (s real) want(err, kind error, what string) {
	s.t.Helper()
	if !errors.Is(err, kind) {
		s.t.Fatalf("%s: %v, want %v", what, err, kind)
	}
}

func (s real) timed(what string, fn func() error) {
	s.t.Helper()
	began := time.Now()
	if err := fn(); err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
	s.t.Logf("%s: %v", what, time.Since(began).Round(time.Millisecond))
}

func noise(seed int64, n int) string {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return string(b)
}

const (
	tides, berths = "projects/tides", "projects/berths"
	tidesPage     = tides + "/pages/main_widget.glimmer.go"
	berthsPage    = berths + "/pages/main_widget.glimmer.go"
	survey        = tides + "/assets/survey.bin" // over MaxFile
	pier          = tides + "/assets/pier.png"
)

// change has c write a file of its folder with one text in it replaced.
func (c *client) change(p, from, to string) {
	c.t.Helper()
	raw, err := os.ReadFile(c.path(p))
	if err != nil {
		c.t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(from)) {
		c.t.Fatalf("%s has no %q:\n%s", p, from, raw)
	}
	c.write(p, strings.Replace(string(raw), from, to, 1))
}

// TestReal is the engine against a whole omni server: its sign-in, its roles and the
// channel to the git plugin, which TestOmni leaves out. The first steps need the server
// for themselves; the others run at the same time.
func TestReal(t *testing.T) {
	s := real{wikireal.Open(t), t}
	if s.Origin == "" {
		t.Skip("this server is cmd/wiki-e2e's; go run ./cmd/project-e2e")
	}
	s.step("01_hundreds_of_files", real.testLoad)
	s.step("02_the_largest_message", real.testLimits)
	s.step("03_omni_restarts", real.testRestart)

	s.step("04_projects_and_drafts", real.testProjects)
	s.step("05_open", real.testOpen)
	s.step("06_a_draft_of_two", real.testDraft)
	s.step("07_publish", real.testPublish)
	s.step("08_a_reader", real.testReader)
	s.step("09_signed_out", real.testSignedOut)
	s.step("10_a_large_send", real.testLarge)
	s.step("11_both_at_work", real.testRunning)
	s.step("12_a_lost_folder", real.testLost)
	s.step("13_a_lost_answer", real.testLostAnswer)
	s.step("14_a_moved_file", real.testMoved)
}

// testLoad sends and loads a project of 600 files, as many as a grown one has.
func (s real) testLoad() {
	files := map[string]string{"projects/fleet/garnish.json": `{"version":1,"name":"Fleet"}`}
	size := 0
	for i := range 570 {
		var sb strings.Builder
		fmt.Fprintf(&sb, "package pages // %d\n", i)
		for j := range 40 + i%200 {
			fmt.Fprintf(&sb, "// line %d of ship %d\n", j, i*7919%1000)
		}
		files[fmt.Sprintf("projects/fleet/pages/deck%02d/ship%03d.go", i%20, i)] = sb.String()
	}
	for i := range 29 {
		files[fmt.Sprintf("projects/fleet/assets/ship%02d.png", i)] = noise(int64(i), 120<<10)
	}
	for _, text := range files {
		size += len(text)
	}
	s.t.Logf("%d files, %.1f MB", len(files), float64(size)/1e6)

	a := s.person("eli", "projects/fleet", "")
	a.cfg.Settle = 0 // as in the app
	s.timed("open an empty project", a.tryOpen)
	for p, text := range files {
		a.write(p, text)
	}
	s.timed("send all of them", func() error { return a.e.Flush(bg) })
	draft := a.e.Status().Draft
	s.sameFiles("draft", s.tree(draft, "projects/fleet"), files)
	s.t.Logf("in %d commits", len(strings.Fields(string(s.git("rev-list", "main.."+branch(draft))))))

	b := s.person("emma", "projects/fleet", draft)
	b.cfg.Settle = 0
	calls := map[string]int{}
	b.remote.fault = func(m string) fault { calls[m]++; return fine }
	s.timed("load all of them", b.tryOpen)
	s.t.Logf("calls: %v", calls)
	s.sameFiles("the second folder", b.files(), files)
	s.timed("open again, all here", b.tryOpen)
	s.timed("pull, nothing new", func() error { return b.e.Pull(bg) })
	one := "projects/fleet/pages/deck00/ship000.go"
	a.change(one, "ship 0", "ship zero")
	s.timed("send one file", func() error { return a.e.Flush(bg) })
	s.timed("pull one file", func() error { return b.e.Pull(bg) })
	if !strings.Contains(b.files()[one], "ship zero") {
		s.t.Error("the change did not come")
	}
	s.timed("list the projects", func() error { _, err := Projects(bg, s.as("eli"), draft); return err })
	s.timed("discard the draft", func() error { return a.discard() })
}

// testLimits finds how large a message to the plugin may be, past the engine, and what a
// larger one does.
func (s real) testLimits() {
	eli, rita := s.as("eli"), s.as("rita")
	draft, head, before := "", "", ""
	commit := func(raw int, seed int64) error {
		req := CommitRequest{Draft: draft, Message: "Large", Ops: []Op{{Path: fmt.Sprintf("projects/large-%d.bin", seed), Content: []byte(noise(seed, raw))}}}
		if draft == "" {
			req.NewDraft = "limits"
		}
		ans, err := eli.Commit(bg, req)
		if err == nil && ans.Status != Committed {
			err = fmt.Errorf("status %s", ans.Status)
		}
		if err == nil {
			draft, head, before = ans.Draft, ans.Commit, head
		}
		return err
	}
	const mib = 1 << 20
	for i, wire := range []int{7 * mib, 8*mib - 4<<10, 8 * mib} {
		// What everybody else notices meanwhile.
		ctx, stop := context.WithCancel(bg)
		others := make(chan string)
		go func() {
			calls, longest := 0, time.Duration(0)
			failures := map[string]int{}
			for ctx.Err() == nil {
				began := time.Now()
				if _, err := rita.List(bg, "", "go."); err != nil {
					failures[err.Error()]++
				}
				calls++
				longest = max(longest, time.Since(began))
			}
			others <- fmt.Sprintf("%d calls of somebody else, the longest %v, failed: %v", calls, longest.Round(time.Millisecond), failures)
		}()
		began := time.Now()
		err := commit(wire/4*3, int64(i))
		s.t.Logf("a message of %.3f MiB: %v, %v", float64(wire)/mib, time.Since(began).Round(time.Millisecond), err)
		stop()
		s.t.Logf("  %s", <-others)
		if err != nil && wire < 8*mib {
			s.t.Errorf("MaxSend may be too large: %v", err)
		}
		if took := time.Since(began); err != nil && (!errors.Is(err, ErrTooLarge) || took > 10*time.Second) {
			s.t.Errorf("not told at once that it is too large, but after %v: %v", took, err)
		}
	}
	if draft != "" {
		if in, err := eli.Contains(bg, head); err != nil || in {
			s.t.Errorf("the main version contains a draft: %v, %v", in, err)
		}
		s.want(eli.DeleteDraft(bg, draft, before), ErrChangedAgain, "discarding an older commit than the draft's")
		s.want(eli.DeleteDraft(bg, draft, head), nil, "discarding the draft")
	}
}

// testRestart is what a deployment of omni looks like from here.
func (s real) testRestart() {
	a := s.person("eli", berths, "")
	a.cfg.Debounce, a.cfg.ScanEvery, a.cfg.RetryMin, a.cfg.RetryMax = 100*time.Millisecond, 200*time.Millisecond, 100*time.Millisecond, time.Second
	a.open()
	s.StopOmni()
	stopped := true
	defer func() {
		if stopped {
			s.StartOmni()
		}
	}()
	a.change(berthsPage, "Take one", "Take two")
	s.want(a.e.Flush(bg), ErrOffline, "a send without a server")
	if st := a.e.Status(); st.Saved() || !errors.Is(st.Err, ErrOffline) {
		s.t.Fatalf("status = %+v", st)
	}
	s.want(a.tryOpen(), nil, "opening without a server what was loaded before")
	ctx, stop := context.WithCancel(bg)
	defer stop()
	done := make(chan struct{})
	go func() { defer close(done); a.e.Run(ctx) }()
	s.StartOmni()
	stopped = false
	began := time.Now()
	testwait.Until(s.t, time.Minute, "the edit to be sent", func() bool {
		return a.e.Status().Saved() && a.e.Status().Draft != ""
	})
	s.t.Logf("sent by itself %v after the server was back", time.Since(began).Round(time.Millisecond))
	stop()
	<-done
	if got := s.tree(a.e.Status().Draft, berths)[berthsPage]; !strings.Contains(got, "Take two") {
		s.t.Errorf("draft has %s", got)
	}
	if err := a.discard(); err != nil {
		s.t.Error(err)
	}
}

func (s real) testProjects() {
	s.t.Parallel()
	want := []Project{{berths, "Berths"}, {tides, "Tides"}}
	for _, who := range []string{"rita", "eli"} {
		if ps, err := Projects(bg, s.as(who), ""); err != nil || !slices.Equal(ps, want) {
			s.t.Errorf("%s: Projects = %v, %v", who, ps, err)
		}
	}
	_, err := Projects(bg, s.as("olga"), "") // has an account and no role
	s.want(err, ErrDenied, "Projects without a role")
	_, err = Drafts(bg, s.as("olga"))
	s.want(err, ErrDenied, "Drafts without a role")

	// A draft made in the wiki is one like any other.
	var made struct{ ID string }
	s.Must("eli", "draft.create", map[string]any{"name": "Spring notices"}, &made)
	ds, err := Drafts(bg, s.as("rita"))
	i := slices.IndexFunc(ds, func(d Draft) bool { return d.ID == made.ID })
	if err != nil || i < 0 || ds[i].Name != "Spring notices" || ds[i].Creator == "" || ds[i].Updated.IsZero() {
		s.t.Fatalf("Drafts = %+v, %v; want one %q", ds, err, made.ID)
	}
	s.t.Logf("%+v", ds[i])
	a := s.person("eli", berths, made.ID).open()
	a.change(berthsPage, "Free berths", "Berths in spring")
	a.flush()
	if d := a.e.Status().Draft; d != made.ID || !strings.Contains(s.tree(d, berths)[berthsPage], "Berths in spring") {
		s.t.Errorf("the change is not in the wiki's draft: %q", d)
	}
}

func (s real) testOpen() {
	s.t.Parallel()
	c := s.person("rita", tides, "").open()
	want := s.tree("", tides)
	if len(want[survey]) <= 5<<20 || len(want[pier]) == 0 || want[tides+"/.gitignore"] == "" {
		s.t.Fatal("the repository lacks what this step is about")
	}
	delete(want, survey)
	s.sameFiles("folder", c.files(), want)
	if st := c.e.Status(); len(st.NotLoaded) != 1 || st.NotLoaded[0].Path != survey || !st.Saved() || st.Err != nil || st.Draft != "" {
		s.t.Errorf("status = %+v", st)
	}
	if err := c.tryOpen(); err != nil || !c.e.Status().Saved() {
		s.t.Errorf("opened again: %v, %+v", err, c.e.Status())
	}
}

func (s real) testDraft() {
	s.t.Parallel()
	main := string(s.git("rev-parse", "main:"+tides))
	a := s.person("eli", tides, "").open()
	want := s.tree("", tides)
	a.change(tidesPage, "Tides today", "Tides tomorrow")
	a.write(pier, "\x89PNG\r\n\x1a\n\x00\xff\r\n")
	a.write(tides+"/docs/größe & maß.md", "Länge läuft.\r\nno end")
	a.write(tides+"/docs/empty.md", "")
	a.remove(tides + "/docs/about.md")
	a.flush()
	// Later than the deletion, or it might be what became of that file.
	a.write(tides+"/configs/server.local.ini", "stays here\n")
	a.flush()
	draft := a.e.Status().Draft
	want[tidesPage] = strings.Replace(want[tidesPage], "Tides today", "Tides tomorrow", 1)
	want[pier] = "\x89PNG\r\n\x1a\n\x00\xff\r\n"
	want[tides+"/docs/größe & maß.md"], want[tides+"/docs/empty.md"] = "Länge läuft.\r\nno end", ""
	delete(want, tides+"/docs/about.md")
	s.sameFiles("draft", s.tree(draft, tides), want)
	if st := a.e.Status(); !st.Saved() || !slices.Equal(st.Ignored, []string{tides + "/configs/server.local.ini"}) {
		s.t.Errorf("status = %+v", st)
	}
	if log := string(s.git("log", "-1", "--format=%ae|%an|%s", branch(draft))); !strings.HasPrefix(log, s.People["eli"].Email+"|") {
		s.t.Errorf("the commit is %q", log)
	} else {
		s.t.Logf("the commit: %s", strings.TrimSpace(log))
	}
	if now := string(s.git("rev-parse", "main:"+tides)); now != main {
		s.t.Log("the main version moved meanwhile (07)")
	}

	b := s.person("emma", tides, draft).open()
	delete(want, survey)
	s.sameFiles("emma's folder", b.files(), want)
	// Different lines are merged, on both sides.
	b.change(tidesPage, "Show the week", "Show the month")
	a.change(tidesPage, "Tides tomorrow", "Tides on Sunday")
	a.flush()
	b.flush()
	a.pull()
	for who, text := range map[string]string{"eli": a.files()[tidesPage], "emma": b.files()[tidesPage], "the draft": s.tree(draft, tides)[tidesPage]} {
		if !strings.Contains(text, "Tides on Sunday") || !strings.Contains(text, "Show the month") {
			s.t.Errorf("%s has not both changes:\n%s", who, text)
		}
	}
	// The same line is a conflict, and nobody's text is lost before a choice.
	a.change(tidesPage, "High water at noon", "High water at one")
	b.change(tidesPage, "High water at noon", "High water at two")
	a.flush()
	var unsent *UnsentError
	if err := b.e.Flush(bg); !errors.As(err, &unsent) || len(b.e.Status().Conflicts) != 1 {
		s.t.Fatalf("Flush = %v, %+v", err, b.e.Status())
	}
	if text := b.files()[tidesPage]; !strings.Contains(text, "at two") {
		s.t.Errorf("emma's text is gone:\n%s", text)
	}
	if err := b.resolve(tidesPage, Mine); err != nil {
		s.t.Fatal(err)
	}
	b.flush()
	a.pull()
	if text := a.files()[tidesPage]; !strings.Contains(text, "at two") || text != s.tree(draft, tides)[tidesPage] {
		s.t.Errorf("after the choice eli has\n%s", text)
	}
	if log := string(s.git("log", "-1", "--format=%ae", branch(draft))); strings.TrimSpace(log) != s.People["emma"].Email {
		s.t.Errorf("the last commit is by %q", log)
	}
}

// testPublish has two drafts change one page; the second to publish has to merge.
func (s real) testPublish() {
	s.t.Parallel()
	const wiki = "guides/watch.md"
	watch := s.Published(wiki)
	a, b := s.person("eli", berths, "").open(), s.person("emma", berths, "").open()
	a.change(berthsPage, "Free berths", "Berths by eli")
	a.write(berths+"/docs/list.md", "eli's\n")
	b.change(berthsPage, "Take one", "Taken by emma")
	b.write(berths+"/docs/list.md", "emma's\n")
	a.flush()
	b.flush()
	da, db := a.e.Status().Draft, b.e.Status().Draft
	if da == db {
		s.t.Fatalf("both write to %q", da)
	}
	if err := a.e.Publish(bg, "Eli's berths"); err != nil {
		s.t.Fatal(err)
	}
	if st := a.e.Status(); st.Draft != "" || !st.Saved() {
		s.t.Errorf("status = %+v", st)
	}
	s.sameFiles("the main version", s.tree("", berths), a.files())
	var unsent *UnsentError
	if err := b.e.Publish(bg, "Emma's berths"); !errors.As(err, &unsent) {
		s.t.Fatalf("Publish = %v, want the conflict in list.md", err)
	}
	if cs := b.e.Status().Conflicts; len(cs) != 1 || !cs[0].Main || cs[0].Path != berths+"/docs/list.md" {
		s.t.Fatalf("conflicts = %+v", cs)
	}
	if err := b.resolve(berths+"/docs/list.md", Mine); err != nil {
		s.t.Fatal(err)
	}
	if err := b.e.Publish(bg, "Emma's berths"); err != nil {
		s.t.Fatal(err)
	}
	got := s.tree("", berths)
	if text := got[berthsPage]; !strings.Contains(text, "Berths by eli") || !strings.Contains(text, "Taken by emma") || got[berths+"/docs/list.md"] != "emma's\n" {
		s.t.Errorf("published:\n%s\n%s", text, got[berths+"/docs/list.md"])
	}
	a.pull()
	s.sameFiles("eli's folder", a.files(), got)
	if refs := string(s.git("for-each-ref", "--format=%(refname:short)")); strings.Contains(refs, da) || strings.Contains(refs, db) {
		s.t.Errorf("branches left:\n%s", refs)
	}
	if s.Published(wiki) != watch {
		s.t.Error("a page of the wiki changed")
	}
	s.t.Logf("the main version:\n%s", s.git("log", "-6", "--format=%ae %s", "main"))
}

// testMoved has emma move a file that eli changes, to a place where he puts another one. git
// merges the moved file before it asks. She is asked about two files that people wrote, and
// about his change of the old one. It leaves the main version as it was.
func (s real) testMoved() {
	const from, to = berths + "/docs/plan.md", berths + "/docs/summer.md"
	a, b := s.person("eli", berths, "").open(), s.person("emma", berths, "").open()
	publish := func(c *client) {
		s.t.Helper()
		if err := c.e.Publish(bg, "A moved file"); err != nil {
			s.t.Fatal(err)
		}
	}
	before := s.tree("", berths)
	a.write(from, numbered("two", "eight"))
	publish(a)
	b.pull()
	b.remove(from)
	b.write(to, numbered("emma's two", "eight"))
	b.flush()
	a.write(from, numbered("eli's two", "eight"))
	a.write(to, "eli's summer\n")
	publish(a)
	var unsent *UnsentError
	if err := b.e.Publish(bg, ""); !errors.As(err, &unsent) {
		s.t.Fatalf("Publish = %v", err)
	}
	want := map[string][2]string{from: {"", numbered("eli's two", "eight")}, to: {numbered("emma's two", "eight"), "eli's summer\n"}}
	cs := b.e.Status().Conflicts
	if len(cs) != len(want) {
		s.t.Errorf("conflicts %+v", cs)
	}
	for _, c := range cs {
		shown, err := b.e.Compare(bg, c.Path)
		if err != nil {
			s.t.Fatal(err)
		}
		if got := [2]string{string(shown.Mine), string(shown.Theirs)}; got != want[c.Path] {
			s.t.Errorf("%s: %q, want %q", c.Path, got, want[c.Path])
		}
		if err := b.e.Resolve(bg, c.Path, Mine, shown.Seen); err != nil {
			s.t.Fatal(err)
		}
	}
	publish(b)
	got := s.tree("", berths)
	if text, there := got[from]; there || got[to] != numbered("emma's two", "eight") {
		s.t.Errorf("published %q, and %q", got[to], text)
	}
	b.remove(to)
	publish(b)
	s.sameFiles("the main version", s.tree("", berths), before)
}

func (s real) testReader() {
	s.t.Parallel()
	c := s.person("rita", tides, "").open()
	c.change(tidesPage, "Show the week", "Show rita")
	s.want(c.e.Flush(bg), ErrDenied, "a reader's send")
	st := c.e.Status()
	if !slices.Equal(st.Waiting, []string{tidesPage}) || !errors.Is(st.Err, ErrDenied) || st.Draft != "" {
		s.t.Errorf("status = %+v", st)
	}
	s.want(c.e.Publish(bg, ""), ErrDenied, "a reader's publishing")
	s.want(c.tryOpen(), nil, "opening it again")
	if !strings.Contains(c.files()[tidesPage], "Show rita") || !slices.Equal(c.e.Status().Waiting, []string{tidesPage}) {
		s.t.Errorf("the change is gone: %+v", c.e.Status())
	}
	eli := s.person("eli", tides, "").open()
	eli.write(tides+"/docs/for-rita.md", "x\n")
	eli.flush()
	s.want(s.as("rita").DeleteDraft(bg, eli.e.Status().Draft, eli.e.st.Head), ErrDenied, "a reader's discarding")
	if err := eli.discard(); err != nil {
		s.t.Error(err)
	}
}

// testLost loses the folder and then the state file, with a save in between and no
// server in reach (TestLostFolder_AnyOrder has all the other ways).
func (s real) testLost() {
	s.t.Parallel()
	c := s.person("emma", berths, "").open()
	c.change(berthsPage, "Two at the pier", "Three at the pier")
	c.flush()
	draft := c.e.Status().Draft
	before := string(s.git("rev-parse", "garnish-draft/"+draft))
	c.close()
	c.loseFolder()
	c.failing("List")
	c.open()
	c.write(berthsPage, "package pages\n")
	c.close()
	c.cutState()
	c.failing("")
	c.open()
	var unsent *UnsentError
	if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != berthsPage {
		s.t.Fatalf("Flush = %v, want the page in a conflict", err)
	}
	if now := string(s.git("rev-parse", "garnish-draft/"+draft)); now != before {
		s.t.Fatal("something was sent")
	}
	if n := len(c.e.Status().Missing); n != 0 || len(c.files()) < 4 {
		s.t.Errorf("%d missing, %d files", n, len(c.files()))
	}
	s.want(c.resolve(berthsPage, Theirs), nil, "taking the server's")
	if !strings.Contains(c.files()[berthsPage], "Three at the pier") || !c.e.Status().Saved() {
		s.t.Errorf("status = %+v", c.e.Status())
	}
	s.want(c.discard(), nil, "discarding")
}

func (s real) testSignedOut() {
	s.t.Parallel()
	var mu sync.Mutex
	key := s.People["pat"].Key // the only step that uses it
	c := clientOf(s.t, s.token(func() string { mu.Lock(); defer mu.Unlock(); return key }), berths).open()
	req, _ := http.NewRequest(http.MethodPost, strings.TrimSuffix(s.Endpoint, "/query")+"/auth/signout-everywhere", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode/100 != 2 {
		s.t.Fatalf("signing out: %v, %v", res, err)
	}
	res.Body.Close()
	c.write(berths+"/docs/pat.md", "kept\n")
	s.want(c.e.Flush(bg), ErrSignedOut, "a send with a key that ended")
	_, err = Projects(bg, s.token(func() string { return "omni_nobodys" }), "")
	s.want(err, ErrSignedOut, "a key that never was")
	if st := c.e.Status(); st.Saved() || !errors.Is(st.Err, ErrSignedOut) {
		s.t.Errorf("status = %+v", st)
	}
	again := s.SignIn("pat")
	mu.Lock()
	key = again
	mu.Unlock()
	c.flush()
	if got := s.tree(c.e.Status().Draft, berths)[berths+"/docs/pat.md"]; got != "kept\n" {
		s.t.Errorf("sent %q", got)
	}
}

// testLarge sends what is as large as the engine lets it be.
func (s real) testLarge() {
	s.t.Parallel()
	c := s.person("eli", tides, "").open()
	files := map[string]string{tides + "/assets/full.bin": noise(100, 5<<20)} // MaxFile
	for i := range 6 {
		files[fmt.Sprintf("%s/assets/part%d.bin", tides, i)] = noise(int64(101+i), 5<<19+i) // two to a message
	}
	for p, text := range files {
		c.write(p, text)
	}
	c.write(tides+"/assets/over.bin", noise(99, 5<<20+200<<10))
	began := time.Now()
	var unsent *UnsentError
	if err := c.e.Flush(bg); !errors.As(err, &unsent) || len(unsent.Files) != 1 || unsent.Files[0].Path != tides+"/assets/over.bin" {
		s.t.Fatalf("Flush = %v, want only over.bin left", err)
	}
	draft := c.e.Status().Draft
	s.t.Logf("20 MiB in %d commits: %v; left: %v", len(strings.Fields(string(s.git("rev-list", "main.."+branch(draft))))), time.Since(began).Round(time.Millisecond), unsent)
	got := s.tree(draft, tides+"/assets")
	delete(got, survey)
	delete(got, pier)
	s.sameFiles("draft", got, files)
	b := s.person("emma", tides, draft)
	s.timed("load them", b.tryOpen)
	have := b.files()
	maps.DeleteFunc(have, func(p, _ string) bool { return files[p] == "" })
	s.sameFiles("emma's folder", have, files)
	if err := c.discard(); err != nil {
		s.t.Error(err)
	}
}

// testRunning lets two people work at once with the engine's own loop, in one file and
// in files of their own; every line either of them saved must be in the draft.
func (s real) testRunning() {
	s.t.Parallel()
	const shared = berths + "/docs/log.md"
	a := s.person("eli", berths, "").open()
	a.write(shared, "# eli\n\n\n\n\n\n# emma\n")
	a.flush()
	draft := a.e.Status().Draft
	b := s.person("emma", berths, draft).open()
	people := map[string]*client{"eli": a, "emma": b}
	ctx, stop := context.WithCancel(bg)
	var loops, writers sync.WaitGroup
	const rounds = 25
	for who, c := range people {
		var saving sync.Mutex
		c.close()
		c.cfg.Swap = func(tmp, path string, old fs.FileInfo) (bool, error) {
			saving.Lock()
			defer saving.Unlock()
			return swapFile(tmp, path, old)
		}
		c.cfg.Settle, c.cfg.Debounce, c.cfg.ScanEvery, c.cfg.PullEvery = 100*time.Millisecond, 300*time.Millisecond, time.Second, time.Second
		c.open()
		loops.Go(func() { c.e.Run(ctx) })
		writers.Go(func() {
			pace := time.NewTicker(400 * time.Millisecond) // a person's
			defer pace.Stop()
			for i := range rounds {
				<-pace.C
				if i%3 == 0 {
					c.write(fmt.Sprintf("%s/docs/%s-%d.md", berths, who, i), "x\n")
				} else {
					// The engine replaces no file between the reading and the writing,
					// as in a page (Config.Swap).
					saving.Lock()
					raw, _ := os.ReadFile(c.path(shared))
					c.write(shared, strings.Replace(string(raw), "# "+who+"\n", fmt.Sprintf("# %s\n%s %d\n", who, who, i), 1))
					saving.Unlock()
				}
				c.e.NotifyChanged()
			}
		})
	}
	writers.Wait()
	stop()
	loops.Wait()
	for range 3 {
		for _, c := range people {
			c.flush()
			c.pull()
		}
	}
	got := s.tree(draft, berths)
	for who := range people {
		for i := range rounds {
			if mark := fmt.Sprintf("%s %d\n", who, i); i%3 != 0 && !strings.Contains(got[shared], mark) {
				s.t.Errorf("lost: %s", mark)
			} else if i%3 == 0 && got[fmt.Sprintf("%s/docs/%s-%d.md", berths, who, i)] == "" {
				s.t.Errorf("lost: the file %d of %s", i, who)
			}
		}
	}
	s.sameFiles("eli's folder", a.files(), got)
	s.sameFiles("emma's folder", b.files(), got)
	s.t.Logf("%d commits", len(strings.Fields(string(s.git("rev-list", "main.."+branch(draft))))))
}

// testLostAnswer has a send land without an answer, and somebody else delete what it
// brought: that stays deleted. A reader may ask for the history that tells.
func (s real) testLostAnswer() {
	s.t.Parallel()
	page := berths + "/docs/tide-table.md"
	eli := s.person("eli", berths, "").open()
	eli.write(berths+"/docs/first.md", "x\n")
	eli.flush()
	draft := eli.e.Status().Draft
	eli.write(page, "high at noon\n")
	eli.losing(lostAnswer)
	s.want(eli.e.Flush(bg), ErrOffline, "a send whose answer is lost")
	emma := s.person("emma", berths, draft).open()
	if emma.files()[page] == "" {
		s.t.Fatal("the send did not land")
	}
	emma.remove(page)
	emma.flush()
	s.want(eli.tryOpen(), nil, "opening it again")
	eli.flush()
	if st := eli.e.Status(); !st.Saved() || eli.files()[page] != "" || s.tree(draft, berths)[page] != "" {
		s.t.Errorf("the page is back: %+v", st)
	}
	log, err := s.as("rita").Log(bg, draft, page, logLimit)
	if err != nil || len(log) != 2 {
		s.t.Errorf("a reader's look at the history: %+v, %v", log, err)
	}
	s.want(eli.discard(), nil, "discarding")
}
