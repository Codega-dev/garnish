package guideoutline

import (
	"errors"
	"math"
	"slices"
	"strings"
)

// End as an index puts a node after the others, as far as its kind allows.
const End = math.MaxInt

// Every edit takes node IDs, with 0 as the parent ID of the top level. A refused
// edit returns a sentence saying why and leaves the outline as it was. After an
// edit, look nodes up again by ID: earlier *Node values are out of date.
//
// An index counts the children of the destination. It is moved as needed to
// keep pages and guides ahead of sub-sections.

var (
	errNoEntry    = errors.New("No such entry")
	errNotSection = errors.New("Not a section")
	errEmptyName  = errors.New("Empty section name")
	errTooDeep    = errors.New("Sections can be no more than six deep")
)

// AddSection adds an empty section and returns its ID.
func (o *Outline) AddSection(parentID int, name string, index int) (int, error) {
	name = clean(name)
	if name == "" {
		return 0, errEmptyName
	}
	var id int
	err := o.edit(func(c *Outline) error {
		list, level, err := c.container(parentID)
		if err != nil {
			return err
		}
		c.lastID++
		id = c.lastID
		place(list, &Node{ID: id, Kind: Section, Level: level + 1, Name: name}, index)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// RenameSection changes a section's name.
func (o *Outline) RenameSection(id int, name string) error {
	name = clean(name)
	return o.edit(func(c *Outline) error {
		n := c.Find(id)
		switch {
		case n == nil:
			return errNoEntry
		case n.Kind != Section:
			return errNotSection
		case name == "":
			return errEmptyName
		case n.Name != name:
			n.Name, n.raw = name, ""
		}
		return nil
	})
}

// InsertPages adds pages, and guides for paths ending in .manifest, and returns
// their IDs. Paths that would be read as something else are left out.
func (o *Outline) InsertPages(parentID, index int, paths ...string) ([]int, error) {
	var ids []int
	err := o.edit(func(c *Outline) error {
		list, _, err := c.container(parentID)
		if err != nil {
			return err
		}
		at := index
		for _, path := range paths {
			path = clean(path)
			// "#name" reads as a page but is nearly always a mistyped section.
			if !isPageLine(path) || strings.HasPrefix(path, "#") {
				continue
			}
			c.lastID++
			n := &Node{ID: c.lastID, Kind: kindOf(path), Path: path}
			at = place(list, n, at) + 1
			ids = append(ids, n.ID)
		}
		if len(ids) == 0 {
			return errors.New("No usable page path")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// Move puts a node, with all it holds, in another place. index counts the
// destination's children without the moved node.
func (o *Outline) Move(id, parentID, index int) error {
	return o.edit(func(c *Outline) error {
		n, from := c.lookup(id)
		if n == nil {
			return errNoEntry
		}
		if parentID == id || within(n, parentID) {
			return errors.New("A section cannot be moved into itself")
		}
		c.detach(n, from)
		list, level, err := c.container(parentID)
		if err != nil {
			return err
		}
		c.adopt(list, level, parentID, from, n, index)
		return nil
	})
}

// CanDrop reports whether Move would accept these arguments, and the index the
// node would end up at.
func (o *Outline) CanDrop(id, parentID, index int) (at int, ok bool) {
	c := o.clone()
	if c.Move(id, parentID, index) != nil {
		return 0, false
	}
	list, _, _ := c.container(parentID)
	return slices.IndexFunc(*list, func(n *Node) bool { return n.ID == id }), true
}

// Indent makes a node the last child of the section just above it at the same
// depth.
func (o *Outline) Indent(id int) error {
	return o.edit(func(c *Outline) error {
		n, from := c.lookup(id)
		if n == nil {
			return errNoEntry
		}
		siblings := *c.childrenOf(from)
		i := slices.Index(siblings, n)
		if i == 0 || siblings[i-1].Kind != Section {
			return errors.New("There is no section just above to indent into")
		}
		into := siblings[i-1]
		c.detach(n, from)
		c.adopt(&into.Children, into.Level, into.ID, from, n, End)
		return nil
	})
}

// Outdent moves a node out of its section, to just after it. A page or guide
// cannot follow a sub-section, so it lands after the leading pages instead.
func (o *Outline) Outdent(id int) error {
	return o.edit(func(c *Outline) error {
		n, from := c.lookup(id)
		if n == nil {
			return errNoEntry
		}
		if from == nil {
			return errors.New("Already at the top level")
		}
		up := c.Parent(from.ID)
		list, level, parentID := &c.Nodes, 0, 0
		if up != nil {
			list, level, parentID = &up.Children, up.Level, up.ID
		}
		c.detach(n, from)
		c.adopt(list, level, parentID, from, n, slices.Index(*list, from)+1)
		return nil
	})
}

// Remove takes out a node with everything inside it and the comments above it.
func (o *Outline) Remove(id int) error {
	return o.edit(func(c *Outline) error {
		n, from := c.lookup(id)
		if n == nil {
			return errNoEntry
		}
		c.detach(n, from)
		return nil
	})
}

// RemoveSection removes a section and the comments above it. With keepChildren
// its contents take its place in the section above.
func (o *Outline) RemoveSection(id int, keepChildren bool) error {
	return o.edit(func(c *Outline) error {
		n, from := c.lookup(id)
		switch {
		case n == nil:
			return errNoEntry
		case n.Kind != Section:
			return errNotSection
		}
		list := c.childrenOf(from)
		at := slices.Index(*list, n)
		c.detach(n, from)
		if !keepChildren {
			return nil
		}
		level, parentID := 0, 0
		if from != nil {
			level, parentID = from.Level, from.ID
		}
		for _, child := range n.Children {
			at = c.adopt(list, level, parentID, n, child, at) + 1
		}
		return nil
	})
}

// SetIntro makes a page its section's intro, or stops it being one. Making one
// clears any other in the same section.
func (o *Outline) SetIntro(id int, intro bool) error {
	return o.edit(func(c *Outline) error {
		n, parent := c.lookup(id)
		switch {
		case n == nil:
			return errNoEntry
		case n.Kind == Section:
			return errors.New("A section cannot be an intro page")
		case n.Intro == intro:
			return nil
		case !intro:
			if !isPageLine(n.Path) {
				return errors.New("This path can only be written as an intro page")
			}
			n.clearIntro()
			return nil
		case parent == nil:
			return errors.New("Only a page inside a section can be its intro")
		case n.Kind == Guide:
			return errors.New("A guide cannot be an intro page")
		}
		for _, sib := range parent.Children {
			if sib.Intro && isPageLine(sib.Path) {
				sib.clearIntro()
			}
		}
		n.Intro, n.raw = true, ""
		return nil
	})
}

// clearIntro turns an intro line back into a plain one, which may name a guide.
func (n *Node) clearIntro() {
	n.Intro, n.Kind, n.raw = false, kindOf(n.Path), ""
}

// isPageLine reports whether path, alone on a line, is read as a page or guide.
func isPageLine(path string) bool {
	_, _, section := sectionLine(path)
	return path != "" && !section && !strings.HasPrefix(path, "//") && !strings.HasPrefix(path, "$")
}

// clean keeps typed text on one line.
func clean(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s))
}

// edit runs fn on a copy and keeps the copy only if the result can be written.
func (o *Outline) edit(fn func(*Outline) error) error {
	c := o.clone()
	if err := fn(c); err != nil {
		return err
	}
	fixLevels(c.Nodes, 0)
	tooDeep := false
	c.Walk(func(n, _ *Node) { tooDeep = tooDeep || n.Level > maxLevel })
	if tooDeep {
		return errTooDeep
	}
	*o = *c
	return nil
}

func (o *Outline) childrenOf(parent *Node) *[]*Node {
	if parent == nil {
		return &o.Nodes
	}
	return &parent.Children
}

// container is the child list and level of the section parentID, or of the top
// level for 0.
func (o *Outline) container(parentID int) (*[]*Node, int, error) {
	if parentID == 0 {
		return &o.Nodes, 0, nil
	}
	n := o.Find(parentID)
	switch {
	case n == nil:
		return nil, 0, errNoEntry
	case n.Kind != Section:
		return nil, 0, errNotSection
	}
	return &n.Children, n.Level, nil
}

func (o *Outline) detach(n, parent *Node) {
	list := o.childrenOf(parent)
	i := slices.Index(*list, n)
	*list = slices.Delete(*list, i, i+1)
}

// adopt places a node that was detached from the section from, and returns its
// index.
func (o *Outline) adopt(list *[]*Node, level, parentID int, from, n *Node, index int) int {
	fromID := 0
	if from != nil {
		fromID = from.ID
	}
	// A reader drops a "$" line outside a section, or after another one, so an
	// intro that would become either turns into a plain page.
	taken := slices.ContainsFunc(*list, func(s *Node) bool { return s.Intro })
	if n.Intro && parentID != fromID && (parentID == 0 || taken) && isPageLine(n.Path) {
		n.clearIntro()
	}
	if n.Kind == Section {
		setLevels(n, level+1)
	}
	return place(list, n, index)
}

// place inserts n at index, keeping pages and guides ahead of sections, and
// returns where it went.
func place(list *[]*Node, n *Node, index int) int {
	pages := slices.IndexFunc(*list, func(s *Node) bool { return s.Kind == Section })
	if pages < 0 {
		pages = len(*list)
	}
	index = max(0, min(index, len(*list)))
	if n.Kind == Section {
		index = max(index, pages)
	} else {
		index = min(index, pages)
	}
	*list = slices.Insert(*list, index, n)
	return index
}

func within(n *Node, id int) bool {
	return slices.ContainsFunc(n.Children, func(c *Node) bool { return c.ID == id || within(c, id) })
}

func setLevels(n *Node, level int) {
	if n.Level != level {
		n.Level, n.raw = level, ""
	}
	for _, c := range n.Children {
		if c.Kind == Section {
			setLevels(c, level+1)
		}
	}
}

// fixLevels renumbers sibling sections that would otherwise be read back as a
// different tree: one not deeper than its parent, or deeper than the sibling
// before it.
func fixLevels(nodes []*Node, parentLevel int) {
	prev, bad := math.MaxInt, false
	for _, n := range nodes {
		if n.Kind == Section {
			bad = bad || n.Level <= parentLevel || n.Level > prev
			prev = n.Level
		}
	}
	for _, n := range nodes {
		if n.Kind == Section {
			if bad {
				setLevels(n, parentLevel+1)
			}
			fixLevels(n.Children, n.Level)
		}
	}
}
