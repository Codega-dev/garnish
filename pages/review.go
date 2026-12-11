package pages

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/png"
	"log"
	"strings"
	"time"

	"example.com/garnish/app/adjudication"
	"example.com/garnish/app/appsettings"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// The Models type and constructor live in models.go beside
// models.glimmer.go (the designer scaffolds companions by filename, so
// the struct must sit next to its glimmer file). This file holds the
// queue, card, and header behaviour: loading sets, judging rows, and
// the status banner.

// Update drains UI work marshalled back from fetch goroutines.
func (r *Models) Update() {
	for {
		select {
		case fn := <-r.pendingUI:
			fn()
		default:
			return
		}
	}
}

// post marshals fn back to the UI thread (run by Update).
func (r *Models) post(fn func()) { r.pendingUI <- fn }

// SetPresenceWatcher attaches the shell's mci presence watcher. While it
// reports absent the page starts no loads; PresenceGained reloads once mci
// attaches. Nil clears the gate (standalone use loads unconditionally).
func (r *Models) SetPresenceWatcher(w *PresenceWatcher) {
	r.presence = w
}

// mciAllowed reports whether the page may start a load: the hidden tab
// does not load, so with mci absent every load entry point holds.
func (r *Models) mciAllowed() bool {
	return r.presence == nil || r.presence.Present()
}

// PresenceGained reloads the page for a newly attached mci, so a tab first
// shown after mci appears paints data instead of an empty page. It also
// runs the deferred tab wiring below. Runs once per attachment — a page
// that already loaded keeps what it has.
func (r *Models) PresenceGained() {
	if !r.mciAllowed() {
		return
	}
	r.wireTabs()
	if r.setsLoaded {
		return
	}
	r.loadSets()
}

// Wire connects the queue, card, and footer: combo changes reload, row
// clicks select, buttons decide, and single-key shortcuts work when focus
// is not inside a text field.
func (r *Models) Wire() {
	r.cfg = appsettings.Load()
	req := func(id string) core.Widget { return core.FindByID(r, id) }

	r.loadSets()
	if combo, ok := req("review-set").(*inputs.ComboBox); ok {
		combo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.set = ev.Value
			r.renderDatasetDesc()
			r.load()
		})
	}
	if combo, ok := req("review-filter").(*inputs.ComboBox); ok {
		combo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.filter = ev.Value
			r.load()
		})
	}
	if combo, ok := req("review-order").(*inputs.ComboBox); ok {
		combo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			r.order = ev.Value
			r.load()
		})
	}
	if btn, ok := req("review-reload").(*inputs.Button); ok {
		btn.SubscribeClicked(r.load)
	}
	if tree, ok := req("review-queue").(*inputs.Tree); ok {
		tree.SubscribeRowClicked(func(ev inputs.RowActivated) {
			r.selectNode(ev.Node)
		})
	}
	decide := func(action, newVerdict string) {
		if r.isClaims() {
			r.decideClaim(action, 0)
			return
		}
		r.decide(action, newVerdict)
	}
	if btn, ok := req("review-keep").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { decide("keep", "") })
	}
	if btn, ok := req("review-to-real").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { decide("relabel", "real") })
	}
	if btn, ok := req("review-to-fp").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { decide("relabel", "false-positive") })
	}
	if btn, ok := req("review-drop").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { decide("drop", "") })
	}
	if btn, ok := req("review-prev").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { r.move(-1) })
	}
	if btn, ok := req("review-skip").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { r.move(1) })
	}
	if btn, ok := req("review-annot").(*inputs.Button); ok {
		btn.SubscribeClicked(func() { r.toggleAnnot() })
	}
	r.addCardExtras()
	r.wireAlert()
	r.wireActions()
	r.wireAskChat()
	// wireTabs ends in setView(Labels), which loads the coverage tables —
	// an mci handler call. While the shell hides this tab that load must
	// not start, so the tab wiring waits for PresenceGained; it is
	// idempotent, so the deferred run slots the panes exactly once.
	if r.mciAllowed() {
		r.wireTabs()
	}
	r.wireRuns()
	r.wireClaims()
	r.wireMutants()

	// Single-key shortcuts, claimlet-style. Skipped when a text field holds
	// focus so review keystrokes never land in an editor.
	base := r.Base()
	prev := base.OnKeyDown
	base.OnKeyDown = func(ev *core.KeyEvent) {
		if prev != nil {
			prev(ev)
			if ev.Handled {
				return
			}
		}
		if ev.Modifiers != 0 {
			return
		}
		if fw := dispatch.Focused(); fw != nil {
			switch fw.(type) {
			case *editors.Editor, *inputs.TextInput, *inputs.ComboBox:
				return
			}
		}
		switch ev.Key {
		case core.KeyA:
			if r.isTextRow() {
				r.decide("keep", "")
			} else if r.isClaims() {
				r.decideClaim("keep", 0)
			} else {
				r.decideLeftCorrect()
			}
		case core.KeyD:
			if r.isTextRow() {
				r.decide("drop", "")
			} else if r.isClaims() {
				r.decideClaim("drop", 0)
			} else {
				r.decideRightCorrect()
			}
		case core.KeyJ:
			r.move(1)
		case core.KeyK:
			r.move(-1)
		case core.KeyU:
			if r.isClaims() {
				r.undoClaim()
			} else {
				r.setStatus("undo is not served yet")
				return
			}
		case core.KeyM:
			if r.isClaims() {
				r.setStatus("no marks on text claims")
				return
			}
			r.toggleAnnot()
		case core.KeyP:
			switch {
			case r.isMutants():
				r.previewMutant()
			case r.isClaims():
				r.setStatus("no preview for text claims")
				return
			default:
				r.zoomPreview()
			}
		case core.KeyX:
			if r.isClaims() {
				return
			}
			r.decide("drop", "")
		case core.Key1, core.Key2, core.Key3:
			if !r.isClaims() {
				return
			}
			r.decideClaim("relabel", int(ev.Key-core.Key1))
		default:
			return
		}
		ev.Handled = true
	}

	r.loadSets()
}

