package wikipage

import (
	"errors"
	"slices"
	"strings"

	"example.com/garnish/app/discussion"
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// servedList is the plugin's page with the drafts, or with the languages.
//
// **invariant:** view is about wiki, and only a page that was read for the wiki shown is
// kept.
type servedList struct {
	view  *servedpage.View
	wiki  *wikifs.WikiFS // that view is for, or is being read for
	state int
	asked int      // counts the readings; only the last one shows
	built int      // the question for the drafts that was asked last before view was there
	heard []func() // the page's own, after a change
	talks []*DraftTalk
}

const (
	listLoading = iota + 1 // the page is being read
	listServed
)

// syncServedDrafts reports whether the plugin's page shows the drafts, and reads it when it
// was not yet for this wiki.
func (p *Page) syncServedDrafts() bool {
	l := &p.servedList
	wanted := p.aside.wanted
	if p.draftRow(wanted) == nil {
		wanted = "" // missWanted says so
	}
	if l.wiki == p.wiki && (l.state != listServed || wanted == "") {
		return l.state == listServed
	}
	if wanted != "" {
		p.aside.wanted = "" // the page shows it first
	}
	if l.view != nil {
		l.view.Close()
	}
	w, asked := p.wiki, l.asked+1
	*l = servedList{wiki: w, state: listLoading, asked: asked}
	var heards []func()
	p.loadServed("draft_list", servedpage.Options{Slots: p.servedSlots(), Params: map[string]any{"draft": string(wanted)},
		Commands: servedpage.Commands{"close": func(servedpage.Args) { p.closePane() }},
		Subscribe: func(channel string, heard func()) func() {
			if channel != "wiki.changed" && channel != "wiki.draft.changed" { // drafts are told of on either
				return func() {}
			}
			heards = append(heards, heard)
			return func() {}
		}}, func(view *servedpage.View) {
		if p.servedList.asked != asked || p.wiki != w {
			view.Close()
			return
		}
		if l.view != nil {
			l.view.Close()
		}
		l.view, l.state, l.built, l.heard = view, listServed, p.draftsAsked, heards
		stamp(p.lookup("wiki-drafts-served").(*inputs.Container), view)
		p.syncDrafts()
	})
	return false
}

// refresh has the page read its lists again, after the answer to question n for the
// drafts, which is asked after every change.
func (l *servedList) refresh(n int) {
	if l.view == nil || n <= l.built {
		return
	}
	for _, fn := range l.heard {
		fn()
	}
	for _, t := range l.talks {
		t.load()
	}
}

// DraftTalk is the discussion of a draft in a page of the plugin's.
type DraftTalk struct {
	*core.BaseWidget
	page   *Page
	ref    files.Ref
	source *inputs.CommentSliceSource
	shown  []wikifs.DraftComment
	closed bool   // its row went
	lost   string // what keep has given back
}

func (p *Page) newDraftTalk(ref files.Ref) *DraftTalk {
	t := &DraftTalk{BaseWidget: core.NewBaseWidget("wiki-draft-talk"), page: p, ref: ref, source: &inputs.CommentSliceSource{}}
	t.SetSelf(t)
	t.Build()
	thread := t.thread()
	thread.SetModes(draftTalkModes)
	thread.SetMentionSupplier(p.mentions)
	thread.SetSource(t.source)
	l, w := &p.servedList, p.wiki
	l.talks = append(l.talks, t)
	t.AddUnmountCancel(func() {
		t.closed = true
		l.talks = slices.DeleteFunc(l.talks, func(o *DraftTalk) bool { return o == t })
		if p.wiki == w && !p.closed { // else the person has left, or is another one
			t.keep(t.typed())
		}
	})
	t.load()
	return t
}

func (t *DraftTalk) thread() *inputs.Discussion {
	return core.FindByID(t, "wiki-draft-talk-thread").(*inputs.Discussion)
}

// typed is the comment that is being written.
func (t *DraftTalk) typed() string {
	in, _ := core.FindByID(t, t.thread().ID()+".composer-text").(*inputs.TextInput)
	if in == nil {
		return ""
	}
	return strings.TrimSpace(in.Text())
}

// keep gives back the text of a comment that was not sent and has no box any more: its row
// goes with the draft.
func (t *DraftTalk) keep(text string) {
	p := t.page
	if text == "" {
		return
	}
	t.lost = strings.TrimPrefix(t.lost+"\n"+text, "\n")
	said := "Your comment on “" + p.draftName(t.ref) + "” was not sent: "
	if p.gone(t.ref) {
		said = "“" + p.draftName(t.ref) + "” is gone, and your comment on it was not sent: "
	}
	p.unsent = append(p.unsent, unsentTopic+string(t.ref))
	p.opts.Notify.Warning(unsentTopic+string(t.ref), said+t.lost)
}

// load reads the comments. Those that are there already stay as they are, and all do when
// the draft is gone.
func (t *DraftTalk) load() {
	p, w := t.page, t.page.wiki
	if p.gone(t.ref) {
		return
	}
	w.DraftComments(t.ref, func(comments []wikifs.DraftComment, err error) {
		if p.wiki != w || errors.Is(err, wikifs.ErrSignedOut) { // they are read when somebody is back
			return
		}
		if p.gone(t.ref) || !slices.Contains(p.servedList.talks, t) {
			return // the draft went while the read was in flight
		}
		if err != nil {
			p.opts.Notify.Error(draftTopic+string(t.ref), "The comments could not be read: "+plain(err))
			return
		}
		if slices.Equal(comments, t.shown) {
			return
		}
		t.shown, t.source.Items = comments, p.commentItems(comments)
		t.source.Reload()
	})
}

// send sends a comment on the draft. What could not be sent is back in the box, or in a
// message when that is gone.
func (t *DraftTalk) send(sub inputs.DiscussionSubmission) {
	p, w := t.page, t.page.wiki
	w.CommentDraft(t.ref, discussion.WriteMentions(sub.Text, sub.Mentions), func(err error) {
		if p.wiki != w {
			return
		}
		if err != nil && p.gone(t.ref) { // the draft went while the comment was on its way
			if t.closed {
				t.keep(sub.Text)
			}
			return
		}
		if err != nil && t.closed {
			t.keep(sub.Text)
			return
		}
		if err != nil {
			t.thread().GiveBack(sub)
			p.opts.Notify.Error(draftTopic+string(t.ref), "Your comment was not sent: "+plain(err))
			return
		}
		t.load()
	})
}
