package wikipage

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file is wikipage's own version of the plugin's three screens, for a host
// that cannot draw the plugin's. They have the ids, columns and commands of
// omni's plugins/wiki/pages, so the page treats both alike.

// detail is what the three share: the commands their buttons run.
type detail struct {
	*core.BaseWidget
	commands map[string]func()
}

func (d *detail) run(command string) {
	if fn := d.commands[command]; fn != nil {
		fn()
	}
}

func text(row map[string]any, key string) string {
	s, _ := row[key].(string)
	return strings.TrimSpace(s)
}

func (d *detail) set(w core.Widget, id, s, none string) {
	if s == "" {
		s = none
	}
	if l, ok := core.FindByID(w, id).(*inputs.Label); ok {
		l.SetText(s)
		l.SetVisible(s != "")
	}
}

// DraftDetail shows one draft: its people and times, pages, errors and
// comments, with Publish and Discard.
type DraftDetail struct{ detail }

func newDraftDetail(commands map[string]func()) ServedView {
	d := &DraftDetail{detail{core.NewBaseWidget("wiki-draft-detail"), commands}}
	d.SetSelf(d)
	d.Build()
	return d
}

// SetRow implements ServedView with a wiki.draft.details answer.
func (d *DraftDetail) SetRow(row map[string]any) {
	d.set(d, "wiki-drafts-name", text(row, "name"), "")
	who := []string{}
	for _, part := range []struct{ before, key string }{
		{"Made by ", "creator"}, {"assigned to ", "assignee"}, {"created ", "created"}, {"last changed ", "updated"},
	} {
		s := text(row, part.key+"_name") // of the people, from a plugin that says it
		if s == "" {
			s = text(row, part.key)
		}
		if s != "" {
			who = append(who, part.before+s)
		}
	}
	d.set(d, "wiki-drafts-who", strings.Join(who, ", "), "")
	d.set(d, "wiki-drafts-pages", text(row, "pages"), "No pages changed yet")
	d.set(d, "wiki-drafts-check-error", text(row, "error"), "")
	d.set(d, "wiki-drafts-comments", text(row, "comments_text"), "No comments")
}

// HistoryDetail shows one saved version: its message and what it changed.
type HistoryDetail struct{ detail }

func newHistoryDetail(commands map[string]func()) ServedView {
	d := &HistoryDetail{detail{core.NewBaseWidget("wiki-history-detail"), commands}}
	d.SetSelf(d)
	d.Build()
	return d
}

// SetRow implements ServedView with one entry of wiki.history.
func (d *HistoryDetail) SetRow(row map[string]any) {
	d.set(d, "wiki-history-message", text(row, "message"), "")
	if ed, ok := core.FindByID(d, "wiki-history-diff").(*editors.Editor); ok {
		ed.SetFlavor(editors.PlainTextFlavor{})
		s := text(row, "diff")
		if s == "" {
			s = "This version changed nothing on this page."
		}
		ed.Reload(s)
	}
}

// SignaturesDetail shows who must sign a draft, who has and who is waited for,
// with Sign, Withdraw and Ask for signatures. It only carries the buttons.
type SignaturesDetail struct{ detail }

func newSignaturesDetail(commands map[string]func()) ServedView {
	d := &SignaturesDetail{detail{core.NewBaseWidget("wiki-signatures-detail"), commands}}
	d.SetSelf(d)
	d.Build()
	return d
}

// SetRow implements ServedView with a wiki.signatures.state answer.
func (d *SignaturesDetail) SetRow(row map[string]any) {
	d.set(d, "wiki-signatures-status", text(row, "status_text"), "")
	d.set(d, "wiki-signatures-signers", text(row, "signers_text"), "Nobody")
	d.set(d, "wiki-signatures-signed", text(row, "signed_text"), "Nobody yet")
	d.set(d, "wiki-signatures-waiting", text(row, "waiting_text"), "Nobody")
	if in, ok := core.FindByID(d, "wiki-signatures-title").(*inputs.TextInput); ok && strings.TrimSpace(in.Text()) == "" {
		in.SetText(text(row, "last_title"))
	}
}
