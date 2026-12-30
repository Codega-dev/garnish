package guideoutline

import (
	"slices"
	"strconv"
	"strings"
)

// Kind says what a node is.
type Kind int

// The kinds of node.
const (
	Section Kind = iota
	Page
	Guide
)

const (
	guideExt = ".manifest"
	// maxLevel is the most "#" a section line can have.
	maxLevel = 6
)

// Node is one line of a guide that means something. Read its fields, but change
// them only through the methods of Outline.
type Node struct {
	// ID is never 0, and is the same each time the same text is parsed.
	ID   int
	Kind Kind
	// Level is a section's number of "#".
	Level int
	// Name is a section's name.
	Name string
	// Path is a page's or guide's path, without "$".
	Path string
	// Intro marks a section's own page.
	Intro    bool
	Children []*Node

	leading []string // comment and blank lines above, with their line endings
	raw     string   // the line as read; empty once it must be written afresh
}

// Outline is a parsed guide.
type Outline struct {
	Nodes []*Node

	trailing     []string // comment and blank lines after the last node
	eol          string
	finalNewline bool
	lastID       int
}

// Problem is one thing wrong with a guide's text. Line counts from 1.
type Problem struct {
	Line    int
	Message string
}

// Parse reads a guide. When the text cannot be shown as an outline (a section
// with no name, or a sub-section with no section above it) the outline is nil
// and the problems say why, so the caller can show the plain text. Otherwise
// any problems are warnings about lines a reader of the guide will ignore.
func Parse(text string) (*Outline, []Problem) {
	o := &Outline{eol: "\n", finalNewline: strings.HasSuffix(text, "\n")}
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		o.eol = "\r\n"
	}
	var (
		errs, warnings []Problem
		stack          []*Node // the sections we are in
		hasIntro       = map[*Node]bool{}
		pending        []string
	)
	for i, raw := range strings.SplitAfter(text, "\n") {
		if raw == "" {
			continue // after the final newline
		}
		lineNo, line := i+1, strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			pending = append(pending, raw)
			continue
		}
		n := &Node{raw: raw}
		if level, name, ok := sectionLine(line); ok {
			if name == "" {
				errs = append(errs, Problem{lineNo, "Empty section name"})
				pending = nil
				continue
			}
			n.Kind, n.Level, n.Name = Section, level, name
			for len(stack) > 0 && stack[len(stack)-1].Level >= level {
				stack = stack[:len(stack)-1]
			}
			if level > 1 && len(stack) == 0 {
				errs = append(errs, Problem{lineNo, "Section at level " + strconv.Itoa(level) + " has no parent section"})
			}
		} else if path, ok := strings.CutPrefix(line, "$"); ok {
			// An intro is always a page, even when its path ends like a guide's.
			n.Kind, n.Path, n.Intro = Page, strings.TrimSpace(path), true
		} else {
			n.Kind, n.Path = kindOf(line), line
		}
		o.lastID++
		n.ID, n.leading, pending = o.lastID, pending, nil

		var parent *Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		if parent == nil {
			o.Nodes = append(o.Nodes, n)
		} else {
			parent.Children = append(parent.Children, n)
		}
		switch {
		case n.Kind == Section:
			stack = append(stack, n)
		case !n.Intro:
		case parent == nil:
			warnings = append(warnings, Problem{lineNo, "Intro page has no section above it"})
		case hasIntro[parent]:
			warnings = append(warnings, Problem{lineNo, `Section "` + parent.Name + `" already has an index entry`})
		default:
			hasIntro[parent] = true
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	o.trailing = pending
	return o, warnings
}

// sectionLine reads a trimmed line as a section heading. A line such as "#name"
// or one with seven "#" is not a section.
func sectionLine(line string) (level int, name string, ok bool) {
	rest := strings.TrimLeft(line, "#")
	level = len(line) - len(rest)
	if level < 1 || level > maxLevel || rest != "" && rest[0] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(rest), true
}

// kindOf tells a page line from a guide line.
func kindOf(path string) Kind {
	if strings.HasSuffix(path, guideExt) {
		return Guide
	}
	return Page
}

// String writes the guide's text.
func (o *Outline) String() string {
	var lines []string
	var add func([]*Node)
	add = func(nodes []*Node) {
		for _, n := range nodes {
			lines = append(lines, n.leading...)
			if n.raw != "" {
				lines = append(lines, n.raw)
			} else {
				lines = append(lines, n.line()+o.eol)
			}
			add(n.Children)
		}
	}
	add(o.Nodes)
	lines = append(lines, o.trailing...)
	if len(lines) == 0 {
		return ""
	}
	// A line that had no newline may no longer be last, and the other way round.
	for i, l := range lines {
		if (i < len(lines)-1 || o.finalNewline) && !strings.HasSuffix(l, "\n") {
			lines[i] = l + o.eol
		}
	}
	if last := len(lines) - 1; !o.finalNewline {
		if l, cut := strings.CutSuffix(lines[last], "\n"); cut {
			lines[last] = strings.TrimSuffix(l, "\r")
		}
	}
	return strings.Join(lines, "")
}

// line is how a new or changed node is written.
func (n *Node) line() string {
	switch {
	case n.Kind == Section:
		return strings.Repeat("#", n.Level) + " " + n.Name
	case n.Intro:
		return "$ " + n.Path
	}
	return n.Path
}

// Walk calls fn for every node in text order. parent is nil at the top level.
func (o *Outline) Walk(fn func(n, parent *Node)) {
	var walk func([]*Node, *Node)
	walk = func(nodes []*Node, parent *Node) {
		for _, n := range nodes {
			fn(n, parent)
			walk(n.Children, n)
		}
	}
	walk(o.Nodes, nil)
}

// Find returns the node with this ID, or nil.
func (o *Outline) Find(id int) *Node {
	n, _ := o.lookup(id)
	return n
}

// Parent returns the section holding the node, or nil for a top-level or
// unknown node.
func (o *Outline) Parent(id int) *Node {
	_, parent := o.lookup(id)
	return parent
}

func (o *Outline) lookup(id int) (found, in *Node) {
	o.Walk(func(n, parent *Node) {
		if n.ID == id {
			found, in = n, parent
		}
	})
	return found, in
}

// clone copies the tree, so that a refused edit can be thrown away.
func (o *Outline) clone() *Outline {
	var copyAll func([]*Node) []*Node
	copyAll = func(nodes []*Node) []*Node {
		out := make([]*Node, len(nodes))
		for i, n := range nodes {
			c := *n
			c.Children = copyAll(n.Children)
			out[i] = &c
		}
		return out
	}
	c := *o
	c.Nodes = copyAll(o.Nodes)
	c.trailing = slices.Clone(o.trailing)
	return &c
}
