package pages

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// AccessCheck is the body of the Check access dialog: what the person
// wants to do, what it is about and which group it is in, then the
// verdict and the three numbered steps. The answer is asked again
// whenever one of the three inputs changes.
//
// **invariant:** background loaders marshal every widget update and every
// write to the group and resource lists onto the UI thread through
// pendingUI (drained by Update), so no goroutine touches widget state
// directly.
type AccessCheck struct {
	*core.BaseWidget

	action  *inputs.ComboBox
	what    *inputs.ComboBox
	group   *inputs.ComboBox
	verdict *inputs.Label
	step1   *inputs.Label
	step2   *inputs.Label
	step3   *inputs.Label
	step1T  *inputs.Label
	step2T  *inputs.Label
	step3T  *inputs.Label

	client func() (*access.Client, error)

	userID  string
	person  string
	groups  []access.Group
	groupBy map[string]access.Group
	seq     int
	// suggestSeq is bumped only by open, never by ask, so changing an input
	// does not drop suggestions still in flight. It is read and written
	// only from UI-thread code; a load goroutine hands its result back
	// through pendingUI.
	suggestSeq int

	pendingUI chan func()
	whatSrc   *data.Strings
	groupSrc  *data.Strings
}

// NewAccessCheck builds the Check access dialog body.
func NewAccessCheck() *AccessCheck {
	b := &AccessCheck{BaseWidget: core.NewBaseWidget("access-check"), pendingUI: make(chan func(), 64)}
	b.Build()
	b.action, _ = core.FindByID(b, "access-check-action").(*inputs.ComboBox)
	b.what, _ = core.FindByID(b, "access-check-what").(*inputs.ComboBox)
	b.group, _ = core.FindByID(b, "access-check-group").(*inputs.ComboBox)
	b.verdict, _ = core.FindByID(b, "access-check-verdict").(*inputs.Label)
	b.step1T, _ = core.FindByID(b, "access-check-step1-title").(*inputs.Label)
	b.step1, _ = core.FindByID(b, "access-check-step1").(*inputs.Label)
	b.step2T, _ = core.FindByID(b, "access-check-step2-title").(*inputs.Label)
	b.step2, _ = core.FindByID(b, "access-check-step2").(*inputs.Label)
	b.step3T, _ = core.FindByID(b, "access-check-step3-title").(*inputs.Label)
	b.step3, _ = core.FindByID(b, "access-check-step3").(*inputs.Label)
	b.whatSrc = data.NewStrings()
	b.groupSrc = data.NewStrings()
	if b.what != nil {
		b.what.SetSource(b.whatSrc)
	}
	if b.group != nil {
		b.group.SetSource(b.groupSrc)
	}
	b.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	return b
}

// Update drains UI work marshalled back from load goroutines.
func (b *AccessCheck) Update() {
	for {
		select {
		case fn := <-b.pendingUI:
			fn()
		default:
			b.BaseWidget.Update()
			return
		}
	}
}

// post marshals fn back to the UI thread (run by Update).
func (b *AccessCheck) post(fn func()) { b.pendingUI <- fn }

// open resets the body for one person and loads the groups and resource
// suggestions the caller can read.
func (b *AccessCheck) open(userID, name string, groups []access.Group, preselectGroup string) {
	b.seq++
	b.suggestSeq++
	b.userID = userID
	b.person = name
	b.groups = append([]access.Group(nil), groups...)
	b.groupBy = map[string]access.Group{}
	for _, g := range b.groups {
		b.groupBy[g.ID] = g
	}
	b.resetAnswer()
	b.fillGroupList()
	if preselectGroup != "" {
		b.selectGroup(preselectGroup)
	}
	if b.action != nil {
		b.action.SetValue("view")
	}
	b.loadSuggestions()
}

func (b *AccessCheck) resetAnswer() {
	if b.verdict != nil {
		b.verdict.SetText("Choose what to check.")
		b.setVerdictTone(inputs.ToneNeutral)
	}
	b.hideSteps()
}

