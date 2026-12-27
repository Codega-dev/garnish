package projectsync

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	seeds     = flag.Int("projectsync.seeds", 60, "how many random histories TestRandomHistories plays")
	traceMark = flag.String("projectsync.mark", "", "a mark to follow through a failing history")
	seedFrom  = flag.Int64("projectsync.from", 1, "the first one's seed")
)

// TestRandomHistories plays people who edit one project at once, on drafts they
// share, switch, publish and discard, while requests and answers get lost or
// come late, files are saved at any moment of a call, tabs hold unsaved edits,
// and the program stops anywhere and starts again from its state file.
//
// They also move files to where a .gitignore keeps them from the server, sign out,
// which erases the folder if nothing in it is only there, come to a disk that cannot
// be read for a while or that has gone back to an older moment, and look at a
// conflict or at what a discard loses while somebody else goes on.
//
// Every line anybody writes carries a mark of its own. A mark may only be
// missing from the end result if somebody removed it who had it before them:
// by deleting the line or the file, by choosing the other side of a conflict or
// by discarding a draft. What they had before them is what Compare and PreviewDiscard
// showed.
func TestRandomHistories(t *testing.T) {
	n := int64(*seeds)
	if testing.Short() {
		n = min(n, 10)
	}
	for seed := *seedFrom; seed < *seedFrom+n; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, seed, fakeWorld)
			w.parts = int(seed % 4)
			w.play(120)
		})
	}
}

// Histories that once lost a line. What a seed plays changes with the engine and with
// this test, so each has a test of its own too, and those from before the last change
// of the latter are not here any more: TestLostFolder_WithAConflict,
// TestLostFolder_ThenTheState, TestLostFolder_ItsPlaceIsEmptiedAgain,
// TestLostFolder_ThenTheDraftOfAMove and TestMoveOntoAConflict.
func TestRandomHistories_ThatFailed(t *testing.T) {
	for _, h := range []struct {
		seed   int64
		losses float64
	}{} {
		t.Run(fmt.Sprint(h.seed), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, h.seed, fakeWorld)
			w.losses = h.losses
			w.play(120)
		})
	}
}

// lossesOften is world.losses of TestRandomLosses.
const lossesOften = 0.08

// TestRandomLosses is TestRandomHistories on machines that lose the folder, the
// state file or both all the time, also while the program runs, and where files
// of old names are written before it has noticed.
func TestRandomLosses(t *testing.T) {
	n := int64(*seeds)
	if testing.Short() {
		n = min(n, 10)
	}
	for seed := *seedFrom; seed < *seedFrom+n; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, seed, fakeWorld)
			w.losses, w.parts = lossesOften, int(seed%4)
			w.play(120)
		})
	}
}

type world struct {
	losses  float64 // chance of a loss at each step
	parts   int     // the most files in a commit, 0 for the usual limit
	t       *testing.T
	rnd     *rand.Rand
	repo    server
	people  []*person
	live    map[string]bool // marks that must be there in the end
	marks   int
	clock   time.Time
	calm    bool // no more faults
	history []string
}

// person is a client with somebody at it.
type person struct {
	*client
	w       *world
	name    string
	tabs    map[string]string // files open with unsaved edits, as they were opened
	stopped error             // set once the program has stopped in the middle of something
	inCall  bool
	swaps   string            // the file being replaced right now
	agreed  string            // what they were shown of a draft that they are discarding
	hid     map[string]string // where an ignored file was moved from, while nothing else is there
	older   string            // a copy of the folder and the state from an older moment, "" for none
}

var markRE = regexp.MustCompile(`m[0-9]+m`)

func marksIn(s string) map[string]bool {
	out := map[string]bool{}
	for _, m := range markRE.FindAllString(s, -1) {
		out[m] = true
	}
	return out
}

// fakeWorld is a fakeRepo that answers few bytes at a time.
func fakeWorld(start map[string]string, rnd *rand.Rand) server {
	r := newFakeRepo(start)
	r.budget = 100 + rnd.Intn(400)
	r.old = rnd.Intn(4) == 0
	return fakeServer{r}
}

