package adminsettings

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// Members is the members page: a searchable, role- and status-filtered,
// paginated members table with a bulk action bar, an invite dialog, an empty
// state and a toast. Its child tree is declared in members.glimmer.go; its rows
// come from MembersSource.
//
// **invariant:** NewMembers always returns a fully built page — Build (which
// binds data) has run, so a caller never sees an empty tree.
// **invariant:** query, roleFilter and statusFilter are the only filter state;
// MembersSource always applies all three, so the table never shows a row the
// filters hide.
type Members struct {
	*core.BaseWidget

	rows         []member
	query        string
	roleFilter   string
	statusFilter string
}

// NewMembers builds the page. Nullary, so the designer canvas can construct it.
func NewMembers() *Members {
	m := &Members{
		BaseWidget: core.NewBaseWidget("members"),
		rows:       append([]member(nil), sampleMembers...),
	}
	m.Build()
	m.wire()
	return m
}

// member is one sample directory entry.
type member struct {
	ID, Name, Email, Role, Status string
	TwoFA                         bool
	LastActive                    string
	Teams                         []string
}

// allRoles and allStatuses are the filter combos' "no filter" choices.
const (
	allRoles    = "All roles"
	allStatuses = "All statuses"
)

// roleCol is the index of the Role column in Build's SetColumns, the one the
// in-cell dropdown edits.
const roleCol = 2

// roleOptions is the role vocabulary the inline role dropdown offers.
var roleOptions = []inputs.ComboOption{
	{Value: "Owner", Label: "Owner"}, {Value: "Admin", Label: "Admin"}, {Value: "Member", Label: "Member"},
	{Value: "Billing manager", Label: "Billing manager"}, {Value: "Viewer", Label: "Viewer"},
}

var sampleMembers = []member{
	{"u01", "Maya Okafor", "maya.okafor@northwind.test", "Owner", "Active", true, "2 min ago", []string{"Leadership", "Engineering"}},
	{"u02", "Liam Brandt", "liam.brandt@northwind.test", "Admin", "Active", true, "14 min ago", []string{"Engineering", "Platform", "Security", "On-call"}},
	{"u03", "Sofia Alvarez", "sofia.alvarez@northwind.test", "Member", "Active", true, "1 hour ago", []string{"Design"}},
	{"u04", "Noah Petrov", "noah.petrov@northwind.test", "Member", "Active", false, "3 hours ago", []string{"Engineering", "Mobile"}},
	{"u05", "Aiko Tanaka", "aiko.tanaka@northwind.test", "Billing manager", "Active", true, "Yesterday", []string{"Finance"}},
	{"u06", "Dev Patel", "dev.patel@northwind.test", "Member", "Invited", false, "Never", []string{"Engineering"}},
	{"u07", "Hannah Weiss", "hannah.weiss@northwind.test", "Viewer", "Active", false, "2 days ago", []string{"Support", "Success"}},
	{"u08", "Omar Haddad", "omar.haddad@northwind.test", "Admin", "Active", true, "5 hours ago", []string{"Platform", "Security", "Engineering", "On-call", "Data"}},
	{"u09", "Priya Raman", "priya.raman@northwind.test", "Member", "Suspended", false, "3 weeks ago", []string{"Data"}},
	{"u10", "Jonas Lindqvist", "jonas.lindqvist@northwind.test", "Member", "Active", true, "Today", []string{"Design", "Marketing"}},
	{"u11", "Chloe Martin", "chloe.martin@northwind.test", "Member", "Active", true, "4 days ago", []string{"Marketing"}},
	{"u12", "Tomas Novak", "tomas.novak@northwind.test", "Viewer", "Invited", false, "Never", nil},
	{"u13", "Grace Mensah", "grace.mensah@northwind.test", "Member", "Active", true, "6 hours ago", []string{"Support"}},
	{"u14", "Ethan Cole", "ethan.cole@northwind.test", "Member", "Active", false, "1 week ago", []string{"Engineering", "Platform"}},
	{"u15", "Yuki Sato", "yuki.sato@northwind.test", "Admin", "Active", true, "Yesterday", []string{"Engineering", "Security", "Data", "Mobile"}},
	{"u16", "Amara Diallo", "amara.diallo@northwind.test", "Member", "Active", true, "2 hours ago", []string{"Success"}},
	{"u17", "Lucas Ferreira", "lucas.ferreira@northwind.test", "Member", "Suspended", false, "2 months ago", []string{"Sales"}},
	{"u18", "Ingrid Solberg", "ingrid.solberg@northwind.test", "Billing manager", "Active", true, "3 days ago", []string{"Finance", "Leadership"}},
	{"u19", "Rafael Moreno", "rafael.moreno@northwind.test", "Member", "Active", false, "Today", []string{"Sales", "Success"}},
	{"u20", "Zara Khan", "zara.khan@northwind.test", "Viewer", "Active", false, "5 days ago", []string{"Marketing"}},
	{"u21", "Felix Bauer", "felix.bauer@northwind.test", "Member", "Invited", false, "Never", []string{"Engineering"}},
	{"u22", "Nia Johnson", "nia.johnson@northwind.test", "Member", "Active", true, "8 hours ago", []string{"Design", "Engineering"}},
	{"u23", "Mateo Rossi", "mateo.rossi@northwind.test", "Member", "Active", true, "Yesterday", []string{"Platform"}},
	{"u24", "Leila Farouk", "leila.farouk@northwind.test", "Admin", "Active", true, "30 min ago", []string{"Leadership", "Platform", "Security"}},
	{"u25", "Oscar Lindgren", "oscar.lindgren@northwind.test", "Member", "Active", false, "2 weeks ago", []string{"Sales"}},
	{"u26", "Beatrice Okoye", "beatrice.okoye@northwind.test", "Member", "Active", true, "Today", []string{"Support", "Success", "Sales"}},
	{"u27", "Henrik Dahl", "henrik.dahl@northwind.test", "Viewer", "Active", false, "6 days ago", []string{"Finance"}},
	{"u28", "Sana Qureshi", "sana.qureshi@northwind.test", "Member", "Active", true, "3 hours ago", []string{"Data", "Engineering"}},
	{"u29", "Victor Lam", "victor.lam@northwind.test", "Member", "Suspended", false, "5 weeks ago", []string{"Mobile"}},
	{"u30", "Elena Popescu", "elena.popescu@northwind.test", "Member", "Active", true, "Yesterday", []string{"Design"}},
	{"u31", "Kwame Asante", "kwame.asante@northwind.test", "Member", "Active", false, "4 hours ago", []string{"Engineering", "On-call"}},
	{"u32", "Ruth Gallagher", "ruth.gallagher@northwind.test", "Viewer", "Invited", false, "Never", []string{"Support"}},
}

