package pages

import (
	"context"
	"fmt"
	"os"
	"time"

	"example.com/garnish/app/bugfeed"
	"example.com/garnish/app/checkout"
	"example.com/garnish/app/mutantoverlay"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"

	"example.com/garnish/cards"
)

// Mutants mode lists mci's review-mutant tickets instead of training rows:
// the spec of each deliberate defect, staged on demand for a live preview
// rebuild. Decisions (keep/relabel/drop) are training judgments and have no
// meaning here, so they hide while this mode is active.
//
// **invariant:** staging verifies the base hash before writing and revert
// verifies the marker before removing — this mode never writes a file the
// ticket's spec did not derive, and never removes one it did not stage.
const reviewFilterMutants = "mutants"

// isMutants reports whether the queue is showing mutant tickets.
func (r *Models) isMutants() bool { return r.filter == reviewFilterMutants }

// wireMutants extends the filter picker with the mutants entry. The
// Preview / Stop-preview buttons are rebuilt per mode in the panel action
// group (setMutantActionsVisible via SetActions).
func (r *Models) wireMutants() {
	if combo, ok := core.FindByID(r, "review-filter").(*inputs.ComboBox); ok {
		opts := combo.Options()
		found := false
		for _, o := range opts {
			if o == reviewFilterMutants {
				found = true
			}
		}
		if !found {
			combo.SetOptions(append(opts, reviewFilterMutants))
		}
	}
}

// loadMutants fetches the mutant tickets and the staged set, then paints.
func (r *Models) loadMutants() {
	r.setStatus("loading mutants…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		muts, err := bugfeed.Mutants(ctx, bugfeed.FromAppSettings())
		r.post(func() {
			if err != nil {
				r.setStatus("mutants failed: " + err.Error())
				return
			}
			r.mutants = muts
			r.staged = r.stagedForPreview()
			r.at = 0
			r.renderMutantQueue()
			r.renderMutantCard()
		})
	}()
}

// stagedForPreview is the set of mutant files currently on disk. A resolve
// failure reads as empty rather than failing the queue — staging state is
// advisory; the overlay package re-verifies on every write and remove.
func (r *Models) stagedForPreview() map[string]bool {
	out := map[string]bool{}
	roots, err := checkout.Roots()
	if err != nil {
		return out
	}
	for _, m := range r.mutants {
		root := roots[m.Repo]
		if root == "" {
			root = roots["glimmer"]
		}
		if root == "" {
			continue
		}
		present, err := mutantoverlay.Present(root)
		if err != nil {
			return out
		}
		for _, p := range present {
			out[p] = true
		}
		break
	}
	return out
}

// renderMutantQueue rebuilds the queue rows from the mutant tickets,
// sharing the selection machinery (nodes/at) with the training queue.
func (r *Models) renderMutantQueue() {
	tree, ok := core.FindByID(r, "review-queue").(*inputs.Tree)
	if !ok {
		return
	}
	root := &inputs.TreeNode{Label: "mutants", Expanded: true}
	r.nodes = r.nodes[:0]
	for _, m := range r.mutants {
		state := m.State
		if r.staged[m.MutantFile] {
			state += " · staged"
		}
		n := &inputs.TreeNode{
			Label:  shortMutantTitle(m),
			Detail: m.Operator + " · " + m.Component,
			Texts:  []string{"", state, m.MutantType},
		}
		root.Children = append(root.Children, n)
		r.nodes = append(r.nodes, n)
	}
	tree.SetRoot(root)
	r.setMutantActionsVisible(true)
	if lbl, ok := core.FindByID(r, "review-progress").(*inputs.Label); ok {
		if len(r.mutants) == 0 {
			lbl.SetText("no mutants awaiting preview")
		} else {
			lbl.SetText(fmt.Sprintf("mutant %d of %d", r.at+1, len(r.mutants)))
		}
	}
}

// renderMutantCard paints the current ticket's spec: what the defect is,
// what base it was derived from, and whether it is staged.
func (r *Models) renderMutantCard() {
	if len(r.mutants) == 0 {
		r.setFinding("No mutants.", "File them with training mutant-sync.", "")
		r.setHeaders("", "")
		r.setCaptions("", "")
		r.setLiveVisible(false)
		r.setImages(nil)
		return
	}
	m := r.mutants[r.at]
	staged := r.staged[m.MutantFile]
	vote := "base " + shortBaseRef(m.BaseRef) + " · " + m.State
	if staged {
		vote += " · STAGED — rebuild to view, Stop preview to remove"
	} else if m.MutantSrc == "" {
		vote += " · no payload yet (mci backfill pending)"
	}
	r.setFinding(
		trimText(fmt.Sprintf("[%s/%s] %s", m.Component, m.Operator, m.Title), 300),
		trimText(fmt.Sprintf("replaces %q with %q in %s", m.Old, m.New, m.MutantFile), 450),
		vote,
	)
	r.setHeaders("", "")
	r.setCaptions("", "")
	r.setLiveVisible(false)
	r.setImages(nil)
	r.setStatus("")
	if lbl, ok := core.FindByID(r, "review-progress").(*inputs.Label); ok {
		lbl.SetText(fmt.Sprintf("mutant %d of %d", r.at+1, len(r.mutants)))
	}
}

