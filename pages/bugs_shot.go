package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/supervise"
	"example.com/garnish/cards"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/scenes"
	"github.com/ricochet2200/glimmer/theme"
)

// This file renders a bug's `data` column as something you can look at.
// Despite the _shot.go name it is runtime code used by pages/evidence.go,
// not a widget-shots harness fixture, so it carries no shots build tag.
//
// A conformance finding is structured — rule, path, line, the widget states it
// was seen in — so the ticket store holds it as JSON. Coerced to text it
// arrives as Go's `map[path:x rule:y]`, which is not a document and not the
// data. Bound with Format "fence:bug-shot" it arrives as a fenced block
// instead, and this embed turns it into the evidence: the page or the widget,
// LAID OUT AT THE SIZE THE FINDING WAS MEASURED AT, with what escapes outlined
// and a sentence saying what to look at.
//
// The size is the whole point. A defect that only appears at 1000x700 does not
// appear in a 520px detail column, so an ordinary live embed of the same widget
// shows something that looks fine. inputs.Stage decouples the two.
//
// Nothing here is stored: the fence is produced by the record binding at view
// time from the row, and the picture is recomputed from the source every time
// it is shown — so it can legitimately disagree with a ticket message written
// weeks ago. The page is the truth; the message is a memory of it.

const bugShotFence = "bug-shot"

func init() {
	editors.RegisterFenceEmbed(bugShotFence, func(_, body string, _ editors.FenceEmbedHost) editors.FenceEmbed {
		return newBugShotEmbed(body)
	})
}

// bugShotMarkLimit caps how many escapes get outlined. One bad constraint
// cascades through a widget's siblings, and twenty overlapping boxes
// communicate less than four do — and four communicate less than the two or
// three that are actually the finding. A mark's job is to move the eye, not to
// enumerate; the caption underneath says what changes.
const bugShotMarkLimit = 3

// bugShotViewMult is the height of a shot's scrolling viewport, as a Space
// multiple. The staged content is shown at ACTUAL SIZE — a 1000px page shrunk
// into a detail column is legible as a shape and useless as evidence — so the
// viewport is a window onto it rather than a frame around it.
const bugShotViewMult = 110

// --- the finding the fence carries -----------------------------------------

// bugShot is the producer's finding, as stored in the bug's data column. The
// field names are the sweep's; unknown keys are ignored so a producer may add
// its own without this embed having to learn them.
//
// Widget/Page are the generic evidence contract any ticket kind may fill:
// Widget names a scene-registered widget state to stage live, Page names a
// .glimmer.go file to stage as a live page. They let requirements, tests,
// tasks and features point at what they are about the same way conformance
// findings do with shots/path, instead of falling to the facts face.
type bugShot struct {
	Path        string   `json:"path"`
	Rule        string   `json:"rule"`
	Source      string   `json:"source"`
	Component   string   `json:"component"`
	Repo        string   `json:"repo"`
	Message     string   `json:"message"`
	Line        int      `json:"line"`
	Shots       []string `json:"shots"`
	Widget      string   `json:"widget"`
	Page        string   `json:"page"`
	GlimmerFile string   `json:"glimmer_file"`
	// Caption is what should CHANGE, written by the producer. This embed can
	// draw the widget and outline what the check flagged, but it cannot know
	// the remedy — that is the assessment's, and without it the picture is a
	// widget with a box round it and a sentence about staging.
	Caption string `json:"caption"`
	// AssessmentWhy is the producer's verdict on a finding it assessed but did
	// not propose a fix for: why nothing covers it and what it would take.
	// It reads as the remedy — the sentence the picture would be captioned
	// with — where a caption was never written.
	AssessmentWhy string `json:"assessment_why"`
	// BaseRef is the commit the finding was seen at, stamped by the producer
	// when it filed the bug. It is what makes a before/after survive the fix
	// being committed: after that, HEAD holds the fixed bytes and the buggy
	// ones are reachable only through this ref.
	BaseRef string `json:"base_ref"`
}

// beforeRef is the ref the "before" half of a comparison reads from. Falling
// back to HEAD is not a degraded mode — it is right for a fix that is still
// uncommitted, where HEAD *is* the version the finding was made against.
func (sh bugShot) beforeRef() string {
	if sh.BaseRef != "" {
		return sh.BaseRef
	}
	return "HEAD"
}

// shortRef abbreviates a commit for a label; anything that isn't a full sha
// ("HEAD", a branch) is already short.
func shortRef(ref string) string {
	if len(ref) == 40 {
		return ref[:7]
	}
	return ref
}

func parseBugShot(body string) bugShot {
	var sh bugShot
	// A body that is not the JSON we expect is not an error worth surfacing:
	// the faces below all degrade on the empty value.
	_ = json.Unmarshal([]byte(strings.TrimSpace(body)), &sh)
	// Legacy pagecheck tickets (filed before 2026-09-09) carry an empty path
	// with the .glimmer.go page only in glimmer_file. Normalize here so the
	// measured-page face stages them; this covers fence bodies that would
	// otherwise stage nothing.
	if strings.TrimSpace(sh.Path) == "" && strings.TrimSpace(sh.GlimmerFile) != "" {
		sh.Path = strings.TrimSpace(sh.GlimmerFile)
	}
	return sh
}

// isPageFinding reports whether the finding is about a composed, laid-out page.
// Both halves matter: pagecheck is the only producer that measures a layout,
// and a source-rule finding may still name a .glimmer.go file — "raw-color at
// pages/wiki.glimmer.go" is a fact about the text of the file, so staging the
// page beside it would show a picture with nothing wrong in it.
func (sh bugShot) isPageFinding() bool {
	return sh.Source == "pagecheck" && strings.HasSuffix(sh.Path, ".glimmer.go")
}

