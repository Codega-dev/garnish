package projectsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// numbered is a file of eight lines, so that git knows it again when it was moved.
func numbered(second, last string) string {
	return "1\n" + second + "\n3\n4\n5\n6\n7\n" + last + "\n"
}

// movedShape is what the draft and the main version did, one of them or both moving a file.
type movedShape struct {
	name              string
	base, draft, main map[string]string
	from, to          string // a file that one side has moved and both have changed: git asks at the new place
}

// movedShapes are those where git merges the moved file before it asks, so that its answer has
// a text that nobody wrote, or that is another file's.
func movedShapes() []movedShape {
	n := map[string]string{"n": numbered("2", "8")}
	letters := func(fourth string) string { return "q\nw\ne\n" + fourth + "\nt\ny\nu\n" }
	type files = map[string]string
	p, z := "q\nw\ne\nr\nt\ny\n", "x\n"+numbered("z", "y")
	folder := files{"a/n": numbered("2", "8"), "a/p": p, "z": z}
	return []movedShape{
		{"moved to a file", n, files{"m": numbered("D", "8")}, files{"n": numbered("T", "8"), "m": "T m\n"}, "", ""},
		{"moved to a file, no clash", n, files{"m": numbered("D", "8")}, files{"n": numbered("2", "T"), "m": "T m\n"}, "", ""},
		{"only moved to a file", n, files{"m": numbered("2", "8")}, files{"n": numbered("T", "8"), "m": "T m\n"}, "", ""},
		{"main moved to a file", n, files{"n": numbered("D", "8"), "m": "D m\n"}, files{"m": numbered("T", "8")}, "", ""},
		{"two places", n, files{"m": numbered("D", "8")}, files{"o": numbered("T", "8")}, "", ""},
		{"two places, no clash", n, files{"m": numbered("D", "8")}, files{"o": numbered("2", "T")}, "", ""},
		{"two places, one taken", n, files{"m": numbered("D", "8")}, files{"o": numbered("T", "8"), "m": "T m\n"}, "", ""},
		{"two files to one place", files{"n": numbered("2", "8"), "p": letters("r")},
			files{"m": numbered("D", "8"), "p": letters("D p")}, files{"m": letters("T"), "n": numbered("T n", "8")}, "", ""},
		{"marks of one's own", n, files{"m": numbered("<<<<<<<< HEAD\nD\n========\n>>>>>>>> x", "8")},
			files{"n": numbered("T", "8"), "m": "T m\n"}, "", ""},
		{"not text", files{"n": "\x00" + numbered("2", "8")}, files{"m": "\x00" + numbered("D", "8")},
			files{"n": "\x00" + numbered("T", "8"), "m": "T m\n"}, "", ""},
		// One moves the folder a, and the other puts the file z into it that both change. What is
		// put into a folder stays in it, wherever the others in it go.
		{"main puts it into a folder that moved", folder,
			files{"b/n": numbered("2", "8"), "b/p": p, "z": "x\n" + numbered("D", "y"), "b/x": "D x\n"},
			files{"a/n": numbered("2", "8"), "a/p": p, "a/x": "x\n" + numbered("T", "y")}, "z", "a/x"},
		{"put into a folder that main moved", folder,
			files{"a/n": numbered("2", "8"), "a/p": p, "a/x": "x\n" + numbered("D", "y")},
			files{"b/n": numbered("2", "8"), "b/p": p, "z": "x\n" + numbered("T", "y"), "b/x": "T x\n"}, "z", "a/x"},
	}
}

