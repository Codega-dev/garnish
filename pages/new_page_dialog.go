package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/expert"
	"example.com/garnish/app/pagetemplates"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/taskintake"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// NewPageKind says what a picked card creates.
type NewPageKind int

const (
	// NewPageBlank is today's empty page: one vertical container.
	NewPageBlank NewPageKind = iota
	// NewPageBlankDialog is a dialog-rooted document, for authoring modals.
	NewPageBlankDialog
	// NewPageTemplate instantiates a registered page template.
	NewPageTemplate
)

// NewPageChoice is what the dialog hands back: which starting point, under
// what file name, and whether the user asked to go straight on to binding.
type NewPageChoice struct {
	// Name is the file name stem the user typed, without an extension.
	Name       string
	Kind       NewPageKind
	TemplateID string
	// Connect is true when the user chose "Create + connect data…" rather
	// than plain Create.
	Connect bool
}

// GenerateRequest is what the dialog hands back when the user chooses
// "Generate with AI": the description they typed (which also ranked the
// layout cards), the picked template if they chose one, the routing enums,
// and — once filed — the Task id. A picked template rides the brief as
// layer 1's preferred input; unpicked means layer 1 free-composes.
type GenerateRequest struct {
	Title      string
	Brief      string
	TemplateID string
	Scope      string
	Skill      string
	TaskID     string
}

// thumbnail geometry. The generated shots are 8:5; the card shows them at a
// third of that, which is the size a three-column grid affords in a dialog.
const (
	newPageThumbW = 240
	newPageThumbH = 150
	// newPageCardW is the width new_page_choice_card.glimmer.go declares
	// (280); it pins every card to one width so the wrapped rows line up
	// and must match it. The height stays automatic so a card is exactly
	// as tall as its text.
	newPageCardW = 280
)

// newPageEntry is one card in the grid and the choice it stands for.
type newPageEntry struct {
	kind NewPageKind
	// tmpl is the zero Template for the two blank kinds.
	tmpl pagetemplates.Template
	card *inputs.Card
}

// NewPageDialog is the picker shown when creating a .glimmer.go: a grid of
// starting points — Blank, Blank dialog, and the curated page templates — with
// a search box that ranks the whole registry, curated or not, against a
// free-text description.
//
// The dialog only decides; it writes nothing. The host receives a
// NewPageChoice and owns creating, opening, and (when the user asked for it)
// running the binding step.
//
// **invariant:** at most one entry is selected, and the actions match it —
// Create is offered only when there is something to create, and the
// connect-data action only when the selection actually has data to bind.
// **invariant:** filing results reach widgets only through pendingUI,
// drained by Update on the UI goroutine — the Assistant page discipline.
type NewPageDialog struct {
	*core.BaseWidget

	name    *inputs.TextInput
	search  *inputs.TextInput
	chat    *inputs.Chat
	grid    *inputs.Container
	empty   *inputs.Label
	status  *inputs.NotificationList
	create  *inputs.Button
	connect *inputs.Button

	scope     *inputs.ComboBox
	skill     *inputs.ComboBox
	useThread *inputs.Button
	generate  *inputs.Button

	pendingUI chan func()
	// generating guards the Generate button while a filing is in flight —
	// without it a double click files the brief twice.
	generating bool
	// clarifying guards the chat while a model turn is in flight.
	clarifying bool

	// fileTask files the brief as a Task; substituted in tests. nil means
	// the live make-ticket path.
	fileTask func(ctx context.Context, spec taskintake.Spec) (string, error)
	// nominate fetches the expert's standard-feature list for the first
	// clarify turn; substituted in tests. nil means the live
	// nominate-via-omni path, which skips itself when no data server is
	// configured.
	nominate func(ctx context.Context, cfg appsettings.Settings, brief string) (expert.Nomination, bool)
	// loadSettings reads the app settings; substituted in tests so turns
	// never depend on (or touch) the developer's real settings file. nil
	// means the live store.
	loadSettings func() appsettings.Settings
	// chatRun runs one model turn over the chat history; substituted in
	// tests. nil means the live mci.clarify handler over omni.
	chatRun func(ctx context.Context, history []clarifyMessage, task, system string) (string, error)

	entries  []newPageEntry
	selected int

	// emb, when set, ranks the templates against the description semantically.
	// It is used on submit rather than per keystroke: it costs a round trip,
	// and filtering has to stay instant while someone is still typing.
	emb pagetemplates.Embedder

	// OnCreate fires when the user confirms a choice.
	OnCreate func(NewPageChoice)
	// OnGenerate fires when the user's description has been filed as a
	// Task. The host owns closing and reporting — the dialog only files.
	// Fires on the UI goroutine.
	OnGenerate func(GenerateRequest)
	// OnCancel fires when the user dismisses without creating.
	OnCancel func()
}