// isGenericPageFinding stages a page any ticket kind points at via data.page:
// task, requirement and test tickets name their subject page explicitly.
// data.path alone never qualifies — a source-text rule may name a .glimmer.go
// file ("raw-color at pages/wiki.glimmer.go") that is a fact about the file's
// text, and staging the page beside it would show a picture with nothing
// wrong in it. That is the same trap isPageFinding guards for pagecheck.
func (sh bugShot) isGenericPageFinding() bool {
	if sh.isPageFinding() {
		return false
	}
	return strings.HasSuffix(strings.TrimSpace(sh.Page), ".glimmer.go")
}

// genericPagePath is the page isGenericPageFinding stages.
func (sh bugShot) genericPagePath() string {
	return strings.TrimSpace(sh.Page)
}

// sceneShotAliases maps audit shot-prefix names that are variants of a
// catalog widget rather than widgets themselves. It mirrors mci's
// auditWidgetAliases (cmd/mci/fileaudit.go) — keep the two in sync. The
// autocomplete shots exercise ComboBox's editable variant, so a ticket
// naming autocomplete-closed-default stages combobox-closed-default: the
// widget the finding is about, where the exact variant has no scene. The
// proper fix is registering the true variant scenes in glimmer; this only
// keeps such tickets on a widget picture instead of the facts face.
var sceneShotAliases = map[string]string{
	"autocomplete": "combobox",
}

// aliasShotName swaps a known variant shot-prefix for its catalog widget
// ("autocomplete-closed-default" → "combobox-closed-default"), or "" when
// the name carries no known alias.
func aliasShotName(name string) string {
	prefix, rest, ok := strings.Cut(name, "-")
	if !ok {
		return ""
	}
	alias, ok := sceneShotAliases[prefix]
	if !ok {
		return ""
	}
	return alias + "-" + rest
}

// scene is the widget state the finding was seen in. The audit records every
// shot a widget has; the first is the one its report and ticket already name.
// An explicit data.widget hint wins: a task or test ticket names its subject
// widget without minting an audit shots list.
func (sh bugShot) scene() (scenes.Scene, bool) {
	if w := strings.TrimSpace(sh.Widget); w != "" {
		if s, ok := scenes.Lookup(w); ok {
			return s, true
		}
	}
	for _, name := range sh.Shots {
		if s, ok := scenes.Lookup(name); ok {
			return s, true
		}
	}
	// Alias pass, same order: exact names always win above, so this only
	// recovers tickets whose variant never had its own scene.
	for _, name := range sh.Shots {
		if aliased := aliasShotName(name); aliased != "" {
			if s, ok := scenes.Lookup(aliased); ok {
				return s, true
			}
		}
	}
	return scenes.Scene{}, false
}

var sizeRe = regexp.MustCompile(`(\d+)\s*[x×]\s*(\d+)`)

