package pages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/fixevidence"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

type fakeFixTransitions struct {
	byState map[string][]gqlsource.TransitionTarget
}

func (f fakeFixTransitions) Targets(stateID string) []gqlsource.TransitionTarget {
	return f.byState[stateID]
}

type fakeFixMoveWriter struct {
	mu      sync.Mutex
	calls   []string
	err     error
	started chan string
	gate    chan struct{}
	order   *[]string
	orderMu *sync.Mutex
}

func (w *fakeFixMoveWriter) Transition(_ context.Context, bugID, target string) error {
	if w.order != nil {
		w.orderMu.Lock()
		*w.order = append(*w.order, "move:"+bugID+":"+target)
		w.orderMu.Unlock()
	}
	w.mu.Lock()
	w.calls = append(w.calls, bugID+":"+target)
	w.mu.Unlock()
	if w.started != nil {
		select {
		case w.started <- target:
		default:
		}
	}
	if w.gate != nil {
		<-w.gate
	}
	return w.err
}

func (w *fakeFixMoveWriter) callsCopy() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.calls...)
}

type fakeFixCommentWriter struct {
	mu      sync.Mutex
	calls   []string
	err     error
	order   *[]string
	orderMu *sync.Mutex
}

func (w *fakeFixCommentWriter) Comment(_ context.Context, bugID, text string) error {
	if w.order != nil {
		w.orderMu.Lock()
		*w.order = append(*w.order, "comment:"+bugID+":"+text)
		w.orderMu.Unlock()
	}
	w.mu.Lock()
	w.calls = append(w.calls, bugID+":"+text)
	w.mu.Unlock()
	return w.err
}

func (w *fakeFixCommentWriter) callsCopy() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.calls...)
}

func fw(t *testing.T, f *FixEvidence, suffix string) core.Widget {
	t.Helper()
	w := core.FindByID(f, f.ID()+suffix)
	if w == nil {
		t.Fatalf("widget %q missing", f.ID()+suffix)
	}
	return w
}

func fwVisible(t *testing.T, f *FixEvidence, suffix string) bool {
	t.Helper()
	return fw(t, f, suffix).Base().IsVisible()
}

func fwLabel(t *testing.T, f *FixEvidence, suffix string) *inputs.Label {
	t.Helper()
	w, ok := fw(t, f, suffix).(*inputs.Label)
	if !ok {
		t.Fatalf("widget %q is %T, want *inputs.Label", f.ID()+suffix, fw(t, f, suffix))
	}
	return w
}

func fwButton(t *testing.T, f *FixEvidence, suffix string) *inputs.Button {
	t.Helper()
	w, ok := fw(t, f, suffix).(*inputs.Button)
	if !ok {
		t.Fatalf("widget %q is %T, want *inputs.Button", f.ID()+suffix, fw(t, f, suffix))
	}
	return w
}

func waitFixEvidence(t *testing.T, f *FixEvidence, what string, done func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, what, func() { f.Update() }, done)
}

func walkFixEvidence(w core.Widget, fn func(core.Widget)) {
	if w == nil {
		return
	}
	fn(w)
	for _, c := range w.Children() {
		walkFixEvidence(c, fn)
	}
}

