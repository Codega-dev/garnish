package wikipage

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/files"
)

// moveTopic is the topic of messages about renaming, moving and deleting.
const moveTopic = "wiki-move"

// change is a rename, move or delete being prepared: its ops, the pages it
// takes away from where they are, and where each goes ("" when deleted).
type change struct {
	verb  string // "move" or "delete"
	what  string // the thing, for the question
	ops   []files.BatchOp
	pages map[string]string
}

// renameEntry is the explorer's Rename: name is the new file or folder name.
func (p *Page) renameEntry(e files.FileEntry, name string) error {
	name = strings.TrimSpace(name)
	ext := wikifs.Ext(e.Name) // a page stays the kind of file it is
	if wikifs.IsDataFile(e.Path) {
		ext = path.Ext(e.Path)
	}
	if named := strings.HasSuffix(name, ext) || wikifs.IsDataFile(e.Path) && wikifs.IsDataFile(name); !e.IsDir && !named {
		name += ext
	}
	if name == "" || name == ext || strings.ContainsAny(name, "/\\") {
		p.opts.Notify.Error(moveTopic, "That is no name for a page.")
		return nil
	}
	p.relocate([]files.FileEntry{e}, func(e files.FileEntry) string { return path.Join(path.Dir(e.Path), name) })
	return nil
}

// moveEntries is the explorer's drag of rows onto a folder.
func (p *Page) moveEntries(es []files.FileEntry, dir string) error {
	if wikifs.IsGuideRow(dir) {
		p.opts.Notify.Error(moveTopic, guideIsAFile)
		return nil
	}
	folder := p.wiki.RowFolder(dir, p.ref)
	p.relocate(es, func(e files.FileEntry) string { return path.Join(folder, path.Base(e.Path)) })
	return nil
}

// guideIsAFile says why nothing moves in a guide.
const guideIsAFile = "The sections of a guide and their order are changed in the guide itself: open it with Guides… in the menu."

// pagesOf are rows of the page list as the pages and folders they are. false, after
// saying why, when one is a section of a guide.
func (p *Page) pagesOf(es []files.FileEntry) ([]files.FileEntry, bool) {
	es = slices.Clone(es)
	for i, e := range es {
		if !wikifs.IsGuideRow(e.Path) {
			continue
		}
		page, ok := p.wiki.RowPage(e, p.ref)
		if e.IsDir || !ok {
			p.opts.Notify.Error(moveTopic, guideIsAFile)
			return nil, false
		}
		es[i].Path = page
	}
	return es, true
}

func (p *Page) relocate(rows []files.FileEntry, to func(files.FileEntry) string) {
	es, ok := p.pagesOf(rows)
	if !ok {
		return
	}
	c := &change{verb: "move", what: nameEntries(es), pages: map[string]string{}}
	for _, e := range es {
		c.ops = append(c.ops, files.BatchOp{Kind: files.BatchRename, Path: e.Path, NewPath: to(e)})
	}
	p.gather(c, es, func(e files.FileEntry, pagePath string) string {
		return to(e) + strings.TrimPrefix(pagePath, e.Path)
	})
}

// deleteQuestion is what the explorer asks before it deletes rows from the draft. "" leaves
// its own question, that it cannot be undone: for pages that are only in the draft.
func (p *Page) deleteQuestion(rows []files.FileEntry) string {
	if p.onlyInDraft(rows) {
		return ""
	}
	return "Delete " + count(len(rows), "item") + "?"
}

// deleteWarnings says what of the rows can be restored, as long as there is the draft: what is
// published, without what the draft changed in it. It is a line of its own, as the explorer
// cuts a long one.
func (p *Page) deleteWarnings(rows []files.FileEntry) []string {
	if p.onlyInDraft(rows) {
		return nil
	}
	return []string{"Only what is published can be restored."}
}

// onlyInDraft reports whether all rows are pages that are only in the draft.
func (p *Page) onlyInDraft(rows []files.FileEntry) bool {
	return !slices.ContainsFunc(rows, func(e files.FileEntry) bool {
		file, ok := p.wiki.RowPage(e, p.ref)
		return !ok || e.IsDir || !p.wiki.OnlyInDraft(p.ref, file)
	})
}