// NewNewPageDialog builds the picker and wires its controls.
func NewNewPageDialog() *NewPageDialog {
	d := &NewPageDialog{BaseWidget: core.NewBaseWidget("newPageDialog"), selected: -1}
	d.pendingUI = make(chan func(), 16)
	d.Build()
	d.wire()
	return d
}

// Update drains background filing results marshalled off the network
// goroutine. Must run on the UI goroutine — the framework's tree walk.
func (d *NewPageDialog) Update() {
	for {
		select {
		case fn := <-d.pendingUI:
			fn()
		default:
			return
		}
	}
}

// post marshals fn back to the UI thread (run by Update).
func (d *NewPageDialog) post(fn func()) { d.pendingUI <- fn }

// SetName pre-fills the file name. The explorer passes the conflict-free
// suggestion it already computed, so the user can overtype rather than invent
// a name.
func (d *NewPageDialog) SetName(stem string) {
	if d.name != nil {
		d.name.SetText(stem)
	}
}

// SetBrief pre-fills the description box the Generate flow files as its
// brief. SetText publishes Changed, so the template cards re-rank against
// the brief for free — the user sees layouts matched to what they asked
// for. Prefill only: nothing files until the user picks and confirms.
func (d *NewPageDialog) SetBrief(text string) {
	if d.search != nil {
		d.search.SetText(text)
	}
}

func (d *NewPageDialog) wire() {
	d.name, _ = core.FindByID(d, "new-page-name").(*inputs.TextInput)
	d.search, _ = core.FindByID(d, "new-page-search").(*inputs.TextInput)
	d.grid, _ = core.FindByID(d, "new-page-grid").(*inputs.Container)
	d.empty, _ = core.FindByID(d, "new-page-empty").(*inputs.Label)
	d.status, _ = core.FindByID(d, "new-page-status").(*inputs.NotificationList)
	d.create, _ = core.FindByID(d, "new-page-create").(*inputs.Button)
	d.connect, _ = core.FindByID(d, "new-page-connect").(*inputs.Button)

	if d.status != nil {
		d.status.Hide() // until a validation error
	}
	d.scope, _ = core.FindByID(d, "new-page-scope").(*inputs.ComboBox)
	d.skill, _ = core.FindByID(d, "new-page-skill").(*inputs.ComboBox)
	if d.scope != nil {
		d.scope.SetSelected(1, true) // page — mirrors the assistant default
	}
	if d.skill != nil {
		d.skill.SetSelected(0, true) // build
	}
	d.generate, _ = core.FindByID(d, "new-page-generate").(*inputs.Button)
	if d.generate != nil {
		d.generate.SubscribeClicked(func() { d.submitGenerate() })
	}
	d.chat, _ = core.FindByID(d, "new-page-chat").(*inputs.Chat)
	if d.chat != nil {
		d.chat.SubscribeSend(func(sub inputs.ChatSubmission) { d.submitClarify(sub.Text) })
	}
	d.useThread, _ = core.FindByID(d, "new-page-use-thread").(*inputs.Button)
	if d.useThread != nil {
		d.useThread.SubscribeClicked(func() { d.distillThread() })
	}
	if d.search != nil {
		// Typing filters locally and instantly; pressing Enter asks the
		// embedder, which can match words the templates never use.
		d.search.SubscribeChanged(func(string) { d.populate(false) })
		d.search.SubscribeSubmitted(func() { d.populate(true) })
	}
	if b, ok := core.FindByID(d, "new-page-cancel").(*inputs.Button); ok {
		// Cancel's Text variant is declared in Build(); wiring only
		// subscribes here.
		b.SubscribeClicked(func() {
			if d.OnCancel != nil {
				d.OnCancel()
			}
		})
	}
	if d.connect != nil {
		d.connect.SubscribeClicked(func() { d.confirm(true) })
	}
	if d.create != nil {
		d.create.SubscribeClicked(func() { d.confirm(false) })
	}

	d.populate(false)
}

