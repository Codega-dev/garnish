package wikipage

import (
	"encoding/json"
	"errors"
	"log"
	"maps"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/servedhost"
	"github.com/ricochet2200/glimmer/core"
	_ "github.com/ricochet2200/glimmer/datetime" // the DateTimePicker of the plugin's pages
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// wikiPlugin is the owner of the pages.
const wikiPlugin = "wiki"

// servedPage is the page of the plugin's in the dialog "wiki-served-dialog".
type servedPage struct {
	view  *servedpage.View
	draft files.Ref // that it is about
	asked int       // counts the openings; only the last one shows
	heard []func()  // the page's own, after a change
}

// closeServed closes the page of the plugin's, also one that is on its way.
func (p *Page) closeServed() {
	p.servedPage.asked++
	p.servedPage.heard, p.servedPage.draft = nil, ""
	if p.servedPage.view != nil {
		p.servedPage.view.Close()
		p.servedPage.view = nil
	}
	p.dialog("wiki-served-dialog").Close()
}

// words is what the plugin's pages may be made of. TestThePluginsPages says what is missing.
var words = sync.OnceValue(func() *servedpage.Vocabulary {
	return servedpage.NewVocabulary("Label", "Container", "Spacer", "Button", "Checkbox", "Tree", "Link", "Chip", "Separator", "EmptyState", "Notice",
		"DateTimePicker", "TextInput", "ComboBox", "ProgressBar", "RadioButton")
})

// loadServed reads the plugin's page kind and gives it to show, or what says that there is
// none (servedpage.Open), which gives another when the person asks again. o has what is the
// page's own beside the commands of all, and its own commands.
func (p *Page) loadServed(kind string, o servedpage.Options, show func(*servedpage.View)) {
	w := p.wiki
	own := o.Commands
	o.Owner, o.Words, o.Commands, o.Confirm = wikiPlugin, words(), p.servedCommands(), p.servedQuestion(draftOf(o.Params))
	o.PickFile = servedhost.PickFile(p, p.post)
	maps.Copy(o.Commands, own)
	var view *servedpage.View // the last one shown
	o.Call = func(handler string, args map[string]any, done func(json.RawMessage, error)) {
		call := &servedCall{}
		call.leave = func() {
			delete(p.servedOut, call)
			if view != nil && !view.Missing() {
				view.Close() // before the answer, which shows nothing then
				done(json.RawMessage(`{}`), nil)
			}
		}
		if p.servedOut == nil {
			p.servedOut = map[*servedCall]bool{}
		}
		p.servedOut[call] = true
		w.Ask(strings.TrimPrefix(handler, wikiPlugin+"."), args, func(raw json.RawMessage, err error) {
			if !p.servedOut[call] {
				return
			}
			delete(p.servedOut, call)
			if err != nil {
				err = errors.New(plain(err))
			}
			done(raw, err)
		})
		if p.closed || p.wiki != w {
			call.leave()
		}
	}
	servedpage.Open(kind, o, func(v *servedpage.View) {
		view = v
		show(v)
	})
}

// servedCall is a call of a page of the plugin's whose answer is still to come.
type servedCall struct {
	leave func() // closes the page, and has it send what waits for the answer
}

// leaveServed closes the plugin's pages that wait for an answer, once nobody asks the wiki for
// its answers any more (WikiFS.Poll): it is another one, or the Page is gone. What was typed
// and pressed in them is sent at once then, since the answer that it waits for never comes.
func (p *Page) leaveServed() {
	for call := range p.servedOut {
		call.leave()
	}
}

// openServed opens the plugin's page kind about the page in front in a dialog.
func (p *Page) openServed(kind string) {
	p.openServedWith(kind, map[string]any{"draft": string(p.ref), "path": strings.TrimPrefix(p.active, "/"), "title": p.PageTitle(p.active)})
}

func (p *Page) openServedWith(kind string, params map[string]any) {
	p.closeServed()
	p.servedPage.draft = draftOf(params)
	asked, w := p.servedPage.asked, p.wiki
	subscribe := func(_ string, heard func()) func() {
		p.servedPage.heard = append(p.servedPage.heard, heard)
		return func() {}
	}
	p.loadServed(kind, servedpage.Options{Slots: p.servedSlots(), Params: params, Subscribe: subscribe}, func(view *servedpage.View) {
		if p.wiki != w || p.servedPage.asked != asked {
			view.Close()
			return
		}
		if p.servedPage.view != nil {
			p.servedPage.view.Close()
		}
		p.servedPage.view = view
		view.SetRow(params)
		stamp(p.lookup("wiki-served-page").(*inputs.Container), view)
		d := p.dialog("wiki-served-dialog")
		d.Title = view.Title()
		p.setDialogWidth(d, servedWidths[view.Width()])
		if !d.IsOpen() {
			d.OpenIn(p)
		}
		view.Focus()
	})
}

// servedWidths are the widths a page can ask for. The one of a dialog of lists is for a
// page that does not.
var servedWidths = map[string]dialogs.DialogMaxWidth{"": dialogs.DialogMaxWidthMD, "xs": dialogs.DialogMaxWidthXS, "sm": dialogs.DialogMaxWidthSM,
	"md": dialogs.DialogMaxWidthMD, "lg": dialogs.DialogMaxWidthLG}

// draftOf is the draft that a page with these parameters is about.
func draftOf(params map[string]any) files.Ref {
	ref, _ := params["draft"].(string)
	return files.Ref(ref)
}

// servedQuestion asks what a page about draft has to ask.
func (p *Page) servedQuestion(draft files.Ref) func(servedpage.Question, func()) {
	return func(q servedpage.Question, yes func()) {
		p.askFirst(question{title: q.Title, body: q.Body, draft: draft, ok: q.OK, onOK: yes})
	}
}

// servedComparison draws what a version changed in the page in front.
func (p *Page) servedComparison() func(servedpage.Args) core.Widget {
	file, ref, asked := p.active, p.ref, 0
	return func(a servedpage.Args) core.Widget {
		asked++
		n, lines := asked, a.Text("lines")
		c := wikifs.DraftChange{Path: file, Version: a.Text("version"), OldVersion: a.Text("before")}
		if lines == "" && c.Version == "" {
			return nil
		}
		ed := editors.NewEditor("wiki-served-comparison", nil)
		ed.SetEditable(false)
		ed.SetStretch(1, 0)
		ed.SetFixedSize(0, theme.Active().Tokens.Space(100))
		plainLines := func() {
			ed.SetFlavor(editors.PlainTextFlavor{})
			ed.Reload(lines)
		}
		plainLines()
		if c.Version == "" {
			return ed
		}
		w := p.wiki
		p.versions(ref, c, func(was, now string, err error) {
			if err == nil && p.wiki == w && n == asked && was != now && p.compare(ed, ref, file, was, now, editors.ComparisonOptions{ChangesOnly: true}) == 0 {
				plainLines()
			}
		})
		return ed
	}
}

// servedSlots are the parts that the wiki draws in a page of the plugin's.
func (p *Page) servedSlots() map[string]func(servedpage.Args) core.Widget {
	return map[string]func(servedpage.Args) core.Widget{
		"comparison": p.servedComparison(),
		"changed_file": func(a servedpage.Args) core.Widget {
			c := wikifs.DraftChange{Path: rooted(a.Text("path")), Status: a.Text("status"), Version: a.Text("version"), OldVersion: a.Text("before")}
			if a.Text("path") == "" {
				return nil
			}
			f := newChangedFile(p)
			f.show(files.Ref(a.Text("draft")), c, func() {})
			return f
		},
		"discussion": func(a servedpage.Args) core.Widget {
			if a.Text("draft") == "" {
				return nil
			}
			return p.newDraftTalk(files.Ref(a.Text("draft")))
		},
		"repositories": func(servedpage.Args) core.Widget { return p.searchRepos() },
	}
}

// rooted is a path of the plugin's as the wiki's files have it.
func rooted(file string) string { return "/" + strings.TrimPrefix(file, "/") }

// servedCommands are what a page of the plugin's can have the wiki do.
func (p *Page) servedCommands() servedpage.Commands {
	of := pastState{file: p.active, ref: p.ref}
	version := func(a servedpage.Args) wikifs.Revision {
		return wikifs.Revision{Version: a.Text("version"), Date: a.Text("date"), Message: a.Text("summary"), PDF: a.Text("name")}
	}
	draft := func(do func(files.Ref)) func(servedpage.Args) {
		return func(a servedpage.Args) {
			if ref := a.Text("draft"); ref != "" {
				do(files.Ref(ref))
			}
		}
	}
	return servedpage.Commands{
		"open_draft": draft(p.openListed),
		"open_page": func(a servedpage.Args) {
			ref, file := files.Ref(a.Text("draft")), a.Text("path")
			if file == "" {
				return
			}
			p.closeServed()
			switch {
			case a.Text("at") == "suggestion":
				p.firstSuggestion(ref, rooted(file))
			default:
				p.opener(ref, rooted(file))()
			}
		},
		"publish":    draft(p.publishDraft),
		"discard":    draft(p.discard),
		"rename":     draft(p.openRename),
		"assign":     draft(p.openAssign),
		"copy_link":  draft(p.copyDraftLink),
		"signatures": draft(func(ref files.Ref) { p.closeServed(); p.signaturesOf(ref) }),
		"send":       p.sendServed,
		"translate": func(a servedpage.Args) {
			p.closeServed()
			changed, _ := a["changed"].(bool)
			p.translate(wikifs.TranslateRequest{Draft: files.Ref(a.Text("draft")), Pages: texts(a["pages"]), Folder: a.Text("folder"),
				Changed: changed, Languages: texts(a["languages"]), Only: a.Text("only")})
		},
		"undo_change": func(a servedpage.Args) {
			if file := a.Text("path"); file != "" && a.Text("draft") != "" && p.access.Edit {
				p.undoChange(files.Ref(a.Text("draft")), wikifs.DraftChange{Path: rooted(file), Status: a.Text("status")}, "“"+a.Text("title")+"”")
			}
		},
		"bring_in": func(a servedpage.Args) {
			ref, r := files.Ref(a.Text("draft")), wikifs.SyncResult{Head: a.Text("head"), Trunk: a.Text("trunk")}
			raw, err := json.Marshal(a["choices"])
			if err == nil {
				err = json.Unmarshal(raw, &r.Choices)
			}
			if err != nil || ref == "" || len(r.Choices) == 0 {
				log.Printf("wikipage: bring_in: no choices for the draft %q: %v", ref, err)
				return
			}
			p.closeServed()
			p.sendSync(ref, &r)
		},
		"print": func(a servedpage.Args) {
			p.closeServed()
			p.makePrint(texts(a["exclude"]))
		},
		"delete_file": func(a servedpage.Args) {
			if file := a.Text("path"); file != "" && files.Ref(a.Text("draft")) == p.ref && p.canEdit() {
				p.deleteFile(rooted(file), a.Text("title"))
			}
		},
		"new_draft":    func(servedpage.Args) { p.openEdit() },
		"open_version": func(a servedpage.Args) { p.showVersion(of, version(a)) },
		"save_pdf":     func(a servedpage.Args) { p.savePDFOf(of, version(a)) },
		"restore": func(a servedpage.Args) {
			if r := version(a); r.Version != "" && p.access.Edit {
				p.afterSaving(func() { p.restore(of, r) }, nil)
			}
		},
		"open": func(a servedpage.Args) {
			if href := a.Text("href"); href != "" {
				p.closeServed()
				p.uncover()
				p.openHrefFrom("", href)
			}
		},
		"close": func(servedpage.Args) { p.closeServed() },
		"save": func(a servedpage.Args) {
			name, data, err := servedhost.File(a)
			if err != nil {
				p.opts.Notify.Error("wiki-served:", name+" was not saved: "+err.Error())
				return
			}
			p.keepFile("wiki-served:", name, name, data)
		},
		"message": func(a servedpage.Args) {
			if failed, _ := a["error"].(bool); failed {
				p.opts.Notify.Error("wiki-served:", a.Text("text"))
				return
			}
			p.opts.Notify.Success("wiki-served:", a.Text("text"))
		},
	}
}

// texts is a list of texts in an argument.
func texts(v any) (out []string) {
	list, _ := v.([]any)
	for _, e := range list {
		if t, ok := e.(string); ok {
			out = append(out, t)
		}
	}
	return out
}

// sendServed publishes a draft as the person chose in the plugin's page, now or at a set
// time. A time that the server refuses leaves the page open.
func (p *Page) sendServed(a servedpage.Args) {
	ref, w := files.Ref(a.Text("draft")), p.wiki
	yes := func(name string) bool { on, _ := a[name].(bool); return on }
	// A minor correction changes nothing worth a change log entry.
	o := wikifs.PublishOptions{MinorCorrection: yes("minor"), SkipChangeLogs: yes("minor") || yes("unlogged")}
	if ref == "" {
		return
	}
	if !yes("later") {
		p.closeServed()
		p.sendPublish(ref, o)
		return
	}
	at, _ := time.Parse(time.RFC3339, a.Text("at"))
	view := p.servedPage.view
	p.scheduleDraft(ref, at, a.Text("head"), o, func(why string) {
		switch {
		case p.wiki != w:
		case why != "":
			p.opts.Notify.Error(draftTopic+string(ref), "“"+p.draftName(ref)+"” was not scheduled: "+why)
			if view != nil {
				view.Refresh()
			}
		case p.servedPage.view == view:
			p.closeServed()
		}
	})
}
