package tasklist

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Tasklist is the reference task-list page: its child tree is declared in
// tasklist.glimmer.go, its rows come from the *Source methods below.
//
// **invariant:** NewTasklist always returns a fully built page — Build (which
// binds data) has run and the initial row expansion is applied, so a caller
// never sees an empty tree.
type Tasklist struct {
	*core.BaseWidget
	newTasks int
}

// NewTasklist builds the page. Nullary, so the designer canvas can construct it.
func NewTasklist() *Tasklist {
	t := &Tasklist{BaseWidget: core.NewBaseWidget("tasklist")}
	t.Build()
	t.expandInitialRows()
	return t
}

// today is the fixed "now" the sample data is dated against, so overdue
// colouring renders the same on every run.
var today = time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)

// task is one sample task row; Kids are its subtasks.
type task struct {
	ID        string
	Name      string
	Status    string
	Assignees []string
	Due       string // ISO date, "" for none
	Priority  string
	Tags      []string
	Progress  int
	Comments  int
	Kids      []task
}

// sub is a subtask: it carries its parent's first tag, a progress that follows
// its status, and no due date.
func sub(id, name, status, tag string, who ...string) task {
	progress := map[string]int{"To Do": 0, "In Progress": 50, "In Review": 90, "Done": 100}[status]
	return task{ID: id, Name: name, Status: status, Assignees: who, Priority: "none", Tags: []string{tag}, Progress: progress}
}

// sampleTasks are the in-memory rows; each group's source filters by status.
var sampleTasks = []task{
	{"T-101", "Draft launch announcement copy", "To Do", []string{"DW"}, "2026-11-21", "high", []string{"marketing"}, 0, 2, []task{
		sub("T-101a", "Outline key messages", "To Do", "marketing", "DW"),
		sub("T-101b", "Get legal review", "To Do", "marketing", "ML"),
	}},
	{"T-102", "Audit onboarding checklist", "To Do", []string{"ML"}, "2026-11-26", "normal", []string{"ux"}, 0, 1, nil},
	{"T-103", "Set up usage analytics events", "To Do", []string{"PN", "TB"}, "2026-11-28", "urgent", []string{"data", "backend"}, 0, 4, []task{
		sub("T-103a", "Define event schema", "To Do", "data", "PN"),
		sub("T-103b", "Add SDK hooks", "To Do", "data", "TB"),
		sub("T-103c", "Verify in staging", "To Do", "data", "PN"),
	}},
	{"T-104", "Refresh pricing page screenshots", "To Do", []string{"AS"}, "2026-12-02", "low", []string{"design"}, 0, 0, nil},
	{"T-105", "Write migration guide for v3 API", "To Do", []string{"TB"}, "2026-11-23", "high", []string{"docs"}, 10, 3, nil},
	{"T-106", "Plan beta invite waves", "To Do", []string{"DW", "ML"}, "2026-12-04", "normal", []string{"growth"}, 0, 0, nil},
	{"T-107", "Localise error messages (DE, FR)", "To Do", []string{"PN"}, "2026-12-09", "low", []string{"i18n"}, 0, 1, nil},
	{"T-108", "Evaluate status-page vendors", "To Do", []string{"ML"}, "", "none", []string{"ops"}, 0, 0, nil},

	{"T-201", "Build saved-views sidebar", "In Progress", []string{"DW", "AS"}, "2026-11-27", "high", []string{"frontend"}, 60, 7, []task{
		sub("T-201a", "Sidebar tree component", "Done", "frontend", "DW"),
		sub("T-201b", "Persist collapsed state", "In Progress", "frontend", "AS"),
		sub("T-201c", "Keyboard navigation", "To Do", "frontend", "DW"),
	}},
	{"T-202", "Rate-limit the public API", "In Progress", []string{"TB"}, "2026-11-25", "urgent", []string{"backend", "security"}, 75, 5, []task{
		sub("T-202a", "Token-bucket middleware", "Done", "backend", "TB"),
		sub("T-202b", "Per-key limit overrides", "In Progress", "backend", "TB"),
	}},
	{"T-203", "Redesign empty states", "In Progress", []string{"AS"}, "2026-11-24", "normal", []string{"design"}, 40, 2, nil},
	{"T-204", "Optimise list rendering for 5k rows", "In Progress", []string{"PN"}, "2026-11-22", "urgent", []string{"perf", "frontend"}, 30, 9, []task{
		sub("T-204a", "Profile scroll jank", "Done", "perf", "PN"),
		sub("T-204b", "Window the row cache", "In Progress", "perf", "PN"),
		sub("T-204c", "Regression benchmark", "To Do", "perf", "TB"),
	}},
	{"T-205", "Customer interview synthesis", "In Progress", []string{"ML"}, "2026-11-29", "normal", []string{"research"}, 55, 1, nil},
	{"T-206", "Draft SOC 2 evidence tracker", "In Progress", []string{"TB", "PN"}, "2026-12-05", "low", []string{"security"}, 20, 0, nil},

	{"T-301", "Notification preferences screen", "In Review", []string{"DW"}, "2026-11-25", "high", []string{"frontend"}, 100, 6, nil},
	{"T-302", "Billing webhooks retry logic", "In Review", []string{"TB"}, "2026-11-24", "urgent", []string{"backend"}, 100, 8, []task{
		sub("T-302a", "Exponential backoff", "Done", "backend", "TB"),
		sub("T-302b", "Dead-letter queue alert", "In Review", "backend", "PN"),
	}},
	{"T-303", "Release notes for 3.2", "In Review", []string{"AS"}, "2026-11-26", "normal", []string{"docs"}, 100, 2, nil},
	{"T-304", "Dark mode contrast pass", "In Review", []string{"AS", "ML"}, "2026-11-23", "normal", []string{"design", "a11y"}, 90, 3, nil},
	{"T-305", "Rename workspace API endpoints", "In Review", []string{"PN"}, "2026-11-30", "low", []string{"backend"}, 100, 1, nil},

	{"T-401", "Kickoff brief and success metrics", "Done", []string{"DW"}, "2026-11-10", "normal", []string{"planning"}, 100, 5, nil},
	{"T-402", "Competitive teardown", "Done", []string{"ML"}, "2026-11-12", "normal", []string{"research"}, 100, 3, nil},
	{"T-403", "Sign-up funnel instrumentation", "Done", []string{"PN"}, "2026-11-15", "high", []string{"data"}, 100, 4, nil},
	{"T-404", "Fix timezone bug in due dates", "Done", []string{"TB"}, "2026-11-18", "urgent", []string{"backend"}, 100, 6, nil},
	{"T-405", "Design tokens handoff", "Done", []string{"AS"}, "2026-11-17", "normal", []string{"design"}, 100, 2, nil},
	{"T-406", "Provision staging environment", "Done", []string{"TB"}, "2026-11-13", "normal", []string{"ops"}, 100, 1, nil},
}

