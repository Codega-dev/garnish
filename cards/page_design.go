package cards

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// pageModelWidgets is the widget pick a Change pin offers: the catalog
// widgets the page model may emit. A fixed list keeps the pick honest —
// a pin can only name a widget the grammar scores.
var pageModelWidgets = []string{
	"Label", "Button", "TextInput", "NumberInput", "ComboBox", "CheckBox",
	"Switch", "RadioButton", "Slider", "ProgressBar", "Container", "Card",
	"Toolbar", "Tree", "Image", "Chip", "Badge", "Accordion", "TabView",
}

// briefKinds are the brief v3 kind enum, in the schema's order.
var briefKinds = []string{"dashboard", "settings", "form", "detail", "list/table", "landing", "pricing",
	"docs", "auth", "error", "email", "chat", "kanban", "calendar", "other"}

// PageDesignClient is the mci.page.* surface the view needs. *pagedesign.Client
// satisfies it; tests substitute a fake.
type PageDesignClient interface {
	Bundle(ctx context.Context, ticketID string, round int) (pagedesign.Bundle, error)
	UpdateBrief(ctx context.Context, ticketID string, brief pagedesign.Brief) (pagedesign.Bundle, error)
	Revise(ctx context.Context, ticketID string, fb pagedesign.Feedback) (pagedesign.Bundle, error)
	Approve(ctx context.Context, ticketID, alt string) (pagedesign.ApproveResult, error)
}

// altSlot is one of the three declared alternative cards: the card, its
// thumbnail, caption, pick row and pick button, and the id of the alternative it shows.
type altSlot struct {
	card    *inputs.Container
	thumb   *inputs.Image
	info    *inputs.Label
	pickRow *inputs.Container
	pick    *inputs.Button
	altID   string
}

// PageDesignView is the Tickets detail for a page design: a Designs ticket
// (kind = page) with a page-model bundle. It shows the three alternatives
// as thumbnails, the picked alternative as a live materialised tree, the
// editable brief card beside them, pin chips from widget selection on the
// live tree, one single-select per question, and Revise / Approve / Open
// in canvas. Actions that cannot apply are absent, never greyed: while a
// round runs the view shows progress and the actions disappear.
//
// Composition is catalog widgets only, geometry from Space multiples, and
// every control nil-tolerated, so a bundle missing a section still reads.
//
// **invariant:** SetTicket(nil-bundle) clears — the host clears the hidden
// view whenever it shows another, so no view keeps a stale ticket.
type PageDesignView struct {
	*core.BaseWidget
	annotator
	actionBar

	bundle  pagedesign.Bundle
	pins    []pagedesign.Pin
	answers map[string]string
	written string // build path after Approve, driving Open in canvas

	client PageDesignClient
	thumbs *pagedesign.ThumbCache
	// OnOpenCanvas opens path in a canvas tab. Set by the host page
	// (cards cannot import pages); tests observe it.
	OnOpenCanvas func(path string)

	header   *inputs.Label
	subhead  *inputs.Label
	progress *inputs.Label
	alts     *inputs.Container
	pageHost *pageHost
	summary  *inputs.Label
	kindLine *inputs.Label
	holds    *inputs.Label

	briefBox   *inputs.Container
	kindPick   *inputs.ComboBox
	kindSeen   *inputs.Label
	regions    *inputs.Container
	addItem    *inputs.TextInput
	regenBtn   *inputs.Button
	pinBox     *inputs.Container
	selLine    *inputs.Label
	pending    string
	changeTo   *inputs.ComboBox
	keepBtn    *inputs.Button
	removeBtn  *inputs.Button
	changeBtn  *inputs.Button
	questBox   *inputs.Container
	openBtn    *inputs.Button
	pinsTitle  *inputs.Label
	questTitle *inputs.Label

	// altSlots are indexed by position in the round, pd-alt-1..3; altID is guarded by mu.
	altSlots     [3]altSlot
	regionsSrc   *briefRowsSource
	questionsSrc *questionRowsSource
	pinsSrc      *pinRowsSource
}

// NewPageDesignView constructs the empty view.
//
// The static skeleton (titles, the declared alternatives strip, stamped
// hosts, brief card chrome, pin row, questions host and the shared
// revise/approve bar) lives in page_design.glimmer.go Build; data rows stamp
// through the sources bound here. Behaviour wires by id after Build.
func NewPageDesignView() *PageDesignView {
	v := &PageDesignView{
		BaseWidget: core.NewBaseWidget("page-design"),
		answers:    map[string]string{},
		thumbs:     pagedesign.NewThumbCache(),
	}
	v.Build()
	v.wire()
	v.clear()
	return v
}

