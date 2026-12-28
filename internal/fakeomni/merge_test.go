package fakeomni

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// What git 2.50 has in its index after a merge, in the plugin's order of the sides. "made" is
// a text that is no file of either side.
func TestMerge_AsGit(t *testing.T) {
	lines := func(second, last string) string { return "1\n" + second + "\n3\n4\n5\n6\n7\n" + last + "\n" }
	other := func(fourth string) string { return "q\nw\ne\n" + fourth + "\nt\ny\nu\n" }
	n := Tree{"n": lines("2", "8")}
	for _, c := range []struct {
		name              string
		base, draft, main Tree
		want              string
	}{
		{"moved, changed", n, Tree{"m": lines("D", "8")}, Tree{"n": lines("T", "8")}, "m: base:n draft:m main:n"},
		{"changed, moved", n, Tree{"n": lines("D", "8")}, Tree{"m": lines("T", "8")}, "m: base:n draft:n main:m"},
		{"moved to a file", n, Tree{"m": lines("D", "8")}, Tree{"n": lines("T", "8"), "m": "x\n"}, "m: - made main:m"},
		{"moved to a file, no clash", n, Tree{"m": lines("D", "8")}, Tree{"n": lines("2", "T"), "m": "x\n"}, "m: - made main:m"},
		{"only moved to a file", n, Tree{"m": lines("2", "8")}, Tree{"n": lines("T", "8"), "m": "x\n"}, "m: - main:n main:m"},
		{"main moved to a file", n, Tree{"n": lines("D", "8"), "m": "x\n"}, Tree{"m": lines("T", "8")}, "m: - draft:m made"},
		{"two places", n, Tree{"m": lines("D", "8")}, Tree{"o": lines("T", "8")}, "m: - made -; n: base:n - -; o: - - made"},
		{"two places, no clash", n, Tree{"m": lines("D", "8")}, Tree{"o": lines("2", "T")}, "m: - made -; n: base:n - -; o: - - made"},
		{"two places, one taken", n, Tree{"m": lines("D", "8")}, Tree{"o": lines("T", "8"), "m": "x\n"},
			"m: - made main:m; n: base:n - -; o: - - made"},
		{"two files to one place", Tree{"n": lines("2", "8"), "p": other("r")}, Tree{"m": lines("D", "8"), "p": other("D")},
			Tree{"m": other("T"), "n": lines("T", "8")}, "m: - made made"},
		{"moved, deleted", n, Tree{"m": lines("D", "8")}, Tree{}, "m: base:n draft:m -"},
		{"deleted, moved", n, Tree{}, Tree{"m": lines("T", "8")}, "m: base:n - main:m"},
		{"moved to a file, deleted", n, Tree{"m": lines("D", "8")}, Tree{"m": "x\n"}, "m: - draft:m main:m"},
		{"to the same place", n, Tree{"m": lines("D", "8")}, Tree{"m": lines("T", "8")}, "m: base:n draft:m main:m"},
	} {
		s := New(nil)
		who := map[string][]string{}
		trees := []Tree{}
		for i, files := range []Tree{c.base, c.draft, c.main} {
			tree := Tree{"k": s.blob([]byte("k\n"))}
			for p, text := range files {
				tree[p] = s.blob([]byte(text))
				who[tree[p]] = append(who[tree[p]], []string{"base:", "draft:", "main:"}[i]+p)
			}
			trees = append(trees, tree)
		}
		_, found := Merge(trees[0], trees[1], trees[2], func(v string) []byte { return s.blobs[v] }, s.blob)
		slices.SortFunc(found, func(a, b Conflict) int { return strings.Compare(a.Path, b.Path) })
		var got []string
		for _, f := range found {
			line := f.Path + ":"
			for _, v := range []string{f.Base, f.Draft, f.Main} {
				switch {
				case v == "":
					line += " -"
				case len(who[v]) == 0:
					line += " made"
				default:
					line += " " + fmt.Sprint(who[v][0])
				}
			}
			got = append(got, line)
		}
		if g := strings.Join(got, "; "); g != c.want {
			t.Errorf("%s: %q, git has %q", c.name, g, c.want)
		}
	}
}