// size is the layout the finding was measured at, read back from the message
// the check wrote ("page clipping at 1000x700: …"). Falling back to the check's
// own default is safe because that is what it used when it did not say.
func (sh bugShot) size() (w, h int) {
	if m := sizeRe.FindStringSubmatch(sh.Message); m != nil {
		w, _ = strconv.Atoi(m[1])
		h, _ = strconv.Atoi(m[2])
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return pagecheck.DefaultPageW, pagecheck.DefaultPageH
}

// --- faces -----------------------------------------------------------------

// bugShotContent picks what this finding can be shown as: a staged page, a
// staged widget in the state it was seen in, a pointed-at page for tickets
// that name one without a measurement, the flagged source lines where
// the finding is about text, or — where there is not even a file to open —
// its facts, readably.
func bugShotContent(sh bugShot, id string, host core.Widget, expand bool) core.Widget {
	col := bugPreviewColumn("shot-" + id)
	switch {
	case sh.isPageFinding():
		w, h := sh.size()
		body, note := stagePagePair(sh, w, h, id)
		if body == nil {
			col.AddChild(bugPreviewNote(note))
			return col
		}
		col.AddChild(bugShotCaption(sh, "page"))
		col.AddChild(body)
		if legend := bugShotLegend(sh.Rule, hasContextMark(body)); legend != "" {
			col.AddChild(bugPreviewNote(legend))
		}
		if expand {
			col.AddChild(bugShotExpander(sh, id, host))
		}
		return col

	case sh.isGenericPageFinding():
		body, note := stageGenericPage(sh, id)
		if body == nil {
			col.AddChild(bugPreviewNote(note))
			return col
		}
		col.AddChild(bugShotCaption(sh, "page"))
		col.AddChild(body)
		if expand {
			col.AddChild(bugShotExpander(sh, id, host))
		}
		return col

	default:
		if sc, ok := sh.scene(); ok {
			shot := stageScene(sc, sh, id)
			if shot == nil {
				col.AddChild(bugPreviewNote("The widget state " + sc.Name + " could not be built here."))
				return col
			}
			col.AddChild(bugShotCaption(sh, "widget"))
			framed := bugShotFrame("scene-"+id, shot, sh)
			col.AddChild(framed)
			if legend := bugShotLegend(sh.Rule, hasContextMark(framed)); legend != "" {
				col.AddChild(bugPreviewNote(legend))
			}
			if expand {
				col.AddChild(bugShotExpander(sh, id, host))
			}
			return col
		}
		if excerpt, ok := bugCodeExcerpt(sh, id, bugCodeInlineRows); ok {
			col.AddChild(bugShotCaption(sh, "code"))
			col.AddChild(excerpt)
			if expand {
				col.AddChild(bugShotExpander(sh, id, host))
			}
			return col
		}
		col.AddChild(bugShotFacts(sh, id))
		return col
	}
}

// bugShotCaption says what the reader is looking at. It is per-rule because
// "here is the page" tells nobody anything, and the clipping explanation would
// be false on any other finding. The producer's assessment reads as the
// remedy wherever one was recorded but no caption was written.
func bugShotCaption(sh bugShot, subject string) core.Widget {
	var text string
	switch {
	case strings.TrimSpace(sh.Caption) != "":
		// The producer knows the remedy; nothing here does. When it said so,
		// that is the caption — the reader wants the change, not a note about
		// how the picture was made.
		text = strings.TrimSpace(sh.Caption)
	case strings.TrimSpace(sh.AssessmentWhy) != "":
		text = strings.TrimSpace(sh.AssessmentWhy)
	case sh.Rule == "clipping":
		text = "Clipped at the outlined location. Everything past the dark line is laid out beyond the " +
			subject + "'s edge and never painted — it is drawn here so you can see what is lost."
	default:
		text = "Staged at the size the check measured, which is the size the finding needs."
	}
	return bugShotProse("cap-"+sh.Rule+"-"+subject, text)
}

// bugShotLegend explains only the colours actually on the picture. Promising a
// blue outline that is not there sends the reader hunting for it — the same
// wasted lap the pictures exist to remove.
func bugShotLegend(rule string, withContext bool) string {
	if rule != "clipping" {
		return ""
	}
	if withContext {
		return "Red outlines the widget this report names; blue outlines the parent it should have stayed inside."
	}
	return "Red outlines the widget this report names."
}

// --- the flagged lines -----------------------------------------------------

// bugCodeContextLines is how many lines surround the flagged one: enough to
// read the statement, not the file.
const bugCodeContextLines = 12

// bugCodeInlineRows caps the inline excerpt's height. The editor scrolls past
// it; the dialog rebuilds taller.
const bugCodeInlineRows = 16

// bugCodeDialogRows is the full-size excerpt's height. The dialog owns the
// screen, so this can be generous where the inline shot can't.
const bugCodeDialogRows = 40

// bugCodeExcerpt is the preview for a finding about source text: the flagged
// lines in place, numbered, the flagged line marked. ok is false when there
// is nothing to open — no path, no line, an unreachable checkout, or a line
// past the file's end — and the caller falls back to the facts face, which
// says so honestly instead of showing an empty box.
func bugCodeExcerpt(sh bugShot, id string, maxRows int) (core.Widget, bool) {
	if sh.Path == "" || sh.Line <= 0 {
		return nil, false
	}
	root, ok := bugCodeRoot(sh.Repo)
	if !ok {
		return nil, false
	}
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(sh.Path)))
	if err != nil {
		return nil, false
	}
	text, ok := formatExcerpt(src, sh.Line, bugCodeContextLines)
	if !ok {
		return nil, false
	}
	ed := editors.NewEditor("bug-code-"+id, editors.PlainTextFlavor{})
	ed.MinRows = 4
	ed.MaxRows = maxRows
	ed.SetEditable(false)
	ed.SetSource(text)
	return bugPreviewLabeled("code-"+id, fmt.Sprintf("%s:%d", sh.Path, sh.Line), ed), true
}

// bugCodeRoot resolves the checkout a finding's repo names, the way the page
// stager does: the named root, falling back to garnish.
func bugCodeRoot(repo string) (string, bool) {
	roots, err := supervise.Roots()
	if err != nil {
		return "", false
	}
	if root := roots[repo]; root != "" {
		return root, true
	}
	if root := roots["garnish"]; root != "" {
		return root, true
	}
	return "", false
}

// formatExcerpt cuts context lines around line (1-based) out of src, numbered
// and tab-expanded so the columns line up, the flagged line marked with an
// arrow. ok is false when line names no line in the file.
func formatExcerpt(src []byte, line, context int) (string, bool) {
	lines := strings.Split(string(normalizeEOL(src)), "\n")
	if line < 1 || line > len(lines) {
		return "", false
	}
	lo := max(1, line-context)
	hi := min(len(lines), line+context)
	width := len(strconv.Itoa(hi))
	var b strings.Builder
	for n := lo; n <= hi; n++ {
		mark := "  "
		if n == line {
			mark = "→ "
		}
		fmt.Fprintf(&b, "%s%*d | %s\n", mark, width, n, strings.ReplaceAll(lines[n-1], "\t", "    "))
	}
	return b.String(), true
}

// --- seeing it properly -----------------------------------------------------

// bugShotDialogViewMult is the height of the full-size window's viewport. The
// dialog owns the screen, so this can be generous where the inline shot can't.
const bugShotDialogViewMult = 145

// bugShotExpander is the affordance for "I can't see that". A detail column is
// a few hundred pixels wide and the evidence is a whole page, so the inline
// shot is a summary however it is framed; this opens the same finding at
// ACTUAL SIZE over the window.
//
// It is an explicit button rather than a click on the picture: the stage takes
// no interaction (its content lives in a coordinate space clicks don't map to),
// so a clickable picture would be an affordance with no visible edge, and the
// one gesture it accepted would be invisible until discovered.
func bugShotExpander(sh bugShot, id string, host core.Widget) core.Widget {
	btn := inputs.NewButton("bug-shot-open-"+id, "Open full size")
	btn.SetVariant(theme.ButtonText)
	btn.SetFlat(true)
	btn.SetIconName(theme.IconZoomIn)
	btn.SubscribeClicked(func() { openBugShotDialog(sh, id, host) })
	return btn
}

