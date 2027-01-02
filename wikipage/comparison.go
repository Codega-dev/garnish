package wikipage

import (
	"cmp"
	"context"
	"image"
	"maps"
	"path"
	"slices"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file shows what a draft changes: its text and the text it started from as one,
// with what was put in and what was taken out marked.

// picturesOf answers the pictures of the page at file for an editor that is nobody's page. They
// are read once the editor has asked for them, which it does when it first draws. It then
// has none yet, and redraw has it ask again.
func (p *Page) picturesOf(ref files.Ref, file string, redraw func()) func(src string) image.Image {
	pictures := map[string]image.Image{} // nil for one that is asked for, or not there
	var asked []string
	w := p.wiki
	read := func() {
		refs := asked
		asked = nil
		w.At(ref).FetchDocRelativeAsync(context.Background(), file, refs, func(got map[string][]byte) {
			here := map[string]image.Image{}
			for src, data := range got {
				if img, err := canvas.DecodeImage(data); err == nil {
					here[src] = img
				}
			}
			p.post(func() {
				maps.Copy(pictures, here)
				if len(here) > 0 && p.wiki == w {
					redraw()
				}
			})
		})
	}
	return func(src string) image.Image {
		img, known := pictures[src]
		if !known {
			pictures[src] = nil
			if asked = append(asked, src); len(asked) == 1 {
				p.after(0, read)
			}
		}
		return img
	}
}

// compare shows two versions of a page of a draft in ed, which is nobody's page, and
// answers in how many places they differ. Pictures follow once they are read.
func (p *Page) compare(ed *editors.Editor, ref files.Ref, file, was, now string, o editors.ComparisonOptions) int {
	var shown editors.Node
	show := func() int {
		n := ed.ShowComparison(was, now, o)
		shown = ed.Doc
		return n
	}
	ed.SetFlavor(editors.MarkdownFlavor{FrontMatter: true, OnLoadImage: p.picturesOf(ref, file, func() {
		if ed.Doc == shown {
			show()
		}
	})})
	return show()
}

// versions reads both texts of a change: the one the draft started from and the
// draft's. A side that has no such file is "".
func (p *Page) versions(ref files.Ref, c wikifs.DraftChange, done func(was, now string, err error)) {
	view := p.wiki.At(ref)
	read := func(version string, next func(string, error)) {
		if version == "" {
			next("", nil)
			return
		}
		view.PageVersion(c.Path, version, next)
	}
	read(c.OldVersion, func(was string, err error) {
		if err != nil {
			done("", "", err)
			return
		}
		read(c.Version, func(now string, err error) { done(was, now, err) })
	})
}

// comparable reports whether the page can show what c changes: the text of a page, by a
// plugin that says which versions they are.
func comparable(c wikifs.DraftChange) bool {
	return path.Ext(c.Path) == ".md" && (c.Version != "" || c.OldVersion != "")
}

// changeText says what happened to a file.
func changeText(c wikifs.DraftChange) string {
	switch c.Status {
	case wikifs.ChangeAdded:
		return "New"
	case wikifs.ChangeDeleted:
		return "Deleted"
	}
	return "Changed"
}

// ChangedFile is one file a draft changes, with its changes marked in its text. Its
// shape is declared in changed_file.glimmer.go.
type ChangedFile struct {
	*core.BaseWidget
	page   *Page
	ref    files.Ref
	change wikifs.DraftChange
}

func newChangedFile(p *Page) *ChangedFile {
	f := &ChangedFile{BaseWidget: core.NewBaseWidget("wiki-changed-file"), page: p}
	f.SetSelf(f)
	f.Build()
	return f
}

// show reads the change and shows it, and runs next when that is over.
func (f *ChangedFile) show(ref files.Ref, c wikifs.DraftChange, next func()) {
	f.ref, f.change = ref, c
	core.FindByID(f, "wiki-change-page").(*inputs.Link).SetText(f.page.PageTitle(c.Path))
	what := changeText(c) + " · " + c.Path
	setText(f, "wiki-change-what", what, "")
	if !comparable(c) {
		next()
		return
	}
	setText(f, "wiki-change-what", what+" · Loading…", "")
	f.page.versions(ref, c, func(was, now string, err error) {
		if f.change != c {
			return
		}
		if err != nil {
			setText(f, "wiki-change-what", what+" · It could not be read: "+plain(err), "")
			next()
			return
		}
		n := f.page.compare(core.FindByID(f, "wiki-change-text").(*editors.Editor), ref, c.Path, was, now, editors.ComparisonOptions{ChangesOnly: true})
		if n == 0 {
			what += " · Nothing that shows on the page"
		} else if c.Status == wikifs.ChangeModified {
			what += " · " + count(n, "change")
		}
		setText(f, "wiki-change-what", what, "")
		core.FindByID(f, "wiki-change-box").Base().SetVisible(n > 0)
		next()
	})
}

// open opens the page in the draft. A page the draft deletes is among the published ones.
func (f *ChangedFile) open() {
	ref := f.ref
	if f.change.Status == wikifs.ChangeDeleted {
		ref = ""
	}
	f.page.opener(ref, f.change.Path)()
}

// openChanges shows the page in front as it stands, unsaved text included, with what
// the draft changed in it marked.
func (p *Page) openChanges() {
	file, ref, w := p.active, p.ref, p.wiki
	ed := p.docs.EditorAt(file)
	if ref == "" || ed == nil {
		return
	}
	p.dialog("wiki-compare-dialog").FullWidth = true // a page has no width of its own
	p.dialog("wiki-compare-dialog").Title = "Changes in “" + p.PageTitle(file) + "”"
	p.label("wiki-compare-note", "Loading…")
	p.find("wiki-compare-box").SetVisible(false)
	p.dialog("wiki-compare-dialog").OpenIn(p)
	show := func(status, was string, err error) {
		if p.wiki != w || p.ref != ref || p.active != file {
			return
		}
		if err != nil {
			p.label("wiki-compare-note", "The changes could not be read: "+plain(err))
			return
		}
		n := p.compare(p.lookup("wiki-compare-text").(*editors.Editor), ref, file, was, ed.Source(), editors.ComparisonOptions{})
		p.lookup("wiki-compare-box").(*inputs.Container).ScrollTo(0, 0)
		p.find("wiki-compare-box").SetVisible(true)
		switch {
		case status == wikifs.ChangeAdded:
			p.label("wiki-compare-note", "This page is new in this draft.")
		case n == 0:
			p.label("wiki-compare-note", "This draft changes nothing on this page.")
		default:
			p.label("wiki-compare-note", count(n, "change")+" since the draft was begun, with the text you have not saved.")
			if !ed.IsDirty() {
				p.label("wiki-compare-note", count(n, "change")+" since the draft was begun.")
			}
		}
	}
	w.DraftDetail(ref, func(d wikifs.DraftDetail, err error) {
		if err != nil {
			show("", "", err)
			return
		}
		i := slices.IndexFunc(d.Changes, func(c wikifs.DraftChange) bool { return c.Path == file })
		c := wikifs.DraftChange{Path: file, Status: wikifs.ChangeModified}
		if i >= 0 {
			c = d.Changes[i]
		}
		if c.Status == wikifs.ChangeAdded {
			show(c.Status, "", nil)
			return
		}
		// Saved nothing yet: what the draft has is what it started from.
		w.At(ref).PageVersion(file, cmp.Or(c.OldVersion, c.Version), func(was string, err error) { show(c.Status, was, err) })
	})
}