// play has Ann publish her draft over the main version, answering every question with side.
//
// Both sides of each are files that somebody wrote. With Mine the main version gets exactly
// what the draft has at each path, with Theirs it keeps its own. Whatever is not in it at the
// end was shown.
func (m movedShape) play(t *testing.T, to server, side Side) {
	t.Helper()
	ann, bea := clientOf(t, to, "").open(), clientOf(t, to, "").open()
	set := func(c *client, files map[string]string) {
		for _, p := range slices.Sorted(maps.Keys(m.base)) {
			if _, there := files[p]; !there {
				c.remove(p)
			}
		}
		for p, text := range files {
			c.write(p, text)
		}
	}
	set(ann, m.draft)
	ann.flush()
	set(bea, m.main)
	if err := bea.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	mine, theirs := to.files(ann.e.Status().Draft), to.files("")
	var shown []string
	err := ann.e.Publish(bg, "")
	for range 4 {
		var u *UnsentError
		if err == nil {
			break
		} else if !errors.As(err, &u) {
			t.Fatal(err)
		}
		for _, c := range ann.e.Status().Conflicts {
			s, err := ann.e.Compare(bg, c.Path)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s, %s: mine %q, theirs %q", c.Path, c.Why, s.Mine, s.Theirs)
			if s.MineHidden || s.TheirsHidden {
				t.Errorf("%s: a side is hidden", c.Path)
			}
			for _, one := range []struct {
				who   string
				text  []byte
				files map[string]string
			}{{"mine", s.Mine, mine}, {"theirs", s.Theirs, theirs}} {
				own, there := one.files[c.Path]
				if there && string(one.text) != own ||
					one.text != nil && !slices.Contains(slices.Collect(maps.Values(one.files)), string(one.text)) {
					t.Errorf("%s: %s is %q", c.Path, one.who, one.text)
				}
			}
			shown = append(shown, string(s.Mine), string(s.Theirs))
			if err := ann.e.Resolve(bg, c.Path, side, s.Seen); err != nil {
				t.Fatal(err)
			}
		}
		err = ann.e.Publish(bg, "")
	}
	if err != nil {
		t.Fatalf("Publish = %v, %+v", err, ann.e.Status())
	}
	got := to.files("")
	for _, files := range []map[string]string{mine, theirs} {
		if text, there := files[m.from]; there {
			delete(files, m.from)
			files[m.to] = text
		}
	}
	own, other := mine, theirs
	if side == Theirs {
		own, other = theirs, mine
	}
	for p, text := range own {
		if got[p] != text && (text != m.base[p] || text == other[p]) { // else only the other side did something to it
			t.Errorf("%s is %q, want %q", p, got[p], text)
		}
	}
	for p, text := range got {
		if text != mine[p] && text != theirs[p] {
			t.Errorf("%s is %q: nobody wrote that there", p, text)
		}
	}
	end := append(slices.Collect(maps.Values(got)), shown...)
	for _, files := range []map[string]string{mine, theirs} {
		for p, text := range files {
			if !slices.Contains(end, text) && !slices.Contains(slices.Collect(maps.Values(m.base)), text) {
				t.Errorf("%s with %q is gone, and nobody was shown it", p, text)
			}
		}
	}
	same(t, "ann", ann.files(), got)
	if s := ann.e.Status(); !s.Saved() || s.Draft != "" {
		t.Errorf("status %+v", s)
	}
}

// A person chooses between two texts that were written by people, also when git has already
// merged a moved file with something.
func TestPublish_MovedFiles(t *testing.T) {
	for _, m := range movedShapes() {
		for _, side := range []Side{Mine, Theirs} {
			t.Run(fmt.Sprintf("%s/%s", m.name, side), func(t *testing.T) {
				m.play(t, fakeServer{newFakeRepo(m.base)}, side)
			})
		}
	}
}

// The question about what was done to a moved file is about its old place. When the other side
// has a file by now where that place has a folder, no commit can put it there: the person
// gives one of the two another name first. The other choice needs no such thing.
func TestPublish_MovedAwayFromAFolder(t *testing.T) {
	for _, side := range []Side{Mine, Theirs} {
		for _, s := range takenShapes() {
			t.Run(fmt.Sprintf("%s/%s", s.name, side), func(t *testing.T) { s.play(t, fakeServer{newFakeRepo(s.base)}, side) })
		}
	}
}

// takenShape is one where the draft has to move something before it can be published.
type takenShape struct {
	name              string
	base, draft, main map[string]string
	needs             Side              // this choice needs room, or "both"
	why               string            // and says so
	from, to          string            // where that is made
	want              map[string]string // the main version at the end, with Mine
}