// statusTone maps a status to the Chip colour role its cell uses.
func statusTone(status string) string {
	switch status {
	case "Active":
		return "Success"
	case "Invited":
		return "Warning"
	default:
		return "Error"
	}
}

// teamsSummary is the overflow chip text: the first team plus a +N count.
func teamsSummary(teams []string) string {
	switch len(teams) {
	case 0:
		return "No teams"
	case 1:
		return teams[0]
	default:
		return fmt.Sprintf("%s +%d", teams[0], len(teams)-1)
	}
}

// matches reports whether m passes the page's three filters.
func (p *Members) matches(m member) bool {
	if q := strings.ToLower(strings.TrimSpace(p.query)); q != "" {
		if !strings.Contains(strings.ToLower(m.Name), q) && !strings.Contains(strings.ToLower(m.Email), q) {
			return false
		}
	}
	if p.roleFilter != "" && m.Role != p.roleFilter {
		return false
	}
	if p.statusFilter != "" && m.Status != p.statusFilter {
		return false
	}
	return true
}

// filtered returns the rows that pass the filters, in directory order.
func (p *Members) filtered() []member {
	var out []member
	for _, m := range p.rows {
		if p.matches(m) {
			out = append(out, m)
		}
	}
	return out
}

// MembersSourceColumns is the design-time column menu the binding wizard
// offers for MembersSource.
func (p *Members) MembersSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Member", Field: "name"},
		{Title: "Email", Field: "email"},
		{Title: "Role", Field: "role"},
		{Title: "Status", Field: "status"},
		{Title: "2FA", Field: "twofa"},
		{Title: "Last active", Field: "lastActive"},
		{Title: "Teams", Field: "teams"},
	}
}

// MembersSource is the "Function Call" source the members table binds to. It
// returns nil Columns so the table keeps the columns Build() authors.
func (p *Members) MembersSource() inputs.DataSource {
	twofa := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	return &inputs.SliceSource[member]{
		Items: p.filtered(),
		Key:   func(m member) inputs.RowKey { return inputs.RowKey(m.ID) },
		Row: func(m member) inputs.Row {
			return inputs.Row{
				Key:   inputs.RowKey(m.ID),
				Label: m.Name,
				Icon:  "account_circle",
				Texts: []string{m.Name, m.Email, m.Role, m.Status, twofa(m.TwoFA), m.LastActive, teamsSummary(m.Teams)},
				Record: map[string]any{
					"id": m.ID, "name": m.Name, "email": m.Email, "role": m.Role,
					"status": m.Status, "statusTone": statusTone(m.Status),
					"twofa": twofa(m.TwoFA), "lastActive": m.LastActive, "teams": teamsSummary(m.Teams),
				},
			}
		},
	}
}

