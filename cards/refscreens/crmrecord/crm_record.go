package crmrecord

import (
	"fmt"
	"strconv"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// CrmRecord is the reference opportunity record page: its child tree is
// declared in crm_record.glimmer.go, its lists come from the *Source methods.
//
// **invariant:** NewCrmRecord always returns a fully built page — Build (which
// binds data) has run, so a caller never sees an empty tree.
// **invariant:** the Stage and Probability labels (highlights panel and Key
// Information) always show the stage the sales path has active; only
// completeStage moves it.
type CrmRecord struct {
	*core.BaseWidget

	activity  []activity // every timeline entry, newest group first
	kind      string     // timeline filter: "" for all, else an activity Kind
	following bool
	nextID    int
}

// NewCrmRecord builds the page. Nullary, so the designer canvas can construct it.
func NewCrmRecord() *CrmRecord {
	c := &CrmRecord{
		BaseWidget: core.NewBaseWidget("crm-record"),
		activity:   append([]activity(nil), sampleActivity...),
	}
	c.Build()
	c.wire()
	return c
}

// startStage is the sales-path stage the sample opportunity is in (Proposal).
const startStage = 2

// wire sets the state the sales path cannot take from its source: the steps
// arrive with bindData, so which of them are complete and which is current is
// marked after Build.
func (c *CrmRecord) wire() {
	if p, ok := core.FindByID(c, "crm-path-stages").(*inputs.Stepper); ok {
		p.MarkCompletedThrough(startStage - 1)
		p.SetActiveStep(startStage)
	}
}

// stage is one step of the sales path; Prob is the win probability it implies.
type stage struct {
	Key, Name string
	Prob      int
}

var sampleStages = []stage{
	{"prospecting", "Prospecting", 20},
	{"qualification", "Qualification", 40},
	{"proposal", "Proposal", 60},
	{"negotiation", "Negotiation", 80},
	{"closed", "Closed", 100},
}

// StagesSource is the sales path's step source: one row per stage.
func (c *CrmRecord) StagesSource() inputs.DataSource {
	return &inputs.SliceSource[stage]{
		Items: sampleStages,
		Key:   func(s stage) inputs.RowKey { return inputs.RowKey(s.Key) },
		Row: func(s stage) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(s.Key), Label: s.Name, Texts: []string{s.Name}}
		},
	}
}

// activity is one timeline entry; a Header entry is a group heading.
type activity struct {
	ID, Kind, Subject, Detail, When string
	Header                          bool
}

var sampleActivity = []activity{
	{ID: "h1", Subject: "Upcoming & Overdue", Header: true},
	{ID: "a1", Kind: "task", Subject: "Send revised order form", Detail: "For Dana Whitfield", When: "Nov 26"},
	{ID: "a2", Kind: "event", Subject: "Security review walkthrough", Detail: "With Marcus Lee", When: "Nov 28, 2:00 PM"},
	{ID: "a3", Kind: "call", Subject: "Check in on legal redlines", Detail: "Overdue, Priya Raman", When: "Nov 20"},
	{ID: "h2", Subject: "November 2026", Header: true},
	{ID: "a4", Kind: "email", Subject: "Re: Renewal pricing options", Detail: "Dana Whitfield +2", When: "Nov 18"},
	{ID: "a5", Kind: "call", Subject: "Discovery follow-up", Detail: "Dana Whitfield", When: "Nov 14"},
	{ID: "a6", Kind: "event", Subject: "Proposal review with finance", Detail: "You and 3 others", When: "Nov 12"},
	{ID: "a7", Kind: "task", Subject: "Draft mutual success plan", Detail: "Completed", When: "Nov 6"},
	{ID: "a8", Kind: "email", Subject: "Intro and agenda for kickoff", Detail: "To Dana Whitfield", When: "Nov 3"},
	{ID: "h3", Subject: "October 2026", Header: true},
	{ID: "a9", Kind: "call", Subject: "Qualification call", Detail: "Marcus Lee", When: "Oct 29"},
	{ID: "a10", Kind: "task", Subject: "Research data residency needs", Detail: "Completed", When: "Oct 22"},
	{ID: "a11", Kind: "event", Subject: "Product demo", Detail: "Dana Whitfield, video", When: "Oct 15"},
	{ID: "a12", Kind: "email", Subject: "Thanks for your time today", Detail: "To Dana Whitfield", When: "Oct 15"},
}

// kindIcon maps an activity kind to its leading row icon.
var kindIcon = map[string]string{"call": "call", "task": "task", "event": "event", "email": "mail"}

// kindFilters maps the filter combo's options to the activity Kind they keep.
var kindFilters = map[string]string{"All activities": "", "Calls": "call", "Tasks": "task", "Events": "event", "Emails": "email"}

