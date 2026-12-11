package pages

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// Wiki drafts dialog: a host-owned draft list beside the folder-served
// detail panel. The wiki folder owns the detail layout
// (drafts.glimmer.go); garnish owns the list, row pumping, and the
// publish/discard commands — the same split as the tickets page.
//
// **invariant:** selected is the single source of the detail view and the
// command target: every select pushes exactly one row, and commands read
// only selected, never the tree.
type wikiDrafts struct {
	wiki  *Wiki
	modal *dialogs.Dialog
	tree  *inputs.Tree
	view  *cards.GlimmerView
	reg   *catalog.Registry
	// scope is the served detail's sealed command scope, bound when the
	// detail mounts and closed never — the dialog lives with the page.
	scope     *views.Scope
	nodeID    map[*inputs.TreeNode]string
	names     map[string]string
	selected  string
	described bool
	mounted   bool
	pending   string
}

// ensureDraftsButton installs the Drafts button before the status label.
func (w *Wiki) ensureDraftsButton() {
	bar := w.wikiBar()
	if bar == nil || core.FindByID(w, "wiki-drafts") != nil {
		return
	}
	btn := inputs.NewButton("wiki-drafts", "Drafts")
	btn.SetVariant(theme.ButtonText)
	btn.SubscribeClicked(func() { w.openDrafts() })
	kids := bar.Children()
	at := len(kids)
	if at > 0 {
		at-- // status label stays last
	}
	// hand-compose: dynamic programmatic toolbar button, installed once by whoever arrives first 2026-09-16
	bar.InsertChild(btn, at)
	w.wikiStatusLabel(bar)
}

// openDrafts builds the dialog on first use, then shows it and refreshes.
func (w *Wiki) openDrafts() {
	if w.client == nil {
		w.setWikiPDFStatus("Wiki unavailable — not connected.")
		return
	}
	d := w.draftsState()
	d.modal.SetParent(w)
	wid, hei := pickerBounds(w)
	d.modal.Show(wid, hei)
	d.refreshList()
}

// draftsState builds the dialog content once: list tree plus served detail.
func (w *Wiki) draftsState() *wikiDrafts {
	if w.drafts != nil {
		return w.drafts
	}
	d := &wikiDrafts{wiki: w}
	d.reg = catalog.New()
	projectwidgets.RegisterAll(d.reg)

	root := cards.NewWikiDialogRoot("wiki-drafts-root")
	d.tree = root.Tree
	d.view = root.View
	d.tree.SubscribeSelectionChanged(func(n *inputs.TreeNode) { d.selectNode(n) })

	d.modal = dialogs.NewDialog("wiki-drafts-dialog")
	d.modal.Title = "Drafts"
	d.modal.SetContent(root)
	w.drafts = d
	return d
}