// inStatus returns the top-level tasks of one status group.
func inStatus(status string) []task {
	var out []task
	for _, t := range sampleTasks {
		if t.Status == status {
			out = append(out, t)
		}
	}
	return out
}

// TodoSource, ProgressSource, ReviewSource and DoneSource are the "Function
// Call" sources the four group trees bind to.
func (p *Tasklist) TodoSource() inputs.DataSource {
	return p.taskSource("tasklist-todo-tree", inStatus("To Do"))
}
func (p *Tasklist) ProgressSource() inputs.DataSource {
	return p.taskSource("tasklist-progress-tree", inStatus("In Progress"))
}
func (p *Tasklist) ReviewSource() inputs.DataSource {
	return p.taskSource("tasklist-review-tree", inStatus("In Review"))
}
func (p *Tasklist) DoneSource() inputs.DataSource {
	return p.taskSource("tasklist-done-tree", inStatus("Done"))
}

// taskSource shapes tasks into tree rows. Its columns are the ones Build()
// authored on the tree, plus the cell templates cellTemplates declares.
func (p *Tasklist) taskSource(treeID string, items []task) inputs.DataSource {
	var cols []inputs.TreeColumn
	if tr, ok := core.FindByID(p, treeID).(*inputs.Tree); ok {
		cols = withCellTemplates(tr.Columns())
	}
	return &inputs.SliceSource[task]{
		Items: items,
		Cols:  cols,
		Key:   func(t task) inputs.RowKey { return inputs.RowKey(t.ID) },
		Kids:  func(t task) []task { return t.Kids },
		Row:   taskRow,
	}
}

