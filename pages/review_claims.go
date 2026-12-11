package pages

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/claimfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"

	"example.com/garnish/cards"
)

// The claims corpus: claimlet's text entailment queue (premise/hypothesis)
// beside the visual widget findings. One surface, two corpora — each
// backend stays the source of truth for its own: queue rows, verdicts,
// and stats come from claimlet's API, and decisions go back through it,
// landing live in its <set>.decisions.json for the Claude training loop.
// No format conversion anywhere.
//
// **invariant:** visual judgments never touch claimlet and claim judgments
// never touch review.* — the source on screen owns the decision path.
const (
	reviewSourceVisual = "visual"
	reviewSourceClaims = "claims"
)

// isClaims reports whether the queue shows text claims.
func (r *Models) isClaims() bool { return r.source == reviewSourceClaims }

// wireClaims wires the declared source switch and claim pickers; idempotent.
func (r *Models) wireClaims() {
	if r.claimsWired {
		return
	}
	r.claimsWired = true
	if source, ok := core.FindByID(r, "review-source").(*inputs.ComboBox); ok {
		source.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.source = ev.Value
			r.at = 0
			if r.isClaims() {
				r.setView(modelsViewLabels)
			}
			r.load()
		})
	}
	if claimSet, ok := core.FindByID(r, "review-claim-set").(*inputs.ComboBox); ok {
		claimSet.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.claimSet = ev.Value
			r.at = 0
			r.loadClaims()
		})
	}
	if claimMode, ok := core.FindByID(r, "review-claim-mode").(*inputs.ComboBox); ok {
		claimMode.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.claimMode = ev.Value
			r.at = 0
			r.loadClaims()
		})
	}

	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok && core.FindByID(r, "review-premise") == nil {
		panel.SetPremise("")
		panel.HidePremise()
	}
	// Claim buttons are rebuilt per mode in setClaimActionsVisible via
	// SetActions — nothing to pre-create here.
}

// loadClaims fetches the claim sets (keeping the selection), then the
// queue for the claim set and mode.
func (r *Models) loadClaims() {
	r.setStatus("loading claims…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		sets, err := claimfeed.Sets(ctx, 0)
		r.post(func() {
			if err != nil {
				r.setStatus("claim sets failed: " + err.Error())
				return
			}
			r.claimSets = sets
			names := make([]string, 0, len(sets))
			for _, s := range sets {
				names = append(names, s.Name)
			}
			combo, ok := core.FindByID(r, "review-claim-set").(*inputs.ComboBox)
			if !ok {
				return
			}
			keep := 0
			if len(names) == 0 {
				names = []string{""}
			} else {
				for i, n := range names {
					if n == r.claimSet {
						keep = i
					}
				}
			}
			combo.SetOptions(names)
			combo.SetSelected(keep, true)
			r.claimSet = names[keep]
			r.loadClaimItems()
		})
	}()
}

// loadClaimItems fetches the queue rows for the selected set and mode.
func (r *Models) loadClaimItems() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		q, err := claimfeed.Items(ctx, r.claimSet, 0, orDefault(r.claimMode, claimfeed.ModeMisfits), false, "evidence")
		r.post(func() {
			if err != nil {
				r.setStatus("claims failed: " + err.Error())
				return
			}
			r.claims = q.Items
			r.claimStats = q
			r.at = 0
			r.renderClaimQueue()
			r.renderClaimCard()
		})
	}()
}

// renderClaimQueue rebuilds the queue rows from the claims, sharing the
// selection machinery (nodes/at) with the visual queue.
func (r *Models) renderClaimQueue() {
	tree, ok := core.FindByID(r, "review-queue").(*inputs.Tree)
	if !ok {
		return
	}
	root := &inputs.TreeNode{Label: "claims", Expanded: true}
	r.nodes = r.nodes[:0]
	for _, c := range r.claims {
		conf := ""
		if c.Conf > 0 {
			conf = fmt.Sprintf("%d%%", int(100*c.Conf+0.5))
		}
		n := &inputs.TreeNode{
			Label:  trimText(c.Hypothesis, 80),
			Detail: orDefault(c.Op, "no op") + " · " + orDefault(c.Kind, ""),
			Texts:  []string{"", claimfeed.LabelName(c.Label), conf},
		}
		root.Children = append(root.Children, n)
		r.nodes = append(r.nodes, n)
	}
	tree.SetRoot(root)
	r.setClaimActionsVisible()
	if lbl, ok := core.FindByID(r, "review-progress").(*inputs.Label); ok {
		if len(r.claims) == 0 {
			lbl.SetText("no claims in this queue")
		} else {
			lbl.SetText(fmt.Sprintf("claim %d of %d · %s · %s · %d decided",
				r.at+1, len(r.claims), r.claimSet, orDefault(r.claimMode, claimfeed.ModeMisfits), r.claimStats.Reviewed))
		}
	}
}