func newWorld(t *testing.T, seed int64, serve func(map[string]string, *rand.Rand) server) *world {
	w := &world{t: t, rnd: rand.New(rand.NewSource(seed)), live: map[string]bool{}, clock: time.Now().Add(time.Hour).Truncate(time.Second)}
	start := map[string]string{"go.mod": "module x\n", "app/garnish.json": "{}\n", "elsewhere/x": "x\n", "app/.gitignore": "*.local\n"}
	for i := range 4 {
		start[fmt.Sprintf("app/f%d.txt", i)] = w.lines(6)
	}
	start["app/pages/p.go"] = "package pages\n" + w.lines(6)
	start["app/pic.bin"] = "\x00" + w.line()
	w.repo = serve(start, w.rnd)
	for i := range 2 + w.rnd.Intn(2) {
		p := &person{client: clientOf(t, w.repo, "app"), w: w, name: string(rune('A' + i)), tabs: map[string]string{}, hid: map[string]string{}}
		p.cfg.Swap = func(tmp, path string, old fs.FileInfo) (bool, error) {
			p.swaps = path
			p.saveSometimes(0.1)
			p.swaps = ""
			if err := p.stop(0.01); err != nil {
				return false, err
			}
			if ok, err := swapFile(tmp, path, old); !ok {
				return false, err
			}
			return true, p.stop(0.01)
		}
		p.cfg.Busy = func(path string) bool { _, open := p.tabs[path]; return open }
		p.remote.during = func(string) { p.saveSometimes(0.15) }
		p.remote.fault = func(string) fault {
			if p.stopped != nil {
				return lostAsked
			}
			if w.calm || w.rnd.Float64() > 0.12 {
				return fine
			}
			return []fault{lostAsked, lostAnswer, lateAsked}[w.rnd.Intn(3)]
		}
		p.remote.log = func(format string, args ...any) { w.log(p.name+": "+format, args...) }
		// A request may arrive late, but it is about what they agreed to then.
		p.remote.atDelete = func() func() {
			agreed := p.agreed
			return func() { w.giveUp(agreed, join(w.repo.files(""))) }
		}
		p.start()
		w.people = append(w.people, p)
	}
	return w
}

func (w *world) line() string {
	w.marks++
	m := fmt.Sprintf("m%dm", w.marks)
	w.live[m] = true
	return "var " + m + " = 1\n"
}

func (w *world) lines(n int) string {
	var sb strings.Builder
	for range n {
		sb.WriteString(w.line())
	}
	return sb.String()
}

func (w *world) log(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if *traceMark != "" {
		line += "    [" + *traceMark + ":" + w.where(*traceMark) + "]"
	}
	w.history = append(w.history, line)
	if *traceMark != "" {
		w.t.Log(line)
	}
}

// where names the drafts and folders that hold a mark, to read a failure by.
func (w *world) where(m string) string {
	var at []string
	for _, id := range append(w.repo.ids(), "") {
		for f, s := range w.repo.files(id) {
			if strings.Contains(s, m) {
				at = append(at, fmt.Sprintf("%q/%s", id, f))
			}
		}
	}
	for _, p := range w.people {
		for f, s := range p.files() {
			if strings.Contains(s, m) {
				at = append(at, p.name+"/"+f)
			}
		}
	}
	slices.Sort(at)
	return strings.Join(at, " ")
}

func (w *world) failf(format string, args ...any) {
	w.t.Helper()
	w.t.Fatalf("%s\nafter:\n%s", fmt.Sprintf(format, args...), strings.Join(w.history, "\n"))
}

// giveUp allows the marks of a that are not in b to be missing.
func (w *world) giveUp(a, b string) {
	keep := marksIn(b)
	for m := range marksIn(a) {
		if !keep[m] {
			delete(w.live, m)
		}
	}
}

// stop is, at times, the end of the program: from then on nothing reaches the
// disk or the server.
func (p *person) stop(chance float64) error {
	if p.stopped == nil && !p.w.calm && p.e != nil && p.w.rnd.Float64() < chance {
		p.stopped = errors.New("the program stopped")
		p.w.log("%s: stops", p.name)
	}
	return p.stopped
}

