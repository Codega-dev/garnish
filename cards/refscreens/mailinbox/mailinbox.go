package mailinbox

import (
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Mailinbox is the reference webmail page: its child tree is declared in
// mailinbox.glimmer.go, its rows come from MessagesSource, NavSource and
// LabelsSource.
//
// **invariant:** NewMailinbox always returns a fully built page: the page owns
// its own copy of the sample mail before Build (which binds data) runs, so a
// source never serves another page's changes and the first frame is never empty.
type Mailinbox struct {
	*core.BaseWidget

	messages []message
	view     string // "inbox", "starred", "sent", "archive", "trash" or "label:<name>"
	query    string // the search box text
	current  string // id of the message open in the reading pane
	nextID   int
}

// NewMailinbox builds the page. Nullary, so the designer canvas can construct it.
func NewMailinbox() *Mailinbox {
	m := &Mailinbox{
		BaseWidget: core.NewBaseWidget("mailinbox"),
		messages:   append([]message(nil), sampleMessages...),
		view:       "inbox",
		current:    "m01",
		nextID:     100,
	}
	m.Build()
	return m
}

// message is one sample mail row.
type message struct {
	ID, From, Addr, Subject, Snippet, When, Body string
	Label, Attach                                string
	Folder                                       string
	Unread, Starred, Important                   bool
}

// sampleMessages are the in-memory rows every page starts from (each page owns
// a copy, so actions on one never leak into another); a real binding swaps
// MessagesSource for a mailbox query in the Configure data wizard. A row with
// no Folder is in the inbox.
var sampleMessages = []message{
	{ID: "m01", From: "Priya Nair", Addr: "priya.nair@northwind.example", Subject: "Q4 budget review: action needed before Friday", Snippet: "Hi team, attached is the revised Q4 budget. Please review the marketing and tooling lines and reply with comments", When: "9:42 AM", Unread: true, Important: true, Label: "Finance", Attach: "Q4-budget-v3.xlsx",
		Body: "Hi team,\n\nAttached is the revised Q4 budget. The marketing and tooling lines changed the most since the last draft, so please look at those first.\n\nI need comments back by Friday noon so finance can lock the numbers before the board pack goes out. If a line item looks wrong, reply on this thread rather than editing the sheet.\n\nThanks,\nPriya"},
	{ID: "m02", From: "Marcus Webb", Addr: "marcus@harborlane.example", Subject: "Re: Offsite venue shortlist", Snippet: "The lakeside option still has two dates open in March, I would lean towards the second one because parking is easier", When: "9:15 AM", Unread: true, Starred: true, Label: "Team",
		Body: "The lakeside option still has two dates open in March. I would lean towards the second one because parking is easier and the room has natural light.\n\nCan someone confirm headcount by Wednesday? I will hold the booking until then.\n\nMarcus"},
	{ID: "m03", From: "Cloud Billing", Addr: "billing@cloudhost.example", Subject: "Your November invoice is ready", Snippet: "Your invoice for November is now available. Total due $1,284.50 on December 5", When: "8:58 AM", Unread: true, Attach: "invoice-2026-11.pdf",
		Body: "Your invoice for November is now available.\n\nTotal due: $1,284.50\nDue date: December 5\n\nYou can download the PDF attached to this message or pay from the billing console."},
	{ID: "m04", From: "Dana Whitfield", Addr: "dana.whitfield@acmecorp.example", Subject: "Contract redlines", Snippet: "Legal sent back the redlines this morning. Most are cosmetic, but section 7 changes the termination clause", When: "8:20 AM", Unread: true, Important: true, Label: "Legal", Attach: "MSA-redlines.docx",
		Body: "Legal sent back the redlines this morning. Most are cosmetic, but section 7 changes the termination clause from 30 to 90 days.\n\nI suggest we accept everything except 7.2 and ask for a call.\n\nDana"},
	{ID: "m05", From: "Sam Okafor", Addr: "sam.okafor@harborlane.example", Subject: "Lunch today?", Snippet: "A few of us are heading to the noodle place on 5th at 12:30. Come along if you are free", When: "8:05 AM", Unread: true,
		Body: "A few of us are heading to the noodle place on 5th at 12:30. Come along if you are free.\n\nSam"},
	{ID: "m06", From: "Design Weekly", Addr: "hello@designweekly.example", Subject: "Issue 214: The quiet return of skeuomorphism", Snippet: "This week: why dense interfaces are winning again, a teardown of three inbox redesigns, and the tools we are trying", When: "7:30 AM", Label: "Newsletters",
		Body: "This week: why dense interfaces are winning again, a teardown of three inbox redesigns, and the tools we are trying.\n\nRead the full issue on the web."},
	{ID: "m07", From: "Lena Fischer", Addr: "lena.fischer@orbitlabs.example", Subject: "Design review notes", Snippet: "Thanks for walking us through the new navigation. Notes below: keep the compose button, drop the second toolbar", When: "Nov 23", Starred: true, Label: "Design",
		Body: "Thanks for walking us through the new navigation. Notes below:\n\n1. Keep the compose button where it is.\n2. Drop the second toolbar, it competes with the tabs.\n3. The unread count needs more weight.\n\nLena"},
	{ID: "m08", From: "GitHub", Addr: "notifications@code.example", Subject: "[glimmer] Pull request #482 merged", Snippet: "The pull request 'Tree: saved-filter bookkeeping moves into a session' was merged into main", When: "Nov 23", Label: "Dev",
		Body: "The pull request 'Tree: saved-filter bookkeeping moves into a session' was merged into main.\n\nView it on the web to see the full diff."},
	{ID: "m09", From: "Aiko Tanaka", Addr: "aiko@orbitlabs.example", Subject: "Photos from the summit", Snippet: "Here are the pictures from Thursday. The group shot on the last day came out great", When: "Nov 23", Attach: "summit-photos.zip", Label: "Personal",
		Body: "Here are the pictures from Thursday. The group shot on the last day came out great, and I added the panel photos in a subfolder.\n\nAiko"},
	{ID: "m10", From: "Airline Desk", Addr: "no-reply@skyway.example", Subject: "Check in now: flight SK 482 to Lisbon", Snippet: "Online check-in is open for your flight on December 3. Choose your seat and add baggage before you travel", When: "Nov 22", Important: true, Label: "Travel",
		Body: "Online check-in is open for your flight on December 3.\n\nChoose your seat and add baggage before you travel."},
	{ID: "m11", From: "Omar Haddad", Addr: "omar.haddad@northwind.example", Subject: "Re: Hiring plan for Q1", Snippet: "I can take the two backend interviews on Tuesday. For the designer role we should wait for the portfolio review", When: "Nov 22", Unread: true, Label: "Team",
		Body: "I can take the two backend interviews on Tuesday. For the designer role we should wait for the portfolio review.\n\nOmar"},
	{ID: "m12", From: "Revenue Bot", Addr: "reports@analytics.example", Subject: "Weekly revenue summary", Snippet: "Gross volume was up 4.2 percent week over week. Refunds were flat and the new plan converted at 3.1 percent", When: "Nov 22", Attach: "weekly-summary.pdf", Label: "Finance",
		Body: "Gross volume was up 4.2 percent week over week. Refunds were flat and the new plan converted at 3.1 percent.\n\nThe full table is attached."},
	{ID: "m13", From: "Nadia Petrov", Addr: "nadia.petrov@orbitlabs.example", Subject: "Can you review my pull request?", Snippet: "It is a small change to the tree selection code, but it touches the keyboard handling so I would like a second pair of eyes", When: "Nov 21", Starred: true, Label: "Dev",
		Body: "It is a small change to the tree selection code, but it touches the keyboard handling so I would like a second pair of eyes.\n\nNadia"},
	{ID: "m14", From: "Bookshop Club", Addr: "club@pagesandco.example", Subject: "Your December pick is on its way", Snippet: "Your next book ships tomorrow. Meanwhile, here are three questions to think about while you read", When: "Nov 21",
		Body: "Your next book ships tomorrow. Meanwhile, here are three questions to think about while you read."},
	{ID: "m15", From: "Tom Reilly", Addr: "tom.reilly@harborlane.example", Subject: "Standup moved to 10:15", Snippet: "Just a heads up that tomorrow's standup moves to 10:15 because of the all hands", When: "Nov 21", Unread: true,
		Body: "Just a heads up that tomorrow's standup moves to 10:15 because of the all hands.\n\nTom"},
	{ID: "m16", From: "Insurance Portal", Addr: "service@safeguard.example", Subject: "Document ready: policy renewal", Snippet: "Your renewal documents are ready to sign. Please review the changes to your coverage before December 1", When: "Nov 20", Attach: "policy-renewal.pdf", Label: "Finance",
		Body: "Your renewal documents are ready to sign. Please review the changes to your coverage before December 1."},
	{ID: "m17", From: "Chloe Martin", Addr: "chloe.martin@orbitlabs.example", Subject: "Welcome aboard", Snippet: "We are thrilled to have you join the design systems group. Here is your first-week checklist and a few people to meet", When: "Nov 20", Label: "Team",
		Body: "We are thrilled to have you join the design systems group. Here is your first-week checklist and a few people to meet."},
	{ID: "m18", From: "Domain Registrar", Addr: "support@names.example", Subject: "Renewal notice for harborlane.example", Snippet: "Your domain renews automatically on January 9. No action is needed unless you want to change your plan", When: "Nov 20",
		Body: "Your domain renews automatically on January 9. No action is needed unless you want to change your plan."},
	{ID: "m19", From: "Ravi Menon", Addr: "ravi.menon@northwind.example", Subject: "Re: Pricing page copy", Snippet: "I rewrote the three tier descriptions. The middle one now leads with the benefit instead of the feature list", When: "Nov 19", Starred: true, Label: "Design",
		Body: "I rewrote the three tier descriptions. The middle one now leads with the benefit instead of the feature list.\n\nRavi"},
	{ID: "m20", From: "Calendar", Addr: "calendar@workspace.example", Subject: "Invitation: Roadmap sync, Thu Nov 26, 2:00 PM", Snippet: "Priya Nair has invited you to a recurring meeting. Join with the video link or dial in from your phone", When: "Nov 19",
		Body: "Priya Nair has invited you to a recurring meeting. Join with the video link or dial in from your phone."},
	{ID: "m21", From: "Elena Rossi", Addr: "elena.rossi@orbitlabs.example", Subject: "Quarterly planning deck", Snippet: "I put the draft deck in the shared folder. Slides 4 to 9 still need numbers from finance", When: "Nov 19", Attach: "planning-deck.pptx", Important: true, Label: "Team",
		Body: "I put the draft deck in the shared folder. Slides 4 to 9 still need numbers from finance.\n\nElena"},
	{ID: "m22", From: "Hardware Store", Addr: "orders@toolshed.example", Subject: "Your order has shipped", Snippet: "Good news, your order of 12 items is on the way. Track the parcel with the link below", When: "Nov 18",
		Body: "Good news, your order of 12 items is on the way. Track the parcel with the link below."},
	{ID: "m23", From: "Jonas Berg", Addr: "jonas.berg@harborlane.example", Subject: "Fwd: Customer interview transcript", Snippet: "Forwarding the transcript from yesterday. The part about onboarding starts around minute twenty", When: "Nov 18", Attach: "interview-04.txt", Label: "Research",
		Body: "Forwarding the transcript from yesterday. The part about onboarding starts around minute twenty."},
	{ID: "m24", From: "Fitness App", Addr: "team@stride.example", Subject: "You ran 42 km in November", Snippet: "Great month! You are 8 km ahead of last month. Keep it up and unlock the next badge", When: "Nov 18", Label: "Personal",
		Body: "Great month! You are 8 km ahead of last month. Keep it up and unlock the next badge."},
	{ID: "m25", From: "Grace Liu", Addr: "grace.liu@northwind.example", Subject: "Re: Accessibility audit findings", Snippet: "Contrast on the secondary buttons fails in dark mode, and the focus ring is missing on the menu items", When: "Nov 17", Unread: true, Important: true, Label: "Design",
		Body: "Contrast on the secondary buttons fails in dark mode, and the focus ring is missing on the menu items.\n\nGrace"},
	{ID: "m26", From: "Ben Carter", Addr: "ben.carter@harborlane.example", Subject: "Weekend hike?", Snippet: "The forecast looks good for Saturday. We could do the ridge trail and be back by two", When: "Nov 17", Label: "Personal",
		Body: "The forecast looks good for Saturday. We could do the ridge trail and be back by two.\n\nBen"},
	{ID: "m27", From: "Security Team", Addr: "security@northwind.example", Subject: "Action required: rotate your API keys", Snippet: "Keys older than 90 days will be disabled on December 1. Rotate them from the console before then", When: "Nov 16", Important: true, Label: "Dev",
		Body: "Keys older than 90 days will be disabled on December 1. Rotate them from the console before then."},
	{ID: "m28", From: "Mina Cho", Addr: "mina.cho@orbitlabs.example", Subject: "Thank you!", Snippet: "Just wanted to say thanks for the help with the demo. It went better than I expected", When: "Nov 16",
		Body: "Just wanted to say thanks for the help with the demo. It went better than I expected."},
	{ID: "m29", From: "Print Shop", Addr: "hello@inkandpaper.example", Subject: "Proof ready for approval", Snippet: "The proof for the conference posters is ready. Approve it by Monday so we can print on schedule", When: "Nov 15", Attach: "poster-proof.pdf",
		Body: "The proof for the conference posters is ready. Approve it by Monday so we can print on schedule."},
	{ID: "m30", From: "Leo Santos", Addr: "leo.santos@harborlane.example", Subject: "Re: Test plan for the importer", Snippet: "I added edge cases for empty files and files with duplicate headers. Let me know if you want more", When: "Nov 15", Label: "Dev",
		Body: "I added edge cases for empty files and files with duplicate headers. Let me know if you want more.\n\nLeo"},
	{ID: "m31", From: "Travel Desk", Addr: "desk@northwind.example", Subject: "Expense report approved", Snippet: "Your expense report for the Berlin trip was approved and will be paid with the next payroll run", When: "Nov 14", Label: "Finance",
		Body: "Your expense report for the Berlin trip was approved and will be paid with the next payroll run."},
	{ID: "m32", From: "Community Forum", Addr: "digest@forum.example", Subject: "Top threads this week", Snippet: "Seven new replies on your question about keyboard navigation, plus the most-liked answers in your topics", When: "Nov 14", Label: "Newsletters",
		Body: "Seven new replies on your question about keyboard navigation, plus the most-liked answers in your topics."},
	{ID: "m33", From: "Fatima Zahra", Addr: "fatima.zahra@orbitlabs.example", Subject: "Slides for Thursday", Snippet: "Could you send me the final version by Wednesday evening? I will upload it to the conference portal", When: "Nov 13", Starred: true,
		Body: "Could you send me the final version by Wednesday evening? I will upload it to the conference portal."},
	{ID: "m34", From: "Pharmacy", Addr: "refill@carepoint.example", Subject: "Your prescription is ready", Snippet: "Your refill is ready for pickup at the Main Street location until the end of the week", When: "Nov 13",
		Body: "Your refill is ready for pickup at the Main Street location until the end of the week."},
	{ID: "m35", From: "Victor Hale", Addr: "victor.hale@northwind.example", Subject: "Intro: Dana, meet Priya", Snippet: "Wanted to connect you two. You both care about dense data tables and I think you will get along", When: "Nov 12", Label: "Team",
		Body: "Wanted to connect you two. You both care about dense data tables and I think you will get along."},
	{ID: "m36", From: "Streaming Service", Addr: "info@reelhouse.example", Subject: "New this month", Snippet: "Twelve new titles arrive in December, including the documentary series you added to your list", When: "Nov 12", Label: "Newsletters",
		Body: "Twelve new titles arrive in December, including the documentary series you added to your list."},
}

// MessagesSourceColumns is the design-time column menu the binding wizard
// offers for MessagesSource. Keep the body a plain composite literal so the
// wizard can read it statically.
func (m *Mailinbox) MessagesSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Star", Field: "star"},
		{Title: "Unread", Field: "unread"},
		{Title: "Important", Field: "important"},
		{Title: "From", Field: "from"},
		{Title: "Subject", Field: "subject"},
		{Title: "Label", Field: "label"},
		{Title: "Attachment", Field: "attach"},
		{Title: "Date", Field: "when"},
	}
}