func takenShapes() []takenShape {
	base := map[string]string{"d/n": numbered("2", "8"), "k": "k\n"}
	return []takenShape{
		{"main has a file", base, map[string]string{"d/n": numbered("D", "8"), "m": "D m\n", "k": "k\n"},
			map[string]string{"d": "T d\n", "m": numbered("T", "8"), "k": "k\n"}, Mine, whyTheirFile, "d/n", "e/n",
			map[string]string{"d": "T d\n", "e/n": numbered("D", "8"), "m": "D m\n", "k": "k\n"}},
		{"the draft has a file", base, map[string]string{"d": "D d\n", "m": numbered("D", "8"), "k": "k\n"},
			map[string]string{"d/n": numbered("T", "8"), "m": "T m\n", "k": "k\n"}, Theirs, whyMyFile, "d", "e",
			map[string]string{"d": "D d\n", "m": numbered("D", "8"), "k": "k\n"}},
		{"both left, main has a file", base, map[string]string{"m": numbered("D", "8"), "k": "k\n"},
			map[string]string{"d": "T d\n", "o": numbered("T", "8"), "k": "k\n"}, "", "", "", "",
			map[string]string{"d": "T d\n", "m": numbered("D", "8"), "o": numbered("T", "8"), "k": "k\n"}},
		{"both left, the draft has a file", base, map[string]string{"d": "D d\n", "m": numbered("D", "8"), "k": "k\n"},
			map[string]string{"o": numbered("T", "8"), "k": "k\n"}, "both", whyBothLeft, "d", "e",
			map[string]string{"e": "D d\n", "m": numbered("D", "8"), "k": "k\n"}},
	}
}

func (s takenShape) play(t *testing.T, to server, side Side) {
	t.Helper()
	ann, bea := clientOf(t, to, "").open(), clientOf(t, to, "").open()
	for c, files := range map[*client]map[string]string{ann: s.draft, bea: s.main} {
		c.remove("d/n")
		c.remove("d")
		for p, text := range files {
			c.write(p, text)
		}
	}
	ann.flush()
	if err := bea.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	// publish answers all questions, and tells which files still keep the draft from it.
	publish := func() (open []FileNote) {
		t.Helper()
		for range 4 {
			err := ann.e.Publish(bg, "")
			var u *UnsentError
			if err == nil {
				return nil
			} else if !errors.As(err, &u) {
				t.Fatal(err)
			}
			open = u.Files
			if slices.ContainsFunc(open, func(n FileNote) bool { return n.Why == s.why }) {
				return open
			}
			for _, c := range ann.e.Status().Conflicts {
				if err := ann.resolve(c.Path, side); err != nil {
					t.Fatal(err)
				}
			}
		}
		return open
	}
	open := publish()
	if side != s.needs && s.needs != "both" {
		if len(open) > 0 {
			t.Fatalf("open: %+v", open)
		}
	} else {
		if !slices.ContainsFunc(open, func(n FileNote) bool { return n.Path == "d" && n.Why == s.why }) {
			t.Fatalf("open: %+v", open)
		}
		if cs := ann.e.Status().Conflicts; side == s.needs && (len(cs) != 1 || cs[0].Path != "d/n") {
			t.Fatalf("the person cannot change their mind: %+v", cs)
		}
		ann.move(s.from, s.to, "")
		ann.flush()
		if open := publish(); len(open) > 0 {
			t.Fatalf("then open: %+v", open)
		}
	}
	if got := to.files(""); side == Mine {
		same(t, "main", got, s.want)
	} else {
		for p, text := range s.main {
			if got[p] != text {
				t.Errorf("%s is %q, want %q", p, got[p], text)
			}
		}
	}
	same(t, "ann", ann.files(), to.files(""))
}

// git can take a folder for renamed when its last file goes elsewhere, and then puts what the
// other side has in it there too. One file of these was lost, or nothing could be published.
func TestPublish_NoFolderIsTakenForRenamed(t *testing.T) {
	for _, s := range emptiedShapes() {
		for _, side := range []Side{Mine, Theirs} {
			t.Run(fmt.Sprintf("%s/%s", s.name, side), func(t *testing.T) { s.play(t, fakeServer{newFakeRepo(s.base)}, side) })
		}
	}
}

type emptiedShape struct {
	name           string
	base, ann, bea map[string]string
	asked          []string
	want, theirs   map[string]string // the main version at the end, theirs if the answers make a difference
}