// wire looks up Build's widgets by id, subscribes behaviour and binds the
// stamped hosts to their sources. No child-list mutation happens here.
func (v *PageDesignView) wire() {
	v.repaint = func() { v.Repaint() }
	v.poster = liveAnnotationPoster{}
	v.id = "page-design"

	v.header, _ = core.FindByID(v, "pd-title").(*inputs.Label)
	v.subhead, _ = core.FindByID(v, "pd-subhead").(*inputs.Label)
	v.progress, _ = core.FindByID(v, "pd-progress").(*inputs.Label)
	v.alts, _ = core.FindByID(v, "pd-alts").(*inputs.Container)
	for i := range v.altSlots {
		id := "pd-alt-" + strconv.Itoa(i+1)
		s := &v.altSlots[i]
		s.card, _ = core.FindByID(v, id).(*inputs.Container)
		s.thumb, _ = core.FindByID(v, id+"-thumb").(*inputs.Image)
		s.info, _ = core.FindByID(v, id+"-info").(*inputs.Label)
		s.pickRow, _ = core.FindByID(v, id+"-pickrow").(*inputs.Container)
		s.pick, _ = core.FindByID(v, id+"-pick").(*inputs.Button)
	}
	v.summary, _ = core.FindByID(v, "pd-summary").(*inputs.Label)
	v.kindLine, _ = core.FindByID(v, "pd-kind").(*inputs.Label)
	v.holds, _ = core.FindByID(v, "pd-placeholders").(*inputs.Label)
	v.briefBox, _ = core.FindByID(v, "pd-brief").(*inputs.Container)
	v.kindPick, _ = core.FindByID(v, "pd-kind-pick").(*inputs.ComboBox)
	// Options ride here, not in Build: goread does not read package-var
	// constructor args, so a designer save would delete them.
	v.kindPick.SetOptions(briefKinds)
	v.kindSeen, _ = core.FindByID(v, "pd-kind-seen").(*inputs.Label)
	v.regions, _ = core.FindByID(v, "pd-regions").(*inputs.Container)
	if addItem, ok := core.FindByID(v, "pd-add-item").(*inputs.TextInput); ok && addItem != nil {
		v.addItem = addItem
	}
	if addBtn, ok := core.FindByID(v, "pd-add-item-btn").(*inputs.Button); ok && addBtn != nil {
		addBtn.SubscribeClicked(func() { v.addBriefItem() })
	}
	if regen, ok := core.FindByID(v, "pd-regen").(*inputs.Button); ok && regen != nil {
		v.regenBtn = regen
		v.regenBtn.SubscribeClicked(func() { v.Regenerate() })
	}
	v.pinsTitle, _ = core.FindByID(v, "pd-pins-title").(*inputs.Label)
	v.pinBox, _ = core.FindByID(v, "pd-pins").(*inputs.Container)
	v.selLine, _ = core.FindByID(v, "pd-selected").(*inputs.Label)
	if keep, ok := core.FindByID(v, "pd-pin-keep").(*inputs.Button); ok && keep != nil {
		v.keepBtn = keep
		v.keepBtn.SubscribeClicked(func() { v.AddPin("keep", "") })
	}
	if remove, ok := core.FindByID(v, "pd-pin-remove").(*inputs.Button); ok && remove != nil {
		v.removeBtn = remove
		v.removeBtn.SubscribeClicked(func() { v.AddPin("remove", "") })
	}
	v.changeTo, _ = core.FindByID(v, "pd-pin-widget").(*inputs.ComboBox)
	// Options ride here, not in Build: goread does not read package-var
	// constructor args, so a designer save would delete them.
	v.changeTo.SetOptions(pageModelWidgets)
	if change, ok := core.FindByID(v, "pd-pin-change").(*inputs.Button); ok && change != nil {
		v.changeBtn = change
		v.changeBtn.SubscribeClicked(func() { v.AddPin("change", v.changeWidget()) })
	}
	v.questTitle, _ = core.FindByID(v, "pd-questions-title").(*inputs.Label)
	v.questBox, _ = core.FindByID(v, "pd-questions").(*inputs.Container)
	if openBtn, ok := core.FindByID(v, "pd-open-canvas").(*inputs.Button); ok && openBtn != nil {
		v.openBtn = openBtn
		v.openBtn.SubscribeClicked(func() { v.OpenInCanvas() })
	}

	v.toolGroup, _ = core.FindByID(v, "pd-tools").(*inputs.ButtonGroup)
	v.toolRow, _ = core.FindByID(v, "pd-tools-row").(*inputs.Container)
	v.toolGroup.SetActive(0)
	v.toolGroup.SubscribeChanged(func(i int) { v.applyToolGroup(i) })
	v.liveHost, _ = core.FindByID(v, "pd-live").(*inputs.Container)
	v.overlay, _ = core.FindByID(v, "pd-overlay").(*inputs.DrawOverlay)
	v.overlay.Hints.StretchH, v.overlay.Hints.StretchV = 1, 1
	v.overlay.SubscribeStrokeCommitted(func(s inputs.Stroke) { v.onStrokeCommitted(s) })
	v.overlay.SubscribeMarkSelected(func(n int) { v.onMarkSelected(n) })
	v.overlay.SubscribeStrokeErased(func(s inputs.Stroke) { v.onStrokeErased(s) })
	// The overlay starts on the tool the group shows selected (Pen).
	v.applyToolGroup(v.toolGroup.Active())
	v.liveNote, _ = core.FindByID(v, "pd-live-note").(*inputs.Label)
	v.liveNote.Wrap = true
	v.liveNote.Base().SetVisible(false)
	v.wireNote()
	v.status, _ = core.FindByID(v, "pd-status").(*inputs.NotificationList)
	v.status.Open = false
	v.status.Base().SetVisible(false)

	v.reviseIn, _ = core.FindByID(v, "pd-revise-text").(*inputs.TextInput)
	v.actionsRow, _ = core.FindByID(v, "pd-actions").(*inputs.Container)
	v.reviseBtn, _ = core.FindByID(v, "pd-revise").(*inputs.Button)
	v.reviseBtn.SubscribeClicked(func() { _, _ = v.Revise() })
	v.approveBtn, _ = core.FindByID(v, "pd-approve").(*inputs.Button)
	v.approveBtn.SubscribeClicked(func() { _ = v.Approve() })

	v.OnUpdate = v.update
	v.Hints.StretchH, v.Hints.StretchV = 1, 1

	v.summary.Wrap = true
	v.holds.Wrap = true

	v.pinsSrc = &pinRowsSource{}
	v.pinBox.SetSource(v.pinsSrc, v.pinRowTemplate())
}

// briefRowsSource is the synchronous in-memory source behind the stamped
// brief regions host: every render reseeds it wholesale with the regions
// and their sections flattened into one list in brief order, and publishes
// Reload, so the binding stamps one row per region and section during
// layout with no pump.
type briefRowsSource struct {
	items   []briefRow
	byKey   map[string]*briefRow
	changes core.Publisher[data.Change[data.Row]]
}

// briefRow is one stamped regions-host row: a region, or one of its
// sections (section says which), with its chip labels and the items they
// name.
type briefRow struct {
	key     string
	ri, si  int
	section bool
	name    string
	items   []briefChip
}

// briefChip is one chip label in a row, tied to the item it names: the
// label is unique within the row — a later repeat of a label carries
// " (2)", " (3)" and so on — because ChipInput values never repeat.
type briefChip struct {
	label string
	kind  itemKind
	idx   int
}

// hasLabel reports whether the row already carries the chip label.
func (r *briefRow) hasLabel(label string) bool {
	for _, c := range r.items {
		if c.label == label {
			return true
		}
	}
	return false
}

// RegionsSource is the rows the regions host stamps from its declared
// template: one row per region, then one row per section in brief order.
func (v *PageDesignView) RegionsSource() data.PagedSource[data.Row] {
	if v.regionsSrc == nil {
		v.regionsSrc = &briefRowsSource{}
	}
	return v.regionsSrc
}

