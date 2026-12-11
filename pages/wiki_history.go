package pages

import (
	"encoding/json"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Wiki history dialog: a host-owned commit list beside the plugin-served
// detail (message label plus diff editor). The log arrives whole —
// wiki.history answers entries with their diffs — so selection pushes
// from memory with no second fetch.
//
// **invariant:** commits is the single source of pushed rows: selection
// resolves the sha there, never in the tree.
type wikiHistory struct {
	wiki    *Wiki
	modal   *dialogs.Dialog
	tree    *inputs.Tree
	view    *cards.GlimmerView
	reg     *catalog.Registry
	commits []historyEntry
	// scope is the served detail's sealed command scope. The history view
	// registers no commands — it only needs the seal, so a served wire
	// can never reach past the view — rebuilt on every mount.
	scope   *views.Scope
	nodeSha map[*inputs.TreeNode]string
	mounted bool
	pending string
}

type historyEntry struct {
	sha     string
	date    string
	message string
	diff    string
}

// ensureHistoryButton installs the History button before the status label.
func (w *Wiki) ensureHistoryButton() {
	bar := w.wikiBar()
	if bar == nil || core.FindByID(w, "wiki-history") != nil {
		return
	}
	btn := inputs.NewButton("wiki-history", "History")
	btn.SetVariant(theme.ButtonText)
	btn.SubscribeClicked(func() { w.openHistory() })
	kids := bar.Children()
	at := len(kids)
	if at > 0 {
		at-- // status label stays last
	}
	// hand-compose: dynamic programmatic toolbar button, installed once by whoever arrives first 2026-09-16
	bar.InsertChild(btn, at)
	w.wikiStatusLabel(bar)
}

// openHistory shows the current page's log. Without an open page there is
// nothing to log.
func (w *Wiki) openHistory() {
	if strings.TrimSpace(w.curSlug) == "" {
		w.setWikiPDFStatus("Open a page first.")
		return
	}
	if w.client == nil {
		w.setWikiPDFStatus("Wiki unavailable — not connected.")
		return
	}
	h := w.historyState()
	h.modal.SetParent(w)
	wid, hei := pickerBounds(w)
	h.modal.Show(wid, hei)
	h.refresh()
}

// historyState builds the dialog content once.
func (w *Wiki) historyState() *wikiHistory {
	if w.historyDlg != nil {
		return w.historyDlg
	}
	h := &wikiHistory{wiki: w}
	h.reg = catalog.New()
	projectwidgets.RegisterAll(h.reg)

	root := cards.NewWikiDialogRoot("wiki-history-root")
	h.tree = root.Tree
	h.view = root.View
	h.tree.SubscribeSelectionChanged(func(n *inputs.TreeNode) { h.selectNode(n) })

	h.modal = dialogs.NewDialog("wiki-history-dialog")
	h.modal.Title = "History"
	h.modal.SetContent(root)
	w.historyDlg = h
	return h
}

// refresh loads the current page's log and selects the newest commit.
func (h *wikiHistory) refresh() {
	h.ensureDetail()
	h.wiki.client.callAsync("wiki.history", map[string]any{"slug": h.wiki.curSlug}, func(raw []byte, err error) {
		if err != nil {
			h.view.SetNotice("Couldn't load history: " + err.Error())
			return
		}
		var resp struct {
			History []struct {
				Sha     string `json:"sha"`
				Date    string `json:"date"`
				Message string `json:"message"`
				Diff    string `json:"diff"`
			} `json:"history"`
		}
		if json.Unmarshal(raw, &resp) != nil {
			return
		}
		h.nodeSha = map[*inputs.TreeNode]string{}
		h.commits = h.commits[:0]
		root := &inputs.TreeNode{Label: "root", Expanded: true}
		for _, c := range resp.History {
			h.commits = append(h.commits, historyEntry{sha: c.Sha, date: c.Date, message: c.Message, diff: c.Diff})
			n := &inputs.TreeNode{Label: commitLabel(c.Sha, c.Message, c.Date)}
			h.nodeSha[n] = c.Sha
			root.Children = append(root.Children, n)
		}
		h.tree.SetRoot(root)
		if len(root.Children) > 0 {
			h.tree.Select(root.Children[0])
		} else {
			h.view.SetRow(nil)
		}
	})
}

// commitLabel is one log row: message plus short sha for identity.
func commitLabel(sha, message, _ string) string {
	short := sha
	if len(short) > 7 {
		short = short[:7]
	}
	if strings.TrimSpace(message) == "" {
		return short
	}
	return message + " (" + short + ")"
}

// ensureDetail mounts the served history view once.
func (h *wikiHistory) ensureDetail() {
	h.wiki.viewDoc("history", func(doc *views.Doc) {
		if h.scope != nil {
			h.scope.Close()
		}
		// The history view registers no commands — it only needs the
		// seal, so a served wire can never reach past the view.
		h.scope = views.NewScope(viewCommands(h.wiki), h.view)
		h.view.SetViewDoc(doc, h.reg, h.scope)
		h.mounted = true
		if h.pending != "" {
			h.pushRow(h.pending)
		}
	}, h.view.SetNotice)
}

// selectNode pushes the selected commit's row, remembering it when the
// detail is still loading (same drain contract as drafts).
func (h *wikiHistory) selectNode(n *inputs.TreeNode) {
	if n == nil {
		return
	}
	sha := h.nodeSha[n]
	if sha == "" {
		return
	}
	h.pending = sha
	if !h.mounted {
		return
	}
	h.pushRow(sha)
}

func (h *wikiHistory) nodeFor(sha string) *inputs.TreeNode {
	for n, s := range h.nodeSha {
		if s == sha {
			return n
		}
	}
	return nil
}

// pushRow fills the served detail from the fetched log.
func (h *wikiHistory) pushRow(sha string) {
	for _, c := range h.commits {
		if c.sha != sha {
			continue
		}
		msg := c.message
		if strings.TrimSpace(c.date) != "" {
			msg += "\n" + c.date
		}
		h.pending = ""
		h.view.SetRow(map[string]any{"message": msg, "diff": c.diff})
		return
	}
}