func emptiedShapes() []emptiedShape {
	x, n := numbered("2", "8"), "q\nw\ne\nr\nt\ny\nu\n"
	type files = map[string]string
	return []emptiedShape{
		{"into the folder that the other empties", files{"a/x": x, "a/y": "y\n", "b/n": n},
			files{"a/x": numbered("D", "8"), "a/y": "y\n", "a/n": n}, files{"b/x": x, "a/y": "y\n", "b/n": n}, nil,
			files{"b/x": numbered("D", "8"), "a/y": "y\n", "a/n": n}, nil},
		{"into the folder above", files{"docs/old/page": x, "docs/index": "index\n"},
			files{"docs/page": x, "docs/index": "index\n"}, files{"docs/old/page": x, "docs/old/index": "old index\n", "docs/index": "index\n"}, nil,
			files{"docs/page": x, "docs/old/index": "old index\n", "docs/index": "index\n"}, nil},
		{"the only file, to two places", files{"a/x": x, "k": "k\n"},
			files{"a/y": numbered("D", "8"), "k": "k\n"}, files{"m": numbered("T", "8"), "k": "k\n"}, []string{"a/y", "m"},
			files{"a/y": numbered("D", "8"), "k": "k\n"}, files{"m": numbered("T", "8"), "k": "k\n"}},
	}
}

func (s emptiedShape) play(t *testing.T, to server, side Side) {
	t.Helper()
	ann, bea := clientOf(t, to, "").open(), clientOf(t, to, "").open()
	for c, files := range map[*client]map[string]string{ann: s.ann, bea: s.bea} {
		for p := range s.base {
			if _, there := files[p]; !there {
				c.remove(p)
			}
		}
		for p, text := range files {
			c.write(p, text)
		}
	}
	ann.flush()
	if err := bea.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	var asked []string
	err := ann.e.Publish(bg, "")
	var u *UnsentError
	for i := 0; i < 3 && errors.As(err, &u); i++ {
		for _, c := range ann.e.Status().Conflicts {
			asked = append(asked, c.Path)
			if err := ann.resolve(c.Path, side); err != nil {
				t.Fatal(err)
			}
		}
		err = ann.e.Publish(bg, "")
	}
	if err != nil {
		t.Fatalf("Publish = %v, %+v", err, ann.e.Status())
	}
	if !slices.Equal(asked, s.asked) {
		t.Errorf("asked about %v, want %v", asked, s.asked)
	}
	want := s.want
	if side == Theirs && s.theirs != nil {
		want = s.theirs
	}
	bea.pull()
	same(t, "main", to.files(""), want)
	same(t, "ann", ann.files(), want)
	same(t, "bea", bea.files(), want)
}

// The server refuses what the answers make of the merge. The questions are there again, and
// another answer gets through.
func TestPublish_AnAnswerIsRefused(t *testing.T) {
	repo := newFakeRepo(map[string]string{"f": "f\n", "g": "g\n"})
	ann := newClient(t, repo, "").open()
	ann.write("f", "ann's\n")
	ann.write("g", "ann's g\n")
	ann.flush()
	repo.push("", map[string]string{"f": "bea's\n", "g": "bea's g\n"})
	ask := func() (paths []string) {
		for _, c := range ann.e.Status().Conflicts {
			if s, err := ann.e.Compare(bg, c.Path); err != nil || string(s.Mine) == "" || string(s.Theirs) == "" || c.Why != whyClash {
				t.Errorf("%+v: %+v, %v", c, s, err)
			}
			paths = append(paths, c.Path)
		}
		return paths
	}
	var u *UnsentError
	if err := ann.e.Publish(bg, ""); !errors.As(err, &u) || !slices.Equal(ask(), []string{"f", "g"}) {
		t.Fatalf("Publish = %v", err)
	}
	for _, again := range []bool{false, true} {
		_ = ann.resolve("f", Theirs)
		if again { // in two steps, and with a start in between
			if err := ann.e.Publish(bg, ""); !errors.As(err, &u) || !slices.Equal(ask(), []string{"g"}) {
				t.Fatalf("Publish = %v", err)
			}
			ann.open()
		}
		_ = ann.resolve("g", Theirs)
		ann.remote.fault = nth("Commit", 1, refused)
		if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrRefused) || !slices.Equal(ask(), []string{"f", "g"}) {
			t.Fatalf("Publish = %v, asked about %v", err, ask())
		}
		ann.remote.fault = nil
	}
	// No connection is no answer.
	_ = ann.resolve("f", Mine)
	_ = ann.resolve("g", Theirs)
	ann.remote.fault = nth("Commit", 1, lostAsked)
	if err := ann.e.Publish(bg, ""); !errors.Is(err, ErrOffline) || len(ask()) > 0 {
		t.Fatalf("Publish = %v, asked about %v", err, ask())
	}
	ann.remote.fault = nil
	if err := ann.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "main", repo.files(""), map[string]string{"f": "ann's\n", "g": "bea's g\n"})
}