func (p *Members) tree() *inputs.Tree {
	t, _ := core.FindByID(p, "members-table").(*inputs.Tree)
	return t
}

func (p *Members) label(id string) *inputs.Label {
	l, _ := core.FindByID(p, id).(*inputs.Label)
	return l
}

// refresh re-binds the table to the filtered rows and swaps the table for the
// empty state when nothing matches.
func (p *Members) refresh() {
	t := p.tree()
	if t == nil {
		return
	}
	t.SetSource(p.MembersSource())
	n := len(p.filtered())
	if empty := core.FindByID(p, "members-empty"); empty != nil {
		empty.Base().SetVisible(n == 0)
	}
	t.SetVisible(n != 0)
	if pg := core.FindByID(p, "members-pager"); pg != nil {
		pg.Base().SetVisible(n != 0)
	}
	if l := p.label("members-count"); l != nil {
		l.SetText(fmt.Sprintf("%d of %d members", n, len(p.rows)))
	}
	p.Repaint()
}

// memberCellTemplates are the widget cells a column draws, keyed by column
// field. The designer's reader does not model a CellTemplate inside Build's
// SetColumns literal (it rejects the whole literal), so Build declares plain
// columns and wire puts these on top of them.
var memberCellTemplates = map[string]*inputs.CellTemplate{
	"status": {Widget: "Chip", Props: map[string]string{"Color": "statusTone", "Label": "status"}},
}

// invitePicks are the role choices the invite dialog offers: the stored value,
// the label and the one-line explanation. ComboOption.Detail has no statement
// form in Build, so the options are set here.
var invitePicks = []inputs.ComboOption{
	{Value: "admin", Label: "Admin", Detail: "Manage members, teams, billing and settings"},
	{Value: "member", Label: "Member", Detail: "Create and edit in every team they belong to"},
	{Value: "billing", Label: "Billing manager", Detail: "See invoices and update payment methods only"},
	{Value: "viewer", Label: "Viewer", Detail: "Read-only access to shared projects"},
}

// wire attaches what has no statement form in Build: the chip cells, the
// table's mutator and in-cell dropdown hook, the invite dialog's role options
// and the email validator. Every signal subscription is in Build's Wires.
func (p *Members) wire() {
	if t := p.tree(); t != nil {
		cols := t.Columns()
		for i := range cols {
			cols[i].CellTemplate = memberCellTemplates[cols[i].Field]
		}
		t.SetColumns(cols)
		t.Mutator = memberMutator{p}
		t.Designer.CellDropdownFor = func(node *inputs.TreeNode, col int) *inputs.CellDropdown {
			if col != roleCol || node == nil || node.Record == nil {
				return nil
			}
			role, _ := node.Record["role"].(string)
			return &inputs.CellDropdown{Options: roleOptions, Value: role}
		}
	}
	if cb, ok := core.FindByID(p, "members-invite-role").(*inputs.ComboBox); ok {
		cb.SetOptionPairs(invitePicks)
		cb.SetValue("member")
	}
	if ci, ok := core.FindByID(p, "members-invite-emails").(*inputs.ChipInput); ok {
		ci.SetValidator(validEmail)
	}
}

// validEmail is the invite field's validator: one address, no spaces or commas.
func validEmail(s string) error {
	if i := strings.Index(s, "@"); i < 1 || !strings.Contains(s[i:], ".") || strings.ContainsAny(s, " ,") {
		return fmt.Errorf("%q is not a valid email address", s)
	}
	return nil
}

// toast posts a transient confirmation.
func (p *Members) toast(msg string) {
	if n, ok := core.FindByID(p, "members-toasts").(*inputs.NotificationList); ok {
		n.ShowSuccess(msg)
	}
}

func (p *Members) onSearch(s string) { p.query = s; p.refresh() }

func (p *Members) onRoleFilter(ev inputs.ComboChangeEvent) {
	p.roleFilter = ev.Value
	if ev.Value == allRoles {
		p.roleFilter = ""
	}
	p.refresh()
}

func (p *Members) onStatusFilter(ev inputs.ComboChangeEvent) {
	p.statusFilter = ev.Value
	if ev.Value == allStatuses {
		p.statusFilter = ""
	}
	p.refresh()
}

// clearFilters resets the three filters and their controls.
func (p *Members) clearFilters() {
	p.query, p.roleFilter, p.statusFilter = "", "", ""
	if s, ok := core.FindByID(p, "members-search").(*inputs.TextInput); ok {
		s.SetText("")
	}
	if cb, ok := core.FindByID(p, "members-role-filter").(*inputs.ComboBox); ok {
		cb.SetValue(allRoles)
	}
	if cb, ok := core.FindByID(p, "members-status-filter").(*inputs.ComboBox); ok {
		cb.SetValue(allStatuses)
	}
	p.refresh()
}

