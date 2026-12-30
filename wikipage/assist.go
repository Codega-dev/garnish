package wikipage

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"

	"example.com/garnish/app/dictation"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/voice"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// The help a writer gets in the toolbar of a page they may edit: a microphone that
// types what they say, a better version of the selected text, and links on the pages it
// names. The last two only suggest: the person accepts or rejects each change.
//
// A button shows only once the server has said that it can work: the microphone needs
// a transcription, the better version a model, and both a grant to use them.

// The labels of the commands, which are what their buttons are known by.
const (
	dictateLabel  = "Dictate"
	improveLabel  = "Improve the selected text"
	autolinkLabel = "Link the pages the selected text names"
)

// The topics of what the page says about them.
const (
	dictateTopic = "wiki-dictate"
	suggestTopic = "wiki-suggest" // an answer takes the place of the one before
)

// newMicrophone is this device's, and canRecord whether it has one. Tests put a
// scripted one here.
var (
	newMicrophone = func() dictation.Recorder { return voice.NewRecorder() }
	canRecord     = voice.Supported
)

// assist is the page's help with writing.
type assist struct {
	p      *Page
	server atomic.Pointer[Binding] // for the transcription, which runs on its own
	// voice has the one microphone, for whichever page is in front.
	voice *dictation.Controller
	// asked says that the server was asked what it has. hears and models are its
	// answer: whether it can write a recording down, and whether it has a model.
	asked, hears, models bool
	// busy are the editors a better version is being written for.
	busy map[*editors.Editor]bool
	// open are the editors of pages that may be edited, with their toolbars.
	open map[*editors.Editor]*editors.EditorToolbar
}

func (a *assist) init(p *Page) {
	a.p, a.busy, a.open = p, map[*editors.Editor]bool{}, map[*editors.Editor]*editors.EditorToolbar{}
	a.voice = dictation.New(dictation.Config{
		Recorder: newMicrophone(),
		RunOnUI:  p.post,
		OnChange: a.heard,
		Transcribe: func(ctx context.Context, wav []byte) (string, error) {
			b := a.server.Load()
			t, err := voice.NewTranscriber(b.Endpoint, b.Token)
			if err != nil {
				return "", err
			}
			out, err := t.Transcribe(ctx, wav)
			return out.Text, err
		},
	})
}

// forget drops what is known of the server, for another one or another person.
func (a *assist) forget(b Binding) {
	a.voice.Cancel()
	a.server.Store(&b)
	a.asked, a.hears, a.models = false, false, false
	a.busy = map[*editors.Editor]bool{}
}

// drop ends a dictation and forgets the editors, which are about to close.
func (a *assist) drop() {
	a.voice.Cancel()
	clear(a.open)
}

// look asks the server, once, what it has, for a person who may edit.
func (a *assist) look() {
	p := a.p
	if a.asked || !p.access.Edit {
		return
	}
	a.asked = true
	w, server := p.wiki, gql.New(p.bind.Endpoint, p.bind.Token)
	go func() {
		raw, err := server.PluginCall(context.Background(), "chat.models", map[string]any{})
		var has struct {
			Models []json.RawMessage `json:"models"`
			Voice  bool              `json:"voice"`
		}
		if err != nil || json.Unmarshal(raw, &has) != nil {
			return // a server without the chat plugin, or a person who may not chat
		}
		p.post(func() {
			if p.wiki != w {
				return
			}
			a.hears, a.models = has.Voice && canRecord(), len(has.Models) > 0
			for _, bar := range a.open {
				a.offer(bar)
			}
		})
	}()
}

// helpWriting gives the editor of a page its commands and the dictation keys.
func (p *Page) helpWriting(m docpage.MarkdownSetup) {
	a := &p.assist
	a.open[m.Editor] = m.Toolbar
	a.offer(m.Toolbar)
	keys := m.Editor.OnKeyDown
	m.Editor.OnKeyDown = func(ev *core.KeyEvent) {
		if a.key(ev, func() dictation.Target { return a.caret(m.Editor) }) {
			return
		}
		if keys != nil {
			keys(ev)
		}
	}
}

// offer puts the commands that can work into a toolbar, after the page's own.
func (a *assist) offer(bar *editors.EditorToolbar) {
	mine := []string{dictateLabel, improveLabel, autolinkLabel}
	bar.PrefixCommands = slices.DeleteFunc(bar.PrefixCommands, func(c editors.Command) bool { return slices.Contains(mine, c.Label) })
	selected := func(e *editors.Editor) bool { return !e.Selection.IsCollapsed() }
	if a.hears {
		bar.PrefixCommands = append(bar.PrefixCommands, editors.Command{
			Label: dictateLabel, Icon: "mic", ShortcutKey: dictateKey, ShortcutMods: dictateMods,
			Apply:    func(e *editors.Editor) { a.voice.Toggle(a.caret(e)) },
			IsActive: func(*editors.Editor) bool { return a.voice.State() == dictation.Listening },
			IsEnabled: func(*editors.Editor) bool {
				s := a.voice.State()
				return s == dictation.Idle || s == dictation.Listening
			},
		})
	}
	if a.models && a.p.access.Improve {
		bar.PrefixCommands = append(bar.PrefixCommands, editors.Command{
			Label: improveLabel, Icon: "edit_note", Apply: a.improve,
			IsActive:  func(e *editors.Editor) bool { return a.busy[e] },
			IsEnabled: func(e *editors.Editor) bool { return selected(e) && !a.busy[e] },
		})
	}
	bar.PrefixCommands = append(bar.PrefixCommands, editors.Command{Label: autolinkLabel, Icon: "hub", Apply: a.autolink, IsEnabled: selected})
	bar.Refresh()
}