// loadSets populates the set picker from the server, then loads the queue.
func (r *Models) loadSets() {
	if !r.mciAllowed() {
		return
	}
	r.setsLoaded = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sets, err := adjudication.Sets(ctx, r.cfg)
		r.post(func() {
			combo, ok := core.FindByID(r, "review-set").(*inputs.ComboBox)
			if !ok {
				r.load()
				return
			}
			if err != nil || len(sets) == 0 {
				combo.SetOptions([]string{"default"})
				combo.SetSelected(0, true)
				r.set = "default"
				r.reviewSets = []string{"default"}
				r.renderDatasetDesc()
				r.refreshDatasetPicker()
				r.load()
				return
			}
			combo.SetOptions(sets)
			keep := 0
			for i, s := range sets {
				if s == r.set {
					keep = i
				}
			}
			combo.SetSelected(keep, true)
			r.set = sets[keep]
			r.reviewSets = append([]string{}, sets...)
			r.renderDatasetDesc()
			r.refreshDatasetPicker()
			r.load()
		})
	}()
}

func (r *Models) load() {
	if !r.mciAllowed() {
		return
	}
	if r.isClaims() {
		r.loadClaims()
		return
	}
	if r.isMutants() {
		r.loadMutants()
		return
	}
	r.setStatus("loading queue…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		items, err := adjudication.Queue(ctx, r.cfg, r.set, r.filter, r.order)
		r.post(func() {
			if err != nil {
				r.setStatus(reviewOpStatus("load the queue", "hit Reload", err))
				return
			}
			r.items = items
			r.at = 0
			r.renderQueue()
			r.renderCard()
		})
	}()
}

