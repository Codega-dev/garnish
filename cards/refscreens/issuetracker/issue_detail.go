package issuetracker

import (
	"fmt"
	"slices"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// IssueDetail is the reference issue-detail page: its child tree is declared
// in issue_detail.glimmer.go, its rows come from the *Source methods below.
//
// **invariant:** NewIssueDetail always returns a fully built page — Build
// (which binds data) has run and the "more" menu's items carry their handlers,
// so a caller never sees an empty tree or a dead menu row.
type IssueDetail struct {
	*core.BaseWidget
	created int // child issues added with Create / Add child issue this session
}

// NewIssueDetail builds the page. Nullary, so the designer canvas can
// construct it.
func NewIssueDetail() *IssueDetail {
	d := &IssueDetail{BaseWidget: core.NewBaseWidget("issue-detail")}
	d.Build()
	d.wireMenu()
	return d
}

// wireMenu attaches the handlers to the "more" button's menu rows. Build
// declares the rows (label and icon); a menu row's handler is a func value, which
// a glimmer file cannot carry, so it is attached here by label.
func (d *IssueDetail) wireMenu() {
	more, ok := core.FindByID(d, "issue-more").(*inputs.Button)
	if !ok {
		return
	}
	handlers := map[string]func(){"Watch": d.toggleWatching, "Mark as done": d.markDone}
	for i := range more.Menu {
		more.Menu[i].OnClick = handlers[more.Menu[i].Label]
	}
}

// toggleWatching shows or hides the "Watching" chip beside the status.
func (d *IssueDetail) toggleWatching() {
	if chip, ok := core.FindByID(d, "issue-watching").(*inputs.Chip); ok {
		chip.SetVisible(!chip.IsVisible())
	}
}

// markDone sets the status picker to Done and stamps the Updated field.
func (d *IssueDetail) markDone() {
	if status, ok := core.FindByID(d, "issue-status").(*inputs.ComboBox); ok {
		status.SetValue("Done")
	}
	d.touchUpdated()
}

// readNotifications is the bell's handler: it marks the notifications read.
func (d *IssueDetail) readNotifications() {
	if badge, ok := core.FindByID(d, "issue-notify-count").(*inputs.Badge); ok {
		badge.SetCount(0)
		badge.SetVisible(false)
	}
}

// child is one child issue row.
type child struct {
	Key, Summary, Priority, Assignee, Status string
}

var sampleChildren = []child{
	{"ORB-143", "Reproduce rejection with a returning-customer fixture", "High", "Dana Whitfield", "Done"},
	{"ORB-144", "Audit promo eligibility rules for repeat purchasers", "High", "Marco Lenz", "Done"},
	{"ORB-145", "Return a specific error code from the promo service", "Medium", "Priya Shah", "Done"},
	{"ORB-146", "Show the rejection reason in the checkout banner", "Medium", "Dana Whitfield", "In Progress"},
	{"ORB-147", "Add contract test between cart and promo service", "Medium", "Alex Chen", "In Progress"},
	{"ORB-148", "Backfill affected orders and notify support", "Low", "Marco Lenz", "To Do"},
	{"ORB-149", "Document the eligibility rules in the runbook", "Low", "Unassigned", "To Do"},
}

// ChildrenSourceColumns is the design-time column menu for ChildrenSource.
func (d *IssueDetail) ChildrenSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Key", Field: "key"},
		{Title: "Summary", Field: "summary"},
		{Title: "Priority", Field: "priority"},
		{Title: "Assignee", Field: "assignee"},
		{Title: "Status", Field: "status"},
	}
}

// ChildrenSource serves the child-issue table.
func (d *IssueDetail) ChildrenSource() inputs.DataSource {
	return &inputs.SliceSource[child]{
		Items: slices.Clone(sampleChildren),
		Key:   func(r child) inputs.RowKey { return inputs.RowKey(r.Key) },
		Row: func(r child) inputs.Row {
			return inputs.Row{
				Key:   inputs.RowKey(r.Key),
				Label: r.Key,
				Texts: []string{r.Key, r.Summary, r.Priority, r.Assignee, r.Status},
				Record: map[string]any{
					"key": r.Key, "summary": r.Summary, "priority": r.Priority,
					"assignee": r.Assignee, "status": r.Status,
				},
			}
		},
	}
}

// childSource is the bound child-issue table's slice source.
func (d *IssueDetail) childSource() *inputs.SliceSource[child] {
	if tr, ok := core.FindByID(d, "issue-children-table").(*inputs.Tree); ok {
		if src, ok := tr.Source().(*inputs.SliceSource[child]); ok {
			return src
		}
	}
	return nil
}

