package wikipage

import (
	"slices"
	"strconv"
	"strings"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// publishedPick stands for the published pages in the draft picker, whose
// options need a value.
const publishedPick = "\x00published"

// DraftBar is the strip above the tabs: which draft is shown and how it is
// doing, what can be done with it, and one notice at a time about the page or
// the draft. Its shape is declared in draft_bar.glimmer.go.
//
// **invariant:** the bar holds no state of the wiki; show draws the Page's.
type DraftBar struct {
	*core.BaseWidget
	page     *Page
	pick     *inputs.ComboBox
	status   *inputs.Label
	pill     *editors.DiagnosticsPill // of the two the one that has room, see arrange
	ed       *editors.Editor          // what the pill follows
	labels   map[string]string        // its names for the front matter's fields
	menu     *inputs.Menu
	langs    *inputs.Menu
	shown    *notice
	buttons  [3]*inputs.Button
	narrow   bool // the page shows one part at a time, see arrange
	comments bool // the document in front can have some
	crowded  bool // no room for the languages, which are in the menu then
	pickW    int  // the picker's width on a wide page
}

// notice is one message in the bar, with rows that lead somewhere and up to
// three things to do about it.
type notice struct {
	severity inputs.NoticeSeverity
	text     string
	rows     []noticeRow
	actions  []noticeAction
	clash    bool // it stands until every clash is settled
}

type noticeRow struct {
	text string
	open func()
}

type noticeAction struct {
	label string
	run   func()
}

func newDraftBar(p *Page) *DraftBar {
	b := &DraftBar{BaseWidget: core.NewBaseWidget("wiki-draft-bar"), page: p}
	b.SetSelf(b)
	b.Build()
	b.pick, _ = core.FindByID(b, "wiki-draft-pick").(*inputs.ComboBox)
	b.status, _ = core.FindByID(b, "wiki-status").(*inputs.Label)
	b.pill, _ = core.FindByID(b, "wiki-problems").(*editors.DiagnosticsPill)
	for i, id := range []string{"wiki-notice-first", "wiki-notice-second", "wiki-notice-third"} {
		b.buttons[i], _ = core.FindByID(b, id).(*inputs.Button)
	}
	b.button("wiki-language").SetStartIcon("language") // the designed file only has icons in place of a text
	b.menu = inputs.NewMenu("wiki-more-menu", nil)
	b.langs = inputs.NewMenu("wiki-language-menu", nil)
	return b
}

// follow shows the problems of the page in front.
func (b *DraftBar) follow(ed *editors.Editor, schema *editors.MetaSchema) {
	if b.page.reads() {
		ed = nil // they are for who edits it
	}
	b.ed = ed
	b.pill.Bind(ed)
	if schema == nil {
		return
	}
	b.labels = map[string]string{}
	for _, f := range schema.Fields {
		b.labels[f.Key] = f.Label
	}
	b.pill.SetFieldLabels(b.labels)
}

// arrange fits the bar to a narrow page: a button for each part that has no room
// beside the document, a picker that takes what is left, and the status and the
// problems below.
func (b *DraftBar) arrange(narrow bool) {
	b.narrow = narrow
	b.pill.Bind(nil)
	id := "wiki-problems"
	if narrow {
		id = "wiki-problems-below"
	}
	b.pill, _ = core.FindByID(b, id).(*editors.DiagnosticsPill)
	b.pill.SetFieldLabels(b.labels)
	b.pill.Bind(b.ed)
	b.button("wiki-show-pages").SetVisible(narrow)
	h := &b.pick.Hints
	if narrow {
		b.pickW = h.Max.W
		h.Min.W, h.Max.W = 0, 0
		b.pick.SetStretch(1, 0)
	} else {
		h.Min.W, h.Max.W = b.pickW, b.pickW
		b.pick.SetStretch(0, 0)
	}
}

// showPages shows the pages of a narrow page, or the document again.
func (b *DraftBar) showPages() {
	part := docpage.PartFiles
	if b.page.docs.Shown() == part {
		part = docpage.PartDocument
	}
	b.page.docs.Show(part)
}

func (b *DraftBar) showComments() { b.page.docs.ToggleComments() }

func (b *DraftBar) button(id string) *inputs.Button {
	w, _ := core.FindByID(b, id).(*inputs.Button)
	return w
}

// sync shows the page's state: the picker, the status, the buttons and the
// notice that matters most.
func (p *Page) sync() {
	b := p.bar
	if b == nil {
		return
	}
	options := []inputs.ComboOption{{Value: publishedPick, Label: "Published pages"}}
	known := p.ref == ""
	for _, d := range p.drafts {
		options = append(options, inputs.ComboOption{Value: string(d.ID), Label: d.Name})
		known = known || d.ID == p.ref
	}
	value := publishedPick
	if p.ref != "" {
		value = string(p.ref)
		if !known {
			options = append(options, inputs.ComboOption{Value: value, Label: p.draftName(p.ref)})
		}
	}
	offer(b.pick, options, value)
	// A ComboBox takes a new value into its picture as it is laid out. One that is
	// set between a layout and the draw after it, as here, would never show: the bar
	// would go on naming the draft that was open before.
	b.pick.Layout(b.pick.Bounds())
	reads := p.reads()
	b.pick.SetVisible(!reads)
	text := p.statusText()
	b.status.SetText(text)
	b.status.SetVisible(!b.narrow || reads)
	if b.narrow {
		b.status.SetText("") // it keeps the buttons at the right
	}
	below := core.FindByID(b, "wiki-status-below").(*inputs.Label)
	below.SetText(text)
	core.FindByID(b, "wiki-below").Base().SetVisible(b.narrow && (text != "" || len(b.pill.Entries()) > 0))
	langs, lang := p.languages()
	pick := b.button("wiki-language")
	b.crowded = len(langs) > 1 && b.narrow && (reads || p.ref != "" && p.access.Publish)
	pick.SetVisible(len(langs) > 1 && !b.crowded)
	pick.SetTooltip("Language: " + p.languageName(lang))
	if pick.SetText(p.languageName(lang)); b.narrow {
		pick.SetText("")
	}
	p.askLanguages()
	b.button("wiki-show-comments").SetVisible(b.comments && (b.narrow || !p.docs.Editable())) // else the toolbar has it
	core.FindByID(b, "wiki-read-actions").Base().SetVisible(reads)
	buttons := p.active != "" && !b.narrow // else they are in the menu
	b.button("wiki-read-pdf").SetVisible(buttons && !wikifs.IsDataFile(p.active))
	b.button("wiki-read-history").SetVisible(buttons)
	b.button("wiki-read-edit").SetVisible(p.access.Edit)
	b.button("wiki-edit").SetVisible(p.ref == "" && p.access.Edit && !reads)
	b.button("wiki-publish").SetVisible(p.ref != "" && p.access.Publish && !p.draftGone())
	b.button("wiki-ask").SetVisible(p.offersChat() && !b.narrow && !reads) // then it is in the menu
	b.show(p.notice())
	b.Repaint()
}

// offer shows options in pick, and the one that value names as chosen, or none when it
// names none of them. What is chosen is let go first: a ComboBox that loses it with the old
// options says that it changed, as it does when a person picks. A list that is open and
// says all this already is left alone, as new options close it.
func offer(pick *inputs.ComboBox, options []inputs.ComboOption, value string) {
	labels, values := make([]string, len(options)), make([]string, len(options))
	for i, o := range options {
		labels[i], values[i] = o.Label, o.Value
	}
	if pick.Expanded() && pick.Value() == value && slices.Equal(pick.Options(), labels) && slices.Equal(pick.OptionValues(), values) {
		return
	}
	pick.SetValue("")
	pick.SetOptionPairs(options)
	pick.SetValue(value)
}

// notice is the message that matters most now.
func (p *Page) notice() *notice {
	if n := p.lostRepo(); n != nil {
		return n
	}
	if p.draftGone() { // no other is worth doing something about then
		return p.goneNotice()
	}
	if p.missing != nil {
		return p.missing
	}
	if n := p.problems[p.active]; n != nil {
		return n
	}
	if n := p.pictureNotice(); n != nil {
		return n
	}
	if p.general != nil {
		return p.general
	}
	if n := p.unreadNotice(); n != nil {
		return n
	}
	if p.accessErr != nil {
		return &notice{severity: inputs.NoticeWarning, text: "You can only read for now: what you may do here could not be found out (" + plain(p.accessErr) + ").",
			actions: []noticeAction{{"Try again", p.loadAccess}}}
	}
	if n := p.jobNotice(); n != nil {
		return n
	}
	return p.languageNotice()
}

func (b *DraftBar) show(n *notice) {
	b.shown = n
	box := core.FindByID(b, "wiki-notice")
	box.Base().SetVisible(n != nil)
	if n == nil {
		return
	}
	text := core.FindByID(b, "wiki-notice-text").(*inputs.Notice)
	text.SetSeverity(n.severity)
	text.SetBody(n.text)
	list := core.FindByID(b, "wiki-notice-list").(*inputs.Tree)
	list.SetVisible(len(n.rows) > 0)
	rows := make([]string, len(n.rows))
	for i, r := range n.rows {
		rows[i] = r.text
	}
	setRows(list, rows)
	for i, btn := range b.buttons {
		btn.SetVisible(i < len(n.actions))
		if i < len(n.actions) {
			btn.SetText(n.actions[i].label)
		}
	}
	core.FindByID(b, "wiki-notice-actions").Base().SetVisible(len(n.actions) > 0)
}

// setRows fills a flat list through the Tree's source seam, one row per
// label. Cols is left nil so the Tree keeps its declared columns.
func setRows(t *inputs.Tree, labels []string) {
	items := make([]int, len(labels))
	for i := range items {
		items[i] = i
	}
	t.SetSource(&inputs.SliceSource[int]{
		Items: items,
		Key:   func(i int) inputs.RowKey { return inputs.RowKey(strconv.Itoa(i)) },
		Row: func(i int) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(strconv.Itoa(i)), Label: labels[i]}
		},
	})
}