// SetEmbedder supplies the embedder used for semantic ranking. Without one the
// picker searches lexically, which is the offline behaviour and needs no
// server.
func (d *NewPageDialog) SetEmbedder(emb pagetemplates.Embedder) { d.emb = emb }

// populate rebuilds the grid. With an empty search box it shows the blank
// starting points followed by the curated templates; with a query it shows
// what ranked, and nothing else — a "Blank" card among search results for
// "dashboard" would just be noise.
//
// semantic asks the embedder when one is configured; it falls back to lexical
// on its own if the models are not comparable or the call fails, so a
// misconfigured or unreachable server costs a round trip, not the feature.
func (d *NewPageDialog) populate(semantic bool) {
	query := ""
	if d.search != nil {
		query = strings.TrimSpace(d.search.Text())
	}

	d.entries = nil
	switch {
	case query == "":
		d.entries = append(d.entries,
			newPageEntry{kind: NewPageBlank},
			newPageEntry{kind: NewPageBlankDialog},
		)
		for _, t := range pagetemplates.Curated() {
			d.entries = append(d.entries, newPageEntry{kind: NewPageTemplate, tmpl: t})
		}
	default:
		var emb pagetemplates.Embedder
		if semantic {
			emb = d.emb
		}
		for _, m := range pagetemplates.SearchWith(query, 12, emb) {
			d.entries = append(d.entries, newPageEntry{kind: NewPageTemplate, tmpl: m.Template})
		}
	}

	kids := make([]core.Widget, 0, len(d.entries))
	for i := range d.entries {
		idx := i
		card := d.buildCard(d.entries[i])
		card.SubscribeClicked(func() { d.selectIndex(idx) })
		d.entries[i].card = card
		kids = append(kids, card)
	}
	if d.grid != nil {
		d.grid.SetChildren(kids)
	}
	if d.empty != nil {
		d.empty.SetVisible(len(d.entries) == 0)
	}
	d.selectIndex(0)
}

// buildCard renders one starting point as a picker card. The binding line is
// derived from the template's slots, so it cannot disagree with what the
// binding step will ask for.
func (d *NewPageDialog) buildCard(e newPageEntry) *inputs.Card {
	var id, headline, supporting, meta string
	switch e.kind {
	case NewPageBlank:
		id, headline = "blank", "Blank"
		supporting = "An empty page to build up yourself."
		meta = "No data"
	case NewPageBlankDialog:
		id, headline = "blank-dialog", "Blank dialog"
		supporting = "An empty modal surface, for authoring a dialog rather than a page."
		meta = "No data"
	default:
		id, headline = e.tmpl.ID, e.tmpl.Name
		supporting = e.tmpl.Desc
		meta = e.tmpl.BindingSummary()
	}

	pc := NewNewPageChoiceCard("new-page-card-" + id)
	c := pc.Card

	if e.kind == NewPageTemplate {
		if raw, ok := pagetemplates.Thumbnail(e.tmpl.ID); ok {
			if img, err := canvas.DecodeImage(raw); err == nil {
				pic := inputs.NewImage(c.ID()+"-media", img)
				// FitContain: the shot is a faithful shrink of the page, and
				// cropping it would hide the very arrangement being chosen.
				pic.Fit = inputs.FitContain
				pic.SetFixedSize(newPageThumbW, newPageThumbH)
				c.SetMedia(pic)
			}
		}
	}

	c.SetHeadline(headline)
	c.SetSupporting(supporting)
	if lbl, ok := core.FindByID(c, c.ID()+"-meta").(*inputs.Label); ok && lbl != nil {
		lbl.SetText(meta)
		lbl.SetVisible(meta != "")
	}
	return c
}