// composerKinds is the activity Kind each composer tab (Log a Call, New Task,
// New Event, Email) records, with the id of its text box and the sentence the
// feed shows for it.
var composerKinds = []struct{ Kind, TextID, Detail string }{
	{"call", "crm-composer-call-text", "You logged a call"},
	{"task", "crm-composer-task-text", "You created a task"},
	{"event", "crm-composer-event-text", "You scheduled an event"},
	{"email", "crm-composer-email-text", "You sent an email"},
}

// visibleActivity is the timeline under the current filter: the entries of the
// chosen kind, and only those group headings that still have an entry under them.
func (c *CrmRecord) visibleActivity() []activity {
	if c.kind == "" {
		return c.activity
	}
	var out []activity
	for i, a := range c.activity {
		if a.Header {
			for _, n := range c.activity[i+1:] {
				if n.Header {
					break
				}
				if n.Kind == c.kind {
					out = append(out, a)
					break
				}
			}
			continue
		}
		if a.Kind == c.kind {
			out = append(out, a)
		}
	}
	return out
}

// ActivitySource is the timeline feed: one row per entry, with group headings
// as Subheader rows and the type icon on the row.
func (c *CrmRecord) ActivitySource() inputs.DataSource {
	return &inputs.SliceSource[activity]{
		Items: c.visibleActivity(),
		Key:   func(a activity) inputs.RowKey { return inputs.RowKey(a.ID) },
		Row: func(a activity) inputs.Row {
			if a.Header {
				return inputs.Row{Key: inputs.RowKey(a.ID), Label: a.Subject, Subheader: true}
			}
			return inputs.Row{
				Key:    inputs.RowKey(a.ID),
				Label:  a.Subject,
				Icon:   kindIcon[a.Kind],
				Texts:  []string{a.Subject, a.Detail, a.When},
				Record: map[string]any{"kind": a.Kind, "subject": a.Subject, "detail": a.Detail, "when": a.When},
			}
		},
	}
}

// refreshFeed re-binds the timeline to the filtered entries.
func (c *CrmRecord) refreshFeed() {
	if t, ok := core.FindByID(c, "crm-timeline").(*inputs.Tree); ok {
		t.SetSource(c.ActivitySource())
	}
}

// onKindFilter applies the timeline filter combo.
func (c *CrmRecord) onKindFilter(ev inputs.ComboChangeEvent) {
	c.kind = kindFilters[ev.Value]
	c.refreshFeed()
}

// saveActivity records the active composer tab's text as a new timeline entry
// under the current month, clears the box and shows every kind again so the
// new entry is not filtered out.
func (c *CrmRecord) saveActivity() {
	tabs, ok := core.FindByID(c, "crm-composer-tabs").(*inputs.TabView)
	if !ok || tabs.Active() >= len(composerKinds) {
		return
	}
	k := composerKinds[tabs.Active()]
	box, ok := core.FindByID(c, k.TextID).(*inputs.TextInput)
	if !ok || box.Text() == "" {
		return
	}
	c.nextID++
	entry := activity{ID: "n" + strconv.Itoa(c.nextID), Kind: k.Kind, Subject: firstLine(box.Text()), Detail: k.Detail, When: "Nov 25"}
	at := 0
	for i, a := range c.activity {
		if a.Header && a.ID == "h2" {
			at = i + 1
		}
	}
	c.activity = append(c.activity[:at], append([]activity{entry}, c.activity[at:]...)...)
	box.SetText("")
	c.kind = ""
	if f, ok := core.FindByID(c, "crm-filter-kind").(*inputs.ComboBox); ok {
		f.SetValue("All activities")
	}
	c.refreshFeed()
}

// firstLine is the text up to its first line break, as the entry's subject.
func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	return s
}

// toggleFollow switches the Follow button between Follow and Following.
func (c *CrmRecord) toggleFollow() {
	c.following = !c.following
	if b, ok := core.FindByID(c, "crm-follow").(*inputs.Button); ok {
		b.Text, b.IconName = "Follow", "add"
		if c.following {
			b.Text, b.IconName = "Following", "check"
		}
		b.Repaint()
	}
}

// completeStage is "Mark Stage as Complete": the active stage is marked done,
// the next one becomes active, and the stage and probability fields follow.
func (c *CrmRecord) completeStage() {
	p, ok := core.FindByID(c, "crm-path-stages").(*inputs.Stepper)
	if !ok || p.ActiveStep() >= p.Count()-1 {
		return
	}
	cur := p.ActiveStep()
	p.MarkCompletedThrough(cur)
	p.SetActiveStep(cur + 1)
	c.showStage(cur + 1)
}

// showStage writes stage i's name and probability into the labels that state
// them, and retires the button once the last stage is reached.
func (c *CrmRecord) showStage(i int) {
	st := sampleStages[i]
	set := func(id, text string) {
		if l, ok := core.FindByID(c, id).(*inputs.Label); ok {
			l.SetText(text)
		}
	}
	set("crm-f-stage-value", st.Name)
	set("crm-f-prob-value", fmt.Sprintf("%d%%", st.Prob))
	set("crm-hl-prob-value", fmt.Sprintf("%d%%", st.Prob))
	if b, ok := core.FindByID(c, "crm-path-complete").(*inputs.Button); ok {
		b.Enabled = i < len(sampleStages)-1
		b.Repaint()
	}
}