// renderQueue rebuilds the queue table rows from the loaded items.
func (r *Models) renderQueue() {
	if r.isClaims() {
		r.renderClaimQueue()
		return
	}
	if r.isMutants() {
		r.renderMutantQueue()
		return
	}
	r.setVisualActionsVisible()
	tree, ok := core.FindByID(r, "review-queue").(*inputs.Tree)
	if !ok {
		return
	}
	root := &inputs.TreeNode{Label: "queue", Expanded: true}
	r.nodes = r.nodes[:0]
	for _, it := range r.items {
		oracle := it.OracleVerdict
		if oracle == "" {
			oracle = "—"
		}
		label := it.Widget
		if it.Task != "" {
			label = textQueueLabel(it.Task)
		}
		n := &inputs.TreeNode{
			Label:  label,
			Detail: it.Rule + " · " + it.Lens,
			Texts:  []string{"", it.Verdict, oracle},
		}
		root.Children = append(root.Children, n)
		r.nodes = append(r.nodes, n)
	}
	tree.SetRoot(root)
	r.renderProgress()
}

// renderProgress reports queue position in the header.
func (r *Models) renderProgress() {
	lbl, ok := core.FindByID(r, "review-progress").(*inputs.Label)
	if !ok {
		return
	}
	if len(r.items) == 0 {
		lbl.SetText("nothing in this queue")
		return
	}
	lbl.SetText(fmt.Sprintf("item %d of %d · %s · %s", r.at+1, len(r.items), r.set, r.filter))
}

// selectNode jumps to the clicked row's item.
func (r *Models) selectNode(n *inputs.TreeNode) {
	for i, c := range r.nodes {
		if c == n {
			r.at = i
			r.renderProgress()
			r.renderCard()
			return
		}
	}
}

// move steps through the queue without deciding.
func (r *Models) move(d int) {
	if len(r.items) == 0 {
		return
	}
	r.at = max(0, min(len(r.items)-1, r.at+d))
	r.renderProgress()
	r.renderCard()
}

// renderCard fetches the current item with images and paints the card.
func (r *Models) renderCard() {
	if r.isClaims() {
		r.renderClaimCard()
		return
	}
	if r.isMutants() {
		r.renderMutantCard()
		return
	}
	if len(r.items) == 0 {
		r.setFinding("No rows.", "", "")
		r.setHeaders("", "")
		r.setCaptions("", "")
		r.setLiveVisible(false)
		r.setImages(nil)
		r.showText(true)
		return
	}
	id := r.items[r.at].FindingID
	decided := r.items[r.at].Decided
	if !r.mciAllowed() {
		return
	}
	r.setStatus("loading " + id + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		it, err := adjudication.FetchItem(ctx, r.cfg, r.set, id)
		r.post(func() {
			if err != nil {
				r.setStatus(reviewOpStatus("load this row", "hit Reload or step to another row", err))
				return
			}
			// Text rows (SFT candidates) have prose where audit rows have
			// pixels; the image card would show empty shells and broken
			// icons, so they get their own card.
			if isTextItem(it) {
				r.showText(false)
				r.renderTextCard(it)
				return
			}
			r.showText(true)
			change := changeLine(it.Desc)
			r.clearAskFor(it.Row.FindingID)
			// A decided row reached through the decided filter reads judged,
			// never as fresh work.
			status := statusLine(it.Row)
			if decided != "" {
				status = "Already decided: " + decided + " · " + status
			}
			r.setFinding(status, "Oracle: "+firstSentence(it.Rationale, 220), "")
			r.setHeaders(shotName(it, 0), shotName(it, 1))
			r.region = it.Region
			if pair, ok := liveMutants[it.Row.FindingID]; ok {
				r.showLive(pair, it)
			} else {
				r.clean = r.clean[:0]
				for _, uri := range it.Images {
					r.clean = append(r.clean, decodeDataURI(uri))
				}
				if len(r.clean) < 2 {
					r.setHeaders(shotName(it, 0), "")
					r.setCaptions("Single view — no second shot recorded", "")
				} else {
					r.setCaptions(orDefault("Candidate — "+change, "Candidate"), "Clean baseline")
				}
				r.setSingleView(len(r.clean) < 2)
				r.showPNGs()
			}
			r.setStatus("")
		})
	}()
}