// The keys that start and stop dictation. Escape ends it without text.
const (
	dictateKey  = core.KeyV
	dictateMods = core.ModPrimary | core.ModShift
)

// key runs the dictation keys, and reports whether ev was one.
func (a *assist) key(ev *core.KeyEvent, target func() dictation.Target) bool {
	switch {
	case ev.Handled || !a.hears:
		return false
	case ev.Key == dictateKey && ev.Modifiers.Matches(dictateMods):
		a.voice.Toggle(target())
	case ev.Key == core.KeyEscape && a.voice.Cancel():
	default:
		return false
	}
	ev.Handled = true
	return true
}

// fieldKey is key for the plain text fields of the page, such as a comment's.
func (a *assist) fieldKey(ev *core.KeyEvent) {
	a.key(ev, func() dictation.Target {
		if f, ok := dispatch.Focused().(*inputs.TextInput); ok && !f.ReadOnlyEffective() {
			return dictation.InField(f)
		}
		a.p.opts.Notify.Info(dictateTopic, "Click into the page or a text field first, then dictate.")
		return nil
	})
}

// caret is the caret of ed for as long as its page is open.
func (a *assist) caret(ed *editors.Editor) dictation.Target {
	return openCaret{dictation.AtCaret(ed), func() bool { return a.open[ed] != nil && a.p.docs.EditorAt(ed.Path) == ed }}
}

type openCaret struct {
	dictation.Target
	open func() bool
}

func (c openCaret) Write(text string) bool {
	if !c.open() {
		c.Cancel()
		return false
	}
	return c.Target.Write(text)
}

// heard tells the person what dictation is doing.
func (a *assist) heard(e dictation.Event) {
	say, stop := a.p.opts.Notify, core.ChordText(dictateKey, dictateMods)
	switch {
	case e.Problem != "":
		say.Warning(dictateTopic, e.Problem)
	case e.State == dictation.Starting:
		say.Progress(dictateTopic, "Opening the microphone. The browser may ask whether you allow it.")
	case e.State == dictation.Listening:
		say.Progress(dictateTopic, "Listening. Press "+stop+" or the microphone to insert the text, Esc to cancel.")
	case e.State == dictation.Working:
		say.Progress(dictateTopic, "Writing down what you said…")
	default:
		say.Clear(dictateTopic)
	}
}

// improve asks for a better version of what is selected in ed.
func (a *assist) improve(ed *editors.Editor) {
	what := a.pick(ed)
	if what.src == "" {
		a.p.opts.Notify.Info(suggestTopic, "Select some text to improve.")
		return
	}
	a.busy[ed] = true
	a.p.opts.Notify.Progress(suggestTopic, "Improving the text…")
	w := a.p.wiki
	w.Improve(what.src, func(better string, err error) {
		if a.p.wiki != w {
			return
		}
		delete(a.busy, ed)
		a.suggest(suggestTopic, what, better, err, "The text is good as it is: no changes suggested.")
	})
}

// autolink asks for links on the pages that the text selected in ed names.
func (a *assist) autolink(ed *editors.Editor) {
	what := a.pick(ed)
	if what.src == "" {
		a.p.opts.Notify.Info(suggestTopic, "Select the text to look for page names in.")
		return
	}
	w := a.p.wiki
	a.p.view.Autolink(ed.Path, what.src, func(linked string, _ int, err error) {
		if a.p.wiki == w {
			a.suggest(suggestTopic, what, linked, err, "The text names no other page by its title.")
		}
	})
}

// picked is a stretch of a page that something is being worked out for. It stays with
// its text while the person goes on writing.
type picked struct {
	ed       *editors.Editor
	from, to *editors.Place
	src      string
}

func (a *assist) pick(ed *editors.Editor) picked {
	if ed.Selection.IsCollapsed() {
		return picked{}
	}
	from, to := ed.Selection.Start(ed.Doc), ed.Selection.End(ed.Doc)
	return picked{ed, ed.Track(from), ed.Track(to), strings.TrimSpace(ed.SourceIn(editors.Range{Anchor: from, Focus: to}))}
}

// suggest puts another version of what was picked into the page as suggestions, and
// says how many there are.
func (a *assist) suggest(topic string, what picked, version string, err error, none string) {
	say := a.p.opts.Notify
	if a.open[what.ed] == nil || a.p.docs.EditorAt(what.ed.Path) != what.ed {
		say.Clear(topic) // the page was closed
		return
	}
	if err != nil {
		say.Warning(topic, "No suggestions: "+plain(err)+".")
		return
	}
	from, there := what.from.Position()
	to, all := what.to.Position()
	at := editors.Range{Anchor: from, Focus: to}
	if !there || !all || strings.TrimSpace(what.ed.SourceIn(at)) != what.src {
		say.Warning(topic, "The text was changed in the meantime. Select it and try again.")
		return
	}
	done := what.ed.SuggestReplacement(at, version)
	left := ""
	if done.Skipped > 0 {
		left = " " + count(done.Skipped, "other change") + " could not be shown as a suggestion and was left out."
		if done.Skipped > 1 {
			left = strings.Replace(left, " was left", " were left", 1)
		}
	}
	if done.Changes == 0 {
		say.Info(topic, none+left)
		return
	}
	say.Success(topic, count(done.Changes, "suggestion")+" to accept or reject in the page."+left)
}