// asksMore is a server whose merge into the draft asks about one more file than its publish.
type asksMore struct{ Remote }

func (r asksMore) Commit(ctx context.Context, req CommitRequest) (CommitAnswer, error) {
	if req.MergeTrunk != "" && len(req.Ops) > 0 {
		return CommitAnswer{Status: Conflicted, Files: []MainConflict{{Path: "f"}, {Path: "more"}}}, nil
	}
	return r.Remote.Commit(ctx, req)
}

func TestPublish_TheMergeAsksMore(t *testing.T) {
	repo := newFakeRepo(map[string]string{"f": "f\n"})
	ann := newClient(t, repo, "")
	ann.cfg.Remote = asksMore{ann.remote}
	ann.open()
	ann.write("f", "ann's\n")
	ann.flush()
	repo.push("", map[string]string{"f": "bea's\n"})
	var u *UnsentError
	if err := ann.e.Publish(bg, ""); !errors.As(err, &u) {
		t.Fatal(err)
	}
	_ = ann.resolve("f", Mine)
	err := ann.e.Publish(bg, "")
	if cs := ann.e.Status().Conflicts; !errors.Is(err, ErrRefused) || !strings.HasSuffix(err.Error(), "asks about more") || len(cs) != 1 {
		t.Errorf("Publish = %v, %+v", err, cs)
	}
}

// Of a folder that was moved, only the file that git has merged is asked about. What the main
// version did to the others is in their new places.
func TestPublish_MovedFolder(t *testing.T) {
	page := func(i int, first, last string) string {
		text := first + "\n"
		for l := range 8 {
			text += fmt.Sprintf("line %d of %d\n", l, i)
		}
		return text + last + "\n"
	}
	start := map[string]string{}
	for i := range 6 {
		start[fmt.Sprint("a/", i)] = page(i, "-", "-")
	}
	repo := newFakeRepo(start)
	ann, bea := newClient(t, repo, "").open(), newClient(t, repo, "").open()
	for i := range 6 {
		ann.remove(fmt.Sprint("a/", i))
		ann.write(fmt.Sprint("b/", i), page(i, "-", fmt.Sprint("ann ", i)))
		bea.write(fmt.Sprint("a/", i), page(i, fmt.Sprint("bea ", i), "-"))
	}
	ann.pull()
	if err := ann.e.ResolveMissing(bg, ann.e.Status().Missing, true); err != nil {
		t.Fatal(err)
	}
	ann.flush()
	bea.write("b/3", "bea's own\n")
	if err := bea.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	var u *UnsentError
	if err := ann.e.Publish(bg, ""); !errors.As(err, &u) {
		t.Fatal(err)
	}
	var asked []string
	for _, c := range ann.e.Status().Conflicts {
		asked = append(asked, c.Path)
	}
	if !slices.Equal(asked, []string{"a/3", "b/3"}) {
		t.Errorf("asked about %v", asked)
	}
	for _, p := range asked {
		if err := ann.resolve(p, Mine); err != nil {
			t.Fatal(err)
		}
	}
	if err := ann.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	got := repo.files("")
	for i := range 6 {
		p := fmt.Sprint("b/", i)
		if !strings.Contains(got[p], fmt.Sprint("ann ", i)) || strings.Contains(got[p], fmt.Sprint("bea ", i)) == (i == 3) {
			t.Errorf("%s is %q", p, got[p])
		}
		if text, there := got[fmt.Sprint("a/", i)]; there {
			t.Errorf("a/%d is there again: %q", i, text)
		}
	}
}