// claimRun annotates each row with its position inside its evidence run:
// consecutive rows over the same premise form one run, so the reader sees
// how many claims are left against a passage just read.
func claimRun(claims []claimfeed.Claim, at int) (g, gpos, gsize int) {
	start := at
	for start > 0 && claims[start-1].Premise == claims[at].Premise {
		start--
	}
	end := at
	for end+1 < len(claims) && claims[end+1].Premise == claims[at].Premise {
		end++
	}
	gsize = end - start + 1
	g = 0
	for i := 0; i < start; i++ {
		if i == 0 || claims[i].Premise != claims[i-1].Premise {
			g++
		}
	}
	return g, at - start + 1, gsize
}

// renderClaimCard paints the current claim: evidence, the claim itself,
// the verdict boxes as one line, and chips.
func (r *Models) renderClaimCard() {
	if len(r.claims) == 0 {
		r.setFinding("No claims.", "Pick a set with queued rows.", "")
		r.setHeaders("", "")
		r.setCaptions("", "")
		r.setPremise("")
		r.setLiveVisible(false)
		r.setImages(nil)
		return
	}
	c := r.claims[r.at]
	_, gpos, gsize := claimRun(r.claims, r.at)
	r.setPremise(c.Premise)
	r.setFinding(trimText(c.Hypothesis, 400), claimVerdicts(c), claimChips(r.claims, r.at, gpos, gsize, c))
	r.setHeaders("", "")
	r.setCaptions("", "")
	r.setLiveVisible(false)
	r.setImages(nil)
	r.setStatus("")
	if lbl, ok := core.FindByID(r, "review-progress").(*inputs.Label); ok {
		lbl.SetText(fmt.Sprintf("claim %d of %d · %s · %s · %d decided",
			r.at+1, len(r.claims), r.claimSet, orDefault(r.claimMode, claimfeed.ModeMisfits), r.claimStats.Reviewed))
	}
}

// setPremise writes the evidence label through the panel.
func (r *Models) setPremise(s string) {
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetPremise(s)
		return
	}
	if lbl, ok := core.FindByID(r, "review-premise").(*inputs.Label); ok {
		lbl.SetText(s)
	}
}

// claimVerdicts renders the three verdict boxes as one glanceable line:
// probability each, with stored and model markers.
func claimVerdicts(c claimfeed.Claim) string {
	parts := make([]string, 0, len(claimfeed.Names))
	for i, name := range claimfeed.Names {
		p := name
		if i < len(c.Probs) {
			p += fmt.Sprintf(" %d%%", int(100*c.Probs[i]+0.5))
		}
		if i == c.Label {
			p += " · stored"
		}
		if i == c.Pred {
			p += " · model"
		}
		parts = append(parts, p)
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " | "
		}
		out += p
	}
	return out
}

// claimChips renders position, evidence run, provenance, and the inserted
// words the judgment usually turns on.
func claimChips(claims []claimfeed.Claim, at, gpos, gsize int, c claimfeed.Claim) string {
	g := 0
	for i := 0; i <= at; i++ {
		if i == 0 || claims[i].Premise != claims[i-1].Premise {
			g++
		}
	}
	chips := fmt.Sprintf("claim %d of %d · evidence %d (%d of %d here)", at+1, len(claims), g, gpos, gsize)
	for _, s := range []string{c.Op, c.Kind, c.Tier, c.Source} {
		if strings.TrimSpace(s) != "" {
			chips += " · " + s
		}
	}
	if c.Note != "" {
		chips += "\nNote: " + c.Note
	}
	if words := claimfeed.NewWords(c.Hypothesis, c.Premise); len(words) > 0 {
		chips += "\nNew words: " + strings.Join(words, ", ")
	}
	if c.Decision != nil {
		chips += fmt.Sprintf("\nAlready reviewed: %s", c.Decision.Action)
	}
	return chips
}