// inView reports whether r belongs in the list for the page's current view and
// search text.
func (m *Mailinbox) inView(r message) bool {
	folder := r.Folder
	if folder == "" {
		folder = "inbox"
	}
	switch {
	case strings.HasPrefix(m.view, "label:"):
		if r.Label != strings.TrimPrefix(m.view, "label:") || folder == "trash" {
			return false
		}
	case m.view == "starred":
		if !r.Starred || folder == "trash" {
			return false
		}
	case folder != m.view:
		return false
	}
	q := strings.ToLower(strings.TrimSpace(m.query))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(r.From+" "+r.Subject+" "+r.Snippet), q)
}

// MessagesSource is the "Function Call" source the message list binds to: the
// binding wizard discovers it by its func() inputs.DataSource signature. It
// returns nil Columns so the table keeps the columns Build() authors, and it
// carries plain row values only, no widgets. The one-character flag values
// ("u", "!", "+", "*", "-") are keys of the columns' ValueIcons, which name the
// icon and the tooltip.
func (m *Mailinbox) MessagesSource() inputs.DataSource {
	var rows []message
	for _, r := range m.messages {
		if m.inView(r) {
			rows = append(rows, r)
		}
	}
	return &inputs.SliceSource[message]{
		Items: rows,
		Key:   func(r message) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r message) inputs.Row {
			star := "-"
			if r.Starred {
				star = "*"
			}
			return inputs.Row{
				Key:   inputs.RowKey(r.ID),
				Label: r.From,
				Record: map[string]any{
					"id": r.ID, "star": star, "unread": unreadState(r.Unread),
					"important": importantState(r.Important), "from": r.From, "subject": r.Subject,
					"snippet": r.Snippet, "label": r.Label, "attach": attachState(r.Attach), "when": r.When,
					"addr": r.Addr, "body": r.Body, "file": r.Attach,
				},
			}
		},
	}
}