// openBugShotDialog rebuilds the finding at actual size in a modal.
//
// It re-stages from source rather than moving the inline stage into the dialog:
// a widget tree cannot be in two places, and re-parsing a page costs a fraction
// of a second on a deliberate click — cheap next to leaving the inline shot
// blank when the dialog closes.
func openBugShotDialog(sh bugShot, id string, host core.Widget) {
	top := host
	for p := top.Parent(); p != nil; p = p.Parent() {
		top = p
	}

	body, note := bugShotFullSize(sh, id)
	if body == nil {
		body = bugPreviewNote(note)
	}

	modal := dialogs.NewDialog("bug-shot-full-" + id)
	modal.Title = bugShotDialogTitle(sh)
	modal.MaxWidthVariant = dialogs.DialogMaxWidthLG
	modal.FullWidth = true
	modal.SetContent(body)
	modal.SetParent(top)

	closeBtn := inputs.NewButton("bug-shot-full-close-"+id, "")
	closeBtn.SetVariant(theme.ButtonIcon)
	closeBtn.SetFlat(true)
	closeBtn.SetIconName(theme.IconClose)
	closeBtn.SubscribeClicked(func() { modal.Close() })
	modal.AddHeaderAction(closeBtn)

	w, h := pickerBounds(top)
	modal.Show(w, h)
}

// bugShotDialogTitle names the full-size dialog after what it stages: the
// pointed-at page, the named widget, or the finding path as before.
func bugShotDialogTitle(sh bugShot) string {
	subject := sh.Path
	if sh.isGenericPageFinding() {
		subject = sh.genericPagePath()
	} else if w := strings.TrimSpace(sh.Widget); w != "" {
		subject = w
	}
	if strings.TrimSpace(sh.Rule) == "" {
		return subject
	}
	if subject == "" {
		return sh.Rule
	}
	return sh.Rule + " — " + subject
}

// bugShotFullSize stages the finding at 1:1 in a tall scrolling window,
// whatever lens the inline shot chose. The dialog has the room, so there is no
// reason to scale. A code finding rebuilds taller rather than scaled.
func bugShotFullSize(sh bugShot, id string) (core.Widget, string) {
	col := bugPreviewColumn("shot-full-" + id)
	var stage *inputs.Stage
	var note string

	if sh.isPageFinding() {
		roots, err := supervise.Roots()
		if err != nil {
			return nil, "The page source isn't reachable from here, so the picture can't be drawn."
		}
		root := roots[sh.Repo]
		if root == "" {
			root = roots["garnish"]
		}
		w, h := sh.size()
		stage, note = stagePage(filepath.Join(root, filepath.FromSlash(sh.Path)), sh.Path, w, h, sh, "full-"+id)
	} else if sh.isGenericPageFinding() {
		roots, err := supervise.Roots()
		if err != nil {
			return nil, "The page source isn't reachable from here, so the picture can't be drawn."
		}
		root := roots[sh.Repo]
		if root == "" {
			root = roots["garnish"]
		}
		page := sh.genericPagePath()
		w, h := sh.size()
		stage, note = stagePage(filepath.Join(root, filepath.FromSlash(page)), page, w, h, sh, "full-"+id)
	} else if sc, ok := sh.scene(); ok {
		stage = stageScene(sc, sh, "full-"+id)
	} else if excerpt, ok := bugCodeExcerpt(sh, "full-"+id, bugCodeDialogRows); ok {
		col.AddChild(bugShotCaption(sh, "code"))
		col.AddChild(excerpt)
		return col, ""
	}
	if stage == nil {
		if note == "" {
			note = "There is nothing to stage for this finding."
		}
		return nil, note
	}

	stage.Zoom = inputs.ZoomActual
	box := bugShotStageWindow("bug-shot-full-view-"+id, stage, bugShotDialogViewMult)

	col.AddChild(bugShotCaption(sh, "page"))
	col.AddChild(box)
	return col, ""
}

// stageIn finds the Stage inside a shot, which is either the stage itself
// (overview lens) or the only child of its scrolling window.
func stageIn(w core.Widget) *inputs.Stage {
	if stage, ok := w.(*inputs.Stage); ok {
		return stage
	}
	for _, c := range w.Children() {
		if stage, ok := c.(*inputs.Stage); ok {
			return stage
		}
	}
	return nil
}

// hasContextMark reports whether the staged picture carries a context outline.
func hasContextMark(w core.Widget) bool {
	stage := stageIn(w)
	if stage == nil {
		return false
	}
	for _, m := range stage.Marks() {
		if m.Kind == inputs.MarkContext {
			return true
		}
	}
	return false
}

// --- staging ---------------------------------------------------------------