// cellTemplates declares, by column title, the widget each templated column
// renders: a catalog widget and the row field each of its properties reads.
// This is the form a column's CellTemplate takes in Build()'s SetColumns; it
// lives here only because the designer's reader cannot yet model a CellTemplate
// inside a SetColumns literal (it would drop the whole column list). The
// widgets themselves are built by the Tree from the catalog, not by this file.
// Properties can only name row fields, so the constant ones (the tag chip's
// size and style) travel in the row record.
var cellTemplates = map[string]*inputs.CellTemplate{
	"Tags": {Widget: "Chip", Props: map[string]string{
		"Label": "tag", "ChipVariant": "tagstyle", "ChipSize": "tagsize",
	}},
	"Due date": {Widget: "Label", Props: map[string]string{"Text": "due"}},
	"Progress": {Widget: "ProgressBar", Props: map[string]string{"Value": "progress"}},
}

// withCellTemplates returns cols with each templated column's CellTemplate set.
func withCellTemplates(cols []inputs.TreeColumn) []inputs.TreeColumn {
	for i := range cols {
		if t, ok := cellTemplates[cols[i].Title]; ok {
			cols[i].CellTemplate = t
		}
	}
	return cols
}

// statusIcon is the leading glyph per status; the icon set has no per-row
// colour, so the shape alone carries the state.
var statusIcon = map[string]string{
	"To Do": "fiber_manual_record", "In Progress": "timer", "In Review": "visibility", "Done": "check_circle",
}

// taskRow is one task as a tree row: status glyph and name, subtask count,
// overdue flag, priority and chat count as text, the rest as record fields the
// column templates read. Only the assignee avatars are widgets built here.
func taskRow(t task) inputs.Row {
	done := 0
	for _, k := range t.Kids {
		if k.Status == "Done" {
			done++
		}
	}
	subs := ""
	if len(t.Kids) > 0 {
		subs = fmt.Sprintf("%d/%d", done, len(t.Kids))
	}
	comments := ""
	if t.Comments > 0 {
		comments = fmt.Sprint(t.Comments)
	}
	return inputs.Row{
		Key:     inputs.RowKey(t.ID),
		Label:   t.Name,
		HasKids: len(t.Kids) > 0,
		Icon:    statusIcon[t.Status],
		Texts:   []string{t.Name, subs, "", "", "", "", overdue(t), t.Priority, "", comments},
		// conformance:ignore go-built-cells -- reference screen sample row: avatar cells are built from row data and no CellTemplate expresses them
		Cells: []core.Widget{
			nil, nil, nil,
			assigneeAvatar(t.Assignees, 0), assigneeAvatar(t.Assignees, 1),
		},
		Record: map[string]any{
			"status": t.Status, "name": t.Name, "subtasks": subs,
			"priority": t.Priority, "comments": comments,
			"assignee": first(t.Assignees),
			"tag":      first(t.Tags), "tagstyle": "Outlined", "tagsize": "Small",
			"due": dueText(t), "overdue": overdue(t),
			"progress": float64(t.Progress) / 100,
		},
	}
}

