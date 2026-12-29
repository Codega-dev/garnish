package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/bugfeed"
	"example.com/garnish/app/fixevidence"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/ticketchat"
	"example.com/garnish/app/viewer"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// FixEvidence is the bug detail block that shows the fix evidence stored on
// data.evidence: before/after pictures, checks, added tests, the stored diff
// and the decisions the workflow offers from the bug's state. It needs no
// checkout and no component source: every picture and the patch are omni
// Files paths rendered through omni://.
type FixEvidence struct {
	*core.BaseWidget

	record      fixevidence.Record
	hasRecord   bool
	emptyForm   bool
	inlinePatch string

	bugID   string
	state   string
	stateID string
	targets []gqlsource.TransitionTarget

	patchPath    string
	patchText    string
	patchLoaded  bool
	loadingPatch bool

	moving         bool
	reasonVisible  bool
	reasonTargetID string
	reasonTarget   string
	lastActionSig  string

	mu      sync.Mutex
	pending []func()

	// Test seams; nil resolves the package-level defaults at call time.
	transitions   fixTransitionSource
	moveWriter    fixMoveWriter
	commentWriter fixCommentWriter
	readPatch     func(string, func([]byte, error))
	redraw        func(id, stateID, stateName string)
}

// fixTransitionSource is the part of *gqlsource.TransitionOptions the block
// reads: the human-drivable edges out of one workflow state.
type fixTransitionSource interface {
	Targets(stateID string) []gqlsource.TransitionTarget
}

// fixMoveWriter moves a bug to a named target state.
type fixMoveWriter interface {
	Transition(ctx context.Context, bugID, target string) error
}

// fixCommentWriter posts one comment on a bug.
type fixCommentWriter interface {
	Comment(ctx context.Context, bugID, text string) error
}

// lazyFixTransitions builds one shared TransitionOptions on first use so the
// block never fetches during package init and shares the cache across rows.
type lazyFixTransitions struct {
	once sync.Once
	opts *gqlsource.TransitionOptions
}

func (l *lazyFixTransitions) Targets(stateID string) []gqlsource.TransitionTarget {
	l.once.Do(func() {
		cfg := appsettings.Load()
		l.opts = gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)
	})
	return l.opts.Targets(stateID)
}

var (
	fixEvidenceTransitions   fixTransitionSource = &lazyFixTransitions{}
	fixEvidenceMoveWriter                        = func() fixMoveWriter { return bugfeed.FromAppSettings() }
	fixEvidenceCommentWriter                     = func() fixCommentWriter { return gqlCommentWriter{} }
	fixEvidenceReadPatch                         = readOmniPatch
	fixEvidenceRedraw                            = func(id, stateID, stateName string) {}
)

// NewFixEvidence constructs an empty block. SetRecord or SetEmptyForm fills
// it from the bug's row.
func NewFixEvidence(id string) *FixEvidence {
	if id == "" {
		id = "fix-evidence"
	}
	f := &FixEvidence{BaseWidget: core.NewBaseWidget(id)}
	f.SetSelf(f)
	f.Build()
	f.styleDiffText()
	f.OnUpdate = f.onUpdate
	return f
}

// styleDiffText gives the diff view the code role's monospace face. It lives
// beside Build rather than in the designer-owned method so a designer save
// preserves it: the text is read-only, non-selectable and has no edit
// affordances, and only this code role sets its type.
func (f *FixEvidence) styleDiffText() {
	label, _ := f.child(f.ID() + "-diff-text").(*inputs.Label)
	if label == nil {
		return
	}
	ts := theme.Active().Tokens.EditorTextStyles[theme.EditorTextStyleCode]
	label.TextAttr = &render.TextAttr{
		FontSize:     ts.FontSize,
		Weight:       ts.Weight,
		FontFamily:   ts.FontFamily,
		Proportional: false,
	}
}

// SetRecord fills the block from a decoded evidence record and the bug's
// current workflow state.
func (f *FixEvidence) SetRecord(rec fixevidence.Record, bugID, state, stateID string) {
	f.record = rec
	f.hasRecord = true
	f.emptyForm = false
	f.inlinePatch = ""
	f.bugID = strings.TrimSpace(bugID)
	f.state = strings.ToLower(strings.TrimSpace(state))
	f.stateID = strings.TrimSpace(stateID)
	f.patchPath = ""
	f.patchText = ""
	f.patchLoaded = false
	f.loadingPatch = false
	f.moving = false
	f.reasonVisible = false
	f.reasonTargetID = ""
	f.reasonTarget = ""
	f.lastActionSig = ""
	f.refresh()
}

