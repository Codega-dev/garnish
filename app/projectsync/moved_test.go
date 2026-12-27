package projectsync

import (
	"errors"
	"fmt"
	"maps"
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
	folder            bool // one side has moved folder a to b, and git puts there what the other has in a
}

// movedShapes are those where git merges the moved file before it asks, so that its answer has
// a text that nobody wrote, or that is another file's.
func movedShapes() []movedShape {
	n := map[string]string{"n": numbered("2", "8")}
	letters := func(fourth string) string { return "q\nw\ne\n" + fourth + "\nt\ny\nu\n" }
	type files = map[string]string
	return []movedShape{
		{"moved to a file", n, files{"m": numbered("D", "8")}, files{"n": numbered("T", "8"), "m": "T m\n"}, false},
		{"moved to a file, no clash", n, files{"m": numbered("D", "8")}, files{"n": numbered("2", "T"), "m": "T m\n"}, false},
		{"only moved to a file", n, files{"m": numbered("2", "8")}, files{"n": numbered("T", "8"), "m": "T m\n"}, false},
		{"main moved to a file", n, files{"n": numbered("D", "8"), "m": "D m\n"}, files{"m": numbered("T", "8")}, false},
		{"two places", n, files{"m": numbered("D", "8")}, files{"o": numbered("T", "8")}, false},
		{"two places, no clash", n, files{"m": numbered("D", "8")}, files{"o": numbered("2", "T")}, false},
		{"two places, one taken", n, files{"m": numbered("D", "8")}, files{"o": numbered("T", "8"), "m": "T m\n"}, false},
		{"two files to one place", files{"n": numbered("2", "8"), "p": letters("r")},
			files{"m": numbered("D", "8"), "p": letters("D p")}, files{"m": letters("T"), "n": numbered("T n", "8")}, false},
		{"marks of one's own", n, files{"m": numbered("<<<<<<<< HEAD\nD\n========\n>>>>>>>> x", "8")},
			files{"n": numbered("T", "8"), "m": "T m\n"}, false},
		{"not text", files{"n": "\x00" + numbered("2", "8")}, files{"m": "\x00" + numbered("D", "8")},
			files{"n": "\x00" + numbered("T", "8"), "m": "T m\n"}, false},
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
	if m.folder {
		for _, files := range []map[string]string{mine, theirs} {
			for p, text := range files {
				if rest, in := strings.CutPrefix(p, "a/"); in {
					delete(files, p)
					files["b/"+rest] = text
				}
			}
		}
	}
	own := mine
	if side == Theirs {
		own = theirs
	}
	for p, text := range own {
		if got[p] != text {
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
