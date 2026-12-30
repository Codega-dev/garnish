package wikipage

import (
	"context"
	"image"
	"maps"
	"slices"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// This file shows two versions of a page as one text, with what was put in and what was
// taken out marked.

// compare shows two versions of a page of a draft in ed, which is nobody's page, and
// answers in how many places they differ. Pictures follow once they are read.
func (p *Page) compare(ed *editors.Editor, ref files.Ref, file, was, now string, o editors.ComparisonOptions) int {
	pictures := map[string]image.Image{}
	asked := map[string]bool{}
	ed.SetFlavor(editors.MarkdownFlavor{FrontMatter: true, OnLoadImage: func(src string) image.Image {
		asked[src] = true
		return pictures[src]
	}})
	n := ed.ShowComparison(was, now, o)
	if len(asked) == 0 {
		return n
	}
	shown, w := ed.Doc, p.wiki
	w.At(ref).FetchDocRelativeAsync(context.Background(), file, slices.Sorted(maps.Keys(asked)), func(got map[string][]byte) {
		for src, data := range got {
			if img, err := canvas.DecodeImage(data); err == nil {
				pictures[src] = img
			}
		}
		p.post(func() {
			if len(pictures) > 0 && p.wiki == w && ed.Doc == shown {
				ed.ShowComparison(was, now, o)
			}
		})
	})
	return n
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
