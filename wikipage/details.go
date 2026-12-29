package wikipage

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// This file is wikipage's own version of the plugin's history and signatures screens,
// for a host that cannot draw the plugin's. They have the ids, columns and commands of
// omni's plugins/wiki/pages, so the page treats both alike. The drafts screen's is part
// of DraftRow.

// detail is what the two share: the commands their buttons run.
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

// setText fills a label of w, or hides it when there is neither s nor none.
func setText(w core.Widget, id, s, none string) {
	if s == "" {
		s = none
	}
	if l, ok := core.FindByID(w, id).(*inputs.Label); ok {
		l.SetText(s)
		l.SetVisible(s != "")
	}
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
	setText(d, "wiki-history-message", text(row, "message"), "")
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
	setText(d, "wiki-signatures-status", text(row, "status_text"), "")
	setText(d, "wiki-signatures-signers", text(row, "signers_text"), "Nobody")
	setText(d, "wiki-signatures-signed", text(row, "signed_text"), "Nobody yet")
	setText(d, "wiki-signatures-waiting", text(row, "waiting_text"), "Nobody")
	if in, ok := core.FindByID(d, "wiki-signatures-title").(*inputs.TextInput); ok && strings.TrimSpace(in.Text()) == "" {
		in.SetText(text(row, "last_title"))
	}
}