// start opens the engine, however often it takes.
func (p *person) start() {
	p.tabs = map[string]string{}
	for i := 0; ; i++ {
		p.stopped = nil
		err := p.tryOpen()
		if err == nil && p.w.parts > 0 {
			p.e.partFiles = p.w.parts
		}
		if err == nil {
			p.e.file.fail = func() error { return p.stop(0.01) }
			p.w.log("%s: opened on %q", p.name, p.e.Status().Draft)
			return
		}
		if i > 200 || !errors.Is(err, ErrOffline) {
			p.w.failf("%s: Open: %v", p.name, err)
		}
		p.remote.arrive()
	}
}

func (p *person) saveSometimes(chance float64) {
	if !p.w.calm && !p.inCall && p.e != nil && p.stopped == nil && p.w.rnd.Float64() < chance {
		p.inCall = true
		p.edit()
		p.inCall = false
	}
}

// put saves a file as an editor does, at a time of its own.
func (p *person) put(path, text string) {
	p.write(path, text)
	p.takes(path)
	p.w.clock = p.w.clock.Add(time.Second) // what js/wasm can set
	if err := os.Chtimes(p.path(path), p.w.clock, p.w.clock); err != nil {
		p.t.Fatal(err)
	}
}

// takes notes that a file was made at path, or moved there.
func (p *person) takes(path string) {
	maps.DeleteFunc(p.hid, func(_, from string) bool { return from == path })
}

