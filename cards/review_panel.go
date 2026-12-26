package cards

import (
	"image"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/chatpanel"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ReviewPanel is the extracted review_chat card: the evidence pair, the finding
// text, and the judgment row, as the Review page shows them live. It used to
// be built inline in pages/review_chat.glimmer.go with the rest added at runtime
// (captions, the actions spacer, the question row), so the file never matched
// what was on screen; the runtime pieces are declared here instead and the
// page's Wire finds them already in place.
//
// The same panel sits in the bug ticket detail in place of the old `data`
// editor. It binds to the ticket DSL — the Bugs table's typed columns plus
// the `data` side-channel — through SetTicket, so it works for
// every ticket type: only generic ticket fields are read, and anything absent
// degrades to an honest note rather than an empty box.
//
// Evidence staging stays with the host: the Review page drives the image
// pair by ID as before, and the bugs page stages the ticket's finding into
// the evidence slot. Decision writes stay with the host too — training
// judgments on the Review page, ticket workflow transitions on the bugs page.
//
// **invariant:** at most one ReviewPanel per page tree. The root carries the
// fixed id "review-card" so existing FindByID paths keep resolving; a second
// instance would duplicate every control id it declares.
type ReviewPanel struct {
	*inputs.Container

	finding  *inputs.Label
	oracle   *inputs.Label
	votes    *inputs.Label
	images   *inputs.Container
	evidence *inputs.Container
	alert    *inputs.NotificationList
	chat     *inputs.Chat

	// actionGroup holds the caller-specified decision buttons — one group
	// so they render as a single aligned row that always matches the
	// questions the host is asking. Hosts rebuild it per item through
	// SetActions; it starts empty (and hidden) until they do.
	actionGroup *inputs.ButtonGroup
	// pressed publishes on every action-group press. It deliberately
	// carries no index: listeners only need to know that an answer was
	// given (usually to advance), while the per-button OnPress the caller
	// passed to SetActions already handled what the answer was.
	pressed core.Publisher[struct{}]
	// zoomWired records whether EnsureZoom has bound its handler to the
	// Build-declared zoom button. The button is declared once in Build
	// (hidden until shown), so repeated EnsureZoom calls must not stack
	// a second subscription behind the first.
	zoomWired bool

	evidenceSlot *singleWidgetSlot
	liveASlot    *singleWidgetSlot
	liveBSlot    *singleWidgetSlot
}

// singleWidgetSlot is a stamped single-widget slot: a Container bound to a
// zero-or-one-row pickerRowsSource whose item template returns the widget
// currently assigned to the slot. Setting a widget reseeds the source with
// one row (nil reseeds it empty); Page completes synchronously, so the
// host's children reflect the change as soon as the setter returns.
type singleWidgetSlot struct {
	host   *inputs.Container
	src    *pickerRowsSource
	widget core.Widget
}

// bind attaches the source binding once.
func (s *singleWidgetSlot) bind() {
	if s == nil || s.host == nil || s.src != nil {
		return
	}
	s.src = &pickerRowsSource{}
	s.host.SetSource(s.src, s.item)
}

// item is the slot's item template: the single stamped instance is the
// slot's current widget itself.
func (s *singleWidgetSlot) item() (core.Widget, func(data.Row)) {
	if s.widget == nil {
		return nil, nil
	}
	return s.widget, func(data.Row) {}
}

// set reseeds the slot to w (one row) or empty (nil).
func (s *singleWidgetSlot) set(w core.Widget) {
	if s == nil || s.host == nil {
		return
	}
	s.bind()
	s.widget = w
	s.src.Reseed(w != nil)
}

func init() {
	// The panel's bindable scalar is its headline: a record column bound to
	// the panel populates the finding line, the way a column bound to the
	// Bug's heading populates it. Without this the inspector's "Bind field"
	// combo can never render for the panel.
	catalog.DeclareRecordInput("ReviewPanel", catalog.BindInput{
		Field: "title", Type: "string", Setter: "SetTitle",
	})
}

// NewReviewPanel constructs a ReviewPanel: runs Build() to install the
// designer-defined layout, then settles the runtime-owned state Build cannot
// carry — the marks switch starts on, matching the Review page default.
func NewReviewPanel() *ReviewPanel {
	panel := &ReviewPanel{Container: inputs.NewContainer("review-card")}
	panel.Build()
	panel.Hints.StretchH, panel.Hints.StretchV = 1, 1

	panel.finding, _ = core.FindByID(panel, "review-finding").(*inputs.Label)
	panel.oracle, _ = core.FindByID(panel, "review-oracle").(*inputs.Label)
	panel.votes, _ = core.FindByID(panel, "review-votes").(*inputs.Label)
	panel.images, _ = core.FindByID(panel, "review-images").(*inputs.Container)
	panel.evidence, _ = core.FindByID(panel, "review-evidence").(*inputs.Container)
	panel.alert, _ = core.FindByID(panel, "Alert3").(*inputs.NotificationList)
	panel.chat, _ = core.FindByID(panel, "review-chat").(*inputs.Chat)
	panel.actionGroup, _ = core.FindByID(panel, "review-action-group").(*inputs.ButtonGroup)
	if panel.actionGroup != nil {
		// Drop the designer placeholder button(s) so the group starts empty
		// (and hidden) until a host fills it through SetActions. The
		// placeholder exists only so the group is visible in the designer.
		for panel.actionGroup.Len() > 0 {
			panel.actionGroup.RemoveButton(0)
		}
		panel.actionGroup.Base().SetVisible(false)
	}
	if panel.alert != nil {
		panel.alert.Hide()
		alert := panel.alert
		alert.SubscribeClosed(func() { alert.Hide() })
	}
	if sw, ok := core.FindByID(panel, "review-marks").(*inputs.ButtonGroup); ok {
		sw.SetStretch(0, 0)
		sw.SetSwitchOn(true)
	}
	if panel.evidence != nil {
		panel.evidenceSlot = &singleWidgetSlot{host: panel.evidence}
		panel.evidenceSlot.bind()
	}
	if host, ok := core.FindByID(panel, "review-live-a").(*inputs.Container); ok {
		panel.liveASlot = &singleWidgetSlot{host: host}
		panel.liveASlot.bind()
	}
	if host, ok := core.FindByID(panel, "review-live-b").(*inputs.Container); ok {
		panel.liveBSlot = &singleWidgetSlot{host: host}
		panel.liveBSlot.bind()
	}
	chatpanel.ComposerTooltips(panel.chat)
	return panel
}

// ReviewAction is one caller-specified decision button: what it says, what
// it shows, and what answering it does. The label is what lines the buttons
// up with the questions — the host names one button per answer the current
// item offers. Icon is an optional Material icon applied via SetStartIcon,
// matching Accordion's HeaderAction; empty for text only.
type ReviewAction struct {
	ID      string
	Label   string
	Icon    string
	Variant theme.ButtonVariant
	// OnPress records the answer. Nil-tolerated: the press still publishes
	// through SubscribeActionsPressed (advance, analytics) either way.
	OnPress func()
}

// SetActions rebuilds the action group from the caller's buttons, so the
// row always matches the questions on screen: a detected ticket offers
// yes/no, a proposed fix offers keep/put-back, a settled one offers none.
// Every press also publishes through SubscribeActionsPressed — without an
// index, by design — so a host can advance on any answer without caring
// which one it was.
func (panel *ReviewPanel) SetActions(actions []ReviewAction) {
	g := panel.actionGroup
	if g == nil {
		return
	}
	for g.Len() > 0 {
		g.RemoveButton(0)
	}
	for _, a := range actions {
		panel.addActionLocked(a)
	}
	g.Base().SetVisible(len(actions) > 0)
}

// AddAction appends one button to the action group without clearing the
// others, so wire-time setup can build the row incrementally (training,
// mutants, claims, text modes) instead of reaching into the child tree.
// If a button with the same ID already exists it is returned as-is —
// wire functions run once but are guarded, and re-adding must not stack a
// second subscription. The press runs OnPress then publishes through
// SubscribeActionsPressed, exactly like SetActions.
func (panel *ReviewPanel) AddAction(a ReviewAction) *inputs.Button {
	g := panel.actionGroup
	if g == nil {
		return nil
	}
	if existing, ok := core.FindByID(panel, a.ID).(*inputs.Button); ok {
		return existing
	}
	btn := panel.addActionLocked(a)
	g.Base().SetVisible(true)
	return btn
}

// RemoveAction drops one button from the action group by ID. No-op when
// missing. The button stays out of the child-list count by leaving through
// the group's own RemoveButton (indexed) rather than a child-list mutation.
// Used to retire a mode button (e.g. the zoom toggle) from older trees
// without touching the rest of the row.
func (panel *ReviewPanel) RemoveAction(id string) {
	g := panel.actionGroup
	if g == nil {
		return
	}
	if w, ok := core.FindByID(panel, id).(*inputs.Button); ok {
		g.RemoveButton(g.IndexOf(w))
	}
	if g.Len() == 0 {
		g.Base().SetVisible(false)
	}
}

// addActionLocked creates one group action button. Caller owns clearing and
// visibility.
func (panel *ReviewPanel) addActionLocked(a ReviewAction) *inputs.Button {
	g := panel.actionGroup
	act := a
	btn := g.AddActionButton(act.ID, act.Label, func() {
		if act.OnPress != nil {
			act.OnPress()
		}
		panel.pressed.Publish(struct{}{})
	})
	if act.Icon != "" {
		btn.SetStartIcon(act.Icon)
	}
	if act.Variant != theme.ButtonVariant(0) {
		btn.SetVariant(act.Variant)
	}
	return btn
}

// SubscribeActionsPressed registers fn to fire on every action-group press,
// without saying which button was pressed. Returns an unsubscribe handle.
// Hosts use it to advance to the next item on any answer.
func (panel *ReviewPanel) SubscribeActionsPressed(fn func()) func() {
	return panel.pressed.Subscribe(func(struct{}) { fn() })
}

// ActionGroup exposes the group itself for layout assertions. Nil when the
// designer file predates it and no container could host a replacement.
func (panel *ReviewPanel) ActionGroup() *inputs.ButtonGroup { return panel.actionGroup }

// ActionLabels reports the current action row's labels in order, so a test
// can assert the buttons match the questions without reaching into the
// child tree by ID.
func (panel *ReviewPanel) ActionLabels() []string {
	g := panel.actionGroup
	if g == nil {
		return nil
	}
	var out []string
	for i := 0; i < g.Len(); i++ {
		if btn := g.Button(i); btn != nil {
			out = append(out, btn.Text)
		}
	}
	return out
}

// Alert exposes the message banner at the top of the panel. Nil when the
// designer file predates it.
func (panel *ReviewPanel) Alert() *inputs.NotificationList { return panel.alert }

// Chat exposes the inline chat above the actions row. Nil when the designer
// file predates it; the Review page binds its ask service to it.
func (panel *ReviewPanel) Chat() *inputs.Chat { return panel.chat }

// ShowMessage shows an informational message in the panel banner. It uses
// SetBody so the rendered label stays in sync — a direct Body write sizes
// the banner but leaves the text stale.
func (panel *ReviewPanel) ShowMessage(msg string) {
	if panel.alert == nil {
		return
	}
	panel.alert.SetSeverity(inputs.NoticeInfo)
	panel.alert.SetBody(msg)
	panel.alert.Show()
}

// ShowError shows an error message in the panel banner.
func (panel *ReviewPanel) ShowError(msg string) {
	if panel.alert == nil {
		return
	}
	panel.alert.ShowError(msg)
}

// ShowWarning shows a warning message in the panel banner.
func (panel *ReviewPanel) ShowWarning(msg string) {
	if panel.alert == nil {
		return
	}
	panel.alert.ShowWarning(msg)
}

// HideMessage collapses the panel banner.
func (panel *ReviewPanel) HideMessage() {
	if panel.alert == nil {
		return
	}
	panel.alert.Hide()
}

// MessageText reports what the banner currently shows, so a test can assert
// a message reached the screen without reaching into the child tree by ID.
func (panel *ReviewPanel) MessageText() string {
	if panel.alert == nil {
		return ""
	}
	return panel.alert.BodyText()
}

// MessageVisible reports whether the banner is currently on offer.
func (panel *ReviewPanel) MessageVisible() bool {
	return panel.alert != nil && panel.alert.Open && panel.MessageText() != ""
}

// SetTicket fills the text lines from a ticket. Nil-tolerant on the controls:
// Build is designer-editable, so a renamed label degrades to a panel that
// simply lacks that line rather than a panic on the review_chat path.
func (panel *ReviewPanel) SetTicket(t Ticket) {
	if panel.finding != nil {
		panel.finding.SetText(t.Finding())
	}
	if panel.oracle != nil {
		panel.oracle.SetText(t.Oracle())
	}
	if panel.votes != nil {
		panel.votes.SetText(t.Votes())
	}
}

// SetTitle fills the headline from a single column — the panel's bindable
// scalar (see the DeclareRecordInput above). The host drives the whole
// ticket through SetTicket; this covers a column bound straight to the panel.
func (panel *ReviewPanel) SetTitle(title string) {
	if panel.finding != nil {
		panel.finding.SetText(title)
	}
}

// SetEvidence shows staged content in the evidence slot and hides the image
// pair, or restores the pair when passed nil. It is the swap target hosts
// use to exchange the panel's body — answering a ticket replaces the staged
// finding with the note recording what happened.
func (panel *ReviewPanel) SetEvidence(w core.Widget) {
	if panel.evidence == nil {
		return
	}
	if panel.evidenceSlot == nil {
		panel.evidenceSlot = &singleWidgetSlot{host: panel.evidence}
	}
	panel.evidenceSlot.set(w)
	if panel.images != nil {
		panel.images.Base().SetVisible(w == nil)
	}
	panel.evidence.Base().SetVisible(w != nil)
	if b := panel.Bounds(); !b.IsEmpty() {
		panel.Layout(b)
	}
}

// Swap exchanges the panel's body — the method the ticket decision code
// calls through, so one write path serves the panel and the older embeds.
func (panel *ReviewPanel) Swap(c core.Widget) { panel.SetEvidence(c) }

// FindingText, OracleText and VotesText report what the panel currently
// shows, so a test can assert the ticket mapping without reaching into the
// child tree by ID.
func (panel *ReviewPanel) FindingText() string {
	if panel.finding == nil {
		return ""
	}
	return panel.finding.Text
}

// OracleText reports the oracle line the panel currently shows.
func (panel *ReviewPanel) OracleText() string {
	if panel.oracle == nil {
		return ""
	}
	return panel.oracle.Text
}

// VotesText reports the status line the panel currently shows.
func (panel *ReviewPanel) VotesText() string {
	if panel.votes == nil {
		return ""
	}
	return panel.votes.Text
}

// Ticket is a bug ticket reduced to what the review_chat panel renders: the text
// lines and the evidence keys. Every field is optional — a ticket type that
// carries none of some group still renders, with the gap named, never blank.
//
// Before/after contract: BaseRef pins the "before" commit the finding was
// seen at (stamped at file time — see app/ticketintake). Page names a
// .glimmer.go file to stage live, Widget names a scene-registered widget
// state, Shots lists the widget states the finding was seen in. A ticket
// without these still renders its text; it stages the facts face instead of
// a before/after pair.
type Ticket struct {
	ID        string
	Title     string
	State     string
	Severity  string
	Assignee  string
	Owner     string
	Component string
	Repo      string
	Path      string
	Rule      string
	Message   string
	Caption   string
	Scene     string
	Shots     []string
	BaseRef   string
	Page      string
	Widget    string
}

// Finding is the headline: the ticket's title, or the id when it has none.
func (t Ticket) Finding() string {
	if title := strings.TrimSpace(t.Title); title != "" {
		return title
	}
	if t.ID != "" {
		return "Bug " + t.ID
	}
	return "Untitled ticket"
}

// Oracle is the producer's assessment in its own words: the remedy first,
// then what was seen, then the rule name. An empty assessment says so — the
// panel must not imply a judgment nobody recorded.
func (t Ticket) Oracle() string {
	for _, s := range []string{t.Caption, t.Message, t.Rule} {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return "no rationale recorded"
}

// Votes is the ticket's workflow position in one line: state and severity,
// then the people. The state reads as its display name, not its stored
// identifier — the same spelling the table cell and its dropdown use. An
// empty fact is left out rather than shown blank.
func (t Ticket) Votes() string {
	var line []string
	if t.State != "" {
		line = append(line, gqlsource.StateLabel(t.State))
	}
	if t.Severity != "" {
		line = append(line, t.Severity)
	}
	head := strings.Join(line, " · ")
	line = line[:0]
	if t.Assignee != "" {
		line = append(line, "Assignee: "+t.Assignee)
	}
	if t.Owner != "" {
		line = append(line, "Owner: "+t.Owner)
	}
	tail := strings.Join(line, " · ")
	return strings.TrimSpace(head + "\n" + tail)
}

// --- unified panel API ------------------------------------------------------
// The panel owns its chrome, its text, its visual pair, its premise label,
// its zoom affordance, and its per-mode action matrices. Callers (Review,
// Bugs) fill it through these methods and never reach into review-* IDs
// directly — that is what keeps the two pages looking and behaving the same.

// Canonical action IDs. Declared once here so wire_drift_test sees string
// literals at both ends (construct via these constants and the test still
// resolves them — it scans NewXXX("...") and ReviewAction{ID: "..."}).
const (
	ActionLeftOK      = "review-left-ok"
	ActionRightOK     = "review-right-ok"
	ActionNext        = "review-next"
	ActionPrev        = "review-prev"
	ActionKeep        = "review-keep"
	ActionToReal      = "review-to-real"
	ActionToFP        = "review-to-fp"
	ActionDrop        = "review-drop"
	ActionPreview     = "review-preview"
	ActionStopPreview = "review-stoppreview"
	ActionClaim0      = "review-claim-0"
	ActionClaim1      = "review-claim-1"
	ActionClaim2      = "review-claim-2"
	ActionZoom        = "review-zoom"
	ActionTicketYes   = "review-ticket-yes"
	ActionTicketNo    = "review-ticket-no"
	ActionMarks       = "review-marks"
)

// TrainingActions is the visual pair-comparison row.
func TrainingActions(left, right, next func()) []ReviewAction {
	return []ReviewAction{
		{ID: "review-left-ok", Label: "← Left is correct (a)", OnPress: left},
		{ID: "review-right-ok", Label: "Right is correct → (d)", OnPress: right},
		{ID: "review-next", Label: "Next (j)", OnPress: next},
	}
}

// MutantActions is the mutants-mode row.
func MutantActions(preview, stop, next func()) []ReviewAction {
	return []ReviewAction{
		{ID: "review-preview", Label: "Preview live (p)", Variant: theme.ButtonFilled, OnPress: preview},
		{ID: "review-stoppreview", Label: "Stop preview", Variant: theme.ButtonText, OnPress: stop},
		{ID: "review-next", Label: "Next (j)", OnPress: next},
	}
}

// ClaimActions is the claims-corpus row; names holds the relabel targets.
func ClaimActions(keep func(), relabel func(idx int), drop, prev, next func(), names []string) []ReviewAction {
	out := []ReviewAction{{ID: "review-keep", Label: "Label is right (a)", OnPress: keep}}
	for i, name := range names {
		idx := i
		out = append(out, ReviewAction{
			ID:      "review-claim-" + itoa(i),
			Label:   "→ " + name + " (" + itoa(i+1) + ")",
			OnPress: func() { relabel(idx) },
		})
	}
	out = append(out,
		ReviewAction{ID: "review-drop", Label: "Drop (d)", OnPress: drop},
		ReviewAction{ID: "review-prev", Label: "Prev (k)", OnPress: prev},
		ReviewAction{ID: "review-next", Label: "Next (j)", OnPress: next},
	)
	return out
}

// TextActions is the SFT text-row row.
func TextActions(keep, toReal, toFP, drop, prev, next func()) []ReviewAction {
	return []ReviewAction{
		{ID: "review-keep", Label: "Keep (a)", OnPress: keep},
		{ID: "review-to-real", Label: "Relabel real", OnPress: toReal},
		{ID: "review-to-fp", Label: "Relabel false-positive", OnPress: toFP},
		{ID: "review-drop", Label: "Drop (d)", OnPress: drop},
		{ID: "review-prev", Label: "Prev (k)", OnPress: prev},
		{ID: "review-next", Label: "Next (j)", OnPress: next},
	}
}

// TicketDecisionActions is the bugs-page workflow pair per state. Empty state
// (or an unrecognized one) offers no actions.
func TicketDecisionActions(state string, decide func(yes bool)) []ReviewAction {
	switch state {
	case "detected", "Detected":
		return []ReviewAction{
			{ID: "review-ticket-yes", Label: "Yes, fix it", Variant: theme.ButtonFilled, OnPress: func() { decide(true) }},
			{ID: "review-ticket-no", Label: "No, it's fine", Variant: theme.ButtonText, OnPress: func() { decide(false) }},
		}
	case "fix-proposed", "FixProposed", "fix_proposed":
		return []ReviewAction{
			{ID: "review-ticket-yes", Label: "Keep it", Variant: theme.ButtonFilled, OnPress: func() { decide(true) }},
			{ID: "review-ticket-no", Label: "Put it back", Variant: theme.ButtonText, OnPress: func() { decide(false) }},
		}
	}
	return nil
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [8]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		p--
		b[p] = '-'
	}
	return string(b[p:])
}

// SetTrainingActions installs the visual question row.
func (panel *ReviewPanel) SetTrainingActions(left, right, next func()) {
	panel.SetActions(TrainingActions(left, right, next))
}

// SetMutantActions installs the preview pair row.
func (panel *ReviewPanel) SetMutantActions(preview, stop, next func()) {
	panel.SetActions(MutantActions(preview, stop, next))
}

// SetClaimActions installs the claim row.
func (panel *ReviewPanel) SetClaimActions(keep func(), relabel func(idx int), drop, prev, next func(), names []string) {
	panel.SetActions(ClaimActions(keep, relabel, drop, prev, next, names))
}

// SetTextActions installs the SFT decide row.
func (panel *ReviewPanel) SetTextActions(keep, toReal, toFP, drop, prev, next func()) {
	panel.SetActions(TextActions(keep, toReal, toFP, drop, prev, next))
}

// SetTicketDecision labels the decision pair for the ticket workflow state,
// or clears it when nobody decides here.
func (panel *ReviewPanel) SetTicketDecision(state string, decide func(yes bool)) {
	panel.SetActions(TicketDecisionActions(state, decide))
}

// SetFinding is the single text entry: finding, oracle, votes. Callers use
// this (or SetTicket) instead of writing review-finding/oracle/votes by ID.
func (panel *ReviewPanel) SetFinding(finding, oracle, votes string) {
	if panel.finding != nil {
		panel.finding.SetText(finding)
	}
	if panel.oracle != nil {
		panel.oracle.SetText(oracle)
	}
	if panel.votes != nil {
		panel.votes.SetText(votes)
	}
}

// SetPremise writes the evidence premise label above the card body and shows
// it. The label is declared in Build; a missing label (a designer renamed it)
// is a no-op.
func (panel *ReviewPanel) SetPremise(s string) {
	lbl, ok := core.FindByID(panel, "review-premise").(*inputs.Label)
	if !ok {
		return
	}
	lbl.SetText(s)
	lbl.Base().SetVisible(true)
}

// HidePremise clears and hides the premise label.
func (panel *ReviewPanel) HidePremise() {
	if lbl, ok := core.FindByID(panel, "review-premise").(*inputs.Label); ok {
		lbl.SetText("")
		lbl.Base().SetVisible(false)
	}
}

// PremiseText reports the premise label, "" when absent.
func (panel *ReviewPanel) PremiseText() string {
	if lbl, ok := core.FindByID(panel, "review-premise").(*inputs.Label); ok {
		return lbl.Text
	}
	return ""
}

// EqualColumns lays children out in identical-width slots so the review panes
// split the row evenly no matter what the shots measure. Owned here so both
// pages share one layout instead of each installing its own copy.
type EqualColumns struct {
	layout.HorizontalLayout
}

// Arrange implements the layout contract.
func (e *EqualColumns) Arrange(children []core.Widget, area render.Rect) {
	if len(children) == 0 {
		return
	}
	pad := e.Padding()
	innerX := area.X + pad.Left
	innerY := area.Y + pad.Top
	innerW := max(0, area.W-pad.Left-pad.Right)
	innerH := max(0, area.H-pad.Top-pad.Bottom)
	w := (innerW - e.Spacing*(len(children)-1)) / len(children)
	if w < 0 {
		w = 0
	}
	x := innerX
	for _, ch := range children {
		childNat := ch.Measure(render.Constraints{MaxW: w, MaxH: innerH})
		offY, spanH := core.ApplyAlignCross(childNat.H, innerH, ch.Base().Hints.Max.H, e.CrossAlign)
		ch.Layout(render.Rect{X: x, Y: innerY + offY, W: w, H: spanH})
		x += w + e.Spacing
	}
}

// EnsureChrome installs what the designer file does not own: equal-width
// image columns and the marks switch default. The caption labels live in
// Build; nothing is mounted here. Idempotent.
func (panel *ReviewPanel) EnsureChrome() {
	if panel.images != nil {
		eng := layout.NewHorizontalLayout(theme.Active().Tokens.Space(2))
		panel.images.SetLayout(&EqualColumns{HorizontalLayout: *eng})
	}
	if sw, ok := core.FindByID(panel, ActionMarks).(*inputs.ButtonGroup); ok {
		sw.SetStretch(0, 0)
		if !sw.SwitchOn() {
			sw.SetSwitchOn(true)
		}
	}
}

// EnsureMarks guarantees the marks switch exists, sets its state, and binds
// onChange. The switch itself is declared in Build; this only wires it.
// Returns the switch, or nil when the tree cannot host one.
func (panel *ReviewPanel) EnsureMarks(on bool, onChange func(bool)) *inputs.ButtonGroup {
	apply := func(sw *inputs.ButtonGroup) *inputs.ButtonGroup {
		sw.SetSwitchOn(on)
		if onChange != nil {
			sw.SubscribeChanged(func(idx int) { onChange(idx == 1) })
		}
		return sw
	}
	if sw, ok := core.FindByID(panel, ActionMarks).(*inputs.ButtonGroup); ok {
		return apply(sw)
	}
	return nil
}

// SetMarksVisible toggles the marks switch together with its
// review-marks-label, so hiding the switch in text mode never orphans the label.
func (panel *ReviewPanel) SetMarksVisible(v bool) {
	if w := core.FindByID(panel, ActionMarks); w != nil {
		w.Base().SetVisible(v)
	}
	if lbl := core.FindByID(panel, "review-marks-label"); lbl != nil {
		lbl.Base().SetVisible(v)
	}
}

// EnsureZoom guarantees the standalone Preview button in review-actions (not
// in the decision group, so ActionLabels keeps reporting exactly the
// decision pair) and sets its visibility. The button is declared hidden in
// Build; this only binds onPress (once) and toggles it. onPress fires on click.
func (panel *ReviewPanel) EnsureZoom(show bool, onPress func()) {
	zoom, ok := core.FindByID(panel, ActionZoom).(*inputs.Button)
	if !ok {
		return
	}
	if onPress != nil && !panel.zoomWired {
		zoom.SubscribeClicked(onPress)
		panel.zoomWired = true
	}
	zoom.SetVisible(show)
}

// SetHeaders labels the two image columns.
func (panel *ReviewPanel) SetHeaders(a, b string) {
	if lbl, ok := core.FindByID(panel, "review-img-a-header").(*inputs.Label); ok {
		lbl.SetText("Current — " + a)
	}
	if lbl, ok := core.FindByID(panel, "review-img-b-header").(*inputs.Label); ok {
		if b == "" {
			lbl.SetText("")
		} else {
			lbl.SetText("Proposed — " + b)
		}
	}
}

// SetCaptions writes the per-pane captions.
func (panel *ReviewPanel) SetCaptions(a, b string) {
	if lbl, ok := core.FindByID(panel, "review-cap-a").(*inputs.Label); ok {
		lbl.SetText(a)
	}
	if lbl, ok := core.FindByID(panel, "review-cap-b").(*inputs.Label); ok {
		lbl.SetText(b)
	}
}

// SetSingleView collapses the Proposed column when fewer than two views exist.
func (panel *ReviewPanel) SetSingleView(single bool) {
	if col := core.FindByID(panel, "review-col-b"); col != nil {
		col.Base().SetVisible(!single)
	}
}

// SetImagesVisible toggles the whole pair (text rows hide it outright).
func (panel *ReviewPanel) SetImagesVisible(v bool) {
	if panel.images != nil {
		panel.images.Base().SetVisible(v)
	}
}

// SetImageSources paints the frozen PNG pair.
func (panel *ReviewPanel) SetImageSources(a, b image.Image) {
	for i, id := range []string{"review-img-a", "review-img-b"} {
		img, ok := core.FindByID(panel, id).(*inputs.Image)
		if !ok {
			continue
		}
		if i == 0 {
			img.Source = a
		} else {
			img.Source = b
		}
		img.SetVisible(true)
		img.Repaint()
	}
}

// SetLiveSlot swaps one column between its PNG image and a live widget.
func (panel *ReviewPanel) SetLiveSlot(slot string, w core.Widget) {
	var imgID, hostID string
	switch slot {
	case "b":
		imgID, hostID = "review-img-b", "review-live-b"
	default:
		imgID, hostID = "review-img-a", "review-live-a"
	}
	host, ok := core.FindByID(panel, hostID).(*inputs.Container)
	if !ok {
		return
	}
	host.SetLayout(layout.NewVerticalLayout(0))
	if slot == "b" {
		if panel.liveBSlot == nil {
			panel.liveBSlot = &singleWidgetSlot{host: host}
		}
		panel.liveBSlot.set(w)
	} else {
		if panel.liveASlot == nil {
			panel.liveASlot = &singleWidgetSlot{host: host}
		}
		panel.liveASlot.set(w)
	}
	host.SetVisible(w != nil)
	if img, ok := core.FindByID(panel, imgID).(*inputs.Image); ok {
		img.SetVisible(w == nil)
	}
}

// LiveSlot returns the live widget hosted in a column, if any.
func (panel *ReviewPanel) LiveSlot(slot string) core.Widget {
	if slot == "b" {
		if panel.liveBSlot != nil {
			return panel.liveBSlot.widget
		}
	} else if panel.liveASlot != nil {
		return panel.liveASlot.widget
	}
	hostID := "review-live-a"
	if slot == "b" {
		hostID = "review-live-b"
	}
	host, ok := core.FindByID(panel, hostID).(*inputs.Container)
	if !ok {
		return nil
	}
	for _, ch := range host.Children() {
		return ch
	}
	return nil
}

// ClearLive hides both live hosts (used when leaving live mode).
func (panel *ReviewPanel) ClearLive() {
	for _, id := range []string{"review-live-a", "review-live-b"} {
		if host, ok := core.FindByID(panel, id).(*inputs.Container); ok {
			host.SetVisible(false)
		}
	}
}

// ClearVisuals resets the visual pair to empty: headers, captions, live
// hosts, and images cleared.
func (panel *ReviewPanel) ClearVisuals() {
	panel.SetHeaders("", "")
	panel.SetCaptions("", "")
	panel.ClearLive()
	panel.SetImageSources(nil, nil)
}

// ShowStagedEvidence is the single write path for staged ticket content: the
// content goes in the evidence slot and the zoom affordance follows whether
// the content offers an expander. Callers compute the content; the panel owns
// the slot.
func (panel *ReviewPanel) ShowStagedEvidence(content core.Widget, canZoom bool) {
	panel.SetEvidence(content)
	panel.EnsureZoom(canZoom, nil)
}

// BindChat binds a ChatService to the panel chat through the accessor (not
// FindByID). Returns false when the tree predates the chat.
func (panel *ReviewPanel) BindChat(svc inputs.ChatService) bool {
	if panel.chat == nil {
		return false
	}
	panel.chat.SetService(svc)
	return true
}

// ClearChat scopes the transcript to the row on screen.
func (panel *ReviewPanel) ClearChat() {
	if panel.chat != nil {
		panel.chat.Clear()
	}
}

// SetChatVisible toggles the inline chat.
func (panel *ReviewPanel) SetChatVisible(v bool) {
	if panel.chat != nil {
		panel.chat.Base().SetVisible(v)
	}
}

// ReportNote shows a success/failure note in the banner WITHOUT replacing
// staged evidence (the old Swap(note) path destroyed it). ok=true shows an
// informational message, ok=false an error.
func (panel *ReviewPanel) ReportNote(ok bool, msg string) {
	if ok {
		panel.ShowMessage(msg)
	} else {
		panel.ShowError(msg)
	}
}
