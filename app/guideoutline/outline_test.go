package guideoutline

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

const sample = "// Harbour guide\n\nintro.md\n# Getting aboard\n$ welcome.md\n  // indented comment\n  ropes.md  \n" +
	"## Deck\n### Mast\na/b.md\n## Galley\nother.manifest\n# Timetables\nferries.md\n\n// end\n"

func parse(t testing.TB, text string) *Outline {
	t.Helper()
	o, problems := Parse(text)
	if o == nil {
		t.Fatalf("Parse(%q): %v", text, problems)
	}
	return o
}

// id finds a node by its section name or path.
func id(t testing.TB, o *Outline, label string) int {
	t.Helper()
	found := 0
	o.Walk(func(n, _ *Node) {
		if found == 0 && n.Name+n.Path == label {
			found = n.ID
		}
	})
	if found == 0 {
		t.Fatalf("no node %q in %q", label, o.String())
	}
	return found
}

func kinds(nodes []*Node) (out []Kind) {
	for _, n := range nodes {
		out = append(out, n.Kind)
	}
	return out
}

func TestRoundTrip(t *testing.T) {
	fixtures := map[string]string{
		"empty":           "",
		"only newline":    "\n",
		"simple":          "# A\npage.md\n",
		"no final":        "# A\npage.md",
		"crlf":            "// c\r\n# A\r\n$ idx.md\r\n\r\n## B\r\nx.md\r\n",
		"crlf no final":   "# A\r\nx.md",
		"mixed endings":   "# A\r\nx.md\ny.md\r\n",
		"sample":          sample,
		"messy space":     "   # A   \n\t$   idx.md\t\n \n#B\n",
		"skipped level":   "# A\n### C\n## B\nx.md\n",
		"deep":            "# 1\n## 2\n### 3\n#### 4\n##### 5\n###### 6\np.md\n",
		"trailing blank":  "# A\nx.md\n\n\n",
		"comments only":   "// a\n\n// b",
		"root pages only": "a.md\nb.md\n",
		"bare dollar":     "$\n",
		"guides":          "# A\n$ crew.manifest\nother/crew.manifest\n",
		"odd lines":       "\ufeff# A\n#B\n#\tC\n####### D\n",
	}
	for name, text := range fixtures {
		t.Run(name, func(t *testing.T) {
			if got := parse(t, text).String(); got != text {
				t.Errorf("got %q, want %q", got, text)
			}
		})
	}
}

func TestParseTree(t *testing.T) {
	o := parse(t, sample)
	if got := kinds(o.Nodes); !slices.Equal(got, []Kind{Page, Section, Section}) {
		t.Fatalf("top %v", got)
	}
	aboard := o.Nodes[1]
	if aboard.Name != "Getting aboard" || !slices.Equal(kinds(aboard.Children), []Kind{Page, Page, Section, Section}) {
		t.Fatalf("section %q %v", aboard.Name, kinds(aboard.Children))
	}
	welcome, ropes, deck, galley := aboard.Children[0], aboard.Children[1], aboard.Children[2], aboard.Children[3]
	if welcome.Path != "welcome.md" || !welcome.Intro || ropes.Path != "ropes.md" || ropes.Intro {
		t.Errorf("pages %+v %+v", welcome, ropes)
	}
	if !slices.Equal(ropes.leading, []string{"  // indented comment\n"}) {
		t.Errorf("leading %q", ropes.leading)
	}
	if m := deck.Children[0]; m.Kind != Section || m.Level != 3 || m.Name != "Mast" {
		t.Errorf("mast %+v", m)
	}
	if g := galley.Children[0]; g.Kind != Guide || g.Path != "other.manifest" {
		t.Errorf("guide %+v", g)
	}
	if !slices.Equal(o.trailing, []string{"\n", "// end\n"}) || !slices.Equal(o.Nodes[0].leading, []string{"// Harbour guide\n", "\n"}) {
		t.Errorf("comments %q %q", o.trailing, o.Nodes[0].leading)
	}
	if o.Parent(deck.ID) != aboard || o.Parent(aboard.ID) != nil || o.Find(deck.ID) != deck || o.Find(999) != nil {
		t.Error("Parent or Find")
	}

	a := parse(t, "# A\n## B\nx.md\n").Nodes[0]
	if len(a.Children) != 1 || a.Children[0].Name != "B" || len(a.Children[0].Children) != 1 {
		t.Errorf("a page after a sub-section belongs to it: %+v", a)
	}
	if c := parse(t, "//x.md\n  // y\n"); len(c.Nodes) != 0 || len(c.trailing) != 2 {
		t.Errorf("comments read as pages")
	}
	odd := parse(t, "#B\n#\tC\n####### D\n")
	if !slices.Equal(kinds(odd.Nodes), []Kind{Page, Page, Page}) {
		t.Errorf("not sections: %v", kinds(odd.Nodes))
	}
}

