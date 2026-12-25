package pages

import (
	"context"
	"fmt"
	"strings"

	"example.com/garnish/app/access"
	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// AccessAddPeople is the body of the Add people dialog: a ChipInput for email
// addresses or @domain entries, the group's radio role list (exception roles
// left out, each role carrying a "Has deny rules" warning chip when it has
// deny rules), a "What happens" area listing the planned step lines, the
// group's reach sentence and, when the chosen role has deny rules, the
// deny-rules sentence, plus a status label.
//
// **invariant:** the plan is pure over the loaded accounts, memberships,
// rules and group list; it is recomputed whenever entries or the role change,
// and nothing is written until Apply.
type AccessAddPeople struct {
	*core.BaseWidget

	entries *inputs.ChipInput
	roles   *inputs.RadioButton
	noRoles *inputs.Label
	what    *inputs.Label
	status  *inputs.Label

	client      func() (*access.Client, error)
	rolesClient func() (*accessrequests.Client, error)

	group       access.Group
	groups      []access.Group
	roleList    []accessrequests.Role
	accounts    []access.Account
	memberships []access.Member
	rules       []access.SignupRule
	steps       []access.Step

	fixed bool
	seq   int

	accountSeq int
	entryErr   string
}

// NewAccessAddPeople builds the Add people dialog body, installs the entry
// validator (access.ParseEntry) and resolves its declared parts.
func NewAccessAddPeople() *AccessAddPeople {
	b := &AccessAddPeople{BaseWidget: core.NewBaseWidget("access-add-people")}
	b.Build()
	b.entries, _ = core.FindByID(b, "access-add-people-entries").(*inputs.ChipInput)
	b.roles, _ = core.FindByID(b, "access-add-people-roles").(*inputs.RadioButton)
	b.noRoles, _ = core.FindByID(b, "access-add-people-no-roles").(*inputs.Label)
	b.what, _ = core.FindByID(b, "access-add-people-what").(*inputs.Label)
	b.status, _ = core.FindByID(b, "access-add-people-status").(*inputs.Label)
	if b.entries != nil {
		b.entries.SetValidator(func(s string) error {
			_, err := access.ParseEntry(s)
			if err != nil {
				b.entryErr = err.Error()
			} else {
				b.entryErr = ""
			}
			return err
		})
	}
	b.client = func() (*access.Client, error) {
		cfg := appsettings.Load()
		return access.New(cfg.ServerURL, cfg.DataToken())
	}
	b.rolesClient = func() (*accessrequests.Client, error) {
		cfg := appsettings.Load()
		return accessrequests.New(cfg.ServerURL, cfg.DataToken())
	}
	return b
}

// open resets the body for one group and loads its roles, memberships and
// sign-up rules from the server.
func (b *AccessAddPeople) open(group access.Group, groups []access.Group) {
	b.fixed = false
	b.seq++
	b.accountSeq++
	b.group = group
	b.groups = append([]access.Group(nil), groups...)
	b.accounts = nil
	b.memberships = nil
	b.rules = nil
	b.steps = nil
	b.entryErr = ""
	if b.entries != nil {
		b.entries.SetValues(nil)
	}
	b.setStatus("")
	b.fillRoleList(nil)
	if b.noRoles != nil {
		b.noRoles.SetVisible(false)
	}
	b.recompute()
	b.load()
}

// openFixed resets the body for one group from already-loaded data (a test or
// staged preview). It does not talk to the server.
func (b *AccessAddPeople) openFixed(group access.Group, groups []access.Group, roles []accessrequests.Role, accounts []access.Account, memberships []access.Member, rules []access.SignupRule) {
	b.fixed = true
	b.seq++
	b.accountSeq++
	b.group = group
	b.groups = append([]access.Group(nil), groups...)
	b.accounts = append([]access.Account(nil), accounts...)
	b.memberships = append([]access.Member(nil), memberships...)
	b.rules = append([]access.SignupRule(nil), rules...)
	b.entryErr = ""
	if b.entries != nil {
		b.entries.SetValues(nil)
	}
	b.setStatus("")
	b.fillRoleList(roles)
	b.recompute()
}

func (b *AccessAddPeople) load() {
	seq := b.seq
	group := b.group
	groups := append([]access.Group(nil), b.groups...)
	go func() {
		rc, err := b.rolesClient()
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		roles, err := rc.ListRoles(context.Background(), group.ID)
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		ac, err := b.client()
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		ids := []string{group.ID}
		for _, a := range access.Ancestors(groups, group.ID) {
			ids = append(ids, a.ID)
		}
		memberships, err := ac.ListMemberships(context.Background(), ids)
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		rules, err := ac.ListSignupRules(context.Background(), ids)
		if err != nil {
			if b.seq == seq {
				b.fail(err.Error())
			}
			return
		}
		if b.seq != seq {
			return
		}
		b.memberships = memberships
		b.rules = rules
		b.fillRoleList(roles)
	}()
}

// fillRoleList replaces the role radio list: exception roles are left out, and a
// role carrying deny rules gets a "Has deny rules" warning chip in its card.
// With no roles at all the "no roles yet" line replaces the list.
func (b *AccessAddPeople) fillRoleList(roles []accessrequests.Role) {
	filtered := make([]accessrequests.Role, 0, len(roles))
	for _, r := range roles {
		if r.Exception() {
			continue
		}
		filtered = append(filtered, r)
	}
	b.roleList = filtered
	if b.roles == nil {
		b.recompute()
		return
	}
	b.roles.OptionWidgets = nil
	b.roles.Descriptions = nil
	b.roles.Trailing = nil
	b.roles.Selected = map[int]bool{}
	b.roles.SelectedIndex = -1
	if len(filtered) == 0 {
		b.roles.SetOptions([]string{})
		b.roles.SetVisible(false)
		if b.noRoles != nil {
			b.noRoles.SetVisible(true)
		}
		b.recompute()
		return
	}
	if b.noRoles != nil {
		b.noRoles.SetVisible(false)
	}
	b.roles.SetVisible(true)
	names := make([]string, len(filtered))
	for i, r := range filtered {
		names[i] = r.Name
	}
	b.roles.SetOptions(names)
	for i, r := range filtered {
		if !r.HasDeny {
			continue
		}
		chip := inputs.NewStatusChip("access-add-people-role-"+r.ID+"-deny", "Has deny rules", "", inputs.ToneWarning)
		row := newCellBox("access-add-people-role-"+r.ID+"-row",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)), chip)
		for len(b.roles.OptionWidgets) <= i {
			b.roles.OptionWidgets = append(b.roles.OptionWidgets, nil)
		}
		b.roles.OptionWidgets[i] = row
		row.SetParent(b.roles)
	}
	b.recompute()
}

