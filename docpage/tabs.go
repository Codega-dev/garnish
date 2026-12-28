package docpage

// SetTabs(false) shows one document at a time and no tabs: a document that opens takes
// the place of the one that shows. One with unsaved text is never closed for that; it
// and the new one then have tabs, until it is closed, or saved and another opens. On, as
// at the start, each document has a tab.
func (p *Page) SetTabs(on bool) {
	p.single = !on
	p.syncTabs()
}

// closeOthers closes the documents that the one at file takes the place of.
func (p *Page) closeOthers(file string) {
	if !p.single {
		return
	}
	reading, _ := p.FocusedEditor()
	for _, other := range p.OpenPaths() {
		if other == file || p.editorByPath[other].IsDirty() {
			continue
		}
		p.removeEditorTabByPath(other)
		if other == reading { // the arrow keys go on scrolling what shows
			p.editorByPath[file].AcceptFocus()
		}
	}
	p.syncTabs()
}

// syncTabs shows the strip of tabs, or hides it while there is nothing to choose.
func (p *Page) syncTabs() {
	tabs := p.editorsTabs
	if tabs == nil {
		return
	}
	if tabs.StripHeight > 0 {
		p.stripHeight = tabs.StripHeight
	}
	n := tabs.Stack().Count()
	hide := p.single && n < 2
	tabs.StripHeight = p.stripHeight
	if hide {
		tabs.StripHeight = 0
	}
	for i := range n {
		if tabs.TabHidden(i) != hide {
			tabs.SetTabHidden(i, hide)
		}
	}
	tabs.Repaint()
}