// setClaimActionsVisible trades the visual question row for the claim
// buttons through the panel. Marks and chat are visual-only.
func (r *Models) setClaimActionsVisible() {
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetClaimActions(
			func() { r.decideClaim("keep", 0) },
			func(idx int) { r.decideClaim("relabel", idx) },
			func() { r.decideClaim("drop", 0) },
			func() { r.move(-1) },
			func() { r.move(1) },
			claimfeed.Names,
		)
		panel.SetMarksVisible(false)
		panel.SetChatVisible(false)
	}
	for _, id := range []string{"review-set", "review-set-label", "review-filter", "review-filter-label", "review-order", "review-order-label"} {
		if w := core.FindByID(r, id); w != nil {
			w.Base().SetVisible(false)
		}
	}
	for _, id := range []string{"review-claim-set", "review-claim-mode"} {
		if w := core.FindByID(r, id); w != nil {
			w.Base().SetVisible(true)
		}
	}
	if lbl, ok := core.FindByID(r, "review-premise").(*inputs.Label); ok {
		lbl.Base().SetVisible(true)
	}
	if bar := core.FindByID(r, "review-tabs"); bar != nil {
		bar.Base().SetVisible(false)
	}
}

// setVisualActionsVisible restores the full visual controls after claims:
// header combos, premise hidden, tab bar back, then the filter's button
// matrix. The visual renderQueue calls this instead of the bare training
// matrix so no claim control survives the switch.
func (r *Models) setVisualActionsVisible() {
	for _, id := range []string{"review-set", "review-set-label", "review-filter", "review-filter-label", "review-order", "review-order-label"} {
		if w := core.FindByID(r, id); w != nil {
			w.Base().SetVisible(true)
		}
	}
	for _, id := range []string{"review-claim-set", "review-claim-mode"} {
		if w := core.FindByID(r, id); w != nil {
			w.Base().SetVisible(false)
		}
	}
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.HidePremise()
	} else if lbl, ok := core.FindByID(r, "review-premise").(*inputs.Label); ok {
		lbl.Base().SetVisible(false)
		lbl.SetText("")
	}
	if bar := core.FindByID(r, "review-tabs"); bar != nil {
		bar.Base().SetVisible(true)
	}
	r.setTrainingActionsVisible()
}

// decideClaim records one claim judgment through claimlet's API — landing
// live in its <set>.decisions.json — then splices the row out locally,
// the claimlet discipline.
func (r *Models) decideClaim(action string, label int) {
	if !r.isClaims() || len(r.claims) == 0 {
		return
	}
	c := r.claims[r.at]
	if action == "keep" || action == "drop" {
		label = c.Label
	}
	r.setStatus(action + " " + shortKey(c.Key) + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		err := claimfeed.Decide(ctx, r.claimSet, 0, c.Key, action, label)
		r.post(func() {
			if err != nil {
				r.setStatus("decide failed: " + err.Error())
				return
			}
			r.lastClaimKey = c.Key
			r.claims = append(r.claims[:r.at], r.claims[r.at+1:]...)
			if r.at >= len(r.claims) {
				r.at = max(0, len(r.claims)-1)
			}
			r.claimStats.Reviewed++
			r.renderClaimQueue()
			r.renderClaimCard()
		})
	}()
}

// shortKey abbreviates a claim key for status lines without assuming its
// length.
func shortKey(key string) string {
	if len(key) > 8 {
		return key[:8]
	}
	return key
}

// undoClaim retracts the last claim decision.
func (r *Models) undoClaim() {
	if !r.isClaims() || r.lastClaimKey == "" {
		r.setStatus("nothing to undo")
		return
	}
	r.setStatus("undo…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		err := claimfeed.Undo(ctx, r.claimSet, 0, r.lastClaimKey)
		r.post(func() {
			if err != nil {
				r.setStatus("undo failed: " + err.Error())
				return
			}
			r.lastClaimKey = ""
			r.loadClaimItems()
		})
	}()
}