// stagePagePair stages the page as it stands, or — once it has actually changed
// against the ref it was filed at — both versions stacked.
//
// The comparison is free for a page finding in a way it never is for a widget
// one: a page is a document, so "before" is a second parse of the file's older
// bytes. No shadow package, no second compile, no relaunch. It appears only
// when there is a difference to show, so it is never a control that does
// nothing.
func stagePagePair(sh bugShot, w, h int, id string) (core.Widget, string) {
	roots, err := supervise.Roots()
	if err != nil {
		return nil, "The page source isn't reachable from here, so the picture can't be drawn. Run garnish from the garnish checkout to see it."
	}
	root := roots[sh.Repo]
	if root == "" {
		root = roots["garnish"]
	}

	after, note := stagePage(filepath.Join(root, filepath.FromSlash(sh.Path)), sh.Path, w, h, sh, "after-"+id)
	if after == nil {
		return nil, note
	}
	afterSig := findingSignature(after)
	ref := sh.beforeRef()
	before := stageRef(root, sh, w, h, ref, "before-"+id)
	beforeSig := ""
	if before != nil {
		beforeSig = findingSignature(before)
	}
	// Show the pair only when the FINDING moved, not merely when the file did.
	// The point of a before/after is to answer "did the fix work"; two identical
	// pictures answer nothing and cost twice the height to say it.
	if before == nil || beforeSig == afterSig {
		if before == nil {
			log.Printf("bugs: no before for %s — missing base_ref or unchanged file since %s; single view", sh.Path, ref)
		} else {
			log.Printf("bugs: before==after for %s at %s; single view", sh.Path, ref)
		}
		return bugShotFrame("page-"+id, after, sh), ""
	}
	// Stacked, not side by side. A page staged at 1000px wide is already being
	// scaled to fit a detail column; halving that again puts it below the size
	// at which anything is legible, and a document scrolls vertically for free.
	col := bugPreviewColumn("shot-pair-" + id)
	col.AddChild(bugPreviewLabeled("shot-before-"+id, "Before — as filed ("+shortRef(ref)+")", bugShotFrame("before-"+id, before, sh)))
	col.AddChild(bugPreviewLabeled("shot-after-"+id, "After — your working tree", bugShotFrame("after-"+id, after, sh)))
	return col, ""
}

// stageGenericPage stages the working-tree page a non-conformance ticket
// points at (data.page or a bare .glimmer.go path). No ref comparison and
// no measured size: the check default is what the stager itself uses, so a
// pointed-at page renders at a size its own widgets were built for.
func stageGenericPage(sh bugShot, id string) (core.Widget, string) {
	roots, err := supervise.Roots()
	if err != nil {
		return nil, "The page source isn't reachable from here, so the picture can't be drawn. Run garnish from the garnish checkout to see it."
	}
	root := roots[sh.Repo]
	if root == "" {
		root = roots["garnish"]
	}
	page := sh.genericPagePath()
	w, h := sh.size()
	stage, note := stagePage(filepath.Join(root, filepath.FromSlash(page)), page, w, h, sh, "generic-"+id)
	if stage == nil {
		return nil, note
	}
	return bugShotFrame("page-"+id, stage, sh), ""
}

func stageScene(sc scenes.Scene, sh bugShot, id string) *inputs.Stage {
	// Honour the scene's own canvas size. It is the size the shot harness
	// rendered at, which is the size the finding was made against — a widget
	// handed the detail column's width instead simply does not misbehave, and
	// the picture then contradicts the ticket.
	w, h := sc.W, sc.H
	stage := inputs.NewStage("bug-shot-scene-" + id)
	var content core.Widget
	if !bugShotGuard(func() { content = sc.Make() }) || content == nil {
		return nil
	}
	if w <= 0 || h <= 0 {
		sz := content.Measure(render.Constraints{})
		w, h = sz.W, sz.H
	}
	bugShotGuard(func() { core.PreviewTree(content) })
	bugShotGuard(func() {
		content.Measure(render.Constraints{MaxW: w, MaxH: h})
		content.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	})
	stage.SetContent(content)
	stage.SetStageSize(w, h)
	annotate(stage, content, w, h, sh)
	relaxStageFloor(stage)
	return stage
}

// relaxStageFloor lowers the stage's intrinsic minimum to its canvas size. The
// floor keeps a scaled-down page legible, but a widget scene is shown
// actual-size at the size its finding was measured at — a floor wider than
// that only inflates the window, and the wash then tints the empty remainder
// as if content had escaped there. Page stages keep the floor: they are the
// ones it was built for.
//
// The floor is read with the hints zeroed: measuring with it in place reports
// the inflated size back, and there would be nothing to relax.
func relaxStageFloor(stage *inputs.Stage) {
	floor := stage.Hints.Min
	stage.Hints.Min = render.Size{}
	natural := stage.Measure(render.Constraints{})
	if natural.W <= 0 || natural.H <= 0 {
		stage.Hints.Min = floor
		return
	}
	stage.Hints.Min.W = min(floor.W, natural.W)
	stage.Hints.Min.H = min(floor.H, natural.H)
}

// annotate marks a staged tree: always the viewport it was laid out in, and
// then whatever the finding is actually about.
//
// Escapes are outlined ONLY for a rule about escapes. They are true wherever
// they occur, but on a contrast finding they are a different bug — one pagecheck
// files its own ticket for — and red boxes read as "this is the problem". A
// picture that points at the wrong thing is worse than one that points at
// nothing.
// annotate marks a staged tree with ONE subject and, when it helps, the frame
// that subject broke out of.
//
// It deliberately does not mark everything that is wrong. A page with a bad
// constraint produces an escape per sibling, and six red boxes ask the reader
// to work out which one the ticket is about — the picture then adds work
// instead of removing it. Every check writes the offending widget's id into its
// message, so the message decides; escapes are only a fallback for a finding
// that names nothing findable.
func annotate(stage *inputs.Stage, root core.Widget, w, h int, sh bugShot) {
	vp := render.Rect{X: 0, Y: 0, W: w, H: h}
	stage.AddMark(inputs.Mark{
		Rect:  vp,
		Label: fmt.Sprintf("%d×%d", w, h),
		Kind:  inputs.MarkViewport,
	})

	var esc []pagecheck.Escape
	bugShotGuard(func() { esc = pagecheck.Escapes(root) })
	parentOf := map[string]render.Rect{}
	for _, e := range esc {
		if _, dup := parentOf[e.ChildID]; !dup {
			parentOf[e.ChildID] = e.Parent
		}
	}

	if id, ok := namedSubject(root, sh.Message); ok {
		markSubject(stage, root, id, parentOf, vp)
		return
	}
	// Nothing named: fall back to the first escape, which at least points
	// somewhere real.
	if len(esc) > 0 {
		markSubject(stage, root, esc[0].ChildID, parentOf, vp)
	}
}