// selectIndex moves the selection, which the cards themselves do not do — a
// single-select grid owns which one is chosen.
func (d *NewPageDialog) selectIndex(i int) {
	if i < 0 || i >= len(d.entries) {
		d.selected = -1
	} else {
		d.selected = i
	}
	for j := range d.entries {
		if c := d.entries[j].card; c != nil {
			c.SetSelected(j == d.selected)
		}
	}
	d.refreshActions()
}

// refreshActions keeps the buttons honest: nothing to create means no Create,
// and a selection with no data to bind means no connect-data action.
func (d *NewPageDialog) refreshActions() {
	var canBind bool
	if d.selected >= 0 {
		e := d.entries[d.selected]
		canBind = e.kind == NewPageTemplate && len(e.tmpl.Slots) > 0
	}
	if d.connect != nil {
		d.connect.SetVisible(canBind)
	}
	if d.create != nil {
		d.create.SetVisible(d.selected >= 0)
	}
}

func (d *NewPageDialog) confirm(connect bool) {
	if d.selected < 0 || d.selected >= len(d.entries) {
		d.setError("Pick a starting point first.")
		return
	}
	stem := ""
	if d.name != nil {
		stem = strings.TrimSpace(d.name.Text())
	}
	if stem == "" {
		d.setError("Give the page a file name.")
		return
	}
	if d.status != nil {
		d.status.Hide()
	}

	e := d.entries[d.selected]
	choice := NewPageChoice{Name: stem, Kind: e.kind, Connect: connect}
	if e.kind == NewPageTemplate {
		choice.TemplateID = e.tmpl.ID
	}
	if d.OnCreate != nil {
		d.OnCreate(choice)
	}
}

// submitGenerate files the description as a generation Task — the "what it
// does" half the picker cannot build locally. The picked layout card, when
// the selection is a template, rides the brief as layer 1's preferred
// input; unpicked means layer 1 free-composes. Filing runs off the UI
// goroutine; the outcome returns through pendingUI, so OnGenerate always
// fires on the UI goroutine. Must be called on the UI goroutine.
func (d *NewPageDialog) submitGenerate() {
	if d.generating {
		return
	}
	brief := ""
	if d.search != nil {
		brief = strings.TrimSpace(d.search.Text())
	}
	if brief == "" {
		d.setError("Describe what the page should do first.")
		return
	}
	title := ""
	if d.name != nil {
		title = strings.TrimSpace(d.name.Text())
	}
	if title == "" {
		title = truncateLine(brief)
	}
	templateID := ""
	if d.selected >= 0 && d.selected < len(d.entries) &&
		d.entries[d.selected].kind == NewPageTemplate {
		templateID = d.entries[d.selected].tmpl.ID
	}
	req := GenerateRequest{
		Title:      title,
		Brief:      brief,
		TemplateID: templateID,
		Scope:      dialogCombo(d.scope),
		Skill:      dialogCombo(d.skill),
	}
	if req.Scope == "" {
		req.Scope = "page"
	}
	if req.Skill == "" {
		req.Skill = "build"
	}
	file := d.fileTask
	if file == nil {
		file = fileTaskLive
	}
	d.generating = true
	if d.generate != nil {
		d.generate.SetEnabled(false)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		desc := req.Brief
		if req.TemplateID != "" {
			desc += "\n\nPreferred layout template: " + req.TemplateID
		}
		id, err := file(ctx, taskintake.Spec{
			Title:       req.Title,
			Description: desc,
			Scope:       req.Scope,
			Skill:       req.Skill,
			Caption:     req.Brief,
			Page:        pagePathForTemplate(req.TemplateID),
		})
		d.post(func() {
			d.generating = false
			if d.generate != nil {
				d.generate.SetEnabled(true)
			}
			if err != nil {
				d.setError("Couldn't file the task: " + err.Error())
				return
			}
			req.TaskID = id
			if d.OnGenerate != nil {
				d.OnGenerate(req)
			}
		})
	}()
}