func TestFixEvidence_ShowsShotsChecksTestsAndDiff(t *testing.T) {
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	f := NewFixEvidence("fe")
	patchPathCh := make(chan string, 1)
	f.readPatch = func(path string, done func([]byte, error)) {
		patchPathCh <- path
		done([]byte("diff --git a/x b/x\n+ok\n"), nil)
	}
	data := map[string]any{"evidence": map[string]any{
		"version":    1,
		"source":     "epic",
		"repo":       "glimmer",
		"before_ref": "1a2b3c4d5e6f",
		"after_ref":  "5d6e7f8a9b0c",
		"at":         "2026-12-22T09:14:00Z",
		"shots": []any{
			map[string]any{
				"name": "docs/shots/badge-small.png", "scene": "badge-small", "status": "changed",
				"before": "shots/before.png", "after": "shots/after.png", "diff": "shots/changed.png",
				"changed_pixels": 212, "total_pixels": 43200,
			},
			map[string]any{
				"name": "docs/shots/textinput-outlined.png", "scene": "textinput-outlined", "status": "unchanged",
				"size_changed": true, "note": "kept its size", "after": "shots/unchanged-after.png",
			},
			map[string]any{"name": "docs/shots/added-card.png", "scene": "added-card", "status": "added", "after": "shots/added.png"},
			map[string]any{"name": "docs/shots/removed-row.png", "scene": "removed-row", "status": "removed", "before": "shots/removed.png"},
		},
		"shots_omitted": 3,
		"checks": []any{
			map[string]any{"name": "judge", "ok": true, "detail": "Epic 1140 was accepted"},
			map[string]any{"name": "gates", "ok": false, "detail": "vet failed"},
		},
		"tests_added": []any{
			"inputs:TestBadgeLabelFitsSmall",
			"inputs:TestBadgeToolbar",
			"inputs:TestBadgeTooltip",
			"inputs:TestBadgeUnknown",
		},
		"regression": []any{
			map[string]any{"test": "inputs:TestBadgeLabelFitsSmall", "before": "fail", "after": "pass", "detail": ""},
			map[string]any{"test": "inputs:TestBadgeToolbar", "before": "no_build", "after": "pass", "detail": ""},
			map[string]any{"test": "inputs:TestBadgeTooltip", "before": "pass", "after": "pass", "detail": ""},
		},
		"diff": map[string]any{"files": 3, "added": 25, "removed": 4, "patch_path": "bugs/1/fix.patch", "patch_truncated": true},
		"note": "the diff is complete",
	}}
	rec, ok := fixevidence.Decode(data)
	if !ok {
		t.Fatal("Decode refused a contract-shaped data.evidence record")
	}
	if len(rec.Tests) != 4 || rec.Tests[0].Name != "inputs:TestBadgeLabelFitsSmall" || rec.Tests[0].Regression != "fail" || rec.Tests[0].After != "pass" {
		t.Fatalf("decoded tests = %+v", rec.Tests)
	}
	if rec.Tests[3].Regression != "" {
		t.Errorf("test without regression entry Regression = %q, want empty", rec.Tests[3].Regression)
	}
	f.SetRecord(rec, "bug-1", "fix_proposed", "st-proposed")

	if got := fwLabel(t, f, "-heading").Text; got != "Fix evidence" {
		t.Errorf("heading = %q", got)
	}
	meta := fwLabel(t, f, "-meta")
	if !meta.IsVisible() || !strings.Contains(meta.Text, "glimmer") ||
		!strings.Contains(meta.Text, "1a2b3c4") || !strings.Contains(meta.Text, "5d6e7f8") {
		t.Errorf("meta = %q visible=%v", meta.Text, meta.IsVisible())
	}
	if fwLabel(t, f, "-empty").IsVisible() {
		t.Error("empty label visible on a populated record")
	}
	if !fwVisible(t, f, "-shots") {
		t.Error("shots section hidden")
	}
	for i, want := range []string{
		"212 of 43,200 pixels changed",
		"unchanged by this fix (size changed) · kept its size",
		"new picture",
		"picture removed",
	} {
		caption := fwLabel(t, f, "-shot-"+strconv.Itoa(i)+"-caption")
		if caption.Text != want {
			t.Errorf("shot %d caption = %q, want %q", i, caption.Text, want)
		}
	}
	// All three changed pictures carry omni:// paths, FitContain and their labels.
	for _, pic := range []struct{ suffix, label string }{
		{"-shot-0-picture-before", "Before"},
		{"-shot-0-picture-after", "After"},
		{"-shot-0-picture-changed", "Changed"},
	} {
		if got := fwLabel(t, f, pic.suffix+"-label").Text; got != pic.label {
			t.Errorf("%s label = %q, want %q", pic.suffix, got, pic.label)
		}
		img, ok := fw(t, f, pic.suffix+"-image").(*inputs.Image)
		if !ok {
			t.Fatalf("%s image is %T", pic.suffix, fw(t, f, pic.suffix+"-image"))
		}
		if img.Fit != inputs.FitContain {
			t.Errorf("%s Fit = %v, want FitContain", pic.suffix, img.Fit)
		}
		if !strings.HasPrefix(img.Path(), "omni://") {
			t.Errorf("%s path = %q, want omni://", pic.suffix, img.Path())
		}
	}
	if got := fwLabel(t, f, "-omitted").Text; got != "+3 more pictures not shown" {
		t.Errorf("omitted = %q", got)
	}
	if !fwVisible(t, f, "-checks") {
		t.Error("checks section hidden")
	}
	if icon, _ := fw(t, f, "-check-0-icon").(*inputs.Label); icon == nil || icon.IconName != theme.IconCheckCircle {
		t.Errorf("passed check icon = %v", icon)
	}
	if icon, _ := fw(t, f, "-check-1-icon").(*inputs.Label); icon == nil || icon.IconName != theme.IconError {
		t.Errorf("failed check icon = %v", icon)
	}
	if got := fwLabel(t, f, "-check-0-detail").Text; got != "Epic 1140 was accepted" {
		t.Errorf("check detail = %q", got)
	}
	if !fwLabel(t, f, "-tests-heading").IsVisible() || !fwVisible(t, f, "-tests") {
		t.Error("tests heading/container hidden")
	}
	for i, want := range []string{
		"failed before the fix",
		"did not build before the fix",
		"passes without the fix",
		"not checked",
	} {
		if got := fwLabel(t, f, "-test-"+strconv.Itoa(i)+"-result").Text; got != want {
			t.Errorf("test %d result = %q, want %q", i, got, want)
		}
	}
	if icon, _ := fw(t, f, "-test-0-icon").(*inputs.Label); icon == nil || icon.IconName != theme.IconCheckCircle {
		t.Errorf("fail test icon = %v", icon)
	}
	if icon, _ := fw(t, f, "-test-2-icon").(*inputs.Label); icon == nil || icon.IconName != theme.IconWarning {
		t.Errorf("pass test icon = %v", icon)
	}
	if !fwLabel(t, f, "-note").IsVisible() || fwLabel(t, f, "-note").Text != "the diff is complete" {
		t.Error("record note not shown")
	}

	acc, _ := fw(t, f, "-diff").(*inputs.Accordion)
	if acc == nil || !acc.IsVisible() {
		t.Fatal("diff accordion missing or hidden")
	}
	if acc.Expanded {
		t.Error("diff accordion should start collapsed")
	}
	if !strings.Contains(acc.Title, "Diff") || !strings.Contains(acc.Title, "3 files, +25 -4") {
		t.Errorf("diff title = %q, want Diff + 3 files, +25 -4", acc.Title)
	}
	diffText := fwLabel(t, f, "-diff-text")
	if diffText.TextAttr == nil || diffText.TextAttr.Proportional {
		t.Error("diff text is not a monospace text view")
	}
	if !fwLabel(t, f, "-diff-truncated").IsVisible() {
		t.Error("truncated line hidden despite patch_truncated")
	}

	acc.Toggle()
	var gotPath string
	select {
	case gotPath = <-patchPathCh:
	case <-time.After(2 * time.Second):
		t.Fatal("opening the diff did not load the patch")
	}
	if gotPath != "bugs/1/fix.patch" {
		t.Errorf("patch load path = %q", gotPath)
	}
	waitFixEvidence(t, f, "patch text", func() bool {
		return strings.Contains(diffText.Text, "+ok")
	})
	if !diffText.IsVisible() {
		t.Error("loaded diff text hidden")
	}
}

