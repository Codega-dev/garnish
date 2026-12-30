package docpage

// comeback is a document that opens where it was left. It takes some frames: the text
// has no height before it is laid out, and gets another when its pictures are in.
type comeback struct {
	y, last int
	left    int // frames to go, once the pictures are in
}

// ScrollBack has the document open on path show again from y, the ScrollOffset it was
// left at, once it is laid out. Scrolling it by hand ends that.
func (p *Page) ScrollBack(path string, y int) {
	ed := p.editorByPath[path]
	if ed == nil {
		return
	}
	if p.comebacks == nil {
		p.comebacks = map[string]*comeback{}
	}
	p.comebacks[path] = &comeback{y: y, last: ed.ScrollOffset(), left: 3}
}

// comeBack scrolls what ScrollBack asked for, each frame until it holds.
func (p *Page) comeBack() {
	for path, c := range p.comebacks {
		ed := p.editorByPath[path]
		if ed == nil {
			delete(p.comebacks, path)
			continue
		}
		if ed.Bounds().IsEmpty() {
			continue
		}
		if now := ed.ScrollOffset(); now != 0 && now != c.last { // somebody scrolls
			delete(p.comebacks, path)
			continue
		}
		ed.SetScrollOffset(c.y)
		if y := ed.ScrollOffset(); y != c.last {
			c.last = y
			ed.Repaint()
		}
		if l := p.images[path]; l == nil || !l.waiting {
			if c.left--; c.left == 0 {
				delete(p.comebacks, path)
			}
		}
	}
}

// ScrollOffset is how far the document open at file is scrolled, for ScrollBack; 0
// when none is open there.
func (p *Page) ScrollOffset(file string) int {
	if ed := p.editorByPath[file]; ed != nil {
		return ed.ScrollOffset()
	}
	return 0
}