// dialogCombo reads a routing combo, tolerating a control that failed to
// resolve — comboValue assumes non-nil, and the dialog must still file
// (with the caller's defaults) rather than panic.
func dialogCombo(c *inputs.ComboBox) string {
	if c == nil {
		return ""
	}
	return comboValue(c)
}

// pagePathForTemplate maps a layout template ID to the .glimmer.go page it
// was captured from, when the ID already carries that shape. Otherwise ""
// (no invented path — an invented value would stage the wrong page).
func pagePathForTemplate(templateID string) string {
	if strings.HasSuffix(templateID, ".glimmer.go") {
		return templateID
	}
	return ""
}

// fileTaskLive is the make-ticket path — the same call the assistant's
// toolbar makes.
func fileTaskLive(ctx context.Context, spec taskintake.Spec) (string, error) {
	return taskintake.Create(ctx, gql.ClientFromAppSettings(), spec)
}

// The clarify thread settles "what should this do" before anything files.
// Short by design: the thread is ephemeral scaffolding for the brief box,
// not a record — nothing here is captured to AgentSessions.

// clarifySystem keeps the thread on specification: questions when vague,
// a buildable confirmation when concrete, never code.
const clarifySystem = "You are helping design one garnish UI page. Ask short clarifying questions when the request is vague (what data it shows, what actions it needs); when it is concrete, confirm the understanding in one paragraph a builder could generate from. When standard features arrive with sources (an expert nomination verified by pinned search), present them as an include/exclude list with citations. Never write code."

// distillSystem folds the settled thread into the brief box.
const distillSystem = "Distill this page-design conversation into a single-paragraph build brief: what the page shows, its data, its actions. Output ONLY the brief, no preamble."

// submitClarify runs one model turn over the thread. Must be called on the
// UI goroutine; the turn runs off it and the reply returns through
// pendingUI.
func (d *NewPageDialog) submitClarify(text string) {
	if d.chat == nil || d.clarifying || strings.TrimSpace(text) == "" {
		return
	}
	history := chatHistory(d.chat.Messages())
	d.chat.AppendMessage(inputs.ChatRoleUser, text)
	run := d.chatRun
	if run == nil {
		run = clarifyLive
	}
	nom := d.nominate
	if nom == nil {
		nom = nominateViaOmni
	}
	// The first turn carries the expert's feature list when one is
	// available: the user sees candidate features before any questions,
	// which is what makes the include/exclude close land. Later turns
	// refine, so they run on the thread alone. With ExpertAskFirst set,
	// the first turn only offers (no request is spent) and the word
	// "suggest" on any turn forces the fetch.
	first := len(history) == 0
	forceNom := isSuggestTrigger(text)
	load := d.loadSettings
	if load == nil {
		load = appsettings.Load
	}
	cfg := load()
	askFirst := cfg.ExpertAskFirst
	d.clarifying = true
	d.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		system := clarifySystem
		brief := text
		if forceNom && !first {
			// "suggest" buys a nomination for the thread's original ask,
			// not for the word itself.
			brief = firstUserText(history, text)
		}
		if forceNom || (first && !askFirst) {
			if n, ok := nom(ctx, cfg, brief); ok {
				system = nominationSystem(n)
			}
		}
		reply, err := run(ctx, history, text, system)
		d.post(func() {
			d.clarifying = false
			d.chat.SetBusy(false)
			if err != nil {
				d.setError("Chat failed: " + err.Error())
				return
			}
			if strings.TrimSpace(reply) == "" {
				d.setError("The model returned no answer (it may have stopped while still reasoning).")
				return
			}
			d.chat.AppendMessage(inputs.ChatRoleAssistant, reply)
			if askFirst && first && !forceNom {
				d.chat.AppendMessage(inputs.ChatRoleAssistant, suggestOffer)
			}
		})
	}()
}