// indexOfKey turns a row key made by setRows back into its index.
func indexOfKey(key inputs.RowKey) int {
	if key == "" {
		return -1
	}
	i, err := strconv.Atoi(string(key))
	if err != nil || i < 0 {
		return -1
	}
	return i
}

func (b *DraftBar) noticeRow(ev inputs.RowActivated) {
	if i := indexOfKey(ev.Key); b.shown != nil && i >= 0 && i < len(b.shown.rows) && b.shown.rows[i].open != nil {
		b.shown.rows[i].open()
	}
}

func (b *DraftBar) noticeAction(i int) {
	if b.shown != nil && i < len(b.shown.actions) {
		b.shown.actions[i].run()
	}
}

func (b *DraftBar) picked(ev inputs.ComboChangeEvent) {
	ref := files.Ref(b.pick.Value())
	if ref == publishedPick {
		ref = ""
	}
	b.page.OpenDraft(ref)
}

func (b *DraftBar) edit()    { b.page.openEdit() }
func (b *DraftBar) publish() { b.page.publish() }
func (b *DraftBar) ask()     { b.page.toggleChat() }

// language opens the choice of languages, below the button it is asked for with.
func (b *DraftBar) language() {
	at := "wiki-language"
	if b.crowded {
		at = "wiki-more"
	}
	b.langs.SetItems(b.page.languageItems())
	b.langs.ShowAnchored(b.button(at))
}