// SetEmptyForm fills the block for a bug awaiting a fix decision that has no
// recorded evidence yet. A non-empty patch becomes the Diff section.
func (f *FixEvidence) SetEmptyForm(patch, bugID, state, stateID string) {
	f.record = fixevidence.Record{}
	f.hasRecord = false
	f.emptyForm = true
	f.inlinePatch = patch
	f.bugID = strings.TrimSpace(bugID)
	f.state = strings.ToLower(strings.TrimSpace(state))
	f.stateID = strings.TrimSpace(stateID)
	f.patchPath = ""
	f.patchText = ""
	f.patchLoaded = false
	f.loadingPatch = false
	f.moving = false
	f.reasonVisible = false
	f.reasonTargetID = ""
	f.reasonTarget = ""
	f.lastActionSig = ""
	f.refresh()
}

func (f *FixEvidence) post(fn func()) {
	f.mu.Lock()
	f.pending = append(f.pending, fn)
	f.mu.Unlock()
}

func (f *FixEvidence) drain() {
	f.mu.Lock()
	q := f.pending
	f.pending = nil
	f.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (f *FixEvidence) onUpdate() {
	f.drain()
	if f.state != "fix_proposed" && f.state != "applied" {
		return
	}
	targets := f.currentTargets()
	sig := targetSignature(targets)
	if sig != f.lastActionSig {
		f.targets = targets
		f.lastActionSig = sig
		f.applyActions(targets)
		f.Repaint()
	}
}

func (f *FixEvidence) refresh() {
	tk := theme.Active().Tokens
	_ = tk

	if label, _ := f.child(f.ID() + "-empty").(*inputs.Label); label != nil {
		label.SetVisible(f.emptyForm)
	}

	metaText := ""
	if !f.emptyForm {
		metaText = recordMetaLine(f.record)
	}
	if meta, _ := f.child(f.ID() + "-meta").(*inputs.Label); meta != nil {
		meta.SetText(metaText)
		meta.SetVisible(metaText != "")
	}

	shotCount := 0
	omitted := 0
	checkCount := 0
	testCount := 0
	noteText := ""
	if !f.emptyForm {
		shotCount = len(f.record.Shots)
		omitted = f.record.ShotsOmitted
		checkCount = len(f.record.Checks)
		testCount = len(f.record.Tests)
		noteText = f.record.Note
	}
	if shots, _ := f.child(f.ID() + "-shots").(*inputs.Container); shots != nil {
		shots.SetVisible(shotCount > 0)
	}
	if om, _ := f.child(f.ID() + "-omitted").(*inputs.Label); om != nil {
		if omitted > 0 {
			om.SetText(fmt.Sprintf("+%d more pictures not shown", omitted))
			om.SetVisible(true)
		} else {
			om.SetText("")
			om.SetVisible(false)
		}
	}
	if checks, _ := f.child(f.ID() + "-checks").(*inputs.Container); checks != nil {
		checks.SetVisible(checkCount > 0)
	}
	if head, _ := f.child(f.ID() + "-tests-heading").(*inputs.Label); head != nil {
		head.SetVisible(testCount > 0)
	}
	if tests, _ := f.child(f.ID() + "-tests").(*inputs.Container); tests != nil {
		tests.SetVisible(testCount > 0)
	}
	if note, _ := f.child(f.ID() + "-note").(*inputs.Label); note != nil {
		note.SetText(noteText)
		note.SetVisible(noteText != "")
	}

	f.bindData()
	f.refreshDiff()
	f.refreshReason()
	f.refreshActions()
	f.Repaint()
}

func (f *FixEvidence) child(id string) core.Widget {
	return core.FindByID(f, id)
}

func (f *FixEvidence) refreshDiff() {
	f.styleDiffText()
	acc, _ := f.child(f.ID() + "-diff").(*inputs.Accordion)
	if acc == nil {
		return
	}
	textLabel, _ := f.child(f.ID() + "-diff-text").(*inputs.Label)
	truncLabel, _ := f.child(f.ID() + "-diff-truncated").(*inputs.Label)

	if f.emptyForm {
		f.patchPath = ""
		f.loadingPatch = false
		f.patchText = f.inlinePatch
		f.patchLoaded = strings.TrimSpace(f.inlinePatch) != ""
		if !f.patchLoaded {
			acc.SetVisible(false)
			if textLabel != nil {
				textLabel.SetText("")
				textLabel.SetVisible(false)
			}
			if truncLabel != nil {
				truncLabel.SetVisible(false)
			}
			return
		}
		acc.SetTitle("Diff")
		acc.SetVisible(true)
		if textLabel != nil {
			textLabel.SetText(f.patchText)
			textLabel.SetVisible(true)
		}
		if truncLabel != nil {
			truncLabel.SetVisible(false)
		}
		return
	}

	d := f.record.Diff
	hasDiff := d.Files != 0 || d.Added != 0 || d.Removed != 0 || d.PatchPath != "" || d.PatchTruncated
	if !hasDiff {
		acc.SetVisible(false)
		if textLabel != nil {
			textLabel.SetText("")
			textLabel.SetVisible(false)
		}
		if truncLabel != nil {
			truncLabel.SetVisible(false)
		}
		return
	}
	acc.SetVisible(true)
	title := "Diff"
	if d.Files != 0 || d.Added != 0 || d.Removed != 0 {
		title += "    " + diffSummary(d)
	}
	acc.SetTitle(title)
	if f.patchPath != d.PatchPath {
		f.patchPath = d.PatchPath
		f.patchText = ""
		f.patchLoaded = false
		f.loadingPatch = false
	}
	if truncLabel != nil {
		truncLabel.SetVisible(d.PatchTruncated)
	}
	if textLabel != nil {
		if d.PatchPath != "" && f.patchLoaded {
			textLabel.SetText(f.patchText)
			textLabel.SetVisible(f.patchText != "")
		} else {
			textLabel.SetText("")
			textLabel.SetVisible(false)
		}
	}
	if acc.Expanded && d.PatchPath != "" {
		f.ensurePatchLoaded()
	}
}

func (f *FixEvidence) onDiffToggled(open bool) {
	if !open {
		return
	}
	if f.emptyForm {
		return
	}
	if f.record.Diff.PatchPath != "" {
		f.ensurePatchLoaded()
	}
}

func (f *FixEvidence) ensurePatchLoaded() {
	if f.loadingPatch || f.patchLoaded || f.patchPath == "" {
		return
	}
	f.loadingPatch = true
	path := f.patchPath
	load := f.readPatch
	if load == nil {
		load = fixEvidenceReadPatch
	}
	go load(path, func(data []byte, err error) {
		f.post(func() {
			if f.patchPath != path {
				return
			}
			f.loadingPatch = false
			f.patchLoaded = true
			if err != nil {
				f.patchText = "Could not load the diff: " + err.Error()
			} else {
				f.patchText = string(data)
			}
			if textLabel, _ := f.child(f.ID() + "-diff-text").(*inputs.Label); textLabel != nil {
				textLabel.SetText(f.patchText)
				textLabel.SetVisible(f.patchText != "")
			}
			f.Repaint()
		})
	})
}

func (f *FixEvidence) currentTargets() []gqlsource.TransitionTarget {
	if f.stateID == "" || (f.state != "fix_proposed" && f.state != "applied") {
		return nil
	}
	src := f.transitions
	if src == nil {
		src = fixEvidenceTransitions
	}
	if src == nil {
		return nil
	}
	return src.Targets(f.stateID)
}

func targetSignature(targets []gqlsource.TransitionTarget) string {
	var b strings.Builder
	for _, t := range targets {
		b.WriteString(t.StateID)
		b.WriteByte('|')
		b.WriteString(t.StateName)
		b.WriteByte('|')
		b.WriteString(t.Verb)
		b.WriteByte('\n')
	}
	return b.String()
}

func normalizeTargetName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func matchTarget(targets []gqlsource.TransitionTarget, name string) (gqlsource.TransitionTarget, bool) {
	want := normalizeTargetName(name)
	for _, t := range targets {
		if normalizeTargetName(t.StateName) == want {
			return t, true
		}
	}
	return gqlsource.TransitionTarget{}, false
}

func (f *FixEvidence) refreshActions() {
	targets := f.currentTargets()
	f.targets = targets
	f.lastActionSig = targetSignature(targets)
	f.applyActions(targets)
}

func (f *FixEvidence) applyActions(targets []gqlsource.TransitionTarget) {
	var approveOK, requestOK, verifyOK, rejectOK bool
	switch f.state {
	case "fix_proposed":
		_, approveOK = matchTarget(targets, "fix_approved")
		_, requestOK = matchTarget(targets, "changes_requested")
	case "applied":
		_, verifyOK = matchTarget(targets, "implemented")
		_, rejectOK = matchTarget(targets, "changes_requested")
	}
	setButton := func(id string, visible bool) {
		if b, _ := f.child(f.ID() + id).(*inputs.Button); b != nil {
			b.SetVisible(visible)
			b.SetEnabled(!f.moving)
		}
	}
	setButton("-approve", approveOK)
	setButton("-request", requestOK)
	setButton("-verify", verifyOK)
	setButton("-reject", rejectOK)
	if row, _ := f.child(f.ID() + "-actions").(*inputs.Container); row != nil {
		row.SetVisible(approveOK || requestOK || verifyOK || rejectOK)
	}
}

func (f *FixEvidence) refreshReason() {
	visible := f.reasonVisible
	if row, _ := f.child(f.ID() + "-reason").(*inputs.Container); row != nil {
		row.SetVisible(visible)
	}
	text := ""
	if inp, _ := f.child(f.ID() + "-reason-input").(*inputs.TextInput); inp != nil {
		text = inp.Text()
	}
	if send, _ := f.child(f.ID() + "-send").(*inputs.Button); send != nil {
		send.SetEnabled(!f.moving && strings.TrimSpace(text) != "")
	}
}

func (f *FixEvidence) clickApprove() {
	if t, ok := matchTarget(f.targets, "fix_approved"); ok {
		f.beginMove("", t)
	}
}

func (f *FixEvidence) clickVerify() {
	if t, ok := matchTarget(f.targets, "implemented"); ok {
		f.beginMove("", t)
	}
}

func (f *FixEvidence) clickRequestChanges() {
	if t, ok := matchTarget(f.targets, "changes_requested"); ok {
		f.revealReason(t)
	}
}

func (f *FixEvidence) clickReject() {
	if t, ok := matchTarget(f.targets, "changes_requested"); ok {
		f.revealReason(t)
	}
}

func (f *FixEvidence) revealReason(t gqlsource.TransitionTarget) {
	f.reasonTargetID = t.StateID
	f.reasonTarget = t.StateName
	f.reasonVisible = true
	f.refreshReason()
	f.Repaint()
}

func (f *FixEvidence) sendReason() {
	if f.moving || f.reasonTarget == "" {
		return
	}
	inp, _ := f.child(f.ID() + "-reason-input").(*inputs.TextInput)
	if inp == nil {
		return
	}
	text := inp.Text()
	if strings.TrimSpace(text) == "" {
		return
	}
	f.beginMove(text, gqlsource.TransitionTarget{StateID: f.reasonTargetID, StateName: f.reasonTarget})
}

func (f *FixEvidence) beginMove(comment string, target gqlsource.TransitionTarget) {
	if f.moving || f.bugID == "" || target.StateName == "" {
		return
	}
	f.moving = true
	f.applyActions(f.targets)
	f.refreshReason()
	bugID := f.bugID
	commenter := f.commentWriter
	if commenter == nil {
		commenter = fixEvidenceCommentWriter()
	}
	mover := f.moveWriter
	if mover == nil {
		mover = fixEvidenceMoveWriter()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if comment != "" {
			if err := commenter.Comment(ctx, bugID, comment); err != nil {
				f.post(func() { f.finishFailure(err) })
				return
			}
		}
		if err := mover.Transition(ctx, bugID, target.StateName); err != nil {
			f.post(func() { f.finishFailure(err) })
			return
		}
		f.post(func() { f.finishSuccess(bugID, target.StateID, target.StateName) })
	}()
}

func (f *FixEvidence) finishFailure(err error) {
	f.moving = false
	f.applyActions(f.targets)
	f.refreshReason()
	if err != nil {
		f.showAlert(err.Error())
	}
	f.Repaint()
}

func (f *FixEvidence) finishSuccess(id, stateID, stateName string) {
	f.moving = false
	f.applyActions(f.targets)
	f.refreshReason()
	redraw := f.redraw
	if redraw == nil {
		redraw = fixEvidenceRedraw
	}
	if redraw != nil {
		redraw(id, stateID, stateName)
	}
	f.Repaint()
}

func (f *FixEvidence) showAlert(msg string) {
	if strings.TrimSpace(msg) == "" {
		return
	}
	root := core.RootOf(f)
	if root == nil {
		return
	}
	if alert, _ := core.FindByID(root, "tickets-alert").(*inputs.NotificationList); alert != nil {
		alert.ShowError(msg)
	}
}

// firstShotPath returns the first non-empty path, used for the scene label
// fallback when the record names no scene.
func firstShotPath(paths ...string) string {
	for _, p := range paths {
		if strings.TrimSpace(p) != "" {
			return p
		}
	}
	return ""
}

func shotCaption(s fixevidence.Shot) string {
	var caption string
	switch strings.ToLower(strings.TrimSpace(s.Status)) {
	case "changed":
		caption = fmt.Sprintf("%s of %s pixels changed", thousands(s.Changed), thousands(s.Total))
	case "added":
		caption = "new picture"
	case "removed":
		caption = "picture removed"
	case "unchanged":
		caption = "unchanged by this fix"
	}
	if s.SizeChanged {
		caption += " (size changed)"
	}
	if s.Note != "" {
		if caption != "" {
			caption += " · " + s.Note
		} else {
			caption = s.Note
		}
	}
	return caption
}

func thousands(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	raw := fmt.Sprintf("%d", n)
	var out strings.Builder
	for i, r := range raw {
		if i > 0 && (len(raw)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(r)
	}
	if neg {
		return "-" + out.String()
	}
	return out.String()
}

func testRegression(regression string) (icon string, tone theme.ColorToken, text string) {
	switch strings.ToLower(strings.TrimSpace(regression)) {
	case "fail":
		return theme.IconCheckCircle, theme.ColorPrimary, "failed before the fix"
	case "no_build":
		return theme.IconCheckCircle, theme.ColorPrimary, "did not build before the fix"
	case "pass":
		return theme.IconWarning, theme.ColorError, "passes without the fix"
	default:
		return theme.IconInfo, theme.ColorOnSurfaceVariant, "not checked"
	}
}

func shortRef7(ref string) string {
	ref = strings.TrimSpace(ref)
	if len(ref) > 7 {
		return ref[:7]
	}
	return ref
}

func formatEvidenceAt(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Local().Format("02 Jan 15:04")
		}
	}
	return raw
}