func TestIDsAreDeterministic(t *testing.T) {
	a, b := signature(parse(t, sample), true), signature(parse(t, sample), true)
	if !slices.Equal(a, b) {
		t.Errorf("%v != %v", a, b)
	}
}

func TestProblems(t *testing.T) {
	const noParent2 = "Section at level 2 has no parent section"
	tests := []struct {
		text  string
		fails bool
		want  []Problem
	}{
		{"a.md\n#   \n# ok\n", true, []Problem{{2, "Empty section name"}}},
		{"# A\r\n##\r\n", true, []Problem{{2, "Empty section name"}}},
		{"x.md\n## Orphan\n# A\n### fine\n", true, []Problem{{2, noParent2}}},
		{"# A\n## B\n", false, nil},
		{"## B\n# A\n## C\n", true, []Problem{{1, noParent2}}},
		{"##\n## X\n#\n", true, []Problem{{1, "Empty section name"}, {2, noParent2}, {3, "Empty section name"}}},
		{"# A\n$ a.md\n$ b.md\n", false, []Problem{{3, `Section "A" already has an index entry`}}},
		{"$ a.md\n", false, []Problem{{1, "Intro page has no section above it"}}},
	}
	for _, tt := range tests {
		o, got := Parse(tt.text)
		if (o == nil) != tt.fails || !slices.Equal(got, tt.want) {
			t.Errorf("Parse(%q) = %v, %v", tt.text, o != nil, got)
		}
		if o != nil && o.String() != tt.text {
			t.Errorf("%q written as %q", tt.text, o.String())
		}
	}
}