func (b *DraftBar) more() {
	b.menu.SetItems(b.page.menuItems())
	b.menu.ShowAnchored(b.button("wiki-more"))
}

// menuItems are the actions that apply now.
func (p *Page) menuItems() []menus.MenuItem {
	sep := menus.MenuItem{}
	items := []menus.MenuItem{{Label: "Find a page…", IconName: theme.IconSearch, OnClick: func() { p.openFind("") }},
		{Label: "Search the pages…", IconName: theme.IconSearch, OnClick: func() { p.OpenSearch("") }}}
	if p.offersChat() && (p.bar.narrow || p.reads()) {
		items = append(items, menus.MenuItem{Label: "Ask the wiki", OnClick: p.toggleChat})
	}
	if p.bar.crowded {
		_, now := p.languages()
		items = append(items, menus.MenuItem{Label: "Language: " + p.languageName(now) + "…", IconName: "language", OnClick: p.bar.language})
	}
	if p.canEdit() {
		items = append(items, menus.MenuItem{Label: "New page…", IconName: theme.IconAdd, OnClick: func() { p.openNew(p.folderInFront(), "", false) }},
			menus.MenuItem{Label: "New presentation…", IconName: "slideshow", OnClick: func() { p.openNewDeck(p.folderInFront(), "") }},
			menus.MenuItem{Label: "Save all", Disabled: !p.unsavedText(), OnClick: p.SaveAll})
	}
	items = append(items, sep)
	if wikifs.IsGuidePath(p.active) {
		g := wikifs.Guide{File: p.active, Title: p.guideTitle(p.active)}
		items = append(items, menus.MenuItem{Label: "Save “" + g.Title + "” as PDF…", OnClick: func() { p.saveGuidePDF(g) }})
	} else if p.active != "" && (p.bar.narrow || !p.reads()) { // else they have buttons
		items = append(items, menus.MenuItem{Label: "Page history…", OnClick: p.openHistory})
		if !wikifs.IsDataFile(p.active) {
			items = append(items, menus.MenuItem{Label: "Save as PDF…", OnClick: p.savePDF})
		}
		for _, g := range p.wiki.GuidesOf(p.active, p.ref) {
			items = append(items, menus.MenuItem{Label: "Save “" + g.Title + "” as PDF…", OnClick: func() { p.saveGuidePDF(g) }})
		}
	}
	if p.access.Edit && !p.reads() {
		items = append(items, menus.MenuItem{Label: "Guides…", IconName: "menu_book", OnClick: p.openGuides})
	}
	items = append(items, menus.MenuItem{Label: "Drafts…", OnClick: p.OpenDrafts})
	if p.access.Edit {
		items = append(items, menus.MenuItem{Label: "Problems in the wiki…", OnClick: p.OpenProblems})
	}
	if p.access.Edit && p.HasLanguages() {
		items = append(items, menus.MenuItem{Label: "Languages…", OnClick: p.OpenLanguages})
	}
	if p.ref != "" && !p.draftGone() {
		items = append(items, menus.MenuItem{Label: "Signatures…", OnClick: p.openSignatures})
		if p.docs.EditorAt(p.active) != nil && strings.HasSuffix(p.active, ".md") {
			items = append(items, menus.MenuItem{Label: "Changes on this page…", OnClick: p.openChanges})
		}
	}
	if p.access.Edit {
		items = append(items, sep, menus.MenuItem{Label: "New draft…", OnClick: p.openEdit})
		if p.ref != "" && !p.draftGone() { // the list of drafts may not have it yet
			items = append(items, menus.MenuItem{Label: "Changes in this draft…", OnClick: func() { p.openDraftChanges(p.ref) }},
				menus.MenuItem{Label: "Bring in published changes", OnClick: func() { p.syncDraft(p.ref) }})
			if d := p.draftRow(p.ref); d != nil && d.Schedule != nil {
				items = append(items, menus.MenuItem{Label: "Cancel the schedule", OnClick: func() { p.cancelSchedule(p.ref) }})
			}
			items = append(items, p.draftItems()...)
			items = append(items, menus.MenuItem{Label: "Discard this draft…", OnClick: func() { p.discard(p.ref) }})
		}
	}
	return items
}