// peekRelated names the clicked related record under the list.
func (c *CrmRecord) peekRelated(row inputs.RowActivated) {
	l, ok := core.FindByID(c, "crm-related-peek").(*inputs.Label)
	if !ok {
		return
	}
	text := "Selected: " + row.Label
	if row.Node != nil {
		if meta, _ := row.Node.Record["meta"].(string); meta != "" {
			text += " - " + meta
		}
	}
	l.SetText(text)
	l.SetVisible(true)
}

type contactRole struct{ ID, Initials, Name, Role string }

var sampleContacts = []contactRole{
	{"c1", "DW", "Dana Whitfield", "Decision Maker"},
	{"c2", "ML", "Marcus Lee", "Technical Evaluator"},
	{"c3", "PR", "Priya Raman", "Economic Buyer"},
}

// ContactRolesSource feeds the Contact Roles card.
func (c *CrmRecord) ContactRolesSource() inputs.DataSource {
	return &inputs.SliceSource[contactRole]{
		Items: sampleContacts,
		Key:   func(r contactRole) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r contactRole) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(r.ID), Label: r.Name, Icon: "person",
				Texts:  []string{r.Name, r.Role},
				Record: map[string]any{"initials": r.Initials, "name": r.Name, "role": r.Role},
			}
		},
	}
}

type product struct{ ID, Name, Qty, Total string }

var sampleProducts = []product{
	{"p1", "Platform Enterprise", "250", "$112,500.00"},
	{"p2", "Analytics Add-on", "250", "$42,000.00"},
	{"p3", "Premier Support", "1", "$22,000.00"},
	{"p4", "Onboarding Package", "1", "$8,000.00"},
}

// ProductsSource feeds the Products card.
func (c *CrmRecord) ProductsSource() inputs.DataSource {
	return &inputs.SliceSource[product]{
		Items: sampleProducts,
		Key:   func(p product) inputs.RowKey { return inputs.RowKey(p.ID) },
		Row: func(p product) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(p.ID), Label: p.Name,
				Texts:  []string{p.Name, p.Qty, p.Total},
				Record: map[string]any{"name": p.Name, "qty": p.Qty, "total": p.Total},
			}
		},
	}
}

type file struct{ ID, Icon, Name, Size string }

var sampleFiles = []file{
	{"f1", "description", "Northwind order form v3.pdf", "412 KB"},
	{"f2", "image", "Architecture overview.png", "1.2 MB"},
	{"f3", "table_rows", "Pricing model.xlsx", "86 KB"},
}

// FilesSource feeds the Files card.
func (c *CrmRecord) FilesSource() inputs.DataSource {
	return &inputs.SliceSource[file]{
		Items: sampleFiles,
		Key:   func(f file) inputs.RowKey { return inputs.RowKey(f.ID) },
		Row: func(f file) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(f.ID), Label: f.Name, Icon: f.Icon,
				Texts:  []string{f.Name, f.Size},
				Record: map[string]any{"name": f.Name, "size": f.Size},
			}
		},
	}
}

// StageHistorySource feeds the Stage History card's timeline.
func (c *CrmRecord) StageHistorySource() inputs.TimelineSource {
	return inputs.NewTimelineSliceSource(
		inputs.TimelineEvent{ID: "s3", Actor: "Priya Raman", Title: "Qualification to Proposal", Body: "3 days in stage", Timestamp: 1763900000, Kind: inputs.TimelineTransition},
		inputs.TimelineEvent{ID: "s2", Actor: "Priya Raman", Title: "Prospecting to Qualification", Body: "11 days in stage", Timestamp: 1762900000, Kind: inputs.TimelineTransition},
		inputs.TimelineEvent{ID: "s1", Actor: "Marcus Lee", Title: "Opportunity created", Body: "Prospecting", Timestamp: 1761900000, Kind: inputs.TimelineSystem},
	)
}

type relatedRecord struct{ ID, Icon, Name, Meta string }

var sampleRelated = []relatedRecord{
	{"r1", "description", "Quote Q-00418", "Draft · $184,500.00"},
	{"r2", "fact_check", "Contract CT-0092", "In approval"},
	{"r3", "help", "Case 00031207: SSO setup", "Open · Medium"},
	{"r4", "flag", "Campaign: FY27 Renewals", "Active"},
}

// RelatedSource feeds the Related tab on the left.
func (c *CrmRecord) RelatedSource() inputs.DataSource {
	return &inputs.SliceSource[relatedRecord]{
		Items: sampleRelated,
		Key:   func(r relatedRecord) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r relatedRecord) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(r.ID), Label: r.Name, Icon: r.Icon,
				Texts:  []string{r.Name, r.Meta},
				Record: map[string]any{"name": r.Name, "meta": r.Meta},
			}
		},
	}
}