func (b *AccessCheck) hideSteps() {
	for _, l := range []*inputs.Label{b.step1T, b.step1, b.step2T, b.step2, b.step3T, b.step3} {
		if l != nil {
			l.SetText("")
			l.SetVisible(false)
		}
	}
}

// fillGroupList replaces the "In group" options with the visible groups,
// by display text, preserving the current selection when it still exists.
func (b *AccessCheck) fillGroupList() {
	if b.group == nil {
		return
	}
	ordered := append([]access.Group(nil), b.groups...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })
	opts := make([]string, 0, len(ordered))
	for _, g := range ordered {
		opts = append(opts, groupOptionText(g, b.groups))
	}
	current := b.group.Value()
	if b.groupSrc != nil {
		b.groupSrc.SetAll(opts)
	} else {
		b.group.SetOptions(opts)
	}
	if current != "" {
		b.group.SetValue(current)
	}
}

// groupOptionText is the "In group" option for g: its display text, with
// the dotted path in parentheses added to both when another known group
// would read the same. Picking an option still resolves to the right
// group id, since ask matches the same text.
func groupOptionText(g access.Group, all []access.Group) string {
	text := groupDisplayText(all, g)
	ambiguous := false
	for _, other := range all {
		if other.ID != g.ID && groupDisplayText(all, other) == text {
			ambiguous = true
			break
		}
	}
	if ambiguous && g.Path != "" {
		return text + " (" + g.Path + ")"
	}
	return text
}

// selectGroup picks the option for groupID without asking again; the
// caller follows with the initial ask.
func (b *AccessCheck) selectGroup(groupID string) {
	if b.group == nil {
		return
	}
	if g, ok := b.groupBy[groupID]; ok {
		b.group.SetValue(groupOptionText(g, b.groups))
	}
}

func (b *AccessCheck) loadSuggestions() {
	seq := b.suggestSeq
	go func() {
		client, err := b.client()
		if err != nil {
			b.post(func() { b.applyLoadError(seq, err.Error()) })
			return
		}
		resources, err := client.ListResources(context.Background())
		if err != nil {
			b.post(func() { b.applyLoadError(seq, err.Error()) })
			return
		}
		b.post(func() { b.applySuggestions(seq, resources) })
	}()
}

// applySuggestions fills the "What" suggestions, unless a newer open has
// superseded this load. Runs on the UI thread.
func (b *AccessCheck) applySuggestions(seq int, resources []string) {
	if b.suggestSeq != seq {
		return
	}
	if b.whatSrc != nil {
		b.whatSrc.SetAll(resources)
	}
	if b.what != nil {
		current := b.what.Value()
		if current != "" {
			b.what.SetValue(current)
		}
	}
}

// applyLoadError shows a load failure, unless a newer open has superseded
// this load. Runs on the UI thread.
func (b *AccessCheck) applyLoadError(seq int, msg string) {
	if b.suggestSeq != seq {
		return
	}
	b.setLoadError(msg)
}

func (b *AccessCheck) setLoadError(msg string) {
	b.hideSteps()
	if b.verdict != nil {
		b.verdict.SetText(msg)
		b.setVerdictTone(inputs.ToneError)
	}
}

func (b *AccessCheck) onActionChanged(v inputs.ComboChangeEvent) { b.ask() }
func (b *AccessCheck) onWhatChanged(v inputs.ComboChangeEvent)   { b.ask() }
func (b *AccessCheck) onGroupChanged(v inputs.ComboChangeEvent)  { b.ask() }

