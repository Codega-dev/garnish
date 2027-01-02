package docpage

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// sourcePause is how long after the last key what was typed in the source goes into
// the document. A key at a time would put half a table or link there.
const sourcePause = 400 * time.Millisecond

// sourceView shows a document as its text, to be changed there.
//
// The document stays what it was: open, shared with co-editors, and with its
// suggestions and comments. What is typed goes into it as a change to the text it had
// (editors.Editor.ApplyIncoming), so what others write meanwhile stays, and saving,
// the unsaved mark and undo in the document are as ever.
//
// **invariant:** base is the document's text as it was when the two were last alike
// but for what is typed since; nobody's change after it is ever taken for a deletion.
type sourceView struct {
	on    bool
	base  string    // the document's text when the box was last in step with it
	typed string    // the box's text then
	due   time.Time // when what is typed goes in; zero for nothing
	quiet bool      // the change of the box, or of the document, is this view's
	stale bool      // the document has changed by itself
	bound bool
	why   string // why what is typed is not in the document, "" when it is
	// prefix are the host's commands of the toolbar, which act on the document.
	prefix []editors.Command
}

// SourceEditor is the editor of the source view.
func (p *ProseTabPane) SourceEditor() *editors.Editor {
	return core.FindByID(p, p.ID()+"-source").(*editors.Editor)
}

// ShowsSource reports whether the document is shown as its text.
func (p *ProseTabPane) ShowsSource() bool { return p.source.on }

// offerSource puts the button of the source view beside the toolbar.
func (p *ProseTabPane) offerSource(on bool) {
	core.FindByID(p, p.ID()+"-show-source").Base().SetVisible(on)
}

func (p *ProseTabPane) toggleSource() { p.ShowSource(!p.source.on) }

// ShowSource shows the document as its text, or as a page again. The caret stays in the
// block it is in.
//
// **On text that cannot go into the document**, because others have changed the same
// table or code: the source stays open and a notice says so.
func (p *ProseTabPane) ShowSource(on bool) {
	s, ed, box := &p.source, p.Editor(), p.SourceEditor()
	if s.on == on || !on && !p.commitSource() {
		return
	}
	p.bindSource()
	s.on = on
	tb := p.Toolbar()
	if on {
		s.base = ed.Source()
		p.fillSource(s.base)
		line := caretLine(ed, s.base)
		if lines := box.Doc.Children(); line < len(lines) {
			box.Selection = caretAt(lines[line])
		}
		s.prefix, tb.PrefixCommands = tb.PrefixCommands, nil
		tb.SetEditor(box)
	} else {
		if b := blockAtLine(ed, s.base, slices.IndexFunc(box.Doc.Children(), func(n editors.Node) bool {
			return editors.FindNode(n, box.Selection.Focus.NodeID) != nil
		})); b != nil {
			ed.Selection = caretAt(b)
		}
		tb.PrefixCommands = s.prefix
		tb.SetEditor(ed)
	}
	for id, visible := range map[string]bool{"-doc": !on, "-source": on} {
		core.FindByID(p, p.ID()+id).Base().SetVisible(visible)
	}
	button := core.FindByID(p, p.ID()+"-show-source").(*inputs.Button)
	button.SetIconName(map[bool]string{false: "code", true: "article"}[on])
	button.SetTooltip(map[bool]string{false: "Markdown source", true: "Back to the page"}[on])
	p.seen.stale = true
	p.syncSource()
	now := p.Editor()
	if on {
		now = box
	}
	now.GoTo(now.Selection)
	now.AcceptFocus()
	p.Repaint()
}

func (p *ProseTabPane) bindSource() {
	s, ed, box := &p.source, p.Editor(), p.SourceEditor()
	if s.bound {
		return
	}
	s.bound = true
	box.SetFlavor(editors.PlainTextFlavor{})
	box.OnSave = func(string, string) {
		if p.commitSource() && ed.OnSave != nil {
			ed.OnSave(ed.Path, ed.Source())
			box.MarkSaved()
		}
	}
}

// sourceTyped has what was typed in the source go into the document, soon.
func (p *ProseTabPane) sourceTyped() {
	if s := &p.source; s.on && !s.quiet {
		s.due = time.Now().Add(sourcePause)
		p.Repaint()
	}
}

// documentChanged notes that the document is no longer what the source shows.
func (p *ProseTabPane) documentChanged() {
	if s := &p.source; s.on && !s.quiet {
		s.stale = true
	}
}