// decide records one judgment, splices the row out of the local queue, and
// advances — the claimlet discipline, so a long review never loses its place.
func (r *Models) decide(action, newVerdict string) {
	if r.isClaims() {
		r.setStatus("claim judgments go through claimlet's buttons")
		return
	}
	if r.isMutants() {
		r.setStatus("decisions are training judgments — nothing to judge in mutants mode")
		return
	}
	if len(r.items) == 0 {
		return
	}
	id := r.items[r.at].FindingID
	r.setStatus(action + " " + id + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_, err := adjudication.Decide(ctx, r.cfg, r.set, id, action, newVerdict, "")
		r.post(func() {
			if err != nil {
				r.setStatus(reviewOpStatus("save that judgment", "try again", err) + " — nothing was recorded")
				return
			}
			r.items = append(r.items[:r.at], r.items[r.at+1:]...)
			if r.at >= len(r.items) {
				r.at = max(0, len(r.items)-1)
			}
			r.renderQueue()
			r.renderCard()
		})
	}()
}

// setStatus reports transient progress and failures through the
// dismissable alert banner at the top of the page. Empty clears it.
func (r *Models) setStatus(s string) {
	r.status = s
	alert, ok := core.FindByID(r, "review-alert").(*inputs.NotificationList)
	if !ok || alert == nil {
		return
	}
	if s == "" {
		alert.Hide()
		return
	}
	alert.SetSeverity(reviewStatusTone(s))
	alert.SetBody(s)
	alert.Show()
}

// reviewStatusTone picks the banner tone: failures read Error,
// progress and transient notes read Info.
func reviewStatusTone(s string) inputs.NoticeSeverity {
	for _, sub := range []string{"Couldn't", "failed", "nothing", "select ", "refused", "not served", "never ", "no "} {
		if containsFold(s, sub) {
			return inputs.NoticeError
		}
	}
	return inputs.NoticeInfo
}