// The draft has changed a file in a folder that is a file in the main version. The plugin
// answers that and then cannot take its try back, which would keep everybody from publishing.
func TestPublish_NobodyIsStuck(t *testing.T) {
	for _, s := range stuckShapes() {
		t.Run(s.name, func(t *testing.T) { s.playStuck(t, fakeServer{newFakeRepo(s.base)}) })
	}
}

func stuckShapes() []takenShape {
	base := map[string]string{"c/x": numbered("2", "8"), "n": numbered("two", "eight"), "f": "f\n"}
	return []takenShape{
		{name: "changed there", base: base, draft: map[string]string{"c/x": numbered("D", "8"), "n": base["n"], "f": "f\n"},
			main: map[string]string{"c": "T c\n", "n": base["n"], "f": "f\n"}, from: "c/x", to: "k/x"},
		{name: "moved there", base: base, draft: map[string]string{"c/x": base["c/x"], "b/n": numbered("D", "eight"), "f": "f\n"},
			main: map[string]string{"c/x": base["c/x"], "n": numbered("T", "eight"), "b": "T b\n", "f": "f\n"}, from: "b/n", to: "k/n"},
		{name: "moved to where a file was", base: base, draft: map[string]string{"c/x": base["c/x"], "f/n": numbered("D", "eight")},
			main: map[string]string{"c/x": base["c/x"], "n": numbered("T", "eight"), "f": "T f\n"}, from: "f/n", to: "k/n"},
	}
}

func (s takenShape) playStuck(t *testing.T, to server) {
	t.Helper()
	ann, bea, cat := clientOf(t, to, "").open(), clientOf(t, to, "").open(), clientOf(t, to, "").open()
	set := func(c *client, files map[string]string) {
		for p := range s.base {
			c.remove(p)
		}
		_ = os.Remove(c.path("c"))
		for p, text := range files {
			c.write(p, text)
		}
	}
	set(ann, s.draft)
	ann.flush()
	set(bea, s.main)
	if err := bea.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	var u *UnsentError
	folder := path.Dir(s.from)
	if err := ann.e.Publish(bg, ""); !errors.As(err, &u) || !slices.Contains(u.Files, FileNote{folder, whyTheirFile}) {
		t.Fatalf("Publish = %v", err)
	}
	cat.write("other", "cat's\n")
	if err := cat.e.Publish(bg, ""); err != nil {
		t.Fatalf("somebody else: %v", err)
	}
	ann.move(s.from, s.to, "")
	ann.flush()
	for range 4 {
		err := ann.e.Publish(bg, "")
		if err == nil {
			break
		} else if !errors.As(err, &u) {
			t.Fatal(err)
		}
		for _, c := range ann.e.Status().Conflicts {
			answer := Mine
			if c.Path == folder {
				answer = Theirs // the draft had removed the file to have the folder
			}
			if err := ann.resolve(c.Path, answer); err != nil {
				t.Fatal(err)
			}
		}
	}
	got := to.files("")
	if got[s.to] != s.draft[s.from] || got[folder] != s.main[folder] || got["other"] != "cat's\n" {
		t.Errorf("main %v", got)
	}
}

// The file with the folder's name comes to the main version after Ann's copy has looked.
func TestPublish_StuckAtTheLastMoment(t *testing.T) {
	s := stuckShapes()[0]
	repo := newFakeRepo(s.base)
	ann := newClient(t, repo, "").open()
	ann.write(s.from, s.draft[s.from])
	ann.flush()
	came := false
	ann.remote.fault = func(method string) fault {
		if method == "Publish" && !came {
			came = true
			repo.push("", map[string]string{"c/x": "", "c": s.main["c"]})
		}
		return fine
	}
	var u *UnsentError
	if err := ann.e.Publish(bg, ""); !came || !errors.As(err, &u) || !slices.Contains(u.Files, FileNote{"c", whyTheirFile}) {
		t.Errorf("Publish = %v", err)
	}
	if repo.stuck {
		t.Error("nobody can publish any more")
	}
}

// A draft that has the main version already, and a folder where that has a file.
func TestPublish_FolderForAFile(t *testing.T) {
	repo := newFakeRepo(map[string]string{"f": "f\n"})
	ann := newClient(t, repo, "").open()
	ann.remove("f")
	ann.write("f/n", "n\n")
	if err := ann.e.Publish(bg, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "main", repo.files(""), map[string]string{"f/n": "n\n"})
}

