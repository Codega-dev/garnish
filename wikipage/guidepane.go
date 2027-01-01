package wikipage

import (
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/guideoutline"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

const (
	guideTopic = "wiki-guide"
	// guideTextKey is where it is kept that a person edits guides as text.
	guideTextKey = "guide-as-text"
	// guideCheckWait is how long an edit rests before the server is asked about it.
	guideCheckWait = 400 * time.Millisecond
)

// GuidePane edits a guide file as an outline of its sections and pages, or as its text.
// Its shape is declared in guide_pane.glimmer.go.
//
// **invariant:** the text in the editor is the guide. The outline is read from it, and an
// edit of the outline is an edit of the text, as one step to undo; so saving, co-editing
// and what is unsaved work as they do for a page.
//
// **invariant:** a text that is no outline shows as text, whatever the person prefers.
type GuidePane struct {
	*core.BaseWidget
	page *Page
	path string
	ed   *editors.Editor
	tree *inputs.Tree
	menu *inputs.Menu

	outline *guideoutline.Outline // nil while the text is none
	broken  []guideoutline.Problem
	text    string // what outline was read from, or wrote
	writing bool   // the outline is writing its text

	ids    map[*inputs.TreeNode]int // the rows' nodes in outline
	closed map[int]bool             // sections that are folded
	asText bool                     // the person's choice

	// known is what the server said last of each path in the guide, and problems what it
	// said of its lines, for the text checked.
	known    map[string]wikifs.GuideLine
	problems []wikifs.GuideProblem
	checked  string
	asked    int // counts the checks; a late answer is dropped
	shown    int // the row that showProblem went to last

	editable, narrow, drawn bool
	phone                   bool
	late                    bool                // the rows wait for a name to be typed
	columns                 []inputs.TreeColumn // as declared
}

// openGuide is the docpage.Opener of guide files.
func (p *Page) openGuide(docs *docpage.Page, id, file, src string) (core.Widget, *editors.Editor) {
	g := &GuidePane{BaseWidget: core.NewBaseWidget(id), page: p, path: file, ids: map[*inputs.TreeNode]int{}, closed: map[int]bool{}, known: map[string]wikifs.GuideLine{}}
	g.SetSelf(g)
	g.Build()
	g.ed = core.FindByID(g, id+"-doc").(*editors.Editor)
	g.tree = core.FindByID(g, id+"-tree").(*inputs.Tree)
	g.menu = inputs.NewMenu(id+"-menu", nil)
	g.columns = slices.Clone(g.tree.Columns())
	g.columns[0].Editor.Required, g.columns[0].Editor.Message = true, "A section needs a name"
	g.columns[1].TextParts = []inputs.TextPart{{Field: "folder", Style: inputs.TextPartMuted}}
	g.tree.SetColumns(g.columns)
	g.asText = p.remembered().Get(guideTextKey) != ""
	g.ed.SetFlavor(editors.PlainTextFlavor{})
	g.text = src // so that the editor taking it is no change
	g.ed.Reload(src)
	g.ed.AddValidator(p.checker(file, editors.PlainTextFlavor{}))
	docs.Adopt(file, g.ed, nil)
	g.tree.AcceptedRowTypes = []string{files.DragPayloadType}
	g.read(src)
	g.check(0)
	return g, g.ed
}

func (g *GuidePane) button(name string) *inputs.Button {
	return core.FindByID(g, g.ID()+"-"+name).(*inputs.Button)
}

// Update implements core.Widget.
func (g *GuidePane) Update() {
	if on := g.ed.Editable(); on != g.editable || !g.drawn {
		g.editable, g.drawn = on, true
		access := core.AccessRead
		if on {
			access = core.AccessWrite
		}
		g.tree.SetAccess(access)
		g.sync()
	}
	if g.late && g.naming() == nil {
		g.late = false
		g.rebuild(0)
	}
	if dirty := g.ed.IsDirty(); dirty != g.button("save").Enabled {
		g.button("save").SetEnabled(dirty)
	}
}

// Layout implements core.Widget. A narrow pane has what can be done with a row in a menu.
// On a phone that menu has the rest of the bar too, and there is no room for the folders.
func (g *GuidePane) Layout(r render.Rect) {
	under := func(px int) bool { return float64(r.W) < float64(px)*render.UIScale() }
	if narrow, phone := under(core.BreakpointMd), under(core.BreakpointSm); r.W > 0 && (narrow != g.narrow || phone != g.phone) {
		g.narrow, g.phone = narrow, phone
		g.setColumns()
		g.sync()
	}
	g.BaseWidget.Layout(r)
}

// read takes text as the guide's.
func (g *GuidePane) read(text string) {
	was := g.outline
	g.text = text
	g.outline, g.broken = guideoutline.Parse(text)
	if g.outline != nil {
		g.broken = nil
		g.keepFolded(was)
	}
	g.rebuild(0)
}

// keepFolded folds the sections of a new outline that were folded in the one before: it
// numbers its nodes afresh.
func (g *GuidePane) keepFolded(was *guideoutline.Outline) {
	if was == nil || len(g.closed) == 0 {
		return
	}
	folded := map[string]bool{}
	for id := range g.closed {
		folded[sectionPath(was, id)] = true
	}
	g.closed = map[int]bool{}
	g.outline.Walk(func(n, _ *guideoutline.Node) {
		if n.Kind == guideoutline.Section && folded[sectionPath(g.outline, n.ID)] {
			g.closed[n.ID] = true
		}
	})
}

func sectionPath(o *guideoutline.Outline, id int) string {
	var names []string
	for n := o.Find(id); n != nil; n = o.Parent(n.ID) {
		names = append(names, n.Name)
	}
	return strings.Join(names, "\x00")
}

func (g *GuidePane) textChanged() {
	if g.writing {
		return
	}
	if text := g.ed.Source(); text != g.text {
		g.read(text)
		g.check(guideCheckWait)
	}
}

// edit changes the outline and writes it to the text. A refusal is said, and the rows go
// back to what the outline is.
func (g *GuidePane) edit(fn func(*guideoutline.Outline) error) bool {
	if g.outline == nil || !g.ed.Editable() {
		return false
	}
	if err := fn(g.outline); err != nil {
		g.page.opts.Notify.Warning(guideTopic, err.Error()+".")
		g.rebuild(0)
		return false
	}
	g.page.opts.Notify.Clear(guideTopic)
	text := g.outline.String()
	if text != g.text {
		g.writing = true
		_, err := g.ed.ApplyIncoming(g.ed.Source(), text, "")
		g.writing = false
		if g.text = text; err != nil || g.ed.Source() != text {
			g.page.opts.Notify.Error(guideTopic, "The guide could not be changed here. Change it as text.")
			g.read(g.ed.Source())
			return false
		}
		g.check(guideCheckWait)
	}
	g.rebuild(0)
	return true
}

// rebuild makes the rows from the outline and selects the one of the node id, or of the
// node that was selected.
func (g *GuidePane) rebuild(id int) {
	if id == 0 {
		id = g.selected()
	}
	g.ids = map[*inputs.TreeNode]int{}
	root := &inputs.TreeNode{Expanded: true}
	var sel *inputs.TreeNode
	if g.outline != nil {
		root.Children = g.rows(g.outline.Nodes, func(n *guideoutline.Node, row *inputs.TreeNode) {
			if n.ID == id {
				sel = row
			}
		})
	}
	x, y := g.tree.ScrollOffset()
	g.setColumns()
	g.tree.SetRoot(root)
	g.tree.SetScrollOffset(x, y)
	if sel != nil {
		g.tree.Select(sel)
	}
	g.sync()
}

func (g *GuidePane) rows(nodes []*guideoutline.Node, each func(*guideoutline.Node, *inputs.TreeNode)) []*inputs.TreeNode {
	var out []*inputs.TreeNode
	own := false
	for _, n := range nodes {
		row := &inputs.TreeNode{Expanded: !g.closed[n.ID], Record: map[string]any{}}
		name, folder, state := n.Name, "", ""
		switch n.Kind {
		case guideoutline.Section:
			row.Icon = "folder"
			row.Children = g.rows(n.Children, each)
		default:
			at := g.known[n.Path]
			name, folder = at.Title, strings.TrimPrefix(path.Dir("/"+n.Path), "/")
			if name == "" {
				name = n.Path // the server has not said yet, or does not know it
			}
			row.Icon = "article"
			if n.Kind == guideoutline.Guide {
				row.Icon, state = "menu_book", stateGuide
			}
			if n.Intro {
				row.Icon = "star"
			}
			switch {
			case at.Path != "" && at.File == "":
				name, state = n.Path, stateGone
			case n.Intro && own:
				state = stateExtra
			case len(at.Missing) > 0:
				state = missingIn(at.Missing)
			}
			own = own || n.Intro
			row.FieldAccess = map[string]core.Access{"name": core.AccessRead}
		}
		row.Label = name
		row.Record["name"], row.Record["folder"], row.Record["state"] = name, folder, state
		g.ids[row] = n.ID
		each(n, row)
		out = append(out, row)
	}
	return out
}

// The states of a row. A page that some languages lack is missingIn those.
const (
	stateGone  = "Not found"
	stateExtra = "Extra section page"
	stateGuide = "Guide"
)

func missingIn(langs []string) string { return "Missing in " + strings.Join(langs, ", ") }

// setColumns fits the columns to the width, and colours the states that name languages.
func (g *GuidePane) setColumns() {
	cols := slices.Clone(g.columns)
	state := &cols[len(cols)-1]
	state.ValueIcons = slices.Clone(state.ValueIcons)
	said := map[string]bool{}
	for _, l := range g.known {
		if len(l.Missing) > 0 {
			said[missingIn(l.Missing)] = true
		}
	}
	for _, s := range slices.Sorted(maps.Keys(said)) {
		state.ValueIcons = append(state.ValueIcons, inputs.ValueIcon{Value: s, Tone: inputs.ToneWarning})
	}
	if g.phone {
		cols = slices.Delete(cols, 1, 2)
		cols[1].Width = cols[1].Width * 3 / 4
	}
	same := slices.EqualFunc(cols, g.tree.Columns(), func(a, b inputs.TreeColumn) bool {
		return a.Field == b.Field && a.Width == b.Width && slices.Equal(a.ValueIcons, b.ValueIcons)
	})
	if !same {
		g.tree.SetColumns(cols)
	}
}

// selected is the node of the selected row, 0 for none.
func (g *GuidePane) selected() int { return g.ids[g.tree.SelectedNode()] }

func (g *GuidePane) node() *guideoutline.Node {
	if id := g.selected(); id != 0 && g.outline != nil {
		return g.outline.Find(id)
	}
	return nil
}

// renamed takes a section's name typed in its row.
func (g *GuidePane) renamed(ev inputs.DesignerCellEditedEvent) {
	if id := g.ids[ev.Node]; id != 0 && ev.Col == 0 {
		g.edit(func(o *guideoutline.Outline) error { return o.RenameSection(id, ev.Text) })
	}
}

func (g *GuidePane) rightClicked(ev inputs.DesignerRowMenuEvent) {
	if rows := g.tree.VisibleNodes(); ev.Index < len(rows) {
		g.tree.Select(rows[ev.Index])
		g.menu.SetItems(g.rowItems())
		g.menu.Show(ev.Pos)
	}
}

// folded remembers which sections are folded.
func (g *GuidePane) folded() {
	for row, id := range g.ids {
		if len(row.Children) == 0 {
			continue
		}
		if delete(g.closed, id); !row.Expanded {
			g.closed[id] = true
		}
	}
}

func (g *GuidePane) up()   { g.shift(-1) }
func (g *GuidePane) down() { g.shift(1) }

// sync shows what the pane is at: outline or text, what can be done, the problems.
func (g *GuidePane) sync() {
	if g.tree == nil || g.button("up") == nil {
		return
	}
	text := g.asText || g.outline == nil
	g.tree.SetVisible(!text)
	g.ed.SetVisible(text)
	n, on := g.node(), g.editable && !text
	show := func(name string, visible, enabled bool) {
		b := g.button(name)
		b.SetVisible(visible)
		b.SetEnabled(enabled)
	}
	show("section", on, true)
	show("pages", on, true)
	can := func(by int) bool { _, _, ok := g.shiftTo(n, by); return ok }
	show("up", on && !g.narrow, can(-1))
	show("down", on && !g.narrow, can(1))
	show("indent", on && !g.narrow, g.canIndent(n))
	show("outdent", on && !g.narrow, n != nil && g.outline.Parent(n.ID) != nil)
	isPage := n != nil && n.Kind == guideoutline.Page && g.outline.Parent(n.ID) != nil
	show("intro", on && !g.narrow, isPage)
	g.button("intro").SetTooltip(introText(isPage && n.Intro))
	show("remove", on && !g.narrow, n != nil)
	show("more", !text && g.narrow || g.phone, n != nil || g.phone)
	show("undo", g.editable && !g.phone, true)
	show("redo", g.editable && !g.phone, true)
	g.button("settings").SetVisible(!g.phone)
	g.button("save").SetVisible(g.editable)
	mode := g.button("mode")
	mode.SetText(g.modeWords())
	mode.SetVisible(!g.phone)
	mode.SetEnabled(g.outline != nil)
	g.showProblems()
	g.Repaint()
}

// modeWords say what turns the outline into text, or back.
func (g *GuidePane) modeWords() string {
	do, as := "Edit", "text"
	if !g.editable {
		do = "Show"
	}
	if g.asText || g.outline == nil {
		as = "outline"
	}
	return do + " as " + as
}

// introText says what the star does: it turns a page into its section's own, or back.
func introText(is bool) string {
	if is {
		return "Make it a page like the others"
	}
	return "Make it the page of its section"
}

func (g *GuidePane) canIndent(n *guideoutline.Node) bool {
	if n == nil {
		return false
	}
	i, list := g.place(n)
	return i > 0 && list[i-1].Kind == guideoutline.Section
}

// place is where n is among its siblings.
func (g *GuidePane) place(n *guideoutline.Node) (int, []*guideoutline.Node) {
	list := g.outline.Nodes
	if in := g.outline.Parent(n.ID); in != nil {
		list = in.Children
	}
	return slices.IndexFunc(list, func(s *guideoutline.Node) bool { return s.ID == n.ID }), list
}

func parentID(o *guideoutline.Outline, id int) int {
	if in := o.Parent(id); in != nil {
		return in.ID
	}
	return 0
}

// shiftTo is where n goes by rows up or down among its siblings; false when it is at the
// end, or at that of the pages, which come before the sections.
func (g *GuidePane) shiftTo(n *guideoutline.Node, by int) (parent, index int, ok bool) {
	if n == nil {
		return 0, 0, false
	}
	i, _ := g.place(n)
	parent = parentID(g.outline, n.ID)
	if i+by < 0 {
		return 0, 0, false
	}
	at, ok := g.outline.CanDrop(n.ID, parent, i+by)
	return parent, i + by, ok && at != i
}

func (g *GuidePane) shift(by int) {
	n := g.node()
	if parent, index, ok := g.shiftTo(n, by); ok {
		g.edit(func(o *guideoutline.Outline) error { return o.Move(n.ID, parent, index) })
	}
}

func (g *GuidePane) indent() {
	if n := g.node(); n != nil {
		g.edit(func(o *guideoutline.Outline) error { return o.Indent(n.ID) })
	}
}

func (g *GuidePane) outdent() {
	if n := g.node(); n != nil {
		g.edit(func(o *guideoutline.Outline) error { return o.Outdent(n.ID) })
	}
}

func (g *GuidePane) toggleIntro() {
	if n := g.node(); n != nil {
		g.edit(func(o *guideoutline.Outline) error { return o.SetIntro(n.ID, !n.Intro) })
	}
}

// remove takes the row out of the guide. The page itself stays in the wiki. For a section
// with something in it, the person says what becomes of that.
func (g *GuidePane) remove() {
	n := g.node()
	if n == nil {
		return
	}
	if n.Kind != guideoutline.Section || len(n.Children) == 0 {
		g.edit(func(o *guideoutline.Outline) error { return o.Remove(n.ID) })
		return
	}
	asked := g.outline
	drop := func(keep bool) func() {
		return func() {
			if g.still(asked) {
				g.edit(func(o *guideoutline.Outline) error { return o.RemoveSection(n.ID, keep) })
			}
		}
	}
	g.page.askFirst(question{title: "Take out the section “" + n.Name + "”?",
		body: "It has pages in it. They stay in the wiki either way. Keep them in the guide, one level up, or take them out too?",
		ok:   "Keep them", draft: g.page.ref, onOK: drop(true), other: "Take out all", onOther: drop(false)})
}

// still reports whether the outline is the one the person was asked about, and says so when
// it is not. Another text, as from somebody who edits it too, numbers the nodes afresh.
func (g *GuidePane) still(asked *guideoutline.Outline) bool {
	if g.outline == asked {
		return true
	}
	g.page.opts.Notify.Warning(guideTopic, "The guide was changed in the meantime, so nothing was done. Try again.")
	return false
}

// addSection adds a section at the end of the guide, its name ready to be typed over. The
// menu of a section adds one in it.
func (g *GuidePane) addSection() { g.newSection(0, guideoutline.End) }

func (g *GuidePane) newSection(in, at int) {
	var id int
	if !g.edit(func(o *guideoutline.Outline) (err error) { id, err = o.AddSection(in, "New section", at); return err }) {
		return
	}
	delete(g.closed, in)
	g.rebuild(id)
	g.rename()
}

// rename opens the name of the selected section to typing.
func (g *GuidePane) rename() {
	if i := slices.Index(g.tree.VisibleNodes(), g.tree.SelectedNode()); i >= 0 {
		g.page.focus(g.tree)
		g.tree.SetCellCursor(i, 0)
		g.tree.BeginCellEdit()
	}
}

// naming is the cell a section's name is being typed in, nil for none.
func (g *GuidePane) naming() *inputs.Label {
	cell, ok := dispatch.Focused().(*inputs.Label)
	if !ok || !cell.IsEditing() {
		return nil
	}
	for w := core.Widget(cell); w != nil; w = w.Parent() {
		if w == core.Widget(g.tree) {
			return cell
		}
	}
	return nil
}

// insertAt is where something new goes: at the end of the selected section, after the
// selected page, or at the end of the guide.
func (g *GuidePane) insertAt() (parent, index int) {
	n := g.node()
	switch {
	case n == nil:
		return 0, guideoutline.End
	case n.Kind == guideoutline.Section:
		return n.ID, guideoutline.End
	}
	i, _ := g.place(n)
	return parentID(g.outline, n.ID), i + 1
}

// insert adds pages of the wiki, by their files, and what is known of them.
func (g *GuidePane) insert(parent, index int, pages []string) {
	var paths []string
	for _, file := range pages {
		if file == g.path {
			continue // a guide is not in itself
		}
		at := g.page.pathInGuide(g.path, file)
		if _, ok := g.known[at]; !ok {
			g.known[at] = wikifs.GuideLine{Path: at, Title: g.page.PageTitle(file), File: file}
		}
		paths = append(paths, at)
	}
	if len(paths) == 0 {
		return
	}
	var ids []int
	if g.edit(func(o *guideoutline.Outline) (err error) {
		ids, err = o.InsertPages(parent, index, paths...)
		return err
	}) {
		delete(g.closed, parent)
		g.rebuild(ids[0])
	}
}

// moved follows a row that was dragged, or moved with Alt and an arrow.
func (g *GuidePane) moved(ev inputs.DesignerRowMovedEvent) {
	id := g.ids[ev.Node]
	if id == 0 {
		return
	}
	parent, index := g.ids[ev.NewParent], ev.Index
	if on := g.outline.Find(parent); on != nil && on.Kind != guideoutline.Section {
		parent, index = g.after(on, id) // a page has nothing in it: the row goes behind it
	}
	g.edit(func(o *guideoutline.Outline) error { return o.Move(id, parent, index) })
}

// after is the place behind n, counted without the node moving.
func (g *GuidePane) after(n *guideoutline.Node, moving int) (parent, index int) {
	i, list := g.place(n)
	if slices.IndexFunc(list[:i], func(s *guideoutline.Node) bool { return s.ID == moving }) >= 0 {
		i--
	}
	return parentID(g.outline, n.ID), i + 1
}

// dropped takes pages and folders dragged here from the list of pages.
func (g *GuidePane) dropped(ev *inputs.RowDropEvent) {
	rows, _ := ev.Payload.([]files.FileEntry)
	pages := g.page.filesOf(rows)
	if len(pages) == 0 || g.outline == nil || !g.ed.Editable() {
		return
	}
	ev.Accepted = true
	parent, index := 0, guideoutline.End
	if n := g.outline.Find(g.ids[ev.Target]); n != nil {
		i, _ := g.place(n)
		switch {
		case ev.Zone == inputs.RowDropInto && n.Kind == guideoutline.Section:
			parent = n.ID
		case ev.Zone == inputs.RowDropBefore:
			parent, index = parentID(g.outline, n.ID), i
		case n.Kind == guideoutline.Section && ev.Target.Expanded && len(n.Children) > 0:
			parent, index = n.ID, 0 // the line under an open section is the first in it
		default:
			parent, index = parentID(g.outline, n.ID), i+1
		}
	}
	g.insert(parent, index, pages)
}

func (g *GuidePane) addPages() {
	if g.outline != nil {
		g.page.askForPages(g)
	}
}

// open opens the page or guide of a row in its own tab.
func (g *GuidePane) open(row *inputs.TreeNode) {
	if g.outline == nil {
		return
	}
	if n := g.outline.Find(g.ids[row]); n != nil && n.Kind != guideoutline.Section {
		if file := g.known[n.Path].File; file != "" {
			g.page.openPath(file, "")
		}
	}
}

func (g *GuidePane) rowMenu() {
	var items []menus.MenuItem
	if g.tree.IsVisible() {
		items = g.rowItems()
	}
	if g.phone {
		if len(items) > 0 {
			items = append(items, menus.MenuItem{})
		}
		if g.editable {
			items = append(items, menus.MenuItem{Label: "Undo", IconName: "undo", OnClick: g.undo}, menus.MenuItem{Label: "Redo", IconName: "redo", OnClick: g.redo})
		}
		items = append(items, menus.MenuItem{Label: g.modeWords(), Disabled: g.outline == nil, OnClick: g.toggleText},
			menus.MenuItem{Label: "Guide settings", IconName: "settings", OnClick: g.settings})
	}
	g.menu.SetItems(items)
	g.menu.ShowAnchored(g.button("more"))
}

// rowItems are what can be done with the selected row.
func (g *GuidePane) rowItems() []menus.MenuItem {
	n := g.node()
	if n == nil {
		return nil
	}
	var items []menus.MenuItem
	section := n.Kind == guideoutline.Section
	if !section && g.known[n.Path].File != "" {
		items = append(items, menus.MenuItem{Label: "Open", OnClick: func() { g.open(g.tree.SelectedNode()) }})
	}
	if !g.editable {
		return items
	}
	if section {
		items = append(items, menus.MenuItem{Label: "Rename", IconName: "edit", OnClick: g.rename},
			menus.MenuItem{Label: "Add a section in it", IconName: "add", OnClick: func() { g.newSection(n.ID, guideoutline.End) }},
			menus.MenuItem{Label: "Add pages to it…", IconName: "note_add", OnClick: g.addPages})
	} else if n.Kind == guideoutline.Page && g.outline.Parent(n.ID) != nil {
		items = append(items, menus.MenuItem{Label: introText(n.Intro), IconName: "star", OnClick: g.toggleIntro})
	}
	step := func(label, icon string, on bool, run func()) {
		items = append(items, menus.MenuItem{Label: label, IconName: icon, Disabled: !on, OnClick: run})
	}
	_, _, up := g.shiftTo(n, -1)
	_, _, down := g.shiftTo(n, 1)
	step("Move up", "arrow_upward", up, func() { g.shift(-1) })
	step("Move down", "arrow_downward", down, func() { g.shift(1) })
	step("Move into the section above", "arrow_forward", g.canIndent(n), g.indent)
	step("Move out of its section", "arrow_back", g.outline.Parent(n.ID) != nil, g.outdent)
	if to := g.sectionsFor(n); len(to) > 0 {
		items = append(items, menus.MenuItem{Label: "Move to section", Items: to})
	}
	return append(items, menus.MenuItem{Label: "Take out of the guide", IconName: theme.IconDelete, OnClick: g.remove})
}

// sectionsFor are the sections n can move to, as a menu.
func (g *GuidePane) sectionsFor(n *guideoutline.Node) []menus.MenuItem {
	var out []menus.MenuItem
	in, asked := parentID(g.outline, n.ID), g.outline
	asked.Walk(func(s, _ *guideoutline.Node) {
		if s.Kind != guideoutline.Section || s.ID == in {
			return
		}
		if _, ok := g.outline.CanDrop(n.ID, s.ID, guideoutline.End); !ok {
			return
		}
		out = append(out, menus.MenuItem{Label: strings.Repeat("   ", s.Level-1) + s.Name, OnClick: func() {
			if g.still(asked) {
				g.edit(func(o *guideoutline.Outline) error { return o.Move(n.ID, s.ID, guideoutline.End) })
			}
		}})
	})
	return out
}

func (g *GuidePane) undo()     { g.ed.Undo() }
func (g *GuidePane) redo()     { g.ed.Redo() }
func (g *GuidePane) save()     { g.page.docs.SavePath(g.path) }
func (g *GuidePane) settings() { g.page.guideSettings(g.path) }

// toggleText goes from the outline to the text or back, and remembers it for every guide.
func (g *GuidePane) toggleText() {
	if g.outline == nil {
		return
	}
	g.asText = !g.asText
	value := ""
	if g.asText {
		value = "yes"
	}
	if err := g.page.remembered().Set(guideTextKey, value); err != nil {
		g.page.opts.Notify.Warning(guideTopic, "This is not remembered for the next time: "+err.Error()+".")
	}
	g.sync()
}

// check asks the server what the lines of the text lead to, once the text has rested for
// wait.
func (g *GuidePane) check(wait time.Duration) {
	g.asked++
	n, view := g.asked, g.page.view
	ask := func() {
		if n != g.asked || g.page.view != view {
			return
		}
		text := g.text
		view.CheckGuide(g.path, text, func(c wikifs.GuideCheck, err error) {
			if n != g.asked || g.page.view != view {
				return
			}
			if err != nil {
				if !errors.Is(err, wikifs.ErrServerSwitched) {
					g.page.opts.Notify.Warning(guideTopic, "The pages of this guide could not be looked up: "+plain(err)+".")
				}
				return
			}
			g.known, g.problems, g.checked = map[string]wikifs.GuideLine{}, c.Problems, text
			for _, l := range c.Lines {
				g.known[l.Path] = l
			}
			g.page.nameGuide(g.path, c.Title)
			if g.naming() != nil {
				g.late = true // new rows would end the typing of a name
				return
			}
			g.rebuild(0)
		})
	}
	if wait == 0 {
		ask()
		return
	}
	g.page.after(wait, ask)
}

// guideTrouble is a line of the guide to look at.
type guideTrouble struct {
	line    int
	message string
	minor   bool // a page that a language lacks
}

// troubles are the lines to look at, in their order.
func (g *GuidePane) troubles() []guideTrouble {
	var out []guideTrouble
	if g.outline == nil {
		for _, b := range g.broken {
			out = append(out, guideTrouble{line: b.Line, message: b.Message})
		}
		return out
	}
	if g.checked != g.text {
		return nil
	}
	for _, p := range g.problems {
		out = append(out, guideTrouble{line: p.Line, message: p.Message})
	}
	for line, n := range g.byLine() {
		if l := g.known[n.Path]; n.Path != "" && len(l.Missing) > 0 {
			out = append(out, guideTrouble{line: line, message: g.nameOf(n) + " is not in every language: " + strings.ToLower(missingIn(l.Missing)) + ".", minor: true})
		}
	}
	slices.SortStableFunc(out, func(a, b guideTrouble) int { return a.line - b.line })
	return out
}

func (g *GuidePane) nameOf(n *guideoutline.Node) string {
	if t := g.known[n.Path].Title; t != "" {
		return "“" + t + "”"
	}
	return n.Path
}

// byLine are the nodes of the outline by their lines in the text, from 1. Each line that
// is neither empty nor a comment is one node, in their order.
func (g *GuidePane) byLine() map[int]*guideoutline.Node {
	var nodes []*guideoutline.Node
	g.outline.Walk(func(n, _ *guideoutline.Node) { nodes = append(nodes, n) })
	out := map[int]*guideoutline.Node{}
	for i, line := range strings.Split(g.text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "//") && len(nodes) > 0 {
			out[i+1], nodes = nodes[0], nodes[1:]
		}
	}
	return out
}