// suggestOffer is the no-spend alternative to an automatic nomination:
// the user buys the fetch explicitly by answering "suggest".
const suggestOffer = "I can fetch the standard features for this as an include/exclude list (about one request). Reply `suggest` to fetch them, or just keep chatting."

// isSuggestTrigger reports whether the turn explicitly buys a nomination.
func isSuggestTrigger(text string) bool {
	return strings.EqualFold(strings.TrimSpace(text), "suggest")
}

// firstUserText returns the thread's opening ask — what a later "suggest"
// buys a nomination for — falling back to the current text when the thread
// has no earlier user turn.
func firstUserText(history []clarifyMessage, fallback string) string {
	for _, m := range history {
		if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
			return m.Content
		}
	}
	return fallback
}

// distillThread folds the thread into the brief box and re-ranks the layout
// cards on it, so what the user picked still matches what they described.
func (d *NewPageDialog) distillThread() {
	if d.chat == nil || d.search == nil || d.clarifying {
		return
	}
	if len(d.chat.Messages()) == 0 {
		d.setError("Chat first — there is no thread to distill yet.")
		return
	}
	history := chatHistory(d.chat.Messages())
	run := d.chatRun
	if run == nil {
		run = clarifyLive
	}
	d.clarifying = true
	d.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		brief, err := run(ctx, history, "Distill the thread above into the brief.", distillSystem)
		d.post(func() {
			d.clarifying = false
			d.chat.SetBusy(false)
			if err != nil {
				d.setError("Chat failed: " + err.Error())
				return
			}
			if strings.TrimSpace(brief) == "" {
				d.setError("The model returned no brief.")
				return
			}
			d.search.SetText(strings.TrimSpace(brief))
			d.populate(false)
		})
	}()
}

// clarifyMessage is one turn of the clarify thread in the shape the
// mci.clarify handler takes: plain {role, content} pairs, user/assistant
// only.
type clarifyMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// clarifyLive runs one clarify turn through mci's clarify handler over
// omni's plugin reverse-RPC route — the same transport as nominateViaOmni.
// Model routing lives server-side: the desktop never dials a model.
func clarifyLive(ctx context.Context, history []clarifyMessage, task, system string) (string, error) {
	cfg := appsettings.Load()
	if strings.TrimSpace(cfg.ServerURL) == "" {
		return "", fmt.Errorf("no data server configured — set the data server in Settings")
	}
	raw, err := gql.New(cfg.ServerURL, cfg.DataToken()).PluginCall(ctx, "mci.clarify", map[string]any{
		"history": history,
		"system":  system,
		"task":    task,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &out); err == nil && strings.TrimSpace(out.Text) != "" {
		return out.Text, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && strings.TrimSpace(s) != "" {
		return s, nil
	}
	return "", fmt.Errorf("mci.clarify returned an unparseable result")
}

// setError surfaces a validation failure in the dialog rather than silently
// refusing the click.
func (d *NewPageDialog) setError(msg string) {
	if d.status == nil {
		return
	}
	d.status.SetBody(msg)
	d.status.Show()
}

// chatHistory renders a tab transcript as the handler's history:
// user/assistant turns only (tool-call and system-notice rows are UI
// bookkeeping), oldest first, blanks dropped.
func chatHistory(msgs []inputs.ChatMessage) []clarifyMessage {
	out := make([]clarifyMessage, 0, len(msgs))
	for _, m := range msgs {
		var role string
		switch m.Role {
		case inputs.ChatRoleUser:
			role = "user"
		case inputs.ChatRoleAssistant:
			role = "assistant"
		default:
			continue
		}
		if strings.TrimSpace(m.Text) == "" {
			continue
		}
		out = append(out, clarifyMessage{Role: role, Content: m.Text})
	}
	return out
}
