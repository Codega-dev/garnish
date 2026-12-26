package pages

import (
	"context"
	"fmt"

	"example.com/garnish/app/access"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// AccessPeople is the people-of-a-group composite on the Access page: a
// Tree with "Members here" followed by "Reach this group from above" when
// anyone holds a role above the selected group. Each row is a member with
// the role chip and where the membership came from; a hand-added member
// here can be removed after confirmation, a connection-managed member
// shows a lock instead, and a member reaching from above has no action.
//
// **invariant:** a removal only lands after confirmation and a successful
// delete; a refusal reaches the page alert and leaves the rows untouched.
type AccessPeople struct {
	*core.BaseWidget

	tree         *inputs.Tree
	peopleSrc    *inputs.SliceSource[peopleRow]
	confirm      *dialogs.Dialog
	confirmMsg   *inputs.Label
	addDialog    *dialogs.Dialog
	addBody      *AccessAddPeople
	personDialog *dialogs.Dialog
	personBody   *AccessPerson

	// onError reports a load or removal failure (the page shows it on its
	// alert strip).
	onError func(string)

	client     func() (*access.Client, error)
	groupID    string
	groups     []access.Group
	members    []access.Member
	hasFixed   bool
	fixedGroup []access.Group
	fixedMem   []access.Member
	pending    access.Member
}

// cellBox is a cell's small composed row/column: it lays out its fixed
// children with the supplied layout, reports them for hit-testing, and
// draws them. Its children are parented directly, without an AddChild
// call, since a cell's widgets are built from data at run time.
type cellBox struct {
	*core.BaseWidget
	kids []core.Widget
	lay  core.Layout
}

func newCellBox(id string, lay core.Layout, kids ...core.Widget) *cellBox {
	b := &cellBox{BaseWidget: core.NewBaseWidget(id), kids: kids, lay: lay}
	b.SetSelf(b)
	for _, k := range kids {
		k.SetParent(b)
	}
	return b
}

func (b *cellBox) Children() []core.Widget { return b.kids }

func (b *cellBox) Measure(c render.Constraints) render.Size { return b.lay.Measure(b.kids, c) }

func (b *cellBox) Layout(r render.Rect) {
	b.SetBounds(r)
	b.lay.Arrange(b.kids, r)
}

func (b *cellBox) Draw(s canvas.Surface) {
	core.DrawChildrenClipped(s, b.Bounds(), b.kids)
}

// peopleRow is one stamped row in the people tree: a section subheader, the
// empty-group message, or a member. The key is assigned at render time so
// rows stay unique even when the same user appears in both sections.
type peopleRow struct {
	key       string
	label     string
	detail    string
	subheader bool
	disabled  bool
	noDelete  bool
	member    access.Member
	hasMember bool
	here      bool
}

func (r peopleRow) row() inputs.Row {
	row := inputs.Row{
		Key:       inputs.RowKey(r.key),
		Label:     r.label,
		Detail:    r.detail,
		Subheader: r.subheader,
		Disabled:  r.disabled,
		NoDelete:  r.noDelete,
	}
	if r.hasMember {
		row.Record = map[string]any{"member": r.member, "here": r.here}
	}
	return row
}

// NewAccessPeople builds the people composite and installs its cell renderer.
func NewAccessPeople() *AccessPeople {
	p := &AccessPeople{BaseWidget: core.NewBaseWidget("access-people")}
	p.Build()
	p.tree, _ = core.FindByID(p, "people-tree").(*inputs.Tree)
	if p.tree != nil {
		p.tree.CellFor = p.cellFor
		p.peopleSrc = &inputs.SliceSource[peopleRow]{
			Key: func(r peopleRow) inputs.RowKey { return inputs.RowKey(r.key) },
			Row: func(r peopleRow) inputs.Row { return r.row() },
		}
		p.tree.SetSource(p.peopleSrc)
	}
	p.confirm, _ = core.FindByID(p, "people-remove-confirm").(*dialogs.Dialog)
	p.confirmMsg, _ = core.FindByID(p, "people-remove-confirm-msg").(*inputs.Label)
	p.addDialog, _ = core.FindByID(p, "people-add-dialog").(*dialogs.Dialog)
	p.addBody, _ = core.FindByID(p, "access-add-people").(*AccessAddPeople)
	p.personDialog, _ = core.FindByID(p, "people-person-dialog").(*dialogs.Dialog)
	p.personBody, _ = core.FindByID(p, "access-person").(*AccessPerson)
	p.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	return p
}

// setGroups supplies the loaded group list (the Access page already read it
// for its tree), so ShowGroup only has to fetch memberships.
func (p *AccessPeople) setGroups(groups []access.Group) {
	p.groups = append([]access.Group(nil), groups...)
}

// setData fixes the groups and members for a test or a staged preview;
// ShowGroup then renders from this data instead of talking to the server.
func (p *AccessPeople) setData(groups []access.Group, members []access.Member) {
	p.hasFixed = true
	p.fixedGroup = append([]access.Group(nil), groups...)
	p.fixedMem = append([]access.Member(nil), members...)
}

// ShowGroup loads and shows the people relevant to one selected group.
func (p *AccessPeople) ShowGroup(groupID string) {
	p.groupID = groupID
	if p.hasFixed {
		p.render(p.fixedGroup, p.fixedMem)
		return
	}
	client, err := p.client()
	if err != nil {
		p.fail(err.Error())
		return
	}
	if len(p.groups) == 0 {
		go func() {
			groups, err := client.ListGroups(context.Background())
			if err != nil {
				p.fail(err.Error())
				return
			}
			if p.groupID != groupID {
				return
			}
			p.groups = groups
			p.loadMembers(client, groups, groupID)
		}()
		return
	}
	p.loadMembers(client, p.groups, groupID)
}

func (p *AccessPeople) loadMembers(client *access.Client, groups []access.Group, groupID string) {
	ids := []string{groupID}
	for _, g := range access.Ancestors(groups, groupID) {
		ids = append(ids, g.ID)
	}
	go func() {
		members, err := client.ListMemberships(context.Background(), ids)
		if err != nil {
			p.fail(err.Error())
			return
		}
		if p.groupID != groupID {
			return
		}
		p.render(groups, members)
	}()
}

func (p *AccessPeople) render(groups []access.Group, members []access.Member) {
	if p.tree == nil || p.peopleSrc == nil {
		return
	}
	p.groups = groups
	p.members = members
	here, above := access.Split(members, groups, p.groupID)
	rows := make([]peopleRow, 0, len(here)+len(above)+2)
	key := func() string {
		k := fmt.Sprintf("row-%d", len(rows))
		return k
	}
	rows = append(rows, peopleRow{key: key(), label: fmt.Sprintf("Members here (%d)", len(here)), subheader: true})
	if len(here) == 0 {
		rows = append(rows, peopleRow{key: key(), label: "Nobody holds a role here yet.", disabled: true, noDelete: true})
	} else {
		for _, m := range here {
			rows = append(rows, peopleRow{key: key(), label: displayName(m), detail: memberDetail(m), noDelete: true, member: m, hasMember: true, here: true})
		}
	}
	if len(above) > 0 {
		rows = append(rows, peopleRow{key: key(), label: fmt.Sprintf("Reach this group from above (%d)", len(above)), subheader: true})
		for _, m := range above {
			rows = append(rows, peopleRow{key: key(), label: displayName(m), detail: memberDetail(m), noDelete: true, member: m, hasMember: true, here: false})
		}
	}
	p.peopleSrc.Items = rows
	p.peopleSrc.Reload()
}

func displayName(m access.Member) string {
	if m.Name != "" {
		return m.Name
	}
	if m.Email != "" {
		return m.Email
	}
	return m.UserID
}

func memberDetail(m access.Member) string {
	if m.Kind == "service" || m.Kind == "plugin" {
		return m.Kind
	}
	return m.Email
}

func (p *AccessPeople) onRowAction(ev inputs.RowActionEvent) {
	if ev.Row.Node == nil {
		return
	}
	m, ok := ev.Row.Node.Record["member"].(access.Member)
	if !ok {
		return
	}
	here, _ := ev.Row.Node.Record["here"].(bool)
	if !here || access.Managed(m) {
		return
	}
	p.askRemove(m)
}

func (p *AccessPeople) openPerson(m access.Member) {
	if p.personDialog == nil || p.personBody == nil {
		return
	}
	p.personDialog.Title = displayName(m)
	p.personBody.setGroups(p.allGroups())
	p.personBody.onChanged = func() { p.ShowGroup(p.groupID) }
	if p.hasFixed {
		p.personBody.setPerson(personFromMember(m))
	} else {
		p.personBody.fetchPerson(m.UserID)
	}
	p.personDialog.Show(pickerBounds(p))
}

func (p *AccessPeople) personDismissed() { p.ShowGroup(p.groupID) }

func (p *AccessPeople) closePerson() {
	if p.personDialog != nil {
		p.personDialog.Close()
	}
	p.ShowGroup(p.groupID)
}

func personFromMember(m access.Member) access.Person {
	return access.Person{
		ID: m.UserID, Name: m.Name, Email: m.Email, Kind: m.Kind, Disabled: m.Disabled,
		Memberships: []access.Member{m}, IdentitiesAvailable: false, KeysAvailable: false, GrantsAvailable: false,
	}
}

func (p *AccessPeople) groupNameFor(id string) string {
	for _, g := range p.groups {
		if g.ID == id {
			return g.Name
		}
	}
	for _, g := range p.fixedGroup {
		if g.ID == id {
			return g.Name
		}
	}
	return ""
}

func (p *AccessPeople) askRemove(m access.Member) {
	p.pending = m
	groupName := p.groupNameFor(m.GroupID)
	if groupName == "" {
		groupName = m.GroupName
	}
	msg := fmt.Sprintf("Remove %s from %s in %s? Their open sessions end and they sign in again.",
		m.RoleName, displayName(m), groupName)
	if p.confirmMsg != nil {
		p.confirmMsg.SetText(msg)
	}
	if p.confirm != nil {
		p.confirm.Show(pickerBounds(p))
	}
}

func (p *AccessPeople) cancelRemove() {
	p.pending = access.Member{}
	if p.confirm != nil {
		p.confirm.Close()
	}
}

func (p *AccessPeople) confirmRemove() {
	m := p.pending
	p.pending = access.Member{}
	if p.confirm != nil {
		p.confirm.Close()
	}
	if m.MembershipID == "" {
		return
	}
	if p.hasFixed {
		out := make([]access.Member, 0, len(p.fixedMem))
		for _, x := range p.fixedMem {
			if x.MembershipID != m.MembershipID {
				out = append(out, x)
			}
		}
		p.fixedMem = out
		p.render(p.fixedGroup, p.fixedMem)
		return
	}
	client, err := p.client()
	if err != nil {
		p.fail(err.Error())
		return
	}
	groupID := p.groupID
	go func() {
		if err := client.DeleteMembership(context.Background(), m.MembershipID); err != nil {
			p.fail(err.Error())
			return
		}
		p.ShowGroup(groupID)
	}()
}

func (p *AccessPeople) allGroups() []access.Group {
	if len(p.groups) > 0 {
		return p.groups
	}
	return p.fixedGroup
}

func (p *AccessPeople) groupByID(id string) (access.Group, bool) {
	for _, g := range p.allGroups() {
		if g.ID == id {
			return g, true
		}
	}
	return access.Group{}, false
}

func (p *AccessPeople) openAdd() {
	if p.addDialog == nil || p.addBody == nil {
		return
	}
	group, ok := p.groupByID(p.groupID)
	if !ok {
		return
	}
	groups := p.allGroups()
	path := accessTitle(groups, group.ID)
	if path == "" {
		path = group.Name
	}
	if path == "" {
		path = group.Path
	}
	p.addDialog.Title = "Add people to " + path
	if p.hasFixed {
		p.addBody.openFixed(group, groups, nil)
	} else {
		p.addBody.open(group, groups)
	}
	p.addDialog.Show(pickerBounds(p))
}

func (p *AccessPeople) cancelAdd() {
	if p.addDialog != nil {
		p.addDialog.Close()
	}
	if p.addBody != nil {
		p.addBody.setStatus("")
	}
}

func (p *AccessPeople) confirmAdd() {
	if p.addBody == nil {
		return
	}
	groupID, roleID, entries, reason := p.addBody.prepareAdd()
	if reason != "" {
		p.addBody.setStatus(reason)
		return
	}
	p.addBody.setStatus("")
	if p.hasFixed {
		if p.addBody.addFn == nil {
			p.closeAdd()
			p.render(p.fixedGroup, p.fixedMem)
			return
		}
		// Route through the injectable add function so page tests can
		// observe the call; never skip it.
		res, err := p.addBody.addFn(context.Background(), groupID, roleID, entries, false)
		if err != nil {
			p.addBody.setStatus(err.Error())
			return
		}
		if !res.Written {
			return
		}
		p.closeAdd()
		p.render(p.fixedGroup, p.fixedMem)
		return
	}
	client, err := p.client()
	if err != nil {
		p.addBody.setStatus(err.Error())
		return
	}
	body := p.addBody
	go func() {
		res, err := client.AddPeople(context.Background(), groupID, roleID, entries, false)
		if err != nil {
			body.setStatus(err.Error())
			return
		}
		if !res.Written {
			return
		}
		p.closeAdd()
		p.ShowGroup(groupID)
	}()
}

func (p *AccessPeople) closeAdd() {
	if p.addDialog != nil {
		p.addDialog.Close()
	}
	if p.addBody != nil {
		p.addBody.setStatus("")
	}
}

func (p *AccessPeople) fail(msg string) {
	if p.onError != nil {
		p.onError(msg)
	}
}