func TestFixEvidence_NeedsNoCheckout(t *testing.T) {
	prevTransitions := fixEvidenceTransitions
	fixEvidenceTransitions = fakeFixTransitions{byState: map[string][]gqlsource.TransitionTarget{
		"st-2": {{StateID: "st-approved", StateName: "fix_approved", Verb: "Approve fix"}},
	}}
	t.Cleanup(func() { fixEvidenceTransitions = prevTransitions })

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	row := map[string]any{
		"id":      "bug-2",
		"kind":    "bugs",
		"state":   map[string]any{"name": "fix_proposed"},
		"stateId": "st-2",
		"data": map[string]any{"evidence": map[string]any{
			"version": 1,
			"shots": []any{map[string]any{
				"name":           "docs/shots/badge-small.png",
				"scene":          "badge-small",
				"status":         "changed",
				"before":         "shots/before.png",
				"after":          "shots/after.png",
				"diff":           "shots/changed.png",
				"changed_pixels": 212,
				"total_pixels":   43200,
			}},
		}},
	}
	w := stageBeforeAfter("host", "bug-2", row)
	f, ok := w.(*FixEvidence)
	if !ok {
		t.Fatalf("stageBeforeAfter returned %T, want *FixEvidence", w)
	}
	images := 0
	walkFixEvidence(f, func(w core.Widget) {
		img, ok := w.(*inputs.Image)
		if !ok {
			return
		}
		images++
		if got := img.Path(); !strings.HasPrefix(got, "omni://") {
			t.Errorf("image path = %q, want omni:// with no local source", got)
		}
	})
	if images != 3 {
		t.Errorf("staged %d images, want 3", images)
	}
}