func unreadState(unread bool) string {
	if unread {
		return "u"
	}
	return ""
}

func importantState(on bool) string {
	if on {
		return "!"
	}
	return ""
}

func attachState(file string) string {
	if file != "" {
		return "+"
	}
	return ""
}

// rebind re-serves the lists after the mail, the view or the search text
// changed, and refreshes the list range and the unread count.
func (m *Mailinbox) rebind() {
	set := func(id string, src inputs.DataSource) *inputs.Tree {
		t, ok := core.FindByID(m, id).(*inputs.Tree)
		if ok {
			t.SetSource(src)
		}
		return t
	}
	t := set("mailinbox-messages", m.MessagesSource())
	set("mailinbox-folders", m.NavSource())
	n := 0
	if t != nil {
		t.Source().Page("", 0, 0, func(p inputs.Page, err error) { n = len(p.Items) })
	}
	if l, ok := core.FindByID(m, "mailinbox-range").(*inputs.Label); ok {
		if n == 0 {
			l.SetText("No messages")
		} else {
			l.SetText("1-" + strconv.Itoa(n) + " of " + strconv.Itoa(n))
		}
	}
	m.showBulk(0)
}

// find returns the message with the given id.
func (m *Mailinbox) find(id string) *message {
	for i := range m.messages {
		if m.messages[i].ID == id {
			return &m.messages[i]
		}
	}
	return nil
}