// previewMutant stages the current ticket and asks for the restart that
// compiles it in. The dialog names the base the ticket was derived from so
// a stale stage is visible before the rebuild, not after.
func (r *Models) previewMutant() {
	if !r.isMutants() || len(r.mutants) == 0 {
		return
	}
	m := r.mutants[r.at]
	root, ok := r.mutantRoot(m)
	if !ok {
		r.setStatus("no checkout configured for repo " + m.Repo)
		return
	}
	if err := mutantoverlay.Stage(root, m); err != nil {
		r.setStatus("stage refused: " + err.Error())
		return
	}
	r.staged = r.stagedForPreview()
	r.renderMutantQueue()
	r.renderMutantCard()
	r.restartDialog(
		"Preview "+shortMutantTitle(m)+"?",
		fmt.Sprintf("Staged %s against base %s. Start garnish again to build with the mutant.", m.MutantFile, shortBaseRef(m.BaseRef)),
	)
}

// stopPreviewMutant removes every staged mutant file, then asks for the
// restart that compiles them back out.
func (r *Models) stopPreviewMutant() {
	roots, err := checkout.Roots()
	if err != nil {
		r.setStatus("roots failed: " + err.Error())
		return
	}
	removed := 0
	for _, m := range r.mutants {
		root := roots[m.Repo]
		if root == "" {
			root = roots["glimmer"]
		}
		if root == "" || m.MutantFile == "" {
			continue
		}
		if err := mutantoverlay.Revert(root, m); err != nil {
			r.setStatus("revert refused: " + err.Error())
			return
		}
		removed++
	}
	r.staged = r.stagedForPreview()
	r.renderMutantQueue()
	r.renderMutantCard()
	if removed == 0 {
		r.setStatus("nothing staged")
		return
	}
	r.restartDialog("Stop preview?", "Removed the staged mutant file(s). Start garnish again to build without the mutant.")
}

// mutantRoot resolves the checkout a ticket's repo names.
func (r *Models) mutantRoot(m bugfeed.Mutant) (string, bool) {
	roots, err := checkout.Roots()
	if err != nil {
		return "", false
	}
	if root := roots[m.Repo]; root != "" {
		return root, true
	}
	if root := roots["glimmer"]; root != "" {
		return root, true
	}
	return "", false
}

// quitGarnish exits the process; a test replaces it to observe the code.
var quitGarnish = func(code int) { os.Exit(code) }

// restartDialog confirms quitting so the person can start garnish again to
// build with or without the mutant. Later leaves the staged files for a
// manual rebuild. It fills the declared review-restart-confirm dialog
// (models.glimmer.go) and shows it; the buttons are wired in Build.
func (r *Models) restartDialog(title, body string) *inputs.Button {
	dlg, _ := core.FindByID(r, "review-restart-confirm").(*dialogs.Dialog)
	if dlg == nil {
		return nil
	}
	dlg.Title = title
	if status, ok := core.FindByID(r, "review-restart-status").(*inputs.Label); ok {
		status.SetText(body)
	}
	dlg.SetParent(r)
	w, h := pickerBounds(r)
	dlg.Show(w, h)
	restart, _ := core.FindByID(r, "review-restart-now").(*inputs.Button)
	return restart
}

// restartLater closes the restart dialog, leaving staged files for a manual rebuild.
func (r *Models) restartLater() {
	if dlg, ok := core.FindByID(r, "review-restart-confirm").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// restartNow quits so garnish can be started again to build with or without the mutant.
func (r *Models) restartNow() {
	quitGarnish(0)
}

// setMutantActionsVisible trades the question row for the preview pair
// through the panel when mutants mode is active, and back when it is not.
// Legacy buttons stay hidden in both modes; the marks toggle only makes
// sense with images.
func (r *Models) setMutantActionsVisible(mutants bool) {
	if !mutants {
		r.setTrainingActionsVisible()
		return
	}
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetMutantActions(r.previewMutant, r.stopPreviewMutant, func() { r.move(1) })
		panel.SetMarksVisible(false)
		panel.SetChatVisible(false)
	}
}

func shortMutantTitle(m bugfeed.Mutant) string {
	if m.Component != "" {
		return m.Component + " · " + m.Operator
	}
	return m.Title
}

func shortBaseRef(ref string) string {
	if len(ref) > 8 {
		return ref[:8]
	}
	if ref == "" {
		return "?"
	}
	return ref
}