// deleteEntries is the explorer's Delete, already confirmed there.
func (p *Page) deleteEntries(rows []files.FileEntry) error {
	es, ok := p.pagesOf(rows)
	if !ok {
		return nil
	}
	c := &change{verb: "delete", what: nameEntries(es), pages: map[string]string{}}
	for _, e := range es {
		c.ops = append(c.ops, files.BatchOp{Kind: files.BatchRemove, Path: e.Path})
	}
	p.gather(c, es, func(files.FileEntry, string) string { return "" })
	return nil
}

func nameEntries(es []files.FileEntry) string {
	if len(es) != 1 {
		return count(len(es), "item")
	}
	if es[0].Label != "" {
		return "“" + es[0].Label + "”"
	}
	return "“" + es[0].Name + "”"
}

// gather finds every page the change covers, then the links into them, and
// asks before a save that would break any.
func (p *Page) gather(c *change, es []files.FileEntry, to func(files.FileEntry, string) string) {
	if !p.canEdit() {
		return
	}
	view, left := p.view, len(es)
	var failed error
	next := func(err error) {
		if err != nil && failed == nil {
			failed = err
		}
		if left--; left > 0 || p.view != view {
			return
		}
		if failed != nil {
			p.moveFailed(c, failed)
			return
		}
		p.findLinks(c)
	}
	for _, e := range es {
		if !e.IsDir {
			c.pages[e.Path] = to(e, e.Path)
			p.post(func() { next(nil) })
			continue
		}
		p.wiki.PagesUnder(p.ref, e.Path, func(list []string, err error) {
			for _, pg := range list {
				c.pages[pg] = to(e, pg)
			}
			next(err)
		})
	}
}

func (p *Page) moveFailed(c *change, err error) {
	p.opts.Notify.Error(moveTopic, sentence(c.what)+" was not "+c.verb+"d: "+moveReason(err)+".")
}