// Somebody else publishes the draft between the two steps of such a merge, and Ann has saved
// something meanwhile. Publishing is not done before that is published too.
func TestPublish_GoneBeforeTheMerge(t *testing.T) {
	repo := newFakeRepo(takenShapes()[2].base)
	ann := newClient(t, repo, "").open()
	ann.move("d/n", "m", numbered("D", "8"))
	ann.flush()
	d := onlyDraft(t, repo)
	repo.push("", map[string]string{"d/n": "", "d": "T d\n", "o": numbered("T", "8")})
	asked := 0
	ann.remote.fault = func(method string) fault {
		if method == "Publish" {
			if asked++; asked == 2 {
				ann.write("k", "saved meanwhile\n")
				if a, err := repo.publish(d, repo.drafts[d]); err != nil || a.Status != Published {
					t.Error(a, err)
				}
			}
		}
		return fine
	}
	err := ann.e.Publish(bg, "")
	got := repo.files("")
	if s := ann.e.Status(); err != nil || asked < 2 || !s.Saved() || got["k"] != "saved meanwhile\n" {
		t.Errorf("Publish = %v after %d tries, %+v, main %v", err, asked, s, got)
	}
	if got["m"] != numbered("D", "8") || got["o"] != numbered("T", "8") || got["d"] != "T d\n" || got["d/n"] != "" {
		t.Errorf("main %v", got)
	}
}

// The connection goes when the file is put back, or when the draft is published right after. The
// file is in no draft and no main version for good.
func TestPublish_LostWhilePuttingBack(t *testing.T) {
	for _, f := range []fault{lostAsked, lostAnswer} {
		at, method := 0, "Commit"
		for {
			at++
			repo := newFakeRepo(takenShapes()[2].base)
			ann := newClient(t, repo, "").open()
			ann.move("d/n", "m", numbered("D", "8"))
			ann.flush()
			repo.push("", map[string]string{"d/n": "", "d": "T d\n", "o": numbered("T", "8")})
			n := 0
			ann.remote.fault = func(m string) fault {
				if m == method {
					if n++; n == at {
						return f
					}
				}
				return fine
			}
			err := ann.e.Publish(bg, "")
			if n < at { // it is asked no more often than that
				if err != nil || at == 1 {
					t.Fatalf("%s %d times: %v", method, n, err)
				}
				if method == "Publish" {
					break
				}
				at, method = 0, "Publish"
				continue
			}
			if !errors.Is(err, ErrOffline) {
				t.Fatalf("fault %v at %s: %v", f, method, err)
			}
			ann.open()
			ann.flush()
			for _, d := range append(repo.ids(), "") {
				if text, there := repo.files(d)["d/n"]; there {
					t.Errorf("fault %v at %s: %q has the file again: %q", f, method, d, text)
				}
			}
			if len(repo.ids()) > 0 { // else that try got through
				if err := ann.e.Publish(bg, ""); err != nil {
					t.Fatalf("fault %v at %s: %v", f, method, err)
				}
			}
			same(t, "main", repo.files(""), takenShapes()[2].want)
		}
	}
}

// Which file of a side is meant by what git has at a path.
func TestOwnVersion(t *testing.T) {
	own := map[string]string{"p": "1", "a/x": "2", "c/x": "3", "f/x": "8", "a/y": "4", "d/y": "4", "a/z": "5", "e/z": "6"}
	other := map[string]string{"e/z": "7"}
	for range 20 { // maps have no order
		for _, c := range []struct {
			path, git, want string
			ok              bool
		}{
			{"p", "1", "1", true},
			{"p", "made", "1", true},
			{"p", "2", "1", true}, // another file of this side
			{"p", "", "1", true},
			{"new", "", "", true},
			{"new", "3", "3", true}, // a plain move
			{"b/x", "3", "3", true},
			{"b/x", "made", "", false}, // in a folder that the other side moved: which one?
			{"b/y", "made", "4", true}, // the same in both
			{"b/z", "made", "5", true}, // the other one is not new
			{"b/w", "made", "", true},
		} {
			if got, ok := ownVersion(c.path, c.git, own, other); got != c.want || ok != c.ok {
				t.Errorf("%s with %q: %q, %v", c.path, c.git, got, ok)
			}
		}
	}
}