func (p *person) mine() []string {
	var out []string
	for f := range p.files() {
		if strings.HasPrefix(f, "app/") && f != "app/garnish.json" && f != "app/.gitignore" &&
			!strings.HasSuffix(f, ".local") && !strings.Contains(f, tempPrefix) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out
}

func (p *person) change(text string) string {
	w := p.w
	if strings.HasPrefix(text, "\x00") {
		w.giveUp(text, "")
		return "\x00" + w.line()
	}
	ls := strings.SplitAfter(text, "\n")
	if ls[len(ls)-1] == "" {
		ls = ls[:len(ls)-1]
	}
	first := 0
	if len(ls) > 0 && strings.HasPrefix(ls[0], "package") {
		first = 1
	}
	at := first
	if len(ls) > first {
		at += w.rnd.Intn(len(ls) - first + 1)
	}
	switch k := w.rnd.Intn(6); {
	case k == 0 && at < len(ls) && len(ls) > first+1:
		w.giveUp(ls[at], "")
		ls = slices.Delete(ls, at, at+1)
	case k == 1 && at < len(ls):
		w.giveUp(ls[at], "")
		ls[at] = w.line()
	default:
		ls = slices.Insert(ls, at, w.lines(1+w.rnd.Intn(2)))
	}
	return strings.Join(ls, "")
}

// edit is one thing a person does to the files.
func (p *person) edit() {
	w := p.w
	all := p.mine()
	if len(all) == 0 {
		p.put("app/fresh.txt", w.lines(3))
		return
	}
	files := p.files()
	f := all[w.rnd.Intn(len(all))]
	if was, open := p.tabs[f]; open {
		if files[f] != was {
			w.failf("%s: %s was replaced under unsaved edits", p.name, f)
		}
		p.put(f, p.change(was))
		w.log("%s: saves the tab %s", p.name, f)
		delete(p.tabs, f)
		return
	}
	switch k := w.rnd.Intn(20); {
	case k == 0:
		p.remove(f)
		w.giveUp(files[f], "")
		w.log("%s: deletes %s", p.name, f)
	case k == 1:
		to := fmt.Sprintf("app/moved%d.txt", w.rnd.Intn(5))
		if _, there := files[to]; there || strings.HasSuffix(f, ".bin") {
			return
		}
		if err := os.Rename(p.path(f), p.path(to)); err != nil {
			p.t.Fatal(err)
		}
		p.takes(to)
		w.log("%s: moves %s to %s", p.name, f, to)
	case k == 2:
		to := fmt.Sprintf("app/new/n%d.txt", w.rnd.Intn(4))
		if _, there := files[to]; there {
			return
		}
		p.put(to, w.lines(3))
		w.log("%s: makes %s", p.name, to)
	case k == 6:
		from, to := f, fmt.Sprintf("app/keep%d.local", w.rnd.Intn(2))
		if _, there := files[to]; there {
			from, to = to, fmt.Sprintf("app/moved%d.txt", w.rnd.Intn(5))
		}
		if _, there := files[to]; there || strings.HasSuffix(f, ".bin") {
			return
		}
		if err := os.Rename(p.path(from), p.path(to)); err != nil {
			p.t.Fatal(err)
		}
		p.takes(to)
		if delete(p.hid, from); from == f {
			p.hid[to] = from
		}
		w.log("%s: moves %s to %s", p.name, from, to)
	case k <= 5 && p.path(f) == p.swaps:
		// Busy has been asked already. The app has to merge then, see OnFiles.
	case k <= 5:
		p.tabs[f] = files[f]
		w.log("%s: types in %s", p.name, f)
	default:
		p.put(f, p.change(files[f]))
		w.log("%s: saves %s", p.name, f)
	}
}

// discard gives up what PreviewDiscard shows.
func (p *person) discard() error {
	w := p.w
	shown, err := p.e.PreviewDiscard(bg)
	if err != nil {
		return err
	}
	there, here := w.repo.files(shown.Draft), p.files()
	agreed := ""
	for _, f := range shown.Files {
		agreed += there[f] + "\n" + here[f] + "\n"
	}
	w.log("%s: is shown what a discard of %q loses: %v", p.name, shown.Draft, shown.Files)
	p.meanwhile()
	if p.stopped != nil {
		return p.stopped
	}
	p.agreed = agreed
	err = p.e.DiscardDraft(bg, shown.Seen)
	p.agreed = ""
	var busy *BusyError
	if !errors.Is(err, ErrChangedAgain) && !errors.Is(err, ErrTooOld) && !errors.As(err, &busy) &&
		(shown.Draft == "" || !slices.Contains(w.repo.ids(), shown.Draft)) {
		w.giveUp(agreed, join(w.repo.files("")))
	}
	return err
}

// meanwhile is what somebody does, this person too, while they look at a question.
func (p *person) meanwhile() {
	w := p.w
	if w.calm || w.rnd.Intn(2) == 0 {
		return
	}
	q := w.people[w.rnd.Intn(len(w.people))]
	if q.e == nil || q.stopped != nil {
		return
	}
	q.edit()
	what, err := "nothing", error(nil)
	switch w.rnd.Intn(5) {
	case 0:
	case 1:
		what, err = "pull", q.e.Pull(bg)
	case 2:
		what, err = "publish", q.e.Publish(bg, "")
	default:
		what, err = "flush", q.e.Flush(bg)
	}
	w.log("%s: meanwhile, %s: %v", q.name, what, err)
	if q != p && q.stopped != nil {
		q.start()
	}
}

// signOut erases the folder and the state, unless something is only there.
func (p *person) signOut() {
	err := p.e.Flush(bg)
	if p.stopped != nil {
		return
	}
	p.close()
	waiting, ignored, uerr := Unsent(p.cfg)
	p.w.log("%s: signs out: %v; unsent %v, ignored %v, %v", p.name, err, waiting, ignored, uerr)
	if uerr != nil {
		p.w.failf("%s: Unsent: %v", p.name, uerr)
	}
	if len(waiting) == 0 && len(ignored) == 0 {
		for _, f := range []string{p.cfg.Root, p.cfg.State, p.cfg.State + ".bak"} {
			if err := os.RemoveAll(f); err != nil {
				p.t.Fatal(err)
			}
		}
		p.w.log("%s: erases the folder", p.name)
	}
}

// unreadable has the disk refuse to read the state, or some file, for a while. That is
// not the same as nothing being there.
func (p *person) unreadable() {
	p.close()
	p.tabs = map[string]string{}
	hidden, state := p.cfg.State, true
	if all := p.mine(); len(all) > 0 && p.w.rnd.Intn(2) == 0 {
		hidden, state = p.path(all[p.w.rnd.Intn(len(all))]), false
	}
	p.w.log("%s: cannot read %s", p.name, filepath.Base(hidden))
	info, err := os.Stat(hidden)
	if err != nil {
		return // there is no state yet
	}
	if err := os.Chmod(hidden, 0); err != nil {
		p.t.Fatal(err)
	}
	p.inCall = true // nobody can edit
	if state {
		if _, _, err := Unsent(p.cfg); err == nil {
			p.w.failf("%s: a state that cannot be read passes for one with nothing unsent", p.name)
		}
		if err := p.tryOpen(); err == nil {
			p.w.failf("%s: opened without the state, which cannot be read", p.name)
		}
	} else if p.tryOpen() == nil {
		p.w.log("%s: flush: %v", p.name, p.e.Flush(bg))
		p.w.log("%s: pull: %v", p.name, p.e.Pull(bg))
	}
	p.inCall = false
	p.close()
	if err := os.Chmod(hidden, info.Mode()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.t.Fatal(err)
	}
}

// remember copies the folder and the state as they are now.
func (p *person) remember() {
	p.older = p.t.TempDir()
	for from, to := range p.kept() {
		copyTree(p.t, from, to)
	}
	p.w.log("%s: this moment is kept", p.name)
}

// kept is where the parts of the copy in older come from.
func (p *person) kept() map[string]string {
	return map[string]string{p.cfg.Root: filepath.Join(p.older, "root"), p.cfg.State: filepath.Join(p.older, "state"),
		p.cfg.State + ".bak": filepath.Join(p.older, "bak")}
}

// goBack brings the folder and the state back to the moment that was kept. What was
// written since and not sent is lost, and nothing else.
func (p *person) goBack() {
	if p.older == "" {
		return
	}
	p.close()
	p.tabs = map[string]string{}
	now := p.files()
	for from, to := range p.kept() {
		if err := os.RemoveAll(from); err != nil {
			p.t.Fatal(err)
		}
		copyTree(p.t, to, from)
	}
	p.loses(now, p.files())
	p.w.log("%s: the disk goes back to the moment that was kept", p.name)
}

// copyTree copies a file or a folder, if it is there.
func copyTree(t testing.TB, from, to string) {
	info, err := os.Stat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil && info.IsDir() {
		err = os.CopyFS(to, os.DirFS(from))
	} else if err == nil {
		var b []byte
		if b, err = os.ReadFile(from); err == nil {
			err = os.WriteFile(to, b, 0o600)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

func join(files map[string]string) string {
	return strings.Join(slices.Collect(maps.Values(files)), "\n")
}

// resolve picks sides at random until there is nothing to pick.
func (p *person) resolve() {
	for _, c := range p.e.Status().Conflicts {
		if _, open := p.tabs[c.Path]; open {
			continue
		}
		shown, err := p.e.Compare(bg, c.Path)
		if err != nil {
			continue
		}
		p.meanwhile()
		if p.stopped != nil {
			return
		}
		side := Mine
		if p.w.rnd.Intn(2) == 0 {
			side = Theirs
		}
		err = p.e.Resolve(bg, c.Path, side, shown.Seen)
		p.w.log("%s: resolves %s (%s) as %s: %v", p.name, c.Path, c.Why, side, err)
		var busy *BusyError
		switch {
		case errors.Is(err, ErrChangedAgain), errors.Is(err, ErrNoConflict), errors.As(err, &busy):
			// Nothing was given up.
		case side == Theirs:
			p.w.giveUp(string(shown.Mine), string(shown.Theirs))
		default:
			// Choosing mine also undoes what theirs kept and mine had removed.
			p.w.giveUp(string(shown.Theirs), string(shown.Mine))
		}
		if p.stopped != nil {
			return
		}
	}
	if m := p.e.Status().Missing; len(m) > 0 {
		p.meanwhile()
		if p.stopped != nil {
			return
		}
		deleted := p.w.rnd.Intn(2) == 0
		if deleted {
			there := p.w.repo.files(p.e.Status().Draft)
			for _, f := range m {
				// Another version than the one this folder had is not deleted.
				if st := p.e.st.Files[f]; st != nil && st.Base == Version([]byte(there[f])) {
					p.w.giveUp(there[f], "")
				}
			}
		}
		err := p.e.ResolveMissing(bg, m, deleted)
		p.w.log("%s: says of %v that it deleted them: %v: %v", p.name, m, deleted, err)
	}
}

func (p *person) step() {
	w := p.w
	if w.losses > 0 && w.rnd.Float64() < w.losses {
		p.lose()
		return
	}
	switch w.rnd.Intn(80) {
	case 0, 1:
		p.signOut()
		return
	case 2:
		p.unreadable()
		return
	case 3:
		p.remember()
		return
	case 4:
		p.goBack()
		return
	}
	k := w.rnd.Intn(100)
	var err error
	what := ""
	switch {
	case k < 45:
		p.edit()
		return
	case k < 62:
		what, err = "flush", p.e.Flush(bg)
	case k < 78:
		what, err = "pull", p.e.Pull(bg)
	case k < 84:
		p.resolve()
	case k < 88:
		what, err = "publish", p.e.Publish(bg, "")
	case k < 93:
		ids := append(w.repo.ids(), "")
		to := ids[w.rnd.Intn(len(ids))]
		what, err = "switch to "+to, p.e.SwitchDraft(bg, to)
	case k < 94:
		what, err = "discard "+p.e.Status().Draft, p.discard()
	case k < 98:
		p.stopped = errors.New("closed")
		p.damage()
	default:
		p.remote.arrive()
	}
	if what != "" {
		w.log("%s: %s: %v", p.name, what, err)
	}
	if p.stopped != nil {
		p.start()
	}
}

// damage is what may happen to the files while the program does not run.
func (p *person) damage() {
	p.close()
	switch p.w.rnd.Intn(8) {
	case 0:
		p.cutState()
	case 1:
		p.loseFolder()
	}
}

func (p *person) cutState() {
	p.w.log("%s: the state is cut short", p.name)
	b, _ := os.ReadFile(p.cfg.State)
	_ = os.WriteFile(p.cfg.State, b[:len(b)/2], 0o600)
}

func (p *person) loseFolder() {
	p.w.log("%s: the folder is lost", p.name)
	p.loses(p.files(), nil)
	p.tabs = map[string]string{}
	if err := os.RemoveAll(p.cfg.Root); err != nil {
		p.t.Fatal(err)
	}
}

// loses allows the marks that a disk loses to be missing, but for those the server has,
// or that are among kept.
func (p *person) loses(files, kept map[string]string) {
	left := marksIn(join(kept))
	for f, s := range files {
		// They changed a file and then moved it to where it stays on this disk, or made
		// another one in its old place: for the server that is a deletion or a change
		// like any other, which it has or will get.
		only := strings.HasSuffix(f, ".local") && (p.hid[f] == "" || !p.fileOnServer(s))
		for m := range marksIn(s) {
			if only || !left[m] && !p.onServer(m) {
				delete(p.w.live, m)
			}
		}
	}
}

// lose is one to four things that happen to the files and the state in any order,
// with the program running or not, and with files of old names written in between.
func (p *person) lose() {
	w := p.w
	had := p.mine()
	for range 1 + w.rnd.Intn(4) {
		switch k := w.rnd.Intn(6); {
		case k == 0 && p.e != nil:
			p.close()
			w.log("%s: closes", p.name)
		case k == 1:
			p.close() // the engine reads its state only when it opens
			p.cutState()
		case k <= 3:
			p.loseFolder()
		case k == 4 && len(had) > 0:
			f := had[w.rnd.Intn(len(had))]
			if _, there := p.files()[f]; !there {
				p.put(f, w.lines(2))
				w.log("%s: writes %s anew", p.name, f)
			}
		case p.e == nil:
			p.start()
		default:
			w.log("%s: pull: %v", p.name, p.e.Pull(bg))
			if p.stopped != nil {
				p.start()
			}
		}
	}
}

// onServer reports whether a mark is in the main version or a draft.
func (p *person) onServer(m string) bool {
	return slices.ContainsFunc(append(p.w.repo.ids(), ""), func(id string) bool {
		return strings.Contains(join(p.w.repo.files(id)), m)
	})
}

// fileOnServer reports whether the main version or a draft has a file with that content.
func (p *person) fileOnServer(content string) bool {
	return slices.ContainsFunc(append(p.w.repo.ids(), ""), func(id string) bool {
		return slices.Contains(slices.Collect(maps.Values(p.w.repo.files(id))), content)
	})
}

func (w *world) play(steps int) {
	for range steps {
		p := w.people[w.rnd.Intn(len(w.people))]
		p.step()
		if p.e == nil || p.stopped != nil {
			p.start()
		}
		if _, fake := w.repo.(fakeServer); fake {
			w.check() // a hundred calls more for each step on a real one
		}
	}
	// The network is good again, everybody saves and publishes what there is.
	w.calm = true
	w.log("calm")
	for _, p := range w.people {
		p.remote.arrive()
	}
	for _, p := range w.people {
		for f, was := range p.tabs {
			if p.files()[f] != was {
				w.failf("%s: %s was replaced under unsaved edits", p.name, f)
			}
			delete(p.tabs, f)
		}
	}
	for _, p := range w.people {
		for f := range p.files() { // what is in an ignored file is not lost either
			if strings.HasSuffix(f, ".local") {
				to := "app/" + p.name + strings.TrimSuffix(filepath.Base(f), ".local") + ".txt"
				if err := os.Rename(p.path(f), p.path(to)); err != nil {
					p.t.Fatal(err)
				}
			}
		}
		p.settleDown()
	}
	// Drafts nobody is on.
	last := w.people[0]
	for {
		ids := w.repo.ids()
		if len(ids) == 0 {
			break
		}
		if err := last.e.SwitchDraft(bg, ids[0]); err != nil {
			w.failf("switch to the draft %s left behind: %v", ids[0], err)
		}
		last.settleDown()
	}
	main := w.repo.files("")
	have := marksIn(join(main))
	for _, m := range slices.Sorted(maps.Keys(w.live)) {
		if !have[m] {
			w.failf("%s is lost", m)
		}
	}
	delete(main, "elsewhere/x")
	for _, p := range w.people {
		p.pull()
		if s := p.e.Status(); !s.Saved() || s.Draft != "" || len(s.Conflicts) > 0 || s.Err != nil {
			w.failf("%s: status %+v", p.name, s)
		}
		if !maps.Equal(p.files(), main) {
			w.log("%s", p.name)
			w.t.Log(strings.Join(w.history, "\n"))
			same(w.t, p.name, p.files(), main)
		}
	}
}

// settleDown publishes all p has, resolving what comes up.
func (p *person) settleDown() {
	var err error
	for range 40 {
		p.resolve()
		if err = p.e.Publish(bg, ""); err == nil || errors.Is(err, ErrNothingToPublish) {
			p.w.log("%s: publish: %v", p.name, err)
			return
		}
		p.w.log("%s: publish: %v", p.name, err)
	}
	p.w.failf("%s: cannot publish: %v; %+v", p.name, err, p.e.Status())
}

// check holds what must be true at every moment: a mark that is not on the
// server is still in some folder.
func (w *world) check() {
	w.t.Helper()
	all := ""
	for _, id := range append(w.repo.ids(), "") {
		all += join(w.repo.files(id))
	}
	for _, p := range w.people {
		all += join(p.files())
	}
	have := marksIn(all)
	for _, m := range slices.Sorted(maps.Keys(w.live)) {
		if !have[m] {
			w.failf("%s is lost", m)
		}
	}
}

// files leaves out what a stopped program left behind.
func (p *person) files() map[string]string {
	out := p.client.files()
	for f := range out {
		if strings.HasPrefix(filepath.Base(f), tempPrefix) {
			delete(out, f)
		}
	}
	return out
}