// Changes is the broadcast point the binding subscribes to.
func (s *briefRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the row list and invokes done synchronously, so a bound host
// populates during layout. Total is the full row count. Each row carries the
// section flag, the display name and the row's unique chip labels.
func (s *briefRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		labels := make([]string, 0, len(it.items))
		for _, c := range it.items {
			labels = append(labels, c.label)
		}
		rows = append(rows, data.Row{
			Key:   data.Key(it.key),
			Label: it.name,
			Record: map[string]any{
				"section": it.section,
				"name":    it.name,
				"items":   labels,
			},
		})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the regions and reloads the binding: one row per region,
// then one row per section of that region, in brief order.
func (s *briefRowsSource) Reseed(regions []pagedesign.BriefRegion) {
	s.items = s.items[:0]
	s.byKey = make(map[string]*briefRow, len(regions))
	for ri := range regions {
		r := regions[ri]
		key := fmt.Sprintf("%s-%d", r.Name, ri)
		// si stays -1 for a region row: regionAt reads si<0 as the region
		// itself and si>=0 as one of its sections, so a chip edit on a region
		// row mutates the region, never its (possibly absent) sections.
		s.items = append(s.items, briefRow{key: key, ri: ri, si: -1, name: regionName(r), items: briefChips(r.Items)})
		for si := range r.Sections {
			sec := r.Sections[si]
			s.items = append(s.items, briefRow{
				key: key + "-s" + strconv.Itoa(si), ri: ri, si: si, section: true,
				name: regionName(sec), items: briefChips(sec.Items),
			})
		}
	}
	for i := range s.items {
		s.byKey[s.items[i].key] = &s.items[i]
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// lookupRow resolves the row a chip edit belongs to; nil when the key is
// stale.
func (s *briefRowsSource) lookupRow(key string) *briefRow {
	if s == nil || s.byKey == nil {
		return nil
	}
	return s.byKey[key]
}

// regionName is a row's display name: the region's name, or its role when
// the name is blank.
func regionName(r pagedesign.BriefRegion) string {
	if name := strings.TrimSpace(r.Name); name != "" {
		return name
	}
	return strings.TrimSpace(r.Role)
}

// briefChips lists a region's items as chip labels in chip order —
// headings, fields, actions, lists, then the image and chart counts — each
// tied to the item it names. Blank labels drop (a chip cannot show one),
// and a label repeated within the region carries " (2)", " (3)" and so on,
// because ChipInput values never repeat.
func briefChips(it pagedesign.BriefItems) []briefChip {
	var out []briefChip
	seen := map[string]int{}
	add := func(kind itemKind, idx int, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		seen[raw]++
		label := raw
		if seen[raw] > 1 {
			label = fmt.Sprintf("%s (%d)", raw, seen[raw])
		}
		out = append(out, briefChip{label: label, kind: kind, idx: idx})
	}
	for i, h := range it.Headings {
		add(itemHeading, i, h)
	}
	for i, f := range it.Fields {
		add(itemField, i, strings.TrimSpace(f.Caption)+" · "+strings.TrimSpace(f.Type))
	}
	for i, a := range it.Actions {
		add(itemAction, i, a)
	}
	for i, l := range it.Lists {
		add(itemList, i, listChipLabel(l))
	}
	if n := it.Media.Images; n > 0 {
		add(itemImages, 0, countOf(n, "image"))
	}
	if n := it.Media.Charts; n > 0 {
		add(itemCharts, 0, countOf(n, "chart"))
	}
	return out
}

// questionRowsSource is the synchronous in-memory source behind the stamped
// questions host: every render reseeds it wholesale with the questions that
// have options and publishes Reload, so the binding stamps one row per
// question during layout with no pump.
type questionRowsSource struct {
	items   []questionRow
	changes core.Publisher[data.Change[data.Row]]
}

// questionRow is one stamped questions-host row: a question's text, its
// option labels, and the option label its stored answer picks.
type questionRow struct {
	id      string
	text    string
	options []string
	answer  string
}

// QuestionsSource is the rows the questions host stamps from its declared
// template: one row per question that has options.
func (v *PageDesignView) QuestionsSource() data.PagedSource[data.Row] {
	if v.questionsSrc == nil {
		v.questionsSrc = &questionRowsSource{}
	}
	return v.questionsSrc
}

// Changes is the broadcast point the binding subscribes to.
func (s *questionRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the row list and invokes done synchronously, so a bound host
// populates during layout. Total is the full row count.
func (s *questionRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{
			Key:   data.Key(it.id),
			Label: it.text,
			Record: map[string]any{
				"text":    it.text,
				"options": it.options,
				"answer":  it.answer,
			},
		})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the questions and reloads the binding. A question with no
// options builds no row. The answer column maps the stored answer — an
// option value — to the option's label, because the radio selects by text.
func (s *questionRowsSource) Reseed(questions []pagedesign.Question, answers map[string]string) {
	s.items = s.items[:0]
	for _, q := range questions {
		if len(q.Options) == 0 {
			continue
		}
		row := questionRow{
			id:      q.ID,
			text:    strings.TrimSpace(q.Text),
			options: make([]string, 0, len(q.Options)),
		}
		for _, o := range q.Options {
			label := strings.TrimSpace(o.Label)
			if label == "" {
				label = strings.TrimSpace(o.Value)
			}
			row.options = append(row.options, label)
		}
		if ans := answers[q.ID]; ans != "" {
			for i, o := range q.Options {
				if o.Value == ans {
					row.answer = row.options[i]
					break
				}
			}
		}
		s.items = append(s.items, row)
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// pinRowsSource is the synchronous in-memory source behind the stamped pins
// host: every render reseeds it wholesale and publishes Reload, so the
// binding stamps one chip per pin during layout with no pump.
type pinRowsSource struct {
	items   []pagedesign.Pin
	byID    map[string]*pagedesign.Pin
	pending []string
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *pinRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the pin list and invokes done synchronously, so a bound host
// populates during layout. Total is the full row count.
func (s *pinRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: data.Key(it.ID), Label: it.Action + " " + it.ID})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the pins and reloads the binding. Keys are queued in page
// order so template instances take their pin's id at construction.
func (s *pinRowsSource) Reseed(pins []pagedesign.Pin) {
	s.items = append(s.items[:0], pins...)
	s.byID = make(map[string]*pagedesign.Pin, len(pins))
	s.pending = s.pending[:0]
	for i := range s.items {
		s.byID[s.items[i].ID] = &s.items[i]
		s.pending = append(s.pending, s.items[i].ID)
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// popName takes the next row key in page order for a template instance
// being stamped; the fallback only serves a binding anomaly.
func (s *pinRowsSource) popName(fallback string) string {
	if s == nil || len(s.pending) == 0 {
		return fallback
	}
	id := s.pending[0]
	s.pending = s.pending[1:]
	return id
}

// lookup resolves the pin a template instance was named for.
func (s *pinRowsSource) lookup(id string) pagedesign.Pin {
	if s == nil || s.byID == nil {
		return pagedesign.Pin{}
	}
	if p := s.byID[id]; p != nil {
		return *p
	}
	return pagedesign.Pin{}
}

// SetClient installs the mci.page.* backend: the live client in the host,
// a fake in tests.
func (v *PageDesignView) SetClient(c PageDesignClient) { v.client = c }

// SetTicket renders one stored round: the header, the alternatives strip,
// the picked live tree with its summary, the brief card, the pins, one
// single-select per question and the actions. A round of 0 or an empty
// alternative list clears. Must run on the UI goroutine.
func (v *PageDesignView) SetTicket(ticketID, state string, b pagedesign.Bundle) {
	v.mu.Lock()
	defer v.mu.Unlock()
	// An open note box saves on the ticket it was opened on before the
	// view takes the new bundle.
	v.closeNoteLocked(true)
	v.ticketID, v.state = ticketID, state
	if strings.TrimSpace(ticketID) == "" || len(b.Alts) == 0 {
		v.clearLocked()
		return
	}
	b.Brief = b.Brief.Clone()
	v.bundle, v.has = b, true
	if v.picked == "" || b.AltByID(v.picked) == nil {
		if pick := b.PickedAlt(); pick != nil {
			v.picked = pick.ID
		}
	}
	v.pins = nil
	if b.Feedback != nil {
		v.pins = append([]pagedesign.Pin(nil), b.Feedback.Pins...)
	}
	v.resetAnnotationsLocked(b.Annotations)
	v.answers = map[string]string{}
	if b.Feedback != nil {
		for _, a := range b.Feedback.Answers {
			v.answers[a.Q] = a.Choice
		}
	}
	v.pending = ""
	v.written = ""
	v.renderLocked()
}

// Bundle returns a copy of the bundle under view with the edited brief
// (kind pick plus region item chips) folded in.
func (v *PageDesignView) Bundle() pagedesign.Bundle {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := v.bundle
	out.Brief = v.editedBriefLocked()
	return out
}

// Picked returns the picked alternative id.
func (v *PageDesignView) Picked() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.picked
}

// PickAlternative makes id the picked alternative and re-renders the live
// tree. Unknown ids are ignored.
func (v *PageDesignView) PickAlternative(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || v.bundle.AltByID(id) == nil {
		return
	}
	// An open note box closes by the close rule before its alternative
	// goes; switching then shows that alternative's marks only.
	v.closeNoteLocked(true)
	v.picked = id
	v.renderPickedLocked()
	v.applyBusyLocked()
}

// openNotes returns the design's open stored notes across every
// alternative, ordered by the alternative order and then mark; Where is
// the widget id for a widget note and "Whole preview" for a preview note.
// UI thread only.
func (v *PageDesignView) openNotes() []NoteRow {
	if v == nil || !v.has {
		return nil
	}
	order := make([]string, 0, len(v.bundle.Alts))
	for _, a := range v.bundle.Alts {
		order = append(order, a.ID)
	}
	return openNoteRows(v.annotations, v.removing, order, func(r AnnotationRecord) string {
		if r.Scope.IsWidget() {
			return r.Scope.Target
		}
		return "Whole preview"
	})
}

// showNote selects alt, then opens mark's note box as a click on the mark
// does. It returns false, changing nothing, when no open note has that alt
// and mark. UI thread only.
func (v *PageDesignView) showNote(alt string, mark int) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.has || !v.noteEditableLocked() || !hasOpenNoteOn(v.annotations, v.removing, alt, mark) {
		return false
	}
	if v.bundle.AltByID(alt) == nil {
		return false
	}
	if v.picked == alt && v.note != nil && v.note.mark == mark {
		return true
	}
	// An open note box closes by the close rule before its alternative
	// goes; switching then shows that alternative's marks only.
	v.closeNoteLocked(true)
	v.picked = alt
	v.renderAltsLocked()
	v.renderPickedLocked()
	v.applyBusyLocked()
	return v.openNoteLocked(mark)
}

// pickAlt1, pickAlt2 and pickAlt3 are the three pick buttons' wires.
func (v *PageDesignView) pickAlt1() { v.pickAltSlot(0) }
func (v *PageDesignView) pickAlt2() { v.pickAltSlot(1) }
func (v *PageDesignView) pickAlt3() { v.pickAltSlot(2) }

// pickAltSlot picks the alternative the slot shows.
func (v *PageDesignView) pickAltSlot(i int) {
	v.mu.Lock()
	id := v.altSlots[i].altID
	v.mu.Unlock()
	v.PickAlternative(id)
}

// Pins returns a copy of the pin chips.
func (v *PageDesignView) Pins() []pagedesign.Pin {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]pagedesign.Pin(nil), v.pins...)
}

// SelectPin selects a widget of the picked live tree by its anatomy node
// id — the id the alternative's source carries into construction ids —
// and shows the Keep / Remove / Change actions for it.
func (v *PageDesignView) SelectPin(nodeID string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pending = strings.TrimSpace(nodeID)
	v.renderPinsLocked()
}

// HitTest resolves a point in the live host to the deepest laid-out widget
// id covering it: stroke bounds resolve to widget ids through the layout
// the thumbnail path already emits. Empty when nothing covers the point.
func (v *PageDesignView) HitTest(x, y int) string {
	var best core.Widget
	bestArea := -1
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil || w.Base() == nil || !w.Base().IsVisible() {
			return
		}
		b := w.Bounds()
		if x < b.X || y < b.Y || x >= b.X+b.W || y >= b.Y+b.H {
			return
		}
		area := b.W * b.H
		if best == nil || area < bestArea {
			best, bestArea = w, area
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	if v.overlay != nil {
		if content := v.overlay.Content(); content != nil {
			walk(content)
		}
	} else if v.liveHost != nil {
		for _, c := range v.liveHost.Children() {
			walk(c)
		}
	}
	if best == nil {
		return ""
	}
	return best.ID()
}

// AddPin pins the pending selection with action keep, remove or change.
// Change names the widget pick; keep and remove ignore it. Without a
// pending selection the click restates the need.
func (v *PageDesignView) AddPin(action, widget string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	id := strings.TrimSpace(v.pending)
	if id == "" {
		v.sayLocked("select a widget in the picked tree first")
		return
	}
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "keep", "remove", "change":
	default:
		v.sayLocked("unknown pin action " + action)
		return
	}
	if action == "change" && strings.TrimSpace(widget) == "" {
		widget = v.changeWidgetLocked()
	}
	for _, p := range v.pins {
		if p.ID == id {
			v.sayLocked("already pinned")
			return
		}
	}
	v.pins = append(v.pins, pagedesign.Pin{ID: id, Action: action, Widget: strings.TrimSpace(widget)})
	v.pending = ""
	v.renderPinsLocked()
}

// RemovePin drops the pin chip for id.
func (v *PageDesignView) RemovePin(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	kept := v.pins[:0]
	for _, p := range v.pins {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	v.pins = kept
	v.renderPinsLocked()
}

// SetAnswer chooses one option of question q. Unknown questions and
// options are ignored.
func (v *PageDesignView) SetAnswer(q, choice string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, qu := range v.bundle.Questions {
		if qu.ID != q {
			continue
		}
		for _, o := range qu.Options {
			if o.Value == choice {
				if v.answers == nil {
					v.answers = map[string]string{}
				}
				v.answers[q] = choice
				v.renderQuestionsLocked()
				return
			}
		}
	}
}

// Answers returns a copy of the question answers.
func (v *PageDesignView) Answers() map[string]string {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make(map[string]string, len(v.answers))
	for q, c := range v.answers {
		out[q] = c
	}
	return out
}

// RadioChangeEvent is the questions-host radio payload the generated item
// wire names bare, as the catalog declares it.
type RadioChangeEvent = inputs.RadioChangeEvent

// answerQuestion records a questions-host radio edit. The payload carries
// the index and the option text; the brief stores the option's value — the
// answer SetAnswer records for the same choice.
func (v *PageDesignView) answerQuestion(key string, ev RadioChangeEvent) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, q := range v.bundle.Questions {
		if q.ID != key {
			continue
		}
		if ev.Index < 0 || ev.Index >= len(q.Options) {
			return
		}
		if v.answers == nil {
			v.answers = map[string]string{}
		}
		v.answers[q.ID] = q.Options[ev.Index].Value
		return
	}
}

// ReviseText returns the composer text riding the next Revise.
func (v *PageDesignView) ReviseText() string {
	if v.reviseIn == nil {
		return ""
	}
	return strings.TrimSpace(v.reviseIn.Text())
}

// Feedback builds the {picked, pins, answers, revise} object the next
// round reads. Picked defaults to the first alternative.
func (v *PageDesignView) Feedback() pagedesign.Feedback {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.feedbackLocked()
}

func (v *PageDesignView) feedbackLocked() pagedesign.Feedback {
	picked := v.picked
	if picked == "" && len(v.bundle.Alts) > 0 {
		picked = v.bundle.Alts[0].ID
	}
	var answers []pagedesign.Answer
	for _, q := range v.bundle.Questions {
		if c, ok := v.answers[q.ID]; ok && strings.TrimSpace(c) != "" {
			answers = append(answers, pagedesign.Answer{Q: q.ID, Choice: c})
		}
	}
	return pagedesign.Feedback{
		Picked:  picked,
		Pins:    append([]pagedesign.Pin(nil), v.pins...),
		Answers: answers,
		Revise:  strings.TrimSpace(v.reviseIn.Text()),
	}
}

// Revise sends {picked, pins, answers, revise} with the composer text and
// runs the next round: mci.page.revise. While the round runs the view
// shows progress and the actions disappear. The fetch runs off the UI
// thread; a test fake answers synchronously and the test polls.
func (v *PageDesignView) Revise() (pagedesign.Feedback, error) {
	v.mu.Lock()
	if !v.has {
		v.mu.Unlock()
		return pagedesign.Feedback{}, fmt.Errorf("no design under view")
	}
	fb := v.feedbackLocked()
	client, ticket := v.client, v.ticketID
	v.busy = true
	v.applyBusyLocked()
	v.mu.Unlock()
	if client == nil {
		v.mu.Lock()
		v.busy = false
		v.applyBusyLocked()
		v.mu.Unlock()
		return fb, fmt.Errorf("not connected")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		next, err := client.Revise(ctx, ticket, fb)
		v.post(func() {
			v.mu.Lock()
			defer v.mu.Unlock()
			v.busy = false
			if err != nil {
				v.sayLocked("revise failed: " + err.Error())
				v.applyBusyLocked()
				return
			}
			next.Brief = next.Brief.Clone()
			v.bundle = next
			if v.picked == "" || next.AltByID(v.picked) == nil {
				if pick := next.PickedAlt(); pick != nil {
					v.picked = pick.ID
				}
			}
			v.renderLocked()
		})
	}()
	return fb, nil
}

// Regenerate sends the edited brief (kind pick plus region item chips)
// and runs a new round with no other constraints: mci.page.brief. The
// alternatives are already shown — the brief is not a gate.
func (v *PageDesignView) Regenerate() {
	v.mu.Lock()
	if !v.has {
		v.mu.Unlock()
		return
	}
	brief := v.editedBriefLocked()
	client, ticket := v.client, v.ticketID
	v.busy = true
	v.applyBusyLocked()
	v.mu.Unlock()
	if client == nil {
		v.mu.Lock()
		v.busy = false
		v.applyBusyLocked()
		v.sayLocked("not connected")
		v.mu.Unlock()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		next, err := client.UpdateBrief(ctx, ticket, brief)
		v.post(func() {
			v.mu.Lock()
			defer v.mu.Unlock()
			v.busy = false
			if err != nil {
				v.sayLocked("regenerate failed: " + err.Error())
				v.applyBusyLocked()
				return
			}
			next.Brief = next.Brief.Clone()
			v.bundle = next
			if pick := next.PickedAlt(); pick != nil {
				v.picked = pick.ID
			}
			v.renderLocked()
		})
	}()
}

// Approve runs the Approve edge with the picked alternative and reaches
// handoff in the same request: mci.page.approve. Afterwards Open in
// canvas opens the written source.
func (v *PageDesignView) Approve() error {
	v.mu.Lock()
	if !v.has {
		v.mu.Unlock()
		return fmt.Errorf("no design under view")
	}
	picked := v.picked
	if picked == "" && len(v.bundle.Alts) > 0 {
		picked = v.bundle.Alts[0].ID
	}
	client, ticket := v.client, v.ticketID
	v.busy = true
	v.applyBusyLocked()
	v.mu.Unlock()
	if client == nil {
		v.mu.Lock()
		v.busy = false
		v.applyBusyLocked()
		v.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		res, err := client.Approve(ctx, ticket, picked)
		v.post(func() {
			v.mu.Lock()
			defer v.mu.Unlock()
			v.busy = false
			if err != nil {
				v.sayLocked("approve failed: " + err.Error())
				v.applyBusyLocked()
				return
			}
			if strings.TrimSpace(res.Path) != "" {
				v.written = strings.TrimSpace(res.Path)
			} else {
				v.written = strings.TrimSpace(res.Build)
			}
			v.renderLocked()
		})
	}()
	return nil
}

// OpenInCanvas opens the handoff source in a canvas tab after Approve.
func (v *PageDesignView) OpenInCanvas() {
	v.mu.Lock()
	path := strings.TrimSpace(v.written)
	hook := v.OnOpenCanvas
	v.mu.Unlock()
	if path == "" {
		v.mu.Lock()
		v.sayLocked("approve first — nothing written yet")
		v.mu.Unlock()
		return
	}
	if hook == nil {
		v.mu.Lock()
		v.sayLocked("no canvas host")
		v.mu.Unlock()
		return
	}
	hook(path)
}

// WrittenPath reports the handoff path Approve recorded.
func (v *PageDesignView) WrittenPath() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.written
}

// SetBusy marks a round in flight for tests and hosts: progress shows and
// the actions that cannot apply disappear.
func (v *PageDesignView) SetBusy(busy bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.busy = busy
	v.applyBusyLocked()
}

func (v *PageDesignView) changeWidget() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.changeWidgetLocked()
}

func (v *PageDesignView) changeWidgetLocked() string {
	if v.changeTo == nil {
		return ""
	}
	opts := v.changeTo.Options()
	if len(opts) == 0 {
		return ""
	}
	if v.changeTo.Selected >= 0 && v.changeTo.Selected < len(opts) {
		return opts[v.changeTo.Selected]
	}
	return opts[0]
}

func (v *PageDesignView) clear() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.clearLocked()
}

func (v *PageDesignView) clearLocked() {
	v.clearAnnotatorLocked()
	v.bundle = pagedesign.Bundle{}
	v.pins, v.pending, v.written = nil, "", ""
	v.answers = map[string]string{}
	if v.header != nil {
		v.header.SetText("Page design")
	}
	if v.subhead != nil {
		v.subhead.SetText("")
	}
	// The alternatives are declared cards now: rendering the zeroed bundle
	// hides every card with no child-list mutation here. The stamped hosts
	// own their rows through their sources now: reseeding empty clears them
	// with no child-list mutation here. The live host is static (its overlay
	// and note are declared in Build and never removed).
	v.renderAltsLocked()
	if v.regionsSrc != nil {
		v.regionsSrc.Reseed(nil)
	}
	if v.pinsSrc != nil {
		v.pinsSrc.Reseed(nil)
	}
	if v.questionsSrc != nil {
		v.questionsSrc.Reseed(nil, nil)
	}
	v.pageHost = nil
	v.sayLocked("")
	for _, w := range []*inputs.Label{v.pinsTitle, v.questTitle} {
		if w != nil {
			w.Base().SetVisible(false)
		}
	}
	for _, w := range []*inputs.Label{v.summary, v.kindLine, v.holds, v.kindSeen, v.selLine} {
		if w != nil {
			w.SetText("")
			w.Base().SetVisible(false)
		}
	}
	v.applyBusyLocked()
	v.Repaint()
}

func (v *PageDesignView) renderLocked() {
	if !v.has {
		v.clearLocked()
		return
	}
	b := v.bundle
	if v.header != nil {
		title := strings.TrimSpace(v.ticketID)
		if title == "" {
			title = "Page design"
		}
		v.header.SetText(title)
	}
	if v.subhead != nil {
		v.subhead.SetText(fmt.Sprintf("round %d · %s · brief %.0fs · model %.1fs",
			b.Round, strings.TrimSpace(v.state), b.Timing.BriefS, b.Timing.ModelS))
		v.subhead.Base().SetVisible(true)
	}
	v.renderAltsLocked()
	v.renderPickedLocked()
	v.renderBriefLocked()
	v.renderPinsLocked()
	v.renderQuestionsLocked()
	if v.written != "" {
		v.sayLocked("")
	}
	v.applyBusyLocked()
	v.Repaint()
}

// renderAltsLocked shows the declared card of each alternative (at most
// three) and hides the rest; the strip is hidden when there are none.
func (v *PageDesignView) renderAltsLocked() {
	for i := range v.altSlots {
		s := &v.altSlots[i]
		if s.card == nil {
			continue
		}
		if i >= len(v.bundle.Alts) {
			s.altID = ""
			s.card.Base().SetVisible(false)
			continue
		}
		alt := v.bundle.Alts[i]
		s.altID = alt.ID
		s.info.SetText(altCaption(alt))
		s.pick.SetText("Pick " + alt.ID)
		s.pickRow.Base().SetVisible(alt.ID != v.picked)
		img := v.thumbLocked(alt)
		s.thumb.Source = img
		s.thumb.Base().SetVisible(img != nil)
		s.thumb.Repaint()
		s.card.Base().SetVisible(true)
	}
	if v.alts != nil {
		v.alts.Base().SetVisible(len(v.bundle.Alts) > 0)
	}
}

// altCaption names the base page, the base kind and the edit counts with
// coverage under each thumbnail.
func altCaption(alt pagedesign.Alternative) string {
	s := alt.Summary
	return fmt.Sprintf("%s · base %s (%s) · kept %d / deleted %d / inserted %d · coverage %.2f",
		alt.ID, strings.TrimSpace(alt.Base), strings.TrimSpace(alt.BaseKind),
		s.Kept, s.Deleted, s.Inserted, s.Coverage)
}

// renderThumbnail renders one alternative's thumbnail. A variable so the
// package's tests render each distinct source once: a render leaves its
// materialised page subscribed to theme changes, so every view a test
// builds would otherwise keep three whole pages alive.
var renderThumbnail = pagedesign.RenderThumbnail

func (v *PageDesignView) thumbLocked(alt pagedesign.Alternative) image.Image {
	key := pagedesign.ThumbKey(v.ticketID, v.bundle.Round, alt.ID, "light")
	if img, ok := v.thumbs.Get(key); ok {
		return img
	}
	img, _, err := renderThumbnail(alt.Source, pagedesign.ThumbW, pagedesign.ThumbH, false)
	if err != nil {
		return nil
	}
	v.thumbs.Set(key, img)
	return img
}

func (v *PageDesignView) renderPickedLocked() {
	if v.liveHost == nil || v.overlay == nil {
		return
	}
	v.mountOverlayLocked()
	if v.overlay == nil {
		return
	}
	alt := v.bundle.AltByID(v.picked)
	if alt == nil {
		v.liveNoticeLocked("")
		v.overlay.SetContent(nil)
		v.overlay.SetStrokes(nil)
		return
	}
	reg := catalog.New()
	doc, err := goread.ParseSource(v.picked+".glimmer.go", []byte(alt.Source), reg)
	if err != nil {
		v.liveNoticeLocked("picked alternative did not parse: " + err.Error())
		return
	}
	live := Materialize(reg, doc)
	if live == nil {
		v.liveNoticeLocked("picked alternative did not build")
		return
	}
	// Sample data first (charts draw series, tables show rows), then the
	// page is hosted at the overlay's width and its own natural height.
	core.PreviewTree(live)
	pagedesign.PinNaturalHeights(live, pageHostDefaultW)
	v.liveNoticeLocked("")
	v.pageHost = newPageHost("pd-page", live)
	// The picked live tree paints inside the draw overlay: variant
	// Overlay takes stroke input while the design is in review,
	// ReadOnly paints the same strokes in every later state.
	v.applyOverlayVariantLocked()
	v.overlay.SetContent(v.pageHost)
	v.restoreOverlayStrokesLocked()
	if v.summary != nil {
		s := alt.Summary
		v.summary.SetText(fmt.Sprintf("kept %d · deleted %d · replaced %d · inserted %d · placeholders %d · coverage %.2f · precision %.2f",
			s.Kept, s.Deleted, s.Replaced, s.Inserted, len(alt.Placeholders), s.Coverage, s.Precision))
		v.summary.Base().SetVisible(true)
	}
	if v.kindLine != nil {
		if line := alt.KindLabel.String(); line != "" {
			v.kindLine.SetText(line)
			v.kindLine.Base().SetVisible(true)
		} else {
			v.kindLine.SetText("")
			v.kindLine.Base().SetVisible(false)
		}
	}
	if v.holds != nil {
		if len(alt.Placeholders) == 0 {
			v.holds.SetText("")
			v.holds.Base().SetVisible(false)
		} else {
			marked := make([]string, 0, len(alt.Placeholders))
			for _, p := range alt.Placeholders {
				marked = append(marked, "[placeholder] "+strings.TrimSpace(p))
			}
			v.holds.SetText(strings.Join(marked, "\n"))
			v.holds.Base().SetVisible(true)
		}
	}
}

// liveNoticeLocked shows msg as the one-line notice that stands in for the
// live tree (and in the status list); "" removes the notice and restores
// the overlay.
func (v *PageDesignView) liveNoticeLocked(msg string) {
	if msg != "" {
		v.sayLocked(msg)
		v.pageHost = nil
		v.overlay.SetContent(nil)
		v.overlay.SetStrokes(nil)
	}
	v.overlay.Base().SetVisible(msg == "")
	if v.liveNote != nil {
		v.liveNote.SetText(msg)
		v.liveNote.Base().SetVisible(msg != "")
	}
}

func (v *PageDesignView) renderBriefLocked() {
	if v.kindPick == nil {
		return
	}
	kind := strings.TrimSpace(v.bundle.Brief.Kind)
	opts := v.kindPick.Options()
	sel := -1
	for i, o := range opts {
		if strings.EqualFold(o, kind) {
			sel = i
			break
		}
	}
	v.kindPick.Selected = sel
	if v.kindSeen != nil {
		cls := ""
		if alt := v.bundle.AltByID(v.picked); alt != nil {
			cls = strings.TrimSpace(alt.KindLabel.Classified)
		}
		if cls != "" && !strings.EqualFold(kind, cls) {
			v.kindSeen.SetText("classified " + cls)
			v.kindSeen.Base().SetVisible(true)
		} else {
			v.kindSeen.SetText("")
			v.kindSeen.Base().SetVisible(false)
		}
	}
	if v.regions == nil || v.regionsSrc == nil {
		return
	}
	// The regions host is stamped: the reseed publishes Reload and the
	// binding stamps one row per region and section through the declared
	// template, so this owns no composition.
	v.regionsSrc.Reseed(v.bundle.Brief.Regions)
}

// itemKind names the item lists of a region's items object.
type itemKind string

const (
	itemHeading itemKind = "heading"
	itemField   itemKind = "field"
	itemAction  itemKind = "action"
	itemList    itemKind = "list"
	itemImages  itemKind = "images"
	itemCharts  itemKind = "charts"
)

func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// listChipLabel reads "table · 5 columns · 10 rows": the kind, then the
// column count and the approximate row count when the brief states them.
func listChipLabel(l pagedesign.BriefList) string {
	parts := []string{strings.TrimSpace(l.Kind)}
	if n := len(l.Columns); n > 0 {
		parts = append(parts, countOf(n, "column"))
	}
	if l.Count > 0 {
		if l.Kind == "table" {
			parts = append(parts, countOf(l.Count, "row"))
		} else if l.Count == 1 {
			parts = append(parts, "1 entry")
		} else {
			parts = append(parts, fmt.Sprintf("%d entries", l.Count))
		}
	}
	return strings.Join(parts, " · ")
}

// editedBriefLocked is the brief under work: a deep copy of the received
// v3 record with the kind pick folded in. Nothing else is touched, so an
// unedited Regenerate sends a brief equal to the one received.
func (v *PageDesignView) editedBriefLocked() pagedesign.Brief {
	out := v.bundle.Brief.Clone()
	if v.kindPick != nil {
		opts := v.kindPick.Options()
		if v.kindPick.Selected >= 0 && v.kindPick.Selected < len(opts) {
			out.Kind = opts[v.kindPick.Selected]
		}
	}
	return out
}

// regionAt resolves a region (si < 0) or one of its sections.
func (v *PageDesignView) regionAt(ri, si int) *pagedesign.BriefRegion {
	rs := v.bundle.Brief.Regions
	if ri < 0 || ri >= len(rs) {
		return nil
	}
	if si < 0 {
		return &rs[ri]
	}
	if si >= len(rs[ri].Sections) {
		return nil
	}
	return &rs[ri].Sections[si]
}

// addBriefItem adds the "Add item" text to the first region.
func (v *PageDesignView) addBriefItem() {
	v.mu.Lock()
	defer v.mu.Unlock()
	text := ""
	if v.addItem != nil {
		text = strings.TrimSpace(v.addItem.Text())
	}
	if text == "" {
		return
	}
	if len(v.bundle.Brief.Regions) == 0 {
		v.bundle.Brief.Regions = []pagedesign.BriefRegion{{Name: "main", Role: "main"}}
	}
	addToRegion(v.regionAt(0, -1), text)
	if v.addItem != nil {
		v.addItem.SetText("")
	}
	v.renderBriefLocked()
}

func (v *PageDesignView) addItemAt(ri, si int, text string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if text == "" {
		return
	}
	if r := v.regionAt(ri, si); r != nil {
		addToRegion(r, text)
	}
	v.renderBriefLocked()
}

// addToRegion applies the add rule of the brief card: text of the form
// "<caption>: <type>" with a brief v3 field type adds a field; text whose
// first word is the first word of one of the region's existing actions
// ("View reports" beside "View all tickets") adds an action; anything else
// adds a heading, the simplest v3 item.
func addToRegion(r *pagedesign.BriefRegion, text string) {
	if r == nil {
		return
	}
	text = strings.TrimSpace(text)
	if i := strings.LastIndex(text, ":"); i > 0 {
		caption, typ := strings.TrimSpace(text[:i]), strings.ToLower(strings.TrimSpace(text[i+1:]))
		if caption != "" && briefFieldTypes[typ] {
			r.Items.Fields = append(append([]pagedesign.BriefField(nil), r.Items.Fields...),
				pagedesign.BriefField{Caption: caption, Type: typ})
			return
		}
	}
	first := strings.ToLower(strings.Fields(text)[0])
	for _, a := range r.Items.Actions {
		if f := strings.Fields(a); len(f) > 0 && strings.ToLower(f[0]) == first && len(strings.Fields(text)) > 0 {
			r.Items.Actions = append(append([]string(nil), r.Items.Actions...), text)
			return
		}
	}
	r.Items.Headings = append(append([]string(nil), r.Items.Headings...), text)
}

var briefFieldTypes = map[string]bool{"text": true, "number": true, "date": true, "time": true, "choice": true,
	"toggle": true, "color": true, "file": true, "search": true, "password": true}

// removeItemAt drops exactly the item (kind, idx) of a region or section.
func (v *PageDesignView) removeItemAt(ri, si int, kind itemKind, idx int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.regionAt(ri, si)
	if r == nil {
		return
	}
	it := &r.Items
	switch kind {
	case itemHeading:
		it.Headings = without(it.Headings, idx)
	case itemField:
		it.Fields = without(it.Fields, idx)
	case itemAction:
		it.Actions = without(it.Actions, idx)
	case itemList:
		it.Lists = without(it.Lists, idx)
	case itemImages:
		it.Media.Images = 0
	case itemCharts:
		it.Media.Charts = 0
	}
	v.renderBriefLocked()
}

// without returns a copy of s minus element idx.
func without[T any](s []T, idx int) []T {
	if idx < 0 || idx >= len(s) {
		return s
	}
	out := make([]T, 0, len(s)-1)
	out = append(out, s[:idx]...)
	return append(out, s[idx+1:]...)
}

// setRegionItems applies a regions-host chip edit. The ChipInput publishes
// its full value list, so the diff against the row's current labels names
// the item the edit added or removed, and the brief mutates by that item.
// Removals apply in reverse row order so one removal never shifts the index
// of another.
func (v *PageDesignView) setRegionItems(key string, values []string) {
	v.mu.Lock()
	row := v.regionsSrc.lookupRow(key)
	var removed []briefChip
	var added []string
	ri, si := -1, -1
	if row != nil {
		ri, si = row.ri, row.si
		for i := len(row.items) - 1; i >= 0; i-- {
			c := row.items[i]
			drop := true
			for _, value := range values {
				if value == c.label {
					drop = false
					break
				}
			}
			if drop {
				removed = append(removed, c)
			}
		}
		for _, label := range values {
			if !row.hasLabel(label) {
				added = append(added, label)
			}
		}
	}
	v.mu.Unlock()
	for _, c := range removed {
		v.removeItemAt(ri, si, c.kind, c.idx)
	}
	for _, label := range added {
		v.addItemAt(ri, si, label)
	}
}

func (v *PageDesignView) renderPinsLocked() {
	if v.selLine != nil {
		if strings.TrimSpace(v.pending) == "" {
			v.selLine.SetText("")
			v.selLine.Base().SetVisible(false)
		} else {
			v.selLine.SetText("selected: " + strings.TrimSpace(v.pending))
			v.selLine.Base().SetVisible(true)
		}
	}
	// The pins host is stamped: the reseed publishes Reload and the binding
	// stamps one chip per pin through pinRowTemplate, so this owns no
	// composition.
	if v.pinBox != nil && v.pinsSrc != nil {
		v.pinsSrc.Reseed(v.pins)
	}
	if v.pinsTitle != nil {
		v.pinsTitle.Base().SetVisible(len(v.pins) > 0)
	}
	if v.pinBox != nil {
		v.pinBox.Base().SetVisible(len(v.pins) > 0)
	}
	v.applyPinRowLocked()
}

func (v *PageDesignView) applyPinRowLocked() {
	has := strings.TrimSpace(v.pending) != ""
	for _, b := range []*inputs.Button{v.keepBtn, v.removeBtn, v.changeBtn} {
		if b != nil {
			b.Base().SetVisible(has)
		}
	}
	if v.changeTo != nil {
		v.changeTo.Base().SetVisible(has)
	}
}

func (v *PageDesignView) renderQuestionsLocked() {
	if v.questBox == nil {
		return
	}
	// The questions host is stamped: the reseed publishes Reload and the
	// binding stamps one row per question with options through the declared
	// template, so this owns no composition. Visibility follows the rows.
	if v.questionsSrc != nil {
		v.questionsSrc.Reseed(v.bundle.Questions, v.answers)
	}
	shown := false
	for _, q := range v.bundle.Questions {
		if len(q.Options) > 0 {
			shown = true
			break
		}
	}
	v.questBox.Base().SetVisible(shown)
	if v.questTitle != nil {
		v.questTitle.Base().SetVisible(shown)
	}
}

// applyBusyLocked shows progress while a round runs and hides the actions
// that cannot apply — absent, never greyed.
func (v *PageDesignView) applyBusyLocked() {
	if v.progress != nil {
		v.progress.Base().SetVisible(v.busy && v.has)
	}
	hide := v.busy
	v.regenBtn.Base().SetVisible(v.has && !hide)
	v.applyActions(v.has && !hide)
	if v.openBtn != nil {
		v.openBtn.Base().SetVisible(v.has && !hide && strings.TrimSpace(v.written) != "")
	}
	v.applyAnnotateEditableLocked()
}