func sentence(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// moveReason explains a refused move. A finding about the moved page itself is
// one of its own links, which are written from the folder it was in.
func moveReason(err error) string {
	var invalid *wikifs.InvalidError
	if errors.As(err, &invalid) && !invalid.ImagesNotMoved && len(invalid.NewErrors) > 0 {
		f := invalid.NewErrors[0]
		text := fmt.Sprintf("it would leave %s, on %s: %s", count(len(invalid.NewErrors), "problem"), f.Path, strings.TrimSuffix(f.Message, "."))
		return text
	}
	return plain(err)
}

// findLinks asks for the links into the pages, and asks the person when there
// are any: the server refuses a save that breaks a link.
func (p *Page) findLinks(c *change) {
	paths := make([]string, 0, len(c.pages))
	for pg := range c.pages {
		paths = append(paths, pg)
	}
	slices.Sort(paths)
	waiting := p.docs.ReviewStatus().Paths
	for _, pg := range paths {
		if in := p.wiki.GuidesOf(pg, p.ref); c.verb == "move" && len(in) > 0 {
			p.opts.Notify.Error(moveTopic, "“"+p.PageTitle(pg)+"” is in the guide “"+in[0].Title+"”, which has it by its file, so it cannot move or get another file name here. Its title can change.")
			return
		}
		if slices.Contains(waiting, pg) {
			p.docs.FlushReviews()
			p.opts.Notify.Error(moveTopic, "The comments on “"+p.PageTitle(pg)+"” are still being stored. Try again in a moment.")
			return
		}
		if ed := p.docs.EditorAt(pg); ed != nil && ed.IsDirty() {
			p.opts.Notify.Error(moveTopic, "Save or discard your changes to “"+p.PageTitle(pg)+"” first.")
			return
		}
	}
	if len(paths) == 0 {
		p.apply(c, nil)
		return
	}
	view := p.view
	p.wiki.Inbound(p.ref, paths, func(links []wikifs.InboundLink, err error) {
		if p.view != view {
			return
		}
		if err != nil {
			p.moveFailed(c, err)
			return
		}
		if len(links) == 0 {
			p.apply(c, nil)
			return
		}
		p.askAboutLinks(c, links)
	})
}

// shownLinks is how many links the question lists.
const shownLinks = 8

func (p *Page) askAboutLinks(c *change, links []wikifs.InboundLink) {
	var b strings.Builder
	for i, l := range links {
		if i == shownLinks {
			b.WriteString("• and " + itoa(len(links)-shownLinks) + " more\n")
			break
		}
		b.WriteString("• “" + l.Text + "” on " + p.PageTitle(l.From) + "\n")
	}
	q := question{title: "Change " + count(len(links), "link") + " too?", draft: p.ref, ok: "Move and change the links"}
	q.body = "Other pages link to " + c.what + ":\n" + b.String() + "\nMoving it changes these links in the same save."
	if c.verb == "delete" {
		q.title, q.ok = "Remove "+count(len(links), "link")+" too?", "Delete and remove the links"
		q.body = "Other pages link to " + c.what + ":\n" + b.String() + "\nDeleting it takes these links out in the same save. Their text stays."
	}
	q.onOK = func() { p.rewrite(c, links) }
	p.askFirst(q)
}

// rewrite reads every page that links in, changes just those links in its
// source, and saves them with the change.
func (p *Page) rewrite(c *change, links []wikifs.InboundLink) {
	by := map[string][]wikifs.InboundLink{}
	for _, l := range links {
		by[l.From] = append(by[l.From], l)
	}
	for from := range by {
		if ed := p.docs.EditorAt(from); ed != nil && ed.IsDirty() {
			p.opts.Notify.Error(moveTopic, "Save or discard your changes to “"+p.PageTitle(from)+"” first: a link on it has to change.")
			return
		}
	}
	view, left := p.view, len(by)
	var ops []files.BatchOp
	var failed error
	for from, list := range by {
		view.ReadFile(from, "", func(data []byte, err error) {
			if err == nil {
				var out string
				out, err = rewriteLinks(string(data), list, func(l wikifs.InboundLink) string {
					to := c.pages[l.To]
					if to == "" {
						return ""
					}
					target := p.wiki.LinkTo(l.From, to)
					if a := wikifs.AnchorFromHref(l.Target); a != "" {
						target += "#" + a
					}
					return target
				})
				ops = append(ops, files.BatchOp{Kind: files.BatchWrite, Path: from, Data: []byte(out)})
			}
			if err != nil && failed == nil {
				failed = fmt.Errorf("the link on “%s” could not be changed: %w", p.PageTitle(from), err)
			}
			if left--; left > 0 || p.view != view {
				return
			}
			if failed != nil {
				p.reloadAll(by)
				p.moveFailed(c, failed)
				return
			}
			p.apply(c, ops)
		})
	}
}

// reloadAll brings open pages in line with what was just read of them.
func (p *Page) reloadAll(by map[string][]wikifs.InboundLink) {
	for from := range by {
		p.docs.Reload(from)
	}
}

// apply saves the change with the pages whose links it rewrote, then follows it
// in the open tabs.
func (p *Page) apply(c *change, first []files.BatchOp) {
	view, heard := p.view, p.live.heard
	view.WriteBatch(append(slices.Clone(first), c.ops...), func(r files.BatchResult) {
		if p.view != view {
			return
		}
		for _, op := range first {
			p.docs.Reload(op.Path)
		}
		if r.Err != nil {
			p.moveFailed(c, r.Err)
			return
		}
		p.savedPages(heard)
		if c.verb == "move" && p.wiki.LastSave().ReviewError != "" {
			p.followMoves(view, c.pages)
		}
		front := p.active
		for from, to := range c.pages {
			if p.docs.EditorAt(from) == nil {
				continue
			}
			delete(p.problems, from)
			p.docs.ClosePath(from)
			if to != "" && from == front {
				p.openPath(to, "")
			}
		}
		done := "Moved "
		if c.verb == "delete" {
			done = "Deleted "
		}
		p.opts.Notify.Success(moveTopic, done+c.what)
		if _, gone := c.pages[front]; gone && c.verb == "delete" {
			p.sayDeleted(front)
		}
	})
}

// rewriteLinks replaces the target of each link in source by what to answers,
// or with "" the whole link by its text. Nothing else in the source changes.
//
// **On error:** a link is not where the server saw it; nothing is replaced.
func rewriteLinks(source string, links []wikifs.InboundLink, to func(wikifs.InboundLink) string) (string, error) {
	type edit struct {
		from, till int
		text       string
	}
	lines := strings.SplitAfter(source, "\n")
	starts := make([]int, len(lines))
	for i, at := 0, 0; i < len(lines); i++ {
		starts[i] = at
		at += len(lines[i])
	}
	links = slices.Clone(links)
	slices.SortStableFunc(links, func(a, b wikifs.InboundLink) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Occurrence - b.Occurrence
	})
	var edits []edit
	used := map[int]bool{}
	for _, l := range links {
		if l.Line < 1 || l.Line > len(lines) {
			return "", errors.New("the page changed")
		}
		// A link may run on to the next line, so the search does too.
		start := starts[l.Line-1]
		text := source[start:min(len(source), start+len(lines[l.Line-1])+400)]
		target := to(l)
		found := false
		for _, s := range linkSites(text, l.Target) {
			if used[start+s.target] {
				continue
			}
			used[start+s.target], found = true, true
			if target != "" {
				edits = append(edits, edit{start + s.target, start + s.target + len(l.Target), target})
			} else if s.open >= 0 {
				edits = append(edits, edit{start + s.open, start + s.close, text[s.open+1 : s.textEnd]})
			} else {
				return "", errors.New("it is not written as [text](address)")
			}
			break
		}
		if !found {
			return "", errors.New("the page changed")
		}
	}
	// Not slices.SortFunc: a sort of its own for this type is 30 KB of a web app.
	sort.Slice(edits, func(i, j int) bool { return edits[i].from > edits[j].from })
	for _, e := range edits {
		source = source[:e.from] + e.text + source[e.till:]
	}
	return source, nil
}