// statusText is how the draft shown is doing, in a few words.
func (p *Page) statusText() string {
	var parts []string
	if owner := p.owner(); owner != "" {
		parts = append(parts, "Page owner: "+owner)
	}
	if text := p.live.text(); text != "" {
		parts = append(parts, text)
	}
	if text := p.reviewsWaiting(); text != "" {
		parts = append(parts, text)
	}
	if text := p.olderText(); text != "" {
		parts = append(parts, text)
	}
	switch {
	case !p.accessIn && p.started:
		parts = append(parts, "Loading…")
	case p.reads(): // the buttons say it
	case p.ref == "" && p.access.Edit:
		parts = append(parts, "Edit opens a draft")
	case p.ref == "":
		parts = append(parts, "Read only")
		if p.accessErr == nil && len(p.drafts) > 0 {
			parts = append(parts, "Open a draft to comment")
		}
	default:
		if !p.access.Edit {
			parts = append(parts, "You can comment")
		}
		if d := p.draftRow(p.ref); d != nil {
			parts = append(parts, p.errorsText(*d))
			parts = append(parts, p.draftStatus(*d)[1:]...)
		} else if !p.draftsIn {
			parts = append(parts, "Loading…")
		}
	}
	return strings.Join(parts, " · ")
}

// errorsText is one statement about errors, of the draft as it is saved and of
// the page in front as it stands, which the badge beside it counts.
func (p *Page) errorsText(d wikifs.Draft) string {
	saved := p.draftStatus(d)[0]
	n := p.bar.pill.Errors()
	p.errorsShown = n
	ed := p.docs.EditorAt(p.active)
	switch {
	case n == 0 || ed == nil:
		return saved
	case !ed.IsDirty() && d.Errors != nil && *d.Errors > 0:
		return saved
	case !ed.IsDirty() && d.Errors != nil:
		// The published page has them too, so they do not stop a publish.
		return count(n, "older error") + " on this page"
	case !ed.IsDirty():
		return count(n, "error") + " on this page"
	case d.Errors != nil && *d.Errors > 0:
		return count(n, "error") + " in your unsaved text, " + itoa(*d.Errors) + " in the saved draft"
	}
	return count(n, "error") + " in your unsaved text"
}