// idToken splits a message into the runes a widget id can be made of, so the
// ids embedded in a finding's prose ("chip vm-fr6-val is a filled pill…") can be
// recovered without depending on each check's sentence grammar.
var idToken = regexp.MustCompile(`[A-Za-z0-9_.-]+`)

// namedSubject is the first widget id the message names that exists in the tree
// and is not an ancestor of a later one. The ancestor rule matters because a
// clipping message names both halves — "child Stepper_step_2 … escapes parent
// Stepper" — and the subject is the child, whichever order they appear in.
func namedSubject(root core.Widget, message string) (string, bool) {
	if message == "" {
		return "", false
	}
	var found []string
	seen := map[string]bool{}
	bugShotGuard(func() {
		for _, tok := range idToken.FindAllString(message, -1) {
			if seen[tok] {
				continue
			}
			if w := core.FindByID(root, tok); w != nil {
				b := w.Bounds()
				if b.W > 0 && b.H > 0 {
					seen[tok] = true
					found = append(found, tok)
				}
			}
		}
	})
	for _, id := range found {
		if !isAncestorOfAny(root, id, found) {
			return id, true
		}
	}
	if len(found) > 0 {
		return found[0], true
	}
	return "", false
}

func isAncestorOfAny(root core.Widget, id string, ids []string) bool {
	w := core.FindByID(root, id)
	if w == nil {
		return false
	}
	for _, other := range ids {
		if other == id {
			continue
		}
		if core.FindByID(w, other) != nil {
			return true
		}
	}
	return false
}

// markSubject outlines one widget, the frame it escaped when it escaped one,
// and — when it sits outside the viewport — draws it a second time so there is
// something to see there at all.
func markSubject(stage *inputs.Stage, root core.Widget, id string, parentOf map[string]render.Rect, vp render.Rect) {
	w := core.FindByID(root, id)
	if w == nil {
		return
	}
	b := w.Bounds()
	if p, ok := parentOf[id]; ok && p != vp {
		stage.AddMark(inputs.Mark{Rect: p, Kind: inputs.MarkContext})
	}
	// No label. The id is long — "canvas-page-side-tabs_tab_Variants" — and the
	// chip carrying it is a filled band painted over the very widget the mark
	// points at. A mark's whole job is to move the eye to a place; naming the
	// place is the caption's, where the text is horizontal, selectable and not
	// covering the evidence.
	stage.AddMark(inputs.Mark{Rect: b, Kind: inputs.MarkTarget})
	// Show what is being lost. The framework culls a child that has left its
	// parent, so without this the outline sits on an empty band and the picture
	// says only "something is missing" — the same thing the ticket text already
	// said, which is why a picture was wanted instead.
	if !rectWithin(b, vp) {
		bugShotGuard(func() { stage.AddReveal(w) })
	}
}

func rectWithin(inner, outer render.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}

// stagePage loads one .glimmer.go file, reproduces the failing layout, and
// returns a Stage annotated with what escapes. The note is the reason there is
// no picture, phrased for a reader of the ticket.
//
// It mirrors the producer (pagecheck.CheckGlimmerFile): a fresh registry per
// file with project widgets registered, parsed leniently. A bare catalog with
// a strict parse fails on the same files the sweep filed from —
// pages/designer.glimmer.go embeds cards.NewTicketChatPanel, which only
// projectwidgets knows — so the ticket that should stage its own page
// reported "Reading ... failed: no catalog entry registered for constructor
// NewTicketChatPanel" instead.
func stagePage(abs, shown string, w, h int, sh bugShot, id string) (*inputs.Stage, string) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(abs, reg)
	if err != nil {
		return nil, fmt.Sprintf("Reading %s failed: %v", shown, err)
	}
	var root core.Widget
	if !bugShotGuard(func() { root = cards.Materialize(reg, doc) }) || root == nil {
		return nil, fmt.Sprintf("%s could not be built outside the designer, so it can't be staged.", shown)
	}
	bugShotGuard(func() { core.PreviewTree(root) })
	if !bugShotGuard(func() {
		root.Measure(render.Constraints{MaxW: w, MaxH: h})
		root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	}) {
		return nil, fmt.Sprintf("Laying %s out at %dx%d panicked, so it can't be staged.", shown, w, h)
	}
	stage := inputs.NewStage("bug-shot-page-" + id)
	stage.SetContent(root)
	stage.SetStageSize(w, h)
	annotate(stage, root, w, h, sh)
	return stage, ""
}

// stageRef stages the page as of a git ref, or nil when there is no comparison
// to draw: no git, or the file has not changed since.
func stageRef(root string, sh bugShot, w, h int, ref, id string) *inputs.Stage {
	page := sh.Path
	old, err := exec.Command("git", "-C", root, "show", ref+":"+page).Output()
	if err != nil {
		return nil
	}
	cur, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(page)))
	if err != nil || bytes.Equal(normalizeEOL(old), normalizeEOL(cur)) {
		return nil
	}
	// goread derives the document's root type from the file it parses, so the
	// older bytes have to reach it under their own base name.
	dir, err := os.MkdirTemp("", "bug-shot-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, filepath.Base(page))
	if os.WriteFile(tmp, old, 0o600) != nil {
		return nil
	}
	stage, _ := stagePage(tmp, page+"@"+ref, w, h, sh, id)
	return stage
}