// addChildIssue is the handler for Create and Add child issue: it appends a
// To Do child to the table and refreshes the progress summary.
func (d *IssueDetail) addChildIssue() {
	src := d.childSource()
	if src == nil {
		return
	}
	d.created++
	src.Append(child{
		Key:      fmt.Sprintf("ORB-%d", 159+d.created),
		Summary:  "New child issue",
		Priority: "Medium",
		Assignee: "Unassigned",
		Status:   "To Do",
	})
	d.refreshChildSummary(src)
	d.touchUpdated()
}

// advanceChild is the table's row-activation handler (double-click or Enter):
// it moves the child to its next status and refreshes the progress summary.
func (d *IssueDetail) advanceChild(ev inputs.RowActivated) {
	src := d.childSource()
	if src == nil {
		return
	}
	next := map[string]string{"To Do": "In Progress", "In Progress": "Done", "Done": "To Do"}
	for _, c := range src.Items {
		if inputs.RowKey(c.Key) == ev.Key {
			c.Status = next[c.Status]
			src.Update(ev.Key, c)
			break
		}
	}
	d.refreshChildSummary(src)
	d.touchUpdated()
}

// refreshChildSummary rewrites the "n of m done" caption and the progress bar
// from the child rows.
func (d *IssueDetail) refreshChildSummary(src *inputs.SliceSource[child]) {
	done := 0
	for _, c := range src.Items {
		if c.Status == "Done" {
			done++
		}
	}
	if l, ok := core.FindByID(d, "issue-children-done").(*inputs.Label); ok {
		l.SetText(fmt.Sprintf("%d of %d done", done, len(src.Items)))
	}
	if bar, ok := core.FindByID(d, "issue-children-progress").(*inputs.ProgressBar); ok && len(src.Items) > 0 {
		bar.SetValue(float64(done) / float64(len(src.Items)))
	}
}

// touchUpdated stamps the Updated field "just now".
func (d *IssueDetail) touchUpdated() {
	if l, ok := core.FindByID(d, "issue-f-updated-val").(*inputs.Label); ok {
		l.SetText("just now")
	}
}

// statusChanged mirrors the status picker into the Updated field.
func (d *IssueDetail) statusChanged(ev inputs.ComboChangeEvent) {
	d.touchUpdated()
}

// navItem is one sidebar row.
type navItem struct {
	Key, Label, Icon string
	Group            bool
}

var sampleNav = []navItem{
	{"planning", "PLANNING", "", true},
	{"roadmap", "Roadmap", "timeline", false},
	{"backlog", "Backlog", "format_list_bulleted", false},
	{"board", "Board", "view_module", false},
	{"issues", "Issues", "task", false},
	{"reports", "Reports", "history", false},
	{"development", "DEVELOPMENT", "", true},
	{"code", "Code", "code", false},
	{"releases", "Releases", "flag", false},
	{"pages", "Project pages", "description", false},
	{"admin", "PROJECT", "", true},
	{"components", "Components", "extension", false},
	{"settings", "Project settings", "settings", false},
}

// NavSourceColumns is the design-time column menu for NavSource.
func (d *IssueDetail) NavSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{{Title: "Name", Field: "label"}}
}

// NavSource serves the sidebar navigation rows (group headers + items).
func (d *IssueDetail) NavSource() inputs.DataSource { return navSource() }

// navSource is the project sidebar both pages of this package show.
func navSource() inputs.DataSource {
	return &inputs.SliceSource[navItem]{
		Items: sampleNav,
		Key:   func(r navItem) inputs.RowKey { return inputs.RowKey(r.Key) },
		Row: func(r navItem) inputs.Row {
			return inputs.Row{
				Key: inputs.RowKey(r.Key), Label: r.Label, Icon: r.Icon, Subheader: r.Group,
				Texts:  []string{r.Label},
				Record: map[string]any{"label": r.Label},
			}
		},
	}
}

var now = time.Date(2026, 11, 24, 14, 0, 0, 0, time.UTC)

func person(c *inputs.Comment, name, initials string) {
	c.Author.Name, c.Author.Initials = name, initials
}

