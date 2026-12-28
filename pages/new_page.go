package pages

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/omniembed"
	"example.com/garnish/app/pagegen"
	"example.com/garnish/app/pagetemplates"
	"github.com/ricochet2200/glimmer/dialogs"
)

// showNewPageDialog opens the starting-point picker for a new .glimmer.go in
// dir, creates what the user chose, and opens it on the canvas.
//
// Opening the created page is the point: the user has just made a choice about
// what the page should be, and dropping them back at the file tree to go find
// it would throw that away.
// afterCreate, when non-nil, is called with the written path once the page
// exists — the seam a file tree uses to show what was just created.
func (d *Designer) showNewPageDialog(dir string, notifyFn notify.Func, afterCreate func(path string)) {
	d.openNewPageDialog(dir, notifyFn, afterCreate, "")
}

func (d *Designer) openNewPageDialog(dir string, notifyFn notify.Func, afterCreate func(path string), brief string) {
	content := NewNewPageDialog()
	content.SetName(suggestPageStem(dir))
	content.SetBrief(brief)
	// Semantic ranking when a server is configured. No server just means the
	// search box matches on the templates' own words instead — the picker does
	// not depend on omni being up.
	if cfg := appsettings.Load(); cfg.ServerURL != "" {
		content.SetEmbedder(omniembed.New(cfg.ServerURL, cfg.DataToken()))
	}

	modal := newPageModal(content)
	modal.SetParent(d) // anchor so Layout / hit-testing route through the tree

	content.OnCreate = func(ch NewPageChoice) {
		path, bindID, err := d.createPage(dir, ch)
		if err != nil {
			content.setError("Couldn't create the page: " + err.Error())
			return
		}
		modal.Close()
		d.OpenCanvasTab(path)
		if afterCreate != nil {
			afterCreate(path)
		}
		notifyFn.Success("page:"+path, "Created "+filepath.Base(path))

		// "Create + connect data…" carries straight on to binding the widget
		// the template built for that data, so the user does not have to find
		// it and open the gear themselves.
		if ch.Connect && bindID != "" {
			d.openBindingWizard(bindID)
		}
	}
	// "Generate with AI" files the description as a Task and leaves the
	// async half to the ticket: close the picker and say where the work
	// went. Fires on the UI goroutine (the dialog marshals the filing
	// result back), so hiding and reporting here are safe.
	content.OnGenerate = func(req GenerateRequest) {
		modal.Close()
		notifyFn.Success("task:"+req.TaskID, "Filed task "+req.TaskID+" — "+req.Scope+"/"+req.Skill)
	}
	content.OnCancel = modal.Close

	w, h := pickerBounds(d)
	modal.Show(w, h)
}

// newPageModal frames the picker in its modal.
//
// The width settings are the whole reason this is a function: Dialog sizes
// itself to what its content asks for, capped by MaxWidth, and the picker's
// cards are a fixed 280px wide. Under Dialog's default SM cap (600px) the wrap
// layout has room for exactly one column, so the content measures 280 wide and
// the frame shrinks to fit it — a 328px picker showing one card per row. MD
// gives three columns; FullWidth pins the frame to that cap so it does not
// resize under the user as a search narrows the grid.
func newPageModal(content *NewPageDialog) *dialogs.Dialog {
	modal := dialogs.NewDialog("new-page-dialog")
	modal.SetContent(content)
	modal.MaxWidthVariant = dialogs.DialogMaxWidthMD
	modal.FullWidth = true
	return modal
}

// createPage writes the chosen starting point to disk and reports the path
// plus the node a caller should bind first (empty when there is nothing to
// bind).
func (d *Designer) createPage(dir string, ch NewPageChoice) (path, bindID string, err error) {
	typed := strings.TrimSuffix(strings.TrimSpace(ch.Name), docExt)
	if typed == "" {
		return "", "", fmt.Errorf("the page needs a file name")
	}
	// Normalise through the same function the resolver uses, for two reasons.
	// The document's receiver type is derived from the stem, so computing the
	// path from the raw text would write a "TypePage" receiver into
	// "type.glimmer.go" and the page would not read back. And the raw text is
	// whatever was typed into a field — passing "../elsewhere" to filepath.Join
	// writes outside the directory the user picked.
	stem := pagegen.PageStem(typed)
	if stem == "" {
		return "", "", fmt.Errorf("%q has no usable file name in it", typed)
	}
	path = filepath.Join(dir, stem+docExt)
	if err := d.mayWrite(path); err != nil {
		return "", "", err
	}
	if _, statErr := os.Stat(path); statErr == nil {
		return "", "", fmt.Errorf("%s already exists", filepath.Base(path))
	}

	doc, bindID, err := documentFor(ch, stem)
	if err != nil {
		return "", "", err
	}
	if err := gowrite.Save(path, doc, d.registry); err != nil {
		return "", "", err
	}
	return path, bindID, nil
}

// documentFor builds the document a choice stands for, and names the node its
// first data slot feeds.
func documentFor(ch NewPageChoice, stem string) (*models.Document, string, error) {
	switch ch.Kind {
	case NewPageBlankDialog:
		return models.NewDialog(), "", nil

	case NewPageTemplate:
		tmpl, ok := pagetemplates.Get(ch.TemplateID)
		if !ok {
			return nil, "", fmt.Errorf("unknown template %q", ch.TemplateID)
		}
		// A fresh registry mirrors how goread reads one file at a time: the
		// receiver type it registers belongs to this page alone.
		inst, gaps, err := pagetemplates.Instantiate(catalog.New(), tmpl, stem)
		if err != nil {
			return nil, "", err
		}
		// Gaps are advisory by pagegen's contract, and the corpus test holds
		// the built-in templates to zero; a gap here would still leave a page
		// that renders, so it must not block creating one.
		_ = gaps
		return inst.Page.Document, firstBindTarget(inst), nil

	default:
		return models.New(), "", nil
	}
}

// firstBindTarget picks the node the binding step should start on: the first
// slot's rows widget, since that is what a record pane on the same page scopes
// itself by.
func firstBindTarget(inst *pagetemplates.Instance) string {
	if inst == nil {
		return ""
	}
	for _, sb := range inst.Slots {
		for _, t := range sb.Targets {
			if t.Scope == pagegen.BindRows {
				return t.NodeID
			}
		}
	}
	for _, sb := range inst.Slots {
		if len(sb.Targets) > 0 {
			return sb.Targets[0].NodeID
		}
	}
	return ""
}

// suggestPageStem proposes a conflict-free file name so the user can overtype
// rather than invent one.
//
// Candidates go through PageStem before being offered, because that is what
// createPage will write them as. Suggesting "untitled-2" while creating
// "untitled_2" is wrong twice over: the file appears under a name the user was
// never shown, and the free-name check tested a path nothing writes to — so a
// suggestion could collide with an existing page and only fail at Create.
func suggestPageStem(dir string) string {
	free := func(stem string) bool {
		if stem == "" {
			return false
		}
		_, err := os.Stat(filepath.Join(dir, stem+docExt))
		return os.IsNotExist(err)
	}
	const base = "untitled"
	if stem := pagegen.PageStem(base); free(stem) {
		return stem
	}
	for i := 2; i < 1000; i++ {
		if stem := pagegen.PageStem(fmt.Sprintf("%s_%d", base, i)); free(stem) {
			return stem
		}
	}
	return pagegen.PageStem(base)
}