// fillSource puts text in the box, whose caret stays where it was in the text around it.
func (p *ProseTabPane) fillSource(text string) {
	s, box := &p.source, p.SourceEditor()
	old, line, col := box.Source(), 0, 0
	if i := slices.IndexFunc(box.Doc.Children(), func(n editors.Node) bool {
		return editors.FindNode(n, box.Selection.Focus.NodeID) != nil
	}); i > 0 {
		line = i
	}
	col = box.Selection.Focus.Offset
	s.quiet = true
	box.Reload(text)
	s.quiet = false
	s.typed, s.due = text, time.Time{}
	was, now := strings.Split(old, "\n"), strings.Split(text, "\n")
	same := 0
	for same < len(was) && same < len(now) && was[same] == now[same] {
		same++
	}
	if line >= same { // a change is above the caret: count from the end
		line = max(line+len(now)-len(was), 0)
	}
	if lines := box.Doc.Children(); line < len(lines) {
		at := caretAt(lines[line])
		if leaf := editors.FindNode(box.Doc, at.Focus.NodeID); leaf != nil {
			at.Focus.Offset = min(col, leaf.RuneCount())
			at.Anchor = at.Focus
		}
		box.Selection = at
	}
}

// sourceWaiting reports whether something typed in the source is not in the document.
func (p *ProseTabPane) sourceWaiting() bool {
	s := &p.source
	return s.on && (!s.due.IsZero() || s.why != "")
}

// commitSource puts what is typed in the source into the document. It reports false,
// and says why under the toolbar, when that cannot be.
func (p *ProseTabPane) commitSource() bool {
	s, ed, box := &p.source, p.Editor(), p.SourceEditor()
	if !s.on {
		return true
	}
	if p.sourceWaiting() && !box.Editable() {
		return false // it stays in the source, to be copied
	}
	s.due = time.Time{}
	text, before := box.Source(), ed.Source()
	others := before != s.base
	if text != s.typed && box.Editable() {
		s.quiet = true
		_, err := ed.ApplyIncoming(s.base, text, ed.Author)
		s.quiet = false
		if err != nil {
			s.why = "What you typed is not in the page yet: " + err.Error() + "."
			if errors.Is(err, editors.ErrClashNotShown) {
				s.why = "What you typed is not in the page yet: somebody else has changed the same table or code. Copy your text, undo it here, and make the change again."
			}
			p.syncSource()
			return false
		}
	}
	s.why, s.stale = "", false
	s.base, s.typed = ed.Source(), text
	if others {
		p.fillSource(s.base) // with what they wrote
	}
	return true
}

// syncSource runs with every update of the pane.
func (p *ProseTabPane) syncSource() {
	s := &p.source
	note := core.FindByID(p, p.ID()+"-source-note").(*inputs.Notice)
	if !s.on {
		note.SetVisible(false)
		return
	}
	ed, box := p.Editor(), p.SourceEditor()
	if can := ed.Editable() && !ed.Suggesting; can != box.Editable() {
		if ed.Editable() && !s.due.IsZero() {
			p.commitSource() // what was typed until now
		}
		box.SetEditable(can)
	}
	switch now := time.Now(); {
	case !s.due.IsZero() && (now.After(s.due) || dispatch.Focused() != core.Widget(box)):
		p.commitSource()
	case s.due.IsZero() && s.stale && s.why == "":
		p.commitSource() // shows what others wrote
	}
	text, severity := s.why, inputs.NoticeError
	if text == "" && ed.Suggesting {
		text, severity = "While you are suggesting, the source can only be read: a suggestion is made on the page.", inputs.NoticeInfo
	}
	note.SetSeverity(severity)
	note.SetBody(text)
	note.SetVisible(text != "")
}

func caretAt(n editors.Node) editors.Range {
	at := editors.Position{NodeID: n.NodeID()}
	if leaves := editors.LeavesInOrder(n); len(leaves) > 0 {
		at.NodeID = leaves[0].NodeID()
	}
	return editors.Range{Anchor: at, Focus: at}
}

// blockLines answers the line of source at which each block of the document begins.
func blockLines(ed *editors.Editor, source string) []int {
	lines := strings.Split(source, "\n")
	var out []int
	at := 0
	for _, b := range ed.Doc.Children() {
		one := editors.NewDocNode()
		one.AppendChild(b.Clone())
		text := strings.Split(strings.Trim(ed.Flavor.Serialize(one), "\n"), "\n")
		if i := slices.Index(lines[at:], text[0]); i >= 0 && text[0] != "" {
			at += i
		}
		out = append(out, at)
		at = min(at+len(text), len(lines))
	}
	return out
}

func caretLine(ed *editors.Editor, source string) int {
	lines := blockLines(ed, source)
	for i, b := range ed.Doc.Children() {
		if editors.FindNode(b, ed.Selection.Focus.NodeID) != nil {
			return lines[i]
		}
	}
	return 0
}

func blockAtLine(ed *editors.Editor, source string, line int) editors.Node {
	var found editors.Node
	for i, at := range blockLines(ed, source) {
		if at > line && found != nil {
			break
		}
		found = ed.Doc.Children()[i]
	}
	return found
}