// draftStatus says what stands between a draft and its publication, errors first.
func (p *Page) draftStatus(d wikifs.Draft) []string {
	var out []string
	switch {
	case d.Errors == nil:
		out = append(out, "Not checked")
	case *d.Errors == 0:
		out = append(out, "No errors")
	default:
		out = append(out, count(*d.Errors, "error"))
	}
	if s := d.Signatures; s != nil && s.Needed {
		switch n := s.People + s.AnyOf; {
		case !s.Waiting:
			out = append(out, "Signed")
		case n > 0:
			out = append(out, count(n, "signature")+" missing")
		default:
			out = append(out, "Signatures missing")
		}
	}
	if r := d.Review; r != nil {
		if r.Suggestions > 0 {
			out = append(out, p.suggestionsText(d.ID, r.Suggestions))
		}
		if r.Unreadable > 0 {
			out = append(out, count(r.Unreadable, "unreadable review"))
		}
	}
	if text := scheduleText(d.Schedule); text != "" {
		out = append(out, text)
	}
	return out
}

// suggestionsText says how many suggestions of a draft are to be settled. The
// server counts the two halves of a replacement, which a page shows as one, so the
// number is known when there is only one or when every page that has any is open.
// Otherwise the text has none.
func (p *Page) suggestionsText(ref files.Ref, items int) string {
	if items > 1 {
		stored, shown, ok := p.docs.StoredSuggestions()
		if ref != p.ref || !ok || stored != items {
			return "Suggestions to settle"
		}
		items = shown
	}
	return count(items, "suggestion") + " to settle"
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return itoa(n) + " " + what + "s"
}

func itoa(n int) string { return strconv.Itoa(n) }