func (b *AccessAddPeople) onEntriesChanged() {
	b.setStatus("")
	b.entryErr = ""
	b.recompute()
	if b.fixed {
		return
	}
	b.lookupAccounts()
}

func (b *AccessAddPeople) onRoleChanged(v inputs.RadioChangeEvent) {
	b.setStatus("")
	b.recompute()
}

func (b *AccessAddPeople) lookupAccounts() {
	entries, _ := b.parsedEntries()
	seen := map[string]bool{}
	var addrs []string
	for _, e := range entries {
		if e.IsDomain() || seen[e.Address] {
			continue
		}
		seen[e.Address] = true
		addrs = append(addrs, e.Address)
	}
	b.accountSeq++
	seq := b.accountSeq
	if len(addrs) == 0 {
		b.accounts = nil
		b.recompute()
		return
	}
	go func() {
		client, err := b.client()
		if err != nil {
			b.fail(err.Error())
			return
		}
		accounts, err := client.FindAccounts(context.Background(), addrs)
		if err != nil {
			b.fail(err.Error())
			return
		}
		if b.accountSeq != seq {
			return
		}
		b.accounts = accounts
		b.recompute()
	}()
}

func (b *AccessAddPeople) parsedEntries() ([]access.Entry, error) {
	if b.entries == nil {
		return nil, nil
	}
	values := b.entries.Values()
	out := make([]access.Entry, 0, len(values))
	for _, v := range values {
		e, err := access.ParseEntry(v)
		if err != nil {
			return out, err
		}
		out = append(out, e)
	}
	return out, nil
}

func (b *AccessAddPeople) selectedRole() *accessrequests.Role {
	if b.roles == nil {
		return nil
	}
	i := b.roles.SelectedIndex
	if i < 0 || i >= len(b.roleList) {
		return nil
	}
	r := b.roleList[i]
	return &r
}

func (b *AccessAddPeople) recompute() {
	entries, _ := b.parsedEntries()
	role := b.selectedRole()
	var steps []access.Step
	if role != nil {
		steps = access.PlanAdd(access.PlanInput{
			Entries:     entries,
			Group:       b.group,
			RoleID:      role.ID,
			RoleName:    role.Name,
			Accounts:    b.accounts,
			Memberships: b.memberships,
			Groups:      b.groups,
			Rules:       b.rules,
		})
	}
	b.steps = steps
	b.renderWhat(steps, role)
}

func (b *AccessAddPeople) renderWhat(steps []access.Step, role *accessrequests.Role) {
	lines := make([]string, 0, len(steps)+2)
	for _, s := range steps {
		lines = append(lines, s.Line)
	}
	if reach := access.ReachSentence(b.groups, b.group.ID); reach != "" {
		lines = append(lines, reach)
	}
	if role != nil && role.HasDeny {
		lines = append(lines, fmt.Sprintf("%s has deny rules. They override every other role these people hold.", role.Name))
	}
	if b.what != nil {
		b.what.SetText(strings.Join(lines, "\n"))
	}
}

// prepare validates the dialog and returns the steps to apply. A non-empty
// reason means nothing should be written and the status line shows it.
func (b *AccessAddPeople) prepare() ([]access.Step, string) {
	if b.entries == nil {
		return nil, "Add at least one email address or @domain."
	}
	if b.entries.Invalid() {
		reason := b.entryErr
		if reason == "" {
			reason = "That entry is not an email address or @domain."
		}
		return nil, reason
	}
	if len(b.entries.Values()) == 0 {
		return nil, "Add at least one email address or @domain."
	}
	entries, err := b.parsedEntries()
	if err != nil {
		return nil, err.Error()
	}
	role := b.selectedRole()
	if role == nil {
		if len(b.roleList) == 0 {
			return nil, "This group has no roles yet."
		}
		return nil, "Choose a role."
	}
	steps := access.PlanAdd(access.PlanInput{
		Entries:     entries,
		Group:       b.group,
		RoleID:      role.ID,
		RoleName:    role.Name,
		Accounts:    b.accounts,
		Memberships: b.memberships,
		Groups:      b.groups,
		Rules:       b.rules,
	})
	b.steps = steps
	b.renderWhat(steps, role)
	return steps, ""
}

func (b *AccessAddPeople) setStatus(msg string) {
	if b.status != nil {
		b.status.SetText(msg)
	}
}

func (b *AccessAddPeople) fail(msg string) { b.setStatus(msg) }
