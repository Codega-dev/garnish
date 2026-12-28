package fakeomni

import (
	"bytes"
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/editors"
)

// Tree is the files of a commit: their versions by path.
type Tree = map[string]string

// Conflict is a file that a merge leaves to a person, as git's index has it.
type Conflict struct{ Path, Base, Draft, Main string }

// Merge merges a draft and the main version, which parted at base, as far as the plugin's git
// does: it follows files that one side moved. read and write are the store of the contents.
//
// What git leaves in its index for a moved file is not always a file of one side. When the
// other side has a file of its own at the new place, or has moved the same file elsewhere,
// git first merges what both did to the moved file, and puts that there: with its marks
// ("<<<<<<<<") where they clash, and the other side's file as it is when only that one had
// changed it. The place it was moved from is not in the answer then.
//
// Files that both changed are always a conflict here, also where git would merge their
// lines. A folder is never taken for renamed: the plugin has git not guess that
// (merge.directoryRenames=false), so what is put into a folder that somebody else moved stays
// in the old one.
func Merge(base, draft, main Tree, read func(string) []byte, write func([]byte) string) (Tree, []Conflict) {
	fromD, toD := moved(base, draft, main, read)
	fromM, toM := moved(base, main, draft, read)
	tree := Tree{}
	var out []Conflict
	settle := func(p, b, d, m string, asked bool) {
		v := d
		switch {
		case asked, d != m && m != b && d != b:
			out = append(out, Conflict{p, b, d, m})
			v = cmp.Or(d, m) // what one side deleted and the other changed is left there
		case d != m && m != b:
			v = m
		}
		if v != "" {
			tree[p] = v
		}
	}
	// text is what git has at p for the side that moved a file there from "from".
	text := func(p, from string, mine, other Tree, otherTo map[string]string, isDraft bool) (v string, both bool) {
		o := other[from]
		if q := otherTo[from]; q != "" {
			o, both = other[q], true
		}
		if o == "" {
			return mine[p], false
		}
		b := base[from]
		switch {
		case o == b || o == mine[p]:
			return mine[p], both
		case mine[p] == b:
			return o, both
		}
		d, m := mine[p], o
		if !isDraft {
			d, m = m, d
		}
		text, clashes := editors.Merge3(string(read(b)), string(read(d)), string(read(m)))
		if len(clashes) > 0 {
			text = "<<<<<<<< HEAD\n" + string(read(m)) + "========\n" + string(read(d)) + ">>>>>>>> draft\n"
		}
		return write([]byte(text)), both
	}
	all := maps.Clone(base)
	maps.Copy(all, draft)
	maps.Copy(all, main)
	for _, p := range slices.Sorted(maps.Keys(all)) {
		sd, sm := fromD[p], fromM[p]
		switch {
		case sd == "" && sm == "":
			if toD[p] != "" && toM[p] != "" && toD[p] != toM[p] {
				out = append(out, Conflict{Path: p, Base: base[p]})
			} else if toD[p] == "" && toM[p] == "" {
				settle(p, base[p], draft[p], main[p], false)
			}
			continue
		case sd == sm:
			settle(p, base[sd], draft[p], main[p], false)
			continue
		case sd != "" && main[p] == "" && toM[sd] == "":
			settle(p, base[sd], draft[p], main[sd], false)
			continue
		case sm != "" && draft[p] == "" && toD[sm] == "":
			settle(p, base[sm], draft[sm], main[p], false)
			continue
		}
		d, m, asked := draft[p], main[p], false
		if sd != "" {
			d, asked = text(p, sd, draft, main, toM, true)
		}
		if sm != "" {
			both := false
			m, both = text(p, sm, main, draft, toD, false)
			asked = asked || both
		}
		settle(p, "", d, m, asked)
	}
	return tree, out
}

// moved finds the files that side has moved: where each came from, and where each went. A
// file has moved when most of its lines are in a new one, as in git.
func moved(base, side, other Tree, read func(string) []byte) (from, to map[string]string) {
	from, to = map[string]string{}, map[string]string{}
	var gone, fresh []string
	for p, v := range base {
		if side[p] == "" && len(read(v)) > 0 {
			gone = append(gone, p)
		}
	}
	for p, v := range side {
		if base[p] == "" && other[p] != v {
			fresh = append(fresh, p)
		}
	}
	type pair struct {
		from, to string
		alike    float64
	}
	var pairs []pair
	for _, g := range gone {
		for _, f := range fresh {
			if a := alike(read(base[g]), read(side[f])); a >= 0.5 {
				pairs = append(pairs, pair{g, f, a})
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(b.alike, a.alike), cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	for _, p := range pairs {
		if to[p.from] == "" && from[p.to] == "" {
			to[p.from], from[p.to] = p.to, p.from
		}
	}
	return from, to
}

// alike is how much of the larger one of two files the other has too, line by line.
func alike(a, b []byte) float64 {
	if bytes.Equal(a, b) {
		return 1
	}
	lines := map[string]int{}
	for l := range strings.Lines(string(a)) {
		lines[l]++
	}
	same := 0
	for l := range strings.Lines(string(b)) {
		if lines[l] > 0 {
			lines[l]--
			same += len(l)
		}
	}
	return float64(same) / float64(max(len(a), len(b)))
}