func first(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

// assigneeAvatar builds the i-th assignee avatar of a row, or nil. It is the
// one cell still built in Go: an Avatar template cannot lower the 40px floor
// NewAvatar pins, and there is no avatar-group cell for a second assignee.
func assigneeAvatar(who []string, i int) core.Widget {
	if i >= len(who) {
		return nil
	}
	a := inputs.NewAvatar("", who[i])
	a.Size = theme.Active().Tokens.Space(6)
	a.SetMinSize(a.Size, a.Size) // NewAvatar pins a 40px floor that Size alone does not lower
	return a
}

// dueText is the due date as "Jan 2", empty for none.
func dueText(t task) string {
	d, err := time.Parse("2006-01-02", t.Due)
	if err != nil {
		return t.Due
	}
	return strings.TrimSpace(d.Format("Jan 2"))
}

// overdue is "overdue" for an open task past its due date, "" otherwise; the
// Overdue column maps the value to a red icon.
func overdue(t task) string {
	d, err := time.Parse("2006-01-02", t.Due)
	if err == nil && d.Before(today) && t.Status != "Done" {
		return "overdue"
	}
	return ""
}

// workspace is one sidebar row: a space, folder or list.
type workspace struct {
	ID    string
	Name  string
	Icon  string
	Dot   string // colour key the dot column maps to a token
	Count string
	Kids  []workspace
}

var sampleWorkspace = []workspace{
	{"sp-product", "Product", "corporate_fare", "violet", "", []workspace{
		{"fo-q4", "Q4 Launch", "folder", "violet", "", []workspace{
			{"li-sprint24", "Sprint 24", "format_list_bulleted", "violet", "31", nil},
			{"li-backlog", "Backlog", "format_list_bulleted", "grey", "58", nil},
			{"li-bugs", "Bug triage", "format_list_bulleted", "red", "12", nil},
		}},
		{"fo-platform", "Platform", "folder", "teal", "", []workspace{
			{"li-api", "Public API", "format_list_bulleted", "teal", "17", nil},
			{"li-infra", "Infrastructure", "format_list_bulleted", "teal", "9", nil},
		}},
		{"li-roadmap", "Roadmap", "format_list_bulleted", "amber", "6", nil},
	}},
	{"sp-marketing", "Marketing", "corporate_fare", "pink", "", []workspace{
		{"li-campaigns", "Campaigns", "format_list_bulleted", "pink", "14", nil},
		{"li-content", "Content calendar", "format_list_bulleted", "pink", "22", nil},
	}},
	{"sp-ops", "Operations", "corporate_fare", "green", "", []workspace{
		{"li-hiring", "Hiring", "format_list_bulleted", "green", "8", nil},
		{"li-vendors", "Vendors", "format_list_bulleted", "green", "5", nil},
	}},
}

// WorkspaceSource is the sidebar tree's "Function Call" source.
func (p *Tasklist) WorkspaceSource() inputs.DataSource {
	return &inputs.SliceSource[workspace]{
		Items: sampleWorkspace,
		Key:   func(w workspace) inputs.RowKey { return inputs.RowKey(w.ID) },
		Kids:  func(w workspace) []workspace { return w.Kids },
		Row: func(w workspace) inputs.Row {
			return inputs.Row{
				Key:     inputs.RowKey(w.ID),
				Label:   w.Name,
				HasKids: len(w.Kids) > 0,
				Icon:    w.Icon,
				Texts:   []string{w.Name, w.Dot, w.Count},
				Record:  map[string]any{"dot": w.Dot, "name": w.Name, "count": w.Count},
			}
		},
	}
}

// groupIDs are the four group trees, in display order.
var groupIDs = []string{"tasklist-todo-tree", "tasklist-progress-tree", "tasklist-review-tree", "tasklist-done-tree"}

// groups returns the four group trees.
func (p *Tasklist) groups() []*inputs.Tree {
	var out []*inputs.Tree
	for _, id := range groupIDs {
		if tr, ok := core.FindByID(p, id).(*inputs.Tree); ok {
			out = append(out, tr)
		}
	}
	return out
}

// parentKeys are the task rows that carry subtasks.
var parentKeys = []string{"T-101", "T-103", "T-201", "T-202", "T-204", "T-302"}

// expandInitialRows opens the rows the first paint shows expanded: the task rows
// that carry subtasks and the sidebar's spaces and folders. A Tree has no
// catalog property for a source row's initial expansion, so it is applied here.
func (p *Tasklist) expandInitialRows() {
	p.showSubtasks(true)
	if nav, ok := core.FindByID(p, "tasklist-nav").(*inputs.Tree); ok {
		for _, k := range []string{"sp-product", "fo-q4", "fo-platform", "sp-marketing", "sp-ops"} {
			nav.ExpandKey(inputs.RowKey(k))
		}
	}
}

// refreshBulk shows the bulk-action bar while any group has selected rows.
func (p *Tasklist) refreshBulk() {
	n := 0
	for _, tr := range p.groups() {
		n += tr.SelectionCount()
	}
	if bar, ok := core.FindByID(p, "tasklist-bulk").(*inputs.Container); ok {
		bar.SetVisible(n > 0)
	}
	if l, ok := core.FindByID(p, "tasklist-bulk-count").(*inputs.Label); ok {
		l.SetText(fmt.Sprintf("%d selected", n))
	}
}

// toggleGroup collapses or expands one status group's tree.
func (p *Tasklist) toggleGroup(treeID string) {
	if tr, ok := core.FindByID(p, treeID).(*inputs.Tree); ok {
		tr.SetVisible(!tr.IsVisible())
	}
}

// addTask appends a "New task" row to a group's source; the user then renames
// it with the tree's own inline edit.
func (p *Tasklist) addTask(treeID, status string) {
	tr, ok := core.FindByID(p, treeID).(*inputs.Tree)
	if !ok {
		return
	}
	src, ok := tr.Source().(*inputs.SliceSource[task])
	if !ok {
		return
	}
	p.newTasks++
	src.Append(task{ID: fmt.Sprintf("T-new-%d", p.newTasks), Name: "New task", Status: status, Priority: "none", Tags: []string{"new"}})
}

// addColumn is the "+" in a group's header row: it appends an empty custom
// field column to that group's tree.
func (p *Tasklist) addColumn(treeID string) {
	if tr, ok := core.FindByID(p, treeID).(*inputs.Tree); ok {
		tr.AddColumn(inputs.TreeColumn{Title: "Field"})
	}
}

// clearSelection drops the selection in every group.
func (p *Tasklist) clearSelection() {
	for _, tr := range p.groups() {
		tr.ClearSelection()
	}
}

// deleteSelected removes the selected top-level rows from every group's source.
// (The Tree's own DeleteSelected needs a Deletable tree and a row mutator, which
// a slice source is not.)
func (p *Tasklist) deleteSelected() {
	for _, tr := range p.groups() {
		src, ok := tr.Source().(*inputs.SliceSource[task])
		if !ok {
			continue
		}
		for _, n := range tr.SelectedNodes() {
			src.Remove(tr.RowKeyOf(n))
		}
	}
}

// toggleSidebar hides or shows the workspace sidebar; the collapse button in
// its header and the "show sidebar" button in the page header both call it.
func (p *Tasklist) toggleSidebar() {
	side, ok := core.FindByID(p, "tasklist-sidebar").(*inputs.Container)
	if !ok {
		return
	}
	side.SetVisible(!side.IsVisible())
	if open, ok := core.FindByID(p, "tasklist-sidebar-open").(*inputs.Button); ok {
		open.SetVisible(!side.IsVisible())
	}
}

// searchWorkspace narrows the sidebar to the spaces, folders and lists whose
// name contains text.
func (p *Tasklist) searchWorkspace(text string) {
	if nav, ok := core.FindByID(p, "tasklist-nav").(*inputs.Tree); ok {
		const nameCol = 0
		nav.SetColumnFilter(nameCol, inputs.ColumnFilter{Op: inputs.FilterContains, Value: text})
	}
}

// searchTasks narrows every group to the tasks whose name contains text.
func (p *Tasklist) searchTasks(text string) {
	const nameCol = 0
	for _, tr := range p.groups() {
		tr.SetColumnFilter(nameCol, inputs.ColumnFilter{Op: inputs.FilterContains, Value: text})
	}
}

// toggleSubtasks follows the Subtasks toggle: checked shows the subtask rows,
// unchecked folds them away.
func (p *Tasklist) toggleSubtasks() {
	if b, ok := core.FindByID(p, "tasklist-subtasks").(*inputs.Button); ok {
		p.showSubtasks(b.Checked())
	}
}

// showSubtasks expands or collapses every task row that carries subtasks.
func (p *Tasklist) showSubtasks(on bool) {
	for _, tr := range p.groups() {
		if on {
			for _, k := range parentKeys {
				tr.ExpandKey(inputs.RowKey(k))
			}
			continue
		}
		for _, n := range slices.Clone(tr.VisibleNodes()) {
			if n.Expanded {
				tr.ToggleExpand(n)
			}
		}
	}
}

// toggleMine follows the Me toggle: checked narrows every group to the tasks
// assigned first to the signed-in person (DW), unchecked shows everyone's.
func (p *Tasklist) toggleMine() {
	b, ok := core.FindByID(p, "tasklist-me").(*inputs.Button)
	if !ok {
		return
	}
	const assigneeCol = 3
	f := inputs.ColumnFilter{Op: inputs.FilterEquals, Value: "DW"}
	if !b.Checked() {
		f.Value = ""
	}
	for _, tr := range p.groups() {
		tr.SetColumnFilter(assigneeCol, f)
	}
}