// findingSignature is what the picture claims, reduced to text: the marks it
// carries. Two stages with the same signature show the same defect, whatever
// else changed in the file between them.
func findingSignature(stage *inputs.Stage) string {
	if stage == nil {
		return ""
	}
	var b strings.Builder
	for _, m := range stage.Marks() {
		if m.Kind == inputs.MarkTarget {
			fmt.Fprintf(&b, "%s@%d,%d %dx%d;", m.Label, m.Rect.X, m.Rect.Y, m.Rect.W, m.Rect.H)
		}
	}
	return b.String()
}

func normalizeEOL(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

// --- the scrolling window --------------------------------------------------

// shotView pairs a scrolling viewport with the stage inside it, so the initial
// scroll can be applied once the viewport's size is actually known.
type shotView struct {
	box   *inputs.Container
	stage *inputs.Stage
}

// wantsOverview reports whether this finding is judged by GEOMETRY rather than
// by appearance. A clipping report is about where things sit relative to each
// other, which reads fine scaled and is meaningless in a slice — you cannot see
// that content left the page while looking at a fifth of the page. A contrast
// or colour report is the opposite: it needs real pixels and only ever concerns
// one widget, so it gets actual size and a scroll.
func (sh bugShot) wantsOverview() bool {
	switch sh.Rule {
	case "clipping", "widget-overlap", "ragged-width", "redundant-nesting", "off-grid-spacing":
		return true
	}
	return false
}

// bugShotFrame gives a stage the lens its finding calls for: the whole picture
// scaled down when the defect is geometric, or actual size in a scrolling
// window when it has to be judged pixel by pixel.
func bugShotFrame(id string, stage *inputs.Stage, sh bugShot) core.Widget {
	if sh.wantsOverview() {
		stage.Zoom = inputs.ZoomFit
		stage.SetStretch(1, 0)
		return stage
	}
	return bugShotScroller(id, stage)
}

// bugShotScroller wraps a stage in a window that scrolls it — and no more.
// The window hugs the stage's natural size up to a cap, so a small scene gets
// a small window instead of a tall empty viewport with the scene floating in
// a corner. The cap is what keeps a page-sized stage a slice of the column.
//
// The height stays width-independent either way: an actual-size stage reports
// its canvas size regardless of the incoming constraint, so measuring it early
// (the editor sizes a fence embed before handing it a width) converges.
func bugShotScroller(id string, stage *inputs.Stage) core.Widget {
	box := bugShotStageWindow("bug-shot-view-"+id, stage, bugShotViewMult)
	bugShotViews = append(bugShotViews, shotView{box: box, stage: stage})
	return box
}

// bugShotStageWindow builds a scrolling window around a stage that hugs the
// stage's canvas size up to maxMult Space tall, sharing the shape between the
// inline shot and the full-size dialog.
//
// The stage rides in a fixed-size holder because a scrolling container lays
// its children at the viewport width, and a stage laid out wider than its
// canvas washes everything outside the viewport mark in the error tint — a
// full-width pink band around a 120px scene. The holder pins the stage to its
// canvas size so the wash stays a margin, whatever the column does.
func bugShotStageWindow(id string, stage *inputs.Stage, maxMult float64) *inputs.Container {
	natural := stage.Measure(render.Constraints{})
	maxH := theme.Active().Tokens.Space(maxMult)
	h := natural.H
	if maxH > 0 && h > maxH {
		h = maxH
	}
	holder := inputs.NewContainer(id + "-frame")
	holder.SetFixedSize(natural.W, natural.H)
	holder.AddChild(stage)
	box := inputs.NewContainer(id)
	box.OverflowX, box.OverflowY = inputs.OverflowAuto, inputs.OverflowAuto
	box.AddChild(holder)
	box.SetFixedSize(0, h)
	box.SetStretch(1, 0)
	return box
}

// bugShotViews collects the windows built during one embed's construction, so
// focusShots can scroll them after the first layout. Reset per embed.
var bugShotViews []shotView

// focusShots scrolls each window to the mark its picture is about. Scrolling to
// the top-left of a 1000px page shows a corner nobody filed a bug against, and
// ScrollTo clamps against metrics that only exist after a layout pass — so this
// runs from the host's first Layout, not at construction.
func focusShots(views []shotView) {
	for _, v := range views {
		p, ok := v.stage.FocusPoint()
		if !ok {
			continue
		}
		// Two thirds down rather than centred: the interesting half of a "content
		// left the frame" picture is what sits ABOVE the point, so give it the
		// room.
		b := v.box.Bounds()
		v.box.ScrollTo(max(0, p.X-b.W/2), max(0, p.Y-b.H*2/3))
	}
}

func bugShotGuard(fn func()) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	fn()
	return true
}

// --- the facts face --------------------------------------------------------

// bugShotFacts is what this panel shows when there is nothing to stage — no
// page, no scene, and no file region to open. A rule about source text with a
// file and line stages the excerpt instead; this is for the remainder.
//
// It used to print Rule / Where / Component / Finding, all four of which the
// ticket body already carries and three of which the reader cannot act on. Two
// copies of the same paragraph is worse than one: it costs the reader a second
// pass to discover the panel added nothing. So it says the one thing the body
// does NOT say — that there is no picture, and why — plus the remedy, which is
// the sentence the picture would have been captioned with.
func bugShotFacts(sh bugShot, id string) core.Widget {
	col := bugPreviewColumn("facts-" + id)
	if c := strings.TrimSpace(sh.Caption); c != "" {
		col.AddChild(bugShotProse(id+"-caption", c))
	} else if a := strings.TrimSpace(sh.AssessmentWhy); a != "" {
		col.AddChild(bugShotProse(id+"-assessment", a))
	}
	col.AddChild(bugPreviewNote(noShotReason(sh)))
	return col
}

