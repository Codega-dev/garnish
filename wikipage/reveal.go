package wikipage

import (
	"slices"

	"github.com/ricochet2200/glimmer/inputs"
)

// reveal opens the explorer down to the row of the page in front and scrolls to it. The
// rows can come from the server one folder after the other, so it runs each frame until
// the row is there, and once for each page that comes to the front: a folder that
// somebody closes then stays closed. On a phone it waits until the explorer shows.
func (p *Page) reveal() {
	fe := p.docs.Explorer()
	if p.revealed || p.active == "" || fe == nil || fe.Bounds().IsEmpty() {
		return
	}
	if at := slices.Index(fe.VisibleNodes(), p.pageRow()); at >= 0 {
		p.revealed = true
		p.markRow()
		row, view := fe.CellRect(at, 0), fe.Bounds()
		if row.Y < view.Y || row.Bottom() > view.Bottom() {
			x, y := fe.ScrollOffset()
			fe.SetScrollOffset(x, y+row.Y-view.Y-view.H/3)
		}
		return
	}
	rows := p.wiki.RowsTo(p.active, p.ref)
	if _, listed := p.wiki.CachedPages(p.ref); listed && rows == nil {
		p.revealed = true // the list does not have it
	}
	for _, dir := range rows {
		if !fe.ExpandKey(inputs.RowKey(dir)) {
			return
		}
	}
}
