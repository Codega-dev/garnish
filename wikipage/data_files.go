package wikipage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"example.com/garnish/app/savefile"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
)

// Data files (wikifs.IsDataFile) are in the page list of a draft and open as plain text.
// Who only reads gets the file itself from a link to it, as everybody does from a link to an
// attachment (wikifs.IsAttachment), which is in no list.

// dataTopic begins the topic of messages about downloading a file; its path follows.
const dataTopic = "wiki-data-file:"

// openers are what opens the files that are no pages: guides and data files.
func (p *Page) openers() map[string]docpage.Opener {
	out := p.dataOpeners()
	out[".manifest"] = p.openGuide
	return out
}

// dataOpeners open data files as plain text below a bar with Save, Undo and Redo.
func (p *Page) dataOpeners() map[string]docpage.Opener {
	open := func(d *docpage.Page, id, file, src string) (core.Widget, *editors.Editor) {
		pane := docpage.NewEditorTabPane(id)
		ed := pane.Editor()
		ed.SetFlavor(editors.PlainTextFlavor{})
		if isJSON(file) {
			ed.AddValidator(checkJSON)
		}
		ed.Reload(src)
		d.Adopt(file, ed, pane.Toolbar())
		return pane, ed
	}
	return map[string]docpage.Opener{".json": open, ".yaml": open, ".yml": open, ".csv": open, ".txt": open}
}

func isJSON(file string) bool { return strings.EqualFold(path.Ext(file), ".json") }

// jsonError is what is wrong with the text of a .json file and the line it is on, from 1.
// It is "" for JSON and for an empty file. The words are those of the server's finding.
func jsonError(text string) (line int, msg string) {
	if strings.TrimSpace(text) == "" {
		return 0, ""
	}
	var raw json.RawMessage
	err := json.Unmarshal([]byte(text), &raw)
	if err == nil {
		return 0, ""
	}
	line = 1
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		// Offset counts the bytes read, the wrong one among them.
		line += strings.Count(text[:min(max(int(syntax.Offset)-1, 0), len(text))], "\n")
	}
	return line, fmt.Sprintf("Invalid JSON: line %d: %v", line, err)
}

// checkJSON marks the line where a .json file stops being JSON.
func checkJSON(_ context.Context, doc editors.Node) []editors.Diagnostic {
	line, msg := jsonError(editors.PlainTextFlavor{}.Serialize(doc))
	if msg == "" {
		return nil
	}
	d := editors.Diagnostic{Severity: editors.SeverityError, Source: "wiki", Message: msg, WholeFile: true}
	if lines := doc.Children(); line <= len(lines) {
		if leaves := editors.LeavesInOrder(lines[line-1]); len(leaves) > 0 {
			last := leaves[len(leaves)-1]
			d.WholeFile = false
			d.Range = editors.Range{Anchor: editors.Position{NodeID: leaves[0].NodeID()}, Focus: editors.Position{NodeID: last.NodeID(), Offset: last.RuneCount()}}
		}
	}
	return []editors.Diagnostic{d}
}

// indentJSON is text with two spaces for each level; numbers, the order of keys and the
// end of the file stay as they are written. false when it is no JSON, or empty.
func indentJSON(text string) (string, bool) {
	var out bytes.Buffer
	if strings.TrimSpace(text) == "" || json.Indent(&out, []byte(text), "", "  ") != nil {
		return "", false
	}
	return out.String(), true
}

// indentedInPlace is how many lines a text may have to be indented by edits, which can
// be undone and leave the caret where it is.
const indentedInPlace = 2000

// beforeSave indents the JSON in the editor of a .json file, so that what is saved is what
// the tab shows. Text that is no JSON stays as it is: the server refuses it and says why.
func (p *Page) beforeSave(file string, ed *editors.Editor) {
	if !isJSON(file) {
		return
	}
	src := ed.Source()
	out, ok := indentJSON(src)
	if !ok || out == src {
		return
	}
	if strings.Count(src, "\n")+strings.Count(out, "\n") <= indentedInPlace {
		// The empty lines at the end are no part of a merge: they stay by themselves.
		_, _ = ed.ApplyIncoming(src, strings.TrimRight(out, "\n"), "")
	}
	if ed.Source() != out && p.docs.CoEditors(file) == 0 {
		ed.SetSource(out) // others would lose their place in the text
	}
}

// fetch gives the person the data file or attachment that a link in the page at from leads
// to. page runs instead when the server has no such file: a page can have such a name. kept
// runs, unless it is nil, once the person has the file or was told why not. Neither does
// when another draft is shown by then.
func (p *Page) fetch(from, href string, page, kept func()) {
	view, at := p.view, guessPath(from, href)
	if p.fetching[at] == view {
		return // the second click of two
	}
	if p.fetching == nil {
		p.fetching = map[string]*wikifs.View{}
	}
	p.fetching[at] = view
	topic := dataTopic + at
	p.opts.Notify.Progress(topic, "Downloading “"+path.Base(at)+"”…")
	view.DataFile(from, href, func(name string, data []byte, err error) {
		if p.fetching[at] == view {
			delete(p.fetching, at)
			p.opts.Notify.Clear(topic)
		}
		if p.view != view {
			return
		}
		if errors.Is(err, wikifs.ErrNoDataFiles) || errors.Is(err, fs.ErrNotExist) {
			page()
			return
		}
		end := func() {
			if kept != nil {
				kept()
			}
		}
		if err == nil {
			p.keepFile(topic, "The file", name, data)
			end()
			return
		}
		// Of a page whose name ends like a file's the plugin only says that it does not give
		// that out.
		p.wiki.LoadPages(p.ref, func(pages []wikifs.Page, _ error) {
			if p.view != view {
				return
			}
			if _, ok := resolveHref(from, href, pages); ok {
				page()
				return
			}
			p.opts.Notify.Error(topic, "The file could not be downloaded: "+plain(err))
			end()
		})
	})
}

// keepFile stores a file the person asked for. what names it in a message about a failure.
func (p *Page) keepFile(topic, what, name string, data []byte) {
	p.opts.Notify.Clear(topic)
	p.save(name, data, func(as string, err error) {
		if err != nil {
			p.opts.Notify.Error(topic, what+" was not saved: "+err.Error())
			return
		}
		p.opts.Notify.Success(topic, "Saved "+as)
	})
}

// save gives the person a file (Options.SaveFile). done has what it is called.
func (p *Page) save(name string, data []byte, done func(as string, err error)) {
	if p.opts.SaveFile == nil {
		savefile.Save(p, name, data, done)
		return
	}
	name = savefile.Name(name)
	p.opts.SaveFile(name, data, func(err error) { done(name, err) })
}

// saveOver saves the text of a data file in place of what somebody else saved meanwhile,
// once the person agrees.
func (p *Page) saveOver(file string) {
	view := p.view
	p.askFirst(question{title: "Save over their changes?", body: "What somebody else saved in “" + p.PageTitle(file) + "” is replaced by your text.",
		draft: p.ref, ok: "Save my text", onOK: func() {
			view.Peek(file, func(pk wikifs.Peeked, err error) {
				if p.view != view || p.docs.EditorAt(file) == nil {
					return
				}
				if err != nil {
					p.problems[file] = p.saveProblem(file, err)
					p.sync()
					return
				}
				pk.Adopt()
				p.docs.SavePath(file)
			})
		}})
}