// ask re-asks the verdict for the current inputs, if there is one.
func (b *AccessCheck) ask() {
	resource := ""
	if b.what != nil {
		resource = strings.TrimSpace(b.what.Value())
	}
	if resource == "" {
		b.resetAnswer()
		return
	}
	groupID := ""
	if b.group != nil {
		for _, g := range b.groups {
			if groupOptionText(g, b.groups) == b.group.Value() {
				groupID = g.ID
				break
			}
		}
	}
	action := actionForVerb(b.actionValue())
	b.seq++
	seq := b.seq
	userID := b.userID
	go func() {
		client, err := b.client()
		if err != nil {
			b.post(func() { b.showRefusal(seq, err.Error()) })
			return
		}
		e, err := client.Explain(context.Background(), userID, resource, action, groupID)
		if err != nil {
			b.post(func() { b.showRefusal(seq, err.Error()) })
			return
		}
		b.post(func() { b.showAnswer(seq, e, resource, action, groupID) })
	}()
}

func (b *AccessCheck) actionValue() string {
	if b.action != nil {
		return b.action.Value()
	}
	return "view"
}

func actionForVerb(verb string) string {
	switch verb {
	case "view":
		return "read"
	case "edit":
		return "write"
	case "delete":
		return "delete"
	case "get live updates for":
		return "subscribe"
	case "run":
		return "invoke"
	case "move":
		return "transition"
	case "assign":
		return "assign"
	case "change the owner of":
		return "change_owner"
	default:
		return "read"
	}
}

func (b *AccessCheck) showRefusal(seq int, msg string) {
	if b.seq != seq {
		return
	}
	// Clear the old steps and reset the verdict tone so no stale answer
	// stays next to the server's sentence.
	b.hideSteps()
	if b.verdict != nil {
		b.verdict.SetText(msg)
	}
	b.setVerdictTone(inputs.ToneError)
}

func (b *AccessCheck) showAnswer(seq int, e access.Explanation, resource, action, groupID string) {
	if b.seq != seq {
		return
	}
	groupName := ""
	if g, ok := b.groupBy[groupID]; ok {
		groupName = g.Name
	}
	groupNameFor := func(path string) string {
		for _, g := range b.groups {
			if g.Path == path {
				return g.Name
			}
		}
		return ""
	}
	verdict, steps := access.ExplainLines(e, b.person, resource, action, groupName, groupNameFor)
	if b.verdict != nil {
		b.verdict.SetText(verdict)
	}
	tone := inputs.ToneNeutral
	switch e.Verdict {
	case "yes":
		tone = inputs.ToneSuccess
	case "depends":
		tone = inputs.ToneWarning
	default:
		tone = inputs.ToneError
	}
	b.setVerdictTone(tone)
	labels := []struct {
		title *inputs.Label
		body  *inputs.Label
	}{{b.step1T, b.step1}, {b.step2T, b.step2}, {b.step3T, b.step3}}
	for i, step := range steps {
		if i >= len(labels) {
			break
		}
		if labels[i].title != nil {
			labels[i].title.SetText(accessCheckStepTitle(i+1, step.Title))
			labels[i].title.SetVisible(true)
		}
		if labels[i].body != nil {
			labels[i].body.SetText(strings.Join(step.Lines, "\n"))
			labels[i].body.SetVisible(true)
		}
	}
	// Steps past this answer stay hidden and blank.
	for i := len(steps); i < len(labels); i++ {
		if labels[i].title != nil {
			labels[i].title.SetText("")
			labels[i].title.SetVisible(false)
		}
		if labels[i].body != nil {
			labels[i].body.SetText("")
			labels[i].body.SetVisible(false)
		}
	}
}

func accessCheckStepTitle(n int, title string) string {
	return fmt.Sprintf("%d. %s", n, title)
}

func (b *AccessCheck) setVerdictTone(t inputs.Tone) {
	if b.verdict == nil {
		return
	}
	tok := theme.Active().Tokens
	switch t {
	case inputs.ToneSuccess:
		b.verdict.SetTextColor(tok.Success)
	case inputs.ToneError:
		b.verdict.SetTextColor(tok.Error)
	case inputs.ToneWarning:
		b.verdict.SetTextColor(tok.Warning)
	default:
		b.verdict.SetTextColor(tok.OnSurface)
	}
}