func TestFixEvidence_ActionsFollowTheStateAndTheServer(t *testing.T) {
	transitions := fakeFixTransitions{byState: map[string][]gqlsource.TransitionTarget{
		"st-proposed": {
			{StateID: "st-approved", StateName: "fix_approved", Verb: "Approve fix"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Request changes"},
		},
		"st-applied": {
			{StateID: "st-implemented", StateName: "implemented", Verb: "Verify"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Reject fix"},
		},
		"st-only-approved": {
			{StateID: "st-approved", StateName: "fix_approved", Verb: "Approve fix"},
		},
		"st-empty": nil,
	}}
	f := NewFixEvidence("fe")
	f.transitions = transitions

	// fix_proposed: Approve fix is the Filled primary, Request changes Outlined.
	f.SetRecord(fixevidence.Record{}, "bug-1", "fix_proposed", "st-proposed")
	approve := fwButton(t, f, "-approve")
	request := fwButton(t, f, "-request")
	verify := fwButton(t, f, "-verify")
	reject := fwButton(t, f, "-reject")
	if !approve.IsVisible() || approve.Variant != theme.ButtonFilled {
		t.Errorf("approve visible=%v variant=%v, want visible Filled", approve.IsVisible(), approve.Variant)
	}
	if !request.IsVisible() || request.Variant != theme.ButtonOutlined {
		t.Errorf("request visible=%v variant=%v, want visible Outlined", request.IsVisible(), request.Variant)
	}
	if verify.IsVisible() || reject.IsVisible() {
		t.Error("applied-state buttons visible from fix_proposed")
	}
	if !fwVisible(t, f, "-actions") {
		t.Error("action row hidden with offered transitions")
	}

	started := make(chan string, 1)
	gate := make(chan struct{})
	mover := &fakeFixMoveWriter{started: started, gate: gate}
	redrawn := make(chan [3]string, 1)
	f.moveWriter = mover
	f.redraw = func(id, stateID, stateName string) {
		redrawn <- [3]string{id, stateID, stateName}
	}
	approve.TriggerClick()
	select {
	case got := <-started:
		if got != "fix_approved" {
			t.Errorf("move target = %q, want fix_approved", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("approve click did not reach the transition writer")
	}
	if approve.Enabled || request.Enabled {
		t.Error("buttons stayed enabled while the move was in flight")
	}
	close(gate)
	waitFixEvidence(t, f, "approve redraw", func() bool { return len(redrawn) == 1 })
	got := <-redrawn
	if got != [3]string{"bug-1", "st-approved", "fix_approved"} {
		t.Errorf("redraw = %v", got)
	}
	if calls := mover.callsCopy(); len(calls) != 1 || calls[0] != "bug-1:fix_approved" {
		t.Errorf("move calls = %v", calls)
	}
	if !approve.Enabled || !request.Enabled {
		t.Error("buttons not restored after success")
	}

	// applied: Verify is the Filled primary, Reject fix Outlined.
	f.SetRecord(fixevidence.Record{}, "bug-1", "applied", "st-applied")
	if verify.IsVisible() == false || verify.Variant != theme.ButtonFilled {
		t.Errorf("verify visible=%v variant=%v", verify.IsVisible(), verify.Variant)
	}
	if !reject.IsVisible() || reject.Variant != theme.ButtonOutlined {
		t.Errorf("reject visible=%v variant=%v", reject.IsVisible(), reject.Variant)
	}
	if approve.IsVisible() || request.IsVisible() {
		t.Error("proposed-state buttons visible from applied")
	}
	mover2 := &fakeFixMoveWriter{}
	redrawn2 := make(chan [3]string, 1)
	f.moveWriter = mover2
	f.redraw = func(id, stateID, stateName string) { redrawn2 <- [3]string{id, stateID, stateName} }
	verify.TriggerClick()
	waitFixEvidence(t, f, "verify redraw", func() bool { return len(redrawn2) == 1 })
	if got := <-redrawn2; got != [3]string{"bug-1", "st-implemented", "implemented"} {
		t.Errorf("verify redraw = %v", got)
	}
	if calls := mover2.callsCopy(); len(calls) != 1 || calls[0] != "bug-1:implemented" {
		t.Errorf("verify calls = %v", calls)
	}

	// Only an offered target appears.
	f.SetRecord(fixevidence.Record{}, "bug-1", "fix_proposed", "st-only-approved")
	if !approve.IsVisible() || request.IsVisible() {
		t.Errorf("only-approved: approve=%v request=%v", approve.IsVisible(), request.IsVisible())
	}
	// No offered target hides the whole action row.
	f.SetRecord(fixevidence.Record{}, "bug-1", "fix_proposed", "st-empty")
	if approve.IsVisible() || request.IsVisible() || verify.IsVisible() || reject.IsVisible() || fwVisible(t, f, "-actions") {
		t.Error("action row or buttons visible with no transitions offered")
	}
}

func TestFixEvidence_RejectNeedsAReasonAndCommentsFirst(t *testing.T) {
	transitions := fakeFixTransitions{byState: map[string][]gqlsource.TransitionTarget{
		"st-proposed": {
			{StateID: "st-approved", StateName: "fix_approved", Verb: "Approve fix"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Request changes"},
		},
		"st-applied": {
			{StateID: "st-implemented", StateName: "implemented", Verb: "Verify"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Reject fix"},
		},
	}}
	f := NewFixEvidence("fe")
	f.transitions = transitions
	f.SetRecord(fixevidence.Record{}, "bug-7", "applied", "st-applied")

	var order []string
	var orderMu sync.Mutex
	commenter := &fakeFixCommentWriter{order: &order, orderMu: &orderMu}
	mover := &fakeFixMoveWriter{order: &order, orderMu: &orderMu}
	redrawn := make(chan [3]string, 1)
	f.commentWriter = commenter
	f.moveWriter = mover
	f.redraw = func(id, stateID, stateName string) { redrawn <- [3]string{id, stateID, stateName} }

	reject := fwButton(t, f, "-reject")
	reason, _ := fw(t, f, "-reason").(*inputs.Container)
	send := fwButton(t, f, "-send")
	input, _ := fw(t, f, "-reason-input").(*inputs.TextInput)
	if reason.IsVisible() {
		t.Error("reason field shown before Request/Reject")
	}
	reject.TriggerClick()
	if !reason.IsVisible() {
		t.Fatal("reject did not reveal the reason field")
	}
	if send.Enabled {
		t.Error("Send enabled while the reason is empty")
	}
	send.TriggerClick()
	if len(commenter.callsCopy()) != 0 || len(mover.callsCopy()) != 0 {
		t.Error("empty reason submitted a comment or move")
	}
	input.SetText("   ")
	if send.Enabled {
		t.Error("whitespace reason enabled Send")
	}
	input.SetText("the guard is missing")
	if !send.Enabled {
		t.Fatal("Send stayed disabled after typing a reason")
	}
	send.TriggerClick()
	if !f.moving {
		t.Error("sending did not mark the move in flight")
	}
	if send.Enabled || reject.Enabled {
		t.Error("buttons stayed enabled while Send was in flight")
	}
	waitFixEvidence(t, f, "reject redraw", func() bool { return len(redrawn) == 1 })
	got := <-redrawn
	if got != [3]string{"bug-7", "st-changes", "changes_requested"} {
		t.Errorf("redraw = %v", got)
	}
	if calls := commenter.callsCopy(); len(calls) != 1 || calls[0] != "bug-7:the guard is missing" {
		t.Errorf("comment calls = %v", calls)
	}
	if calls := mover.callsCopy(); len(calls) != 1 || calls[0] != "bug-7:changes_requested" {
		t.Errorf("move calls = %v", calls)
	}
	if len(order) != 2 || !strings.HasPrefix(order[0], "comment:") || !strings.HasPrefix(order[1], "move:") {
		t.Errorf("order = %v, want comment before move", order)
	}

	// Request changes in fix_proposed reveals the same reason form.
	f.SetRecord(fixevidence.Record{}, "bug-7", "fix_proposed", "st-proposed")
	request := fwButton(t, f, "-request")
	request.TriggerClick()
	if !reason.IsVisible() {
		t.Error("Request changes did not reveal the reason field")
	}
}

func TestFixEvidence_RefusalShowsTheServerMessageAndRestoresButtons(t *testing.T) {
	transitions := fakeFixTransitions{byState: map[string][]gqlsource.TransitionTarget{
		"st-applied": {
			{StateID: "st-implemented", StateName: "implemented", Verb: "Verify"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Reject fix"},
		},
	}}
	f := NewFixEvidence("fe")
	f.transitions = transitions
	f.SetRecord(fixevidence.Record{}, "bug-8", "applied", "st-applied")

	commenter := &fakeFixCommentWriter{}
	mover := &fakeFixMoveWriter{err: errors.New("the server refused: guard failed")}
	redraws := 0
	f.commentWriter = commenter
	f.moveWriter = mover
	f.redraw = func(id, stateID, stateName string) { redraws++ }

	host := inputs.NewContainer("host")
	alert := inputs.NewNotificationList("tickets-alert")
	host.SetChildren([]core.Widget{f, alert})

	fwButton(t, f, "-reject").TriggerClick()
	input, _ := fw(t, f, "-reason-input").(*inputs.TextInput)
	input.SetText("please keep the old key")
	send := fwButton(t, f, "-send")
	verify := fwButton(t, f, "-verify")
	reject := fwButton(t, f, "-reject")
	send.TriggerClick()
	if verify.Enabled || reject.Enabled || send.Enabled {
		t.Error("buttons not disabled while the refused move was in flight")
	}
	waitFixEvidence(t, f, "refusal alert", func() bool {
		return strings.Contains(alert.BodyText(), "the server refused")
	})
	if got := alert.BodyText(); got != "the server refused: guard failed" {
		t.Errorf("alert body = %q, want the server message verbatim", got)
	}
	if !verify.Enabled || !reject.Enabled {
		t.Error("buttons did not come back after the refusal")
	}
	if !fwVisible(t, f, "-reason") || input.Text() != "please keep the old key" {
		t.Error("refusal changed the reason form or its text")
	}
	if redraws != 0 {
		t.Errorf("refusal redrew %d time(s)", redraws)
	}
	if len(commenter.callsCopy()) != 1 || len(mover.callsCopy()) != 1 {
		t.Errorf("comment=%v move=%v, want one each", commenter.callsCopy(), mover.callsCopy())
	}
}

func TestFixEvidence_EmptyFormForAProposedFixWithoutEvidence(t *testing.T) {
	prev := fixEvidenceTransitions
	fixEvidenceTransitions = fakeFixTransitions{byState: map[string][]gqlsource.TransitionTarget{
		"st-prop": {
			{StateID: "st-approved", StateName: "fix_approved", Verb: "Approve fix"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Request changes"},
		},
		"st-applied": {
			{StateID: "st-implemented", StateName: "implemented", Verb: "Verify"},
			{StateID: "st-changes", StateName: "changes_requested", Verb: "Reject fix"},
		},
	}}
	t.Cleanup(func() { fixEvidenceTransitions = prev })

	patch := "diff --git a/a b/a\n-old\n+new\n"
	row := map[string]any{
		"id":      "bug-9",
		"kind":    "bugs",
		"state":   map[string]any{"name": "fix_proposed"},
		"stateId": "st-prop",
		"data":    map[string]any{"patch": patch},
	}
	w := stageBeforeAfter("host", "bug-9", row)
	f, ok := w.(*FixEvidence)
	if !ok {
		t.Fatalf("stageBeforeAfter returned %T, want *FixEvidence", w)
	}
	if got := fwLabel(t, f, "-heading").Text; got != "Fix evidence" {
		t.Errorf("heading = %q", got)
	}
	empty := fwLabel(t, f, "-empty")
	if !empty.IsVisible() || empty.Text != "No fix evidence was recorded for this fix." {
		t.Errorf("empty line = %q visible=%v", empty.Text, empty.IsVisible())
	}
	if fwLabel(t, f, "-meta").IsVisible() || fwVisible(t, f, "-shots") ||
		fwVisible(t, f, "-checks") || fwVisible(t, f, "-tests") ||
		fwLabel(t, f, "-tests-heading").IsVisible() {
		t.Error("a data section is visible on the empty form")
	}
	acc, _ := fw(t, f, "-diff").(*inputs.Accordion)
	if acc == nil || !acc.IsVisible() || acc.Title != "Diff" {
		t.Fatalf("diff empty form = %+v", acc)
	}
	if got := fwLabel(t, f, "-diff-text").Text; got != patch {
		t.Errorf("empty-form diff text = %q, want data.patch", got)
	}
	if !fwLabel(t, f, "-diff-text").IsVisible() {
		t.Error("empty-form diff text hidden")
	}
	if !fwVisible(t, f, "-actions") {
		t.Error("empty-form action row hidden with transitions offered")
	}
	if !fwButton(t, f, "-approve").IsVisible() || fwButton(t, f, "-approve").Variant != theme.ButtonFilled {
		t.Error("Approve fix missing or not the Filled primary")
	}
	if !fwButton(t, f, "-request").IsVisible() || fwButton(t, f, "-request").Variant != theme.ButtonOutlined {
		t.Error("Request changes missing or not Outlined")
	}
	if fwButton(t, f, "-verify").IsVisible() || fwButton(t, f, "-reject").IsVisible() {
		t.Error("applied-state buttons visible on a proposed fix")
	}

	// An applied bug without evidence gets the same empty form, and no patch
	// hides the diff section.
	appliedRow := map[string]any{
		"id":      "bug-10",
		"kind":    "bugs",
		"state":   map[string]any{"name": "applied"},
		"stateId": "st-applied",
	}
	w2 := stageBeforeAfter("host2", "bug-10", appliedRow)
	f2, ok := w2.(*FixEvidence)
	if !ok {
		t.Fatalf("applied empty form returned %T", w2)
	}
	if fwVisible(t, f2, "-diff") {
		t.Error("diff visible without data.patch")
	}
	if !fwButton(t, f2, "-verify").IsVisible() || !fwButton(t, f2, "-reject").IsVisible() {
		t.Error("applied empty form does not offer Verify and Reject fix")
	}
}

func TestStageBeforeAfter_SuggestedLabelPairIsUnchanged(t *testing.T) {
	if _, err := garnishRoot(); err != nil {
		t.Fatalf("locate garnish root: %v", err)
	}
	prevDir, prevErr := garnishRootDir, garnishRootErr
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package widgets\n" +
		"import (\"github.com/ricochet2200/glimmer/inputs\"\n" +
		"\"github.com/ricochet2200/glimmer/layout\")\n" +
		"func (c *CreateTicket) Build() {\n" +
		"c.SetLayout(layout.NewVerticalLayout(8))\n" +
		"W := inputs.NewComboBox(\"who\", nil)\n" +
		"c.Add" + "Child(W)\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(root, "cards", "create_ticket.glimmer.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	garnishRootDir, garnishRootErr = root, nil
	t.Cleanup(func() {
		garnishRootDir, garnishRootErr = prevDir, prevErr
	})

	host := pairHost("pair-suggested")
	row := map[string]any{
		"id":        "sug-1",
		"kind":      "tickets",
		"component": "CreateTicket",
		"data":      map[string]any{"widget": "who", "suggested_label": "Who"},
	}
	host.SetContent(stageBeforeAfter(host.ID(), "sug-1", row))
	if core.FindByID(host, host.ID()+"-fix-evidence") != nil {
		t.Fatal("a non-bug row staged FixEvidence")
	}
	pair := core.FindByID(host, host.ID()+"-pair")
	if pair == nil {
		t.Fatal("suggested-label row did not stage the BeforeAfterPair")
	}
	afterLabel, _ := core.FindByID(pair, host.ID()+"-pair-after-label").(*inputs.Label)
	if afterLabel == nil || !afterLabel.IsVisible() || afterLabel.Text != "After (suggested label)" {
		t.Errorf("after label = %+v", afterLabel)
	}
	target, _ := core.FindByID(pair, "after/who").(*inputs.ComboBox)
	if target == nil {
		t.Fatal("suggested-label pair lost the staged ComboBox")
	}
	if target.Label() != "Who" {
		t.Errorf("suggested label = %q, want Who", target.Label())
	}
}