// onSelectionCount shows the bulk bar while rows are selected.
func (p *Members) onSelectionCount(n int) {
	if bar := core.FindByID(p, "members-bulk"); bar != nil {
		bar.Base().SetVisible(n > 0)
	}
	if l := p.label("members-bulk-count"); l != nil {
		l.SetText(fmt.Sprintf("%d selected", n))
	}
	p.Repaint()
}

// selectedIDs are the ids of the checked rows.
func (p *Members) selectedIDs() []string {
	t := p.tree()
	if t == nil {
		return nil
	}
	var ids []string
	for _, n := range t.SelectedNodes() {
		ids = append(ids, string(t.RowKeyOf(n)))
	}
	return ids
}

func (p *Members) suspendSelected() { p.suspend(p.selectedIDs()) }
func (p *Members) removeSelected()  { p.remove(p.selectedIDs()) }

// suspend marks the members with the given ids Suspended and says how many.
func (p *Members) suspend(ids []string) {
	n := 0
	for i := range p.rows {
		for _, id := range ids {
			if p.rows[i].ID == id && p.rows[i].Status != "Suspended" {
				p.rows[i].Status = "Suspended"
				n++
			}
		}
	}
	p.afterBulk(n, "suspended")
}

// remove drops the members with the given ids from the directory.
func (p *Members) remove(ids []string) {
	keep := p.rows[:0:0]
	n := 0
	for _, m := range p.rows {
		gone := false
		for _, id := range ids {
			gone = gone || m.ID == id
		}
		if gone {
			n++
			continue
		}
		keep = append(keep, m)
	}
	p.rows = keep
	p.afterBulk(n, "removed")
}

// afterBulk reloads the table, clears the selection bar and confirms.
func (p *Members) afterBulk(n int, did string) {
	p.refresh()
	p.onSelectionCount(0)
	switch {
	case n == 0:
		return
	case n == 1:
		p.toast("1 member was " + did)
	default:
		p.toast(fmt.Sprintf("%d members were %s", n, did))
	}
}

// onPageSize sets the table's rows per page and reopens page 1.
func (p *Members) onPageSize(ev inputs.ComboChangeEvent) {
	n, err := strconv.Atoi(ev.Value)
	if err != nil || n <= 0 {
		return
	}
	if t := p.tree(); t != nil {
		t.PageLimit = n
		t.SetPagination(inputs.PaginationFooter)
	}
}

func (p *Members) openInvite() {
	if d, ok := core.FindByID(p, "members-invite-dialog").(*dialogs.Dialog); ok {
		d.OpenIn(p)
	}
}

func (p *Members) closeInvite() {
	if d, ok := core.FindByID(p, "members-invite-dialog").(*dialogs.Dialog); ok {
		d.Close()
	}
}

// sendInvite adds one Invited member per valid address, in the chosen role.
func (p *Members) sendInvite() {
	var emails []string
	if ci, ok := core.FindByID(p, "members-invite-emails").(*inputs.ChipInput); ok {
		emails = ci.Values()
	}
	role := "Member"
	if cb, ok := core.FindByID(p, "members-invite-role").(*inputs.ComboBox); ok {
		for _, o := range invitePicks {
			if o.Value == cb.Value() {
				role = o.Label
			}
		}
	}
	p.closeInvite()
	if len(emails) == 0 {
		return
	}
	for _, e := range emails {
		p.rows = append(p.rows, member{ID: "i" + strconv.Itoa(len(p.rows)+1), Name: nameFromEmail(e), Email: e, Role: role, Status: "Invited", LastActive: "Never"})
	}
	p.refresh()
	p.toast(fmt.Sprintf("%d invitations sent", len(emails)))
}

// nameFromEmail turns "ana.reyes@x.test" into "Ana Reyes".
func nameFromEmail(e string) string {
	local, _, _ := strings.Cut(e, "@")
	words := strings.FieldsFunc(local, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// memberMutator commits the role dropdown's pick back to the page's rows.
type memberMutator struct{ p *Members }

func (m memberMutator) InsertRow([]string, func(bool)) {}

func (m memberMutator) DeleteRow(*inputs.TreeNode) {}

// UpdateCell changes a member's role and confirms with a toast.
func (m memberMutator) UpdateCell(node *inputs.TreeNode, col int, text string) {
	if col != roleCol || node == nil {
		return
	}
	id, _ := node.Record["id"].(string)
	for i := range m.p.rows {
		if m.p.rows[i].ID == id {
			m.p.rows[i].Role = text
			m.p.toast(m.p.rows[i].Name + " is now " + text)
		}
	}
}