// selectedIDs returns the ids of the rows ticked in the message list.
func (m *Mailinbox) selectedIDs() []string {
	t, ok := core.FindByID(m, "mailinbox-messages").(*inputs.Tree)
	if !ok {
		return nil
	}
	var ids []string
	for _, n := range t.SelectedNodes() {
		if id, ok := n.Record["id"].(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// selectMessage opens the clicked message in the reading pane.
func (m *Mailinbox) selectMessage(ev inputs.RowActivated) {
	if ev.Node == nil || ev.Node.Record == nil {
		return
	}
	rec := ev.Node.Record
	str := func(k string) string { s, _ := rec[k].(string); return s }
	m.current = str("id")
	set := func(id, text string) {
		if l, ok := core.FindByID(m, id).(*inputs.Label); ok {
			l.SetText(text)
		}
	}
	set("mailinbox-read-subject", str("subject"))
	set("mailinbox-read-from", str("from"))
	set("mailinbox-read-addr", str("addr"))
	set("mailinbox-read-when", str("when"))
	set("mailinbox-read-body", str("body"))
	set("mailinbox-read-file", str("file"))
	if a, ok := core.FindByID(m, "mailinbox-read-avatar").(*inputs.Avatar); ok {
		a.SetLabel(initials(str("from")))
	}
	if c, ok := core.FindByID(m, "mailinbox-read-attachment").(*inputs.Card); ok {
		c.SetVisible(str("file") != "")
	}
	if c, ok := core.FindByID(m, "mailinbox-read-label").(*inputs.Chip); ok {
		c.SetText(str("label"))
		c.SetVisible(str("label") != "")
	}
}

// initials returns up to two capitals for a display name.
func initials(name string) string {
	parts := strings.Fields(name)
	out := ""
	for i, p := range parts {
		if i == 2 {
			break
		}
		out += strings.ToUpper(p[:1])
	}
	return out
}

// starSelected stars every ticked message, or clears the stars when all of them
// already have one.
func (m *Mailinbox) starSelected() {
	ids := m.selectedIDs()
	all := len(ids) > 0
	for _, id := range ids {
		if r := m.find(id); r != nil && !r.Starred {
			all = false
		}
	}
	for _, id := range ids {
		if r := m.find(id); r != nil {
			r.Starred = !all
		}
	}
	m.rebind()
}

// markSelectedUnread marks every ticked message unread.
func (m *Mailinbox) markSelectedUnread() {
	for _, id := range m.selectedIDs() {
		if r := m.find(id); r != nil {
			r.Unread = true
		}
	}
	m.rebind()
}

// moveSelected files every ticked message into a folder (archive or trash).
func (m *Mailinbox) moveSelected(folder string) {
	for _, id := range m.selectedIDs() {
		if r := m.find(id); r != nil {
			r.Folder = folder
		}
	}
	m.rebind()
}

// selectAll ticks or clears every row of the message list.
func (m *Mailinbox) selectAll(checked []int) {
	t, ok := core.FindByID(m, "mailinbox-messages").(*inputs.Tree)
	if !ok {
		return
	}
	for _, n := range t.VisibleNodes() {
		t.SetSelected(n, len(checked) > 0)
	}
}

// showBulk swaps the toolbar's select-all group for the bulk actions while
// rows are selected.
func (m *Mailinbox) showBulk(n int) {
	if c, ok := core.FindByID(m, "mailinbox-bulk").(*inputs.Container); ok {
		c.SetVisible(n > 0)
	}
	if l, ok := core.FindByID(m, "mailinbox-bulk-count").(*inputs.Label); ok {
		l.SetText(strconv.Itoa(n) + " selected")
	}
}

// search narrows the list to the messages matching the search box.
func (m *Mailinbox) search(q string) {
	m.query = q
	m.rebind()
}

// openFolder shows the clicked folder.
func (m *Mailinbox) openFolder(ev inputs.RowActivated) {
	if ev.Node == nil {
		return
	}
	if id, ok := ev.Node.Record["key"].(string); ok {
		m.view = id
		m.clearSelection("mailinbox-labels")
		m.rebind()
	}
}

// openLabel shows the messages carrying the clicked label.
func (m *Mailinbox) openLabel(ev inputs.RowActivated) {
	if ev.Node == nil {
		return
	}
	if name, ok := ev.Node.Record["name"].(string); ok {
		m.view = "label:" + name
		m.clearSelection("mailinbox-folders")
		m.rebind()
	}
}

// clearSelection drops the highlighted row of a navigation list, so only one of
// the folder and label lists shows the current view.
func (m *Mailinbox) clearSelection(id string) {
	if t, ok := core.FindByID(m, id).(*inputs.Tree); ok {
		t.ClearSelection()
	}
}

// openCompose shows the compose window.
func (m *Mailinbox) openCompose() {
	if c, ok := core.FindByID(m, "mailinbox-compose").(*inputs.Card); ok {
		c.SetVisible(true)
	}
}

// closeCompose hides the compose window.
func (m *Mailinbox) closeCompose() {
	if c, ok := core.FindByID(m, "mailinbox-compose").(*inputs.Card); ok {
		c.SetVisible(false)
	}
}

// reply opens the compose window for the open message, with the subject
// prefixed ("Re: " or "Fwd: "). A reply is addressed to the sender; a forward
// has no recipient yet.
func (m *Mailinbox) reply(prefix string) {
	r := m.find(m.current)
	if r == nil {
		return
	}
	if in, ok := core.FindByID(m, "mailinbox-compose-to").(*inputs.TextInput); ok {
		if prefix == "Re: " {
			in.SetText(r.Addr)
		} else {
			in.SetText("")
		}
	}
	if in, ok := core.FindByID(m, "mailinbox-compose-subject").(*inputs.TextInput); ok {
		in.SetText(prefix + r.Subject)
	}
	m.openCompose()
}

// draftField returns the text in one of the compose window's inputs.
func (m *Mailinbox) draftField(id string) string {
	if in, ok := core.FindByID(m, id).(*inputs.TextInput); ok {
		return in.Text()
	}
	return ""
}

// clearDraft empties the compose window's inputs.
func (m *Mailinbox) clearDraft() {
	for _, id := range []string{"mailinbox-compose-to", "mailinbox-compose-subject", "mailinbox-compose-text"} {
		if in, ok := core.FindByID(m, id).(*inputs.TextInput); ok {
			in.SetText("")
		}
	}
}

// sendMessage files the draft into the Sent folder and closes the window. A
// draft with no recipient is not sent.
func (m *Mailinbox) sendMessage() {
	to := strings.TrimSpace(m.draftField("mailinbox-compose-to"))
	if to == "" {
		return
	}
	m.nextID++
	body := m.draftField("mailinbox-compose-text")
	subject := m.draftField("mailinbox-compose-subject")
	if subject == "" {
		subject = "(no subject)"
	}
	snippet := body
	if len(snippet) > 100 {
		snippet = snippet[:100]
	}
	m.messages = append([]message{{
		ID: "s" + strconv.Itoa(m.nextID), From: "To: " + to, Addr: to, Subject: subject,
		Snippet: snippet, Body: body, When: "Just now", Folder: "sent",
	}}, m.messages...)
	m.clearDraft()
	m.closeCompose()
	m.rebind()
}

// discardDraft empties the compose window and closes it.
func (m *Mailinbox) discardDraft() {
	m.clearDraft()
	m.closeCompose()
}

// navRow is one navigation row: its view key, glyph key, name and an optional count.
type navRow struct {
	Key, Icon, Name, Count string
}

var sampleLabels = []navRow{
	{"label:Team", "team", "Team", ""},
	{"label:Finance", "finance", "Finance", ""},
	{"label:Design", "design", "Design", ""},
	{"label:Personal", "personal", "Personal", ""},
	{"label:Travel", "travel", "Travel", ""},
}

// NavSourceColumns is the design-time column menu for NavSource.
func (m *Mailinbox) NavSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{{Title: "Icon", Field: "icon"}, {Title: "Name", Field: "name"}, {Title: "Count", Field: "count"}}
}

// NavSource feeds the folder list on the left rail; the Inbox row counts the
// unread inbox messages.
func (m *Mailinbox) NavSource() inputs.DataSource {
	unread := 0
	for _, r := range m.messages {
		if r.Unread && (r.Folder == "" || r.Folder == "inbox") {
			unread++
		}
	}
	count := ""
	if unread > 0 {
		count = strconv.Itoa(unread)
	}
	return navSource([]navRow{
		{"inbox", "inbox", "Inbox", count},
		{"starred", "starred", "Starred", ""},
		{"sent", "sent", "Sent", ""},
		{"archive", "archive", "Archive", ""},
		{"trash", "trash", "Trash", ""},
	})
}

// LabelsSource feeds the Labels section of the left rail.
func (m *Mailinbox) LabelsSource() inputs.DataSource { return navSource(sampleLabels) }

func navSource(rows []navRow) inputs.DataSource {
	return &inputs.SliceSource[navRow]{
		Items: rows,
		Key:   func(r navRow) inputs.RowKey { return inputs.RowKey(r.Name) },
		Row: func(r navRow) inputs.Row {
			return inputs.Row{
				Key:    inputs.RowKey(r.Name),
				Label:  r.Name,
				Record: map[string]any{"key": r.Key, "icon": r.Icon, "name": r.Name, "count": r.Count},
			}
		},
	}
}