func TestEdits(t *testing.T) {
	type ed = func(*Outline, func(string) int) error
	add := func(parent, name string, index int) ed {
		return func(o *Outline, n func(string) int) error {
			_, err := o.AddSection(n(parent), name, index)
			return err
		}
	}
	insert := func(parent string, index int, paths ...string) ed {
		return func(o *Outline, n func(string) int) error {
			_, err := o.InsertPages(n(parent), index, paths...)
			return err
		}
	}
	move := func(node, parent string, index int) ed {
		return func(o *Outline, n func(string) int) error { return o.Move(n(node), n(parent), index) }
	}
	rename := func(node, name string) ed {
		return func(o *Outline, n func(string) int) error { return o.RenameSection(n(node), name) }
	}
	indent := func(node string) ed {
		return func(o *Outline, n func(string) int) error { return o.Indent(n(node)) }
	}
	outdent := func(node string) ed {
		return func(o *Outline, n func(string) int) error { return o.Outdent(n(node)) }
	}
	remove := func(node string) ed {
		return func(o *Outline, n func(string) int) error { return o.Remove(n(node)) }
	}
	drop := func(node string, keep bool) ed {
		return func(o *Outline, n func(string) int) error { return o.RemoveSection(n(node), keep) }
	}
	intro := func(node string, v bool) ed {
		return func(o *Outline, n func(string) int) error { return o.SetIntro(n(node), v) }
	}
	const (
		twoIntros = "# A\n$ a.md\nb.md\n# B\n$ c.md\n"
		hoist     = "top.md\n# A\na.md\n## B\nb.md\n# C\n"
		six       = "# 1\n## 2\n### 3\n#### 4\n##### 5\n###### 6\n# Z\n"
	)
	// In a label, "" is the top level and "?" is an entry that does not exist.
	tests := []struct {
		name, in string
		edit     ed
		want     string // for a refused edit, leave empty and set err
		err      string
	}{
		{"add at top", "// keep\n# A\nx.md\n", add("", "  New one ", End), "// keep\n# A\nx.md\n# New one\n", ""},
		{"add blank name", "# A\n", add("", "   ", End), "", "Empty section name"},
		{"add in CRLF", "# A\r\nx.md\r\n", add("", "B", End), "# A\r\nx.md\r\n# B\r\n", ""},
		{"add sub after pages", "# A\nx.md\n", add("A", "Sub", 0), "# A\nx.md\n## Sub\n", ""},
		{"add without final newline", "# A\nx.md", add("", "B", End), "# A\nx.md\n# B", ""},
		{"add keeps name on one line", "", add("", "a\r\nb", End), "# a  b", ""},
		{"add under a page", "x.md\n", add("x.md", "S", End), "", "Not a section"},
		{"add too deep", six, add("6", "7", End), "", "Sections can be no more than six deep"},
		{"add beside a deeper sibling", "# A\n### Deep\n", add("A", "New", 0), "# A\n## New\n## Deep\n", ""},

		{"rename one line", "# A\nx.md\n## B  \ny.md\n", rename("B", "Bee"), "# A\nx.md\n## Bee\ny.md\n", ""},
		{"rename same", "# B\n## C  \n", rename("C", "C"), "# B\n## C  \n", ""},
		{"rename empty", "# A\n", rename("A", ""), "", "Empty section name"},
		{"rename a page", "# A\nx.md\n", rename("x.md", "zzz"), "", "Not a section"},

		{"insert", "# A\none.md\ntwo.md\n", insert("A", 1, "new.md", "sub.manifest", "//no", "#no", "", "$x.md"),
			"# A\none.md\nnew.md\nsub.manifest\ntwo.md\n", ""},
		{"insert nothing usable", "# A\n", insert("A", 0, "//x"), "", "No usable page path"},
		{"insert at top", "# A\nx.md\n", insert("", 5, "top.md"), "top.md\n# A\nx.md\n", ""},
		{"insert stays before sub-sections", "# A\nx.md\n## B\ny.md\n", insert("A", 99, "z.md"), "# A\nx.md\nz.md\n## B\ny.md\n", ""},
		{"insert into empty", "", insert("", 0, "a.md"), "a.md", ""},
		{"insert into one blank line", "\n", insert("", 0, "a.md"), "a.md\n\n", ""},

		{"move page down", "# A\n// about a\n  a.md\nb.md\nc.md\n", move("a.md", "A", 2), "# A\nb.md\nc.md\n// about a\n  a.md\n", ""},
		{"move page across", "# A\na.md\n# B\nb.md\n", move("a.md", "B", 0), "# A\n# B\na.md\nb.md\n", ""},
		{"move subtree down a level", "# A\n# B\n## B1\nb1.md\n# C\n", move("B", "A", 0), "# A\n## B\n### B1\nb1.md\n# C\n", ""},
		{"move to top", "# A\n## B\n### B1\nx.md\n# C\n", move("B", "", 0), "# B\n## B1\nx.md\n# A\n# C\n", ""},
		{"move into child", "# A\n## B\n", move("A", "B", 0), "", "A section cannot be moved into itself"},
		{"move into itself", "# A\n", move("A", "A", 0), "", "A section cannot be moved into itself"},
		{"move unknown", "# A\n", move("?", "", 0), "", "No such entry"},
		{"move into page", "x.md\n# A\n", move("A", "x.md", 0), "", "Not a section"},
		{"move too deep", six, move("Z", "6", 0), "", "Sections can be no more than six deep"},
		{"move without final newline", "# A\na.md\nb.md", move("b.md", "A", 0), "# A\nb.md\na.md", ""},
		{"move intro to top", "# A\n$ a.md\n", move("a.md", "", 0), "a.md\n# A\n", ""},
		{"move intro onto intro", twoIntros, move("a.md", "B", End), "# A\nb.md\n# B\n$ c.md\na.md\n", ""},
		{"move intro to a section without", "# A\n$ a.md\n# B\n", move("a.md", "B", 0), "# A\n# B\n$ a.md\n", ""},

		{"indent", "# A\n# B\nb.md\n", indent("B"), "# A\n## B\nb.md\n", ""},
		{"indent subtree", "# A\n# B\n## B1\n", indent("B"), "# A\n## B\n### B1\n", ""},
		{"indent first section", "x.md\n# A\na.md\n", indent("A"), "", "There is no section just above to indent into"},
		{"indent first page", "x.md\n# A\na.md\n", indent("a.md"), "", "There is no section just above to indent into"},
		{"outdent", "# A\n## B\nb.md\n", outdent("B"), "# A\n# B\nb.md\n", ""},
		{"outdent leaves later siblings", "# A\n## B\n## C\n# D\n", outdent("B"), "# A\n## C\n# B\n# D\n", ""},
		{"outdent page", "top.md\n# A\na.md\n", outdent("a.md"), "top.md\na.md\n# A\n", ""},
		{"outdent at top", "x.md\n# A\n", outdent("A"), "", "Already at the top level"},

		{"remove page", "# A\na.md\n## B\nb.md\n# C\n", remove("a.md"), "# A\n## B\nb.md\n# C\n", ""},
		{"remove subtree", "# A\na.md\n## B\nb.md\n# C\n", remove("A"), "# C\n", ""},
		{"remove unknown", "# A\n", remove("?"), "", "No such entry"},
		{"remove section keeping", hoist, drop("A", true), "top.md\na.md\n# B\nb.md\n# C\n", ""},
		{"remove section all", hoist, drop("A", false), "top.md\n# C\n", ""},
		{"remove section drops its comment", "// about A\n# A\n// about a\na.md\n", drop("A", true), "// about a\na.md\n", ""},
		{"hoisted pages go ahead", "# P\np.md\n## S1\n## X\nx.md\n## S2\n", drop("X", true), "# P\np.md\nx.md\n## S1\n## S2\n", ""},
		{"hoisted sections follow their page", "# P\n## S1\n## X\nx.md\n### Y\n", drop("X", true), "# P\nx.md\n## Y\n## S1\n", ""},
		{"hoisted intro", "# P\n$ p.md\n## X\n$ x.md\n", drop("X", true), "# P\n$ p.md\nx.md\n", ""},
		{"remove section on a page", "a.md\n", drop("a.md", true), "", "Not a section"},

		{"set intro", twoIntros, intro("b.md", true), "# A\na.md\n$ b.md\n# B\n$ c.md\n", ""},
		{"clear intro", twoIntros, intro("a.md", false), "# A\na.md\nb.md\n# B\n$ c.md\n", ""},
		{"set intro again", "# A\n$  a.md\n", intro("a.md", true), "# A\n$  a.md\n", ""},
		{"set intro on section", "# A\n", intro("A", true), "", "A section cannot be an intro page"},
		{"set intro on guide", "# A\nsub.manifest\n", intro("sub.manifest", true), "", "A guide cannot be an intro page"},
		{"set intro at top", "a.md\n", intro("a.md", true), "", "Only a page inside a section can be its intro"},
		{"clear intro naming a guide", "# A\n$ sub.manifest\n", intro("sub.manifest", false), "# A\nsub.manifest\n", ""},
		{"clear bare dollar", "# A\n$\n", func(o *Outline, _ func(string) int) error { return o.SetIntro(2, false) }, "",
			"This path can only be written as an intro page"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := parse(t, tt.in)
			err := tt.edit(o, func(label string) int {
				switch label {
				case "":
					return 0
				case "?":
					return 999
				}
				return id(t, o, label)
			})
			want := tt.want
			if tt.err != "" {
				want = tt.in
				if err == nil || err.Error() != tt.err {
					t.Errorf("error %v, want %q", err, tt.err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got := o.String(); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
			if got, again := signature(o, false), signature(parse(t, o.String()), false); !slices.Equal(got, again) {
				t.Errorf("reads back differently:\n%q\n%q", got, again)
			}
		})
	}
}

func TestIDsSurviveEdits(t *testing.T) {
	o := parse(t, sample)
	deck, mast := id(t, o, "Deck"), id(t, o, "Mast")
	if err := o.Move(deck, id(t, o, "Timetables"), 0); err != nil {
		t.Fatal(err)
	}
	if o.Parent(deck).Name != "Timetables" || o.Parent(mast).ID != deck {
		t.Error("IDs moved to other nodes")
	}
	added, err := o.AddSection(0, "Crew", End)
	if err != nil || o.Find(added).Name != "Crew" || added <= mast {
		t.Errorf("added %d, %v", added, err)
	}
	ids, err := o.InsertPages(added, 0, "one.md", "two.md")
	if err != nil || len(ids) != 2 || o.Find(ids[1]).Path != "two.md" {
		t.Errorf("inserted %v, %v", ids, err)
	}
}

func TestCanDrop(t *testing.T) {
	o := parse(t, "# A\na.md\n## B\n# C\nc.md\n")
	a, b, c, page := id(t, o, "A"), id(t, o, "B"), id(t, o, "C"), id(t, o, "c.md")
	tests := []struct {
		node, parent, index, at int
		ok                      bool
	}{
		{page, a, End, 1, true}, // stays ahead of B
		{c, a, 0, 1, true},      // a section goes after the pages
		{c, 0, 0, 0, true},
		{a, b, 0, 0, false},
		{a, a, 0, 0, false},
		{a, page, 0, 0, false},
		{999, 0, 0, 0, false},
	}
	before := o.String()
	for _, tt := range tests {
		if at, ok := o.CanDrop(tt.node, tt.parent, tt.index); at != tt.at || ok != tt.ok {
			t.Errorf("CanDrop(%d, %d, %d) = %d, %v", tt.node, tt.parent, tt.index, at, ok)
		}
	}
	if o.String() != before {
		t.Error("CanDrop changed the outline")
	}
}

// signature lists all an outline holds, apart from how its lines are spelled.
func signature(o *Outline, ids bool) []string {
	var out []string
	comments := func(lines []string) {
		for _, l := range lines {
			out = append(out, "comment "+strings.TrimRight(l, "\r\n"))
		}
	}
	o.Walk(func(n, parent *Node) {
		comments(n.leading)
		depth := ""
		for p := parent; p != nil; p = o.Parent(p.ID) {
			depth += ">"
		}
		s := fmt.Sprintf("%s %d %d %q %q %v", depth, n.Kind, n.Level, n.Name, n.Path, n.Intro)
		if ids {
			s += fmt.Sprint(" ", n.ID)
		}
		out = append(out, s)
	})
	comments(o.trailing)
	return out
}

// lines is every node and comment of an outline, by what an edit must not lose.
func lines(o *Outline) map[string]int {
	out := map[string]int{}
	add := func(comments []string) {
		for _, l := range comments {
			out[strings.TrimRight(l, "\r\n")]++
		}
	}
	o.Walk(func(n, _ *Node) {
		add(n.leading)
		out[fmt.Sprintf("node %d %s", n.ID, n.Path)]++
	})
	add(o.trailing)
	return out
}

func TestRandomEdits(t *testing.T) {
	starts := []string{sample, "", "# A\r\n$ a.md\r\n// c\r\n## B\r\n$ b.md\r\n#name\r\n### C\r\n# D", "p.md\n\n# A\n###### Z\n$ z.md"}
	r := rand.New(rand.NewPCG(1, 2))
	for run := range 400 {
		o := parse(t, starts[run%len(starts)])
		for step := range 40 {
			var all []int
			o.Walk(func(n, _ *Node) { all = append(all, n.ID) })
			pick := func() int {
				if len(all) == 0 || r.IntN(6) == 0 {
					return 0
				}
				return all[r.IntN(len(all))]
			}
			target, parent, index := pick(), pick(), r.IntN(6)
			before, text := lines(o), o.String()

			// gone is what the edit may take away.
			gone := map[string]int{}
			note := func(comments []string) {
				for _, l := range comments {
					gone[strings.TrimRight(l, "\r\n")]++
				}
			}
			var drop func(n *Node, deep bool)
			drop = func(n *Node, deep bool) {
				note(n.leading)
				gone[fmt.Sprintf("node %d %s", n.ID, n.Path)]++
				if deep {
					for _, c := range n.Children {
						drop(c, true)
					}
				}
			}
			var added []int
			var err error
			op := r.IntN(10)
			switch op {
			case 0:
				var n int
				if n, err = o.AddSection(parent, "Crew", index); err == nil {
					added = []int{n}
				}
			case 1:
				err = o.RenameSection(target, "Pier")
			case 2:
				added, err = o.InsertPages(parent, index, "nets.md", "tides.manifest")
			case 3:
				err = o.Move(target, parent, index)
			case 4:
				err = o.Indent(target)
			case 5:
				err = o.Outdent(target)
			case 6:
				if n := o.Find(target); n != nil {
					drop(n, true)
				}
				err = o.Remove(target)
			case 7:
				keep := r.IntN(2) == 0
				if n := o.Find(target); n != nil {
					drop(n, !keep)
				}
				err = o.RemoveSection(target, keep)
			case 8:
				err = o.SetIntro(target, r.IntN(2) == 0)
			case 9:
				_, ok := o.CanDrop(target, parent, index)
				if err = o.Move(target, parent, index); ok != (err == nil) {
					t.Fatalf("CanDrop %v, Move %v", ok, err)
				}
			}
			where := fmt.Sprintf("run %d step %d op %d on %q", run, step, op, text)
			if err != nil {
				if o.String() != text {
					t.Fatalf("%s: refused (%v) but changed", where, err)
				}
				continue
			}
			want := before
			for k, v := range gone {
				if want[k] -= v; want[k] == 0 {
					delete(want, k)
				}
			}
			got := lines(o)
			for _, n := range added {
				delete(got, fmt.Sprintf("node %d %s", n, o.Find(n).Path))
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("%s: lines %v, want %v", where, got, want)
			}
			back := parse(t, o.String())
			if a, b := signature(o, false), signature(back, false); !slices.Equal(a, b) {
				t.Fatalf("%s: %q reads back differently:\n%q\n%q", where, o.String(), a, b)
			}
			if back.String() != o.String() {
				t.Fatalf("%s: not stable", where)
			}
		}
	}
}