func sampleComments() []inputs.Comment {
	var a, b, c, e, f inputs.Comment
	a.ID, a.Body, a.At = "c1", "Reproduced on staging. The promo service answers 409 for any account with a prior order, so the cart treats it as a generic failure.", now.Add(-26*time.Hour)
	person(&a, "Dana Whitfield", "DW")
	a.ReplyCount = 2
	b.ID, b.ParentID, b.Body, b.At = "c2", "c1", "That matches the eligibility rule shipped in 2.3: first-order-only codes. SPRING24 should not be first-order-only.", now.Add(-24*time.Hour)
	person(&b, "Marco Lenz", "ML")
	c.ID, c.ParentID, c.Body, c.At = "c3", "c1", "Confirmed in the campaign config. Fixing the flag and adding a contract test (ORB-147).", now.Add(-22*time.Hour)
	person(&c, "Priya Shah", "PS")
	e.ID, e.Body, e.At = "c4", "Support has 14 tickets so far. Can we get a hotfix into v2.4 rather than waiting for the sprint end?", now.Add(-5*time.Hour)
	person(&e, "Alex Chen", "AC")
	e.Mine = true
	f.ID, f.Body, f.At = "c5", "Hotfix branch is up, review requested.", now.Add(-90*time.Minute)
	person(&f, "Dana Whitfield", "DW")
	return []inputs.Comment{a, b, c, e, f}
}

func systemEvents() []inputs.Comment {
	var a, b inputs.Comment
	a.ID, a.Body, a.At = "h1", "Dana Whitfield changed **Status** from To Do to In Progress", now.Add(-27*time.Hour)
	a.Author.Name, a.Author.Kind = "Tracker", inputs.AuthorMachine
	b.ID, b.Body, b.At = "h2", "Alex Chen changed **Priority** from Medium to High", now.Add(-3*time.Hour)
	b.Author.Name, b.Author.Kind = "Tracker", inputs.AuthorMachine
	return []inputs.Comment{a, b}
}

// AllSource serves comments and history events interleaved (the "All" tab).
func (d *IssueDetail) AllSource() inputs.DiscussionSource {
	items := append(sampleComments(), systemEvents()...)
	return &inputs.CommentSliceSource{Items: items}
}

// CommentsSource serves people's comments only (the "Comments" tab).
func (d *IssueDetail) CommentsSource() inputs.DiscussionSource {
	return &inputs.CommentSliceSource{Items: sampleComments()}
}

// HistorySource serves field-change history (the "History" tab).
func (d *IssueDetail) HistorySource() inputs.TimelineSource {
	ts := func(h int) int64 { return now.Add(-time.Duration(h) * time.Hour).Unix() }
	return inputs.NewTimelineSliceSource(
		inputs.TimelineEvent{Actor: "Alex Chen", Title: "created the issue", Timestamp: ts(72)},
		inputs.TimelineEvent{Actor: "Dana Whitfield", Title: "changed Status", Body: "To Do -> In Progress", Timestamp: ts(27)},
		inputs.TimelineEvent{Actor: "Dana Whitfield", Title: "changed Assignee", Body: "Unassigned -> Dana Whitfield", Timestamp: ts(27)},
		inputs.TimelineEvent{Actor: "Marco Lenz", Title: "added a child issue", Body: "ORB-144 Audit promo eligibility rules", Timestamp: ts(20)},
		inputs.TimelineEvent{Actor: "Alex Chen", Title: "changed Priority", Body: "Medium -> High", Timestamp: ts(3)},
		inputs.TimelineEvent{Actor: "Alex Chen", Title: "changed Fix version", Body: "v2.5 -> v2.4", Timestamp: ts(3)},
	)
}

// worklog is one logged-time row.
type worklog struct {
	Who, Logged, Date, Note string
}

var sampleWorklog = []worklog{
	{"Dana Whitfield", "2h 30m", "2026-11-23", "Reproduced on staging and traced the 409"},
	{"Marco Lenz", "1h", "2026-11-23", "Reviewed eligibility rule history"},
	{"Priya Shah", "45m", "2026-11-24", "Fixed campaign flag, drafted contract test"},
	{"Dana Whitfield", "3h", "2026-11-24", "Hotfix branch and verification"},
}

// WorklogSourceColumns is the design-time column menu for WorklogSource.
func (d *IssueDetail) WorklogSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Who", Field: "who"}, {Title: "Logged", Field: "logged"},
		{Title: "Date", Field: "date"}, {Title: "Note", Field: "note"},
	}
}

// WorklogSource serves the work-log table.
func (d *IssueDetail) WorklogSource() inputs.DataSource {
	return &inputs.SliceSource[worklog]{
		Items: sampleWorklog,
		Key:   func(r worklog) inputs.RowKey { return inputs.RowKey(r.Date + r.Who + r.Logged) },
		Row: func(r worklog) inputs.Row {
			return inputs.Row{
				Key:   inputs.RowKey(r.Date + r.Who + r.Logged),
				Label: r.Who,
				Texts: []string{r.Who, r.Logged, r.Date, r.Note},
				Record: map[string]any{
					"who": r.Who, "logged": r.Logged, "date": r.Date, "note": r.Note,
				},
			}
		},
	}
}
