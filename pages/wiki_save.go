package pages

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Wiki edit-save roundtrip: the viewer's dirty tracking drives a Save
// button, and OnSave persists the current slug through the wiki plugin.
//
// **invariant:** MarkSaved is called only after the bytes land (scripted
// file write or a clean plugin reply); a failed save keeps the editor
// dirty, so no edit is ever silently dropped.

// wikiSaveEnv names the wiki save flow's own scripted override: when set,
// the page body is written to that path instead of through the plugin.
const wikiSaveEnv = "GARNISH_WIKI_SAVE"

// wireWikiSave connects the viewer's dirty tracking to persistence. Call
// once the viewer exists (Wire, after the flavor and link wiring).
func (w *Wiki) wireWikiSave(editor *editors.Editor) {
	if editor == nil {
		return
	}
	editor.OnSave = w.persistWikiPage
	editor.SubscribeDirtyChanged(func(dirty bool) { w.refreshWikiSaveUI(dirty) })
	w.ensureWikiSaveUI()
	// Sync the initial state: edits made before the wiring still count.
	w.refreshWikiSaveUI(editor.IsDirty())
}

// viewerEditor returns the wiki body editor, or nil on a bare tree.
func (w *Wiki) viewerEditor() *editors.Editor {
	if w == nil {
		return nil
	}
	ed, _ := core.FindByID(w, "wiki-viewer").(*editors.Editor)
	return ed
}

// wikiBar returns the toolbar above the viewer, creating it on first use.
// Both the PDF export and the save button share it, so install order never
// matters.
func (w *Wiki) wikiBar() *inputs.Container {
	if w == nil {
		return nil
	}
	if raw := core.FindByID(w, "wiki-pdfbar"); raw != nil {
		bar, _ := raw.(*inputs.Container)
		return bar
	}
	hostRaw := core.FindByID(w, "Container1")
	host, ok := hostRaw.(*inputs.Container)
	if !ok || host == nil {
		return nil
	}
	bar := inputs.NewContainer("wiki-pdfbar")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-16
	host.InsertChild(bar, 0)
	return bar
}

// wikiStatusLabel returns the shared toolbar status label, creating it on
// first use as the bar's last child.
func (w *Wiki) wikiStatusLabel(bar *inputs.Container) *inputs.Label {
	if l, ok := core.FindByID(w, "wiki-pdf-status").(*inputs.Label); ok && l != nil {
		return l
	}
	if bar == nil {
		return nil
	}
	l := inputs.NewLabel("wiki-pdf-status", "")
	l.Typography = theme.UITextStyleCaption
	l.SetStretch(1, 0)
	// hand-compose: dynamic programmatic widget has no .glimmer.go by design 2026-09-16
	bar.AddChild(l)
	return l
}

// ensureWikiSaveUI installs the Save button at the head of the shared bar.
func (w *Wiki) ensureWikiSaveUI() {
	bar := w.wikiBar()
	if bar == nil {
		return
	}
	if core.FindByID(w, "wiki-save") != nil {
		return
	}
	save := inputs.NewButton("wiki-save", "Save")
	save.SetVariant(theme.ButtonText)
	save.SetEnabled(false)
	save.SubscribeClicked(func() { w.requestWikiSave() })
	// hand-compose: dynamic programmatic toolbar button, installed once by whoever arrives first 2026-09-16
	bar.InsertChild(save, 0)
	w.wikiStatusLabel(bar)
}

// refreshWikiSaveUI follows the dirty flag: the button is live only with
// unsaved edits, and fresh edits announce themselves in the status line.
func (w *Wiki) refreshWikiSaveUI(dirty bool) {
	if raw := core.FindByID(w, "wiki-save"); raw != nil {
		if b, ok := raw.(*inputs.Button); ok && b != nil {
			b.SetEnabled(dirty)
		}
	}
	if dirty {
		w.setWikiPDFStatus("Unsaved changes.")
	}
}

// requestWikiSave invokes OnSave when there is something to save.
func (w *Wiki) requestWikiSave() {
	ed := w.viewerEditor()
	if ed == nil || !ed.IsDirty() || ed.OnSave == nil {
		return
	}
	ed.OnSave(ed.Path, ed.Source())
}

// persistWikiPage is the editor.OnSave callback: it saves the current
// slug's body, then clears the dirty flag only on success.
func (w *Wiki) persistWikiPage(_, src string) {
	ed := w.viewerEditor()
	slug := strings.TrimSpace(w.curSlug)
	if slug == "" {
		w.setWikiPDFStatus("Nothing to save.")
		return
	}
	if path := strings.TrimSpace(os.Getenv(wikiSaveEnv)); path != "" {
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			w.setWikiPDFStatus("Couldn't save: " + err.Error())
			return
		}
		if ed != nil {
			ed.MarkSaved()
		}
		w.setWikiPDFStatus("Saved " + slug + ".")
		return
	}
	if w.client == nil {
		w.setWikiPDFStatus("Wiki unavailable — not connected.")
		return
	}
	// Ride the draft: the first save forks one off default and answers
	// its id, and every later save names it so edits accumulate in one
	// draft instead of forking one per save.
	w.client.callAsync("wiki.save", map[string]any{"slug": slug, "body": src, "draft": w.worktree}, func(raw []byte, err error) {
		if err != nil {
			w.setWikiPDFStatus("Couldn't save: " + err.Error())
			return
		}
		var resp struct {
			Draft string `json:"draft"`
		}
		if json.Unmarshal(raw, &resp) == nil && resp.Draft != "" {
			w.worktree = resp.Draft
		}
		if ed != nil {
			ed.MarkSaved()
		}
		if w.worktree != "" {
			w.setWikiPDFStatus("Saved " + slug + " to draft " + w.worktree + ".")
		} else {
			w.setWikiPDFStatus("Saved " + slug + ".")
		}
	})
}