// noShotReason says why there is no picture, in the reader's terms rather than
// the renderer's. "No scene is registered" is a fact about this program; "this
// widget has no staged state" is a fact about the widget.
func noShotReason(sh bugShot) string {
	if w := strings.TrimSpace(sh.Widget); w != "" {
		return "The widget " + w + " has no staged state here — add it to the scene library or point the ticket at its page via data.page."
	}
	if len(sh.Shots) > 0 {
		return "The state this was seen in (" + strings.Join(sh.Shots, ", ") + ") could not be built here."
	}
	if sh.Repo == "garnish" {
		return "No staged state exists for this widget, so there is nothing to show — point the ticket at its page (data.page) or a widget state (data.widget) to stage it live."
	}
	return "This finding is about source text, not about anything that gets painted. Point the ticket at a page (data.page) or widget (data.widget) to show it live."
}

// bugShotProse is a wrapping paragraph. Label does not wrap unless asked, and
// an unwrapped sentence in a detail column is a single clipped line — which
// would be an ironic way to present a clipping report.
func bugShotProse(id, text string) core.Widget {
	lbl := inputs.NewLabel("bug-shot-prose-"+id, text)
	lbl.Wrap = true
	lbl.SetTextColor(theme.Active().Tokens.OnSurfaceVariant)
	return lbl
}

// --- the embed -------------------------------------------------------------

var bugShotIDs atomic.Int64

// bugShotEmbed is the fence's renderer. It does all its drawing through the
// exposed widget; Paint stays a no-op.
//
// It carries its own host because it needs one thing a plain swap does not
// have: a hook that fires when the editor first gives the embed real bounds,
// which is the earliest moment a scroll offset can be clamped against a
// viewport that exists.
type bugShotEmbed struct {
	body string
	host *bugShotHost
}

func newBugShotEmbed(body string) *bugShotEmbed {
	e := &bugShotEmbed{body: body, host: newBugShotHost()}
	id := strconv.FormatInt(bugShotIDs.Add(1), 10)
	bugShotViews = nil
	e.host.swap(bugShotContent(parseBugShot(body), id, e.host, true))
	views := bugShotViews
	bugShotViews = nil
	e.host.onFirstLayout = func() { focusShots(views) }
	return e
}

func (e *bugShotEmbed) Kind() string                       { return bugShotFence }
func (e *bugShotEmbed) Body() string                       { return e.body }
func (e *bugShotEmbed) Widget() core.Widget                { return e.host }
func (e *bugShotEmbed) Paint(canvas.Surface, render.Point) {}

// Measure reports the embed's size at the width it was last given. The editor
// takes this size and then overrides its width with the content width, so an
// embed measured unconstrained reports the height of a much wider layout and is
// laid out too tall — the wrapped captions are the part that changes. Feeding
// the last known width back in converges after one pass.
func (e *bugShotEmbed) Measure() render.Size {
	c := render.Constraints{}
	if b := e.host.Bounds(); b.W > 0 {
		c.MaxW = b.W
	}
	return e.host.Measure(c)
}

// bugShotHost is the widget the embed exposes to the editor: a swap/relayout
// host, plus the one-shot hook above.
type bugShotHost struct {
	*core.BaseWidget
	content       core.Widget
	last          render.Rect
	onFirstLayout func()
}

func newBugShotHost() *bugShotHost {
	h := &bugShotHost{BaseWidget: core.NewBaseWidget(fmt.Sprintf("bug-shot-host-%d", bugShotIDs.Add(1)))}
	h.SetSelf(h)
	return h
}

func (h *bugShotHost) swap(c core.Widget) {
	if h.content != nil {
		h.RemoveChild(h.content)
	}
	h.content = c
	h.AddChild(c)
	if b := h.Bounds(); !b.IsEmpty() {
		h.Layout(b)
	}
}

func (h *bugShotHost) Update() {
	if b := h.Bounds(); b != h.last {
		h.Layout(b)
	}
}

func (h *bugShotHost) Layout(r render.Rect) {
	h.SetBounds(r)
	h.last = r
	if h.content != nil {
		h.content.Layout(r)
	}
	if h.onFirstLayout != nil && r.W > 0 && r.H > 0 {
		fn := h.onFirstLayout
		h.onFirstLayout = nil
		fn()
	}
}

func (h *bugShotHost) Measure(c render.Constraints) render.Size {
	if h.content == nil {
		return render.Size{}
	}
	return h.content.Measure(c)
}

// --- small pieces ----------------------------------------------------------

// bugPreviewGapMult spaces the preview column and the before/after pair.
const bugPreviewGapMult = 1

// bugPreviewIDs numbers note labels so repeated embeds never collide.
var bugPreviewIDs atomic.Int64

func bugPreviewColumn(id string) *inputs.Container {
	col := inputs.NewContainer("bug-preview-col-" + id)
	col.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(bugPreviewGapMult)))
	return col
}

func bugPreviewLabeled(id, caption string, w core.Widget) core.Widget {
	tk := theme.Active().Tokens
	col := inputs.NewContainer("bug-preview-cell-" + id)
	col.SetLayout(layout.NewVerticalLayout(tk.Space(1)))
	lbl := inputs.NewLabel("bug-preview-cap-"+id, caption)
	lbl.SetTextColor(tk.OnSurfaceVariant)
	col.AddChild(lbl)
	col.AddChild(w)
	return col
}

func bugPreviewNote(msg string) core.Widget {
	lbl := inputs.NewLabel(fmt.Sprintf("bug-preview-note-%d", bugPreviewIDs.Add(1)), msg)
	lbl.SetTextColor(theme.Active().Tokens.OnSurfaceVariant)
	return lbl
}