// refreshList reloads the draft list and reselects the save target when it
// survives, so publishing one draft never loses another in progress.
func (d *wikiDrafts) refreshList() {
	d.wiki.client.callAsync("wiki.drafts.list", nil, func(raw []byte, err error) {
		if err != nil {
			d.view.SetNotice("Couldn't list drafts: " + err.Error())
			return
		}
		var resp struct {
			Drafts []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"drafts"`
		}
		if json.Unmarshal(raw, &resp) != nil {
			return
		}
		d.nodeID = map[*inputs.TreeNode]string{}
		d.names = map[string]string{}
		root := &inputs.TreeNode{Label: "root", Expanded: true}
		for _, dr := range resp.Drafts {
			n := &inputs.TreeNode{Label: dr.Name}
			d.nodeID[n] = dr.ID
			d.names[dr.ID] = dr.Name
			root.Children = append(root.Children, n)
		}
		d.tree.SetRoot(root)
		d.ensureDetail()
		if id := d.wiki.worktree; id != "" {
			if n := d.nodeFor(id); n != nil {
				d.tree.Select(n)
				return
			}
		}
		if len(root.Children) > 0 {
			d.tree.Select(root.Children[0])
		} else {
			d.view.SetRow(nil)
			d.selected = ""
		}
	})
}

// viewDoc loads one wiki view kind, validates it, and hands the doc
// over. The folder serves kinds where one is configured; otherwise the
// live plugin is asked over "wiki.views.describe" (the path a
// browser/WASM build always takes). Unknown kinds and failures report
// through onErr.
func (w *Wiki) viewDoc(kind string, onDoc func(*views.Doc), onErr func(string)) {
	if dir := pluginDir("wiki"); dir != "" {
		raw, err := os.ReadFile(filepath.Join(dir, kind+".glimmer.go"))
		if err != nil {
			onErr("Couldn't load " + kind + " view: " + err.Error())
			return
		}
		doc, reasons := docFromViewSource(kind+".glimmer.go", raw)
		if len(reasons) > 0 {
			onErr("Couldn't load " + kind + " view: " + strings.Join(reasons, "; "))
			return
		}
		onDoc(doc)
		return
	}
	if w.client == nil {
		onErr("Wiki unavailable — not connected.")
		return
	}
	w.client.callAsync("wiki.views.describe", nil, func(raw []byte, err error) {
		if err != nil {
			onErr("Couldn't load " + kind + " view: " + err.Error())
			return
		}
		w.decodeDescribed(kind, raw, onDoc, onErr)
	})
}

// decodeDescribed hands one wiki view kind from a describe envelope over.
func (w *Wiki) decodeDescribed(kind string, raw []byte, onDoc func(*views.Doc), onErr func(string)) {
	type entry struct {
		Kind   string `json:"kind"`
		Source string `json:"source"`
	}
	var resp struct {
		Views []entry `json:"views"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		onErr("Couldn't load " + kind + " view: bad describe envelope")
		return
	}
	{
		for _, p := range resp.Views {
			if p.Kind != kind || p.Source == "" {
				continue
			}
			doc, reasons := docFromViewSource(kind+".glimmer.go", []byte(p.Source))
			if len(reasons) > 0 {
				onErr("Couldn't load " + kind + " view: bad source")
				return
			}
			if reasons := views.ValidateDoc(doc); len(reasons) > 0 {
				onErr("Couldn't load " + kind + " view: " + strings.Join(reasons, "; "))
				return
			}
			onDoc(doc)
			return
		}
		onErr("Wiki does not serve a " + kind + " view.")
	}
}

// ensureDetail mounts the served drafts view once; failures leave the
// notice instead of an empty view.
func (d *wikiDrafts) ensureDetail() {
	if d.described {
		return
	}
	d.described = true
	d.wiki.viewDoc("drafts", func(doc *views.Doc) {
		if d.scope != nil {
			d.scope.Close()
		}
		// The drafts detail keeps exactly the commands it registered
		// before — publish and discard, no proxy fallback — sealed at
		// the detail view so a served wire reaches nothing outside it.
		d.scope = views.NewScope(viewCommands(d.wiki), d.view)
		d.scope.Bind("draft.publish", func([]any) { d.publishSelected() })
		d.scope.Bind("draft.discard", func([]any) { d.discardSelected() })
		d.view.SetViewDoc(doc, d.reg, d.scope)
		d.mounted = true
		// A selection made while the detail was still loading drops
		// its row (no scopes to push into) — drain it now.
		if d.pending != "" {
			d.fetchRow(d.pending)
		}
	}, d.view.SetNotice)
}

// selectNode pushes the selected draft's row into the served detail. A
// selection that lands before the detail mounts is remembered and drained
// on mount instead of dropping its row.
func (d *wikiDrafts) selectNode(n *inputs.TreeNode) {
	if n == nil {
		return
	}
	id := d.nodeID[n]
	if id == "" {
		return
	}
	d.selected = id
	d.pending = id
	if !d.mounted {
		return
	}
	d.fetchRow(id)
}

// fetchRow loads a draft's touched pages and pushes its row, unless a
// newer selection has superseded it while the fetch was in flight.
func (d *wikiDrafts) fetchRow(id string) {
	d.wiki.client.callAsync("wiki.draft.pages", map[string]any{"draft": id}, func(raw []byte, err error) {
		if err != nil {
			d.view.SetNotice("Couldn't load draft pages: " + err.Error())
			return
		}
		if d.selected != id {
			return
		}
		var resp struct {
			Pages []string `json:"pages"`
		}
		if json.Unmarshal(raw, &resp) != nil {
			return
		}
		d.pending = ""
		d.view.SetRow(map[string]any{
			"id":    id,
			"name":  d.names[id],
			"pages": strings.Join(resp.Pages, ", "),
		})
	})
}

// publishSelected merges the selected draft, then clears a save target
// that just landed and reloads everything behind it.
func (d *wikiDrafts) publishSelected() {
	id := d.selected
	if id == "" {
		return
	}
	d.wiki.client.callAsync("wiki.draft.publish", map[string]any{"draft": id}, func(_ []byte, err error) {
		if err != nil {
			d.view.SetNotice("Couldn't publish: " + err.Error())
			return
		}
		if d.wiki.worktree == id {
			d.wiki.worktree = ""
		}
		d.view.SetNotice("Published " + d.names[id] + ".")
		d.wiki.reloadWikiTree()
		d.refreshList()
	})
}

// discardSelected deletes the selected draft without merging.
func (d *wikiDrafts) discardSelected() {
	id := d.selected
	if id == "" {
		return
	}
	d.wiki.client.callAsync("wiki.draft.discard", map[string]any{"draft": id}, func(_ []byte, err error) {
		if err != nil {
			d.view.SetNotice("Couldn't discard: " + err.Error())
			return
		}
		if d.wiki.worktree == id {
			d.wiki.worktree = ""
		}
		d.view.SetNotice("Discarded " + d.names[id] + ".")
		d.refreshList()
	})
}

func (d *wikiDrafts) nodeFor(id string) *inputs.TreeNode {
	for n, did := range d.nodeID {
		if did == id {
			return n
		}
	}
	return nil
}

// reloadWikiTree reloads the sidebar after a publish moved pages.
func (w *Wiki) reloadWikiTree() {
	treeRaw := core.FindByID(w, "wikiTree")
	editor := w.viewerEditor()
	tree, ok := treeRaw.(*inputs.Tree)
	if !ok || tree == nil || editor == nil {
		return
	}
	w.loadTree(tree, editor)
}