func containsFold(s, sub string) bool {
	if len(sub) == 0 || len(s) < len(sub) {
		return false
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		match := true
		for j := 0; j < len(sub); j++ {
			a, b := s[i+j], sub[j]
			if 'A' <= a && a <= 'Z' {
				a += 'a' - 'A'
			}
			if 'A' <= b && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// wireAlert makes the status banner dismissable. Idempotent — Wire runs
// it once, tests drive setStatus directly.
func (r *Models) wireAlert() {
	alert, ok := core.FindByID(r, "review-alert").(*inputs.NotificationList)
	if !ok || alert == nil {
		return
	}
	if !alert.Open {
		// Leave hidden when there is no message; an empty alert
		// collapses itself, so a fresh page shows no banner.
		alert.Hide()
	}
	alert.SubscribeClosed(func() { alert.Hide() })
}

// reviewOpStatus turns a backend error into the one-line status the review
// bar shows. A 429 (per-user query-time budget spent — often after a long
// review.ask loop, whose minutes are charged to the same bucket) reads as
// "server is busy, wait and retry" instead of the raw
// "review.item: HTTP 429: rate limit exceeded". Anything else keeps the
// old "couldn't <op>: <err>" shape so real failures stay diagnosable.
func reviewOpStatus(op, retryHint string, err error) string {
	if adjudication.IsRateLimited(err) {
		return "Couldn't " + op + " — server is busy (too many requests). Wait a few seconds, then " + retryHint + " to retry"
	}
	return "Couldn't " + op + ": " + err.Error()
}

func (r *Models) panel() *cards.ReviewPanel {
	panel, _ := core.FindByID(r, "review-card").(*cards.ReviewPanel)
	return panel
}

func (r *Models) setFinding(finding, oracle, votes string) {
	if p := r.panel(); p != nil {
		p.SetFinding(finding, oracle, votes)
		return
	}
	if lbl, ok := core.FindByID(r, "review-finding").(*inputs.Label); ok {
		lbl.SetText(finding)
	}
	if lbl, ok := core.FindByID(r, "review-oracle").(*inputs.Label); ok {
		lbl.SetText(oracle)
	}
	if lbl, ok := core.FindByID(r, "review-votes").(*inputs.Label); ok {
		lbl.SetText(votes)
	}
}

// setCaptions writes the per-pane captions through the panel.
func (r *Models) setCaptions(a, b string) {
	if p := r.panel(); p != nil {
		p.SetCaptions(a, b)
		return
	}
	if lbl, ok := core.FindByID(r, "review-cap-a").(*inputs.Label); ok {
		lbl.SetText(a)
	}
	if lbl, ok := core.FindByID(r, "review-cap-b").(*inputs.Label); ok {
		lbl.SetText(b)
	}
}

// addCardExtras installs panel chrome through the panel itself.
// Idempotent — Wire runs it once, tests call it directly.
func (r *Models) addCardExtras() {
	if p := r.panel(); p != nil {
		p.EnsureChrome()
		return
	}
}

// statusLine is the whole verdict in one glanceable line: what, the rule
// and severity, the current label, and what the oracle said.
func statusLine(row adjudication.Row) string {
	if row.Agree {
		return fmt.Sprintf("%s %s (%s) · label %s · oracle agrees", row.Widget, row.Rule, row.Severity, row.Verdict)
	}
	return fmt.Sprintf("%s %s (%s) · label %s · oracle %s", row.Widget, row.Rule, row.Severity, row.Verdict, row.OracleVerdict)
}

// changeLine distils the finding description to the observation: the
// [widget/rule/severity] tag (shown in the status line) and the
// FIRST-image/SECOND-image boilerplate (shown by the layout) go.
func changeLine(desc string) string {
	s := strings.TrimSpace(desc)
	if i := strings.Index(s, "]"); strings.HasPrefix(s, "[") && i > 0 {
		s = strings.TrimSpace(s[i+1:])
	}
	var keep []string
	for _, part := range strings.Split(s, ". ") {
		p := strings.TrimSpace(part)
		if p == "" || strings.Contains(p, "FIRST image") || strings.Contains(p, "SECOND image") || strings.Contains(p, "clean baseline") {
			continue
		}
		keep = append(keep, p)
	}
	out := strings.TrimSpace(strings.Join(keep, ". "))
	if out != "" && !strings.HasSuffix(out, ".") && !strings.HasSuffix(out, "!") && !strings.HasSuffix(out, "?") {
		out += "."
	}
	return trimText(out, 160)
}

// firstSentence keeps the oracle's headline judgment and drops the
// pixel-by-pixel unchanged ledger after it.
func firstSentence(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "no rationale recorded"
	}
	if i := strings.Index(s, ". "); i > 0 {
		s = strings.TrimSpace(s[:i+1])
	}
	return trimText(s, n)
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// livePair builds a live-vs-live evidence pair: the clean widget beside
// its mutant, both driven to the same state. keyed by finding id; absent
// means the row renders PNGs.
type livePair struct {
	makeBase func(id string) core.Widget
	makeMut  func(id string) core.Widget
	drive    func(base, mut core.Widget)
	// capA/capB caption the two panes: what each live widget is and the
	// state it was driven to.
	capA, capB string
}

var liveMutants = map[string]livePair{
	"syn-switch-on-off": {
		capA:     "Live switch group, driven on",
		capB:     "Live switch group, driven off",
		makeBase: func(id string) core.Widget { return inputs.NewSwitchGroup(id, "Off", "On") },
		makeMut:  func(id string) core.Widget { return inputs.NewSwitchGroup(id, "Off", "On") },
		drive: func(base, mut core.Widget) {
			if sw, ok := base.(*inputs.ButtonGroup); ok {
				sw.SetSwitchOn(true)
			}
			if mu, ok := mut.(*inputs.ButtonGroup); ok {
				mu.SetSwitchOn(false)
			}
		},
	},
}

// shotName names an image position for its header: shot file when the row
// records shots, position fallback otherwise.
func shotName(it adjudication.Item, i int) string {
	if i < len(it.Row.Shots) {
		return it.Row.Shots[i]
	}
	return fmt.Sprintf("view %d", i+1)
}

// setHeaders labels the two image columns through the panel.
func (r *Models) setHeaders(a, b string) {
	if p := r.panel(); p != nil {
		p.SetHeaders(a, b)
		return
	}
	if lbl, ok := core.FindByID(r, "review-img-a-header").(*inputs.Label); ok {
		lbl.SetText("Current — " + a)
	}
	if lbl, ok := core.FindByID(r, "review-img-b-header").(*inputs.Label); ok {
		if b == "" {
			lbl.SetText("")
		} else {
			lbl.SetText("Proposed — " + b)
		}
	}
}

// showLive renders a live-vs-live pair through the panel. The pair lives
// in the Review tab, so it selects that tab first — a hidden tab lays out
// at zero bounds and would paint only background.
func (r *Models) showLive(pair livePair, it adjudication.Item) {
	r.setView(modelsViewReview)
	r.setSingleView(false)
	r.setHeaders("live "+it.Row.Widget, "live mutant")
	r.setLive("review-img-a", "review-live-a", pair.makeBase(it.Row.FindingID+"-base"))
	r.setLive("review-img-b", "review-live-b", pair.makeMut(it.Row.FindingID+"-mut"))
	if p := r.panel(); p != nil {
		pair.drive(p.LiveSlot("a"), p.LiveSlot("b"))
	} else {
		pair.drive(r.liveWidget("review-live-a"), r.liveWidget("review-live-b"))
	}
	r.setCaptions(orDefault(pair.capA, "Live widget"), orDefault(pair.capB, "Live mutant"))
}

// setSingleView collapses the Proposed column through the panel. A collapsed
// pair is telemetry: it means the producer recorded fewer than two views.
func (r *Models) setSingleView(single bool) {
	if single {
		log.Printf("review: single view — no second shot recorded")
	}
	if p := r.panel(); p != nil {
		p.SetSingleView(single)
		return
	}
	if col := core.FindByID(r, "review-col-b"); col != nil {
		col.Base().SetVisible(!single)
	}
}

// showPNGs renders the frozen PNG pair, hiding any live widgets.
func (r *Models) showPNGs() {
	r.showText(true)
	r.setLiveVisible(false)
	if p := r.panel(); p != nil {
		for _, id := range []string{"review-img-a", "review-img-b"} {
			if img, ok := core.FindByID(r, id).(*inputs.Image); ok {
				img.SetVisible(true)
			}
		}
		r.applyImages()
		return
	}
	for _, id := range []string{"review-img-a", "review-img-b"} {
		img, ok := core.FindByID(r, id).(*inputs.Image)
		if !ok {
			continue
		}
		img.SetVisible(true)
	}
	r.applyImages()
}

// setLive swaps one column between its PNG image and a live widget through
// the review card, the only owner of the live hosts.
func (r *Models) setLive(imgID, hostID string, w core.Widget) {
	if p := r.panel(); p != nil {
		switch hostID {
		case "review-live-b":
			p.SetLiveSlot("b", w)
		default:
			p.SetLiveSlot("a", w)
		}
		return
	}
}

// liveWidget returns the live widget hosted in a column, through the panel.
func (r *Models) liveWidget(hostID string) core.Widget {
	if p := r.panel(); p != nil {
		if hostID == "review-live-b" {
			return p.LiveSlot("b")
		}
		return p.LiveSlot("a")
	}
	host, ok := core.FindByID(r, hostID).(*inputs.Container)
	if !ok {
		return nil
	}
	for _, ch := range host.Children() {
		return ch
	}
	return nil
}

// setLiveVisible toggles both live hosts through the panel.
func (r *Models) setLiveVisible(v bool) {
	if p := r.panel(); p != nil {
		if !v {
			p.ClearLive()
			return
		}
		for _, slot := range []string{"a", "b"} {
			if w := p.LiveSlot(slot); w != nil {
				p.SetLiveSlot(slot, w)
			}
		}
		return
	}
	for _, id := range []string{"review-live-a", "review-live-b"} {
		if host, ok := core.FindByID(r, id).(*inputs.Container); ok {
			host.SetVisible(v)
		}
	}
}

// applyImages paints clean decodes through the panel, marked when the toggle
// is on and the row carries a region.
func (r *Models) applyImages() {
	var a, b image.Image
	if len(r.clean) > 0 {
		a = r.clean[0]
		if r.annotOn && r.region != nil {
			a = markRegion(a, *r.region)
		}
	}
	if len(r.clean) > 1 {
		b = r.clean[1]
		if r.annotOn && r.region != nil {
			b = markRegion(b, *r.region)
		}
	}
	if p := r.panel(); p != nil {
		p.SetImageSources(a, b)
		return
	}
	for i, id := range []string{"review-img-a", "review-img-b"} {
		img, ok := core.FindByID(r, id).(*inputs.Image)
		if !ok {
			continue
		}
		var src image.Image
		if i == 0 {
			src = a
		} else {
			src = b
		}
		img.Source = src
		img.Repaint()
	}
}

// trimText caps display text at n runes, marking the cut. The full text
// stays in the row; the card shows what fits a glance.
func trimText(s string, n int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= n {
		return string(rs)
	}
	return string(rs[:n]) + "…"
}

// setImages decodes inline data URIs straight into the card images through
// the panel. Paths would need checkout roots the GUI does not have; bytes
// ride the item.
func (r *Models) setImages(uris []string) {
	var a, b image.Image
	if len(uris) > 0 {
		a = decodeDataURI(uris[0])
	}
	if len(uris) > 1 {
		b = decodeDataURI(uris[1])
	}
	if p := r.panel(); p != nil {
		p.SetImageSources(a, b)
		return
	}
	for i, id := range []string{"review-img-a", "review-img-b"} {
		img, ok := core.FindByID(r, id).(*inputs.Image)
		if !ok {
			continue
		}
		var src image.Image
		if i == 0 {
			src = a
		} else {
			src = b
		}
		img.Source = src
		img.Repaint()
	}
}

// markRegion returns a copy of src with the fractional region outlined in
// red — "look here". Just the outline: the arrow used to drop from the
// box's bottom edge whenever the box touched the top of the shot, landing
// as a detached caret under the widget. Nil src stays nil. The annotation
// lives on the display copy only, never on training pixels.
func markRegion(src image.Image, region adjudication.Region) image.Image {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
	x0 := int(region.X * float64(w))
	y0 := int(region.Y * float64(h))
	x1 := x0 + int(region.W*float64(w))
	y1 := y0 + int(region.H*float64(h))
	// The error token, not a hardcoded red: the annotation follows the
	// theme like every other "look here".
	rect(out, x0, y0, x1, y1, 2, theme.Active().Tokens.Error)
	return out
}

// rect outlines the box with four fills through image/draw — block blits,
// never per-pixel writes — each clamped inside the image so an
// edge-touching region outlines in bounds instead of out of them.
func rect(dst *image.RGBA, x0, y0, x1, y1, sw int, col color.RGBA) {
	b := dst.Bounds()
	bar := func(r image.Rectangle) {
		if r = r.Intersect(b); !r.Empty() {
			draw.Draw(dst, r, &image.Uniform{col}, image.Point{}, draw.Src)
		}
	}
	bar(image.Rect(x0, y0, x1+1, y0+sw))
	bar(image.Rect(x0, y1-sw+1, x1+1, y1+1))
	bar(image.Rect(x0, y0, x0+sw, y1+1))
	bar(image.Rect(x1-sw+1, y0, x1+1, y1+1))
}

// decodeDataURI turns a data:image/...;base64,... URI into an image, or nil
// when it is not one (a path, empty, or undecodable bytes all clear the
// card image rather than showing a stale one).
func decodeDataURI(uri string) image.Image {
	i := strings.Index(uri, ",")
	if i < 0 || !strings.HasPrefix(uri, "data:image/") {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(uri[i+1:])
	if err != nil {
		return nil
	}
	m, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return m
}