func recordMetaLine(rec fixevidence.Record) string {
	var parts []string
	if repo := strings.TrimSpace(rec.Repo); repo != "" {
		parts = append(parts, repo)
	}
	before, after := strings.TrimSpace(rec.BeforeRef), strings.TrimSpace(rec.AfterRef)
	switch {
	case before != "" && after != "":
		parts = append(parts, shortRef7(before)+" -> "+shortRef7(after))
	case before != "":
		parts = append(parts, shortRef7(before))
	case after != "":
		parts = append(parts, shortRef7(after))
	}
	if at := formatEvidenceAt(rec.At); at != "" {
		parts = append(parts, at)
	}
	return strings.Join(parts, "    ")
}

func diffSummary(d fixevidence.Diff) string {
	word := "files"
	if d.Files == 1 {
		word = "file"
	}
	return fmt.Sprintf("%d %s, +%d -%d", d.Files, word, d.Added, d.Removed)
}

// gqlCommentWriter posts a comment through the same createTicketComments
// mutation the ticket thread uses, as the signed-in viewer.
type gqlCommentWriter struct{}

func (gqlCommentWriter) Comment(ctx context.Context, bugID, text string) error {
	client := gql.ClientFromAppSettings()
	groupID, err := ticketchat.ResolveGroupID(ctx, client)
	if err != nil {
		return err
	}
	authorID, err := viewer.ID(ctx, client)
	if err != nil {
		return err
	}
	raw, err := client.Execute(ctx,
		`mutation($in: TicketCommentsCreateInput!){ createTicketComments(input:$in){ id } }`,
		map[string]any{"in": map[string]any{
			"groupId":  groupID,
			"ticketId": bugID,
			"authorId": authorID,
			"body":     text,
		}})
	if err != nil {
		return fmt.Errorf("post ticket comment: %w", err)
	}
	var resp struct {
		Create struct {
			ID string `json:"id"`
		} `json:"createTicketComments"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("decode createTicketComments: %w", err)
	}
	if strings.TrimSpace(resp.Create.ID) == "" {
		return fmt.Errorf("createTicketComments returned no id")
	}
	return nil
}

// readOmniPatch reads a stored patch file through the omni Files source.
// UploadsFS resolves a path only after one directory listing, so the read warms
// the cache first. It blocks, so callers run it off the UI goroutine.
func readOmniPatch(path string, done func([]byte, error)) {
	fsys := omnifs.NewUploadsFS(gql.ClientFromAppSettings())
	p := "/" + strings.TrimPrefix(strings.TrimPrefix(path, "omni://"), "/")
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	fsys.ReadDir("/", "", func(_ []files.FileEntry, err error) {
		if err != nil {
			ch <- result{err: err}
			return
		}
		fsys.ReadFile(p, "", func(data []byte, err error) {
			ch <- result{data: data, err: err}
		})
	})
	deadline := time.After(20 * time.Second)
	for {
		fsys.Poll()
		select {
		case r := <-ch:
			done(r.data, r.err)
			return
		case <-deadline:
			done(nil, fmt.Errorf("timed out reading %s", p))
			return
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
}