// linkSite is one place a target stands as a link's address: target is where it
// starts. For the form [text](address "title") open is the "[", textEnd the
// "]" and close the end of the link; otherwise open is -1.
type linkSite struct{ target, open, textEnd, close int }

func linkSites(text, target string) []linkSite {
	var out []linkSite
	if target == "" {
		return nil
	}
	for at := 0; ; {
		i := strings.Index(text[at:], target)
		if i < 0 {
			return out
		}
		i += at
		at = i + len(target)
		before, after := text[:i], text[i+len(target):]
		s := linkSite{target: i, open: -1}
		wrapped := strings.HasSuffix(before, "<")
		inner := strings.TrimRight(strings.TrimSuffix(before, "<"), " \t")
		switch {
		case strings.HasSuffix(inner, "]("):
			if wrapped && !strings.HasPrefix(after, ">") || !wrapped && !strings.ContainsAny(after[:min(1, len(after))], ") \t\n") {
				continue // the target goes on
			}
			s.textEnd = len(inner) - 2
			s.open = openBracket(inner[:s.textEnd])
			end := strings.IndexByte(after, ')')
			if s.open < 0 || end < 0 {
				continue
			}
			if s.open > 0 && text[s.open-1] == '!' {
				continue // an image
			}
			s.close = i + len(target) + end + 1
		case strings.HasSuffix(inner, "]:"), strings.HasSuffix(before, `href="`), strings.HasSuffix(before, "href='"):
			if after != "" && !strings.ContainsAny(after[:1], " \t\r\n\"'>") {
				continue
			}
		default:
			continue
		}
		out = append(out, s)
	}
}

// openBracket finds the "[" that the end of text closes.
func openBracket(text string) int {
	depth := 1
	for i := len(text) - 1; i >= 0; i-- {
		if i > 0 && text[i-1] == '\\' {
			continue
		}
		switch text[i] {
		case ']':
			depth++
		case '[':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}