func (g *GuidePane) showProblems() {
	list := g.troubles()
	if g.outline != nil && g.checked != g.text {
		return // the count stands until the answer is in
	}
	core.FindByID(g, g.ID()+"-problems").Base().SetVisible(len(list) > 0)
	if len(list) == 0 {
		return
	}
	severity := inputs.NoticeWarning
	if slices.ContainsFunc(list, func(t guideTrouble) bool { return !t.minor }) {
		severity = inputs.NoticeError
	}
	text := count(len(list), "problem") + " in this guide"
	switch {
	case g.outline == nil:
		text = "This text cannot show as an outline. Line " + itoa(list[0].line) + ": " + list[0].message + "."
	case len(list) == 1:
		text += ": " + list[0].message
	}
	n := core.FindByID(g, g.ID()+"-problems-text").(*inputs.Notice)
	n.SetSeverity(severity)
	n.SetBody(text)
}

// showProblem goes to the first line to look at, and then to the next each time.
func (g *GuidePane) showProblem() {
	list := g.troubles()
	if len(list) == 0 {
		return
	}
	next := list[0]
	for _, t := range list {
		if t.line > g.shown {
			next = t
			break
		}
	}
	g.shown = next.line
	if g.outline == nil || g.asText {
		if leaves := editors.LeavesInOrder(g.ed.Doc); next.line <= len(leaves) {
			at := editors.Position{NodeID: leaves[next.line-1].NodeID()}
			g.ed.GoTo(editors.Range{Anchor: at, Focus: at})
			g.page.focus(g.ed)
		}
	} else if n := g.byLine()[next.line]; n != nil {
		for in := g.outline.Parent(n.ID); in != nil; in = g.outline.Parent(in.ID) {
			delete(g.closed, in.ID)
		}
		g.tree.ClearSelection()
		g.rebuild(n.ID)
		g.reveal()
	}
	if len(list) > 1 {
		g.page.opts.Notify.Info(guideTopic, next.message)
	}
}

// reveal scrolls the selected row into view.
func (g *GuidePane) reveal() {
	i := slices.Index(g.tree.VisibleNodes(), g.tree.SelectedNode())
	if i < 0 {
		return
	}
	h := g.tree.RowHeightPx()
	x, y := g.tree.ScrollOffset()
	if top := i * h; top < y || top+h > y+g.tree.Bounds().H {
		g.tree.SetScrollOffset(x, max(0, top-g.tree.Bounds().H/2))
	}
}
